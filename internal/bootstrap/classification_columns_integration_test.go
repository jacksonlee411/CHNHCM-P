//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Compare every original column (including unrelated physical fields such as
// recorded_at, excluded and digest) at each released row's original identity.
type classificationLayout struct {
	table, kind string
	columns     map[string][]string
}

func classificationBaseline(t *testing.T, pool *pgxpool.Pool, table string) classificationLayout {
	t.Helper()
	layout := classificationLayout{table: table, kind: strings.ReplaceAll(table, "_", ""), columns: map[string][]string{}}
	for _, suffix := range []string{"", "_source", "_revision", "_read", "_terminal", "_outbox", "_selection"} {
		var cols []string
		must(t, pool.QueryRow(t.Context(), `SELECT array_agg(attname::text ORDER BY attnum) FROM pg_attribute
            WHERE attrelid=$1::regclass AND attnum>0 AND NOT attisdropped`, "staffing."+table+suffix).Scan(&cols))
		layout.columns[suffix] = cols
	}
	return layout
}

func (l classificationLayout) digest(t *testing.T, pool *pgxpool.Pool, suffix string, normalized bool) string {
	t.Helper()
	source := "staffing." + l.table + suffix + " v"
	row := "to_jsonb(v)"
	if normalized {
		view, keys, value := "", "", ""
		switch suffix {
		case "":
			view, keys, value = "current", "m.object_id=v.id AND m.source_id=v.source_id", "'head',m.timeline"
		case "_source":
			view, keys, value = "source", "m.object_id=v.object_id AND m.source_id=v.source_id", "'operation',m.operation,'operator',m.operator,'snapshot',s.timeline"
		case "_revision":
			view, keys, value = "record", "m.object_id=v.object_id AND m.record_id=v.record_id AND m.revision=v.revision", "'fact',m.fact"
		case "_read":
			view, keys, value = "read", "m.object_id=v.object_id AND m.record_id=v.record_id AND m.source_id=v.source_id", "'fact',m.fact"
		case "_terminal":
			view, keys, value = "receipt", "m.subject_id=v.subject_id AND m.submission_id=v.submission_id", "'result',m.result"
		case "_outbox":
			view, keys, value = "event", "m.object_id=v.object_id AND m.source_id=v.source_id", "'event',m.event"
		case "_selection":
			view, keys, value = "draft", "m.session_id=v.session_id AND m.id=v.id", "'query',m.query"
		}
		source += " LEFT JOIN staffing.classification_" + view + " m ON m.directory_kind=$2 AND m.instance_id=v.instance_id AND " + keys
		if suffix == "_source" {
			source += " LEFT JOIN staffing.classification_timeline s ON (s.directory_kind,s.instance_id,s.object_id,s.source_id)=(m.directory_kind,m.instance_id,m.object_id,m.source_id)"
		}
		row += " || jsonb_build_object(" + value + ")"
	}
	args := []any{l.columns[suffix]}
	if normalized {
		args = append(args, l.kind)
	}
	var hash string
	query := `SELECT encode(sha256(convert_to(coalesce(string_agg(f::text,E'\n' ORDER BY f::text),''),'UTF8')),'hex')
        FROM (SELECT (SELECT jsonb_object_agg(key,value) FROM jsonb_each(` + row + `) WHERE key=ANY($1::text[])) f FROM ` + source + `) originals`
	must(t, pool.QueryRow(t.Context(), query, args...).Scan(&hash))
	return hash
}

