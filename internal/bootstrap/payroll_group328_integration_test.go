//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"maps"
	"reflect"
	"strconv"
	"testing"
	"time"
)

const roster328 = payrollAPI + "/group-runs"

func TestPayrollGroupRoster328(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员0001")
	g := x.group326("G1")
	x.membership(g, "2025-01-01", "一月归组", "")
	c := x.memberCalendar(g, "2025-07", "2025-07-25", "当月发薪", "")
	period := c["periodId"].(string)
	payer := x.sample.entity
	group := g["id"].(string)
	path := roster328 + "?periodId=" + period + "&groupId=" + group + "&payerId=" + payer
	x.b.call("GET", roster328+"?periodId="+period, nil, "", 200)
	preview := x.b.call("GET", path, nil, "", 200)
	if preview["visible"] != float64(1) || preview["canFreeze"] != true {
		t.Fatal(preview)
	}
	body := planBody{"periodId": period, "groupId": group, "payerId": payer, "action": "freeze", "preview": preview["preview"]}
	key := f.NewID()
	v := x.b.call("POST", roster328, body, key, 200)
	x.b.call("POST", roster328, body, key, 200)
	body["periodId"] = f.NewID()
	x.b.call("POST", roster328, body, key, 409)
	x.b.call("POST", roster328, body, f.NewID(), 404)
	body["periodId"] = period
	if x.b.call("POST", roster328, body, key, 200)["revision"] != v["revision"] {
		t.Fatal("换期异载影响原号查回")
	}
	original := path + "&revision=" + v["revision"].(string)
	x.plan328(original, 1, 1, 1, true)
	// Corrupt only this single-use fixture after proving the good history.
	// The revision and its required original have reciprocal foreign keys.
	x.f.exec(`ALTER TABLE payroll.membership_original DISABLE TRIGGER immutable_fact;
 UPDATE payroll.membership_original SET assignment_source=NULL;
 ALTER TABLE payroll.membership_original ENABLE TRIGGER immutable_fact`)
	x.b.call("GET", path, nil, "", 404)
	body["expectedVersion"] = v["revision"]
	x.b.call("POST", roster328, body, f.NewID(), 404)
	if x.f.scalar("SELECT count(*) FROM payroll.group_roster_receipt") != 1 || x.b.call("GET", original, nil, "", 200)["visible"] != float64(1) {
		t.Fatal("损坏当前归属原件却允许新办理或损害旧版")
	}
}

// Only for disposable fresh integration fixtures with no group history.
var beforeSeal328 = beforeLookup328 + `DROP TABLE payroll.group_seal_member,payroll.group_seal;
DELETE FROM public.goose_db_version WHERE version_id=168; `
var beforeChange328 = beforeSeal328 + `DROP INDEX tax.tax_source_by_person; DROP INDEX contribution.proof_by_enrollment; DROP INDEX tax.regular_assessment_by_ledger; DROP TABLE payroll.group_archive,payroll.group_comparison,payroll.group_change_cause,payroll.group_change,payroll.group_input_check;
DELETE FROM public.goose_db_version WHERE version_id=167; `
var beforeTask328 = beforeChange328 + `DROP TABLE payroll.group_task_receipt,payroll.group_adoption,payroll.group_attempt,payroll.group_task_item,payroll.group_task;
DELETE FROM public.goose_db_version WHERE version_id=166; `
var beforeGroup328 = beforeTask328 + `DROP TABLE payroll.group_roster_receipt,payroll.group_roster_segment,payroll.group_roster_member,payroll.group_roster,payroll.group_run;
DELETE FROM public.goose_db_version WHERE version_id=165; `

