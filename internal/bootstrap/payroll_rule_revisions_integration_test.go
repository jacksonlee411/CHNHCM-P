//go:build integration

package bootstrap_test

import (
	"maps"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleRestoredScope129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 恢复工资规则的真实范围")
	x.permitPayroll()
	const start, later, month = "2026-11-01", "2026-11-16", "2026-12"
	groupA := x.payGroup("RULE-RESTORED-A", "CALENDAR", 10)
	groupB := x.b.call("POST", payrollAPI+"/groups", planBody{
		"from": later, "code": "RULE-RESTORED-B", "name": "后半月工资组",
		"employerId": x.sample.entity, "definitionId": groupA["definitionId"], "basis": "CALENDAR", "payDay": 15,
	}, foundation.NewID(), 200)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA, groupB)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, groupA, groupB)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, groupA)

	firstID, retainedID := foundation.NewID(), foundation.NewID()
	first := planBody{"id": firstID, "code": "FIXED", "name": "固定工资项目", "method": "FIXED", "proration": "NONE", "amount": "100"}
	retained := planBody{"id": retainedID, "code": "RETAINED", "name": "被日历引用项目", "method": "FIXED", "proration": "NONE", "amount": "30"}
	const rules = payrollAPI + "/rules"
	command := planBody{"action": "create", "definitionId": groupA["definitionId"], "from": start, "elements": []planBody{first, retained}}
	initial := x.b.call("POST", rules, command, foundation.NewID(), 200)
	command["action"], command["id"], command["expectedRevision"], command["from"] = "insert", initial["id"], initial["revision"], later
	next := x.b.call("POST", rules, command, foundation.NewID(), 200)
	original := rules + "/" + initial["id"].(string) + "/revisions/" + initial["revision"].(string)
	m.clerk.call("GET", original, nil, "", 200)
	cal := x.memberCalendar(groupB, month, "", "", "")
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": groupB["id"], "month": month, "payDate": cal["payDate"], "expectedVersion": cal["revision"],
		"excludedElements": []string{retainedID}}, foundation.NewID(), 200)
	deleted := x.b.call("POST", rules, planBody{"id": initial["id"], "expectedRevision": next["revision"],
		"definitionId": groupA["definitionId"], "from": later, "action": "delete", "sourceRevision": next["revision"]}, foundation.NewID(), 200)

	x.b.call("GET", original, nil, "", 200)
	m.clerk.call("GET", original, nil, "", 404)
	m.clerk.call("GET", rules+"?definitionId="+groupA["definitionId"].(string)+"&businessAt=2026-11-20", nil, "", 404)
	updated := maps.Clone(first)
	updated["name"] = "更正项目名称"
	command["action"], command["sourceRevision"] = "correct", initial["revision"]
	command["expectedRevision"], command["from"], command["elements"] = deleted["revision"], start, []planBody{updated, retained}
	m.clerk.call("POST", rules, command, foundation.NewID(), 403)
	for _, table := range []string{"calculation_program_revision", "calculation_program_receipt"} {
		if count := x.f.scalar("SELECT count(*) FROM payroll."+table+" WHERE instance_id=$1 AND program_id=$2", x.f.instance, initial["id"]); count != 3 {
			t.Fatal("局部范围拒写应保留原三份修订和回执", table, count)
		}
	}

	remove := maps.Clone(command)
	remove["elements"] = []planBody{updated}
	x.b.call("POST", rules, remove, foundation.NewID(), 409)
	accepted := x.b.call("POST", rules, command, foundation.NewID(), 200)
	t.Logf("原规则 %v，后继删除 %v，后半月日历 %v，获权更正 %v", initial["revision"], deleted["revision"], cal["id"], accepted["revision"])
}

