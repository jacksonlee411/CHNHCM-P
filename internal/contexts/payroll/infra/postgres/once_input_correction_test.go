package postgres

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPartialInputCorrectionRetainsOnlySameInstance129(t *testing.T) {
	var original onceInputRecord
	original.Directive, original.OverrideTarget = "OVERRIDE", "ordinary-a"
	original.Target = p.OnceInputTarget{Assignment: f.NewID(), Calendar: f.NewID(), Period: f.NewID(), Element: f.NewID(), BusinessAt: "2027-04-10"}
	original.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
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