func TestPayrollGroupHundred328(t *testing.T) {
	first := jointPayrollNamed(t, "合成人员0001")
	g := first.group326("G1")
	other := first.group326("G2")
	start := "2025-01-01"
	side := first.additionalGradedPost(start, first.grade)
	side.membership(g, start, "兼岗归组", "")
	period := first.memberCalendar(g, "2025-07", "2025-07-25", "当月发薪", "")["periodId"].(string)
	first.memberCalendar(other, "2025-07", "2025-07-25", "当月发薪", "")
	path := roster328 + "?periodId=" + period + "&payerId=" + first.sample.entity + "&groupId=" + g["id"].(string)
	staff := []*payrollCase{first}
	first.membership(g, start, "本组主岗", "")
	first.plan328(path, 1, 2, 2, false)
	m := first.periodClerkFor("合成人员0001")
	m.issue326(m.payrollRole("组内查阅", "payroll.read"), g)
	m.issue326(m.payrollRole("组内核算", "payroll.run"), g)
	first.plan328(roster328+"?periodId="+period, 1, 2, 2, false, m.clerk)
	b := createBody("G1-B", "2024-01-01")
	b["name"] = "乙组织"
	bu := first.b.call("POST", "/api/v1/business-units", b, f.NewID(), 201)["buId"].(string)
	dep := departmentCreateBody("G1-B", bu)
	dep["effectiveDate"] = "2024-01-01"
	second := *first
	second.sample.bu = bu
	second.sample.dep = first.b.call("POST", "/api/v1/departments", dep, f.NewID(), 201)["departmentId"].(string)
	var lastRevision string
	for i := 2; i <= 100; i++ {
		office := first
		if i > 20 {
			office = &second
		}
		who := office.hire326(i)
		staff = append(staff, who)
		lastRevision = who.membership(g, start, "本组主岗", "")["revision"].(string)
	}
	late := first.hireAt326(101, "2025-08-01", "")
	late.membership(g, "2025-08-01", "下月入职", "")
	left := first.hireAt326(102, "2024-01-01", "2025-06-30")
	left.membership(g, start, "六月末离岗", "")
	outside := first.hire326(103)
	outsideRevision := outside.membership(other, start, "组外", "")["revision"].(string)
	first.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": "合成人员0105", "primaryDocument": planBody{"kind": "passport", "number": "NET32800105"}}, "", 200)
	t.Log("百人清点准备完成")
	get := func(who *browser, p string, count, jobs int) planBody {
		t.Helper()
		begin := time.Now()
		v := who.call("GET", p, nil, "", 200)
		t.Logf("获权人员 %v，任职 %v，查询 %s", v["visible"], v["assignments"], time.Since(begin))
		if v["visible"] != float64(count) || v["assignments"] != float64(jobs) {
			t.Fatal("可见人员或任职不符")
		}
		if count < 100 {
			for _, k := range []string{"versions", "current", "preview", "canFreeze", "changed", "changes", "canCancel"} {
				if _, exists := v[k]; exists {
					t.Fatal("部分获权返回了整组字段", k)
				}
			}
		}
		return v
	}
	list := get(first.b, path, 100, 101)
	if list["canFreeze"] != true || list["preview"] == nil {
		t.Fatal("冻结入口缺失")
	}
	found := map[string]int{}
	for i := 1; i <= 5; i++ {
		page := list
		if i > 1 {
			page = get(first.b, path+"&page="+strconv.Itoa(i), 100, 101)
		}
		if len(page["members"].([]any)) != 20 {
			t.Fatal("分页不符")
		}
		for _, raw := range page["members"].([]any) {
			m := raw.(planBody)
			if m["issue"] != nil {
				t.Fatal("缺个人核定不影响名单", m["issue"])
			}
			for _, r := range m["segments"].([]any) {
				part := r.(planBody)
				if part["from"] != "2025-07-01" || part["lastDay"] != "2025-07-31" || part["payDate"] != "2025-07-25" || part["days"] != float64(31) || part["calendarRevision"] == nil || part["groupId"] != g["id"] {
					t.Fatal("归属段不符", part)
				}
				found[part["assignmentId"].(string)]++
			}
		}
	}
	for _, y := range append(staff, side) {
		if found[y.id] != 1 {
			t.Fatal("应算任职重复或遗漏")
		}
	}
	first.plan328(roster328+"?periodId="+period, 100, 101, 104, false, m.clerk)
	for _, y := range staff[1:20] {
		m.employment326(y)
	}
	get(m.clerk, path, 19, 19)
	m.employment326(side)
	limited := get(m.clerk, path, 20, 21)
	if len(limited["members"].([]any)) != 20 {
		t.Fatal("主管人数错误")
	}
	key := f.NewID()
	body := planBody{"periodId": period, "payerId": first.sample.entity, "groupId": g["id"], "action": "freeze", "preview": list["preview"]}
	m.clerk.call("POST", roster328, body, key, 403)
	begin := time.Now()
	v := first.b.call("POST", roster328, body, key, 200)
	t.Log("百人冻结", time.Since(begin))
	old := path + "&revision=" + v["revision"].(string)
	get(first.b, old, 100, 101)
	first.plan328(path, 100, 101, 104, false)
	first.plan328(old, 100, 101, 101, true)
	get(m.clerk, old, 20, 21)
	// Same number of employees, one leaves G1, one enters it. Same key
	// with a different payload, another key with an obsolete preview.
	staff[99].membership(other, start, "更正原归组", lastRevision)
	outside.membership(g, start, "更正原归组", outsideRevision)
	changed := get(first.b, path, 100, 101)
	if changed["changed"] != true || len(changed["changes"].([]any)) != 2 {
		t.Fatal("同数换人未识别")
	}
	if !reflect.DeepEqual(limited, get(m.clerk, path, 20, 21)) {
		t.Fatal("组外变动泄露")
	}
	updated := maps.Clone(body)
	updated["expectedVersion"] = v["revision"]
	first.b.call("POST", roster328, updated, key, 409)
	first.b.call("POST", roster328, updated, f.NewID(), 409)
	updated["preview"] = changed["preview"]
	next := first.b.call("POST", roster328, updated, f.NewID(), 200)
	if next["revision"] == v["revision"] || next["runId"] != v["runId"] {
		t.Fatal("重冻版本错误")
	}
	first.b.call("POST", roster328, updated, f.NewID(), 409)
	if len(get(first.b, path, 100, 101)["versions"].([]any)) != 1 || len(get(first.b, path+"&history=true", 100, 101)["versions"].([]any)) != 2 {
		t.Fatal("按需展开冻结记录失败")
	}
	get(m.clerk, path+"&history=true", 20, 21)
	cancel := maps.Clone(updated)
	delete(cancel, "preview")
	cancel["expectedVersion"] = next["revision"]
	cancel["action"] = "cancel"
	cancelKey := f.NewID()
	receipt := first.b.call("POST", roster328, cancel, cancelKey, 200)
	if receipt["cancelled"] != true || !reflect.DeepEqual(receipt, first.b.call("POST", roster328, cancel, cancelKey, 200)) {
		t.Fatal("取消原答不一致")
	}
	if !reflect.DeepEqual(v, first.b.call("POST", roster328, body, key, 200)) {
		t.Fatal("取消改写原答")
	}
	get(first.b, old, 100, 101)
	delete(updated, "expectedVersion")
	first.b.call("POST", roster328, updated, f.NewID(), 409)
	updated["preview"] = get(first.b, path, 100, 101)["preview"]
	renewed := first.b.call("POST", roster328, updated, f.NewID(), 200)
	if renewed["runId"] == v["runId"] || first.f.scalar("SELECT count(*) FROM payroll.group_run WHERE NOT cancelled") != 1 || first.f.scalar("SELECT count(*) FROM payroll.group_roster_member") != 300 || first.f.scalar("SELECT count(*) FROM payroll.group_roster_receipt") != 4 {
		t.Fatal("原版保留或防重错误")
	}
}

