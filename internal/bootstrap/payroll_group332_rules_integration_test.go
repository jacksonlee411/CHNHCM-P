//go:build integration

package bootstrap_test

import (
	"maps"
	"os"
	"strconv"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// A replaced mapping can yield the same compensation and still change
// the actual basis of every trial, including both jobs of the first person.
func TestGroupSameMapping332(t *testing.T) {
	n := 3
	if os.Getenv("CHNHCM_GROUP_SHARED_100") == "1" {
		n = 100
	}
	v := roster331(t, n)
	var other planBody
	if n == 100 {
		x := v.primary
		def := x.b.call("POST", payrollAPI+"/definitions", planBody{"code": "OUTSIDE-103", "name": "组外工资", "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
		other = x.b.call("POST", payrollAPI+"/groups", planBody{"code": "G2", "name": "组外薪资组", "from": "2024-01-01", "definitionId": def["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
		x.memberCalendar(other, "2025-07", "2025-07-25", "同日发薪", "")
		x.hire326(103).membership(other, "2025-01-01", "组外人员", "")
	}
	s := v.setup()
	var changeOutside func()
	if other != nil {
		changeOutside = s.outsideRule332(t, other)
	}
	for i, x := range v.staff {
		if i > 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		s.opening(x)
	}
	x := v.primary
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	prior := v.checkAmounts(t, v.actor, in, nil)
	getRevision := func() string {
		var rev string
		must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT revision::text FROM payroll.mapping
 WHERE instance_id=$1 AND purpose='BASE_PAY' AND effective_date='1900-01-01' ORDER BY ordinal DESC LIMIT 1`, x.f.instance).Scan(&rev))
		return rev
	}
	if changeOutside != nil {
		s.impact(in, 0)
		changeOutside()
		s.impact(in, 0)
		if !maps.Equal(prior, v.checkAmounts(t, v.actor, in, nil)) || x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n {
			t.Fatal("组外规则改变了本组原办理")
		}
		t.Log("103 专用规则已变，本组 100 人原号原额不变")
		s.compareAll(t, in)
		*x.b = *x.f.login("admin", x.f.password)
		*s.actor = *x.f.login("statutory331", s.loginPassword)
	} else {
		defer s.traceChanges332(t, "impact3", 0)()
	}
	first := getRevision()
	x.mapOn("2025-08-01", "BASIC", 1, first)
	s.impact(in, 0)
	current := x.mapping(1, first)
	if first == getRevision() || current["revision"] != getRevision() {
		t.Fatal("同额改版未产生新版本")
	}
	cmd := s.impact(in, n)
	ack := s.actor.call("POST", groupTasks331, cmd, f.NewID(), 200)
	v.finish331(in, ack)
	after := v.checkAmounts(t, v.actor, in, nil)
	for who, id := range prior {
		if after[who] == "" || id == after[who] {
			t.Fatal("漏掉同金额但改用新规则的人员")
		}
	}
	if jobs := x.f.scalar(`SELECT count(*) FROM payroll.group_adoption d
 JOIN payroll.group_attempt a USING(instance_id,person_id,attempt)
 JOIN payroll.income_trial i ON (i.instance_id,i.proposal_id)=(a.instance_id,a.proposal_id)
 JOIN payroll.trial_earning_line l ON (l.instance_id,l.trial_id)=(i.instance_id,i.trial_id)
 WHERE d.instance_id=$1 AND d.revision=$2 AND l.mapping_revision=$3`, x.f.instance, in["revision"], current["revision"]); jobs != n+1 {
		t.Fatalf("新版本实际采用 %d 岗，应为 %d 岗", jobs, n+1)
	}
	s.impact(in, 0)
	if n == 100 {
		// The detail selector expands a person on the requested page.
		// Find the page first, just as the ordinary list does.
		remaining := maps.Clone(prior)
		rev := in["revision"].(string)
		for page := 1; page <= (n+19)/20; page++ {
			path := s.path + "&revision=" + rev + "&page=" + strconv.Itoa(page)
			rows := s.actor.call("GET", path, nil, "", 200)["members"].([]any)
			for _, row := range rows {
				who := row.(planBody)["personId"].(string)
				member := s.personAt332(t, path, who)
				history, _ := member["history"].([]any)
				if remaining[who] == "" || len(history) != 1 || history[0].(planBody)["outcome"].(planBody)["attempt"] != remaining[who] {
					t.Fatal("同额改版前的原办理不可查", page)
				}
				delete(remaining, who)
			}
		}
		if len(remaining) > 0 {
			t.Fatal("未逐人核完历史")
		}
		if x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != 2*n {
			t.Fatal("同额改版核算次数不符")
		}
		t.Log("本组同额改版，100 人换号，101 岗采用新版本，逐人原号仍可查")
	}
	s.compareAll(t, in)
}

// 103 alone belongs to G2. Correcting G2's effective rule must leave
// every G1 adoption untouched even though the two groups share a payer.
func (s *sources331) outsideRule332(t *testing.T, other planBody) func() {
	t.Helper()
	m := s.manager
	for _, action := range []string{"payroll.read", "payroll.run"} {
		m.issue326(m.payrollRole("组外"+action, action), other)
	}
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, other)
	element := planBody{"id": f.NewID(), "code": "G2-BASE", "name": "组外工资", "method": "FIXED", "proration": "NONE", "amount": "8000"}
	cmd := planBody{"action": "create", "definitionId": other["definitionId"], "from": "2025-07-01", "elements": []planBody{element}, "roundingRules": []planBody{}}
	rule := m.clerk.call("POST", ruleAPI, cmd, f.NewID(), 200)
	return func() {
		element["amount"] = "8100"
		cmd["action"], cmd["id"] = "correct", rule["id"]
		cmd["expectedRevision"], cmd["sourceRevision"] = rule["revision"], rule["revision"]
		next := m.clerk.call("POST", ruleAPI, cmd, f.NewID(), 200)
		if next["revision"] == nil || next["revision"] == rule["revision"] {
			t.Fatal("组外规则未改版")
		}
	}
}

// Both employees are unassigned. One allowance changes nature next month,
// the other in July. No pay delivery or adjustment is produced by M09.
func TestGroupUnassigned332(t *testing.T) {
	v := roster331(t, 2)
	s := v.setup()
	x := v.primary
	addPlan := func(code string) func(string) {
		t.Helper()
		item := fixed210("TRAVEL-"+code, "交通津贴", "300", "MONTH")
		other := fixed210("DUTY-"+code, "值班津贴", "120", "MONTH")
		item["entitlement"], other["entitlement"] = "ASSIGNMENT", "ASSIGNMENT"
		cmd := newPlan210(code, planBody{"mode": "ENTERPRISE"}, item, other)
		cmd["effectiveDate"] = "2025-01-01"
		plan := x.b.call("POST", plans210, cmd, f.NewID(), 200)
		recurringMapping228(x, item, "2025-01-01")
		recurringMapping228(x, other, "2025-01-01")
		return func(day string) {
			item["nature"], item["entitlement"] = "BASIC", ""
			x.b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, day, planBody{"components": []planBody{item, other}}), f.NewID(), 200)
		}
	}
	next := addPlan("NEXT332")
	this := addPlan("JUL332")
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	before := v.checkAmounts(t, s.actor, in, nil)
	next("2025-08-01")
	s.impact(in, 0)
	s.compareAll(t, in)
	this("2025-07-16")
	changes := s.impact(in, 2)
	task := s.actor.call("POST", groupTasks331, changes, f.NewID(), 200)
	v.finish331(in, task)
	after := v.checkAmounts(t, s.actor, in, nil)
	for id, original := range before {
		if after[id] == "" || after[id] == original {
			t.Fatal("资格期已变化，结果仍沿用旧号")
		}
	}
	s.impact(in, 0)
	s.compareAll(t, in)
	t.Log("未分配津贴改性质，次月生效无人变化，月中生效两人三岗更新，实发不变")
}
