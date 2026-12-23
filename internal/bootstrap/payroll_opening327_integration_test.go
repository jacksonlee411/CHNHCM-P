//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"reflect"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollOpeningCorrections327(t *testing.T) {
	x := jointPayrollNamed(t, "五月期间授权")
	group := x.group326("PRIOR327")
	x.membership(group, may326, "主岗五月", "")
	m := x.newPeriodClerk()
	for _, role := range [][2]string{{"工资查阅", "payroll.read"}, {"累计查阅", "payroll.accumulator.read"}, {"累计配置", "payroll.accumulator.configure"}, {"期初登记", "payroll.accumulator.opening"}, {"期初更正", "payroll.accumulator.correct"}} {
		m.issue326(m.payrollRole(role[0], role[1]), group)
	}
	def := p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: "gross", Name: "期初应发", Dimension: "person", Currency: "CNY", Stage: "gross", Members: []p.BalanceMember{{Member: "GROSS", Sign: -1}}}}
	post := func(path string, cmd any, key string, status int) planBody {
		t.Helper()
		return m.clerk.call("POST", payrollAPI+"/"+path, cmd, key, status)
	}
	reject := func(path string, cmd any, key string) {
		t.Helper()
		old := x.ledger("")
		denied := post(path, cmd, key, 409)
		if denied["code"] != "M10_CONFLICT" || !maps.Equal(old, x.ledger("")) {
			t.Fatal("非法来源或符号改变原账", denied)
		}
	}
	key := f.NewID()
	reject("balance-definitions", def, key)
	def.Members[0].Sign = 1
	revision := post("balance-definitions", def, key, 200)["revision"].(string)
	payer, person := x.sample.entity, x.sample.person
	path := payrollAPI + "/balances?fromMonth=2025-05&toMonth=2025-05&payerId=" + payer + "&personId=" + person
	amounts := [...]int64{10000, 12000, 13000}
	deltas := [...]int64{10000, 2000, 1000}
	var ids, sources, requests []string
	var commands []p.OpeningBalanceCommand
	for i, amount := range amounts {
		cmd := p.OpeningBalanceCommand{Action: "opening", Person: person, Payer: payer, Month: "2025-05", Source: f.NewID(), Lines: []p.OpeningBalanceLine{{Revision: revision, SourceLine: "prior-may", Member: "GROSS", Amount: amount}}}
		if i > 0 {
			cmd.Action = "correct"
			cmd.Previous = ids[i-1]
		}
		key := f.NewID()
		if i == 2 {
			stale := cmd
			stale.Previous = ids[0]
			reject("opening-balances", stale, key)
		}
		current := post("opening-balances", cmd, key, 200)
		batch := current["id"].(string)
		if !f.ValidID(batch) || current["throughSequence"] != float64(i+1) || current["lines"].([]any)[0].(planBody)["amountCents"] != float64(amount) {
			t.Fatal("未返回更正后全额", current)
		}
		before := x.ledger("")
		repeat := post("opening-balances", cmd, key, 200)
		if !reflect.DeepEqual(repeat, current) || !maps.Equal(before, x.ledger("")) {
			t.Fatal("重送新增期初或更正", i)
		}
		ids = append(ids, batch)
		sources = append(sources, cmd.Source)
		requests = append(requests, key)
		commands = append(commands, cmd)
		t.Log("五月原额、当次应记", amount, deltas[i], batch, key)
	}
	for i, amount := range amounts {
		v := m.clerk.call("GET", fmt.Sprintf("%s&throughSequence=%d", path, i+1), nil, "", 200)
		lines := v["lines"].([]any)
		if len(lines) != i+1 || v["complete"] != true || v["throughSequence"] != float64(i+1) || v["totals"].([]any)[0].(planBody)["amountCents"] != float64(amount) {
			t.Fatal("指定版次累计", v)
		}
		for j, item := range lines {
			row := item.(planBody)
			if row["batchId"] != ids[j] || row["sourceId"] != sources[j] || row["member"] != "GROSS" || row["amountCents"] != float64(deltas[j]) || row["definitionRevision"] != revision {
				t.Fatal("流水不符", row)
			}
		}
		original := m.clerk.call("GET", payrollAPI+"/opening-balances/"+ids[i], nil, "", 200)
		if original["lines"].([]any)[0].(planBody)["amountCents"] != float64(amount) || original["sourceId"] != sources[i] {
			t.Fatal("原件被覆盖", i)
		}
		if got := post("opening-balances", commands[i], requests[i], 200); got["id"] != ids[i] {
			t.Fatal("旧号未返回原件", i)
		}
	}
	current := m.clerk.call("GET", path, nil, "", 200)
	if current["throughSequence"] != 3.0 || current["totals"].([]any)[0].(planBody)["amountCents"] != 13000.0 {
		t.Fatal("旧号重送篡改累计", current)
	}
}