func TestPayrollGroupDates328(t *testing.T) {
	x := jointPayrollNamed(t, "名单原件人员")
	const start = "2025-01-01"
	g := x.group326("G1")
	other := x.group326("G2")
	period := x.memberCalendar(g, "2025-07", "2025-07-25", "当月发薪", "")["periodId"].(string)
	x.memberCalendar(other, "2025-07", "2025-07-25", "当月发薪", "")
	path := roster328 + "?periodId=" + period + "&payerId=" + x.sample.entity + "&groupId=" + g["id"].(string)
	read := func(n int) planBody {
		t.Helper()
		r := x.b.call("GET", path, nil, "", 200)
		if r["visible"] != float64(n) || len(r["members"].([]any)) != n {
			t.Fatalf("期内清点应有%d人，实得%v", n, r["visible"])
		}
		return r
	}
	segments := func(v planBody, y *payrollCase) []planBody {
		t.Helper()
		for _, m := range v["members"].([]any) {
			if m.(planBody)["personId"] == y.sample.person {
				var parts []planBody
				for _, part := range m.(planBody)["segments"].([]any) {
					parts = append(parts, part.(planBody))
				}
				return parts
			}
		}
		t.Fatal("缺少应算人员")
		return nil
	}
	freeze := func(r planBody, status int) planBody {
		t.Helper()
		b := planBody{"periodId": period, "payerId": x.sample.entity, "groupId": g["id"], "action": "freeze", "preview": r["preview"]}
		if r["current"] != nil {
			b["expectedVersion"] = r["current"]
		}
		return x.b.call("POST", roster328, b, f.NewID(), status)
	}
	leave := func(y *payrollCase, day string) {
		t.Helper()
		root := "/api/v1/assignments/" + y.id
		v := y.b.call("GET", root+"?businessAt=2025-06-30", nil, "", 200)
		y.b.call("POST", root+"/leave", planBody{"date": day, "meaning": "first-inactive", "notice": "当期离任", "expectedSourceVersion": v["sourceVersion"]}, f.NewID(), 200)
	}
	// Same display name, different paying entity, same month.
	who := *x
	who.sample.entity = x.sample.h.create("P328B", "CN", "legal_person")["id"].(string)
	purposes := "/api/v1/legal-entities/" + who.sample.entity + "/purposes"
	for _, role := range []string{"employer", "payroll"} {
		v := x.b.call("GET", purposes, nil, "", 200)
		x.b.call("POST", purposes, planBody{"expectedVersion": v["version"], "row": planBody{"id": f.NewID(), "role": role, "kind": "declaration", "basis": "其他主体", "from": "2024-01-01"}}, f.NewID(), 200)
	}
	diff := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "G1B", "name": g["name"], "employerId": who.sample.entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
	who.hire326(104).membership(diff, start, "同名组", "")
	read(0)
	first := x.membership(g, start, "正常归属", "")
	v0 := read(1)
	v1 := freeze(v0, 200)
	old := path + "&revision=" + v1["revision"].(string)
	joined := x.hireAt326(101, "2025-07-16", "")
	joined.membership(g, "2025-07-16", "当月入职", "")
	now := read(2)
	if parts := segments(now, joined); len(parts) != 1 || parts[0]["from"] != "2025-07-16" || parts[0]["lastDay"] != "2025-07-31" || now["changed"] != true {
		t.Fatal("期中入职未准确纳入")
	}
	freeze(now, 200)
	after := read(2)
	exit := x.hire326(106)
	exit.membership(g, start, "归组", "")
	freeze(after, 409)
	baseline := read(3)
	ref := freeze(baseline, 200)
	leave(exit, "2025-07-16")
	during := read(3)
	if parts := segments(during, exit); len(parts) != 1 || parts[0]["lastDay"] != "2025-07-15" || during["changed"] != true {
		t.Fatal("期中离岗多算或漏算")
	}
	freeze(during, 200)
	exit2 := x.hire326(107)
	exit2.membership(g, start, "归组", "")
	freeze(read(4), 200)
	leave(exit2, "2025-07-01")
	removed := read(3)
	if removed["changed"] != true || len(removed["changes"].([]any)) != 1 {
		t.Fatal("全月离岗未移出")
	}
	freeze(removed, 200)
	unchanged := read(3)
	if unchanged["changed"] != nil {
		t.Fatal("无变化误判")
	}
	later := x.membership(other, "2025-08-01", "下月转组", first["revision"].(string))
	if v := read(3); v["changed"] != nil || !reflect.DeepEqual(segments(v, x), segments(unchanged, x)) {
		t.Fatal("后续转组污染上期")
	}
	x.b.call("POST", x.term+"/membership", planBody{"from": "2025-07-16", "correct": true, "basis": "调整本月分摊", "expectedVersion": later["revision"],
		"shares": []planBody{{"groupId": g["id"], "percent": "60"}, {"groupId": other["id"], "percent": "40"}}}, f.NewID(), 200)
	changed := read(3)
	pieces := segments(changed, x)
	split := map[string]any{}
	for _, b := range pieces {
		if b["from"] == "2025-07-16" {
			split[b["groupId"].(string)] = b["percent"]
		}
	}
	if len(pieces) != 3 || pieces[0]["lastDay"] != "2025-07-15" || split[g["id"].(string)] != "60" || split[other["id"].(string)] != "40" {
		t.Fatal("分摊段不完整", pieces)
	}
	freeze(changed, 200)
	before := x.b.call("GET", old, nil, "", 200)
	if !reflect.DeepEqual(segments(before, x), segments(v0, x)) {
		t.Fatal("原件被重算")
	}
	prior := x.b.call("GET", path+"&revision="+ref["revision"].(string), nil, "", 200)
	if !reflect.DeepEqual(segments(prior, exit), segments(baseline, exit)) {
		t.Fatal("离岗改写任职原件")
	}
	m := x.periodClerkFor("名单原件人员")
	m.issue326(m.payrollRole("本组只读", "payroll.read"), g)
	limited := m.clerk.call("GET", path, nil, "", 200)
	if limited["visible"] != float64(0) || limited["versions"] != nil || limited["changes"] != nil {
		t.Fatal("跨组缺权仍返回了人员或历史")
	}
	if m.clerk.call("GET", old, nil, "", 200)["visible"] != float64(1) {
		t.Fatal("原版未按原归属和现权核查")
	}
	if x.f.scalar("SELECT count(*) FROM payroll.group_roster WHERE run_id=$1", v1["runId"]) != 7 {
		t.Fatal("名单版数错误")
	}
}

