package application

import (
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleEntryAndDefinitionReadCheckDistinctScopes(t *testing.T) {
	instance, enterprise, definition := f.NewID(), f.NewID(), f.NewID()
	left := a.PayrollAttribution{Payer: f.NewID(), Definition: definition, Group: f.NewID()}
	right := a.PayrollAttribution{Payer: f.NewID(), Definition: definition, Group: f.NewID()}
	fields := []string{a.PayrollRuleField}
	leftRead := grantPayrollAttribution(instance, left, a.PayrollRuleRead, fields, nil)
	rightRead := grantPayrollAttribution(instance, right, a.PayrollRuleRead, fields, nil)
	write := grantPayrollAttribution(instance, left, a.PayrollRuleMaintain, nil, fields)
	amount := grantPayrollAttribution(instance, left, "payroll.read", []string{"amount"}, nil)
	entry := a.Intent{Kind: "payroll-rule-entry", Action: a.PayrollRuleRead, EnterpriseID: enterprise, PermissionOnly: true}
	if got := DecidePayrollAccess([]a.Grant{leftRead}, instance, enterprise, entry); !got.Allowed || len(got.ReadFields)+len(got.WriteFields) != 0 {
		t.Fatalf("rule reader could not navigate without object facts: %+v", got)
	}
	if DecidePayrollAccess([]a.Grant{write, amount}, instance, enterprise, entry).Allowed {
		t.Fatal("maintenance or wage reading opened rule navigation")
	}
	definitionTarget := a.PayrollRuleDefinitionTarget{InstanceID: instance, EnterpriseID: enterprise, DefinitionID: definition,
		BusinessAt: "2027-04-16", Spans: []a.PayrollRuleSpan{
			{Group: left, Period: f.Period{From: "2027-04-01"}},
			{Group: right, Period: f.Period{From: "2027-04-16"}},
		}}
	definitionRead := entry
	definitionRead.Kind, definitionRead.PayrollRuleDefinition = "payroll-rule-definition-read", &definitionTarget
	if DecidePayrollAccess([]a.Grant{leftRead}, instance, enterprise, definitionRead).Allowed {
		t.Fatal("read without the other payer's group opened an actual definition")
	}
	both := []a.Grant{leftRead, rightRead}
	if got := DecidePayrollAccess(both, instance, enterprise, definitionRead); !got.Allowed || len(got.ReadFields)+len(got.WriteFields) != 0 {
		t.Fatalf("definition should return only an allow decision: %+v", got)
	}
	entry.PayrollRuleDefinition = &definitionTarget
	if DecidePayrollAccess(both, instance, enterprise, entry).Allowed {
		t.Fatal("navigation accepted an object fact")
	}
	definitionTarget.Spans = append(definitionTarget.Spans, definitionTarget.Spans[0])
	if DecidePayrollAccess(both, instance, enterprise, definitionRead).Allowed {
		t.Fatal("definition accepted two live spans of the same stable group")
	}
	definitionTarget.Spans = nil
	if DecidePayrollAccess(both, instance, enterprise, definitionRead).Allowed {
		t.Fatal("an absent definition range was treated as authorized")
	}
}

func TestPayrollRuleCreatePreviewRequiresReadAndMaintainAcrossRealSegments(t *testing.T) {
	instance, enterprise, definition, group := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	first := a.PayrollAttribution{Payer: f.NewID(), Definition: definition, Group: group}
	second := a.PayrollAttribution{Payer: f.NewID(), Definition: definition, Group: group}
	fields := []string{a.PayrollRuleField}
	read := func(p a.PayrollAttribution) a.Grant {
		return grantPayrollAttribution(instance, p, a.PayrollRuleRead, fields, nil)
	}
	write := func(p a.PayrollAttribution) a.Grant {
		return grantPayrollAttribution(instance, p, a.PayrollRuleMaintain, nil, fields)
	}
	target := a.PayrollRuleCreateTarget{InstanceID: instance, EnterpriseID: enterprise, DefinitionID: definition, Effective: f.Period{From: "2027-04-01"},
		Spans: []a.PayrollRuleSpan{
			{Group: second, Period: f.Period{From: "2027-04-16"}},
			{Group: first, Period: f.Period{From: "2027-04-01", Until: "2027-04-16"}},
		}}
	in := a.Intent{Kind: "payroll-rule-create-preview", Action: a.PayrollRuleMaintain, EnterpriseID: enterprise,
		PermissionOnly: true, Fields: fields, PayrollRuleCreate: &target}
	for _, grants := range [][]a.Grant{{read(first), write(first)}, {read(first), write(first), read(second)}, {read(first), write(first), write(second)}} {
		if DecidePayrollAccess(grants, instance, enterprise, in).Allowed {
			t.Fatal("preview omitted a required read or maintenance right after the payer changed")
		}
	}
	full := []a.Grant{read(first), write(first), read(second), write(second)}
	if got := DecidePayrollAccess(full, instance, enterprise, in); !got.Allowed || len(got.ReadFields)+len(got.WriteFields) != 0 {
		t.Fatalf("adjacent same-group segments should return an allow decision only: %+v", got)
	}
	old := a.SnapshotPayrollIntent(in)
	target.Spans[0].Period.From = "2027-04-15"
	if DecidePayrollAccess(full, instance, enterprise, in).Allowed || !DecidePayrollAccess(full, instance, enterprise, old).Allowed {
		t.Fatal("overlapping segments must be rejected without changing the guard snapshot")
	}
	target.Spans[0].Period.From = "2027-04-16"
	target.Effective.Until = "2027-05-01"
	if DecidePayrollAccess(full, instance, enterprise, in).Allowed {
		t.Fatal("an open segment exceeded the proposed finite interval")
	}
	target.Effective.Until = ""
	foreign := second
	foreign.Definition = f.NewID()
	target.Spans[0].Group = foreign
	if DecidePayrollAccess(append(slices.Clone(full), read(foreign), write(foreign)), instance, enterprise, in).Allowed {
		t.Fatal("authorization on a foreign definition allowed it into the preview")
	}
}
