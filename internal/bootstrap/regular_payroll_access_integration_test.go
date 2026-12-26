//go:build integration

package bootstrap_test

import (
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// A root administrator may have unrelated business roles from before handover.
// Observe actual PostgreSQL waiters instead of inferring contention from latency.
func TestRegularPayrollFirstGrantLocks(t *testing.T) {
	m := managed(t)
	id := foundation.NewID
	password := id()
	admin := m.create("next-security", m.instance, password)
	target := m.create("operator-scope", m.instance, id())
	unrelated := firstIssue(m, admin, firstRole(a.Definition{TargetKind: "instance", TargetID: m.instance}, "country.read", "name", ""), nil)
	var enterprise string
	must(t, m.admin.QueryRow(m.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", m.instance).Scan(&enterprise))
	role := m.cmd(m.root, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, "legalpurpose.check", "rule", ""), 200)["target"].(string)
	_, err := bootstrap.RecoverManagement(m.ctx, m.admin, m.instance, a.RecoveryCommand{Instance: m.instance, Request: id(), Operation: "handover", ExpectedAdmin: m.root.subject, Login: "next-security", Operator: "值班运维", Reason: "隔离实例交接", MaxProxyDays: new(7)})
	must(t, err)
	m.root = m.login("next-security", password)
	for _, related := range []bool{false, true} {
		var r, s, f string
		if related {
			must(t, m.admin.QueryRow(m.ctx, "SELECT version_id,scope_id,fields_id FROM access.management_publication WHERE instance_id=$1 AND kind='role' AND version_id=$2", m.instance, role).Scan(&r, &s, &f))
		} else {
			must(t, m.admin.QueryRow(m.ctx, "SELECT role_id,scope_id,fields_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2 AND revision=1", m.instance, unrelated).Scan(&r, &s, &f))
		}
		for i, k := range []string{"role", "scope", "fields"} {
			tx, e := m.admin.Begin(m.ctx)
			must(t, e)
			var pid int
			must(t, tx.QueryRow(m.ctx, "SELECT pg_backend_pid() FROM access.policy_version WHERE instance_id=$1 AND kind=$2 AND version_id=$3 FOR UPDATE", m.instance, k, []string{r, s, f}[i]).Scan(&pid))
			cmd := a.ManagementCommand{Instance: m.instance, Request: id(), Operation: "grant.issue", Role: role, ConfigID: role, Subject: target, Source: "duty"}
			type response struct {
				status int
				body   map[string]any
				err    error
			}
			done := make(chan response, 1)
			go func() {
				status, b, e := m.root.response("POST", "/api/v1/access/commands", cmd, "")
				done <- response{status, b, e}
			}()
			var got response
			var blocked bool
			deadline := time.Now().Add(5 * time.Second)
			for got.status == 0 && got.err == nil && !blocked && time.Now().Before(deadline) {
				select {
				case got = <-done:
				case <-time.After(15 * time.Millisecond):
					blocked = m.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", pid) > 0
				}
			}
			must(t, tx.Rollback(m.ctx))
			if got.status == 0 && got.err == nil {
				if !blocked {
					t.Error("no response or observed waiter before deadline")
				}
				got = <-done
			}
			must(t, got.err)
			if got.status != 200 {
				t.Fatalf("grant status=%d code=%v", got.status, got.body["code"])
			}
			t.Logf("related=%v version=%s blocked=%v grant=%v", related, k, blocked, got.body["target"])
			if related != blocked {
				t.Errorf("related=%v version=%s blocked=%v", related, k, blocked)
			}
		}
	}
}

// Only the temporary T07 and department fixtures reconstruct older ledgers.
func removeEmptyRegularPayrollFixture(f *fixture) {
	if f.scalar("SELECT count(*) FROM tax.regular_assessment") != 0 {
		f.t.Fatal("00162 fixture contains deduction checks")
	}
	f.exec(beforeGroup328 + "DROP INDEX staffing.assignment_by_person; DROP INDEX tax.tax_source_order; ALTER TABLE tax.regular_assessment DROP COLUMN deduction_digest,DROP COLUMN deduction_at_upgrade; DELETE FROM public.goose_db_version WHERE version_id IN (162,163,164)")
	if f.scalar("SELECT count(*) FROM access.session WHERE replay_activity IS NOT NULL") != 0 {
		f.t.Fatal("00161 fixture contains pending activity")
	}
	f.exec("ALTER TABLE access.session DROP COLUMN replay_activity, DROP COLUMN replay_authenticated, DROP COLUMN replay_observed, DROP COLUMN replay_until; DELETE FROM public.goose_db_version WHERE version_id=161")

	if f.scalar("SELECT (SELECT count(*) FROM compensation.bonus_revision_outbox WHERE bonus_scope_size IS NOT NULL)+(SELECT count(*) FROM payroll.bonus_review_scope)+(SELECT count(*) FROM payroll.settlement_receipt WHERE bonus_scope_size IS NOT NULL)+(SELECT count(*) FROM payroll.bonus_register)+(SELECT count(*) FROM payroll.bonus_statement_segment)+(SELECT count(*) FROM payroll.bonus_statement)+(SELECT count(*) FROM tax.bonus_source)+(SELECT count(*) FROM contribution.bonus_source)") != 0 {
		f.t.Fatal("00160 fixture contains evidence")
	}
	f.exec(`ALTER TABLE compensation.bonus_revision_outbox DROP COLUMN bonus_scope_size;
 ALTER TABLE payroll.settlement_receipt DROP COLUMN bonus_scope_size;
 DROP TABLE payroll.bonus_review_scope,payroll.bonus_statement_segment,payroll.bonus_statement,payroll.bonus_register,tax.bonus_source,contribution.bonus_source;
 DROP INDEX compensation.bonus_grant_person_period;
 DELETE FROM public.goose_db_version WHERE version_id=160`)
	if f.scalar("SELECT count(*) FROM tax.tax_identity WHERE housing_average_2024_cents IS NOT NULL OR housing_average_2024_proof IS NOT NULL") != 0 {
		f.t.Fatal("00159 fixture contains evidence")
	}
	f.exec(`ALTER TABLE tax.tax_identity DROP CONSTRAINT housing_average_2024_evidence,
 DROP COLUMN housing_average_2024_cents, DROP COLUMN housing_average_2024_proof;
 DELETE FROM public.goose_db_version WHERE version_id=159`)
	if f.scalar(`SELECT count(*) FROM payroll.trial_payer_adoption`) != 0 {
		f.t.Fatal("00140 fixture contains originals")
	}
	f.exec(`DROP TRIGGER exclude_bonus_adoption ON payroll.candidate_trial;
DROP FUNCTION payroll.exclude_bonus_adoption();
DROP TRIGGER require_adoption ON payroll.trial_attribution_segment;
DROP TRIGGER mark_adoption ON payroll.trial_attribution_segment;
DROP FUNCTION payroll.require_trial_payer_adoption();
DROP FUNCTION payroll.mark_trial_payer_writer();
DROP TABLE payroll.trial_payer_adoption;
DROP FUNCTION payroll.complete_trial_payer_adoption();
ALTER TABLE payroll.trial_attribution_segment DROP COLUMN adoption_writer;
DELETE FROM public.goose_db_version WHERE version_id=140`)

	if f.scalar(`SELECT count(*) FROM access.policy_version WHERE scope_kind='additional_job'
OR EXISTS (SELECT FROM unnest(actions) a WHERE a LIKE 'assignment.additional.%')`) != 0 {
		f.t.Fatal("00139 fixture contains originals")
	}
	f.exec(`DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
ALTER FUNCTION access.valid_pre_additional_job_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_permission;
ALTER TABLE access.policy_version DROP CONSTRAINT additional_job_key;
DELETE FROM public.goose_db_version WHERE version_id=139`)
	removeEmptyIncomeFixture(f)
	removeEmptyTaxLedgerFixture(f)
	removeEmptyPaymentEvidenceFixture(f)
	removeEmptyContributionFixture(f)
	f.t.Helper()
	if f.scalar(`SELECT (SELECT count(*) FROM access.statutory_scope)
+ (SELECT count(*) FROM access.policy_version WHERE scope_kind IN ('tax_principal','contribution_principal',
  'tax_withholding','tax_withholding_all','contribution_account','contribution_account_all')
 OR EXISTS (SELECT FROM unnest(actions) a WHERE a='payroll.reverse' OR a LIKE 'payroll.accumulator.%'
 OR (a LIKE 'tax.%' AND a<>'tax.assess') OR (a LIKE 'contribution.%' AND a<>'contribution.assess')))`) != 0 {
		f.t.Fatal("regular payroll fixture contains originals")
	}
	f.exec(`DROP TABLE access.statutory_scope;
DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
ALTER FUNCTION access.valid_pre_regular_payroll_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_permission;
ALTER TABLE access.policy_version DROP CONSTRAINT statutory_scope_key;
DELETE FROM public.goose_db_version WHERE version_id=134`)
}

// The dated owner directory is simulated until the composition-root handoff.
// Management, personnel, session, PostgreSQL locks and guards are real.
func TestRegularPayrollStatutory(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	id := foundation.NewID
	pass := id()
	subject := m.create("tax-clerk", m.instance, pass)
	user := m.login("tax-clerk", pass)
	var enterprise string
	must(t, m.admin.QueryRow(m.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", m.instance).Scan(&enterprise))
	policy := a.PersonPolicyCommand{InstanceID: m.instance, RequestID: id(), Operation: "set", Registration: true, HireCheck: true, ValidUntil: time.Now().Add(time.Hour).Truncate(time.Second), OrdinaryDays: 30, EvidenceDays: 60, MaterialDays: 10, MaterialEvidenceDays: 20, ContactDays: 15, ContactEvidenceDays: 45}
	must(t, bootstrap.ChangePersonnelPolicy(m.ctx, m.admin, m.instance, policy))
	registrarPassword := id()
	registrar := m.create("first-registrar", m.instance, registrarPassword)
	firstIssue(m, registrar, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, a.RegisterPerson, "", "name"), nil)
	registered := m.login("first-registrar", registrarPassword).call("POST", "/api/v1/persons", planBody{"submissionId": id(), "name": "指定扣缴人员"}, "", 200)
	if registered["outcome"] != "accepted" || registered["id"] != nil {
		t.Fatal("registration alone must not disclose personnel ids")
	}
	var person string
	must(t, m.admin.QueryRow(m.ctx, "SELECT person_id FROM personnel.person WHERE instance_id=$1", m.instance).Scan(&person))
	target := id()
	const day = "2025-07-01"
	scope := a.Definition{TargetKind: "tax_withholding", TargetID: target, StatutoryAt: day, StatutoryPersonID: a.OptionalText(person)}
	svc.StatutoryTargets = nil
	m.cmd(m.root, firstRole(scope, "tax.read", "taxBasis", ""), 403)
	calls := 0
	svc.StatutoryTargets = func(ctx context.Context, kind string, ids []string, p foundation.Period) ([]a.Target, error) {
		calls++
		if p.From != day || p.Until != "2025-07-02" || ids != nil && !slices.Equal(ids, []string{target}) {
			return nil, nil
		}
		return []a.Target{{Kind: kind, ID: target, Name: "单日实辖", Code: "T-1"}, {Kind: "unrelated", ID: target, Name: "无关"}}, nil
	}
	search := a.ScopeSearch{Dimension: "tax_withholding", StatutoryAt: day, Page: 1}
	const path = "/api/v1/access/scope-candidates"
	user.call("POST", path, search, "", 403)
	if calls != 0 {
		t.Fatal("unauthorized search reached directory")
	}
	page := m.root.call("POST", path, search, "", 200)
	if page["total"] != float64(1) {
		t.Fatalf("directory total=%v", page["total"])
	}
	invalid := scope
	invalid.StatutoryPersonID = ""
	m.cmd(m.root, firstRole(invalid, "tax.read", "taxBasis", ""), 400)
	invalid = scope
	invalid.TargetKind = "tax_withholding_all"
	m.cmd(m.root, firstRole(invalid, "tax.read", "taxBasis", ""), 400)
	m.cmd(m.root, firstRole(scope, "contribution.read", "contributionBasis", ""), 400)
	unrelated := firstIssue(m, subject, firstRole(a.Definition{TargetKind: "instance", TargetID: m.instance}, "country.read", "name", ""), nil)
	read := firstIssue(m, subject, firstRole(scope, "tax.read", "taxBasis", ""), nil)
	role := m.cmd(m.root, firstRole(scope, "tax.evaluate", "", ""), 200)["target"].(string)
	cmd := a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: subject, Source: "duty", Request: id()}
	evaluate := m.cmd(m.root, cmd, 200)["target"].(string)
	scope.TargetKind = "contribution_account_all"
	scope.StatutoryPersonID = ""
	accountRead := firstIssue(m, subject, firstRole(scope, "contribution.read", "contributionBasis contributionEmployerAmount", ""), nil)
	view := viewMgmt(t, m.root, "roles?choices=1")
	if !slices.ContainsFunc(view.Versions, func(d a.Definition) bool {
		return d.TargetKind == "tax_withholding" && d.TargetID == target && string(d.StatutoryPersonID) == person && d.StatutoryAt == day
	}) {
		t.Fatal("scope pair missing from management")
	}
	u, err := url.Parse(m.server.URL)
	must(t, err)
	c := a.Credentials{Token: user.client.Jar.Cookies(u)[0].Value}
	fact := a.StatutoryFact{InstanceID: m.instance, EnterpriseID: enterprise, ScopeKind: "tax_withholding", ScopeID: target, PersonID: person, RecordID: id(), Revision: id(), SourceVersion: id(), Period: foundation.Period{From: day, Until: "2025-08-01"}, BusinessAt: day}
	test := func(projected, canRead, canAct bool) {
		t.Helper()
		tx, e := m.runtime.Pool.Begin(m.ctx)
		must(t, e)
		defer tx.Rollback(m.ctx)
		var g a.Guard
		if projected {
			_, e = tx.Exec(m.ctx, "SET LOCAL lock_timeout='1500ms'")
			must(t, e)
			g, e = svc.StatutoryGuard(m.ctx, tx, c, []string{"tax.read", "tax.evaluate"})
		} else {
			g, e = svc.Guard(m.ctx, tx, c)
		}
		must(t, e)
		can, e := a.StatutoryEntry(m.ctx, g, enterprise, "tax.read")
		must(t, e)
		if can != canRead {
			t.Fatal("entry", can)
		}
		check := func(action string, f a.StatutoryFact, want bool) a.Decision {
			t.Helper()
			d, e := a.StatutoryAccess(m.ctx, g, action, f, nil)
			must(t, e)
			if d.Allowed != want {
				t.Fatalf("%s projected=%v allowed=%v want=%v", action, projected, d.Allowed, want)
			}
			return d
		}
		check("tax.read", fact, canRead)
		check("tax.evaluate", fact, canAct)
		other := fact
		other.PersonID = id()
		check("tax.read", other, false)
		other.ScopeKind = "contribution_account"
		d := check("contribution.read", other, !projected)
		if !projected && !slices.Contains(d.ReadFields, "contributionEmployerAmount") {
			t.Fatal("missing employer share")
		}
		other.ScopeID = id()
		check("contribution.read", other, false)
		other = fact
		other.ScopeID = id()
		check("tax.read", other, false)
		generic, e := g.Decide(m.ctx, a.Intent{Action: "tax.read", EnterpriseID: enterprise})
		must(t, e)
		if generic.Allowed {
			t.Fatal("generic bypass")
		}
		must(t, g.ValidateUse())
	}
	t.Run("同一扣缴范围或参缴账户分别指定两人", func(t *testing.T) {
		m.login("first-registrar", registrarPassword).call("POST", "/api/v1/persons", planBody{"submissionId": id(), "name": "第二位合成人员"}, "", 200)
		var second string
		must(t, m.admin.QueryRow(m.ctx, "select person_id from personnel.person where instance_id=$1 and person_id<>$2", m.instance, person).Scan(&second))
		who := m.create("paired-clerk", m.instance, pass)
		clerk := m.login("paired-clerk", pass)
		credentials := a.Credentials{Token: clerk.client.Jar.Cookies(u)[0].Value}
		for _, tc := range []struct{ kind, action, fields, label string }{
			{"tax_withholding", "tax.read", "taxBasis", "扣缴范围"},
			{"contribution_account", "contribution.read", "contributionBasis", "参缴账户"},
		} {
			issue := func(p string) string {
				t.Helper()
				d := a.Definition{TargetKind: tc.kind, TargetID: target, StatutoryAt: day, StatutoryPersonID: a.OptionalText(p)}
				return firstIssue(m, who, firstRole(d, tc.action, tc.fields, ""), nil)
			}
			canRead := func(person string, want bool) {
				t.Helper()
				tx, err := m.runtime.Pool.Begin(m.ctx)
				must(t, err)
				defer tx.Rollback(m.ctx)
				guard, err := svc.StatutoryGuard(m.ctx, tx, credentials, []string{tc.action})
				must(t, err)
				item := fact
				item.ScopeKind, item.PersonID = tc.kind, person
				out, err := a.StatutoryAccess(m.ctx, guard, tc.action, item, nil)
				must(t, err)
				if out.Allowed != want {
					t.Fatal("人员适用范围不符", tc.kind, want, out)
				}
				must(t, guard.ValidateUse())
			}
			one, two, duplicate := issue(person), issue(second), issue(person)
			previewCoverage326(t, m, who, duplicate, true, tc.label, "T-1", "单日实辖", "指定扣缴人员", day)
			firstRevoke(m, who, duplicate)
			canRead(person, true)
			got := previewCoverage326(t, m, who, one, false, tc.label, "指定扣缴人员")
			if strings.Contains(got, "第二位合成人员") || strings.Contains(got, "原税费范围当前不可用") {
				t.Fatal("串用其他人员或遗漏目标", got)
			}
			firstRevoke(m, who, one)
			canRead(person, false)
			canRead(second, true)
			previewCoverage326(t, m, who, two, false, tc.label, "第二位合成人员")
			firstRevoke(m, who, two)
			canRead(second, false)
			item := fact
			item.ScopeKind = tc.kind
			checkReaderWindows327(t, m, who, clerk, credentials, item, tc.action, tc.fields, second)
		}
	})
	test(false, true, true)
	// In this disposable fixture only, simulate a lost discriminator after
	// startup. Neither the role editor nor the guard may still use the pair.
	m.exec(`ALTER TABLE access.statutory_scope DROP COLUMN kind;
 ALTER TABLE access.statutory_scope ADD COLUMN kind text,
 ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version`)
	broken := viewMgmt(t, m.root, "roles?choices=1")
	for _, d := range broken.Versions {
		if d.Kind == "scope" && (d.TargetKind == "tax_withholding" || d.TargetKind == "contribution_account_all") &&
			(d.TargetID != "" || d.StatutoryPersonID != "" || d.StatutoryAt != "") {
			t.Fatal("unpaired scope projected into management")
		}
	}
	test(true, false, false)
	m.exec(`ALTER TABLE access.statutory_scope DROP COLUMN kind;
 ALTER TABLE access.statutory_scope ADD COLUMN kind text GENERATED ALWAYS AS ('scope'::text) STORED,
 ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version`)
	must(t, m.runtime.Ready(m.ctx))
	// The same grant must never resolve to whichever pair scans last.
	damaged, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer damaged.Rollback(m.ctx)
	_, e = damaged.Exec(m.ctx, "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_pkey")
	must(t, e)
	tag, e := damaged.Exec(m.ctx, `INSERT INTO access.statutory_scope(instance_id,version_id,target_kind,target_id,business_at,person_id)
 SELECT instance_id,version_id,target_kind,$2,business_at,person_id FROM access.statutory_scope
 WHERE instance_id=$1 AND version_id=(SELECT scope_id FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$3 AND revision=1)`, m.instance, id(), read)
	must(t, e)
	if tag.RowsAffected() != 1 {
		t.Fatal("expected one original")
	}
	if _, e = svc.StatutoryGuard(m.ctx, damaged, c, []string{"tax.read"}); e == nil {
		t.Fatal("duplicate pair allowed after startup")
	}
	must(t, damaged.Rollback(m.ctx))
	test(true, true, true)
	lock, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer lock.Rollback(m.ctx)
	_, e = lock.Exec(m.ctx, `SELECT FROM access.policy_version v JOIN access.grant_revision r USING(instance_id)
 WHERE r.grant_id=$1 AND (v.kind,v.version_id) IN (('role',r.role_id),('scope',r.scope_id),('fields',r.fields_id)) FOR UPDATE OF v`, unrelated)
	must(t, e)
	test(true, true, true)
	must(t, lock.Rollback(m.ctx))
	// The first transaction has acted. Queue a real revocation and then
	// a second transaction using the same stale page. Explicitly observe both
	// waits, so a delayed goroutine cannot make a sequential test pass.
	actor, e := svc.Pool.Begin(m.ctx)
	must(t, e)
	defer actor.Rollback(m.ctx)
	guard, e := svc.StatutoryGuard(m.ctx, actor, c, []string{"tax.evaluate"})
	must(t, e)
	before, e := a.StatutoryAccess(m.ctx, guard, "tax.evaluate", fact, nil)
	must(t, e)
	if !before.Allowed {
		t.Fatal("initial tax evaluation denied")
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
		_, e := svc.Manage(m.ctx, a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}, a.ManagementCommand{Instance: m.instance, Request: id(), Operation: "grant.revoke", Subject: subject, ID: evaluate, Revision: 1})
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
		decision a.Decision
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
		g, e := svc.StatutoryGuard(m.ctx, tx, c, []string{"tax.evaluate"})
		if e != nil {
			second <- result{err: e}
			return
		}
		after, e := a.StatutoryAccess(m.ctx, g, "tax.evaluate", fact, nil)
		second <- result{after, e}
	}()
	waiting(revoker)
	must(t, barrier.Rollback(m.ctx))
	must(t, <-release)
	after := <-second
	must(t, after.err)
	if after.decision.Allowed {
		t.Fatal("queued stale action survived revocation")
	}
	t.Logf("evaluation grant=%s request=%s revocation and following attempt both waited", evaluate, cmd.Request)
	if m.cmd(m.root, cmd, 200)["target"] != evaluate {
		t.Fatal("replay replaced original grant")
	}
	cmd.Source = "proxy"
	m.cmd(m.root, cmd, 409)
	test(true, true, false)
	svc.StatutoryTargets = nil
	firstRevoke(m, subject, read)
	test(false, false, false)
	firstRevoke(m, subject, accountRead)
	if m.scalar("SELECT count(*) FROM access.grant_revision WHERE instance_id=$1 AND grant_id=$2", m.instance, evaluate) != 2 {
		t.Fatal("replay rewrote original")
	}
}

func TestRegularPayrollGroupMatrix(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "常规按组授权")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	x.period("2027-04", "CALENDAR")
	second := x.payGroup("REG-B", "CALENDAR", 10)
	x.memberCalendar(second, "2027-04", "", "", "")
	m := x.newPeriodClerk()
	group := a.PayrollAttribution{Payer: x.sample.entity, Definition: x.group["definitionId"].(string), Group: x.group["id"].(string)}
	other := group
	other.Group = second["id"].(string)
	store := x.f.runtime.Management.(*accessdb.Store)
	origin, e := url.Parse(x.f.server.URL)
	must(t, e)
	creds := a.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value}
	check := func(action string, fact *a.PayrollAttribution, want bool) {
		t.Helper()
		tx, e := store.Pool.Begin(x.f.ctx)
		must(t, e)
		defer tx.Rollback(x.f.ctx)
		g, e := store.Guard(x.f.ctx, tx, creds)
		must(t, e)
		d, e := g.Decide(x.f.ctx, a.Intent{Kind: "payroll-target", Action: action, EnterpriseID: m.enterprise, PayrollAssignment: x.id, Attribution: fact})
		must(t, e)
		if d.Allowed != want || slices.Contains(d.ReadFields, "amount") != want || len(d.WriteFields) != 0 {
			t.Fatalf("%s got %+v want %v", action, d, want)
		}
		must(t, g.ValidateUse())
	}
	for _, action := range []string{"payroll.reverse", "payroll.accumulator.read", "payroll.accumulator.configure", "payroll.accumulator.opening", "payroll.accumulator.correct"} {
		role := m.payrollRole("独立操作 "+action, action)
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: group.Payer}, Definition: a.ScopeValue{ID: group.Definition}, Groups: []a.ScopeValue{{ID: group.Group}}}
		in := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}
		check(action, &group, false)
		grant := m.cmd(m.root, in, 200)["target"].(string)
		check(action, &group, true)
		check(action, &other, false)
		check(action, nil, false)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: grant, Revision: 1}, 200)
		check(action, &group, false)
		t.Logf("action=%s group=%s grant=%s", action, group.Group, grant)
	}
}

