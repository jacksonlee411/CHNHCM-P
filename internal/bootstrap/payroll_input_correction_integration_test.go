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

func TestPayrollOverrideActualSourceWindow321(t *testing.T) { checkOverrideWindow321(t, false) }
func TestPayrollOverridePartialMembership321(t *testing.T)  { checkOverrideWindow321(t, true) }

func checkOverrideWindow321(t *testing.T, late bool) {
	t.Helper()
	const month, start, day = "2027-04", "2027-04-01", "2027-04-20"
	const inputs = payrollAPI + "/inputs"
	x := newPayrollNamed(t, "MONTH", "321 覆盖原额的作用段")
	first := x.award("FIRST", start, "6000", nil)
	join := start
	if late {
		join = "2027-04-16"
	}
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("ORIGINAL-321", "CALENDAR", 10)
	initial := x.membership(g, join, "当月归组", "")
	cal := x.memberCalendar(g, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputRate", "quantity", "inputUnit"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputRate", "quantity", "inputUnit"}, g)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "quantity"}, nil, g)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"quantity"}, g)
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	source := component210(plan["record"].(planBody), "BASIC")["id"]
	id := foundation.NewID()
	element := planBody{"id": id, "code": "WAGE", "name": "覆盖期基本工资", "method": "ADOPTED_AMOUNT", "unit": "DAY", "proration": "CALENDAR", "sourceComponentId": source}
	x.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": g["definitionId"], "from": start, "elements": []planBody{element}}, foundation.NewID(), 200)
	target := planBody{"periodId": period, "businessAt": day, "assignmentId": x.id, "calendarId": cal["id"], "elementId": id}
	entry := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "value": planBody{"rate": "25.50", "units": "8", "unit": "DAY"}}
	options := func() []any {
		return m.clerk.call("POST", inputs+"/target-query", planBody{"periodId": period, "businessAt": day, "directive": "OVERRIDE"}, "", 200)["items"].([]any)
	}
	if late {
		if len(options()) != 0 {
			t.Fatal("原额期间归组有缺口，应无候选")
		}
		x.b.call("POST", inputs, entry, foundation.NewID(), 409)
		if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 0 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 0 {
			t.Fatal("作用段内缺口不得写入")
		}
	}
	award := x.award("ADJUST", "2027-04-16", "8000", nil)
	x.award("ADJUST", "2027-04-26", "9000", nil)
	if got := options(); len(got) != 1 || !slices.Equal(got[0].(planBody)["overrideTargets"].([]any), []any{"award/" + award["awardId"].(string)}) {
		t.Fatal("业务日应可选中实际归组的核定", got)
	}
	saved := x.b.call("POST", inputs, entry, foundation.NewID(), 200)
	if saved["overrideTarget"] != "award/"+award["awardId"].(string) {
		t.Fatal("覆盖未命中该日核定")
	}
	scope := func(v planBody) {
		t.Helper()
		var span string
		must(t, x.f.admin.QueryRow(t.Context(), "SELECT applies::text FROM payroll.once_input_revision WHERE instance_id=$1 AND revision=$2", x.f.instance, v["revision"]).Scan(&span))
		if span != "[2027-04-16,2027-04-26)" {
			t.Error("原额有效期应为 16 至 25 日", span)
		}
	}
	scope(saved)
	path := inputs + "/" + saved["id"].(string) + "/revisions"
	correct := func(original planBody, units string, status int) planBody {
		t.Helper()
		value := planBody{"units": units}
		q := planBody{"periodId": period, "businessAt": day, "directive": "OVERRIDE", "inputId": saved["id"], "expectedRevision": original["revision"], "draft": planBody{"value": value}}
		options := m.clerk.call("POST", inputs+"/target-query", q, "", 200)["items"].([]any)
		if len(options) != 1 {
			t.Fatal("实际覆盖候选", len(options))
		}
		got := options[0].(planBody)
		if status == 200 {
			if fields, _ := got["changedFields"].([]any); !slices.Equal(fields, []any{"quantity"}) || got["units"] != nil {
				t.Error("只改覆盖数量应允许且不暴露单位", got["changedFields"])
			}
		} else if got["changedFields"] != nil || got["availableForms"] != nil {
			t.Fatal("作用段内改组不得保留隐藏值")
		}
		return m.clerk.call("POST", path, planBody{"target": target, "directive": "OVERRIDE", "expectedRevision": original["revision"], "value": value}, foundation.NewID(), status)
	}
	if late {
		next := correct(saved, "9", 200)
		scope(next)
		checkAcceptedEffect321(x, cal, g, saved, next, "2027-04-26")
		before := costRows321(x)
		x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
		if costRows321(x) != before {
			t.Fatal("全月试算仍须逐日核归组，不得写入")
		}
		t.Log("月中起归组，段内缺口拒写，实际十天完整可办，整月待核", award["awardId"], saved["revision"], next["revision"])
		return
	}
	old := x.run(period, foundation.NewID())
	decisions := old["calculationDecisions"].([]any)
	if old["gross"] != "4704.00" || !slices.ContainsFunc(decisions, func(raw any) bool {
		d := raw.(planBody)
		return d["outcome"] == "OVERRIDDEN" && d["inputRevision"] == saved["revision"] && d["from"] == "2027-04-16" && d["until"] == "2027-04-26"
	}) {
		t.Error("试算应只覆盖中间核定", old["gross"], decisions)
	}
	other := x.payGroup("OUTSIDE-321", "CALENDAR", 10)
	x.memberCalendar(other, month, "", "", "")
	transfer := func(from string, group, previous planBody) planBody {
		t.Helper()
		return x.b.call("POST", x.term+"/membership", planBody{"from": from, "correct": true, "expectedVersion": previous["revision"], "shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, foundation.NewID(), 200)
	}
	back := transfer("2027-04-10", g, transfer("2027-04-03", other, initial))
	next := correct(saved, "9", 200)
	scope(next)
	checkAcceptedEffect321(x, cal, g, saved, next, "2027-04-26")
	if v := next["value"].(planBody); len(v) != 1 || v["units"] != "9" {
		t.Fatal("部分读不得见到单价和单位")
	}
	trial := x.run(period, foundation.NewID())
	if trial["gross"] != "4729.50" {
		t.Fatal("6000 × 15 / 30 + 9 × 25.50 + 9000 × 5 / 30", trial["gross"])
	}
	original := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	if original["gross"] != "4704.00" || !slices.ContainsFunc(original["lines"].([]any), func(raw any) bool {
		line := raw.(planBody)
		return line["awardId"] == first["awardId"] && line["from"] == start && line["until"] == "2027-04-16" && line["covered"] == float64(15)
	}) {
		t.Error("旧试算原首段应保留十五天", original["gross"], original["lines"])
	}
	later := maps.Clone(target)
	later["businessAt"] = "2027-04-27"
	m.clerk.call("POST", path, planBody{"target": later, "directive": "OVERRIDE", "expectedRevision": next["revision"], "value": planBody{"units": "10"}}, foundation.NewID(), 403)
	transfer("2027-04-19", g, transfer("2027-04-17", other, back))
	row := m.clerk.call("GET", inputs+"?inputId="+saved["id"].(string), nil, "", 200)["items"].([]any)
	actions, _ := row[0].(planBody)["actions"].([]any)
	if len(row) != 1 || slices.Contains(actions, "correct") {
		t.Fatal("转出和转回后仅数量权不可保留隐藏量价", actions)
	}

	correct(next, "10", 403)
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 2 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 2 {
		t.Fatal("拒绝应零新增")
	}
	if v := m.clerk.call("GET", path+"/"+next["revision"].(string), nil, "", 200)["value"].(planBody); len(v) != 1 || v["units"] != "9" {
		t.Fatal("按原号只可见数量", v)
	}
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputRate", "inputUnit"}, nil, g)
	for i, record := range []planBody{saved, next} {
		v := m.clerk.call("GET", path+"/"+record["revision"].(string), nil, "", 200)["value"].(planBody)
		if v["units"] != []string{"8", "9"}[i] || v["rate"] != "25.5" || v["unit"] != "DAY" {
			t.Fatal("增权后按原号读两版", v)
		}
	}
	t.Log("核定16至25日、输入、仅改数量版、试算4704与4729.50", award["awardId"], saved["revision"], next["revision"], old["id"], trial["id"])
}

func TestPayrollOverrideOrdinaryWindow321(t *testing.T) {
	const start, join, day = "2027-04-01", "2027-04-16", "2027-04-20"
	const inputs = payrollAPI + "/inputs"
	x := newPayrollNamed(t, "MONTH", "321 月中首次生效的普通固定额")
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("FIXED-321", "CALENDAR", 10)
	late := x.membership(g, join, "当月中段归组", "")
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	continuing := planBody{"id": foundation.NewID(), "code": "MAY", "name": "下月起发", "method": "FIXED", "proration": "CALENDAR", "amount": "100", "months": []int{5}}
	cmd := planBody{"definitionId": g["definitionId"], "action": "create", "from": start, "elements": []planBody{continuing}}
	initial := x.b.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	id := foundation.NewID()
	fixed := planBody{"id": id, "code": "MID", "name": "月中固定额", "method": "FIXED", "proration": "CALENDAR", "amount": "200"}
	cmd["action"], cmd["from"], cmd["id"], cmd["expectedRevision"] = "insert", join, initial["id"], initial["revision"]
	cmd["elements"] = []planBody{continuing, fixed}
	middle := x.b.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	continuing["amount"] = "110"
	cmd["from"], cmd["expectedRevision"] = "2027-04-26", middle["revision"]
	last := x.b.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	target := planBody{"periodId": period, "calendarId": cal["id"], "assignmentId": x.id, "elementId": continuing["id"], "businessAt": day}
	data := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "value": planBody{"amount": "300"}}
	x.b.call("POST", inputs, data, foundation.NewID(), 409)
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 0 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 0 {
		t.Fatal("连续规则段内缺归属不得写入")
	}
	target["elementId"] = id
	options := x.b.call("POST", inputs+"/target-query", planBody{"periodId": period, "businessAt": day, "directive": "OVERRIDE"}, "", 200)["items"].([]any)
	want := initial["id"].(string) + "/" + id + "/" + join
	if len(options) != 1 || options[0].(planBody)["elementId"] != id || !slices.Equal(options[0].(planBody)["overrideTargets"].([]any), []any{want}) {
		t.Error("只应列出完整归组的月中普通实例", options)
	}
	saved := x.b.call("POST", inputs, data, foundation.NewID(), 200)
	if saved["overrideTarget"] != want || x.f.scalar("SELECT count(*) FROM payroll.once_input_revision WHERE revision=$1 AND applies=daterange('2027-04-16','2027-05-01','[)')", saved["revision"]) != 1 {
		t.Fatal("作用期必须跨无关改版保持后半月", saved["overrideTarget"])
	}
	rows := costRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	if costRows321(x) != rows {
		t.Fatal("月初缺归组，整期试算不得写入")
	}
	x.membership(g, start, "补齐月初归组", late["revision"].(string))
	after := x.run(period, foundation.NewID())
	original := x.b.call("GET", inputs+"/"+saved["id"].(string)+"/revisions/"+saved["revision"].(string), nil, "", 200)
	replay := x.b.call("GET", payrollAPI+"/trials/"+after["id"].(string)+"/replay", nil, "", 200)
	if original["overrideTarget"] != want || after["gross"] != "8300.00" || replay["gross"] != after["gross"] {
		t.Fatal("只覆盖后半月普通实例，8000+300", original["overrideTarget"], after["gross"], replay["gross"])
	}
	lookup := inputs + "/" + saved["id"].(string) + "/revisions/" + saved["revision"].(string)
	reader := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputAmount"}, nil, g)
	if visible := m.clerk.call("GET", lookup, nil, "", 200); visible["overrideTarget"] != want || visible["value"].(planBody)["amount"] != "300" {
		t.Fatal("按实际覆盖段读回金额与目标")
	}
	m.revoke(reader)
	m.clerk.call("GET", lookup, nil, "", 404)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, g)
	if projected := m.clerk.call("GET", lookup, nil, "", 200); projected["overrideTarget"] != want || projected["value"] != nil {
		t.Fatal("恢复目标读不恢复金额读")
	}
	t.Log("月中、无关改版、实际目标、覆盖修订、补齐后工资8300", middle["revision"], last["revision"], want, saved["revision"], after["id"])
}