func TestPayrollRuleLabelsAndSourceEligibility129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 资格来源和规则显示名称")
	const start, later, month = "2027-04-01", "2027-04-16", "2027-04"
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+start, nil, "", 200)
	basic := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	_, allowance := newAllowance226(x, "R2-MEAL", "个人餐补", "100", "MONTH", "ASSIGNMENT", "MEAL", start)
	x.permitPayroll()
	group := x.payGroup("R2-LABELS", "CALENDAR", 10)
	x.b.call("POST", x.term+"/membership", planBody{"from": start, "basis": "餐补项目资格",
		"shares": []planBody{{"groupId": group["id"], "percent": "100", "eligibility": "EXCEPT:" + allowance["componentId"].(string)}}}, foundation.NewID(), 200)
	cal := x.memberCalendar(group, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)

	mealID, fixedID := foundation.NewID(), foundation.NewID()
	base := planBody{"id": foundation.NewID(), "code": "WAGE", "name": "实际基本工资", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": basic}
	meal := planBody{"id": mealID, "code": "MEAL-R2", "name": "实际个人餐补", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": allowance["componentId"]}
	fixed := planBody{"id": fixedID, "code": "FIXED-R2", "name": "原固定名称", "method": "FIXED", "proration": "NONE", "amount": "100"}
	small := planBody{"id": foundation.NewID(), "code": "SMALL-R2", "name": "分位对照原项目", "method": "FIXED", "proration": "CALENDAR", "amount": "2.47"}
	rules := payrollAPI + "/rules"
	cmd := planBody{"action": "create", "definitionId": group["definitionId"], "from": start, "elements": []planBody{base, meal, fixed, small}}
	first := x.b.call("POST", rules, cmd, foundation.NewID(), 200)
	const inputs = payrollAPI + "/inputs"
	input := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": "30"},
		"target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": mealID, "businessAt": "2027-04-20"}}, foundation.NewID(), 200)
	before := x.run(period, foundation.NewID())
	if before["gross"] != "8102.47" {
		t.Fatal("正常基薪和固定项目可计，资格排除的餐补与附加不计", before["gross"])
	}
	renamedBase, renamedMeal, renamedFixed, renamedSmall := maps.Clone(base), maps.Clone(meal), maps.Clone(fixed), maps.Clone(small)
	renamedBase["code"] = "ABSENCE"
	renamedMeal["code"] = "BASIC"
	renamedFixed["code"], renamedFixed["name"] = "FIXED-NEW", "新固定名称"
	renamedSmall["code"], renamedSmall["name"] = "SMALL-NEW", "分位对照新项目"
	cmd["action"], cmd["id"], cmd["expectedRevision"], cmd["from"] = "insert", first["id"], first["revision"], later
	cmd["elements"] = []planBody{renamedBase, renamedMeal, renamedFixed, renamedSmall}
	second := x.b.call("POST", rules, cmd, foundation.NewID(), 200)
	after := x.run(period, foundation.NewID())
	if after["gross"] != "8102.47" {
		t.Fatal("显示改名不应改变资格、固定额或计价分母", after["gross"])
	}
	labels := map[any]any{first["revision"]: "原固定名称", second["revision"]: "新固定名称"}
	for _, raw := range after["lines"].([]any) {
		line := raw.(planBody)
		if line["componentId"] != fixedID {
			continue
		}
		revision := line["calculation"].(planBody)["programRevision"]
		if labels[revision] != line["resultItemName"] || line["displayAmount"] != "50.00" {
			t.Fatal("两个各 50 元的分段须各存实际名称及规则原修订", line)
		}
		delete(labels, revision)
	}
	if len(labels) != 0 {
		t.Fatal("缺显示更名前或更名后的实际规则原行", labels)
	}
	old := x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string)+"/replay", nil, "", 200)
	if old["gross"] != "8102.47" {
		t.Fatal("名称改版后仍保留原试算金额", old["gross"])
	}
	t.Logf("资格排除输入 %v，两版规则 %v / %v，原试算 %v / %v", input["revision"], first["revision"], second["revision"], before["id"], after["id"])
}

func TestPayrollAdoptedWageAtRuleCut129(t *testing.T) {
	testPayrollAdoptedWageAtRuleCut129(t, "", "8000.01", 1)
}

func TestPayrollAdjustedWagesAtRuleCut129(t *testing.T) {
	testPayrollAdoptedWageAtRuleCut129(t, "8100.01", "8050.01", 2)
}

func testPayrollAdoptedWageAtRuleCut129(t *testing.T, adjusted, wantGross string, oldLineCount int) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "321 月中接入原额规则")
	const start, cut, month = "2027-04-01", "2027-04-16", "2027-04"
	x.award("FIRST", start, "8000.01", nil)
	if adjusted != "" {
		x.award("ADJUST", cut, adjusted, nil)
	}
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+start, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"]
	before := x.run(period, foundation.NewID())
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	rule := x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": cut,
		"elements": []planBody{{"id": foundation.NewID(), "code": "BASIC", "name": "沿用原基本工资",
			"method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component}},
	}, foundation.NewID(), 200)
	after := x.run(period, foundation.NewID())
	if before["gross"] != wantGross || after["gross"] != wantGross {
		t.Fatal("同一映射下的实际两段应合计后到分", before["gross"], after["gross"], wantGross)
	}
	oldLines, lines := before["lines"].([]any), after["lines"].([]any)
	if len(oldLines) != oldLineCount || len(lines) != 2 {
		t.Fatal("同一原采用应保留月中接入前后的实际分段", oldLines, lines)
	}
	adoptions := make(map[any]bool)
	for _, raw := range oldLines {
		adoptions[raw.(planBody)["adoptionId"]] = true
	}
	for _, raw := range lines {
		line := raw.(planBody)
		if !adoptions[line["adoptionId"]] {
			t.Fatal("两段仍须为同一原采用及各自明细", line)
		}
	}
	for _, original := range []planBody{before, after} {
		replay := x.b.call("GET", payrollAPI+"/trials/"+original["id"].(string)+"/replay", nil, "", 200)
		if replay["gross"] != wantGross {
			t.Fatal("原号重演须保留期末到分金额", replay["gross"])
		}
	}
	t.Logf("月中采用原额规则 %v，原采用 %v，接入前后工资 %v / %v，合计 %s", rule["revision"], adoptions, before["id"], after["id"], wantGross)
}

