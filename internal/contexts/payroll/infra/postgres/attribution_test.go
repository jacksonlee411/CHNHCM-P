package postgres

import (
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
