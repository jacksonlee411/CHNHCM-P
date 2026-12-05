//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgconn"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestAccessManagementUpgradeFromOriginal59(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	previous := hireMigrationSet(t, func(n string) bool { return n <= "00058" })
	// The original 4627 migration is byte-for-byte the SQL now published at 64.
	// Pin the historic bytes before constructing the actual predecessor ledger.
	management, err := migrations.Files.ReadFile("00064_access_management.sql")
	must(t, err)
	if fmt.Sprintf("%x", sha256.Sum256(management)) != "642de72a804a5fdeaa5ea3e762f8d5c6d3c87f2e86f184c864519d1e62d6a7c9" {
		t.Fatal("fixture no longer contains the original 00059 management SQL")
	}
	previous["00059_access_management.sql"] = &fstest.MapFile{Data: management}
	must(t, bootstrap.Migrate(ctx, pool, previous))
	init := bootstrap.InitInput{Instance: foundation.NewID(), EnterpriseCode: "OLD", EnterpriseName: "原安全管理实例", Login: "legacy-operator", Password: foundation.NewID(), ReadOnly: true, DevelopmentFixture: true}
	must(t, bootstrap.Initialize(ctx, pool, init))
	cmd := access.RecoveryCommand{Instance: init.Instance, Operation: "bootstrap", Operator: "部署运维", Reason: "旧实例客户管理员", Request: foundation.NewID(), Login: init.Login}
	receipt, err := bootstrap.RecoverManagement(ctx, pool, init.Instance, cmd)
	must(t, err)
	_, err = pool.Exec(ctx, "CREATE TABLE public.original_ledger AS TABLE public.goose_db_version")
	must(t, err)
	// Compare every column present in the original 00059 schema, including on upgrade retries.
	originalColumns := map[string]string{}
	for _, name := range []string{"principal", "credential", "grant_assignment", "grant_revision", "policy_version", "management_root", "management_receipt", "security_event"} {
		var columns string
		must(t, pool.QueryRow(ctx, `SELECT string_agg(quote_ident(attname), ', ' ORDER BY attnum)
			FROM pg_attribute WHERE attrelid=$1::regclass AND attnum>0 AND NOT attisdropped`, "access."+name).Scan(&columns))
		originalColumns[name] = columns
	}
	snapshot := func() map[string]string {
		t.Helper()
		digests := map[string]string{}
		var typed bool
		must(t, pool.QueryRow(ctx, "SELECT to_regprocedure('access.original_command(uuid,uuid)') IS NOT NULL").Scan(&typed))
		for name, columns := range originalColumns {
			if name == "grant_revision" && typed {
				fields := strings.Split(columns, ", ")
				for i, field := range fields {
					if field == "command" {
						fields[i] = "access.original_command(instance_id,request_id) AS command"
					}
				}
				columns = strings.Join(fields, ", ")
			}
			var digest string
			query := "SELECT md5(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t))::text) FROM (SELECT " + columns + " FROM access." + name + ") t"
			must(t, pool.QueryRow(ctx, query).Scan(&digest))
			digests[name] = digest
		}
		return digests
	}
	before := snapshot()
	checkLedger := func(release fs.FS) {
		t.Helper()
		var ok bool
		must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS (TABLE public.original_ledger EXCEPT ALL TABLE public.goose_db_version)`).Scan(&ok))
		if !ok || !maps.Equal(before, snapshot()) {
			t.Fatal("an existing ledger row, grant, account, receipt, or recovery key changed")
		}
		checkAppliedMigrations(t, pool, release)
	}
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("current runtime accepted the old management-only 59")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE access.management_receipt DISABLE TRIGGER immutable_management_receipt")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("upgrader accepted an unprotected original management receipt")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE access.management_receipt ENABLE TRIGGER immutable_management_receipt")
	must(t, err)
	checkLedger(previous)
	to60 := hireMigrationSet(t, func(n string) bool { return n <= "00060" })
	_, err = pool.Exec(ctx, "CREATE SCHEMA compensation")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, to60) == nil {
		t.Fatal("upgrader accepted a partial compensation schema on the original management ledger")
	}
	checkLedger(previous)
	_, err = pool.Exec(ctx, "DROP SCHEMA compensation")
	must(t, err)
	const plan = "00060_compensation_plans.sql"
	broken := maps.Clone(to60)
	up, down, found := strings.Cut(string(to60[plan].Data), "-- +goose Down")
	if !found {
		t.Fatal("missing plan migration boundary")
	}
	broken[plan] = &fstest.MapFile{Data: []byte(up + "\nSELECT 1/0;\n-- +goose Down" + down)}
	var planError *pgconn.PgError
	if err := bootstrap.Migrate(ctx, pool, broken); !errors.As(err, &planError) || planError.Code != "22012" {
		t.Fatalf("expected division by zero inside the plan transaction, got %v", err)
	}
	var untouched bool
	must(t, pool.QueryRow(ctx, "SELECT to_regnamespace('compensation') IS NULL AND to_regnamespace('configuration') IS NULL").Scan(&untouched))
	if !untouched {
		t.Fatal("failed 60 left partial compensation storage")
	}
	checkLedger(previous)
	must(t, bootstrap.Migrate(ctx, pool, to60))
	checkLedger(to60)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("runtime accepted an interrupted upgrade")
	}
	securityRelease := hireMigrationSet(t, func(n string) bool { return n <= "00062" || n == "00064" })
	must(t, bootstrap.Migrate(ctx, pool, securityRelease))
	checkLedger(securityRelease)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("runtime accepted security 64 without base pay 63")
	}
	_, err = pool.Exec(ctx, "CREATE TABLE compensation.award_timeline (partial integer)")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("upgrader adopted a partially installed salary layout at the 63 gap")
	}
	checkLedger(securityRelease)
	_, err = pool.Exec(ctx, "DROP TABLE compensation.award_timeline")
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		checkLedger(migrations.Files)
		var legacyGrantsUnscoped bool
		must(t, pool.QueryRow(ctx, "SELECT NOT EXISTS (SELECT FROM access.grant_assignment WHERE attribution_selection_id IS NOT NULL)").Scan(&legacyGrantsUnscoped))
		if !legacyGrantsUnscoped {
			t.Fatal("upgrade assigned a payroll attribution to an original grant")
		}
	}
	replay, err := bootstrap.RecoverManagement(ctx, pool, init.Instance, cmd)
	must(t, err)
	if replay.Request != receipt.Request || replay.Target != receipt.Target || !replay.At.Equal(receipt.At) {
		t.Fatal("original deployment request did not return its original result")
	}
	_, err = pool.Exec(ctx, "DELETE FROM public.goose_db_version WHERE version_id = 63")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("upgrader reconstructed a missing 63 ledger entry for an installed salary layout")
	}
}
