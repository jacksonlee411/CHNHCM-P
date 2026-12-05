package postgres

import (
	"context"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"github.com/jackc/pgx/v5"
)

func isClassification(k d.Kind) bool { return k == d.Family || k == d.JobFunction }

// Both classification directories expose the same named columns. Only the two
// fixed directory tags can be interpolated into these shared read views.
func classificationTag(k d.Kind) string {
	switch k {
	case d.Family:
		return "'jobfamily'"
	case d.JobFunction:
		return "'jobfunction'"
	default:
		panic("invalid classification directory")
	}
}

const classificationReceiptColumns = `outcome, result_object, result_source, selected_record, selected_revision, result_action,
        original_source, deleted_record, deleted_revision, failure_status, replayed, has_failure,
        failure_code, failure_message, failure_field`
const classificationQueryColumns = `search_term, status_filter, filter_field, filter_operator, filter_value, family_filter,
        function_filter, missing_function, scope_department, include_descendants, sort_order,
        page_number, page_size`

func (u *unit) saveClassification(ctx context.Context, t d.Timeline, c s.Command, actor access.OperatorSnapshot) error {
	name := table(t.Kind)
	batch := &pgx.Batch{}
	batch.Queue("INSERT INTO "+name+`(instance_id,enterprise_id,id,code,source_id,source_no,first_date)
        VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(instance_id,id) DO UPDATE SET
        source_id=excluded.source_id,source_no=excluded.source_no,first_date=excluded.first_date`,
		u.store.Instance, t.Enterprise, t.ID, t.Code, t.Source, t.Number, t.Records[0].Date)
	batch.Queue("INSERT INTO "+name+`_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,recorded_at,member_count,
        requested_object, action, input_object_id, expected_source, target_record, expected_revision,
        anchor_record, input_code, input_name, input_name_en, input_description, input_date, new_date,
        input_type, input_reason, stop_record, stop_revision, resume_record, resume_revision,
        stop_date, resume_date, stop_reason, resume_reason, has_classification, corrected_type,
        corrected_reason, has_changes, changes_name, changed_name, changes_name_en, changed_name_en,
        changes_description, changed_description,
        operator_subject, operator_kind, identity_evidence, has_display_name, operator_display_name,
        has_login, operator_login)
        SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,c.*,a.* FROM staffing.classification_command_fields($10::jsonb) c
        CROSS JOIN staffing.classification_operator_fields($11::jsonb) a`, u.store.Instance, t.ID, t.Source, t.Number,
		u.guard.Principal().ID, c.SubmissionID, c.Digest, u.Now(), len(t.Records), c, actor)
	batch.Queue("DELETE FROM "+name+"_read WHERE instance_id=$1 AND object_id=$2", u.store.Instance, t.ID)
	for i, r := range t.Records {
		batch.Queue("INSERT INTO "+name+`_revision(instance_id,object_id,record_id,revision,source_id,
            effective_date, end_date, operation_type, operation_reason, reason_label, name, name_en,
        description, has_summary, audit_source, audit_action, audit_recorded_at, audit_subject,
        audit_display_name, audit_login, audit_identity_kind, adoption_form)
            SELECT $1,$2,$3,$4,$5,f.* FROM staffing.classification_record_fields($6::jsonb) f
            ON CONFLICT(instance_id,object_id,record_id,revision) DO NOTHING`, u.store.Instance, t.ID, r.ID, r.Revision, t.Source, r)
		batch.Queue("INSERT INTO "+name+`_source_member(instance_id,object_id,source_id,ordinal,record_id,revision)
            VALUES($1,$2,$3,$4,$5,$6)`, u.store.Instance, t.ID, t.Source, i+1, r.ID, r.Revision)
		var end any
		if r.End != "" {
			end = r.End
		}
		queueRead(batch, t.Kind, u.store.Instance, t, r, end, nil, nil)
	}
	batch.Queue("INSERT INTO "+name+"_outbox(instance_id,object_id,source_id) VALUES($1,$2,$3)", u.store.Instance, t.ID, t.Source)
	return u.tx.SendBatch(ctx, batch).Close()
}
