package postgres

import (
	"errors"
	"math/big"
	"slices"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestConfiguredEligibilityUsesExactPublishedBasicAward(t *testing.T) {
	month := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	covered := f.Period{From: "2027-04-16", Until: "2027-05-01"}
	component, basic, allowance := f.NewID(), f.NewID(), f.NewID()
	work := configuredTrial{publishedSources: map[string][]c.PeriodDelivery{
		component: {
			{Period: covered, Delivery: c.Delivery{Purpose: c.BasePayPurpose,
				Effective: &c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: basic}, Component: component}}},
			{Period: covered, Delivery: c.Delivery{Purpose: c.AllowancePurpose,
				Effective: &c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: allowance}, Component: component}}},
		},
	}}
	part := memberWindow{span: month, override: baseEligibility}
	item := p.CalculationElement{SourceComponent: component}
	for _, target := range []string{"", adoptedInstance(basic)} {
		windows, err := work.calculationEligibility(part, item, target)
		if err != nil || !slices.Equal(windows, []f.Period{covered}) {
			t.Fatalf("actual basic award coverage %v, err %v", windows, err)
		}
	}
	windows, err := work.calculationEligibility(part, item, adoptedInstance(allowance))
	if err != nil || len(windows) != 0 {
		t.Fatalf("another award cannot borrow the basic wage exemption: %v, err %v", windows, err)
	}
}

func TestReplayGrossKeepsAdoptedWageTogetherAcrossRuleEntry(t *testing.T) {
	before := p.Line{Adoption: f.NewID(), Component: f.NewID(), Mapping: p.Mapping{Item: "BASIC", Factor: 1},
		Amount: "8000.01", Covered: 15, Exact: "800001/200"}
	after := before
	after.ResultItem = "BASIC"
	after.Calculation = &p.CalculationOriginal{Element: f.NewID()}
	trial := p.Trial{Calendar: p.Calendar{Denominator: 30}, Lines: []p.Line{before, after}}
	gross, _, err := replayGross(trial)
	if err != nil || gross != "8000.01" {
		t.Fatalf("same wage adoption must be rounded together: %s, err %v", gross, err)
	}
}

func TestReplayGrossKeepsAdjustedWagesTogetherAcrossRuleEntry(t *testing.T) {
	before := p.Line{Adoption: f.NewID(), Component: f.NewID(), Mapping: p.Mapping{Item: "BASIC", Factor: 1},
		Amount: "8000.01", Covered: 15, Exact: "800001/200"}
	after := before
	after.Adoption, after.Amount, after.Exact = f.NewID(), "8100.01", "810001/200"
	after.ResultItem = "BASIC"
	after.Calculation = &p.CalculationOriginal{Element: f.NewID()}
	trial := p.Trial{Calendar: p.Calendar{Denominator: 30}, Lines: []p.Line{before, after}}
	gross, _, err := replayGross(trial)
	if err != nil || gross != "8050.01" {
		t.Fatalf("adjusted wage for the same mapped item must be rounded together: %s, err %v", gross, err)
	}
}

func TestReplayGrossRoundsAdoptedAndManualLinesTogether(t *testing.T) {
	element := f.NewID()
	ordinary := p.Line{Adoption: f.NewID(), Mapping: p.Mapping{Item: "BASIC", Factor: 1},
		Amount: "8000.01", Covered: 15, Exact: "800001/200", ResultItem: "BASIC",
		Calculation: &p.CalculationOriginal{Element: element}}
	manual := p.Line{ResultItem: "BASIC", Exact: "2551/200",
		Calculation: &p.CalculationOriginal{Element: element, InputRevision: f.NewID()}}
	trial := p.Trial{Calendar: p.Calendar{Denominator: 30}, Lines: []p.Line{ordinary, manual}}
	gross, _, err := replayGross(trial)
	if err != nil || gross != "4012.76" {
		t.Fatalf("same element uses one rounding total for adopted and manual lines: %s, err %v", gross, err)
	}
}

