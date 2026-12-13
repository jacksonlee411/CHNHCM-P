//go:build integration

package bootstrap_test

import (
	"net/url"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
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
	assertOptions(true)
	m.revoke(readGrant)
	assertPeople(1)
	assertOptions(true)
	m.revoke(writeGrant)
	assertPeople(1)
	assertOptions(false)
	m.revoke(secondRead)
	assertPeople(0)
	assertOptions(false)
	readBeforeExpiry := m.cmd(m.root, issue(parallel), 200)["target"].(string)
	assertPeople(1)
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
	f.exec("UPDATE personnel.person SET ordinary_until=clock_timestamp()-interval '1 second' WHERE instance_id=$1 AND person_id=$2", f.instance, person)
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
	snapshot := func() (int, string) {
		t.Helper()
		var count int
		var grants string
		must(t, pool.QueryRow(ctx, `SELECT count(*),coalesce(jsonb_agg(to_jsonb(g) ORDER BY g.grant_id,g.action),'[]')::text
FROM access.read_subject_grants($1,$2) g`, instance, subject).Scan(&count, &grants))
		return count, grants
	}
	before, original := snapshot()
	if before == 0 {
		t.Fatal("predecessor must contain active imported permissions")
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		if count, got := snapshot(); count != before || got != original {
			t.Fatalf("previous scope or grants changed across the upgrade: got %d, want %d", count, before)
		}
	}
	var applications int
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM public.goose_db_version WHERE version_id=130 AND is_applied").Scan(&applications))
	if applications != 1 {
		t.Fatalf("migration 00130 applied %d times", applications)
	}
	person := foundation.NewID()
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
		var allowed bool
		must(t, pool.QueryRow(ctx, "SELECT access.valid_permission($1,$2,$3,$4,$5,$6)", instance, test.kind, person, test.action, test.read, test.write).Scan(&allowed))
		if allowed != test.allowed {
			t.Fatalf("%s/%s returned %v, want %v", test.kind, test.action, allowed, test.allowed)
		}
	}
}
