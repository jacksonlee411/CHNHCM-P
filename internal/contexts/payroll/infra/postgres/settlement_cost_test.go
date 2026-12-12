package postgres

import (
	"bytes"
	"encoding/json"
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

func TestOverrideContributionPayer321(t *testing.T) {
	const assignment = "bearing-post"
	// The trial reader resolves the replaced allowance revision from the
	// original eligibility and input. It is never a response field.
	var original p.CalculationOriginal
	if err := json.Unmarshal([]byte(`{"inputRevision":"manual","overriddenAllowance":"allowance-revision"}`), &original); err != nil {
		t.Fatal(err)
	}
	if raw, err := json.Marshal(original); err != nil || bytes.Contains(raw, []byte("allowance-revision")) {
		t.Fatal("原用途证据不得进入响应", string(raw), err)
	}
	before := &p.MemberBasis{Group: p.Group{GroupInput: p.GroupInput{Employer: "A"}}, Processing: &p.Definition{Rule: d.GrossBeforeAllowance}}
	after := &p.MemberBasis{Group: p.Group{GroupInput: p.GroupInput{Employer: "B"}}}
	trial := p.Trial{Assignment: assignment, Lines: []p.Line{
		{Member: before, Calculation: &original, ResultItem: "FIRST", Exact: "250"},
		{Member: after, ResultItem: "WAGE", Exact: "10000"},
	}}
	v := p.Settlement{Tax: p.StatutoryBasis{Assignment: assignment}, Contribution: p.StatutoryBasis{Assignment: assignment, Employer: 20000}, Trials: []p.Trial{trial}}
	if got := contributionCostPayer(v); got != "B" {
		t.Error("参缴成本应归实际毛薪付款主体", got)
	}
	if err := completeBalances(&v, &p.Settlement{}); err != nil || v.GrossCents != 1000000 || len(v.Net) != 1 || v.Net[0].Payer != "B" {
		t.Error("汇总后的覆盖不应另起付款主体", err, v.GrossCents, v.Net)
	}
	before.Processing.Rule = d.Rule
	if !includedInGross(trial.Lines[0]) {
		t.Fatal("换回先算津贴应计入")
	}
}
