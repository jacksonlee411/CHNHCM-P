//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/db/migrations"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"slices"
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
	multiID := m.create("report-tree-combined", db.instance, pass)
	multiRole := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "整棵汇总和名单", EffectiveOn: "1900-01-01", Actions: []string{"hrservice.report.summary", "hrservice.report.bydate", "hrservice.report.detail"}},
		NewScope:  &a.Definition{Kind: "scope", Name: "整棵汇总名单范围", TargetKind: a.HRServiceScopeKind, TargetID: db.instance},
		NewFields: &a.Definition{Kind: "fields", Name: "汇总与名单字段", Read: []string{"serviceCount", "serviceDetail"}}}, 200)["target"].(string)
	grant(multiID, multiRole, &tree)
	multi := m.login("report-tree-combined", pass)

	grant(directID, sumRole, &east)
	treeGrant := grant(wideID, sumRole, &tree)
	grant(wideID, sumRole, &hq)
	granted := make(map[string]string)
	for _, r := range []string{detailRole, pubRole, origRole, expRole, dlRole} {
		granted[r] = grant(wideID, r, &tree)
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
	t.Run("complete scope for duplicate names", func(t *testing.T) {
		const areaName, childName = "同名报告范围", "同名报告小组"
		left, right := create("R5L", areaName, ""), create("R5R", areaName, "")
		leftChild, rightChild := create("R5LC", childName, left.ID), create("R5RC", childName, right.ID)
		grant(multiID, multiRole, &a.HRServiceSelection{Area: left, IncludeSubareas: true})
		second := grant(multiID, multiRole, &a.HRServiceSelection{Area: right, IncludeSubareas: true})
		covered := func(scope, area, child string, want bool) {
			t.Helper()
			filter := M{"reportDay": day(10), "mode": "bydate", "scope": scope, "area": area, "subarea": child, "person": "零任期对照人员"}
			for _, action := range []string{"query", "members"} {
				result := multi.call("POST", base+"/"+action, filter, "", 200)
				if (result["filterCovered"] == true) != want {
					t.Errorf("%s %s/%s %s 期望完整覆盖 %v，实得 %v", action, area, child, scope, want, result["filterCovered"])
				}
			}
		}
		covered("direct", areaName, "", true)
		covered("subtree", areaName, "", true)
		covered("child", areaName, childName, true)
		revoke(multiID, second)
		covered("direct", areaName, "", false)
		covered("subtree", areaName, "", false)
		covered("child", areaName, childName, false)
		covered("direct", left.ID, "", true)
		covered("direct", right.ID, "", false)
		covered("child", areaName, leftChild.ID, true)
		covered("child", areaName, rightChild.ID, false)
	})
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
	// The effective East tree still covers a direct zero-row query after a duplicate
	// direct duty is removed. It never covers a different area for a direct-only actor.
	emptyEast := M{"reportDay": day(10), "scope": "direct", "area": "华东", "mode": "bydate", "person": "未匹配的合成人员"}
	filterProofs := func(user *browser) []any {
		t.Helper()
		entry := user.call("GET", base+"/context?reportDay="+day(10), nil, "", 200)
		return entry["filterAccess"].(M)["bydate"].(M)["summary"].([]any)
	}
	for _, clerk := range []struct {
		id   string
		user *browser
	}{{wideID, wide}, {multiID, multi}} {
		extra := grant(clerk.id, sumRole, &east)
		originalProofs := filterProofs(clerk.user)
		revoke(clerk.id, extra)
		currentProofs := filterProofs(clerk.user)
		held := map[string]bool{}
		for _, value := range currentProofs {
			exact, _, _ := strings.Cut(value.(string), ".")
			held[exact] = true
		}
		usedBroaderProof := false
		for _, value := range originalProofs {
			exact, broader, _ := strings.Cut(value.(string), ".")
			if held[exact] {
				continue
			}
			if !held[broader] {
				t.Fatal("本级重复职责撤销后，同用途的整棵范围没有覆盖原筛选")
			}
			usedBroaderProof = true
		}
		if !usedBroaderProof {
			t.Fatal("用例没有经过撤去本级、保留整棵的判定")
		}
	}
	for _, route := range []string{"/query", "/members"} {
		if got := wide.call("POST", base+route, emptyEast, "", 200); got["filterCovered"] != true {
			t.Fatalf("零行华东原范围 %s 未被保留: %v", route, got)
		}
	}
	// Direct access can return the main job but cannot restore a former full-tree filter.
	for _, person := range []string{x.person, "未匹配的合成人员"} {
		filter := M{"reportDay": day(10), "scope": "subtree", "area": "华东", "mode": "bydate", "person": person}
		result := direct.call("POST", base+"/query", filter, "", 200)
		want := float64(0)
		if person == x.person {
			want = 1
		}
		if result["assignments"] != want || result["filterCovered"] == true {
			t.Fatalf("本级可见任职或整棵范围判定不符: %v", result)
		}
	}
	emptyEast["scope"], emptyEast["subarea"] = "child", child.Subarea.Name
	if got := wide.call("POST", base+"/query", emptyEast, "", 200); got["filterCovered"] != true {
		t.Fatalf("含子范围授权未覆盖原子范围: %v", got)
	}
	if got := direct.call("POST", base+"/query", emptyEast, "", 200); got["filterCovered"] == true {
		t.Fatal("本级授权覆盖了子范围")
	}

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
	// Independent HTTP callers race the same actor, parameters and request ID.
	type response struct {
		status int
		body   M
		err    error
	}
	replies := make(chan response, 2)
	for _, client := range []*browser{wide, m.login("report-tree", pass)} {
		go func(c *browser) {
			status, body, err := c.response("POST", base+"/snapshots", q, key)
			replies <- response{status, body, err}
		}(client)
	}
	var rid string
	for range 2 {
		item := <-replies
		must(t, item.err)
		if item.status != 200 || item.body["snapshotId"] == nil {
			t.Fatalf("并发发布 %d %v", item.status, item.body)
		}
		actual := item.body["snapshotId"].(string)
		if rid != "" && rid != actual {
			t.Fatal("同号并发发布了两份报告")
		}
		rid = actual
	}
	if db.scalar("SELECT count(*) FROM analytics.hr_report_receipt") != 1 || db.scalar("SELECT count(*) FROM analytics.hr_report") != 1 {
		t.Fatal("并发发布后原件或回执数量不符")
	}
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
	rosterID := m.create("report-roster", db.instance, pass)
	grant(rosterID, role("仅按日起算", a.HRServiceScopeKind, db.instance, "serviceCount", false, "hrservice.report.bydate"), &tree)
	grant(rosterID, origRole, &tree)
	grant(rosterID, detailRole, &tree)
	roster := m.login("report-roster", pass)
	roster.call("GET", base+"/snapshots/"+rid, nil, "", 403)
	laterDay := day(41)
	laterFilter := M{"reportDay": laterDay, "mode": "bydate", "scope": "subtree", "area": "华东", "person": x.person}
	later := wide.call("POST", base+"/snapshots", laterFilter, f.NewID(), 200)["snapshotId"].(string)
	for _, sample := range []struct{ id, date string }{{rid, day(10)}, {later, laterDay}} {
		roster.call("GET", base+"/snapshots/"+sample.id, nil, "", 403)
		for _, route := range []string{"/members", "/members/" + primary} {
			got := roster.call("GET", base+"/snapshots/"+sample.id+route, nil, "", 200)
			if got["reportDay"] != sample.date || got["groups"] != nil || got["filter"] != nil {
				t.Fatalf("仅名单原件的报告日或可读内容不符: %v", got)
			}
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
	// A summary-only clerk sees the same denial for both original identifiers.
	for _, object := range []string{rid, f.NewID()} {
		direct.call("GET", base+"/snapshots/"+object, nil, "", 403)
		direct.call("GET", base+"/snapshots/"+object+"/members", nil, "", 403)
	}
	for _, object := range []string{exp, f.NewID()} {
		direct.call("GET", base+"/exports/"+object+"/file", nil, "", 403)
	}
	wide.call("GET", base+"/export-requests/"+expKey, nil, "", 200)
	direct.call("GET", base+"/export-requests/"+expKey, nil, "", 404)
	confirm := func(user *browser, kind, key string, want bool) {
		t.Helper()
		got := user.call("POST", base+"/requests/"+key+"/confirm", M{"kind": kind}, "", 200)
		if got["requestId"] != key || got["applied"] != want {
			t.Fatalf("确认%v，预期应用 %v", got, want)
		}
	}
	confirm(wide, "export", expKey, true)
	confirm(wide, "publish", key, true)
	never := f.NewID()
	confirm(wide, "export", never, false)
	wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "未送达后迟到的导出"}, never, 409)
	confirm(wide, "export", never, false)
	for _, kind := range []string{"publish", "export"} {
		prior := db.scalar("SELECT count(*) FROM analytics.hr_report_request_outcome")
		direct.call("POST", base+"/requests/"+key+"/confirm", M{"kind": kind}, "", 403)
		if db.scalar("SELECT count(*) FROM analytics.hr_report_request_outcome") != prior {
			t.Fatal("仅汇总账号封存了新号")
		}
	}
	confirm(wide, "publish", key, true)
	raced := f.NewID()
	type raceReply struct {
		op     string
		status int
		body   M
		err    error
	}
	race := make(chan raceReply, 2)
	go func() {
		status, body, err := wide.response("POST", base+"/snapshots", q, raced)
		race <- raceReply{"post", status, body, err}
	}()
	second := m.login("report-tree", pass)
	go func() {
		status, body, err := second.response("POST", base+"/requests/"+raced+"/confirm", M{"kind": "publish"}, "")
		race <- raceReply{"confirm", status, body, err}
	}()
	seen := map[string]raceReply{}
	for range 2 {
		v := <-race
		must(t, v.err)
		seen[v.op] = v
	}
	if seen["confirm"].status != 200 || (seen["confirm"].body["applied"] == true && seen["post"].status != 200) || (seen["confirm"].body["applied"] == false && seen["post"].status != 409) {
		t.Fatalf("确认和提交的终态不一致：%v", seen)
	}
	revoke(wideID, granted[expRole])
	confirm(wide, "export", expKey, true)
	confirm(wide, "export", never, false)
	newWithoutDuty := f.NewID()
	wide.call("POST", base+"/requests/"+newWithoutDuty+"/confirm", M{"kind": "export"}, "", 403)
	recovered := wide.call("GET", base+"/export-requests/"+expKey, nil, "", 200)
	replayed := wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "核对服务归属"}, expKey, 200)
	if recovered["exportId"] != exp || replayed["exportId"] != exp || db.scalar("SELECT count(*) FROM analytics.hr_report_export") != 1 {
		t.Fatal("撤生成权后未按本人的原请求查回同一获准文件")
	}
	wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "另办导出"}, f.NewID(), 403)
	wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "其他用途"}, expKey, 409)
	file(wide, 200)
	direct.call("GET", base+"/snapshots/"+rid+"/members/"+primary, nil, "", 403)
	originalService := db.runtime.HRReports.(*rdb.Store)
	source := originalService.Staffing
	broken := &interruptedReportPopulation{reportSources: source}
	originalService.Staffing = broken
	beforeReports := db.scalar("SELECT count(*) FROM analytics.hr_report")
	failedKey := f.NewID()
	status, _, queryErr := wide.response("POST", base+"/snapshots", q, failedKey)
	originalService.Staffing = source
	must(t, queryErr)
	if status != 503 || !broken.failed {
		t.Fatalf("后续源页失败应终止发布，实得 %d", status)
	}
	if db.scalar("SELECT count(*) FROM analytics.hr_report") != beforeReports || db.scalar("SELECT count(*) FROM analytics.hr_report_receipt") != beforeReports {
		t.Fatal("中断读取产生了部分快照或成功回执")
	}
	wide.call("GET", base+"/requests/"+failedKey, nil, "", 404)
	confirm(wide, "publish", failedKey, false)
	wide.call("POST", base+"/snapshots", q, failedKey, 409)
	confirm(wide, "publish", failedKey, false)

	q["person"] = "无匹配合成人员"
	empty := f.NewID()
	zero := wide.call("POST", base+"/snapshots", q, empty, 200)["snapshotId"].(string)
	if wide.call("GET", base+"/requests/"+empty, nil, "", 200)["snapshotId"] != zero || wide.call("GET", base+"/snapshots/"+zero, nil, "", 200)["assignments"] != float64(0) {
		t.Fatal("空发布原件未保存")
	}
	// A different reader must cover every original extent. The filter text and
	// the empty member set grant no authorization of their own.
	peerID := m.create("report-saved-reader", db.instance, pass)
	grant(peerID, sumRole, &tree)
	grant(peerID, origRole, &hq)
	peer := m.login("report-saved-reader", pass)
	readZero := func(user *browser, id string, status int) {
		t.Helper()
		v := user.call("GET", base+"/snapshots/"+id, nil, "", status)
		if status == 200 && (v["assignments"] != float64(0) || v["people"] != float64(0) || v["filter"].(M)["person"] != "无匹配合成人员") {
			t.Fatalf("零行原件或原筛选未恢复 %v", v)
		}
	}
	readZero(peer, zero, 403)
	grant(peerID, origRole, &east)
	readZero(peer, zero, 403)
	grant(directID, pubRole, &east)
	directZero := direct.call("POST", base+"/snapshots", q, f.NewID(), 200)["snapshotId"].(string)
	readZero(peer, directZero, 200)
	childPublisher := m.create("report-child-publisher", db.instance, pass)
	grant(childPublisher, sumRole, &child)
	grant(childPublisher, pubRole, &child)
	childZero := m.login("report-child-publisher", pass).call("POST", base+"/snapshots", q, f.NewID(), 200)["snapshotId"].(string)
	readZero(peer, childZero, 403)
	grant(peerID, origRole, &child)
	readZero(peer, childZero, 200)
	readZero(peer, zero, 403)
	grant(peerID, origRole, &tree)
	readZero(peer, zero, 200)
	genGrant := grant(peerID, expRole, &tree)
	emptyExportKey := f.NewID()
	emptyExport := peer.call("POST", base+"/snapshots/"+zero+"/exports", M{"purpose": "核对零任职报告"}, emptyExportKey, 200)["exportId"].(string)
	readEmptyFile := func(want int) {
		t.Helper()
		res, err := peer.client.Get(db.server.URL + base + "/exports/" + emptyExport + "/file")
		must(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		must(t, err)
		if res.StatusCode != want || want == 200 && (strings.Count(string(data), "\r\n") != 1 || !strings.HasPrefix(string(data), "人员编号,")) {
			t.Fatalf("空快照原文件 HTTP %d，期望 %d", res.StatusCode, want)
		}
	}
	readEmptyFile(403)
	dlGrant := grant(peerID, dlRole, &tree)
	revoke(peerID, genGrant)
	peer.call("POST", base+"/snapshots/"+zero+"/exports", M{"purpose": "再次导出"}, f.NewID(), 403)
	if peer.call("GET", base+"/export-requests/"+emptyExportKey, nil, "", 200)["exportId"] != emptyExport {
		t.Fatal("零行导出在撤生成权后无法按原请求找回")
	}
	readEmptyFile(200)
	revoke(peerID, dlGrant)
	readEmptyFile(403)
	t.Logf("具名零快照：整棵 %s、本级 %s、上海 %s；他人按各自现权重开，导出 %s 请求 %s 按独立下载权复验", zero, directZero, childZero, emptyExport, emptyExportKey)
	// A genuine unregistered term must simultaneously meet the original read and the
	// object-scoped duties. A named service grant by itself must never count it.
	unreg := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "报表未登记合成人", "primaryDocument": M{"kind": "passport", "number": "TEST-REPORT-UNREGISTERED"}}, "", 200)["id"].(string)
	newHire := b.call("POST", "/api/v1/hires", M{"person": unreg, "employer": x.entity, "bu": x.bu, "department": x.dep, "job": x.job, "arrival": day(-4), "notice": "同任期交叉职责样本"}, f.NewID(), 200)
	unregTerm := newHire["assignment"].(string)
	crossID := m.create("report-common-term", db.instance, pass)
	// Job-specific imported rights are the preserved employment-read contract.
	readTerm := func(term string) string {
		id := f.NewID()
		db.exec("SELECT access.import_query_grant($1,$2,$3,'migration','employment.read',ARRAY['arrangement','basis'],NULL,NULL,NULL,$4,NULL,false,NULL,NULL,NULL)", db.instance, crossID, id, term)
		return id
	}
	dailySum := role("用人单位日常汇总", "employer", x.entity, "serviceCount", false, "hrservice.report.summary")
	grant(crossID, dailySum, nil)
	samePersonPublish := role("本人报告发布", "person", unreg, "servicePublication", true, a.HRServiceReportPublish)
	grant(crossID, samePersonPublish, nil)
	cross := m.login("report-common-term", pass)
	q = M{"mode": "daily", "reportDay": day(0), "scope": "unregistered", "person": unreg}
	check(cross, 0, 0)
	check(wide, 0, 0)
	beforeReports = db.scalar("SELECT count(*) FROM analytics.hr_report")
	deniedKey := f.NewID()
	cross.call("POST", base+"/snapshots", q, deniedKey, 403)
	readTerm(primary)
	cross.call("POST", base+"/snapshots", q, deniedKey, 403)
	cross.call("GET", base+"/requests/"+deniedKey, nil, "", 404)
	if db.scalar("SELECT count(*) FROM analytics.hr_report") != beforeReports {
		t.Fatal("没有同份未登记任期却写入快照")
	}
	unregisteredRead := readTerm(unregTerm)
	check(cross, 1, 1)
	counted := cross.call("POST", base+"/snapshots", q, f.NewID(), 200)["snapshotId"]
	if counted == nil {
		t.Fatal("真实同份任期未发布")
	}
	dailyProofs := func() []any {
		result := cross.call("GET", base+"/context?reportDay="+day(0), nil, "", 200)
		return result["filterAccess"].(M)["daily"].(M)["summary"].([]any)
	}
	originalProofs := dailyProofs()
	combinedRole := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "同一用人单位汇总和名单", EffectiveOn: "1900-01-01", Actions: []string{"hrservice.report.summary", "hrservice.report.detail"}},
		NewScope:  &a.Definition{Kind: "scope", Name: "汇总名单用人单位", TargetKind: "employer", TargetID: x.entity},
		NewFields: &a.Definition{Kind: "fields", Name: "用人单位汇总和名单字段", Read: []string{"serviceCount", "serviceDetail"}}}, 200)["target"].(string)
	extra := grant(crossID, combinedRole, nil)
	if !slices.Equal(dailyProofs(), originalProofs) {
		t.Fatal("增授同一用人单位的重复汇总和附加名单改变了原汇总范围")
	}
	revoke(crossID, extra)
	if !slices.Equal(dailyProofs(), originalProofs) {
		t.Fatal("撤销重复角色失去原用人单位汇总范围")
	}
	revoke(crossID, unregisteredRead)
	check(cross, 0, 0)
	if reduced := dailyProofs(); len(reduced) >= len(originalProofs) {
		t.Fatal("撤去唯一可读任期后仍保留原汇总范围凭据")
	}
	readTerm(unregTerm)
	check(cross, 1, 1)
	if !slices.Equal(dailyProofs(), originalProofs) {
		t.Fatal("重新授予同一任期未恢复原用人单位汇总范围")
	}
	q["person"] = "无匹配合成人员"
	emptyKey := f.NewID()
	crossed := cross.call("POST", base+"/snapshots", q, emptyKey, 200)["snapshotId"]
	if crossed == nil || cross.call("GET", base+"/requests/"+emptyKey, nil, "", 200)["snapshotId"] != crossed {
		t.Fatal("同份未登记任期交集未支持空发布")
	}
	put(newHire["employment"].(string), "", "assign", day(0), "", east)
	cross.call("GET", base+"/requests/"+emptyKey, nil, "", 403)
	t.Logf("日常原范围的同份未登记任期 %s，零行原件 %s，实际指派后原请求 %s 复核为 403", unregTerm, crossed, emptyKey)
	revoke(wideID, granted[pubRole])
	originalFilter := M{"reportDay": day(10), "mode": "bydate", "scope": "subtree", "area": "华东", "person": x.person}
	if wide.call("GET", base+"/requests/"+key, nil, "", 200)["snapshotId"] != rid ||
		wide.call("POST", base+"/snapshots", originalFilter, key, 200)["snapshotId"] != rid {
		t.Fatal("仅撤发布权后按原请求查回或重送未返回同一快照")
	}
	wide.call("POST", base+"/snapshots", originalFilter, f.NewID(), 403)
	revoke(wideID, granted[dlRole])
	wide.call("POST", base+"/snapshots/"+rid+"/exports", M{"purpose": "撤权后重送封存原号"}, never, 403)
	wide.call("POST", base+"/requests/"+never+"/confirm", M{"kind": "export"}, "", 403)
	wide.call("POST", base+"/requests/"+expKey+"/confirm", M{"kind": "export"}, "", 403)
	revoke(wideID, treeGrant)
	grant(wideID, sumRole, &east)
	wide.call("GET", base+"/snapshots/"+rid, nil, "", 403)
	wide.call("GET", base+"/snapshots/"+rid+"/members/"+secondary, nil, "", 403)
	file(wide, 403)
	wide.call("GET", base+"/export-requests/"+expKey, nil, "", 403)
	t.Logf("快照 %s 请求 %s；主岗 %s 原归属 %s，兼岗 %s 例外 %s；零快照 %s；旧导出 %s 撤权后403", rid, key, primary, eastRev, secondary, childRev, zero, exp)
}

