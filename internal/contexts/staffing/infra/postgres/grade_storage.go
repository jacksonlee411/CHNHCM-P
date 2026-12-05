package postgres

import (
	"context"
	"encoding/json"

	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"github.com/jackc/pgx/v5"
)

func isGradeCatalog(k d.Kind) bool { return k == d.Grade || k == d.Ladder }
func headRelation(k d.Kind) string {
	if isGradeCatalog(k) {
		return table(k) + "_current"
	}
	return table(k)
}

// Source members are inserted for every source, including unchanged revisions.
// The source event closes both the timeline and the submitted grade operands.
func (u *unit) queueGradeSource(batch *pgx.Batch, t d.Timeline, c s.Command, op, actor []byte) {
	name := table(t.Kind)
	batch.Queue("INSERT INTO "+name+`(instance_id,enterprise_id,id,code,source_id,source_no,first_date) VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(instance_id,id) DO UPDATE SET source_id=excluded.source_id,source_no=excluded.source_no,first_date=excluded.first_date`,
		u.store.Instance, t.Enterprise, t.ID, t.Code, t.Source, t.Number, t.Records[0].Date)
	batch.Queue("INSERT INTO "+name+`_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,recorded_at,
 command_object, input_action, input_object_id, input_expected_source, input_record_id, input_expected_revision,
 input_anchor_record, input_code, input_name, input_name_en, input_description, input_effective_date,
 input_new_date, input_type, input_reason, input_deactivation_record, input_deactivation_revision,
 input_reactivation_record, input_reactivation_revision, input_deactivation_date, input_reactivation_date,
 input_deactivation_reason, input_reactivation_reason, input_reference_q, input_reference_page,
 input_reference_page_size, changes_name, has_change_name, changes_name_en, has_change_name_en,
 changes_description, has_change_description, has_grades, has_changes, has_changed_grades, has_classification,
 classification_type, classification_reason, operator_subject, operator_name, operator_login, operator_kind,
 operator_evidence, has_operator_name, has_operator_login)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,v.* FROM staffing.grade_submission_values($9::jsonb,$10::jsonb) v`,
		u.store.Instance, t.ID, t.Source, t.Number, u.guard.Principal().ID, c.SubmissionID, c.Digest, u.Now(), op, actor)
}

func (u *unit) queueGradeRevision(batch *pgx.Batch, t d.Timeline, r d.Record, fact []byte) {
	batch.Queue("INSERT INTO "+table(t.Kind)+`_revision(instance_id,object_id,record_id,revision,source_id,
 effective_date, until_date, operation_type, operation_reason, reason_label, name, name_en, description,
 has_adoption, has_summary, audit_source, audit_action, audit_time_original, audit_subject, audit_name,
 audit_login, audit_kind)
 SELECT $1,$2,$3,$4,$5,v.* FROM staffing.grade_record_values($6::jsonb) v ON CONFLICT DO NOTHING`,
		u.store.Instance, t.ID, r.ID, r.Revision, t.Source, fact)
}

// The current projection can be rebuilt from a decided timeline even when a
// derived row is missing. Immutable facts are written only for new revisions.
func (u *unit) saveGrade(ctx context.Context, batch *pgx.Batch, p d.Plan, c s.Command) error {
	t := p.After
	for _, r := range t.Records {
		if i := d.Index(p.Before, r.ID); i >= 0 && p.Before.Records[i].Revision == r.Revision {
			continue
		}
		fact, err := json.Marshal(r)
		if err != nil {
			return err
		}
		u.queueGradeRevision(batch, t, r, fact)
	}
	u.queueGradePublication(batch, t, c)
	return u.tx.SendBatch(ctx, batch).Close()
}

func (u *unit) queueGradeRead(batch *pgx.Batch, t d.Timeline, ids, revisions []string) {
	starts, ends := make([]string, len(t.Records)), make([]string, len(t.Records))
	active := make([]bool, len(t.Records))
	for i, r := range t.Records {
		starts[i], ends[i], active[i] = r.Date, r.End, r.Active()
	}
	batch.Queue(`DELETE FROM staffing.grade_read WHERE instance_id=$1 AND object_id=$2 AND NOT(record_id=ANY($3::uuid[]))`,
		u.store.Instance, t.ID, ids)
	batch.Queue(`INSERT INTO staffing.grade_read(instance_id,enterprise_id,object_id,source_id,record_id,revision,start_date,end_date,active)
 SELECT $1,$2,$3,$4,record_id,revision,start_on::date,nullif(end_on,'')::date,is_active
 FROM unnest($5::uuid[],$6::uuid[],$7::text[],$8::text[],$9::boolean[]) AS v(record_id,revision,start_on,end_on,is_active)
 ON CONFLICT(instance_id,object_id,record_id) DO UPDATE SET source_id=EXCLUDED.source_id,revision=EXCLUDED.revision,
 start_date=EXCLUDED.start_date,end_date=EXCLUDED.end_date,active=EXCLUDED.active`,
		u.store.Instance, t.Enterprise, t.ID, t.Source, ids, revisions, starts, ends, active)
}

func (u *unit) queueGradePublication(batch *pgx.Batch, t d.Timeline, c s.Command) {
	name := table(t.Kind)
	ids, revisions := make([]string, len(t.Records)), make([]string, len(t.Records))
	for i, r := range t.Records {
		ids[i], revisions[i] = r.ID, r.Revision
	}
	if t.Kind == d.Grade {
		u.queueGradeRead(batch, t, ids, revisions)
	}
	batch.Queue("INSERT INTO "+name+`_source_record(instance_id,object_id,source_id,ordinal,record_id,revision)
 SELECT $1,$2,$3,ordinal,record_id,revision FROM unnest($4::uuid[],$5::uuid[]) WITH ORDINALITY AS a(record_id,revision,ordinal)`,
		u.store.Instance, t.ID, t.Source, ids, revisions)
	for i, grades := range []*[]string{c.Input.GradeIDs, c.Input.ChangedGradeIDs} {
		if grades != nil && len(*grades) > 0 {
			batch.Queue("INSERT INTO "+name+`_command_grade(instance_id,object_id,source_id,is_change,ordinal,grade_id,submitted_spelling)
 SELECT $1,$2,$3,$4,ordinal,id::uuid,nullif(id,id::uuid::text) FROM unnest($5::text[]) WITH ORDINALITY AS a(id,ordinal)`,
				u.store.Instance, t.ID, t.Source, i == 1, *grades)
		}
	}
	batch.Queue("INSERT INTO "+name+`_outbox(instance_id,object_id,source_id,event_type) VALUES($1,$2,$3,$4)`,
		u.store.Instance, t.ID, t.Source, "staffing."+string(t.Kind)+".changed")
}

func (u *unit) closeGrade(ctx context.Context, k d.Kind, id string, digest, body []byte) error {
	_, err := u.tx.Exec(ctx, "INSERT INTO "+table(k)+`_terminal(instance_id,subject_id,submission_id,digest,
 result_kind, outcome, result_action, object_id, source_version, selected_record, selected_revision,
 deleted_record, deleted_revision, original_source, replayed, failure_status, failure_code, failure_field,
 failure_message)
 SELECT $1,$2,$3,$4,v.* FROM staffing.grade_receipt_values($5::jsonb) v`, u.store.Instance, u.guard.Principal().ID, id, digest, body)
	return err
}
