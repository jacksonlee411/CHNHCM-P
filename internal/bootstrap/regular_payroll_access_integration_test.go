//go:build integration

package bootstrap_test

import (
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