// Use the real M04 source for all reads up to the next page, then return a storage error.
type reportSources interface {
	st.HRServiceSources
	st.HRServiceReportLookup
	st.HRServiceReportPopulation
}
type interruptedReportPopulation struct {
	reportSources
	failed bool
}

func (p *interruptedReportPopulation) HRServiceReportTerms(ctx context.Context, day, after string, limit int) ([]st.HRServiceReportTerm, error) {
	if after != "" {
		p.failed = true
		return nil, errors.New("report source interrupted after a real page")
	}
	return p.reportSources.HRServiceReportTerms(ctx, day, after, limit)
}

func TestHRServiceReportUpgradeKeepsPriorDirectory(t *testing.T) {
	t.Run("report request outcomes", func(t *testing.T) {
		testHRServiceReportUpgradeKeepsPriorDirectory(t, false)
	})
	t.Run("department conversion after report outcomes", func(t *testing.T) {
		if _, err := fs.Stat(migrations.Files, "00115_department_management_unit_inheritance.sql"); errors.Is(err, fs.ErrNotExist) {
			t.Skip("department conversion is not in this candidate")
		} else {
			must(t, err)
		}
		testHRServiceReportUpgradeKeepsPriorDirectory(t, true)
	})
}

func testHRServiceReportUpgradeKeepsPriorDirectory(t *testing.T, lateDepartment bool) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	// Build the original report ledger independently of the service pay release.
	prior := func(v string) bool {
		// 00133 requires the complete 00132 ledger, including department and pay.
		return v <= "00132" && v != "00121" && v != "00123" && v != "00124" && (!lateDepartment || v != "00115")
	}
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return prior(v) && v < "00122" })))
	instance, item, record, revision := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	_, err := pool.Exec(ctx, "INSERT INTO organization.hr_management_item(instance_id,id,code) VALUES ($1,$2,'REPORT-UPGRADE')", instance, item)
	must(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO organization.hr_management_revision(instance_id,item_id,record_id,revision,effective_on,name,active) VALUES($1,$2,$3,$4,'1900-01-01','报告升级华东',true)", instance, item, record, revision)
	must(t, err)
	// Exercise the immutable originals already present on a database running 00122.
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return prior(v) && v < "00125" })))
	actor, report, pubRequest, file, fileRequest, enterprise := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	_, err = pool.Exec(ctx, `INSERT INTO analytics.hr_report(instance_id,report_id,publisher,reported_on,use_mode,person_filter,bu_filter,area_filter,subarea_filter,scope_filter,metric_version,member_count,scope_count) VALUES ($1,$2,$3,'2028-05-31','bydate','','','','','all','hr-service-terms-and-people-v1',0,1)`, instance, report, actor)
	must(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO analytics.hr_report_scope(instance_id,report_id,scope_count,ordinal,enterprise_id,scope_kind,scope_id,include_subareas) VALUES ($1,$2,1,1,$3,'enterprise',$3,false)`, instance, report, enterprise)
	must(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO analytics.hr_report_receipt(instance_id,actor,request_id,report_id) VALUES ($1,$2,$3,$4)`, instance, actor, pubRequest, report)
	must(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO analytics.hr_report_export(instance_id,export_id,actor,request_id,report_id,purpose,format_version,content_digest) VALUES($1,$2,$3,$4,$5,'原号复核','hr-service-csv-v1',decode(repeat('01',32),'hex'))`, instance, file, actor, fileRequest, report)
	must(t, err)
	if lateDepartment {
		// The old report build had already adopted both report migrations,
		// but the department conversion had not landed in that build.
		must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, prior)))
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("runtime admitted a report database with the department migration missing")
		}
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	}
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	var recorded int
	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM analytics.hr_report_request_outcome WHERE instance_id=$1 AND actor=$2 AND applied AND ((request_kind='publish' AND request_id=$3) OR (request_kind='export' AND request_id=$4))`, instance, actor, pubRequest, fileRequest).Scan(&recorded))
	if recorded != 2 {
		t.Fatal("原发布与导出请求未逐笔接续")
	}
	var rows, receipts int
	var name, day string
	var active bool
	must(t, pool.QueryRow(ctx, "SELECT name,effective_on::text,active FROM organization.hr_management_revision WHERE instance_id=$1 AND item_id=$2 AND record_id=$3 AND revision=$4", instance, item, record, revision).Scan(&name, &day, &active))
	must(t, pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM analytics.hr_report),(SELECT count(*) FROM analytics.hr_report_receipt)").Scan(&rows, &receipts))
	if name != "报告升级华东" || day != "1900-01-01" || !active || rows != 1 || receipts != 1 {
		t.Fatal("升级未保留旧范围原件或误发报告")
	}
	t.Logf("00125 及重跑后旧目录 %s 修订 %s 仍为 %s，报告与回执 %d/%d", item, revision, name, rows, receipts)
}
