//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHire400AssignmentPolicyColumnUpgrade(t *testing.T) {
	db := newStaffingMigrationPool(t)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, db, hireMigrationSet(t, func(v string) bool { return v <= "00088" })))
	instance, owner, subject := f.NewID(), f.NewID(), f.NewID()
	record, revision, other, otherRevision := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	for n := 1; n <= 2; n++ {
		version := f.NewID()
		tx, err := db.Begin(ctx)
		must(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO staffing.assignment_policy_source
			(instance_id,owner_id,version,subject_id,submission_id,input_digest)
			VALUES($1,$2,$3,$4,$5,decode(repeat('01',32),'hex'))`, instance, owner, version, subject, f.NewID())
		must(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO staffing.assignment_policy_member
			SELECT $1,$2,$3,$4::uuid,$5::uuid,daterange('2027-04-01',NULL,'[)'),
				jsonb_build_object('id',$4::uuid,'revision',$5::uuid,'from','2027-04-01',
					'category','Employee','purpose','hire','mode','PositionExempt')`, instance, owner, version, record, revision)
		must(t, err)
		if n == 2 {
			_, err = tx.Exec(ctx, `INSERT INTO staffing.assignment_policy_member
				SELECT $1,$2,$3,$4::uuid,$5::uuid,daterange('2027-04-15','2027-05-25','[)'),
					jsonb_build_object('id',$4::uuid,'revision',$5::uuid,'from','2027-04-15','until','2027-05-25',
						'category','Employee','purpose','transfer','mode','PositionCounted')`, instance, owner, version, other, otherRevision)
			must(t, err)
		}
		_, err = tx.Exec(ctx, "INSERT INTO staffing.assignment_policy_outbox VALUES($1,$2,$3)", instance, owner, version)
		must(t, err)
		must(t, tx.Commit(ctx))
	}

	_, err := db.Exec(ctx, `CREATE TABLE public.original_rule_member AS TABLE staffing.assignment_policy_member;
		ALTER TABLE staffing.assignment_policy_member DISABLE TRIGGER immutable_member;
		UPDATE staffing.assignment_policy_member SET fact=(fact-'mode') || '{"unknown":[],"until":null}' WHERE upper_inf(period);
		UPDATE staffing.assignment_policy_member SET fact=fact || '{"revision":"wrong","category":42}' WHERE NOT upper_inf(period);
		ALTER TABLE staffing.assignment_policy_member ENABLE TRIGGER immutable_member`)
	must(t, err)
	err = bootstrap.Migrate(ctx, db, migrations.Files)
	for _, field := range []string{"unknown=2", "until=2", "mode=2", "revision=1", "category=1"} {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Fatalf("missing affected-row diagnostic for %s: %v", field, err)
		}
	}
	var valid bool
	must(t, db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=93)
		AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='staffing.assignment_policy_member'::regclass AND attname='assignment_mode' AND NOT attisdropped)
		AND count(*)=3 AND count(*) FILTER(WHERE fact ? 'unknown')=2 FROM staffing.assignment_policy_member`).Scan(&valid))
	if !valid {
		t.Fatal("failure changed the old publication, columns or ledger")
	}

	_, err = db.Exec(ctx, `ALTER TABLE staffing.assignment_policy_member DISABLE TRIGGER immutable_member;
		UPDATE staffing.assignment_policy_member m SET fact=o.fact FROM public.original_rule_member o
		WHERE (m.instance_id,m.owner_id,m.version,m.record_id,m.revision)=(o.instance_id,o.owner_id,o.version,o.record_id,o.revision);
		ALTER TABLE staffing.assignment_policy_member ENABLE TRIGGER immutable_member`)
	must(t, err)
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, db))
	must(t, db.QueryRow(ctx, `SELECT count(*)=3 AND bool_and(
		o.fact = jsonb_strip_nulls(jsonb_build_object('id',m.record_id,'revision',m.revision,
		'from',to_char(lower(m.period),'YYYY-MM-DD'),'until',to_char(upper(m.period),'YYYY-MM-DD'),
		'category',m.person_category,'purpose',m.assignment_purpose,'mode',m.assignment_mode)))
		AND count(m.record_id)=3 AND count(o.record_id)=3
		FROM public.original_rule_member o FULL JOIN staffing.assignment_policy_member m
		USING(instance_id,owner_id,version,record_id,revision,period)`).Scan(&valid))
	if !valid {
		t.Fatal("publication membership, interval or original rule did not survive upgrade and retry")
	}
}
