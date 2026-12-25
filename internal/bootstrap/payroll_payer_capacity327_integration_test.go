//go:build integration && accesscapacity

package bootstrap_test

import (
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The population has ordinary assignments. One employee also works in
// another department for a second payer. That payer must not supply any
// of the amounts, original documents or authority of the first one.
func TestPayrollPayerCapacity327(t *testing.T) {
	n, e := strconv.Atoi(os.Getenv("D326_CANDIDATES"))
	if e != nil || !slices.Contains([]int{20, 84, 100, 500, 1000, 2000}, n) {
		t.Fatal("请指定本轮的候选人数")
	}
	x := jointPayrollNamed(t, "合成人员0000")
	x.f.runtime.StopDraftCleanupForCapacity()
	payer := x.sample.entity
	group := x.group326("STAFF")
	x.membership(group, may326, "主岗", "")
	visible := []*payrollCase{x}
	for i := 1; i < n; i++ {
		y := x.hire326(i)
		y.membership(group, may326, "主岗", "")
		if i < 20 {
			visible = append(visible, y)
		}
		if i%100 == 99 {
			t.Log("已归组", i+1)
		}
	}
	empty := visible[1].sample.person
	h := &legal206{x.t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	other := h.create("OTHER-327", "CN", "legal_person")["id"].(string)
	x.declare226(other, "payroll")
	const from = "2027-03-01"
	extra := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": "SIDE327", "name": "第二主体兼岗", "employerId": other, "basis": "CALENDAR", "payDay": 15}, f.NewID(), 200)
	department := x.departments326()[2]
	path := "/api/v1/assignments/" + x.id
	head := x.b.call("GET", path+"?businessAt="+from, nil, "", 200)["sourceVersion"]
	post := x.b.call("POST", path+"/additional-assignments", planBody{"expectedSourceVersion": head, "from": from, "parallel": false, "job": x.sample.job, "department": department, "notice": "跨部门兼岗"}, f.NewID(), 200)
	side := *x
	side.id = post["assignment"].(string)
	side.term = payrollAPI + "/assignments/" + side.id
	side.membership(extra, from, "兼岗", "")
	m := x.periodClerkFor("合成人员0000")
	for _, y := range visible[1:] {
		m.employment326(y)
	}
	m.employment326(&side)
	sort326(visible)
	var grant, role string
	for _, action := range []string{"payroll.read", "payroll.accumulator.configure", "payroll.accumulator.opening", "payroll.accumulator.correct", "payroll.accumulator.read"} {
		current := m.payrollRole("两主体 "+action, action)
		m.issue326(current, group)
		key := m.issue326(current, extra)
		if action == "payroll.accumulator.read" {
			grant, role = key, current
		}
	}
	def := p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: "gross", Name: "期初应发", Dimension: "person", Currency: "CNY", Stage: "gross", Members: []p.BalanceMember{{Member: "GROSS", Sign: 1}}}}
	revision := m.clerk.call("POST", payrollAPI+"/balance-definitions", def, f.NewID(), 200)["revision"].(string)
	person := x.sample.person
	opening := func(id, month, prior string, cents int64) string {
		t.Helper()
		cmd := p.OpeningBalanceCommand{Action: "opening", Payer: id, Month: month, Person: person, Source: f.NewID(), Lines: []p.OpeningBalanceLine{{Revision: revision, SourceLine: "income", Member: "GROSS", Amount: cents}}}
		if prior != "" {
			cmd.Action, cmd.Previous = "correct", prior
		}
		return m.clerk.call("POST", payrollAPI+"/opening-balances", cmd, f.NewID(), 200)["id"].(string)
	}
	original := opening(payer, "2027-03", "", 10000)
	correction := opening(payer, "2027-03", original, 12000)
	april := opening(payer, "2027-04", "", 13000)
	second := opening(other, "2027-03", "", 7000)
	before := x.ledger("")
	var checked int
	read := func(label, route string, status int) planBody {
		t.Helper()
		tr := new(trace326)
		defer x.observe326(tr)()
		started := time.Now()
		got := m.clerk.call("GET", payrollAPI+route, nil, "", status)
		elapsed := time.Since(started)
		t.Log("累计、候选数、操作、状态、驱动、语句、往返、试读、保留、耗时", n, label, status, tr.calls.Load(), tr.sql.Load(), tr.wire.Load(), tr.trials.Load(), tr.retained.Load(), elapsed)
		if elapsed >= 10*time.Second {
			t.Error("累计查询超时", label, elapsed)
		}
		if status == 404 && !maps.Equal(got, planBody{"code": "M10_UNAVAILABLE", "message": "所选工资资料不可用"}) {
			t.Fatal("撤权后仍返回原件或金额")
		}
		checked++
		return got
	}
	list := func(id string, who []*payrollCase) {
		t.Helper()
		rows := []any{}
		for _, y := range who {
			rows = append(rows, planBody{"kind": "person", "id": y.sample.person, "personId": y.sample.person, "payerId": id, "label": "任职 " + y.id, "capabilities": planBody{"opening": planBody{"allowed": true}}})
		}
		got := read("主体选人", "/choices?purpose=person&businessAt=2027-04-01&payerId="+id+"&page=1", 200)
		if !reflect.DeepEqual(got, planBody{"page": float64(1), "hasMore": false, "items": rows}) {
			t.Fatal("主体、顺序、可见字段或期初操作不符", got)
		}
	}
	list(payer, visible)
	list(other, []*payrollCase{&side})
	balance := func(id, who string) string {
		return "/balances?fromMonth=2027-03&toMonth=2027-04&payerId=" + id + "&personId=" + who
	}
	check := func(id string, amount float64, ids ...string) {
		t.Helper()
		got := read("两月汇总", balance(id, person), 200)
		lines := got["lines"].([]any)
		totals := got["totals"].([]any)
		if got["personId"] != person || got["payerId"] != id || got["complete"] != (id == payer) || len(totals) != 1 || totals[0].(planBody)["amountCents"] != amount || len(lines) != len(ids) {
			t.Fatal("两月汇总或主体不符", got)
		}
		for i, v := range lines {
			if v.(planBody)["batchId"] != ids[i] {
				t.Fatal("原件顺序不符")
			}
		}
	}
	check(payer, 25000, original, correction, april)
	check(other, 7000, second)
	nilBalance := read("无累计", balance(payer, empty), 200)
	if nilBalance["posted"] != false || nilBalance["complete"] != false || len(nilBalance["totals"].([]any)) != 0 {
		t.Fatal("无累计返回了金额")
	}
	receipt := func(id string, cents float64) {
		t.Helper()
		got := read("按号查原件", "/opening-balances/"+id, 200)
		if got["id"] != id || got["personId"] != person || got["lines"].([]any)[0].(planBody)["amountCents"] != cents {
			t.Fatal("查回原件与当次全额不符")
		}
	}
	receipt(original, 10000)
	receipt(correction, 12000)
	receipt(april, 13000)
	receipt(second, 7000)
	m.revoke(grant)
	read("撤权查原件", "/opening-balances/"+second, 404)
	read("撤权查汇总", balance(other, person), 404)
	list(payer, visible)
	check(payer, 25000, original, correction, april)
	m.issue326(role, extra)
	list(other, []*payrollCase{&side})
	receipt(second, 7000)
	check(other, 7000, second)
	if checked != 16 || !maps.Equal(before, x.ledger("")) {
		t.Fatal("未核完全部读取或工资事实变化", checked)
	}
}