func TestCompletePeriodCapUsesUnroundedAmountsAcrossShareChanges(t *testing.T) {
	first := f.Period{From: "2027-04-01", Until: "2027-04-16"}
	last := f.Period{From: "2027-04-16", Until: "2027-05-01"}
	entries := []configuredEarning{
		{line: p.Line{Period: first, Exact: "93/125", Member: &p.MemberBasis{Percent: "60"}, Calculation: &p.CalculationOriginal{Unrounded: "247/200"}}, amount: big.NewRat(124, 100)},
		{line: p.Line{Period: last, Exact: "123/250", Member: &p.MemberBasis{Percent: "40"}, Calculation: &p.CalculationOriginal{Unrounded: "247/200"}}, amount: big.NewRat(123, 100)},
	}
	rule := d.CalculationRule{Element: f.NewID(), Method: d.PercentageOfBasis, Percent: big.NewRat(100, 1), Maximum: big.NewRat(240, 100),
		Bases: []d.BasisReference{{Element: f.NewID(), Scope: d.CoveredBasis}}}
	coverage, share := big.NewRat(1, 2), big.NewRat(1, 2)
	work := configuredTrial{}
	for i, entry := range entries {
		full, err := work.fullPrecedingBasis(entries, entry.line.Period, share, true)
		if err != nil || !full.proven || full.ordinary.Cmp(big.NewRat(247, 100)) != 0 {
			t.Fatalf("expected the exact 2.47 full-month basis, got %v, %v", full.ordinary, err)
		}
		part, err := work.coveredBasis(entry, entry.line.Period, true)
		if err != nil {
			t.Fatal(err)
		}
		value, err := rule.Evaluate(d.CalculationBasis{FullAmount: full.ordinary, PartAmount: part.amount, Coverage: coverage})
		if err != nil || value.Cmp(big.NewRat(120, 100)) != 0 {
			t.Fatalf("half %d should receive 1.20 before its original share, got %v, %v", i+1, value, err)
		}
	}
}

func TestCoveredBasisRetainsInputDateThroughAnUnproratedRule(t *testing.T) {
	whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	first := f.Period{From: whole.From, Until: "2027-04-16"}
	last := f.Period{From: first.Until, Until: whole.Until}
	member := &p.MemberBasis{Percent: "100"}
	earlier := map[string][]configuredEarning{"A": {
		{line: p.Line{Period: whole, Exact: "100", Calculation: &p.CalculationOriginal{Instance: "A"}},
			amount: big.NewRat(100, 1), fullAmount: big.NewRat(100, 1)},
		{line: p.Line{Period: dayPeriod("2027-04-20"), Exact: "30", Member: member, Calculation: &p.CalculationOriginal{InputRevision: "added"}},
			amount: big.NewRat(30, 1)},
	}}
	item := p.CalculationElement{Proration: "NONE", Bases: []p.CalculationReference{{Element: "A", Scope: "COVERED"}}}
	work := configuredTrial{}
	for _, parts := range [][]f.Period{{whole}, {first, last}} {
		amount := new(big.Rat)
		var earned []configuredEarning
		for _, part := range parts {
			basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(int64(civilDays(part)), 30)}}
			if err := work.processedBasis(item, part, earlier, &basis, big.NewRat(1, 1), false); err != nil {
				t.Fatal(err)
			}
			for i := range basis.assigned {
				basis.assigned[i].amount = new(big.Rat).Quo(basis.assigned[i].amount, big.NewRat(10, 1))
			}
			line := configuredEarning{line: p.Line{Period: part, Calculation: &p.CalculationOriginal{Instance: "B"}},
				amount: new(big.Rat).Quo(basis.PartAmount, big.NewRat(10, 1)), assigned: basis.assigned,
				fullAmount: new(big.Rat).Quo(basis.FullAmount, big.NewRat(10, 1))}
			earned = append(earned, line)
			covered, err := work.coveredBasis(line, last, false)
			if err != nil {
				t.Fatal(err)
			}
			amount.Add(amount, covered.amount)
		}
		if amount.Cmp(big.NewRat(8, 1)) != 0 {
			t.Fatalf("the following rule must take 8 as the covered basis and yield 0.80, got %v", amount)
		}
		fullItem := p.CalculationElement{Proration: "CALENDAR", Bases: []p.CalculationReference{{Element: "B", Scope: "FULL_PERIOD"}}}
		for _, span := range []f.Period{whole, last} {
			basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(int64(civilDays(span)), 30)}}
			if err := work.processedBasis(fullItem, span, map[string][]configuredEarning{"B": earned}, &basis, nil, false); err != nil {
				t.Fatal(err)
			}
			want := new(big.Rat).Mul(big.NewRat(10, 1), basis.Coverage)
			want.Add(want, big.NewRat(3, 1))
			if basis.PartAmount.Cmp(want) != 0 {
				t.Fatalf("the full-period reference must include the dated three yuan only once, got %v, want %v", basis.PartAmount, want)
			}
		}
	}
}

