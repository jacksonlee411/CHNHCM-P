//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessapp "chnhcm.local/chnhcm/internal/contexts/access/application"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	benefit "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestBenefitEnrollmentPersonAccess(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "福利参与授权基准")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	addPerson := func(name string) string {
		t.Helper()
		return x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": name}, "", 200)["id"].(string)
	}
	person := addPerson("按人参与范围内")
	other := addPerson("按人参与范围外")
	fields := []string{access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField}
	publish := func(label, kind, personID, action string, read, write []string) access.ManagementCommand {
		return access.ManagementCommand{Operation: "role.add",
			Version:   &access.Definition{Kind: "role", Name: label, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &access.Definition{Kind: "scope", Name: label + "范围", TargetKind: kind, TargetID: personID},
			NewFields: &access.Definition{Kind: "fields", Name: label + "字段", Read: read, Write: write}}
	}
	role := func(label, personID, action string, read, write []string) string {
		t.Helper()
		return m.cmd(m.root, publish(label, access.BenefitEnrollmentScope, personID, action, read, write), 200)["target"].(string)
	}
	read := role("实际参与人读", person, access.BenefitEnrollmentRead, fields, nil)
	otherRead := role("另一参与人读", other, access.BenefitEnrollmentRead, fields, nil)
	parallel := role("同人另一角色", person, access.BenefitEnrollmentRead, fields, nil)
	create := role("实际参与人创建", person, access.BenefitEnrollmentCreate, nil, fields)
	m.cmd(m.root, publish("缺期间的参与读", access.BenefitEnrollmentScope, person, access.BenefitEnrollmentRead, fields[:1], nil), 400)
	m.cmd(m.root, publish("普通人员范围", "person", person, access.BenefitEnrollmentRead, fields, nil), 400)
	m.cmd(m.root, publish("不存在的参与人", access.BenefitEnrollmentScope, foundation.NewID(), access.BenefitEnrollmentRead, fields, nil), 403)
	delegateID := m.create("enrollment-delegate", m.owner, m.password)
	delegate := f.login("enrollment-delegate", m.password)
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: delegateID, Limit: &access.ManagementLimit{
		Role: read, ConfigID: read, Owner: m.owner, Rights: []string{"assign", "policy", "role"},
	}}, 200)
	candidates := delegate.call("GET", "/api/v1/access/query-targets?role=benefit-enrollment-person-scope&q="+url.QueryEscape("按人参与"), nil, "", 200)
	if candidates["total"] != float64(1) || len(candidates["rows"].([]any)) != 1 {
		t.Fatalf("delegated scope returned the wrong candidate set: %v", candidates)
	}
	visible := candidates["rows"].([]any)[0].(planBody)
	number, hasNumber := visible["number"].(string)
	if len(visible) != 3 || visible["id"] != person || visible["name"] != "按人参与范围内" || !hasNumber || number == "" {
		t.Fatalf("candidate must contain only the actual person identity: %v", visible)
	}
	issue := func(id string) access.ManagementCommand {
		return access.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: id, ConfigID: id, Source: "duty"}
	}
	m.cmd(delegate, issue(otherRead), 403)
	m.cmd(delegate, issue(parallel), 403)
	readGrant := m.cmd(delegate, issue(read), 200)["target"].(string)
	secondRead := m.cmd(m.root, issue(parallel), 200)["target"].(string)
	writeGrant := m.cmd(m.root, issue(create), 200)["target"].(string)
	move := publish("已有角色不能换参与人", access.BenefitEnrollmentScope, other, access.BenefitEnrollmentRead, fields, nil)
	move.Version.DefinitionID, move.Version.EffectiveOn, move.Revision = read, "2099-01-01", 1
	m.cmd(m.root, move, 400)

	server, err := url.Parse(f.server.URL)
	must(t, err)
	cred := access.Credentials{Token: m.clerk.client.Jar.Cookies(server)[0].Value}
	store := f.runtime.Management.(*accessdb.Store)
	assertPeople := func(total int) {
		t.Helper()
		page, err := store.BenefitEnrollmentPeople(f.ctx, cred, "按人参与", 1)
		must(t, err)
		if page.Total != total || len(page.Rows) != total {
			t.Fatalf("people page: %+v; want %d", page, total)
		}
		if total > 0 && (page.Rows[0].ID != person || page.Rows[0].Name != "按人参与范围内" || page.Rows[0].Number == "") {
			t.Fatalf("unexpected participant identity: %+v", page.Rows)
		}
	}
	actual := access.BenefitEnrollmentPerson{InstanceID: f.instance, EnterpriseID: m.enterprise, PersonID: person}
	assertOptions := func(expected bool) {
		t.Helper()
		must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, err := store.Guard(f.ctx, tx, cred)
			if err != nil {
				return err
			}
			allowed, err := access.BenefitEnrollmentCreateOptionsAccess(g.Bind(f.ctx), g, actual, "2027-01-01")
			if err != nil {
				return err
			}
			if allowed != expected {
				t.Fatalf("options permission got %v; want %v", allowed, expected)
			}
			return g.ValidateUse()
		}))
	}
	assertPeople(1)
	t.Run("event-retention", func(t *testing.T) {
		path := "grants?subject=" + m.account + "&panel=events&record=" + readGrant
		events := viewMgmt(t, m.root, path).Events
		if len(events) != 1 || !strings.Contains(events[0].Summary, "按人参与范围内") {
			t.Fatal("未显示实际授予的参与人", events)
		}
		var code int
		var out planBody
		var failure error
		waitForPersonCutoff326(t, f, m.root.subject, person, func() {
			code, out, failure = m.root.response("GET", "/api/v1/access/"+path, nil, "")
		})
		must(t, failure)
		if code != 403 || out["events"] != nil {
			t.Error("等候中到期仍显示原授予记录", code)
		}
		events = viewMgmt(t, m.root, path).Events
		if len(events) != 1 || strings.Contains(events[0].Summary+events[0].After, "按人参与范围内") {
			t.Fatal("重取日志应保留授予事实并隐藏到期姓名")
		}
	})
	t.Run("participant-retention", func(t *testing.T) {
		var page access.BenefitEnrollmentPeoplePage
		var failure error
		waitForPersonCutoff326(t, f, m.account, person, func() {
			page, failure = store.BenefitEnrollmentPeople(f.ctx, cred, "按人参与", 1)
		})
		assertBenefitFailure(t, failure, "ACCESS_DENIED")
		if page.Total != 0 || len(page.Rows) != 0 {
			t.Fatal("到期人员仍计入福利参与人选")
		}
		assertPeople(0)
	})
	assertPeople(1)
	assertOptions(true)
	// Exercise the X03 ports with immutable facts from 00128. The E-owned
	// browser command and transport remain a separate joint acceptance case.
	source := benefitdb.Store{Instance: f.instance}
	option := foundation.NewID()
	f.exec("INSERT INTO benefits.plan_option(instance_id,id,name,period) VALUES($1,$2,$3,daterange('2027-04-01',NULL,'[)'))", f.instance, option, "按人授权合成选项")
	check := func(run func(context.Context, access.Guard)) {
		t.Helper()
		must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, err := store.Guard(f.ctx, tx, cred)
			if err != nil {
				return err
			}
			run(dbtx.With(g.Bind(f.ctx), tx), g)
			return g.ValidateUse()
		}))
	}
	first := benefitdb.EnrollmentCommand{Person: person, Option: option, Effective: foundation.Period{From: "2027-04-01"}}
	actor := benefitdb.CommandActor{Subject: m.account, Name: "合成参与经办", Request: foundation.NewID()}
	target := access.BenefitEnrollmentTarget{BenefitEnrollmentPerson: actual, OptionID: option, Effective: first.Effective}
	fact := func(row benefit.Enrollment, original bool) access.BenefitEnrollmentFact {
		p := actual
		p.PersonID = row.Person
		return access.BenefitEnrollmentFact{BenefitEnrollmentTarget: access.BenefitEnrollmentTarget{
			BenefitEnrollmentPerson: p, OptionID: row.Option, Effective: row.Effective},
			EnrollmentID: row.ID, Revision: row.Revision, BusinessAt: row.Effective.From, Original: original, Deleted: row.Deleted}
	}
	var saved, corrected benefit.Enrollment
	check(func(ctx context.Context, g access.Guard) {
		rows, err := source.CurrentEnrollments(ctx, person)
		must(t, err)
		decision, err := access.BenefitEnrollmentCreateAccess(ctx, g, target)
		must(t, err)
		if len(rows) != 0 || !decision.Allowed || !slices.Equal(decision.WriteFields, fields) {
			t.Fatalf("first enrollment: rows=%d decision=%+v", len(rows), decision)
		}
		outside := actual
		outside.PersonID = other
		entry, err := access.BenefitEnrollmentEntry(ctx, g, outside)
		must(t, err)
		if entry {
			t.Fatal("another person received a directory entry")
		}
		saved, err = source.ChangeEnrollment(ctx, actor, first)
		must(t, err)
	})
	correction := role("仅更正参与期间", person, access.BenefitEnrollmentCorrect, nil, fields[1:])
	m.cmd(m.root, issue(correction), 200)
	check(func(ctx context.Context, g access.Guard) {
		current := fact(saved, false)
		next := target
		next.Effective.Until = "2027-07-01"
		current.Proposed = &next
		d, err := access.BenefitEnrollmentAccess(ctx, g, access.BenefitEnrollmentCorrect, current, fields[1:])
		must(t, err)
		if !d.Allowed {
			t.Fatal("current enrollment correction denied")
		}
		amend := actor
		amend.Request = foundation.NewID()
		corrected, err = source.ChangeEnrollment(ctx, amend, benefitdb.EnrollmentCommand{
			Person: person, Option: option, Enrollment: saved.ID, Expected: saved.Revision, Effective: next.Effective})
		must(t, err)
		if corrected.Previous != saved.Revision || corrected.Revision == saved.Revision || corrected.ID != saved.ID {
			t.Fatalf("correction did not retain the original chain: %+v", corrected)
		}
	})
	assertOriginal := func(canRead, canRetry bool) {
		t.Helper()
		check(func(ctx context.Context, g access.Guard) {
			entry, err := access.BenefitEnrollmentEntry(ctx, g, actual)
			must(t, err)
			retry, err := access.BenefitEnrollmentCommandEntry(ctx, g, access.BenefitEnrollmentCreate, actual)
			must(t, err)
			allowed, err := access.BenefitEnrollmentAccess(ctx, g, access.BenefitEnrollmentRead, fact(saved, true), nil)
			must(t, err)
			if entry != canRead || allowed.Allowed != canRead || retry != canRetry ||
				!canRead && len(allowed.ReadFields) != 0 || canRead && !slices.Equal(allowed.ReadFields, fields) {
				t.Fatalf("original entry=%t read=%+v retry=%t, expected %t/%t", entry, allowed, retry, canRead, canRetry)
			}
			if entry {
				old, err := source.OriginalEnrollment(ctx, person, saved.ID, saved.Revision)
				must(t, err)
				if old.Revision != saved.Revision || old.Effective != first.Effective {
					t.Fatal("old bookmark did not resolve to original version")
				}
			}
			if retry {
				replayed, err := source.ChangeEnrollment(ctx, actor, first)
				must(t, err)
				d, err := access.BenefitEnrollmentAccess(ctx, g, access.BenefitEnrollmentRead, fact(replayed, true), nil)
				must(t, err)
				if !d.Allowed || replayed.ID != saved.ID || replayed.Revision != saved.Revision || replayed.Effective != first.Effective {
					t.Fatalf("old receipt did not return the actual first revision: %+v", replayed)
				}
			}
		})
		if f.scalar("SELECT count(*) FROM benefits.enrollment WHERE instance_id=$1 AND person_id=$2", f.instance, person) != 1 ||
			f.scalar("SELECT count(*) FROM benefits.enrollment_revision WHERE instance_id=$1 AND enrollment_id=$2", f.instance, saved.ID) != 2 ||
			f.scalar("SELECT count(*) FROM benefits.command_receipt WHERE instance_id=$1 AND subject_id=$2", f.instance, m.account) != 2 {
			t.Fatal("unexpected enrollment, revision or receipt count after retry")
		}
	}
	t.Logf("no assignment person=%s option=%s enrollment=%s first=%s corrected=%s request=%s", person, option, saved.ID, saved.Revision, corrected.Revision, actor.Request)
	assertOriginal(true, true)
	m.revoke(readGrant)
	assertPeople(1)
	assertOptions(true)
	m.revoke(writeGrant)
	assertPeople(1)
	assertOptions(false)
	assertOriginal(true, false)
	m.cmd(m.root, issue(create), 200)
	m.revoke(secondRead)
	assertPeople(0)
	assertOptions(false)
	assertOriginal(false, false)
	readBeforeExpiry := m.cmd(m.root, issue(parallel), 200)["target"].(string)
	assertPeople(1)
	assertOriginal(true, true)
	var configured access.Definition
	for _, d := range viewMgmt(t, m.root, "roles?object="+read).Versions {
		if d.ID == read {
			configured = d
		}
	}
	if configured.Scope == "" || configured.Fields == "" {
		t.Fatal("the issued role must expose its actual scope and field configuration to the manager")
	}
	reuse := access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", Name: "继续用真实参与人范围",
		Scope: configured.Scope, Fields: configured.Fields, EffectiveOn: "1900-01-01", Actions: []string{access.BenefitEnrollmentRead}}}
	m.cmd(m.root, reuse, 200)
	// Commit a retention change from a second connection after the manager
	// has read its directory. Neither action may save against a stale person.
	rootCred := access.Credentials{Token: m.root.client.Jar.Cookies(server)[0].Value, CSRF: m.root.csrf}
	for _, tc := range []struct {
		id  string
		cmd access.ManagementCommand
	}{
		{person, issue(read)},
		{other, access.ManagementCommand{Operation: "mandate.issue", Subject: delegateID, Limit: &access.ManagementLimit{
			Role: otherRead, ConfigID: otherRead, Owner: m.owner, Rights: []string{"assign"},
		}}},
	} {
		changed, protected := false, false
		policies := *store
		policies.GrantPeople = func(ctx context.Context, instance string, ids []string, search string, offset, limit int, protect bool) (access.QueryCandidates, error) {
			matches, e := store.GrantPeople(ctx, instance, ids, search, offset, limit, protect)
			if e == nil && !protect && !changed && slices.ContainsFunc(matches.Rows, func(p access.QueryCandidate) bool { return p.ID == tc.id }) {
				f.exec("UPDATE personnel.person SET ordinary_until=clock_timestamp()-interval '1 second' WHERE instance_id=$1 AND person_id=$2", f.instance, tc.id)
				changed = true
			}
			if protect && changed && slices.Equal(ids, []string{tc.id}) {
				protected = true
			}
			return matches, e
		}
		tc.cmd.Instance, tc.cmd.Request = f.instance, foundation.NewID()
		grants := f.scalar("SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", f.instance)
		mandates := f.scalar("SELECT count(*) FROM access.management_mandate WHERE instance_id=$1", f.instance)
		_, err := policies.Manage(f.ctx, rootCred, tc.cmd)
		assertBenefitFailure(t, err, "ACCESS_DENIED")
		if !changed || !protected || grants != f.scalar("SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", f.instance) ||
			mandates != f.scalar("SELECT count(*) FROM access.management_mandate WHERE instance_id=$1", f.instance) ||
			f.scalar("SELECT count(*) FROM access.management_receipt WHERE instance_id=$1 AND request_id=$2", f.instance, tc.cmd.Request) != 0 {
			t.Fatalf("%s did not revalidate the person and reject without writes", tc.cmd.Operation)
		}
	}
	records := f.scalar("SELECT count(*) FROM access.role_record WHERE instance_id=$1", f.instance)
	reuse.Request = foundation.NewID()
	m.cmd(m.root, reuse, 403)
	if got := f.scalar("SELECT count(*) FROM access.role_record WHERE instance_id=$1", f.instance); got != records {
		t.Fatalf("role published against an expired person: %d records, expected %d", got, records)
	}
	assertPeople(0)
	m.revoke(readBeforeExpiry)
	assertPeople(0)
	assertOptions(false)

	// The same M01 person holds two actual posts and two independent read
	// grants. Neither multiplicity can turn one participation into two.
	policy := x.h.b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	x.h.b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policy["version"],
		"row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": "2026-11-01"},
	}, foundation.NewID(), 200)
	main := x.hire["assignment"].(string)
	route := "/api/v1/assignments/" + main
	post := x.h.b.call("GET", route+"?businessAt=2026-11-15", nil, "", 200)
	side := x.h.b.call("POST", route+"/additional-assignments", planBody{
		"expectedSourceVersion": post["sourceVersion"], "from": "2026-11-15", "parallel": false,
		"job": x.job, "department": x.dep, "notice": "同人福利第二岗",
	}, foundation.NewID(), 200)["assignment"].(string)
	for _, id := range []string{main, side} {
		m.cmd(m.root, publish("任职不代人员", access.BenefitEnrollmentScope, id, access.BenefitEnrollmentRead, fields, nil), 403)
	}
	for _, label := range []string{"双岗参与读甲", "双岗参与读乙"} {
		m.cmd(m.root, issue(role(label, x.person, access.BenefitEnrollmentRead, fields, nil)), 200)
	}
	m.cmd(m.root, issue(role("双岗参与建", x.person, access.BenefitEnrollmentCreate, nil, fields)), 200)
	page, err := store.BenefitEnrollmentPeople(f.ctx, cred, "福利参与授权基准", 1)
	must(t, err)
	if page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].ID != x.person {
		t.Fatalf("same person on two posts must occur once: %+v", page)
	}
	check(func(ctx context.Context, g access.Guard) {
		dual := target
		dual.PersonID = x.person
		d, err := access.BenefitEnrollmentCreateAccess(ctx, g, dual)
		must(t, err)
		if !d.Allowed {
			t.Fatal("dual-post person cannot enroll")
		}
		request := actor
		request.Request = foundation.NewID()
		cmd := first
		cmd.Person = x.person
		original, err := source.ChangeEnrollment(ctx, request, cmd)
		must(t, err)
		retry, err := source.ChangeEnrollment(ctx, request, cmd)
		must(t, err)
		rows, err := source.CurrentEnrollments(ctx, x.person)
		must(t, err)
		if len(rows) != 1 || original.ID != rows[0].ID || retry.ID != original.ID || retry.Revision != original.Revision {
			t.Fatal("dual-post replay should retain the one original enrollment")
		}
		t.Logf("dual person=%s main=%s side=%s enrollment=%s revision=%s request=%s", x.person, main, side, original.ID, original.Revision, request.Request)
	})
	recognition := m.role("employment", "enterprise", m.enterprise)
	t.Run("M13 部分入口", func(t *testing.T) {
		// A person-based enrollment never grants the cost of either post.
		mainPath := "/api/v1/benefits/assignments/" + main + "/personal-costs?month=2027-04"
		sidePath := "/api/v1/benefits/assignments/" + side + "/personal-costs?month=2027-04"
		m.clerk.call("GET", mainPath, nil, "", 404)
		m.grant(recognition, main, "duty", nil)
		m.clerk.call("GET", mainPath, nil, "", 403)
		m.clerk.call("GET", sidePath, nil, "", 404)
		m.grant(recognition, side, "duty", nil)
		m.clerk.call("GET", sidePath, nil, "", 403)
	})
	if got := m.clerk.call("GET", payrollAPI+"/access", nil, "", 200); got["read"] == true || got["configure"] == true {
		t.Fatalf("participation gave access to payroll: %v", got)
	}
	m.clerk.call("GET", payrollAPI+"/setup", nil, "", 403)
}

func TestBenefitEnrollmentAccessUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(version string) bool { return version <= "00129" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	instance := foundation.NewID()
	must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{Instance: instance, EnterpriseCode: "M13UP", EnterpriseName: "福利授权旧库",
		Start: "2020-01-01", Login: "reader", Password: foundation.NewID(), ReadOnly: true, DevelopmentFixture: true}))
	var subject string
	must(t, pool.QueryRow(ctx, "SELECT principal_id::text FROM access.principal WHERE instance_id=$1 AND normalized_login='reader'", instance).Scan(&subject))
	// Plant a real personal-only policy under 00129, before the employer
	// field exists. Imported development grants alone cannot cover this.
	var enterprise string
	must(t, pool.QueryRow(ctx, "select enterprise_id from organization.enterprise where instance_id=$1", instance).Scan(&enterprise))
	id := foundation.NewID
	binding := access.VersionBinding{Role: id(), Scope: id(), Fields: id()}
	oldGrant := id()
	// 00127 checked containment, so a repeated personal field is a legal
	// stored policy. Preserve the raw array and its single effective field.
	legacyRead := []string{access.DeductionAmountField, access.DeductionAmountField}
	must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, version := range []access.PolicyVersion{
			{Kind: "role", ID: binding.Role, DefinitionID: id(), Number: 1, Actions: []string{access.DeductionRead}},
			{Kind: "scope", ID: binding.Scope, DefinitionID: id(), Number: 1, ScopeKind: "enterprise", ScopeID: enterprise},
			{Kind: "fields", ID: binding.Fields, DefinitionID: id(), Number: 1, ReadFields: legacyRead, WriteFields: []string{}},
		} {
			if err := accessdb.PublishVersion(ctx, tx, instance, subject, id(), version); err != nil {
				return err
			}
		}
		from := time.Now().Add(-time.Minute)
		_, err := accessdb.ChangeAssignment(ctx, tx, instance, access.AssignmentChange{Actor: subject, Subject: subject, Operation: "issue", ID: oldGrant, RequestID: id(), Binding: binding, Source: "duty", Purpose: "benefits", ValidFrom: &from})
		return err
	}))
	fact := access.PayrollOriginFact{Target: access.PayrollOriginTarget{InstanceID: instance, EnterpriseID: enterprise, AssignmentID: id(), AssignmentRevision: id(), PersonID: id(), Month: "2027-06", Kind: "deduction"}, RecordID: id(), Revision: id(), EnrollmentID: id(), EnrollmentRevision: id(), BusinessAt: "2027-06-08", Purpose: access.PersonalDeduction}
	snapshot := func() (int, string) {
		t.Helper()
		var count int
		var grant access.Grant
		must(t, pool.QueryRow(ctx, "SELECT scope_kind,scope_id,action,read_fields,write_fields FROM access.read_subject_grants($1,$2) WHERE grant_id=$3 AND action=$4", instance, subject, oldGrant, access.DeductionRead).Scan(&grant.ScopeKind, &grant.ScopeID, &grant.Action, &grant.ReadFields, &grant.WriteFields))
		if !slices.Equal(grant.ReadFields, legacyRead) {
			t.Fatalf("legacy fee grant %s changed: %v", oldGrant, grant.ReadFields)
		}
		for _, kind := range []string{"payroll-origin-access", "payroll-deduction-read", "benefit-cost-read"} {
			in := access.Intent{Kind: kind, EnterpriseID: enterprise, Action: access.DeductionRead, PayrollOrigin: &fact}
			got := accessapp.DecidePayrollAccess([]access.Grant{grant}, instance, enterprise, in)
			if !got.Allowed || !slices.Equal(got.ReadFields, []string{access.DeductionAmountField}) {
				t.Fatalf("%s lost or expanded legacy read: %+v", kind, got)
			}
		}
		var grants string
		must(t, pool.QueryRow(ctx, `SELECT count(*),coalesce(jsonb_agg(to_jsonb(g) ORDER BY g.grant_id,g.action),'[]')::text
FROM access.read_subject_grants($1,$2) g`, instance, subject).Scan(&count, &grants))
		return count, grants
	}
	before, original := snapshot()
	if before == 0 {
		t.Fatal("predecessor must contain active imported permissions")
	}
	var priorVersion int
	must(t, pool.QueryRow(ctx, "SELECT max(version_id) FROM public.goose_db_version WHERE is_applied").Scan(&priorVersion))
	if priorVersion != 129 {
		t.Fatalf("expected the real 00129 baseline, got %d", priorVersion)
	}
	checkSnapshot := func(version int) {
		t.Helper()
		if count, got := snapshot(); count != before || got != original {
			t.Fatalf("previous scope or grants changed across upgrade %d: got %d, want %d", version, count, before)
		}
		var latest, applications int
		must(t, pool.QueryRow(ctx, "SELECT max(version_id),count(*) FILTER (WHERE version_id=$1) FROM public.goose_db_version WHERE is_applied", version).Scan(&latest, &applications))
		if latest != version || applications != 1 {
			t.Fatalf("migration %d: latest=%d applications=%d", version, latest, applications)
		}
	}
	intermediate := hireMigrationSet(t, func(version string) bool { return version <= "00130" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, intermediate))
		checkSnapshot(130)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00130 cannot serve current requests")
		}
	}
	person := foundation.NewID()
	p, u := access.DeductionAmountField, access.EmployerAmountField
	both := []string{p, u}
	valid := func(kind, action string, read, write []string, want bool) {
		t.Helper()
		var allowed bool
		must(t, pool.QueryRow(ctx, "SELECT access.valid_permission($1,$2,$3,$4,$5,$6)", instance, kind, person, action, read, write).Scan(&allowed))
		if allowed != want {
			t.Fatalf("%s/%s read=%v write=%v returned %v, want %v", kind, action, read, write, allowed, want)
		}
	}
	none := []string{}
	valid(access.PayrollSourceScope, access.DeductionRead, []string{p}, none, true)
	valid(access.PayrollSourceScope, access.DeductionRead, both, none, false)
	employer := hireMigrationSet(t, func(version string) bool { return version <= "00131" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, employer))
		checkSnapshot(131)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00131 cannot resolve benefit requests")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00132" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(132)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00132 lacks first-business access")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00133" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(133)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00133 lacks regular payroll scope pairs")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00134" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(134)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00134 lacks regular contribution originals")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00135" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(135)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00135 lacks local payment evidence")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00136" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(136)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00136 lacks the tax ledger")
		}
	}
	prior = hireMigrationSet(t, func(version string) bool { return version <= "00137" })
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, prior))
		checkSnapshot(137)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("00137 lacks income proposals")
		}
	}
	for _, version := range []int{138, 139, 140, 159, 160, 161, 162, 163, 164, 165, 166, 167, 168} {
		prefix := fmt.Sprintf("%05d", version)
		prior = hireMigrationSet(t, func(v string) bool { return v <= prefix })
		for range 2 {
			must(t, bootstrap.Migrate(ctx, pool, prior))
			checkSnapshot(version)
			if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
				t.Fatalf("%s cannot serve current requests", prefix)
			}
		}
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		checkSnapshot(169)
	}
	for _, ddl := range [][2]string{
		{"ALTER TABLE benefits.closed_request DISABLE TRIGGER immutable_closed_request", "ALTER TABLE benefits.closed_request ENABLE TRIGGER immutable_closed_request"},
		{"ALTER TABLE benefits.people_query RENAME COLUMN session_id TO unavailable_session_id", "ALTER TABLE benefits.people_query RENAME COLUMN unavailable_session_id TO session_id"},
	} {
		_, err := pool.Exec(ctx, ddl[0])
		must(t, err)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
			t.Fatal("incomplete recovery layout admitted")
		}
		_, err = pool.Exec(ctx, ddl[1])
		must(t, err)
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	}
	t.Logf("prior=%d original grant rows=%d unchanged through each migration from 00130 to 00140, 00159 through 00169 plus reentry, one application each", priorVersion, before)
	for _, kind := range []string{"enterprise", access.PayrollSourceScope} {
		valid(kind, access.DeductionRead, []string{p}, none, true)
		valid(kind, access.DeductionRead, both, none, true)
		valid(kind, access.DeductionRead, []string{u, p, "sourceAudit"}, none, true)
		valid(kind, access.DeductionRead, []string{u}, none, false)
		valid(kind, access.DeductionRead, legacyRead, none, true)
		valid(kind, access.DeductionRead, []string{p, u, u}, none, false)
		valid(kind, access.DeductionCorrect, none, []string{p}, true)
		valid(kind, access.DeductionCorrect, none, both, true)
		valid(kind, access.DeductionCorrect, none, []string{u}, false)
		valid(kind, access.DeductionConfirm, none, both, true)
		valid(kind, access.DeductionConfirm, both, both, false)
		valid(kind, access.DeductionWithdraw, none, none, true)
		valid(kind, access.DeductionWithdraw, none, both, false)
	}
	valid("person", access.DeductionRead, both, none, false)
	valid("enterprise", "benefits.deduction.other", both, none, false)
	valid("enterprise", "payroll.read", both, none, false)
	for _, test := range []struct {
		kind, action string
		read, write  []string
		allowed      bool
	}{
		{access.BenefitEnrollmentScope, access.BenefitEnrollmentRead, []string{access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField}, []string{}, true},
		{access.BenefitEnrollmentScope, access.BenefitEnrollmentRead, []string{access.BenefitEnrollmentAuditField}, []string{}, false},
		{"person", access.BenefitEnrollmentCreate, []string{}, []string{access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField}, false},
		{access.BenefitEnrollmentScope, "payroll.read", []string{"amount"}, []string{}, false},
	} {
		valid(test.kind, test.action, test.read, test.write, test.allowed)
	}
}
