//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func TestGroupRestoredEvaluationDuty332(t *testing.T) {
	s, _, _, chosen := chosen331(t)
	v, c, id := s.batch331, s.actor, s.primary.sample.person
	firstRevoke(s.management, c.subject, s.assessmentDuty)
	in := v.freeze()
	in["selections"] = chosen
	task := c.call("POST", groupTasks331, in, f.NewID(), 200)
	v.finish331(in, task)
	initial := v.checkAmounts(t, c, in, map[string]string{id: "请由有权经办人核对本期扣缴资料及评估"})
	s.impact(in, 0)
	// The other pay plan uses the same pay band, but a different basic
	// component. A new mapping for it cannot repair this person's tax gap.
	x := v.primary
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt=2027-04-01", nil, "", 200)
	rate := component210(plan["record"].(planBody), "BASIC")["rates"].([]any)[0].(planBody)
	item := sourceRow210(x.grade, planBody{"objectId": rate["rateId"]}, x.frequency)
	cmd103 := newPlan210("G103", planBody{"mode": "ENTERPRISE"}, item)
	cmd103["effectiveDate"] = "2025-07-01"
	otherPlan := x.b.call("POST", plans210, cmd103, f.NewID(), 200)
	copy103 := *x
	copy103.plan = otherPlan["objectId"].(string)
	copy103.mapping(1, "")
	s.impact(in, 0)
	t.Log("另一个工资制度新增基本工资对应关系，已算和待补均未变动")
	s.grant(c.subject, "tax_withholding_all", s.registration.Scope, "tax.evaluate", "", "")
	// Restoring a duty is not itself a change to the wage or tax account.
	// Select only the pending employee, retaining the second, selected result.
	scoped := func(person string) planBody {
		r := c.call("GET", v.path+"&checkChanges=true&retryPerson="+person, nil, "", 200)
		return r["impact"].(planBody)
	}
	other := v.staff[1].sample.person
	if p := scoped(other); p["retryPerson"] != nil || p["count"] != float64(0) {
		t.Fatal("可以指定已算人员作待补")
	}
	cmd := s.impact(in, 0)
	cmd["retryPerson"] = id
	c.call("POST", groupTasks331, cmd, f.NewID(), 409)
	review := scoped(id)
	if review["retryPerson"] != id || review["count"] != float64(1) {
		t.Fatal("待补评估未能按人重试")
	}
	cmd["proof"] = review["proof"]
	task = c.call("POST", groupTasks331, cmd, f.NewID(), 200)
	v.finish331(in, task)
	final := v.checkAmounts(t, c, in, nil)
	if final[other] != initial[other] || final[id] == initial[id] {
		t.Fatal("未准确重算待补者")
	}
	s.compareAll(t, in)
}
