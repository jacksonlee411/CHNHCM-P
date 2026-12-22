//go:build integration

package bootstrap_test

import (
	"net/url"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// The fixture owns the existing job. The clerk receives no development
// duties. All grants, including the original term read, use management HTTP.
func TestAdditionalJobAccess139(t *testing.T) {
	x := setupDatedAssignment(t, "2026-01-01", "按职务兼岗")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	j := x.hire["assignment"].(string)
	d2 := x.h.b.call("POST", "/api/v1/departments", departmentCreateBody("ADD-D2", x.bu), foundation.NewID(), 201)["departmentId"].(string)
	other := x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "按职务兼岗"}, "", 200)["id"].(string)
	m.grant(m.role("directory", "person", x.person), x.person, "duty", nil)
	read := m.grant(m.role("employment", "person", x.person), j, "duty", nil)
	role := func(action, department string) a.ManagementCommand {
		fields := "basis arrangement"
		if action == a.AdditionalJob {
			fields += " job department"
		}
		return firstRole(a.Definition{TargetKind: a.AdditionalJobScope, HirePersonID: x.person, HireEmployerID: x.entity, HireDepartmentID: department}, action, fields, "")
	}
	bad := role(a.AdditionalJob, x.dep)
	bad.NewFields.Read = []string{"arrangement", "basis", "department"}
	m.cmd(m.root, bad, 400)
	bad = role(a.AdditionalJobTarget, x.dep)
	bad.NewScope.TargetKind = a.DirectHireScope
	m.cmd(m.root, bad, 400)
	bad = role(a.AdditionalJob, x.dep)
	bad.NewScope.HireEmployerID = x.dep
	m.cmd(m.root, bad, 403)
	server, e := url.Parse(f.server.URL)
	must(t, e)
	cred := a.Credentials{Token: m.clerk.client.Jar.Cookies(server)[0].Value}
	store := f.runtime.Management.(*accessdb.Store)
	check := func(source, target, proposal, canRead bool) {
		t.Helper()
		must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, err := store.Guard(f.ctx, tx, cred)
			if err != nil {
				return err
			}
			ctx := g.Bind(f.ctx)
			id := g.Principal().ID
			for _, v := range []struct {
				action, p, employer, d string
				candidate, want        bool
			}{
				{a.AdditionalJob, x.person, x.entity, x.dep, false, source},
				{a.AdditionalJob, x.person, x.entity, d2, false, target},
				{a.AdditionalJobTarget, x.person, x.entity, d2, false, proposal},
				{a.AdditionalJobTarget, x.person, x.entity, x.dep, false, false},
				{a.AdditionalJob, x.person, x.entity, x.dep, true, false},
				{a.AdditionalJob, x.person, x.entity, "", false, false},
				{a.AdditionalJob, other, x.entity, x.dep, false, false},
				{a.AdditionalJob, x.person, x.bu, x.dep, false, false},
				{a.DirectHire, x.person, x.entity, x.dep, false, false},
				{"assignment.add", x.person, x.entity, x.dep, false, false},
				{"employment.parallel", x.person, x.entity, x.dep, false, false},
			} {
				ok, err := store.EmploymentAllowed(ctx, tx, id, v.action, v.p, v.employer, v.d, v.candidate)
				if err != nil {
					return err
				}
				if ok != v.want {
					t.Fatalf("wrong employment decision %+v: %v", v, ok)
				}
			}
			if ok, err := store.EmploymentAllowed(ctx, tx, id, a.AdditionalJob, x.person, x.entity, x.dep, false, "amount"); ok || err != nil {
				t.Fatalf("extra field %v %v", ok, err)
			}
			if ok, err := store.EmploymentAllowed(f.ctx, tx, id, a.AdditionalJob, x.person, x.entity, x.dep, false); ok || err == nil {
				t.Fatal("not bound")
			}
			for term, want := range map[string]bool{j: canRead, "": false, foundation.NewID(): false} {
				ok, err := store.EmploymentQuery(ctx, tx, id, "read", a.QueryTerm{Assignment: term, Person: x.person, Employer: x.entity, Department: x.dep}, false)
				if err != nil || ok != want {
					t.Fatalf("term read %s got %v %v", term, ok, err)
				}
			}
			for _, grant := range g.Grants() {
				if grant.ScopeKind == a.AdditionalJobScope {
					t.Fatal("leaked special grant")
				}
			}
			return g.ValidateUse()
		}))
	}
	check(false, false, false, true)
	source := firstIssue(m.managementFixture, m.account, role(a.AdditionalJob, x.dep), nil)
	check(true, false, false, true)
	target := firstIssue(m.managementFixture, m.account, role(a.AdditionalJob, d2), nil)
	duplicate := firstIssue(m.managementFixture, m.account, role(a.AdditionalJob, x.dep), nil)
	previewCoverage326(t, m.managementFixture, m.account, duplicate, true, "按职务兼岗")
	firstRevoke(m.managementFixture, m.account, duplicate)
	previewCoverage326(t, m.managementFixture, m.account, source, false, "按职务兼岗")
	check(true, true, false, true)
	proposal := firstIssue(m.managementFixture, m.account, role(a.AdditionalJobTarget, d2), nil)
	check(true, true, true, true)
	checkHireBinding(t, m, store, cred, source, x, a.AdditionalJob, x.person)
	var key string
	must(t, f.admin.QueryRow(f.ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", f.instance, source).Scan(&key))
	change := role(a.AdditionalJobTarget, x.dep)
	change.Version.DefinitionID, change.Version.EffectiveOn, change.Revision = key, "2099-01-01", 1
	m.cmd(m.root, change, 400)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: key, Source: "duty"}, 409)
	m.revoke(read)
	check(true, true, true, false)
	checkJobRevocation(t, m, store, cred, server, proposal, x, d2)
	check(true, true, false, false)
	firstRevoke(m.managementFixture, m.account, target)
	firstRevoke(m.managementFixture, m.account, source)
	check(false, false, false, false)
	m.cmd(m.root, change, 400)
	until := time.Now().Add(time.Hour)
	for _, id := range []string{source, proposal} {
		must(t, f.admin.QueryRow(f.ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", f.instance, id).Scan(&key))
		before := m.scalar("SELECT count(*) FROM access.grant_assignment")
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: key, ConfigID: key, Source: "proxy", Until: &until}, 403)
		if m.scalar("SELECT count(*) FROM access.grant_assignment") != before {
			t.Fatal("issued proxy")
		}
	}
	check(false, false, false, false)
	t.Logf("original term=%s source=%s target=%s proposal=%s", j, source, target, proposal)
}