func TestCoveredBasisKeepsRoundedInputOnItsBusinessDay(t *testing.T) {
	whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	first := f.Period{From: whole.From, Until: "2027-04-16"}
	last := f.Period{From: first.Until, Until: whole.Until}
	rounding := &d.Rounding{Stage: d.RoundCoveredValue, Direction: d.HalfUp}
	work := configuredTrial{}
	for _, original := range []f.Period{whole, last} {
		coverage := big.NewRat(int64(civilDays(original)), 30)
		entry := configuredEarning{
			line:   p.Line{Period: original, Calculation: &p.CalculationOriginal{Instance: "rounded", Unrounded: "1/2", Coverage: coverage.RatString()}},
			amount: big.NewRat(1, 1), coveredRounding: rounding, precedingUnrounded: new(big.Rat),
			assigned:   []datedBasisAmount{{businessAt: "2027-04-20", amount: big.NewRat(1, 2)}},
			fullAmount: new(big.Rat),
		}
		before, err := work.coveredBasis(entry, first, false)
		if err != nil || before.amount.Sign() != 0 {
			t.Fatalf("the first half has no earnings from the dated input, got %v, %v", before.amount, err)
		}
		after, err := work.coveredBasis(entry, last, false)
		if err != nil || after.amount.Cmp(big.NewRat(1, 1)) != 0 || len(after.assigned) != 1 ||
			after.assigned[0].businessAt != "2027-04-20" || after.assigned[0].amount.Cmp(big.NewRat(1, 1)) != 0 {
			t.Fatalf("the full rounded yuan belongs to 20 April, got %+v, %v", after, err)
		}
		for _, span := range []f.Period{whole, last} {
			full, err := work.fullPrecedingBasis([]configuredEarning{entry}, span, nil, false)
			if err != nil || !full.proven || full.ordinary.Sign() != 0 || len(full.assigned) != 1 || full.assigned[0].amount.Cmp(big.NewRat(1, 1)) != 0 {
				t.Fatalf("a full-period reference must also consume the posted yuan on its original date, got %+v, %v", full, err)
			}
		}
	}
}

func TestFullBasisUsesPostedOrdinaryAndDatedShares(t *testing.T) {
	whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	entry := configuredEarning{
		line:               p.Line{Period: whole, Calculation: &p.CalculationOriginal{Instance: "rounded", Unrounded: "7/10", Coverage: "1"}},
		amount:             big.NewRat(1, 1),
		fullAmount:         big.NewRat(1, 5),
		coveredRounding:    &d.Rounding{Stage: d.RoundCoveredValue, Direction: d.HalfUp},
		precedingUnrounded: new(big.Rat),
		assigned:           []datedBasisAmount{{businessAt: "2027-04-20", amount: big.NewRat(1, 2)}},
	}
	work := configuredTrial{}
	for _, scope := range []string{string(d.FullPeriodBasis), string(d.CoveredBasis)} {
		item := p.CalculationElement{Proration: "CALENDAR", Bases: []p.CalculationReference{{Element: "B", Scope: scope}}}
		basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(1, 1)}}
		err := work.processedBasis(item, whole, map[string][]configuredEarning{"B": {entry}}, &basis, nil, false)
		if err != nil || basis.PartAmount.Cmp(big.NewRat(1, 1)) != 0 {
			t.Fatalf("%s must consume only the actual posted yuan, got %v, %v", scope, basis.PartAmount, err)
		}
	}
}

func TestCoveredBasisRetainsRoundedOrdinaryDatesThroughLaterRules(t *testing.T) {
	whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	first := f.Period{From: whole.From, Until: "2027-04-16"}
	last := f.Period{From: first.Until, Until: whole.Until}
	rounding := &d.Rounding{Stage: d.RoundCoveredValue, Direction: d.HalfUp}
	work := configuredTrial{}
	for _, parts := range [][]f.Period{{whole}, {first, last}} {
		preceding := new(big.Rat)
		retained := new(big.Rat)
		for _, part := range parts {
			raw := big.NewRat(int64(civilDays(part)), 30)
			paid, err := d.RoundCalculationSlices(rounding, []*big.Rat{preceding, raw})
			if err != nil {
				t.Fatal(err)
			}
			entry := configuredEarning{
				line:   p.Line{Period: part, Calculation: &p.CalculationOriginal{Unrounded: raw.RatString()}},
				amount: paid[1], coveredRounding: rounding, precedingUnrounded: new(big.Rat).Set(preceding),
			}
			preceding.Add(preceding, raw)
			b := p.CalculationElement{Proration: "CALENDAR", Bases: []p.CalculationReference{{Element: "B", Scope: "COVERED"}}}
			basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: raw}}
			if err := work.processedBasis(b, part, map[string][]configuredEarning{"B": {entry}}, &basis, nil, false); err != nil {
				t.Fatal(err)
			}
			middle := configuredEarning{line: p.Line{Period: part, Calculation: &p.CalculationOriginal{}},
				amount: basis.PartAmount, distributed: basis.distributed}
			after, err := work.coveredBasis(middle, last, false)
			if err != nil {
				t.Fatal(err)
			}
			retained.Add(retained, after.amount)
		}
		if retained.Sign() != 0 {
			t.Fatalf("after the first half has paid the whole yuan, the last half must remain zero, got %v", retained)
		}
	}
}

