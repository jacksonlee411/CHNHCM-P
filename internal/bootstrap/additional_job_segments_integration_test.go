//go:build integration

package bootstrap_test

import (
	"maps"
	"net/url"

	"testing"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The configuration actor keeps the original full route. The ordinary
// actor receives each scoped decision from the management API.
func TestAdditionalJobChannelsAndSegments(t *testing.T) {
	type M = planBody
	const first = "2026-07-01"
	const last = "2026-08-31"
	id := foundation.NewID
	x := setupDatedAssignment(t, "2026-01-01", "合成兼岗双权限")
	db, b := x.h.f, x.h.b
	posts := db.runtime.Hires.(*staffdb.Store)
	var enterprise string
	must(t, db.admin.QueryRow(db.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", db.instance).Scan(&enterprise))
	source := x.hire["assignment"].(string)
	path := "/api/v1/assignments/" + source
	head := func(j, day string) any {
		return b.call("GET", "/api/v1/assignments/"+j+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	dept := func(code string) string {
		return b.call("POST", "/api/v1/departments", departmentCreateBody(code, x.bu), id(), 201)["departmentId"].(string)
	}
	target, august, after := dept("AJ-D2"), dept("AJ-D3"), dept("AJ-D4")
	s := staffing307{t, db, b}
	grade := s.create("grade", "P5", "")["id"].(string)
	s.correct("job", s.detail("job", x.job, ""), M{"gradeIds": []string{grade}}, nil, 200)
	s.add("grade", s.detail("grade", grade, ""), "ADD", "2026-08-01", M{"name": "P5 新称"}, 200)
	s.add("job", s.detail("job", x.job, ""), "ADD", "2026-08-15", M{"name": "职务新称"}, 200)
	const policies = "/api/v1/assignment-policies"
	version := func() any { return b.call("GET", policies, nil, "", 200)["version"] }
	jobRule := id()
	for _, purpose := range []string{"secondary", "transfer"} {
		row := id()
		if purpose == "secondary" {
			row = jobRule
		}
		b.call("POST", policies, M{"expectedVersion": version(), "row": M{"id": row, "category": "Employee", "purpose": purpose, "mode": "JobOnly", "from": first}}, id(), 200)
	}
	positionRule := id()
	b.call("POST", policies, M{"expectedVersion": version(), "insertAfter": jobRule, "row": M{"id": positionRule, "category": "Employee", "purpose": "secondary", "mode": "PositionCounted", "from": "2026-10-01"}}, id(), 200)
	transfer := func(j, day, d string) {
		t.Helper()
		b.call("POST", "/api/v1/assignments/"+j+"/transfers", M{"businessDate": day, "expectedSourceVersion": head(j, day), "department": d, "job": x.job, "notice": "合成部门变更"}, id(), 200)
	}
	transfer(source, "2026-08-01", august)
	transfer(source, "2026-09-01", after)
	qm := newQueryManager(db, x.bu)
	clerk := qm.clerk
	// The legacy employment permissions only exist on development accounts.
	// Reproduce those rights on a separate, managed principal in this isolated test.
	mixedID := qm.create("secondary-both", x.bu, qm.password)
	must(t, pgx.BeginFunc(db.ctx, db.admin, func(tx pgx.Tx) error {
		return accessdb.InitializeEmployment(db.ctx, tx, db.instance, mixedID)
	}))
	mixed := db.login("secondary-both", qm.password)
	ent := a.Definition{TargetKind: "enterprise", TargetID: qm.enterprise}
	for _, role := range []struct{ action, fields string }{
		{"department.read department.history.read", "code name managementBuId effectiveDate operationType operationReason status"},
		{"legalentity.read legalentity.history.read", "name code countryRegionId subjectType status effectiveDate operationType"},
		{"job.read job.history.read", "code name jobFunctionId jobFamilyId effectiveDate status gradeIds"},
		{"grade.read grade.history.read", "name code status effectiveDate"},
		{"assignmentpolicy.check", "rule"}, {"legalpurpose.check", "rule"},
	} {
		for _, holder := range []string{qm.account, mixedID} {
			firstIssue(qm.managementFixture, holder, firstRole(ent, role.action, role.fields, ""), nil)
		}
	}
	qm.grant(qm.role("directory", "person", x.person), x.person, "duty", nil)
	read := qm.role("employment", "person", x.person)
	anchor := qm.grant(read, source, "duty", nil)
	permit := func(action, d string) string {
		fields := "basis arrangement"
		if action == a.AdditionalJob {
			fields += " job department"
		}
		scope := a.Definition{TargetKind: a.AdditionalJobScope, HirePersonID: x.person, HireEmployerID: x.entity, HireDepartmentID: d}
		return firstIssue(qm.managementFixture, qm.account, firstRole(scope, action, fields, ""), nil)
	}
	mode := func(from, until string, code int) M {
		t.Helper()
		return clerk.call("POST", path+"/additional-arrangement", M{"from": from, "lastDay": until, "parallel": false}, "", code)
	}
	input := M{"expectedSourceVersion": head(source, first), "from": first, "lastDay": last, "parallel": false, "job": x.job, "department": target, "grade": grade, "notice": "合成兼岗"}
	post := func(key string, body M, status int) M {
		t.Helper()
		return clerk.call("POST", path+"/additional-assignments", body, key, status)
	}
	legacy := func(key string, body M, status int) M {
		return b.call("POST", path+"/additional-assignments", body, key, status)
	}
	old := maps.Clone(input)
	old["lastDay"] = "2026-08-07"
	delete(old, "grade")
	oldKey := id()
	accepted := legacy(oldKey, old, 200)
	both := func(key string, body M, code int) M {
		t.Helper()
		return mixed.call("POST", path+"/additional-assignments", body, key, code)
	}
	prior := id()
	if got := both(prior, old, 200); got["assignment"] != accepted["assignment"] {
		t.Fatal(got)
	}
	// The legacy actor has a dedicated grant only for the second segment.
	reverse := firstIssue(qm.managementFixture, mixedID, firstRole(a.Definition{TargetKind: a.AdditionalJobScope, HirePersonID: x.person, HireEmployerID: x.entity, HireDepartmentID: august}, a.AdditionalJob, "basis arrangement job department", ""), nil)
	if got := both(prior, old, 200); got["assignment"] != accepted["assignment"] {
		t.Fatal(got)
	}
	both(id(), old, 403)
	both(id(), input, 403)
	mixed.call("POST", path+"/additional-arrangement", M{"from": first, "lastDay": last, "parallel": false}, "", 403)
	firstRevoke(qm.managementFixture, mixedID, reverse)
	if got := both(id(), old, 200); got["assignment"] != accepted["assignment"] {
		t.Fatal(got)
	}
	original := permit(a.AdditionalJob, x.dep)
	targetGrant := permit(a.AdditionalJob, target)
	permit(a.AdditionalJob, after)
	proposal := permit(a.AdditionalJobTarget, target)
	mode(first, last, 403)
	post(id(), input, 403)
	late := permit(a.AdditionalJob, august)
	if got := mode(first, last, 200); got["gradeRequired"] != true {
		t.Fatal(got)
	}
	if got := legacy(oldKey, old, 200); got["assignment"] != accepted["assignment"] {
		t.Fatal(got)
	}
	mode(first, "2026-10-31", 403)
	mode("2026-10-01", "2026-10-31", 403)
	clerk.call("POST", path+"/additional-options", M{"kind": "department", "page": 1, "from": first, "lastDay": last, "position": id(), "parallel": false}, "", 403)
	qm.revoke(proposal)
	post(id(), input, 403)
	proposal = permit(a.AdditionalJobTarget, target)
	key := id()
	if saved := post(key, input, 200); saved["outcome"] != "accepted" || saved["assignment"] != nil {
		t.Fatal(saved)
	}
	var j2 string
	must(t, db.admin.QueryRow(db.ctx, "SELECT id FROM staffing.assignment WHERE instance_id=$1 AND person_id=$2 AND period=daterange($3::date,$4::date,'[)')", db.instance, x.person, first, "2026-09-01").Scan(&j2))
	resolve := func() M { return clerk.call("POST", "/api/v1/hires/submissions/"+key+"/resolve", nil, "", 200) }
	if got := resolve(); got["assignment"] != nil {
		t.Fatal(got)
	}
	realRead := qm.grant(read, j2, "duty", nil)
	saved := resolve()
	if saved["assignment"] != j2 || saved["revision"] == nil {
		t.Fatal(saved)
	}
	for _, need := range []struct{ grant, action, department string }{
		{proposal, a.AdditionalJobTarget, target}, {targetGrant, a.AdditionalJob, target}, {late, a.AdditionalJob, august}, {original, a.AdditionalJob, x.dep}, {anchor, "read", ""},
	} {
		qm.revoke(need.grant)
		post(key, input, 403)
		if got := resolve(); got["assignment"] != j2 {
			t.Fatal(got)
		}
		if need.action == "read" {
			qm.grant(read, source, "duty", nil)
		} else {
			permit(need.action, need.department)
		}
		if got := post(key, input, 200); got["assignment"] != j2 {
			t.Fatal(got)
		}
	}
	qm.revoke(realRead)
	if got := resolve(); got["assignment"] != nil {
		t.Fatal(got)
	}
	qm.grant(read, j2, "duty", nil)
	server, err := url.Parse(db.server.URL)
	must(t, err)
	cred := a.Credentials{Token: clerk.client.Jar.Cookies(server)[0].Value}
	initial, mid, newJob := "", "", ""
	must(t, pgx.BeginFunc(db.ctx, posts.Pool, func(tx pgx.Tx) error {
		g, e := posts.Guard(db.ctx, tx, cred)
		if e != nil {
			return e
		}
		ctx := dbtx.With(g.Bind(db.ctx), tx)
		for _, want := range []struct{ date, start, next string }{{"2026-07-31", first, "2026-08-01"}, {"2026-08-01", "2026-08-01", "2026-08-15"}, {"2026-08-14", "2026-08-01", "2026-08-15"}, {last, "2026-08-15", "2026-09-01"}} {
			fact, e := posts.PayAssignment(ctx, enterprise, qm.account, j2, want.date, "2026-09-01", false)
			if e != nil {
				return e
			}
			if fact.Grade != grade || fact.Job != x.job || fact.Department != target || fact.SegmentFrom != want.start || fact.NextChange != want.next || fact.JobRevision == "" || fact.GradeAdoption == "" {
				t.Fatal(want, fact)
			}
			switch want.date {
			case "2026-07-31":
				initial, newJob = fact.GradeAdoption, fact.JobRevision
			case "2026-08-01":
				mid = fact.GradeAdoption
				if mid == initial || newJob != fact.JobRevision {
					t.Fatal(fact)
				}
			case "2026-08-14":
				if mid != fact.GradeAdoption || newJob != fact.JobRevision {
					t.Fatal(fact)
				}
			case last:
				if mid != fact.GradeAdoption || newJob == fact.JobRevision {
					t.Fatal(fact)
				}
				newJob = fact.JobRevision
			}
		}
		return g.ValidateUse()
	}))
	transfer(j2, "2026-08-20", after)
	for _, ref := range []string{key, id()} {
		if got := post(ref, input, 200); got["assignment"] != j2 || got["revision"] != saved["revision"] {
			t.Fatal(got)
		}
	}
	// The mixed subject already holds the legacy permissions. Supply both
	// dedicated scopes for every applicable original segment and the target.

	joint := *qm
	joint.account = mixedID
	joint.grant(qm.role("directory", "person", x.person), x.person, "duty", nil)
	joint.grant(read, source, "duty", nil)
	joint.grant(read, j2, "duty", nil)
	for _, dep := range []string{x.dep, august, target} {
		scope := a.Definition{TargetKind: a.AdditionalJobScope, HirePersonID: x.person, HireEmployerID: x.entity, HireDepartmentID: dep}
		firstIssue(qm.managementFixture, mixedID, firstRole(scope, a.AdditionalJob, "basis arrangement job department", ""), nil)
		if dep == target {
			firstIssue(qm.managementFixture, mixedID, firstRole(scope, a.AdditionalJobTarget, "basis arrangement", ""), nil)
		}
	}
	if got := both(id(), input, 200); got["assignment"] != j2 {
		t.Fatal("双持未按专权复用既有安排")
	}
	x.raceAdditionalPolicy327(a.Credentials{Token: mixed.client.Jar.Cookies(server)[0].Value}, source, j2, enterprise, positionRule, input)
	if got := both(prior, old, 200); got["assignment"] != accepted["assignment"] {
		t.Fatal("制度变更后旧号跨渠道")
	}
	x.measureAdditional327(cred, source, input["expectedSourceVersion"].(string), august, permit)
	t.Logf("instance=%s primary=%s secondary=%s old=%s key=%s grade=%s/%s job=%s", db.instance, source, j2, oldKey, key, initial, mid, newJob)
}
