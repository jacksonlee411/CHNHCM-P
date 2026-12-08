package application

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"testing"
	"time"
)

func TestPayrollSettlementPublication(t *testing.T) {
	for _, action := range []string{"payroll.seal", "payroll.publish"} {
		role := access.Definition{Actions: []string{action}}
		for _, tc := range []struct {
			scope       string
			read, write []string
			allowed     bool
		}{
			{"enterprise", []string{"amount"}, nil, true},
			{"payroll_attribution", []string{"amount"}, nil, true},
			{"payroll_member", []string{"amount"}, nil, false},
			{"payroll_group", []string{"amount"}, nil, false},
			{"payroll_attribution", nil, nil, false},
			{"payroll_attribution", []string{"amount", "name"}, nil, false},
			{"payroll_attribution", []string{"amount"}, []string{"amount"}, false},
		} {
			if got := ValidPublication(role, access.Definition{TargetKind: tc.scope}, access.Definition{Read: tc.read, Write: tc.write}); got != tc.allowed {
				t.Errorf("%s %s read=%v write=%v: got %t", action, tc.scope, tc.read, tc.write, got)
			}
		}
	}
}

func TestManagementCeilingCompletePermission(t *testing.T) {
	now := time.Now().UTC()
	until := now.Add(24 * time.Hour)
	late := until.Add(time.Second)
	c := ManagementCeiling{ManagementLimit: access.ManagementLimit{Owner: "A", MaxProxyDays: 1, Until: &until}, TargetKind: "bu", TargetID: "A", Actions: []string{"department.record.correct"}, Read: []string{"code", "name"}, Write: []string{"name"}}
	base := PermissionTerms{Owner: "A", Purpose: "department", Source: "proxy", Actions: []string{"department.record.correct"}, TargetKind: "bu", TargetID: "A", Read: []string{"name"}, Write: []string{"name"}, From: &now, Until: &until}
	if !c.Covers(base) {
		t.Fatal("complete permission rejected")
	}
	for name, change := range map[string]func(*PermissionTerms){
		"other account owner": func(p *PermissionTerms) { p.Owner = "B" }, "other object": func(p *PermissionTerms) { p.TargetID = "B" },
		"wrong purpose": func(p *PermissionTerms) { p.Purpose = "staffingquota" }, "extra action": func(p *PermissionTerms) { p.Actions = append(p.Actions, "department.create") },
		"unavailable field": func(p *PermissionTerms) { p.Write = append(p.Write, "parentDepartmentId") },
		"longer proxy":      func(p *PermissionTerms) { p.Until = &late }, "unlimited proxy": func(p *PermissionTerms) { p.Until = nil },
		"unlimited duty from finite mandate": func(p *PermissionTerms) { p.Source = "duty"; p.Until = nil },
	} {
		t.Run(name, func(t *testing.T) {
			p := base
			change(&p)
			if c.Covers(p) {
				t.Fatal("ceiling expanded")
			}
		})
	}
}
