//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"maps"
	"testing"
)

func TestGroupArchive333(t *testing.T) {
	v := roster331(t, 2)
	x := v.primary
	s := v.setup()
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	for _, worker := range v.staff {
		s.enroll(worker)
		s.opening(worker)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	initial := v.checkAmounts(t, v.actor, in, nil)
	defer s.traceChanges332(t, "archive", 2)()
	read := func(extra string) planBody { return v.actor.call("GET", v.path+extra, nil, "", 200) }
	identify := func(data planBody) planBody {
		t.Helper()
		versions := data["versions"].([]any)
		if len(versions) != 1 {
			t.Fatal("本例仅有一个名单版")
		}
		return versions[0].(planBody)
	}
	header := identify(read("&history=true"))
	input := planBody{"action": "archive", "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"], "revision": in["revision"], "runId": header["runId"]}
	const api = roster328 + "/archive"
	v.actor.call("POST", api, input, f.NewID(), 404)
	x.b.call("POST", roster328, planBody{"action": "cancel", "expectedVersion": in["revision"], "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"]}, f.NewID(), 200)
	before := identify(read("&history=true"))
	if before["cancelled"] != true || before["canArchive"] != true {
		t.Fatal("未取得终止批次")
	}
	key := f.NewID()
	result := v.actor.call("POST", api, input, key, 200)
	if result["archived"] != true || result["runId"] != header["runId"] || result["records"].(float64) < 2 {
		t.Fatal("未实际核对原件")
	}
	if !maps.Equal(result, v.actor.call("POST", api, input, key, 200)) {
		t.Fatal("同号归档失答重送不相同")
	}
	if read("&history=true")["versions"] != nil {
		t.Fatal("已归档原版留在日常历史")
	}
	v.actor.call("GET", v.path+"&revision="+in["revision"].(string), nil, "", 404)
	archive := identify(read("&archives=true"))
	if archive["cancelled"] != true || archive["archived"] != true || archive["canRestore"] != true || archive["revision"] != in["revision"] {
		t.Fatal("归档改变状态或原号")
	}
	restore := maps.Clone(input)
	restore["action"] = "restore"
	v.actor.call("POST", api, restore, key, 409)
	v.actor.call("POST", api, restore, f.NewID(), 409)
	restore["expected"] = result["archiveVersion"]
	firstRevoke(s.management, v.actor.subject, s.runDuty)
	v.actor.call("POST", api, input, key, 403)
	v.actor.call("POST", api, restore, f.NewID(), 403)
	if x.f.scalar("SELECT count(*) FROM payroll.group_archive") != 1 {
		t.Fatal("撤去办理权后归档被恢复")
	}
	s.runDuty = s.manager.issue326(s.runRole, x.group)
	restored := v.actor.call("POST", api, restore, f.NewID(), 200)
	if restored["archived"] != false || restored["records"] != result["records"] || restored["runId"] != header["runId"] {
		t.Fatal("恢复的范围不符")
	}
	v.actor.call("POST", api, input, f.NewID(), 409)
	restoredVersion := identify(read("&history=true"))
	if restoredVersion["revision"] != header["revision"] || restoredVersion["cancelled"] != true || read("&archives=true")["versions"] != nil {
		t.Fatal("恢复查阅改变了原版或原终态")
	}
	if actual := v.checkAmounts(t, v.actor, in, nil); !maps.Equal(actual, initial) {
		t.Fatal("恢复时重新产生结果")
	}
	if x.f.scalar("SELECT count(*) FROM payroll.group_archive") != 2 || x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 2 || x.f.scalar("SELECT count(*) FROM payroll.group_task") != 1 || x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != 2 {
		t.Fatal("归档恢复产生额外原件或漏记操作")
	}
}

func TestGroupStoppedHistory333(t *testing.T) {
	v := roster331(t, 2)
	x, y := v.staff[0], v.staff[1]
	s := v.setup()
	y.award("FIRST", "2025-01-01", "20000", nil)
	for _, worker := range v.staff {
		s.enroll(worker)
		s.opening(worker)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	attempts := v.checkAmounts(t, v.actor, in, nil)
	id, rev := y.sample.person, in["revision"].(string)
	change := y.award("ADJUST", "2025-07-01", "20100", nil)
	s.replaceOnce332(t, in, id, 1814350)
	second := s.person332(t, rev, id)["outcome"].(planBody)["attempt"]
	y.award("CORRECT", "2025-07-01", "20000", change)
	work := s.actor.call("POST", groupTasks331, s.impact(in, 1), f.NewID(), 200)
	v.step(in, work, "pause")
	x.b.call("POST", roster328, planBody{"action": "cancel", "expectedVersion": rev, "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"]}, f.NewID(), 200)
	check := func() {
		t.Helper()
		m := s.person332(t, rev, id)
		current := m["outcome"].(planBody)
		if current["state"] != "WAITING" || current["amounts"] != nil {
			t.Fatal("未完成重算不得显示为已算")
		}
		history, _ := m["history"].([]any)
		if len(history) != 2 {
			t.Fatal("未能读取前两次计算", len(history))
		}
		for i, r := range history {
			original := r.(planBody)
			row := original["outcome"].(planBody)
			if original["recordedAt"] == nil || row["attempt"] != []any{second, attempts[id]}[i] || row["amounts"].(planBody)["netCents"] != []float64{1814350, 1804650}[i] || len(row["trials"].([]any)) != 1 || row["assessmentRevision"] == nil || row["canRetryTax"] == true {
				t.Fatal("历史核算号、金额、原件或动作不符", i)
			}
		}
		if s.person332(t, rev, x.sample.person)["history"] != nil {
			t.Fatal("他人历史混入")
		}
		if s.cards332(rev, false)[id]["history"] != nil {
			t.Fatal("列表泄露历史明细")
		}
	}
	check()
	data := v.actor.call("GET", v.path+"&history=true", nil, "", 200)
	version := data["versions"].([]any)[0].(planBody)
	input := planBody{"action": "archive", "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"], "revision": rev, "runId": version["runId"]}
	const api = roster328 + "/archive"
	defer s.traceChanges332(t, "archive", 3)()
	saved := v.actor.call("POST", api, input, f.NewID(), 200)
	v.actor.call("GET", v.path+"&revision="+rev+"&personId="+id, nil, "", 404)
	input["action"], input["expected"] = "restore", saved["archiveVersion"]
	v.actor.call("POST", api, input, f.NewID(), 200)
	check()
	if x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != 3 {
		t.Fatal("恢复时重做了计算")
	}
	t.Log("第二次重算取消后保留两份原核算，归档后不可读，恢复后两份金额与原号均不变")
}
