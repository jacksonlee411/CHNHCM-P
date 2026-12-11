package application

import (
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollInputRequiresWholeFieldsAndBothTargets(t *testing.T) {
	instance, enterprise, payer, definition := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	left, right := f.NewID(), f.NewID()
	at := func(id string) a.PayrollAttribution {
		return a.PayrollAttribution{Payer: payer, Definition: definition, Group: id}
	}
	before := a.PayrollInputTarget{AssignmentID: f.NewID(), PeriodID: f.NewID(), CalendarID: f.NewID(),
		CalendarRevision: f.NewID(), ElementID: f.NewID(), Operation: "override",
		Dates: f.Period{From: "2027-04-01", Until: "2027-05-01"}}
	before.Spans = []a.PayrollInputSpan{{Group: at(left), AssignmentID: before.AssignmentID, PeriodID: before.PeriodID,
		CalendarID: before.CalendarID, CalendarRevision: before.CalendarRevision, Dates: before.Dates}}
	after := before
	after.CalendarID, after.CalendarRevision = f.NewID(), f.NewID()
	after.Spans = []a.PayrollInputSpan{{Group: at(right), AssignmentID: after.AssignmentID, PeriodID: after.PeriodID,
		CalendarID: after.CalendarID, CalendarRevision: after.CalendarRevision, Dates: after.Dates}}
	fact := a.PayrollInputFact{InstanceID: instance, EnterpriseID: enterprise, InputID: f.NewID(), Revision: f.NewID(), Target: after, Original: &before}
	grant := func(id, action string, read, write []string) a.Grant {
		return a.Grant{Action: action, ScopeKind: "payroll_attribution", ScopeID: instance, ReadFields: read, WriteFields: write,
			Attribution: &a.PayrollScope{Payer: a.ScopeValue{ID: payer}, Definition: a.ScopeValue{ID: definition}, Groups: []a.ScopeValue{{ID: id}}}}
	}
	fields := []string{a.PayrollInputTargetKey, "quantity", "inputRate"}
	in := a.Intent{Kind: "payroll-input-access", EnterpriseID: enterprise, Action: a.PayrollInputCorrect, PayrollInput: &fact, Fields: fields}
	leftFull := grant(left, in.Action, nil, fields)
	rightFull := grant(right, in.Action, nil, fields)
	readBoth := []a.Grant{grant(left, a.PayrollInputRead, []string{"inputOperation"}, nil),
		grant(right, a.PayrollInputRead, []string{"inputOperation"}, nil)}
	for _, tc := range []struct {
		name   string
		grants []a.Grant
		want   bool
	}{
		{"both", []a.Grant{leftFull, rightFull}, true},
		{"old-only", []a.Grant{leftFull}, false},
		{"new-only", []a.Grant{rightFull}, false},
		{"split-fields", []a.Grant{leftFull, grant(right, in.Action, nil, fields[:2]), grant(right, in.Action, nil, fields[2:])}, false},
		{"wages-do-not-maintain-input", []a.Grant{grant(left, "payroll.read", []string{"amount"}, nil), rightFull}, false},
	} {
		if got := DecidePayrollAccess(append(slices.Clone(readBoth), tc.grants...), instance, enterprise, in); got.Allowed != tc.want {
			t.Fatalf("%s %+v", tc.name, got)
		}
	}
	if DecidePayrollAccess([]a.Grant{leftFull, rightFull, readBoth[0]}, instance, enterprise, in).Allowed {
		t.Fatal("remaining command rights bypassed the withdrawn read permission")
	}
	in.Fields = fields[1:]
	if DecidePayrollAccess(append(slices.Clone(readBoth), leftFull, rightFull), instance, enterprise, in).Allowed {
		t.Fatal("a changed calendar did not require target write permission")
	}
	in.Fields = nil
	in.Action = a.PayrollInputRead
	fact.Original = nil
	fact.Target.Spans = append(fact.Target.Spans, before.Spans[0])
	reads := []a.Grant{grant(left, in.Action, []string{"inputAmount", "inputOperation"}, nil), grant(right, in.Action, []string{"inputOperation", "quantity"}, nil)}
	got := DecidePayrollAccess(reads, instance, enterprise, in)
	if !got.Allowed || !slices.Equal(got.ReadFields, []string{"inputOperation"}) {
		t.Fatalf("mixed spans must intersect visible fields: %+v", got)
	}
	in.Kind = "payroll-target"
	if DecidePayrollAccess(reads, instance, enterprise, in).Allowed {
		t.Fatal("generic payroll target was accepted")
	}
	in.Kind = "payroll-input-candidate"
	fact.InputID, fact.Revision = "", ""
	if !DecidePayrollAccess(reads, instance, enterprise, in).Allowed {
		t.Fatal("a legitimate covered target without an existing input was not selectable")
	}
	if DecidePayrollAccess(reads[:1], instance, enterprise, in).Allowed {
		t.Fatal("a candidate included an unauthorized group")
	}
	in.Kind = "payroll-input-access"
	if DecidePayrollAccess(reads, instance, enterprise, in).Allowed {
		t.Fatal("an existing input read was allowed without its original key and revision")
	}
}

func TestPayrollRuleIncludesUncalculatedGroupAndPreviousRuleScope(t *testing.T) {
	instance, enterprise := f.NewID(), f.NewID()
	first := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	second := a.PayrollAttribution{Payer: first.Payer, Definition: first.Definition, Group: f.NewID()}
	span := func(g a.PayrollAttribution) a.PayrollRuleSpan {
		return a.PayrollRuleSpan{Group: g, Period: f.Period{From: "2027-04-01"}}
	}
	fact := a.PayrollRuleFact{InstanceID: instance, EnterpriseID: enterprise, RuleID: f.NewID(), Revision: f.NewID(),
		Spans: []a.PayrollRuleSpan{span(first)}, Original: []a.PayrollRuleSpan{span(second)}}
	in := a.Intent{Kind: "payroll-rule-access", EnterpriseID: enterprise, Action: a.PayrollRuleMaintain, PayrollRule: &fact, Fields: []string{a.PayrollRuleField}}
	g := a.Grant{ScopeKind: "payroll_attribution", ScopeID: instance, Action: in.Action, WriteFields: in.Fields,
		Attribution: &a.PayrollScope{Payer: a.ScopeValue{ID: first.Payer}, Definition: a.ScopeValue{ID: first.Definition}, Groups: []a.ScopeValue{{ID: first.Group}}}}
	if DecidePayrollAccess([]a.Grant{g}, instance, enterprise, in).Allowed {
		t.Fatal("scope omitted the other group even though there is no wage fact")
	}
	g.Attribution.Groups = append(g.Attribution.Groups, a.ScopeValue{ID: second.Group})
	if !DecidePayrollAccess([]a.Grant{g}, instance, enterprise, in).Allowed {
		t.Fatal("the declared groups have complete rights")
	}
	fact.Original = nil
	if DecidePayrollAccess([]a.Grant{g}, instance, enterprise, in).Allowed {
		t.Fatal("a prior revision cannot be maintained without its original effect")
	}
}

func TestPayrollSourceTargetAndExactOriginalAreSeparate(t *testing.T) {
	instance, enterprise := f.NewID(), f.NewID()
	target := a.PayrollOriginTarget{InstanceID: instance, EnterpriseID: enterprise, AssignmentID: f.NewID(), AssignmentRevision: f.NewID(),
		PersonID: f.NewID(), Month: "2027-06", Kind: "attendance"}
	grant := a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.AttendanceRead, ReadFields: []string{"quantity"}}
	entry := a.Intent{Kind: "payroll-origin-entry", EnterpriseID: enterprise, Action: grant.Action, PayrollOriginTarget: &target, PermissionOnly: true}
	fact := a.PayrollOriginFact{Target: target, Revision: f.NewID()}
	actual := a.Intent{Kind: "payroll-origin-access", EnterpriseID: enterprise, Action: grant.Action, PayrollOrigin: &fact}
	decide := func(in a.Intent, grants ...a.Grant) a.Decision {
		return DecidePayrollAccess(grants, instance, enterprise, in)
	}
	if got := decide(entry, grant); !got.Allowed || len(got.ReadFields) > 0 {
		t.Fatalf("target-only empty lookup is not a source projection: %+v", got)
	}
	if got := decide(actual, grant); !got.Allowed || !slices.Equal(got.ReadFields, []string{"quantity"}) {
		t.Fatalf("exact source: %+v", got)
	}
	fact.Revision = ""
	if decide(actual, grant).Allowed {
		t.Fatal("an empty lookup authorized a missing exact revision")
	}
	fact.Revision = f.NewID()
	fact.Target.AssignmentID = f.NewID()
	if decide(actual, grant).Allowed {
		t.Fatal("the same person on a different assignment bypassed the source scope")
	}
	fact.Target = target
	datesOnly := grant
	datesOnly.ReadFields = []string{"workDates"}
	wage := a.Grant{ScopeKind: "enterprise", ScopeID: enterprise, Action: "payroll.read", ReadFields: []string{"amount"}}
	if decide(actual, datesOnly, wage).Allowed {
		t.Fatal("dates disclosed a forbidden quantity or wages granted source read")
	}
	legacy := a.Grant{ScopeKind: "enterprise", ScopeID: enterprise, Action: "worktime.attendance", ReadFields: []string{"quantity"}}
	if got := decide(actual, legacy); !got.Allowed || !slices.Equal(got.ReadFields, []string{"quantity", "workDates"}) {
		t.Fatalf("legacy confirm did not retain just same-source form inputs: %+v", got)
	}
	actual.Action, fact.Target.Kind = a.AbsenceRead, "absence"
	if decide(actual, legacy).Allowed {
		t.Fatal("attendance confirm disclosed an absence original")
	}
}