func TestPayrollMixedPublishedPurposesChooseExactOverride129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 同一组成项两种真实采用")
	const start, cut, month = "2027-04-01", "2027-04-16", "2027-04"
	base := x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	planPath := plans210 + "/" + x.plan
	plan := x.b.call("GET", planPath+"/on-date?businessAt="+start, nil, "", 200)
	prior := maps.Clone(plan["record"].(planBody))
	prior["sourceVersion"] = plan["sourceVersion"]
	component := component210(prior, "BASIC")
	allowance := fixed210("ACTUAL-USE", "后续个人待遇", "100", "MONTH")
	allowance["id"], allowance["entitlement"] = component["id"], "ASSIGNMENT"
	next := x.b.call("POST", planPath, command210("ADD", prior, cut,
		planBody{"components": []planBody{allowance}}), foundation.NewID(), 200)
	x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
		"planId": x.plan, "componentId": component["id"], "planRevision": next["revision"],
		"payAssignment": x.id, "from": cut, "mode": "FIXED", "amount": "100",
	}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE",
		"item": "MEAL", "from": start, "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, foundation.NewID(), 200)
	x.permitPayroll()
	group := x.payGroup("MIXED-USE", "CALENDAR", 10)
	x.b.call("POST", x.term+"/membership", planBody{"from": start, "basis": "仅基本工资有效",
		"shares": []planBody{{"groupId": group["id"], "percent": "100", "eligibility": "BASE_ONLY"}}}, foundation.NewID(), 200)
	cal := x.memberCalendar(group, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)

	element := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": group["definitionId"], "from": start,
		"elements": []planBody{{"id": element, "code": "ACTUAL-USE", "name": "实际原额",
			"method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component["id"]}},
	}, foundation.NewID(), 200)
	const inputs = payrollAPI + "/inputs"
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": element, "businessAt": "2027-04-20"}
	choices := x.b.call("POST", inputs+"/target-query", planBody{
		"periodId": period, "businessAt": "2027-04-20", "directive": "OVERRIDE",
	}, "", 200)["items"].([]any)
	if len(choices) != 1 {
		t.Fatal("预期一个实际任职、日历及项目", choices)
	}
	overrides := choices[0].(planBody)["overrideTargets"].([]any)
	basicTarget := "award/" + base["awardId"].(string)
	var allowanceTarget string
	for _, target := range overrides {
		if target != basicTarget {
			allowanceTarget = target.(string)
		}
	}
	if len(overrides) != 2 || allowanceTarget == "" {
		t.Fatal("同一组成项须有各自的基本与个人待遇原号", overrides)
	}
	put := func(chosen string) planBody {
		return x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE",
			"overrideTarget": chosen, "value": planBody{"amount": "300"}}, foundation.NewID(), 200)
	}
	restricted := put(allowanceTarget)
	original := x.run(period, foundation.NewID())
	if original["gross"] != "8000.00" {
		t.Fatal("仅基本工资组下，选中被排除的待遇不可覆盖基本工资", original["gross"])
	}
	allowed := put(basicTarget)
	current := x.run(period, foundation.NewID())
	if current["gross"] != "300.00" {
		t.Fatal("允许的确切基本工资覆盖应替换整个普通实例", current["gross"])
	}
	stop := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "STOP",
		"stopUntil": "2027-04-21"}, foundation.NewID(), 200)
	stopped := x.run(period, foundation.NewID())
	if stopped["gross"] != "7733.33" {
		t.Fatal("元素停止应挡住该日可计的基本工资和原额覆盖", stopped["gross"])
	}
	replay := x.b.call("GET", payrollAPI+"/trials/"+current["id"].(string)+"/replay", nil, "", 200)
	if replay["gross"] != "300.00" {
		t.Fatal("停止生效后原覆盖结果仍按原号重演", replay["gross"])
	}
	t.Logf("被排除和获权的覆盖原件 %v / %v，停止原件 %v，工资原号 %v / %v / %v",
		restricted["revision"], allowed["revision"], stop["revision"], original["id"], current["id"], stopped["id"])
}

