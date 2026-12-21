//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	compdb "chnhcm.local/chnhcm/internal/contexts/compensation/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only the second person's M04 response is injected. The first candidate,
// roster inserts, session, transaction and command receipt are real.
type incompleteRoster struct {
	st.PayAssignments
	second  string
	sawLine bool
}

func (p *incompleteRoster) PayPersonPosts(ctx context.Context, enterprise, subject, person, day, today string) ([]st.PayAssignment, error) {
	if person != p.second {
		return p.PayAssignments.PayPersonPosts(ctx, enterprise, subject, person, day, today)
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM compensation.bonus_line)").Scan(&p.sawLine); err != nil {
		return nil, err
	}
	return nil, st.PayAssignmentUnpublished
}

func TestRosterStopsOnIncompleteAssignment(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "合成奖金参评人", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	const day = "2027-04-01"
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	component := component210(plan["record"].(planBody), "BONUS")["id"].(string)
	other := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": "合成未任职人员"}, "", 200)["id"].(string)
	cmd := c.BonusCommand{Action: "CREATE", Policy: &c.BonusPolicy{Name: "合成年度奖", Plan: x.plan, Component: component, Start: "2026-08-01", End: "2027-07-31", Census: "2027-04-02", Qualification: day, Target: day, Effective: "2027-08-01", Open: "1900-01-01", Close: "9999-12-31", Cap: 2000000, Synthetic: true}}
	orig := x.f.runtime.Compensation.(*compdb.Store)
	store := *orig
	store.RosterPeople = func(context.Context) ([]string, error) { return []string{x.sample.person, other}, nil }
	posts := &incompleteRoster{PayAssignments: orig.Assignments, second: other}
	store.Assignments = posts
	cred := resultCredentials(t, x.b)
	write := cred
	write.Write = true
	ctx, key := x.f.ctx, f.NewID()
	if got, e := store.RaiseCandidates(ctx, cred, day, ""); !errors.Is(e, st.PayAssignmentUnpublished) || got != nil {
		t.Fatalf("partial raise candidates: %v %v", len(got), e)
	}
	receipt, e := store.BonusAction(ctx, write, "", key, cmd)
	if !errors.Is(e, st.PayAssignmentUnpublished) || !posts.sawLine || !reflect.DeepEqual(receipt, c.BonusReceipt{}) {
		t.Fatalf("incomplete roster: first line=%t, receipt=%v, error=%v", posts.sawLine, receipt, e)
	}
	for _, table := range []string{"bonus_cycle", "bonus_line", "bonus_receipt"} {
		if x.f.scalar("SELECT count(*) FROM compensation."+table) != 0 {
			t.Fatalf("partial write to %s", table)
		}
	}
	// With the actual M04 reader the second person has no assignment. It is
	// now safe to omit them and reuse the request ID.
	store.Assignments = orig.Assignments
	receipt, e = store.BonusAction(ctx, write, "", key, cmd)
	must(t, e)
	sheet, e := store.BonusSheet(ctx, cred, receipt.Cycle, false)
	must(t, e)
	if len(sheet.Lines) != 1 || sheet.Lines[0].Person != x.sample.person || x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt") != 1 {
		t.Fatal("wrong roster after retry")
	}
	if got, e := store.RaiseCandidates(ctx, cred, day, ""); e != nil || len(got) != 1 || got[0].Assignment != x.id {
		t.Fatalf("retry candidates: %d %v", len(got), e)
	}
	store.Assignments = originalPostOutcome{orig.Assignments, x.id, st.PayAssignmentDenied}
	if got, e := store.BonusSheet(ctx, cred, receipt.Cycle, false); e != nil || len(got.Lines) != 0 {
		t.Fatal("denied bonus assignment returned to reader", e)
	}
	store.Assignments = originalPostOutcome{orig.Assignments, x.id, st.PayAssignmentUnpublished}
	if got, e := store.BonusSheet(ctx, cred, receipt.Cycle, false); e == nil || !reflect.DeepEqual(got, c.BonusWorksheet{}) {
		t.Fatal("missing bonus assignment returned a partial roster")
	}
	store.Assignments = orig.Assignments
	failure := errors.New("final authorization check failed")
	store.Guard = stopResult(orig.Guard, failure, false)
	if got, e := store.RaiseCandidates(ctx, cred, day, ""); !errors.Is(e, failure) || got != nil {
		t.Fatalf("raise candidates on final failure: %v", e)
	}
	if got, e := store.BonusPreview(ctx, cred, receipt.Cycle, c.BonusCommand{Person: x.sample.person}); !errors.Is(e, failure) || !reflect.DeepEqual(got, c.BonusBasis{}) {
		t.Fatalf("bonus preview on final failure: %v", e)
	}
	if got, e := store.Allowances(ctx, cred, x.id, day); !errors.Is(e, failure) || !reflect.DeepEqual(got, c.AllowanceView{}) {
		t.Fatalf("allowances on final failure: %v", e)
	}
}