// Use the released 94 ledger and full source documents. The third source must
// still contain the unchanged first member even though its revision was created
// by the second source. Each source has a different head or member composition.
func TestClassificationColumnsUpgradeAndRollback(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	release := hireMigrationSet(t, func(prefix string) bool { return prefix <= "00088" || prefix == "00094" })
	err := bootstrap.Migrate(ctx, pool, release)
	must(t, err)
	var layouts []classificationLayout
	for _, table := range []string{"job_family", "job_function"} {
		layout := classificationBaseline(t, pool, table)
		layouts = append(layouts, layout)
		seedClassification145(t, ctx, pool, layout)
	}
	snapshot := func(normalized bool) map[string]string {
		hashes := map[string]string{}
		for _, l := range layouts {
			for suffix := range l.columns {
				hashes[l.table+suffix] = l.digest(t, pool, suffix, normalized)
			}
		}
		return hashes
	}
	baseline := snapshot(false)
	exec := func(q string) { _, err := pool.Exec(ctx, q); must(t, err) }
	exec(`ALTER TABLE staffing.job_function_source DISABLE TRIGGER immutable_source;
        UPDATE staffing.job_function_source SET operator=operator||'{"unmapped":null}'::jsonb WHERE source_no=1;
        ALTER TABLE staffing.job_function_source ENABLE TRIGGER immutable_source;
        ALTER TABLE staffing.job_family_source DISABLE TRIGGER immutable_source;
        UPDATE staffing.job_family_source SET snapshot=jsonb_set(snapshot,'{records,1,revision}',to_jsonb(gen_random_uuid())) WHERE source_no=2;
        ALTER TABLE staffing.job_family_source ENABLE TRIGGER immutable_source;
        ALTER TABLE staffing.job_function_outbox DISABLE TRIGGER immutable_event;
        UPDATE staffing.job_function_outbox SET event=jsonb_set(event,'{action}','"CREATE"') WHERE event->>'action'='CORRECT';
        ALTER TABLE staffing.job_function_outbox ENABLE TRIGGER immutable_event`)
	corrupted := snapshot(false)
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	for _, path := range []string{"staffing.job_function_source.operator.unmapped=1", "staffing.job_family_source.snapshot.records[]=1", "staffing.job_function_outbox.event.action=1"} {
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	var rollback bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('staffing.classification_member') IS NULL AND
       NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=99 AND is_applied)`).Scan(&rollback))
	check := func(want, got map[string]string) {
		t.Helper()
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("changed rows of %s", k)
			}
		}
	}
	if !rollback {
		t.Fatal("partial new structure or ledger")
	}
	check(corrupted, snapshot(false))
	exec(`ALTER TABLE staffing.job_function_source DISABLE TRIGGER immutable_source;
        UPDATE staffing.job_function_source SET operator=operator-'unmapped' WHERE source_no=1;
        ALTER TABLE staffing.job_function_source ENABLE TRIGGER immutable_source;
        ALTER TABLE staffing.job_family_source DISABLE TRIGGER immutable_source;
        UPDATE staffing.job_family_source s SET snapshot=jsonb_set(s.snapshot,'{records,1,revision}',to_jsonb(r.revision))
            FROM staffing.job_family_revision r WHERE (r.instance_id,r.object_id,r.source_id)=(s.instance_id,s.object_id,s.source_id)
            AND r.record_id::text=s.snapshot#>>'{records,1,id}' AND s.source_no=2;
        ALTER TABLE staffing.job_family_source ENABLE TRIGGER immutable_source;
        ALTER TABLE staffing.job_function_outbox DISABLE TRIGGER immutable_event;
        UPDATE staffing.job_function_outbox o SET event=jsonb_set(o.event,'{action}',s.operation#>'{Input,action}')
            FROM staffing.job_function_source s WHERE (o.instance_id,o.object_id,o.source_id)=(s.instance_id,s.object_id,s.source_id) AND s.source_no=3;
        ALTER TABLE staffing.job_function_outbox ENABLE TRIGGER immutable_event`)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		check(baseline, snapshot(true))
	}
	for _, l := range layouts {
		var shared int
		must(t, pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT revision FROM staffing.`+l.table+`_source_member GROUP BY revision HAVING count(*)>1) reused`).Scan(&shared))
		if shared != 1 {
			t.Fatalf("%s shared revisions: %d", l.table, shared)
		}
		_, err = pool.Exec(ctx, "INSERT INTO staffing."+l.table+"_source_member SELECT instance_id,object_id,source_id,ordinal+10,record_id,revision FROM staffing."+l.table+"_source_member LIMIT 1")
		if err == nil || !strings.Contains(err.Error(), "sealed") {
			t.Fatalf("%s admitted an append after commit: %v", l.table, err)
		}
		source := "staffing." + l.table + "_source"
		_, err = pool.Exec(ctx, `INSERT INTO `+source+` SELECT (jsonb_populate_record(NULL::`+source+`, to_jsonb(s) ||
            jsonb_build_object('source_no',s.source_no+100,'source_id',gen_random_uuid(),'created_xid',pg_current_xact_id()::text))).* FROM `+source+` s LIMIT 1`)
		if err == nil || !strings.Contains(err.Error(), "incomplete classification source members") {
			t.Fatalf("%s committed an incomplete source: %v", l.table, err)
		}
	}
}

