//go:build integration

package bootstrap_test

import (
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestWorktimeSourceMenuAndConflictsRespectCurrentRights(t *testing.T) {
	const month = "2027-06"
	x := setupDatedAssignment(t, "2027-05-01", "合成假勤追溯任期")
	f, operator := x.h.f, x.h.b
	assignment := x.hire["assignment"].(string)
	base := "/api/v1/worktime/assignments/" + assignment
	query := "?month=" + month
	attendance := base + "/attendance" + query
	absence := base + "/absence" + query
	menu := base + "/access" + query
	manager := newQueryManager(f, x.bu)
	manager.grant(manager.role("employment", "enterprise", manager.enterprise), assignment, "duty", nil)
	clerk := manager.clerk
	f.exec(`INSERT INTO access.subject_grant SELECT $1,gen_random_uuid(),$2,'enterprise',$3,
		'worktime.attendance',ARRAY['quantity'],ARRAY[]::text[]`, f.instance, manager.account, manager.enterprise)
	operator.call("POST", absence, planBody{"days": 1, "dates": []string{"2027-06-12"}}, foundation.NewID(), 200)
	if got := clerk.call("GET", menu, nil, "", 200); got["attendance"] != true || got["attendanceRead"] != true || got["absenceRead"] != false {
		t.Fatal("旧出勤经办人应能进入同类入口，缺勤仍独立授权", got)
	}
	first := planBody{"days": 1, "dates": []string{"2027-06-14"}}
	request := foundation.NewID()
	for _, suffix := range []string{"&month=2027-07", "&month=" + month, "&month=", "&assignmentId=" + foundation.NewID()} {
		clerk.call("GET", menu+suffix, nil, "", 400)
		if got := clerk.call("GET", attendance+suffix, nil, "", 400); got["record"] != nil || got["canConfirm"] != nil {
			t.Fatal("目标不唯一不得返回原件或确认能力", got)
		}
		clerk.call("POST", attendance+suffix, first, request, 400)
	}
	clerk.call("GET", base+"/attendance?month=", nil, "", 422)
	clerk.call("POST", base+"/attendance?month=", first, request, 422)
	if f.scalar("SELECT count(*) FROM worktime.publication WHERE instance_id=$1 AND kind='attendance'", f.instance) != 0 {
		t.Fatal("目标不唯一或缺月不得产生出勤确认或占用原请求")
	}
	old := clerk.call("POST", attendance, first, request, 200)
	if old["days"] != 1.0 || old["absenceCoverage"] != nil {
		t.Fatal("旧经办应正常确认本类事实，且无权关联不回显", old)
	}
	ref := "&revision=" + old["revision"].(string)
	clerk.call("GET", menu+ref, nil, "", 422)
	clerk.call("GET", attendance+ref+"&month=2027-07", nil, "", 400)
	clerk.call("GET", attendance+ref+ref, nil, "", 422)
	clerk.call("GET", attendance+ref, nil, "", 200)
	conflict := planBody{"expectedRevision": old["revision"], "days": 1, "dates": []string{"2027-06-12"}}
	checkConflict := func(want string) {
		t.Helper()
		result := clerk.call("POST", attendance, conflict, foundation.NewID(), 422)
		if result["code"] != want {
			t.Fatal("冲突响应应按另一来源的现权裁剪", result)
		}
	}
	grantAbsence := func(title string, fields []string) {
		t.Helper()
		role := manager.cmd(manager.root, access.ManagementCommand{
			Operation: "role.add",
			Version:   &access.Definition{Kind: "role", Name: title, EffectiveOn: "1900-01-01", Actions: []string{access.AbsenceRead}},
			NewScope:  &access.Definition{Kind: "scope", Name: title + "范围", TargetKind: access.PayrollSourceScope, TargetID: assignment},
			NewFields: &access.Definition{Kind: "fields", Name: title + "字段", Read: fields},
		}, 200)["target"].(string)
		manager.cmd(manager.root, access.ManagementCommand{
			Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty",
		}, 200)
	}
	checkConflict("TIME_RECHECK")
	grantAbsence("本岗缺勤量", []string{"quantity"})
	checkConflict("TIME_RECHECK")
	grantAbsence("本岗缺勤量和实际日", []string{"quantity", "workDates"})
	checkConflict("TIME_OVERLAP")

	employment := "/api/v1/assignments/" + assignment
	head := operator.call("GET", employment+"?businessAt=2027-05-31", nil, "", 200)
	operator.call("POST", employment+"/leave", planBody{
		"expectedSourceVersion": head["sourceVersion"], "date": "2027-05-31", "meaning": "last-active", "notice": "合成追溯退出",
	}, foundation.NewID(), 200)
	if got := clerk.call("GET", menu, nil, "", 200); got["attendanceRead"] != true {
		t.Fatal("失去当期在岗段后，获权原件仍须可进入", got)
	}
	if got := clerk.call("GET", attendance, nil, "", 200); got["canConfirm"] != false ||
		got["record"].(planBody)["revision"] != old["revision"] {
		t.Fatal("追溯改期后仍应查原件，新办关闭", got)
	}
	if replay := clerk.call("POST", attendance, first, request, 200); replay["revision"] != old["revision"] {
		t.Fatal("追溯改期后同号应返回原成功版", replay)
	}
	clerk.call("POST", attendance, first, foundation.NewID(), 422)
	if count := f.scalar("SELECT count(*) FROM worktime.publication WHERE instance_id=$1", f.instance); count != 2 {
		t.Fatal("冲突、同号续领和退出后的新号均不得新增确认", count)
	}
}