func TestBasisRetainsConfirmedQuantityAndItsBusinessDate(t *testing.T) {
	whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	last := f.Period{From: "2027-04-16", Until: whole.Until}
	attendance := &w.Publication{Days: 1, Dates: []string{"2027-04-20"}}
	work := configuredTrial{attendance: attendance}
	entry := configuredEarning{
		line: p.Line{Period: last, Time: &p.TimeBasis{Kind: "attendance", Days: 1},
			Calculation: &p.CalculationOriginal{Instance: "attendance", Unrounded: "1/2", Coverage: "1/2", FullQuantity: "1", Quantity: "1"}},
		amount: big.NewRat(1, 1), fullAmount: big.NewRat(1, 2),
		coveredRounding: &d.Rounding{Stage: d.RoundCoveredValue, Direction: d.HalfUp}, precedingUnrounded: new(big.Rat),
	}
	basis, err := work.fullPrecedingBasis([]configuredEarning{entry}, whole, nil, false)
	if err != nil || basis.ordinary.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("the full quantity is one actual confirmed day and its posted rate yields one yuan, got %v, %v", basis.ordinary, err)
	}
	entry.line.Period, entry.coveredRounding = whole, nil
	covered, err := work.coveredBasis(entry, whole, false)
	if err != nil || len(covered.distributed) != 1 || covered.distributed[0].businessAt != "2027-04-20" ||
		covered.distributed[0].amount.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("the entire covered basis must retain its single confirmed day, got %+v, %v", covered, err)
	}
	attendance.Dates = nil
	covered, err = work.coveredBasis(entry, whole, false)
	if err != nil || !covered.undatedQuantity {
		t.Fatalf("aggregate quantity may be used whole and must retain the lack of daily detail, got %+v, %v", covered, err)
	}
	if _, err := work.coveredBasis(entry, last, false); err == nil {
		t.Fatal("a portion alone cannot claim an unspecified positive quantity")
	}
	attendance.Days, entry.line.Time.Days = 0, 0
	entry.amount, entry.line.Calculation.Quantity, entry.line.Calculation.FullQuantity = new(big.Rat), "0", "0"
	entry.coveredRounding = &d.Rounding{Stage: d.RoundCoveredValue, Direction: d.HalfUp}
	entry.line.Calculation.Unrounded = "0"
	covered, err = work.coveredBasis(entry, last, false)
	if err != nil || covered.amount.Sign() != 0 || covered.undatedQuantity {
		t.Fatalf("a confirmed zero stays zero in every covered portion without daily detail, got %+v, %v", covered, err)
	}
	entry.line.Adoption, entry.line.Calculation.Quantity, entry.line.Calculation.FullQuantity = "daily-allowance", "", ""
	entry.coveredRounding = nil
	adopted, err := work.coveredBasis(entry, last, false)
	if err != nil || adopted.amount.Sign() != 0 || adopted.undatedQuantity {
		t.Fatalf("the adopted daily allowance also knows zero from its confirmed source, got %+v, %v", adopted, err)
	}
}

func TestCurrentAllowanceMustStillCoverTheEntireOriginalWageLine(t *testing.T) {
	line := p.Line{Period: f.Period{From: "2027-04-01", Until: "2027-05-01"}, Amount: "300", Revision: f.NewID(),
		Allowance: &p.AllowanceBasis{PlanRevision: f.NewID()}}
	quote := c.Quote{AwardRevisionRef: c.AwardRevisionRef{Revision: line.Revision}, Amount: line.Amount, PlanRevision: line.Allowance.PlanRevision}
	first := c.AllowancePart{Period: f.Period{From: "2027-04-01", Until: "2027-04-16"}, Quote: quote}
	second := c.AllowancePart{Period: f.Period{From: "2027-04-16", Until: "2027-05-01"}, Quote: quote}
	if matchesCurrentAllowance(line, []c.AllowancePart{first}) {
		t.Fatal("current payroll may not disclose an entire original after part of its actual allowance has been withdrawn")
	}
	if !matchesCurrentAllowance(line, []c.AllowancePart{first, second}) {
		t.Fatal("contiguous matching parts still cover the original and should not require history access")
	}
}

