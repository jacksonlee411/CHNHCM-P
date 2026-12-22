package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"math"
	"testing"
)

func TestBalanceOriginalCents(t *testing.T) {
	post, payer := f.NewID(), f.NewID()
	amount := func(n int64) incomeSource {
		return incomeSource{Kind: "fixed", Assignment: post, Payer: payer, Cents: n, Item: "FIXED"}
	}
	plan := proposalState{Members: []incomeSource{amount(124), amount(123)}, MemberIDs: []string{f.NewID(), f.NewID()}}
	v := p.Settlement{GrossDelta: 247, NetDelta: 247, Net: []p.ItemBalance{{Assignment: post, Payer: payer, Delta: 247, Item: "NET"}}}
	lines, e := balanceIncrements(v, p.Settlement{}, plan)
	if e != nil || len(lines[payer]) != 5 {
		t.Fatal(lines, e)
	}
	for i, want := range []int64{124, 123} {
		l := lines[payer][i]
		if l.Amount != want || l.SourceLine != plan.MemberIDs[i] || l.Member != "GROSS" {
			t.Fatal(l)
		}
	}
	plan.Members[1].Cents++
	if _, e = balanceIncrements(v, p.Settlement{}, plan); e == nil {
		t.Fatal("accepted altered rounding")
	}
}
func TestBalanceComponents(t *testing.T) {
	var lines []p.OpeningBalanceLine
	for i, k := range []string{"GROSS", "PERSONAL", "TAX", "NET"} {
		lines = append(lines, p.OpeningBalanceLine{Member: k, Amount: []int64{100, 10, 5, 85}[i], Revision: k})
		if err := reconcileOpening(lines); err != nil {
			t.Fatal(err)
		}
	}
	lines[3].Amount = 99
	if reconcileOpening(lines) == nil {
		t.Fatal("unbalanced")
	}
	lines[3].Amount = 85
	if reconcileOpening(append(lines, p.OpeningBalanceLine{Member: "GROSS", Amount: 99, Revision: "net-formula"})) == nil {
		t.Fatal("inconsistent formula basis")
	}
	if _, e := addBalance(math.MaxInt64, 1); e == nil {
		t.Fatal("overflow")
	}
	if _, e := addBalance(math.MinInt64, -1); e == nil {
		t.Fatal("underflow")
	}
}
func TestBalanceDefinitionMembers(t *testing.T) {
	v := p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: "NETPAY", Name: "净额", Stage: "net", Dimension: "person", Currency: "CNY", Members: []p.BalanceMember{{Member: "GROSS", Sign: 1}, {Member: "TAX", Sign: -1}, {Member: "PERSONAL", Sign: -1}}}
	if !validBalance(v) {
		t.Fatal(v)
	}
	for _, mutate := range []func(*p.BalanceValue){
		func(w *p.BalanceValue) { w.Stage = "tax" }, func(w *p.BalanceValue) { w.Currency = "USD" }, func(w *p.BalanceValue) { w.Dimension = "team" }, func(w *p.BalanceValue) { w.Members = []p.BalanceMember{{Member: "NETPAY", Sign: 1}} }, func(w *p.BalanceValue) { w.Members = []p.BalanceMember{v.Members[0], v.Members[1], v.Members[1]} },
	} {
		w := v
		mutate(&w)
		if validBalance(w) {
			t.Fatal(w)
		}
	}
}
