//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Both old authorizations are real and valid, but they disagree on the field set.
// The upgrade must retain the original receipts even when a reviewed choice changes access.
func TestRoleCutoverRequiresAllLiveBindings(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(n string) bool { return n <= "00071" })))
	instance, target, scope, role, next := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,scope_kind,scope_id) VALUES($1,'scope',$2,$2,1,'enterprise',$3)", instance, scope, target)
	must(t, err)
	for i, config := range []string{role, next} {
		fields, person, grant := foundation.NewID(), foundation.NewID(), foundation.NewID()
		read := []string{"name"}
		if i == 1 {
			read = append(read, "code")
		}
		_, err = tx.Exec(ctx, "INSERT INTO access.principal(initialization_digest,instance_id,principal_id,login,normalized_login,state) VALUES(decode(repeat('00',32),'hex'),$1,$2,$3,$3,'active')", instance, person, []string{"wang.hr", "xu.hr"}[i])
		must(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,read_fields,write_fields) VALUES($1,'fields',$2,$2,1,$3,'{}')", instance, fields, read)
		must(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,actions) VALUES($1,'role',$2,$3,$4,ARRAY['department.read'])", instance, config, role, i+1)
		must(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO access.management_publication(instance_id,kind,version_id,name,scope_id,fields_id) VALUES($1,'role',$2,'部门名录',$3,$4)", instance, config, scope, fields)
		must(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO access.grant_assignment(instance_id,grant_id,principal_id,source,purpose,revision) VALUES($1,$2,$3,'duty','business',1)", instance, grant, person)
		must(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO access.grant_revision(instance_id,grant_id,role_id,scope_id,fields_id,revision,operation) VALUES($1,$2,$3,$4,$5,1,'issue')", instance, grant, config, scope, fields)
		must(t, err)
	}
	must(t, tx.Commit(ctx))
	report, err := bootstrap.RoleCutoverReview(ctx, pool)
	must(t, err)
	var review []struct {
		Role    string `json:"roleId"`
		Holders []struct {
			Binding string `json:"binding"`
		} `json:"holders"`
	}
	must(t, json.Unmarshal(report, &review))
	if len(review) != 1 || review[0].Role != role || len(review[0].Holders) != 2 {
		t.Fatal("the review did not identify the two original grants on one role")
	}
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "conflicting prior configurations") {
		t.Fatalf("unreviewed conflicting role: %v", err)
	}
	migrateWith := func(bindings []string) error {
		t.Helper()
		raw, err := json.Marshal([]any{map[string]any{"instanceId": instance, "roleId": role, "configId": role, "bindings": bindings}})
		must(t, err)
		cfg := pool.Config()
		cfg.ConnConfig.RuntimeParams["chnhcm.role_cutover"] = string(raw)
		reviewed, err := pgxpool.NewWithConfig(ctx, cfg)
		must(t, err)
		defer reviewed.Close()
		return bootstrap.Migrate(ctx, reviewed, migrations.Files)
	}
	bindings := []string{review[0].Holders[0].Binding, review[0].Holders[1].Binding}
	if err = migrateWith(bindings[:1]); err == nil || !strings.Contains(err.Error(), "bindings changed") {
		t.Fatalf("partial review: %v", err)
	}
	var rolledBack bool
	must(t, pool.QueryRow(ctx, "SELECT to_regclass('access.role_identity') IS NULL AND (SELECT count(*) FROM access.grant_revision)=2").Scan(&rolledBack))
	if !rolledBack {
		t.Fatal("failed reconciliation touched personal history or installed a partial timeline")
	}
	must(t, migrateWith(bindings))
	var intact bool
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM access.role_cutover)=1
	 AND (SELECT count(*) FROM access.role_record WHERE role_id=$1 AND effective_on=(now() AT TIME ZONE 'Asia/Shanghai')::date)=1
	 AND (SELECT count(DISTINCT grant_id) FROM access.bound_permission WHERE read_fields=ARRAY['name'])=2
	 AND (SELECT count(DISTINCT role_id) FROM access.grant_revision WHERE revision=1)=2
	 AND (SELECT count(*) FROM access.grant_revision)=2`, role).Scan(&intact))
	if !intact {
		t.Fatal("reviewed cutover lost history or failed to unify both users on the chosen configuration")
	}
}
