//go:build integration

package bootstrap_test

import (
	"context"
	"os"
	"slices"
	"strconv"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Inspect the ordinary report, including the exact identities carried over.
func (s *sources331) cards332(rev string, check bool) map[string]planBody {
	t := s.primary.t
	t.Helper()
	path := s.path + "&revision=" + rev
	if check {
		path = s.path + "&checkChanges=true"
	}
	rows := map[string]planBody{}
	for page := 1; page <= (len(s.staff)+19)/20; page++ {
		v := s.actor.call("GET", path+"&page="+strconv.Itoa(page), nil, "", 200)
		for _, raw := range v["members"].([]any) {
			m := raw.(planBody)
			id := m["personId"].(string)
			if rows[id] != nil {
				t.Fatal("重复列人")
			}
			rows[id] = m
		}
	}
	if len(rows) != len(s.staff) {
		t.Fatal("可见人数不符", len(rows), len(s.staff))
	}
	return rows
}

func TestGroupPersonalChanges332(t *testing.T) {
	n, first := 4, 2
	if os.Getenv("CHNHCM_GROUP_INDIVIDUALS") == "100" {
		n, first = 100, 23
	}
	v := roster331(t, n)
	s := v.setup()
	people := v.staff
	y, z, last := people[first-1], people[first], people[first+1]
	var opening tax.Source
	for i, x := range people {
		if i > 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		op := s.opening(x)
		if x == z {
			opening = op
		}
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	attempts := v.checkAmounts(t, v.actor, in, nil)
	initial := in["revision"].(string)
	primary := v.primary
	only := func(who *payrollCase, reason string, taxAmount int) {
		t.Helper()
		id := who.sample.person
		rev := in["revision"].(string)
		cmd := s.impact(in, 1)
		check := s.cards332(rev, true)
		causes, _ := check[id]["causes"].([]any)
		if !slices.Contains(causes, any(reason)) {
			t.Fatal("人员或变动原因不符", reason, causes)
		}
		task := s.actor.call("POST", groupTasks331, cmd, f.NewID(), 200)
		if task["processing"] != float64(1) {
			t.Fatal("重算领取超范围")
		}
		v.finish331(in, task)
		now := s.cards332(rev, false)
		for p, row := range now {
			result := row["outcome"].(planBody)
			got := result["attempt"].(string)
			if (got != attempts[p]) != (p == id) {
				t.Fatal("未按人保留原办理号", reason)
			}
			if p != id {
				continue
			}
			attempts[p] = got
			if taxAmount < 0 {
				if result["state"] != "INCOMPLETE" || result["proposalId"] != nil || result["amounts"] != nil {
					t.Fatal("不可常规封存的员工仍有拟发金额", reason, result["state"])
				}
			} else if result["state"] != "CALCULATED" || result["amounts"].(planBody)["taxCents"] != float64(taxAmount) {
				t.Fatal("更正后税额不符", reason, result["state"], result["amounts"])
			}
		}
		s.impact(in, 0)
		t.Log("变动精确命中并仅替换本人，其他人原号未动", reason, n)
	}
	y.award("ADJUST", "2025-07-01", "20100", nil)
	only(y, "WAGES", 40650)
	s.grant(s.actor.subject, "tax_withholding_all", s.registration.Scope, "tax.correct", "", "taxOpening")
	opening.Opening.Origin += "-R2"
	opening.Opening.Months[0].Income = new(int64(810000))
	must(t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		_, e := op.Change(ctx, "opening", f.NewID(), tax.SourceCommand{Action: "correct", ID: opening.ID, Expected: opening.Revision, SourceValue: opening.SourceValue})
		return e
	}))
	only(z, "TAX", 40650)
	s.compareAll(t, in)
	// Remove one person entirely, preserving the other adoptions.
	path := "/api/v1/assignments/" + last.id
	old := last.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)
	last.b.call("POST", path+"/leave", planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "上月已离岗", "expectedSourceVersion": old["sourceVersion"]}, f.NewID(), 200)
	v.staff = slices.Delete(slices.Clone(v.staff), first+1, first+2)
	in = v.freeze()
	done, _ := v.finish331(in, v.step(in, nil, "start"))
	if done["calculated"] != float64(n-1) || done["incomplete"] != float64(0) || primary.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n+2 {
		t.Fatal("移出一人时改算了保留人员", done["calculated"], done["incomplete"])
	}
	for p, row := range s.cards332(in["revision"].(string), false) {
		if p == last.sample.person || row["outcome"].(planBody)["attempt"] != attempts[p] {
			t.Fatal("移出后人员或原件错误")
		}
	}
	if primary.f.scalar("SELECT count(*) FROM payroll.group_adoption WHERE revision=$1", initial) != n {
		t.Fatal("移出后覆盖原版")
	}
	s.compareAll(t, in)
	y.b.call("POST", "/api/v1/worktime/assignments/"+y.id+"/absence?month=2025-07", planBody{"days": 1, "dates": []string{"2025-07-15"}}, f.NewID(), 200)
	only(y, "TIME", -1)

	// The full regular-net check must not attest to a roster containing
	// a trial-only payment. The earlier full checks used complete inputs.
	blocked := s.impact(in, 0)
	delete(blocked, "action")
	s.actor.call("POST", groupComparison332, blocked, f.NewID(), 409)
	if primary.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n+3 || primary.f.scalar("SELECT count(*) FROM payroll.sealed_result") != 0 {
		t.Fatal("待补后重复写入或产生正式工资")
	}
}
