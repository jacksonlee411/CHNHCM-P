//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The relationship and its effective history are maintained through M04.
// M12 uses the statutory registry and actual declarations, with the controlled
// purpose and access ports of newContributionCase.
func TestContributionProbation327(t *testing.T) {
	c := newContributionCase(t)
	b := c.h.b
	v := c.people[0]
	path := "/api/v1/assignments/" + v.main
	type M = map[string]any
	state := func(day string) M { return b.call("GET", path+"?businessAt="+day, nil, "", 200) }
	write := func(action, day string) {
		key := f.NewID()
		body := M{"businessDate": day, "notice": "试用期间参保核对", "expectedSourceVersion": state(day)["sourceVersion"]}
		first := b.call("POST", path+"/"+action, body, key, 200)
		replay := b.call("POST", path+"/"+action, body, key, 200)
		if first["action"] == nil || first["action"] != replay["action"] || first["revision"] != replay["revision"] {
			t.Fatal("任职原号不一致", action)
		}
	}
	write("trial-start", "2025-07-01")
	write("confirm-employment", "2025-08-01")
	for _, day := range []string{"2025-07-01", "2025-07-31", "2025-08-01", "2025-08-31"} {
		status := "probation"
		if day >= "2025-08-01" {
			status = "confirmed"
		}
		if state(day)["probation"].(M)["status"] != status {
			t.Fatal(day, "试用或转正状态")
		}
	}
	c.run(func(ctx context.Context) error {
		spans, e := c.s.Posts.StatutoryPeriods(ctx, v.person, f.Period{From: "2025-07-01", Until: "2025-09-01"})
		if e != nil {
			return e
		}
		v.source = ""
		for _, p := range spans {
			if p.Assignment == v.main {
				if v.source != "" && v.source != p.Source {
					t.Fatal("原任职修订不唯一")
				}
				v.source = p.Source
			}
		}
		if v.source == "" {
			t.Fatal("缺少主岗")
		}
		return nil
	})
	c.setup(false)
	old := v.regs[0]
	if old.Enrollment.Kind != "pension" {
		t.Fatal("首项应为养老")
	}
	c.run(func(ctx context.Context) error {
		_, e := c.s.Maintain(ctx, c.g, "enrollment", p.SourceCommand{RequestID: f.NewID(), Action: "delete", ID: old.ID, Expected: old.Revision})
		return e
	})
	run := func(in p.DetermineRequest) (out p.ContributionView, err error) {
		err = c.tx(func(ctx context.Context) error { var e error; out, e = c.s.Determine(ctx, c.g, in); return e })
		return
	}
	keys := []string{f.NewID(), f.NewID()}
	request := func(j int) p.DetermineRequest {
		in := p.DetermineRequest{RequestID: keys[j], Assignment: v.main, Month: []string{"2025-07", "2025-08"}[j]}
		for _, r := range v.regs {
			in.Enrollments = append(in.Enrollments, r.Revision)
		}
		return in
	}
	before := c.counts()
	for j := range keys {
		out, e := run(request(j))
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Status != 409 || fault.Code != "CONTRIBUTION_CHANGED" || out.Revision != "" || before != c.counts() {
			t.Fatal("无养老登记仍核定", j, e)
		}
	}
	value := old.SourceValue
	detail := *value.Enrollment
	detail.IncomeSource = ""
	value.Enrollment = &detail
	v.regs[0] = c.save("enrollment", value, p.Source{})
	before = c.counts()
	for j := range keys {
		in := request(j)
		first, e := run(in)
		must(t, e)
		again, e := run(in)
		must(t, e)
		if first.Revision == "" || len(first.Items) != 5 || first.Revision != again.Revision || !reflect.DeepEqual(first.Items, again.Items) {
			t.Fatal("核定结果或重送异常")
		}
		found := false
		for _, row := range first.Items {
			if row.Kind != "pension" {
				continue
			}
			if found || row.Assignment != v.main || row.EnrollmentVersion != v.regs[0].Revision || row.BaseCents == nil || *row.BaseCents != 1000000 || row.EmployeeCents != 80000 || row.EmployerCents == nil || *row.EmployerCents != 160000 {
				t.Fatal("试用期间养老依据或金额错误", in.Month)
			}
			found = true
			t.Log(in.Month, "试用及转正养老基数、个人和单位", *row.BaseCents, row.EmployeeCents, *row.EmployerCents)
		}
		if !found {
			t.Fatal("缺养老")
		}
	}
	before[0] += 2
	before[1] += 10
	before[2] += 2
	if c.counts() != before {
		t.Fatal("两月核定之外有额外记账", before, c.counts())
	}
}
