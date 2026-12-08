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

func TestRecruitingPublishedTermsUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(version string) bool { return version <= "00089" })))
	instance, offer, first, accept, revised := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	person, employer, department, job, actor := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	b1, b2 := f.NewID(), f.NewID()
	period := func(day string, bindings any) map[string]any {
		return map[string]any{"from": day, "entityVersion": employer, "purposeVersion": job, "bindings": bindings}
	}
	initial := map[string]any{"number": "518-旧通知", "person": person, "reservationRequired": false,
		"employerAdoption": []any{period("2028-01-01", []string{b2, b1}), period("2028-02-01", nil)}}
	later := map[string]any{"number": "518-改期原件", "person": person, "employerAdoption": []any{
		period("2028-02-03", []string{}), period("2028-03-01", []string{b1, b2})}}
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, q, args...)
		must(t, err)
	}
	exec(`INSERT INTO recruiting.offer(instance_id,id,number,person_id,employer_id,department_id,job_id,arrival,reserve_from,terms)
		VALUES($1,$2,'518-旧通知',$3,$4,$5,$6,'2028-01-01','2028-01-01',$7)`, instance, offer, person, employer, department, job, initial)
	for _, r := range []struct{ id, prev, op string }{{first, "", "issue"}, {accept, first, "accept"}, {revised, accept, "reschedule"}} {
		exec(`INSERT INTO recruiting.offer_revision(instance_id,offer_id,version,previous,operation,status,business_date,basis,actor)
			VALUES($1,$2,$3,nullif($4,'')::uuid,$5,'issued','2028-01-01','原单',$6)`, instance, offer, r.id, r.prev, r.op, actor)
	}
	exec("INSERT INTO recruiting.offer_revised_terms VALUES($1,$2,$3,$4)", instance, offer, revised, later)
	exec("INSERT INTO recruiting.offer_head VALUES($1,$2,$3)", instance, offer, revised)
	exec(`INSERT INTO recruiting.offer_segment VALUES($1,$2,$3,daterange('2028-01-01',null,'[)'),null,'none',$4)`,
		instance, offer, first, map[string]any{"from": "2028-01-01", "policyVersion": "", "position": "", "seats": 0, "departmentId": department})
	exec(`INSERT INTO recruiting.offer_segment VALUES($1,$2,$3,daterange('2028-01-01',null,'[)'),null,'none','{}')`, instance, offer, accept)
	read := func(migrated bool) []string {
		t.Helper()
		sql := `SELECT o.id::text key,'issued' label,terms doc FROM recruiting.offer o
			UNION ALL SELECT version::text,'revised',terms FROM recruiting.offer_revised_terms
			UNION ALL SELECT version::text,'segment/'||period::text,adoption FROM recruiting.offer_segment`
		if migrated {
			sql = `SELECT coalesce(t.revision,t.offer_id)::text key,CASE WHEN t.revision IS NULL THEN 'issued' ELSE 'revised' END label,
				recruiting.published_value(t) doc FROM recruiting.published_terms t
				UNION ALL SELECT version::text,'segment/'||period::text,recruiting.reservation_value(s) FROM recruiting.offer_segment s`
		}
		rows, err := pool.Query(ctx, "SELECT jsonb_build_array(key,label,doc)::text FROM ("+sql+") a ORDER BY key,label")
		must(t, err)
		values, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, err)
		return values
	}
	original := read(false)
	refuse := func(message string) {
		t.Helper()
		before := read(false)
		err := bootstrap.Migrate(ctx, pool, migrations.Files)
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("expected %s: %v", message, err)
		}
		var originalSchema bool
		must(t, pool.QueryRow(ctx, `SELECT to_regclass('recruiting.published_terms') IS NULL AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=100)`).Scan(&originalSchema))
		if !originalSchema || !reflect.DeepEqual(before, read(false)) {
			t.Fatal("recruiting migration left a partial copy")
		}
	}
	exec(`ALTER TABLE recruiting.offer_segment DISABLE TRIGGER immutable_fact;
		UPDATE recruiting.offer_segment SET adoption=adoption||'{"unexpected":0}'; ALTER TABLE recruiting.offer_segment ENABLE TRIGGER immutable_fact`)
	refuse("offer_segment.adoption.unexpected=2")
	exec(`ALTER TABLE recruiting.offer_segment DISABLE TRIGGER immutable_fact;
		UPDATE recruiting.offer_segment SET adoption=adoption-'unexpected'; ALTER TABLE recruiting.offer_segment ENABLE TRIGGER immutable_fact;
		CREATE FUNCTION recruiting.skip_old_reservation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER skip_old_reservation BEFORE UPDATE ON recruiting.offer_segment FOR EACH ROW
			WHEN(OLD.adoption ? 'from') EXECUTE FUNCTION recruiting.skip_old_reservation()`)
	refuse("offer_segment.adoption=1")
	exec("DROP TRIGGER skip_old_reservation ON recruiting.offer_segment; DROP FUNCTION recruiting.skip_old_reservation()")
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(version string) bool { return version <= "00111" })))
	init := bootstrap.InitInput{Instance: instance, EnterpriseCode: "QUOTE", EnterpriseName: "录用升级对照", Start: "2020-01-01",
		Login: "admin", Password: f.NewID(), EmploymentFixture: true, PersonalProfileFixture: true, HireIdentityFixture: true, PersonnelProfile: "registrar"}
	must(t, bootstrap.Initialize(ctx, pool, init))
	type grantInventory struct{ general, quote int }
	grants := func() grantInventory {
		t.Helper()
		var counts grantInventory
		must(t, pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE action='read'),count(*) FILTER (WHERE action='read_quote')
			FROM access.offer_grant WHERE instance_id=$1`, instance).Scan(&counts.general, &counts.quote))
		return counts
	}
	before := grants()
	if before.general == 0 || before.quote != 0 {
		t.Fatal("旧库录用权限前置不符", before)
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		must(t, bootstrap.Initialize(ctx, pool, init))
		if grants() != before {
			t.Fatal("升级或初始化重放改变既有报价读权")
		}
		if !reflect.DeepEqual(original, read(true)) {
			t.Fatal("issued form, amended form or original reservation differs")
		}
	}
	_, err := pool.Exec(ctx, `INSERT INTO recruiting.offer_legal_binding(instance_id,offer_id,terms_id,period_ordinal,ordinal,binding_id)
        SELECT instance_id,offer_id,terms_id,1,3,$3 FROM recruiting.published_terms WHERE instance_id=$1 AND offer_id=$2 AND revision IS NULL`, instance, offer, b1)
	if err == nil || !strings.Contains(err.Error(), "already sealed") {
		t.Fatalf("appending a binding to the original issue: %v", err)
	}

}