func checkReadOnlyAllowancePost(t *testing.T, x *payrollCase, side, day string) {
	t.Helper()
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action NOT IN ('read','history')", x.b.subject, x.id)
	cred := resultCredentials(t, x.b)
	store := *x.f.runtime.Compensation.(*compdb.Store)
	ctx := x.f.ctx
	all, err := store.Allowances(ctx, cred, x.id, day)
	must(t, err)
	if all.CanWrite {
		t.Fatal("not a read-only allowance check")
	}
	expected := 0
	for _, r := range all.Records {
		if r.PayAssignment != side {
			expected++
		}
	}
	if expected == 0 || expected == len(all.Records) {
		t.Fatal("expected records payable on both assignments")
	}
	orig := store.Assignments
	store.Assignments = originalPostOutcome{orig, side, st.PayAssignmentDenied}
	visible, err := store.Allowances(ctx, cred, x.id, day)
	must(t, err)
	if len(visible.Records) != expected {
		t.Fatal("denied post changed authorized records")
	}
	for _, r := range visible.Records {
		if r.PayAssignment == side {
			t.Fatal("denied payer visible")
		}
	}
	store.Assignments = originalPostOutcome{orig, side, st.PayAssignmentUnpublished}
	if got, e := store.Allowances(ctx, cred, x.id, day); e == nil || !reflect.DeepEqual(got, c.AllowanceView{}) {
		t.Fatal("partial read-only allowance view")
	}
}

type raiseFinalCheck struct {
	a.Guard
	tx      pgx.Tx
	key     string
	failure error
}

func (g raiseFinalCheck) RecordSessionActivity(ctx context.Context) error {
	if err := g.Guard.RecordSessionActivity(ctx); err != nil {
		return err
	}
	var present bool
	err := g.tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM compensation.raise_receipt WHERE request_id=$1 AND award_id IS NOT NULL)", g.key).Scan(&present)
	if err != nil {
		return err
	}
	if !present {
		return errors.New("raise receipt was not written before final check")
	}
	return g.failure
}

// Fail at the final check after the award and receipt have been written.
// The normal two-session confirmation retries this same key.
func checkRaiseRollback(t *testing.T, w raiseWorkbook) string {
	t.Helper()
	x := w.x
	orig := x.f.runtime.Compensation.(*compdb.Store)
	store := *orig
	cred := resultCredentials(t, x.b)
	cred.Write = true
	key, failure := f.NewID(), errors.New("raise final check failed")
	store.Guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		g, e := orig.Guard(ctx, tx, cred)
		if e != nil {
			return nil, e
		}
		return raiseFinalCheck{g, tx, key, failure}, nil
	}
	counts := func() (out [5]int) {
		for i, table := range []string{"award_revision", "award_outbox", "raise_allocation", "raise_budget_entry", "raise_receipt"} {
			out[i] = x.f.scalar("SELECT count(*) FROM compensation." + table)
		}
		return
	}
	before := counts()
	got, err := store.ApplyRaise(x.f.ctx, cred, strings.TrimPrefix(w.path, raisePath+"/"), key, c.RaiseAction{Action: "CONFIRM", Line: w.line, Expected: 4})
	if !errors.Is(err, failure) || got != (c.RaiseReceipt{}) || counts() != before {
		t.Fatalf("raise rollback: %v %v %v %v", got, err, before, counts())
	}
	return key
}
