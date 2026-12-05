//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestStaffing318HireAndPromotionGradeCandidates(t *testing.T) {
	type M = map[string]any
	x := setupAssignment(t)
	b := x.h.b
	staff := staffing307{t, x.h.f, b}
	grade := staff.create("grade", "G318", "")
	id := grade["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), M{"gradeIds": []string{id}}, nil, 200)
	job := staff.detail("job", x.job, "")
	change := staff.add("grade", grade, "ADD", "2027-07-01", M{"name": "七月职级"}, 200)
	previous := staff.detail("grade", id, rec307(grade)["recordId"].(string))
	promotionURL := "/api/v1/assignments/" + x.hire["assignment"].(string) + "/grade-options"
	for _, tc := range []struct{ day, name, revision string }{
		{"2027-06-30", "资料 G318", rec307(previous)["revision"].(string)},
		{"2027-07-01", "七月职级", change["selectedRecordRevision"].(string)},
		{"2027-07-01", "资料 G318", ""},
	} {
		hire := rows400(t, b, "/api/v1/hires/targets", M{"kind": "grade", "person": x.person, "job": x.job, "arrival": tc.day, "lastDay": tc.day, "search": tc.name, "page": 1})
		promotion := rows400(t, b, promotionURL, M{"businessDate": tc.day, "search": tc.name, "page": 1})
		if tc.revision == "" {
			if len(hire) != 0 || len(promotion) != 0 {
				t.Fatalf("%s 的候选仍按旧名称匹配：%v %v", tc.day, hire, promotion)
			}
			continue
		}
		expected := M{"id": id, "name": tc.name}
		if !reflect.DeepEqual(hire, []M{expected}) {
			t.Fatalf("%s 的入职职级候选：%v", tc.day, hire)
		}
		expected["sourceVersion"], expected["revision"] = previous["headSourceVersion"], tc.revision
		expected["job"], expected["jobSource"], expected["jobRevision"] = x.job, job["headSourceVersion"], rec307(job)["revision"]
		if !reflect.DeepEqual(promotion, []M{expected}) {
			t.Fatalf("%s 的晋升候选为 %v，预期 %v", tc.day, promotion, expected)
		}
	}
}

