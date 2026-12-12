package postgres

import (
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestCalculationMeaningfulChanges321(t *testing.T) {
	build := func() p.CalculationProgram {
		return p.CalculationProgram{CalculationProgramData: p.CalculationProgramData{
			From: "2027-04-01",
			Elements: []p.CalculationElement{
				{ID: "a", Months: []int{2, 1}, Amount: "100.00"},
				{ID: "b", Bands: []p.CalculationBand{{From: "0.0", Until: "5", Rate: "7.10"}, {From: "5", Rate: "8"}}},
				{ID: "c", Bases: []p.CalculationReference{{Element: "b", Scope: "COVERED"}, {Element: "a", Scope: "FULL_PERIOD"}}},
			},
			Rounding: []p.CalculationRounding{{ID: "z", Places: 2}, {ID: "a", Places: 4}},
		}}
	}
	original := build()
	equivalent := build()
	slices.Reverse(equivalent.Elements[0].Months)
	equivalent.Elements[0].Amount = "100"
	equivalent.Elements[1].Bands[0].Rate = "7.1"
	equivalent.Elements[1].Months = []int{}
	slices.Reverse(equivalent.Elements[2].Bases)
	slices.Reverse(equivalent.Rounding)
	if fields := calculationChanges(&original, equivalent); len(fields) != 0 {
		t.Fatal("等价变化", fields)
	}
	if original.Elements[0].Months[0] != 2 || original.Elements[2].Bases[0].Element != "b" || original.Rounding[0].ID != "z" || original.Elements[1].Bands[0].Rate != "7.10" {
		t.Fatal("比较改变了命令或原件", original)
	}
	for label, alter := range map[string]func(p.CalculationProgram){
		"业务次序": func(v p.CalculationProgram) { v.Elements[0], v.Elements[1] = v.Elements[1], v.Elements[0] },
		"基数范围": func(v p.CalculationProgram) { v.Elements[2].Bases[0].Scope = "FULL_PERIOD" },
		"分档":   func(v p.CalculationProgram) { v.Elements[1].Bands[0].Until = "6"; v.Elements[1].Bands[1].From = "6" },
		"精度":   func(v p.CalculationProgram) { v.Rounding[0].Places = 3 },
		"月份":   func(v p.CalculationProgram) { v.Elements[0].Months[0] = 3 },
		"未设和零": func(v p.CalculationProgram) { v.Elements[0].Minimum = "0" },
	} {
		changed := build()
		alter(changed)
		if len(calculationChanges(&original, changed)) == 0 {
			t.Error("未识别", label)
		}
	}
}