func TestPayrollInputListFieldScope321(t *testing.T) {
	const start, inputs = "2027-04-01", payrollAPI + "/inputs"
	x := newPayrollNamed(t, "MONTH", "321 输入列表按读取字段")
	side := x.secondPost(start)
	x.permitPayroll()
	group := x.payGroup("FIELD-321", "CALENDAR", 10)
	other := x.payGroup("SIDE-321", "CALENDAR", 15)
	x.membership(group, start, "本月归组", "")
	side.membership(other, start, "兼岗归组", "")
	otherCal := x.memberCalendar(other, "2027-04", "", "", "")
	cal := x.memberCalendar(group, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	// The clerk creates the two main-assignment receipts before read grants change.
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group, other)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group, other)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group, other)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group, other)
	id := foundation.NewID()
	item := planBody{"id": id, "code": "EXTRA", "name": "独立附加", "method": "FIXED", "proration": "NONE", "amount": "100"}
	x.b.call("POST", ruleAPI, planBody{"definitionId": group["definitionId"], "action": "create", "from": start, "elements": []planBody{item}}, foundation.NewID(), 200)
	submit := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	entryRead := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	create := func(day, amount, key string) planBody {
		target := planBody{"assignmentId": x.id, "periodId": cal["periodId"], "calendarId": cal["id"], "elementId": id, "businessAt": day}
		return m.clerk.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": amount}}, key, 200)
	}
	request := foundation.NewID()
	first, second := create(start, "120", request), create("2027-04-20", "150", foundation.NewID())
	m.revoke(submit)
	m.revoke(entryRead)
	m.clerk.call("GET", inputs+"?pageSize=2", nil, "", 403)
	receipt := inputs + "/receipts/submit/" + request
	amountRead := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputAmount"}, nil, group)
	byID := "inputId=" + first["id"].(string)
	byRevision := inputs + "/" + first["id"].(string) + "/revisions/" + first["revision"].(string)
	filters := []string{"assignmentId=" + x.id, "periodId=" + cal["periodId"].(string), "calendarId=" + cal["id"].(string), "elementId=" + id}
	read := func(query string) planBody { return m.clerk.call("GET", inputs+"?"+query, nil, "", 200) }
	assert := func(targetRead bool) {
		t.Helper()
		list := read("pageSize=1&page=2")
		if list["total"] != float64(2) || list["page"] != float64(2) || len(list["items"].([]any)) != 1 {
			t.Fatal("获权金额列表分页", list["total"], list["page"])
		}
		wantLast := first["id"].(string)
		if !targetRead {
			wantLast = max(wantLast, second["id"].(string))
			front := read("pageSize=1&page=1")["items"].([]any)[0].(planBody)
			if front["id"] != min(first["id"].(string), second["id"].(string)) || front["target"] != nil {
				t.Error("只读金额第一页仅按原号")
			}
			t.Log("仅金额读页长一", front["id"], list["items"].([]any)[0].(planBody)["id"])
		}
		if list["items"].([]any)[0].(planBody)["id"] != wantLast {
			t.Error("按已获权业务日倒序，同日或日期不可见按原号排序", targetRead, wantLast)
		}
		byKey := read(byID)
		if byKey["total"] != float64(1) {
			t.Fatal("原号仍可定位")
		}
		for _, v := range []planBody{byKey["items"].([]any)[0].(planBody), m.clerk.call("GET", byRevision, nil, "", 200), m.clerk.call("GET", receipt, nil, "", 200)} {
			if v["id"] != first["id"] || v["value"].(planBody)["amount"] != "120" || (v["target"] != nil) != targetRead || v["directive"] != nil {
				t.Fatal("原号按实际字段回读", v["id"], targetRead)
			}
		}
		for _, filter := range filters {
			page := read(filter + "&pageSize=1&page=2")
			single := read(filter + "&" + byID)
			if targetRead {
				if page["total"] != float64(2) || page["page"] != float64(2) || page["items"].([]any)[0].(planBody)["id"] != first["id"] || single["total"] != float64(1) {
					t.Error("读目标后应按业务日倒序及原号筛选", filter)
				}
				continue
			}
			for _, v := range []planBody{page, single} {
				if v["total"] != float64(0) || v["page"] != float64(1) || len(v["items"].([]any)) != 0 {
					t.Error("仅金额读时目标条件不计入行、总数和页码", filter, v["total"], v["page"])
				}
			}
		}
	}
	assert(false)
	target := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, group)
	assert(true)
	m.revoke(target)
	assert(false)
	otherRead := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputAmount", "inputTarget"}, nil, other)
	var sideIDs []string
	for _, day := range []string{"2027-04-05", "2027-04-10", "2027-04-25"} {
		sideTarget := planBody{"elementId": id, "periodId": cal["periodId"], "assignmentId": side.id, "businessAt": day, "calendarId": otherCal["id"]}
		v := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": sideTarget, "directive": "ADD", "value": planBody{"amount": "200"}}, foundation.NewID(), 200)
		sideIDs = append(sideIDs, v["id"].(string))
	}
	common := "periodId=" + cal["periodId"].(string) + "&elementId=" + id
	mixed := func(full bool) {
		t.Helper()
		expected := []string{sideIDs[2], sideIDs[1], sideIDs[0]}
		if full {
			expected = []string{sideIDs[2], second["id"].(string), sideIDs[1], sideIDs[0], first["id"].(string)}
		}
		var ids []string
		for _, page := range []string{"1", "2", "3"} {
			v := read(common + "&pageSize=2&page=" + page)
			if v["total"] != float64(len(expected)) {
				t.Error("按获权目标计算总数", full, v["total"])
			}
			if !full && page == "3" {
				if v["page"] != float64(2) || len(v["items"].([]any)) != 1 {
					t.Error("末页只余一项", v["page"])
				}
				continue
			}
			for _, raw := range v["items"].([]any) {
				ids = append(ids, raw.(planBody)["id"].(string))
			}
		}
		if !slices.Equal(ids, expected) {
			t.Error("混合字段授权分页", full, ids)
		}
		named := read(common + "&assignmentId=" + x.id + "&calendarId=" + cal["id"].(string))
		if full {
			if named["total"] != float64(2) {
				t.Error("恢复主岗目标读后应有两行")
			}
		} else {
			unknown := read(common + "&assignmentId=" + foundation.NewID() + "&calendarId=" + cal["id"].(string))
			if named["total"] != float64(0) || named["total"] != unknown["total"] || named["page"] != unknown["page"] || len(named["items"].([]any)) != 0 || len(unknown["items"].([]any)) != 0 {
				t.Error("无目标读和无结果均为空页")
			}
		}
		if read(byID)["total"] != float64(1) || read("pageSize=1")["total"] != float64(5) {
			t.Fatal("金额原号和不按目标筛选的五项仍可读")
		}
		allExpected := expected
		if !full {
			aID, bID := first["id"].(string), second["id"].(string)
			allExpected = append(slices.Clone(expected), min(aID, bID), max(aID, bID))
		}
		var all []string
		for _, page := range []string{"1", "2", "3"} {
			v := read("pageSize=2&page=" + page)
			for _, row := range v["items"].([]any) {
				all = append(all, row.(planBody)["id"].(string))
			}
		}
		if !slices.Equal(all, allExpected) {
			t.Error("无筛选时可读业务日在前、其余只按原号", all, allExpected)
		}
		t.Log("无条件翻页", full, all)
		t.Log("混合授权、页内原号与组合筛选", full, ids, named["total"])
	}
	mixed(false)
	restored := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, group)
	mixed(true)
	m.revoke(restored)
	mixed(false)
	target = grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, group)
	mixed(true)
	m.revoke(target)
	mixed(false)
	// Change only a hidden date, from before all visible dates to after them.
	grantCalculationRole(m, x.b.subject, a.PayrollInputCorrect, nil, []string{"inputTarget"}, group)
	move := maps.Clone(first["target"].(planBody))
	move["businessAt"] = "2027-04-28"
	corrected := x.b.call("POST", inputs+"/"+first["id"].(string)+"/revisions", planBody{
		"expectedRevision": first["revision"], "target": move, "directive": "ADD", "value": planBody{"amount": "120"},
	}, foundation.NewID(), 200)
	mixed(false)
	for _, raw := range []planBody{read(byID)["items"].([]any)[0].(planBody), m.clerk.call("GET", byRevision, nil, "", 200), m.clerk.call("GET", receipt, nil, "", 200)} {
		if raw["value"].(planBody)["amount"] != "120" || raw["target"] != nil {
			t.Fatal("更正前后只可按号见金额")
		}
	}
	m.revoke(otherRead)
	assert(false)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputAmount", "inputTarget"}, nil, other)
	m.revoke(amountRead)
	if read(byID)["total"] != float64(0) || read("pageSize=2")["total"] != float64(3) {
		t.Fatal("撤主岗金额后只见兼岗")
	}
	for _, path := range []string{byRevision, receipt} {
		m.clerk.call("GET", path, nil, "", 404)
	}
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, group)
	current := read(common + "&" + byID)["items"].([]any)[0].(planBody)
	if current["target"].(planBody)["businessAt"] != move["businessAt"] || current["value"] != nil || current["revision"] != corrected["revision"] {
		t.Fatal("仅恢复目标后可筛选新日期，不应露出金额")
	}
	for _, path := range []string{byRevision, receipt} {
		v := m.clerk.call("GET", path, nil, "", 200)
		if v["target"].(planBody)["businessAt"] != start || v["value"] != nil || v["revision"] != first["revision"] {
			t.Fatal("恢复目标后原修订及请求仍为原日期且隐藏金额")
		}
	}
	t.Log("仅改隐藏日 04-01 到 04-28 后翻页、再撤金额、只恢复目标", request, corrected["revision"])
	t.Log("两件输入按金额、加读目标、撤回目标分阶段核列表及原号", first["id"], first["revision"], second["id"], second["revision"])
}

