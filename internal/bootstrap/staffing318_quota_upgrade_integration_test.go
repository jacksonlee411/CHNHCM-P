//go:build integration

package bootstrap_test

import (
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Classification shipped on the complete 00088 ledger. Losing the 00081
// migration and its table does not turn it into a supported earlier release.
func TestStaffing318QuotaRejectsIncompleteClassificationLedger(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	baseline := hireMigrationSet(t, func(v string) bool {
		return v <= "00089" || v == "00093" || v == "00094" || v == "00099"
	})
	must(t, bootstrap.Migrate(ctx, pool, baseline))
	_, err := pool.Exec(ctx, `DELETE FROM public.goose_db_version WHERE version_id=81; DROP TABLE recruiting.offer_query`)
	must(t, err)

	ledger := func() string {
		t.Helper()
		var rows string
		must(t, pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(v) ORDER BY id)::text FROM public.goose_db_version v`).Scan(&rows))
		return rows
	}
	before := ledger()
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "refusing to migrate a different development model") {
		t.Fatalf("expected the upgrader to reject the incomplete ledger at entry, got %v", err)
	}
	var tableExists bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('recruiting.offer_query') IS NOT NULL`).Scan(&tableExists))
	if ledger() != before || tableExists {
		t.Fatal("rejected upgrade changed the ledger or recreated the missing offer table")
	}
}

// The two sources share a record revision. The second adds a zero after an
// explicitly unset amount. The receipt's target order differs from UUID order.
func TestStaffing318QuotaUpgrade(t *testing.T) {
	type M = map[string]any
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00088" })))
	instance, object, target, subject := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	first, second, receipt := foundation.NewID(), foundation.NewID(), foundation.NewID()
	record, revision := foundation.NewID(), foundation.NewID()
	audit := M{"action": "create", "sourceVersion": first, "subjectId": subject, "recordedAt": "2026-12-03T19:28:45.987654321+08:00", "displayName": "经办旧名", "login": "", "identityKind": "local"}
	initial := M{"recordId": record, "revision": revision, "effectiveDate": "2025-01-01", "quota": nil, "reason": "", "audit": audit}
	zero := M{"recordId": foundation.NewID(), "revision": foundation.NewID(), "effectiveDate": "2025-06-01", "quota": 0, "reason": "已核零额", "audit": audit}
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	insert := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(t, err) }
	insert("INSERT INTO staffing.quota(instance_id,enterprise_id,id,target_kind,target_id,source_id) VALUES($1,$2,$3,'department',$4,$5)", instance, foundation.NewID(), object, target, second)
	for i, src := range []string{first, second} {
		records := []M{initial}
		key, selected, action := foundation.NewID(), record, "create"
		if i == 1 {
			records = append(records, zero)
			key = receipt
			selected = zero["recordId"].(string)
			action = "allocate"
		}
		snapshot := M{"quotaId": object, "departmentId": target, "sourceVersion": src, "sourceNumber": i + 1, "records": records}
		operator := M{"subjectId": subject, "displayName": "办理人原名", "login": nil, "kind": "local", "identityEvidence": "原证据"}
		insert("INSERT INTO staffing.quota_source VALUES($1,$2,$3,$4,$5,$6,$7,$8,now(),$9,$10)", instance, object, src, i+1, key, subject, action, selected, snapshot, operator)
		insert("INSERT INTO staffing.quota_outbox VALUES($1,$2,$3,$4)", instance, object, src, M{"type": "staffing.quota.changed", "departmentId": target, "quotaId": object, "sourceVersion": src, "submissionId": key, "action": action})
	}
	insert(`INSERT INTO staffing.quota_terminal(instance_id,subject_id,submission_id,digest,result) VALUES($1,$2,$3,decode(repeat('12',32),'hex'),$4)`, instance, subject, receipt, M{
		"kind": "staffingquota", "outcome": "accepted", "submissionId": receipt, "departmentId": target, "quotaChanges": []M{
			{"targetKind": "department", "targetId": target, "quotaId": object, "sourceVersion": second, "recordId": zero["recordId"]},
			{"targetKind": "position", "targetId": foundation.NewID(), "quotaId": foundation.NewID(), "sourceVersion": foundation.NewID(), "recordId": foundation.NewID()},
		}})
	must(t, tx.Commit(ctx))
	read := func(query string) []string {
		t.Helper()
		rows, err := pool.Query(ctx, query)
		must(t, err)
		facts, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, err)
		return facts
	}
	facts := func(source, terminal, event string) []string {
		return read(`SELECT doc::text FROM (
 SELECT jsonb_build_array('source',instance_id,object_id,source_id,snapshot,operator) AS doc FROM ` + source + `
 UNION ALL SELECT jsonb_build_array('receipt',instance_id,subject_id,submission_id,digest,result,closed_at) FROM ` + terminal + `
 UNION ALL SELECT jsonb_build_array('event',instance_id,object_id,source_id,` + event + `) FROM staffing.quota_outbox) x ORDER BY doc::text`)
	}
	old := func() []string { return facts("staffing.quota_source", "staffing.quota_terminal", "event") }
	expected := old()
	if len(expected) != 5 {
		t.Fatal("missing old source, receipt or event")
	}
	change := func(sql string) { t.Helper(); _, err := pool.Exec(ctx, sql); must(t, err) }
	change(`ALTER TABLE staffing.quota_source DISABLE TRIGGER immutable_source;
 UPDATE staffing.quota_source SET snapshot=snapshot||'{"unmapped":true}'::jsonb;
 ALTER TABLE staffing.quota_source ENABLE TRIGGER immutable_source`)
	reject := func(message string) {
		t.Helper()
		before := old()
		err := bootstrap.Migrate(ctx, pool, migrations.Files)
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("expected %s, got %v", message, err)
		}
		if !slices.Equal(before, old()) || len(read("SELECT version_id::text FROM goose_db_version WHERE version_id=91")) != 0 ||
			len(read("SELECT relname FROM pg_class WHERE oid=to_regclass('staffing.quota_source_record')")) != 0 {
			t.Fatal("failed upgrade changed old rows, schema or ledger")
		}
	}
	reject("quota_source.snapshot.unmapped=2")
	change(`ALTER TABLE staffing.quota_source DISABLE TRIGGER immutable_source;
 UPDATE staffing.quota_source SET snapshot=snapshot-'unmapped';
 ALTER TABLE staffing.quota_source ENABLE TRIGGER immutable_source;
 CREATE FUNCTION public.skip_second_quota() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.source_no=2 THEN RETURN NULL; END IF; RETURN NEW; END$$;
 CREATE TRIGGER skip_second_quota BEFORE UPDATE ON staffing.quota_source FOR EACH ROW EXECUTE FUNCTION public.skip_second_quota()`)
	reject("quota_source.operator=1")
	change("DROP TRIGGER skip_second_quota ON staffing.quota_source; DROP FUNCTION public.skip_second_quota()")
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		actual := facts("staffing.quota_source_history", "staffing.quota_receipt", `jsonb_build_object('type',event_type,'departmentId',target_id,'quotaId',quota_id,'sourceVersion',source_id,'submissionId',submission_id,'action',action)`)
		if !slices.Equal(expected, actual) {
			t.Fatal("source membership, audit, event or ordered receipt changed")
		}
	}
}

