package postgres

import (
	"context"
	"errors"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type originalWages []st.StatutoryPeriod

func (w originalWages) OriginalPayrollPeriods(context.Context, string, string, string, f.Period) ([]st.StatutoryPeriod, error) {
	return w, nil
}

func TestWageUseJulyTransfer(t *testing.T) {
	ctx := context.Background()
	plan := p.Plan{Month: "2025-07", Assignment: f.NewID(), Person: f.NewID(), Authority: f.NewID()}
	plan.Assignments = []string{plan.Assignment}
	month := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	first := st.StatutoryPeriod{Person: plan.Person, Assignment: plan.Assignment, Employment: f.NewID(), Employer: plan.Authority, Source: f.NewID(), Location: f.NewID(), Period: month}
	second := first
	second.Location = f.NewID()
	first.Until, second.From = "2025-07-16", "2025-07-16"
	op := Operator{RegularStore: &RegularStore{}}
	op.WageUse = op.wageUse
	op.directory.WagePeriods = func(context.Context, p.Plan, string) ([]p.WagePeriod, error) {
		return []p.WagePeriod{{Assignment: first.Assignment, Source: first.Source, Period: month}}, nil
	}
	op.directory.Originals = originalWages{first, second}
	missing, broken := "", ""
	late := errors.New("late lookup")
	ref := org.LegalAdoption{EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID()}
	calls := 0
	op.directory.Purpose = func(_ context.Context, _ a.Guard, owner string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
		calls++
		if owner != plan.Authority || in.Role != "withholding" {
			t.Fatal("purpose")
		}
		if in.Location == missing {
			return nil, org.StatutoryPurposeInapplicable()
		}
		if in.Location == broken {
			return nil, late
		}
		value := ref
		value.Period = in.Period
		return []org.LegalAdoption{value}, nil
	}
	got, err := op.wageUse(ctx, plan, "", nil)
	if err != nil || len(got) != 2 || got[0].Until != got[1].From || got[1].Location != second.Location {
		t.Fatal(got, err)
	}
	for _, location := range []string{first.Location, second.Location} {
		missing = location
		calls = 0
		if used, e := op.wageUse(ctx, plan, "", nil); e == nil || used != nil || calls != 2 {
			t.Fatal("partial purpose", location, used, e, calls)
		}
		if used, e := op.wageUse(ctx, plan, f.NewID(), got); !p.IsAdoptionChanged(e) || used != nil {
			t.Fatal("confirmed gap", used, e)
		}
	}
	missing, broken = first.Location, second.Location
	if used, e := op.wageUse(ctx, plan, f.NewID(), got); !errors.Is(e, late) || p.IsAdoptionChanged(e) || used != nil {
		t.Fatal("late failure", used, e)
	}
	missing, broken = "", ""
	if used, e := op.wageUse(ctx, plan, f.NewID(), got[:1]); e == nil || p.IsAdoptionChanged(e) || used != nil {
		t.Fatal("original gap", used, e)
	}
	if used, e := op.assessmentUses(ctx, plan, "", nil, got[:1], month); e == nil || used != nil {
		t.Fatal("missing annual period", used, e)
	}
	other := got[1]
	other.Assignment = f.NewID()
	if used, e := op.assessmentUses(ctx, plan, "", nil, []p.SourceSlice{got[0], other}, month); e == nil || used != nil {
		t.Fatal("another job covered the gap", used, e)
	}
	if used, e := op.assessmentUses(ctx, plan, "", nil, got, month); e != nil || !sameAssignments(used, got) {
		t.Fatal("exact boundary", used, e)
	}
	op.directory.Originals = originalWages{second, first}
	if used, e := op.wageUse(ctx, plan, "", nil); e == nil || used != nil {
		t.Fatal("reversed source", used, e)
	}
}

func TestWageUseSeparateYears(t *testing.T) {
	dec := p.SourceSlice{Period: f.Period{From: "2025-12-01", Until: "2026-01-01"}, Assignment: f.NewID(), Source: f.NewID(), Employer: f.NewID(), EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID()}
	jan := dec
	jan.Period = f.Period{From: "2026-01-01", Until: "2026-01-23"}
	jan.Assignment = f.NewID()
	jan.Source = f.NewID()
	plan := p.Plan{Month: "2025-12", Assignment: dec.Assignment, Assignments: []string{dec.Assignment}, Authority: dec.Employer}
	s := RegularStore{}
	wages := []p.SourceSlice{dec}
	s.WageUse = func(context.Context, p.Plan, string, []p.SourceSlice) ([]p.SourceSlice, error) { return wages, nil }
	check := func(ok bool) {
		t.Helper()
		spans, e := s.assessmentUses(context.Background(), plan, "", nil, []p.SourceSlice{jan}, jan.Period)
		if ok && (e != nil || !sameAssignments(spans, []p.SourceSlice{dec, jan})) || !ok && (e == nil || spans != nil) {
			t.Fatal(spans, e)
		}
	}
	check(true)
	wages = nil
	check(false)
	wages = []p.SourceSlice{jan}
	check(false)
	wages = []p.SourceSlice{dec, dec}
	check(false)
}

func TestPriorWageEvidenceCutoff(t *testing.T) {
	saved := p.SourceSlice{Period: f.Period{From: "2025-01-01", Until: "2025-08-01"}, Assignment: f.NewID(), Source: f.NewID(), Employer: f.NewID(), EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID(), BU: f.NewID(), Location: f.NewID(), Bindings: []string{f.NewID()}}
	july := saved
	july.From = "2025-07-01"
	original := []p.SourceSlice{saved}
	union, e := unionUses(original, []p.SourceSlice{july})
	if e != nil || len(union) != 2 || !equivalentUses(original, union) || !equivalentUses(union, original) {
		t.Fatal("unchanged 7/31", union, e)
	}
	post := st.StatutoryPeriod{Period: july.Period, Assignment: july.Assignment, Source: july.Source, Employer: july.Employer, BU: july.BU, Location: july.Location}
	if !coversWagePost(original, post) {
		t.Fatal("whole month not covered")
	}
	incomplete := saved
	incomplete.Until = "2025-07-26"
	bad := []p.SourceSlice{incomplete}
	if coversWagePost(bad, post) || equivalentUses(bad, union) {
		t.Fatal("7/25 lost tail")
	}
	if equivalentUses([]p.SourceSlice{saved, july}, union) {
		t.Fatal("overlap")
	}
	union[1].PurposeVersion = f.NewID()
	if equivalentUses(original, union) {
		t.Fatal("wrong original purpose")
	}
	union[1] = july
	union[1].Bindings = []string{f.NewID()}
	if equivalentUses(original, union) {
		t.Fatal("wrong binding")
	}
}
