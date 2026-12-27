//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

// A clerk who loses just one concurrent post keeps other payroll
// duties. A prior revision cannot reveal whether a colleague sealed it.
func TestGroupPartialCancel334(t *testing.T) {
	v := roster331(t, 2)
	s := v.setup()
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	actor := s.actor
	live := actor.call("GET", s.path, nil, "", 200)
	scope := func(action string) planBody {
		return planBody{"action": action, "periodId": v.period, "payerId": v.primary.sample.entity, "groupId": v.primary.group["id"]}
	}
	freeze := scope("freeze")
	freeze["preview"] = live["preview"]
	head := actor.call("POST", roster328, freeze, f.NewID(), 200)
	in := scope("start")
	in["revision"] = head["revision"]
	v.finish331(in, v.step(in, nil, "start"))
	s.addSeal()
	other := s.otherClerk334()
	seal := other.reviewSeal(t, in, true)
	stop := scope("cancel")
	stop["expectedVersion"] = head["revision"]
	archive := scope("archive")
	archive["runId"], archive["revision"] = head["runId"], head["revision"]
	s.manager.revoke(s.sideDuty334)
	for i := 0; i <= 1; i++ {
		if i > 0 {
			other.actor.call("POST", groupSeal334, seal, f.NewID(), 200)
		}
		checkWithheld334(t, actor, seal, "")
		partial := actor.call("GET", s.path, nil, "", 200)
		if partial["visible"] != float64(1) || partial["task"] != nil || partial["assignments"] != float64(1) || partial["versions"] != nil {
			t.Fatal("撤销一项兼岗权限后未按一人裁剪", partial["visible"])
		}
		for _, op := range []struct {
			path string
			data planBody
		}{{roster328, stop}, {roster328 + "/archive", archive}} {
			status, body, e := actor.response("POST", op.path, op.data, f.NewID())
			if e != nil {
				t.Fatal(e)
			}
			t.Log("同一名单只保留一人权限，已封存", i == 1, op.data["action"], status, body["code"])
			if status != 403 || body["code"] != "M10_FORBIDDEN" || body["message"] != "当前权限不能查看或办理此项工资业务" {
				t.Error("不应泄露整组封存状态", body["code"], body["message"])
			}
		}
	}
	if v.primary.f.scalar("SELECT count(*) FROM payroll.group_seal") != 1 ||
		v.primary.f.scalar("SELECT count(*) FROM payroll.group_archive") != 0 {
		t.Fatal("非全员办理权变更了整组状态")
	}
}
