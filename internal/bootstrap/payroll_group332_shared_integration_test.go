//go:build integration

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"os"
	"strconv"
	"testing"
	"time"
)

// G1 contains every employee. Only the designated workers also have a
// full-month G2 job. The G2 allowance replaces the 8,000 salary of that job.
func TestGroupSharedRule332(t *testing.T) {
	n, first, limit := 4, 2, 3
	if os.Getenv("CHNHCM_GROUP_SHARED_100") == "1" {
		n, first, limit = 100, 20, 60
	}
	v := roster331(t, n)
	x := v.primary
	def := x.b.call("POST", payrollAPI+"/definitions", planBody{"code": "SECOND-G2", "name": "兼岗计薪", "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
	second := x.b.call("POST", payrollAPI+"/groups", planBody{"code": "G2", "name": "定额兼岗薪资组", "from": "2024-01-01", "definitionId": def["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
	x.memberCalendar(second, "2025-07", "2025-07-25", "兼岗当月发薪", "")
	active := map[string]bool{}
	sides := map[int]*payrollCase{}
	for i, w := range v.staff {
		if i == 0 {
			continue
		}
		if i < first || i >= limit {
			w.award("FIRST", "2025-01-01", "20000", nil)
			continue
		}
		w.award("FIRST", "2025-01-01", "12000", nil)
		side := w.additionalGradedPost("2025-07-01", w.grade)
		side.membership(second, "2025-07-01", "兼岗薪资组归属", "")
		v.extra = append(v.extra, side)
		sides[i] = side
		active[w.sample.person] = true
	}
	s := v.setup()
	m := s.manager
	m.issue326(m.payrollRole("兼岗核对", "payroll.read"), second)
	m.issue326(m.payrollRole("兼岗核算", "payroll.run"), second)
	if n < 10 {
		for _, purpose := range []string{"employment", "basepay.history"} {
			role := m.role(purpose, "enterprise", m.enterprise)
			for i, w := range sides {
				m.grantMatching(role, w.id, "duty", nil, "合成人员000"+strconv.Itoa(i+1))
			}
		}
	}
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, second)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, second)
	element := planBody{"id": f.NewID(), "code": "G2-BASE", "name": "兼岗工资", "method": "FIXED", "proration": "NONE", "amount": "8000"}
	cmd := planBody{"action": "create", "definitionId": def["id"], "from": "2025-07-01", "elements": []planBody{element}, "roundingRules": []planBody{}}
	rule := m.clerk.call("POST", ruleAPI, cmd, f.NewID(), 200)
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	before := s.checkAmounts(t, v.actor, in, nil)
	s.impact(in, 0)
	if n == 4 {
		defer s.traceChanges332(t, "impactProgram", 2)()
	}
	element["amount"] = "8100"
	cmd["action"], cmd["id"] = "correct", rule["id"]
	cmd["expectedRevision"], cmd["sourceRevision"] = rule["revision"], rule["revision"]
	m.clerk.call("POST", ruleAPI, cmd, f.NewID(), 200)
	elapsed := time.Now()
	change := s.impact(in, len(active))
	task := s.actor.call("POST", groupTasks331, change, f.NewID(), 200)
	v.finish331(in, task)
	t.Log("332 从核对到重算", n, len(active), time.Since(elapsed))
	seen := map[string]bool{}
	for page := 1; page <= (n+19)/20; page++ {
		members := s.actor.call("GET", v.path+"&page="+strconv.Itoa(page), nil, "", 200)["members"].([]any)
		for _, raw := range members {
			row := raw.(planBody)
			id := row["personId"].(string)
			out := row["outcome"].(planBody)
			if seen[id] || before[id] == "" || active[id] != (out["attempt"] != before[id]) || out["state"] != "CALCULATED" {
				t.Fatal("出现无关人重算、兼岗漏算或记录重复")
			}
			seen[id] = true
			amount := out["amounts"].(planBody)
			k := 0
			if active[id] {
				k = 1
			}
			for key, want := range map[string]int{"grossCents": 2000000 + k*10000, "personalCents": 155000, "taxCents": 40350 + k*300, "netCents": 1804650 + k*9700} {
				if amount[key] != float64(want) {
					t.Fatal("更正后的兼岗工资或扣缴不符", key, amount[key], want)
				}
			}
		}
	}
	if len(seen) != n || x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n+len(active) {
		t.Fatal("计薪人数或重算次数不符")
	}
	s.impact(in, 0)
	if n == 4 {
		m := s.person332(t, in["revision"].(string), v.staff[first].sample.person)
		if m["difference"] == nil || len(m["history"].([]any)) != 1 {
			t.Fatal("兼岗规则更正前后的原件不全")
		}
	}
	s.compareAll(t, in)
}
