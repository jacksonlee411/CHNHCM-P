package postgres

import (
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPartialInputCorrectionRetainsOnlySameInstance129(t *testing.T) {
	var original onceInputRecord
	original.Directive, original.OverrideTarget = "OVERRIDE", "ordinary-a"
	original.Target = p.OnceInputTarget{Assignment: f.NewID(), Calendar: f.NewID(), Period: f.NewID(), Element: f.NewID(), BusinessAt: "2027-04-10"}
	original.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	original.scope = []onceInputAttribution{{Period: original.window, PayrollAttribution: a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}}}
	original.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "8"}
	src := inputCorrectionSource{original, projectOnceInput(original.OnceInput, []string{"inputTarget", "inputOperation", "quantity"})}
	next := original
	next.Value = &p.OnceInputValue{Units: "9"}
	data, err := src.correctionData(next)
	if err != nil || data.Value == nil || *data.Value != (p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "9"}) {
		t.Fatal("原实例只改数量", data.Value, err)
	}
	if original.Value.Units != "8" || next.Value.Rate != "" || next.Value.Unit != "" {
		t.Fatal("保留的值不得改写原版或回填提交体")
	}
	for name, change := range map[string]func(*onceInputRecord){
		"已换实例": func(r *onceInputRecord) { r.OverrideTarget = "ordinary-b" },
		"未解目标": func(r *onceInputRecord) { r.OverrideTarget = "" },
		"改变区间": func(r *onceInputRecord) { r.window.Until = "2027-04-16" },
		"换任职":  func(r *onceInputRecord) { r.Target.Assignment = f.NewID() },
		"猜填原值": func(r *onceInputRecord) { r.Value = original.Value },
	} {
		candidate := next
		change(&candidate)
		if _, err := src.correctionData(candidate); err == nil {
			t.Errorf("%s 不得沿用隐藏单价和单位", name)
		}
	}
}

func TestPartialInputCorrectionChecksInteriorCoverage129(t *testing.T) {
	var full onceInputRecord
	full.Directive, full.OverrideTarget = "OVERRIDE", "ordinary-a"
	full.Target = p.OnceInputTarget{Assignment: f.NewID(), Calendar: f.NewID(), Period: f.NewID(), Element: f.NewID(), BusinessAt: "2027-04-05"}
	full.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	full.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "8"}
	group := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	span := func(from, until string) onceInputAttribution {
		return onceInputAttribution{Period: f.Period{From: from, Until: until}, PayrollAttribution: group}
	}
	full.scope = []onceInputAttribution{span(full.window.From, full.window.Until)}
	split := full
	split.scope = []onceInputAttribution{span(full.window.From, "2027-04-10"), span("2027-04-10", "2027-04-20"), span("2027-04-20", full.window.Until)}
	gap := full
	gap.scope = []onceInputAttribution{split.scope[0], split.scope[2]}
	moved := split
	moved.scope = slices.Clone(split.scope)
	moved.scope[1].Payer = f.NewID()
	check := func(prior, next onceInputRecord, allowed bool) {
		t.Helper()
		src := inputCorrectionSource{prior, projectOnceInput(prior.OnceInput, []string{"inputTarget", "inputOperation", "quantity"})}
		next.Value = &p.OnceInputValue{Units: "9"}
		_, err := src.correctionData(next)
		next.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "9"}
		fields := changedOnceInputFields(&prior, next)
		want := []string{"quantity"}
		if !allowed {
			want = []string{"inputTarget", "quantity"}
		}
		if (err == nil) != allowed || !slices.Equal(fields, want) {
			t.Fatal("仅实际归属未变时允许保留原值", prior.scope, next.scope, err, fields)
		}
	}
	check(gap, full, false)
	check(full, gap, false)
	check(full, moved, false)
	check(full, split, true)
	check(split, full, true)
}