func TestRequiredBasisEvidence321(t *testing.T) {
	work := configuredTrial{}
	span := dayPeriod("2027-04-10")
	value := func(scope string, rows []configuredEarning, share *big.Rat) (*big.Rat, error) {
		basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(1, 1)}}
		item := p.CalculationElement{Bases: []p.CalculationReference{{Element: "X", Scope: scope}}}
		if err := work.processedBasis(item, span, map[string][]configuredEarning{"X": rows}, &basis, share, true); err != nil {
			return nil, err
		}
		rule := d.CalculationRule{Element: f.NewID(), Method: d.PercentageOfBasis, Bases: []d.BasisReference{{Element: "X", Scope: d.BasisScope(scope)}}, Percent: big.NewRat(10, 1), Minimum: big.NewRat(600, 1)}
		return rule.Evaluate(basis.CalculationBasis)
	}
	for _, scope := range []string{"FULL_PERIOD", "COVERED"} {
		for _, share := range []*big.Rat{nil, big.NewRat(1, 1)} {
			if _, err := value(scope, nil, share); err == nil {
				t.Fatal("缺前序原件", scope, share)
			}
			for _, tt := range []struct{ original, want int64 }{{0, 0}, {5300, 600}, {8500, 850}} {
				amount := big.NewRat(tt.original, 1)
				row := configuredEarning{line: p.Line{Period: span, Exact: amount.RatString(), Member: &p.MemberBasis{Percent: "100"}, Calculation: &p.CalculationOriginal{Instance: "X", Unrounded: amount.RatString()}}, amount: amount, fullAmount: amount, proration: "NONE"}
				got, err := value(scope, []configuredEarning{row}, share)
				if err != nil || got.Cmp(big.NewRat(tt.want, 1)) != 0 {
					t.Fatal("基数有原件", scope, share, tt, got, err)
				}
				if share == nil {
					row.line.Period = dayPeriod("2027-04-11")
					if v, err := value(scope, []configuredEarning{row}, share); err != nil || v.Sign() != 0 {
						t.Fatal("另一段已有原件，本段为零不计保底", v, err)
					}
				}
			}
		}
	}
}

func TestSettlementRoundingIdentity321(t *testing.T) {
	line := func(project, code, payer, day string) p.Line {
		member := &p.MemberBasis{Percent: "100"}
		member.Group.Employer = payer
		return p.Line{Period: dayPeriod(day), ResultItem: code, Member: member, Exact: "247/200", Calculation: &p.CalculationOriginal{Element: project}}
	}
	first := line("X", "Z-early", "A", "2027-04-01")
	later := line("X", "A-late", "A", "2027-04-16")
	check := func(next p.Line, want string, items map[string]int64) {
		t.Helper()
		// Deliberately reverse the storage order and label sort order.
		trial := p.Trial{Lines: []p.Line{next, first}}
		total, _, err := replayGross(trial)
		if err != nil || total != want {
			t.Fatal(total, err)
		}
		last := "1.23"
		if want == "2.48" {
			last = "1.24"
		}
		if err := assignConfiguredDisplayAmounts(&trial); err != nil || trial.Lines[1].DisplayAmount != "1.24" || trial.Lines[0].DisplayAmount != last || trial.Lines[0].Exact != "247/200" {
			t.Fatal("应按付款主体及日期累计分配原行，保留实际分数", trial.Lines, err)
		}
		balances, err := earningBalances(trial)
		if err != nil || len(balances) != len(items) {
			t.Fatal(balances, err)
		}
		for _, v := range balances {
			if cents, ok := items[v.Payer+"/"+v.Item]; !ok || cents != v.Cents {
				t.Fatal(v, items)
			}
		}
	}
	check(later, "2.47", map[string]int64{"A/Z-early": 124, "A/A-late": 123})
	check(line("X", "B-code", "B", "2027-04-01"), "2.47", map[string]int64{"A/Z-early": 124, "B/B-code": 123})
	check(line("Y", "Z-early", "A", "2027-04-16"), "2.48", map[string]int64{"A/Z-early": 248})
}