// A known group member must not disappear because another entry is
// incomplete. The exact original remains protected after role withdrawal.
func TestPayrollGroupAuthority328(t *testing.T) {
	x := jointPayrollNamed(t, "名单经办对象")
	g := x.group326("G1")
	const start = "2025-01-01"
	x.membership(g, start, "主岗", "")
	period := x.memberCalendar(g, "2025-07", "2025-07-25", "当月发薪", "")["periodId"].(string)
	y := x.additionalGradedPost(start, x.grade)
	group := g["id"].(string)
	path := roster328 + "?periodId=" + period + "&groupId=" + group + "&payerId=" + x.sample.entity
	seen := x.b.call("GET", path, nil, "", 200)
	if seen["visible"] != float64(1) || seen["assignments"] != float64(2) || seen["members"].([]any)[0].(planBody)["issue"] == nil {
		t.Fatal("缺兼岗归属时漏人或未揭示缺项")
	}
	m := x.periodClerkFor("名单经办对象")
	m.employment326(y)
	read := m.issue326(m.payrollRole("本组查阅", "payroll.read"), g)
	run := m.issue326(m.payrollRole("本组核算", "payroll.run"), g)
	if r := m.clerk.call("GET", path, nil, "", 200); r["visible"] != float64(0) || r["preview"] != nil {
		t.Fatal("从主岗推定兼岗归属权限")
	}
	y.membership(g, start, "补齐兼岗归属", "")
	visible := m.clerk.call("GET", path, nil, "", 200)
	if visible["canFreeze"] != true || visible["members"].([]any)[0].(planBody)["issue"] != nil {
		t.Fatal("补齐后授权不符")
	}
	body := planBody{"action": "freeze", "groupId": group, "payerId": x.sample.entity, "periodId": period, "preview": visible["preview"]}
	key := f.NewID()
	answer := m.clerk.call("POST", roster328, body, key, 200)
	old := path + "&revision=" + answer["revision"].(string)
	m.revoke(run)
	if r := m.clerk.call("GET", old, nil, "", 200); r["visible"] != float64(1) || r["assignments"] != float64(2) {
		t.Fatal("只收回核算权即看不到原件")
	}
	m.clerk.call("POST", roster328, body, key, 403)
	if r := m.clerk.call("GET", path, nil, "", 200); r["canCancel"] != nil || r["preview"] != nil || r["current"] != answer["revision"] {
		t.Fatal("失去办理权未裁剪")
	}
	m.revoke(read)
	m.clerk.call("GET", old, nil, "", 403)
	if x.f.scalar("SELECT count(*) FROM payroll.group_roster_receipt") != 1 {
		t.Fatal("撤权重送产生了新办理")
	}
}
