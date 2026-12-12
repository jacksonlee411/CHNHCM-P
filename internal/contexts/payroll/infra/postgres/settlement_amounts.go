package postgres

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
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

// Allocate a stable earning's rounded cents by cumulative differences,
// first across payers, then across display codes within the payer.
// Distinct earnings may reuse a code. Combine them only after rounding.
func earningBalances(t p.Trial) ([]p.ItemBalance, error) {
	type portion struct{ payer, item string }
	ids := trialEarningMappings(t)
	amounts := map[earningIdentity]map[portion]*big.Rat{}
	for _, line := range t.Lines {
		if !includedInGross(line) {
			continue
		}
		if line.Member == nil {
			return nil, conflict("封存需要成员日历和真实付款主体")
		}
		amount, ok := new(big.Rat).SetString(line.Exact)
		if !ok {
			return nil, fmt.Errorf("工资行金额无法读取")
		}
		key, item := ids.identify(line)
		where := portion{line.Member.Group.Employer, item}
		if amounts[key] == nil {
			amounts[key] = map[portion]*big.Rat{}
		}
		shares := amounts[key]
		if shares[where] == nil {
			shares[where] = new(big.Rat)
		}
		shares[where].Add(shares[where], amount)
	}
	byLabel := map[portion]*big.Int{}
	for _, shares := range amounts {
		order := make([]portion, 0, len(shares))
		for part := range shares {
			order = append(order, part)
		}
		slices.SortFunc(order, func(a, b portion) int {
			if a.payer != b.payer {
				return strings.Compare(a.payer, b.payer)
			}
			return strings.Compare(a.item, b.item)
		})
		sum := new(big.Rat)
		prior := new(big.Int)
		for _, part := range order {
			sum.Add(sum, shares[part])
			scaled := new(big.Rat).Mul(sum, big.NewRat(100, 1))
			next, ok := new(big.Int).SetString(scaled.FloatString(0), 10)
			if !ok || !next.IsInt64() {
				return nil, invalid("工资金额超出支持范围")
			}
			if byLabel[part] == nil {
				byLabel[part] = new(big.Int)
			}
			byLabel[part].Add(byLabel[part], new(big.Int).Sub(next, prior))
			prior = next
		}
	}
	out := make([]p.ItemBalance, 0, len(byLabel))
	for part, value := range byLabel {
		if !value.IsInt64() {
			return nil, invalid("工资金额超出支持范围")
		}
		out = append(out, p.ItemBalance{Assignment: t.Assignment, Payer: part.payer, Item: part.item, Cents: value.Int64()})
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
