//go:build integration

package bootstrap_test

import (
	"net/url"
	"slices"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPaySourceAccess319(t *testing.T) {
	m := managed(t)
	operator := m.login("admin", m.fixture.password)
	svc := m.runtime.Management.(*accessdb.Store)
	const day = "2028-04-01"
	grade := operator.call("POST", "/api/v1/grades", planBody{"code": "P5", "name": "五级", "effectiveDate": day, "operationType": "CREATE", "operationReason": "NEW_GRADE"}, f.NewID(), 201)
	rate := operator.call("POST", rates210, planBody{"action": "CREATE", "gradeId": grade["objectId"], "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "effectiveDate": day, "changes": planBody{"form": "RANGE", "minimum": "5000", "guidance": "5250", "maximum": "5500"}}, f.NewID(), 200)
	planInput := newPlan210("SOURCE-PAY", planBody{"mode": "ENTERPRISE"}, sourceRow210(grade["objectId"].(string), rate, "MONTH"))
	planInput["effectiveDate"] = day
	plan := operator.call("POST", plans210, planInput, f.NewID(), 200)
	other := operator.call("POST", plans210, newPlan210("SOURCE-OTHER", planBody{"mode": "ENTERPRISE"}, fixed210("FIX", "津贴", "10", "MONTH")), f.NewID(), 200)
	view := viewMgmt(t, m.root, "roles?choices=1")
	var enterprise string
	for _, row := range view.Targets {
		if row.Kind == "enterprise" {
			enterprise = row.ID
		}
	}
	type sample struct {
		fact        a.PaySourceFact
		fields      []string
		role, grant string
	}
	source := func(kind string, row planBody, fields ...string) sample {
		t.Helper()
		record, rev := "recordId", "revision"
		if kind == "grade" {
			record, rev = "selectedRecordId", "selectedRecordRevision"
		}
		fact := a.PaySourceFact{InstanceID: m.instance, EnterpriseID: enterprise, Kind: kind, ObjectID: row["objectId"].(string), BusinessAt: day, SourceVersion: row["sourceVersion"].(string), RecordID: row[record].(string), Revision: row[rev].(string)}
		if !fact.Valid(m.instance) || !slices.ContainsFunc(view.Targets, func(t a.Target) bool { return t.Kind == kind && t.ID == fact.ObjectID && t.Name != "" }) {
			t.Fatalf("未能从目录核对 %s %s", kind, fact.ObjectID)
		}
		slices.Sort(fields)
		return sample{fact: fact, fields: fields}
	}
	samples := []sample{source("compplan", plan, "code", "components", "rates", "scope"), source("graderate", rate, "minimum", "maximum"), source("grade", grade, "name")}
	t.Run("普通配置经办人创建并重开具名计划", func(t *testing.T) {
		password := f.NewID()
		subject := m.create("plan-config319", m.instance, password)
		clerk := m.login("plan-config319", password)
		setup := []string{"code", "name", "effectiveDate", "scope", "components", "rates"}
		issue := func(action string, read, write []string) {
			t.Helper()
			role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
				Version:   &a.Definition{Kind: "role", Name: action, EffectiveOn: "1900-01-01", Actions: []string{action}},
				NewScope:  &a.Definition{Kind: "scope", Name: action + "企业", TargetKind: "enterprise", TargetID: enterprise},
				NewFields: &a.Definition{Kind: "fields", Name: action + "字段", Read: read, Write: write}}, 200)["target"].(string)
			request := f.NewID()
			receipt := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Request: request, Subject: subject, Role: role, Source: "duty"}, 200)
			if m.root.call("GET", "/api/v1/access/submissions/"+request, nil, "", 200)["target"] != receipt["target"] {
				t.Fatal("授权未能按请求号读回")
			}
			t.Logf("%s 授予 %s 请求 %s", action, receipt["target"], request)
		}
		issue("compplan.read", append(slices.Clone(setup), "status"), nil)
		issue("compplan.create", setup, setup)
		issue("grade.read", []string{"name", "code"}, nil)
		issue(a.HRServiceCatalogRead, []string{a.HRServiceCatalogField}, nil)
		issue("graderate.reference", []string{"gradeId", "currency", "frequency", "unit", "precision"}, nil)
		context := clerk.call("GET", plans210+"/create-context", nil, "", 200)
		candidates := clerk.call("GET", plans210+"/rate-candidates?businessAt="+day+"&currency=CNY&frequency=MONTH", nil, "", 200)
		if len(candidates["items"].([]any)) != 1 || candidates["items"].([]any)[0].(planBody)["rateId"] != rate["objectId"] {
			t.Fatalf("P5 月薪标候选不符: %v", candidates)
		}
		input := newPlan210("CONFIG-P5", planBody{"mode": "SELECTED", "choices": []planBody{{"dimension": "grade", "id": grade["objectId"]}}}, sourceRow210(grade["objectId"].(string), rate, "MONTH"))
		input["effectiveDate"] = day
		created := clerk.call("POST", plans210, input, f.NewID(), 200)
		opened := clerk.call("GET", resultPath210(plans210, created)+"/on-date?businessAt="+day, nil, "", 200)
		if opened["record"].(planBody)["revision"] != created["revision"] {
			t.Fatal("重开计划未对应原修订")
		}
		t.Logf("计划 %s 修订 %s 新建可写 %v", created["objectId"], created["revision"], context["writable"])
	})
	control := source("compplan", other, "code").fact
	pass := f.NewID()
	subject := m.create("sources319", m.instance, pass)
	clerk := m.login("sources319", pass)
	origin, err := url.Parse(m.server.URL)
	must(t, err)
	check := func(b *browser, fact a.PaySourceFact, history bool, want []string, wantEntry bool) {
		t.Helper()
		tx, err := svc.Pool.Begin(m.ctx)
		must(t, err)
		defer tx.Rollback(m.ctx)
		g, err := svc.Guard(m.ctx, tx, a.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value})
		must(t, err)
		entry, err := a.PaySourceEntry(m.ctx, g, fact.EnterpriseID, fact.Kind)
		must(t, err)
		d, err := a.PaySourceRead(m.ctx, g, fact, history)
		must(t, err)
		if entry != wantEntry || d.Allowed != (len(want) > 0) || !slices.Equal(d.ReadFields, want) || len(d.WriteFields) > 0 {
			t.Fatalf("%s %s history=%t entry=%t decision=%+v want %v", fact.Kind, fact.ObjectID, history, entry, d, want)
		}
		must(t, g.ValidateUse())
		must(t, tx.Commit(m.ctx))
	}
	issue := func(name, action string, fact a.PaySourceFact, fields []string) (string, string) {
		t.Helper()
		role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: name, Actions: []string{action}}, NewScope: &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: fact.Kind, TargetID: fact.ObjectID}, NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: fields}}, 200)["target"].(string)
		request := f.NewID()
		grant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Request: request, Subject: subject, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
		if m.root.call("GET", "/api/v1/access/submissions/"+request, nil, "", 200)["target"] != grant {
			t.Fatal("授予回执原号不符")
		}
		t.Logf("%s 角色 %s 授予 %s 请求 %s", name, role, grant, request)
		return role, grant
	}
	for i := range samples {
		s := &samples[i]
		check(clerk, s.fact, false, nil, false)
		s.role, s.grant = issue(s.fact.Kind, s.fact.Kind+".read", s.fact, s.fields)
		check(clerk, s.fact, false, s.fields, true)
		check(clerk, s.fact, true, nil, true)
	}
	check(clerk, control, false, nil, true)
	wrong := samples[0].fact
	wrong.EnterpriseID = f.NewID()
	check(clerk, wrong, false, nil, false)
	bad := samples[0].fact
	bad.RecordID = ""
	check(clerk, bad, false, nil, true)
	// Two definitions can agree today and diverge later. A delegated manager
	// may issue only the source role whose own scheduled ceiling they hold.
	otherRole, spareGrant := issue("同一薪标另行排期", "graderate.read", samples[1].fact, samples[1].fields)
	var future a.Definition
	for _, d := range viewMgmt(t, m.root, "roles?object="+otherRole).Versions {
		if d.ID == otherRole {
			future = d
			break
		}
	}
	dayStart, err := time.ParseInLocation(time.DateOnly, view.Today, f.Shanghai)
	must(t, err)
	future.EffectiveOn, future.RecordID = dayStart.AddDate(0, 0, 4).Format(time.DateOnly), ""
	m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Revision: future.Number, Version: &future, NewFields: &a.Definition{Kind: "fields", Name: "未来薪带与指导额", Read: []string{"minimum", "maximum", "guidance"}}}, 200)
	managerID := m.create("source-manager319", m.instance, pass)
	manager := m.login("source-manager319", pass)
	first := samples[1].role
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{MaxProxyDays: 1, Owner: m.instance, Rights: []string{"assign", "delegate"}, Role: first, ConfigID: first}}, 200)
	choices := viewMgmt(t, manager, "grants?choices=1&subject="+subject)
	if !slices.ContainsFunc(choices.Versions, func(d a.Definition) bool { return d.ID == first && slices.Contains(d.Options, "assign") }) {
		t.Fatal("委派目录缺少原角色")
	}
	if slices.ContainsFunc(choices.Versions, func(d a.Definition) bool { return d.ID == otherRole && slices.Contains(d.Options, "assign") }) {
		t.Fatal("委派候选含另一个角色")
	}
	m.cmd(manager, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: otherRole, ConfigID: otherRole, Source: "duty"}, 403)
	m.cmd(manager, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{MaxProxyDays: 1, Owner: m.instance, Rights: []string{"assign"}, Role: otherRole, ConfigID: otherRole}}, 403)
	// A stale form for an unavailable role has the same ordinary denial as an absent role.
	// Only a manager who can still select that role may receive a version conflict.
	for _, unavailable := range []string{otherRole, f.NewID()} {
		m.cmd(manager, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: unavailable, Source: "duty"}, 403)
		m.cmd(manager, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{Owner: m.instance, Rights: []string{"assign"}, Role: unavailable, MaxProxyDays: 1}}, 403)
	}

	delegated := m.cmd(manager, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: first, ConfigID: first, Source: "duty"}, 200)
	sublimit := m.cmd(manager, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{Owner: m.instance, Rights: []string{"assign"}, Role: first, ConfigID: first, MaxProxyDays: 1}}, 200)
	for _, receipt := range []map[string]any{delegated, sublimit} {
		got := manager.call("GET", "/api/v1/access/submissions/"+receipt["requestId"].(string), nil, "", 200)
		if got["target"] != receipt["target"] {
			t.Fatal("受委派人按请求号查回的原件不同")
		}
	}
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: delegated["target"].(string), Revision: 1}, 200)
	check(clerk, samples[1].fact, false, samples[1].fields, true)

	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: spareGrant, Revision: 1}, 200)
	_, hist := issue("计划历史", "compplan.history.read", samples[0].fact, []string{"code", "name"})
	check(clerk, samples[0].fact, true, []string{"code"}, true)
	revoke := func(id string) {
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: id, Revision: 1}, 200)
	}
	revoke(hist)
	check(clerk, samples[0].fact, true, nil, true)
	// A concurrent actions-only correction keeps the same object and fields.
	// Each form must pin the role revision that the manager actually reviewed.
	changedRole, initialGrant := issue("仅动作更正", "grade.read", samples[2].fact, []string{"name"})
	current := viewMgmt(t, m.root, "roles?object="+changedRole).RoleRecords[0]
	current.Actions = append(current.Actions, "grade.history.read")
	m.cmd(m.root, a.ManagementCommand{Operation: "role.correct", ID: current.ID, Revision: current.Number, Version: &current}, 200)
	corrected := viewMgmt(t, m.root, "roles?object="+changedRole).RoleRecords[0]
	for _, config := range []string{"", current.ID, corrected.ID} {
		status := 409
		if config == corrected.ID {
			status = 200
		}
		for _, cmd := range []a.ManagementCommand{
			{Operation: "grant.issue", Subject: subject, Role: changedRole, Scope: current.Scope, Fields: current.Fields, ConfigID: config, Source: "duty"},
			{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{MaxProxyDays: 1, Owner: m.instance, Rights: []string{"assign"}, Role: changedRole, Scope: current.Scope, Fields: current.Fields, ConfigID: config}},
		} {
			cmd.Request = f.NewID()
			result := m.cmd(m.root, cmd, status)
			if status == 409 {
				if m.scalar("SELECT count(*) FROM access.management_receipt WHERE request_id=$1", cmd.Request) != 0 {
					t.Fatal("失效角色配置产生了成功回执")
				}
			} else if cmd.Operation == "grant.issue" {
				id := result["target"].(string)
				revoke(id)
				archived := viewMgmt(t, m.root, "grants?subject="+subject+"&record="+id)
				if !slices.ContainsFunc(archived.RoleRecords, func(d a.Definition) bool {
					return d.ID == corrected.ID && d.Name == current.Name && slices.Contains(d.Actions, "grade.history.read")
				}) {
					t.Fatal("撤回后无法按原配置读取授予时的角色和动作")
				}
			}
		}
	}
	otherGrant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: changedRole, ConfigID: corrected.ID, Source: "duty"}, 200)["target"].(string)
	corrected.EffectiveOn = dayStart.AddDate(0, 0, 1).Format(time.DateOnly)
	m.cmd(m.root, a.ManagementCommand{Operation: "role.correct", ID: corrected.ID, Revision: corrected.Number, Version: &corrected}, 200)
	page := viewMgmt(t, m.root, "grants?subject="+subject)
	for grantID, config := range map[string]string{initialGrant: current.ID, otherGrant: corrected.ID} {
		if !slices.ContainsFunc(page.Grants, func(g a.ManagedGrant) bool { return g.ID == grantID && g.ConfigID == config && g.State == "disabled" }) ||
			!slices.ContainsFunc(page.RoleRecords, func(d a.Definition) bool {
				return d.ID == config && slices.Contains(d.Actions, "grade.history.read") == (config == corrected.ID)
			}) {
			t.Fatal("今天没有生效配置的两份授予应各按其原动作显示")
		}
	}
	options := viewMgmt(t, m.root, "grants?subject="+subject+"&choices=filters")
	if !slices.ContainsFunc(options.Versions, func(d a.Definition) bool { return d.Kind == "role" && d.ID == changedRole }) ||
		slices.ContainsFunc(options.Versions, func(d a.Definition) bool { return d.Kind == "role" && d.ID == corrected.ID }) {
		t.Fatal("筛选应为同一角色提供一个选项")
	}
	filtered := viewMgmt(t, m.root, "grants?subject="+subject+"&version="+changedRole)
	for _, id := range []string{initialGrant, otherGrant} {
		if !slices.ContainsFunc(filtered.Grants, func(g a.ManagedGrant) bool { return g.ID == id }) {
			t.Fatal("按角色筛选漏掉另一配置的原授予")
		}
	}

	corrected = viewMgmt(t, m.root, "roles?object="+changedRole).RoleRecords[0]
	corrected.EffectiveOn = current.EffectiveOn
	revoke(otherGrant)

	revoke(initialGrant)
	corrected.Inactive = true
	m.cmd(m.root, a.ManagementCommand{Operation: "role.correct", ID: corrected.ID, Revision: corrected.Number, Version: &corrected}, 200)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: changedRole, ConfigID: corrected.ID, Source: "duty"}, 409)
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{MaxProxyDays: 1, Owner: m.instance, Rights: []string{"assign"}, Role: changedRole, ConfigID: corrected.ID}}, 409)
	check(clerk, samples[2].fact, false, samples[2].fields, true)

	// Check both orders: change the published target with an outstanding duty,
	// then try issuing a duty and a mandate over an already scheduled change.
	midnight, err := time.ParseInLocation(time.DateOnly, view.Today, f.Shanghai)
	must(t, err)
	boundary := midnight.AddDate(0, 0, 2)
	var base a.Definition
	for _, d := range viewMgmt(t, m.root, "roles?object="+samples[0].role).Versions {
		if d.ID == samples[0].role {
			base = d
			break
		}
	}
	base.EffectiveOn, base.RecordID = boundary.Format(time.DateOnly), ""
	change := a.ManagementCommand{Operation: "role.add", Version: &base, Revision: base.Number, NewScope: &a.Definition{Kind: "scope", Name: "另一份计划", TargetKind: "compplan", TargetID: control.ObjectID}}
	m.cmd(m.root, change, 400)
	base.Inactive = true
	m.cmd(m.root, change, 400)
	for i, s := range samples {
		revoke(s.grant)
		check(clerk, s.fact, false, nil, false)
		if i+1 < len(samples) {
			next := samples[i+1]
			check(clerk, next.fact, false, next.fields, true)
		}
	}
	m.cmd(m.root, change, 200)
	issueScheduled := a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: samples[0].role, ConfigID: samples[0].role, Source: "duty"}
	mandate := a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{MaxProxyDays: 1, Rights: []string{"assign"}, Owner: m.instance, Role: samples[0].role, ConfigID: samples[0].role}}
	m.cmd(m.root, issueScheduled, 400)
	m.cmd(m.root, mandate, 400)
	issueScheduled.Until, mandate.Limit.Until = &boundary, &boundary
	m.cmd(m.root, issueScheduled, 200)
	m.cmd(m.root, mandate, 200)
	check(clerk, control, false, nil, true)
}
