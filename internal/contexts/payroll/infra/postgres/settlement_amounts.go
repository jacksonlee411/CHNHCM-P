package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

func itemKey(v p.ItemBalance) string { return v.Assignment + "/" + v.Payer + "/" + v.Item }
func sortedBalances(current, prior []p.ItemBalance) []p.ItemBalance {
	byKey := map[string]p.ItemBalance{}
	for _, v := range prior {
		v.Delta = -v.Cents
		v.Cents = 0
		byKey[itemKey(v)] = v
	}
	for _, v := range current {
		k := itemKey(v)
		v.Delta = v.Cents + byKey[k].Delta
		byKey[k] = v
	}
	list := make([]p.ItemBalance, 0, len(byKey))
	for _, v := range byKey {
		list = append(list, v)
	}
	slices.SortFunc(list, func(a, b p.ItemBalance) int { return strings.Compare(itemKey(a), itemKey(b)) })
	return list
}

// Round once per earning and assignment. If an earning has several payers,
// distribute its cents by differences of rounded cumulative exact amounts.
func earningBalances(t p.Trial) ([]p.ItemBalance, error) {
	amounts := map[string]map[string]*big.Rat{}
	for _, line := range t.Lines {
		if !includedInGross(line) {
			continue
		}
		item := line.ResultItem
		if item == "" {
			item = line.Mapping.Item
		}
		if line.Member == nil {
			return nil, conflict("封存需要成员日历和真实付款主体")
		}
		payer := line.Member.Group.Employer
		amount, ok := new(big.Rat).SetString(line.Exact)
		if !ok {
			return nil, fmt.Errorf("工资行金额无法读取")
		}
		if amounts[item] == nil {
			amounts[item] = map[string]*big.Rat{}
		}
		if amounts[item][payer] == nil {
			amounts[item][payer] = new(big.Rat)
		}
		amounts[item][payer].Add(amounts[item][payer], amount)
	}
	var out []p.ItemBalance
	for item, shares := range amounts {
		payers := make([]string, 0, len(shares))
		for payer := range shares {
			payers = append(payers, payer)
		}
		slices.Sort(payers)
		sum := new(big.Rat)
		var prior int64
		for _, payer := range payers {
			sum.Add(sum, shares[payer])
			scaled := new(big.Rat).Mul(sum, big.NewRat(100, 1))
			next, ok := new(big.Int).SetString(scaled.FloatString(0), 10)
			if !ok || !next.IsInt64() {
				return nil, invalid("工资金额超出支持范围")
			}
			out = append(out, p.ItemBalance{Assignment: t.Assignment, Payer: payer, Item: item, Cents: next.Int64() - prior})
			prior = next.Int64()
		}
	}
	return out, nil
}
func completeBalances(v *p.Settlement, prior *p.Settlement) error {
	var earned []p.ItemBalance
	net := map[string]p.ItemBalance{}
	for _, trial := range v.Trials {
		items, e := earningBalances(trial)
		if e != nil {
			return e
		}
		for _, item := range items {
			earned = append(earned, item)
			v.GrossCents += item.Cents
			n := p.ItemBalance{Assignment: item.Assignment, Payer: item.Payer, Item: "NET"}
			k := itemKey(n)
			n.Cents = net[k].Cents + item.Cents
			net[k] = n
		}
	}
	for _, trial := range v.Trials {
		for _, line := range trial.Lines {
			if line.Benefit == nil {
				continue
			}
			if line.Member == nil || line.Benefit.Cents <= 0 {
				return conflict("个人扣费原件缺少真实承接")
			}
			key := itemKey(p.ItemBalance{Assignment: trial.Assignment, Payer: line.Member.Group.Employer, Item: "NET"})
			n, found := net[key]
			if !found {
				return conflict("个人扣费的付款主体缺少本期应计金额")
			}
			n.Cents -= line.Benefit.Cents
			net[key] = n
		}
	}
	for _, charge := range []p.StatutoryBasis{v.Tax, v.Contribution} {
		var target string
		for k, n := range net {
			if n.Assignment == charge.Assignment {
				if target != "" {
					return conflict("承担扣款的任职有多个付款主体，请明确实扣归属")
				}
				target = k
			}
		}
		if target == "" {
			return conflict("税费承担任职未包含在本期日历内")
		}
		n := net[target]
		n.Cents -= charge.Amount
		net[target] = n
	}
	var takeHome []p.ItemBalance
	for _, n := range net {
		if n.Cents < 0 {
			return conflict("扣款超过承担任职本期应计金额")
		}
		takeHome = append(takeHome, n)
		v.NetCents += n.Cents
	}
	v.Earnings = sortedBalances(earned, prior.Earnings)
	v.Net = sortedBalances(takeHome, prior.Net)
	v.GrossDelta = v.GrossCents - prior.GrossCents
	v.NetDelta = v.NetCents - prior.NetCents
	return nil
}
