//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Use the exact same original keys and fields on each side of the upgrade.
// 00025 separately adds legacy classification provenance to the current Job row.
func catalogUpgradeRows(t *testing.T, db *pgxpool.Pool, kind, suffix string, typed bool) string {
	t.Helper()
	table := "staffing." + kind
	columns := ""
	oldValue := ""
	newValue := ""
	join := ""
	switch suffix {
	case "":
		columns = "t.instance_id,t.enterprise_id,t.id,t.code,t.source_id,t.source_no,t.first_date"
		oldValue = "t.head"
		newValue = "v.publication"
		join = " JOIN " + table + "_published_head v USING(instance_id,id)"
	case "_source":
		columns = "t.instance_id,t.object_id,t.source_id,t.source_no,t.subject_id,t.submission_id,t.digest,t.recorded_at"
		oldValue = "t.snapshot,t.operation,t.operator"
		newValue = "v.publication,d.command,d.actor"
		join = " JOIN " + table + "_publication v USING(instance_id,object_id,source_id) JOIN " + table + "_submission_details d USING(instance_id,object_id,source_id)"
	case "_revision":
		columns = "t.instance_id,t.object_id,t.source_id,t.record_id,t.revision"
		oldValue = "t.fact"
		newValue = "v.record_value"
		join = " JOIN " + table + "_record_details v USING(instance_id,object_id,record_id,revision)"
	case "_read":
		columns = "t.instance_id,t.enterprise_id,t.object_id,t.source_id,t.record_id,t.start_date,t.end_date,t.active"
		oldValue = "t.fact"
		newValue = "v.record_value"
		join = " JOIN " + table + "_current_record v USING(instance_id,object_id,source_id,record_id)"
		if kind == "job" {
			columns += ",t.family_id"
			oldValue += "- 'functionEvidence'"
			newValue += "- 'functionEvidence'"
		} else {
			columns += ",t.valid_period"
		}
	case "_outbox":
		columns = "t.instance_id,t.object_id,t.source_id"
		oldValue = "t.event"
		newValue = "v.published_event"
		join = " JOIN " + table + "_publication_event v USING(instance_id,object_id,source_id)"
	case "_terminal":
		columns = "t.instance_id,t.subject_id,t.submission_id,t.digest,t.closed_at"
		oldValue = "t.result"
		newValue = "v.receipt"
		join = " JOIN " + table + "_receipt v USING(instance_id,subject_id,submission_id)"
	case "_selection":
		columns = "t.instance_id,t.session_id,t.id,t.revision,t.business_date,t.members,t.excluded,t.expires_at,t.cancelled"
		oldValue = "t.query"
		newValue = "v.criteria"
		join = " JOIN " + table + "_selection_criteria v USING(instance_id,session_id,id)"
	default:
		t.Fatalf("unknown test relation %q", suffix)
	}
	if !typed {
		newValue = oldValue
		join = ""
	}
	var rows string
	query := "SELECT coalesce(string_agg(row_value,E'\\n' ORDER BY row_value),'') FROM (SELECT jsonb_build_array(" + columns + "," + newValue + ")::text row_value FROM " + table + suffix + " t" + join + ") original"
	must(t, db.QueryRow(t.Context(), query).Scan(&rows))
	return rows
}

