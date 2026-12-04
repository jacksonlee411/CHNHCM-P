//go:build integration

package bootstrap_test

import (
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestPersonnelDocumentColumnsUpgrade(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00085" })))
	instance, person := foundation.NewID(), foundation.NewID()
	first, second := foundation.NewID(), foundation.NewID()
	passport, revision, other := foundation.NewID(), foundation.NewID(), foundation.NewID()
	adoption := map[string]string{"id": foundation.NewID(), "sourceVersion": foundation.NewID(),
		"recordId": foundation.NewID(), "revision": foundation.NewID(), "date": "2024-02-29"}
	attrs := map[string]string{"documentName": "证载旧名", "issuingCountry": "目录当时名称", "issuer": "合成机关",
		"issueDate": "2024-02-29", "expiryDate": "2034-02-28"}
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	insert := func(query string, args ...any) {
		t.Helper()
		_, err := tx.Exec(ctx, query, args...)
		must(t, err)
	}
	insert(`INSERT INTO personnel.person VALUES($1,$2,'P00000001',$3,'infinity','infinity','legacy','infinity','infinity')`, instance, person, second)
	insert(`INSERT INTO personnel.number VALUES($1,'P00000001',$2)`, instance, person)
	var previous *string
	for _, version := range []string{first, second} {
		insert(`INSERT INTO personnel.source VALUES($1,$2,$3,$4,'P00000001',gen_random_uuid(),'原经办',now(),'correct',NULL,'legacy',NULL)`, instance, person, version, previous)
		insert(`INSERT INTO personnel.identity_payload(instance_id,person_id,version,name) VALUES($1,$2,$3,'档案姓名')`, instance, person, version)
		insert(`INSERT INTO personnel.document_payload(instance_id,person_id,version,item_id,revision,ordinal,kind,number,attributes,issuing_country_adoption,long_term,is_primary,occupied)
			VALUES($1,$2,$3,$4,$5,0,'passport','0000123',$6,$7,false,true,$8),
			      ($1,$2,$3,$9,gen_random_uuid(),1,'other','0000099',$10,NULL,$8,false,false)`,
			instance, person, version, passport, revision, attrs, adoption, version == second, other,
			map[string]string{"issuingCountry": "手工旧地名", "issuer": ""})
		previous = &first
	}
	must(t, tx.Commit(ctx))

	// Keep the entire original row per source, including revision, ordinal,
	// occupancy, optional key presence and the literal adoption display.
	readRows := func(projection string) []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT (`+projection+`)::text FROM personnel.document_payload d
			ORDER BY instance_id,person_id,version,item_id`)
		must(t, err)
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, err)
		return out
	}
	const old = "to_jsonb(d)"
	before := readRows(old)
	if len(before) != 4 {
		t.Fatalf("want four old source/document rows, got %d", len(before))
	}
	_, err = pool.Exec(ctx, `UPDATE personnel.document_payload SET attributes=attributes || '{"extra":true,"issueDate":"2023-02-29"}',
		issuing_country_adoption=issuing_country_adoption - 'recordId' WHERE item_id=$1`, passport)
	must(t, err)
	invalid := readRows(old)
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	for _, field := range []string{"attributes.extra=2", "attributes.issueDate=2", "issuing_country_adoption.recordId=2"} {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Fatalf("missing unmapped field and row count %s: %v", field, err)
		}
	}
	var rolledBack bool
	must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=87)
		AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='personnel.document_payload'::regclass AND attname='document_name' AND NOT attisdropped)`).Scan(&rolledBack))
	if !rolledBack || !slices.Equal(invalid, readRows(old)) {
		t.Fatal("failed conversion changed the old ledger, schema or document rows")
	}
	_, err = pool.Exec(ctx, `UPDATE personnel.document_payload SET attributes=$2, issuing_country_adoption=$3 WHERE item_id=$1`, passport, attrs, adoption)
	must(t, err)

	// Simulate a backfill that only updated the current copy of the shared revision.
	_, err = pool.Exec(ctx, `CREATE FUNCTION personnel.skip_old_document() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RETURN NULL; END$$;
		CREATE TRIGGER skip_old_document BEFORE UPDATE ON personnel.document_payload FOR EACH ROW
		WHEN (OLD.is_primary AND NOT OLD.occupied) EXECUTE FUNCTION personnel.skip_old_document()`)
	must(t, err)
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "reconciliation (rows): source=1, attributes=1, issuing_country_adoption=1") ||
		!slices.Equal(before, readRows(old)) {
		t.Fatalf("missed historic row did not roll the migration back: %v", err)
	}
	_, err = pool.Exec(ctx, `DROP TRIGGER skip_old_document ON personnel.document_payload; DROP FUNCTION personnel.skip_old_document()`)
	must(t, err)

	// Rebuild the old row independently from the ten typed columns, comparing
	// even empty text against an absent optional key. No current catalog lookup.
	const migrated = `(to_jsonb(d) - ARRAY['document_name','issuing_country','issuer','issue_date','expiry_date',
		'issuing_country_id','issuing_country_source_version','issuing_country_record_id','issuing_country_revision','issuing_country_adoption_date'])
		|| jsonb_build_object('attributes',jsonb_strip_nulls(jsonb_build_object('documentName',document_name,'issuingCountry',issuing_country,
			'issuer',issuer,'issueDate',issue_date,'expiryDate',expiry_date)),
		'issuing_country_adoption',CASE WHEN issuing_country_id IS NOT NULL THEN jsonb_build_object('id',issuing_country_id,
			'sourceVersion',issuing_country_source_version,'recordId',issuing_country_record_id,'revision',issuing_country_revision,'date',issuing_country_adoption_date) END)`
	for attempt := 1; attempt <= 2; attempt++ {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		if !slices.Equal(before, readRows(migrated)) {
			t.Fatalf("upgrade attempt %d changed a source/document row", attempt)
		}
	}
}