func checkAcceptedEffect321(x *payrollCase, cal, g, original, next planBody, until string) {
	x.t.Helper()
	for i, v := range []planBody{original, next} {
		var n, accepted, effect int
		must(x.t, x.f.admin.QueryRow(x.t.Context(), `SELECT count(*),
 count(*) FILTER(WHERE a.prior_effect_calendar_revision IS NULL AND a.period=daterange('2027-04-16',$4::date,'[)') AND a.group_id=$3 AND r.calendar_revision=$5 AND r.calendar_id=$6),
 count(*) FILTER(WHERE a.prior_effect_calendar_revision=$5 AND a.period=daterange('2027-04-16',$4::date,'[)') AND a.group_id=$3)
 FROM payroll.once_input_attribution a JOIN payroll.once_input_revision r ON (r.instance_id,r.revision)=(a.instance_id,a.input_revision)
 WHERE a.instance_id=$1 AND a.input_revision=$2`, x.f.instance, v["revision"], g["id"], until, cal["revision"], cal["id"]).Scan(&n, &accepted, &effect))
		if n != 1+i || accepted != 1 || effect != i {
			x.t.Fatal("核原件受理、旧作用和本次日历", n, accepted, effect)
		}
		x.t.Log("受理及旧作用记录、修订、组、日历修订及截止", accepted, effect, v["revision"], g["id"], cal["revision"], until)
	}
}
