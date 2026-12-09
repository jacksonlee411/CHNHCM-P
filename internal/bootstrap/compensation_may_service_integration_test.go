//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"strings"
	"testing"
)

func TestMayServicePlanAndAward319(t *testing.T) {
	p := payScopeForPosts(t, true, true)
	admin := p.x.h.b
	operator := *p.queryManager
	operator.account = admin.subject
	operator.grant(operator.role("basepay.history", "enterprise", p.enterprise), p.secondary, "duty", nil)
	var today string
	must(t, p.admin.QueryRow(p.ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today))
	p.today(today)
	// The plan, catalog, responsibility and salary commands use product HTTP
	// routes. The existing fixture seeds the two assignments and salary duties.
	issue := func(name, field string, write bool, scope *access.HRServiceSelection, actions ...string) string {
		t.Helper()
		kind, target := "enterprise", p.enterprise
		if scope != nil {
			kind, target = access.HRServiceScopeKind, p.instance
		}
		fields := &access.Definition{Kind: "fields", Name: name, Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		role := p.cmd(p.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions}, NewScope: &access.Definition{Kind: "scope", Name: name, TargetKind: kind, TargetID: target}, NewFields: fields}, 200)["target"].(string)
		return p.cmd(p.root, access.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: admin.subject, Source: "duty", HRService: scope}, 200)["target"].(string)
	}
	issue("目录查阅", access.HRServiceCatalogField, false, nil, access.HRServiceCatalogRead)
	issue("目录维护", access.HRServiceCatalogField, true, nil, access.HRServiceCatalogMaintain)
	directory := func(kind, code, name, parent string) access.HRServiceUnit {
		cmd := planBody{"action": "create", "requestId": f.NewID(), "code": code, "name": name, "parentId": parent, "effectiveDate": "1900-01-01"}
		v := admin.call("POST", "/api/v1/hr-management-catalog/"+kind, cmd, "", 200)
		return access.HRServiceUnit{ID: v["id"].(string), SourceVersion: v["sourceVersion"].(string), RecordID: v["recordId"].(string), Revision: v["revision"].(string), Code: code, Name: name}
	}
	east := directory("areas", "MAY-EAST", "华东", "")
	city := directory("subareas", "MAY-SH", "上海", east.ID)
	west := directory("areas", "MAY-WEST", "华西", "")
	otherCity := directory("subareas", "MAY-SH", "上海", west.ID)
	tree := &access.HRServiceSelection{Area: east, IncludeSubareas: true}
	issue("原对象指派移交", access.HRServiceAssignmentField, true, nil, access.HRServiceObjectRegister, access.HRServiceObjectTransfer)
	issue("指派移交到华东", access.HRServiceAssignmentField, true, tree, "hrservice.assign", "hrservice.transfer.in", "hrservice.transfer.out")
	issue("关系归属查阅", access.HRServiceResponsibilityField, false, tree, access.HRServiceRelationshipSourceRead, access.HRServiceRelationshipSourceHistory)
	traceGrant := issue("任职归属查阅", access.HRServiceResponsibilityField, false, tree, access.HRServiceAssignmentSourceRead, access.HRServiceAssignmentSourceHistory)
	const may = "2028-05-01"
	end := "2028-05-31"
	url := "/api/v1/employments/" + p.x.hire["employment"].(string) + "/hr-service"
	assign := func(assignment, op, from, last string, child bool) planBody {
		t.Helper()
		v := admin.call("GET", url+"?assignmentId="+assignment+"&businessAt="+today, nil, "", 200)
		cmd := planBody{"operation": op, "from": from, "objectVersion": v["objectVersion"], "employmentVersion": v["employmentVersion"], "termVersion": v["termVersion"], "areaId": east.ID, "areaRevision": east.Revision, "areaSource": east.SourceVersion}
		if assignment != "" {
			cmd["assignmentId"], cmd["lastDay"] = assignment, last
		}
		if child {
			cmd["subareaId"], cmd["subareaSource"], cmd["subareaRevision"] = city.ID, city.SourceVersion, city.Revision
		}
		return admin.call("POST", url, cmd, f.NewID(), 200)
	}
	// Register an already-effective relationship so current source rights
	// and May's assignment exception refer to different dated originals.
	assign("", "assign", "2026-11-01", "", false)
	april := admin.call("POST", payPath(p.secondary), payInput(admin, p.secondary, "2028-04-01", "ADJUST", p.a, "5000"), f.NewID(), 200)["award"].(planBody)
	exception := assign(p.secondary, "transfer", may, end, true)
	rows := admin.call("GET", plans210+"/service-choices?dimension=hrServiceSubarea&businessAt="+may+"&q=MAY-SH", nil, "", 200)["items"].([]any)
	if len(rows) != 2 || rows[0].(planBody)["id"] != city.ID || rows[1].(planBody)["id"] != otherCity.ID || rows[0].(planBody)["name"] == rows[1].(planBody)["name"] {
		t.Fatal(rows)
	}
	p.clerk.call("GET", plans210+"/service-choices?dimension=hrServiceSubarea&businessAt="+may, nil, "", 403)
	old := admin.call("GET", plans210+"/"+p.a, nil, "", 200)["record"].(planBody)
	links := component210(old, "BASIC")["rates"].([]any)
	var rate string
	for _, r := range links {
		v := r.(planBody)
		if v["gradeId"] == p.grade {
			rate = v["rateId"].(string)
		}
	}
	choices := []planBody{{"group": "服务与职级", "dimension": "hrServiceArea", "id": east.ID}, {"group": "服务与职级", "dimension": "grade", "id": p.grade}}
	scope := func() planBody { return planBody{"mode": "SELECTED", "choices": choices} }
	in := newPlan210("MAY-319", scope(), sourceRow210(p.grade, planBody{"objectId": rate}, "MONTH"))
	in["effectiveDate"] = may
	receipt := admin.call("POST", plans210, in, f.NewID(), 200)
	plan := receipt["objectId"].(string)
	observe := func(main, side bool) string {
		t.Helper()
		record := admin.call("GET", plans210+"/"+plan+"/on-date?businessAt="+may, nil, "", 200)["record"].(planBody)
		version := record["scope"].(planBody)["version"].(string)
		for _, row := range []struct {
			term string
			want bool
		}{{p.main, main}, {p.secondary, side}} {
			v := admin.call("GET", payPath(row.term)+"/context?businessAt="+may+"&action=ADJUST&planId="+plan, nil, "", 200)
			b, ok := v["selectedBasis"].(planBody)
			if ok != row.want || ok && b["scopeVersion"] != version {
				t.Fatal("同任期资格", row.term, row.want, v)
			}
			t.Logf("条件 %s 任期 %s 合格 %t", version, row.term, ok)
		}
		return version
	}
	v1 := observe(false, false)
	choices = append(choices, planBody{"group": "服务与职级", "dimension": "hrServiceSubarea", "id": city.ID})
	correct := func() {
		t.Helper()
		receipt = admin.call("POST", plans210+"/"+plan, command210("CORRECT", receipt, "", planBody{"scope": scope()}), f.NewID(), 200)
	}
	correct()
	saved := admin.call("GET", plans210+"/"+plan+"/on-date?businessAt="+may, nil, "", 200)["record"].(planBody)["scope"].(planBody)["members"].([]any)
	childLabel := ""
	for _, row := range saved {
		v := row.(planBody)
		if v["id"] == city.ID {
			childLabel = v["name"].(string)
		}
	}
	if !strings.Contains(childLabel, east.Code) || !strings.Contains(childLabel, city.Name) {
		t.Fatal("保存的子范围缺少父范围", saved)
	}
	v2 := observe(false, true)
	input := payInput(admin, p.secondary, may, "ADJUST", plan, "5500")
	award := admin.call("POST", payPath(p.secondary), input, f.NewID(), 200)["award"].(planBody)
	choices = append(choices, planBody{"dimension": "hrServiceSubarea", "id": city.ID, "exclude": true}, planBody{"group": "另一允许组", "dimension": "grade", "id": p.grade})
	correct()
	v3 := observe(false, false)
	if v1 == v2 || v2 == v3 || v1 == v3 {
		t.Fatal("条件版本必须独立", v1, v2, v3)
	}
	stale := f.NewID()
	input["expectedVersion"] = award["revision"]
	admin.call("POST", payPath(p.secondary), input, stale, 422)
	if _, n := p.count(p.secondary, stale); n != 0 {
		t.Fatal("失效候选留下回执")
	}
	original := func(r planBody) planBody {
		return admin.call("GET", "/api/v1/compensation/awards/"+r["awardId"].(string)+"/revisions/"+r["revision"].(string), nil, "", 200)
	}
	mayAward := original(award)
	basis := mayAward["basis"].(planBody)
	source := basis["hrService"].(planBody)
	if source["revision"] != exception["revision"] || source["subareaRevision"] != city.Revision || source["until"] != "2028-06-01" || source["sourceKind"] != "assignment" || basis["scopeVersion"] != v2 || mayAward["amount"] != "5500.00" {
		t.Fatal(mayAward)
	}
	if v := original(april); v["amount"] != "5000.00" || v["basis"].(planBody)["hrService"] != nil {
		t.Fatal(v)
	}
	timeline := payPath(p.secondary) + "?selectedAwardId=" + award["awardId"].(string)
	periods := admin.call("GET", timeline, nil, "", 200)["policyPeriods"].([]any)
	if len(periods) < 2 || periods[0].(planBody)["endInclusive"] != "2028-05-31" {
		t.Fatal("未反映任期例外的终点", periods)
	}
	p.cmd(p.root, access.ManagementCommand{Operation: "grant.revoke", Subject: admin.subject, ID: traceGrant, Revision: 1}, 200)
	if periods = admin.call("GET", timeline, nil, "", 200)["policyPeriods"].([]any); len(periods) != 0 {
		t.Fatal("撤归属读权后暴露了归属变动日", periods)
	}
	if v := original(award); v["amount"] != "5500.00" || v["basis"].(planBody)["hrService"] != nil {
		t.Fatal("撤归属读权后应只裁去归属原件", v)
	}
}

