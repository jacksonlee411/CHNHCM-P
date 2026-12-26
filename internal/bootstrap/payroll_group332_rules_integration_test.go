//go:build integration

package bootstrap_test

import (
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// A replaced mapping can yield the same compensation and still change
// the actual basis of every trial, including both jobs of the first person.
func TestGroupSameMapping332(t *testing.T) {
	v := roster331(t, 3)
	s := v.setup()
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
	defer s.traceChanges332(t, "impact3", 0)()
	first := getRevision()
	x.mapOn("2025-08-01", "BASIC", 1, first)
	s.impact(in, 0)
	current := x.mapping(1, first)
	if first == getRevision() || current["revision"] != getRevision() {
		t.Fatal("同额改版未产生新版本")
	}
	cmd := s.impact(in, 3)
	ack := s.actor.call("POST", groupTasks331, cmd, f.NewID(), 200)
	v.finish331(in, ack)
	after := v.checkAmounts(t, v.actor, in, nil)
	for who, id := range prior {
		if after[who] == "" || id == after[who] {
			t.Fatal("漏掉同金额但改用新规则的人员")
		}
	}
	if n := x.f.scalar(`SELECT count(*) FROM payroll.group_adoption d
 JOIN payroll.group_attempt a USING(instance_id,person_id,attempt)
 JOIN payroll.income_trial i ON (i.instance_id,i.proposal_id)=(a.instance_id,a.proposal_id)
 JOIN payroll.trial_earning_line l ON (l.instance_id,l.trial_id)=(i.instance_id,i.trial_id)
 WHERE d.instance_id=$1 AND d.revision=$2 AND l.mapping_revision=$3`, x.f.instance, in["revision"], current["revision"]); n != 4 {
		t.Fatalf("新版本实际采用 %d 岗，应为 4 岗", n)
	}
	s.impact(in, 0)
	s.compareAll(t, in)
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
