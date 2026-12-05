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

func TestStaffingEmploymentEvidenceUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00089" })))
	i, person, other, actor := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	employment, assn, employer, dep, job := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	hire, change, rev1, rev2 := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	decision, ed1, ed2, line1, line2 := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	insert := func(q string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, q, args...); must(t, err) }
	type object = map[string]any
	rowA := object{"person": person, "line": line1, "employer": object{"id": employer, "name": "原单位"}}
	rowB := object{"person": other, "line": line2, "arrival": "2028-01-04"}
	for n, x := range []struct {
		edition string
		rows    []object
	}{{ed1, []object{rowB, rowA}}, {ed2, []object{rowA, rowB}}} {
		insert(`INSERT INTO staffing.appointment_version(instance_id,source,version,edition,number,roster,withdrawn,members,digest,actor)
			VALUES($1,$2,$3,$4,'518名册',true,false,$5,'original',$6)`, i, decision, x.edition, n+1, x.rows, actor)
	}
	insert("INSERT INTO staffing.employment_record VALUES($1,$2,0)", i, person)
	insert("INSERT INTO staffing.employment VALUES($1,$2,$3,$4,'Employee',daterange('2028-01-01',null,'[)'))", i, employment, person, employer)
	insert(`INSERT INTO staffing.assignment(instance_id,id,employment_id,department_id,job_id,person_id,record_number,period)
		VALUES($1,$2,$3,$4,$5,$6,0,daterange('2028-01-01',null,'[)'))`, i, assn, employment, dep, job, person)
	from := "2028-01-01"
	binding1, binding2 := f.NewID(), f.NewID()
	legal := object{"from": from, "bindings": []string{binding2, binding1}, "entityName": "归属原名"}
	source := object{"rule": "first-hire", "decision": object{"source": decision, "version": ed1, "line": line1},
		"legal":    []object{legal, {"from": "2028-02-01", "bindings": nil}},
		"segments": []object{{"from": from, "jobName": "首段", "seats": 0}, {"from": "2028-02-01", "jobName": "后段", "seats": 1}}}
	first := object{"sources": source, "department": dep, "primaryAssignment": assn}
	second := object{"previous": object{"action": hire, "revision": rev1}, "managerExit": nil,
		"locationChange": object{"legal": []object{{"from": "2028-02-01", "bindings": []string{binding1, binding2}}}, "reason": "搬迁"}}
	for _, x := range []struct {
		a, r, kind, day string
		form            object
	}{{hire, rev1, "Hire", from, first}, {change, rev2, "DataChange", "2028-02-01", second}} {
		insert("INSERT INTO staffing.employment_action(instance_id,id,revision,kind,employment_id,assignment_id,actor) VALUES($1,$2,$3,$4,$5,$6,$7)", i, x.a, x.r, x.kind, employment, assn, actor)
		insert(`INSERT INTO staffing.employment_action_revision(instance_id,assignment_id,action_id,revision,business_date,notice,actor,operator_snapshot,adoption)
			VALUES($1,$2,$3,$4,$5::date,'原通知',$6,$7,$8)`, i, assn, x.a, x.r, x.day, actor, object{"subjectId": actor, "displayName": nil, "login": "旧登录", "kind": "user", "identityEvidence": "已记录"}, x.form)
		previous := ""
		if x.a == change {
			previous = rev1
		}
		insert("INSERT INTO staffing.assignment_source VALUES($1,$2,$3,nullif($4,'')::uuid,$5,$3)", i, assn, x.r, previous, x.a)
		insert("INSERT INTO staffing.assignment_member VALUES($1,$2,$3,$4,$3)", i, assn, x.r, x.a)
		if x.a == change {
			insert("INSERT INTO staffing.assignment_member VALUES($1,$2,$3,$4,$5)", i, assn, rev2, hire, rev1)
		}
		grade := object{"id": f.NewID(), "name": "实际职级", "job": job, "jobRevision": rev1, "jobSource": rev1, "revision": rev1, "sourceVersion": rev1}
		insert(`INSERT INTO staffing.assignment_segment(instance_id,assignment_id,version,period,department_id,job_id,adoption,location_id,location_ref,grade_ref)
			VALUES($1,$2,$3,daterange($4::date,null,'[)'),$5,$6,$7,$8,$9,$10)`, i, assn, x.r, x.day, dep, job, object{"from": from, "jobName": x.kind, "position": "", "seats": 0}, dep, object{"id": dep}, grade)
		insert("INSERT INTO staffing.assignment_publication VALUES($1,$2,$3)", i, assn, x.r)
	}
	obs, version := f.NewID(), f.NewID()
	insert("INSERT INTO staffing.duty_observation VALUES($1,$2,$3,'原签发方','518原件')", i, obs, assn)
	insert(`INSERT INTO staffing.duty_observation_revision(instance_id,observation_id,version,actor,digest,dispatch,dispatch_version,fact)
		VALUES($1,$2,$3,$4,'申报摘要',$5,$6,$7)`, i, obs, version, actor, decision, ed1, object{"id": obs, "version": version, "from": from, "observedThrough": "2028-01-03", "number": "518原件", "dispatch": object{"source": decision, "version": ed1, "line": line1}})
	must(t, tx.Commit(ctx))
	read := func(migrated bool) []string {
		t.Helper()
		app, seg, gr, pl, duty, form, operator := "p.members", "s.adoption", "s.grade_ref", "s.location_ref", "d.fact", "r.adoption", "r.operator_snapshot"
		if migrated {
			app = "(SELECT coalesce(jsonb_agg(staffing.appointment_row(m) ORDER BY m.ordinal),'[]') FROM staffing.appointment_member m WHERE (m.instance_id,m.source,m.version)=(p.instance_id,p.source,p.version))"
			seg, gr, pl = "staffing.segment_adoption(s)", "staffing.grade_reference(s)", "staffing.place_reference(s)"
			duty, form, operator = "staffing.duty_evidence(d)", "staffing.action_evidence(r)", "staffing.operator_evidence(r)"
		}
		q := `SELECT data::text FROM (
			SELECT jsonb_build_array('appointment',p.instance_id,p.source,p.version,` + app + `) data FROM staffing.appointment_version p
			UNION ALL SELECT jsonb_build_array('placement',s.instance_id,s.assignment_id,s.version,s.period,` + seg + "," + gr + "," + pl + `) FROM staffing.assignment_segment s
			UNION ALL SELECT jsonb_build_array('duty',d.instance_id,d.observation_id,d.version,` + duty + `) FROM staffing.duty_observation_revision d
			UNION ALL SELECT jsonb_build_array('member',m.instance_id,m.assignment_id,m.version,m.action_id,m.revision,` + form + "," + operator + `)
				FROM staffing.assignment_member m JOIN staffing.employment_action_revision r USING(instance_id,assignment_id,action_id,revision)
		) originals ORDER BY 1`
		rows, err := pool.Query(ctx, q)
		must(t, err)
		values, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, err)
		return values
	}
	original := read(false)
	if len(original) != 8 {
		t.Fatalf("expected 2 editions, 2 segments, 1 paper, 3 source members; got %d", len(original))
	}
	exec := func(sql string) { t.Helper(); _, err := pool.Exec(ctx, sql); must(t, err) }
	refuse := func(message string) {
		t.Helper()
		before := read(false)
		err := bootstrap.Migrate(ctx, pool, migrations.Files)
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("expected %s: %v", message, err)
		}
		var unchanged bool
		must(t, pool.QueryRow(ctx, "SELECT to_regclass('staffing.appointment_member') IS NULL AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=104)").Scan(&unchanged))
		if !unchanged || !reflect.DeepEqual(before, read(false)) {
			t.Fatal("migration changed originals or ledger on failure")
		}
	}
	exec(`ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact;
		UPDATE staffing.assignment_segment SET adoption=adoption||'{"unmapped":42}'; ALTER TABLE staffing.assignment_segment ENABLE TRIGGER immutable_fact`)
	refuse("assignment_segment.adoption.unmapped=2")
	exec(`ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact;
		UPDATE staffing.assignment_segment SET adoption=adoption-'unmapped'; ALTER TABLE staffing.assignment_segment ENABLE TRIGGER immutable_fact;
		CREATE FUNCTION staffing.skip_old_duty() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER skip_old_duty BEFORE UPDATE ON staffing.duty_observation_revision FOR EACH ROW EXECUTE FUNCTION staffing.skip_old_duty()`)
	refuse("duty_observation_revision.fact=1")
	exec("DROP TRIGGER skip_old_duty ON staffing.duty_observation_revision; DROP FUNCTION staffing.skip_old_duty()")
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		if !reflect.DeepEqual(original, read(true)) {
			t.Fatal("changed issuance order, member source or original revision")
		}
	}
	_, err = pool.Exec(ctx, "INSERT INTO staffing.appointment_member(instance_id,source,version,ordinal) VALUES($1,$2,$3,3)", i, decision, ed1)
	if err == nil || !strings.Contains(err.Error(), "already sealed") {
		t.Fatalf("later change to issued roster: %v", err)
	}
}