func seedClassification145(t *testing.T, ctx context.Context, pool *pgxpool.Pool, l classificationLayout) {
	t.Helper()
	instance, enterprise, subject, id := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	name := "staffing." + l.table
	kind := d.Kind(l.kind)
	first := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2000-01-01", Type: "CREATE", Reason: "ORIGINAL", ReasonLabel: "原设立", Data: map[string]string{"name": "原名", "nameEn": "Original", "description": ""}}
	second := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2010-01-01", Type: "CHANGE", Reason: "CHANGE", ReasonLabel: "调整", Data: map[string]string{"name": "新名"}}
	for i, action := range []string{"CREATE", "ADD", "CORRECT"} {
		source, submission := foundation.NewID(), foundation.NewID()
		records := []d.Record{first}
		if i == 1 {
			first.End = second.Date
			first.Revision = foundation.NewID()
		}
		if i == 2 {
			second.Revision = foundation.NewID()
			second.Data = map[string]string{"name": "更正名"}
		}
		if i > 0 {
			records = []d.Record{first, second}
		}
		timeline := d.Timeline{Kind: kind, ID: id, Enterprise: enterprise, Source: source, Code: "OLD145", Number: int64(i + 1), Records: records}
		tx, err := pool.Begin(ctx)
		must(t, err)
		exec := func(q string, args ...any) {
			t.Helper()
			_, e := tx.Exec(ctx, q, args...)
			if e != nil {
				_ = tx.Rollback(ctx)
				t.Fatal(e)
			}
		}
		command := staff.Command{Kind: staff.Kind(kind), SubmissionID: submission, Digest: make([]byte, 32), Input: staff.Input{Action: action}}
		if i == 2 {
			command.Input.Changes = map[string]*string{"description": nil}
		}
		exec("INSERT INTO "+name+" VALUES($1,$2,$3,'OLD145',$4,$5,'2000-01-01',$6) ON CONFLICT(instance_id,id) DO UPDATE SET source_id=excluded.source_id,source_no=excluded.source_no,head=excluded.head", instance, enterprise, id, source, i+1, timeline)
		exec("INSERT INTO "+name+`_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,snapshot,operation,operator)
            VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'{"displayName":null}')`, instance, id, source, i+1, subject, submission, command.Digest, timeline, command)
		exec("DELETE FROM "+name+"_read WHERE instance_id=$1 AND object_id=$2", instance, id)
		for _, r := range records {
			exec("INSERT INTO "+name+"_revision VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING", instance, id, r.ID, r.Revision, source, r)
			exec("INSERT INTO "+name+"_read(instance_id,enterprise_id,object_id,record_id,source_id,start_date,end_date,active,fact) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,'')::date,true,$8)", instance, enterprise, id, r.ID, source, r.Date, r.End, r)
		}
		result := staff.Result{Kind: staff.Kind(kind), SubmissionID: submission, Outcome: "accepted", ObjectID: id, SourceVersion: source, Action: action}
		exec("INSERT INTO "+name+"_terminal(instance_id,subject_id,submission_id,digest,result) VALUES($1,$2,$3,$4,$5)", instance, subject, submission, command.Digest, result)
		event := map[string]any{"type": "staffing." + l.kind + ".changed", "objectId": id, "sourceVersion": source, "sourceNumber": i + 1, "action": action, "submissionId": submission}
		exec("INSERT INTO "+name+"_outbox VALUES($1,$2,$3,$4)", instance, id, source, event)
		if i == 0 {
			query, _ := json.Marshal(staff.Query{Q: "原名", JobFunctionMissing: true})
			exec("INSERT INTO "+name+`_selection(instance_id,session_id,id,revision,business_date,query,members,expires_at) VALUES($1,$2,$3,$4,'2010-01-01',$5,$6,clock_timestamp())`, instance, foundation.NewID(), foundation.NewID(), foundation.NewID(), query, []string{id})
		}
		must(t, tx.Commit(ctx))
	}
	t.Logf("%s: three released sources", l.table)
}