// No transaction is available in this fixture. The same calculation
// for a workbench check must not attempt to persist a time adoption.
func TestUndatedCoveredBasisAvailability321(t *testing.T) {
	covered := func(id string) p.CalculationReference { return p.CalculationReference{Element: id, Scope: "COVERED"} }
	for _, tc := range []struct {
		name, method, rate, fixed        string
		hired, withInput, round, pending bool
	}{
		{name: "月中起任", method: "PER_UNIT", rate: "0", fixed: "0", hired: true},
		{name: "全期带附加取整", method: "PER_UNIT", rate: "0.50", fixed: "0", withInput: true, round: true, pending: true},
		{name: "全期带附加不取整", method: "PER_UNIT", rate: "0.50", fixed: "0", withInput: true},
		{name: "两项均零", method: "PER_UNIT", rate: "0", fixed: "0"},
		{name: "正单价", method: "PER_UNIT", rate: "1", fixed: "0", pending: true},
		{name: "零单价与正固定额", method: "PER_UNIT", rate: "0", fixed: "12", pending: true},
		{name: "零档价", method: "BANDED", rate: "0", fixed: "0"},
		{name: "正档价", method: "BANDED", rate: "8", fixed: "0", pending: true},
		{name: "日额来源", method: "ADOPTED_AMOUNT", rate: "7", fixed: "0", pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			whole := f.Period{From: "2027-04-01", Until: "2027-05-01"}
			if tc.hired {
				whole.From = "2027-04-10"
			}
			first := f.Period{From: whole.From, Until: "2027-04-16"}
			member := memberWindow{span: whole}
			member.basis.Percent = "100"
			member.basis.Calendar = p.MemberCalendar{Calendar: p.Calendar{ID: f.NewID(), Month: "2027-04", Basis: "CALENDAR", Denominator: 2}, Days: []string{whole.From, "2027-04-20"}}
			window := trialProgramWindow{parts: []memberWindow{member}}
			window.program.ID, window.program.Revision = f.NewID(), f.NewID()
			quantity := p.CalculationElement{ID: f.NewID(), Name: "出勤", Code: "Q", Method: tc.method, Unit: "DAY", Proration: "NONE", QuantityKind: "attendance"}
			switch tc.method {
			case "PER_UNIT":
				quantity.Rate = tc.rate
			case "BANDED":
				quantity.Bands = []p.CalculationBand{{From: "0", Rate: tc.rate}}
			case "ADOPTED_AMOUNT":
				quantity.SourceComponent, quantity.QuantityKind, quantity.Proration = f.NewID(), "", "CALENDAR"
			}
			fixed := p.CalculationElement{ID: f.NewID(), Name: "固定", Code: "F", Method: "FIXED", Amount: tc.fixed, Proration: "CALENDAR"}
			both := p.CalculationElement{ID: f.NewID(), Name: "合计", Code: "B", Method: "PERCENTAGE", Percent: "100", Proration: "CALENDAR", Bases: []p.CalculationReference{covered(quantity.ID), covered(fixed.ID)}}
			partial := p.CalculationElement{ID: f.NewID(), Name: "后半月", Code: "P", Method: "PERCENTAGE", Percent: "100", Proration: "CALENDAR", Bases: []p.CalculationReference{covered(both.ID)}}
			if tc.withInput {
				partial.Bases[0].Scope = "FULL_PERIOD"
				if tc.round {
					both.Rounding = f.NewID()
					window.program.Rounding = []p.CalculationRounding{{ID: both.Rounding, Name: "四舍五入", Stage: "COVERED_VALUE", Direction: "HALF_UP"}}
				}
			}
			window.program.Elements = []p.CalculationElement{quantity, fixed, both, partial}
			all, err := calculationInstances([]trialProgramWindow{window})
			if err != nil {
				t.Fatal(err)
			}
			facts := basisPrerequisites(all, 4)
			facts[3].application.Stops = []d.InputOccurrence{{Directive: d.StopInput, Window: first}}
			if tc.withInput {
				var input onceInputRecord
				input.ID, input.Revision = f.NewID(), f.NewID()
				input.Directive, input.Target.BusinessAt = "ADD", "2027-04-20"
				input.Value = &p.OnceInputValue{Amount: "0.40"}
				facts[0].records = map[string]onceInputRecord{input.ID: input}
				facts[0].application.Applied = []d.InputOccurrence{{ID: input.ID, BusinessAt: input.Target.BusinessAt}}
			}
			if tc.method == "ADOPTED_AMOUNT" {
				facts[0].sources = []p.Line{{Member: &member.basis, Period: whole, Award: f.NewID(), Component: quantity.SourceComponent, Frequency: "DAY", Amount: tc.rate}}
			}
			u := &unit{worktime: map[worktimeKey]WorktimeObservation{{"test", "2027-04", "absence"}: {}}}
			calc := configuredTrial{store: &Store{}, unit: u, assignment: "test", period: monthPeriod("2027-04"), attendance: &w.Publication{Kind: "attendance", Revision: f.NewID(), Days: 1}}
			err = calc.checkConfiguredBases("2027-04", whole, all, facts)
			var fault *f.Fault
			ok := errors.As(err, &fault)
			if (err != nil) != tc.pending || tc.pending && (!ok || fault.Status != 409 || fault.Message != "计薪依据待核") {
				t.Fatalf("预检与实际分段条件不符 %+v", fault)
			}
		})
	}
}

func TestAwardBasisBeforeAdoption321(t *testing.T) {
	span := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	last := f.Period{From: "2027-04-16", Until: "2027-05-01"}
	// Each half contains one of two payable days.
	entry := configuredEarning{line: p.Line{Period: span, Award: f.NewID(), Member: &p.MemberBasis{},
		Calculation: &p.CalculationOriginal{Unrounded: "4800"}}, proration: "CALENDAR", amount: big.NewRat(8000, 1)}
	entry.line.Member.Percent = "60"
	entry.line.Member.Calendar.Days = []string{span.From, last.From}
	calc := configuredTrial{}
	for _, adoption := range []string{"", f.NewID()} {
		entry.line.Adoption = adoption
		part, err := calc.coveredBasis(entry, last, true)
		if err != nil || part.amount.Cmp(big.NewRat(4000, 1)) != 0 {
			t.Fatal("前序原额须先裁期，后分摊", adoption, part.amount, err)
		}
	}
}

