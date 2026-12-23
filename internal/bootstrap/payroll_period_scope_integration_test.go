//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func (m *queryManager) payrollRole(name string, actions ...string) string {
	command := a.ManagementCommand{
		Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions},
		NewScope:  &a.Definition{Kind: "scope", Name: "按计薪归属", TargetKind: "payroll_attribution", TargetID: m.instance},
		NewFields: &a.Definition{Kind: "fields", Name: "工资金额", Read: []string{"amount"}},
	}
	return m.cmd(m.root, command, 200)["target"].(string)
}

func (x *payrollCase) newPeriodClerk(additional ...string) *queryManager {
	return x.periodClerkFor("", additional...)
}
func (x *payrollCase) periodClerkFor(name string, additional ...string) *queryManager {
	return x.allowPeriodClerk(newQueryManager(x.f, x.sample.bu), name, additional...)
}
func (x *payrollCase) allowPeriodClerk(m *queryManager, name string, additional ...string) *queryManager {
	m.grantMatching(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil, name)
	m.grantMatching(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil, name)
	x.f.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
 SELECT instance_id,gen_random_uuid(),$2,scope_kind,scope_id,action,read_fields,write_fields
 FROM access.subject_grant WHERE principal_id=$1 AND action=ANY($3::text[])`,
		x.b.subject, m.account, append([]string{"legalentity.read", "legalpurpose.check"}, additional...))
	return m
}

func TestPayrollEffectivePayerAndUnpaidPeriod036(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	early := x.payGroup("036-EARLY", "CALENDAR", 10)
	h := x.sample.h
	h.correct(h.detail(x.sample.entity, ""), planBody{"name": "更名后的薪资公司"}, nil, 200)
	late := x.payGroup("036-LATE", "CALENDAR", 10)
	frozenPayer := func(group planBody) string { return group["legal"].([]any)[0].(planBody)["entityRevision"].(string) }
	if frozenPayer(early) == frozenPayer(late) || early["employerId"] != late["employerId"] || early["definitionId"] != late["definitionId"] {
		t.Fatal("两组应保留同一主体更名前后的两个原采用，并共用工资定义")
	}
	m := x.newPeriodClerk()
	role := m.payrollRole("全期双组核算员", "payroll.read", "payroll.run")
	scope := a.PayrollScope{Groups: []a.ScopeValue{}}
	candidates := func(dimension string) a.ScopePage {
		t.Helper()
		response := m.root.call("POST", "/api/v1/access/scope-candidates", a.ScopeSearch{
			Subject: m.account, Role: role, ConfigID: role, Dimension: dimension, Page: 1, PayrollDraft: &scope,
		}, "", 200)
		data, err := json.Marshal(response)
		must(t, err)
		var page a.ScopePage
		must(t, json.Unmarshal(data, &page))
		return page
	}
	payers := candidates("payers")
	if len(payers.Rows) != 1 || payers.Rows[0].Name != "更名后的薪资公司" || payers.Rows[0].Revision != frozenPayer(late) {
		t.Fatal("起授日主体候选", payers)
	}
	scope.Payer = payers.Rows[0]
	scope.Definition = candidates("definitions").Rows[0]
	scope.Groups = candidates("groups").Rows
	if len(scope.Groups) != 2 || len(candidates("selection").InvalidSelections) != 0 {
		t.Fatal("应能一起选择更名前后建立的两个组", scope)
	}
	command := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role, ConfigID: role, Attribution: &scope}
	counts := func() [3]int {
		return [3]int{
			x.f.scalar("SELECT count(*) FROM access.grant_assignment"),
			x.f.scalar("SELECT count(*) FROM access.grant_revision"),
			x.f.scalar("SELECT count(*) FROM access.management_receipt"),
		}
	}
	before := counts()
	scope.Payer.Revision = frozenPayer(early)
	m.cmd(m.root, command, 400)
	if counts() != before {
		t.Fatal("过期主体草稿被拒后应无新授予、修订和回执")
	}
	scope.Payer = payers.Rows[0]
	m.cmd(m.root, command, 200)
	if counts() != [3]int{before[0] + 1, before[1] + 1, before[2] + 1} {
		t.Fatal("两组合授应只保存一份授予、一条修订和一张回执")
	}
	later := x.membership(late, "2027-04-15", "后半月归组", "")
	x.membership(early, "2027-04-01", "前半月归组", later["revision"].(string))
	period := x.memberCalendar(late, "2027-04", "", "", "")["periodId"].(string)
	x.award("FIRST", "2027-04-21", "8000", nil)
	x.mapping(1, "")
	row := func(b *browser) planBody {
		return b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	}
	blocked := row(m.clerk)
	count := x.f.scalar("SELECT count(*) FROM payroll.trial")
	rejected := m.clerk.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	if blocked["canRun"] != false || blocked["issue"] != rejected["message"] || !strings.Contains(rejected["message"].(string), "2027-04-01") || x.f.scalar("SELECT count(*) FROM payroll.trial") != count {
		t.Fatal("无金额前段缺日历应给出同一原因，拒绝后无新试算", blocked, rejected)
	}
	x.memberCalendar(early, "2027-04", "", "", "")
	if row(m.clerk)["canRun"] != true {
		t.Fatal("补齐前段日历后应可试算")
	}
	trial := m.clerk.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 200)
	replacement := x.b.call("POST", payrollAPI+"/definitions", planBody{"from": "2026-11-01", "code": "036-NEW", "name": "更正的工资定义", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
	x.b.call("POST", payrollAPI+"/groups", planBody{"id": early["id"], "expectedVersion": early["revision"], "definitionId": replacement["id"], "from": "2027-04-01", "code": early["code"], "name": early["name"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
	if x.f.scalar("SELECT count(*) FROM payroll.trial WHERE id=$1 AND status='STALE'", trial["id"]) != 1 {
		t.Fatal("更正无金额段须将原试算标记为待重算")
	}
	// A database written by the previous binary can still carry READY for this original.
	x.f.exec("UPDATE payroll.trial SET status='READY' WHERE id=$1", trial["id"])
	prior := x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
	latest := row(x.b)["latest"].(planBody)
	history := x.b.call("GET", x.term, nil, "", 200)["trials"].([]any)[0].(planBody)
	if prior["status"] != "STALE" || latest["id"] != trial["id"] || latest["status"] != "STALE" || history["status"] != "STALE" || !reflect.DeepEqual(prior["attributions"], trial["attributions"]) {
		t.Fatal("前版旧件应在原号、工作台和历史同时提示重算，原采用保持可查", prior, latest, history)
	}
	recalculated := x.run(period, f.NewID())
	if recalculated["status"] != "READY" || recalculated["gross"] != trial["gross"] || reflect.DeepEqual(recalculated["attributions"], trial["attributions"]) {
		t.Fatal("重算应采用更正后的无金额段并保留原毛薪", recalculated)
	}
}
