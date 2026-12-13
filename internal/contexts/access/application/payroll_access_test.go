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

func grantPayrollAttribution(instance string, group a.PayrollAttribution, action string, read, write []string) a.Grant {
	return a.Grant{Action: action, ScopeKind: "payroll_attribution", ScopeID: instance,
		ReadFields: read, WriteFields: write, Attribution: &a.PayrollScope{
			Payer: a.ScopeValue{ID: group.Payer}, Definition: a.ScopeValue{ID: group.Definition},
			Groups: []a.ScopeValue{{ID: group.Group}},
		}}
}

func TestPayrollInputCandidateSubmitRequiresBothRightsInEachGroup(t *testing.T) {
	instance, enterprise := f.NewID(), f.NewID()
	first := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	second := a.PayrollAttribution{Payer: first.Payer, Definition: first.Definition, Group: f.NewID()}
	target := a.PayrollInputTarget{AssignmentID: f.NewID(), PeriodID: f.NewID(), CalendarID: f.NewID(),
		CalendarRevision: f.NewID(), ElementID: f.NewID(), Operation: "add",
		Dates: f.Period{From: "2027-04-01", Until: "2027-05-01"}}
	span := func(g a.PayrollAttribution, period f.Period) a.PayrollInputSpan {
		return a.PayrollInputSpan{Group: g, AssignmentID: target.AssignmentID, PeriodID: target.PeriodID,
			CalendarID: target.CalendarID, CalendarRevision: target.CalendarRevision, Dates: period}
	}
	target.Spans = []a.PayrollInputSpan{
		span(first, f.Period{From: "2027-04-01", Until: "2027-04-16"}),
		span(second, f.Period{From: "2027-04-16", Until: "2027-05-01"}),
	}
	fact := a.PayrollInputFact{InstanceID: instance, EnterpriseID: enterprise, Target: target}
	rate := []string{"inputOperation", "inputRate", "quantity", "inputUnit"}
	amount := []string{"inputOperation", "inputAmount"}
	in := a.Intent{Kind: "payroll-input-candidate", EnterpriseID: enterprise, Action: a.PayrollInputSubmit, PayrollInput: &fact, Fields: rate}
	read := func(group a.PayrollAttribution) a.Grant {
		return grantPayrollAttribution(instance, group, a.PayrollInputRead, []string{"inputOperation"}, nil)
	}
	write := func(group a.PayrollAttribution, fields ...string) a.Grant {
		return grantPayrollAttribution(instance, group, a.PayrollInputSubmit, nil, fields)
	}
	firstRead, secondRead := read(first), read(second)
	firstWrite, secondWrite := write(first, rate...), write(second, rate...)
	all := []a.Grant{firstRead, secondRead, firstWrite, secondWrite}
	for _, tc := range []struct {
		name   string
		grants []a.Grant
		want   []string
	}{
		{"same-group whole shape in each group", all, rate},
		{"group A read and group B write", []a.Grant{firstRead, secondWrite}, nil},
		{"both write but group B read revoked", []a.Grant{firstRead, firstWrite, secondWrite}, nil},
		{"both read but group B write revoked", []a.Grant{firstRead, secondRead, firstWrite}, nil},
		{"group B shape spread across three grants", []a.Grant{firstRead, secondRead, firstWrite,
			write(second, "inputOperation", "inputRate"), write(second, "inputOperation", "quantity"),
			write(second, "inputOperation", "inputUnit")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := DecidePayrollAccess(tc.grants, instance, enterprise, in)
			if got.Allowed != (tc.want != nil) || len(got.ReadFields) != 0 || !slices.Equal(got.WriteFields, tc.want) {
				t.Fatalf("submit candidate: %+v, expected write fields %v", got, tc.want)
			}
		})
	}

	for _, change := range []func(*a.PayrollInputSpan){
		func(span *a.PayrollInputSpan) { span.PeriodID = f.NewID() },
		func(span *a.PayrollInputSpan) { span.CalendarID = f.NewID() },
		func(span *a.PayrollInputSpan) { span.CalendarRevision = f.NewID() },
	} {
		bad := fact
		bad.Target.Spans = slices.Clone(target.Spans)
		change(&bad.Target.Spans[1])
		in.PayrollInput = &bad
		if got := DecidePayrollAccess(all, instance, enterprise, in); got.Allowed || len(got.WriteFields) != 0 {
			t.Fatalf("a conflicting span within the first submit candidate yielded %+v", got)
		}
	}
	in.PayrollInput = &fact
	in.Fields = amount
	if got := DecidePayrollAccess(all, instance, enterprise, in); got.Allowed {
		t.Fatalf("unit-rate grants also covered an amount shape: %+v", got)
	}
	amountGrants := []a.Grant{firstRead, secondRead, write(first, amount...), write(second, amount...)}
	if got := DecidePayrollAccess(amountGrants, instance, enterprise, in); !got.Allowed || !slices.Equal(got.WriteFields, amount) {
		t.Fatalf("the amount shape did not pass its own exact grants: %+v", got)
	}
	for _, fields := range [][]string{{"inputOperation", "inputOperation"}, {"inputAmount"},
		{"inputOperation", a.PayrollInputTargetKey}, {"inputOperation", "amount"}} {
		in.Fields = fields
		grants := []a.Grant{firstRead, secondRead, write(first, "inputOperation", a.PayrollInputTargetKey, "inputAmount"),
			write(second, "inputOperation", a.PayrollInputTargetKey, "inputAmount")}
		if got := DecidePayrollAccess(grants, instance, enterprise, in); got.Allowed || len(got.WriteFields) != 0 {
			t.Fatalf("unsupported candidate shape %v yielded %+v", fields, got)
		}
	}
	in.Fields = amount
	original := target
	for _, existing := range []a.PayrollInputFact{
		{InstanceID: instance, EnterpriseID: enterprise, Target: target, InputID: f.NewID()},
		{InstanceID: instance, EnterpriseID: enterprise, Target: target, Revision: f.NewID()},
		{InstanceID: instance, EnterpriseID: enterprise, Target: target, Original: &original},
	} {
		in.PayrollInput = &existing
		if got := DecidePayrollAccess(amountGrants, instance, enterprise, in); got.Allowed {
			t.Fatalf("existing input was accepted as a first candidate: %+v", got)
		}
	}

	// The complete STOP shape from M10 has the operation field alone.
	fact.Target.Operation = "stop"
	in.PayrollInput, in.Fields = &fact, []string{"inputOperation"}
	if got := DecidePayrollAccess(all, instance, enterprise, in); !got.Allowed || !slices.Equal(got.WriteFields, in.Fields) {
		t.Fatalf("a valid, fully authorized STOP shape was denied: %+v", got)
	}
	earlyRights := []a.Grant{firstRead, firstWrite}
	if DecidePayrollAccess(earlyRights, instance, enterprise, in).Allowed {
		t.Fatal("an early-only authorization covered the whole period")
	}
	fact.Target.Dates.Until = "2027-04-16"
	fact.Target.Spans = fact.Target.Spans[:1]
	if !DecidePayrollAccess(earlyRights, instance, enterprise, in).Allowed {
		t.Fatal("the actual early STOP range did not pass with its full authorization")
	}
}

