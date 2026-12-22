//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestTrialResultsClearedAfterDenial(t *testing.T) {
	const day = "2026-11-01"
	x := newPayrollNamed(t, "MONTH", "合成工资查回")
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	side.award("FIRST", day, "2200", nil)
	x.mapping(1, "")
	period := x.period("2026-11", "CALENDAR")
	side.membership(x.group, day, "十一月兼岗", "")
	ctx := x.f.ctx
	orig := x.f.runtime.Payroll.(*payrollpg.Store)
	store := *orig
	failure := errors.New("trial final check failed")
	store.Guard = stopResult(orig.Guard, failure, true)
	read := resultCredentials(t, x.b)
	write := read
	write.Write = true
	key, batch := f.NewID(), f.NewID()
	count := func() int { return x.f.scalar("SELECT count(*) FROM payroll.trial") }
	before := count()
	trial, err := store.Run(ctx, write, x.id, period, key)
	checkNoResult(t, trial, err, failure)
	if count() != before {
		t.Fatal("failed trial committed")
	}
	saved, err := orig.Run(ctx, write, x.id, period, key)
	must(t, err)
	if saved.ID == "" || count() != before+1 {
		t.Fatal("retry after rollback")
	}
	multi, err := orig.RunBatch(ctx, write, p.TrialBatch{Period: period, Assignments: []string{x.id, side.id}}, batch)
	must(t, err)
	if len(multi) != 2 {
		t.Fatal("missing second assignment")
	}
	checkPayrollDeskAssignments(t, x, side.id, period)
	before = count()
	for _, mode := range []p.TrialLookup{p.OriginalTrial, p.RefreshTrialActions, p.CancelTrial} {
		cred := read
		if mode == p.CancelTrial {
			cred = write
		}
		v, e := store.ReadTrial(ctx, cred, saved.ID, mode)
		checkNoResult(t, v, e, failure)
	}
	if v, e := orig.TrialReceipt(ctx, read, key); e != nil || v.ID != saved.ID || v.Status == "CANCELLED" {
		t.Fatal("failed cancellation changed original", e)
	}
	receipt, err := store.BatchReceipt(ctx, read, batch)
	checkNoResult(t, receipt, err, failure)
	desk, err := store.Desk(ctx, read, p.DeskQuery{Period: period, Page: 1, Size: 20})
	checkNoResult(t, desk, err, failure)
	state, err := store.State(ctx, read, x.id, "")
	checkNoResult(t, state, err, failure)
	state, err = store.Receive(ctx, write, x.id, nil)
	checkNoResult(t, state, err, failure)
	if count() != before {
		t.Fatal("read or recovery created trial")
	}
	checkTrialOriginals326(t, x, orig, saved, multi, key, batch)
	// Real loss of the primary salary read right after a successful request.
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='read'", x.b.subject, x.id)
	trial, err = orig.Run(ctx, write, x.id, period, key)
	checkNoResult(t, trial, err, nil)
	var fault *f.Fault
	if !errors.As(err, &fault) || fault.Status != 404 {
		t.Fatal("replay should hide the original", err)
	}
	trial, err = orig.TrialReceipt(ctx, read, key)
	checkNoResult(t, trial, err, nil)
	receipt, err = orig.BatchReceipt(ctx, read, batch)
	checkNoResult(t, receipt, err, nil)
	if count() != before {
		t.Fatal("revoked replay changed trial count")
	}
}