// 00097 and 00091 have separate physical tables. The shared storage entry
// point still requires the released 00091 predecessor before accepting 00097.
func TestStaffing318GradeRequiresQuotaPredecessor(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool {
		return v <= "00089" || v == "00097"
	})))

	ledger := func() string {
		t.Helper()
		var rows string
		must(t, pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(v) ORDER BY id)::text FROM public.goose_db_version v`).Scan(&rows))
		return rows
	}
	before := ledger()
	err := bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "refusing to migrate a different development model") {
		t.Fatalf("expected the upgrader to refuse 00097 without 00091, got %v", err)
	}
	if ledger() != before {
		t.Fatal("rejected upgrade changed the original ledger")
	}
}

// A later change reuses an earlier revision. The English field in the
// original submitted form and the null patch predate today's write contract.
func TestStaffing318GradeUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00091" })))
	instance, subject := foundation.NewID(), foundation.NewID()
	timeline := d.Timeline{Kind: d.Grade, Enterprise: foundation.NewID(), ID: foundation.NewID(), Code: "OLD318"}
	shared := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2002-01-01", Type: "ADD", Reason: "GRADE_UPDATE", ReasonLabel: "原原因", Data: map[string]string{"name": "当时姓名", "nameEn": "Original English label"}}
	other := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2000-01-01", End: shared.Date, Type: "CREATE", Reason: "NEW_GRADE", ReasonLabel: "原建立", Data: map[string]string{"name": "最初", "description": "第一行\n第二行"}}
	first, second := foundation.NewID(), foundation.NewID()
	tx, e := pool.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	add := func(s string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, s, args...); must(t, e) }
	firstDate := other.Date
	for i, source := range []string{first, second} {
		key := foundation.NewID()
		timeline.Source = source
		timeline.Number = int64(i + 1)
		if i == 1 {
			other.Revision = foundation.NewID()
			other.Data = map[string]string{"name": "更正后的名称"}
		}
		other.Summary = d.Audit{SourceVersion: source, Action: "CORRECT", SubjectID: subject, RecordedAt: "2026-10-21T09:10:11.803991234+08:00"}
		timeline.Records = []d.Record{other, shared}
		if i == 0 {
			add("INSERT INTO staffing.grade VALUES($1,$2,$3,$4,$5,2,$6,$7)", instance, timeline.Enterprise, timeline.ID, timeline.Code, second, firstDate, timeline)
		} else {
			add("UPDATE staffing.grade SET head=$3 WHERE instance_id=$1 AND id=$2", instance, timeline.ID, timeline)
		}
		cmd := map[string]any{"Kind": "grade", "SubmissionID": key, "Digest": make([]byte, 32), "ObjectID": timeline.ID, "Input": map[string]any{"action": "CORRECT", "nameEn": "Originally submitted", "changes": map[string]any{"description": nil}}}
		actor := map[string]any{"subjectId": subject, "displayName": nil, "login": "原经办", "kind": "local", "identityEvidence": "original"}
		add("INSERT INTO staffing.grade_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,snapshot,operation,operator) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", instance, timeline.ID, source, i+1, subject, key, make([]byte, 32), timeline, cmd, actor)
		add("INSERT INTO staffing.grade_revision VALUES($1,$2,$3,$4,$5,$6)", instance, timeline.ID, other.ID, other.Revision, source, other)
		if i == 0 {
			add("INSERT INTO staffing.grade_revision VALUES($1,$2,$3,$4,$5,$6)", instance, timeline.ID, shared.ID, shared.Revision, source, shared)
		}
		event := map[string]any{"type": "staffing.grade.changed", "sourceVersion": source, "submissionId": key, "objectId": timeline.ID, "sourceNumber": i + 1, "action": "CORRECT"}
		add("INSERT INTO staffing.grade_outbox VALUES($1,$2,$3,$4)", instance, timeline.ID, source, event)
		add("INSERT INTO staffing.grade_terminal(instance_id,subject_id,submission_id,digest,result) VALUES($1,$2,$3,$4,$5)", instance, subject, key, make([]byte, 32), staff.Result{Kind: staff.Grade, Outcome: "accepted", SubmissionID: key, SourceVersion: source, SelectedRecordID: other.ID, SelectedRecordRevision: other.Revision, ObjectID: timeline.ID})
	}
	for _, r := range timeline.Records {
		add("INSERT INTO staffing.grade_read(instance_id,enterprise_id,object_id,record_id,source_id,start_date,end_date,active,fact) VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::date,true,$8)", instance, timeline.Enterprise, timeline.ID, r.ID, second, r.Date, r.End, r)
	}
	add("INSERT INTO staffing.grade_selection(instance_id,session_id,id,revision,business_date,query,members,excluded,expires_at) VALUES($1,$2,$3,$4,'2002-01-01',$5,$6,'{}',now())", instance, foundation.NewID(), foundation.NewID(), foundation.NewID(), staff.Query{Q: "当时", FilterField: "name", FilterOperator: "contains", FilterValue: "称", Page: 2, PageSize: 20}, []string{timeline.ID})
	must(t, tx.Commit(ctx))
	query := func(s string) []string {
		t.Helper()
		rows, e := pool.Query(ctx, s)
		must(t, e)
		out, e := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, e)
		return out
	}
	oldSQL := "SELECT jsonb_build_array(instance_id,object_id,source_id,snapshot,operation,operator)::text FROM staffing.grade_source ORDER BY instance_id,object_id,source_no"
	expected := query(oldSQL)
	change := func(s string) { t.Helper(); _, e := pool.Exec(ctx, s); must(t, e) }
	reject := func(message string) {
		t.Helper()
		before := query(oldSQL)
		e := bootstrap.Migrate(ctx, pool, migrations.Files)
		if e == nil || !strings.Contains(e.Error(), message) {
			t.Fatalf("expected %s, got %v", message, e)
		}
		if !reflect.DeepEqual(before, query(oldSQL)) || len(query("SELECT version_id::text FROM goose_db_version WHERE version_id=97")) != 0 || len(query("SELECT relname FROM pg_class WHERE oid=to_regclass('staffing.grade_source_record')")) != 0 {
			t.Fatal("failed upgrade changed old sources, schema or ledger")
		}
	}
	change(`ALTER TABLE staffing.grade_source DISABLE TRIGGER immutable_source;
 UPDATE staffing.grade_source SET operation=jsonb_set(operation,'{Input,unexpected}','true');
 ALTER TABLE staffing.grade_source ENABLE TRIGGER immutable_source`)
	reject("staffing.grade_source.operation=2")
	change(`ALTER TABLE staffing.grade_source DISABLE TRIGGER immutable_source;
 UPDATE staffing.grade_source SET operation=operation#-'{Input,unexpected}',operator=jsonb_set(operator,'{subjectId}','"invalid subject"');
 ALTER TABLE staffing.grade_source ENABLE TRIGGER immutable_source`)
	reject("staffing.grade_source.operator unmapped rows=2")
	change(`ALTER TABLE staffing.grade_source DISABLE TRIGGER immutable_source;
 UPDATE staffing.grade_source SET operator=jsonb_set(operator,'{subjectId}',to_jsonb(subject_id));
 ALTER TABLE staffing.grade_source ENABLE TRIGGER immutable_source`)

	change(`CREATE FUNCTION public.skip_grade_318() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.source_no=2 THEN RETURN NULL; END IF; RETURN NEW; END$$;
 CREATE TRIGGER skip_grade_318 BEFORE UPDATE ON staffing.grade_source FOR EACH ROW EXECUTE FUNCTION public.skip_grade_318()`)
	reject("staffing.grade_source.operator=1")
	change("DROP TRIGGER skip_grade_318 ON staffing.grade_source; DROP FUNCTION public.skip_grade_318()")
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		after := query(strings.Replace(oldSQL, "FROM staffing.grade_source ", "FROM staffing.grade_source_history WHERE catalog_kind='grade' ", 1))
		if !reflect.DeepEqual(expected, after) {
			t.Fatal("source timeline, original input or operator changed")
		}
		members := query("SELECT revision::text FROM staffing.grade_source_record ORDER BY source_id,ordinal")
		repeated := 0
		for _, v := range members {
			if v == shared.Revision {
				repeated++
			}
		}
		if len(members) != 4 || repeated != 2 {
			t.Fatal("shared revision did not occur independently in both sources")
		}
		q := query("SELECT query::text FROM staffing.grade_selection_query")
		var selected staff.Query
		must(t, json.Unmarshal([]byte(q[0]), &selected))
		if selected.Q != "当时" || selected.Page != 2 || selected.PageSize != 20 || selected.FilterValue != "称" {
			t.Fatal("draft query changed")
		}
	}
}

// An imported ladder can reuse a scalar revision while each source retains
// its own adopted grade group. Materialize that historic relationship after
// creating the current and past objects through their real business handlers.
func TestStaffing318OriginalLadderMembers(t *testing.T) {
	h := staffingSetup307(t)
	a := h.create("grade", "ADOPT318-A", "")["id"].(string)
	b := h.create("grade", "ADOPT318-B", "")["id"].(string)
	v := create310(h, "gradeladder", "LADDER318", []string{strings.ToUpper(a), b}, "")
	first := v["headSourceVersion"].(string)
	second := h.correct("gradeladder", v, map[string]any{"gradeIds": []string{strings.ToUpper(b), a}}, nil, 200)["sourceVersion"].(string)
	var firstInput, secondInput string
	must(t, h.f.admin.QueryRow(h.f.ctx, `SELECT a.operation#>>'{Input,gradeIds,0}',b.operation#>>'{Input,changes,gradeIds,0}'
 FROM staffing.grade_source_history a JOIN staffing.grade_source_history b USING(catalog_kind,instance_id,object_id)
 WHERE a.catalog_kind='gradeladder' AND a.instance_id=$1 AND a.source_id=$2 AND b.source_id=$3`, h.f.instance, first, second).Scan(&firstInput, &secondInput))
	if firstInput != strings.ToUpper(a) || secondInput != strings.ToUpper(b) {
		t.Fatal("lost the original spelling of a submitted grade ID")
	}
	v = h.refresh("gradeladder", v)
	h.correct("gradeladder", v, map[string]any{"name": "后续修订"}, nil, 200)
	h.f.exec(`ALTER TABLE staffing.grade_ladder_source_record DISABLE TRIGGER immutable_member`)
	h.f.exec(`UPDATE staffing.grade_ladder_source_record dest SET revision=orig.revision FROM staffing.grade_ladder_source_record orig
 WHERE (orig.instance_id,orig.object_id,orig.record_id)=(dest.instance_id,dest.object_id,dest.record_id)
 AND orig.source_id=$1 AND dest.source_id=$2`, first, second)
	h.f.exec(`ALTER TABLE staffing.grade_ladder_source_record ENABLE TRIGGER immutable_member`)
	var shared string
	for i, source := range []string{first, second} {
		original := h.b.call("GET", base307("gradeladder")+"/"+v["id"].(string)+"?sourceVersion="+source, nil, "", 200)
		r := rec307(original)
		current := r["revision"].(string)
		if i == 0 {
			shared = current
		} else if current != shared {
			t.Fatal("old sources no longer share their selected revision")
		}
		want := []any{a, b}
		if i == 1 {
			want = []any{b, a}
		}
		if !reflect.DeepEqual(r["gradeIds"], want) {
			t.Fatal("original source returned the other source's order")
		}
		members := r["gradeMembers"].([]any)
		for j, item := range members {
			member := item.(map[string]any)
			if member["gradeId"] != want[j] || member["adopted"] == nil {
				t.Fatal("original source lost its grade adoption")
			}
		}
	}
	// One submitted array can address several sources. If any one of them is sealed,
	// the entire insert must roll back, even when an earlier row is still writable.
	ctx := h.f.ctx
	tx, err := h.f.admin.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	openSource := foundation.NewID()
	_, err = tx.Exec(ctx, `INSERT INTO staffing.grade_ladder_source
	 (instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,input_action)
	 SELECT instance_id,object_id,$2,source_no+100,subject_id,$3,digest,'CORRECT'
	 FROM staffing.grade_ladder_source WHERE instance_id=$1 AND source_id=$4`, h.f.instance, openSource, foundation.NewID(), first)
	must(t, err)
	operand := `INSERT INTO staffing.grade_ladder_command_grade(instance_id,object_id,source_id,is_change,ordinal,grade_id)
	 SELECT s.instance_id,s.object_id,s.source_id,false,$4,$3 FROM unnest($2::uuid[]) WITH ORDINALITY proposed(source_id,idx)
	 JOIN staffing.grade_ladder_source s USING(source_id) WHERE s.instance_id=$1 ORDER BY proposed.idx`
	rejectSealed := func(ids []string, ordinal int) {
		t.Helper()
		savepoint, err := tx.Begin(ctx)
		must(t, err)
		_, err = savepoint.Exec(ctx, operand, h.f.instance, ids, b, ordinal)
		if err == nil || !strings.Contains(err.Error(), "grade source already sealed") {
			t.Fatalf("late operand accepted or unexpected rejection: %v", err)
		}
		must(t, savepoint.Rollback(ctx))
	}
	rejectSealed([]string{openSource, first}, 99)
	var count int
	must(t, tx.QueryRow(ctx, `SELECT count(*) FROM staffing.grade_ladder_command_grade
	 WHERE instance_id=$1 AND source_id=$2 AND ordinal=99`, h.f.instance, openSource).Scan(&count))
	if count != 0 {
		t.Fatal("mixed insert retained a member of the open source")
	}
	_, err = tx.Exec(ctx, operand, h.f.instance, []string{openSource}, b, 1)
	must(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO staffing.grade_ladder_outbox(instance_id,object_id,source_id,event_type)
	 SELECT instance_id,object_id,source_id,'staffing.gradeladder.changed' FROM staffing.grade_ladder_source
	 WHERE instance_id=$1 AND source_id=$2`, h.f.instance, openSource)
	must(t, err)
	rejectSealed([]string{openSource}, 2)
	must(t, tx.Rollback(ctx))
	h.f.exec("ALTER TABLE staffing.grade_source DISABLE TRIGGER immutable_source")
	h.f.exec("UPDATE staffing.grade_source SET input_name_en='Retired English input' WHERE object_id=$1", a)
	h.f.exec("ALTER TABLE staffing.grade_source ENABLE TRIGGER immutable_source")
	log := h.b.call("GET", "/api/v1/grades/"+a+"/changes", nil, "", 200)
	raw, e := json.Marshal(log)
	must(t, e)
	if !strings.Contains(string(raw), "CREATE") || strings.Contains(string(raw), "Retired English input") {
		t.Fatal("historical action or field projection changed")
	}
}