func TestPayrollDeductionUsesActualAssignmentAndPersonalPurpose(t *testing.T) {
	instance, enterprise := f.NewID(), f.NewID()
	target := a.PayrollOriginTarget{InstanceID: instance, EnterpriseID: enterprise, AssignmentID: f.NewID(), AssignmentRevision: f.NewID(),
		PersonID: f.NewID(), Month: "2027-06", Kind: "deduction"}
	fact := a.PayrollOriginFact{Target: target, RecordID: f.NewID(), Revision: f.NewID(), EnrollmentID: f.NewID(),
		EnrollmentRevision: f.NewID(), BusinessAt: "2027-06-08", Purpose: a.PersonalDeduction}
	grant := a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.DeductionRead, ReadFields: []string{"deductionAmount"}}
	in := a.Intent{Kind: "payroll-origin-access", EnterpriseID: enterprise, Action: grant.Action, PayrollOrigin: &fact}
	decide := func() a.Decision { return DecidePayrollAccess([]a.Grant{grant}, instance, enterprise, in) }
	if got := decide(); !got.Allowed || !slices.Equal(got.ReadFields, []string{"deductionAmount"}) {
		t.Fatalf("personal contribution source projection: %+v", got)
	}
	fact.Purpose = "employer-cost"
	if decide().Allowed {
		t.Fatal("a non-personal amount got the personal deduction right")
	}
	fact.Purpose = a.PersonalDeduction
	fact.Target.AssignmentID = f.NewID()
	if decide().Allowed {
		t.Fatal("same-person, same-amount deduction on the other assignment was readable")
	}
	fact.Target = target
	fact.EnrollmentRevision = ""
	if decide().Allowed {
		t.Fatal("a participation without its source revision was accepted")
	}
}
