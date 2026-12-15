package domain

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"fmt"
)

type Month struct {
	Source, Month string
	Employed      bool
	Totals
}

// CheckOpening reconciles every month before accepting any part of an import.
func CheckOpening(year, through, origin string, noPrior bool, months []Month) (Totals, error) {
	if origin == "" || !f.ValidDate(year+"-01-01") || noPrior != (through == "") {
		return Totals{}, unavailable()
	}
	if noPrior {
		if len(months) > 0 {
			return Totals{}, unavailable()
		}
		return Totals{}, nil
	}
	if len(months) == 0 || len(months) > 12 || months[len(months)-1].Month != through {
		return Totals{}, unavailable()
	}
	var t Totals
	seen := map[string]bool{}
	for i, m := range months {
		if m.Month != fmt.Sprintf("%s-%02d", year, i+1) || m.Source == "" || seen[m.Source] ||
			m.Employed != (m.Expenses > 0) || m.Exempt > m.Income ||
			!add(&t.Income, m.Income) || !add(&t.Exempt, m.Exempt) || !add(&t.Expenses, m.Expenses) ||
			!add(&t.Special, m.Special) || !add(&t.Additional, m.Additional) || !add(&t.Other, m.Other) ||
			!add(&t.Relief, m.Relief) || !add(&t.Withheld, m.Withheld) {
			return Totals{}, unavailable()
		}
		seen[m.Source] = true
	}
	return t, nil
}
