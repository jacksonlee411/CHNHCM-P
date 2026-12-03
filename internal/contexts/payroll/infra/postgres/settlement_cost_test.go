package postgres

import (
	"testing"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestContributionCostFollowsSealedGrossPayer(t *testing.T) {
	const assignment = "bearing-post"
	old := &p.MemberBasis{Group: p.Group{GroupInput: p.GroupInput{Employer: "A"}}, Processing: &p.Definition{}}
	old.Processing.Rule = d.GrossBeforeAllowance
	current := &p.MemberBasis{Group: p.Group{GroupInput: p.GroupInput{Employer: "B"}}}
	prior := p.Settlement{Net: []p.ItemBalance{{Assignment: assignment, Payer: "A", Item: "NET", Cents: 800000}}}
	v := p.Settlement{
		Tax:          p.StatutoryBasis{Assignment: assignment},
		Contribution: p.StatutoryBasis{Assignment: assignment, Employer: 20000},
		Trials: []p.Trial{{Assignment: assignment, Lines: []p.Line{
			{Member: old, Allowance: &p.AllowanceBasis{}, ResultItem: "ALLOWANCE", Exact: "100"},
			{Member: current, ResultItem: "BASIC", Exact: "8000"},
		}}},
	}
	if err := completeBalances(&v, &prior); err != nil {
		t.Fatal(err)
	}
	if len(v.Net) != 2 || v.Net[0].Payer != "A" || v.Net[0].Cents != 0 || v.Net[1].Payer != "B" || v.Net[1].Cents != 800000 {
		t.Fatalf("unexpected sealed balances: %+v", v.Net)
	}
	if got := contributionCostPayer(v); got != "B" {
		t.Fatalf("employer contribution payer = %q, want B", got)
	}
}
