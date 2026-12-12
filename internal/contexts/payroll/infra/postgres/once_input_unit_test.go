package postgres

import (
	"testing"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestInputUnitBoundary321(t *testing.T) {
	for _, method := range []string{"FIXED", "ADOPTED_AMOUNT", "PERCENTAGE"} {
		day := p.CalculationElement{ID: "a", Method: method, Unit: "DAY"}
		other := day
		other.Unit = "HOUR"
		if !sameCalculationElement(day, other) {
			t.Fatal("只改手工单位拆开了普通实例", method)
		}
		left := p.CalculationProgram{CalculationProgramData: p.CalculationProgramData{Elements: []p.CalculationElement{day}}}
		right := p.CalculationProgram{CalculationProgramData: p.CalculationProgramData{Elements: []p.CalculationElement{other}}}
		if len(calculationChanges(&left, right)) == 0 {
			t.Fatal("规则更正应识别单位变化", method)
		}
	}
	for _, kind := range []string{"attendance", "absence"} {
		for _, method := range []string{"PER_UNIT", "BANDED"} {
			item := p.CalculationElement{ID: "a", Method: method, Unit: "DAY", Proration: "NONE", QuantityKind: kind}
			if method == "PER_UNIT" {
				item.Rate = "25.50"
			} else {
				item.Bands = []p.CalculationBand{{From: "0", Rate: "25.50"}}
			}
			if _, err := compileCalculationElement(item, nil); err != nil {
				t.Fatal(method, kind, err)
			}
			for _, unit := range []string{"", " ", "HOUR", "天"} {
				item.Unit = unit
				if _, err := compileCalculationElement(item, nil); err == nil {
					t.Error("确认量单位应为 DAY", method, kind, unit)
				}
			}
		}
	}
	for _, name := range []string{"DAY", "天", " HOUR ", "hour", "Hour"} {
		data := p.OnceInputData{Directive: "ADD", Value: &p.OnceInputValue{Unit: name, Rate: "25.50", Units: "8"}}
		if v, err := onceInputValue(data, name); err != nil || v.RatString() != "204" {
			t.Fatal("应按原值逐字匹配", name, err)
		}
		if _, err := onceInputValue(data, "HOUR"); err == nil {
			t.Error("未授权转换或自动修剪", name)
		}
	}
	// Synthetic historical record only. No empty-unit write is permitted.
	for _, blank := range []string{" ", "\t", "　"} {
		data := p.OnceInputData{Directive: "OVERRIDE", Value: &p.OnceInputValue{Unit: blank, Rate: "25.50", Units: "8"}}
		if v, err := d.OverrideInput.Value(d.InputValue(*data.Value), blank); err != nil || v.RatString() != "204" {
			t.Fatal("按合成原版重算", err)
		}
		if _, err := onceInputValue(data, blank); err == nil || availableInputUnit(blank) != "" {
			t.Fatal("空白单位不得参与新算或候选")
		}
		if v, err := onceInputValue(p.OnceInputData{Directive: "ADD", Value: &p.OnceInputValue{Amount: "100"}}, blank); err != nil || v.RatString() != "100" {
			t.Fatal("纯金额不依赖手工单位")
		}
	}
}
