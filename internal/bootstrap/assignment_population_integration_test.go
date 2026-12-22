//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	staffapp "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestAssignmentPopulationReadScope(t *testing.T) {
	p := newPayScopeScenario(t)
	admin := p.x.h.b
	staff := p.runtime.Staffing.(staffapp.Service).Store.(*staffdb.Store)
	staff.Clock = func() time.Time { return p.clock.Clock() }
	defer pairDepartmentClock(&staff.Guard, &staff.Clock)()
	reader := *p.queryManager
	password := f.NewID()
	reader.account = p.create("department-reader", p.owner, password)
	reader.clerk = p.login("department-reader", password)
	scope := &a.PayScope{PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}, Departments: []a.ScopeValue{{ID: p.x.dep}}}
	issue := func(purpose string) string {
		t.Helper()
		role := reader.role(purpose, "assignment_population", p.instance)
		q := a.ScopeSearch{Role: role.ID, ConfigID: role.ID, Subject: reader.account, Dimension: "departments", Page: 1, Draft: scope}
		options := reader.root.call("POST", "/api/v1/access/scope-candidates", q, "", 200)
		if options["total"].(float64) < 1 || options["allPlans"] != false {
			t.Fatal("查询范围应只提供可用部门及实际职级", options)
		}
		return reader.cmd(reader.root, a.ManagementCommand{Operation: "grant.issue", Subject: reader.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)["target"].(string)
	}
	check := func(id string, expected int) planBody {
		t.Helper()
		return reader.clerk.call("GET", payPath(id)+"/context?businessAt=2026-12-01", nil, "", expected)
	}
	// Neither this account nor either original post has any individually assigned read.
	issue("employment")
	reader.clerk.call("POST", "/api/v1/personnel/directory/query", planBody{"page": 1, "pageSize": 20}, "", 403)
	reader.grant(reader.role("directory", "person", p.x.person), p.x.person, "duty", nil)
	reader.directory(1, 1, 1)
	readAssignment := func(id string, status int) {
		t.Helper()
		reader.clerk.call("GET", "/api/v1/assignments/"+id+"?businessAt=2026-12-01", nil, "", status)
	}
	readAssignment(p.main, 200)
	readAssignment(p.secondary, 403)
	check(p.main, 404)
	amount := issue("basepay")
	verifySalary := func(id string) {
		t.Helper()
		if v := check(id, 200)["current"].(planBody); v["amount"] != "8000.00" {
			t.Fatal("负责任职的原金额", v)
		}
	}
	verifySalary(p.main)
	check(p.secondary, 404)
	head := func(day string) any {
		return admin.call("GET", "/api/v1/assignments/"+p.secondary+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	transfer := func(day, dept string) {
		admin.call("POST", "/api/v1/assignments/"+p.secondary+"/transfers", planBody{"expectedSourceVersion": head(day), "businessDate": day, "department": dept, "job": p.x.job, "notice": "合成调动"}, f.NewID(), 200)
		p.today(day)
	}
	policies := admin.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	admin.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2026-11-01"}}, f.NewID(), 200)
	transfer("2026-12-17", p.x.dep)
	reader.directory(1, 2, 2)
	readAssignment(p.secondary, 200)
	verifySalary(p.secondary)
	history := issue("basepay.history")
	original := check(p.secondary, 200)["current"].(planBody)
	originalPath := "/api/v1/compensation/awards/" + original["awardId"].(string) + "/revisions/" + original["revision"].(string)
	reader.clerk.call("GET", originalPath, nil, "", 200)
	reader.revoke(history)
	verifySalary(p.secondary)
	reader.clerk.call("GET", originalPath, nil, "", 404)
	transfer("2026-12-18", p.operations)
	reader.directory(1, 1, 1)
	check(p.secondary, 404)
	verifySalary(p.main)
	reader.revoke(amount)
	check(p.main, 404)
	// Operations' P5 grant follows the actual promotion even when reading December 1 salary.
	scope.Departments = []a.ScopeValue{{ID: p.operations}}
	scope.Grades = []a.ScopeValue{{ID: p.grade}}
	issue("employment")
	originalAmount := issue("basepay")
	p.today("2026-12-15")
	check(p.secondary, 404)
	p.today("2026-12-16")
	verifySalary(p.secondary)
	for id, want := range map[string]bool{p.main: false, p.secondary: true} {
		v := viewMgmt(t, p.root, "grants?subject="+reader.account+"&panel=diagnosis&source=basepay&record="+id)
		if strings.Contains(v.Diagnosis, "已取得此项查阅权限") != want || !want && !strings.Contains(v.Diagnosis, "职责范围未覆盖") {
			t.Fatal("部门和职级人群的金额权限不符", v.Diagnosis)
		}
	}
	// The manager's one mandate covers one role, Operations and actual P5.
	role := reader.role("basepay", "assignment_population", p.instance)
	otherRole := reader.role("basepay", "assignment_population", p.instance)
	manager := p.create("limited-population", p.owner, password)
	limited := p.login("limited-population", password)
	p.cmd(p.root, a.ManagementCommand{Operation: "mandate.issue", Subject: manager, Limit: &a.ManagementLimit{
		Role: role.ID, ConfigID: role.ID, Owner: p.owner, Rights: []string{"assign"}, PayScope: scope,
	}}, 200)
	draft := &a.PayScope{Departments: []a.ScopeValue{}, Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}, PlanMode: "none"}
	for dimension, id := range map[string]string{"departments": p.operations, "grades": p.grade} {
		page := limited.call("POST", "/api/v1/access/scope-candidates", a.ScopeSearch{Subject: reader.account, Role: role.ID, ConfigID: role.ID, Page: 1, Dimension: dimension, Draft: draft}, "", 200)
		if page["total"] != 1.0 || page["rows"].([]any)[0].(planBody)["id"] != id {
			t.Fatalf("受限管理员可选的%s超出其委派 %v", dimension, page)
		}
	}
	grant := a.ManagementCommand{Operation: "grant.issue", Subject: reader.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}
	duplicate := p.cmd(limited, grant, 200)["target"].(string)
	before := p.scalar("SELECT count(*) FROM access.grant_assignment")
	outside := *scope
	outside.Departments = []a.ScopeValue{{ID: p.x.dep}}
	grant.PayScope = &outside
	limited.call("GET", "/api/v1/access/grants?subject="+reader.account+"&panel=diagnosis&source=basepay-history&record="+p.secondary, nil, "", 403)
	outOfScope := grant
	outOfScope.Instance, outOfScope.Request = p.instance, f.NewID()
	limited.call("POST", "/api/v1/access/preview", outOfScope, "", 403)
	p.cmd(limited, grant, 403)
	grant.Role, grant.ConfigID, grant.PayScope = otherRole.ID, otherRole.ID, scope
	p.cmd(limited, grant, 403)
	if p.scalar("SELECT count(*) FROM access.grant_assignment") != before {
		t.Fatal("超出委派后新增了个人授予")
	}
	if p.scalar("SELECT count(*) FROM access.query_target t JOIN access.grant_assignment a USING(instance_id,grant_id) WHERE a.principal_id=$1 AND t.assignment_id IS NOT NULL", reader.account) != 0 {
		t.Fatal("按部门查询不应生成个人任期授权")
	}
	preview := func(who *browser, id string) string {
		t.Helper()
		cmd := a.ManagementCommand{Instance: p.instance, Request: f.NewID(), Operation: "grant.revoke", Subject: reader.account, ID: id, Revision: 1}
		raw, err := json.Marshal(who.call("POST", "/api/v1/access/preview", cmd, "", 200))
		must(t, err)
		return string(raw)
	}
	detail := func(who *browser) string {
		t.Helper()
		view := viewMgmt(t, who, "grants?panel=grants&subject="+reader.account+"&record="+duplicate)
		for _, g := range view.Grants {
			if g.ID == duplicate {
				return strings.Join(g.Diagnosis, " ")
			}
		}
		t.Fatal("未查到受管分工")
		return ""
	}
	if got := preview(p.root, duplicate); !strings.Contains(got, "仍有另一份") || strings.Contains(got, "未找到可完整接替") || !strings.Contains(detail(p.root), "另有完整许可") {
		t.Fatal("同一运营部和实际职级的授权应能接替", got)
	}
	if got := preview(limited, duplicate); strings.Contains(got, "另一份") || strings.Contains(got, "未找到可完整接替") || strings.Contains(detail(limited), "另有完整许可") {
		t.Fatal("受限管理员不能获知委派外的授权", got)
	}
	reader.revoke(duplicate)
	verifySalary(p.secondary)
	grant.PayScope = &outside
	p.cmd(p.root, grant, 200)
	if got := preview(p.root, originalAmount); strings.Contains(got, "仍有另一份") || !strings.Contains(got, "未找到可完整接替") {
		t.Fatal("同职级的其他部门不能接替", got)
	}
	verifySalary(p.secondary)
	reader.revoke(originalAmount)
	check(p.secondary, 404)
	t.Run("管理委派须能授出原角色及完整期限", func(t *testing.T) {
		subject := p.create("delegate-population", p.owner, password)
		who := p.login("delegate-population", password)
		delegate := func(r string, until *time.Time, rights ...string) string {
			t.Helper()
			limit := &a.ManagementLimit{Role: r, ConfigID: r, Owner: p.owner, Rights: rights, PayScope: scope, Until: until}
			return p.cmd(p.root, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: limit}, 200)["target"].(string)
		}
		forever := delegate(role.ID, nil, "account", "assign")
		until := time.Now().Add(24 * time.Hour)
		short := delegate(role.ID, &until, "assign", "account")
		delegate(otherRole.ID, nil, "account", "assign")
		withdraw := func(id string, covered bool) a.ManagementCommand {
			t.Helper()
			in := a.ManagementCommand{Instance: p.instance, Request: f.NewID(), Operation: "mandate.revoke", Subject: subject, ID: id}
			raw, err := json.Marshal(p.root.call("POST", "/api/v1/access/preview", in, "", 200))
			must(t, err)
			if !strings.Contains(string(raw), "运营部") || !strings.Contains(string(raw), "P5") {
				t.Fatal("委派的部门职级不完整", string(raw))
			}
			if strings.Contains(string(raw), "仍有另一份") != covered || strings.Contains(string(raw), "未找到可完整接替") == covered {
				t.Fatal("管理委派完整接替判断错误", string(raw))
			}
			return in
		}
		withdraw(short, true)
		remove := withdraw(forever, false)
		p.cmd(p.root, remove, 200)
		assign := a.ManagementCommand{Operation: "grant.issue", Subject: reader.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}
		p.cmd(who, assign, 403)
		end := until.Add(-time.Hour)
		assign.Until = &end
		p.cmd(who, assign, 200)
		assign.Role, assign.ConfigID, assign.Until = otherRole.ID, otherRole.ID, nil
		p.cmd(who, assign, 200)
	})
}