func TestStaffing318GradeProjection(t *testing.T) {
	h := staffingSetup307(t)
	v := h.create("grade", "318-PROJECTION", "")
	id := v["id"].(string)
	for day := 2; day <= 20; day++ {
		h.add("grade", v, "ADD", fmt.Sprintf("2000-01-%02d", day), map[string]any{"name": fmt.Sprintf("职级第%d段", day)}, 200)
		v = h.refresh("grade", v)
	}
	source := v["headSourceVersion"].(string)
	path := base307("grade") + "/" + id + "?sourceVersion=" + source
	old := h.b.call("GET", path, nil, "", 200)
	timeline := old["timeline"].([]any)
	if len(timeline) != 20 {
		t.Fatalf("initial source contains %d records", len(timeline))
	}
	first := timeline[0].(map[string]any)["recordId"].(string)
	selected := rec307(v)["recordId"].(string)
	if selected == first {
		t.Fatal("expected separate selected and missing records")
	}
	h.f.exec("DELETE FROM staffing.grade_read WHERE instance_id=$1 AND object_id=$2 AND record_id=$3", h.f.instance, id, first)
	newSource := h.correct("grade", v, map[string]any{"name": "末段更正"}, nil, 200)["sourceVersion"].(string)
	var total, original, repaired int
	must(t, h.f.admin.QueryRow(h.f.ctx, `SELECT count(*),count(*) FILTER(WHERE v.source_id<>$3),
 count(*) FILTER(WHERE m.record_id=$4 AND r.start_date='2000-01-01' AND r.end_date='2000-01-02' AND r.active)
 FROM staffing.grade_source_record m JOIN staffing.grade_revision v USING(instance_id,object_id,record_id,revision)
 JOIN staffing.grade_read r USING(instance_id,object_id,record_id,revision)
 WHERE m.instance_id=$1 AND m.object_id=$2 AND m.source_id=$3 AND r.source_id=m.source_id`,
		h.f.instance, id, newSource, first).Scan(&total, &original, &repaired))
	if total != 20 || original != 19 || repaired != 1 {
		t.Fatalf("projection=%d reused=%d restored=%d", total, original, repaired)
	}
	// A historical response also names today's head so that the UI can return
	// to the current edition. Only this pointer advances on the old bookmark.
	if old["headSourceVersion"] != source || old["resolvedSourceVersion"] != source || h.raw("grade", id)["source"] != newSource {
		t.Fatal("current or original source identity changed")
	}
	old["headSourceVersion"] = newSource
	if again := h.b.call("GET", path, nil, "", 200); !reflect.DeepEqual(again, old) {
		t.Fatal("original source changed after correction")
	}
	current := h.detail("grade", id, selected)
	if rec307(current)["name"] != "末段更正" || rec307(current)["revision"] == rec307(old)["revision"] {
		t.Fatal("current source did not return the corrected record")
	}
}
