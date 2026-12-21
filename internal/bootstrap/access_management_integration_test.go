//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgconn"
)

type managementFixture struct {
	*fixture
	root     *browser
	password string
}

func TestAccessManagementUpgradeRetainsRevokedAssignments(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(n string) bool { return n <= "00058" })))
	init := bootstrap.InitInput{Instance: foundation.NewID(), EnterpriseCode: "TEST", EnterpriseName: "升级对账", Login: "old-reader", Password: foundation.NewID(), ReadOnly: true, DevelopmentFixture: true}
	must(t, bootstrap.Initialize(ctx, pool, init))
	// Create the original using the released 00058 shape before running the current upgrader.
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	var grant, subject string
	must(t, tx.QueryRow(ctx, `SELECT a.grant_id,a.principal_id FROM access.grant_assignment a
		JOIN access.grant_revision r USING (instance_id,grant_id,revision)
		JOIN access.policy_version v ON (v.instance_id,v.kind,v.version_id)=(r.instance_id,'role',r.role_id)
		WHERE a.instance_id=$1 AND v.actions=ARRAY['department.read']`, init.Instance).Scan(&grant, &subject))
	request := foundation.NewID()
	command := access.AssignmentChange{Operation: "revoke", ID: grant, Subject: subject, RequestID: request, ExpectedRevision: 1}
	_, err = tx.Exec(ctx, `INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation,recorded_at,request_id,command)
		SELECT instance_id,grant_id,2,role_id,scope_id,fields_id,'revoke',clock_timestamp(),$3,$4
		FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1`, init.Instance, grant, request, command)
	must(t, err)
	_, err = tx.Exec(ctx, "UPDATE access.grant_assignment SET revision=2 WHERE instance_id=$1 AND grant_id=$2", init.Instance, grant)
	must(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO access.security_event(instance_id,event_id,event_kind,occurred_at,action,decision,reason_code,target_subject_id,request_id)
		VALUES($1,$2,'security_change',clock_timestamp(),'assignment.revoke','allow',$3,$4,$5)`, init.Instance, foundation.NewID(), grant, subject, request)
	must(t, err)
	_, err = tx.Exec(ctx, "UPDATE access.policy_guard SET policy_no=policy_no+1 WHERE instance_id=$1 AND principal_id=$2", init.Instance, subject)
	must(t, err)
	must(t, tx.Commit(ctx))
	snapshot := func() map[string]string {
		var typed bool
		must(t, pool.QueryRow(ctx, "SELECT to_regprocedure('access.original_command(uuid,uuid)') IS NOT NULL").Scan(&typed))
		t.Helper()
		out := map[string]string{}
		for _, table := range []string{"principal", "credential", "policy_guard", "grant_assignment", "grant_revision", "policy_version", "security_event", "bound_permission"} {
			var sum string
			// The complete set and all pre-existing columns are compared inside PostgreSQL.
			row := "to_jsonb(t)"
			switch table {
			case "principal":
				row += " - 'management_owner'"
			case "grant_assignment":
				row += " - ARRAY['attribution','attribution_selection_id']"
			case "grant_revision":
				if typed {
					row += " || jsonb_build_object('command',access.original_command(t.instance_id,t.request_id))"
				}
			case "security_event":
				row += " - ARRAY['session_ref','export_object_type','export_fields','export_rows']"
			}
			must(t, pool.QueryRow(ctx, "SELECT md5(coalesce(jsonb_agg(row ORDER BY row)::text,'[]')) FROM (SELECT "+row+" AS row FROM access."+table+" t) s").Scan(&sum))
			out[table] = sum
		}
		return out
	}
	before := snapshot()
	_, err = pool.Exec(ctx, "CREATE VIEW access.management_publication AS SELECT true")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("expected mid-migration conflict")
	}
	var intact bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('access.management_root') IS NULL
	 AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='access.principal'::regclass AND attname='management_owner')
	 AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id>58 AND is_applied)`).Scan(&intact))
	if !intact || !maps.Equal(before, snapshot()) {
		t.Fatal("failed upgrade changed original ledger, schema or access records")
	}
	_, err = pool.Exec(ctx, "DROP VIEW access.management_publication")
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	}
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	must(t, bootstrap.Initialize(ctx, pool, init))
	must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM access.management_root)
	 AND NOT EXISTS(SELECT FROM access.principal WHERE management_owner IS NOT NULL)
 AND NOT EXISTS(SELECT FROM access.security_event WHERE session_ref IS NOT NULL OR export_object_type IS NOT NULL OR export_fields IS NOT NULL OR export_rows IS NOT NULL)
	 AND NOT EXISTS(SELECT FROM access.bound_permission WHERE action='department.read')
	 AND EXISTS(SELECT FROM access.bound_permission WHERE action='bu.read')`).Scan(&intact))
	if !intact || !maps.Equal(before, snapshot()) {
		t.Fatal("retry or startup changed the old principal, credential, grant, revocation or actor")
	}
	t.Run("deployment-without-API", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "upgrader")
		build := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/upgrader")
		must(t, build.Run())
		dsn := pool.Config().ConnString()
		run := func(connection string, in access.RecoveryCommand) (access.ManagementResult, error) {
			input, err := json.Marshal(in)
			must(t, err)
			cmd := exec.CommandContext(ctx, bin, "-mode", "access-admin")
			cmd.Env = append(os.Environ(), "CHNHCM_ADMIN_DATABASE_URL="+connection, "CHNHCM_INSTANCE_ID="+init.Instance)
			cmd.Stdin = bytes.NewReader(input)
			var result access.ManagementResult
			out, err := cmd.Output()
			if err == nil {
				err = json.Unmarshal(out, &result)
			}
			return result, err
		}
		pw := foundation.NewID()
		must(t, bootstrap.ConfigureLocalRoles(ctx, pool, pw))
		runtimeDSN, err := url.Parse(dsn)
		must(t, err)
		runtimeDSN.User = url.UserPassword("chnhcm_api", pw)
		in := access.RecoveryCommand{Instance: init.Instance, Operation: "bootstrap", Login: init.Login, Request: foundation.NewID(), Operator: "部署运维", Reason: "隔离升级后的本实例引导"}
		if _, err := run(runtimeDSN.String(), in); err == nil {
			t.Fatal("application database role established a protected administrator")
		}
		first, err := run(dsn, in)
		must(t, err)
		wrongInit := init
		wrongInit.Password = foundation.NewID()
		if bootstrap.Initialize(ctx, pool, wrongInit) == nil {
			t.Fatal("appointment without a credential change suppressed the old credential check")
		}
		in.Operation, in.Request, in.ExpectedAdmin, in.Password = "recover", foundation.NewID(), first.Target, foundation.NewID()
		recovered, err := run(dsn, in)
		must(t, err)
		if recovered.Target != first.Target {
			t.Fatal("deployment recovery changed the original principal")
		}
		must(t, bootstrap.Initialize(ctx, pool, init))
		in.Operation, in.Request, in.Login = "handover", foundation.NewID(), "next-security"
		next, err := run(dsn, in)
		must(t, err)
		var safe bool
		must(t, pool.QueryRow(ctx, `SELECT principal_id=$1 AND NOT EXISTS(SELECT FROM access.bound_permission WHERE action='department.read')
		 FROM access.management_root WHERE instance_id=$2`, next.Target, init.Instance).Scan(&safe))
		if !safe || next.Target == first.Target {
			t.Fatal("deployment handover restored withdrawn business access or retained the wrong appointment")
		}
	})
}

func managed(t *testing.T) *managementFixture {
	t.Helper()
	f := fresh(t)
	password := foundation.NewID()
	in := access.RecoveryCommand{Instance: f.instance, Request: foundation.NewID(), Operation: "bootstrap", Login: "security", Password: password, Reason: "首次引导测试", Operator: "隔离实例维护员", MaxProxyDays: new(7)}
	// Two deployment connections with the same identity must observe one original appointment.
	var wg sync.WaitGroup
	results := make([]access.ManagementResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = bootstrap.RecoverManagement(context.Background(), f.admin, f.instance, in)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		must(t, err)
	}
	if results[0] != results[1] || f.scalar("SELECT count(*) FROM access.management_root") != 1 {
		t.Fatal("first administrator appointment diverged")
	}
	in.Request = foundation.NewID()
	if _, e := bootstrap.RecoverManagement(f.ctx, f.admin, f.instance, in); e == nil {
		t.Fatal("second initial administrator admitted")
	}
	return &managementFixture{f, f.login("security", password), password}
}
func (m *managementFixture) cmd(who *browser, c access.ManagementCommand, want int) map[string]any {
	m.t.Helper()
	if c.Request == "" {
		c.Request = foundation.NewID()
	}
	if c.Instance == "" {
		c.Instance = m.instance
	}
	return who.call("POST", "/api/v1/access/commands", c, "", want)
}
func viewMgmt(t *testing.T, who *browser, path string) access.ManagementView {
	t.Helper()
	v := who.call("GET", "/api/v1/access/"+path, nil, "", 200)
	raw, e := json.Marshal(v)
	must(t, e)
	var out access.ManagementView
	must(t, json.Unmarshal(raw, &out))
	return out
}
func (m *managementFixture) create(login, owner, pwd string) string {
	return m.cmd(m.root, access.ManagementCommand{Operation: "account.create", Login: login, Owner: owner, Password: pwd}, 200)["target"].(string)
}
func TestAccessManagementAccountsAndRecovery(t *testing.T) {
	m := managed(t)
	root := m.root
	id := foundation.NewID
	pwd := id()
	old := access.ManagementCommand{Request: id(), Operation: "account.create", Login: "ordinary", Display: "本地经办人", Owner: m.instance, Password: pwd}
	result := m.cmd(root, old, 200)
	subject := result["target"].(string)
	if m.cmd(root, old, 200)["at"] != result["at"] {
		t.Fatal("replay lost original result")
	}
	old.Password = id()
	m.cmd(root, old, 409)
	first, second := m.login("ordinary", pwd), m.login("ordinary", pwd)
	if m.scalar("SELECT count(*) FROM access.grant_assignment WHERE principal_id=$1", subject) != 0 {
		t.Fatal("implicit business grants")
	}
	first.call("GET", "/api/v1/access/accounts", nil, "", 403)
	view := viewMgmt(t, root, "accounts?subject="+subject)
	if len(view.Events) != 1 || view.Events[0].Actor != "security" {
		t.Fatal("missing account origin", view.Events)
	}
	cmd := access.ManagementCommand{Operation: "account.reset", Subject: subject, Revision: view.Accounts[0].Revision, Request: id(), Password: id()}
	m.cmd(root, cmd, 200)
	m.cmd(root, cmd, 200)
	for _, b := range []*browser{first, second} {
		b.call("GET", "/api/v1/session", nil, "", 401)
	}
	first.call("POST", "/api/v1/session/login", map[string]string{"login": "ordinary", "password": pwd}, "", 401)
	first, second = m.login("ordinary", cmd.Password), m.login("ordinary", cmd.Password)
	first.call("GET", "/api/v1/departments", nil, "", 403)
	rev := viewMgmt(t, root, "accounts?subject="+subject).Accounts[0].Revision
	m.cmd(root, access.ManagementCommand{Operation: "account.disable", Subject: subject, Revision: rev - 1}, 409)
	m.cmd(root, access.ManagementCommand{Operation: "account.disable", Subject: subject, Revision: rev}, 200)
	first.call("GET", "/api/v1/session", nil, "", 401)
	second.call("GET", "/api/v1/session", nil, "", 401)
	first.call("POST", "/api/v1/session/login", map[string]string{"login": "ordinary", "password": cmd.Password}, "", 401)
	m.cmd(root, access.ManagementCommand{Operation: "account.enable", Subject: subject, Revision: rev + 1}, 200)
	first.call("GET", "/api/v1/session", nil, "", 401)
	m.login("ordinary", cmd.Password)
	m.cmd(root, access.ManagementCommand{Operation: "account.disable", Subject: root.subject, Revision: 1}, 403)
	// Completion lookup exposes status only, and a fenced missing submission can never mutate later.
	receipt := root.call("POST", "/api/v1/access/submissions/"+cmd.Request+"/resolve", nil, "", 200)
	raw, _ := json.Marshal(receipt)
	if strings.Contains(string(raw), cmd.Password) || receipt["target"] != subject || receipt["at"] == nil {
		t.Fatal("invalid credential receipt")
	}
	missing := id()
	root.call("POST", "/api/v1/access/submissions/"+missing+"/resolve", nil, "", 200)
	cmd.Request = missing
	m.cmd(root, cmd, 409)
	first = m.login("ordinary", cmd.Password)
	recovery := access.RecoveryCommand{Instance: m.instance, Request: id(), Operation: "handover", ExpectedAdmin: root.subject, Login: "ordinary", Operator: "值班运维", Reason: "客户管理员交接", MaxProxyDays: new(7)}
	_, err := bootstrap.RecoverManagement(m.ctx, m.admin, m.instance, recovery)
	must(t, err)
	root.call("GET", "/api/v1/session", nil, "", 401)
	first.call("GET", "/api/v1/session", nil, "", 401)
	if err := bootstrap.ChangeAccess(m.ctx, m.admin, bootstrap.AccessChange{Instance: m.instance, Login: "ordinary", Operation: "disable"}); err == nil {
		t.Fatal("deployment account change disabled current root")
	}
	former := m.login("security", m.password)
	former.call("GET", "/api/v1/access/accounts", nil, "", 403)
	next := m.login("ordinary", cmd.Password)
	next.call("GET", "/api/v1/access/accounts", nil, "", 200)
	next.call("GET", "/api/v1/access/submissions/"+old.Request, nil, "", 404)
	recovery.Operation = "recover"
	recovery.Request = id()
	if _, err = bootstrap.RecoverManagement(m.ctx, m.admin, m.instance, recovery); err == nil {
		t.Fatal("stale root recovered")
	}
	recovery.ExpectedAdmin = subject
	recovery.Password = id()
	_, err = bootstrap.RecoverManagement(m.ctx, m.admin, m.instance, recovery)
	must(t, err)
	next.call("GET", "/api/v1/session", nil, "", 401)
	recovered := m.login("ordinary", recovery.Password)
	history := viewMgmt(t, recovered, "accounts?subject="+subject).Events
	if len(history) != 6 || history[0].Actor != "值班运维" || history[len(history)-1].Actor != "security" {
		t.Fatal("actor history lost", history)
	}
}

func TestAccessManagementDelegationAndSharedVersions(t *testing.T) {
	m := managed(t)
	id := foundation.NewID
	// Normal business entry prepares two BU identities. The security administrator has no business grants.
	operator := m.login("admin", m.fixture.password)
	for _, code := range []string{"MGMTBUA", "MGMTBUB"} {
		operator.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), id(), 201)
	}
	v := viewMgmt(t, m.root, "roles")
	var a, b string
	for _, o := range v.Targets {
		if o.Code == "MGMTBUA" {
			a = o.ID
		}
		if o.Code == "MGMTBUB" {
			b = o.ID
		}
	}
	if a == "" || b == "" {
		t.Fatal("missing management BU identities")
	}
	pwd := id()
	alice := m.create("alice", a, pwd)
	bob := m.create("bob", b, id())
	limitedID := m.create("limited", a, pwd)
	limited := m.login("limited", pwd)
	pub := func(d access.Definition, s, f *access.Definition) string {
		operation := "version.publish"
		if d.Kind == "role" {
			operation = "role.add"
			if d.EffectiveOn == "" {
				d.EffectiveOn = "1900-01-01"
			}
		}
		return m.cmd(m.root, access.ManagementCommand{Operation: operation, Revision: d.Number, Version: &d, NewScope: s, NewFields: f}, 200)["target"].(string)
	}
	r := pub(access.Definition{Kind: "role", Name: "甲部门读取", Actions: []string{"department.read"}}, &access.Definition{Kind: "scope", Name: "甲", TargetKind: "bu", TargetID: a}, &access.Definition{Kind: "fields", Name: "身份", Read: []string{"code", "name"}})
	v = viewMgmt(t, m.root, "roles?object="+r)
	var def access.Definition
	for _, d := range v.Versions {
		if d.ID == r {
			def = d
		}
	}
	// These separate version identities describe the same ceiling. Retirement cannot fail merely because the administrator references the version.
	ceilingRole := pub(access.Definition{Kind: "role", Name: "独立管理上限", Actions: []string{"department.read"}}, &access.Definition{Kind: "scope", Name: "上限甲", TargetKind: "bu", TargetID: a}, &access.Definition{Kind: "fields", Name: "上限身份", Read: []string{"code", "name"}})
	var ceiling access.Definition
	for _, d := range viewMgmt(t, m.root, "roles?object="+ceilingRole).Versions {
		if d.ID == ceilingRole {
			ceiling = d
		}
	}
	l := access.ManagementLimit{Owner: a, Rights: []string{"account", "role", "policy", "assign"}, Role: ceilingRole, Scope: ceiling.Scope, Fields: ceiling.Fields, MaxProxyDays: 1}
	issued := m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: limitedID, Limit: &l}, 200)
	mandate := issued["target"].(string)
	issuedAt, err := time.Parse(time.RFC3339Nano, issued["at"].(string))
	must(t, err)
	duties := viewMgmt(t, m.root, "grants?subject="+limitedID+"&panel=mandates").Mandates
	if len(duties) != 1 || duties[0].ID != mandate || duties[0].IssuedAt == nil || !duties[0].IssuedAt.Equal(issuedAt) {
		t.Fatal("委派详情没有定位原签发时刻", duties)
	}
	limited.call("GET", "/api/v1/departments", nil, "", 403)
	limited.call("GET", "/api/v1/access/grants?subject="+bob, nil, "", 403)
	candidates := viewMgmt(t, limited, "accounts")
	for _, p := range candidates.Accounts {
		if p.Owner != a {
			t.Fatal("out-of-scope identity disclosed")
		}
	}
	m.cmd(limited, access.ManagementCommand{Operation: "account.create", Owner: b, Login: "outside", Password: id()}, 403)
	m.cmd(limited, access.ManagementCommand{Operation: "account.reset", Subject: alice, Revision: 1, Password: id()}, 403)
	m.cmd(limited, access.ManagementCommand{Operation: "grant.issue", Subject: limitedID, Role: r, Scope: def.Scope, Fields: def.Fields, Source: "duty"}, 403)
	// Directory counts in this scenario require a grant whose start is already past.
	activeFrom := time.Now().UTC().Add(-time.Minute)
	issue := access.ManagementCommand{Operation: "grant.issue", Subject: alice, Role: r, Scope: def.Scope, Fields: def.Fields, Source: "duty", From: &activeFrom}
	own := m.cmd(limited, issue, 200)["target"].(string)
	issue.Source = "proxy"
	later := time.Now().Add(48 * time.Hour)
	issue.Until = &later
	m.cmd(limited, issue, 403)
	later = time.Now().Add(time.Hour)
	proxy := m.cmd(limited, issue, 200)["target"].(string)
	revoke := access.ManagementCommand{Operation: "grant.revoke", Subject: alice, ID: proxy, Revision: 1}
	m.cmd(limited, revoke, 200)
	if m.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1 AND action='department.read'", alice) != 1 {
		t.Fatal("single revoke lost overlapping duty")
	}
	moved := m.create("move-account", a, id())
	move := access.ManagementCommand{Operation: "account.move", Subject: moved, Owner: b, Revision: 1}
	m.cmd(limited, move, 403)
	m.cmd(m.root, move, 200)
	history := viewMgmt(t, m.root, "accounts?subject="+moved).Events
	if len(history) != 2 || history[0].PreviousOwner != a || history[0].AssignedOwner != b || history[1].AssignedOwner != a {
		t.Fatal("account ownership history lost")
	}
	limited.call("GET", "/api/v1/access/accounts?subject="+moved, nil, "", 403)
	future := time.Now().Add(time.Hour)
	issue.Subject = bob
	issue.Source = "duty"
	issue.From = &future
	issue.Until = nil
	m.cmd(limited, issue, 403)
	futureID := m.cmd(m.root, issue, 200)["target"].(string)
	scheduled := viewMgmt(t, m.root, "grants?subject="+bob+"&record="+futureID).Grants
	if len(scheduled) != 1 || !strings.Contains(scheduled[0].Explanation, "开始日") {
		t.Fatal("future grant not explained")
	}
	// A role change reaches all holders. A limited manager cannot change a role held in another BU.
	visible := viewMgmt(t, limited, "roles?object="+r+"&panel=references&state=impact").Impact
	if visible == nil || visible.Token != "" || len(visible.References) != 1 || visible.References[0].Subject != alice {
		t.Fatalf("reference boundary: %+v", visible)
	}
	impact := viewMgmt(t, m.root, "roles?object="+ceilingRole+"&panel=references&state=impact").Impact
	if impact == nil || impact.Mandates != 1 || impact.References[0].ID != mandate {
		t.Fatal("missing management mandate", impact)
	}
	for _, pair := range [][2]string{{"scope", def.Scope}, {"fields", def.Fields}} {
		m.cmd(limited, access.ManagementCommand{Operation: "version.disable", Version: &access.Definition{Kind: pair[0]}, ID: pair[1], Revision: 1}, 403)
	}
	today := time.Now().In(foundation.Shanghai).Format(time.DateOnly)
	d := def
	d.EffectiveOn = today
	d.RecordID = ""
	d.Actions = []string{"department.read", "department.history.read"}
	cmd := access.ManagementCommand{Operation: "role.add", Version: &d, Revision: def.Number}
	m.cmd(limited, cmd, 403)
	m.cmd(m.root, cmd, 200)
	if m.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1 AND action='department.history.read'", alice) != 1 {
		t.Fatal("existing grant did not acquire today's role permissions")
	}
	m.cmd(m.root, access.ManagementCommand{Operation: "grant.adopt", Subject: alice, ID: own, Revision: 1, Role: r}, 400)
	m.cmd(limited, access.ManagementCommand{Operation: "account.disable", Subject: alice, Revision: 5}, 403)
	events := viewMgmt(t, m.root, "grants?subject="+alice+"&panel=events&record="+own)
	if len(events.Events) != 1 || !strings.Contains(events.Events[0].After, "甲部门读取") {
		t.Fatalf("original issue missing: %+v", events.Events)
	}
	old := viewMgmt(t, m.root, "grants?subject="+alice+"&source=proxy&state=revoked&record="+proxy)
	if len(old.Grants) != 1 || !strings.Contains(old.Grants[0].Explanation, "已撤销") {
		t.Fatal("lost original revoke explanation")
	}
	if old.Total != 1 || old.Grants[0].ID != proxy || old.Grants[0].CanRevoke {
		t.Fatal("lost revoked grant")
	}
	detail := viewMgmt(t, m.root, "roles?object="+r)
	last := detail.RoleRecords[len(detail.RoleRecords)-1]
	last.Inactive = true
	m.cmd(m.root, access.ManagementCommand{Operation: "role.correct", ID: last.ID, Version: &last, Revision: 2}, 200)
	limited.call("GET", "/api/v1/access/accounts", nil, "", 200)
	if m.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1 AND action='department.read'", bob) != 0 {
		t.Fatal("future reference survived retirement")
	}
	if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", own) != 1 {
		t.Fatal("original grant binding lost")
	}
	// Even a writer with direct table access cannot change the original ceiling
	// while revoking it, reinstate it, or erase the original mandate.
	rejectChange := func(query string) {
		t.Helper()
		_, err := m.admin.Exec(m.ctx, query, m.instance, mandate)
		var constraint *pgconn.PgError
		if !errors.As(err, &constraint) || constraint.Code != "23514" || constraint.Message != "management mandate terms are immutable" {
			t.Fatalf("expected the mandate terms to be protected, got %v", err)
		}
	}
	rejectChange("UPDATE access.management_mandate SET max_proxy_days=2,revoked_at=clock_timestamp() WHERE instance_id=$1 AND id=$2")
	withdraw := access.ManagementCommand{Operation: "mandate.revoke", Request: id(), Subject: limitedID, ID: mandate}
	m.cmd(m.root, withdraw, 200)
	m.cmd(m.root, withdraw, 200)
	limited.call("GET", "/api/v1/access/accounts", nil, "", 403)
	withdraw.Request = id()
	m.cmd(m.root, withdraw, 409)
	rejectChange("UPDATE access.management_mandate SET revoked_at=NULL WHERE instance_id=$1 AND id=$2")
	rejectChange("DELETE FROM access.management_mandate WHERE instance_id=$1 AND id=$2")
}

func TestAccessManagementScopedCredentialAndExpiry(t *testing.T) {
	m := managed(t)
	id := foundation.NewID
	v := viewMgmt(t, m.root, "roles")
	var ent string
	for _, target := range v.Targets {
		if target.Kind == "enterprise" {
			ent = target.ID
		}
	}
	r := m.cmd(m.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: "经办名单", Actions: []string{"department.read"}}, NewScope: &access.Definition{Kind: "scope", Name: "本企业", TargetKind: "enterprise", TargetID: ent}, NewFields: &access.Definition{Kind: "fields", Name: "名称", Read: []string{"name"}}}, 200)["target"].(string)
	var def access.Definition
	for _, item := range viewMgmt(t, m.root, "roles?object="+r).Versions {
		if item.ID == r {
			def = item
		}
	}
	pwd := id()
	manager := m.create("credential-owner", m.instance, pwd)
	subject := m.create("clerk", m.instance, id())
	clerk := m.login("credential-owner", pwd)
	ceiling := access.ManagementLimit{Owner: m.instance, Rights: []string{"credential"}, Role: r, Scope: def.Scope, Fields: def.Fields, MaxProxyDays: 7}
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: manager, Limit: &ceiling}, 200)
	m.cmd(clerk, access.ManagementCommand{Operation: "account.create", Login: "wrong", Owner: m.instance, Password: id()}, 403)
	m.cmd(clerk, access.ManagementCommand{Operation: "account.disable", Subject: subject, Revision: 1}, 403)
	reset := access.ManagementCommand{Request: id(), Operation: "account.reset", Subject: subject, Revision: 1, Password: id()}
	m.cmd(clerk, reset, 200)
	clerk.call("GET", "/api/v1/access/submissions/"+reset.Request, nil, "", 200)
	m.login("clerk", reset.Password)
	// Establish the original initialized account's owner explicitly. Personnel and other legacy actions exceed this mandate.
	legacy := m.login("reader", m.fixture.readPassword)
	a := viewMgmt(t, m.root, "accounts?subject="+legacy.subject).Accounts[0]
	m.cmd(m.root, access.ManagementCommand{Operation: "account.move", Subject: a.ID, Revision: a.Revision, Owner: m.instance}, 200)
	reset.Subject, reset.Revision, reset.Request = a.ID, a.Revision+1, id()
	m.cmd(clerk, reset, 403)
	m.cmd(m.root, reset, 200)
	legacy.call("GET", "/api/v1/session", nil, "", 401)
	must(t, bootstrap.Initialize(m.ctx, m.admin, bootstrap.InitInput{Instance: m.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Start: "2020-01-01", Login: "reader", Password: m.fixture.readPassword, ReadOnly: true}))
	legacy.call("POST", "/api/v1/session/login", map[string]string{"login": "reader", "password": m.fixture.readPassword}, "", 401)
	if m.login("reader", reset.Password).subject != a.ID {
		t.Fatal("startup changed credential or stable identity")
	}
	// Hold the account insertion after the delegated session and ceiling are checked, then cross its absolute end.
	until := time.Now().Add(2 * time.Second)
	ceiling.Rights = []string{"account"}
	ceiling.Until = &until
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: manager, Limit: &ceiling}, 200)
	tx, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer tx.Rollback(m.ctx)
	_, e = tx.Exec(m.ctx, "LOCK access.principal IN SHARE MODE")
	must(t, e)
	done := make(chan int, 1)
	go func() {
		s, _, _ := clerk.response("POST", "/api/v1/access/commands", access.ManagementCommand{Instance: m.instance, Request: id(), Operation: "account.create", Login: "late-account", Owner: m.instance, Password: id()}, "")
		done <- s
	}()
	deadline := time.Now().Add(time.Second)
	for m.scalar("SELECT count(*) FROM pg_stat_activity WHERE usename='chnhcm_api' AND $1=ANY(pg_blocking_pids(pid))", int(tx.Conn().PgConn().PID())) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("management write did not reach blocker")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var stored, released time.Time
	must(t, tx.QueryRow(m.ctx, "SELECT valid_until FROM access.management_mandate WHERE instance_id=$1 AND principal_id=$2 AND rights=ARRAY['account']", m.instance, manager).Scan(&stored))
	_, e = tx.Exec(m.ctx, "SELECT pg_sleep_until($1::timestamptz)", stored)
	must(t, e)
	must(t, tx.QueryRow(m.ctx, "SELECT clock_timestamp()").Scan(&released))
	now := time.Now()
	t.Logf("委派截止 %s，释放前数据库时刻 %s，服务时刻 %s", stored.UTC(), released.UTC(), now.UTC())
	if released.Before(stored) || now.Before(stored) {
		t.Fatal("release precondition is before the stored mandate expiry")
	}
	must(t, tx.Commit(m.ctx))
	status := <-done
	rows := m.scalar("SELECT count(*) FROM access.principal WHERE normalized_login='late-account'")
	if status != 403 || rows != 0 {
		t.Fatalf("after stored deadline: HTTP %d, committed accounts %d", status, rows)
	}
}

func TestAccessManagementCountryNameFieldInOriginalGrants(t *testing.T) {
	m := managed(t)
	m.exec(`UPDATE access.subject_grant g
		SET read_fields=ARRAY['name','nameEn'],write_fields=ARRAY['name','nameEn']
		FROM access.principal p WHERE p.instance_id=g.instance_id AND p.principal_id=g.principal_id
		AND p.instance_id=$1 AND p.login='admin' AND g.action IN ('country.record.correct','geoarea.record.correct')`, m.instance)
	var subject, countryGrant, geoGrant, sharedFields string
	for _, action := range []string{"country.record.correct", "geoarea.record.correct"} {
		var grant, fields string
		must(t, m.admin.QueryRow(m.ctx, `SELECT p.principal_id::text,g.grant_id::text,b.fields_id::text
			FROM access.principal p JOIN access.subject_grant g USING(instance_id,principal_id)
			JOIN access.grant_revision b USING(instance_id,grant_id)
			WHERE p.instance_id=$1 AND p.login='admin' AND g.action=$2 ORDER BY b.revision DESC LIMIT 1`, m.instance, action).Scan(&subject, &grant, &fields))
		view := viewMgmt(t, m.root, "grants?subject="+subject+"&q="+grant)
		if len(view.Grants) != 1 || view.Grants[0].ID != grant {
			t.Fatal("original assignment missing", action)
		}
		idx := slices.IndexFunc(view.Versions, func(d access.Definition) bool { return d.Kind == "fields" && d.ID == fields })
		if idx < 0 {
			t.Fatal("original field policy missing", action)
		}
		for _, projection := range [][]string{view.Versions[idx].Read, view.Versions[idx].Write, view.Grants[0].Read, view.Grants[0].Write} {
			if !slices.Contains(projection, "name") || slices.Contains(projection, "nameEn") != (action == "country.record.correct") || slices.Contains(projection, "englishName") {
				t.Fatalf("%s field policy: %v", action, projection)
			}
		}
		if m.scalar(`SELECT count(*) FROM access.policy_version WHERE instance_id=$1 AND kind='fields' AND version_id=$2 AND 'nameEn'=ANY(read_fields) AND 'nameEn'=ANY(write_fields)`, m.instance, fields) != 1 {
			t.Fatal("original policy evidence missing", action)
		}
		if action == "country.record.correct" {
			countryGrant, sharedFields = grant, fields
		} else {
			geoGrant = grant
		}
	}
	// Migration 00058 shares field versions with identical original field sets.
	m.exec(`WITH next AS (UPDATE access.grant_assignment SET revision=revision+1 WHERE instance_id=$1 AND grant_id=$2 RETURNING instance_id,grant_id,revision)
		INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation)
		SELECT n.instance_id,n.grant_id,n.revision,b.role_id,b.scope_id,$3,'adopt' FROM next n JOIN access.grant_revision b
		ON b.instance_id=n.instance_id AND b.grant_id=n.grant_id AND b.revision=n.revision-1`, m.instance, geoGrant, sharedFields)
	mixed := viewMgmt(t, m.root, "grants?subject="+subject+"&version="+sharedFields)
	if len(mixed.Grants) != 2 {
		t.Fatal("shared field policy did not locate both grants")
	}
	for _, g := range mixed.Grants {
		for _, fields := range [][]string{g.Read, g.Write} {
			if g.Fields != sharedFields || !slices.Contains(fields, "name") || slices.Contains(fields, "nameEn") != (g.ID == countryGrant) {
				t.Fatal("shared policy crossed grant boundaries", g.ID, fields)
			}
		}
	}
	for _, d := range mixed.Versions {
		if d.Kind == "fields" && (slices.Contains(d.Read, "nameEn") || slices.Contains(d.Write, "nameEn")) {
			t.Fatal("shared field list exposed a country-specific field")
		}
	}
}

func TestAccessGrantWorkspacePagingAndOriginalReceipt(t *testing.T) {
	m := managed(t)
	id := foundation.NewID
	pwd := id()
	operator := m.create("grant-operator", m.instance, pwd)
	subject := m.create("grant-recipient", m.instance, pwd)
	m.login("grant-recipient", pwd)
	var enterprise string
	for _, a := range viewMgmt(t, m.root, "roles").Targets {
		if a.Kind == "enterprise" {
			enterprise = a.ID
		}
	}
	role := m.cmd(m.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: "同名授予", Actions: []string{"department.read"}}, NewScope: &access.Definition{Kind: "scope", Name: "企业范围", TargetKind: "enterprise", TargetID: enterprise}, NewFields: &access.Definition{Kind: "fields", Name: "编码", Read: []string{"code"}}}, 200)["target"].(string)
	var published access.Definition
	for _, d := range viewMgmt(t, m.root, "roles?object="+role).Versions {
		if d.ID == role {
			published = d
		}
	}
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: operator, Limit: &access.ManagementLimit{Owner: m.instance, Rights: []string{"assign"}, Role: role, Scope: published.Scope, Fields: published.Fields, MaxProxyDays: 1}}, 200)
	limited := m.login("grant-operator", pwd)
	from := time.Now().UTC().Truncate(time.Second)
	cmd := access.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, Scope: published.Scope, Fields: published.Fields, Source: "duty", From: &from}
	firstRequest := id()
	cmd.Request = firstRequest
	original := m.cmd(limited, cmd, 200)["target"].(string)
	for range 22 {
		cmd.Request = id()
		m.cmd(limited, cmd, 200)
	}
	path := "grants?subject=" + subject
	visible := viewMgmt(t, limited, path)
	if visible.Total != 23 || len(visible.Grants) != 20 || !visible.Grants[0].Distinguish || len(visible.Events) != 0 || len(visible.Versions) != 3 {
		t.Fatalf("unbounded or ambiguous first page: %d/%d", len(visible.Grants), visible.Total)
	}
	second := viewMgmt(t, limited, path+"&page=1")
	if second.Total != 23 || second.Page != 1 || len(second.Grants) != 3 {
		t.Fatal("invalid final page", second.Page, second.Total, len(second.Grants))
	}
	anchor := second.Grants[2].ID
	lastSeen := func() time.Time {
		var stamp time.Time
		must(t, m.admin.QueryRow(m.ctx, "SELECT last_seen_at FROM access.session WHERE principal_id=$1", subject).Scan(&stamp))
		return stamp
	}
	before := lastSeen()
	located := viewMgmt(t, limited, path+"&record="+anchor)
	if !before.Equal(lastSeen()) || !strings.Contains(located.Grants[2].Explanation, "此份许可生效中") {
		t.Fatal("explanation missing or target session updated")
	}
	for _, row := range append(second.Grants, located.Grants[:2]...) {
		if row.Explanation != "" {
			t.Fatal("explanation returned for an unselected grant")
		}
	}
	if located.Page != 1 || located.Grants[2].ID != anchor {
		t.Fatal("record link did not locate its page")
	}
	events := viewMgmt(t, limited, path+"&panel=events")
	if events.Total != 23 || len(events.Events) != 20 || events.Events[0].Request == firstRequest {
		t.Fatal("invalid event page")
	}
	// Predicates cover the whole authorized history, including receipts on page two.
	for _, filter := range []string{"action&q=grant.issue", "actor&q=GRANT-OPER"} {
		last := viewMgmt(t, limited, path+"&panel=events&page=1&logField="+filter)
		if last.Total != 23 || len(last.Events) != 3 || last.Events[2].Request != firstRequest {
			t.Fatalf("filtered history lost original receipt: %s, total %d", filter, last.Total)
		}
	}
	allEvents := viewMgmt(t, limited, path+"&panel=events&pageSize=100")
	day := allEvents.Events[0].At.In(foundation.Shanghai).Format(time.DateOnly)
	wantOnDay := []string{}
	for _, event := range allEvents.Events {
		if event.At.In(foundation.Shanghai).Format(time.DateOnly) == day {
			wantOnDay = append(wantOnDay, event.ID)
		}
	}
	onDay := viewMgmt(t, limited, path+"&panel=events&pageSize=100&logField=recordedAt&q="+day)
	if onDay.Total != len(wantOnDay) || len(onDay.Events) != len(wantOnDay) {
		t.Fatal("record-date condition did not match the authorized day", onDay.Total, len(wantOnDay))
	}
	for i, event := range onDay.Events {
		if event.ID != wantOnDay[i] {
			t.Fatal("wrong event on recorded date", event.ID)
		}
	}
	if none := viewMgmt(t, limited, path+"&panel=events&logField=action&q=grant.revoke"); none.Total != 0 || len(none.Events) != 0 {
		t.Fatal("nonmatching grant event returned")
	}
	scopes := viewMgmt(t, m.root, "roles?versionKind=scope")
	if len(scopes.Versions) == 0 {
		t.Fatal("created scope missing from scope directory")
	}
	for _, def := range scopes.Versions {
		if def.Kind != "scope" {
			t.Fatal("mixed definition kinds", def.Kind)
		}
	}
	for _, detail := range []string{"accounts?subject=" + subject, "roles?object=" + role} {
		all := viewMgmt(t, m.root, detail+"&panel=events")
		if all.Total < 1 {
			t.Fatal("missing object history", detail)
		}
		none := viewMgmt(t, m.root, detail+"&panel=events&logField=actor&q=absent-operator")
		if len(none.Events) != 0 || none.Total != 0 {
			t.Fatal("object history ignored filter", detail)
		}
	}
	got := limited.call("POST", "/api/v1/access/submissions/"+firstRequest+"/resolve", nil, "", 200)
	if got["target"] != original {
		t.Fatal("original receipt outside the visible page disappeared")
	}
	limited.call("GET", "/api/v1/access/"+path+"&panel=mandates", nil, "", 403)
	delegateID := m.create("mandates-only", m.instance, pwd)
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: delegateID, Limit: &access.ManagementLimit{Owner: m.instance, Rights: []string{"delegate"}, Role: role, Scope: published.Scope, Fields: published.Fields, MaxProxyDays: 1}}, 200)
	delegate := m.login("mandates-only", pwd)
	directory := viewMgmt(t, delegate, "grants?q=grant-recipient")
	workspace := viewMgmt(t, delegate, path)
	if len(directory.Accounts) != 1 || directory.Accounts[0].ActiveGrants != nil || workspace.Panel != "mandates" || len(workspace.Grants) != 0 || workspace.Total != 0 {
		t.Fatal("delegate-only administrator received business grants or counts")
	}
	delegate.call("GET", "/api/v1/access/"+path+"&panel=grants&record="+anchor, nil, "", 403)
	revision := m.scalar("SELECT policy_no FROM access.policy_guard WHERE principal_id=$1", subject)
	m.cmd(m.root, access.ManagementCommand{Operation: "account.disable", Subject: subject, Revision: int64(revision)}, 200)
	disabled := viewMgmt(t, limited, path+"&record="+anchor).Grants[2]
	if disabled.State != "active" || !strings.Contains(disabled.Explanation, "账号当前不可用") {
		t.Fatal("account state replaced the grant state")
	}
	if history := viewMgmt(t, delegate, path+"&panel=events"); history.Total != 0 {
		t.Fatal("business-grant history disclosed to mandate manager")
	}

	// The root administrator issues the business grant. The recipient can
	// inspect it within their delegated scope but cannot issue one to self.
	cmd.Request, cmd.Subject = id(), operator
	own := m.cmd(m.root, cmd, 200)["target"].(string)
	m.login("grant-operator", pwd)
	type snapshot struct {
		active, other               time.Time
		policy, revisions, versions int
	}
	state := func() (v snapshot) {
		t.Helper()
		must(t, m.admin.QueryRow(m.ctx, `SELECT
		 (array_agg(last_seen_at ORDER BY created_at))[1], (array_agg(last_seen_at ORDER BY created_at))[2],
		 (SELECT policy_no FROM access.policy_guard WHERE principal_id=$1),
		 (SELECT count(*) FROM access.grant_revision), (SELECT count(*) FROM access.policy_version)
		 FROM access.session WHERE principal_id=$1 AND revoked_at IS NULL HAVING count(*)=2`, operator).Scan(&v.active, &v.other, &v.policy, &v.revisions, &v.versions))
		return
	}
	prior := state()
	self := viewMgmt(t, limited, "grants?subject="+operator+"&record="+own)
	after := state()
	if len(self.Grants) != 1 || self.Grants[0].ID != own || self.Grants[0].Explanation == "" || !after.active.After(prior.active) || !after.other.Equal(prior.other) || after.policy != prior.policy || after.versions != prior.versions || after.revisions != prior.revisions {
		t.Fatal("viewing own grant changed another session or business versions", prior, after)
	}

	// In this disposable database only, reject the session update at
	// m.finish after the selected grant and its explanation were prepared.
	m.exec("ALTER TABLE access.session ADD CONSTRAINT test_grant_finish CHECK(false) NOT VALID")
	rejected, e := m.runtime.Management.ManagementView(m.ctx, resultCredentials(t, limited), access.ManagementQuery{Area: "grants", Subject: operator, Record: own})
	m.exec("ALTER TABLE access.session DROP CONSTRAINT test_grant_finish")
	checkNoResult(t, rejected, e, nil)
	if !strings.Contains(e.Error(), "test_grant_finish") || state() != after {
		t.Fatal("grant read failed before final session check or changed state", e)
	}

}

// Two original personal grants follow one stable role across scheduled changes.
// The HTTP calls reuse the same signed-in sessions throughout.
func TestRoleEffectiveDatesFollowExistingGrants(t *testing.T) {
	m := managed(t)
	today := time.Now().In(foundation.Shanghai)
	future := today.AddDate(0, 0, 2).Format(time.DateOnly)
	yesterday := today.AddDate(0, 0, -1).Format(time.DateOnly)
	root := m.root
	r := access.Definition{Kind: "role", Name: "部门日常查阅", Actions: []string{"department.read"}, EffectiveOn: "1900-01-01"}
	roles := viewMgmt(t, root, "roles")
	var enterprise string
	for _, v := range roles.Targets {
		if v.Kind == "enterprise" {
			enterprise = v.ID
			break
		}
	}
	if enterprise == "" {
		t.Fatal("enterprise target missing")
	}
	create := access.ManagementCommand{Operation: "role.add", Version: &r, NewScope: &access.Definition{Kind: "scope", Name: "企业部门", TargetKind: "enterprise", TargetID: enterprise}, NewFields: &access.Definition{Kind: "fields", Name: "部门名称", Read: []string{"name"}}}
	role := m.cmd(root, create, 200)["target"].(string)
	var sessions []*browser
	var issues []string
	for _, name := range []string{"role-dates-wang", "role-dates-xu"} {
		pw := foundation.NewID()
		subject := m.create(name, m.instance, pw)
		sessions = append(sessions, m.login(name, pw))
		id := m.cmd(root, access.ManagementCommand{Operation: "grant.issue", Subject: subject, Source: "duty", Role: role}, 200)["target"].(string)
		issues = append(issues, id)
	}
	works := func(status int) {
		t.Helper()
		for _, s := range sessions {
			s.call("GET", "/api/v1/departments", nil, "", status)
		}
	}
	works(200)
	view := func() access.ManagementView { return viewMgmt(t, root, "roles?object="+role) }
	original := view().RoleRecords[0]
	schedule := original
	schedule.RecordID = ""
	schedule.EffectiveOn = future
	schedule.Inactive = true
	add := access.ManagementCommand{Operation: "role.add", Version: &schedule, Revision: 1, Request: foundation.NewID()}
	m.cmd(root, add, 200)
	m.cmd(root, add, 200)
	works(200)
	if n := m.scalar("SELECT count(*) FROM access.role_period WHERE role_id=$1 AND period @> $2::text::date AND inactive", role, future); n != 1 {
		t.Fatal("future date does not select precisely the scheduled configuration")
	}
	add.Request = foundation.NewID()
	add.Revision = 2
	m.cmd(root, add, 400)
	invalidDate := schedule
	invalidDate.EffectiveOn = "0000-01-01"
	m.cmd(root, access.ManagementCommand{Operation: "role.add", Version: &invalidDate, Revision: 2}, 400)
	planned := view().RoleRecords[1]
	planned.EffectiveOn = yesterday
	change := access.ManagementCommand{Operation: "role.correct", ID: planned.ID, Revision: 2, Version: &planned}
	m.cmd(root, change, 200)
	works(403)
	inactive := viewMgmt(t, root, "grants?panel=grants&subject="+sessions[0].subject+"&record="+issues[0]).Grants[0]
	if inactive.State != "disabled" || !strings.Contains(inactive.Explanation, "配置不可用") {
		t.Fatal("role period incorrectly presented as personal expiry")
	}
	after := view()
	if len(after.RoleRecords) != 2 || after.RoleRecords[1].RecordID != planned.RecordID {
		t.Fatal("correction changed date record identity")
	}
	m.cmd(root, change, 409)
	current := after.RoleRecords[1]
	remove := access.ManagementCommand{Operation: "role.delete", ID: current.ID, Revision: 3, Version: &current}
	m.cmd(root, remove, 200)
	for _, id := range issues {
		if n := m.scalar("SELECT count(*) FROM access.bound_permission WHERE grant_id=$1 AND action='department.read' AND (valid_until IS NULL OR valid_until>clock_timestamp())", id); n != 1 {
			t.Fatalf("deleted role record did not restore the original rule: permissions=%d, current dates=%+v", n, view().RoleRecords)
		}
	}
	works(200)
	for _, id := range issues {
		if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", id) != 1 {
			t.Fatal("role maintenance reissued the personal grant")
		}
	}
	if m.scalar("SELECT count(*) FROM access.role_record_history WHERE role_id=$1", role) != 4 {
		t.Fatal("missing original role changes")
	}
	if len(view().RoleRecords) != 1 {
		t.Fatal("deleted date remains selectable")
	}
	// The existing accounts acquire the new action and fields today. Their next role
	// record takes both away at Beijing midnight without touching either assignment.
	expanded := original
	expanded.RecordID = ""
	expanded.EffectiveOn = today.Format(time.DateOnly)
	expanded.Actions = []string{"department.read", "department.history.read"}
	m.cmd(root, access.ManagementCommand{Operation: "role.add", Version: &expanded, Revision: 4,
		NewFields: &access.Definition{Kind: "fields", Name: "部门名称与编码", Read: []string{"name", "code"}}}, 200)
	for i, session := range sessions {
		g := viewMgmt(t, root, "grants?panel=grants&subject="+session.subject).Grants[0]
		if g.ID != issues[i] || g.Role != role || !slices.Contains(g.Read, "code") || g.Revision != 1 {
			t.Fatalf("personal grant did not acquire the role fields: %+v", g)
		}
	}
	contraction := original
	contraction.RecordID = ""
	contraction.EffectiveOn = future
	m.cmd(root, access.ManagementCommand{Operation: "role.add", Version: &contraction, Revision: 5}, 200)
	futurePolicy := viewMgmt(t, root, "roles?object="+original.Fields+"&panel=references&state=impact").Impact
	if futurePolicy == nil || futurePolicy.Grants != 2 || len(futurePolicy.References) != 2 || futurePolicy.References[0].State != "future" {
		t.Fatalf("policy retirement missed already scheduled personal grants: %+v", futurePolicy)
	}
	boundary, err := time.ParseInLocation(time.DateOnly, future, foundation.Shanghai)
	must(t, err)
	for _, at := range []struct {
		when    time.Time
		holders int
	}{{boundary.Add(-time.Second), 2}, {boundary, 0}} {
		n := m.scalar(`SELECT count(DISTINCT b.grant_id) FROM access.grant_configuration_period b
		  JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(b.instance_id,'role',b.role_id)
		  JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(b.instance_id,'fields',b.fields_id)
		  WHERE b.grant_id=ANY($1::uuid[]) AND 'department.history.read'=ANY(r.actions) AND 'code'=ANY(f.read_fields)
		  AND (b.valid_from IS NULL OR b.valid_from<=$2) AND (b.valid_until IS NULL OR $2<b.valid_until)`, issues, at.when)
		if n != at.holders {
			t.Fatalf("at %s: %d holders have the additional action and field, want %d", at.when, n, at.holders)
		}
	}
	if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=ANY($1::uuid[])", issues) != 2 {
		t.Fatal("role changes rewrote grants")
	}
	entries := view().Events
	if !slices.ContainsFunc(entries, func(e access.ManagementEvent) bool {
		return e.Operation == "role.correct" && strings.Contains(e.Before, future) && strings.Contains(e.After, yesterday)
	}) {
		t.Fatal("role history lost the effective date before or after correction")
	}
}
