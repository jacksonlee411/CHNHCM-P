package postgres

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestCompareAwardAcrossCalculationChange(t *testing.T) {
	member := &p.MemberBasis{
		Calendar: p.MemberCalendar{Calendar: p.Calendar{ID: "calendar"}},
		Group:    p.Group{GroupInput: p.GroupInput{ID: "group", Employer: "payer"}}, Percent: "100",
	}
	basic := p.Line{Award: "award", Member: member, Period: f.Period{From: "2027-04-01", Until: "2027-05-01"},
		OriginalLine: 1, ResultItem: "BASIC", DisplayAmount: "8000.00"}
	deduction := basic
	deduction.OriginalLine, deduction.ResultItem, deduction.DisplayAmount = 2, "ABSENCE", "-100.00"
	deduction.Time = &p.TimeBasis{Kind: "absence"}
	changed := basic
	changed.OriginalLine, changed.ResultItem, changed.DisplayAmount = 2, "CONFIGURED", "8100.00"
	changed.Calculation = &p.CalculationOriginal{Instance: adoptedInstance(basic.Award)}
	moved := deduction
	moved.OriginalLine = 1
	before := p.Trial{PeriodID: "april", Assignment: "post", Lines: []p.Line{basic, deduction}}
	current := p.Trial{PeriodID: "april", Assignment: "post", Lines: []p.Line{moved, changed}}
	rows := compareOriginalTrials(before, current).Rows
	if len(rows) != 2 || rows[0].Change != "PAIRED" || rows[0].Difference != "100.00" || rows[0].Current.OriginalLine != 2 ||
		rows[1].Change != "PAIRED" || rows[1].Difference != "0.00" || rows[1].Current.OriginalLine != 1 {
		t.Fatalf("同一核定的基本工资和缺勤扣减应分别对应，得到 %+v", rows)
	}
	for _, missing := range []bool{false, true} {
		left := basic
		right := basic
		if missing {
			left.Award, right.Award = "", ""
		} else {
			right.Award = "other"
		}
		before.Lines, current.Lines = []p.Line{left}, []p.Line{right}
		diff := compareOriginalTrials(before, current).Rows
		if len(diff) != 2 || missing && (diff[0].Change != "UNMATCHED" || diff[1].Change != "UNMATCHED") ||
			!missing && (diff[0].Change != "REMOVED" || diff[1].Change != "ADDED") {
			t.Fatalf("不同或缺少核定号时不按金额和日期配对，得到 %+v", diff)
		}
	}
}
