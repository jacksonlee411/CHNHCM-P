//go:build integration

package bootstrap_test

import (
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleDefinitionNormalAccess129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则菜单权限")
	x.permitPayroll()
	const day = "2027-04-01"
	group := x.payGroup("RULE-MENU-A", "CALENDAR", 10)
	other := x.b.call("POST", payrollAPI+"/definitions", planBody{
		"code": "RULE-MENU-OTHER", "name": "另一定义", "from": "1900-01-01",
		"frequency": "MONTH", "currency": "CNY", "runType": "REGULAR",
	}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/groups", planBody{
		"from": "2026-11-01", "code": "RULE-MENU-B", "name": "另一定义的实际组",
		"definitionId": other["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 11,
	}, foundation.NewID(), 200)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	read := grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	const rules = payrollAPI + "/rules"
	path := rules + "/definitions?businessAt=" + day
	options := func() []any {
		t.Helper()
		return m.clerk.call("GET", path, nil, "", 200)["items"].([]any)
	}
	checkRead := func(actionCount int) planBody {
		t.Helper()
		items := options()
		if len(items) != 1 {
			t.Fatalf("只应列获权真实定义，实际 %v", items)
		}
		got := items[0].(planBody)
		if got["definitionId"] != group["definitionId"] || len(got["actions"].([]any)) != actionCount {
			t.Fatal("规则定义身份或可办动作与现权不符", got)
		}
		return got
	}
	m.clerk.call("GET", payrollAPI+"/setup", nil, "", 403)
	checkRead(0)
	firstMaintain := grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	if option := checkRead(1); option["actions"].([]any)[0] != "create" || option["defaultEffectiveDate"] != "1900-01-01" || option["expectedRevision"] != nil {
		t.Fatal("确无处理列表时应显示首次办理且无需借用历史修订", option)
	}
	m.revoke(firstMaintain)
	element := planBody{"id": foundation.NewID(), "code": "MENU-RULE", "name": "摆在真实定义内的规则",
		"method": "FIXED", "proration": "NONE", "amount": "100"}
	form := planBody{"definitionId": group["definitionId"], "from": day, "elements": []planBody{element}}
	program := x.b.call("POST", rules, form, foundation.NewID(), 200)
	original := rules + "/" + program["id"].(string) + "/revisions/" + program["revision"].(string)
	checkRead(0)
	m.clerk.call("GET", original, nil, "", 200)
	maintain := grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	option := checkRead(2)
	if option["programId"] != program["id"] || option["expectedRevision"] != program["revision"] {
		t.Fatal("维护预览须返回真实处理列表和预期修订", option)
	}
	form["id"], form["expectedRevision"] = option["programId"], option["expectedRevision"]
	element["amount"] = "130"
	m.revoke(maintain)
	checkRead(0)
	m.clerk.call("POST", rules, form, foundation.NewID(), 403)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	m.revoke(read)
	if got := options(); len(got) != 0 {
		t.Fatal("撤读后应从现权定义列表撤下", got)
	}
	m.clerk.call("GET", original, nil, "", 403)
	m.clerk.call("POST", rules, form, foundation.NewID(), 403)
	for _, table := range []string{"calculation_program_revision", "calculation_program_receipt"} {
		if count := x.f.scalar("SELECT count(*) FROM payroll."+table+" WHERE instance_id=$1 AND program_id=$2", x.f.instance, program["id"]); count != 1 {
			t.Fatal("撤权的旧表单须零新修订和回执", table, count)
		}
	}
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	accepted := m.clerk.call("POST", rules, form, foundation.NewID(), 200)
	t.Logf("规则菜单定义 %v，旧修订 %v，恢复权限后获权更正 %v", group["definitionId"], program["revision"], accepted["revision"])
}
