//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func firstRole(scope a.Definition, action, read, write string) a.ManagementCommand {
	scope.Kind, scope.Name = "scope", action+"范围"
	return a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: action, EffectiveOn: "1900-01-01", Actions: strings.Fields(action)},
		NewScope: &scope, NewFields: &a.Definition{Kind: "fields", Name: action + "字段", Read: strings.Fields(read), Write: strings.Fields(write)}}
}

func firstIssue(m *managementFixture, subject string, role a.ManagementCommand, until *time.Time) string {
	m.t.Helper()
	id := m.cmd(m.root, role, 200)["target"].(string)
	cmd := a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: id, ConfigID: id, Source: "duty", Until: until, Request: foundation.NewID()}
	grant := m.cmd(m.root, cmd, 200)["target"].(string)
	if m.root.call("GET", "/api/v1/access/submissions/"+cmd.Request, nil, "", 200)["target"] != grant {
		m.t.Fatal("lost original grant")
	}
	m.t.Logf("%s role=%s grant=%s request=%s", role.Version.Name, id, grant, cmd.Request)
	return grant
}

func firstRevoke(m *managementFixture, subject, grant string) {
	m.t.Helper()
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: grant, Revision: 1}, 200)
}

func TestFirstBusinessEmptyInstance(t *testing.T) {
	// Start with a new physical database and the production initializer only.
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	secret := foundation.NewID()
	must(t, bootstrap.ConfigureLocalRoles(ctx, pool, secret))
	dsn, err := url.Parse(pool.Config().ConnString())
	must(t, err)
	dsn.User = url.UserPassword("chnhcm_api", secret)
	init := bootstrap.InitInput{Instance: foundation.NewID(), EnterpriseCode: "LOCAL", EnterpriseName: "首办企业", Login: "admin", Password: foundation.NewID()}
	start := func() *managementFixture {
		must(t, bootstrap.Initialize(ctx, pool, init))
		r, e := bootstrap.Open(ctx, dsn.String(), init.Instance)
		must(t, e)
		t.Cleanup(r.Close)
		f := &fixture{t: t, ctx: ctx, admin: pool, runtime: r, instance: init.Instance, password: init.Password, server: httptest.NewUnstartedServer(nil)}
		api := &bootstrap.API{Runtime: r, InsecureLocal: true, Origin: "http://" + f.server.Listener.Addr().String()}
		f.server.Config.Handler = api.Handler()
		f.server.Start()
		t.Cleanup(f.server.Close)
		return &managementFixture{f, f.login("admin", init.Password), init.Password}
	}
	m := start()
	var enterprise string
	must(t, pool.QueryRow(ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", init.Instance).Scan(&enterprise))
	password := foundation.NewID()
	subject := m.create("first-operator", init.Instance, password)
	login := a.LoginInput{Login: "first-operator", Password: password}
	operator := m.login(login.Login, password)
	inst := a.Definition{TargetKind: "instance", TargetID: init.Instance}
	ent := a.Definition{TargetKind: "enterprise", TargetID: enterprise}
	if m.scalar("SELECT count(*) FROM access.grant_assignment") != 0 || m.scalar("SELECT count(*) FROM access.person_policy") != 0 {
		t.Fatal("unexpected initial policy or grants")
	}
	catalogDenied := func(creds a.LoginInput) {
		t.Helper()
		var fault *foundation.Fault
		if err := m.runtime.InitializeCountryCatalog(ctx, creds); !errors.As(err, &fault) || fault.Code != "ACCESS_DENIED" {
			t.Fatalf("expected country authorization refusal, got %v", err)
		}
	}
	catalogDenied(a.LoginInput{Login: "admin", Password: init.Password})
	catalogDenied(login)
	m.cmd(m.root, firstRole(a.Definition{TargetKind: "instance", TargetID: foundation.NewID()}, "country.read", "name", ""), 403)
	m.cmd(m.root, firstRole(ent, "country.read", "name", ""), 400)
	m.cmd(m.root, firstRole(inst, "bu.read", "name", ""), 400)
	rights := firstRole(inst, "country.read country.history.read", "name code effectiveDate state", "")
	reading := firstIssue(m, subject, rights, nil)
	var readRole string
	must(t, pool.QueryRow(ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", init.Instance, reading).Scan(&readRole))
	adjust := firstRole(inst, "country.read", "name code effectiveDate state", "")
	adjust.Version.DefinitionID, adjust.Version.EffectiveOn, adjust.Revision = readRole, "2099-01-01", 1
	m.cmd(m.root, adjust, 200)
	second := m.create("other-reader", init.Instance, foundation.NewID())
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: second, Role: readRole, ConfigID: readRole, Source: "duty"}, 200)
	unrelated := firstRole(inst, "country.create", "", "name")
	unrelated.Version.DefinitionID, unrelated.Version.EffectiveOn, unrelated.Revision = readRole, "2099-02-01", 2
	m.cmd(m.root, unrelated, 400)
	self := m.cmd(m.root, firstRole(inst, "country.read", "name", ""), 200)["target"].(string)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: self, ConfigID: self, Subject: m.root.subject, Source: "duty"}, 403)
	catalogDenied(login)
	create := firstRole(inst, "country.create", "", "code name nameEn phoneCode effectiveDate operationType operationReason")
	incomplete := firstIssue(m, subject, firstRole(inst, "country.create", "", "code name effectiveDate operationType operationReason"), nil)
	catalogDenied(login)
	firstRevoke(m, subject, incomplete)
	createGrant := firstIssue(m, subject, create, nil)
	policies := viewMgmt(t, m.root, "roles?choices=1&pageSize=100")
	if !slices.ContainsFunc(policies.Versions, func(d a.Definition) bool {
		return d.Name == "country.create字段" && slices.Contains(d.Write, "nameEn")
	}) {
		t.Fatal("country field lost on reopening role")
	}
	for range 2 {
		must(t, m.runtime.InitializeCountryCatalog(ctx, login))
		if m.scalar("SELECT count(*) FROM organization.country_region") != 251 {
			t.Fatal("country package count")
		}
	}
	firstRevoke(m, subject, createGrant)
	catalogDenied(login)
	// Every published action must also satisfy the active database contract.
	for _, v := range [][3]string{
		{"legalentity.read legalentity.history.read", "name code countryRegionId subjectType status effectiveDate operationType", ""},
		{"legalentity.create", "", "code name countryRegionId subjectType effectiveDate operationType"},
		{"bu.create", "", "code name effectiveDate operationType operationReason"},
		{"bu.read bu.history.read", "code name effectiveDate", ""},
		{"job.create", "gradeIds jobFamilyId jobFunctionId", "code name jobFunctionId jobFamilyId gradeIds effectiveDate operationType"},
		{"job.record.add", "gradeIds", "effectiveDate operationType gradeIds"},
		{"job.read job.history.read", "code name gradeIds jobFunctionId jobFamilyId effectiveDate status", ""},
		{"graderate.read", "gradeId currency frequency unit precision effectiveDate form minimum maximum", ""},
		{"graderate.create", "", "gradeId currency frequency unit precision effectiveDate form minimum maximum"},
	} {
		firstIssue(m, subject, firstRole(ent, v[0], v[1], v[2]), nil)
	}
	for _, obj := range []string{"assignmentpolicy", "legalpurpose"} {
		firstIssue(m, subject, firstRole(ent, obj+".maintain", "rule", "rule"), nil)
		firstIssue(m, subject, firstRole(ent, obj+".check", "rule", ""), nil)
		firstIssue(m, subject, firstRole(ent, obj+".read "+obj+".history.read", "rule", ""), nil)
	}
	for _, obj := range []string{"jobfunction", "jobfamily", "grade"} {
		firstIssue(m, subject, firstRole(ent, obj+".create", "", "name code effectiveDate operationType"), nil)
		firstIssue(m, subject, firstRole(ent, obj+".read "+obj+".history.read", "name code status effectiveDate", ""), nil)
	}
	register := firstRole(ent, a.RegisterPerson, "", "name document")
	limited := firstIssue(m, subject, firstRole(ent, a.RegisterPerson, "", "name"), nil)
	grant := firstIssue(m, subject, register, nil)
	const people = "/api/v1/persons"
	person := func() planBody {
		return planBody{"submissionId": foundation.NewID(), "name": "首办身份甲", "primaryDocument": planBody{"kind": "passport", "number": "TEST-K183"}}
	}
	operator.call("POST", people, person(), "", 409)
	policy := a.PersonPolicyCommand{InstanceID: init.Instance, RequestID: foundation.NewID(), Operation: "set", Registration: true, HireCheck: true, ValidUntil: time.Now().Add(time.Hour).Truncate(time.Second), OrdinaryDays: 30, EvidenceDays: 60, MaterialDays: 10, MaterialEvidenceDays: 20, ContactDays: 15, ContactEvidenceDays: 45}
	bin := filepath.Join(t.TempDir(), "upgrader")
	must(t, exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/upgrader").Run())
	run := func(c a.PersonPolicyCommand, dsn string, want bool) {
		t.Helper()
		data, e := json.Marshal(c)
		must(t, e)
		cmd := exec.CommandContext(ctx, bin, "-mode", "personnel-policy")
		cmd.Env = append(os.Environ(), "CHNHCM_ADMIN_DATABASE_URL="+dsn, "CHNHCM_INSTANCE_ID="+init.Instance)
		cmd.Stdin = bytes.NewReader(data)
		out, err := cmd.Output()
		if (err == nil) != want || want && !bytes.Contains(out, []byte(c.RequestID)) {
			t.Fatalf("policy %s success=%v want %v", c.Operation, err == nil, want)
		}
	}
	admin := pool.Config().ConnString()
	// An older installation with enterprise and original operator only.
	rule := bootstrap.InitInput{Instance: foundation.NewID(), EnterpriseCode: "RULE", EnterpriseName: "规则原企业", Login: "admin", Password: foundation.NewID(), FirstHireRuleOnly: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2026-12-15"}}
	install := func(in bootstrap.InitInput, want bool) {
		t.Helper()
		data, e := json.Marshal(in)
		must(t, e)
		cmd := exec.CommandContext(ctx, bin, "-mode", "initialize")
		cmd.Env = []string{"CHNHCM_ADMIN_DATABASE_URL=" + admin, "CHNHCM_INSTANCE_ID=" + rule.Instance}
		cmd.Stdin = bytes.NewReader(data)
		if e = cmd.Run(); (e == nil) != want {
			t.Fatalf("rule install success=%v want %v", e == nil, want)
		}
	}
	install(rule, false)
	if m.scalar("SELECT count(*) FROM organization.enterprise WHERE instance_id=$1", rule.Instance) != 0 {
		t.Fatal("rule initialization created enterprise")
	}
	var original string
	must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var e error
		original, e = orgdb.Initialize(ctx, tx, rule.Instance, rule.EnterpriseCode, rule.EnterpriseName, "")
		return e
	}))
	install(rule, false)
	if m.scalar("SELECT count(*) FROM access.principal WHERE instance_id=$1", rule.Instance) != 0 {
		t.Fatal("rule initialization created account")
	}
	must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, _, e := accessdb.Initialize(ctx, tx, rule.Instance, original, rule.Login, rule.Password, false, false)
		return e
	}))
	install(rule, false)
	if m.scalar("SELECT count(*) FROM access.management_root WHERE instance_id=$1", rule.Instance) != 0 ||
		m.scalar("SELECT count(*) FROM personnel.address_type WHERE instance_id=$1", rule.Instance) != 0 {
		t.Fatal("incomplete instance was repaired")
	}
	existing := rule
	existing.FirstHireRuleOnly = false
	existing.FirstHireRule = nil
	must(t, bootstrap.Initialize(ctx, pool, existing))
	addresses := m.scalar("SELECT count(*) FROM personnel.address_type WHERE instance_id=$1", rule.Instance)
	if addresses == 0 {
		t.Fatal("missing original address types")
	}
	for _, change := range []func(*bootstrap.InitInput){
		func(i *bootstrap.InitInput) { i.Instance = init.Instance },
		func(i *bootstrap.InitInput) { i.EnterpriseName = "错误企业" },
		func(i *bootstrap.InitInput) { i.Password = foundation.NewID() },
		func(i *bootstrap.InitInput) { i.Login = "reader" },
		func(i *bootstrap.InitInput) { i.ReadOnly = true },
		func(i *bootstrap.InitInput) { i.EmploymentFixture = true },
		func(i *bootstrap.InitInput) { i.NewAccountFixture = &bootstrap.NewAccountFixture{} },
		func(i *bootstrap.InitInput) { i.FirstHireRule = nil },
		func(i *bootstrap.InitInput) { i.FirstHireRule.HistoricalFixtureFrom = "2026-01-01" },
		func(i *bootstrap.InitInput) {
			i.FirstHireRule.Version = "T02-employee-historical-fixture"
			i.FirstHireRule.Until = "2027-01-01"
		},
		func(i *bootstrap.InitInput) { i.FirstHireRule.From = "" },
		func(i *bootstrap.InitInput) { i.FirstHireRule.Until = i.FirstHireRule.From },
	} {
		v := rule
		cfg := *rule.FirstHireRule
		v.FirstHireRule = &cfg
		change(&v)
		install(v, false)
	}
	if m.scalar("SELECT count(*) FROM staffing.hire_rule_source") != 0 {
		t.Fatal("refusal installed a rule")
	}
	// Interrupt an installer waiting for the existing initialization lock.
	blocker, err := pool.Begin(ctx)
	must(t, err)
	defer blocker.Rollback(ctx)
	_, err = blocker.Exec(ctx, "SELECT pg_advisory_xact_lock(484820101)")
	must(t, err)
	interrupted, cancel := context.WithTimeout(ctx, time.Second)
	err = bootstrap.Initialize(interrupted, pool, rule)
	cancel()
	if err == nil || !errors.Is(interrupted.Err(), context.DeadlineExceeded) {
		t.Fatal("installer did not wait for the deployment lock", err)
	}
	must(t, blocker.Rollback(ctx))
	if m.scalar("SELECT count(*) FROM staffing.hire_rule_source") != 0 {
		t.Fatal("interruption installed a rule")
	}
	install(rule, true)
	install(rule, true)
	rule.FirstHireRule.From = "2026-12-14"
	install(rule, false)
	if m.scalar("SELECT count(*) FROM staffing.hire_rule_source WHERE instance_id=$1 AND lower(period)='2026-12-15'", rule.Instance) != 1 ||
		m.scalar("SELECT count(*) FROM access.principal WHERE instance_id=$1", rule.Instance) != 1 ||
		m.scalar("SELECT count(*) FROM access.management_root WHERE instance_id=$1", rule.Instance) != 1 ||
		m.scalar("SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", rule.Instance) != 0 ||
		m.scalar("SELECT count(*) FROM personnel.address_type WHERE instance_id=$1", rule.Instance) != addresses {
		t.Fatal("rule-only command changed unrelated state")
	}

	run(policy, dsn.String(), false)
	bad := policy
	bad.InstanceID = foundation.NewID()
	run(bad, admin, false)
	bad = policy
	bad.HireCheck = false
	run(bad, admin, false)
	bad = policy
	bad.ValidUntil = time.Now().Add(-time.Hour).Truncate(time.Second)
	run(bad, admin, false)
	for _, pair := range []string{"ordinary", "material", "contact"} {
		huge := policy
		switch pair {
		case "ordinary":
			huge.EvidenceDays = 213503982
		case "material":
			huge.MaterialEvidenceDays = 213503982
		case "contact":
			huge.ContactEvidenceDays = 213503982
		}
		run(huge, admin, false)
	}
	if m.scalar("select count(*) from access.person_policy_revision") != 0 || m.scalar("select count(*) from access.person_policy") != 0 {
		t.Fatal("invalid policy accepted")
	}
	run(policy, admin, true)
	run(policy, admin, true)
	bad = policy
	bad.OrdinaryDays++
	run(bad, admin, false)
	input := person()
	for range 2 {
		v := operator.call("POST", people, input, "", 200)
		if v["outcome"] != "accepted" || v["id"] != nil {
			t.Fatalf("registration-only projection: %v", v)
		}
	}
	if m.scalar("SELECT count(*) FROM personnel.person") != 1 {
		t.Fatal("registration re-entry changed count")
	}
	operator.call("GET", people, nil, "", 403)
	var personID string
	must(t, pool.QueryRow(ctx, "SELECT person_id FROM personnel.person WHERE instance_id=$1", init.Instance).Scan(&personID))
	check := firstIssue(m, subject, firstRole(a.Definition{TargetKind: "person", TargetID: personID}, a.CheckHireIdentity, "name document", ""), nil)
	probe := func(wantRegister, wantCheck, live bool) {
		t.Helper()
		u, e := url.Parse(m.server.URL)
		must(t, e)
		creds := a.Credentials{Token: operator.client.Jar.Cookies(u)[0].Value}
		must(t, pgx.BeginFunc(ctx, m.runtime.Pool, func(tx pgx.Tx) error {
			p, g, e := m.runtime.Management.(*accessdb.Store).Personnel(ctx, tx, creds)
			if e != nil {
				return e
			}
			if p.Allows("register", "", "name", "document") != wantRegister || p.Allows("hire.check", personID, "name", "document") != wantCheck ||
				p.Allows("hire.check", foundation.NewID(), "name", "document") || p.Allows("read", personID, "document") || p.Policy.AllowPermanentDecision ||
				p.EvidenceAllowed(personID, foundation.NewID(), "hold.read", "document") || (p.Policy.Version != "") != live {
				t.Fatal("incorrect personnel scope or policy")
			}
			return g.RecordSessionActivity(ctx)
		}))
	}
	probe(true, true, true)
	directory := &queryManager{m, subject, enterprise, init.Instance, operator}
	list := directory.grant(directory.role("directory", "person", personID), personID, "duty", nil)
	visible := func(want bool) {
		t.Helper()
		status := 403
		if want {
			status = 200
		}
		operator.call("GET", people, nil, "", status)
		old := operator.call("POST", people, input, "", 200)
		if (old["id"] == personID) != want {
			t.Fatalf("registration receipt visibility want=%v, id=%v", want, old["id"])
		}
	}
	visible(true)
	stop := a.PersonPolicyCommand{Operation: "stop", InstanceID: init.Instance, RequestID: foundation.NewID(), Expected: policy.RequestID}
	run(stop, admin, true)
	run(policy, admin, true)
	probe(true, true, false)
	visible(false)
	if old := operator.call("POST", people, input, "", 200); old["outcome"] != "accepted" || old["id"] != nil || old["sourceVersion"] != nil {
		t.Fatal("stopped policy disclosed a previous person")
	}
	operator.call("POST", people, person(), "", 409)
	rows := m.root.call("GET", "/api/v1/access/query-targets?role=person-scope", nil, "", 200)
	if rows["total"] != float64(1) {
		t.Fatal("manager lost retained ordinary identity")
	}
	next := policy
	next.RequestID = foundation.NewID()
	next.Expected = policy.RequestID
	run(next, admin, false)
	next.Expected = stop.RequestID
	next.OrdinaryDays = 31
	run(next, admin, true)
	run(stop, admin, true)
	probe(true, true, true)
	visible(true)
	directory.revoke(list)
	visible(false)
	firstRevoke(m, subject, check)
	probe(true, false, true)
	firstRevoke(m, subject, grant)
	probe(false, false, true)
	operator.call("POST", people, person(), "", 403)
	firstRevoke(m, subject, limited)
	operator.call("POST", people, person(), "", 403)
	if old := operator.call("POST", people, input, "", 200); old["id"] != nil || old["sourceVersion"] != nil {
		t.Fatal("revocation exposed original data")
	}
	m.server.Close()
	m.runtime.Close()
	m = start()
	operator = m.login(login.Login, password)
	probe(false, false, true)
	catalogDenied(login)
	if m.scalar("SELECT count(*) FROM access.person_policy_revision") != 3 || m.scalar("SELECT count(*) FROM personnel.person") != 1 || m.scalar("SELECT count(*) FROM organization.country_region") != 251 {
		t.Fatal("restart changed policy, people or countries")
	}
	t.Logf("policy %s -> %s -> %s, registration %s, person %s", policy.RequestID, stop.RequestID, next.RequestID, input["submissionId"], personID)
}

