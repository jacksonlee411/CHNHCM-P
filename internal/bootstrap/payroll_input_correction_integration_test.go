//go:build integration

package bootstrap_test

import (
	"maps"
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollInputRateUnitsCorrection129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 仅更正数量")
	const month, start, day = "2027-04", "2027-04-01", "2027-04-10"
	const inputs = payrollAPI + "/inputs"
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("RATE-UNITS-129", "CALENDAR", 10)
	x.membership(g, start, "当月归组", "")
	cal := x.memberCalendar(g, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputRate", "quantity", "inputUnit"}, nil, g)
	submit := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputRate", "quantity", "inputUnit"}, g)
	id := foundation.NewID()
	x.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": g["definitionId"], "from": start,
		"elements": []planBody{{"id": id, "code": "DAILY-129", "name": "一次日额", "method": "PER_UNIT", "proration": "NONE", "rate": "30", "unit": "DAY", "quantityKind": "attendance", "months": []int{5}}},
	}, foundation.NewID(), 200)
	query := planBody{"periodId": period, "businessAt": day, "directive": "ADD"}
	option := func(q planBody) planBody {
		t.Helper()
		res := m.clerk.call("POST", inputs+"/target-query", q, "", 200)
		if res["total"] != float64(1) {
			t.Fatal(res)
		}
		return res["items"].([]any)[0].(planBody)
	}
	if item := option(query); !slices.Equal(item["valueForms"].([]any), []any{"RATE_UNITS"}) || !slices.Equal(item["units"].([]any), []any{"DAY"}) || item["changedFields"] != nil {
		t.Fatal("首送仅开放已授单价与数量", item)
	}
	target := planBody{"periodId": period, "businessAt": day, "assignmentId": x.id, "calendarId": cal["id"], "elementId": id}
	body := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"rate": "25.50", "units": "8", "unit": "DAY"}}
	saved := m.clerk.call("POST", inputs, body, foundation.NewID(), 200)
	first := x.run(period, foundation.NewID())
	if first["gross"] != "8204.00" {
		t.Fatal("基本工资 8000 加 25.50 乘 8 应为 8204", first["gross"])
	}
	q := maps.Clone(query)
	q["inputId"], q["expectedRevision"] = saved["id"], saved["revision"]
	if v := option(q); v["changedFields"] != nil || v["valueForms"] != nil || !slices.Equal(v["availableForms"].([]any), []any{"RATE_UNITS"}) {
		t.Fatal("尚无拟值只返回获权候选", v)
	}
	q["draft"] = planBody{"value": planBody{"rate": "25.5", "units": "9", "unit": "DAY"}}
	if v := option(q); v["changedFields"] != nil || v["valueForms"] != nil {
		t.Fatal("只获首送不得更正", v)
	}
	m.revoke(submit)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"quantity"}, g)
	if v := option(query); v["valueForms"] != nil {
		t.Fatal("只可更正不得送交", v)
	}
	v := option(q)
	if !slices.Equal(v["valueForms"].([]any), []any{"RATE_UNITS"}) || !slices.Equal(v["changedFields"].([]any), []any{"quantity"}) {
		t.Fatal("仅可改数量", v)
	}
	path := inputs + "/" + saved["id"].(string) + "/revisions"
	delete(body, "entryKey")
	body["expectedRevision"] = saved["revision"]
	body["value"] = planBody{"rate": "30", "units": "9", "unit": "DAY"}
	m.clerk.call("POST", path, body, foundation.NewID(), 403)
	body["value"] = planBody{"rate": "25.5", "units": "9", "unit": "DAY"}
	target["businessAt"] = "2027-04-11"
	moved := maps.Clone(q)
	moved["businessAt"] = target["businessAt"]
	if got := option(moved); got["changedFields"] != nil || len(got["directives"].([]any)) != 0 {
		t.Fatal("只有数量更正权不能重指目标", got)
	}
	m.clerk.call("POST", path, body, foundation.NewID(), 403)
	target["businessAt"] = day
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 1 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 1 {
		t.Fatal("越权改目标或单价不应写入")
	}
	updated := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	m.clerk.call("POST", inputs+"/target-query", q, "", 409)
	last := x.run(period, foundation.NewID())
	if last["gross"] != "8229.50" {
		t.Fatal("只改数量为 9 应为 8229.50", last["gross"])
	}
	// Changing form clears the old amount. Separate per-field grants cannot
	// jointly authorize one correction on the same group.
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputAmount"}, nil, g)
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	amount := m.clerk.call("POST", inputs, planBody{"target": target, "entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": "120"}}, foundation.NewID(), 200)
	q["inputId"], q["expectedRevision"] = amount["id"], amount["revision"]
	body["expectedRevision"] = amount["revision"]
	path = inputs + "/" + amount["id"].(string) + "/revisions"
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputRate", "inputUnit", "quantity"}, g)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputAmount"}, g)
	if got := option(q); got["changedFields"] != nil || got["valueForms"] != nil {
		t.Fatal("换型不应拼合两份字段授权", got)
	}
	m.clerk.call("POST", path, body, foundation.NewID(), 403)
	full := []string{"inputAmount", "inputRate", "quantity", "inputUnit"}
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, full, g)
	if got := option(q); !slices.Equal(got["changedFields"].([]any), []any{"inputAmount", "inputRate", "quantity", "inputUnit"}) {
		t.Fatal("换型须同时核对移除金额与新增量价单位", got)
	}
	converted := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	if got := converted["value"].(planBody); got["amount"] != nil || got["units"] != "9" || got["rate"] != "25.5" {
		t.Fatal("实际换型没有按量价保存", converted)
	}
	t.Logf("原金额 120 %v，单价与数量更正 %v", amount["revision"], converted["revision"])
	t.Logf("单价 25.50，输入 %v，8 天 %v 对应 %v / %v，9 天 %v 对应 %v / %v", saved["id"], saved["revision"], first["id"], first["gross"], updated["revision"], last["id"], last["gross"])
}
