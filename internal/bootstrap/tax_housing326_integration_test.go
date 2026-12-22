//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func TestTaxTransferEvidenceUpgrade326(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00140" })))
	instance, authority, scope, registration, identity := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	_, err := pool.Exec(ctx, "INSERT INTO tax.withholding_scope(instance_id,id,authority_id) VALUES($1,$2,$3)", instance, scope, authority)
	must(t, err)
	source := func(rev string, kind string) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO tax.source_record(instance_id,id,revision,kind,action,scope_id,person_id,period,operator_id)
VALUES ($1,gen_random_uuid(),$2,$3,'create',$4,CASE WHEN $3='identity' THEN gen_random_uuid() END,'[2025-08-01,2025-09-01)',gen_random_uuid())`, instance, rev, kind, scope)
		must(t, err)
	}
	source(registration, "registration")
	_, err = pool.Exec(ctx, "INSERT INTO tax.withholding_registration VALUES($1,$2,'SH','SYNTHETIC')", instance, registration)
	must(t, err)
	source(identity, "identity")
	const values = "$1,$2,gen_random_uuid(),gen_random_uuid(),$3,'resident','monthly','合成身份依据'"
	_, err = pool.Exec(ctx, "INSERT INTO tax.tax_identity VALUES("+values+")", instance, identity, registration)
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("旧版仍可办理")
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		var intact bool
		must(t, pool.QueryRow(ctx, "SELECT evidence='合成身份依据' AND registration_revision=$3 AND housing_average_2024_cents IS NULL AND housing_average_2024_proof IS NULL FROM tax.tax_identity WHERE instance_id=$1 AND revision=$2", instance, identity, registration).Scan(&intact))
		if !intact {
			t.Fatal("旧身份凭据发生变化")
		}
	}
	rev := f.NewID()
	source(rev, "identity")
	insert := func(average, proof any) error {
		_, err := pool.Exec(ctx, "INSERT INTO tax.tax_identity VALUES("+values+",$4,$5)", instance, rev, registration, average, proof)
		return err
	}
	for _, v := range [][2]any{{0, "A"}, {1000000, nil}, {nil, "A"}, {1000000, "  "}} {
		err := insert(v[0], v[1])
		var db *pgconn.PgError
		if !errors.As(err, &db) || db.Code != "23514" || db.ConstraintName != "housing_average_2024_evidence" {
			t.Fatal("收入和证明必须成对保存", err)
		}
	}
	must(t, insert(1000000, "合成证明第一版"))
}
