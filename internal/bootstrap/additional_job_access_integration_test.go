//go:build integration

package bootstrap_test

import (
	"net/url"
	"testing"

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
	check(true, true, false, true)
	proposal := firstIssue(m.managementFixture, m.account, role(a.AdditionalJobTarget, d2), nil)
	check(true, true, true, true)
	var key string
	must(t, f.admin.QueryRow(f.ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", f.instance, source).Scan(&key))
	change := role(a.AdditionalJobTarget, x.dep)
	change.Version.DefinitionID, change.Version.EffectiveOn, change.Revision = key, "2099-01-01", 1
	m.cmd(m.root, change, 400)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: key, Source: "duty"}, 409)
	m.revoke(read)
	check(true, true, true, false)
	firstRevoke(m.managementFixture, m.account, proposal)
	check(true, true, false, false)
	firstRevoke(m.managementFixture, m.account, target)
	firstRevoke(m.managementFixture, m.account, source)
	check(false, false, false, false)
	m.cmd(m.root, change, 400)
	t.Logf("original term=%s source=%s target=%s proposal=%s", j, source, target, proposal)
}