func TestMayServiceUpgradeFrom120(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00120" })))
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("五月程序接入了旧账本")
	}
	instance, assignment, award, revision, actor := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	_, err := pool.Exec(ctx, `SELECT compensation.insert_award_adoption($1,$2,$3,$4,'2028-04-01',5000,NULL,'FIRST','四月核定','',$5,
      '{"currency":"CNY","frequency":"MONTH","unit":"PER_MONTH","precision":2,"businessAt":"2028-04-01"}'::jsonb)`, instance, assignment, award, revision, actor)
	must(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO compensation.award_period(instance_id,assignment_id,award_id,revision,start_date) VALUES($1,$2,$3,$4,'2028-04-01')`, instance, assignment, award, revision)
	must(t, err)
	const fingerprint = `SELECT to_jsonb(r)::text,compensation.award_adoption(r)::text,r.xmin::text FROM compensation.award_revision r WHERE revision=$1`
	snapshot := func() (v [3]string) {
		t.Helper()
		must(t, pool.QueryRow(ctx, fingerprint, revision).Scan(&v[0], &v[1], &v[2]))
		return
	}
	before := snapshot()
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	var kept bool
	must(t, pool.QueryRow(ctx, `SELECT r.amount=5000 AND p.start_date='2028-04-01' AND compensation.award_hr_service_original(r) IS NULL
      FROM compensation.award_revision r JOIN compensation.award_period p USING(instance_id,assignment_id,award_id,revision) WHERE r.revision=$1`, revision).Scan(&kept))
	if !kept || before != snapshot() {
		t.Fatal("升级改动了四月原行或为旧核定补写了服务来源")
	}
}
