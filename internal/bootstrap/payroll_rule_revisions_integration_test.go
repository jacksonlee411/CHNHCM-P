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
	command := planBody{"definitionId": groupA["definitionId"], "from": start, "elements": []planBody{first, retained}}
	initial := x.b.call("POST", rules, command, foundation.NewID(), 200)
	command["id"], command["expectedRevision"], command["from"] = initial["id"], initial["revision"], later
	next := x.b.call("POST", rules, command, foundation.NewID(), 200)
	original := rules + "/" + initial["id"].(string) + "/revisions/" + initial["revision"].(string)
	m.clerk.call("GET", original, nil, "", 200)
	cal := x.memberCalendar(groupB, month, "", "", "")
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": groupB["id"], "month": month, "payDate": cal["payDate"], "expectedVersion": cal["revision"],
		"excludedElements": []string{retainedID}}, foundation.NewID(), 200)
	deleted := x.b.call("POST", rules, planBody{"id": initial["id"], "expectedRevision": next["revision"],
		"definitionId": groupA["definitionId"], "from": later, "delete": true}, foundation.NewID(), 200)

	x.b.call("GET", original, nil, "", 200)
	m.clerk.call("GET", original, nil, "", 403)
	m.clerk.call("GET", rules+"?definitionId="+groupA["definitionId"].(string)+"&businessAt=2026-11-20", nil, "", 403)
	updated := maps.Clone(first)
	updated["name"] = "更正项目名称"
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
	cmd := planBody{"definitionId": group["definitionId"], "from": start, "elements": []planBody{base, meal, fixed, small}}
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
	cmd["id"], cmd["expectedRevision"], cmd["from"] = first["id"], first["revision"], later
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
