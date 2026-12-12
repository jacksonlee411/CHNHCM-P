//go:build integration

package bootstrap_test

import (
	"net/url"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleDefinitionSearch129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则同名定义")
	x.permitPayroll()
	m := newQueryManager(x.f, x.sample.bu)
	const name = "月薪同名方案"
	defs := map[string]any{}
	for _, code := range []string{"SAME-A", "SAME-B", "SAME-C"} {
		d := x.b.call("POST", payrollAPI+"/definitions", planBody{"code": code, "name": name, "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, foundation.NewID(), 200)
		g := x.b.call("POST", payrollAPI+"/groups", planBody{"code": "G-" + code, "name": code + "工资组", "from": "2026-11-01", "definitionId": d["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
		if code == "SAME-B" {
			continue
		}
		grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
		defs[code] = d["id"]
	}
	search := func(term, page string) planBody {
		t.Helper()
		return m.clerk.call("GET", ruleAPI+"/definitions?businessAt=2027-04-01&pageSize=1&page="+page+"&search="+url.QueryEscape(term), nil, "", 200)
	}
	for page, code := range map[string]string{"1": "SAME-A", "2": "SAME-C"} {
		res := search(name, page)
		if res["total"] != float64(2) || len(res["items"].([]any)) != 1 {
			t.Fatal("获权定义须在分页前计数", res)
		}
		item := res["items"].([]any)[0].(planBody)
		if item["definitionId"] != defs[code] || item["code"] != code || item["name"] != name || search(code, "1")["total"] != float64(1) {
			t.Fatal("同名定义按真实编号选择", item)
		}
		if rows := ruleRows(t, m.clerk, defs[code].(string), "2027-04-01"); len(rows) != 0 {
			t.Fatal(rows)
		}
	}
	for _, term := range []string{"SAME-B", "SAME-D"} {
		if got := search(term, "1"); got["total"] != float64(0) || len(got["items"].([]any)) != 0 {
			t.Fatal("隐藏编号与陌生编号应相同", got)
		}
	}
	t.Logf("可见同名定义 %v，隐藏与未知各零条", defs)
}

func TestPayrollRuleProspectivePayer129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则跨责任主体")
	x.permitPayroll()
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	q := h.create("PAY-Q-129", "CN", "legal_person")["id"].(string)
	x.declare226(q, "payroll")
	const code = "RULE-SPAN"
	const day, change, back = "2027-04-01", "2027-05-16", "2027-06-01"
	group := x.payGroup(code, "CALENDAR", 10)
	def := group["definitionId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	move := func(from, payer string) {
		t.Helper()
		group = x.b.call("POST", payrollAPI+"/groups", planBody{"id": group["id"], "expectedVersion": group["revision"], "from": from, "code": code, "name": "无人组", "definitionId": def, "employerId": payer, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	}
	move(change, q)
	move(back, x.sample.entity)
	preview := func(from string, want bool) {
		t.Helper()
		if got := rulePreview(m.clerk, def, day, from, "create", "", 200); got["allowed"] != want || len(got) != 1 {
			t.Fatal("应按拟日实际全期裁定可办", from, got)
		}
	}
	preview(back, true)
	preview(change, false)
	if got := m.clerk.call("GET", ruleAPI+"/definitions?businessAt="+change, nil, "", 200); got["total"] != float64(0) {
		t.Fatal("无人组改主体后原授权不能选择该定义", got)
	}
	cmd := planBody{"action": "create", "definitionId": def, "from": change, "elements": []planBody{{"id": foundation.NewID(), "code": "TRANSFER", "name": "跨组定额", "method": "FIXED", "proration": "NONE", "amount": "100"}}}
	m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 403)
	if got := ruleCounts(x); got != [3]int{} {
		t.Fatal(got)
	}
	// Issue Q on a real current attribution, then restore the P/Q/P timeline.
	move("2026-11-01", q)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	move("2026-11-01", x.sample.entity)
	preview(change, false)
	move("2026-11-01", q)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	move("2026-11-01", x.sample.entity)
	preview(change, true)
	created := m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	if got := ruleRows(t, m.clerk, def, day); len(got) != 0 {
		t.Fatal("未来头不应替代查询日空态", got)
	}
	if v := rulePreview(m.clerk, def, day, day, "insert", "", 200); v["programId"] != created["id"] || v["expectedRevision"] != created["revision"] {
		t.Fatal("已有未来头必须沿原号新增", v)
	}
	t.Logf("同组 %v 的 P/Q/P 为 %s / %s / %s，规则 %v，实写 %v", group["id"], x.sample.entity, q, x.sample.entity, created["revision"], ruleCounts(x))
}
