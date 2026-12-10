//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestDepartmentAndHRServiceMergedLedgerAdmission(t *testing.T) {
	for _, release := range []struct {
		name, through, missing string
	}{
		{"department_00115_without_service", "00120", "00118"},
		{"service_00118_without_department", "00120", "00115"},
		{"may_pay_00124_without_department", "00124", "00115"},
	} {
		t.Run(release.name, func(t *testing.T) {
			ctx, pool := t.Context(), newStaffingMigrationPool(t)
			old := hireMigrationSet(t, func(v string) bool { return v <= release.through && v != release.missing && v != "00122" })
			must(t, bootstrap.Migrate(ctx, pool, old))
			checkAppliedMigrations(t, pool, old)
			instance := foundation.NewID()
			must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{
				Instance: instance, EnterpriseCode: "OLD_LEDGER", EnterpriseName: "合成已交付企业",
				Login: "admin", Password: foundation.NewID(), DevelopmentFixture: true,
			}))
			if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
				t.Fatal("merged runtime admitted a released ledger before the missing migration")
			}
			const facts = `SELECT jsonb_build_object(
				'enterprise',(SELECT to_jsonb(e) FROM organization.enterprise e WHERE instance_id=$1),
				'grants',(SELECT jsonb_agg(to_jsonb(a) ORDER BY grant_id) FROM access.grant_assignment a WHERE instance_id=$1),
				'revisions',(SELECT jsonb_agg(to_jsonb(r) ORDER BY grant_id,revision) FROM access.grant_revision r WHERE instance_id=$1))::text`
			var before string
			must(t, pool.QueryRow(ctx, facts, instance).Scan(&before))
			_, err := pool.Exec(ctx, "CREATE TABLE public.prior_departments_and_service_ledger AS TABLE public.goose_db_version")
			must(t, err)
			_, err = pool.Exec(ctx, "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES (999,true)")
			must(t, err)
			if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
				t.Fatal("upgrader accepted an unknown applied migration")
			}
			_, err = pool.Exec(ctx, "DELETE FROM public.goose_db_version WHERE version_id=999")
			must(t, err)
			checkAppliedMigrations(t, pool, old)
			for range 2 {
				must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
				must(t, bootstrap.CheckCurrentStorage(ctx, pool))
				checkAppliedMigrations(t, pool, migrations.Files)
				var oldRowsIntact, oldFactsIntact bool
				must(t, pool.QueryRow(ctx, `SELECT
					NOT EXISTS(TABLE public.prior_departments_and_service_ledger EXCEPT ALL TABLE public.goose_db_version),
					(`+facts+`)=$2`, instance, before).Scan(&oldRowsIntact, &oldFactsIntact))
				if !oldRowsIntact || !oldFactsIntact {
					t.Fatal("upgrade or retry rewrote the original ledger rows, enterprise or grants")
				}
			}
		})
	}
}
