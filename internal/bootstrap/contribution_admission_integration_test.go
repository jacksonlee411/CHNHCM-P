//go:build integration

package bootstrap_test

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestContributionAdmission135(t *testing.T) {
	f := freshWithSchema(t, "2020-01-01", true)
	assertContributionKeys135(t, f)
	must(t, bootstrap.Migrate(f.ctx, f.admin, migrations.Files))
	assertContributionKeys135(t, f)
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
		{"old_role_key", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_pkey, ADD PRIMARY KEY(instance_id,revision,period)", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_pkey, ADD PRIMARY KEY(instance_id,revision,purpose_role,period)"},
		{"wrong_role_check", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_purpose_role_check, ADD CHECK(purpose_role IN ('contribution','withholding'))", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_purpose_role_check, ADD CHECK(purpose_role IN ('contribution','employer'))"},
		{"required_proof_version", "ALTER TABLE contribution.adoption_line ALTER COLUMN proof_version SET NOT NULL", "ALTER TABLE contribution.adoption_line ALTER COLUMN proof_version DROP NOT NULL"},
		{"wrong_recorded_time", "ALTER TABLE contribution.source_record ALTER COLUMN recorded_at SET DEFAULT now()", "ALTER TABLE contribution.source_record ALTER COLUMN recorded_at SET DEFAULT clock_timestamp()"},
		{"missing_configuration_use", "ALTER TABLE contribution.source_purpose_use RENAME TO missing_use", "ALTER TABLE contribution.missing_use RENAME TO source_purpose_use"},
		{"misdirected_configuration", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_instance_id_revision_fkey, ADD FOREIGN KEY(instance_id,revision) REFERENCES contribution.policy", "ALTER TABLE contribution.source_purpose_use DROP CONSTRAINT source_purpose_use_instance_id_revision_fkey, ADD FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record"},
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

// Compare both directions with the installed catalog. The two identities
// connecting an adoption to its result and assessment are independent.
func assertContributionKeys135(t *testing.T, f *fixture) {
	t.Helper()
	want := []string{
		"source_record(id,previous)>source_record(id,revision)",
		"source_purpose_use(revision)>source_record(revision)",
		"policy(revision)>source_record(revision)",
		"agency_account(revision)>source_record(revision)",
		"enrollment(revision)>source_record(revision)",
		"enrollment(account_id,account_version)>source_record(id,revision)",
		"proof(revision)>source_record(revision)",
		"proof(enrollment_id,enrollment_version)>source_record(id,revision)",
		"regular_assessment(revision)>obligation(revision)",
		"assignment_use(revision)>regular_assessment(revision)",
		"obligation_line(obligation_id,previous)>obligation_line(obligation_id,revision)",
		"obligation_line(summary_revision)>regular_assessment(revision)",
		"obligation_line(obligation_id)>obligation_account(id)",
		"obligation_line(enrollment_version)>enrollment(revision)",
		"obligation_line(policy_version)>policy(revision)",
		"obligation_line(proof_version)>proof(revision)",
		"collection(obligation_id,revision)>obligation_line(obligation_id,revision)",
		"collection(obligation_id,original_id)>collection(obligation_id,id)",
		"reservation_review(reservation_id)>collection(id)",
		"reservation_review(revision)>obligation_line(revision)",
		"regular_adoption(result_id)>settlement_outbox(result_id)",
		"regular_adoption(revision)>regular_assessment(revision)",
		"adoption_line(result_id)>regular_adoption(result_id)",
		"adoption_line(obligation_id,revision)>obligation_line(obligation_id,revision)",
		"adoption_line(obligation_id,allocation_id)>collection(obligation_id,id)",
		"adoption_line(proof_version)>proof(revision)",
	}
	var names []string
	for i, v := range want {
		names = append(names, strings.SplitN(v, "(", 2)[0])
		want[i] = strings.ReplaceAll(v, "(", "(instance_id,")
	}
	rows, e := f.admin.Query(f.ctx, `SELECT src.relname||'('||string_agg(a.attname,',' ORDER BY k.idx)||')>'||
 dst.relname||'('||string_agg(b.attname,',' ORDER BY k.idx)||')'
 FROM pg_constraint c JOIN pg_class src ON src.oid=c.conrelid JOIN pg_class dst ON dst.oid=c.confrelid
 CROSS JOIN LATERAL generate_subscripts(c.conkey,1) k(idx)
 JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=c.conkey[k.idx]
 JOIN pg_attribute b ON b.attrelid=c.confrelid AND b.attnum=c.confkey[k.idx]
 WHERE c.contype='f' AND c.convalidated AND src.relnamespace='contribution'::regnamespace
 AND dst.relnamespace=src.relnamespace AND src.relname=ANY($1::text[]) GROUP BY c.oid,src.relname,dst.relname`, names)
	must(t, e)
	got, e := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, e)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("foreign keys differ: got %v, want %v", got, want)
	}
	t.Logf("matched %d tenant-scoped foreign keys", len(got))
	want = []string{
		"source_record p revision", "source_record u id,revision", "source_record n id,previous",
		"source_purpose_use p revision,purpose_role,period", "policy p revision", "agency_account p revision",
		"enrollment p revision", "proof p revision", "proof u origin,event_id,line_id,source_version",
		"command_receipt p subject_id,request_id", "regular_assessment p revision", "assignment_use p revision,assignment_id,period",
		"obligation_account p id", "obligation_account u authority_id,person_id,region,kind,month,currency",
		"obligation_line p revision", "obligation_line u base_version", "obligation_line u summary_revision,obligation_id",
		"obligation_line u obligation_id,revision", "obligation_line n obligation_id,previous",
		"collection p id", "collection u obligation_id,id", "collection u source_kind,movement_id,source_line,obligation_id", "collection u original_id",
		"reservation_review p reservation_id,revision", "regular_adoption p result_id", "adoption_line p result_id,obligation_id",
	}
	names = nil
	for _, key := range want {
		names = append(names, strings.Fields(key)[0])
	}
	slices.Sort(names)
	names = slices.Compact(names)
	rows, e = f.admin.Query(f.ctx, `SELECT src.relname||' '||CASE WHEN i.indnullsnotdistinct THEN 'n' ELSE c.contype::text END||' '||
 string_agg(a.attname,',' ORDER BY k.idx)
 FROM pg_constraint c JOIN pg_class src ON src.oid=c.conrelid JOIN pg_index i ON i.indexrelid=c.conindid
 CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY k(att,idx)
 JOIN pg_attribute a ON a.attrelid=src.oid AND a.attnum=k.att
 WHERE c.contype IN ('p','u') AND src.relnamespace='contribution'::regnamespace AND src.relname=ANY($1::text[])
 AND i.indisvalid AND i.indisready AND i.indisunique AND i.indimmediate
 GROUP BY c.oid,c.contype,i.indnullsnotdistinct,src.relname
 HAVING (array_agg(a.attname ORDER BY k.idx))[1]='instance_id'`, names)
	must(t, e)
	got, e = pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, e)
	for i := range got {
		got[i] = strings.Replace(got[i], " instance_id,", " ", 1)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || len(names) != 15 {
		t.Fatalf("primary and unique keys differ: %v", got)
	}
	t.Logf("matched %d primary and unique keys across %d tables", len(got), len(names))
}
