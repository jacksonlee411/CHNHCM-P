//go:build integration

package bootstrap_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	prepare := func(trial planBody, amount string, cents float64) planBody {
		t.Helper()
		if trial["gross"] != amount {
			t.Fatal("试算金额", trial["gross"], amount)
		}
		x.assess226(month, amount, "0")
		candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, foundation.NewID(), 200)
		var total, smallTotal float64
		splitCents := map[string]float64{}
		for _, v := range candidate["earnings"].([]any) {
			row := v.(planBody)
			total += row["cents"].(float64)
			if row["item"] == "SMALL-R2" || row["item"] == "SMALL-NEW" {
				smallTotal += row["cents"].(float64)
				splitCents[row["item"].(string)] = row["cents"].(float64)
			}
		}
		if cents == 810247 && (len(splitCents) != 2 || splitCents["SMALL-R2"] != 124 || splitCents["SMALL-NEW"] != 123) {
			t.Fatal("前后半月依次为1.24与1.23，不受显示编号排序影响", splitCents)
		}
		if cents == 810248 && (len(splitCents) != 1 || splitCents["SMALL-R2"] != 248) {
			t.Fatal("同一编号两个项目各为1.24", splitCents)
		}
		if candidate["grossCents"] != cents || candidate["netCents"] != cents || total != cents || smallTotal != cents-810000 {
			t.Fatal("封存准备与试算不符", candidate["grossCents"], candidate["netCents"], total, smallTotal)
		}
		return candidate
	}
	one := prepare(after, "8102.47", 810247)
	// Same display code, distinct stable elements. Each exact 1.235
	// rounds separately, unlike two halves of one renamed element.
	different := maps.Clone(small)
	different["id"] = foundation.NewID()
	cmd["action"], cmd["expectedRevision"], cmd["sourceRevision"] = "correct", second["revision"], second["revision"]
	cmd["elements"] = []planBody{renamedBase, renamedMeal, renamedFixed, different}
	third := x.b.call("POST", rules, cmd, foundation.NewID(), 200)
	split := x.run(period, foundation.NewID())
	two := prepare(split, "8102.48", 810248)
	checkSmall := func(trial planBody, last string) {
		t.Helper()
		want := map[any]string{start: "1.24", later: last}
		for _, raw := range trial["lines"].([]any) {
			row := raw.(planBody)
			if row["componentId"] != small["id"] && row["componentId"] != different["id"] {
				continue
			}
			if row["displayAmount"] != want[row["from"]] {
				t.Errorf("原号 %v 的 %v 应为 %s，实收 %v", trial["id"], row["from"], want[row["from"]], row["displayAmount"])
			}
			delete(want, row["from"])
		}
		if len(want) != 0 {
			t.Fatal("缺半月原行", want)
		}
	}
	checkSmall(after, "1.23")
	checkSmall(split, "1.24")
	comp := x.b.call("GET", payrollAPI+"/trials/"+split["id"].(string)+"/comparison?previousTrialId="+after["id"].(string), nil, "", 200)
	wantDelta := map[string]string{"REMOVED": "-1.23", "ADDED": "1.24"}
	for _, raw := range comp["rows"].([]any) {
		row := raw.(planBody)
		change := row["change"].(string)
		if change == "PAIRED" && row["difference"] == "0.00" {
			continue
		}
		if delta, ok := wantDelta[change]; !ok || row["difference"] != delta {
			t.Errorf("原行增减差额不符，应按实际分位核对 %v", row)
		}
		delete(wantDelta, change)
	}
	if len(wantDelta) != 0 || comp["difference"] != "0.01" {
		t.Error("替换后半月项目应多一分", wantDelta, comp["difference"])
	}
	original := x.b.call("GET", payrollAPI+"/trials/"+after["id"].(string)+"/replay", nil, "", 200)
	if original["gross"] != "8102.47" || !reflect.DeepEqual(original["lines"], after["lines"]) {
		t.Fatal("同额核对后旧试算原行丢失")
	}
	checkSmall(original, "1.23")
	t.Log("同项目换编号准备8102.47、同编号换项目规则、试算、准备8102.48", one["id"], third["revision"], split["id"], two["id"])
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

func newMixedAmounts321(t *testing.T) (*payrollCase, planBody, string, string) {
	t.Helper()
	x, component, base, decision := mixedDecisions321(t)
	return x, component, "award/" + base["awardId"].(string), "award/" + decision["allowanceId"].(string)
}

func mixedDecisions321(t *testing.T) (*payrollCase, planBody, planBody, planBody) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "321 同一组成项两种真实采用")
	const start, cut = start321, middle321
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
	decision := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
		"planId": x.plan, "componentId": component["id"], "planRevision": next["revision"],
		"payAssignment": x.id, "from": cut, "mode": "FIXED", "amount": "100",
	}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE",
		"item": "MEAL", "from": start, "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, foundation.NewID(), 200)
	x.permitPayroll()
	return x, component, base, decision
}

