//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func (s *sources331) person332(t *testing.T, revision, id string) planBody {
	t.Helper()
	return s.personAt332(t, s.path+"&revision="+revision, id)
}
func (s *sources331) personAt332(t *testing.T, path, id string) planBody {
	t.Helper()
	data := s.actor.call("GET", path+"&personId="+id, nil, "", 200)
	for _, item := range data["members"].([]any) {
		if m := item.(planBody); m["personId"] == id {
			return m
		}
	}
	t.Fatal("未返回本人")
	return nil
}

func TestGroupCarry332(t *testing.T) {
	v := roster331(t, 4)
	s := v.setup()
	for i, w := range v.staff {
		if i > 0 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	initial := v.checkAmounts(t, v.actor, in, nil)
	first := in["revision"].(string)
	for _, i := range []int{3, 2} {
		last := v.staff[i]
		path := "/api/v1/assignments/" + last.id
		old := last.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)
		last.b.call("POST", path+"/leave", planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "上月已离岗", "expectedSourceVersion": old["sourceVersion"]}, f.NewID(), 200)
		v.staff = v.staff[:i]
		in = v.freeze()
	}
	y := v.staff[1]
	y.award("ADJUST", "2025-07-01", "20100", nil)
	task := v.step(in, nil, "start")
	if task["processing"] != float64(1) {
		t.Fatalf("两次重冻后只需重算一人，实际领取 %v", task["processing"])
	}
	v.finish331(in, task)
	rev := in["revision"].(string)
	for i, w := range v.staff {
		id := w.sample.person
		detail := s.person332(t, rev, id)
		same := detail["outcome"].(planBody)["attempt"] == initial[id]
		if same != (i == 0) {
			t.Fatal("连续重冻结未按个人采用")
		}
		if i == 1 {
			d := detail["difference"].(planBody)
			if d["before"].(planBody)["attempt"] != initial[id] || d["delta"].(planBody)["netCents"] != float64(9700) {
				t.Fatal("未按原采用计算差额")
			}
		}
		if s.person332(t, first, id)["outcome"].(planBody)["attempt"] != initial[id] {
			t.Fatal("历史采用变化")
		}
	}
	s.impact(in, 0)
	s.compareAll(t, in)
	t.Log("4 人核算后两次各退出 1 人，中间版本未算，保持 1 人原号，重算 1 人实发增加 97 元并通过全量核对")
}

// A new hire has no previous result. A second salary correction after
// "start" must not force the clerk to cancel the whole run and lose the
// original adoption of the employee whose pay did not change.
func TestGroupRefreshCarry332(t *testing.T) {
	v := roster331(t, 2)
	s := v.setup()
	y := v.staff[1]
	y.award("FIRST", "2025-01-01", "20000", nil)
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	first := in["revision"].(string)
	before := v.checkAmounts(t, s.actor, in, nil)
	v.extend(3)
	z := v.staff[2]
	z.award("FIRST", "2025-01-01", "20000", nil)
	s.grantStaff(2)
	s.enroll(z)
	s.opening(z)
	in = v.freeze()
	change := y.award("ADJUST", "2025-07-01", "20200", nil)
	task := v.step(in, nil, "start")
	if task["processing"] != float64(2) {
		t.Fatal("未保留未变人员的原号")
	}
	y.award("CORRECT", "2025-07-01", "20100", change)
	advance := v.advance(in, task)
	s.actor.call("POST", groupTasks331, advance, f.NewID(), 409)
	paused := v.step(in, task, "pause")
	// The original command receipt includes progress. Current actions
	// belong to the authorized live roster, even after a replay.
	live := s.actor.call("GET", v.path, nil, "", 200)["task"].(planBody)
	if live["step"] != paused["step"] || live["canCheck"] != true {
		t.Fatal("重冻后待替换的原采用不能重新核对")
	}
	cmd := s.impact(in, 2)
	task = s.actor.call("POST", groupTasks331, cmd, f.NewID(), 200)
	if task["processing"] != float64(2) {
		t.Fatal("只应处理新增和再次更正的两人")
	}
	s.actor.call("POST", groupTasks331, advance, f.NewID(), 409)
	v.finish331(in, task)
	rev := in["revision"].(string)
	for i, w := range v.staff {
		id := w.sample.person
		row := s.person332(t, rev, id)
		o := row["outcome"].(planBody)
		if o["attempt"] == nil || (o["attempt"] == before[id]) != (i == 0) {
			t.Fatal("续办后未准确沿用结果", i)
		}
		if i < 2 && s.person332(t, first, id)["outcome"].(planBody)["attempt"] != before[id] {
			t.Fatal("原号被改写")
		}
		if i == 1 {
			diff := row["difference"].(planBody)
			if diff["before"].(planBody)["attempt"] != before[id] || diff["delta"].(planBody)["netCents"] != float64(9700) {
				t.Fatal("应按第二次更正实发多97元")
			}
		}
	}
	s.impact(in, 0)
	s.compareAll(t, in)
	t.Log("新增一人、开算后再次更正一人，旧指令拒绝，暂停核对后仅办理这两人，其他原号保持")
}
