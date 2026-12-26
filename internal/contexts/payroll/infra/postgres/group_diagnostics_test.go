package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"encoding/json"
	"strings"
	"testing"
)

func TestGroupStepsDoNotEcho333(t *testing.T) {
	const hidden = "原始备注2025-07-01314159"
	v := &p.GroupOutcome{State: "CALCULATED", Amounts: &p.GroupAmounts{Gross: 314159}, Issue: hidden, Member: hidden,
		Trials: []p.Trial{{CalculationDigest: hidden, Assignment: hidden}}, Proposal: hidden, Assessment: hidden, Contribution: hidden}
	check := func(n int) {
		t.Helper()
		steps := groupSteps(v)
		b, e := json.Marshal(steps)
		if e != nil || len(steps) != n || strings.ContainsAny(string(b), "0123456789") || strings.Contains(string(b), "原始备注") {
			t.Fatal("脱敏步骤泄漏或内容不符")
		}
	}
	check(5)
	v.Amounts = nil
	check(0)
	v.State = "INCOMPLETE"
	for _, k := range []string{"ROSTER", "PREVIOUS", "WAGE", "INCOME", "CONTRIBUTION", "TAX"} {
		v.IssueKind = k
		check(1)
	}
	v.IssueKind = hidden
	check(0)
}
