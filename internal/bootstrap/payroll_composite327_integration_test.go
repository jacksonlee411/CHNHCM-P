//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type compositeRoster327 struct {
	hiddenRoster327
	broken []string
}

func (s *compositeRoster327) PayPopulation(ctx context.Context, ids []string, span f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	next, entries, err := s.hiddenRoster327.PayPopulation(ctx, ids, span, today)
	for i, v := range entries {
		if v.Err != nil {
			var fault *f.Fault
			if errors.As(v.Err, &fault) {
				s.broken = append(s.broken, ids[i]+"/"+fault.Code)
			} else {
				s.broken = append(s.broken, "unknown")
			}
		}
	}
	return next, entries, err
}

// A missing name and an incomplete roster can have the same public
// response. Count actual name and path reads and check the source fault.
func TestPayrollComposite327(t *testing.T) {
	for _, nameFirst := range []bool{true, false} {
		label := "上级在先"
		if nameFirst {
			label = "姓名在先"
		}
		t.Run(label, func(t *testing.T) {
			root := jointPayrollNamed(t, "合成人员0000")
			people := []*payrollCase{root, root.hire326(1)}
			sort326(people)
			x, y := people[0], people[1]
			if !nameFirst {
				x, y = y, x
			}
			db := x.f
			deps := x.departments326()
			x.moveTo326([]*payrollCase{y}, deps[2], "2025-04-01")
			group := x.group326("BOTH327")
			for _, c := range people {
				c.membership(group, may326, "五月工资", "")
			}
			m := x.periodClerkFor("合成人员")
			m.issue326(m.payrollRole("工资查阅", "payroll.read"), group)
			m.issue326(m.payrollRole("累计查阅", "payroll.accumulator.read"), group)
			m.grantMatching(m.role("directory", "person", x.sample.person), x.sample.person, "duty", nil, "合成人员")
			role := m.role("employment", "assignment_population", m.instance)
			scope := &a.PayScope{Departments: []a.ScopeValue{{ID: deps[1], Children: true}}, PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}}
			issue := func() string {
				return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)["target"].(string)
			}
			assigned := issue()
			payer := x.sample.entity
			before := m.expectMay326(payer, 1, "", people...)
			if strings.Contains(before[0].(planBody)["label"].(string), "合成人员") != nameFirst || strings.Contains(before[1].(planBody)["label"].(string), "合成人员") == nameFirst {
				t.Fatal("甲缺应有姓名或乙误获姓名", before)
			}
			store := db.runtime.Payroll.(*paydb.Store)
			posts := store.BalancePosts
			roster := &compositeRoster327{hiddenRoster327: hiddenRoster327{posts, posts, posts.(st.StatutoryRoster), posts.(st.InactiveAssignments)}}
			store.BalancePosts = roster
			defer func() { store.BalancePosts = posts }()
			directory := store.CandidateDirectory
			defer func() { store.CandidateDirectory = directory }()
			var names []string
			store.CandidateDirectory = func(ctx context.Context, c f.Credentials) (person.CandidateName, error) {
				get, e := directory(ctx, c)
				if e != nil {
					return nil, e
				}
				return func(id string) (person.Summary, bool, error) { names = append(names, id); return get(id) }, nil
			}
			path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=1"
			check := func(label string, wantNames []string, wantEdges int, code, message string, broken ...string) {
				t.Helper()
				names = nil
				roster.broken = nil
				trace := new(trace326)
				stop := x.observe326(trace)
				defer stop()
				start := sessionTimes326(m.clerk)
				res := m.clerk.hiddenCall327("GET", path, nil, "")
				must(t, res.err)
				heads, segs := trace.timings["departmentHead"].statements, trace.timings["department"].statements
				t.Log(label, "姓名、头、段、首错、时长", names, heads, segs, res.status, res.body["code"], res.elapsed)
				if res.status != 503 || !reflect.DeepEqual(roster.broken, broken) || !reflect.DeepEqual(res.body, planBody{"code": code, "message": message}) || sessionTimes326(m.clerk) != start || !reflect.DeepEqual(names, wantNames) || heads != wantEdges || segs != wantEdges {
					t.Fatal("首错、撤页或活动不符", res.body, roster.broken)
				}
			}
			// Only break evidence in this disposable database after observing the
			// complete two-person response. No injected fact is used as a success.
			remove := func(query string, id string) {
				t.Helper()
				tag, err := db.admin.Exec(db.ctx, query, db.instance, id)
				must(t, err)
				if tag.RowsAffected() != 1 {
					t.Fatal("未恰好遮挡一件", tag)
				}
			}
			const verification = "M10_VERIFICATION"
			const message = "工资授权依据暂时无法核实"
			if !nameFirst {
				m.revoke(assigned)
				m.expectMay326(payer, 1, "", x)
			}
			remove(`DELETE FROM personnel.identity_payload n USING personnel.person p WHERE (n.instance_id,n.person_id,n.version)=(p.instance_id,p.person_id,p.head) AND p.instance_id=$1 AND p.person_id=$2`, x.sample.person)
			if !nameFirst {
				check("乙合法退出再查甲", []string{x.sample.person}, 0, verification, message)
				issue()
			}
			remove(`DELETE FROM organization.department_read_segment WHERE instance_id=$1 AND object_id=$2 AND span @> (now() AT TIME ZONE 'Asia/Shanghai')::date`, deps[1])
			if nameFirst {
				check("甲先", []string{x.sample.person}, 1, verification, message)
			} else {
				check("乙先", nil, 2, "M02_DEPENDENCY_UNAVAILABLE", "服务暂时不可用，请稍后重试")
			}
			tx, err := db.admin.Begin(db.ctx)
			must(t, err)
			defer tx.Rollback(db.ctx)
			_, err = tx.Exec(db.ctx, "ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact")
			must(t, err)
			tag, err := tx.Exec(db.ctx, `DELETE FROM staffing.assignment_segment s USING staffing.assignment_head h
   WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
   AND h.instance_id=$1 AND h.assignment_id=$2 AND s.period @> '2025-05-01'::date`, db.instance, y.id)
			must(t, err)
			if tag.RowsAffected() != 1 {
				t.Fatal("未遮挡乙五月发布", tag)
			}
			_, err = tx.Exec(db.ctx, "ALTER TABLE staffing.assignment_segment ENABLE TRIGGER immutable_fact")
			must(t, err)
			must(t, tx.Commit(db.ctx))
			check("乙缺发布", nil, 0, verification, message, y.sample.person+"/ASSIGNMENT_CHANGED")
		})
	}
}