// Two independently published scopes can refer to the same person and
// account. Observe the database cutoff even when no API call lands in a gap.
func checkReaderWindows327(t *testing.T, m *managementFixture, who string, clerk *browser, credentials a.Credentials, fact a.StatutoryFact, action, field, second string) {
	t.Helper()
	svc := m.runtime.Management.(*accessdb.Store)
	publish := func(person, fields string) string {
		d := a.Definition{TargetKind: fact.ScopeKind, TargetID: fact.ScopeID, StatutoryAt: a.OptionalText(fact.BusinessAt), StatutoryPersonID: a.OptionalText(person)}
		return m.cmd(m.root, firstRole(d, action, fields, ""), 200)["target"].(string)
	}
	initial := field
	if action == "contribution.read" {
		initial += " contributionEmployerAmount"
	}
	one, two := publish(fact.PersonID, initial), publish(fact.PersonID, initial)
	personRole := publish(second, initial)
	cases := []struct {
		label, role string
		gap         time.Duration
		ok          bool
	}{
		{"同时在岗", two, -time.Second, true}, {"同刻", two, 0, true}, {"中断一秒", two, time.Second, false}, {"错人", personRole, 0, false},
	}
	if initial != field {
		cases = append(cases, struct {
			label, role string
			gap         time.Duration
			ok          bool
		}{"缺单位额", publish(fact.PersonID, field), 0, false})
	}
	for _, tc := range cases {
		t.Run(action+tc.label, func(t *testing.T) {
			var until time.Time
			must(t, m.admin.QueryRow(m.ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&until))
			from := until.Add(tc.gap)
			issue := func(role string, start, end *time.Time) string {
				return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: who, Source: "duty", From: start, Until: end}, 200)["target"].(string)
			}
			first := issue(one, nil, &until)
			var start *time.Time
			if tc.gap >= 0 {
				start = &from
			}
			next := issue(tc.role, start, nil)
			defer firstRevoke(m, who, next)
			before := sessionTimes326(clerk)
			tx, err := m.runtime.Pool.Begin(m.ctx)
			must(t, err)
			defer tx.Rollback(m.ctx)
			g, err := svc.StatutoryGuard(m.ctx, tx, credentials, []string{action})
			must(t, err)
			grants := g.Grants()
			must(t, g.UseError())
			prev, hasNext := "", ""
			for _, r := range grants {
				if r.ID == first {
					prev = r.ScopeID
				}
				if r.ID == next {
					hasNext = r.ScopeID
				}
			}
			if prev == "" || (hasNext != "") != (start == nil) {
				t.Fatal("实际开始窗口不符", len(grants))
			}
			res, err := a.StatutoryAccess(m.ctx, g, action, fact, nil)
			must(t, err)
			if !res.Allowed || !slices.Contains(res.ReadFields, field) || initial != field && !slices.Contains(res.ReadFields, "contributionEmployerAmount") {
				t.Fatal("首份判定", res)
			}
			_, err = tx.Exec(m.ctx, "SELECT pg_sleep_until($1::timestamptz)", until.Add(max(tc.gap, 0)))
			must(t, err)
			err = g.ValidateUse()
			if tc.ok {
				must(t, err)
				replacement := g.Grants()
				must(t, g.UseError())
				if len(replacement) != 1 || replacement[0].ID != next || replacement[0].ScopeID == prev {
					t.Fatal("未取得不同定义的接替授权", replacement)
				}
			} else {
				var fault *foundation.Fault
				if !errors.As(err, &fault) || fault.Code != "ACCESS_DENIED" || g.UseError() == nil {
					t.Fatal("中断后仍通过终检", err)
				}
			}
			must(t, tx.Rollback(m.ctx))
			if sessionTimes326(clerk) != before {
				t.Fatal("检查授权延长了会话")
			}
			// A fresh request is authorized solely by the new role.
			retry, e := m.runtime.Pool.Begin(m.ctx)
			must(t, e)
			defer retry.Rollback(m.ctx)
			live, e := svc.StatutoryGuard(m.ctx, retry, credentials, []string{action})
			must(t, e)
			current, e := a.StatutoryAccess(m.ctx, live, action, fact, nil)
			must(t, e)
			if current.Allowed != (tc.role != personRole) || initial != field && slices.Contains(current.ReadFields, "contributionEmployerAmount") != (tc.role == two) {
				t.Fatal("后续请求越权或未恢复", current)
			}
			must(t, live.ValidateUse())
		})
	}
}
