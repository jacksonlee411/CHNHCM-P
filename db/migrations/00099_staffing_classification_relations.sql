-- +goose Up
-- Only the two enterprise classification directories share this layout.
-- SQL functions unpack transport values; each database field below is a single named scalar.

-- +goose StatementBegin
CREATE FUNCTION staffing.classification_record_fields(v jsonb)
RETURNS TABLE (
    effective_date date, end_date date, operation_type text, operation_reason text, reason_label text,
    name text, name_en text, description text, has_summary boolean, audit_source text, audit_action
    text, audit_recorded_at text, audit_subject text, audit_display_name text, audit_login text,
    audit_identity_kind text, adoption_form smallint
) LANGUAGE sql IMMUTABLE AS $$
    SELECT NULLIF(v->>'date','')::date,
           NULLIF(v->>'end','')::date,
           v->>'type',
           v->>'reason',
           v->>'reasonLabel',
           (v->'data')->>'name',
           (v->'data')->>'nameEn',
           (v->'data')->>'description',
           COALESCE(v ? 'summary',false),
           (v->'summary')->>'sourceVersion',
           (v->'summary')->>'action',
           (v->'summary')->>'recordedAt',
           (v->'summary')->>'subjectId',
           (v->'summary')->>'displayName',
           (v->'summary')->>'login',
           (v->'summary')->>'identityKind',
           CASE WHEN NOT (v ? 'adoption') THEN 0 WHEN v->'adoption'='{}'::jsonb THEN 1 ELSE 2 END::smallint
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.classification_operator_fields(v jsonb)
RETURNS TABLE (
    operator_subject uuid, operator_kind text, identity_evidence text, has_display_name boolean,
    operator_display_name text, has_login boolean, operator_login text
) LANGUAGE sql IMMUTABLE AS $$
    SELECT NULLIF(v->>'subjectId','')::uuid,
           v->>'kind',
           v->>'identityEvidence',
           COALESCE(v ? 'displayName',false),
           v->>'displayName',
           COALESCE(v ? 'login',false),
           v->>'login'
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.classification_command_fields(v jsonb)
RETURNS TABLE (
    requested_object uuid, action text, input_object_id uuid, expected_source uuid, target_record
    uuid, expected_revision uuid, anchor_record uuid, input_code text, input_name text, input_name_en
    text, input_description text, input_date date, new_date date, input_type text, input_reason text,
    stop_record uuid, stop_revision uuid, resume_record uuid, resume_revision uuid, stop_date date,
    resume_date date, stop_reason text, resume_reason text, has_classification boolean, corrected_type
    text, corrected_reason text, has_changes boolean, changes_name boolean, changed_name text,
    changes_name_en boolean, changed_name_en text, changes_description boolean, changed_description
    text
) LANGUAGE sql IMMUTABLE AS $$
    SELECT NULLIF(v->>'ObjectID','')::uuid,
           (v->'Input')->>'action',
           NULLIF((v->'Input')->>'objectId','')::uuid,
           NULLIF((v->'Input')->>'expectedSourceVersion','')::uuid,
           NULLIF((v->'Input')->>'recordId','')::uuid,
           NULLIF((v->'Input')->>'expectedRecordRevision','')::uuid,
           NULLIF((v->'Input')->>'anchorRecordId','')::uuid,
           (v->'Input')->>'code',
           (v->'Input')->>'name',
           (v->'Input')->>'nameEn',
           (v->'Input')->>'description',
           NULLIF((v->'Input')->>'effectiveDate','')::date,
           NULLIF((v->'Input')->>'newEffectiveDate','')::date,
           (v->'Input')->>'operationType',
           (v->'Input')->>'operationReason',
           NULLIF((v->'Input')->>'deactivationRecordId','')::uuid,
           NULLIF((v->'Input')->>'deactivationRevision','')::uuid,
           NULLIF((v->'Input')->>'reactivationRecordId','')::uuid,
           NULLIF((v->'Input')->>'reactivationRevision','')::uuid,
           NULLIF((v->'Input')->>'deactivationDate','')::date,
           NULLIF((v->'Input')->>'reactivationDate','')::date,
           (v->'Input')->>'deactivationReason',
           (v->'Input')->>'reactivationReason',
           COALESCE((v->'Input') ? 'classification',false),
           (v#>'{Input,classification}')->>'operationType',
           (v#>'{Input,classification}')->>'operationReason',
           COALESCE((v->'Input') ? 'changes',false),
           COALESCE((v#>'{Input,changes}') ? 'name',false),
           (v#>'{Input,changes}')->>'name',
           COALESCE((v#>'{Input,changes}') ? 'nameEn',false),
           (v#>'{Input,changes}')->>'nameEn',
           COALESCE((v#>'{Input,changes}') ? 'description',false),
           (v#>'{Input,changes}')->>'description'
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.classification_receipt_fields(v jsonb)
RETURNS TABLE (
    outcome text, result_object uuid, result_source uuid, selected_record uuid, selected_revision
    uuid, result_action text, original_source uuid, deleted_record uuid, deleted_revision uuid,
    failure_status integer, replayed boolean, has_failure boolean, failure_code text, failure_message
    text, failure_field text
) LANGUAGE sql IMMUTABLE AS $$
    SELECT v->>'outcome',
           NULLIF(v->>'objectId','')::uuid,
           NULLIF(v->>'sourceVersion','')::uuid,
           NULLIF(v->>'selectedRecordId','')::uuid,
           NULLIF(v->>'selectedRecordRevision','')::uuid,
           v->>'action',
           NULLIF(v->>'originalSourceVersion','')::uuid,
           NULLIF(v->>'deletedRecordId','')::uuid,
           NULLIF(v->>'deletedRecordRevision','')::uuid,
           NULLIF(v->>'failureStatus','')::integer,
           NULLIF(v->>'replayed','')::boolean,
           COALESCE(v ? 'failure',false),
           (v->'failure')->>'code',
           (v->'failure')->>'message',
           (v->'failure')->>'field'
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.classification_query_fields(v jsonb)
RETURNS TABLE (
    search_term text, status_filter text, filter_field text, filter_operator text, filter_value text,
    family_filter text, function_filter text, missing_function boolean, scope_department text,
    include_descendants boolean, sort_order text, page_number integer, page_size integer
) LANGUAGE sql IMMUTABLE AS $$
    SELECT v->>'q',
           v->>'status',
           v->>'filterField',
           v->>'filterOperator',
           v->>'filterValue',
           v->>'jobFamilyId',
           v->>'jobFunctionId',
           NULLIF(v->>'jobFunctionMissing','')::boolean,
           v->>'scopeDepartmentId',
           NULLIF(v->>'includeDescendants','')::boolean,
           v->>'sort',
           NULLIF(v->>'page','')::integer,
           NULLIF(v->>'pageSize','')::integer
$$;
-- +goose StatementEnd

ALTER TABLE staffing.job_family_source
    ADD COLUMN member_count integer,
    ADD COLUMN created_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
    ADD COLUMN requested_object uuid,
    ADD COLUMN action text,
    ADD COLUMN input_object_id uuid,
    ADD COLUMN expected_source uuid,
    ADD COLUMN target_record uuid,
    ADD COLUMN expected_revision uuid,
    ADD COLUMN anchor_record uuid,
    ADD COLUMN input_code text,
    ADD COLUMN input_name text,
    ADD COLUMN input_name_en text,
    ADD COLUMN input_description text,
    ADD COLUMN input_date date,
    ADD COLUMN new_date date,
    ADD COLUMN input_type text,
    ADD COLUMN input_reason text,
    ADD COLUMN stop_record uuid,
    ADD COLUMN stop_revision uuid,
    ADD COLUMN resume_record uuid,
    ADD COLUMN resume_revision uuid,
    ADD COLUMN stop_date date,
    ADD COLUMN resume_date date,
    ADD COLUMN stop_reason text,
    ADD COLUMN resume_reason text,
    ADD COLUMN has_classification boolean,
    ADD COLUMN corrected_type text,
    ADD COLUMN corrected_reason text,
    ADD COLUMN has_changes boolean,
    ADD COLUMN changes_name boolean,
    ADD COLUMN changed_name text,
    ADD COLUMN changes_name_en boolean,
    ADD COLUMN changed_name_en text,
    ADD COLUMN changes_description boolean,
    ADD COLUMN changed_description text,
    ADD COLUMN operator_subject uuid,
    ADD COLUMN operator_kind text,
    ADD COLUMN identity_evidence text,
    ADD COLUMN has_display_name boolean,
    ADD COLUMN operator_display_name text,
    ADD COLUMN has_login boolean,
    ADD COLUMN operator_login text;

ALTER TABLE staffing.job_family_revision
    ADD COLUMN effective_date date,
    ADD COLUMN end_date date,
    ADD COLUMN operation_type text,
    ADD COLUMN operation_reason text,
    ADD COLUMN reason_label text,
    ADD COLUMN name text,
    ADD COLUMN name_en text,
    ADD COLUMN description text,
    ADD COLUMN has_summary boolean,
    ADD COLUMN audit_source text,
    ADD COLUMN audit_action text,
    ADD COLUMN audit_recorded_at text,
    ADD COLUMN audit_subject text,
    ADD COLUMN audit_display_name text,
    ADD COLUMN audit_login text,
    ADD COLUMN audit_identity_kind text,
    ADD COLUMN adoption_form smallint;

ALTER TABLE staffing.job_family_terminal
    ADD COLUMN outcome text,
    ADD COLUMN result_object uuid,
    ADD COLUMN result_source uuid,
    ADD COLUMN selected_record uuid,
    ADD COLUMN selected_revision uuid,
    ADD COLUMN result_action text,
    ADD COLUMN original_source uuid,
    ADD COLUMN deleted_record uuid,
    ADD COLUMN deleted_revision uuid,
    ADD COLUMN failure_status integer,
    ADD COLUMN replayed boolean,
    ADD COLUMN has_failure boolean,
    ADD COLUMN failure_code text,
    ADD COLUMN failure_message text,
    ADD COLUMN failure_field text;

ALTER TABLE staffing.job_family_selection
    ADD COLUMN search_term text,
    ADD COLUMN status_filter text,
    ADD COLUMN filter_field text,
    ADD COLUMN filter_operator text,
    ADD COLUMN filter_value text,
    ADD COLUMN family_filter text,
    ADD COLUMN function_filter text,
    ADD COLUMN missing_function boolean,
    ADD COLUMN scope_department text,
    ADD COLUMN include_descendants boolean,
    ADD COLUMN sort_order text,
    ADD COLUMN page_number integer,
    ADD COLUMN page_size integer;

CREATE TABLE staffing.job_family_source_member (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
    ordinal integer NOT NULL CHECK (ordinal > 0), record_id uuid NOT NULL, revision uuid NOT NULL,
    PRIMARY KEY(instance_id,object_id,source_id,record_id),
    UNIQUE(instance_id,object_id,source_id,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.job_family_source,
    FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.job_family_revision
);
GRANT SELECT, INSERT ON staffing.job_family_source_member TO chnhcm_app;

ALTER TABLE staffing.job_function_source
    ADD COLUMN member_count integer,
    ADD COLUMN created_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
    ADD COLUMN requested_object uuid,
    ADD COLUMN action text,
    ADD COLUMN input_object_id uuid,
    ADD COLUMN expected_source uuid,
    ADD COLUMN target_record uuid,
    ADD COLUMN expected_revision uuid,
    ADD COLUMN anchor_record uuid,
    ADD COLUMN input_code text,
    ADD COLUMN input_name text,
    ADD COLUMN input_name_en text,
    ADD COLUMN input_description text,
    ADD COLUMN input_date date,
    ADD COLUMN new_date date,
    ADD COLUMN input_type text,
    ADD COLUMN input_reason text,
    ADD COLUMN stop_record uuid,
    ADD COLUMN stop_revision uuid,
    ADD COLUMN resume_record uuid,
    ADD COLUMN resume_revision uuid,
    ADD COLUMN stop_date date,
    ADD COLUMN resume_date date,
    ADD COLUMN stop_reason text,
    ADD COLUMN resume_reason text,
    ADD COLUMN has_classification boolean,
    ADD COLUMN corrected_type text,
    ADD COLUMN corrected_reason text,
    ADD COLUMN has_changes boolean,
    ADD COLUMN changes_name boolean,
    ADD COLUMN changed_name text,
    ADD COLUMN changes_name_en boolean,
    ADD COLUMN changed_name_en text,
    ADD COLUMN changes_description boolean,
    ADD COLUMN changed_description text,
    ADD COLUMN operator_subject uuid,
    ADD COLUMN operator_kind text,
    ADD COLUMN identity_evidence text,
    ADD COLUMN has_display_name boolean,
    ADD COLUMN operator_display_name text,
    ADD COLUMN has_login boolean,
    ADD COLUMN operator_login text;

ALTER TABLE staffing.job_function_revision
    ADD COLUMN effective_date date,
    ADD COLUMN end_date date,
    ADD COLUMN operation_type text,
    ADD COLUMN operation_reason text,
    ADD COLUMN reason_label text,
    ADD COLUMN name text,
    ADD COLUMN name_en text,
    ADD COLUMN description text,
    ADD COLUMN has_summary boolean,
    ADD COLUMN audit_source text,
    ADD COLUMN audit_action text,
    ADD COLUMN audit_recorded_at text,
    ADD COLUMN audit_subject text,
    ADD COLUMN audit_display_name text,
    ADD COLUMN audit_login text,
    ADD COLUMN audit_identity_kind text,
    ADD COLUMN adoption_form smallint;

ALTER TABLE staffing.job_function_terminal
    ADD COLUMN outcome text,
    ADD COLUMN result_object uuid,
    ADD COLUMN result_source uuid,
    ADD COLUMN selected_record uuid,
    ADD COLUMN selected_revision uuid,
    ADD COLUMN result_action text,
    ADD COLUMN original_source uuid,
    ADD COLUMN deleted_record uuid,
    ADD COLUMN deleted_revision uuid,
    ADD COLUMN failure_status integer,
    ADD COLUMN replayed boolean,
    ADD COLUMN has_failure boolean,
    ADD COLUMN failure_code text,
    ADD COLUMN failure_message text,
    ADD COLUMN failure_field text;

ALTER TABLE staffing.job_function_selection
    ADD COLUMN search_term text,
    ADD COLUMN status_filter text,
    ADD COLUMN filter_field text,
    ADD COLUMN filter_operator text,
    ADD COLUMN filter_value text,
    ADD COLUMN family_filter text,
    ADD COLUMN function_filter text,
    ADD COLUMN missing_function boolean,
    ADD COLUMN scope_department text,
    ADD COLUMN include_descendants boolean,
    ADD COLUMN sort_order text,
    ADD COLUMN page_number integer,
    ADD COLUMN page_size integer;

CREATE TABLE staffing.job_function_source_member (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
    ordinal integer NOT NULL CHECK (ordinal > 0), record_id uuid NOT NULL, revision uuid NOT NULL,
    PRIMARY KEY(instance_id,object_id,source_id,record_id),
    UNIQUE(instance_id,object_id,source_id,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.job_function_source,
    FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.job_function_revision
);
GRANT SELECT, INSERT ON staffing.job_function_source_member TO chnhcm_app;

-- +goose StatementBegin
DO $$
DECLARE tbl text; spec record; bad bigint; problems text := '';
BEGIN
    FOREACH tbl IN ARRAY ARRAY['job_family','job_function'] LOOP
        FOR spec IN SELECT * FROM (VALUES

('_revision', 'fact.effective_date', 'fact->>''date''', 'date'),
            ('_revision', 'fact.end_date', 'fact->>''end''', 'date'),
            ('_source', 'operation.requested_object', 'operation->>''ObjectID''', 'uuid'),
            ('_source', 'operation.input_object_id', '(operation->''Input'')->>''objectId''', 'uuid'),
            ('_source', 'operation.expected_source', '(operation->''Input'')->>''expectedSourceVersion''', 'uuid'),
            ('_source', 'operation.target_record', '(operation->''Input'')->>''recordId''', 'uuid'),
            ('_source', 'operation.expected_revision', '(operation->''Input'')->>''expectedRecordRevision''', 'uuid'),
            ('_source', 'operation.anchor_record', '(operation->''Input'')->>''anchorRecordId''', 'uuid'),
            ('_source', 'operation.input_date', '(operation->''Input'')->>''effectiveDate''', 'date'),
            ('_source', 'operation.new_date', '(operation->''Input'')->>''newEffectiveDate''', 'date'),
            ('_source', 'operation.stop_record', '(operation->''Input'')->>''deactivationRecordId''', 'uuid'),
            ('_source', 'operation.stop_revision', '(operation->''Input'')->>''deactivationRevision''', 'uuid'),
            ('_source', 'operation.resume_record', '(operation->''Input'')->>''reactivationRecordId''', 'uuid'),
            ('_source', 'operation.resume_revision', '(operation->''Input'')->>''reactivationRevision''', 'uuid'),
            ('_source', 'operation.stop_date', '(operation->''Input'')->>''deactivationDate''', 'date'),
            ('_source', 'operation.resume_date', '(operation->''Input'')->>''reactivationDate''', 'date'),
            ('_source', 'operator.operator_subject', 'operator->>''subjectId''', 'uuid'),
            ('_terminal', 'result.result_object', 'result->>''objectId''', 'uuid'),
            ('_terminal', 'result.result_source', 'result->>''sourceVersion''', 'uuid'),
            ('_terminal', 'result.selected_record', 'result->>''selectedRecordId''', 'uuid'),
            ('_terminal', 'result.selected_revision', 'result->>''selectedRecordRevision''', 'uuid'),
            ('_terminal', 'result.original_source', 'result->>''originalSourceVersion''', 'uuid'),
            ('_terminal', 'result.deleted_record', 'result->>''deletedRecordId''', 'uuid'),
            ('_terminal', 'result.deleted_revision', 'result->>''deletedRecordRevision''', 'uuid'),
            ('_terminal', 'result.failure_status', 'result->>''failureStatus''', 'integer'),
            ('_terminal', 'result.replayed', 'result->>''replayed''', 'boolean'),
            ('_selection', 'query.missing_function', 'query->>''jobFunctionMissing''', 'boolean'),
            ('_selection', 'query.include_descendants', 'query->>''includeDescendants''', 'boolean'),
            ('_selection', 'query.page_number', 'query->>''page''', 'integer'),
            ('_selection', 'query.page_size', 'query->>''pageSize''', 'integer')
        ) AS casts(suffix,field,expression,typ) LOOP
            EXECUTE format('SELECT count(*) FROM staffing.%I WHERE NULLIF((%s),'''') IS NOT NULL AND NOT pg_input_is_valid((%s),%L)',
                tbl || spec.suffix, spec.expression, spec.expression, spec.typ) INTO bad;
            IF bad>0 THEN problems := problems || format(' staffing.%s%s.%s=%s',tbl,spec.suffix,spec.field,bad); END IF;
        END LOOP;
    END LOOP;
    FOREACH tbl IN ARRAY ARRAY['job_family','job_function'] LOOP
        EXECUTE format($audit$SELECT count(*) FROM staffing.%I WHERE jsonb_typeof(snapshot->'records') IS DISTINCT FROM 'array'
            OR NOT EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(snapshot->'records')='array' THEN snapshot->'records' END))
            OR EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(snapshot->'records')='array' THEN snapshot->'records' END) m
                      GROUP BY m->>'id' HAVING count(*)>1)$audit$,tbl||'_source') INTO bad;
        IF bad>0 THEN problems := problems || format(' staffing.%s_source.snapshot.records=%s',tbl,bad); END IF;
    END LOOP;
    IF problems<>'' THEN RAISE EXCEPTION 'classification fields:%', problems; END IF;
END $$;
-- +goose StatementEnd

-- Lock the participating identities and projections until all comparisons and drops commit.
LOCK TABLE staffing.job_family, staffing.job_function, staffing.job_family_read, staffing.job_function_read,
    staffing.job_family_outbox, staffing.job_function_outbox IN ACCESS EXCLUSIVE MODE;

ALTER TABLE staffing.job_family_source DISABLE TRIGGER immutable_source;

ALTER TABLE staffing.job_family_revision DISABLE TRIGGER immutable_revision;

ALTER TABLE staffing.job_family_terminal DISABLE TRIGGER immutable_terminal;

UPDATE staffing.job_family_source
SET (requested_object, action, input_object_id, expected_source, target_record, expected_revision,
     anchor_record, input_code, input_name, input_name_en, input_description, input_date, new_date,
     input_type, input_reason, stop_record, stop_revision, resume_record, resume_revision, stop_date,
     resume_date, stop_reason, resume_reason, has_classification, corrected_type, corrected_reason,
     has_changes, changes_name, changed_name, changes_name_en, changed_name_en, changes_description,
     changed_description) =
    (SELECT * FROM staffing.classification_command_fields(operation));

UPDATE staffing.job_family_source
SET (operator_subject, operator_kind, identity_evidence, has_display_name, operator_display_name,
     has_login, operator_login) =
    (SELECT * FROM staffing.classification_operator_fields(operator));

UPDATE staffing.job_family_revision
SET (effective_date, end_date, operation_type, operation_reason, reason_label, name, name_en,
     description, has_summary, audit_source, audit_action, audit_recorded_at, audit_subject,
     audit_display_name, audit_login, audit_identity_kind, adoption_form) =
    (SELECT * FROM staffing.classification_record_fields(fact));

UPDATE staffing.job_family_terminal
SET (outcome, result_object, result_source, selected_record, selected_revision, result_action,
     original_source, deleted_record, deleted_revision, failure_status, replayed, has_failure,
     failure_code, failure_message, failure_field) =
    (SELECT * FROM staffing.classification_receipt_fields(result));

UPDATE staffing.job_family_selection
SET (search_term, status_filter, filter_field, filter_operator, filter_value, family_filter,
     function_filter, missing_function, scope_department, include_descendants, sort_order, page_number,
     page_size) =
    (SELECT * FROM staffing.classification_query_fields(query));

UPDATE staffing.job_family_source SET member_count = jsonb_array_length(
    CASE WHEN jsonb_typeof(snapshot->'records')='array' THEN snapshot->'records' END);
-- Match on the original complete revision key. The reconciliation below also detects members that failed to match.
INSERT INTO staffing.job_family_source_member(instance_id,object_id,source_id,ordinal,record_id,revision)
SELECT s.instance_id,s.object_id,s.source_id,m.ordinal,r.record_id,r.revision
FROM staffing.job_family_source s
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(s.snapshot->'records')='array' THEN s.snapshot->'records' END)
    WITH ORDINALITY AS m(original,ordinal)
JOIN staffing.job_family_revision r ON r.instance_id=s.instance_id AND r.object_id=s.object_id
    AND r.record_id::text=m.original->>'id' AND r.revision::text=m.original->>'revision';

ALTER TABLE staffing.job_function_source DISABLE TRIGGER immutable_source;

ALTER TABLE staffing.job_function_revision DISABLE TRIGGER immutable_revision;

ALTER TABLE staffing.job_function_terminal DISABLE TRIGGER immutable_terminal;

UPDATE staffing.job_function_source
SET (requested_object, action, input_object_id, expected_source, target_record, expected_revision,
     anchor_record, input_code, input_name, input_name_en, input_description, input_date, new_date,
     input_type, input_reason, stop_record, stop_revision, resume_record, resume_revision, stop_date,
     resume_date, stop_reason, resume_reason, has_classification, corrected_type, corrected_reason,
     has_changes, changes_name, changed_name, changes_name_en, changed_name_en, changes_description,
     changed_description) =
    (SELECT * FROM staffing.classification_command_fields(operation));

UPDATE staffing.job_function_source
SET (operator_subject, operator_kind, identity_evidence, has_display_name, operator_display_name,
     has_login, operator_login) =
    (SELECT * FROM staffing.classification_operator_fields(operator));

UPDATE staffing.job_function_revision
SET (effective_date, end_date, operation_type, operation_reason, reason_label, name, name_en,
     description, has_summary, audit_source, audit_action, audit_recorded_at, audit_subject,
     audit_display_name, audit_login, audit_identity_kind, adoption_form) =
    (SELECT * FROM staffing.classification_record_fields(fact));

UPDATE staffing.job_function_terminal
SET (outcome, result_object, result_source, selected_record, selected_revision, result_action,
     original_source, deleted_record, deleted_revision, failure_status, replayed, has_failure,
     failure_code, failure_message, failure_field) =
    (SELECT * FROM staffing.classification_receipt_fields(result));

UPDATE staffing.job_function_selection
SET (search_term, status_filter, filter_field, filter_operator, filter_value, family_filter,
     function_filter, missing_function, scope_department, include_descendants, sort_order, page_number,
     page_size) =
    (SELECT * FROM staffing.classification_query_fields(query));

UPDATE staffing.job_function_source SET member_count = jsonb_array_length(
    CASE WHEN jsonb_typeof(snapshot->'records')='array' THEN snapshot->'records' END);
-- Match on the original complete revision key. The reconciliation below also detects members that failed to match.
INSERT INTO staffing.job_function_source_member(instance_id,object_id,source_id,ordinal,record_id,revision)
SELECT s.instance_id,s.object_id,s.source_id,m.ordinal,r.record_id,r.revision
FROM staffing.job_function_source s
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(s.snapshot->'records')='array' THEN s.snapshot->'records' END)
    WITH ORDINALITY AS m(original,ordinal)
JOIN staffing.job_function_revision r ON r.instance_id=s.instance_id AND r.object_id=s.object_id
    AND r.record_id::text=m.original->>'id' AND r.revision::text=m.original->>'revision';

CREATE VIEW staffing.classification_record AS
SELECT c.*,
       jsonb_build_object('id',record_id, 'revision',revision, 'date',effective_date,
                'end',coalesce(end_date::text,''), 'type',operation_type, 'reason',operation_reason,
                'reasonLabel',reason_label, 'data',jsonb_strip_nulls(jsonb_build_object('name',name, 'nameEn',name_en, 'description',description)))
       || CASE WHEN has_summary THEN jsonb_build_object('summary',jsonb_strip_nulls(jsonb_build_object('sourceVersion',audit_source, 'action',audit_action, 'recordedAt',audit_recorded_at,
                'subjectId',audit_subject, 'displayName',audit_display_name, 'login',audit_login,
                'identityKind',audit_identity_kind))) ELSE '{}'::jsonb END
       || CASE adoption_form WHEN 2 THEN jsonb_build_object('adoption',jsonb_build_object('familyId','','date','','source','','recordId','','revision','')) WHEN 1 THEN '{"adoption":{}}'::jsonb ELSE '{}'::jsonb END AS fact
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, object_id, record_id, revision, source_id, effective_date, end_date, operation_type,
           operation_reason, reason_label, name, name_en, description, has_summary, audit_source,
           audit_action, audit_recorded_at, audit_subject, audit_display_name, audit_login,
           audit_identity_kind, adoption_form
    FROM staffing.job_family_revision
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, object_id, record_id, revision, source_id, effective_date, end_date, operation_type,
           operation_reason, reason_label, name, name_en, description, has_summary, audit_source,
           audit_action, audit_recorded_at, audit_subject, audit_display_name, audit_login,
           audit_identity_kind, adoption_form
    FROM staffing.job_function_revision
) c;

CREATE VIEW staffing.classification_source AS
SELECT c.*,
       jsonb_build_object('Kind',directory_kind, 'ObjectID',coalesce(requested_object::text,''), 'SubmissionID',submission_id,
                'Digest',encode(digest,'base64'), 'Input',jsonb_strip_nulls(jsonb_build_object('action',action, 'objectId',input_object_id, 'expectedSourceVersion',expected_source,
                'recordId',target_record, 'expectedRecordRevision',expected_revision, 'anchorRecordId',anchor_record,
                'code',input_code, 'name',input_name, 'nameEn',input_name_en,
                'description',input_description, 'effectiveDate',input_date, 'newEffectiveDate',new_date,
                'operationType',input_type, 'operationReason',input_reason, 'deactivationRecordId',stop_record,
                'deactivationRevision',stop_revision, 'reactivationRecordId',resume_record, 'reactivationRevision',resume_revision,
                'deactivationDate',stop_date, 'reactivationDate',resume_date, 'deactivationReason',stop_reason,
                'reactivationReason',resume_reason))
           || CASE WHEN has_classification THEN jsonb_build_object('classification',jsonb_strip_nulls(jsonb_build_object('operationType',corrected_type, 'operationReason',corrected_reason))) ELSE '{}'::jsonb END
           || CASE WHEN has_changes THEN jsonb_build_object('changes',CASE WHEN changes_name THEN jsonb_build_object('name',changed_name) ELSE '{}'::jsonb END
               || CASE WHEN changes_name_en THEN jsonb_build_object('nameEn',changed_name_en) ELSE '{}'::jsonb END
               || CASE WHEN changes_description THEN jsonb_build_object('description',changed_description) ELSE '{}'::jsonb END) ELSE '{}'::jsonb END) AS operation,
       jsonb_strip_nulls(jsonb_build_object('subjectId',operator_subject, 'kind',operator_kind, 'identityEvidence',identity_evidence))
       || CASE WHEN has_display_name THEN jsonb_build_object('displayName',operator_display_name) ELSE '{}'::jsonb END
       || CASE WHEN has_login THEN jsonb_build_object('login',operator_login) ELSE '{}'::jsonb END AS operator
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, object_id, source_id, source_no, subject_id, submission_id, digest, recorded_at,
           member_count, requested_object, action, input_object_id, expected_source, target_record,
           expected_revision, anchor_record, input_code, input_name, input_name_en, input_description,
           input_date, new_date, input_type, input_reason, stop_record, stop_revision, resume_record,
           resume_revision, stop_date, resume_date, stop_reason, resume_reason, has_classification,
           corrected_type, corrected_reason, has_changes, changes_name, changed_name, changes_name_en,
           changed_name_en, changes_description, changed_description, operator_subject, operator_kind,
           identity_evidence, has_display_name, operator_display_name, has_login, operator_login
    FROM staffing.job_family_source
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, object_id, source_id, source_no, subject_id, submission_id, digest, recorded_at,
           member_count, requested_object, action, input_object_id, expected_source, target_record,
           expected_revision, anchor_record, input_code, input_name, input_name_en, input_description,
           input_date, new_date, input_type, input_reason, stop_record, stop_revision, resume_record,
           resume_revision, stop_date, resume_date, stop_reason, resume_reason, has_classification,
           corrected_type, corrected_reason, has_changes, changes_name, changed_name, changes_name_en,
           changed_name_en, changes_description, changed_description, operator_subject, operator_kind,
           identity_evidence, has_display_name, operator_display_name, has_login, operator_login
    FROM staffing.job_function_source
) c;

CREATE VIEW staffing.classification_receipt AS
SELECT c.*,
       jsonb_strip_nulls(jsonb_build_object('kind',directory_kind, 'submissionId',submission_id, 'outcome',outcome,
                'objectId',result_object, 'sourceVersion',result_source, 'selectedRecordId',selected_record,
                'selectedRecordRevision',selected_revision, 'action',result_action, 'originalSourceVersion',original_source,
                'deletedRecordId',deleted_record, 'deletedRecordRevision',deleted_revision, 'failureStatus',failure_status,
                'replayed',replayed))
       || CASE WHEN has_failure THEN jsonb_build_object('failure',jsonb_strip_nulls(jsonb_build_object('code',failure_code, 'message',failure_message, 'field',failure_field))) ELSE '{}'::jsonb END AS result
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, subject_id, submission_id, digest, outcome, result_object, result_source,
           selected_record, selected_revision, result_action, original_source, deleted_record,
           deleted_revision, failure_status, replayed, has_failure, failure_code, failure_message,
           failure_field
    FROM staffing.job_family_terminal
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, subject_id, submission_id, digest, outcome, result_object, result_source,
           selected_record, selected_revision, result_action, original_source, deleted_record,
           deleted_revision, failure_status, replayed, has_failure, failure_code, failure_message,
           failure_field
    FROM staffing.job_function_terminal
) c;

CREATE VIEW staffing.classification_draft AS
SELECT c.*,
       jsonb_strip_nulls(jsonb_build_object('q',search_term, 'status',status_filter, 'filterField',filter_field,
                'filterOperator',filter_operator, 'filterValue',filter_value, 'jobFamilyId',family_filter,
                'jobFunctionId',function_filter, 'jobFunctionMissing',missing_function, 'scopeDepartmentId',scope_department,
                'includeDescendants',include_descendants, 'sort',sort_order, 'page',page_number,
                'pageSize',page_size)) AS query
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, session_id, id, search_term, status_filter, filter_field, filter_operator,
           filter_value, family_filter, function_filter, missing_function, scope_department,
           include_descendants, sort_order, page_number, page_size
    FROM staffing.job_family_selection
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, session_id, id, search_term, status_filter, filter_field, filter_operator,
           filter_value, family_filter, function_filter, missing_function, scope_department,
           include_descendants, sort_order, page_number, page_size
    FROM staffing.job_function_selection
) c;

CREATE VIEW staffing.classification_member AS
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, object_id, source_id, ordinal, record_id, revision
    FROM staffing.job_family_source_member
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, object_id, source_id, ordinal, record_id, revision
    FROM staffing.job_function_source_member;

CREATE VIEW staffing.classification_identity AS
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, enterprise_id, id, code, source_id, source_no, first_date
    FROM staffing.job_family
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, enterprise_id, id, code, source_id, source_no, first_date
    FROM staffing.job_function;

CREATE VIEW staffing.classification_timeline AS
SELECT s.directory_kind, s.instance_id, h.enterprise_id, s.object_id, s.source_id, s.source_no,
       jsonb_build_object('kind',s.directory_kind,'id',s.object_id,'enterprise',h.enterprise_id,
           'code',h.code,'source',s.source_id,'number',s.source_no,'records',a.records) AS timeline
FROM staffing.classification_source s
JOIN staffing.classification_identity h ON (h.directory_kind,h.instance_id,h.id)=(s.directory_kind,s.instance_id,s.object_id)
CROSS JOIN LATERAL (
    SELECT jsonb_agg(r.fact ORDER BY m.ordinal) AS records
    FROM staffing.classification_member m
    JOIN staffing.classification_record r USING(directory_kind,instance_id,object_id,record_id,revision)
    WHERE (m.directory_kind,m.instance_id,m.object_id,m.source_id)=(s.directory_kind,s.instance_id,s.object_id,s.source_id)
) a;
CREATE VIEW staffing.classification_current AS
SELECT t.* FROM staffing.classification_timeline t
JOIN staffing.classification_identity h ON (h.directory_kind,h.instance_id,h.id,h.source_id)=(t.directory_kind,t.instance_id,t.object_id,t.source_id);

CREATE VIEW staffing.classification_read AS
SELECT d.*, r.revision,r.operation_type,r.name,r.name_en,r.description,r.fact
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, enterprise_id, object_id, source_id, record_id, start_date, end_date, active
    FROM staffing.job_family_read
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, enterprise_id, object_id, source_id, record_id, start_date, end_date, active
    FROM staffing.job_function_read
) d JOIN staffing.classification_member m USING (directory_kind,instance_id,object_id,source_id,record_id)
JOIN staffing.classification_record r USING (directory_kind,instance_id,object_id,record_id,revision);

CREATE VIEW staffing.classification_event AS
SELECT e.*, s.source_no, s.action, s.submission_id,
       jsonb_build_object('type','staffing.'||e.directory_kind||'.changed','objectId',e.object_id,
           'sourceVersion',e.source_id,'sourceNumber',s.source_no,'action',s.action,'submissionId',s.submission_id) AS event
FROM (
    SELECT 'jobfamily'::text AS directory_kind,
           instance_id, object_id, source_id
    FROM staffing.job_family_outbox
    UNION ALL
    SELECT 'jobfunction'::text AS directory_kind,
           instance_id, object_id, source_id
    FROM staffing.job_function_outbox
) e JOIN staffing.classification_source s USING(directory_kind,instance_id,object_id,source_id);

GRANT SELECT ON staffing.classification_record,staffing.classification_source,staffing.classification_receipt,
    staffing.classification_draft,staffing.classification_member,staffing.classification_identity,
    staffing.classification_timeline,staffing.classification_current,staffing.classification_read,
    staffing.classification_event TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION pg_temp.classification_differences(before_value jsonb, after_value jsonb, path text)
RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE k text; pair record;
BEGIN
    IF before_value IS NOT DISTINCT FROM after_value THEN RETURN; END IF;
    IF jsonb_typeof(before_value)='object' AND jsonb_typeof(after_value)='object' THEN
        FOR k IN SELECT jsonb_object_keys(before_value || after_value) LOOP
            RETURN QUERY SELECT * FROM pg_temp.classification_differences(before_value->k,after_value->k,path||'.'||k);
        END LOOP;
    ELSIF jsonb_typeof(before_value)='array' AND jsonb_typeof(after_value)='array' THEN
        FOR pair IN SELECT b.value old,a.value new FROM jsonb_array_elements(before_value) WITH ORDINALITY b
                    FULL JOIN jsonb_array_elements(after_value) WITH ORDINALITY a USING(ordinality) LOOP
            RETURN QUERY SELECT * FROM pg_temp.classification_differences(pair.old,pair.new,path||'[]');
        END LOOP;
    ELSE RETURN NEXT path;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE t record; spec record; bad bigint; report text; problems text := '';
BEGIN
    FOR t IN SELECT * FROM (VALUES ('job_family','jobfamily'),('job_function','jobfunction')) d(tbl,kind) LOOP
        FOR spec IN SELECT * FROM (VALUES
            ('_revision','fact.date','effective_date IS NULL'),('_revision','fact.end','end_date<=effective_date'),
            ('_revision','fact.type','operation_type IS NULL OR operation_type NOT IN (''CREATE'',''CHANGE'',''DEACTIVATE'',''REACTIVATE'')'),
            ('_revision','fact.reason','operation_reason IS NULL'),('_revision','fact.reasonLabel','reason_label IS NULL'),
            ('_source','operation.Input.action','action IS NULL'),
            ('_terminal','result.outcome','outcome IS NULL OR outcome NOT IN (''accepted'',''rejected'',''no_change'',''not_applied'')')
        ) required(suffix,col,predicate) LOOP
            EXECUTE format('SELECT count(*) FROM staffing.%I WHERE %s',t.tbl||spec.suffix,spec.predicate) INTO bad;
            IF bad>0 THEN problems:=problems||format(' staffing.%s%s.%s=%s',t.tbl,spec.suffix,spec.col,bad); END IF;
        END LOOP;
        FOR spec IN SELECT * FROM (VALUES
            ('','head','current','timeline','v.object_id=o.id AND v.source_id=o.source_id'),
            ('_source','snapshot','timeline','timeline','v.object_id=o.object_id AND v.source_id=o.source_id'),
            ('_source','operation','source','operation','v.object_id=o.object_id AND v.source_id=o.source_id'),
            ('_source','operator','source','operator','v.object_id=o.object_id AND v.source_id=o.source_id'),
            ('_revision','fact','record','fact','v.object_id=o.object_id AND v.record_id=o.record_id AND v.revision=o.revision'),
            ('_read','fact','read','fact','v.object_id=o.object_id AND v.record_id=o.record_id AND v.source_id=o.source_id'),
            ('_terminal','result','receipt','result','v.subject_id=o.subject_id AND v.submission_id=o.submission_id'),
            ('_outbox','event','event','event','v.object_id=o.object_id AND v.source_id=o.source_id'),
            ('_selection','query','draft','query','v.session_id=o.session_id AND v.id=o.id')
        ) m(suffix,col,view_name,value_col,key_join) LOOP
            EXECUTE format($audit$
                SELECT string_agg(format(' %%s=%%s',field,n),',' ORDER BY field) FROM (
                    SELECT field,count(*) n FROM staffing.%I o LEFT JOIN staffing.%I v
                        ON v.directory_kind=%L AND v.instance_id=o.instance_id AND %s
                    CROSS JOIN LATERAL (SELECT DISTINCT field FROM pg_temp.classification_differences(o.%I,v.%I,%L) field) d
                    WHERE o.%I IS DISTINCT FROM v.%I GROUP BY field
                ) failed$audit$,t.tbl||spec.suffix,'classification_'||spec.view_name,t.kind,spec.key_join,
                spec.col,spec.value_col,'staffing.'||t.tbl||spec.suffix||'.'||spec.col,spec.col,spec.value_col) INTO report;
            problems := problems || coalesce(report,'');
        END LOOP;
        EXECUTE format($audit$SELECT count(*) FROM staffing.classification_identity h
            JOIN staffing.classification_source s ON (s.directory_kind,s.instance_id,s.object_id,s.source_id)=(h.directory_kind,h.instance_id,h.id,h.source_id)
            JOIN staffing.classification_member m ON (m.directory_kind,m.instance_id,m.object_id,m.source_id)=(s.directory_kind,s.instance_id,s.object_id,s.source_id)
            JOIN staffing.classification_record r ON (r.directory_kind,r.instance_id,r.object_id,r.record_id,r.revision)=(m.directory_kind,m.instance_id,m.object_id,m.record_id,m.revision)
            LEFT JOIN staffing.%I p ON (p.instance_id,p.object_id,p.record_id,p.source_id)=(m.instance_id,m.object_id,m.record_id,m.source_id)
            WHERE h.directory_kind=%L AND (p.object_id IS NULL OR p.enterprise_id<>h.enterprise_id OR h.source_no<>s.source_no
                OR (m.ordinal=1 AND h.first_date<>r.effective_date) OR p.start_date<>r.effective_date
                OR p.end_date IS DISTINCT FROM r.end_date OR p.active<>(r.operation_type<>'DEACTIVATE'))$audit$,
            t.tbl||'_read',t.kind) INTO bad;
        IF bad>0 THEN problems := problems || format(' staffing.%s_read.period_or_members=%s',t.tbl,bad); END IF;
    END LOOP;
    IF problems<>'' THEN RAISE EXCEPTION 'classification reconciliation:%',problems; END IF;
END $$;
-- +goose StatementEnd

DROP FUNCTION pg_temp.classification_differences(jsonb,jsonb,text);
-- Deferred foreign-key events produced by the backfill must be checked before ALTER TABLE.
SET CONSTRAINTS ALL IMMEDIATE;
-- +goose StatementBegin
CREATE FUNCTION staffing.classification_seal_member() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ok boolean;
BEGIN
    EXECUTE format('SELECT created_xid=pg_current_xact_id() AND $4<=member_count FROM staffing.%I
        WHERE instance_id=$1 AND object_id=$2 AND source_id=$3',TG_ARGV[0])
        INTO ok USING NEW.instance_id,NEW.object_id,NEW.source_id,NEW.ordinal;
    IF ok IS DISTINCT FROM true THEN RAISE EXCEPTION 'classification source member is sealed' USING ERRCODE='23514'; END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION staffing.classification_complete_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE n bigint;
BEGIN
    EXECUTE format('SELECT count(*) FROM staffing.%I WHERE instance_id=$1 AND object_id=$2 AND source_id=$3',TG_ARGV[0])
        INTO n USING NEW.instance_id,NEW.object_id,NEW.source_id;
    IF n<>NEW.member_count THEN RAISE EXCEPTION 'incomplete classification source members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.job_family DROP COLUMN head;
ALTER TABLE staffing.job_family_revision DROP COLUMN fact, ALTER COLUMN effective_date SET NOT NULL,
    ALTER COLUMN operation_type SET NOT NULL, ALTER COLUMN operation_reason SET NOT NULL, ALTER COLUMN reason_label SET NOT NULL,
    ALTER COLUMN has_summary SET NOT NULL, ALTER COLUMN adoption_form SET NOT NULL,
    ADD CHECK(adoption_form BETWEEN 0 AND 2), ADD CHECK(end_date IS NULL OR end_date>effective_date),
    ADD CHECK(operation_type IN ('CREATE','CHANGE','DEACTIVATE','REACTIVATE'));
ALTER TABLE staffing.job_family_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator,
    ALTER COLUMN member_count SET NOT NULL, ALTER COLUMN action SET NOT NULL, ADD CHECK(member_count>0),
    ALTER COLUMN has_classification SET NOT NULL, ALTER COLUMN has_changes SET NOT NULL,
    ALTER COLUMN changes_name SET NOT NULL, ALTER COLUMN changes_name_en SET NOT NULL, ALTER COLUMN changes_description SET NOT NULL,
    ALTER COLUMN has_display_name SET NOT NULL, ALTER COLUMN has_login SET NOT NULL,
    ADD CHECK(has_changes OR NOT (changes_name OR changes_name_en OR changes_description)),
    ADD CHECK((changes_name OR changed_name IS NULL) AND (changes_name_en OR changed_name_en IS NULL)
        AND (changes_description OR changed_description IS NULL)),
    ADD CHECK(has_classification OR (corrected_type IS NULL AND corrected_reason IS NULL)),
    ADD CHECK((has_display_name OR operator_display_name IS NULL) AND (has_login OR operator_login IS NULL));
ALTER TABLE staffing.job_family_read DROP COLUMN fact,
    ADD FOREIGN KEY(instance_id,object_id,source_id,record_id) REFERENCES staffing.job_family_source_member(instance_id,object_id,source_id,record_id);
ALTER TABLE staffing.job_family_outbox DROP COLUMN event;
ALTER TABLE staffing.job_family_terminal DROP COLUMN result, ALTER COLUMN outcome SET NOT NULL,
    ALTER COLUMN has_failure SET NOT NULL, ADD CHECK(outcome IN ('accepted','rejected','no_change','not_applied')),
    ADD CHECK(has_failure OR (failure_code IS NULL AND failure_message IS NULL AND failure_field IS NULL));
ALTER TABLE staffing.job_family_selection DROP COLUMN query;
ALTER TABLE staffing.job_family_source ENABLE TRIGGER immutable_source;
ALTER TABLE staffing.job_family_revision ENABLE TRIGGER immutable_revision;
ALTER TABLE staffing.job_family_terminal ENABLE TRIGGER immutable_terminal;
CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.job_family_source_member FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER sealed_member BEFORE INSERT ON staffing.job_family_source_member FOR EACH ROW
    EXECUTE FUNCTION staffing.classification_seal_member('job_family_source');
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON staffing.job_family_source DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    EXECUTE FUNCTION staffing.classification_complete_source('job_family_source_member');

ALTER TABLE staffing.job_function DROP COLUMN head;
ALTER TABLE staffing.job_function_revision DROP COLUMN fact, ALTER COLUMN effective_date SET NOT NULL,
    ALTER COLUMN operation_type SET NOT NULL, ALTER COLUMN operation_reason SET NOT NULL, ALTER COLUMN reason_label SET NOT NULL,
    ALTER COLUMN has_summary SET NOT NULL, ALTER COLUMN adoption_form SET NOT NULL,
    ADD CHECK(adoption_form BETWEEN 0 AND 2), ADD CHECK(end_date IS NULL OR end_date>effective_date),
    ADD CHECK(operation_type IN ('CREATE','CHANGE','DEACTIVATE','REACTIVATE'));
ALTER TABLE staffing.job_function_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator,
    ALTER COLUMN member_count SET NOT NULL, ALTER COLUMN action SET NOT NULL, ADD CHECK(member_count>0),
    ALTER COLUMN has_classification SET NOT NULL, ALTER COLUMN has_changes SET NOT NULL,
    ALTER COLUMN changes_name SET NOT NULL, ALTER COLUMN changes_name_en SET NOT NULL, ALTER COLUMN changes_description SET NOT NULL,
    ALTER COLUMN has_display_name SET NOT NULL, ALTER COLUMN has_login SET NOT NULL,
    ADD CHECK(has_changes OR NOT (changes_name OR changes_name_en OR changes_description)),
    ADD CHECK((changes_name OR changed_name IS NULL) AND (changes_name_en OR changed_name_en IS NULL)
        AND (changes_description OR changed_description IS NULL)),
    ADD CHECK(has_classification OR (corrected_type IS NULL AND corrected_reason IS NULL)),
    ADD CHECK((has_display_name OR operator_display_name IS NULL) AND (has_login OR operator_login IS NULL));
ALTER TABLE staffing.job_function_read DROP COLUMN fact,
    ADD FOREIGN KEY(instance_id,object_id,source_id,record_id) REFERENCES staffing.job_function_source_member(instance_id,object_id,source_id,record_id);
ALTER TABLE staffing.job_function_outbox DROP COLUMN event;
ALTER TABLE staffing.job_function_terminal DROP COLUMN result, ALTER COLUMN outcome SET NOT NULL,
    ALTER COLUMN has_failure SET NOT NULL, ADD CHECK(outcome IN ('accepted','rejected','no_change','not_applied')),
    ADD CHECK(has_failure OR (failure_code IS NULL AND failure_message IS NULL AND failure_field IS NULL));
ALTER TABLE staffing.job_function_selection DROP COLUMN query;
ALTER TABLE staffing.job_function_source ENABLE TRIGGER immutable_source;
ALTER TABLE staffing.job_function_revision ENABLE TRIGGER immutable_revision;
ALTER TABLE staffing.job_function_terminal ENABLE TRIGGER immutable_terminal;
CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.job_function_source_member FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER sealed_member BEFORE INSERT ON staffing.job_function_source_member FOR EACH ROW
    EXECUTE FUNCTION staffing.classification_seal_member('job_function_source');
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON staffing.job_function_source DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    EXECUTE FUNCTION staffing.classification_complete_source('job_function_source_member');

-- +goose Down
-- Immutable source membership cannot be undone by a production rollback.
SELECT 1/0;
