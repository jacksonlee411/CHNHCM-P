package postgres

import (
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"math/big"
	"slices"
	"strings"
	"time"
)

func endOfMonth(month string) string {
	first, _ := time.Parse("2006-01", month)
	return first.AddDate(0, 1, -1).Format(time.DateOnly)
}

func includedInGross(line p.Line) bool {
	// A manual replacement follows the original earning's processing
	// order without inheriting its amount, delivery or adoption.
	allowance := line.Allowance != nil || line.Calculation != nil && line.Calculation.OverriddenAllowance != ""
	return line.Benefit == nil && (!allowance || line.Member == nil || line.Member.Processing == nil || line.Member.Processing.Rule != d.GrossBeforeAllowance)
}

func isAbsenceDeduction(line p.Line) bool {
	if line.Time != nil {
		return line.Time.Kind == "absence"
	}
	return line.Calculation == nil && line.ResultItem == "ABSENCE"
}

// Use the same rounding identity for a trial, its replay and settlement.
// A revised display code does not start a new earning. A legacy mapping
// joins a configured element only when its identity is unambiguous.
type earningMappings map[[2]string]string
type earningIdentity struct {
	configured bool
	id         string
}

func trialEarningMappings(t p.Trial) earningMappings {
	configuredMappings := earningMappings{}
	for _, line := range t.Lines {
		if line.Calculation == nil || line.Calculation.Element == "" || line.Adoption == "" || line.Component == "" || line.Mapping.Item == "" {
			continue
		}
		key := [2]string{line.Component, line.Mapping.Item}
		if element, found := configuredMappings[key]; !found || element == line.Calculation.Element {
			configuredMappings[key] = line.Calculation.Element
		} else {
			configuredMappings[key] = ""
		}
	}
	return configuredMappings
}
func (configuredMappings earningMappings) identify(line p.Line) (earningIdentity, string) {
	item := line.ResultItem
	if item == "" {
		item = line.Mapping.Item
	}

	key := earningIdentity{id: item}
	if line.Calculation != nil && line.Calculation.Element != "" {
		key = earningIdentity{configured: true, id: line.Calculation.Element}
	} else if line.Adoption != "" && !isAbsenceDeduction(line) {
		if element := configuredMappings[[2]string{line.Component, line.Mapping.Item}]; element != "" {
			key = earningIdentity{configured: true, id: element}
		}
	}

	return key, item
}

// Replay recalculates each line from its original price, quantity, denominator
// and share. Older trials used the top-level calendar and a single 100% share.
func replayGross(t p.Trial) (string, string, error) {
	amounts := map[earningIdentity]*big.Rat{}
	labels := map[string]bool{}
	configuredMappings := trialEarningMappings(t)
	for _, line := range t.Lines {
		denominator, percent := t.Calendar.Denominator, "100"
		if line.Member != nil {
			denominator, percent = line.Member.Calendar.Denominator, line.Member.Percent
		}
		var exact *big.Rat
		var err error
		if line.Benefit != nil {
			cost := line.Benefit
			if cost.Cents <= 0 || cost.Assignment != t.Assignment || cost.Person != t.Person || cost.Month != t.Month || cost.BusinessAt != line.From || line.Member == nil {
				return "", "", conflict("福利扣费与工资原件不一致")
			}
			exact = big.NewRat(-cost.Cents, 100)
		} else if line.Calculation != nil && line.Adoption == "" {
			var ok bool
			exact, ok = new(big.Rat).SetString(line.Exact)
			if !ok {
				return "", "", conflict("原计薪规则结果不可读")
			}
		} else if line.Bonus != nil {
			exact = big.NewRat(line.Bonus.Cents, 100)
		} else if line.Frequency == "DAY" {
			exact, err = d.Daily(line.Amount, line.Covered)
		} else {
			exact, err = d.Portion(line.Amount, line.Mapping.Factor, line.Covered, denominator)
		}
		if err != nil {
			return "", "", err
		}
		if (line.Calculation == nil || line.Adoption != "") && line.Benefit == nil {
			share, ok := new(big.Rat).SetString(percent)
			if !ok {
				return "", "", conflict("原采用分配比例不可读")
			}
			exact.Mul(exact, share).Quo(exact, big.NewRat(100, 1))
			if isAbsenceDeduction(line) {
				exact.Neg(exact)
			}
		}
		original, ok := new(big.Rat).SetString(line.Exact)
		if !ok || exact.Cmp(original) != 0 {
			return "", "", conflict("原采用与重演中间量不符")
		}
		if !includedInGross(line) {
			continue
		}
		key, item := configuredMappings.identify(line)
		labels[item] = true
		if amounts[key] == nil {
			amounts[key] = new(big.Rat)
		}
		amounts[key].Add(amounts[key], exact)
	}
	sum := new(big.Rat)
	for _, amount := range amounts {
		rounded, _ := new(big.Rat).SetString(amount.FloatString(2))
		sum.Add(sum, rounded)
	}
	items := make([]string, 0, len(labels))
	for item := range labels {
		items = append(items, item)
	}
	slices.Sort(items)
	return sum.FloatString(2), strings.Join(items, "、"), nil
}
func (s *Store) ReplayTrial(ctx context.Context, cred f.Credentials, id string) (p.Trial, error) {
	return s.readTrial(ctx, cred, id, p.OriginalTrial, true)
}