func TestPayrollMixedPublishedPurposesChooseExactOverride129(t *testing.T) {
	x, component, basicTarget, allowanceTarget := newMixedAmounts321(t)
	const start, month = start321, "2027-04"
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

	preview := rulePreview(x.b, group["definitionId"].(string), start, start, "create", "", 200)
	choicesByPurpose := preview["sourceComponents"].([]any)
	if len(choicesByPurpose) != 2 {
		t.Fatal("同号两种用途都需列出", preview)
	}
	for i, purpose := range []string{"RECURRING_ALLOWANCE", "BASE_PAY"} {
		row := choicesByPurpose[i].(planBody)
		if len(row) != 5 || row["id"] != component["id"] || row["purpose"] != purpose || row["planCode"] != "BASIC-223" {
			t.Fatal("同制度沿用原号", row)
		}
	}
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
	if len(overrides) != 2 || !slices.Contains(overrides, any(basicTarget)) || !slices.Contains(overrides, any(allowanceTarget)) {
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
	side := x.secondPost(start)
	side.membership(group, start, "同人兼岗归组", "")
	side.award("FIRST", start, "2200", nil)
	sideTrial := side.run(period, foundation.NewID())
	other := hirePayrollEmployee(x, "321 正常任职", start)
	other.membership(group, start, "另人正常归组", "")
	other.award("FIRST", start, "6000", nil)
	otherTrial := other.run(period, foundation.NewID())
	desk := payrollAPI + "/workbench?period=" + period
	for _, query := range []string{"", "&assignment=" + x.id, "&assignment=" + other.id, "&assignment=" + side.id} {
		list := x.b.call("GET", desk+query, nil, "", 200)["terms"].([]any)
		if query == "" && len(list) != 3 || query != "" && len(list) != 1 {
			t.Fatal("覆盖冲突不应影响其他行", len(list))
		}
		for _, raw := range list {
			row := raw.(planBody)
			if row["assignmentId"] == x.id {
				if row["issue"] == nil || row["canRun"] != false || row["runAllowed"] != false || row["combinedGross"] != nil || row["runMembers"] != nil {
					t.Fatal("失效覆盖须留行待核", row)
				}
			} else if row["assignmentId"] == side.id {
				if row["canRun"] != true || row["combinedGross"] != nil || row["runMembers"] != nil || row["latest"].(planBody)["id"] != sideTrial["id"] {
					t.Fatal("同人正常岗可办但不提供部分合计和联算", row)
				}
			} else if row["assignmentId"] != other.id || row["canRun"] != true || row["combinedGross"] != "6000.00" || row["latest"].(planBody)["id"] != otherTrial["id"] {
				t.Fatal("无关人员仍可核算", row)
			}
		}
	}
	beforeBlocked := x.f.scalar("SELECT count(*) FROM payroll.trial")
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	x.b.call("POST", payrollAPI+"/trial-batches", planBody{"assignments": []string{x.id, side.id}, "periodId": period}, foundation.NewID(), 409)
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

func TestPayrollRuleMeaningfulCorrection321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 更正需有实际变化")
	x.permitPayroll()
	group := x.payGroup("321-MONTHS", "CALENDAR", 12)
	const day = "2027-04-01"
	manager := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(manager, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(manager, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	fixed := func(code string) planBody {
		return planBody{"id": foundation.NewID(), "code": code, "name": "月额" + code, "method": "FIXED", "proration": "NONE", "amount": "100"}
	}
	m, n := fixed("M"), fixed("N")
	m["months"] = []int{1, 2}
	create := planBody{"action": "create", "definitionId": group["definitionId"], "from": day, "elements": []planBody{m, n}}
	original := x.b.call("POST", ruleAPI, create, foundation.NewID(), 200)
	counts := func() [4]int {
		c := ruleCounts(x)
		return [4]int{c[0], c[1], x.f.scalar("SELECT count(*) FROM payroll.calculation_rule WHERE instance_id=$1", x.f.instance), c[2]}
	}
	form := func(v planBody, items ...planBody) planBody {
		return planBody{"action": "correct", "id": v["id"], "definitionId": group["definitionId"], "from": day, "sourceRevision": v["revision"], "expectedRevision": v["revision"], "elements": items}
	}
	reject := func(key string, in planBody, status int, unchanged bool) {
		t.Helper()
		before := counts()
		result := x.b.call("POST", ruleAPI, in, key, status)
		if got := counts(); got != before {
			t.Fatal("拒绝后多写", before, got)
		}
		if unchanged {
			msg, _ := result["message"].(string)
			if !strings.Contains(msg, "没有变化") {
				t.Fatal("空更正错误原因不符", result)
			}
		}
	}
	initial := counts()
	change := maps.Clone(m)
	change["amount"], change["months"] = "120", []int{2, 1}
	k := foundation.NewID()
	sent := form(original, change, n)
	v := x.b.call("POST", ruleAPI, sent, k, 200)
	updated := counts()
	if replay := x.b.call("POST", ruleAPI, sent, k, 200); replay["revision"] != v["revision"] || counts() != updated {
		t.Fatal("同键原序重送", replay)
	}
	sorted := maps.Clone(change)
	sorted["months"] = []int{1, 2}
	reject(k, form(original, sorted, n), 409, false)
	fresh := x.b.call("GET", ruleAPI+"/"+v["id"].(string)+"/revisions/"+v["revision"].(string), nil, "", 200)
	if fresh["revision"] != v["revision"] {
		t.Fatal("重开原件未命中", fresh)
	}
	blank := maps.Clone(n)
	blank["months"] = []int{}
	for _, left := range []planBody{sorted, change} {
		for _, right := range []planBody{n, blank} {
			exact := maps.Clone(left)
			exact["amount"] = "120.00"
			reject(foundation.NewID(), form(fresh, exact, right), 409, true)
		}
	}
	for _, months := range [][]int{{0}, {13}, {2, 2}} {
		invalid := maps.Clone(change)
		invalid["months"] = months
		reject(foundation.NewID(), form(fresh, invalid, n), 422, false)
	}
	if counts() != updated {
		t.Fatal("空更正、非法月份、重送计数发生变化", counts(), updated)
	}
	real := maps.Clone(change)
	real["months"] = []int{1, 3}
	actual := x.b.call("POST", ruleAPI, form(fresh, real, n), foundation.NewID(), 200)
	ordered := x.b.call("POST", ruleAPI, form(actual, n, real), foundation.NewID(), 200)
	if counts() != [4]int{1, 4, 8, 4} || actual["revision"] == ordered["revision"] {
		t.Fatal("真改月份与处理先后应分别成功", counts())
	}
	t.Log("首次、改额、真改月、换序", original["revision"], v["revision"], actual["revision"], ordered["revision"], "对象、修订、项目、回执", initial, updated, counts())

	// Reopen a persisted pair of references and two named rounding rules.
	// Neither list has processing semantics. The basis scope does.
	a := planBody{"elementId": m["id"], "scope": "FULL_PERIOD"}
	b := planBody{"elementId": n["id"], "scope": "COVERED"}
	cents := planBody{"id": foundation.NewID(), "name": "已覆盖到分", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 2}
	integer := planBody{"id": foundation.NewID(), "name": "已覆盖到元", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 0}
	left, right := maps.Clone(n), maps.Clone(real)
	left["roundingId"], right["roundingId"] = cents["id"], integer["id"]
	ratio := planBody{"id": foundation.NewID(), "code": "RATIO", "name": "双基数", "method": "PERCENTAGE", "proration": "NONE", "percent": "5"}
	command := func(previous planBody, bases, rounding []planBody) planBody {
		r := maps.Clone(ratio)
		r["bases"] = bases
		in := form(previous, left, right, r)
		in["roundingRules"] = rounding
		return in
	}
	first := x.b.call("POST", ruleAPI, command(ordered, []planBody{a, b}, []planBody{cents, integer}), foundation.NewID(), 200)
	opened := x.b.call("GET", ruleAPI+"/"+first["id"].(string)+"/revisions/"+first["revision"].(string), nil, "", 200)
	pair := func(v any) []planBody {
		t.Helper()
		rows := v.([]any)
		if len(rows) != 2 {
			t.Fatal("应从原件读到两条", v)
		}
		return []planBody{rows[0].(planBody), rows[1].(planBody)}
	}
	savedRatio := opened["elements"].([]any)[2].(planBody)
	if savedRatio["id"] != ratio["id"] {
		t.Fatal("原件处理顺序不符", savedRatio)
	}
	bases := pair(savedRatio["bases"])
	rounds := pair(opened["roundingRules"])
	reversedBases := []planBody{bases[1], bases[0]}
	reverse := []planBody{rounds[1], rounds[0]}
	reject(foundation.NewID(), command(opened, reversedBases, rounds), 409, true)
	reject(foundation.NewID(), command(opened, bases, reverse), 409, true)
	reject(foundation.NewID(), command(opened, reversedBases, reverse), 409, true)
	scope := maps.Clone(a)
	scope["scope"] = "COVERED"
	changed := x.b.call("POST", ruleAPI, command(opened, []planBody{b, scope}, reverse), foundation.NewID(), 200)
	if counts() != [4]int{1, 6, 14, 6} || changed["revision"] == first["revision"] {
		t.Fatal("基数范围真改只应追加一次", counts())
	}
	t.Log("两基数和两条取整互换不增，整期转覆盖范围新增一版", first["revision"], changed["revision"], counts())
}

func checkBasisDesk321(t *testing.T, x *payrollCase, period string, canRun bool) {
	t.Helper()
	var issue any
	if !canRun {
		issue = "计薪依据待核"
	}
	checkTrialDesk321(t, x, period, issue)
}

type trialWrites321 struct {
	costs                    [5]int
	adopted, time, decisions int
}

func trialRows321(x *payrollCase) trialWrites321 {
	return trialWrites321{
		costs:     costRows321(x),
		adopted:   x.f.scalar("SELECT count(*) FROM payroll.adoption"),
		time:      x.f.scalar("SELECT count(*) FROM payroll.time_adoption"),
		decisions: x.f.scalar("SELECT count(*) FROM payroll.trial_calculation_decision"),
	}
}

func checkTrialDesk321(t *testing.T, x *payrollCase, period string, issue any) {
	t.Helper()
	canRun := issue == nil
	before := trialRows321(x)
	for _, suffix := range []string{"", "&assignment=" + x.id} {
		rows := x.b.call("GET", payrollAPI+"/workbench?period="+period+suffix, nil, "", 200)["terms"].([]any)
		if len(rows) != 1 {
			t.Fatal("工资工作台应有本岗", len(rows))
		}
		row := rows[0].(planBody)
		if row["assignmentId"] != x.id || row["canRun"] != canRun || row["issue"] != issue {
			t.Error("列表及详情试算许可及提示不符", suffix, canRun, issue, row["canRun"], row["issue"])
		}
	}
	if trialRows321(x) != before {
		t.Fatal("工作台读口不得新增工资或采用")
	}
}

func TestPayrollMissingRequiredFullBasis321(t *testing.T) {
	const day = "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "321 全期原额缺项")
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("BASIS-321", "CALENDAR", 10)
	x.membership(g, day, "当月归组", "")
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, g)
	source := fixed210("BASIS-X", "津贴基数", "5300", "MONTH")
	source["entitlement"] = "ASSIGNMENT"
	plan := x.b.call("POST", plans210, newPlan210("BASIS-321", planBody{"mode": "ENTERPRISE"}, source), foundation.NewID(), 200)
	recurringMapping228(x, source, day)
	checkBasisDesk321(t, x, period, true)
	initial := x.run(period, foundation.NewID())
	if initial["gross"] != "8000.00" {
		t.Fatal("无依赖的原工资", initial["gross"])
	}
	id := foundation.NewID()
	item := planBody{"id": id, "code": "X", "name": "津贴原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": source["id"]}
	percent := planBody{"id": foundation.NewID(), "code": "PCT", "name": "全期比例", "method": "PERCENTAGE", "percent": "10", "proration": "NONE", "minimum": "600", "bases": []planBody{{"elementId": id, "scope": "FULL_PERIOD"}}}
	rule := x.b.call("POST", ruleAPI, planBody{"definitionId": g["definitionId"], "action": "create", "from": day, "elements": []planBody{item, percent}}, foundation.NewID(), 200)
	rows := costRows321(x)
	checkBasisDesk321(t, x, period, false)
	status, v, err := x.b.response("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID())
	must(t, err)
	if status != 409 || costRows321(x) != rows {
		t.Error("无前序原额不得发放保底", status, v["gross"], rows, costRows321(x))
	}
	path := payrollAPI + "/inputs"
	zero := x.b.call("POST", path, planBody{"entryKey": foundation.NewID(), "target": planBody{"periodId": period, "businessAt": day, "assignmentId": x.id, "calendarId": cal["id"], "elementId": id}, "directive": "ZERO"}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	explicit := x.run(period, foundation.NewID())
	if explicit["gross"] != "8000.00" {
		t.Fatal("前序已核零额不得套用下限", explicit["gross"])
	}
	cancelled := x.b.call("POST", path+"/"+zero["id"].(string)+"/withdrawals", planBody{"expectedRevision": zero["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, false)
	rows = costRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	if costRows321(x) != rows {
		t.Fatal("撤回算零以后缺少全期依据，试算须零新增")
	}
	t.Log("前序明确零、试算8000、撤回后再待核", zero["revision"], explicit["id"], cancelled["revision"])
	grant := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{"planId": plan["objectId"], "componentId": source["id"], "planRevision": plan["revision"], "payAssignment": x.id, "from": day, "mode": "FIXED", "amount": "5300"}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	updated := x.run(period, foundation.NewID())
	if updated["gross"] != "13900.00" {
		t.Fatal("8000 + 5300 + 600", updated["gross"])
	}
	prior := x.b.call("GET", payrollAPI+"/trials/"+initial["id"].(string)+"/replay", nil, "", 200)
	if prior["gross"] != "8000.00" {
		t.Fatal("原试算应可回放", prior["gross"])
	}
	t.Log("缺原额返回", status, "原工资、规则、津贴、试算13900.00", initial["id"], rule["revision"], grant["revision"], updated["id"])
}

func TestPayrollDatedOnlyBasis321(t *testing.T) {
	const start, later, day = "2027-04-01", "2027-04-16", "2027-04-20"
	x := newPayrollNamed(t, "MONTH", "321 有前序原件，日期片未发生")
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("DATED-321", "CALENDAR", 10)
	x.membership(g, start, "按月计薪", "")
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	id := foundation.NewID()
	item := planBody{"id": id, "code": "EXTRA", "name": "五月常规", "method": "FIXED", "proration": "CALENDAR", "months": []int{5}, "amount": "100"}
	ratio := planBody{"id": foundation.NewID(), "code": "RATIO", "name": "按前序实际值计", "method": "PERCENTAGE", "percent": "10", "proration": "CALENDAR", "bases": []planBody{{"elementId": id, "scope": "FULL_PERIOD"}}}
	unused := planBody{"id": foundation.NewID(), "code": "OTHER", "name": "无关边界", "method": "FIXED", "proration": "NONE", "months": []int{5}, "amount": "11"}
	command := planBody{"definitionId": g["definitionId"], "action": "create", "from": start, "elements": []planBody{item, ratio, unused}}
	first := x.b.call("POST", ruleAPI, command, foundation.NewID(), 200)
	added := x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": id, "businessAt": day}, "directive": "ADD", "value": planBody{"amount": "30"}}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	before := x.run(period, foundation.NewID())
	unused["amount"] = "12"
	command["action"], command["from"], command["id"], command["expectedRevision"] = "insert", later, first["id"], first["revision"]
	second := x.b.call("POST", ruleAPI, command, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	after := x.run(period, foundation.NewID())
	if before["gross"] != "8033.00" || after["gross"] != before["gross"] {
		t.Fatal("8000 + 30 + 3", before["gross"], after["gross"])
	}
	values := map[string]string{}
	for _, raw := range after["lines"].([]any) {
		line := raw.(planBody)
		if line["resultItem"] == "RATIO" {
			values[line["from"].(string)] = line["displayAmount"].(string)
		}
	}
	if values[start] != "0.00" || values[later] != "3.00" || len(values) != 2 {
		t.Fatal("前半月无发生额，20 日附加只在后半月计比例", values)
	}
	ratio["minimum"] = "600"
	command["action"], command["expectedRevision"], command["sourceRevision"] = "correct", second["revision"], second["revision"]
	limited := x.b.call("POST", ruleAPI, command, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, false)
	rows := costRows321(x)
	blocked := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	if blocked["message"] != "待核可用于完整期计算的基准及覆盖" || costRows321(x) != rows {
		t.Fatal("当日附加不能按半月分母还原，不得套用全期下限", blocked["message"])
	}
	prior := x.b.call("GET", payrollAPI+"/trials/"+after["id"].(string)+"/replay", nil, "", 200)
	if prior["gross"] != "8033.00" {
		t.Fatal("改为全期保底后旧工资仍应可查")
	}
	// Retain the original day through another percentage. The second
	// percentage requires a restorable full-period basis.
	delete(ratio, "minimum")
	last := planBody{"id": foundation.NewID(), "code": "MIN", "name": "末级保底", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "minimum": "600", "bases": []planBody{{"elementId": ratio["id"], "scope": "FULL_PERIOD"}}}
	command["elements"] = []planBody{item, ratio, unused, last}
	command["sourceRevision"], command["expectedRevision"] = limited["revision"], limited["revision"]
	chain := x.b.call("POST", ruleAPI, command, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, false)
	rows = costRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	if costRows321(x) != rows {
		t.Fatal("穿透两层前序仍待核，不得新增")
	}
	ratio["percent"] = "0"
	command["sourceRevision"], command["expectedRevision"] = chain["revision"], chain["revision"]
	zero := x.b.call("POST", ruleAPI, command, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	confirmed := x.run(period, foundation.NewID())
	if confirmed["gross"] != "8030.00" {
		t.Fatal("中间比例为零不能触发保底", confirmed["gross"])
	}
	t.Log("两层前序待核、改零比例后恢复、工资8030", chain["revision"], zero["revision"], confirmed["id"])
	t.Log("新增完整期下限、无法还原整期时待核", limited["revision"], blocked["message"])
	t.Log("附加、前后规则、两版工资均8033.00", added["revision"], first["revision"], second["revision"], before["id"], after["id"], values)
}

func TestPayrollDatedBasisOriginalCuts321(t *testing.T) { checkDatedBasisCuts321(t, false) }
func TestPayrollDatedBasisMappingCuts321(t *testing.T)  { checkDatedBasisCuts321(t, true) }

func checkDatedBasisCuts321(t *testing.T, mappingOnly bool) {
	t.Helper()
	const start, day = "2027-04-01", "2027-04-20"
	x := newPayrollNamed(t, "MONTH", "321 原额切分与日期附加")
	x.award("FIRST", start, "8000", nil)
	if !mappingOnly {
		x.award("ADJUST", "2027-04-16", "8100", nil)
		x.award("ADJUST", "2027-04-26", "8200", nil)
	}
	mapping := x.mapping(1, "")
	if mappingOnly {
		next := x.mapOn("2027-04-16", "REG-BASE", 1, mapping["revision"].(string))
		t.Log("核定原额整月不变、映射切段", mapping["revision"], next["revision"])
	}
	x.permitPayroll()
	g := x.payGroup("DATED-321", "CALENDAR", 10)
	x.membership(g, start, "按月计薪", "")
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	id := foundation.NewID()
	item := planBody{"id": id, "code": "EXTRA", "name": "五月常规", "method": "FIXED", "proration": "CALENDAR", "months": []int{5}, "amount": "100"}
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	original := planBody{"id": foundation.NewID(), "code": "ORIG", "name": "核定原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component210(plan["record"].(planBody), "BASIC")["id"]}
	ratio := planBody{"id": foundation.NewID(), "code": "RATIO", "name": "保底基数的原额分段", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "minimum": "600", "bases": []planBody{{"elementId": id, "scope": "FULL_PERIOD"}, {"elementId": original["id"], "scope": "FULL_PERIOD"}}}
	cmd := planBody{"definitionId": g["definitionId"], "action": "create", "from": start, "elements": []planBody{item, original, ratio}}
	rule := x.b.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": id, "businessAt": day}
	put := func(value string) planBody {
		return x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": value}}, foundation.NewID(), 200)
	}
	zero := put("0")
	checkBasisDesk321(t, x, period, true)
	before := x.run(period, foundation.NewID())
	add := put("30")
	checkBasisDesk321(t, x, period, false)
	rows := costRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	if costRows321(x) != rows {
		t.Fatal("实际原行切段后不能套用完整期保底")
	}
	prior := x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string)+"/replay", nil, "", 200)
	if prior["gross"] != before["gross"] || !reflect.DeepEqual(prior["lines"], before["lines"]) || costRows321(x) != rows {
		t.Fatal("拒绝后旧原行与金额不变，重演零写")
	}
	t.Log("原行切段、明确零、旧工资、20日附加30后待核", rule["revision"], zero["revision"], before["id"], add["revision"])
}

func TestPayrollMixedOverridePermissions321(t *testing.T) {
	// Separate fixtures keep each command observable even when its peer
	// erroneously accepts a draft and creates a conflicting override.
	for _, mode := range []string{"single", "batch", "correction"} {
		t.Run(mode, func(t *testing.T) { mixedOverridePermissions321(t, mode) })
	}
}

func mixedOverridePermissions321(t *testing.T, mode string) {
	t.Helper()
	x, component, long, short := newMixedAmounts321(t)
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	other := h.create("PAYER-MIX321", "CN", "legal_person")["id"].(string)
	x.declare226(other, "payroll")
	first := x.payGroup("MIXED-321", "CALENDAR", 10)
	// Authorize the second payer from a real earlier attribution. Neither
	// granting nor revoking access changes the April payroll timeline.
	const prior = "2026-11-02"
	move := func(group planBody, day, payer string) planBody {
		t.Helper()
		return x.b.call("POST", payrollAPI+"/groups", planBody{"id": first["id"], "expectedVersion": group["revision"],
			"from": day, "code": first["code"], "name": first["name"], "employerId": payer,
			"definitionId": first["definitionId"], "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	}
	earlier := move(first, prior, other)
	first = move(earlier, "2026-11-03", first["employerId"].(string))
	member := x.membership(first, start321, "月初发薪安排", "")
	second := move(first, middle321, other)
	revised := x.b.call("POST", x.term+"/membership", planBody{"from": middle321, "expectedVersion": member["revision"],
		"correct": true, "shares": []planBody{{"groupId": second["id"], "percent": "100"}}}, foundation.NewID(), 200)
	cal := x.memberCalendar(first, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	start, err := time.ParseInLocation(time.DateOnly, prior, foundation.Shanghai)
	must(t, err)
	grantSecond := func(subject, action string, read, write []string) string {
		t.Helper()
		return grantCalculationRoleFrom(m, subject, action, read, write, &start, earlier)
	}
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, first)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, first)
	grantSecond(x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil)
	grantSecond(x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField})
	unit := planBody{"id": foundation.NewID(), "name": "当日原额", "code": "MIXED", "method": "ADOPTED_AMOUNT",
		"proration": "CALENDAR", "sourceComponentId": component["id"], "unit": "DAY"}
	u := &unitPayroll321{x, m, first, cal, cal["periodId"].(string)}
	u.rule(nil, start321, 200, unit)
	fields := []string{"inputTarget", "inputOperation", "inputAmount", "quantity", "inputRate", "inputUnit"}
	readFirst := grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	readSecond := grantSecond(m.account, a.PayrollInputRead, fields, nil)
	write := grantSecond(m.account, a.PayrollInputSubmit, nil, fields[1:])
	amount, both := []any{"AMOUNT"}, []any{"AMOUNT", "RATE_UNITS"}
	query := planBody{"periodId": cal["periodId"], "businessAt": day321, "directive": "OVERRIDE"}
	preview := func() planBody {
		t.Helper()
		before := u.counts()
		result := m.clerk.call("POST", inputs321+"/target-query", query, "", 200)
		if before != u.counts() {
			t.Fatal("候选不得受理或登记回执")
		}
		return result
	}
	check := func(firstForms, secondForms []any) {
		t.Helper()
		result := preview()
		items := result["items"].([]any)
		if len(items) != 1 || result["total"] != float64(1) {
			t.Fatal("两份原额须在同一项目下", result)
		}
		row := items[0].(planBody)
		ids := row["overrideTargets"].([]any)
		if len(ids) != 2 || !slices.Contains(ids, any(long)) || !slices.Contains(ids, any(short)) {
			t.Fatal("两份原号均应与 M09 各自的办理回件一致", ids, long, short)
		}
		want := []any{}
		if len(secondForms) > 0 {
			want = []any{"OVERRIDE"}
		}
		var common any
		if len(firstForms) > 0 {
			common = firstForms
		}
		if !reflect.DeepEqual(row["directives"], want) || !reflect.DeepEqual(row["valueForms"], common) || row["units"] != nil {
			t.Error("行级只列共有值形，指令按任一可办", row["directives"], row["valueForms"], row["units"])
		}
		opts, _ := row["overrideOptions"].([]any)
		if len(opts) != 2 {
			t.Error("多份可读原额须分别返回办理形状和作用段", ids, row["valueForms"])
			return
		}
		for i, id := range ids {
			expected := planBody{"overrideTarget": id, "purpose": "BASE_PAY", "from": start321, "until": "2027-05-01", "valueForms": firstForms}
			if id == short {
				expected["purpose"], expected["from"], expected["valueForms"] = "RECURRING_ALLOWANCE", middle321, secondForms
				if len(secondForms) == 2 {
					expected["units"] = []any{"DAY"}
				}
			}
			if !reflect.DeepEqual(opts[i], expected) {
				t.Error("每份原额分别核用途、日期、整形和单位", opts[i], expected)
			}
		}
	}
	send := func(id string, value planBody, status int) planBody {
		t.Helper()
		body := u.entry(unit, day321, "OVERRIDE", value)
		if id != "" {
			body["overrideTarget"] = id
		}
		before := u.counts()
		input := m.clerk.call("POST", inputs321, body, foundation.NewID(), status)
		if status == 200 && input["overrideTarget"] != id {
			t.Fatal("覆盖受理须保留确切原号", input["overrideTarget"], id)
		}
		if status != 200 && u.counts() != before {
			t.Fatal("拒送不得新增输入、修订及回执")
		}
		return input
	}
	if mode == "correction" {
		// Fresh quotes, so a refusal cannot be due to an existing override.
		m.revoke(readFirst)
		grantCalculationRole(m, m.account, a.PayrollInputRead, fields[:3], nil, first)
		grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, fields[1:3], first)
		grantSecond(m.account, a.PayrollInputCorrect, nil, []string{"quantity"})
		money, measured := planBody{"amount": "300"}, manual321("DAY")
		input := send(long, money, 200)
		path := inputs321 + "/" + input["id"].(string) + "/revisions"
		query["inputId"] = input["id"]
		inspect := func(id string, val planBody, forms []any, changed []any) {
			t.Helper()
			query["expectedRevision"] = input["revision"]
			delete(query, "draft")
			if id != "" {
				query["draft"] = planBody{"overrideTarget": id, "value": val}
			}
			row := preview()["items"].([]any)[0].(planBody)
			var units, writable, changes, available any
			if len(forms) > 0 {
				available = forms
			}
			directives := []any{}
			if len(forms) == 2 {
				units = []any{"DAY"}
			}
			if len(changed) > 0 {
				changes, directives = changed, []any{"OVERRIDE"}
				writable = amount
				if val["units"] != nil {
					writable = []any{"RATE_UNITS"}
				}
			}
			if !reflect.DeepEqual(row["availableForms"], available) || !reflect.DeepEqual(row["units"], units) ||
				!reflect.DeepEqual(row["changedFields"], changes) || !reflect.DeepEqual(row["valueForms"], writable) ||
				!reflect.DeepEqual(row["directives"], directives) {
				t.Fatalf("原号 %v，选 %s，预期 %v %v %v %v %v，实际 %v", input["overrideTarget"], id, forms, units, changes, writable, directives, row)
			}
		}
		save := func(id string, val planBody, status int) {
			t.Helper()
			before := u.counts()
			cmd := planBody{"target": input["target"], "expectedRevision": input["revision"], "directive": "OVERRIDE", "overrideTarget": id, "value": val}
			next := m.clerk.call("POST", path, cmd, foundation.NewID(), status)
			want := before
			if status == 200 {
				if next["overrideTarget"] != id || next["id"] != input["id"] || next["previousRevision"] != input["revision"] {
					t.Fatal("换号或数量更正须沿用输入，连接原修订", next)
				}
				want[1]++
				want[2]++
				input = next
			}
			if u.counts() != want {
				t.Fatal("更正后的输入、修订、回执", u.counts(), want)
			}
			t.Log("选中原额、状态、当前修订、三表", id, status, input["revision"], u.counts())
		}
		inspect("", nil, amount, nil)
		inspect(long, money, amount, nil)
		inspect(short, measured, both, nil)
		save(short, measured, 403)
		grantBoth := func() (string, string) {
			return grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, fields, first), grantSecond(m.account, a.PayrollInputCorrect, nil, fields)
		}
		left, right := grantBoth()
		changes := []any{"inputTarget", "inputAmount", "inputRate", "quantity", "inputUnit"}
		inspect(short, measured, both, changes)
		save(short, measured, 200)
		m.revoke(left)
		m.revoke(right)
		inspect("", nil, both, nil)
		measured["units"] = "9"
		inspect(short, measured, both, []any{"quantity"})
		inspect(long, measured, amount, nil)
		inspect(long, money, amount, nil)
		save(long, measured, 403)
		save(long, money, 403)
		save(short, measured, 200)
		m.revoke(readSecond)
		grantSecond(m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "quantity"}, nil)
		unitsOnly := planBody{"units": "10"}
		inspect("", nil, []any{"RATE_UNITS"}, nil)
		inspect(short, unitsOnly, []any{"RATE_UNITS"}, []any{"quantity"})
		inspect(long, unitsOnly, nil, nil)
		save(long, unitsOnly, 403)
		save(short, unitsOnly, 200)
		grantSecond(m.account, a.PayrollInputRead, fields, nil)
		grantBoth()
		inspect(long, money, amount, changes)
		save(long, money, 200)
		inspect("", nil, amount, nil)
		t.Log("双向更正输入、整月、后半月", input["id"], long, short)
		return
	}
	batch := mode == "batch"
	check([]any{}, both)
	value := planBody{"amount": "300"}
	send(long, value, 403)
	send(long, manual321("DAY"), 403)
	send("", value, 422)
	writeFirst := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, first)
	check(amount, both)
	send(long, manual321("DAY"), 403)
	// Neither quote has been overridden. First remove just inputTarget,
	// then keep only amount read access on the first payer.
	single := planBody{}
	for _, keep := range [][]string{fields[1:], {"inputAmount"}} {
		stale := u.entry(unit, day321, "OVERRIDE", value)
		stale["overrideTarget"] = long
		limited := grantCalculationRole(m, m.account, a.PayrollInputRead, keep, nil, first)
		m.revoke(readFirst)
		single = preview()["items"].([]any)[0].(planBody)
		if !reflect.DeepEqual(single["overrideTargets"], []any{short}) || single["overrideOptions"] != nil ||
			!reflect.DeepEqual(single["valueForms"], both) {
			t.Fatal("整月号缺定位读权，不能据金额可读保留", single)
		}
		send("", value, 422)
		before := u.counts()
		if before != [3]int{} {
			t.Fatal("撤权旧稿必须用尚无覆盖的独立样本", before)
		}
		request := foundation.NewID()
		if batch {
			stale["requestId"] = request
			batchID := foundation.NewID()
			res := m.clerk.call("POST", inputs321+"/batches", planBody{"entries": []planBody{stale}}, batchID, 200)
			child := res["items"].([]any)[0].(planBody)
			if child["state"] != "FAILED" || child["code"] != "M10_FORBIDDEN" || child["input"] != nil || before != u.counts() {
				t.Fatalf("批录应只保留失败结果，批号 %s，行 %v，三表 %v → %v，整月 %s，后半月 %s", batchID, child, before, u.counts(), long, short)
			}
			t.Log("批录单行 FAILED/M10_FORBIDDEN，批号、行号、甲保留读字段及前后三表", batchID, request, keep, before, u.counts())
		} else {
			status, input, err := m.clerk.response("POST", inputs321, stale, request)
			must(t, err)
			if status != 403 || u.counts() != before {
				t.Fatalf("整月旧稿应拒绝且三表零增，实际 %d，输入 %v / %v，三表 %v → %v，整月 %s，后半月 %s", status, input["id"], input["revision"], before, u.counts(), long, short)
			}
			t.Log("单笔 403，申请号、甲保留读字段及前后三表", request, keep, before, u.counts())
		}
		m.revoke(limited)
		readFirst = grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
		check(amount, both)
	}
	m.revoke(readFirst)
	single = preview()["items"].([]any)[0].(planBody)
	if single["overrideOptions"] != nil || !reflect.DeepEqual(single["overrideTargets"], []any{short}) ||
		!reflect.DeepEqual(single["valueForms"], both) || !reflect.DeepEqual(single["units"], []any{"DAY"}) {
		t.Fatal("单号可见仍按短段办理", single)
	}
	send("", value, 422)
	shortInput := send(short, manual321("DAY"), 200)
	if !batch {
		grantSecond(m.account, a.PayrollInputCorrect, nil, []string{"quantity"})
		change := manual321("DAY")
		change["units"] = "9"
		query["inputId"], query["expectedRevision"] = shortInput["id"], shortInput["revision"]
		draft := planBody{"value": change}
		query["draft"] = draft
		option := preview()["items"].([]any)[0].(planBody)
		if !reflect.DeepEqual(option["overrideTargets"], []any{short}) || !reflect.DeepEqual(option["directives"], []any{}) ||
			option["changedFields"] != nil || option["valueForms"] != nil {
			t.Error("实际多号仅一号可读，省略原额号不得给更正许可", option["directives"], option["changedFields"])
		}
		path := inputs321 + "/" + shortInput["id"].(string) + "/revisions"
		command := planBody{"target": shortInput["target"], "expectedRevision": shortInput["revision"], "directive": "OVERRIDE", "value": change}
		before := u.counts()
		m.clerk.call("POST", path, command, foundation.NewID(), 422)
		if before != u.counts() {
			t.Fatal("更正缺目标不得落单")
		}
		draft["overrideTarget"], command["overrideTarget"] = short, short
		option = preview()["items"].([]any)[0].(planBody)
		if !reflect.DeepEqual(option["changedFields"], []any{"quantity"}) || !reflect.DeepEqual(option["valueForms"], []any{"RATE_UNITS"}) {
			t.Fatal("明示原额号应仅改数量", option)
		}
		revision := m.clerk.call("POST", path, command, foundation.NewID(), 200)
		if revision["id"] != shortInput["id"] || revision["overrideTarget"] != short || revision["revision"] == shortInput["revision"] {
			t.Fatal("后半月数量更正须守原号和原件", revision)
		}
		t.Log("多号只读后半月，省号拒写，明示后数量 8 改 9", short, shortInput["revision"], revision["revision"])
		delete(query, "inputId")
		delete(query, "expectedRevision")
		delete(query, "draft")
	}
	readFirst = grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	accepted := u.entry(unit, day321, "OVERRIDE", value)
	accepted["overrideTarget"] = long
	request := foundation.NewID()
	longInput := m.clerk.call("POST", inputs321, accepted, request, 200)
	before := u.counts()
	want := [3]int{2, 2, 2}
	if !batch {
		want = [3]int{2, 3, 3}
	}
	if before != want || longInput["overrideTarget"] != long {
		t.Fatal("恢复后整月原号首次办理", longInput, before)
	}
	checkOriginal := func(input planBody) {
		t.Helper()
		if input["id"] != longInput["id"] || input["revision"] != longInput["revision"] || input["overrideTarget"] != long {
			t.Fatal("原单重送或回执未守原件", input, longInput)
		}
	}
	checkOriginal(m.clerk.call("GET", inputs321+"/receipts/submit/"+request, nil, "", 200))
	checkOriginal(m.clerk.call("POST", inputs321, accepted, request, 200))
	if before != u.counts() {
		t.Fatal("同一请求不应新增回执")
	}
	checkOriginal(m.clerk.call("POST", inputs321, accepted, foundation.NewID(), 200))
	want[2]++
	if u.counts() != want {
		t.Fatal("同原单换请求仅登记成功回执", u.counts())
	}
	t.Log("恢复后重选、同请求恢复、同原单换请求，输入、修订、三表", longInput["id"], longInput["revision"], before, u.counts())
	m.revoke(readFirst)
	send(long, value, 403)
	m.revoke(write)
	send(short, value, 403)
	single = preview()["items"].([]any)[0].(planBody)
	if single["overrideOptions"] != nil || !reflect.DeepEqual(single["overrideTargets"], []any{short}) ||
		!reflect.DeepEqual(single["directives"], []any{}) || single["valueForms"] != nil || single["units"] != nil {
		t.Fatal("撤甲读后只列乙的只读原号", single)
	}
	readFirst = grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	check([]any{}, []any{})
	write = grantSecond(m.account, a.PayrollInputSubmit, nil, fields[1:])
	check(amount, both)
	m.revoke(writeFirst)
	m.revoke(write)
	m.revoke(readFirst)
	grantSecond(m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"})
	single = preview()["items"].([]any)[0].(planBody)
	if single["overrideOptions"] != nil || !reflect.DeepEqual(single["overrideTargets"], []any{short}) ||
		!reflect.DeepEqual(single["valueForms"], amount) || single["units"] != nil {
		t.Fatal("单份可读按实际期间给行级办理形状", single)
	}
	send(long, value, 403)
	m.revoke(readSecond)
	// Keep entry access to an unrelated group, but no longer to these targets.
	unrelated := x.payGroup("OTHER-MIX", "CALENDAR", 10)
	grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, unrelated)
	if result := preview(); result["total"] != float64(0) || len(result["items"].([]any)) != 0 {
		t.Fatal("两个目标均不可读时不计入总数", result)
	}
	t.Log("两段主体、两段归属、整月与后半月原额、金额和量价输入修订", first["employerId"], second["employerId"], member["revision"], revised["revision"], long, short, longInput["revision"], shortInput["revision"])
}

func TestPayrollConcurrentAdoptedBasis321(t *testing.T) {
	x, component, basic, allowance := newMixedAmounts321(t)
	const start, cut, day = "2027-06-01", "2027-06-16", "2027-06-20"
	group := x.payGroup("PARALLEL-321", "CALENDAR", 10)
	x.membership(group, start321, "整月基本工资与个人待遇", "")
	cal := x.memberCalendar(group, "2027-06", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	id := foundation.NewID()
	adopt := planBody{"id": id, "code": "PARALLEL", "name": "两份持续采用", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component["id"]}
	ratio := planBody{"id": foundation.NewID(), "code": "RATIO", "name": "全期比例", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "maximum": "1000", "bases": []planBody{{"elementId": id, "scope": "FULL_PERIOD"}}}
	other := fixed321("UNRELATED", "10")
	req := planBody{"definitionId": group["definitionId"], "action": "create", "from": start, "elements": []planBody{adopt, ratio, other}}
	first := x.b.call("POST", ruleAPI, req, foundation.NewID(), 200)
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": id, "businessAt": day}
	add := x.b.call("POST", inputs321, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": "30"}}, foundation.NewID(), 200)
	t.Log("同项整月原号、首次规则及附加", basic, allowance, first["revision"], add["revision"])
	type source struct{ revision, adoption, mapping string }
	originals := map[string]source{}
	check := func(want map[string]string) planBody {
		t.Helper()
		rows := costRows321(x)
		status, trial, err := x.b.response("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID())
		must(t, err)
		if status != 200 {
			t.Fatalf("试算应成功，实际 %d %v，试算前后 %v %v", status, trial, rows, costRows321(x))
		}
		count := 0
		values := map[string]string{}
		awards := map[string]int{}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			trace, _ := line["calculation"].(planBody)
			if trace["inputRevision"] == add["revision"] {
				count++
				if line["displayAmount"] != "30.00" || line["from"] != day {
					t.Fatal("附加金额及日期", line)
				}
			}
			if line["resultItem"] == "RATIO" {
				if trace["fullBasis"] != "8130" || trace["basisOriginalLines"] != nil {
					t.Fatal("应完整引用两份原额及当日附加", trace)
				}
				from := line["from"].(string)
				if _, ok := values[from]; ok {
					t.Fatal("同段比例重复", line)
				}
				values[from] = line["displayAmount"].(string)
			}
			if award, _ := line["awardId"].(string); award != "" {
				key := "award/" + award
				awards[key]++
				entry := source{line["revision"].(string), line["adoptionId"].(string), line["mapping"].(planBody)["revision"].(string)}
				if prior, ok := originals[key]; ok && entry != prior || entry.revision == "" || entry.adoption == "" || entry.mapping == "" {
					t.Fatal("同一核定的采用、映射应完整不变", line)
				}
				originals[key] = entry
				full := map[string]string{basic: "8000.00", allowance: "100.00"}
				if len(want) == 2 {
					full[basic] = "4000.00"
					full[allowance] = "50.00"
				}
				if _, ok := want[line["from"].(string)]; !ok || line["covered"] != float64(30/len(want)) || line["displayAmount"] != full[key] {
					t.Fatal("两份原额应覆盖相同的整月", line)
				}
			}
		}
		// Positions are internal to the trial. Its public projection omits
		// them after checking read access to every referenced source line.
		refs := x.f.scalar("SELECT count(*) FROM payroll.trial_calculation_basis_line WHERE trial_id=$1", trial["id"])
		t.Log("两份整月采用的工资及逐段比例", trial["id"], values, awards, originals, count, refs)
		if refs != len(want)*(2*len(want)+1) {
			t.Fatal("整期比例应引用全部原行", refs)
		}
		if count != 1 || !maps.Equal(values, want) || !maps.Equal(awards, map[string]int{basic: len(want), allowance: len(want)}) {
			t.Fatal("同一组成项的两份整月原号应分别保留，附加按原日进入比例", values, awards, want)
		}
		checkBasisDesk321(t, x, period, true)
		return trial
	}
	before := check(map[string]string{start: "813.00"})
	other["amount"] = "20"
	req["action"], req["id"], req["expectedRevision"], req["from"] = "insert", first["id"], first["revision"], cut
	changed := x.b.call("POST", ruleAPI, req, foundation.NewID(), 200)
	t.Log("仅另项月中改额", changed["revision"])
	after := check(map[string]string{start: "405.00", cut: "408.00"})
	// One allowance keeps its ID and amount but switches from a fixed
	// grant to the plan standard. The two revisions are real cuts.
	idGrant := strings.TrimPrefix(allowance, "award/")
	var planRevision string
	for _, raw := range before["lines"].([]any) {
		line := raw.(planBody)
		if line["awardId"] == idGrant {
			planRevision = line["allowance"].(planBody)["planRevision"].(string)
		}
	}
	prior := originals[allowance].revision
	follow := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
		"planId": x.plan, "componentId": component["id"], "planRevision": planRevision,
		"allowanceId": idGrant, "expectedVersion": prior, "payAssignment": x.id, "from": cut, "mode": "FOLLOW",
	}, foundation.NewID(), 200)
	if follow["allowanceId"] != idGrant || follow["revision"] == prior || follow["mode"] != "FOLLOW" || follow["quote"].(planBody)["amount"] != "100.00" {
		t.Fatal("应改随标准，保留原号及100元并新增生效修订", follow)
	}
	t.Log("同待遇改随标准，登记号、原修订、新修订", idGrant, prior, follow["revision"])
	// Obtain the new allowance delivery using an explicit zero before
	// checking a positive dated amount against the very same originals.
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, group)
	x.b.call("POST", inputs321+"/"+add["id"].(string)+"/withdrawals", planBody{"expectedRevision": add["revision"]}, foundation.NewID(), 200)
	submit := func(amount string) planBody {
		return x.b.call("POST", inputs321, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": amount}}, foundation.NewID(), 200)
	}
	zero := submit("0")
	confirmed := x.run(period, foundation.NewID())
	revisions := map[string]string{}
	for _, raw := range confirmed["lines"].([]any) {
		line := raw.(planBody)
		if line["awardId"] == idGrant {
			revisions[line["from"].(string)] = line["revision"].(string)
			if line["displayAmount"] != "50.00" {
				t.Fatal("待遇两版各覆盖半月", line)
			}
		}
	}
	if !maps.Equal(revisions, map[string]string{start: prior, cut: follow["revision"].(string)}) {
		t.Fatal("须实际采用同号两版待遇", revisions)
	}
	checkBasisDesk321(t, x, period, true)
	positive := submit("30")
	t.Log("两版待遇先明确零、工资、两段修订、再加30", zero["revision"], confirmed["id"], revisions, positive["revision"])
	previous := trialRows321(x)
	checkBasisDesk321(t, x, period, false)
	denied := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	if denied["code"] != "M10_RULE_VALUE" || trialRows321(x) != previous {
		t.Fatal("真实修订切分应待核且不新增", denied, previous, trialRows321(x))
	}
	t.Log("两版待遇待核及拒算前后", denied, previous, trialRows321(x))
	rows := trialRows321(x)
	for _, tx := range []planBody{before, after, confirmed} {
		replayed := x.b.call("GET", payrollAPI+"/trials/"+tx["id"].(string)+"/replay", nil, "", 200)
		if rows != trialRows321(x) || tx["gross"] != replayed["gross"] || !reflect.DeepEqual(tx["lines"], replayed["lines"]) {
			t.Fatal("双原件的原号重演变化", tx["id"])
		}
	}
}

func TestPayrollRetainedAllowanceOverride321(t *testing.T) {
	x, component, _, grant := mixedDecisions321(t)
	const start, day, cut, end = "2027-06-01", "2027-06-10", "2027-06-16", "2027-07-01"
	id := grant["allowanceId"].(string)
	group := x.payGroup("OVERRIDE-DATE", "CALENDAR", 10)
	x.membership(group, start321, "基本工资与待遇", "")
	cal := x.memberCalendar(group, "2027-06", "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, group)
	element := foundation.NewID()
	x.b.call("POST", ruleAPI, planBody{"definitionId": group["definitionId"], "action": "create", "from": start,
		"elements": []planBody{{"id": element, "code": "TWO-AMOUNTS", "name": "基本和个人待遇", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component["id"]}}}, foundation.NewID(), 200)
	target := planBody{"assignmentId": x.id, "calendarId": cal["id"], "periodId": period, "elementId": element, "businessAt": day}
	entry := func(at, amount string) planBody {
		location := maps.Clone(target)
		location["businessAt"] = at
		return planBody{"entryKey": foundation.NewID(), "target": location, "directive": "OVERRIDE", "overrideTarget": "award/" + id, "value": planBody{"amount": amount}}
	}
	change := func(previous planBody, from, amount string) planBody {
		return x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
			"allowanceId": id, "expectedVersion": previous["revision"], "payAssignment": x.id, "planId": x.plan, "componentId": component["id"],
			"planRevision": grant["quote"].(planBody)["planRevision"], "from": from, "mode": "FIXED", "amount": amount,
		}, foundation.NewID(), 200)
	}
	check := func(input, later planBody) planBody {
		t.Helper()
		trial := x.run(period, foundation.NewID())
		checkBasisDesk321(t, x, period, true)
		replacements, kept := 0, 0
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			trace, _ := line["calculation"].(planBody)
			if trace["inputRevision"] == input["revision"] {
				replacements++
				if line["displayAmount"] != "300.00" || line["from"] != day {
					t.Fatal("替代只按10日计入一次", line)
				}
			}
			if line["awardId"] == id {
				kept++
				if later == nil || line["revision"] != later["revision"] || line["adoptionId"] == "" || line["from"] != cut || line["until"] != end || line["displayAmount"] != "100.00" {
					t.Error("保留调额后半月待遇", line)
				}
				t.Log("后半月待遇修订、采用及金额", line["revision"], line["adoptionId"], line["displayAmount"])
			}
		}
		want, until, ordinary := "8300.00", end, 0
		if later != nil {
			want, until, ordinary = "8400.00", cut, 1
		}
		decisions := trial["calculationDecisions"].([]any)
		t.Log("覆盖输入、修订、工资原号、合计及覆盖依据", input["id"], input["revision"], trial["id"], trial["gross"], decisions)
		if trial["gross"] != want || kept != ordinary || replacements != 1 || len(decisions) != 1 {
			t.Error("10日覆盖只能替代当日命中的待遇段", want, ordinary, kept, replacements)
		}
		for _, raw := range decisions {
			d := raw.(planBody)
			if d["outcome"] != "OVERRIDDEN" || d["inputRevision"] != input["revision"] || d["from"] != start || d["until"] != until {
				t.Error("覆盖范围应截止当版结束", d, until)
			}
		}
		return trial
	}
	front, oldKey := entry(day, "300"), foundation.NewID()
	old := x.b.call("POST", inputs321, front, oldKey, 200)
	path := inputOriginal321(old)
	accepted := x.b.call("GET", path, nil, "", 200)
	first := check(old, nil)
	next := change(grant, end, "250")
	second := check(old, nil)
	later := change(next, cut, "200")
	t.Log("同号原版、仅下月调整、补本月16日", id, grant["revision"], next["revision"], later["revision"])
	third := check(old, later)
	if !reflect.DeepEqual(accepted, x.b.call("GET", path, nil, "", 200)) {
		t.Fatal("重算不应修改受理原件", old)
	}
	// The prior input remains recorded for June but now replaces only
	// the first half. A second input can use the newly effective amount.
	grantCalculationRole(m, x.b.subject, a.PayrollInputCorrect, nil, []string{"inputAmount", "inputTarget"}, group)
	tables := (&unitPayroll321{payrollCase: x}).counts
	const lateDay = "2027-06-20"
	back, request := entry(lateDay, "400"), foundation.NewID()
	before := tables()
	status, late, err := x.b.response("POST", inputs321, back, request)
	must(t, err)
	t.Log("后半月另办请求、结果、输入、修订及三表", request, status, late["id"], late["revision"], before, tables())
	if status != 200 || before != [3]int{1, 1, 1} || tables() != [3]int{2, 2, 2} {
		t.Fatal("两份当前作用段不重叠", late)
	}
	restore := func(saved, data planBody, key string) {
		t.Helper()
		before := tables()
		for _, v := range []planBody{
			x.b.call("POST", inputs321, data, key, 200),
			x.b.call("GET", inputs321+"/receipts/submit/"+key, nil, "", 200),
			x.b.call("GET", inputOriginal321(saved), nil, "", 200),
		} {
			if v["id"] != saved["id"] || v["revision"] != saved["revision"] || v["overrideTarget"] != "award/"+id || tables() != before {
				t.Fatal("两张覆盖须按自身请求和原号恢复", saved, v)
			}
		}
	}
	restore(old, front, oldKey)
	restore(late, back, request)
	both := func(second planBody, amount, gross string) planBody {
		t.Helper()
		checkBasisDesk321(t, x, period, true)
		tx := x.run(period, foundation.NewID())
		values, spans := map[string]string{}, map[string]string{}
		for _, raw := range tx["lines"].([]any) {
			line := raw.(planBody)
			if line["awardId"] == id {
				t.Fatal("待遇两个有效段均已有覆盖", line)
			}
			if trace, _ := line["calculation"].(planBody); trace["inputRevision"] != nil {
				values[trace["inputRevision"].(string)] = line["displayAmount"].(string)
			}
		}
		for _, raw := range tx["calculationDecisions"].([]any) {
			row := raw.(planBody)
			if row["outcome"] != "OVERRIDDEN" {
				t.Fatal("应仅有两份覆盖", row)
			}
			spans[row["inputRevision"].(string)] = row["from"].(string) + "/" + row["until"].(string)
		}
		t.Log("两份覆盖工资、合计、金额和有效段", tx["id"], tx["gross"], values, spans)
		if tx["gross"] != gross || !maps.Equal(values, map[string]string{old["revision"].(string): "300.00", second["revision"].(string): amount}) || !maps.Equal(spans, map[string]string{old["revision"].(string): start + "/" + cut, second["revision"].(string): cut + "/" + end}) {
			t.Fatal("应分别覆盖前后两段", tx["id"])
		}
		return tx
	}
	two := both(late, "400.00", "8700.00")
	for _, at := range []string{"2027-06-09", "2027-06-23"} {
		x.b.call("POST", inputs321, entry(at, "90"), foundation.NewID(), 409)
	}
	revise := func(at, amount string, code int) planBody {
		command := entry(at, amount)
		delete(command, "entryKey")
		command["expectedRevision"] = late["revision"]
		return x.b.call("POST", inputs321+"/"+late["id"].(string)+"/revisions", command, foundation.NewID(), code)
	}
	revise("2027-06-09", "400", 409)
	if tables() != [3]int{2, 2, 2} {
		t.Fatal("真实重叠拒写须零增", tables())
	}
	updated := revise(lateDay, "410", 200)
	if tables() != [3]int{2, 3, 3} {
		t.Fatal("后段更正只追加一版", tables())
	}
	corrected := both(updated, "410.00", "8710.00")
	restore(old, front, oldKey)
	restore(late, back, request)
	x.b.call("POST", inputs321+"/"+late["id"].(string)+"/withdrawals", planBody{"expectedRevision": updated["revision"]}, foundation.NewID(), 200)
	remaining := check(old, later)
	x.b.call("POST", inputs321+"/"+old["id"].(string)+"/withdrawals", planBody{"expectedRevision": old["revision"]}, foundation.NewID(), 200)
	fourth := check(x.b.call("POST", inputs321, entry(day, "300"), foundation.NewID(), 200), later)
	rows := trialRows321(x)
	for _, tx := range []planBody{first, second, third, two, corrected, remaining, fourth} {
		replay := x.b.call("GET", payrollAPI+"/trials/"+tx["id"].(string)+"/replay", nil, "", 200)
		if replay["gross"] != tx["gross"] || !reflect.DeepEqual(replay["lines"], tx["lines"]) || !reflect.DeepEqual(replay["calculationDecisions"], tx["calculationDecisions"]) || trialRows321(x) != rows {
			t.Fatal("各版应按原号重演且零写入", tx["id"])
		}
	}
}

func TestPayrollOverrideRuleWindow321(t *testing.T) {
	u := newUnitPayroll321(t, "321 同一待遇修订下的规则实例")
	const start, day, cut, end = "2027-06-01", "2027-06-10", "2027-06-16", "2027-07-01"
	u.cal = u.memberCalendar(u.g, "2027-06", "", "", "")
	u.periodID = u.cal["periodId"].(string)
	grant, cmd := newAllowance226(u.payrollCase, "JUNE", "岗位津贴", "100", "MONTH", "ASSIGNMENT", "ALLOWANCE", start)
	item := planBody{"id": foundation.NewID(), "code": "PAY-JUNE", "name": "岗位津贴", "method": "ADOPTED_AMOUNT", "sourceComponentId": cmd["componentId"], "proration": "CALENDAR"}
	first := u.rule(nil, start, 200, item)
	entry := func(at, amount string) planBody {
		data := u.entry(item, at, "OVERRIDE", planBody{"amount": amount})
		data["overrideTarget"] = "award/" + grant["allowanceId"].(string)
		return data
	}
	a := u.b.call("POST", inputs321, entry(day, "300"), foundation.NewID(), 200)
	original := u.trial("8300.00")
	item["name"] = "岗位津贴改名"
	renamed := u.rule(first, cut, 200, item)
	const later = "2027-06-20"
	duplicate := func(at string) {
		t.Helper()
		before := u.counts()
		u.b.call("POST", inputs321, entry(at, "90"), foundation.NewID(), 409)
		if u.counts() != before {
			t.Fatal("同段覆盖冲突须零增", at)
		}
	}
	duplicate(later)
	item["months"] = []int{7}
	changed := u.rule(renamed, cut, 200, item)
	back, key := entry(later, "400"), foundation.NewID()
	status, b, err := u.b.response("POST", inputs321, back, key)
	must(t, err)
	t.Log("同一待遇、三次规则、两笔输入和后笔状态", grant["allowanceId"], grant["revision"], first["revision"], renamed["revision"], changed["revision"], a["id"], a["revision"], b["id"], b["revision"], key, status, u.counts())
	if status != 200 {
		t.Fatal("生成月份不同，应准后半月单独覆盖", b)
	}
	if again := u.b.call("POST", inputs321, back, key, 200); again["revision"] != b["revision"] || u.counts() != [3]int{2, 2, 2} {
		t.Fatal("重送多写", again)
	}
	duplicate(day)
	duplicate(later)
	both := u.trial("8700.00")
	spans := map[string]string{}
	for _, raw := range both["calculationDecisions"].([]any) {
		row := raw.(planBody)
		if row["outcome"] == "OVERRIDDEN" {
			spans[row["inputRevision"].(string)] = row["from"].(string) + "/" + row["until"].(string)
		}
	}
	if !maps.Equal(spans, map[string]string{a["revision"].(string): start + "/" + cut, b["revision"].(string): cut + "/" + end}) {
		t.Fatal("覆盖须按规则分段", both["calculationDecisions"])
	}
	removed := u.b.call("POST", inputs321+"/"+b["id"].(string)+"/withdrawals", planBody{"expectedRevision": b["revision"]}, foundation.NewID(), 200)
	after := u.trial("8300.00")
	for _, input := range []planBody{a, b} {
		if got := u.b.call("GET", inputOriginal321(input), nil, "", 200); got["revision"] != input["revision"] || got["overrideTarget"] != input["overrideTarget"] {
			t.Fatal("原目标改变", got)
		}
	}
	for _, v := range []planBody{original, both, after} {
		u.replay(v)
	}
	t.Log("原算、按段另办、撤后段和再算", original["id"], both["id"], spans, removed["revision"], after["id"])
}

func TestPayrollAllowanceOverrideProcessing321(t *testing.T) {
	u := newUnitPayroll321(t, "321 覆盖原额沿用毛薪处理次序")
	const start, month, day = "2027-05-01", "2027-05", "2027-05-10"
	base := u.award("ADJUST", start, "10000", nil)
	u.cal = u.memberCalendar(u.g, month, "", "", "")
	u.periodID = u.cal["periodId"].(string)
	grant, cmd := newAllowance226(u.payrollCase, "SKILL", "技能津贴", "200", "MONTH", "ASSIGNMENT", "ALLOWANCE", start)
	item := planBody{"id": foundation.NewID(), "code": "SKILL-321", "name": "技能津贴", "method": "ADOPTED_AMOUNT", "sourceComponentId": cmd["componentId"], "proration": "CALENDAR"}
	basic := u.wage()
	u.rule(nil, start, 200, basic, item)
	regular := u.trial("10200.00")
	def := maps.Clone(regular["lines"].([]any)[0].(planBody)["member"].(planBody)["processing"].(planBody))
	originalRule := def["rule"].(string)
	order := func(rule string) {
		t.Helper()
		def["from"], def["expectedVersion"], def["rule"] = start, def["revision"], rule
		def = u.b.call("POST", payrollAPI+"/definitions", def, foundation.NewID(), 200)
	}
	order("BASIC-GROSS-ALLOWANCE/v1")
	ordinary := u.trial("10000.00")
	submit := func(element planBody, target, amount string) planBody {
		t.Helper()
		data := u.entry(element, day, "ADD", planBody{"amount": amount})
		if target != "" {
			data["directive"], data["overrideTarget"] = "OVERRIDE", "award/"+target
		}
		return u.b.call("POST", inputs321, data, foundation.NewID(), 200)
	}
	u.declare226(u.sample.entity, "withholding")
	u.declare226(u.sample.entity, "contribution")
	check := func(input planBody, display, gross string, cents float64) planBody {
		t.Helper()
		tx := u.run(u.periodID, foundation.NewID())
		seen := 0
		for _, raw := range tx["lines"].([]any) {
			line := raw.(planBody)
			trace, _ := line["calculation"].(planBody)
			if trace["inputRevision"] != input["revision"] {
				continue
			}
			seen++
			if line["displayAmount"] != display || line["allowance"] != nil || trace["instanceId"] != input["id"] || line["adoptionId"] == "" || line["awardId"] != "" || line["deliveryId"] != "" || trace["overrideTarget"] != nil || trace["overriddenAllowance"] != nil {
				t.Fatal("手工行与原津贴分开", line)
			}
		}
		if seen != 1 || tx["gross"] != gross {
			t.Error("覆盖的汇总位置错误", seen, tx["gross"], gross)
		}
		// The response identifies the manual input. Its stored line must not
		// claim the M09 adoption, even if a prior ordinary run received it.
		matches := u.f.scalar(`SELECT count(*) FROM payroll.trial_calculation c
JOIN payroll.trial_earning_line l ON (l.instance_id,l.trial_id,l.position1)=(c.instance_id,c.trial_id,c.position)
JOIN payroll.once_input_revision i ON (i.instance_id,i.revision)=(c.instance_id,c.input_revision)
JOIN payroll.trial_element_eligibility e ON (e.instance_id,e.trial_id,e.membership_revision,e.group_revision,e.calendar_revision)
=(l.instance_id,l.trial_id,l.member_membership_revision,l.member_group_revision,l.member_calendar_revision)
WHERE c.trial_id=$1 AND i.input_id=$2 AND i.revision=$3 AND i.business_at=l."from" AND i.business_at <@ e.period
AND e.award_id=$4 AND e.award_revision=$5 AND i.override_target='award/'||e.award_id::text
AND e.outcome='INCLUDED' AND l.adoption_id IS NULL AND NOT l.allowance_present`, tx["id"], input["id"], input["revision"], grant["allowanceId"], grant["revision"])
		if matches != 1 {
			t.Fatal("本次输入修订应唯一指向当时个人待遇，原行不冒用采用号", matches)
		}
		if display == "200.00" || gross != "10000.00" {
			u.assess226(month, gross, "1000")
		}
		before := trialRows321(u.payrollCase)
		code, candidate, err := u.b.response("POST", u.term+"/settlement/prepare", planBody{"periodId": u.periodID}, foundation.NewID())
		must(t, err)
		t.Log("处理顺序、输入、修订、试算、毛薪、候选状态、原号及分值", tx["rule"], input["id"], input["revision"], tx["id"], tx["gross"], code, candidate["id"], candidate["grossCents"])
		if code != 200 {
			if code != 409 || trialRows321(u.payrollCase) != before {
				t.Fatal("准备失败须原子回滚", candidate)
			}
			t.Error("税务按独立预期金额，开放准备被拒", candidate)
			return tx
		}
		var sum float64
		for _, raw := range candidate["earnings"].([]any) {
			sum += raw.(planBody)["cents"].(float64)
		}
		if sum != cents || candidate["grossCents"] != cents || candidate["netCents"] != cents-100000 {
			t.Fatal("明细、毛薪及净额应一致", sum, candidate["grossCents"], candidate["netCents"])
		}
		return tx
	}
	same := submit(item, grant["allowanceId"].(string), "200")
	equal := check(same, "200.00", "10000.00", 1000000)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputCorrect, nil, []string{"inputAmount"}, u.g)
	correct := planBody{"expectedRevision": same["revision"], "target": same["target"], "overrideTarget": same["overrideTarget"], "directive": "OVERRIDE", "value": planBody{"amount": "250"}}
	raised := u.b.call("POST", inputs321+"/"+same["id"].(string)+"/revisions", correct, foundation.NewID(), 200)
	updated := check(raised, "250.00", "10000.00", 1000000)
	order(originalRule)
	reordered := check(raised, "250.00", "10250.00", 1025000)
	order("BASIC-GROSS-ALLOWANCE/v1")
	wage := submit(basic, base["awardId"].(string), "10100")
	replaced := u.trial("10100.00")
	extra := submit(item, "", "25")
	added := u.trial("10125.00")
	t.Log("普通、提前汇总、基本工资覆盖和独立附加", regular["id"], ordinary["id"], wage["revision"], replaced["id"], extra["revision"], added["id"])
	prefix := u.term + "/settlement/"
	period := planBody{"periodId": u.periodID}
	before := trialRows321(u.payrollCase)
	u.b.call("POST", prefix+"prepare", period, foundation.NewID(), 409)
	if trialRows321(u.payrollCase) != before || u.financialCounts() != [4]int{} {
		t.Fatal("税额依据不符须整笔回滚")
	}
	u.assess226(month, "10125", "1000")
	final := u.b.call("POST", prefix+"prepare", period, foundation.NewID(), 200)
	confirm := planBody{"periodId": u.periodID, "candidateId": final["id"]}
	key := foundation.NewID()
	result := u.b.call("POST", prefix+"confirm", confirm, key, 200)
	if result["grossCents"] != 1012500.0 || result["netCents"] != 912500.0 || u.financialCounts() != [4]int{1, 1, 1, 1} {
		t.Fatal("毛薪、实扣、净薪和单次封存", result["grossCents"], result["netCents"], u.financialCounts())
	}
	u.restart()
	if again := u.b.call("POST", prefix+"confirm", confirm, key, 200); again["id"] != result["id"] || u.financialCounts() != [4]int{1, 1, 1, 1} {
		t.Fatal("重启原键应只回原封存")
	}
	path := "/api/v1/cost/results/" + result["id"].(string)
	u.b.call("POST", path, planBody{"action": "open", "postingMonth": month}, foundation.NewID(), 200)
	journal := u.b.call("POST", path, planBody{"action": "prepare", "postingMonth": month}, foundation.NewID(), 200)
	count := 0
	for _, raw := range journal["entries"].([]any) {
		row := raw.(planBody)
		if row["item"] == "EMPLOYER_CONTRIBUTION" {
			count++
			if row["payerId"] != u.sample.entity || row["assignmentId"] != u.id || row["deltaCents"] != 20000.0 {
				t.Fatal("参缴成本须跟随计入毛薪的付款主体", row)
			}
		}
	}
	if count != 1 {
		t.Fatal("单位缴费应仅一次", count)
	}
	t.Log("M09 原号和修订、最终候选、封存、原键、毛薪和净薪分值", grant["allowanceId"], grant["revision"], final["id"], result["id"], key, result["grossCents"], result["netCents"])
	for _, v := range []planBody{regular, ordinary, equal, updated, reordered, replaced, added} {
		u.replay(v)
	}
}

func TestPayrollAllowanceGroupGap321(t *testing.T) {
	u, member := newUnitPayrollFrom321(t, "321 甲乙甲期间的同号覆盖", start321)
	grant, cmd := newAllowance226(u.payrollCase, "SPLIT", "岗位津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", start321)
	item := planBody{"id": foundation.NewID(), "code": "THREE", "name": "岗位津贴", "method": "ADOPTED_AMOUNT", "sourceComponentId": cmd["componentId"], "proration": "CALENDAR"}
	u.rule(nil, start321, 200, item)
	entry := func(at, amount string) planBody {
		data := u.entry(item, at, "OVERRIDE", planBody{"amount": amount})
		data["overrideTarget"] = "award/" + grant["allowanceId"].(string)
		return data
	}
	original := u.b.call("POST", inputs321, entry("2027-04-15", "500"), foundation.NewID(), 200)
	saved := u.trial("8500.00")
	other := u.payGroup("TRANSFER", "CALENDAR", 12)
	u.memberCalendar(other, "2027-04", "", "", "")
	correct := func(at string, group, prev planBody) planBody {
		return u.b.call("POST", u.term+"/membership", planBody{"from": at, "correct": true, "expectedVersion": prev["revision"], "shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, foundation.NewID(), 200)
	}
	switched := correct("2027-04-10", other, member)
	back := correct(day321, u.g, switched)
	middle := u.trial("8300.00")
	key := foundation.NewID()
	status, late, err := u.b.response("POST", inputs321, entry("2027-04-25", "400"), key)
	must(t, err)
	t.Log("待遇、15日原件、归乙、归甲、原工资、改归属工资、25日请求、状态与三表", grant["allowanceId"], original["revision"], switched["revision"], back["revision"], saved["id"], middle["id"], key, status, u.counts())
	if status != 200 {
		t.Fatal("15日已归乙，不应阻挡25日甲另办", late)
	}
	for _, day := range []string{"2027-04-05", "2027-04-23"} {
		u.b.call("POST", inputs321, entry(day, "70"), foundation.NewID(), 409)
	}
	if old := u.b.call("GET", inputOriginal321(original), nil, "", 200); old["revision"] != original["revision"] || u.counts() != [3]int{2, 2, 2} {
		t.Fatal("拒绝零增并保留原件", old)
	}
	// Ten days in the other group keep 300 * 10/30. Only the two
	// actual spans of the first calendar share the new replacement.
	current := u.trial("8500.00")
	spans := map[string]string{}
	for _, raw := range current["calculationDecisions"].([]any) {
		v := raw.(planBody)
		if v["outcome"] == "OVERRIDDEN" {
			if v["inputRevision"] != late["revision"] {
				t.Fatal("旧单不可跨组沿用", v)
			}
			spans[v["from"].(string)] = v["until"].(string)
		}
	}
	if !maps.Equal(spans, map[string]string{start321: "2027-04-10", day321: "2027-05-01"}) {
		t.Fatal("甲的作用段不得含乙", spans)
	}
	for _, tx := range []planBody{saved, middle, current} {
		u.replay(tx)
	}
	t.Log("25日原件、400元覆盖、乙100元保留、工资及甲段", late["id"], late["revision"], current["id"], spans)
}