// 00028 migrated the published 00027 position source and date ranges as full
// row images. An old event has neither action nor quotaId, unlike a new event.
func TestStaffing318OriginalPositionQuota(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00027" })))
	instance, position, positionSource, subject := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	source, record, version, key := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	insert := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(t, err) }
	// The quota adopts a published position. Its original source must still
	// resolve after both the quota and the position migrations have run.
	enterprise, name := foundation.NewID(), "原核编岗位"
	department, job, location := foundation.NewID(), foundation.NewID(), foundation.NewID()
	data := map[string]string{"name": name, "departmentId": department, "jobId": job, "locationId": location}
	refs := map[string]d.PositionAdoption{}
	for _, field := range []string{"departmentId", "jobId", "locationId"} {
		refs[field] = d.PositionAdoption{
			ReferenceAdoption: d.ReferenceAdoption{BusinessAt: "2020-01-01", SourceVersion: foundation.NewID(), RecordID: foundation.NewID(), Revision: foundation.NewID()},
			Name:              d.PositionLabel(field),
		}
	}
	positionRecord := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2020-01-01", Type: "CREATE", Reason: "NEW_POSITION", ReasonLabel: "新建岗位", Data: data, PositionRefs: refs}
	head := d.Timeline{Kind: d.Position, ID: position, Enterprise: enterprise, Code: "P318", Source: positionSource, Number: 1, Records: []d.Record{positionRecord}}
	request := s.Command{Kind: s.Position, SubmissionID: foundation.NewID(), Digest: make([]byte, 32),
		Input: s.Input{Action: "create", Code: head.Code, Name: &name, EffectiveDate: positionRecord.Date, DepartmentID: &department, JobID: &job, LocationID: &location}}
	insert(`INSERT INTO staffing.position VALUES($1,$2,$3,$4,$5,1,$6,$7)`, instance, enterprise, position, head.Code, positionSource, positionRecord.Date, head)
	insert(`INSERT INTO staffing.position_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,snapshot,operation,operator)
 VALUES($1,$2,$3,1,$4,$5,$6,$7,$8,$9)`, instance, position, positionSource, subject, request.SubmissionID, request.Digest, head, request, access.OperatorSnapshot{SubjectID: subject, Kind: "local"})
	insert(`INSERT INTO staffing.position_revision VALUES($1,$2,$3,$4,$5,$6)`, instance, position, positionRecord.ID, positionRecord.Revision, positionSource, positionRecord)
	insert(`INSERT INTO staffing.position_read(instance_id,enterprise_id,object_id,record_id,source_id,start_date,active,fact)
 VALUES($1,$2,$3,$4,$5,$6,true,$7)`, instance, enterprise, position, positionRecord.ID, positionSource, positionRecord.Date, positionRecord)
	insert(`INSERT INTO staffing.position_outbox VALUES($1,$2,$3,$4)`, instance, position, positionSource, map[string]any{
		"type": "staffing.position.changed", "objectId": position, "sourceVersion": positionSource, "sourceNumber": head.Number, "action": request.Input.Action, "submissionId": request.SubmissionID,
	})
	insert(`INSERT INTO staffing.position_terminal(instance_id,subject_id,submission_id,digest,result) VALUES($1,$2,$3,$4,$5)`, instance, subject, request.SubmissionID, request.Digest,
		s.Result{Kind: s.Position, Outcome: "accepted", Action: request.Input.Action, SubmissionID: request.SubmissionID, ObjectID: position, SourceVersion: positionSource, SelectedRecordID: positionRecord.ID, SelectedRecordRevision: positionRecord.Revision})
	insert(`INSERT INTO staffing.quota_source VALUES($1,$2,$3,1,NULL,$4,$5,$6,'SET','原核编','原经办',
 '2026-11-20T11:00:00.123456+08:00',$7,'2026-01-01','2026-02-01',NULL,2)`, instance, position, source, key, subject, positionSource, record)
	insert(`INSERT INTO staffing.quota_record VALUES($1,$2,$3,$4,$5,daterange('2026-02-01',NULL,'[)'),2,'原核编','当时姓名','2026-11-20T11:00:00.123456+08:00')`, instance, position, source, record, version)
	insert(`INSERT INTO staffing.quota_outbox VALUES($1,$2,$3,jsonb_build_object('type','staffing.quota.changed','sourceVersion',$3::uuid,'positionId',$2::uuid,'submissionId',$4::uuid))`, instance, position, source, key)
	insert(`INSERT INTO staffing.quota_terminal(instance_id,subject_id,submission_id,digest,result) VALUES($1,$2,$3,decode(repeat('00',32),'hex'),
 jsonb_build_object('kind','quota','outcome','accepted','action','SET','submissionId',$3::uuid,'objectId',$4::uuid,'sourceVersion',$5::uuid,'selectedRecordId',$6::uuid,'selectedRecordRevision',$7::uuid))`, instance, subject, key, position, source, record, version)
	must(t, tx.Commit(ctx))
	values := func(sql string) string {
		t.Helper()
		var text string
		must(t, pool.QueryRow(ctx, sql).Scan(&text))
		return text
	}
	before := values(`SELECT jsonb_build_array(to_jsonb(s),to_jsonb(r),e.event,t.result)::text FROM staffing.quota_source s
 JOIN staffing.quota_record r USING(instance_id,position_id,source_id) JOIN staffing.quota_outbox e USING(instance_id,position_id,source_id)
 JOIN staffing.quota_terminal t USING(instance_id,subject_id,submission_id)`)
	published := catalogUpgradeRows(t, pool, "position", "_source", false)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		if published != catalogUpgradeRows(t, pool, "position", "_source", true) {
			t.Fatal("original adopted position, command or operator changed")
		}
		actual := values(`SELECT jsonb_build_array((to_jsonb(s)-'recorded_at_original')||jsonb_build_object('recorded_at',s.recorded_at_original),
 (to_jsonb(r)-ARRAY['ordinal','recorded_at_original'])||jsonb_build_object('recorded_at',r.recorded_at_original),
 jsonb_strip_nulls(jsonb_build_object('type',e.event_type,'sourceVersion',e.source_id,'positionId',e.target_id,'submissionId',e.submission_id,'action',e.action,'quotaId',e.quota_id)),
 t.result)::text FROM staffing.quota_original_source s JOIN staffing.quota_original_record r USING(instance_id,position_id,source_id)
 JOIN staffing.quota_outbox e ON (e.instance_id,e.object_id,e.source_id)=(s.instance_id,s.position_id,s.source_id)
 JOIN staffing.quota_receipt t ON (t.instance_id,t.subject_id,t.submission_id)=(s.instance_id,s.subject_id,s.submission_id)`)
		if before != actual {
			t.Fatal("original 00027 source, range, event or receipt changed")
		}
	}
}