func TestPayrollPayerEligibilityDefaultRequiresRuleReadForActualDay(t *testing.T) {
	instance, enterprise, payer := f.NewID(), f.NewID(), f.NewID()
	first := a.PayrollAttribution{Payer: payer, Definition: f.NewID(), Group: f.NewID()}
	second := a.PayrollAttribution{Payer: payer, Definition: f.NewID(), Group: f.NewID()}
	spans := []a.PayrollRuleSpan{
		{Group: first, Period: f.Period{From: "2027-04-01"}},
		{Group: second, Period: f.Period{From: "2027-04-16"}},
	}
	target := a.PayrollPayerEligibilityDefaultTarget{InstanceID: instance, EnterpriseID: enterprise,
		PayerID: payer, BusinessAt: "2027-04-16", Spans: spans}
	in := a.Intent{Kind: "payroll-payer-eligibility-default", EnterpriseID: enterprise, Action: a.PayrollRuleRead,
		PermissionOnly: true, PayrollPayerEligibilityDefault: &target}
	read := func(group a.PayrollAttribution) a.Grant {
		return grantPayrollAttribution(instance, group, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil)
	}
	firstRead, secondRead := read(first), read(second)
	maintain := grantPayrollAttribution(instance, second, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField})
	wage := grantPayrollAttribution(instance, second, "payroll.read", []string{"amount"}, nil)
	for _, grants := range [][]a.Grant{{firstRead}, {firstRead, maintain}, {firstRead, wage}, {secondRead, maintain}} {
		if got := DecidePayrollAccess(grants, instance, enterprise, in); got.Allowed {
			t.Fatalf("the second defined group was not checked against its own rule read: %+v", got)
		}
	}
	both := []a.Grant{firstRead, secondRead}
	if got := DecidePayrollAccess(both, instance, enterprise, in); !got.Allowed || len(got.ReadFields)+len(got.WriteFields) != 0 {
		t.Fatalf("the default read must yield just the allow decision: %+v", got)
	}
	duplicate := spans[0]
	duplicate.Period.From = "2027-04-02"
	target.Spans = []a.PayrollRuleSpan{spans[0], spans[1], duplicate}
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("two covering periods were accepted for the same group on one day")
	}
	duplicate.Group.Definition = second.Definition
	target.Spans[2] = duplicate
	if DecidePayrollAccess(append(slices.Clone(both), read(duplicate.Group)), instance, enterprise, in).Allowed {
		t.Fatal("the same group was accepted with two different definitions on one day")
	}
	target.Spans = spans
	snapshot := a.SnapshotPayrollIntent(in)
	target.Spans[1].Group.Payer = f.NewID()
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed || !DecidePayrollAccess(both, instance, enterprise, snapshot).Allowed {
		t.Fatal("payer mismatch must fail without mutating authorization already tracked in the guard")
	}
	target.Spans[1].Group = second
	target.BusinessAt = "2027-04-15"
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("a future group was accepted as in force on the requested day")
	}
	target.Spans = spans[:1]
	if !DecidePayrollAccess([]a.Grant{firstRead}, instance, enterprise, in).Allowed {
		t.Fatal("the only effective group covered the prior day")
	}
	target.Spans = nil
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("an empty set of actual groups granted a default read")
	}
	target.Spans = spans[:1]
	in.Fields = []string{a.PayrollRuleField}
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("a default read accepted rule write fields")
	}
	in.Fields = nil
	in.PayrollRule = &a.PayrollRuleFact{InstanceID: instance, EnterpriseID: enterprise, RuleID: f.NewID(), Revision: f.NewID(), Spans: spans[:1]}
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("an original rule was mixed into a default-read intent")
	}
	in.PayrollRule = nil
	in.Kind = "payroll-target"
	if DecidePayrollAccess(both, instance, enterprise, in).Allowed {
		t.Fatal("a generic payroll target could read the default")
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
	// 00127 admitted repeated personal and audit fields. Their historical
	// grants still yield the same set, with no employer projection.
	grant.ReadFields = []string{"sourceAudit", "deductionAmount", "deductionAmount", "sourceAudit"}
	if got := decide(); !got.Allowed || !slices.Equal(got.ReadFields, []string{"deductionAmount", "sourceAudit"}) {
		t.Fatalf("legacy personal fields lost after upgrade: %+v", got)
	}
	grant.ReadFields = []string{"deductionAmount"}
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

func TestBenefitCostFormOnlyChecksResolvedTarget(t *testing.T) {
	instance, enterprise := f.NewID(), f.NewID()
	target := a.PayrollOriginTarget{InstanceID: instance, EnterpriseID: enterprise, AssignmentID: f.NewID(),
		AssignmentRevision: f.NewID(), PersonID: f.NewID(), Month: "2027-04", Kind: "deduction"}
	grant := a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.DeductionRead,
		ReadFields: []string{a.EmployerAmountField, a.DeductionAmountField, "sourceAudit"}}
	in := a.Intent{Kind: "benefit-cost-form-employer-read", EnterpriseID: enterprise, Action: a.DeductionRead, PermissionOnly: true,
		BenefitCostForm: &a.BenefitCostFormTarget{Target: target, Purpose: a.PersonalDeduction}}
	check := func(t *testing.T, intent a.Intent, allowed bool) {
		t.Helper()
		d := DecidePayrollAccess([]a.Grant{grant}, instance, enterprise, intent)
		if d.Allowed != allowed || len(d.ReadFields) != 0 || len(d.WriteFields) != 0 {
			t.Fatalf("want permission only %v, got %+v", allowed, d)
		}
	}
	check(t, in, true)
	if !a.PayrollAccessIntent(a.Intent{Kind: in.Kind}) || !a.PayrollAccessIntent(a.Intent{BenefitCostForm: in.BenefitCostForm}) {
		t.Fatal("form can enter generic permission checks")
	}
	for name, change := range map[string]func(*a.Intent){
		"wrong enterprise": func(i *a.Intent) { i.BenefitCostForm.Target.EnterpriseID = f.NewID() },
		"wrong tenant":     func(i *a.Intent) { i.BenefitCostForm.Target.InstanceID = f.NewID() },
		"other job":        func(i *a.Intent) { i.BenefitCostForm.Target.AssignmentID = f.NewID() },
		"missing source":   func(i *a.Intent) { i.BenefitCostForm.Target.AssignmentRevision = "" },
		"missing person":   func(i *a.Intent) { i.BenefitCostForm.Target.PersonID = "" },
		"invalid month":    func(i *a.Intent) { i.BenefitCostForm.Target.Month = "2027-13" },
		"other source":     func(i *a.Intent) { i.BenefitCostForm.Target.Kind = "attendance" },
		"other purpose":    func(i *a.Intent) { i.BenefitCostForm.Purpose = "employer-cost" },
		"no purpose":       func(i *a.Intent) { i.BenefitCostForm.Purpose = "" },
		"other action":     func(i *a.Intent) { i.Action = a.DeductionWithdraw },
		"projection":       func(i *a.Intent) { i.PermissionOnly = false },
		"submitted fields": func(i *a.Intent) { i.Fields = []string{a.EmployerAmountField} },
		"mixed target":     func(i *a.Intent) { i.PayrollOriginTarget = &target },
		"mixed original":   func(i *a.Intent) { i.PayrollOrigin = &a.PayrollOriginFact{Target: target} },
		"missing form":     func(i *a.Intent) { i.BenefitCostForm = nil },
		"command":          func(i *a.Intent) { i.Kind = "benefit-cost-command-entry" },
		"original":         func(i *a.Intent) { i.Kind = "benefit-cost-read" },
		"personal":         func(i *a.Intent) { i.Kind = "payroll-origin-access" },
		"payroll":          func(i *a.Intent) { i.Kind = "payroll-deduction-read" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := a.SnapshotPayrollIntent(in)
			change(&changed)
			check(t, changed, false)
			if *in.BenefitCostForm != (a.BenefitCostFormTarget{Target: target, Purpose: a.PersonalDeduction}) {
				t.Fatal("form fact changed through snapshot")
			}
		})
	}
}
