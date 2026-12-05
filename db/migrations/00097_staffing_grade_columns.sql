-- +goose Up
-- Grade and Ladder have distinct identities. A source owns the ordered list of the revisions it contained.
LOCK TABLE staffing.grade, staffing.grade_source, staffing.grade_revision, staffing.grade_read, staffing.grade_outbox, staffing.grade_terminal, staffing.grade_selection, staffing.grade_ladder, staffing.grade_ladder_source, staffing.grade_ladder_revision, staffing.grade_ladder_read, staffing.grade_ladder_outbox, staffing.grade_ladder_terminal, staffing.grade_ladder_selection, staffing.grade_ladder_grade_manifest, staffing.grade_ladder_grade_member, staffing.job_grade_member IN ACCESS EXCLUSIVE MODE;

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_record_values(f jsonb) RETURNS TABLE (
 effective_date date, until_date date, operation_type text, operation_reason text, reason_label text, name text,
 name_en text, description text, has_adoption boolean, has_summary boolean, audit_source uuid, audit_action text,
 audit_time_original text, audit_subject uuid, audit_name text, audit_login text, audit_kind text
) LANGUAGE sql STABLE AS $$
 SELECT
  (f#>>'{date}')::date AS effective_date,
  nullif((f#>>'{end}'),'')::date AS until_date,
  (f#>>'{type}') AS operation_type,
  (f#>>'{reason}') AS operation_reason,
  (f#>>'{reasonLabel}') AS reason_label,
  (f#>>'{data,name}') AS name,
  (f#>>'{data,nameEn}') AS name_en,
  (f#>>'{data,description}') AS description,
  f ? 'adoption' AS has_adoption,
  f ? 'summary' AS has_summary,
  nullif((f#>>'{summary,sourceVersion}'),'')::uuid AS audit_source,
  (f#>>'{summary,action}') AS audit_action,
  (f#>>'{summary,recordedAt}') AS audit_time_original,
  nullif((f#>>'{summary,subjectId}'),'')::uuid AS audit_subject,
  (f#>>'{summary,displayName}') AS audit_name,
  (f#>>'{summary,login}') AS audit_login,
  (f#>>'{summary,identityKind}') AS audit_kind;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_submission_values(cmd jsonb, actor jsonb) RETURNS TABLE (
 command_object uuid, input_action text, input_object_id uuid, input_expected_source uuid, input_record_id uuid,
 input_expected_revision uuid, input_anchor_record uuid, input_code text, input_name text, input_name_en text,
 input_description text, input_effective_date date, input_new_date date, input_type text, input_reason text,
 input_deactivation_record uuid, input_deactivation_revision uuid, input_reactivation_record uuid,
 input_reactivation_revision uuid, input_deactivation_date date, input_reactivation_date date,
 input_deactivation_reason text, input_reactivation_reason text, input_reference_q text, input_reference_page
 integer, input_reference_page_size integer, changes_name text, has_change_name boolean, changes_name_en text,
 has_change_name_en boolean, changes_description text, has_change_description boolean, has_grades boolean,
 has_changes boolean, has_changed_grades boolean, has_classification boolean, classification_type text,
 classification_reason text, operator_subject uuid, operator_name text, operator_login text, operator_kind text,
 operator_evidence text, has_operator_name boolean, has_operator_login boolean
) LANGUAGE sql STABLE AS $$
 SELECT
  nullif((cmd#>>'{ObjectID}'),'')::uuid AS command_object,
  (cmd#>>'{Input,action}') AS input_action,
  (cmd#>>'{Input,objectId}')::uuid AS input_object_id,
  (cmd#>>'{Input,expectedSourceVersion}')::uuid AS input_expected_source,
  (cmd#>>'{Input,recordId}')::uuid AS input_record_id,
  (cmd#>>'{Input,expectedRecordRevision}')::uuid AS input_expected_revision,
  (cmd#>>'{Input,anchorRecordId}')::uuid AS input_anchor_record,
  (cmd#>>'{Input,code}') AS input_code,
  (cmd#>>'{Input,name}') AS input_name,
  (cmd#>>'{Input,nameEn}') AS input_name_en,
  (cmd#>>'{Input,description}') AS input_description,
  (cmd#>>'{Input,effectiveDate}')::date AS input_effective_date,
  (cmd#>>'{Input,newEffectiveDate}')::date AS input_new_date,
  (cmd#>>'{Input,operationType}') AS input_type,
  (cmd#>>'{Input,operationReason}') AS input_reason,
  (cmd#>>'{Input,deactivationRecordId}')::uuid AS input_deactivation_record,
  (cmd#>>'{Input,deactivationRevision}')::uuid AS input_deactivation_revision,
  (cmd#>>'{Input,reactivationRecordId}')::uuid AS input_reactivation_record,
  (cmd#>>'{Input,reactivationRevision}')::uuid AS input_reactivation_revision,
  (cmd#>>'{Input,deactivationDate}')::date AS input_deactivation_date,
  (cmd#>>'{Input,reactivationDate}')::date AS input_reactivation_date,
  (cmd#>>'{Input,deactivationReason}') AS input_deactivation_reason,
  (cmd#>>'{Input,reactivationReason}') AS input_reactivation_reason,
  (cmd#>>'{Input,referenceQ}') AS input_reference_q,
  (cmd#>>'{Input,referencePage}')::integer AS input_reference_page,
  (cmd#>>'{Input,referencePageSize}')::integer AS input_reference_page_size,
  (cmd#>>'{Input,changes,name}') AS changes_name,
  coalesce((cmd#>'{Input,changes}') ? 'name',false) AS has_change_name,
  (cmd#>>'{Input,changes,nameEn}') AS changes_name_en,
  coalesce((cmd#>'{Input,changes}') ? 'nameEn',false) AS has_change_name_en,
  (cmd#>>'{Input,changes,description}') AS changes_description,
  coalesce((cmd#>'{Input,changes}') ? 'description',false) AS has_change_description,
  (cmd->'Input') ? 'gradeIds' AS has_grades,
  (cmd->'Input') ? 'changes' AS has_changes,
  coalesce((cmd#>'{Input,changes}') ? 'gradeIds',false) AS has_changed_grades,
  (cmd->'Input') ? 'classification' AS has_classification,
  (cmd#>>'{Input,classification,operationType}') AS classification_type,
  (cmd#>>'{Input,classification,operationReason}') AS classification_reason,
  (actor#>>'{subjectId}')::uuid AS operator_subject,
  (actor#>>'{displayName}') AS operator_name,
  (actor#>>'{login}') AS operator_login,
  (actor#>>'{kind}') AS operator_kind,
  (actor#>>'{identityEvidence}') AS operator_evidence,
  actor ? 'displayName' AS has_operator_name,
  actor ? 'login' AS has_operator_login;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_receipt_values(r jsonb) RETURNS TABLE (
 result_kind text, outcome text, result_action text, object_id uuid, source_version uuid, selected_record uuid,
 selected_revision uuid, deleted_record uuid, deleted_revision uuid, original_source uuid, replayed boolean,
 failure_status integer, failure_code text, failure_field text, failure_message text
) LANGUAGE sql IMMUTABLE AS $$
 SELECT
  (r#>>'{kind}') AS result_kind,
  (r#>>'{outcome}') AS outcome,
  (r#>>'{action}') AS result_action,
  (r#>>'{objectId}')::uuid AS object_id,
  (r#>>'{sourceVersion}')::uuid AS source_version,
  (r#>>'{selectedRecordId}')::uuid AS selected_record,
  (r#>>'{selectedRecordRevision}')::uuid AS selected_revision,
  (r#>>'{deletedRecordId}')::uuid AS deleted_record,
  (r#>>'{deletedRecordRevision}')::uuid AS deleted_revision,
  (r#>>'{originalSourceVersion}')::uuid AS original_source,
  (r#>>'{replayed}')::boolean AS replayed,
  (r#>>'{failureStatus}')::integer AS failure_status,
  (r#>>'{failure,code}') AS failure_code,
  (r#>>'{failure,field}') AS failure_field,
  (r#>>'{failure,message}') AS failure_message;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_filter_values(q jsonb) RETURNS TABLE (
 filter_keyword text, filter_status text, filter_field text, filter_operator text, filter_value text, filter_sort
 text, filter_page integer, filter_page_size integer
) LANGUAGE sql IMMUTABLE AS $$
 SELECT
  (q#>>'{q}') AS filter_keyword,
  (q#>>'{status}') AS filter_status,
  (q#>>'{filterField}') AS filter_field,
  (q#>>'{filterOperator}') AS filter_operator,
  (q#>>'{filterValue}') AS filter_value,
  (q#>>'{sort}') AS filter_sort,
  (q#>>'{page}')::integer AS filter_page,
  (q#>>'{pageSize}')::integer AS filter_page_size;
$$;
-- +goose StatementEnd

ALTER TABLE staffing.grade_revision
 ADD COLUMN effective_date date, ADD COLUMN until_date date, ADD COLUMN operation_type text, ADD COLUMN
 operation_reason text, ADD COLUMN reason_label text, ADD COLUMN name text, ADD COLUMN name_en text, ADD COLUMN
 description text, ADD COLUMN has_adoption boolean, ADD COLUMN has_summary boolean, ADD COLUMN audit_source uuid,
 ADD COLUMN audit_action text, ADD COLUMN audit_time_original text, ADD COLUMN audit_subject uuid, ADD COLUMN
 audit_name text, ADD COLUMN audit_login text, ADD COLUMN audit_kind text;

ALTER TABLE staffing.grade_source
 ADD COLUMN created_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 ADD COLUMN command_object uuid, ADD COLUMN input_action text, ADD COLUMN input_object_id uuid, ADD COLUMN
 input_expected_source uuid, ADD COLUMN input_record_id uuid, ADD COLUMN input_expected_revision uuid, ADD COLUMN
 input_anchor_record uuid, ADD COLUMN input_code text, ADD COLUMN input_name text, ADD COLUMN input_name_en text,
 ADD COLUMN input_description text, ADD COLUMN input_effective_date date, ADD COLUMN input_new_date date, ADD
 COLUMN input_type text, ADD COLUMN input_reason text, ADD COLUMN input_deactivation_record uuid, ADD COLUMN
 input_deactivation_revision uuid, ADD COLUMN input_reactivation_record uuid, ADD COLUMN
 input_reactivation_revision uuid, ADD COLUMN input_deactivation_date date, ADD COLUMN input_reactivation_date
 date, ADD COLUMN input_deactivation_reason text, ADD COLUMN input_reactivation_reason text, ADD COLUMN
 input_reference_q text, ADD COLUMN input_reference_page integer, ADD COLUMN input_reference_page_size integer, ADD
 COLUMN changes_name text, ADD COLUMN has_change_name boolean, ADD COLUMN changes_name_en text, ADD COLUMN
 has_change_name_en boolean, ADD COLUMN changes_description text, ADD COLUMN has_change_description boolean, ADD
 COLUMN has_grades boolean, ADD COLUMN has_changes boolean, ADD COLUMN has_changed_grades boolean, ADD COLUMN
 has_classification boolean, ADD COLUMN classification_type text, ADD COLUMN classification_reason text, ADD COLUMN
 operator_subject uuid, ADD COLUMN operator_name text, ADD COLUMN operator_login text, ADD COLUMN operator_kind
 text, ADD COLUMN operator_evidence text, ADD COLUMN has_operator_name boolean, ADD COLUMN has_operator_login
 boolean;

ALTER TABLE staffing.grade_terminal
 ADD COLUMN result_kind text, ADD COLUMN outcome text, ADD COLUMN result_action text, ADD COLUMN object_id uuid,
 ADD COLUMN source_version uuid, ADD COLUMN selected_record uuid, ADD COLUMN selected_revision uuid, ADD COLUMN
 deleted_record uuid, ADD COLUMN deleted_revision uuid, ADD COLUMN original_source uuid, ADD COLUMN replayed
 boolean, ADD COLUMN failure_status integer, ADD COLUMN failure_code text, ADD COLUMN failure_field text, ADD
 COLUMN failure_message text;

ALTER TABLE staffing.grade_selection
 ADD COLUMN filter_keyword text, ADD COLUMN filter_status text, ADD COLUMN filter_field text, ADD COLUMN
 filter_operator text, ADD COLUMN filter_value text, ADD COLUMN filter_sort text, ADD COLUMN filter_page integer,
 ADD COLUMN filter_page_size integer;

ALTER TABLE staffing.grade_outbox ADD COLUMN event_type text;
ALTER TABLE staffing.grade_read ADD COLUMN revision uuid;
CREATE TABLE staffing.grade_source_record (
 instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
 record_id uuid NOT NULL, revision uuid NOT NULL,
 PRIMARY KEY(instance_id,object_id,source_id,ordinal), UNIQUE(instance_id,object_id,source_id,record_id),
 UNIQUE(instance_id,object_id,source_id,record_id,revision),
 FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.grade_source,
 FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.grade_revision
);
CREATE TABLE staffing.grade_command_grade (
 instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
 is_change boolean NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0), grade_id uuid NOT NULL,
 submitted_spelling text CHECK (submitted_spelling::uuid=grade_id AND submitted_spelling<>grade_id::text),
 PRIMARY KEY(instance_id,object_id,source_id,is_change,ordinal),
 FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.grade_source
);

ALTER TABLE staffing.grade_ladder_revision
 ADD COLUMN effective_date date, ADD COLUMN until_date date, ADD COLUMN operation_type text, ADD COLUMN
 operation_reason text, ADD COLUMN reason_label text, ADD COLUMN name text, ADD COLUMN name_en text, ADD COLUMN
 description text, ADD COLUMN has_adoption boolean, ADD COLUMN has_summary boolean, ADD COLUMN audit_source uuid,
 ADD COLUMN audit_action text, ADD COLUMN audit_time_original text, ADD COLUMN audit_subject uuid, ADD COLUMN
 audit_name text, ADD COLUMN audit_login text, ADD COLUMN audit_kind text;

ALTER TABLE staffing.grade_ladder_source
 ADD COLUMN created_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 ADD COLUMN command_object uuid, ADD COLUMN input_action text, ADD COLUMN input_object_id uuid, ADD COLUMN
 input_expected_source uuid, ADD COLUMN input_record_id uuid, ADD COLUMN input_expected_revision uuid, ADD COLUMN
 input_anchor_record uuid, ADD COLUMN input_code text, ADD COLUMN input_name text, ADD COLUMN input_name_en text,
 ADD COLUMN input_description text, ADD COLUMN input_effective_date date, ADD COLUMN input_new_date date, ADD
 COLUMN input_type text, ADD COLUMN input_reason text, ADD COLUMN input_deactivation_record uuid, ADD COLUMN
 input_deactivation_revision uuid, ADD COLUMN input_reactivation_record uuid, ADD COLUMN
 input_reactivation_revision uuid, ADD COLUMN input_deactivation_date date, ADD COLUMN input_reactivation_date
 date, ADD COLUMN input_deactivation_reason text, ADD COLUMN input_reactivation_reason text, ADD COLUMN
 input_reference_q text, ADD COLUMN input_reference_page integer, ADD COLUMN input_reference_page_size integer, ADD
 COLUMN changes_name text, ADD COLUMN has_change_name boolean, ADD COLUMN changes_name_en text, ADD COLUMN
 has_change_name_en boolean, ADD COLUMN changes_description text, ADD COLUMN has_change_description boolean, ADD
 COLUMN has_grades boolean, ADD COLUMN has_changes boolean, ADD COLUMN has_changed_grades boolean, ADD COLUMN
 has_classification boolean, ADD COLUMN classification_type text, ADD COLUMN classification_reason text, ADD COLUMN
 operator_subject uuid, ADD COLUMN operator_name text, ADD COLUMN operator_login text, ADD COLUMN operator_kind
 text, ADD COLUMN operator_evidence text, ADD COLUMN has_operator_name boolean, ADD COLUMN has_operator_login
 boolean;

ALTER TABLE staffing.grade_ladder_terminal
 ADD COLUMN result_kind text, ADD COLUMN outcome text, ADD COLUMN result_action text, ADD COLUMN object_id uuid,
 ADD COLUMN source_version uuid, ADD COLUMN selected_record uuid, ADD COLUMN selected_revision uuid, ADD COLUMN
 deleted_record uuid, ADD COLUMN deleted_revision uuid, ADD COLUMN original_source uuid, ADD COLUMN replayed
 boolean, ADD COLUMN failure_status integer, ADD COLUMN failure_code text, ADD COLUMN failure_field text, ADD
 COLUMN failure_message text;

ALTER TABLE staffing.grade_ladder_selection
 ADD COLUMN filter_keyword text, ADD COLUMN filter_status text, ADD COLUMN filter_field text, ADD COLUMN
 filter_operator text, ADD COLUMN filter_value text, ADD COLUMN filter_sort text, ADD COLUMN filter_page integer,
 ADD COLUMN filter_page_size integer;

ALTER TABLE staffing.grade_ladder_outbox ADD COLUMN event_type text;
ALTER TABLE staffing.grade_ladder_read ADD COLUMN revision uuid;
CREATE TABLE staffing.grade_ladder_source_record (
 instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
 record_id uuid NOT NULL, revision uuid NOT NULL,
 PRIMARY KEY(instance_id,object_id,source_id,ordinal), UNIQUE(instance_id,object_id,source_id,record_id),
 UNIQUE(instance_id,object_id,source_id,record_id,revision),
 FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.grade_ladder_source,
 FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.grade_ladder_revision
);
CREATE TABLE staffing.grade_ladder_command_grade (
 instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
 is_change boolean NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0), grade_id uuid NOT NULL,
 submitted_spelling text CHECK (submitted_spelling::uuid=grade_id AND submitted_spelling<>grade_id::text),
 PRIMARY KEY(instance_id,object_id,source_id,is_change,ordinal),
 FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.grade_ladder_source
);

CREATE VIEW staffing.grade_revision_fields AS
 SELECT 'grade'::text AS catalog_kind, instance_id, object_id, record_id, revision, source_id, effective_date, until_date, operation_type,
 operation_reason, reason_label, name, name_en, description, has_adoption, has_summary, audit_source, audit_action,
 audit_time_original, audit_subject, audit_name, audit_login, audit_kind
 FROM staffing.grade_revision
UNION ALL
 SELECT 'gradeladder'::text AS catalog_kind, instance_id, object_id, record_id, revision, source_id, effective_date, until_date, operation_type,
 operation_reason, reason_label, name, name_en, description, has_adoption, has_summary, audit_source, audit_action,
 audit_time_original, audit_subject, audit_name, audit_login, audit_kind
 FROM staffing.grade_ladder_revision;

CREATE VIEW staffing.grade_revision_history AS
 SELECT catalog_kind,instance_id,object_id,record_id,revision,source_id,
 jsonb_build_object(
   'id',record_id, 'revision',revision, 'date',effective_date, 'end',coalesce(until_date::text,''),
   'type',operation_type, 'reason',operation_reason, 'reasonLabel',reason_label,
   'data',jsonb_strip_nulls(jsonb_build_object(
   'name',name, 'nameEn',name_en, 'description',description)))
 || CASE WHEN has_summary THEN jsonb_build_object('summary',jsonb_build_object(
   'sourceVersion',coalesce(audit_source::text,''), 'action',audit_action, 'recordedAt',audit_time_original,
   'subjectId',coalesce(audit_subject::text,''), 'displayName',audit_name, 'login',audit_login,
   'identityKind',audit_kind)) ELSE '{}'::jsonb END
 || CASE WHEN has_adoption THEN jsonb_build_object('adoption',jsonb_build_object(
   'familyId','', 'date','', 'source','', 'recordId','', 'revision','')) ELSE '{}'::jsonb END AS fact
 FROM staffing.grade_revision_fields;

CREATE VIEW staffing.grade_submission_fields AS
 SELECT 'grade'::text AS catalog_kind, instance_id, object_id, source_id, source_no, subject_id, submission_id, digest, recorded_at, command_object,
 input_action, input_object_id, input_expected_source, input_record_id, input_expected_revision,
 input_anchor_record, input_code, input_name, input_name_en, input_description, input_effective_date,
 input_new_date, input_type, input_reason, input_deactivation_record, input_deactivation_revision,
 input_reactivation_record, input_reactivation_revision, input_deactivation_date, input_reactivation_date,
 input_deactivation_reason, input_reactivation_reason, input_reference_q, input_reference_page,
 input_reference_page_size, changes_name, has_change_name, changes_name_en, has_change_name_en,
 changes_description, has_change_description, has_grades, has_changes, has_changed_grades, has_classification,
 classification_type, classification_reason, operator_subject, operator_name, operator_login, operator_kind,
 operator_evidence, has_operator_name, has_operator_login
 FROM staffing.grade_source
UNION ALL
 SELECT 'gradeladder'::text AS catalog_kind, instance_id, object_id, source_id, source_no, subject_id, submission_id, digest, recorded_at, command_object,
 input_action, input_object_id, input_expected_source, input_record_id, input_expected_revision,
 input_anchor_record, input_code, input_name, input_name_en, input_description, input_effective_date,
 input_new_date, input_type, input_reason, input_deactivation_record, input_deactivation_revision,
 input_reactivation_record, input_reactivation_revision, input_deactivation_date, input_reactivation_date,
 input_deactivation_reason, input_reactivation_reason, input_reference_q, input_reference_page,
 input_reference_page_size, changes_name, has_change_name, changes_name_en, has_change_name_en,
 changes_description, has_change_description, has_grades, has_changes, has_changed_grades, has_classification,
 classification_type, classification_reason, operator_subject, operator_name, operator_login, operator_kind,
 operator_evidence, has_operator_name, has_operator_login
 FROM staffing.grade_ladder_source;

CREATE VIEW staffing.grade_command_members AS
 SELECT 'grade'::text AS catalog_kind, instance_id, object_id, source_id, is_change, grade_id, coalesce(submitted_spelling,grade_id::text) AS submitted_grade_id, ordinal
 FROM staffing.grade_command_grade
UNION ALL
 SELECT 'gradeladder'::text AS catalog_kind, instance_id, object_id, source_id, is_change, grade_id, coalesce(submitted_spelling,grade_id::text) AS submitted_grade_id, ordinal
 FROM staffing.grade_ladder_command_grade;

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_operator_document(subject_id uuid, display_name text, login_name text, kind text,
 evidence text, has_name boolean, has_login boolean) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
 SELECT jsonb_strip_nulls(jsonb_build_object('subjectId',subject_id,'kind',kind,'identityEvidence',evidence))
  || CASE WHEN has_name THEN jsonb_build_object('displayName',display_name) ELSE '{}'::jsonb END
  || CASE WHEN has_login THEN jsonb_build_object('login',login_name) ELSE '{}'::jsonb END
$$;
-- +goose StatementEnd

CREATE VIEW staffing.grade_timeline AS
 SELECT s.instance_id,s.object_id,s.source_id,s.source_no,s.recorded_at,s.input_action,h.enterprise_id,h.code,
 h.source_id AS head_source,h.source_no AS head_number,h.first_date,
 jsonb_build_object('kind','grade','id',s.object_id,'enterprise',h.enterprise_id,'code',h.code,'source',s.source_id,'number',s.source_no,
  'records',(SELECT jsonb_agg(v.fact ORDER BY m.ordinal) FROM staffing.grade_source_record m
   JOIN staffing.grade_revision_history v USING(instance_id,object_id,record_id,revision)
   WHERE v.catalog_kind='grade' AND (m.instance_id,m.object_id,m.source_id)=(s.instance_id,s.object_id,s.source_id))) AS snapshot,
 staffing.grade_operator_document(s.operator_subject,s.operator_name,s.operator_login,s.operator_kind,s.operator_evidence,
  s.has_operator_name,s.has_operator_login) AS operator
 FROM staffing.grade_source s JOIN staffing.grade h ON (h.instance_id,h.id)=(s.instance_id,s.object_id);

CREATE VIEW staffing.grade_ladder_timeline AS
 SELECT s.instance_id,s.object_id,s.source_id,s.source_no,s.recorded_at,s.input_action,h.enterprise_id,h.code,
 h.source_id AS head_source,h.source_no AS head_number,h.first_date,
 jsonb_build_object('kind','gradeladder','id',s.object_id,'enterprise',h.enterprise_id,'code',h.code,'source',s.source_id,'number',s.source_no,
  'records',(SELECT jsonb_agg(v.fact ORDER BY m.ordinal) FROM staffing.grade_ladder_source_record m
   JOIN staffing.grade_revision_history v USING(instance_id,object_id,record_id,revision)
   WHERE v.catalog_kind='gradeladder' AND (m.instance_id,m.object_id,m.source_id)=(s.instance_id,s.object_id,s.source_id))) AS snapshot,
 staffing.grade_operator_document(s.operator_subject,s.operator_name,s.operator_login,s.operator_kind,s.operator_evidence,
  s.has_operator_name,s.has_operator_login) AS operator
 FROM staffing.grade_ladder_source s JOIN staffing.grade_ladder h ON (h.instance_id,h.id)=(s.instance_id,s.object_id);

CREATE VIEW staffing.grade_source_history AS
 SELECT s.catalog_kind,s.instance_id,s.object_id,s.source_id,s.source_no,s.recorded_at,s.input_action,
 t.snapshot,
 jsonb_build_object(
   'Kind',s.catalog_kind, 'ObjectID',coalesce(command_object::text,''), 'SubmissionID',submission_id,
   'Digest',encode(digest,'base64'),
   'Input',jsonb_strip_nulls(jsonb_build_object(
   'action',input_action, 'objectId',input_object_id, 'expectedSourceVersion',input_expected_source,
   'recordId',input_record_id, 'expectedRecordRevision',input_expected_revision,
   'anchorRecordId',input_anchor_record, 'code',input_code, 'name',input_name, 'nameEn',input_name_en,
   'description',input_description, 'effectiveDate',input_effective_date, 'newEffectiveDate',input_new_date,
   'operationType',input_type, 'operationReason',input_reason,
   'deactivationRecordId',input_deactivation_record, 'deactivationRevision',input_deactivation_revision,
   'reactivationRecordId',input_reactivation_record, 'reactivationRevision',input_reactivation_revision,
   'deactivationDate',input_deactivation_date, 'reactivationDate',input_reactivation_date,
   'deactivationReason',input_deactivation_reason, 'reactivationReason',input_reactivation_reason,
   'referenceQ',input_reference_q, 'referencePage',input_reference_page,
   'referencePageSize',input_reference_page_size))
  || CASE WHEN has_grades THEN jsonb_build_object('gradeIds',coalesce((SELECT jsonb_agg(g.submitted_grade_id ORDER BY g.ordinal) FROM staffing.grade_command_members g
     WHERE (g.catalog_kind,g.instance_id,g.object_id,g.source_id)=(s.catalog_kind,s.instance_id,s.object_id,s.source_id) AND NOT g.is_change),'[]'::jsonb)) ELSE '{}'::jsonb END
  || CASE WHEN has_classification THEN jsonb_build_object('classification',jsonb_build_object(
   'operationType',classification_type, 'operationReason',classification_reason)) ELSE '{}'::jsonb END
  || CASE WHEN has_changes THEN jsonb_build_object('changes',CASE WHEN has_change_name THEN jsonb_build_object('name',changes_name) ELSE '{}'::jsonb END
   || CASE WHEN has_change_name_en THEN jsonb_build_object('nameEn',changes_name_en) ELSE '{}'::jsonb END
   || CASE WHEN has_change_description THEN jsonb_build_object('description',changes_description) ELSE '{}'::jsonb END
   || CASE WHEN has_changed_grades THEN jsonb_build_object('gradeIds',coalesce((SELECT jsonb_agg(g.submitted_grade_id ORDER BY g.ordinal) FROM staffing.grade_command_members g
     WHERE (g.catalog_kind,g.instance_id,g.object_id,g.source_id)=(s.catalog_kind,s.instance_id,s.object_id,s.source_id) AND g.is_change),'[]'::jsonb)) ELSE '{}'::jsonb END) ELSE '{}'::jsonb END) AS operation,
 t.operator
 FROM staffing.grade_submission_fields s JOIN (
  SELECT 'grade'::text AS catalog_kind,instance_id,object_id,source_id,snapshot,operator FROM staffing.grade_timeline
  UNION ALL SELECT 'gradeladder',instance_id,object_id,source_id,snapshot,operator FROM staffing.grade_ladder_timeline
 ) t USING(catalog_kind,instance_id,object_id,source_id);

CREATE VIEW staffing.grade_receipt_fields AS
 SELECT 'grade'::text AS catalog_kind, instance_id, subject_id, submission_id, digest, closed_at, result_kind, outcome, result_action, object_id,
 source_version, selected_record, selected_revision, deleted_record, deleted_revision, original_source, replayed,
 failure_status, failure_code, failure_field, failure_message
 FROM staffing.grade_terminal
UNION ALL
 SELECT 'gradeladder'::text AS catalog_kind, instance_id, subject_id, submission_id, digest, closed_at, result_kind, outcome, result_action, object_id,
 source_version, selected_record, selected_revision, deleted_record, deleted_revision, original_source, replayed,
 failure_status, failure_code, failure_field, failure_message
 FROM staffing.grade_ladder_terminal;

CREATE VIEW staffing.grade_receipt_history AS
 SELECT catalog_kind,instance_id,subject_id,submission_id,digest,closed_at,
 jsonb_strip_nulls(jsonb_build_object(
   'kind',result_kind, 'outcome',outcome, 'action',result_action, 'objectId',object_id,
   'sourceVersion',source_version, 'selectedRecordId',selected_record,
   'selectedRecordRevision',selected_revision, 'deletedRecordId',deleted_record,
   'deletedRecordRevision',deleted_revision, 'originalSourceVersion',original_source, 'replayed',replayed,
   'failureStatus',failure_status, 'submissionId',submission_id,
   'failure',CASE WHEN failure_code IS NOT NULL THEN jsonb_build_object('code',failure_code,'field',failure_field,'message',failure_message) END)) AS result FROM staffing.grade_receipt_fields;

CREATE VIEW staffing.grade_selection_fields AS
 SELECT 'grade'::text AS catalog_kind, instance_id, session_id, id, revision, business_date, members, excluded, expires_at, cancelled, filter_keyword,
 filter_status, filter_field, filter_operator, filter_value, filter_sort, filter_page, filter_page_size
 FROM staffing.grade_selection
UNION ALL
 SELECT 'gradeladder'::text AS catalog_kind, instance_id, session_id, id, revision, business_date, members, excluded, expires_at, cancelled, filter_keyword,
 filter_status, filter_field, filter_operator, filter_value, filter_sort, filter_page, filter_page_size
 FROM staffing.grade_ladder_selection;

CREATE VIEW staffing.grade_selection_query AS
 SELECT catalog_kind,instance_id,session_id,id,revision,business_date,members,excluded,expires_at,cancelled,
 jsonb_strip_nulls(jsonb_build_object(
   'q',filter_keyword, 'status',filter_status, 'filterField',filter_field, 'filterOperator',filter_operator,
   'filterValue',filter_value, 'sort',filter_sort, 'page',filter_page, 'pageSize',filter_page_size)) AS query FROM staffing.grade_selection_fields;

CREATE VIEW staffing.grade_current AS
 SELECT instance_id,enterprise_id,object_id AS id,code,source_id,head_number AS source_no,first_date,snapshot AS head
 FROM staffing.grade_timeline WHERE source_id=head_source;
CREATE VIEW staffing.grade_current_record AS
 SELECT r.instance_id,r.enterprise_id,r.object_id,r.source_id,r.record_id,r.revision,r.start_date,r.end_date,r.active,r.valid_period,
 v.operation_type,v.name,v.name_en,v.description
 FROM staffing.grade_read r JOIN staffing.grade_revision v USING(instance_id,object_id,record_id,revision);

CREATE VIEW staffing.grade_ladder_current AS
 SELECT instance_id,enterprise_id,object_id AS id,code,source_id,head_number AS source_no,first_date,snapshot AS head
 FROM staffing.grade_ladder_timeline WHERE source_id=head_source;
CREATE VIEW staffing.grade_ladder_current_record AS
 SELECT r.instance_id,r.enterprise_id,r.object_id,r.source_id,r.record_id,r.revision,r.start_date,r.end_date,r.active,r.valid_period,
 v.operation_type,v.name,v.name_en,v.description
 FROM staffing.grade_ladder_read r JOIN staffing.grade_ladder_revision v USING(instance_id,object_id,record_id,revision);

-- +goose StatementBegin
DO $$
DECLARE t text; k text; n bigint; field text; failures text; mapping record; row_input record;
BEGIN
 FOR t,k IN SELECT * FROM (VALUES ('grade','grade'),('grade_ladder','gradeladder')) AS objects(table_name,kind) LOOP
  EXECUTE format('ALTER TABLE staffing.%I DISABLE TRIGGER immutable_source',t||'_source');
  EXECUTE format('ALTER TABLE staffing.%I DISABLE TRIGGER immutable_revision',t||'_revision');
  EXECUTE format('ALTER TABLE staffing.%I DISABLE TRIGGER immutable_terminal',t||'_terminal');
  EXECUTE format('ALTER TABLE staffing.%I DISABLE TRIGGER immutable_event',t||'_outbox');
  FOR mapping IN SELECT * FROM (VALUES
    ('_revision','fact','grade_record_values(fact)'),
    ('_source','operation','grade_submission_values(operation,NULL::jsonb)'),('_source','operator','grade_submission_values(NULL::jsonb,operator)'),
    ('_selection','query','grade_filter_values(query)'),('_terminal','result','grade_receipt_values(result)')) checks(suffix,field,decoder)
  LOOP
   BEGIN
    EXECUTE format('SELECT count(row_to_json(v)) FROM staffing.%I s CROSS JOIN LATERAL staffing.%s v',t||mapping.suffix,mapping.decoder);
   EXCEPTION WHEN data_exception THEN
    n:=0;
    FOR row_input IN EXECUTE format('SELECT ctid FROM staffing.%I',t||mapping.suffix) LOOP
     BEGIN
      EXECUTE format('SELECT row_to_json(v) FROM staffing.%I s CROSS JOIN LATERAL staffing.%s v WHERE s.ctid=$1',t||mapping.suffix,mapping.decoder) USING row_input.ctid;
     EXCEPTION WHEN data_exception THEN n:=n+1;
     END;
    END LOOP;
    RAISE EXCEPTION 'staffing.%.% unmapped rows=%',t||mapping.suffix,mapping.field,n;
   END;
  END LOOP;
  EXECUTE format($q$SELECT count(*) FROM staffing.%I WHERE coalesce(fact#>>'{summary,recordedAt}','')<>''
   AND NOT pg_input_is_valid(fact#>>'{summary,recordedAt}','timestamptz')$q$,t||'_revision') INTO n;
  IF n>0 THEN RAISE EXCEPTION 'staffing.%_revision.fact.summary.recordedAt unmapped rows=%',t,n; END IF;
  EXECUTE format($q$UPDATE staffing.%I SET (
   effective_date, until_date, operation_type, operation_reason, reason_label, name, name_en, description,
 has_adoption, has_summary, audit_source, audit_action, audit_time_original, audit_subject, audit_name,
 audit_login, audit_kind
  )=(SELECT * FROM staffing.grade_record_values(fact))$q$,t||'_revision');
  EXECUTE format($q$UPDATE staffing.%I SET (
   command_object, input_action, input_object_id, input_expected_source, input_record_id, input_expected_revision,
 input_anchor_record, input_code, input_name, input_name_en, input_description, input_effective_date,
 input_new_date, input_type, input_reason, input_deactivation_record, input_deactivation_revision,
 input_reactivation_record, input_reactivation_revision, input_deactivation_date, input_reactivation_date,
 input_deactivation_reason, input_reactivation_reason, input_reference_q, input_reference_page,
 input_reference_page_size, changes_name, has_change_name, changes_name_en, has_change_name_en,
 changes_description, has_change_description, has_grades, has_changes, has_changed_grades, has_classification,
 classification_type, classification_reason, operator_subject, operator_name, operator_login, operator_kind,
 operator_evidence, has_operator_name, has_operator_login
  )=(SELECT * FROM staffing.grade_submission_values(operation,operator))$q$,t||'_source');
  EXECUTE format($q$UPDATE staffing.%I SET (
   result_kind, outcome, result_action, object_id, source_version, selected_record, selected_revision,
 deleted_record, deleted_revision, original_source, replayed, failure_status, failure_code, failure_field,
 failure_message
  )=(SELECT * FROM staffing.grade_receipt_values(result))$q$,t||'_terminal');
  EXECUTE format($q$UPDATE staffing.%I SET (
   filter_keyword, filter_status, filter_field, filter_operator, filter_value, filter_sort, filter_page,
 filter_page_size
  )=(SELECT * FROM staffing.grade_filter_values(query))$q$,t||'_selection');
  EXECUTE format($q$SELECT count(*) FROM staffing.%I WHERE CASE WHEN jsonb_typeof(snapshot->'records')='array'
    THEN jsonb_array_length(snapshot->'records')=0 ELSE true END$q$,t||'_source') INTO n;
  IF n>0 THEN RAISE EXCEPTION 'staffing.%_source.snapshot.records unmapped rows=%',t,n; END IF;
  EXECUTE format($q$SELECT count(*) FROM staffing.%I s WHERE EXISTS (
    SELECT FROM jsonb_array_elements(s.snapshot->'records') r GROUP BY r->>'id'
    HAVING count(*)>1 OR bool_or(NOT coalesce(pg_input_is_valid(r->>'id','uuid') AND pg_input_is_valid(r->>'revision','uuid'),false)))
    OR EXISTS (SELECT FROM jsonb_array_elements(s.snapshot->'records') r LEFT JOIN staffing.%I v ON
      (v.instance_id,v.object_id,v.record_id::text,v.revision::text)=(s.instance_id,s.object_id,r->>'id',r->>'revision') WHERE v.revision IS NULL)$q$,t||'_source',t||'_revision') INTO n;
  IF n>0 THEN RAISE EXCEPTION 'staffing.%_source.snapshot.record reference unmapped rows=%',t,n; END IF;
  EXECUTE format($q$INSERT INTO staffing.%I(instance_id,object_id,source_id,ordinal,record_id,revision)
    SELECT instance_id,object_id,source_id,i,(r->>'id')::uuid,(r->>'revision')::uuid FROM staffing.%I
    CROSS JOIN LATERAL jsonb_array_elements(snapshot->'records') WITH ORDINALITY a(r,i)$q$,t||'_source_record',t||'_source');
  EXECUTE format($q$SELECT count(*) FROM staffing.%I s WHERE EXISTS (
    SELECT FROM (VALUES (operation#>'{Input,gradeIds}'),(operation#>'{Input,changes,gradeIds}')) vals(ids)
    WHERE ids IS NOT NULL AND (jsonb_typeof(ids)<>'array' OR EXISTS (
       SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(ids)='array' THEN ids END) val
       WHERE jsonb_typeof(val)<>'string' OR NOT pg_input_is_valid(val#>>'{}','uuid'))))$q$,t||'_source') INTO n;
  IF n>0 THEN RAISE EXCEPTION 'staffing.%_source.operation.gradeIds unmapped rows=%',t,n; END IF;
  EXECUTE format($q$INSERT INTO staffing.%I(instance_id,object_id,source_id,is_change,ordinal,grade_id,submitted_spelling)
   SELECT instance_id,object_id,source_id,is_change,i,v::uuid,nullif(v,v::uuid::text) FROM staffing.%I
   CROSS JOIN LATERAL (VALUES(false,operation#>'{Input,gradeIds}'),(true,operation#>'{Input,changes,gradeIds}')) input(is_change,ids)
   CROSS JOIN LATERAL jsonb_array_elements_text(ids) WITH ORDINALITY a(v,i)$q$,t||'_command_grade',t||'_source');
  EXECUTE format($q$UPDATE staffing.%I r SET revision=m.revision FROM staffing.%I m WHERE
    (r.instance_id,r.object_id,r.source_id,r.record_id)=(m.instance_id,m.object_id,m.source_id,m.record_id)$q$,t||'_read',t||'_source_record');
  EXECUTE format($q$UPDATE staffing.%I SET event_type=event->>'type'$q$,t||'_outbox');
  failures:=NULL;
  FOR field,n IN EXECUTE format($q$
   WITH mismatches(field) AS (
    SELECT 'head' FROM staffing.%1$I h LEFT JOIN staffing.%2$I v USING(instance_id,id) WHERE h.head IS DISTINCT FROM v.head
    UNION ALL SELECT 'source.snapshot' FROM staffing.%3$I s LEFT JOIN staffing.grade_source_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.object_id,v.source_id)=(s.instance_id,s.object_id,s.source_id)
     WHERE s.snapshot IS DISTINCT FROM v.snapshot
    UNION ALL SELECT 'source.operation' FROM staffing.%3$I s LEFT JOIN staffing.grade_source_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.object_id,v.source_id)=(s.instance_id,s.object_id,s.source_id)
     WHERE s.operation IS DISTINCT FROM v.operation OR s.input_action IS NULL
    UNION ALL SELECT 'source.operator' FROM staffing.%3$I s LEFT JOIN staffing.grade_source_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.object_id,v.source_id)=(s.instance_id,s.object_id,s.source_id)
     WHERE s.operator IS DISTINCT FROM v.operator
    UNION ALL SELECT 'revision.fact' FROM staffing.%4$I r LEFT JOIN staffing.grade_revision_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.object_id,v.record_id,v.revision)=(r.instance_id,r.object_id,r.record_id,r.revision)
     WHERE r.fact IS DISTINCT FROM v.fact OR r.effective_date IS NULL OR r.operation_type IS NULL
    UNION ALL SELECT 'read.fact' FROM staffing.%5$I r LEFT JOIN staffing.grade_revision_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.object_id,v.record_id,v.revision)=(r.instance_id,r.object_id,r.record_id,r.revision)
     WHERE r.fact IS DISTINCT FROM v.fact OR (r.start_date,coalesce(r.end_date::text,''),r.active)
       IS DISTINCT FROM ((v.fact->>'date')::date,v.fact->>'end',v.fact->>'type'<>'DEACTIVATE')
    UNION ALL SELECT 'outbox.event' FROM staffing.%6$I e LEFT JOIN staffing.%3$I s USING(instance_id,object_id,source_id)
     WHERE e.event_type IS NULL OR e.event IS DISTINCT FROM jsonb_build_object('type',e.event_type,'objectId',e.object_id,'sourceVersion',e.source_id,
     'sourceNumber',s.source_no,'action',s.input_action,'submissionId',s.submission_id)
    UNION ALL SELECT 'terminal.result' FROM staffing.%7$I r LEFT JOIN staffing.grade_receipt_history v
     ON v.catalog_kind=$1 AND (v.instance_id,v.subject_id,v.submission_id)=(r.instance_id,r.subject_id,r.submission_id)
     WHERE r.result IS DISTINCT FROM v.result OR r.result_kind IS NULL OR r.outcome IS NULL
    UNION ALL SELECT 'selection.query' FROM staffing.%8$I d LEFT JOIN staffing.grade_selection_query v
     ON v.catalog_kind=$1 AND (v.instance_id,v.session_id,v.id)=(d.instance_id,d.session_id,d.id)
     WHERE d.query IS DISTINCT FROM v.query
   ) SELECT field,count(*) FROM mismatches GROUP BY field ORDER BY field$q$,
   t,t||'_current',t||'_source',t||'_revision',t||'_read',t||'_outbox',t||'_terminal',t||'_selection') USING k
  LOOP failures:=concat_ws(', ',failures,format('staffing.%s%s=%s',t,CASE WHEN field='head' THEN '.head' ELSE '_'||field END,n)); END LOOP;
  IF failures IS NOT NULL THEN RAISE EXCEPTION 'grade reconciliation (rows): %',failures; END IF;
 END LOOP;

 -- Require the exact adopted revision to have been present in the adopted source.
 FOR t IN SELECT unnest(ARRAY['job_grade_member','grade_ladder_grade_member']) LOOP
  EXECUTE format('SELECT count(*) FROM staffing.%I m LEFT JOIN staffing.grade_source_record g ON
   (g.instance_id,g.object_id,g.source_id,g.record_id,g.revision) =
   (m.instance_id,m.grade_id,m.adopted_source,m.adopted_record,m.adopted_revision)
   WHERE g.revision IS NULL',t) INTO n;
  IF n>0 THEN RAISE EXCEPTION 'staffing.%.adopted_revision missing from original source rows=%',t,n; END IF;
 END LOOP;

 -- memberDigest hashes the ordered Go GradeMembers serialization. Only typed
 -- UUIDs and ISO dates are interpolated. Each source/record owns its own seal.
 WITH members AS (
  SELECT instance_id,object_id,source_id,record_id,count(*) AS amount,max(position) AS last_position,
   sha256(convert_to('['||string_agg(format('{"gradeId":"%s","adopted":{"businessAt":"%s","sourceVersion":"%s","recordId":"%s","revision":"%s"}}',
     grade_id,to_char(business_at,'YYYY-MM-DD'),adopted_source,adopted_record,adopted_revision),',' ORDER BY position)||']','UTF8')) AS digest
  FROM staffing.grade_ladder_grade_member GROUP BY instance_id,object_id,source_id,record_id
 )
 SELECT count(*) INTO n FROM staffing.grade_ladder_source_record r
 FULL JOIN staffing.grade_ladder_grade_manifest m USING(instance_id,object_id,source_id,record_id)
 FULL JOIN members g USING(instance_id,object_id,source_id,record_id)
 WHERE r.record_id IS NULL OR m.record_id IS NULL OR (m.member_count,m.member_count,m.digest)
   IS DISTINCT FROM (g.amount,g.last_position,g.digest);
 IF n>0 THEN RAISE EXCEPTION 'staffing.grade_ladder_source.snapshot unmatched grade manifest rows=%',n; END IF;
END $$;
-- +goose StatementEnd

-- 00020 validates a whole statement without per-member KEY SHARE locks.
-- The new source membership provides an exact adoption in the same lookup.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION staffing.check_grade_member_references() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE invalid boolean;
BEGIN
 SELECT EXISTS(SELECT FROM (SELECT DISTINCT instance_id,grade_id,adopted_source,adopted_record,adopted_revision FROM new_members) m
 LEFT JOIN staffing.grade_source_record g ON (g.instance_id,g.object_id,g.source_id,g.record_id,g.revision)
  =(m.instance_id,m.grade_id,m.adopted_source,m.adopted_record,m.adopted_revision)
 WHERE g.revision IS NULL) INTO invalid;
 IF invalid THEN RAISE EXCEPTION 'membership adoption reference missing' USING ERRCODE='23503'; END IF;
 EXECUTE format('SELECT EXISTS(SELECT FROM (SELECT DISTINCT instance_id,object_id,source_id,record_id FROM new_members) m
 LEFT JOIN staffing.%I s USING(instance_id,object_id,source_id,record_id) WHERE s.record_id IS NULL)',
 replace(TG_TABLE_NAME,'_member','_manifest')) INTO invalid;
 IF invalid THEN RAISE EXCEPTION 'membership reference missing' USING ERRCODE='23503'; END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.grade DROP COLUMN head;
ALTER TABLE staffing.grade_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator,
 ALTER COLUMN input_action SET NOT NULL, ENABLE TRIGGER immutable_source;
ALTER TABLE staffing.grade_revision DROP COLUMN fact, ALTER COLUMN effective_date SET NOT NULL, ALTER COLUMN operation_type SET NOT NULL,
 ENABLE TRIGGER immutable_revision;
ALTER TABLE staffing.grade_read DROP COLUMN fact, ALTER COLUMN revision SET NOT NULL,
 ADD FOREIGN KEY(instance_id,object_id,source_id,record_id,revision) REFERENCES staffing.grade_source_record(instance_id,object_id,source_id,record_id,revision)
 DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE staffing.grade_outbox DROP COLUMN event, ALTER COLUMN event_type SET NOT NULL, ENABLE TRIGGER immutable_event;
ALTER TABLE staffing.grade_terminal DROP COLUMN result, ALTER COLUMN outcome SET NOT NULL, ALTER COLUMN result_kind SET NOT NULL, ENABLE TRIGGER immutable_terminal;
ALTER TABLE staffing.grade_selection DROP COLUMN query;
CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.grade_source_record FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER immutable_operand BEFORE UPDATE OR DELETE ON staffing.grade_command_grade FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
GRANT SELECT,INSERT ON staffing.grade_source_record,staffing.grade_command_grade TO chnhcm_app;
GRANT SELECT ON staffing.grade_current,staffing.grade_current_record,staffing.grade_timeline TO chnhcm_app;

ALTER TABLE staffing.grade_ladder DROP COLUMN head;
ALTER TABLE staffing.grade_ladder_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator,
 ALTER COLUMN input_action SET NOT NULL, ENABLE TRIGGER immutable_source;
ALTER TABLE staffing.grade_ladder_revision DROP COLUMN fact, ALTER COLUMN effective_date SET NOT NULL, ALTER COLUMN operation_type SET NOT NULL,
 ENABLE TRIGGER immutable_revision;
ALTER TABLE staffing.grade_ladder_read DROP COLUMN fact, ALTER COLUMN revision SET NOT NULL,
 ADD FOREIGN KEY(instance_id,object_id,source_id,record_id,revision) REFERENCES staffing.grade_ladder_source_record(instance_id,object_id,source_id,record_id,revision)
 DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE staffing.grade_ladder_outbox DROP COLUMN event, ALTER COLUMN event_type SET NOT NULL, ENABLE TRIGGER immutable_event;
ALTER TABLE staffing.grade_ladder_terminal DROP COLUMN result, ALTER COLUMN outcome SET NOT NULL, ALTER COLUMN result_kind SET NOT NULL, ENABLE TRIGGER immutable_terminal;
ALTER TABLE staffing.grade_ladder_selection DROP COLUMN query;
CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.grade_ladder_source_record FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER immutable_operand BEFORE UPDATE OR DELETE ON staffing.grade_ladder_command_grade FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
GRANT SELECT,INSERT ON staffing.grade_ladder_source_record,staffing.grade_ladder_command_grade TO chnhcm_app;
GRANT SELECT ON staffing.grade_ladder_current,staffing.grade_ladder_current_record,staffing.grade_ladder_timeline TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION staffing.seal_grade_source_member() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE sealed boolean;
BEGIN
 -- Every row inserted by the statement must belong to a source still open in this transaction.
 EXECUTE format('SELECT EXISTS (
  SELECT FROM (SELECT DISTINCT instance_id,object_id,source_id FROM inserted_members) m
  LEFT JOIN staffing.%I s USING(instance_id,object_id,source_id)
  LEFT JOIN staffing.%I e USING(instance_id,object_id,source_id)
  WHERE s.created_xid IS DISTINCT FROM pg_current_xact_id() OR e.source_id IS NOT NULL)',
  TG_ARGV[0],TG_ARGV[1]) INTO sealed;
 IF sealed THEN RAISE EXCEPTION 'grade source already sealed'; END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE TRIGGER sealed_member AFTER INSERT ON staffing.grade_source_record REFERENCING NEW TABLE AS inserted_members FOR EACH STATEMENT EXECUTE FUNCTION staffing.seal_grade_source_member('grade_source','grade_outbox');

CREATE TRIGGER sealed_member AFTER INSERT ON staffing.grade_command_grade REFERENCING NEW TABLE AS inserted_members FOR EACH STATEMENT EXECUTE FUNCTION staffing.seal_grade_source_member('grade_source','grade_outbox');

CREATE TRIGGER sealed_member AFTER INSERT ON staffing.grade_ladder_source_record REFERENCING NEW TABLE AS inserted_members FOR EACH STATEMENT EXECUTE FUNCTION staffing.seal_grade_source_member('grade_ladder_source','grade_ladder_outbox');

CREATE TRIGGER sealed_member AFTER INSERT ON staffing.grade_ladder_command_grade REFERENCING NEW TABLE AS inserted_members FOR EACH STATEMENT EXECUTE FUNCTION staffing.seal_grade_source_member('grade_ladder_source','grade_ladder_outbox');

GRANT SELECT ON staffing.grade_revision_history,staffing.grade_source_history,staffing.grade_selection_query,staffing.grade_receipt_history TO chnhcm_app;

-- Refresh the changed relations before serving the first lookup on an upgraded catalog.
ANALYZE staffing.grade, staffing.grade_source, staffing.grade_source_record,
 staffing.grade_revision, staffing.grade_read, staffing.grade_ladder, staffing.grade_ladder_source,
 staffing.grade_ladder_source_record, staffing.grade_ladder_revision, staffing.grade_ladder_read;

-- +goose Down
SELECT 1/0;