func TestWeightedFullBasisRetainsDay321(t *testing.T) {
	first := f.Period{From: "2027-04-01", Until: "2027-04-16"}
	last := f.Period{From: first.Until, Until: "2027-05-01"}
	work := configuredTrial{}
	item := p.CalculationElement{Proration: "NONE", Bases: []p.CalculationReference{{Element: "A", Scope: "FULL_PERIOD"}}}
	for _, test := range []struct {
		day, percent, paid string
		normalized         int64
		want               [2]string
	}{
		{"2027-04-20", "100", "30", 30, [2]string{"3.00", "8.00"}},
		{"2027-04-10", "60", "18", 30, [2]string{"4.80", "5.00"}},
		{"2027-04-10", "60", "30", 50, [2]string{"6.00", "5.00"}},
	} {
		// Half of 100 at 60%, half at 100%. The one-off is paid
		// at the share on the actual day, never the monthly mean.
		earlier := map[string][]configuredEarning{"A": {
			{line: p.Line{Period: first, Exact: "30", Member: &p.MemberBasis{Percent: "60"}, Calculation: &p.CalculationOriginal{Instance: "A", Unrounded: "50"}}, amount: big.NewRat(50, 1)},
			{line: p.Line{Period: last, Exact: "50", Member: &p.MemberBasis{Percent: "100"}, Calculation: &p.CalculationOriginal{Instance: "A", Unrounded: "50"}}, amount: big.NewRat(50, 1)},
			{line: p.Line{Period: dayPeriod(test.day), Exact: test.paid, Member: &p.MemberBasis{Percent: test.percent}, Calculation: &p.CalculationOriginal{InputRevision: "added"}}, amount: big.NewRat(test.normalized, 1)},
		}}
		for i, span := range []f.Period{first, last} {
			basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(1, 2)}}
			if err := work.processedBasis(item, span, earlier, &basis, big.NewRat(4, 5), false); err != nil {
				t.Fatal(err)
			}
			if basis.FullAmount.Cmp(big.NewRat(100, 1)) != 0 {
				t.Fatal("整月常规额应始终为 100", basis.FullAmount)
			}
			part := new(big.Rat).Mul(basis.FullAmount, basis.Coverage)
			if span.Includes(test.day) {
				if len(basis.assigned) != 1 || basis.assigned[0].businessAt != test.day || basis.PartAmount == nil {
					t.Fatal("应保留一次收入的原日", span, basis.assigned)
				}
				part.Set(basis.PartAmount)
			} else if len(basis.assigned) != 0 || basis.PartAmount != nil {
				t.Fatal("一次收入不应移到另一段", span, basis.assigned)
			}
			percent := []int64{60, 100}[i]
			got := part.Mul(part, big.NewRat(percent, 1000))
			if got.FloatString(2) != test.want[i] {
				t.Fatal(test.day, span, got, test.want[i])
			}
			capped := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(1, 2)}}
			if err := work.processedBasis(item, span, earlier, &capped, big.NewRat(4, 5), true); err != nil {
				t.Fatal(err)
			}
			rule := d.CalculationRule{Element: "B", Method: d.PercentageOfBasis, Percent: big.NewRat(10, 1), Maximum: big.NewRat(1000, 1),
				Bases: []d.BasisReference{{Element: "A", Scope: d.FullPeriodBasis}}}
			value, full, err := capped.evaluate(rule)
			if err != nil || full.Cmp(big.NewRat(10, 1)) != 0 || value.Mul(value, big.NewRat(percent, 100)).Cmp(got) != 0 {
				t.Fatal("未触限仍按原日分配，向下游另传普通整月 10", test.day, span, value, full, err)
			}
		}
	}
}

