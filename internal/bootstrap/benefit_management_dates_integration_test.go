//go:build integration

package bootstrap_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestBenefitManagementEffectiveDates(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "合成福利授权甲")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	today := viewMgmt(t, m.root, "roles").Today
	start, err := time.ParseInLocation(time.DateOnly, today, foundation.Shanghai)
	must(t, err)
	future := start.AddDate(0, 0, 1)
	tomorrow := future.Format(time.DateOnly)
	publish := func(name, kind, object, action string, fields []string, role, day string, revision int64) string {
		t.Helper()
		cmd := a.ManagementCommand{Operation: "role.add", Revision: revision,
			Version:   &a.Definition{Kind: "role", DefinitionID: role, Name: name, EffectiveOn: day, Actions: []string{action}},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: object},
			NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: fields}}
		return m.cmd(m.root, cmd, 200)["target"].(string)
	}
	issue := func(id string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Role: id, ConfigID: id, Subject: m.account, Source: "duty"}
	}
	t.Run("same number of fields with a new employer amount", func(t *testing.T) {
		fields := []string{a.DeductionAmountField, "sourceAudit"}
		role := publish("福利费用核对", "enterprise", m.enterprise, a.DeductionRead, fields, "", "1900-01-01", 0)
		charge := issue(role)
		charge.Subject = m.create("benefit-fields326", m.owner, foundation.NewID())
		grant := m.cmd(m.root, charge, 200)["target"].(string)
		cmd := a.ManagementCommand{Instance: m.instance, Request: foundation.NewID(), Operation: "role.add", Revision: 1,
			Version:   &a.Definition{Kind: "role", DefinitionID: role, Name: "福利费用核对", EffectiveOn: tomorrow, Actions: []string{a.DeductionRead}},
			NewScope:  &a.Definition{Kind: "scope", Name: "福利费用核对范围", TargetKind: "enterprise", TargetID: m.enterprise},
			NewFields: &a.Definition{Kind: "fields", Name: "福利费用核对字段", Read: []string{a.DeductionAmountField, a.EmployerAmountField}}}
		result := m.root.call("POST", "/api/v1/access/preview", cmd, "", 200)
		var before, after bool
		for _, raw := range result["changes"].([]any) {
			line := raw.(string)
			if !strings.Contains(line, "福利个人扣费金额") {
				continue
			}
			audit, employer := strings.Contains(line, "来源经办记录"), strings.Contains(line, "福利单位承担金额")
			before = before || strings.Contains(line, "变更前") && audit && !employer
			after = after || strings.Contains(line, "变更后") && !audit && employer
		}
		if !before || !after || len(viewMgmt(t, m.root, "roles?object="+role).RoleRecords) != 1 {
			t.Fatal("预览须分别说明取消的经办记录和新增的单位承担金额，保留原配置", result)
		}
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: charge.Subject, ID: grant, Revision: 1}, 200)
	})
	t.Run("future grant follows first covered configuration", func(t *testing.T) {
		other := x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "合成福利授权乙"}, "", 200)["id"].(string)
		fields := []string{a.BenefitEnrollmentOptionField, a.BenefitEnrollmentPeriodField}
		role := publish("甲原配置", a.BenefitEnrollmentScope, x.person, a.BenefitEnrollmentRead, fields, "", "1900-01-01", 0)
		publish("明日甲", a.BenefitEnrollmentScope, x.person, a.BenefitEnrollmentRead, fields, role, tomorrow, 1)
		command := issue(role)
		command.From = &future
		id := m.cmd(m.root, command, 200)["target"].(string)
		// Only today's period may be reassigned. Tomorrow's future grant belongs to A.
		publish("仅今日乙", a.BenefitEnrollmentScope, other, a.BenefitEnrollmentRead, fields, role, today, 2)
		records := viewMgmt(t, m.root, "roles?object="+role).RoleRecords
		if len(records) != 3 || records[1].EffectiveOn != today || records[2].EffectiveOn != tomorrow {
			t.Fatalf("unexpected role timeline: %+v", records)
		}
		issued, now, then := records[0], records[1], records[2]
		grants := func(state string) a.ManagedGrant {
			t.Helper()
			view := viewMgmt(t, m.root, "grants?panel=grants&subject="+m.account+"&state="+state+"&record="+id)
			if len(view.Grants) != 1 || view.Grants[0].ID != id {
				t.Fatalf("missing grant %s in %s: %+v", id, state, view.Grants)
			}
			return view.Grants[0]
		}
		row := grants("future")
		if !strings.Contains(row.Explanation, "开始日") || row.Role != role || row.ConfigID != then.ID || row.Scope != then.Scope || row.Fields != then.Fields || !row.CanRevoke {
			t.Fatalf("future grant used unrelated current scope: %+v", row)
		}
		impact := func(policy string, want int) {
			t.Helper()
			got := viewMgmt(t, m.root, "roles?object="+policy+"&panel=references&state=impact").Impact
			if got == nil || got.Grants != want || len(got.References) != want || want == 1 && (got.References[0].ID != id || got.References[0].State != "future") {
				t.Fatalf("impact for %s: %+v want %d future grants", policy, got, want)
			}
		}
		for _, policy := range []string{now.Scope, now.Fields} {
			impact(policy, 0)
		}
		for _, policy := range []string{then.Scope, then.Fields} {
			impact(policy, 1)
		}
		m.revoke(id)
		row = grants("revoked")
		if row.ConfigID != issued.ID || row.Scope != issued.Scope || row.Fields != issued.Fields || row.Revision != 2 {
			t.Fatalf("revocation lost original binding: %+v", row)
		}
		impact(then.Scope, 0)
		t.Logf("future grant=%s start=%s today=%s effective=%s original=%s", id, tomorrow, now.ID, then.ID, issued.ID)
	})
	t.Run("reject yesterday's config after midnight without a receipt", func(t *testing.T) {
		// Only this disposable database has the clock fixture. Switch it on for
		// this one management transaction after the real directory is loaded.
		f.exec(`CREATE SCHEMA benefit_test_clock;
   GRANT USAGE ON SCHEMA benefit_test_clock TO chnhcm_app;
   CREATE FUNCTION benefit_test_clock.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE AS $$
    SELECT (date_trunc('day',pg_catalog.clock_timestamp() AT TIME ZONE 'Asia/Shanghai') + interval '1 day') AT TIME ZONE 'Asia/Shanghai'
   $$`)
		// Model a still signed-in administrator at the simulated midnight.
		// Otherwise an arbitrary daytime run also crosses session expiry and
		// correctly returns AUTH_REQUIRED before it can check the stale role.
		f.exec(`UPDATE access.session SET idle_expires_at=$3::timestamptz+interval '10 minutes',
			absolute_expires_at=$3::timestamptz+interval '1 hour'
			WHERE instance_id=$1 AND principal_id=$2 AND revoked_at IS NULL`, f.instance, m.root.subject, future)
		store := f.runtime.Management.(*accessdb.Store)
		crossed := *store
		var shifted string
		crossed.Targets = func(ctx context.Context, ids []string) ([]a.Target, error) {
			targets, err := store.Targets(ctx, ids)
			if err != nil {
				return nil, err
			}
			tx, err := dbtx.Require(ctx)
			if err != nil {
				return nil, err
			}
			if _, err = tx.Exec(ctx, "SET LOCAL search_path = benefit_test_clock, pg_catalog, public"); err != nil {
				return nil, err
			}
			err = tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&shifted)
			return targets, err
		}
		server, err := url.Parse(f.server.URL)
		must(t, err)
		cred := a.Credentials{Token: m.root.client.Jar.Cookies(server)[0].Value, CSRF: m.root.csrf}
		assignment := x.hire["assignment"].(string)
		fields := []string{a.DeductionAmountField}
		both := []string{a.DeductionAmountField, a.EmployerAmountField}
		for _, sample := range []struct {
			name, kind, target, action string
			read                       []string
		}{
			{"企业费用", "enterprise", m.enterprise, a.DeductionRead, fields},
			{"指定岗费用", a.PayrollSourceScope, assignment, a.DeductionRead, fields},
			{"指定岗出勤", a.PayrollSourceScope, assignment, a.AttendanceRead, []string{"quantity"}},
		} {
			role := publish(sample.name+"当日", sample.kind, sample.target, sample.action, sample.read, "", "1900-01-01", 0)
			publish(sample.name+"次日双额", sample.kind, sample.target, a.DeductionRead, both, role, tomorrow, 1)
			for _, cmd := range []a.ManagementCommand{
				issue(role),
				{Operation: "mandate.issue", Subject: m.account, Limit: &a.ManagementLimit{Role: role, ConfigID: role, Owner: m.owner, Rights: []string{"assign"}}},
			} {
				cmd.Instance, cmd.Request = f.instance, foundation.NewID()
				shifted = ""
				before := m.scalar("SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", f.instance)
				mandates := m.scalar("SELECT count(*) FROM access.management_mandate WHERE instance_id=$1", f.instance)
				_, err := crossed.Manage(f.ctx, cred, cmd)
				assertBenefitFailure(t, err, "ACCESS_CONFLICT")
				if shifted != tomorrow || before != m.scalar("SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", f.instance) ||
					mandates != m.scalar("SELECT count(*) FROM access.management_mandate WHERE instance_id=$1", f.instance) ||
					m.scalar("SELECT count(*) FROM access.management_receipt WHERE instance_id=$1 AND request_id=$2", f.instance, cmd.Request) != 0 {
					t.Fatalf("stale %s %s saved across %s to %s", sample.name, cmd.Operation, today, shifted)
				}
				// The identical request remains usable against the unmodified clock.
				result := m.cmd(m.root, cmd, 200)
				if m.scalar("SELECT count(*) FROM access.management_receipt WHERE instance_id=$1 AND request_id=$2", f.instance, cmd.Request) != 1 {
					t.Fatal("expected a single same-day receipt")
				}
				t.Logf("%s %s %s -> %s rejected, same-day target=%s", sample.name, cmd.Operation, today, shifted, result["target"])
			}
		}
	})
}
