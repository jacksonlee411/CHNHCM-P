package postgres

import (
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleCreatePreviewRechecksOnlyUsedDutiesAtCommit(t *testing.T) {
	instance, enterprise, definition, group := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	first := access.PayrollAttribution{Payer: foundation.NewID(), Definition: definition, Group: group}
	second := access.PayrollAttribution{Payer: foundation.NewID(), Definition: definition, Group: group}
	target := access.PayrollRuleCreateTarget{InstanceID: instance, EnterpriseID: enterprise, DefinitionID: definition,
		Effective: foundation.Period{From: "2027-04-01"}, Spans: []access.PayrollRuleSpan{
			{Group: first, Period: foundation.Period{From: "2027-04-01", Until: "2027-04-16"}},
			{Group: second, Period: foundation.Period{From: "2027-04-16"}},
		}}
	grant := func(at access.PayrollAttribution, action string, read, write []string) access.Grant {
		return access.Grant{Action: action, ScopeKind: "payroll_attribution", ScopeID: instance, ReadFields: read, WriteFields: write,
			Attribution: &access.PayrollScope{Payer: access.ScopeValue{ID: at.Payer}, Definition: access.ScopeValue{ID: at.Definition},
				Groups: []access.ScopeValue{{ID: at.Group}}}}
	}
	for _, tc := range []struct {
		name    string
		expires int
		deny    bool
	}{
		{"later segment read expires", 2, true},
		{"later segment maintenance expires", 3, true},
		{"unrelated wage read expires", 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := []string{access.PayrollRuleField}
			g := &guard{p: access.Principal{InstanceID: instance}, sourceEnterprise: enterprise, windows: []timedGrant{
				{permission: grant(first, access.PayrollRuleRead, fields, nil)},
				{permission: grant(first, access.PayrollRuleMaintain, nil, fields)},
				{permission: grant(second, access.PayrollRuleRead, fields, nil)},
				{permission: grant(second, access.PayrollRuleMaintain, nil, fields)},
				{permission: grant(second, "payroll.read", []string{"amount"}, nil)},
			}}
			start := time.Now()
			end := start.Add(time.Hour)
			g.windows[tc.expires].until = end
			g.selectAt(start)
			allowed, err := access.PayrollRuleCreatePreviewAccess(t.Context(), g, target)
			if err != nil || !allowed {
				t.Fatalf("both real segments must be covered initially: %v, %v", allowed, err)
			}
			g.selectAt(end)
			g.changedWindow = true
			if err := g.ValidateUse(); (err != nil) != tc.deny {
				t.Fatalf("commit-time authorization expected denial %v, got %v", tc.deny, err)
			}
		})
	}
}