func TestPayrollStopsStaleOverrideOnWithdrawnWage129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 撤回调薪及停止原覆盖")
	const start, cut, month = "2027-04-01", "2027-04-16", "2027-04"
	x.award("FIRST", start, "8000", nil)
	adjusted := x.award("ADJUST", cut, "8100", nil)
	x.mapping(1, "")
	x.permitPayroll()
	group := x.payGroup("WITHDRAW-OVERRIDE", "CALENDAR", 10)
	x.membership(group, start, "常规基本工资", "")
	cal := x.memberCalendar(group, month, "", "", "")
	period := cal["periodId"].(string)
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+start, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"]
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	element := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": group["definitionId"], "from": start,
		"elements": []planBody{{"id": element, "code": "WITHDRAW-WAGE", "name": "按原核定计薪",
			"method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component}},
	}, foundation.NewID(), 200)
	const inputs = payrollAPI + "/inputs"
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": element, "businessAt": "2027-04-20"}
	override := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target,
		"directive": "OVERRIDE", "overrideTarget": "award/" + adjusted["awardId"].(string), "value": planBody{"amount": "300"},
	}, foundation.NewID(), 200)
	old := x.run(period, foundation.NewID())
	if old["gross"] != "4300.00" {
		t.Fatal("旧覆盖只替换被选中的后继核定范围", old["gross"])
	}
	x.award("WITHDRAW", cut, "", adjusted)
	other := func(original *payrollCase) *payrollCase {
		x := *original
		x.sample.person = x.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "321 正常任职", "primaryDocument": planBody{"kind": "passport", "number": foundation.NewID()}}, "", 200)["id"].(string)
		x.sample.hire = x.b.call("POST", "/api/v1/hires", planBody{"person": x.sample.person, "employer": x.sample.entity, "department": x.sample.dep, "job": x.sample.job, "grade": x.grade, "arrival": start, "location": x.sample.locations[0], "notice": "321 合成任用"}, foundation.NewID(), 200)
		x.id = x.sample.hire["assignment"].(string)
		x.term = payrollAPI + "/assignments/" + x.id
		x.pay = "/api/v1/compensation/assignments/" + x.id + "/base-pay"
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, x.id)
		return &x
	}(x)
	other.membership(group, start, "另人正常归组", "")
	other.award("FIRST", start, "6000", nil)
	otherTrial := other.run(period, foundation.NewID())
	desk := payrollAPI + "/workbench?period=" + period
	for _, query := range []string{"", "&assignment=" + x.id, "&assignment=" + other.id} {
		list := x.b.call("GET", desk+query, nil, "", 200)["terms"].([]any)
		if query == "" && len(list) != 2 || query != "" && len(list) != 1 {
			t.Fatal("覆盖冲突不应影响其他行", len(list))
		}
		for _, raw := range list {
			row := raw.(planBody)
			if row["assignmentId"] == x.id {
				if row["issue"] == nil || row["canRun"] != false || row["runAllowed"] != false || row["combinedGross"] != nil || row["runMembers"] != nil {
					t.Fatal("失效覆盖须留行待核", row)
				}
			} else if row["assignmentId"] != other.id || row["canRun"] != true || row["combinedGross"] != "6000.00" || row["latest"].(planBody)["id"] != otherTrial["id"] {
				t.Fatal("无关人员仍可核算", row)
			}
		}
	}
	beforeBlocked := x.f.scalar("SELECT count(*) FROM payroll.trial")
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != beforeBlocked {
		t.Fatal("覆盖原件已变化时应待核且零新增")
	}
	stop := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target,
		"directive": "STOP", "stopUntil": "2027-04-21"}, foundation.NewID(), 200)
	current := x.run(period, foundation.NewID())
	if current["gross"] != "7733.33" {
		t.Fatal("停止优先压住原覆盖，恢复的原额仍有 29 天可计", current["gross"])
	}
	replay := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	if replay["gross"] != "4300.00" {
		t.Fatal("撤回和停止均保留原覆盖试算", replay["gross"])
	}
	t.Logf("被撤后继 %v，覆盖 %v，停止 %v，原号 %v / %v", adjusted["revision"], override["revision"], stop["revision"], old["id"], current["id"])
}

