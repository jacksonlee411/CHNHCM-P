//go:build integration

package bootstrap_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	rdb "chnhcm.local/chnhcm/internal/contexts/analytics/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHRServiceReportActualTermsAndOriginals(t *testing.T) {
	type M = map[string]any
	now := time.Now().In(f.Shanghai)
	day := func(delta int) string { return now.AddDate(0, 0, delta).Format(time.DateOnly) }
	x := setupDatedAssignment(t, day(-7), "报表合成林禾")
	db, b := x.h.f, x.h.b
	db.runtime.HRReports.(*rdb.Store).PageSize = 1
	pass := f.NewID()
	_, err := bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: f.NewID(), Operation: "bootstrap", Login: "security", Password: pass, Reason: "报告隔离实库验证", Operator: "本机", MaxProxyDays: new(7)})
	must(t, err)
	m := &managementFixture{db, db.login("security", pass), pass}
	var enterprise string
	for _, target := range viewMgmt(t, m.root, "roles").Targets {
		if target.Kind == "enterprise" {
			enterprise = target.ID
		}
	}
	if enterprise == "" {
		t.Fatal("未取得企业")
	}
	role := func(name, kind, target, field string, write bool, actions ...string) string {
		t.Helper()
		fields := &a.Definition{Kind: "fields", Name: name + "字段", Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions}, NewScope: &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: target}, NewFields: fields}, 200)["target"].(string)
	}
	grant := func(subject, role string, scope *a.HRServiceSelection) string {
		t.Helper()
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role, HRService: scope, Source: "duty"}, 200)["target"].(string)
	}
	revoke := func(subject, g string) {
		t.Helper()
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: g, Revision: 1}, 200)
	}
	grant(b.subject, role("目录阅读", "enterprise", enterprise, a.HRServiceCatalogField, false, a.HRServiceCatalogRead), nil)
	grant(b.subject, role("目录设置", "enterprise", enterprise, a.HRServiceCatalogField, true, a.HRServiceCatalogMaintain), nil)
	create := func(code, name, parent string) a.HRServiceUnit {
		t.Helper()
		kind := "areas"
		cmd := M{"requestId": f.NewID(), "code": code, "name": name, "action": "create", "effectiveDate": "1900-01-01"}
		if parent != "" {
			cmd["parentId"] = parent
			kind = "subareas"
		}
		v := b.call("POST", "/api/v1/hr-management-catalog/"+kind, cmd, "", 200)
		return a.HRServiceUnit{ID: v["id"].(string), Code: code, Name: name, RecordID: v["recordId"].(string), Revision: v["revision"].(string), SourceVersion: v["sourceVersion"].(string)}
	}
	hq := a.HRServiceSelection{Area: create("HQ", "总部", "")}
	east := a.HRServiceSelection{Area: create("EAST", "华东", "")}
	tree := east
	tree.IncludeSubareas = true
	sh := create("SH", "上海", east.Area.ID)
	child := a.HRServiceSelection{Area: east.Area, Subarea: &sh}
	grant(b.subject, role("人员指派", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectRegister, a.HRServiceObjectTransfer), nil)
	for _, r := range []string{
		role("指派和移交", a.HRServiceScopeKind, db.instance, a.HRServiceAssignmentField, true, "hrservice.assign", "hrservice.transfer.in", "hrservice.transfer.out"),
		role("查看本次归属", a.HRServiceScopeKind, db.instance, a.HRServiceResponsibilityField, false, a.HRServiceRelationshipSourceRead, a.HRServiceAssignmentSourceRead),
	} {
		grant(b.subject, r, &tree)
		grant(b.subject, r, &hq)
	}
	relation, primary := x.hire["employment"].(string), x.hire["assignment"].(string)
	policy := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": policy["version"], "row": M{"id": f.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": day(-7)}}, f.NewID(), 200)
	src := b.call("GET", "/api/v1/assignments/"+primary+"?businessAt="+day(-6), nil, "", 200)
	add := b.call("POST", "/api/v1/assignments/"+primary+"/additional-assignments", M{"expectedSourceVersion": src["sourceVersion"], "from": day(-6), "parallel": false, "department": x.dep, "job": x.job, "notice": "服务报表兼岗"}, f.NewID(), 200)
	secondary := add["assignment"].(string)
	put := func(rel, term, op, from, last string, scope a.HRServiceSelection) string {
		t.Helper()
		path := "/api/v1/employments/" + rel + "/hr-service"
		v := b.call("GET", path+"?assignmentId="+term, nil, "", 200)
		cmd := M{"operation": op, "objectVersion": v["objectVersion"], "employmentVersion": v["employmentVersion"], "termVersion": v["termVersion"], "from": from,
			"areaId": scope.Area.ID, "areaSource": scope.Area.SourceVersion, "areaRevision": scope.Area.Revision}
		if term != "" {
			cmd["assignmentId"], cmd["lastDay"] = term, last
		}
		if scope.Subarea != nil {
			cmd["subareaId"], cmd["subareaSource"], cmd["subareaRevision"] = scope.Subarea.ID, scope.Subarea.SourceVersion, scope.Subarea.Revision
		}
		return b.call("POST", path, cmd, f.NewID(), 200)["revision"].(string)
	}
	put(relation, "", "assign", day(-7), "", hq)
	eastRev := put(relation, "", "transfer", day(-2), "", east)
	childRev := put(relation, secondary, "transfer", day(10), day(40), child)
	other := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "报表对照周川", "primaryDocument": M{"kind": "passport", "number": "TEST-REPORT-CONTROL"}}, "", 200)["id"].(string)
	otherHire := b.call("POST", "/api/v1/hires", M{"person": other, "employer": x.entity, "bu": x.bu, "department": x.dep, "job": x.job, "arrival": day(-5), "notice": "任职采用甲"}, f.NewID(), 200)
	put(otherHire["employment"].(string), "", "assign", day(-5), "", hq)
	bu2 := b.call("POST", "/api/v1/business-units", createBody("BU43", "2026-01-01"), f.NewID(), 201)["buId"].(string)
	var head, anchor string
	must(t, db.admin.QueryRow(db.ctx, "SELECT head_source_id,first_record_id FROM organization.department WHERE instance_id=$1 AND department_id=$2", db.instance, x.dep).Scan(&head, &anchor))
	depChange := b.call("POST", "/api/v1/departments/"+x.dep+"/records", M{"expectedSourceVersion": head, "anchorRecordId": anchor, "effectiveDate": day(5), "operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT", "changes": M{"managementBuId": bu2}}, f.NewID(), 201)
	var adopted string
	must(t, db.admin.QueryRow(db.ctx, "SELECT bu_id FROM staffing.assignment WHERE instance_id=$1 AND id=$2", db.instance, otherHire["assignment"]).Scan(&adopted))
	if adopted != x.bu {
		t.Fatal("对照任职未保存甲的原采用")
	}
	t.Logf("对照人员 %s 任期 %s 部门 %s 转乙 %s 于 %s 的来源 %s，任职原采用甲 %s", other, otherHire["assignment"], x.dep, bu2, day(5), depChange["sourceVersion"], x.bu)
	sumRole := role("按日报告汇总", a.HRServiceScopeKind, db.instance, "serviceCount", false, "hrservice.report.summary", "hrservice.report.bydate")
	detailRole := role("报告名单", a.HRServiceScopeKind, db.instance, "serviceDetail", false, "hrservice.report.detail")
	pubRole := role("报告发布", a.HRServiceScopeKind, db.instance, "servicePublication", true, a.HRServiceReportPublish)
	origRole := role("报告原件", a.HRServiceScopeKind, db.instance, "serviceOriginal", false, "hrservice.report.original")
	expRole := role("报告导出", a.HRServiceScopeKind, db.instance, "serviceExport", false, "hrservice.report.export")
	dlRole := role("报告下载", a.HRServiceScopeKind, db.instance, "serviceDownload", false, "hrservice.report.download")
	directID := m.create("report-direct", db.instance, pass)
	wideID := m.create("report-tree", db.instance, pass)
	grant(directID, sumRole, &east)
	treeGrant := grant(wideID, sumRole, &tree)
	grant(wideID, sumRole, &hq)
	for _, r := range []string{detailRole, pubRole, origRole, expRole, dlRole} {
		grant(wideID, r, &tree)
	}
	direct, wide := m.login("report-direct", pass), m.login("report-tree", pass)
	const base = "/api/v1/reports/hr-service"
	q := M{"reportDay": day(10), "mode": "bydate", "scope": "all", "person": "报表合成林禾"}
	check := func(user *browser, n, people int) {
		t.Helper()
		v := user.call("POST", base+"/query", q, "", 200)
		if v["assignments"] != float64(n) || v["people"] != float64(people) || v["rows"] != nil {
			t.Fatalf("汇总 %v want %d/%d", v, n, people)
		}
	}
	for _, d := range []int{10, 40} {
		q["reportDay"] = day(d)
		check(direct, 1, 1)
		check(wide, 2, 1)
	}
	q["reportDay"] = day(41)
	check(direct, 2, 1)
	q["reportDay"], q["scope"], q["area"], q["person"], q["bu"] = day(10), "direct", "总部", other, "BU42"
	check(wide, 1, 1)
	q["bu"] = "BU43"
	check(wide, 0, 0)
	q = M{"reportDay": day(-4), "mode": "bydate", "scope": "direct", "area": "总部", "person": x.person}
	check(wide, 2, 1)
	hqOnlyID := m.create("report-hq", db.instance, pass)
	grant(hqOnlyID, sumRole, &hq)
	hqOnly := m.login("report-hq", pass)
	check(hqOnly, 2, 1)
	q["mode"] = "daily"
	check(hqOnly, 0, 0)
	q = M{"reportDay": day(10), "mode": "bydate", "scope": "subtree", "area": "华东", "person": x.person}
	direct.call("POST", base+"/members", q, "", 403)
	key := f.NewID()
	s := wide.call("POST", base+"/snapshots", q, key, 200)
	rid := s["snapshotId"].(string)
	if wide.call("POST", base+"/snapshots", q, key, 200)["snapshotId"] != rid || wide.call("GET", base+"/requests/"+key, nil, "", 200)["snapshotId"] != rid {
		t.Fatal("同一请求改变快照")
	}
	if got := wide.call("GET", base+"/snapshots/"+rid, nil, "", 200); got["assignments"] != float64(2) || got["people"] != float64(1) || got["rows"] != nil {
		t.Fatal(got)
	}
	for _, item := range []struct{ term, rev, cat string }{{primary, eastRev, east.Area.Revision}, {secondary, childRev, sh.Revision}} {
		v := wide.call("GET", base+"/snapshots/"+rid+"/members/"+item.term, nil, "", 200)
		if v["revision"] != item.rev || v["areaRevision"] != east.Area.Revision || item.term == secondary && v["subareaRevision"] != item.cat {
			t.Fatal("任职来源与实际原件不一致", v)
		}
	}
	expKey := f.NewID()
	exp := wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "核对服务归属"}, expKey, 200)["exportId"].(string)
	if wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "核对服务归属"}, expKey, 200)["exportId"] != exp {
		t.Fatal("导出同号重复写入")
	}
	file := func(user *browser, want int) {
		t.Helper()
		res, e := user.client.Get(db.server.URL + base + "/exports/" + exp + "/file")
		must(t, e)
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		must(t, e)
		if res.StatusCode != want || (want == http.StatusOK) != strings.Contains(string(data), childRev) {
			t.Fatalf("文件状态 %d 期望 %d", res.StatusCode, want)
		}
	}
	file(wide, 200)
	file(direct, 403)
	direct.call("GET", base+"/snapshots/"+rid+"/members/"+primary, nil, "", 403)
	q["person"] = "无匹配合成人员"
	empty := f.NewID()
	zero := wide.call("POST", base+"/snapshots", q, empty, 200)["snapshotId"].(string)
	if wide.call("GET", base+"/requests/"+empty, nil, "", 200)["snapshotId"] != zero || wide.call("GET", base+"/snapshots/"+zero, nil, "", 200)["assignments"] != float64(0) {
		t.Fatal("空发布原件未保存")
	}
	revoke(wideID, treeGrant)
	grant(wideID, sumRole, &east)
	wide.call("GET", base+"/snapshots/"+rid, nil, "", 403)
	wide.call("GET", base+"/snapshots/"+rid+"/members/"+secondary, nil, "", 403)
	file(wide, 403)
	t.Logf("快照 %s 请求 %s；主岗 %s 原归属 %s，兼岗 %s 例外 %s；零快照 %s；旧导出 %s 撤权后403", rid, key, primary, eastRev, secondary, childRev, zero, exp)
}
