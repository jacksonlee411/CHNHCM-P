//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestLegalPurposeMemberColumnsPreserveSources(t *testing.T) {
	h := legalSetup206(t)
	f := h.f
	owner := h.create("B145", "CN", "legal_person")["id"].(string)
	// Use a real entity. Restore the empty member table's released layout before
	// inserting legacy rows, preserving its source FK and same-transaction seal.
	if f.scalar("SELECT count(*) FROM organization.legal_purpose_member") != 0 {
		t.Fatal("expected a fresh purpose catalog")
	}
	f.exec(`ALTER TABLE organization.legal_purpose_member
		DROP CONSTRAINT legal_purpose_member_target,
		DROP COLUMN purpose_role, DROP COLUMN member_kind, DROP COLUMN basis, DROP COLUMN target_id,
		DROP COLUMN require_bu, DROP COLUMN require_location, ADD COLUMN fact jsonb NOT NULL;
		DELETE FROM goose_db_version WHERE version_id=94`)
	record, revision, target := foundation.NewID(), foundation.NewID(), foundation.NewID()
	first, second := foundation.NewID(), foundation.NewID()
	tx, err := f.admin.Begin(f.ctx)
	must(t, err)
	defer tx.Rollback(f.ctx)
	for _, source := range []string{first, second} {
		_, err = tx.Exec(f.ctx, `INSERT INTO organization.legal_purpose_source(instance_id,owner_id,version,subject_id,submission_id,input_digest)
			VALUES ($1,$2,$3,$4,gen_random_uuid(),sha256('original'));
			`, f.instance, owner, source, h.b.subject)
		must(t, err)
		_, err = tx.Exec(f.ctx, `INSERT INTO organization.legal_purpose_member
			VALUES($1,$2,$3,$4,$5,'[2026-01-01,2028-01-01)'::daterange,jsonb_build_object(
				'id',$4::uuid,'revision',$5::uuid,'from','2026-01-01','until','2028-01-01','role','payment','kind','bu',
				'basis','原绑定','target',$6::uuid,'requireBU',false))`, f.instance, owner, source, record, revision, target)
		must(t, err)
	}
	_, err = tx.Exec(f.ctx, `INSERT INTO organization.legal_purpose_member
		SELECT $1,$2,$3,id,rev,'[2026-01-01,)'::daterange,jsonb_build_object(
			'id',id,'revision',rev,'from','2026-01-01','role','payment','kind','declaration','basis','原声明',
			'requireBU',true,'requireLocation',null,'unmapped',jsonb_build_array())
		FROM (SELECT gen_random_uuid() id,gen_random_uuid() rev) ids`, f.instance, owner, second)
	must(t, err)
	must(t, tx.Commit(f.ctx))

	// Exercise 94 in isolation on this purpose-only fixture. Later independent
	// schemas are already current here. The supported whole-ledger paths are
	// covered by TestT07ExactCurrentMigrationSetAdmission and the release fixtures.
	db := stdlib.OpenDBFromPool(f.admin)
	defer db.Close()
	upgrader, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	must(t, err)
	_, err = upgrader.ApplyVersion(f.ctx, 94, true)
	if err == nil || !strings.Contains(err.Error(), "fact.unmapped=1") || !strings.Contains(err.Error(), "fact.requireLocation=1") {
		t.Fatalf("expected both legacy fields and their affected row counts, got %v", err)
	}
	if f.scalar(`SELECT count(*) FROM goose_db_version WHERE version_id=94`) != 0 ||
		f.scalar(`SELECT count(*) FROM organization.legal_purpose_member WHERE fact ? 'unmapped' AND fact ? 'requireLocation'`) != 1 {
		t.Fatal("failed upgrade changed original members or advanced the ledger")
	}
	// Repair the deliberately malformed sample in this private database.
	f.exec(`ALTER TABLE organization.legal_purpose_member DISABLE TRIGGER immutable_member;
		UPDATE organization.legal_purpose_member SET fact=fact-'unmapped'-'requireLocation' WHERE fact ? 'unmapped';
		ALTER TABLE organization.legal_purpose_member ENABLE TRIGGER immutable_member`)
	conn, err := f.admin.Acquire(f.ctx)
	must(t, err)
	defer conn.Release()
	_, err = conn.Exec(f.ctx, `CREATE TEMP TABLE expected_purpose_members AS SELECT * FROM organization.legal_purpose_member`)
	must(t, err)
	_, err = upgrader.ApplyVersion(f.ctx, 94, true)
	must(t, err)
	for attempt := 0; attempt < 2; attempt++ {
		must(t, bootstrap.Migrate(f.ctx, f.admin, migrations.Files))
		var count, different int
		must(t, conn.QueryRow(f.ctx, `SELECT count(*),count(*) FILTER (WHERE old.fact IS DISTINCT FROM
			jsonb_strip_nulls(jsonb_build_object('role',m.purpose_role,'kind',m.member_kind,'basis',m.basis,
				'id',m.record_id,'revision',m.revision,'from',lower(m.period),'until',upper(m.period),
				'target',m.target_id,'requireBU',m.require_bu,'requireLocation',m.require_location)))
			FROM expected_purpose_members old FULL JOIN organization.legal_purpose_member m
			USING(instance_id,owner_id,version,record_id)`).Scan(&count, &different))
		if count != 3 || different != 0 {
			t.Fatalf("upgrade attempt %d compared %d members with %d differences", attempt+1, count, different)
		}
	}
	path := legal206Path + "/" + owner + "/purposes?sourceVersion="
	for source, want := range map[string]int{first: 1, second: 2} {
		v := h.b.call("GET", path+source, nil, "", 200)
		if len(v["rows"].([]any)) != want {
			t.Fatalf("source %s lost its membership", source)
		}
	}
	reader := f.login("reader", f.readPassword)
	reader.call("GET", path+first, nil, "", 200)
	h.policy("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='legalpurpose.history.read'", reader.subject)
	reader.call("GET", path+first, nil, "", 403)
	reader.call("GET", legal206Path+"/"+owner+"/purposes", nil, "", 200)
}
