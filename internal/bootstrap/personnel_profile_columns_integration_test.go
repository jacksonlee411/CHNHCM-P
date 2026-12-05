//go:build integration

package bootstrap_test

import (
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestPersonnelProfileColumnsUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00089" })))
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(t, err) }
	instance, person, first, last, item, revision := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	source := f.NewID()
	exec(`INSERT INTO personnel.person VALUES($1,$2,'P00000009',$3,'infinity','infinity','legacy','infinity','infinity')`, instance, person, last)
	exec(`INSERT INTO personnel.number VALUES($1,'P00000009',$2)`, instance, person)
	country := map[string]any{"id": f.NewID(), "sourceVersion": source, "recordId": f.NewID(), "revision": f.NewID(), "date": "2024-02-29"}
	province := map[string]any{"id": f.NewID(), "sourceVersion": f.NewID(), "recordId": f.NewID(), "revision": f.NewID(), "date": "2024-02-29",
		"parents": []map[string]string{{"id": country["id"].(string), "sourceVersion": source}, {"id": f.NewID(), "sourceVersion": f.NewID()}}}
	for i, version := range []string{first, last} {
		var prev, decision any
		if i > 0 {
			prev = first
			decision = map[string]string{"oldNumber": "00123", "newNumber": "00057", "reason": "合成改号", "decisionRef": "原单", "validUntil": "2032-02-29"}
		}
		exec(`INSERT INTO personnel.source VALUES($1,$2,$3,$4,'P00000009',gen_random_uuid(),'原办理',now(),'correct',$5,'legacy',NULL)`, instance, person, version, prev, decision)
		exec(`INSERT INTO personnel.identity_payload(instance_id,person_id,version,name,basic,nationality_adoption)
			VALUES($1,$2,$3,'合成样员','{"formerName":"","birthDate":"2000-02-29","nationality":"原国名"}',$4)`, instance, person, version, country)
		exec(`INSERT INTO personnel.profile_item_payload(instance_id,person_id,version,section,item_id,revision,ordinal,fields,adoptions,
			ordinary_until,evidence_until,collection_policy)
			VALUES($1,$2,$3,'addresses',$4,$5,$6,'{"addressType":"通讯","addressCountry":"原国名","area":"旧区名","postalCode":"001234","street":"旧址"}',$7,
			'infinity','infinity','retained')`, instance, person, version, item, revision, 1-i, map[string]any{"addressCountry": country, "area": province})
		exec(`INSERT INTO personnel.profile_item_payload(instance_id,person_id,version,section,item_id,revision,ordinal,fields,adoptions,
			ordinary_until,evidence_until,collection_policy)
			VALUES($1,$2,$3,'education',gen_random_uuid(),gen_random_uuid(),$4,'{"school":"旧校名","educationType":"学习经历","startMonth":"2024-02","highestDegree":"no"}','{}',
			'infinity','infinity','retained')`, instance, person, version, i)
	}
	exec(`INSERT INTO personnel.terminal(instance_id,actor,submission_id,digest,outcome,person_id,version,fault)
		VALUES($1,gen_random_uuid(),gen_random_uuid(),'digest','rejected',$2,$3,'{"status":409,"code":"PERSON_DOCUMENT_USED","field":"documentNumber","message":"原拒绝"}')`, instance, person, first)
	exec(`INSERT INTO personnel.history_query(instance_id,subject_id,session_id,person_id,ref,scope)
		VALUES($1,gen_random_uuid(),gen_random_uuid(),$2,gen_random_uuid(),$3)`, instance, person,
		map[string]any{"through": first, "sources": []string{"job", "profile", "pay"}, "versions": map[string]any{"profile": map[string]bool{}, "job": map[string]bool{revision: true, first: false}, "pay": map[string]bool{revision: false, last: true}}})
	must(t, tx.Commit(ctx))
	backup := func(current bool) map[string][]string {
		t.Helper()
		out := map[string][]string{}
		for _, table := range []string{"source", "identity_payload", "profile_item_payload", "terminal", "history_query"} {
			proj := profileBackupRow(table, current)
			if current && table == "history_query" {
				proj = "(to_jsonb(v)-'through_version'-'issued_in')||jsonb_build_object('scope',personnel.history_selection(v))"
			}
			rows, err := pool.Query(ctx, "SELECT ("+proj+")::text AS original FROM personnel."+table+" v ORDER BY 1")
			must(t, err)
			out[table], err = pgx.CollectRows(rows, pgx.RowTo[string])
			must(t, err)
		}
		return out
	}
	before := backup(false)
	update := func(sql string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, sql, args...); must(t, err) }
	fail := func(field string) {
		t.Helper()
		old := backup(false)
		err := bootstrap.Migrate(ctx, pool, migrations.Files)
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Fatalf("expected %s: %v", field, err)
		}
		var rolledBack bool
		must(t, pool.QueryRow(ctx, `SELECT to_regclass('personnel.address_place_parent') IS NULL AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=95)`).Scan(&rolledBack))
		if !rolledBack || !reflect.DeepEqual(old, backup(false)) {
			t.Fatal("old ledger, storage or payload changed on failure")
		}
	}
	update("UPDATE personnel.source SET verification='null'::jsonb")
	fail("source.verification.<object>=2")
	update("UPDATE personnel.source SET verification=NULL")
	update(`UPDATE personnel.identity_payload SET basic=basic||'{"birthDate":"2001-02-29","extra":"unmapped"}'`)
	fail("identity_payload.basic.birthDate=2")
	update(`UPDATE personnel.identity_payload SET basic=(basic-'extra')||'{"birthDate":"2000-02-29"}'`)
	update(`CREATE FUNCTION personnel.skip_profile_item() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER skip_profile_item BEFORE UPDATE ON personnel.profile_item_payload FOR EACH ROW
		WHEN(OLD.section='addresses' AND OLD.ordinal=1) EXECUTE FUNCTION personnel.skip_profile_item()`)
	fail("profile_item_payload.fields reconciliation=1")
	update(`DROP TRIGGER skip_profile_item ON personnel.profile_item_payload; DROP FUNCTION personnel.skip_profile_item()`)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		if !reflect.DeepEqual(before, backup(true)) {
			t.Fatal("original source, retained item, query membership or receipt changed")
		}
	}
	var count int
	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM personnel.address_place_parent
		WHERE instance_id=$1 AND person_id=$2 AND item_id=$3 AND position='area' AND ordinal=1 AND parent_source=$4`, instance, person, item, source).Scan(&count))
	if count != 2 {
		t.Fatalf("two sources must each retain the original ordered parent, found %d", count)
	}
	_, err = pool.Exec(ctx, `INSERT INTO personnel.address_place_parent(instance_id,person_id,version,item_id,position,ordinal,parent_id,parent_source)
        VALUES($1,$2,$3,$4,'area',3,$5,$6)`, instance, person, first, item, revision, source)
	if err == nil || !strings.Contains(err.Error(), "already sealed") {
		t.Fatalf("appending a parent to a retained address: %v", err)
	}

}
