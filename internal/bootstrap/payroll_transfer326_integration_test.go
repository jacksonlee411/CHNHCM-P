//go:build integration

package bootstrap_test

import (
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"context"
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type regularTransfer326 struct {
	terminated  bool
	management  *managementFixture
	definitions map[string]p.BalanceDefinition
	side        *payrollCase
	firstLedger string
	checkJuly   func()
}

func TestRegularPayrollTransfer326(t *testing.T) {
	x := jointPayrollNamed(t, "甲换扣缴主体")
	change := &regularTransfer326{}
	runRegularEmployer(t, jointTransfer, x, change)
	if change.checkJuly == nil {
		t.Fatal("七月所得尚未确认")
	}
	change.checkJuly()
	const day = "2025-08-01"
	end := func(post, action string) planBody {
		path := "/api/v1/assignments/" + post
		version := x.b.call("GET", path+"?businessAt=2025-07-31", nil, "", 200)["sourceVersion"]
		return x.b.call("POST", path+action, planBody{"date": day, "meaning": "first-inactive", "notice": "七月任期届满", "expectedSourceVersion": version}, f.NewID(), 200)
	}
	end(change.side.id, "/end")
	left := end(x.id, "/leave")
	change.terminated = true
	change.checkJuly()
	next := *x
	next.sample.entity = x.sample.h.create("NET326", "CN", "legal_person")["id"].(string)
	path := "/api/v1/legal-entities/" + next.sample.entity + "/purposes"
	for _, role := range []string{"employer", "contribution", "withholding", "payroll"} {
		version := x.b.call("GET", path, nil, "", 200)["version"]
		x.b.call("POST", path, planBody{"expectedVersion": version, "row": planBody{"id": f.NewID(), "role": role, "kind": "declaration", "basis": "八月新单位独立声明", "from": "2024-01-01"}}, f.NewID(), 200)
	}
	next.sample.hire = x.b.call("POST", "/api/v1/hires", planBody{
		"person": x.sample.person, "employer": next.sample.entity, "department": x.sample.dep, "job": x.sample.job,
		"arrival": day, "notice": "八月新单位入职", "rehireOf": planBody{"action": left["action"], "revision": left["revision"]},
	}, f.NewID(), 200)
	next.id = next.sample.hire["assignment"].(string)
	if next.id == x.id || next.id == change.side.id {
		t.Fatal("沿用了旧任职")
	}
	next.term, next.pay = payrollAPI+"/assignments/"+next.id, "/api/v1/compensation/assignments/"+next.id+"/base-pay"
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, next.id)
	root := "/api/v1/assignments/" + next.id
	version := x.b.call("GET", root+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	x.b.call("POST", root+"/grade-records", planBody{"businessDate": day, "expectedSourceVersion": version, "grade": x.grade, "notice": "新单位初次任用"}, f.NewID(), 200)
	runRegularEmployer(t, jointTransfer, &next, change)
}

// The 413/414 controlled comparison holds the independent prior-year
// qualification fixed only at M12's source boundary. Real rehire does
// not qualify (checked first). Neither M04 nor the taxable months, M10
// census, source revisions, grants or any saved record are changed.
type priorYearSource326 interface {
	st.StatutorySources
	st.OriginalStatutorySources
	st.StatutoryVacancies
	st.StatutoryCandidates
}
type qualifiedComparison326 struct {
	priorYearSource326
	person, employer, post, source string
}

func (q qualifiedComparison326) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	rows, err := q.priorYearSource326.StatutoryPeriods(ctx, person, period)
	if err != nil || person != q.person || period.From < "2025-08-01" {
		return rows, err
	}
	rows = slices.Clone(rows)
	for i, p := range rows {
		if p.Person == person && p.Employer == q.employer && p.Assignment == q.post && p.Source == q.source && p.TermFrom == "2025-08-01" {
			rows[i].TermFrom = "2024-01-01"
		}
	}
	return rows, nil
}
