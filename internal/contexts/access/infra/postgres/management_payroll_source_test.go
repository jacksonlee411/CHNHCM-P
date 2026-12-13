package postgres

import (
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollSourceAssignmentLabelDoesNotUsePayrollMembership(t *testing.T) {
	id := foundation.NewID()
	m := &manager{targets: []access.Target{
		{Kind: "payroll_member", ID: id, Code: "77 号任职", Name: "计薪归属原依据"},
		{Kind: access.PayrollSourceScope, ID: id, Code: "S01", Name: "陈宁 · 主岗 0"},
	}}
	if got := m.scopeLabel(access.Definition{TargetKind: access.PayrollSourceScope, TargetID: id}); got != "S01 陈宁 · 主岗 0" {
		t.Fatal("source binding borrowed the payroll membership label", got)
	}
}
