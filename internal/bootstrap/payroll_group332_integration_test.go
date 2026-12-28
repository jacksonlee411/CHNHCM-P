//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"maps"
	"os"
	"strconv"
	"testing"
	"time"
)

func (s *sources331) impact(in planBody, want int) planBody {
	v := s.actor.call("GET", s.path+"&checkChanges=true", nil, "", 200)
	t := s.primary.t
	p, ok := v["impact"].(planBody)
	if !ok || p["count"] != float64(want) {
		t.Fatalf("预计变动 %d 人，返回 %v", want, p["count"])
	}
	task := v["task"].(planBody)
	cmd := s.advance(in, task)
	cmd["proof"] = p["proof"]
	cmd["action"] = "changes"
	return cmd
}

func TestGroupRepair332(t *testing.T) {
	n := 3
	if os.Getenv("CHNHCM_GROUP_CORRECT_100") == "1" {
		n = 100
	}
	repairOne332(t, n, nil)
}
func pendingLast332(t *testing.T, n int) (*sources331, planBody, map[string]string) {
	t.Helper()
	v := roster331(t, n)
	s := v.setup()
	for i, x := range v.staff {
		if i > 0 && i < n-1 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		s.opening(x)
	}
	x := v.staff[n-1]
	id := x.sample.person
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	initial := v.checkAmounts(t, v.actor, in, map[string]string{id: "核对本期工资核定、来源和试算"})
	return s, in, initial
}

func repairOne332(t *testing.T, n int, beforeRepair func(*sources331, planBody)) (*sources331, planBody) {
	s, in, initial := pendingLast332(t, n)
	v := s.batch331
	x := v.staff[n-1]
	id := x.sample.person
	if beforeRepair != nil {
		beforeRepair(s, in)
	}
	if n == 3 {
		defer s.traceChanges332(t, "impact1", 3)()
	}
	no := s.impact(in, 0)
	x.award("FIRST", "2025-01-01", "20000", nil)
	v.actor.call("POST", groupTasks331, no, f.NewID(), 409)
	start := time.Now()
	cmd := s.impact(in, 1)
	key := f.NewID()
	task := v.actor.call("POST", groupTasks331, cmd, key, 200)
	if task["processing"] != float64(1) || task["calculated"] != float64(n-1) {
		t.Fatal("没有单独领取原待补者")
	}
	v.finish331(in, task)
	elapsed := time.Since(start)
	if !maps.Equal(task, v.actor.call("POST", groupTasks331, cmd, key, 200)) {
		t.Fatal("重送未取回原答")
	}
	v.actor.call("POST", groupTasks331, cmd, f.NewID(), 409)
	actual := v.checkAmounts(t, v.actor, in, nil)
	for person, old := range initial {
		if (actual[person] != old) != (person == id) {
			t.Fatal("已算原号被改动或待补未替换")
		}
	}
	if x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n+1 || x.f.scalar("SELECT count(*) FROM payroll.group_change") != 1 || x.f.scalar("SELECT count(*) FROM payroll.income_proposal") != n {
		t.Fatal("重算重复写入")
	}
	s.impact(in, 0)
	original, key := s.compareAll(t, in)
	award := x.award("ADJUST", "2025-07-01", "20500", nil)
	v.actor.call("POST", groupComparison332, original, key, 409)
	instruction := s.impact(in, 1)
	task = v.actor.call("POST", groupTasks331, instruction, f.NewID(), 200)
	x.award("CORRECT", "2025-07-01", "20600", award)
	v.actor.call("POST", groupTasks331, v.advance(in, task), f.NewID(), 409)
	pause := v.step(in, task, "pause")
	replacement := s.impact(in, 1)
	current := v.actor.call("POST", groupTasks331, replacement, f.NewID(), 200)
	late := v.advance(in, pause)
	late["action"] = "resume"
	v.actor.call("POST", groupTasks331, late, f.NewID(), 409)
	v.finish331(in, current)
	s.impact(in, 0)
	found := false
	for page := 1; page <= (n+19)/20 && !found; page++ {
		members := s.actor.call("GET", s.path+"&personId="+id+"&page="+strconv.Itoa(page), nil, "", 200)["members"].([]any)
		for _, row := range members {
			m := row.(planBody)
			if m["personId"] != id {
				continue
			}
			diff := m["difference"].(planBody)
			if diff["before"].(planBody)["attempt"] != actual[id] || len(diff["pairs"].([]any)) != 1 {
				t.Fatal("旧版未关联上次实际采用")
			}
			amounts := diff["delta"].(planBody)
			for k, want := range map[string]int{"grossCents": 60000, "personalCents": 0, "taxCents": 1800, "netCents": 58200} {
				if amounts[k] != float64(want) {
					t.Fatal("补算与上次实发的差额有误", k, amounts[k])
				}
			}
			found = true
		}
	}
	if n == 3 {
		member := s.person332(t, in["revision"].(string), id)
		history, _ := member["history"].([]any)
		if len(history) != 2 {
			t.Fatal("未查到补齐前及补算后的两次办理", len(history))
		}
		first := history[1].(planBody)["outcome"].(planBody)
		repaired := history[0].(planBody)["outcome"].(planBody)
		if first["attempt"] != initial[id] || first["state"] != "INCOMPLETE" || first["amounts"] != nil ||
			repaired["attempt"] != actual[id] || repaired["state"] != "CALCULATED" || repaired["amounts"].(planBody)["netCents"] != float64(1804650) {
			t.Fatal("待补、补齐后的原号或实发不符")
		}
	}
	if !found {
		t.Fatal("未找到经办人有权查阅的重算差异")
	}
	t.Logf("332 补一人并只重算此人 %d 人，核对与重算用时 %s", n, elapsed)
	return s, in
}
