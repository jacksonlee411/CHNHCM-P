package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func incomeTestTrial(post string, amounts ...string) p.Trial {
	var member p.MemberBasis
	member.Group.Employer = "T1"
	t := p.Trial{Assignment: post}
	for _, amount := range amounts {
		t.Lines = append(t.Lines, p.Line{Member: &member, ResultItem: "SAL", Exact: amount, Calculation: &p.CalculationOriginal{Element: "SAL"}})
	}
	return t
}
func TestIssueBalancesByIssueAndPayee(t *testing.T) {
	run := func(prior p.Settlement, tax, personal int64, ts ...p.Trial) p.Settlement {
		t.Helper()
		var b issueBasis
		for _, trial := range ts {
			if err := sumIssue(&b, trial, make([]incomeSource, len(trial.Lines))); err != nil {
				t.Fatal(err)
			}
		}
		v := p.Settlement{Tax: p.StatutoryBasis{Assignment: "J1", Amount: tax}, Contribution: p.StatutoryBasis{Assignment: "J1", Amount: personal}}
		if err := issueBalances(&v, b, prior); err != nil {
			t.Fatal(err)
		}
		return v
	}
	empty := p.Settlement{}
	first := run(empty, 40350, 155000, incomeTestTrial("J1", "12000"), incomeTestTrial("J2", "8000"))
	next := run(first, 57550, 155000, incomeTestTrial("J1", "2000"))
	if first.NetCents != 1804650 || next.GrossDelta != 200000 || next.NetDelta != 182800 || next.NetCents != 1987450 || len(next.Net) != 2 ||
		next.Net[0].Cents != 1187450 || next.Net[1].Cents != 800000 || next.Net[1].Delta != 0 {
		t.Fatal(first, next)
	}
	together := run(empty, 0, 0, incomeTestTrial("J1", "1.235", "1.235"))
	one := run(empty, 0, 0, incomeTestTrial("J1", "1.235"))
	two := run(one, 0, 0, incomeTestTrial("J1", "1.235"))
	if together.NetCents != 247 || one.NetCents != 124 || two.NetCents != 248 || two.NetDelta != 124 {
		t.Fatal(together, one, two)
	}
}
func TestRegularDecisionRejectsWithoutAmounts(t *testing.T) {
	decision := p.CalculationDecision{Period: f.Period{From: "2025-08-01"}, Outcome: "INELIGIBLE", Element: f.NewID(), ProgramRevision: f.NewID(), CalendarRevision: f.NewID(), Group: f.NewID()}
	old := p.Trial{CalculationDecisions: []p.CalculationDecision{decision}}
	if !supportedDecisions(old) {
		t.Fatal("ordinary exclusion")
	}
	for _, v := range []string{"ZERO", "STOPPED", "OVERRIDDEN", "CALENDAR_EXCLUDED", "GENERATION_EXCLUDED", "unknown", "INELIGIBLE"} {
		decision.Outcome = v
		decision.AdoptedAmountAffected = v == "INELIGIBLE"
		cur := p.Trial{CalculationDecisions: []p.CalculationDecision{decision}}
		if supportedDecisions(cur) || sameCarriedTrial(cur, old) {
			t.Fatal(v)
		}
	}
}