func TestPayrollRuleSourceFrequencyPeriods129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则按原额实际覆盖期核分母")
	const april, may = "2027-04-01", "2027-05-01"
	monthly, daily := fixed210("APR-M", "四月月额", "120", "MONTH"), fixed210("APR-D", "四月日额", "30", "DAY")
	plan := x.b.call("POST", plans210, newPlan210("PAY-FREQ-129", planBody{"mode": "ENTERPRISE"}, monthly, daily), foundation.NewID(), 200)
	allowances := "/api/v1/compensation/assignments/" + x.id + "/allowances"
	award := x.b.call("POST", allowances, planBody{"planId": plan["objectId"], "componentId": daily["id"], "planRevision": plan["revision"], "payAssignment": x.id, "from": april, "mode": "FIXED", "amount": "30"}, foundation.NewID(), 200)
	nextDaily, nextMonthly := fixed210("APR-M", "四月月额", "120", "DAY"), fixed210("APR-D", "四月日额", "30", "MONTH")
	nextDaily["id"], nextMonthly["id"] = monthly["id"], daily["id"]
	laterPlan := x.b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, may, planBody{"components": []planBody{nextDaily, nextMonthly}}), foundation.NewID(), 200)
	x.permitPayroll()
	group := x.payGroup("PG-FREQ-129", "CALENDAR", 10)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	base, ratio := foundation.NewID(), foundation.NewID()
	elements := func(component any) []planBody {
		return []planBody{
			{"id": base, "code": "ORIGINAL", "name": "实际原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component},
			{"id": ratio, "code": "CAPPED", "name": "全期上限", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "maximum": "10",
				"bases": []planBody{{"elementId": base, "scope": "COVERED"}}},
		}
	}
	reject := func(form planBody) {
		t.Helper()
		before, key := ruleCounts(x), foundation.NewID()
		x.b.call("POST", ruleAPI, form, key, 422)
		x.b.call("GET", ruleAPI+"/receipts/"+key, nil, "", 404)
		if after := ruleCounts(x); after != before {
			t.Fatal("分母未获证明时不应增加修订或成功回执", before, after)
		}
	}
	form := planBody{"action": "create", "definitionId": group["definitionId"], "from": april, "elements": elements(monthly["id"])}
	reject(form) // The open interval also contains May's daily amount.
	form["from"], form["elements"] = may, elements(daily["id"])
	reject(form) // Fixed daily award still payable after the catalog changes.
	x.b.call("POST", allowances, planBody{"planId": plan["objectId"], "componentId": daily["id"], "planRevision": laterPlan["revision"], "payAssignment": x.id, "from": may, "mode": "FIXED", "withdraw": true, "allowanceId": award["allowanceId"], "expectedVersion": award["revision"]}, foundation.NewID(), 200)
	later := x.b.call("POST", ruleAPI, form, foundation.NewID(), 200)
	form["id"], form["expectedRevision"], form["action"], form["from"] = later["id"], later["revision"], "insert", april
	reject(form) // April is daily even though the latest registration is monthly.
	form["elements"] = elements(monthly["id"])
	prior := x.b.call("POST", ruleAPI, form, foundation.NewID(), 200)
	if prior["until"] != may {
		t.Fatal("四月原额不含五月", prior)
	}
	form["expectedRevision"], form["action"], form["sourceRevision"] = prior["revision"], "correct", prior["revision"]
	form["elements"].([]planBody)[1]["maximum"] = "9"
	corrected := x.b.call("POST", ruleAPI, form, foundation.NewID(), 200)
	// One component can be used for basic pay and for a recurring allowance
	// on different dates within the same effective rule period.
	path := plans210 + "/" + x.plan
	original := x.b.call("GET", path+"/on-date?businessAt="+april, nil, "", 200)
	record := maps.Clone(original["record"].(planBody))
	record["sourceVersion"] = original["sourceVersion"]
	mixed := fixed210("MIXED-DAY", "后半月日额", "25", "DAY")
	mixed["id"] = component210(record, "BASIC")["id"]
	x.b.call("POST", path, command210("ADD", record, "2027-04-16", planBody{"components": []planBody{mixed}}), foundation.NewID(), 200)
	form["expectedRevision"], form["sourceRevision"], form["elements"] = corrected["revision"], corrected["revision"], elements(mixed["id"])
	reject(form)
	reject(planBody{"action": "delete", "id": later["id"], "definitionId": group["definitionId"], "from": may,
		"expectedRevision": corrected["revision"], "sourceRevision": later["revision"]})
	t.Logf("同一组成项按四月及五月实际频率核验，四月 %v→%v，五月 %v，规则写入 %v", prior["revision"], corrected["revision"], later["revision"], ruleCounts(x))
}