// These synthetic predecessor facts exercise only the access port. The
// no-fixture management and personnel startup is covered separately above.
func TestFirstBusinessDirectHire(t *testing.T) {
	x := setupDatedAssignment(t, "2026-01-01", "直接首聘授权前置")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	person := func() string {
		return x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "首聘同名"}, "", 200)["id"].(string)
	}
	// Existing reference-only enterprise mandates stay assignable after
	// installing 00133, without conferring the broader setup fields.
	pass := foundation.NewID()
	deputy := m.create("reference-deputy", x.bu, pass)
	delegated := m.login("reference-deputy", pass)
	for _, duty := range [][3]string{{"legalentity.read", "name code", "name code status"}, {"grade.read", "name", "name effectiveDate"}, {"legalpurpose.check", "rule", ""}} {
		enterprise := a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}
		key := m.cmd(m.root, firstRole(enterprise, duty[0], duty[1], ""), 200)["target"].(string)
		limit := a.ManagementCommand{Operation: "mandate.issue", Subject: deputy, Limit: &a.ManagementLimit{Role: key, ConfigID: key, Owner: x.bu, Rights: []string{"assign"}, MaxProxyDays: 1}}
		m.cmd(m.root, limit, 200)
		assign := a.ManagementCommand{Operation: "grant.issue", Role: key, ConfigID: key, Subject: m.account, Source: "duty"}
		m.cmd(delegated, assign, 200)
		if duty[2] != "" {
			wide := m.cmd(m.root, firstRole(enterprise, duty[0], duty[2], ""), 200)["target"].(string)
			limit.Limit.Role, limit.Limit.ConfigID = wide, wide
			assign.Role, assign.ConfigID = wide, wide
			m.cmd(m.root, limit, 403)
			m.cmd(delegated, assign, 403)
			expanded := firstRole(enterprise, duty[0], duty[2], "")
			expanded.Version.DefinitionID, expanded.Version.EffectiveOn, expanded.Revision = key, "2099-02-01", 1
			m.cmd(m.root, expanded, 403)
			unscheduled := m.cmd(m.root, firstRole(enterprise, duty[0], duty[1], ""), 200)["target"].(string)
			expanded.Version.DefinitionID = unscheduled
			m.cmd(m.root, expanded, 200)
			limit.Limit.Role, limit.Limit.ConfigID = unscheduled, unscheduled
			m.cmd(m.root, limit, 403)
		}
	}
	p, other := person(), person()
	scope := a.Definition{TargetKind: a.DirectHireScope, HirePersonID: p, HireEmployerID: x.entity, HireDepartmentID: x.dep}
	role := func(action string) a.ManagementCommand { return firstRole(scope, action, "basis arrangement", "") }
	bad := role(a.DirectHire)
	bad.NewScope.HireEmployerID = x.dep
	m.cmd(m.root, bad, 403)
	bad = role(a.DirectHire)
	bad.NewFields.Read = []string{"basis"}
	m.cmd(m.root, bad, 400)
	grant := firstIssue(m.managementFixture, m.account, role(a.DirectHire), nil)
	duplicate := firstIssue(m.managementFixture, m.account, role(a.DirectHire), nil)
	previewCoverage326(t, m.managementFixture, m.account, duplicate, true, "首聘同名")
	firstRevoke(m.managementFixture, m.account, duplicate)
	previewCoverage326(t, m.managementFixture, m.account, grant, false, "首聘同名")
	history := firstIssue(m.managementFixture, m.account, role(a.DirectHireHistory), nil)
	var issued string
	must(t, f.admin.QueryRow(f.ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", f.instance, grant).Scan(&issued))
	for _, replace := range []string{a.DirectHire, a.DirectHireHistory} {
		change := role(replace)
		change.Version.DefinitionID, change.Version.EffectiveOn, change.Revision = issued, "2099-01-01", 1
		if replace == a.DirectHire {
			change.NewScope.HirePersonID = other
		}
		m.cmd(m.root, change, 400)
	}
	personal := firstRole(a.Definition{TargetKind: "person", TargetID: p}, a.CheckHireIdentity, "name document", "")
	server, e := url.Parse(f.server.URL)
	must(t, e)
	cred := a.Credentials{Token: m.clerk.client.Jar.Cookies(server)[0].Value}
	store := f.runtime.Management.(*accessdb.Store)
	checkHireBinding(t, m, store, cred, grant, x, a.DirectHire, p)
	checkHireBinding(t, m, store, cred, history, x, a.DirectHireHistory, p)
	check := func(expected, old bool) {
		t.Helper()
		must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, e := store.Guard(f.ctx, tx, cred)
			if e != nil {
				return e
			}
			for _, test := range []struct {
				op, id, employer, dept string
				candidate, want        bool
			}{
				{a.DirectHire, p, x.entity, x.dep, false, expected}, {a.DirectHire, p, "", "", true, expected}, {a.DirectHire, p, "", "", false, false},
				{a.DirectHire, other, x.entity, x.dep, false, false}, {a.DirectHire, p, x.bu, x.dep, false, false}, {a.DirectHire, p, x.entity, x.bu, false, false},
				{a.DirectHireHistory, p, x.entity, x.dep, false, old}, {"history", p, x.entity, x.dep, false, false}, {"hire", p, x.entity, x.dep, false, false},
				{"employment.rehire", p, x.entity, x.dep, false, false}, {"employment.rehire", p, "", "", true, false},
				{"transfer", p, x.entity, x.dep, false, false},
			} {
				ok, e := store.EmploymentAllowed(g.Bind(f.ctx), tx, m.account, test.op, test.id, test.employer, test.dept, test.candidate)
				if e != nil {
					return e
				}
				if ok != test.want {
					t.Fatalf("wrong grant projection %+v", test)
				}
			}
			return g.RecordSessionActivity(f.ctx)
		}))
	}
	check(true, true)
	// Same subject and purpose, different actions. A standalone personnel
	// read must lock the identity grant, but not the direct hire grant.
	identityGrant := firstIssue(m.managementFixture, m.account, personal, nil)
	must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
		auth, guard, err := store.Personnel(f.ctx, tx, cred)
		if err != nil {
			return err
		}
		if !auth.Allows(a.CheckHireIdentity, p, "name", "document") || auth.Allows(a.CheckHireIdentity, other, "name", "document") {
			t.Fatal("wrong person for identity check")
		}
		tryLock := func(id, kind string) error {
			var version string
			return f.admin.QueryRow(f.ctx, `SELECT v.version_id FROM access.grant_revision r
				JOIN access.policy_version v ON v.instance_id=r.instance_id AND v.kind=$3
				AND v.version_id=CASE v.kind WHEN 'role' THEN r.role_id WHEN 'scope' THEN r.scope_id ELSE r.fields_id END
				WHERE r.instance_id=$1 AND r.grant_id=$2 AND r.revision=1 FOR UPDATE OF v NOWAIT`, f.instance, id, kind).Scan(&version)
		}
		for _, kind := range []string{"role", "scope", "fields"} {
			must(t, tryLock(grant, kind))
			var pg *pgconn.PgError
			if err := tryLock(identityGrant, kind); !errors.As(err, &pg) || pg.Code != "55P03" {
				t.Fatalf("identity %s lock missing: %v", kind, err)
			}
		}
		return guard.RecordSessionActivity(f.ctx)
	}))
	firstRevoke(m.managementFixture, m.account, identityGrant)
	firstRevoke(m.managementFixture, m.account, grant)
	check(false, true)
	firstRevoke(m.managementFixture, m.account, history)
	check(false, false)
	// Both deadline checks run on the outer business guard after a wait.
	var expired, expiredRole string
	for _, nested := range []bool{false, true} {
		deadline := time.Now().Add(3 * time.Second).Truncate(time.Microsecond)
		timed := role(a.DirectHire)
		if nested {
			timed = personal
		}
		expired = firstIssue(m.managementFixture, m.account, timed, &deadline)
		e := pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, err := store.Guard(f.ctx, tx, cred)
			if err != nil {
				return err
			}
			if nested {
				auth, _, err := store.Personnel(g.Bind(f.ctx), tx, cred)
				if err != nil {
					return err
				}
				if !auth.Allows("hire.check", p, "name", "document") {
					t.Fatal("pre-expiry identity grant absent")
				}
			} else {
				ok, err := store.EmploymentAllowed(g.Bind(f.ctx), tx, m.account, a.DirectHire, p, x.entity, x.dep, false)
				if err != nil {
					return err
				}
				if !ok {
					t.Fatal("pre-expiry hire grant absent")
				}
			}
			if err := g.ValidateUse(); err != nil {
				return err
			}
			time.Sleep(time.Until(deadline) + 50*time.Millisecond)
			return g.RecordSessionActivity(f.ctx)
		})
		var fault *foundation.Fault
		if !errors.As(e, &fault) || fault.Code != "ACCESS_DENIED" {
			t.Fatalf("nested=%t expired guard %v", nested, e)
		}
	}
	check(false, false)
	// Re-evaluation after waiting must include a second complete grant
	// which had not yet started at the first successful check.
	end := time.Now().Add(5 * time.Second).Truncate(time.Microsecond)
	begins := end.Add(-time.Second)
	firstIssue(m.managementFixture, m.account, personal, &end)
	later := m.cmd(m.root, personal, 200)["target"].(string)
	nextGrant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: later, ConfigID: later, Subject: m.account, Source: "duty", From: &begins}, 200)["target"].(string)
	must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
		g, e := store.Guard(f.ctx, tx, cred)
		if e != nil {
			return e
		}
		auth, _, e := store.Personnel(g.Bind(f.ctx), tx, cred)
		if e != nil {
			return e
		}
		if !auth.At.Before(begins) || !auth.Allows(a.CheckHireIdentity, p, "name", "document") {
			t.Fatal("first identity grant not independently active")
		}
		time.Sleep(time.Until(end) + 50*time.Millisecond)
		return g.RecordSessionActivity(f.ctx)
	}))
	firstRevoke(m.managementFixture, m.account, nextGrant)
	// After the final withdrawal, and on a never-issued role, identity
	// and action remain fixed even without a current holder.
	var oldScope string
	must(t, f.admin.QueryRow(f.ctx, "SELECT scope_id FROM access.management_publication WHERE instance_id=$1 AND version_id=$2", f.instance, issued).Scan(&oldScope))
	change := role(a.DirectHireHistory)
	change.Version.Scope, change.NewScope = oldScope, nil
	change.Version.DefinitionID, change.Version.EffectiveOn, change.Revision = issued, "2099-01-01", 1
	m.cmd(m.root, change, 400)
	unused := m.cmd(m.root, role(a.DirectHire), 200)["target"].(string)
	change = role(a.DirectHire)
	change.NewScope.HirePersonID = other
	change.Version.DefinitionID, change.Version.EffectiveOn, change.Revision = unused, "2099-01-01", 1
	m.cmd(m.root, change, 400)
	identity := m.cmd(m.root, personal, 200)["target"].(string)
	change.Version.DefinitionID = identity
	m.cmd(m.root, change, 400)
	// Simulate the personnel directory withdrawing this identity at its
	// retention limit. Keep the original records and exercise real HTTP paths.
	original := store.GrantPeople
	defer func() { store.GrantPeople = original }()
	store.GrantPeople = func(context.Context, string, []string, string, int, int, bool) (a.QueryCandidates, error) {
		return a.QueryCandidates{}, nil
	}
	for _, path := range []string{"roles?choices=1&pageSize=100", "grants?subject=" + m.account + "&record=" + grant} {
		view := viewMgmt(t, m.root, path)
		output, e := json.Marshal(view)
		must(t, e)
		if bytes.Contains(output, []byte(p)) {
			t.Fatalf("unavailable person in %s", path)
		}
		var found bool
		for _, v := range view.Versions {
			if v.TargetID == p || v.HirePersonID == p {
				t.Fatal("unavailable personnel identity disclosed")
			}
			if v.ID == oldScope {
				found = true
			}
		}
		if !found {
			t.Fatal("missing retained scope", path)
		}
	}
	must(t, f.admin.QueryRow(f.ctx, "SELECT role_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", f.instance, expired).Scan(&expiredRole))
	for _, path := range []string{"grants?subject=" + m.account + "&panel=events", "roles?object=" + expiredRole + "&panel=references"} {
		view := viewMgmt(t, m.root, path)
		if strings.Contains(path, "references") && (view.Impact == nil || !slices.ContainsFunc(view.Impact.References, func(v a.VersionReference) bool {
			return v.ID == expired && v.State == "expired" && strings.Contains(v.Summary, "原人员范围当前不可用")
		})) {
			t.Fatal("missing restricted original reference", view.Impact)
		}
		if strings.Contains(path, "events") && len(view.Events) == 0 {
			t.Fatal("missing historical events")
		}
		output, e := json.Marshal(view)
		must(t, e)
		if bytes.Contains(output, []byte(p)) {
			t.Fatalf("unavailable person in %s", path)
		}
	}
	invalid := role(a.DirectHire)
	invalid.NewScope = nil
	invalid.Version.Scope = oldScope
	m.cmd(m.root, invalid, 403)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: issued, ConfigID: issued, Source: "duty"}, 403)
	t.Logf("unassigned person=%s same-name=%s employer=%s department=%s", p, other, x.entity, x.dep)
}
