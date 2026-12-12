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
	initial := x.membership(g, start, "当月归组", "")
	cal := x.memberCalendar(g, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	fullRead := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputRate", "quantity", "inputUnit"}, nil, g)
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
	// A quantity clerk sees neither unit nor rate. Both remain on the
	// actual input when the visible quantity alone is corrected.
	m.revoke(fullRead)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "quantity"}, nil, g)
	q["expectedRevision"], body["expectedRevision"] = updated["revision"], updated["revision"]
	delete(q, "draft")
	if got := option(q); got["units"] != nil || got["changedFields"] != nil || !slices.Equal(got["availableForms"].([]any), []any{"RATE_UNITS"}) {
		t.Fatal("部分读权的候选应隐藏单位", got)
	}
	q["draft"] = planBody{"value": planBody{"units": "10"}}
	if got := option(q); got["units"] != nil || !slices.Equal(got["changedFields"].([]any), []any{"quantity"}) {
		t.Fatal("缺单价读权仍可单改数量", got)
	}
	for _, guess := range []planBody{{"units": "10", "rate": "25.5"}, {"units": "10", "rate": "26"}, {"units": "10", "unit": "DAY"}} {
		body["value"] = guess
		q["draft"] = planBody{"value": guess}
		if got := option(q); got["changedFields"] != nil || got["valueForms"] != nil {
			t.Fatal("猜填未获读的单价或单位不得预览为可办", got)
		}
		m.clerk.call("POST", path, body, foundation.NewID(), 403)
	}
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 2 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 2 {
		t.Fatal("猜填未获读的单价或单位不得新增修订或回执")
	}
	body["value"] = planBody{"units": "10"}
	partial := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	if got := partial["value"].(planBody); len(got) != 1 || got["units"] != "10" {
		t.Fatal("更正回包只应返回数量", got)
	}
	if total := x.run(period, foundation.NewID())["gross"]; total != "8255.00" {
		t.Fatal("保留原单价并采用新数量", total)
	}
	// A single ordinary instance is resolved by Go for both the draft
	// and the save. Neither request needs to supply the override identity.
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputRate", "quantity", "inputUnit"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputRate", "quantity", "inputUnit"}, g)
	over := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE",
		"value": planBody{"rate": "25.50", "units": "8", "unit": "DAY"}}, foundation.NewID(), 200)
	overQ := planBody{"periodId": period, "businessAt": day, "directive": "OVERRIDE", "inputId": over["id"], "expectedRevision": over["revision"],
		"draft": planBody{"value": planBody{"units": "9"}}}
	if got := option(overQ); !slices.Equal(got["overrideTargets"].([]any), []any{over["overrideTarget"]}) || !slices.Equal(got["changedFields"].([]any), []any{"quantity"}) {
		t.Fatal("覆盖唯一目标应可只更正数量", got)
	}
	overPath := inputs + "/" + over["id"].(string) + "/revisions"
	overChange := planBody{"target": target, "directive": "OVERRIDE", "expectedRevision": over["revision"], "value": planBody{"units": "9"}}
	overKey := foundation.NewID()
	overNext := m.clerk.call("POST", overPath, overChange, overKey, 200)
	if v := overNext["value"].(planBody); len(v) != 1 || v["units"] != "9" || over["overrideTarget"] == nil || overNext["overrideTarget"] != over["overrideTarget"] {
		t.Fatal("唯一覆盖实例须与原版一致且只回数量", overNext)
	}
	if got := m.clerk.call("POST", overPath, overChange, overKey, 200); got["revision"] != overNext["revision"] {
		t.Fatal("只交数量的更正同键须回原修订", got)
	}
	if total := x.run(period, foundation.NewID())["gross"]; total != "8484.50" {
		t.Fatal("原附加 255 与覆盖 229.50 各计一次", total)
	}
	t.Logf("唯一覆盖实例 %v，8 天 %v，9 天 %v，附加及覆盖合计 484.50", over["overrideTarget"], over["revision"], overNext["revision"])
	// The instance retains its first and last day. Losing ten days in the
	// middle still changes the actual target, unlike a split inside A.
	other := x.payGroup("RATE-UNITS-B-129", "CALENDAR", 10)
	x.memberCalendar(other, month, "", "", "")
	correctGroup := func(from string, group, previous planBody) planBody {
		t.Helper()
		return x.b.call("POST", x.term+"/membership", planBody{"from": from, "correct": true, "expectedVersion": previous["revision"],
			"shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, foundation.NewID(), 200)
	}
	transfer := correctGroup("2027-04-12", other, initial)
	back := correctGroup("2027-04-22", g, transfer)
	overQ["expectedRevision"], overChange["expectedRevision"] = overNext["revision"], overNext["revision"]
	overChange["value"] = planBody{"units": "10"}
	overQ["draft"] = planBody{"value": overChange["value"]}
	if got := option(overQ); got["changedFields"] != nil || got["availableForms"] != nil {
		t.Fatal("首尾相同而实际作用段减少时不得沿用隐藏值", got)
	}
	m.clerk.call("POST", overPath, overChange, foundation.NewID(), 403)
	joined := correctGroup("2027-04-12", g, back)
	if got := option(overQ); !slices.Equal(got["changedFields"].([]any), []any{"quantity"}) {
		t.Fatal("同一归属只多切段仍应可单改数量", got)
	}
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputRate", "inputUnit"}, nil, g)
	fresh := m.clerk.call("GET", path+"/"+partial["revision"].(string), nil, "", 200)["value"].(planBody)
	if fresh["rate"] != "25.5" || fresh["unit"] != "DAY" || fresh["units"] != "10" {
		t.Fatal("复读时核原单价和单位", fresh)
	}
	t.Logf("只读数量，保留隐藏单价及单位，10 天原修订 %v", partial["revision"])
	correctGroup("2027-04-12", other, joined)
	overChange["value"] = planBody{"rate": "25.50", "units": "10", "unit": "DAY"}
	overQ["draft"] = planBody{"value": overChange["value"]}
	if got := option(overQ); got["changedFields"] != nil {
		t.Fatal("全读且仅有数量更正权不得更改中间实际覆盖", got)
	}
	m.clerk.call("POST", overPath, overChange, foundation.NewID(), 403)
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 5 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 5 {
		t.Fatal("作用段不一致的两次拒绝及原键重送应均无新增")
	}
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget", "quantity"}, g)
	if got := option(overQ); !slices.Equal(got["changedFields"].([]any), []any{"inputTarget", "quantity"}) {
		t.Fatal("作用段与数量同时改变须核两字段", got)
	}
	reassigned := m.clerk.call("POST", overPath, overChange, foundation.NewID(), 200)
	if reassigned["previousRevision"] != overNext["revision"] || reassigned["overrideTarget"] != overNext["overrideTarget"] || reassigned["value"].(planBody)["units"] != "10" {
		t.Fatal("同一覆盖实例的实际作用日变化及数量更正", reassigned)
	}
	t.Logf("中间十天转出，原覆盖实例不变，补齐目标及数量授权后更正 %v", reassigned["revision"])
	body["value"] = planBody{"rate": "25.5", "units": "9", "unit": "DAY"}
	q["draft"] = planBody{"value": body["value"]}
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
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 7 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 7 {
		t.Fatal("拆分授予拒绝及同键重送均无新增")
	}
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