func checkJobRevocation(t *testing.T, m *queryManager, svc *accessdb.Store, c a.Credentials, u *url.URL, evaluate string, x assignmentFixture, department string) {
	t.Helper()
	allowed := func(g a.Guard, tx pgx.Tx) (bool, error) {
		return svc.EmploymentAllowed(g.Bind(m.ctx), tx, m.account, a.AdditionalJobTarget, x.person, x.entity, department, false)
	}
	// The first transaction has acted. Queue a real revocation and then
	// a second transaction using the same stale page. Explicitly observe both
	// waits, so a delayed goroutine cannot make a sequential test pass.
	actor, e := svc.Pool.Begin(m.ctx)
	must(t, e)
	defer actor.Rollback(m.ctx)
	guard, e := svc.Guard(m.ctx, actor, c)
	must(t, e)
	before, e := allowed(guard, actor)
	must(t, e)
	if !before {
		t.Fatal("initial proposed department denied")
	}
	var pid int
	must(t, actor.QueryRow(m.ctx, "SELECT pg_backend_pid()").Scan(&pid))
	// A waiting FOR UPDATE is not an acquired exclusive lock. Hold the
	// assignment until the revoker has actually acquired the subject lock.
	barrier, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer barrier.Rollback(m.ctx)
	var fence int
	must(t, barrier.QueryRow(m.ctx, "SELECT pg_backend_pid() FROM access.grant_assignment WHERE instance_id=$1 AND grant_id=$2 FOR UPDATE", m.instance, evaluate).Scan(&fence))
	release := make(chan error, 1)
	go func() {
		_, e := svc.Manage(m.ctx, a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}, a.ManagementCommand{Instance: m.instance, Request: foundation.NewID(), Operation: "grant.revoke", Subject: m.account, ID: evaluate, Revision: 1})
		release <- e
	}()
	waiting := func(blocker int) int {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for time.Now().Before(until) {
			if p := m.scalar("SELECT coalesce(max(pid),0) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", blocker); p > 0 {
				return p
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("expected blocked transaction missing")
		return 0
	}
	revoker := waiting(pid)
	must(t, guard.ValidateUse())
	must(t, actor.Commit(m.ctx))
	if waiting(fence) != revoker {
		t.Fatal("unexpected revocation waiter")
	}
	type result struct {
		decision bool
		err      error
	}
	second := make(chan result, 1)
	go func() {
		tx, e := svc.Pool.Begin(m.ctx)
		if e != nil {
			second <- result{err: e}
			return
		}
		defer tx.Rollback(m.ctx)
		g, e := svc.Guard(m.ctx, tx, c)
		if e != nil {
			second <- result{err: e}
			return
		}
		after, e := allowed(g, tx)
		second <- result{after, e}
	}()
	waiting(revoker)
	must(t, barrier.Rollback(m.ctx))
	must(t, <-release)
	after := <-second
	must(t, after.err)
	if after.decision {
		t.Fatal("queued stale action survived revocation")
	}

	t.Logf("two observed waits for revocation of proposed target %s", evaluate)
}

// Only this rollback-only transaction damages the synthetic database.
func checkHireBinding(t *testing.T, m *queryManager, svc *accessdb.Store, c a.Credentials, source string, x assignmentFixture, action, person string) {
	t.Helper()
	for _, duplicate := range []bool{false, true} {
		damaged, e := m.admin.Begin(m.ctx)
		must(t, e)
		defer damaged.Rollback(m.ctx)
		if duplicate {
			_, e = damaged.Exec(m.ctx, "ALTER TABLE access.direct_hire_scope DROP CONSTRAINT direct_hire_scope_pkey")
			must(t, e)
			_, e = damaged.Exec(m.ctx, `INSERT INTO access.direct_hire_scope(instance_id,version_id,person_id,employer_id,department_id)
    SELECT instance_id,version_id,person_id,employer_id,department_id FROM access.direct_hire_scope
    WHERE instance_id=$1 AND version_id=(SELECT scope_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1)`, m.instance, source)
		} else {
			_, e = damaged.Exec(m.ctx, "ALTER TABLE access.direct_hire_scope DISABLE TRIGGER immutable_direct_hire")
			must(t, e)
			_, e = damaged.Exec(m.ctx, `DELETE FROM access.direct_hire_scope WHERE instance_id=$1 AND version_id=(SELECT scope_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1)`, m.instance, source)
		}
		must(t, e)
		g, e := svc.Guard(m.ctx, damaged, c)
		must(t, e)
		ok, e := svc.EmploymentAllowed(g.Bind(m.ctx), damaged, m.account, action, person, x.entity, x.dep, false)
		must(t, e)
		if ok {
			t.Fatal("damaged scope authorized")
		}
		must(t, damaged.Rollback(m.ctx))
	}
}