func TestStaffing312OriginalPositionMembersUpgrade(t *testing.T) {
	ctx := t.Context()
	db := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, db, hireMigrationSet(t, func(v string) bool { return v <= "00088" || v == "00093" || v == "00098" })))
	instance, enterprise, object, operator := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	data := map[string]string{"name": "历史岗位"}
	refs := map[string]d.PositionAdoption{}
	for _, field := range []string{"departmentId", "jobId", "locationId"} {
		data[field] = f.NewID()
		refs[field] = d.PositionAdoption{ReferenceAdoption: d.ReferenceAdoption{BusinessAt: "2020-01-01", SourceVersion: f.NewID(), RecordID: f.NewID(), Revision: f.NewID()}, Name: "原采用"}
	}
	decision := func(from, end, op, reason string) d.Record {
		return d.Record{ID: f.NewID(), Revision: f.NewID(), Date: from, End: end, Type: op, Reason: reason, ReasonLabel: "经办原因", Data: data, PositionRefs: refs}
	}
	first := decision("2020-01-01", "2024-01-01", "CREATE", "NEW_POSITION")
	middle := decision("2024-01-01", "2027-01-01", "CHANGE", "NAME_ADJUSTMENT")
	last := decision("2027-01-01", "", "CHANGE", "NAME_ADJUSTMENT")
	corrected := first
	corrected.End = last.Date
	corrected.Revision = f.NewID()
	sources := []string{f.NewID(), f.NewID()}
	for i, records := range [][]d.Record{{first, middle, last}, {corrected, last}} {
		tx, err := db.Begin(ctx)
		must(t, err)
		timeline := d.Timeline{Kind: d.Position, ID: object, Enterprise: enterprise, Code: "E410", Source: sources[i], Number: int64(i + 1), Records: records}
		publication, err := json.Marshal(timeline)
		must(t, err)
		request := s.Command{Kind: s.Position, SubmissionID: f.NewID(), Digest: make([]byte, 32), Input: s.Input{Action: "CREATE"}}
		if i > 0 {
			request.Input = s.Input{Action: "DELETE", RecordID: middle.ID, ExpectedRecordRevision: middle.Revision, ExpectedSourceVersion: sources[i-1]}
			request.ObjectID = object
		}
		command, err := json.Marshal(request)
		must(t, err)
		// Older releases accepted a separate English name on the original input.
		// Keep a nonempty value verbatim in one source and an explicit null in the other.
		originalName := `"  E410 Position  "`
		if i == 1 {
			originalName = `null`
		}
		_, err = tx.Exec(ctx, `INSERT INTO staffing.position(instance_id,enterprise_id,id,code,source_id,source_no,first_date,head)
			VALUES($1,$2,$3,'E410',$4,$5,'2020-01-01',$6)
			ON CONFLICT(instance_id,id) DO UPDATE SET source_id=excluded.source_id,source_no=excluded.source_no,head=excluded.head`, instance, enterprise, object, sources[i], i+1, publication)
		must(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO staffing.position_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,snapshot,operation,operator)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,jsonb_set($9::jsonb,'{Input,nameEn}',$10::jsonb),'{"displayName":null}')`, instance, object, sources[i], i+1, operator, request.SubmissionID, request.Digest, publication, command, originalName)
		must(t, err)
		for _, r := range records {
			b, err := json.Marshal(r)
			must(t, err)
			_, err = tx.Exec(ctx, "INSERT INTO staffing.position_revision VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING", instance, object, r.ID, r.Revision, sources[i], b)
			must(t, err)
		}
		_, err = tx.Exec(ctx, "INSERT INTO staffing.position_outbox VALUES($1,$2,$3,'{}')", instance, object, sources[i])
		must(t, err)
		must(t, tx.Commit(ctx))
	}
	before := catalogUpgradeRows(t, db, "position", "_source", false)
	_, err := db.Exec(ctx, `ALTER TABLE staffing.position_source DISABLE TRIGGER immutable_source;
		UPDATE staffing.position_source SET operator=operator||'{"unmapped_member_test":[]}';
		ALTER TABLE staffing.position_source ENABLE TRIGGER immutable_source`)
	must(t, err)
	err = bootstrap.Migrate(ctx, db, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "staffing.position_source.operator.unmapped_member_test=2") {
		t.Fatalf("缺少字段及影响行数: %v", err)
	}
	var intact bool
	must(t, db.QueryRow(ctx, `SELECT to_regclass('staffing.position_source_member') IS NULL AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=105)
		AND count(*)=2 AND bool_and(operator ? 'unmapped_member_test') FROM staffing.position_source`).Scan(&intact))
	if !intact {
		t.Fatal("失败后原发布或账本发生变化")
	}
	_, err = db.Exec(ctx, `ALTER TABLE staffing.position_source DISABLE TRIGGER immutable_source;
		UPDATE staffing.position_source SET operator=operator-'unmapped_member_test';
		ALTER TABLE staffing.position_source ENABLE TRIGGER immutable_source`)
	must(t, err)
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	if before != catalogUpgradeRows(t, db, "position", "_source", true) {
		t.Fatal("升级后原版本的成员、原办理或采用有变化")
	}
	var pos []int32
	must(t, db.QueryRow(ctx, `SELECT array_agg(m.ordinal ORDER BY s.source_no) FROM staffing.position_source_member m JOIN staffing.position_source s USING(instance_id,object_id,source_id)
		WHERE m.instance_id=$1 AND m.object_id=$2 AND m.record_id=$3 AND m.revision=$4`, instance, object, last.ID, last.Revision).Scan(&pos))
	if len(pos) != 2 || pos[0] != 3 || pos[1] != 2 {
		t.Fatalf("共享修订的原行序: %v", pos)
	}
	_, err = db.Exec(ctx, `INSERT INTO staffing.position_source_member(instance_id,object_id,source_id,ordinal,record_id,revision) VALUES($1,$2,$3,3,$4,$5)`, instance, object, sources[1], middle.ID, middle.Revision)
	if err == nil || !strings.Contains(err.Error(), "already sealed") {
		t.Fatalf("允许在已发布的来源补回被删行: %v", err)
	}
}
