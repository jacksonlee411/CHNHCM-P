package postgres

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestRetainedPayrollAmounts(t *testing.T) {
	var plan proposalState
	plan.Gross, plan.Personal, plan.ContributionAssignment = 2000000, 167000, "main"
	cost := func(cents int64) p.Line { return p.Line{Benefit: &p.BenefitDeduction{Cents: cents}} }
	plan.Original = []p.Trial{
		{Assignment: "main", Lines: []p.Line{{}, cost(9000)}},
		{Assignment: "other", Lines: []p.Line{cost(3000)}},
	}
	head := p.Settlement{GrossCents: 2000000, NetCents: 1792650,
		Contribution: p.StatutoryBasis{Assignment: "main", Amount: 155000}, Tax: p.StatutoryBasis{Amount: 40350}}
	if !plan.matchesSealedAmounts(&head) {
		t.Fatal("个人参缴和两岗福利扣费相符时应能沿用原工资")
	}
	for name, change := range map[string]func(*p.Settlement){
		"错用合计": func(v *p.Settlement) { v.Contribution.Amount = 167000 },
		"实扣":   func(v *p.Settlement) { v.Contribution.Amount++ },
		"参缴岗":  func(v *p.Settlement) { v.Contribution.Assignment = "other" },
		"应发":   func(v *p.Settlement) { v.GrossCents++ },
		"税额":   func(v *p.Settlement) { v.Tax.Amount++ },
		"实发":   func(v *p.Settlement) { v.NetCents++ },
	} {
		wrong := head
		change(&wrong)
		if plan.matchesSealedAmounts(&wrong) {
			t.Error("错误沿用", name)
		}
	}
	for _, amount := range []int64{-1, 0, 2999, 158001} {
		plan.Original[1].Lines[0] = cost(amount)
		if plan.matchesSealedAmounts(&head) {
			t.Error("福利扣费原件不符", amount)
		}
	}
}
