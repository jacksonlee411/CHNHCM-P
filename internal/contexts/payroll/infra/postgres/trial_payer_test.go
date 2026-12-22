package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"testing"
)

func TestTrialPayerReferences(t *testing.T) {
	month := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	original := p.PayerAdoption{Period: month, EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID(), Bindings: []string{f.NewID(), f.NewID()}}
	actual := original
	actual.EntityName = "试算名称"
	m := memberWindow{sharePosition: 3, shareLegal: []p.PayerAdoption{original}}
	m.basis.Membership = f.NewID()
	m.basis.Group.Revision = f.NewID()
	m.basis.Group.Legal = []p.PayerAdoption{original}
	if ref := payerSource(m, actual); ref.membership != m.basis.Membership || ref.share != 3 || ref.shareUse != 1 || ref.group != "" || ref.direct.Declaration != "" {
		t.Fatal("missing exact share", ref)
	}
	m.shareLegal[0].Until = "2025-07-16"
	if ref := payerSource(m, actual); ref.group != m.basis.Group.Revision || ref.groupUse != 1 || ref.shareUse != 0 || ref.direct.Declaration != "" {
		t.Fatal("partial share or wrong group", ref)
	}
	actual.PurposeVersion = f.NewID()
	if ref := payerSource(m, actual); ref.group != "" || ref.membership != "" || !samePayerEvidence(ref.direct, actual) {
		t.Fatal("new version collapsed", ref)
	}
	left, right := original, original
	left.Until, right.From = "2025-07-16", "2025-07-16"
	saved := []p.PayerAdoption{left, right}
	if !completePayerWindow(month, saved) || !payerAtPost(month, saved, []p.PayerAdoption{original}) {
		t.Fatal("matching split")
	}
	if completePayerWindow(month, saved[:1]) || completePayerWindow(month, []p.PayerAdoption{right, left}) {
		t.Fatal("incomplete or reversed")
	}
	right.Bindings = []string{original.Bindings[1], original.Bindings[0]}
	if payerAtPost(month, saved, []p.PayerAdoption{left, right}) {
		t.Fatal("late reordered bindings")
	}
	right = original
	right.From = "2025-07-15"
	if completePayerWindow(month, []p.PayerAdoption{left, right}) {
		t.Fatal("overlap")
	}
	m.basis.Legal = saved
	trial := p.Trial{Lines: []p.Line{{Period: left.Period, Member: &m.basis}}}
	lines, err := payerLines(trial, memberSegment(month, &m.basis))
	if err != nil || !samePayerWindow(saved, lines) {
		t.Fatal("zero line with split period", lines, err)
	}
	conflict := m.basis
	conflict.Legal = []p.PayerAdoption{actual}
	trial.Lines = append(trial.Lines, p.Line{Period: month, Member: &conflict})
	if lines, err = payerLines(trial, memberSegment(month, &m.basis)); err == nil || lines != nil {
		t.Fatal("conflicting line evidence")
	}
}

// The parent exists, but the pre-140 trial has no line and no purpose
// record. A current membership cannot supply the missing evidence.
type oldPayerTx struct {
	pgx.Tx
	late error
}
type oldPayerRows struct {
	pgx.Rows
	late error
}

func (r oldPayerRows) Next() bool { return false }
func (r oldPayerRows) Close()     {}
func (r oldPayerRows) Err() error { return r.late }
func (t oldPayerTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return oldPayerRows{late: t.late}, nil
}

func TestTrialPayerMissingEvidence(t *testing.T) {
	store := Store{Instance: f.NewID()}
	period := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	member := memberWindow{}
	member.basis.Membership = f.NewID()
	member.basis.Group.Revision = f.NewID()
	post := memberSegment(period, &member.basis)
	trial := p.Trial{Attributions: []p.AttributionSegment{post}}
	trial.ID = f.NewID()
	u := &unit{tx: oldPayerTx{}}
	err := store.checkOriginalPayers(t.Context(), u, []p.Trial{trial})
	var fault *f.Fault
	if !errors.As(err, &fault) || fault.Status != 503 || fault.Code != "M10_VERIFICATION" {
		t.Fatal("missing proof", err)
	}
	for _, e := range []error{err, errors.Join(notRegular(), err), errors.Join(err, notRegular()), f.Fail(409, "M10_CONFLICT", "unknown source")} {
		if unavailablePlan(e) || IsIncomeSourceChanged(e) {
			t.Fatal("hidden evidence failure", e)
		}
		if _, _, failure := visibleSourceChange(false, e); failure != e {
			t.Fatal("partial settlement")
		}
		if ok, failure := settlementActionAvailable(e); ok || failure != e {
			t.Fatal("partial action")
		}
	}
	use := p.PayerAdoption{Period: period, EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID()}
	member.basis.Legal = []p.PayerAdoption{use}
	trial.Lines = []p.Line{{Period: period, Member: &member.basis}}
	if err = store.checkOriginalPayers(t.Context(), u, []p.Trial{trial}); err != nil {
		t.Fatal("intact previous trial", err)
	}
	late := errors.New("payer lookup failed")
	u.tx = oldPayerTx{late: late}
	if err = store.checkOriginalPayers(t.Context(), u, []p.Trial{trial}); !errors.Is(err, late) {
		t.Fatal("lost lookup failure", err)
	}
}
