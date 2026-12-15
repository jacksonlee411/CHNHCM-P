//go:build integration

package bootstrap_test

import (
	"errors"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestContributionAdmission135(t *testing.T) {
	f := freshWithSchema(t, "2020-01-01", true)
	must(t, bootstrap.CheckCurrentStorage(f.ctx, f.admin))
	subject, key := foundation.NewID(), foundation.NewID()
	const insert = "INSERT INTO contribution.command_receipt VALUES ($1,$2,$3,'determine',gen_random_uuid(),gen_random_uuid(),sha256('test'))"
	f.exec(insert, f.instance, subject, key)
	_, err := f.admin.Exec(f.ctx, insert, f.instance, subject, key)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23505" {
		t.Fatalf("duplicate request accepted: %v", err)
	}
	f.exec(insert, f.instance, foundation.NewID(), key)
	const dropProof = "ALTER TABLE contribution.adoption_line DROP CONSTRAINT adoption_line_instance_id_proof_version_fkey"
	const restoreProof = "ALTER TABLE contribution.adoption_line ADD FOREIGN KEY(instance_id,proof_version) REFERENCES contribution.proof"
	const wrongProof = "ALTER TABLE contribution.adoption_line ADD FOREIGN KEY(instance_id,proof_version) REFERENCES contribution.policy"
	const wrongSource = "ALTER TABLE contribution.adoption_line ADD CONSTRAINT adoption_line_instance_id_proof_version_fkey FOREIGN KEY(instance_id,revision) REFERENCES contribution.proof"
	for _, tc := range []struct{ name, setup, restore string }{
		{"missing_proof_guard", dropProof, restoreProof},
		{"misdirected_proof", dropProof + ";" + wrongProof, dropProof + ";" + restoreProof},
		{"wrong_proof_source", dropProof + ";" + wrongSource, dropProof + ";" + restoreProof},
		{"wrong_request_key", "ALTER TABLE contribution.command_receipt DROP CONSTRAINT command_receipt_pkey, ADD PRIMARY KEY(instance_id,subject_id,revision)", "ALTER TABLE contribution.command_receipt DROP CONSTRAINT command_receipt_pkey, ADD PRIMARY KEY(instance_id,subject_id,request_id)"},
		{"missing_reversal_guard", "ALTER TABLE contribution.collection DROP CONSTRAINT collection_instance_id_original_id_key", "ALTER TABLE contribution.collection ADD UNIQUE(instance_id,original_id)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.exec(tc.setup)
			defer f.exec(tc.restore)
			if bootstrap.CheckCurrentStorage(f.ctx, f.admin) == nil {
				t.Error("startup admitted changed contribution key")
			}
			if bootstrap.Migrate(f.ctx, f.admin, migrations.Files) == nil {
				t.Error("upgrader admitted changed contribution key")
			}
		})
		must(t, bootstrap.CheckCurrentStorage(f.ctx, f.admin))
	}
}
