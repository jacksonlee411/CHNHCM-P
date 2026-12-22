package domain

import (
	"fmt"
	"math"
	"testing"
)

func TestOpeningMonthCoverage(t *testing.T) {
	base := func() []Month {
		var months []Month
		for n := 1; n <= 6; n++ {
			months = append(months, Month{Source: fmt.Sprintf("L%d", n), Month: fmt.Sprintf("2025-%02d", n), Employed: true, Totals: Totals{Income: 800000, Expenses: 500000, Special: 155000, Withheld: 4350}})
		}
		return months
	}
	v, err := CheckOpening("2025", "2025-06", "TAX06", false, base())
	if err != nil || v != june().Totals {
		t.Fatal(v, err)
	}
	for _, bad := range []func([]Month){
		func(m []Month) { m[4].Source = m[0].Source },
		func(m []Month) { m[2].Month = "2025-04" },
		func(m []Month) { m[3].Expenses = 0 },
		func(m []Month) { m[5].Income = math.MaxInt64 },
		func(m []Month) { m[1].Withheld = -1 },
	} {
		m := base()
		bad(m)
		if _, err := CheckOpening("2025", "2025-06", "TAX06", false, m); err == nil {
			t.Fatal("invalid coverage")
		}
	}
	if _, err := CheckOpening("2025", "", "T2-onboard", true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckOpening("2025", "", "", true, nil); err == nil {
		t.Fatal("missing origin")
	}
	if _, err := CheckOpening("2025", "2025-06", "TAX06", false, base()[1:]); err == nil {
		t.Fatal("missing month")
	}
}
