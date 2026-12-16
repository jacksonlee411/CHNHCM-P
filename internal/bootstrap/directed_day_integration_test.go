//go:build integration

package bootstrap_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestDirectedSalaryDepartmentDay(t *testing.T) {
	x := setupDatedAssignment(t, "2026-01-01", "旧授权归属日")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	j := x.hire["assignment"].(string)
	server, e := url.Parse(f.server.URL)
	must(t, e)
	c := a.Credentials{Token: m.clerk.client.Jar.Cookies(server)[0].Value}
	store := f.runtime.Management.(*accessdb.Store)
	var today string
	must(t, m.admin.QueryRow(m.ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today))
	day, e := time.ParseInLocation(time.DateOnly, today, foundation.Shanghai)
	must(t, e)
	term := a.QueryTerm{Person: x.person, Employer: x.entity, Assignment: j, Department: x.dep, CurrentDepartment: x.dep, CurrentDay: today}
	assess := func(fact a.QueryTerm, op string, want, delivered bool) {
		t.Helper()
		tx, e := store.Pool.Begin(m.ctx)
		must(t, e)
		defer tx.Rollback(m.ctx)
		g, e := store.Guard(m.ctx, tx, c)
		must(t, e)
		ctx := dbtx.With(g.Bind(m.ctx), tx)
		rights, e := store.BasePayRights(ctx, m.account, fact)
		must(t, e)
		if got := rights.CanRead(op); got != want {
			t.Fatalf("salary %s initial: %v, want %v", op, got, want)
		}
		if got := g.ValidateUse() == nil; got != delivered {
			t.Fatalf("salary %s delivery: %v, want %v", op, got, delivered)
		}
	}
	role := m.role("basepay.history", "assignment_population", m.instance)
	scope := &a.PayScope{PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}, Departments: []a.ScopeValue{{ID: x.dep}}}
	staff := staffing307{t, f, x.h.b}
	grade := staff.create("grade", "P5", "")["id"].(string)
	for _, limited := range []bool{false, true} {
		if limited {
			scope.Grades = []a.ScopeValue{{ID: grade}}
			term.CurrentGrade = grade
		}
		grant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)["target"].(string)
		for _, op := range []string{"read", "history"} {
			term.DirectedOnly = false
			assess(term, op, true, true)
			term.DirectedOnly = true
			assess(term, op, false, true)
			if limited {
				noGrade := term
				noGrade.CurrentGrade = ""
				assess(noGrade, op, false, true)
			}
		}
		m.revoke(grant)
	}
	term.CurrentGrade = ""
	// Direct imports have no database field minimum. A short grant must
	// neither stand on its own nor substitute for a dated permission.
	_, e = m.admin.Exec(m.ctx, `SELECT access.import_query_grant($1,$2,$3,'migration','basepay.read',ARRAY['awardHistory'],NULL,NULL,NULL,$4,NULL,false,NULL,NULL,NULL)`, m.instance, m.account, foundation.NewID(), j)
	must(t, e)
	assess(term, "read", false, true)
	// Old direct grants can constrain a department. A direct denial cannot
	// legally be persisted. Invalid commands must roll back all three versions.
	for _, v := range []struct {
		op         string
		fields     []string
		assignment any
	}{
		{"basepay.read", []string{"amount"}, j}, {"basepay.history", []string{"amount", "awardHistory"}, j},
		{"employment.read", []string{"arrangement", "basis"}, nil},
	} {
		id := foundation.NewID()
		importGrant := func(deny bool) error {
			_, err := m.admin.Exec(m.ctx, `SELECT access.import_query_grant($1,$2,$3,'migration',$4,$5,ARRAY[$6::uuid],$7,$8,$9,NULL,$10,NULL,NULL,NULL)`, m.instance, m.account, id, v.op, v.fields, x.person, x.entity, x.dep, v.assignment, deny)
			return err
		}
		var pg *pgconn.PgError
		if err := importGrant(true); !errors.As(err, &pg) || pg.Code != "23514" {
			t.Fatalf("illegal %s denial: %v", v.op, err)
		}
		if m.scalar("SELECT count(*) FROM access.policy_version WHERE version_id=$1", id) != 0 {
			t.Fatal("left partial versions")
		}
		must(t, importGrant(false))
		t.Logf("import %s=%s", v.op, id)
	}
	yesterday := term
	yesterday.CurrentDay = day.AddDate(0, 0, -1).Format(time.DateOnly)
	missing := term
	missing.CurrentDay = ""
	for _, op := range []string{"read", "history"} {
		assess(term, op, true, true)
		assess(yesterday, op, true, false)
		assess(missing, op, false, true)
	}
	checkEmployment := func(fact a.QueryTerm, current, want, delivered bool) {
		t.Helper()
		tx, e := store.Pool.Begin(m.ctx)
		must(t, e)
		defer tx.Rollback(m.ctx)
		g, e := store.Guard(m.ctx, tx, c)
		must(t, e)
		fact.DepartmentIsCurrent = current
		ok, e := store.EmploymentQuery(dbtx.With(g.Bind(m.ctx), tx), tx, m.account, "read", fact, false, "arrangement", "basis")
		must(t, e)
		if ok != want || (g.ValidateUse() == nil) != delivered {
			t.Fatalf("employment day %q current=%t initial=%t, want %t, delivery want %t", fact.CurrentDay, current, ok, want, delivered)
		}
	}
	checkEmployment(term, true, true, true)
	checkEmployment(yesterday, true, true, false)
	checkEmployment(yesterday, false, true, true)
	checkEmployment(missing, true, false, true)
	checkEmployment(missing, false, true, true)
	other := term
	other.CurrentDepartment = foundation.NewID()
	checkEmployment(other, true, false, true)
	checkEmployment(other, false, true, true)
	noTerm := term
	noTerm.Assignment = ""
	checkEmployment(noTerm, true, false, true)
	independent := m.grant(m.role("basepay", "person", x.person), j, "duty", nil)
	assess(yesterday, "read", true, true)
	assess(yesterday, "history", true, false)
	m.revoke(independent)
	assess(yesterday, "read", true, false)
	_, e = m.admin.Exec(m.ctx, `SELECT access.import_query_grant($1,$2,$3,'migration','basepay.history',ARRAY['amount'],NULL,NULL,NULL,$4,NULL,false,NULL,NULL,NULL)`, m.instance, m.account, foundation.NewID(), j)
	must(t, e)
	assess(yesterday, "history", true, true)
}
