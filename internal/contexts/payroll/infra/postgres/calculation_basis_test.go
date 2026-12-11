package postgres

import (
	"math/big"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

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
		full, err := fullPrecedingBasis(entries, entry.line.Period, coverage, share, true)
		if err != nil || !full.proven || full.ordinary.Cmp(big.NewRat(247, 100)) != 0 {
			t.Fatalf("expected the exact 2.47 full-month basis, got %v, %v", full.ordinary, err)
		}
		part, err := work.coveredBasis(entry, entry.line.Period, true)
		if err != nil {
			t.Fatal(err)
		}
		value, err := rule.Evaluate(d.CalculationBasis{FullAmount: full.ordinary, PartAmount: part, Coverage: coverage})
		if err != nil || value.Cmp(big.NewRat(120, 100)) != 0 {
			t.Fatalf("half %d should receive 1.20 before its original share, got %v, %v", i+1, value, err)
		}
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