func TestCompleteCalendarBasis321(t *testing.T) {
	month := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	left := f.Period{From: month.From, Until: "2027-04-16"}
	right := f.Period{From: left.Until, Until: month.Until}
	work := configuredTrial{period: month}
	member := p.MemberBasis{Percent: "100"}
	member.Calendar.Days = []string{"2027-04-10", "2027-04-20"}
	member.Calendar.Denominator = 2
	window := trialProgramWindow{instance: "B", parts: []memberWindow{
		{span: left, basis: member, calculationRevision: "v1"},
		{span: right, basis: member, calculationRevision: "v2"},
	}}
	var previous []configuredEarning
	for i, span := range []f.Period{left, right} {
		trace := &p.CalculationOriginal{Instance: "A", Unrounded: "50"}
		previous = append(previous, configuredEarning{position: i + 1, line: p.Line{Period: span, Exact: "50", Member: &member, Calculation: trace},
			amount: big.NewRat(50, 1), fullAmount: big.NewRat(100, 1), proration: "CALENDAR"})
	}
	prior := map[string][]configuredEarning{"A": append(previous, configuredEarning{position: 3, line: p.Line{Period: dayPeriod("2027-04-20"), Exact: "30", Member: &member, Calculation: &p.CalculationOriginal{InputRevision: "added"}}, amount: big.NewRat(30, 1)})}
	for _, scope := range []d.BasisScope{d.FullPeriodBasis, d.CoveredBasis} {
		item := p.CalculationElement{ID: "B", Proration: "CALENDAR", Bases: []p.CalculationReference{{Element: "A", Scope: string(scope)}}}
		rule := d.CalculationRule{Element: "B", Method: d.PercentageOfBasis, Percent: big.NewRat(10, 1), Maximum: big.NewRat(1000, 1), Bases: []d.BasisReference{{Element: "A", Scope: scope}}}
		rows, err := work.ordinaryEarnings(window, item, rule, d.InputApplication{}, prior)
		if err != nil || len(rows) != 2 {
			t.Fatal(scope, rows, err)
		}
		for i, row := range rows {
			trace := row.line.Calculation
			if row.line.Exact != []string{"5", "8"}[i] || trace.FullBasis != "130" || trace.PartBasis != []string{"50", "80"}[i] ||
				!slices.Equal(trace.BasisOriginalLines, []int{1, 2, 3}) || trace.ProgramRevision != window.parts[i].calculationRevision {
				t.Fatal("无关切段须保留整期原件和本段归属", scope, row.line, trace)
			}
		}
		partial := d.InputApplication{Stops: []d.InputOccurrence{{Directive: d.StopInput, Window: left}}}
		if _, err := work.ordinaryEarnings(window, item, rule, partial, prior); err == nil {
			t.Fatal("真实只付后半月不能按整月还原", scope)
		}
		rule.Maximum = big.NewRat(11, 1)
		rows, err = work.ordinaryEarnings(window, item, rule, d.InputApplication{}, prior)
		if err != nil || len(rows) != 2 || rows[0].line.Exact != "11/2" || rows[1].line.Exact != "11/2" {
			t.Fatal("实际触限后按原日历覆盖分摊整期额度", rows, err)
		}
	}
}

func TestFullAdoptedPeriods321(t *testing.T) {
	month := f.Period{From: "2027-06-01", Until: "2027-07-01"}
	left, right := f.Period{From: month.From, Until: "2027-06-16"}, f.Period{From: "2027-06-16", Until: month.Until}
	row := func(id string, span f.Period) configuredEarning {
		return configuredEarning{line: p.Line{Period: span, Award: id, Revision: id + "-r", Adoption: id + "-adopt", Mapping: p.Mapping{Revision: id + "-map"}}}
	}
	first, second, other := row("basic", left), row("basic", right), row("allowance", month)
	if !fullAdoptedPeriods([]configuredEarning{second, other, first}, month) {
		t.Fatal("两份并行原件各自连续完整，不依赖入列次序")
	}
	for _, field := range []string{"award", "revision", "adoption", "mapping", "gap", "overlap"} {
		changed := second
		switch field {
		case "award":
			changed.line.Award = "new"
		case "revision":
			changed.line.Revision = "new"
		case "adoption":
			changed.line.Adoption = "new"
		case "mapping":
			changed.line.Mapping.Revision = "new"
		case "gap":
			changed.line.From = "2027-06-17"
		case "overlap":
			changed.line.From = "2027-06-15"
		}
		if fullAdoptedPeriods([]configuredEarning{first, changed, other}, month) {
			t.Error("不可还原整月", field)
		}
	}
}

func TestCurrentAdoptedOverride321(t *testing.T) {
	id := f.NewID()
	month := f.Period{From: "2027-06-01", Until: "2027-07-01"}
	front, back := f.Period{From: month.From, Until: "2027-06-16"}, f.Period{From: "2027-06-16", Until: month.Until}
	row := func(key string, span f.Period) c.PeriodDelivery {
		return c.PeriodDelivery{Period: span, Delivery: c.Delivery{Purpose: c.AllowancePurpose,
			Effective: &c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: key, Revision: f.NewID()}, Amount: "100.00"}}}
	}
	other := row(f.NewID(), month)
	parts := []c.PeriodDelivery{other, row(id, back), row(id, front)}
	for _, p := range []f.Period{front, back} {
		if got, src := currentAdoptedOverride(parts, adoptedInstance(id), p.From, month); src == nil || src.Effective.ID != id || got != p {
			t.Fatal("同号两版应各自命中", p, got)
		}
		if got, src := currentAdoptedOverride([]c.PeriodDelivery{row(id, f.Period{From: month.From})}, adoptedInstance(id), p.From, p); src == nil || got != p {
			t.Fatal("来源延长不能扩大原范围", p, got)
		}
	}
	if _, src := currentAdoptedOverride(parts[:2], adoptedInstance(id), front.From, month); src != nil {
		t.Fatal("另一号或另一天的金额不能代替原件")
	}
}
