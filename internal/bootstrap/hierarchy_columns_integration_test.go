//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Read both layouts by the retained publication. Empty evidence and a
// reporting-only event in early ledgers must round-trip without new values.
func hierarchyPublicationForUpgrade(t *testing.T, db *pgxpool.Pool, source string, old bool) string {
	t.Helper()
	actor := `jsonb_strip_nulls(jsonb_build_object('subjectId',v.operator_subject_id,'kind',v.operator_kind,'identityEvidence',v.operator_identity_evidence))
		|| CASE WHEN v.operator_display_name_present THEN jsonb_build_object('displayName',v.operator_display_name) ELSE '{}'::jsonb END
		|| CASE WHEN v.operator_login_present THEN jsonb_build_object('login',v.operator_login) ELSE '{}'::jsonb END`
	event := `jsonb_strip_nulls(jsonb_build_object('purpose',e.original_purpose))
		|| CASE WHEN e.event_type IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('type',e.event_type,
		'hierarchyId',e.hierarchy_id,'sourceVersion',e.source_id,'versionNo',v.version_no) END`
	if old {
		actor, event = "v.operator", "e.event"
	}
	query := `SELECT jsonb_build_array(v.instance_id,v.hierarchy_id,v.source_id,v.version_no,v.recorded_at,v.submission_id,` + actor + "," + event + `)::text
		FROM staffing.position_hierarchy_version v JOIN staffing.position_hierarchy_outbox e USING(instance_id,hierarchy_id,source_id)
		WHERE v.source_id=$1`
	var publication string
	must(t, db.QueryRow(t.Context(), query, source).Scan(&publication))
	return publication
}

func TestStaffing312HierarchyColumnUpgrade(t *testing.T) {
	ctx := t.Context()
	db := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, db, hireMigrationSet(t, func(v string) bool { return v <= "00088" || v == "00093" })))
	instance, enterprise, hierarchy, subject := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	_, err := db.Exec(ctx, "INSERT INTO staffing.position_hierarchy(instance_id,enterprise_id,id) VALUES($1,$2,$3)", instance, enterprise, hierarchy)
	must(t, err)
	type publication struct{ source, submission, before string }
	var originals []publication
	for n, actor := range []string{`{"displayName":null}`, `{"displayName":"","login":null}`, `{}`} {
		p := publication{source: foundation.NewID(), submission: foundation.NewID()}
		_, err = db.Exec(ctx, `INSERT INTO staffing.position_hierarchy_version
			(instance_id,hierarchy_id,source_id,version_no,operator,recorded_at,submission_id)
			VALUES($1,$2,$3,$4,$5,clock_timestamp(),$6)`, instance, hierarchy, p.source, n+1, actor, p.submission)
		must(t, err)
		_, err = db.Exec(ctx, `INSERT INTO staffing.position_hierarchy_outbox VALUES($1,$2,$3,'{"purpose":"reporting"}')`, instance, hierarchy, p.source)
		must(t, err)
		_, err = db.Exec(ctx, `INSERT INTO staffing.position_hierarchy_terminal(instance_id,subject_id,submission_id,result)
			VALUES($1,$2,$3,jsonb_build_object('kind','positionhierarchy','submissionId',$3::uuid,'outcome','accepted','objectId',$4::uuid,'sourceVersion',$5::uuid))`, instance, subject, p.submission, hierarchy, p.source)
		must(t, err)
		p.before = hierarchyPublicationForUpgrade(t, db, p.source, true)
		originals = append(originals, p)
	}
	_, err = db.Exec(ctx, `ALTER TABLE staffing.position_hierarchy_outbox DISABLE TRIGGER immutable_event;
		UPDATE staffing.position_hierarchy_outbox SET event=event||'{"unexpected":[]}' WHERE event ? 'purpose';
		ALTER TABLE staffing.position_hierarchy_outbox ENABLE TRIGGER immutable_event`)
	must(t, err)
	err = bootstrap.Migrate(ctx, db, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "staffing.position_hierarchy_outbox.event.unexpected=3") {
		t.Fatalf("缺少坏字段及影响行数: %v", err)
	}
	var intact bool
	must(t, db.QueryRow(ctx, `SELECT count(*)=3 AND bool_and(event ? 'unexpected')
		AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=98 AND is_applied)
		AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='staffing.position_hierarchy_version'::regclass AND attname='operator_kind' AND NOT attisdropped)
		FROM staffing.position_hierarchy_outbox`).Scan(&intact))
	if !intact {
		t.Fatal("失败改变了原发布、数据结构或账本")
	}
	_, err = db.Exec(ctx, `ALTER TABLE staffing.position_hierarchy_outbox DISABLE TRIGGER immutable_event;
		UPDATE staffing.position_hierarchy_outbox SET event=event-'unexpected';
		ALTER TABLE staffing.position_hierarchy_outbox ENABLE TRIGGER immutable_event`)
	must(t, err)
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, db))
	for _, p := range originals {
		if p.before != hierarchyPublicationForUpgrade(t, db, p.source, false) {
			t.Fatal("原办理人、发布次序或旧事件变化")
		}
		must(t, db.QueryRow(ctx, `SELECT outcome='accepted' AND hierarchy_id=$4 AND source_id=$5 FROM staffing.position_hierarchy_terminal
			WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3`, instance, subject, p.submission, hierarchy, p.source).Scan(&intact))
		if !intact {
			t.Fatal("原回执丢失办理对象或发布来源")
		}
	}
}