func checkTrialOriginals326(t *testing.T, x *payrollCase, store *payrollpg.Store, first p.Trial, group []p.Trial, key, batch string) {
	t.Helper()
	posts := store.Assignments
	defer func() { store.Assignments = posts }()
	var side string
	for _, v := range group {
		if v.Assignment != first.Assignment {
			side = v.ID
		}
	}
	if side == "" {
		t.Fatal("缺少兼岗原件")
	}
	// These endpoints must not distinguish a denied original from a random
	// identifier. A broken dependency cannot authorize a one-sided comparison.
	for _, cause := range []error{st.PayAssignmentDenied, st.PayAssignmentAbsent, st.PayAssignmentUnpublished, errors.Join(st.PayAssignmentDenied, errors.New("staffing unavailable"))} {
		store.Assignments = originalPostOutcome{posts, x.id, cause}
		denied := cause == st.PayAssignmentDenied
		status := 503
		if denied {
			status = 404
		}
		for _, query := range [][3]string{
			{"/trials/", first.ID, ""}, {"/trials/", first.ID, "/replay"},
			{"/trial-receipts/", key, ""}, {"/trial-batches/", batch, ""},
		} {
			path := payrollAPI + query[0]
			got := x.b.call("GET", path+query[1]+query[2], nil, "", status)
			if denied && !reflect.DeepEqual(got, x.b.call("GET", path+f.NewID()+query[2], nil, "", 404)) {
				t.Fatal("试算原件区别于未知号", query[0], got["code"])
			}
		}
		comparison, original, err := store.CompareTrials(x.f.ctx, resultCredentials(t, x.b), first.ID, side)
		if denied {
			if err != nil || original == nil || original.ID != side || !reflect.ValueOf(comparison).IsZero() {
				t.Fatal("未保留独立获权的兼岗原件", err)
			}
		} else {
			checkNoResult(t, comparison, err, cause)
			if original != nil {
				t.Fatal("任职核验失败仍给出单侧结果")
			}
		}
	}
}

func checkComparisonFailure(t *testing.T, x *payrollCase, b *browser, first, second string) {
	t.Helper()
	store := *x.f.runtime.Payroll.(*payrollpg.Store)
	failure := errors.New("comparison final check failed")
	store.Guard = stopResult(store.Guard, failure, true)
	comparison, original, err := store.CompareTrials(x.f.ctx, resultCredentials(t, b), second, first)
	checkNoResult(t, comparison, err, failure)
	if original != nil {
		t.Fatal("failed comparison still returned single visible original")
	}
}

// Isolate a failure after period discovery rather than during it.
type currentPostOutcome struct{ originalPostOutcome }

func (o currentPostOutcome) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	if day == today {
		return o.originalPostOutcome.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	}
	return o.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
}
func checkPayrollDeskAssignments(t *testing.T, x *payrollCase, side, period string) {
	t.Helper()
	store := *x.f.runtime.Payroll.(*payrollpg.Store)
	posts := store.Assignments
	ctx, cred := x.f.ctx, resultCredentials(t, x.b)
	q := p.DeskQuery{Period: period, Page: 1, Size: 20}
	got, err := store.Desk(ctx, cred, q)
	must(t, err)
	if got.Total != 2 || len(got.Terms) != 2 || got.Terms[0].CombinedGross == "" {
		t.Fatal("missing two-post desk fixture", got.Total)
	}
	detail := q
	detail.Assignment = x.id
	both, err := store.Desk(ctx, cred, detail)
	must(t, err)
	if len(both.Terms) != 1 || len(both.Terms[0].RunMembers) != 2 {
		t.Fatal("missing two-post detail fixture")
	}
	for _, late := range []bool{false, true} {
		for _, outcome := range []error{st.PayAssignmentDenied, st.PayAssignmentAbsent, st.PayAssignmentUnpublished, f.Fail(404, "UNCLASSIFIED", ""), errors.New("assignment load failed")} {
			fake := originalPostOutcome{posts, side, outcome}
			store.Assignments = fake
			if late {
				store.Assignments = currentPostOutcome{fake}
			}
			row, e := store.Desk(ctx, cred, q)
			if errors.Is(outcome, st.PayAssignmentDenied) {
				if e != nil || row.Total != 1 || len(row.Terms) != 1 || row.Terms[0].Assignment != x.id || row.Terms[0].CombinedGross != "" {
					t.Fatal("wrong desk after denied contributor", late, e, row.Total)
				}
				only, e := store.Desk(ctx, cred, detail)
				if e != nil || len(only.Terms) != 1 || only.Terms[0].CombinedGross != "" || len(only.Terms[0].RunMembers) != 0 {
					t.Fatal("denied contributor available on detail", late, e)
				}
				continue
			}
			checkNoResult(t, row, e, outcome)
		}
	}
}
