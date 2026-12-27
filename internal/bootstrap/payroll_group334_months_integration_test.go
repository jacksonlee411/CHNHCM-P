//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"maps"
	"os"
	"testing"
	"time"
)

// Test against the two independent monthly rosters from 329. The shorter
// path keeps one example of each change, using 002 in place of 023.
func TestGroupAdjacentMonths334(t *testing.T) { adjacentMonths334(t) }
func adjacentMonths334(t *testing.T) (*sources331, *payrollCase) {
	n, adjust := 4, 2
	if os.Getenv("CHNHCM_GROUP_MONTHS") == "100" {
		n, adjust = 100, 23
	}
	v := roster331(t, n-1)
	x := v.primary
	left, old := v.newHire331(103, "2025-01-01")
	v.staff = append(v.staff, left)
	other := x.group326("G2")
	left.membership(other, "2025-08-01", "八月转出", old["revision"].(string))
	aug := x.memberCalendar(x.group, "2025-08", "2025-08-25", "当月发薪", "")["periodId"].(string)
	join, _ := v.newHire331(100, "2025-08-01")
	join.award("FIRST", "2025-01-01", "20000", nil)
	s := v.setupUntil("2025-09-01")
	s.addSeal()
	s.actor.client.Timeout = 6 * time.Minute
	for i, w := range v.staff {
		if i > 0 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.opening(w)
		if i < n-2 {
			s.enrollMonths(w, "2025-07", "2025-08")
		} else {
			s.enroll(w)
		}
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	v.checkAmounts(t, s.actor, in, nil)
	s.actor.call("POST", groupSeal334, s.reviewSeal(t, in, true), f.NewID(), 200)
	s.settleJuly334(t, in)
	v.staff[n-1] = join
	s.grantStaff(n - 1)
	s.enrollMonths(join, "2025-08")
	s.openThrough(join, 7)
	changed, missing := v.staff[adjust-1], v.staff[n-2]
	changed.award("ADJUST", "2025-08-01", "20100", nil)
	v.period = aug
	v.path = roster328 + "?periodId=" + aug + "&payerId=" + x.sample.entity + "&groupId=" + x.group["id"].(string)
	fresh := v.freeze()
	task, _ := v.finish331(fresh, v.step(fresh, nil, "start"))
	if task["calculated"] != float64(n-1) || task["incomplete"] != float64(1) {
		t.Fatal("八月待补人数不符", task["calculated"], task["incomplete"])
	}
	expected := map[string]string{left.sample.person: "REMOVED", join.sample.person: "ADDED", missing.sample.person: "INCOMPLETE", changed.sample.person: "DIFFERENCE"}
	for _, threshold := range []string{"97", "97.01"} {
		if threshold == "97.01" {
			delete(expected, changed.sample.person)
		}
		resp := s.actor.call("GET", v.path+"&threshold="+threshold, nil, "", 200)
		got := map[string]string{}
		if resp["previousMonth"] != "2025-07" || resp["month"] != "2025-08" || resp["visible"] != float64(len(expected)) {
			t.Fatal("相邻月份或差异人数不符", threshold, resp["previousMonth"], resp["month"], resp["visible"])
		}
		for _, raw := range resp["members"].([]any) {
			row := raw.(planBody)
			id := row["personId"].(string)
			diff := row["variance"].(planBody)
			kind := diff["kind"].(string)
			got[id] = kind
			if kind != "DIFFERENCE" {
				if diff["netCents"] != nil || (diff["previous"] == nil) != (kind == "ADDED") || (diff["current"] == nil) != (kind == "REMOVED") {
					t.Fatal("空缺被折算成零或漏列已有结果", kind)
				}
				continue
			}
			amt := diff["current"].(planBody)["amounts"].(planBody)
			if diff["netCents"] != float64(9700) || amt["netCents"] != float64(1814350) || amt["taxCents"] != float64(40650) || amt["grossCents"] != float64(2010000) || diff["previous"].(planBody)["amounts"].(planBody)["netCents"] != float64(1804650) {
				t.Fatal("两期拟发或税费不符", diff["netCents"], amt)
			}
		}
		if !maps.Equal(expected, got) {
			t.Fatal("新增、移出、待补、差额人员有误", threshold)
		}
		t.Log("七月已付，八月未封，人员、金额及阈值逐项核实", n, threshold, len(got))
	}

	// This clerk can read all of August, but lacks the July-only worker.
	// One-sided names must not appear when presence is not provable.
	limited := s.otherClerk334()
	report := limited.actor.call("GET", v.path+"&threshold=97", nil, "", 200)
	visible, _ := report["members"].([]any)
	if len(visible) != 2 || report["visible"] != float64(2) {
		t.Fatal("单期授权不全时泄露增减或吞掉两期均可见人员", len(visible))
	}
	for _, raw := range visible {
		id := raw.(planBody)["personId"]
		if id != changed.sample.person && id != missing.sample.person {
			t.Fatal("单边名单被当成新增或移出")
		}
	}
	return s, left
}

// Reverse the normal order: August has already been assessed before
// the clerk binds July, then confirms its actual payment.
func TestGroupPriorLedger334(t *testing.T) {
	v := roster331(t, 2)
	x := v.primary
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	july := v.period
	aug := x.memberCalendar(x.group, "2025-08", "2025-08-25", "当月发薪", "")["periodId"].(string)
	selectPeriod := func(id string) {
		v.period = id
		v.path = roster328 + "?periodId=" + id + "&payerId=" + x.sample.entity + "&groupId=" + x.group["id"].(string)
	}
	s := v.setupUntil("2025-09-01")
	s.addSeal()
	s.actor.client.Timeout = 2 * time.Minute
	for _, w := range v.staff {
		s.opening(w)
		s.enrollMonths(w, "2025-07", "2025-08")
	}
	j := v.freeze()
	v.finish331(j, v.step(j, nil, "start"))
	selectPeriod(aug)
	a := v.freeze()
	done, _ := v.finish331(a, v.step(a, nil, "start"))
	if done["calculated"] != float64(2) {
		t.Fatal("八月先行评估失败", done["calculated"], done["incomplete"])
	}
	s.impact(a, 0)
	selectPeriod(july)
	s.actor.call("POST", groupSeal334, s.reviewSeal(t, j, true), f.NewID(), 200)
	selectPeriod(aug)
	pending := s.impact(a, 2)
	t.Log("七月已封未付，八月已评估的两人均需重核")
	selectPeriod(july)
	s.settleJuly334(t, j)
	selectPeriod(aug)
	final := s.impact(a, 2)
	if pending["proof"] == final["proof"] {
		t.Fatal("未区分待付承诺与实际所得")
	}
	s.actor.call("POST", groupTasks331, pending, f.NewID(), 409)
	task := s.actor.call("POST", groupTasks331, final, f.NewID(), 200)
	done, _ = v.finish331(a, task)
	if done["calculated"] != float64(2) {
		t.Fatal("按入账后的前账重新评估失败")
	}
	s.impact(a, 0)
	s.compareAll(t, a)
	t.Log("七月已付已确认，未沿用旧依据，八月两人重算与全量一致")
}
