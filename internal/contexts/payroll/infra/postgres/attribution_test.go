package postgres

import (
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"context"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestLegacyAttributionNeedsEveryActiveDayAndShare(t *testing.T) {
	month := monthPeriod("2027-04")
	paid := f.Period{From: "2027-04-21", Until: month.Until}
	line := func(group, percent string) p.Line {
		return p.Line{Period: paid, Member: &p.MemberBasis{Membership: "member-rev", Group: p.Group{GroupInput: p.GroupInput{ID: group, Definition: "definition", Employer: "payer"}, Revision: "group-rev"}, Processing: &p.Definition{Revision: "definition-rev"}, Percent: percent}}
	}
	first, second := line("main", "60"), line("side", "40")
	if got := reconstructLegacySegments([]p.Line{first, second}, month); len(got) != 0 {
		t.Fatal("不能用起薪后的工资行补齐全月在岗归属")
	}
	if got := reconstructLegacySegments([]p.Line{first, first}, paid); len(got) != 0 {
		t.Fatal("两个项目的同一份额不能补足分摊")
	}
	if got := reconstructLegacySegments([]p.Line{first, first, second}, paid); len(got) != 2 {
		t.Fatal("任职从21日起生效，两份完整的原分摊应可还原", got)
	}
	first.Member.Processing = nil
	first.Member.Group.DefinitionRevision = "group-adopted-definition"
	parts := reconstructLegacySegments([]p.Line{first, second}, paid)
	if len(parts) != 2 || parts[0].DefinitionRevision != first.Member.Group.DefinitionRevision {
		t.Fatal("较早的按组试算应使用组上保存的工资定义修订", parts)
	}
}

func TestSettlementComparisonAcrossAttributionVersions(t *testing.T) {
	trial := p.Trial{Assignment: "post", Lines: []p.Line{{Amount: "8000", Revision: "award"}}}
	old := p.Settlement{Trials: []p.Trial{trial}}
	trial.Attributions = []p.AttributionSegment{{Group: "main", GroupRevision: "1"}}
	current := p.Settlement{Trials: []p.Trial{trial}}
	if !sameSettlementInputs(old, current) || !sameSettlementInputs(current, old) {
		t.Fatal("旧候选和已封存原件应当兼容新增证据字段")
	}
	trial.Attributions = []p.AttributionSegment{{Group: "side", GroupRevision: "2"}}
	changed := p.Settlement{Trials: []p.Trial{trial}}
	if sameSettlementInputs(current, changed) {
		t.Fatal("新版候选应核对无金额段的归属变化")
	}
	trial.Lines = []p.Line{{Amount: "8000", Revision: "new-award"}}
	if sameSettlementInputs(old, p.Settlement{Trials: []p.Trial{trial}}) {
		t.Fatal("等额的新来源修订仍是变化")
	}
}

type bonusTerms321 struct{ st.PayAssignments }

func (bonusTerms321) OriginalPayPeriods(_ context.Context, _, source string, span f.Period) ([]f.Period, error) {
	span.Until = source
	return []f.Period{span}, nil
}

func TestSeparateBonusCoverage321(t *testing.T) {
	store := &Store{Assignments: bonusTerms321{}}
	first := p.Line{Period: dayPeriod("2027-04-10"), Bonus: &p.BonusBasis{ID: "first"}}
	last := p.Line{Period: dayPeriod("2027-04-25"), Bonus: &p.BonusBasis{ID: "last"}}
	candidate := func(until string, bonus bool) p.Settlement {
		trial := p.Trial{TrialRef: p.TrialRef{Month: "2027-04"}, Assignment: "side", AssignmentSource: until, Lines: []p.Line{last, first, first, {Period: monthPeriod("2027-04")}}}
		return p.Settlement{BonusOnly: bonus, Trials: []p.Trial{trial}}
	}
	for _, test := range []struct {
		until       string
		bonus, want bool
	}{
		{"2027-04-26", true, true}, {"2027-04-25", true, false}, {"2027-04-26", false, false}, {"", true, false},
	} {
		left, right := candidate("2027-05-01", test.bonus), candidate(test.until, test.bonus)
		if got, err := store.sameSettlementBasis(t.Context(), left, right); err != nil || got != test.want {
			t.Fatal(test, got, err)
		}
		if left.Trials[0].AssignmentSource != "2027-05-01" || right.Trials[0].AssignmentSource != test.until {
			t.Fatal("核对时改写任期原版")
		}
		right.Trials[0].Lines[1].Revision = "corrected"
		if got, err := store.sameSettlementBasis(t.Context(), left, right); err != nil || got {
			t.Fatal("不得忽略奖金修订", got, err)
		}
	}
}
