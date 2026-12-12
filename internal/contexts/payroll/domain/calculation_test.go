package domain

import (
	"math/big"
	"testing"
)

func decimal(t *testing.T, value string) *big.Rat {
	t.Helper()
	result, err := ParseCalculationDecimal(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func assertValue(t *testing.T, actual *big.Rat, expected string) {
	t.Helper()
	if actual.Cmp(decimal(t, expected)) != 0 {
		t.Fatalf("got %s, want %s", actual.RatString(), expected)
	}
}

func TestCalculationUsesFullLimitForEitherBasis(t *testing.T) {
	rule := CalculationRule{
		Element: "EARNING", Method: PercentageOfBasis, Percent: decimal(t, "10"),
		Bases: []BasisReference{{Element: "BASE", Scope: FullPeriodBasis}}, Maximum: decimal(t, "850"),
		Months: []int{6},
	}
	if !rule.AppliesIn(6) || rule.AppliesIn(5) || rule.AppliesIn(13) {
		t.Fatal("period condition is independent of how the result is calculated")
	}
	basis := CalculationBasis{FullAmount: decimal(t, "9000"), Coverage: decimal(t, "0.5")}
	value, err := rule.Evaluate(basis)
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "425")
	rule.Bases[0].Scope = CoveredBasis
	basis.PartAmount = decimal(t, "4500")
	value, err = rule.Evaluate(basis)
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "425")
	basis.FullAmount = nil
	if _, err = rule.Evaluate(basis); err == nil {
		t.Fatal("an already covered amount cannot by itself establish the full-period limit")
	}
	rule.Maximum = nil
	value, err = rule.Evaluate(basis)
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "450")
	rule.Bases[0].Scope = FullPeriodBasis
	rule.Minimum = decimal(t, "600")
	value, err = rule.Evaluate(CalculationBasis{FullAmount: decimal(t, "5300")})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "600")
}

func TestCalculationBandUsesActualPeriodQuantity(t *testing.T) {
	rule := CalculationRule{Element: "MEAL", Unit: "DAY", Method: BandedUnitRate, Bands: []RateBand{
		{From: decimal(t, "0"), Until: decimal(t, "10"), Rate: decimal(t, "25.50")},
		{From: decimal(t, "10"), Rate: decimal(t, "27")},
	}}
	for _, sample := range []struct{ whole, part, want string }{
		{"9", "9", "229.50"}, {"10", "10", "270.00"}, {"10", "5", "135.00"},
	} {
		value, err := rule.Evaluate(CalculationBasis{FullQuantity: decimal(t, sample.whole), Quantity: decimal(t, sample.part)})
		if err != nil {
			t.Fatal(err)
		}
		assertValue(t, value, sample.want)
	}
	rule.Minimum = decimal(t, "600")
	zero := decimal(t, "0")
	value, err := rule.Evaluate(CalculationBasis{FullQuantity: zero, Quantity: zero})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "0")
	if _, err = rule.Evaluate(CalculationBasis{}); err == nil {
		t.Fatal("missing confirmation must not be treated as zero")
	}
	rule.Bands[1].From = decimal(t, "11")
	if err = rule.Validate(); err == nil {
		t.Fatal("a range gap must prevent rule publication")
	}
}

func TestRoundingFollowsRuleInstanceRatherThanSlice(t *testing.T) {
	policy := &Rounding{Stage: RoundCoveredValue, Direction: HalfUp, Places: 2}
	rule := CalculationRule{Element: "BASE", Method: FixedAmount, Amount: decimal(t, "2.47"), Rounding: policy}
	part, err := rule.Evaluate(CalculationBasis{Coverage: decimal(t, "0.5")})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, part, "1.235")
	sliced, err := RoundCalculationSlices(policy, []*big.Rat{part, part})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, sliced[0], "1.24")
	assertValue(t, sliced[1], "1.23")
	independent, err := RoundCalculationSlices(policy, []*big.Rat{part})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, independent[0], "1.24")
	assertValue(t, part, "1.235")
}

func TestCalculationRequiresPrecedingBasis(t *testing.T) {
	base := CalculationRule{Element: "BASE", Method: FixedAmount, Amount: decimal(t, "100")}
	ratio := CalculationRule{
		Element: "RATIO", Method: PercentageOfBasis, Percent: decimal(t, "10"),
		Bases: []BasisReference{{Element: "BASE", Scope: FullPeriodBasis}},
	}
	if err := ValidateProcessingOrder([]CalculationRule{base, ratio}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProcessingOrder([]CalculationRule{ratio, base}); err == nil {
		t.Fatal("later references must be rejected")
	}
	for _, sample := range []struct{ basis, want string }{{"130", "13"}, {"230", "23"}, {"200", "20"}} {
		value, err := ratio.Evaluate(CalculationBasis{FullAmount: decimal(t, sample.basis)})
		if err != nil {
			t.Fatal(err)
		}
		assertValue(t, value, sample.want)
	}
	base = ratio
	base.Element = "BASE"
	base.Bases = []BasisReference{{Element: "RATIO", Scope: FullPeriodBasis}}
	if err := ValidateProcessingOrder([]CalculationRule{base, ratio}); err == nil {
		t.Fatal("indirect cycles must be rejected")
	}
}

func TestUnchangedPercentage321(t *testing.T) {
	rule := CalculationRule{Element: "B", Method: PercentageOfBasis, Percent: big.NewRat(10, 1),
		Bases:   []BasisReference{{Element: "A", Scope: FullPeriodBasis}},
		Minimum: big.NewRat(10, 1), Maximum: big.NewRat(15, 1),
		Rounding: &Rounding{Stage: RoundFullValue, Places: 2, Direction: HalfUp}}
	for _, tc := range []struct {
		value  string
		retain bool
		want   string
	}{
		{"0", false, "0"}, {"50", false, "5"}, {"100", true, "5"}, {"130", true, "6.5"}, {"150", true, "7.5"},
		{"130.01", false, "6.5"}, {"151", false, "7.5"},
	} {
		full := decimal(t, tc.value)
		linear, ok := rule.UnchangedPercentage(full)
		if ok != tc.retain || rule.Maximum == nil || rule.Minimum == nil || rule.Rounding == nil {
			t.Fatal(tc, ok)
		}
		part := CalculationBasis{FullAmount: full, Coverage: big.NewRat(1, 2)}
		got, err := rule.Evaluate(part)
		if err != nil {
			t.Fatal(err)
		}
		assertValue(t, got, tc.want)
		part.PartAmount = big.NewRat(80, 1)
		got, err = linear.Evaluate(part)
		if ok {
			if err != nil {
				t.Fatal(err)
			}
			assertValue(t, got, "8")
		} else if err == nil {
			t.Fatal("完整期金额有变时不得另行套用分段比例", tc)
		}
	}
}
