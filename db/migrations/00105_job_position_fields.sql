-- +goose Up
-- One publication can reuse a revision from any earlier publication of the same object.
-- Lock old writers for the inventory, reconciliation and layout change in the same transaction.
LOCK TABLE staffing.job,
    staffing.job_source,
    staffing.job_revision,
    staffing.job_read,
    staffing.job_terminal,
    staffing.job_outbox,
    staffing.job_selection,
    staffing.position,
    staffing.position_source,
    staffing.position_revision,
    staffing.position_read,
    staffing.position_terminal,
    staffing.position_outbox,
    staffing.position_selection IN ACCESS EXCLUSIVE MODE;
-- All predecessor references already exist before this backfill. Flush deferred FK checks before subsequent ALTERs.
SET CONSTRAINTS ALL IMMEDIATE;

-- +goose StatementBegin
CREATE FUNCTION staffing.catalog_selection_fields(doc jsonb)
RETURNS TABLE(
    filter_q text,
    filter_status text,
    filter_job_family_id uuid,
    filter_job_function_id uuid,
    filter_job_function_missing boolean,
    filter_scope_department_id uuid,
    filter_include_descendants boolean,
    filter_filter_field text,
    filter_filter_operator text,
    filter_filter_value text,
    filter_sort text,
    filter_page integer,
    filter_page_size integer,
    filter_job_family_id_spelling text,
    filter_job_function_id_spelling text,
    filter_scope_department_id_spelling text) LANGUAGE sql STABLE AS $$
    SELECT doc#>>'{q}' AS filter_q,
        doc#>>'{status}' AS filter_status,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFamilyId}'),'uuid') THEN btrim(doc#>>'{jobFamilyId}') END)::uuid AS filter_job_family_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFunctionId}'),'uuid') THEN btrim(doc#>>'{jobFunctionId}') END)::uuid AS filter_job_function_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{jobFunctionMissing}','boolean') THEN doc#>>'{jobFunctionMissing}' END)::boolean AS filter_job_function_missing,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{scopeDepartmentId}'),'uuid') THEN btrim(doc#>>'{scopeDepartmentId}') END)::uuid AS filter_scope_department_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{includeDescendants}','boolean') THEN doc#>>'{includeDescendants}' END)::boolean AS filter_include_descendants,
        doc#>>'{filterField}' AS filter_filter_field,
        doc#>>'{filterOperator}' AS filter_filter_operator,
        doc#>>'{filterValue}' AS filter_filter_value,
        doc#>>'{sort}' AS filter_sort,
        (CASE WHEN pg_input_is_valid(doc#>>'{page}','integer') THEN doc#>>'{page}' END)::integer AS filter_page,
        (CASE WHEN pg_input_is_valid(doc#>>'{pageSize}','integer') THEN doc#>>'{pageSize}' END)::integer AS filter_page_size,
        CASE WHEN doc#>>'{jobFamilyId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFamilyId}'),'uuid') THEN btrim(doc#>>'{jobFamilyId}') END)::uuid IS NOT NULL AND doc#>>'{jobFamilyId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFamilyId}'),'uuid') THEN btrim(doc#>>'{jobFamilyId}') END)::uuid)::text) THEN doc#>>'{jobFamilyId}' END AS filter_job_family_id_spelling,
        CASE WHEN doc#>>'{jobFunctionId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFunctionId}'),'uuid') THEN btrim(doc#>>'{jobFunctionId}') END)::uuid IS NOT NULL AND doc#>>'{jobFunctionId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{jobFunctionId}'),'uuid') THEN btrim(doc#>>'{jobFunctionId}') END)::uuid)::text) THEN doc#>>'{jobFunctionId}' END AS filter_job_function_id_spelling,
        CASE WHEN doc#>>'{scopeDepartmentId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{scopeDepartmentId}'),'uuid') THEN btrim(doc#>>'{scopeDepartmentId}') END)::uuid IS NOT NULL AND doc#>>'{scopeDepartmentId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{scopeDepartmentId}'),'uuid') THEN btrim(doc#>>'{scopeDepartmentId}') END)::uuid)::text) THEN doc#>>'{scopeDepartmentId}' END AS filter_scope_department_id_spelling
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.catalog_receipt_fields(doc jsonb)
RETURNS TABLE(
    object_id uuid,
    source_version uuid,
    original_source_version uuid,
    selected_record_id uuid,
    selected_record_revision uuid,
    deleted_record_id uuid,
    deleted_record_revision uuid,
    outcome text,
    action text,
    failure_status integer,
    failure_code text,
    failure_message text,
    failure_field text) LANGUAGE sql STABLE AS $$
    SELECT (CASE WHEN pg_input_is_valid(doc#>>'{objectId}','uuid') THEN doc#>>'{objectId}' END)::uuid AS object_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{sourceVersion}','uuid') THEN doc#>>'{sourceVersion}' END)::uuid AS source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{originalSourceVersion}','uuid') THEN doc#>>'{originalSourceVersion}' END)::uuid AS original_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{selectedRecordId}','uuid') THEN doc#>>'{selectedRecordId}' END)::uuid AS selected_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{selectedRecordRevision}','uuid') THEN doc#>>'{selectedRecordRevision}' END)::uuid AS selected_record_revision,
        (CASE WHEN pg_input_is_valid(doc#>>'{deletedRecordId}','uuid') THEN doc#>>'{deletedRecordId}' END)::uuid AS deleted_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{deletedRecordRevision}','uuid') THEN doc#>>'{deletedRecordRevision}' END)::uuid AS deleted_record_revision,
        doc#>>'{outcome}' AS outcome,
        doc#>>'{action}' AS action,
        (CASE WHEN pg_input_is_valid(doc#>>'{failureStatus}','integer') THEN doc#>>'{failureStatus}' END)::integer AS failure_status,
        doc#>>'{failure,code}' AS failure_code,
        doc#>>'{failure,message}' AS failure_message,
        doc#>>'{failure,field}' AS failure_field
$$;
-- +goose StatementEnd

ALTER TABLE staffing.job_selection
    ADD COLUMN filter_q text,
    ADD COLUMN filter_status text,
    ADD COLUMN filter_job_family_id uuid,
    ADD COLUMN filter_job_function_id uuid,
    ADD COLUMN filter_job_function_missing boolean,
    ADD COLUMN filter_scope_department_id uuid,
    ADD COLUMN filter_include_descendants boolean,
    ADD COLUMN filter_filter_field text,
    ADD COLUMN filter_filter_operator text,
    ADD COLUMN filter_filter_value text,
    ADD COLUMN filter_sort text,
    ADD COLUMN filter_page integer,
    ADD COLUMN filter_page_size integer,
    ADD COLUMN filter_job_family_id_spelling text,
    ADD COLUMN filter_job_function_id_spelling text,
    ADD COLUMN filter_scope_department_id_spelling text;

UPDATE staffing.job_selection row SET (filter_q,filter_status,filter_job_family_id,filter_job_function_id,filter_job_function_missing,filter_scope_department_id,filter_include_descendants,filter_filter_field,filter_filter_operator,filter_filter_value,filter_sort,filter_page,filter_page_size,filter_job_family_id_spelling,filter_job_function_id_spelling,filter_scope_department_id_spelling)=(SELECT * FROM staffing.catalog_selection_fields(row.query));

CREATE VIEW staffing.job_selection_criteria AS
SELECT t.instance_id,t.session_id,t.id,jsonb_strip_nulls(jsonb_build_object('q',t.filter_q,
        'status',t.filter_status,
        'jobFamilyId',coalesce(t.filter_job_family_id_spelling,t.filter_job_family_id::text),
        'jobFunctionId',coalesce(t.filter_job_function_id_spelling,t.filter_job_function_id::text),
        'jobFunctionMissing',t.filter_job_function_missing,
        'scopeDepartmentId',coalesce(t.filter_scope_department_id_spelling,t.filter_scope_department_id::text),
        'includeDescendants',t.filter_include_descendants,
        'filterField',t.filter_filter_field,
        'filterOperator',t.filter_filter_operator,
        'filterValue',t.filter_filter_value,
        'sort',t.filter_sort,
        'page',t.filter_page,
        'pageSize',t.filter_page_size)) AS criteria
FROM staffing.job_selection t;

ALTER TABLE staffing.job_terminal
    ADD COLUMN object_id uuid,
    ADD COLUMN source_version uuid,
    ADD COLUMN original_source_version uuid,
    ADD COLUMN selected_record_id uuid,
    ADD COLUMN selected_record_revision uuid,
    ADD COLUMN deleted_record_id uuid,
    ADD COLUMN deleted_record_revision uuid,
    ADD COLUMN outcome text,
    ADD COLUMN action text,
    ADD COLUMN failure_status integer,
    ADD COLUMN failure_code text,
    ADD COLUMN failure_message text,
    ADD COLUMN failure_field text;

ALTER TABLE staffing.job_terminal DISABLE TRIGGER immutable_terminal;

UPDATE staffing.job_terminal row SET (object_id,source_version,original_source_version,selected_record_id,selected_record_revision,deleted_record_id,deleted_record_revision,outcome,action,failure_status,failure_code,failure_message,failure_field)=(SELECT * FROM staffing.catalog_receipt_fields(row.result));

ALTER TABLE staffing.job_terminal ENABLE TRIGGER immutable_terminal;

CREATE VIEW staffing.job_receipt AS
SELECT t.instance_id,t.subject_id,t.submission_id,t.digest,jsonb_strip_nulls(jsonb_build_object('kind','job',
        'submissionId',t.submission_id,
        'objectId',t.object_id,
        'sourceVersion',t.source_version,
        'originalSourceVersion',t.original_source_version,
        'selectedRecordId',t.selected_record_id,
        'selectedRecordRevision',t.selected_record_revision,
        'deletedRecordId',t.deleted_record_id,
        'deletedRecordRevision',t.deleted_record_revision,
        'outcome',t.outcome,
        'action',t.action,
        'failureStatus',t.failure_status,
        'failure',CASE WHEN t.failure_code IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object('code',t.failure_code,
        'message',t.failure_message,
        'field',t.failure_field)) END)) AS receipt
FROM staffing.job_terminal t;

ALTER TABLE staffing.job_outbox ADD COLUMN event_type text, ADD COLUMN event_action text;

ALTER TABLE staffing.job_outbox DISABLE TRIGGER immutable_event;
UPDATE staffing.job_outbox SET event_type=event->>'type',event_action=event->>'action';
ALTER TABLE staffing.job_outbox ENABLE TRIGGER immutable_event;

CREATE VIEW staffing.job_publication_event AS
SELECT e.instance_id,e.object_id,e.source_id,CASE WHEN e.event_type IS NOT NULL THEN jsonb_build_object('type',e.event_type,
        'action',e.event_action,
        'objectId',e.object_id,
        'sourceVersion',e.source_id,
        'sourceNumber',s.source_no,
        'submissionId',s.submission_id) ELSE '{}'::jsonb END AS published_event
FROM staffing.job_outbox e JOIN staffing.job_source s USING(instance_id,object_id,source_id);

ALTER TABLE staffing.position_selection
    ADD COLUMN filter_q text,
    ADD COLUMN filter_status text,
    ADD COLUMN filter_job_family_id uuid,
    ADD COLUMN filter_job_function_id uuid,
    ADD COLUMN filter_job_function_missing boolean,
    ADD COLUMN filter_scope_department_id uuid,
    ADD COLUMN filter_include_descendants boolean,
    ADD COLUMN filter_filter_field text,
    ADD COLUMN filter_filter_operator text,
    ADD COLUMN filter_filter_value text,
    ADD COLUMN filter_sort text,
    ADD COLUMN filter_page integer,
    ADD COLUMN filter_page_size integer,
    ADD COLUMN filter_job_family_id_spelling text,
    ADD COLUMN filter_job_function_id_spelling text,
    ADD COLUMN filter_scope_department_id_spelling text;

UPDATE staffing.position_selection row SET (filter_q,filter_status,filter_job_family_id,filter_job_function_id,filter_job_function_missing,filter_scope_department_id,filter_include_descendants,filter_filter_field,filter_filter_operator,filter_filter_value,filter_sort,filter_page,filter_page_size,filter_job_family_id_spelling,filter_job_function_id_spelling,filter_scope_department_id_spelling)=(SELECT * FROM staffing.catalog_selection_fields(row.query));

CREATE VIEW staffing.position_selection_criteria AS
SELECT t.instance_id,t.session_id,t.id,jsonb_strip_nulls(jsonb_build_object('q',t.filter_q,
        'status',t.filter_status,
        'jobFamilyId',coalesce(t.filter_job_family_id_spelling,t.filter_job_family_id::text),
        'jobFunctionId',coalesce(t.filter_job_function_id_spelling,t.filter_job_function_id::text),
        'jobFunctionMissing',t.filter_job_function_missing,
        'scopeDepartmentId',coalesce(t.filter_scope_department_id_spelling,t.filter_scope_department_id::text),
        'includeDescendants',t.filter_include_descendants,
        'filterField',t.filter_filter_field,
        'filterOperator',t.filter_filter_operator,
        'filterValue',t.filter_filter_value,
        'sort',t.filter_sort,
        'page',t.filter_page,
        'pageSize',t.filter_page_size)) AS criteria
FROM staffing.position_selection t;

ALTER TABLE staffing.position_terminal
    ADD COLUMN object_id uuid,
    ADD COLUMN source_version uuid,
    ADD COLUMN original_source_version uuid,
    ADD COLUMN selected_record_id uuid,
    ADD COLUMN selected_record_revision uuid,
    ADD COLUMN deleted_record_id uuid,
    ADD COLUMN deleted_record_revision uuid,
    ADD COLUMN outcome text,
    ADD COLUMN action text,
    ADD COLUMN failure_status integer,
    ADD COLUMN failure_code text,
    ADD COLUMN failure_message text,
    ADD COLUMN failure_field text;

ALTER TABLE staffing.position_terminal DISABLE TRIGGER immutable_terminal;

UPDATE staffing.position_terminal row SET (object_id,source_version,original_source_version,selected_record_id,selected_record_revision,deleted_record_id,deleted_record_revision,outcome,action,failure_status,failure_code,failure_message,failure_field)=(SELECT * FROM staffing.catalog_receipt_fields(row.result));

ALTER TABLE staffing.position_terminal ENABLE TRIGGER immutable_terminal;

CREATE VIEW staffing.position_receipt AS
SELECT t.instance_id,t.subject_id,t.submission_id,t.digest,jsonb_strip_nulls(jsonb_build_object('kind','position',
        'submissionId',t.submission_id,
        'objectId',t.object_id,
        'sourceVersion',t.source_version,
        'originalSourceVersion',t.original_source_version,
        'selectedRecordId',t.selected_record_id,
        'selectedRecordRevision',t.selected_record_revision,
        'deletedRecordId',t.deleted_record_id,
        'deletedRecordRevision',t.deleted_record_revision,
        'outcome',t.outcome,
        'action',t.action,
        'failureStatus',t.failure_status,
        'failure',CASE WHEN t.failure_code IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object('code',t.failure_code,
        'message',t.failure_message,
        'field',t.failure_field)) END)) AS receipt
FROM staffing.position_terminal t;

ALTER TABLE staffing.position_outbox ADD COLUMN event_type text, ADD COLUMN event_action text;

ALTER TABLE staffing.position_outbox DISABLE TRIGGER immutable_event;
UPDATE staffing.position_outbox SET event_type=event->>'type',event_action=event->>'action';
ALTER TABLE staffing.position_outbox ENABLE TRIGGER immutable_event;

CREATE VIEW staffing.position_publication_event AS
SELECT e.instance_id,e.object_id,e.source_id,CASE WHEN e.event_type IS NOT NULL THEN jsonb_build_object('type',e.event_type,
        'action',e.event_action,
        'objectId',e.object_id,
        'sourceVersion',e.source_id,
        'sourceNumber',s.source_no,
        'submissionId',s.submission_id) ELSE '{}'::jsonb END AS published_event
FROM staffing.position_outbox e JOIN staffing.position_source s USING(instance_id,object_id,source_id);

-- +goose StatementBegin
CREATE FUNCTION staffing.catalog_operation_fields(doc jsonb)
RETURNS TABLE(
    command_object_id uuid,
    legacy_operation_type text,
    grade_list_provided boolean,
    grade_replacement_provided boolean,
    changes_provided boolean,
    classification_provided boolean,
    command_object_spelling text,
    input_action text,
    input_code text,
    input_name text,
    input_description text,
    input_responsibilities text,
    input_requirements text,
    input_operation_type text,
    input_operation_reason text,
    input_deactivation_reason text,
    input_reactivation_reason text,
    input_reference_q text,
    input_object_id uuid,
    input_expected_source_version uuid,
    input_record_id uuid,
    input_expected_record_revision uuid,
    input_anchor_record_id uuid,
    input_job_family_id uuid,
    input_job_function_id uuid,
    input_department_id uuid,
    input_job_id uuid,
    input_location_id uuid,
    input_grade_id uuid,
    input_deactivation_record_id uuid,
    input_deactivation_revision uuid,
    input_reactivation_record_id uuid,
    input_reactivation_revision uuid,
    input_effective_date date,
    input_new_effective_date date,
    input_deactivation_date date,
    input_reactivation_date date,
    input_reference_page integer,
    input_reference_page_size integer,
    input_object_id_spelling text,
    input_expected_source_version_spelling text,
    input_record_id_spelling text,
    input_expected_record_revision_spelling text,
    input_anchor_record_id_spelling text,
    input_job_family_id_spelling text,
    input_job_function_id_spelling text,
    input_department_id_spelling text,
    input_job_id_spelling text,
    input_location_id_spelling text,
    input_grade_id_spelling text,
    input_deactivation_record_id_spelling text,
    input_deactivation_revision_spelling text,
    input_reactivation_record_id_spelling text,
    input_reactivation_revision_spelling text,
    classification_operation_type text,
    classification_operation_reason text,
    change_name text,
    change_name_state smallint,
    change_name_en text,
    change_name_en_state smallint,
    change_description text,
    change_description_state smallint,
    change_responsibilities text,
    change_responsibilities_state smallint,
    change_requirements text,
    change_requirements_state smallint,
    change_job_family_id uuid,
    change_job_family_id_state smallint,
    change_job_family_id_spelling text,
    change_job_function_id uuid,
    change_job_function_id_state smallint,
    change_job_function_id_spelling text,
    change_department_id uuid,
    change_department_id_state smallint,
    change_department_id_spelling text,
    change_job_id uuid,
    change_job_id_state smallint,
    change_job_id_spelling text,
    change_location_id uuid,
    change_location_id_state smallint,
    change_location_id_spelling text,
    change_grade_id uuid,
    change_grade_id_state smallint,
    change_grade_id_spelling text) LANGUAGE sql STABLE AS $$
    SELECT (CASE WHEN pg_input_is_valid(btrim(doc->>'ObjectID'),'uuid') THEN btrim(doc->>'ObjectID') END)::uuid AS command_object_id,
        doc->>'type' AS legacy_operation_type,
        (doc->'Input') ? 'gradeIds' IS TRUE AS grade_list_provided,
        (doc#>'{Input,changes}') ? 'gradeIds' IS TRUE AS grade_replacement_provided,
        (doc->'Input') ? 'changes' IS TRUE AS changes_provided,
        (doc->'Input') ? 'classification' IS TRUE AS classification_provided,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc->>'ObjectID'),'uuid') THEN btrim(doc->>'ObjectID') END)::uuid IS NOT NULL AND doc->>'ObjectID'<>((CASE WHEN pg_input_is_valid(btrim(doc->>'ObjectID'),'uuid') THEN btrim(doc->>'ObjectID') END)::uuid)::text THEN doc->>'ObjectID' END AS command_object_spelling,
        doc#>>'{Input,action}' AS input_action,
        doc#>>'{Input,code}' AS input_code,
        doc#>>'{Input,name}' AS input_name,
        doc#>>'{Input,description}' AS input_description,
        doc#>>'{Input,responsibilities}' AS input_responsibilities,
        doc#>>'{Input,requirements}' AS input_requirements,
        doc#>>'{Input,operationType}' AS input_operation_type,
        doc#>>'{Input,operationReason}' AS input_operation_reason,
        doc#>>'{Input,deactivationReason}' AS input_deactivation_reason,
        doc#>>'{Input,reactivationReason}' AS input_reactivation_reason,
        doc#>>'{Input,referenceQ}' AS input_reference_q,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,objectId}'),'uuid') THEN btrim(doc#>>'{Input,objectId}') END)::uuid AS input_object_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedSourceVersion}'),'uuid') THEN btrim(doc#>>'{Input,expectedSourceVersion}') END)::uuid AS input_expected_source_version,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,recordId}'),'uuid') THEN btrim(doc#>>'{Input,recordId}') END)::uuid AS input_record_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedRecordRevision}'),'uuid') THEN btrim(doc#>>'{Input,expectedRecordRevision}') END)::uuid AS input_expected_record_revision,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,anchorRecordId}'),'uuid') THEN btrim(doc#>>'{Input,anchorRecordId}') END)::uuid AS input_anchor_record_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,jobFamilyId}') END)::uuid AS input_job_family_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,jobFunctionId}') END)::uuid AS input_job_function_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,departmentId}') END)::uuid AS input_department_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobId}'),'uuid') THEN btrim(doc#>>'{Input,jobId}') END)::uuid AS input_job_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,locationId}'),'uuid') THEN btrim(doc#>>'{Input,locationId}') END)::uuid AS input_location_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,gradeId}') END)::uuid AS input_grade_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRecordId}') END)::uuid AS input_deactivation_record_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRevision}') END)::uuid AS input_deactivation_revision,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRecordId}') END)::uuid AS input_reactivation_record_id,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRevision}') END)::uuid AS input_reactivation_revision,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,effectiveDate}','date') THEN doc#>>'{Input,effectiveDate}' END)::date AS input_effective_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,newEffectiveDate}','date') THEN doc#>>'{Input,newEffectiveDate}' END)::date AS input_new_effective_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,deactivationDate}','date') THEN doc#>>'{Input,deactivationDate}' END)::date AS input_deactivation_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,reactivationDate}','date') THEN doc#>>'{Input,reactivationDate}' END)::date AS input_reactivation_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,referencePage}','integer') THEN doc#>>'{Input,referencePage}' END)::integer AS input_reference_page,
        (CASE WHEN pg_input_is_valid(doc#>>'{Input,referencePageSize}','integer') THEN doc#>>'{Input,referencePageSize}' END)::integer AS input_reference_page_size,
        CASE WHEN doc#>>'{Input,objectId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,objectId}'),'uuid') THEN btrim(doc#>>'{Input,objectId}') END)::uuid IS NOT NULL AND doc#>>'{Input,objectId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,objectId}'),'uuid') THEN btrim(doc#>>'{Input,objectId}') END)::uuid)::text) THEN doc#>>'{Input,objectId}' END AS input_object_id_spelling,
        CASE WHEN doc#>>'{Input,expectedSourceVersion}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedSourceVersion}'),'uuid') THEN btrim(doc#>>'{Input,expectedSourceVersion}') END)::uuid IS NOT NULL AND doc#>>'{Input,expectedSourceVersion}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedSourceVersion}'),'uuid') THEN btrim(doc#>>'{Input,expectedSourceVersion}') END)::uuid)::text) THEN doc#>>'{Input,expectedSourceVersion}' END AS input_expected_source_version_spelling,
        CASE WHEN doc#>>'{Input,recordId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,recordId}'),'uuid') THEN btrim(doc#>>'{Input,recordId}') END)::uuid IS NOT NULL AND doc#>>'{Input,recordId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,recordId}'),'uuid') THEN btrim(doc#>>'{Input,recordId}') END)::uuid)::text) THEN doc#>>'{Input,recordId}' END AS input_record_id_spelling,
        CASE WHEN doc#>>'{Input,expectedRecordRevision}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedRecordRevision}'),'uuid') THEN btrim(doc#>>'{Input,expectedRecordRevision}') END)::uuid IS NOT NULL AND doc#>>'{Input,expectedRecordRevision}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,expectedRecordRevision}'),'uuid') THEN btrim(doc#>>'{Input,expectedRecordRevision}') END)::uuid)::text) THEN doc#>>'{Input,expectedRecordRevision}' END AS input_expected_record_revision_spelling,
        CASE WHEN doc#>>'{Input,anchorRecordId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,anchorRecordId}'),'uuid') THEN btrim(doc#>>'{Input,anchorRecordId}') END)::uuid IS NOT NULL AND doc#>>'{Input,anchorRecordId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,anchorRecordId}'),'uuid') THEN btrim(doc#>>'{Input,anchorRecordId}') END)::uuid)::text) THEN doc#>>'{Input,anchorRecordId}' END AS input_anchor_record_id_spelling,
        CASE WHEN doc#>>'{Input,jobFamilyId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,jobFamilyId}') END)::uuid IS NOT NULL AND doc#>>'{Input,jobFamilyId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,jobFamilyId}') END)::uuid)::text) THEN doc#>>'{Input,jobFamilyId}' END AS input_job_family_id_spelling,
        CASE WHEN doc#>>'{Input,jobFunctionId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,jobFunctionId}') END)::uuid IS NOT NULL AND doc#>>'{Input,jobFunctionId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,jobFunctionId}') END)::uuid)::text) THEN doc#>>'{Input,jobFunctionId}' END AS input_job_function_id_spelling,
        CASE WHEN doc#>>'{Input,departmentId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,departmentId}') END)::uuid IS NOT NULL AND doc#>>'{Input,departmentId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,departmentId}') END)::uuid)::text) THEN doc#>>'{Input,departmentId}' END AS input_department_id_spelling,
        CASE WHEN doc#>>'{Input,jobId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobId}'),'uuid') THEN btrim(doc#>>'{Input,jobId}') END)::uuid IS NOT NULL AND doc#>>'{Input,jobId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,jobId}'),'uuid') THEN btrim(doc#>>'{Input,jobId}') END)::uuid)::text) THEN doc#>>'{Input,jobId}' END AS input_job_id_spelling,
        CASE WHEN doc#>>'{Input,locationId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,locationId}'),'uuid') THEN btrim(doc#>>'{Input,locationId}') END)::uuid IS NOT NULL AND doc#>>'{Input,locationId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,locationId}'),'uuid') THEN btrim(doc#>>'{Input,locationId}') END)::uuid)::text) THEN doc#>>'{Input,locationId}' END AS input_location_id_spelling,
        CASE WHEN doc#>>'{Input,gradeId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,gradeId}') END)::uuid IS NOT NULL AND doc#>>'{Input,gradeId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,gradeId}') END)::uuid)::text) THEN doc#>>'{Input,gradeId}' END AS input_grade_id_spelling,
        CASE WHEN doc#>>'{Input,deactivationRecordId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRecordId}') END)::uuid IS NOT NULL AND doc#>>'{Input,deactivationRecordId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRecordId}') END)::uuid)::text) THEN doc#>>'{Input,deactivationRecordId}' END AS input_deactivation_record_id_spelling,
        CASE WHEN doc#>>'{Input,deactivationRevision}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRevision}') END)::uuid IS NOT NULL AND doc#>>'{Input,deactivationRevision}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,deactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,deactivationRevision}') END)::uuid)::text) THEN doc#>>'{Input,deactivationRevision}' END AS input_deactivation_revision_spelling,
        CASE WHEN doc#>>'{Input,reactivationRecordId}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRecordId}') END)::uuid IS NOT NULL AND doc#>>'{Input,reactivationRecordId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRecordId}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRecordId}') END)::uuid)::text) THEN doc#>>'{Input,reactivationRecordId}' END AS input_reactivation_record_id_spelling,
        CASE WHEN doc#>>'{Input,reactivationRevision}'='' OR ((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRevision}') END)::uuid IS NOT NULL AND doc#>>'{Input,reactivationRevision}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,reactivationRevision}'),'uuid') THEN btrim(doc#>>'{Input,reactivationRevision}') END)::uuid)::text) THEN doc#>>'{Input,reactivationRevision}' END AS input_reactivation_revision_spelling,
        doc#>>'{Input,classification,operationType}' AS classification_operation_type,
        doc#>>'{Input,classification,operationReason}' AS classification_operation_reason,
        doc#>>'{Input,changes,name}' AS change_name,
        CASE WHEN doc#>'{Input,changes,name}' IS NULL THEN 0 WHEN doc#>'{Input,changes,name}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,name}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_name_state,
        doc#>>'{Input,changes,nameEn}' AS change_name_en,
        CASE WHEN doc#>'{Input,changes,nameEn}' IS NULL THEN 0 WHEN doc#>'{Input,changes,nameEn}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,nameEn}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_name_en_state,
        doc#>>'{Input,changes,description}' AS change_description,
        CASE WHEN doc#>'{Input,changes,description}' IS NULL THEN 0 WHEN doc#>'{Input,changes,description}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,description}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_description_state,
        doc#>>'{Input,changes,responsibilities}' AS change_responsibilities,
        CASE WHEN doc#>'{Input,changes,responsibilities}' IS NULL THEN 0 WHEN doc#>'{Input,changes,responsibilities}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,responsibilities}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_responsibilities_state,
        doc#>>'{Input,changes,requirements}' AS change_requirements,
        CASE WHEN doc#>'{Input,changes,requirements}' IS NULL THEN 0 WHEN doc#>'{Input,changes,requirements}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,requirements}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_requirements_state,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFamilyId}') END)::uuid AS change_job_family_id,
        CASE WHEN doc#>'{Input,changes,jobFamilyId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,jobFamilyId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,jobFamilyId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_job_family_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFamilyId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,jobFamilyId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFamilyId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFamilyId}') END)::uuid)::text THEN doc#>>'{Input,changes,jobFamilyId}' END AS change_job_family_id_spelling,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFunctionId}') END)::uuid AS change_job_function_id,
        CASE WHEN doc#>'{Input,changes,jobFunctionId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,jobFunctionId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,jobFunctionId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_job_function_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFunctionId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,jobFunctionId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobFunctionId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobFunctionId}') END)::uuid)::text THEN doc#>>'{Input,changes,jobFunctionId}' END AS change_job_function_id_spelling,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,changes,departmentId}') END)::uuid AS change_department_id,
        CASE WHEN doc#>'{Input,changes,departmentId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,departmentId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,departmentId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_department_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,changes,departmentId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,departmentId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,departmentId}'),'uuid') THEN btrim(doc#>>'{Input,changes,departmentId}') END)::uuid)::text THEN doc#>>'{Input,changes,departmentId}' END AS change_department_id_spelling,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobId}') END)::uuid AS change_job_id,
        CASE WHEN doc#>'{Input,changes,jobId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,jobId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,jobId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_job_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,jobId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,jobId}'),'uuid') THEN btrim(doc#>>'{Input,changes,jobId}') END)::uuid)::text THEN doc#>>'{Input,changes,jobId}' END AS change_job_id_spelling,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,locationId}'),'uuid') THEN btrim(doc#>>'{Input,changes,locationId}') END)::uuid AS change_location_id,
        CASE WHEN doc#>'{Input,changes,locationId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,locationId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,locationId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_location_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,locationId}'),'uuid') THEN btrim(doc#>>'{Input,changes,locationId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,locationId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,locationId}'),'uuid') THEN btrim(doc#>>'{Input,changes,locationId}') END)::uuid)::text THEN doc#>>'{Input,changes,locationId}' END AS change_location_id_spelling,
        (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,changes,gradeId}') END)::uuid AS change_grade_id,
        CASE WHEN doc#>'{Input,changes,gradeId}' IS NULL THEN 0 WHEN doc#>'{Input,changes,gradeId}'='null'::jsonb THEN 1 WHEN doc#>'{Input,changes,gradeId}'='""'::jsonb THEN 2 ELSE 3 END::smallint AS change_grade_id_state,
        CASE WHEN (CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,changes,gradeId}') END)::uuid IS NOT NULL AND doc#>>'{Input,changes,gradeId}'<>((CASE WHEN pg_input_is_valid(btrim(doc#>>'{Input,changes,gradeId}'),'uuid') THEN btrim(doc#>>'{Input,changes,gradeId}') END)::uuid)::text THEN doc#>>'{Input,changes,gradeId}' END AS change_grade_id_spelling
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.catalog_operator_fields(doc jsonb)
RETURNS TABLE(
    operator_subject_id uuid,
    operator_kind text,
    operator_identity_evidence text,
    operator_display_name text,
    operator_display_name_present boolean,
    operator_login text,
    operator_login_present boolean) LANGUAGE sql STABLE AS $$
    SELECT (CASE WHEN pg_input_is_valid(doc#>>'{subjectId}','uuid') THEN doc#>>'{subjectId}' END)::uuid AS operator_subject_id,
        doc#>>'{kind}' AS operator_kind,
        doc#>>'{identityEvidence}' AS operator_identity_evidence,
        doc->>'displayName' AS operator_display_name,
        doc ? 'displayName' AS operator_display_name_present,
        doc->>'login' AS operator_login,
        doc ? 'login' AS operator_login_present
$$;
-- +goose StatementEnd

ALTER TABLE staffing.job_source
    ADD COLUMN command_object_id uuid,
    ADD COLUMN legacy_operation_type text,
    ADD COLUMN grade_list_provided boolean,
    ADD COLUMN grade_replacement_provided boolean,
    ADD COLUMN changes_provided boolean,
    ADD COLUMN classification_provided boolean,
    ADD COLUMN command_object_spelling text,
    ADD COLUMN input_action text,
    ADD COLUMN input_code text,
    ADD COLUMN input_name text,
    ADD COLUMN input_description text,
    ADD COLUMN input_responsibilities text,
    ADD COLUMN input_requirements text,
    ADD COLUMN input_operation_type text,
    ADD COLUMN input_operation_reason text,
    ADD COLUMN input_deactivation_reason text,
    ADD COLUMN input_reactivation_reason text,
    ADD COLUMN input_reference_q text,
    ADD COLUMN input_object_id uuid,
    ADD COLUMN input_expected_source_version uuid,
    ADD COLUMN input_record_id uuid,
    ADD COLUMN input_expected_record_revision uuid,
    ADD COLUMN input_anchor_record_id uuid,
    ADD COLUMN input_job_family_id uuid,
    ADD COLUMN input_job_function_id uuid,
    ADD COLUMN input_department_id uuid,
    ADD COLUMN input_job_id uuid,
    ADD COLUMN input_location_id uuid,
    ADD COLUMN input_grade_id uuid,
    ADD COLUMN input_deactivation_record_id uuid,
    ADD COLUMN input_deactivation_revision uuid,
    ADD COLUMN input_reactivation_record_id uuid,
    ADD COLUMN input_reactivation_revision uuid,
    ADD COLUMN input_effective_date date,
    ADD COLUMN input_new_effective_date date,
    ADD COLUMN input_deactivation_date date,
    ADD COLUMN input_reactivation_date date,
    ADD COLUMN input_reference_page integer,
    ADD COLUMN input_reference_page_size integer,
    ADD COLUMN input_object_id_spelling text,
    ADD COLUMN input_expected_source_version_spelling text,
    ADD COLUMN input_record_id_spelling text,
    ADD COLUMN input_expected_record_revision_spelling text,
    ADD COLUMN input_anchor_record_id_spelling text,
    ADD COLUMN input_job_family_id_spelling text,
    ADD COLUMN input_job_function_id_spelling text,
    ADD COLUMN input_department_id_spelling text,
    ADD COLUMN input_job_id_spelling text,
    ADD COLUMN input_location_id_spelling text,
    ADD COLUMN input_grade_id_spelling text,
    ADD COLUMN input_deactivation_record_id_spelling text,
    ADD COLUMN input_deactivation_revision_spelling text,
    ADD COLUMN input_reactivation_record_id_spelling text,
    ADD COLUMN input_reactivation_revision_spelling text,
    ADD COLUMN classification_operation_type text,
    ADD COLUMN classification_operation_reason text,
    ADD COLUMN change_name text,
    ADD COLUMN change_name_state smallint,
    ADD COLUMN change_name_en text,
    ADD COLUMN change_name_en_state smallint,
    ADD COLUMN change_description text,
    ADD COLUMN change_description_state smallint,
    ADD COLUMN change_responsibilities text,
    ADD COLUMN change_responsibilities_state smallint,
    ADD COLUMN change_requirements text,
    ADD COLUMN change_requirements_state smallint,
    ADD COLUMN change_job_family_id uuid,
    ADD COLUMN change_job_family_id_state smallint,
    ADD COLUMN change_job_family_id_spelling text,
    ADD COLUMN change_job_function_id uuid,
    ADD COLUMN change_job_function_id_state smallint,
    ADD COLUMN change_job_function_id_spelling text,
    ADD COLUMN change_department_id uuid,
    ADD COLUMN change_department_id_state smallint,
    ADD COLUMN change_department_id_spelling text,
    ADD COLUMN change_job_id uuid,
    ADD COLUMN change_job_id_state smallint,
    ADD COLUMN change_job_id_spelling text,
    ADD COLUMN change_location_id uuid,
    ADD COLUMN change_location_id_state smallint,
    ADD COLUMN change_location_id_spelling text,
    ADD COLUMN change_grade_id uuid,
    ADD COLUMN change_grade_id_state smallint,
    ADD COLUMN change_grade_id_spelling text;

ALTER TABLE staffing.job_source
    ADD COLUMN operator_subject_id uuid,
    ADD COLUMN operator_kind text,
    ADD COLUMN operator_identity_evidence text,
    ADD COLUMN operator_display_name text,
    ADD COLUMN operator_display_name_present boolean,
    ADD COLUMN operator_login text,
    ADD COLUMN operator_login_present boolean;

ALTER TABLE staffing.job_source
    ADD COLUMN timeline_recorded boolean,
    ADD COLUMN submitted_name_en text,
    ADD COLUMN submitted_name_en_present boolean NOT NULL DEFAULT false;

ALTER TABLE staffing.job_source DISABLE TRIGGER immutable_source;

UPDATE staffing.job_source row SET (command_object_id,legacy_operation_type,grade_list_provided,grade_replacement_provided,changes_provided,classification_provided,command_object_spelling,input_action,input_code,input_name,input_description,input_responsibilities,input_requirements,input_operation_type,input_operation_reason,input_deactivation_reason,input_reactivation_reason,input_reference_q,input_object_id,input_expected_source_version,input_record_id,input_expected_record_revision,input_anchor_record_id,input_job_family_id,input_job_function_id,input_department_id,input_job_id,input_location_id,input_grade_id,input_deactivation_record_id,input_deactivation_revision,input_reactivation_record_id,input_reactivation_revision,input_effective_date,input_new_effective_date,input_deactivation_date,input_reactivation_date,input_reference_page,input_reference_page_size,input_object_id_spelling,input_expected_source_version_spelling,input_record_id_spelling,input_expected_record_revision_spelling,input_anchor_record_id_spelling,input_job_family_id_spelling,input_job_function_id_spelling,input_department_id_spelling,input_job_id_spelling,input_location_id_spelling,input_grade_id_spelling,input_deactivation_record_id_spelling,input_deactivation_revision_spelling,input_reactivation_record_id_spelling,input_reactivation_revision_spelling,classification_operation_type,classification_operation_reason,change_name,change_name_state,change_name_en,change_name_en_state,change_description,change_description_state,change_responsibilities,change_responsibilities_state,change_requirements,change_requirements_state,change_job_family_id,change_job_family_id_state,change_job_family_id_spelling,change_job_function_id,change_job_function_id_state,change_job_function_id_spelling,change_department_id,change_department_id_state,change_department_id_spelling,change_job_id,change_job_id_state,change_job_id_spelling,change_location_id,change_location_id_state,change_location_id_spelling,change_grade_id,change_grade_id_state,change_grade_id_spelling)=(SELECT * FROM staffing.catalog_operation_fields(row.operation));

ALTER TABLE staffing.job_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.job_source DISABLE TRIGGER immutable_source;

UPDATE staffing.job_source row SET (operator_subject_id,operator_kind,operator_identity_evidence,operator_display_name,operator_display_name_present,operator_login,operator_login_present)=(SELECT * FROM staffing.catalog_operator_fields(row.operator));

ALTER TABLE staffing.job_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.job_source DISABLE TRIGGER immutable_source;
UPDATE staffing.job_source
SET timeline_recorded=snapshot<>'{}'::jsonb,
    submitted_name_en=operation#>>'{Input,nameEn}',
    submitted_name_en_present=coalesce((operation->'Input') ? 'nameEn',false);
ALTER TABLE staffing.job_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.job_source ALTER COLUMN timeline_recorded SET NOT NULL, ALTER COLUMN timeline_recorded SET DEFAULT true;
CREATE TABLE staffing.job_requested_grade (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL, is_replacement boolean NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
    grade_id uuid NOT NULL, submitted_grade_id text,
    CHECK(submitted_grade_id IS NULL OR btrim(submitted_grade_id)::uuid=grade_id),
    PRIMARY KEY(instance_id,object_id,source_id,is_replacement,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.job_source(instance_id,object_id,source_id)
);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_source s WHERE s.grade_list_provided AND (jsonb_typeof(s.operation#>'{Input,gradeIds}')<>'array'
        OR EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.operation#>'{Input,gradeIds}')='array' THEN s.operation#>'{Input,gradeIds}' ELSE '[]'::jsonb END) g
                  WHERE jsonb_typeof(g)<>'string' OR NOT pg_input_is_valid(btrim(g#>>'{}'),'uuid')));
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_source.operation.Input.gradeIds=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.job_requested_grade
SELECT s.instance_id,s.object_id,s.source_id,false,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
    CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END FROM staffing.job_source s
CROSS JOIN LATERAL jsonb_array_elements(s.operation#>'{Input,gradeIds}') WITH ORDINALITY g(value,ordinal);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_source s WHERE s.grade_replacement_provided AND (jsonb_typeof(s.operation#>'{Input,changes,gradeIds}')<>'array'
        OR EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.operation#>'{Input,changes,gradeIds}')='array' THEN s.operation#>'{Input,changes,gradeIds}' ELSE '[]'::jsonb END) g
                  WHERE jsonb_typeof(g)<>'string' OR NOT pg_input_is_valid(btrim(g#>>'{}'),'uuid')));
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_source.operation.Input.changes.gradeIds=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.job_requested_grade
SELECT s.instance_id,s.object_id,s.source_id,true,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
    CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END FROM staffing.job_source s
CROSS JOIN LATERAL jsonb_array_elements(s.operation#>'{Input,changes,gradeIds}') WITH ORDINALITY g(value,ordinal);

CREATE VIEW staffing.job_submission_fields AS
SELECT t.instance_id,t.object_id,t.source_id,CASE WHEN t.legacy_operation_type IS NOT NULL THEN jsonb_build_object('type',t.legacy_operation_type) ELSE jsonb_build_object('Kind','job',
        'ObjectID',coalesce(t.command_object_spelling,t.command_object_id::text,''),
        'SubmissionID',t.submission_id,
        'Digest',encode(t.digest,'base64'),
        'Input',jsonb_strip_nulls(jsonb_build_object('action',t.input_action,
        'code',t.input_code,
        'name',t.input_name,
        'description',t.input_description,
        'responsibilities',t.input_responsibilities,
        'requirements',t.input_requirements,
        'operationType',t.input_operation_type,
        'operationReason',t.input_operation_reason,
        'deactivationReason',t.input_deactivation_reason,
        'reactivationReason',t.input_reactivation_reason,
        'referenceQ',t.input_reference_q,
        'objectId',coalesce(t.input_object_id_spelling,t.input_object_id::text),
        'expectedSourceVersion',coalesce(t.input_expected_source_version_spelling,t.input_expected_source_version::text),
        'recordId',coalesce(t.input_record_id_spelling,t.input_record_id::text),
        'expectedRecordRevision',coalesce(t.input_expected_record_revision_spelling,t.input_expected_record_revision::text),
        'anchorRecordId',coalesce(t.input_anchor_record_id_spelling,t.input_anchor_record_id::text),
        'jobFamilyId',coalesce(t.input_job_family_id_spelling,t.input_job_family_id::text),
        'jobFunctionId',coalesce(t.input_job_function_id_spelling,t.input_job_function_id::text),
        'departmentId',coalesce(t.input_department_id_spelling,t.input_department_id::text),
        'jobId',coalesce(t.input_job_id_spelling,t.input_job_id::text),
        'locationId',coalesce(t.input_location_id_spelling,t.input_location_id::text),
        'gradeId',coalesce(t.input_grade_id_spelling,t.input_grade_id::text),
        'deactivationRecordId',coalesce(t.input_deactivation_record_id_spelling,t.input_deactivation_record_id::text),
        'deactivationRevision',coalesce(t.input_deactivation_revision_spelling,t.input_deactivation_revision::text),
        'reactivationRecordId',coalesce(t.input_reactivation_record_id_spelling,t.input_reactivation_record_id::text),
        'reactivationRevision',coalesce(t.input_reactivation_revision_spelling,t.input_reactivation_revision::text),
        'effectiveDate',t.input_effective_date,
        'newEffectiveDate',t.input_new_effective_date,
        'deactivationDate',t.input_deactivation_date,
        'reactivationDate',t.input_reactivation_date,
        'referencePage',t.input_reference_page,
        'referencePageSize',t.input_reference_page_size)) || CASE WHEN t.grade_list_provided THEN jsonb_build_object('gradeIds',(SELECT coalesce(jsonb_agg(coalesce(g.submitted_grade_id,g.grade_id::text) ORDER BY g.ordinal),'[]'::jsonb) FROM staffing.job_requested_grade g WHERE (g.instance_id,g.object_id,g.source_id)=(t.instance_id,t.object_id,t.source_id) AND g.is_replacement=false)) ELSE '{}'::jsonb END || CASE WHEN t.classification_provided THEN jsonb_build_object('classification',jsonb_build_object('operationType',t.classification_operation_type,
        'operationReason',t.classification_operation_reason)) ELSE '{}'::jsonb END || CASE WHEN t.changes_provided THEN jsonb_build_object('changes',CASE WHEN t.change_name_state>0 THEN jsonb_build_object('name',CASE WHEN t.change_name_state=2 THEN '' ELSE t.change_name::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_name_en_state>0 THEN jsonb_build_object('nameEn',CASE WHEN t.change_name_en_state=2 THEN '' ELSE t.change_name_en::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_description_state>0 THEN jsonb_build_object('description',CASE WHEN t.change_description_state=2 THEN '' ELSE t.change_description::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_responsibilities_state>0 THEN jsonb_build_object('responsibilities',CASE WHEN t.change_responsibilities_state=2 THEN '' ELSE t.change_responsibilities::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_requirements_state>0 THEN jsonb_build_object('requirements',CASE WHEN t.change_requirements_state=2 THEN '' ELSE t.change_requirements::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_family_id_state>0 THEN jsonb_build_object('jobFamilyId',CASE WHEN t.change_job_family_id_state=2 THEN '' ELSE coalesce(t.change_job_family_id_spelling,t.change_job_family_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_function_id_state>0 THEN jsonb_build_object('jobFunctionId',CASE WHEN t.change_job_function_id_state=2 THEN '' ELSE coalesce(t.change_job_function_id_spelling,t.change_job_function_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_department_id_state>0 THEN jsonb_build_object('departmentId',CASE WHEN t.change_department_id_state=2 THEN '' ELSE coalesce(t.change_department_id_spelling,t.change_department_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_id_state>0 THEN jsonb_build_object('jobId',CASE WHEN t.change_job_id_state=2 THEN '' ELSE coalesce(t.change_job_id_spelling,t.change_job_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_location_id_state>0 THEN jsonb_build_object('locationId',CASE WHEN t.change_location_id_state=2 THEN '' ELSE coalesce(t.change_location_id_spelling,t.change_location_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_grade_id_state>0 THEN jsonb_build_object('gradeId',CASE WHEN t.change_grade_id_state=2 THEN '' ELSE coalesce(t.change_grade_id_spelling,t.change_grade_id::text) END) ELSE '{}'::jsonb END || CASE WHEN t.grade_replacement_provided THEN jsonb_build_object('gradeIds',(SELECT coalesce(jsonb_agg(coalesce(g.submitted_grade_id,g.grade_id::text) ORDER BY g.ordinal),'[]'::jsonb) FROM staffing.job_requested_grade g WHERE (g.instance_id,g.object_id,g.source_id)=(t.instance_id,t.object_id,t.source_id) AND g.is_replacement=true)) ELSE '{}'::jsonb END) ELSE '{}'::jsonb END) END AS command,
    jsonb_strip_nulls(jsonb_build_object('subjectId',t.operator_subject_id,
        'kind',t.operator_kind,
        'identityEvidence',t.operator_identity_evidence)) || CASE WHEN t.operator_display_name_present THEN jsonb_build_object('displayName',t.operator_display_name) ELSE '{}'::jsonb END || CASE WHEN t.operator_login_present THEN jsonb_build_object('login',t.operator_login) ELSE '{}'::jsonb END AS actor FROM staffing.job_source t;

CREATE VIEW staffing.job_submission_details AS
SELECT f.instance_id, f.object_id, f.source_id,
       CASE WHEN s.submitted_name_en_present THEN
           jsonb_set(f.command, '{Input,nameEn}', coalesce(to_jsonb(s.submitted_name_en), 'null'::jsonb))
       ELSE f.command END AS command,
       f.actor
FROM staffing.job_submission_fields f
JOIN staffing.job_source s USING (instance_id, object_id, source_id);

ALTER TABLE staffing.position_source
    ADD COLUMN command_object_id uuid,
    ADD COLUMN legacy_operation_type text,
    ADD COLUMN grade_list_provided boolean,
    ADD COLUMN grade_replacement_provided boolean,
    ADD COLUMN changes_provided boolean,
    ADD COLUMN classification_provided boolean,
    ADD COLUMN command_object_spelling text,
    ADD COLUMN input_action text,
    ADD COLUMN input_code text,
    ADD COLUMN input_name text,
    ADD COLUMN input_description text,
    ADD COLUMN input_responsibilities text,
    ADD COLUMN input_requirements text,
    ADD COLUMN input_operation_type text,
    ADD COLUMN input_operation_reason text,
    ADD COLUMN input_deactivation_reason text,
    ADD COLUMN input_reactivation_reason text,
    ADD COLUMN input_reference_q text,
    ADD COLUMN input_object_id uuid,
    ADD COLUMN input_expected_source_version uuid,
    ADD COLUMN input_record_id uuid,
    ADD COLUMN input_expected_record_revision uuid,
    ADD COLUMN input_anchor_record_id uuid,
    ADD COLUMN input_job_family_id uuid,
    ADD COLUMN input_job_function_id uuid,
    ADD COLUMN input_department_id uuid,
    ADD COLUMN input_job_id uuid,
    ADD COLUMN input_location_id uuid,
    ADD COLUMN input_grade_id uuid,
    ADD COLUMN input_deactivation_record_id uuid,
    ADD COLUMN input_deactivation_revision uuid,
    ADD COLUMN input_reactivation_record_id uuid,
    ADD COLUMN input_reactivation_revision uuid,
    ADD COLUMN input_effective_date date,
    ADD COLUMN input_new_effective_date date,
    ADD COLUMN input_deactivation_date date,
    ADD COLUMN input_reactivation_date date,
    ADD COLUMN input_reference_page integer,
    ADD COLUMN input_reference_page_size integer,
    ADD COLUMN input_object_id_spelling text,
    ADD COLUMN input_expected_source_version_spelling text,
    ADD COLUMN input_record_id_spelling text,
    ADD COLUMN input_expected_record_revision_spelling text,
    ADD COLUMN input_anchor_record_id_spelling text,
    ADD COLUMN input_job_family_id_spelling text,
    ADD COLUMN input_job_function_id_spelling text,
    ADD COLUMN input_department_id_spelling text,
    ADD COLUMN input_job_id_spelling text,
    ADD COLUMN input_location_id_spelling text,
    ADD COLUMN input_grade_id_spelling text,
    ADD COLUMN input_deactivation_record_id_spelling text,
    ADD COLUMN input_deactivation_revision_spelling text,
    ADD COLUMN input_reactivation_record_id_spelling text,
    ADD COLUMN input_reactivation_revision_spelling text,
    ADD COLUMN classification_operation_type text,
    ADD COLUMN classification_operation_reason text,
    ADD COLUMN change_name text,
    ADD COLUMN change_name_state smallint,
    ADD COLUMN change_name_en text,
    ADD COLUMN change_name_en_state smallint,
    ADD COLUMN change_description text,
    ADD COLUMN change_description_state smallint,
    ADD COLUMN change_responsibilities text,
    ADD COLUMN change_responsibilities_state smallint,
    ADD COLUMN change_requirements text,
    ADD COLUMN change_requirements_state smallint,
    ADD COLUMN change_job_family_id uuid,
    ADD COLUMN change_job_family_id_state smallint,
    ADD COLUMN change_job_family_id_spelling text,
    ADD COLUMN change_job_function_id uuid,
    ADD COLUMN change_job_function_id_state smallint,
    ADD COLUMN change_job_function_id_spelling text,
    ADD COLUMN change_department_id uuid,
    ADD COLUMN change_department_id_state smallint,
    ADD COLUMN change_department_id_spelling text,
    ADD COLUMN change_job_id uuid,
    ADD COLUMN change_job_id_state smallint,
    ADD COLUMN change_job_id_spelling text,
    ADD COLUMN change_location_id uuid,
    ADD COLUMN change_location_id_state smallint,
    ADD COLUMN change_location_id_spelling text,
    ADD COLUMN change_grade_id uuid,
    ADD COLUMN change_grade_id_state smallint,
    ADD COLUMN change_grade_id_spelling text;

ALTER TABLE staffing.position_source
    ADD COLUMN operator_subject_id uuid,
    ADD COLUMN operator_kind text,
    ADD COLUMN operator_identity_evidence text,
    ADD COLUMN operator_display_name text,
    ADD COLUMN operator_display_name_present boolean,
    ADD COLUMN operator_login text,
    ADD COLUMN operator_login_present boolean;

ALTER TABLE staffing.position_source
    ADD COLUMN timeline_recorded boolean,
    ADD COLUMN submitted_name_en text,
    ADD COLUMN submitted_name_en_present boolean NOT NULL DEFAULT false;

ALTER TABLE staffing.position_source DISABLE TRIGGER immutable_source;

UPDATE staffing.position_source row SET (command_object_id,legacy_operation_type,grade_list_provided,grade_replacement_provided,changes_provided,classification_provided,command_object_spelling,input_action,input_code,input_name,input_description,input_responsibilities,input_requirements,input_operation_type,input_operation_reason,input_deactivation_reason,input_reactivation_reason,input_reference_q,input_object_id,input_expected_source_version,input_record_id,input_expected_record_revision,input_anchor_record_id,input_job_family_id,input_job_function_id,input_department_id,input_job_id,input_location_id,input_grade_id,input_deactivation_record_id,input_deactivation_revision,input_reactivation_record_id,input_reactivation_revision,input_effective_date,input_new_effective_date,input_deactivation_date,input_reactivation_date,input_reference_page,input_reference_page_size,input_object_id_spelling,input_expected_source_version_spelling,input_record_id_spelling,input_expected_record_revision_spelling,input_anchor_record_id_spelling,input_job_family_id_spelling,input_job_function_id_spelling,input_department_id_spelling,input_job_id_spelling,input_location_id_spelling,input_grade_id_spelling,input_deactivation_record_id_spelling,input_deactivation_revision_spelling,input_reactivation_record_id_spelling,input_reactivation_revision_spelling,classification_operation_type,classification_operation_reason,change_name,change_name_state,change_name_en,change_name_en_state,change_description,change_description_state,change_responsibilities,change_responsibilities_state,change_requirements,change_requirements_state,change_job_family_id,change_job_family_id_state,change_job_family_id_spelling,change_job_function_id,change_job_function_id_state,change_job_function_id_spelling,change_department_id,change_department_id_state,change_department_id_spelling,change_job_id,change_job_id_state,change_job_id_spelling,change_location_id,change_location_id_state,change_location_id_spelling,change_grade_id,change_grade_id_state,change_grade_id_spelling)=(SELECT * FROM staffing.catalog_operation_fields(row.operation));

ALTER TABLE staffing.position_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.position_source DISABLE TRIGGER immutable_source;

UPDATE staffing.position_source row SET (operator_subject_id,operator_kind,operator_identity_evidence,operator_display_name,operator_display_name_present,operator_login,operator_login_present)=(SELECT * FROM staffing.catalog_operator_fields(row.operator));

ALTER TABLE staffing.position_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.position_source DISABLE TRIGGER immutable_source;
UPDATE staffing.position_source
SET timeline_recorded=snapshot<>'{}'::jsonb,
    submitted_name_en=operation#>>'{Input,nameEn}',
    submitted_name_en_present=coalesce((operation->'Input') ? 'nameEn',false);
ALTER TABLE staffing.position_source ENABLE TRIGGER immutable_source;

ALTER TABLE staffing.position_source ALTER COLUMN timeline_recorded SET NOT NULL, ALTER COLUMN timeline_recorded SET DEFAULT true;
CREATE TABLE staffing.position_requested_grade (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL, is_replacement boolean NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
    grade_id uuid NOT NULL, submitted_grade_id text,
    CHECK(submitted_grade_id IS NULL OR btrim(submitted_grade_id)::uuid=grade_id),
    PRIMARY KEY(instance_id,object_id,source_id,is_replacement,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.position_source(instance_id,object_id,source_id)
);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_source s WHERE s.grade_list_provided AND (jsonb_typeof(s.operation#>'{Input,gradeIds}')<>'array'
        OR EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.operation#>'{Input,gradeIds}')='array' THEN s.operation#>'{Input,gradeIds}' ELSE '[]'::jsonb END) g
                  WHERE jsonb_typeof(g)<>'string' OR NOT pg_input_is_valid(btrim(g#>>'{}'),'uuid')));
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_source.operation.Input.gradeIds=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.position_requested_grade
SELECT s.instance_id,s.object_id,s.source_id,false,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
    CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END FROM staffing.position_source s
CROSS JOIN LATERAL jsonb_array_elements(s.operation#>'{Input,gradeIds}') WITH ORDINALITY g(value,ordinal);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_source s WHERE s.grade_replacement_provided AND (jsonb_typeof(s.operation#>'{Input,changes,gradeIds}')<>'array'
        OR EXISTS(SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.operation#>'{Input,changes,gradeIds}')='array' THEN s.operation#>'{Input,changes,gradeIds}' ELSE '[]'::jsonb END) g
                  WHERE jsonb_typeof(g)<>'string' OR NOT pg_input_is_valid(btrim(g#>>'{}'),'uuid')));
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_source.operation.Input.changes.gradeIds=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.position_requested_grade
SELECT s.instance_id,s.object_id,s.source_id,true,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
    CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END FROM staffing.position_source s
CROSS JOIN LATERAL jsonb_array_elements(s.operation#>'{Input,changes,gradeIds}') WITH ORDINALITY g(value,ordinal);

CREATE VIEW staffing.position_submission_fields AS
SELECT t.instance_id,t.object_id,t.source_id,CASE WHEN t.legacy_operation_type IS NOT NULL THEN jsonb_build_object('type',t.legacy_operation_type) ELSE jsonb_build_object('Kind','position',
        'ObjectID',coalesce(t.command_object_spelling,t.command_object_id::text,''),
        'SubmissionID',t.submission_id,
        'Digest',encode(t.digest,'base64'),
        'Input',jsonb_strip_nulls(jsonb_build_object('action',t.input_action,
        'code',t.input_code,
        'name',t.input_name,
        'description',t.input_description,
        'responsibilities',t.input_responsibilities,
        'requirements',t.input_requirements,
        'operationType',t.input_operation_type,
        'operationReason',t.input_operation_reason,
        'deactivationReason',t.input_deactivation_reason,
        'reactivationReason',t.input_reactivation_reason,
        'referenceQ',t.input_reference_q,
        'objectId',coalesce(t.input_object_id_spelling,t.input_object_id::text),
        'expectedSourceVersion',coalesce(t.input_expected_source_version_spelling,t.input_expected_source_version::text),
        'recordId',coalesce(t.input_record_id_spelling,t.input_record_id::text),
        'expectedRecordRevision',coalesce(t.input_expected_record_revision_spelling,t.input_expected_record_revision::text),
        'anchorRecordId',coalesce(t.input_anchor_record_id_spelling,t.input_anchor_record_id::text),
        'jobFamilyId',coalesce(t.input_job_family_id_spelling,t.input_job_family_id::text),
        'jobFunctionId',coalesce(t.input_job_function_id_spelling,t.input_job_function_id::text),
        'departmentId',coalesce(t.input_department_id_spelling,t.input_department_id::text),
        'jobId',coalesce(t.input_job_id_spelling,t.input_job_id::text),
        'locationId',coalesce(t.input_location_id_spelling,t.input_location_id::text),
        'gradeId',coalesce(t.input_grade_id_spelling,t.input_grade_id::text),
        'deactivationRecordId',coalesce(t.input_deactivation_record_id_spelling,t.input_deactivation_record_id::text),
        'deactivationRevision',coalesce(t.input_deactivation_revision_spelling,t.input_deactivation_revision::text),
        'reactivationRecordId',coalesce(t.input_reactivation_record_id_spelling,t.input_reactivation_record_id::text),
        'reactivationRevision',coalesce(t.input_reactivation_revision_spelling,t.input_reactivation_revision::text),
        'effectiveDate',t.input_effective_date,
        'newEffectiveDate',t.input_new_effective_date,
        'deactivationDate',t.input_deactivation_date,
        'reactivationDate',t.input_reactivation_date,
        'referencePage',t.input_reference_page,
        'referencePageSize',t.input_reference_page_size)) || CASE WHEN t.grade_list_provided THEN jsonb_build_object('gradeIds',(SELECT coalesce(jsonb_agg(coalesce(g.submitted_grade_id,g.grade_id::text) ORDER BY g.ordinal),'[]'::jsonb) FROM staffing.position_requested_grade g WHERE (g.instance_id,g.object_id,g.source_id)=(t.instance_id,t.object_id,t.source_id) AND g.is_replacement=false)) ELSE '{}'::jsonb END || CASE WHEN t.classification_provided THEN jsonb_build_object('classification',jsonb_build_object('operationType',t.classification_operation_type,
        'operationReason',t.classification_operation_reason)) ELSE '{}'::jsonb END || CASE WHEN t.changes_provided THEN jsonb_build_object('changes',CASE WHEN t.change_name_state>0 THEN jsonb_build_object('name',CASE WHEN t.change_name_state=2 THEN '' ELSE t.change_name::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_name_en_state>0 THEN jsonb_build_object('nameEn',CASE WHEN t.change_name_en_state=2 THEN '' ELSE t.change_name_en::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_description_state>0 THEN jsonb_build_object('description',CASE WHEN t.change_description_state=2 THEN '' ELSE t.change_description::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_responsibilities_state>0 THEN jsonb_build_object('responsibilities',CASE WHEN t.change_responsibilities_state=2 THEN '' ELSE t.change_responsibilities::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_requirements_state>0 THEN jsonb_build_object('requirements',CASE WHEN t.change_requirements_state=2 THEN '' ELSE t.change_requirements::text END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_family_id_state>0 THEN jsonb_build_object('jobFamilyId',CASE WHEN t.change_job_family_id_state=2 THEN '' ELSE coalesce(t.change_job_family_id_spelling,t.change_job_family_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_function_id_state>0 THEN jsonb_build_object('jobFunctionId',CASE WHEN t.change_job_function_id_state=2 THEN '' ELSE coalesce(t.change_job_function_id_spelling,t.change_job_function_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_department_id_state>0 THEN jsonb_build_object('departmentId',CASE WHEN t.change_department_id_state=2 THEN '' ELSE coalesce(t.change_department_id_spelling,t.change_department_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_job_id_state>0 THEN jsonb_build_object('jobId',CASE WHEN t.change_job_id_state=2 THEN '' ELSE coalesce(t.change_job_id_spelling,t.change_job_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_location_id_state>0 THEN jsonb_build_object('locationId',CASE WHEN t.change_location_id_state=2 THEN '' ELSE coalesce(t.change_location_id_spelling,t.change_location_id::text) END) ELSE '{}'::jsonb END ||
        CASE WHEN t.change_grade_id_state>0 THEN jsonb_build_object('gradeId',CASE WHEN t.change_grade_id_state=2 THEN '' ELSE coalesce(t.change_grade_id_spelling,t.change_grade_id::text) END) ELSE '{}'::jsonb END || CASE WHEN t.grade_replacement_provided THEN jsonb_build_object('gradeIds',(SELECT coalesce(jsonb_agg(coalesce(g.submitted_grade_id,g.grade_id::text) ORDER BY g.ordinal),'[]'::jsonb) FROM staffing.position_requested_grade g WHERE (g.instance_id,g.object_id,g.source_id)=(t.instance_id,t.object_id,t.source_id) AND g.is_replacement=true)) ELSE '{}'::jsonb END) ELSE '{}'::jsonb END) END AS command,
    jsonb_strip_nulls(jsonb_build_object('subjectId',t.operator_subject_id,
        'kind',t.operator_kind,
        'identityEvidence',t.operator_identity_evidence)) || CASE WHEN t.operator_display_name_present THEN jsonb_build_object('displayName',t.operator_display_name) ELSE '{}'::jsonb END || CASE WHEN t.operator_login_present THEN jsonb_build_object('login',t.operator_login) ELSE '{}'::jsonb END AS actor FROM staffing.position_source t;

CREATE VIEW staffing.position_submission_details AS
SELECT f.instance_id, f.object_id, f.source_id,
       CASE WHEN s.submitted_name_en_present THEN
           jsonb_set(f.command, '{Input,nameEn}', coalesce(to_jsonb(s.submitted_name_en), 'null'::jsonb))
       ELSE f.command END AS command,
       f.actor
FROM staffing.position_submission_fields f
JOIN staffing.position_source s USING (instance_id, object_id, source_id);

-- +goose StatementBegin
CREATE FUNCTION staffing.job_revision_fields(doc jsonb)
RETURNS TABLE(
    record_date date,
    record_end date,
    record_type text,
    record_reason text,
    record_reason_label text,
    data_name text,
    data_name_en text,
    data_responsibilities text,
    data_requirements text,
    data_job_family_id uuid,
    data_job_family_id_present boolean,
    data_job_function_id uuid,
    data_job_function_id_present boolean,
    summary_source_version uuid,
    summary_action text,
    summary_recorded_at text,
    summary_subject_id uuid,
    summary_display_name text,
    summary_login text,
    summary_identity_kind text,
    summary_instant timestamptz,
    adopted_family_family_id uuid,
    adopted_family_date date,
    adopted_family_source uuid,
    adopted_family_record_id uuid,
    adopted_family_revision uuid,
    function_function_id uuid,
    function_business_at date,
    function_source_version uuid,
    function_record_id uuid,
    function_revision uuid) LANGUAGE sql STABLE AS $$
    SELECT (CASE WHEN pg_input_is_valid(doc#>>'{date}','date') THEN doc#>>'{date}' END)::date AS record_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{end}','date') THEN doc#>>'{end}' END)::date AS record_end,
        doc#>>'{type}' AS record_type,
        doc#>>'{reason}' AS record_reason,
        doc#>>'{reasonLabel}' AS record_reason_label,
        doc#>>'{data,name}' AS data_name,
        doc#>>'{data,nameEn}' AS data_name_en,
        doc#>>'{data,responsibilities}' AS data_responsibilities,
        doc#>>'{data,requirements}' AS data_requirements,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,jobFamilyId}','uuid') THEN doc#>>'{data,jobFamilyId}' END)::uuid AS data_job_family_id,
        (doc->'data') ? 'jobFamilyId' IS TRUE AS data_job_family_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,jobFunctionId}','uuid') THEN doc#>>'{data,jobFunctionId}' END)::uuid AS data_job_function_id,
        (doc->'data') ? 'jobFunctionId' IS TRUE AS data_job_function_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,sourceVersion}','uuid') THEN doc#>>'{summary,sourceVersion}' END)::uuid AS summary_source_version,
        doc#>>'{summary,action}' AS summary_action,
        doc#>>'{summary,recordedAt}' AS summary_recorded_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,subjectId}','uuid') THEN doc#>>'{summary,subjectId}' END)::uuid AS summary_subject_id,
        doc#>>'{summary,displayName}' AS summary_display_name,
        doc#>>'{summary,login}' AS summary_login,
        doc#>>'{summary,identityKind}' AS summary_identity_kind,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,recordedAt}','timestamptz') THEN doc#>>'{summary,recordedAt}' END)::timestamptz AS summary_instant,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,familyId}','uuid') THEN doc#>>'{adoption,familyId}' END)::uuid AS adopted_family_family_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,date}','date') THEN doc#>>'{adoption,date}' END)::date AS adopted_family_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,source}','uuid') THEN doc#>>'{adoption,source}' END)::uuid AS adopted_family_source,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,recordId}','uuid') THEN doc#>>'{adoption,recordId}' END)::uuid AS adopted_family_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,revision}','uuid') THEN doc#>>'{adoption,revision}' END)::uuid AS adopted_family_revision,
        (CASE WHEN pg_input_is_valid(doc#>>'{functionEvidence,functionId}','uuid') THEN doc#>>'{functionEvidence,functionId}' END)::uuid AS function_function_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{functionEvidence,businessAt}','date') THEN doc#>>'{functionEvidence,businessAt}' END)::date AS function_business_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{functionEvidence,sourceVersion}','uuid') THEN doc#>>'{functionEvidence,sourceVersion}' END)::uuid AS function_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{functionEvidence,recordId}','uuid') THEN doc#>>'{functionEvidence,recordId}' END)::uuid AS function_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{functionEvidence,revision}','uuid') THEN doc#>>'{functionEvidence,revision}' END)::uuid AS function_revision
$$;
-- +goose StatementEnd

ALTER TABLE staffing.job_revision
    ADD COLUMN record_date date,
    ADD COLUMN record_end date,
    ADD COLUMN record_type text,
    ADD COLUMN record_reason text,
    ADD COLUMN record_reason_label text,
    ADD COLUMN data_name text,
    ADD COLUMN data_name_en text,
    ADD COLUMN data_responsibilities text,
    ADD COLUMN data_requirements text,
    ADD COLUMN data_job_family_id uuid,
    ADD COLUMN data_job_family_id_present boolean,
    ADD COLUMN data_job_function_id uuid,
    ADD COLUMN data_job_function_id_present boolean,
    ADD COLUMN summary_source_version uuid,
    ADD COLUMN summary_action text,
    ADD COLUMN summary_recorded_at text,
    ADD COLUMN summary_subject_id uuid,
    ADD COLUMN summary_display_name text,
    ADD COLUMN summary_login text,
    ADD COLUMN summary_identity_kind text,
    ADD COLUMN summary_instant timestamptz,
    ADD COLUMN adopted_family_family_id uuid,
    ADD COLUMN adopted_family_date date,
    ADD COLUMN adopted_family_source uuid,
    ADD COLUMN adopted_family_record_id uuid,
    ADD COLUMN adopted_family_revision uuid,
    ADD COLUMN function_function_id uuid,
    ADD COLUMN function_business_at date,
    ADD COLUMN function_source_version uuid,
    ADD COLUMN function_record_id uuid,
    ADD COLUMN function_revision uuid;

ALTER TABLE staffing.job_revision DISABLE TRIGGER immutable_revision;

UPDATE staffing.job_revision row SET (record_date,record_end,record_type,record_reason,record_reason_label,data_name,data_name_en,data_responsibilities,data_requirements,data_job_family_id,data_job_family_id_present,data_job_function_id,data_job_function_id_present,summary_source_version,summary_action,summary_recorded_at,summary_subject_id,summary_display_name,summary_login,summary_identity_kind,summary_instant,adopted_family_family_id,adopted_family_date,adopted_family_source,adopted_family_record_id,adopted_family_revision,function_function_id,function_business_at,function_source_version,function_record_id,function_revision)=(SELECT * FROM staffing.job_revision_fields(row.fact));

ALTER TABLE staffing.job_revision ENABLE TRIGGER immutable_revision;

CREATE VIEW staffing.job_record_details AS
SELECT t.instance_id,t.object_id,t.record_id,t.revision,jsonb_build_object('id',t.record_id,
        'revision',t.revision,
        'date',t.record_date,
        'end',coalesce(t.record_end::text,''),
        'type',t.record_type,
        'reason',t.record_reason,
        'reasonLabel',t.record_reason_label,
        'summary',jsonb_build_object('sourceVersion',coalesce(t.summary_source_version::text,''),
        'action',t.summary_action,
        'recordedAt',t.summary_recorded_at,
        'subjectId',coalesce(t.summary_subject_id::text,''),
        'displayName',t.summary_display_name,
        'login',t.summary_login,
        'identityKind',t.summary_identity_kind),
        'adoption',jsonb_build_object('familyId',coalesce(t.adopted_family_family_id::text,''),
        'date',coalesce(t.adopted_family_date::text,''),
        'source',coalesce(t.adopted_family_source::text,''),
        'recordId',coalesce(t.adopted_family_record_id::text,''),
        'revision',coalesce(t.adopted_family_revision::text,'')),
        'data',jsonb_strip_nulls(jsonb_build_object('name',t.data_name,
        'nameEn',t.data_name_en,
        'responsibilities',t.data_responsibilities,
        'requirements',t.data_requirements,
        'jobFamilyId',CASE WHEN t.data_job_family_id_present THEN coalesce(t.data_job_family_id::text,'') END,
        'jobFunctionId',CASE WHEN t.data_job_function_id_present THEN coalesce(t.data_job_function_id::text,'') END))) || CASE WHEN t.function_source_version IS NOT NULL THEN jsonb_build_object('functionEvidence',jsonb_strip_nulls(jsonb_build_object('functionId',t.function_function_id,
        'businessAt',t.function_business_at,
        'sourceVersion',t.function_source_version,
        'recordId',t.function_record_id,
        'revision',t.function_revision))) ELSE '{}'::jsonb END AS record_value FROM staffing.job_revision t;

CREATE TABLE staffing.job_source_member (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
    ordinal integer NOT NULL CHECK(ordinal>0), record_id uuid NOT NULL, revision uuid NOT NULL,
    legacy_function_source uuid, legacy_function_record uuid, legacy_function_revision uuid,
    PRIMARY KEY(instance_id,object_id,source_id,record_id), UNIQUE(instance_id,object_id,source_id,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.job_source(instance_id,object_id,source_id),
    FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.job_revision(instance_id,object_id,record_id,revision) DEFERRABLE INITIALLY DEFERRED
);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_source s WHERE s.timeline_recorded AND
        (jsonb_typeof(s.snapshot->'records') IS DISTINCT FROM 'array' OR EXISTS (
            SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.snapshot->'records')='array' THEN s.snapshot->'records' ELSE '[]'::jsonb END) m
            LEFT JOIN staffing.job_revision r ON (r.instance_id,r.object_id)=(s.instance_id,s.object_id)
                AND r.record_id::text=m->>'id' AND r.revision::text=m->>'revision'
            GROUP BY m->>'id' HAVING count(*)<>1 OR count(r.record_id)<>1));
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_source.snapshot.records=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.job_source_member
SELECT s.instance_id,s.object_id,s.source_id,g.ordinal::integer,r.record_id,r.revision,
    CASE WHEN NOT ((g.value->'functionEvidence') ? 'functionId') AND g.value->'functionEvidence' IS DISTINCT FROM r.fact->'functionEvidence' THEN (CASE WHEN pg_input_is_valid(g.value#>>'{functionEvidence,sourceVersion}','uuid') THEN g.value#>>'{functionEvidence,sourceVersion}' END)::uuid END,
    CASE WHEN NOT ((g.value->'functionEvidence') ? 'functionId') AND g.value->'functionEvidence' IS DISTINCT FROM r.fact->'functionEvidence' THEN (CASE WHEN pg_input_is_valid(g.value#>>'{functionEvidence,recordId}','uuid') THEN g.value#>>'{functionEvidence,recordId}' END)::uuid END,
    CASE WHEN NOT ((g.value->'functionEvidence') ? 'functionId') AND g.value->'functionEvidence' IS DISTINCT FROM r.fact->'functionEvidence' THEN (CASE WHEN pg_input_is_valid(g.value#>>'{functionEvidence,revision}','uuid') THEN g.value#>>'{functionEvidence,revision}' END)::uuid END
FROM staffing.job_source s CROSS JOIN LATERAL jsonb_array_elements(s.snapshot->'records') WITH ORDINALITY g(value,ordinal)
JOIN staffing.job_revision r ON (r.instance_id,r.object_id)=(s.instance_id,s.object_id)
    AND (r.record_id,r.revision)=((g.value->>'id')::uuid,(g.value->>'revision')::uuid);

CREATE VIEW staffing.job_publication AS
SELECT s.instance_id,s.object_id,s.source_id,
    CASE WHEN s.timeline_recorded THEN jsonb_build_object('kind','job','id',s.object_id,'enterprise',h.enterprise_id,'code',h.code,
        'source',s.source_id,'number',s.source_no,'records',(SELECT coalesce(jsonb_agg(r.record_value || CASE WHEN m.legacy_function_source IS NOT NULL THEN jsonb_build_object('functionEvidence',jsonb_build_object('sourceVersion',m.legacy_function_source,
        'recordId',m.legacy_function_record,
        'revision',m.legacy_function_revision)) ELSE '{}'::jsonb END ORDER BY m.ordinal),'[]'::jsonb)
        FROM staffing.job_source_member m JOIN staffing.job_record_details r USING(instance_id,object_id,record_id,revision)
        WHERE (m.instance_id,m.object_id,m.source_id)=(s.instance_id,s.object_id,s.source_id))) ELSE '{}'::jsonb END AS publication
FROM staffing.job_source s JOIN staffing.job h ON (h.instance_id,h.id)=(s.instance_id,s.object_id);

ALTER TABLE staffing.job_read ADD COLUMN revision uuid;

UPDATE staffing.job_read t SET revision=m.revision FROM staffing.job_source_member m
WHERE (m.instance_id,m.object_id,m.source_id,m.record_id)=(t.instance_id,t.object_id,t.source_id,t.record_id);

ALTER TABLE staffing.job_read ADD COLUMN legacy_function_source uuid, ADD COLUMN legacy_function_record uuid, ADD COLUMN legacy_function_revision uuid;

UPDATE staffing.job_read t SET (legacy_function_source,legacy_function_record,legacy_function_revision)=((CASE WHEN pg_input_is_valid(t.fact#>>'{functionEvidence,sourceVersion}','uuid') THEN t.fact#>>'{functionEvidence,sourceVersion}' END)::uuid,(CASE WHEN pg_input_is_valid(t.fact#>>'{functionEvidence,recordId}','uuid') THEN t.fact#>>'{functionEvidence,recordId}' END)::uuid,(CASE WHEN pg_input_is_valid(t.fact#>>'{functionEvidence,revision}','uuid') THEN t.fact#>>'{functionEvidence,revision}' END)::uuid)
FROM staffing.job_revision r WHERE (r.instance_id,r.object_id,r.record_id,r.revision)=(t.instance_id,t.object_id,t.record_id,t.revision)
    AND t.fact ? 'functionEvidence' AND NOT ((t.fact->'functionEvidence') ? 'functionId')
    AND t.fact->'functionEvidence' IS DISTINCT FROM r.fact->'functionEvidence';

CREATE VIEW staffing.job_current_record AS
SELECT t.instance_id,t.enterprise_id,t.object_id,t.source_id,t.record_id,t.start_date,t.end_date,t.active,t.revision,
    r.record_value || CASE WHEN t.legacy_function_source IS NOT NULL THEN jsonb_build_object('functionEvidence',jsonb_build_object('sourceVersion',t.legacy_function_source,
        'recordId',t.legacy_function_record,
        'revision',t.legacy_function_revision)) ELSE '{}'::jsonb END AS record_value
FROM staffing.job_read t JOIN staffing.job_record_details r USING(instance_id,object_id,record_id,revision);

-- +goose StatementBegin
CREATE FUNCTION staffing.position_revision_fields(doc jsonb)
RETURNS TABLE(
    record_date date,
    record_end date,
    record_type text,
    record_reason text,
    record_reason_label text,
    data_name text,
    data_name_en text,
    data_department_id uuid,
    data_department_id_present boolean,
    data_job_id uuid,
    data_job_id_present boolean,
    data_location_id uuid,
    data_location_id_present boolean,
    data_grade_id uuid,
    data_grade_id_present boolean,
    summary_source_version uuid,
    summary_action text,
    summary_recorded_at text,
    summary_subject_id uuid,
    summary_display_name text,
    summary_login text,
    summary_identity_kind text,
    summary_instant timestamptz,
    adopted_family_family_id uuid,
    adopted_family_date date,
    adopted_family_source uuid,
    adopted_family_record_id uuid,
    adopted_family_revision uuid,
    adopted_department_name text,
    adopted_department_business_at date,
    adopted_department_source_version uuid,
    adopted_department_record_id uuid,
    adopted_department_revision uuid,
    adopted_job_name text,
    adopted_job_business_at date,
    adopted_job_source_version uuid,
    adopted_job_record_id uuid,
    adopted_job_revision uuid,
    adopted_location_name text,
    adopted_location_business_at date,
    adopted_location_source_version uuid,
    adopted_location_record_id uuid,
    adopted_location_revision uuid,
    adopted_grade_name text,
    adopted_grade_business_at date,
    adopted_grade_source_version uuid,
    adopted_grade_record_id uuid,
    adopted_grade_revision uuid) LANGUAGE sql STABLE AS $$
    SELECT (CASE WHEN pg_input_is_valid(doc#>>'{date}','date') THEN doc#>>'{date}' END)::date AS record_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{end}','date') THEN doc#>>'{end}' END)::date AS record_end,
        doc#>>'{type}' AS record_type,
        doc#>>'{reason}' AS record_reason,
        doc#>>'{reasonLabel}' AS record_reason_label,
        doc#>>'{data,name}' AS data_name,
        doc#>>'{data,nameEn}' AS data_name_en,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,departmentId}','uuid') THEN doc#>>'{data,departmentId}' END)::uuid AS data_department_id,
        (doc->'data') ? 'departmentId' IS TRUE AS data_department_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,jobId}','uuid') THEN doc#>>'{data,jobId}' END)::uuid AS data_job_id,
        (doc->'data') ? 'jobId' IS TRUE AS data_job_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,locationId}','uuid') THEN doc#>>'{data,locationId}' END)::uuid AS data_location_id,
        (doc->'data') ? 'locationId' IS TRUE AS data_location_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{data,gradeId}','uuid') THEN doc#>>'{data,gradeId}' END)::uuid AS data_grade_id,
        (doc->'data') ? 'gradeId' IS TRUE AS data_grade_id_present,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,sourceVersion}','uuid') THEN doc#>>'{summary,sourceVersion}' END)::uuid AS summary_source_version,
        doc#>>'{summary,action}' AS summary_action,
        doc#>>'{summary,recordedAt}' AS summary_recorded_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,subjectId}','uuid') THEN doc#>>'{summary,subjectId}' END)::uuid AS summary_subject_id,
        doc#>>'{summary,displayName}' AS summary_display_name,
        doc#>>'{summary,login}' AS summary_login,
        doc#>>'{summary,identityKind}' AS summary_identity_kind,
        (CASE WHEN pg_input_is_valid(doc#>>'{summary,recordedAt}','timestamptz') THEN doc#>>'{summary,recordedAt}' END)::timestamptz AS summary_instant,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,familyId}','uuid') THEN doc#>>'{adoption,familyId}' END)::uuid AS adopted_family_family_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,date}','date') THEN doc#>>'{adoption,date}' END)::date AS adopted_family_date,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,source}','uuid') THEN doc#>>'{adoption,source}' END)::uuid AS adopted_family_source,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,recordId}','uuid') THEN doc#>>'{adoption,recordId}' END)::uuid AS adopted_family_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{adoption,revision}','uuid') THEN doc#>>'{adoption,revision}' END)::uuid AS adopted_family_revision,
        doc#>>'{positionRefs,departmentId,name}' AS adopted_department_name,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,departmentId,businessAt}','date') THEN doc#>>'{positionRefs,departmentId,businessAt}' END)::date AS adopted_department_business_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,departmentId,sourceVersion}','uuid') THEN doc#>>'{positionRefs,departmentId,sourceVersion}' END)::uuid AS adopted_department_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,departmentId,recordId}','uuid') THEN doc#>>'{positionRefs,departmentId,recordId}' END)::uuid AS adopted_department_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,departmentId,revision}','uuid') THEN doc#>>'{positionRefs,departmentId,revision}' END)::uuid AS adopted_department_revision,
        doc#>>'{positionRefs,jobId,name}' AS adopted_job_name,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,jobId,businessAt}','date') THEN doc#>>'{positionRefs,jobId,businessAt}' END)::date AS adopted_job_business_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,jobId,sourceVersion}','uuid') THEN doc#>>'{positionRefs,jobId,sourceVersion}' END)::uuid AS adopted_job_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,jobId,recordId}','uuid') THEN doc#>>'{positionRefs,jobId,recordId}' END)::uuid AS adopted_job_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,jobId,revision}','uuid') THEN doc#>>'{positionRefs,jobId,revision}' END)::uuid AS adopted_job_revision,
        doc#>>'{positionRefs,locationId,name}' AS adopted_location_name,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,locationId,businessAt}','date') THEN doc#>>'{positionRefs,locationId,businessAt}' END)::date AS adopted_location_business_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,locationId,sourceVersion}','uuid') THEN doc#>>'{positionRefs,locationId,sourceVersion}' END)::uuid AS adopted_location_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,locationId,recordId}','uuid') THEN doc#>>'{positionRefs,locationId,recordId}' END)::uuid AS adopted_location_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,locationId,revision}','uuid') THEN doc#>>'{positionRefs,locationId,revision}' END)::uuid AS adopted_location_revision,
        doc#>>'{positionRefs,gradeId,name}' AS adopted_grade_name,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,gradeId,businessAt}','date') THEN doc#>>'{positionRefs,gradeId,businessAt}' END)::date AS adopted_grade_business_at,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,gradeId,sourceVersion}','uuid') THEN doc#>>'{positionRefs,gradeId,sourceVersion}' END)::uuid AS adopted_grade_source_version,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,gradeId,recordId}','uuid') THEN doc#>>'{positionRefs,gradeId,recordId}' END)::uuid AS adopted_grade_record_id,
        (CASE WHEN pg_input_is_valid(doc#>>'{positionRefs,gradeId,revision}','uuid') THEN doc#>>'{positionRefs,gradeId,revision}' END)::uuid AS adopted_grade_revision
$$;
-- +goose StatementEnd

ALTER TABLE staffing.position_revision
    ADD COLUMN record_date date,
    ADD COLUMN record_end date,
    ADD COLUMN record_type text,
    ADD COLUMN record_reason text,
    ADD COLUMN record_reason_label text,
    ADD COLUMN data_name text,
    ADD COLUMN data_name_en text,
    ADD COLUMN data_department_id uuid,
    ADD COLUMN data_department_id_present boolean,
    ADD COLUMN data_job_id uuid,
    ADD COLUMN data_job_id_present boolean,
    ADD COLUMN data_location_id uuid,
    ADD COLUMN data_location_id_present boolean,
    ADD COLUMN data_grade_id uuid,
    ADD COLUMN data_grade_id_present boolean,
    ADD COLUMN summary_source_version uuid,
    ADD COLUMN summary_action text,
    ADD COLUMN summary_recorded_at text,
    ADD COLUMN summary_subject_id uuid,
    ADD COLUMN summary_display_name text,
    ADD COLUMN summary_login text,
    ADD COLUMN summary_identity_kind text,
    ADD COLUMN summary_instant timestamptz,
    ADD COLUMN adopted_family_family_id uuid,
    ADD COLUMN adopted_family_date date,
    ADD COLUMN adopted_family_source uuid,
    ADD COLUMN adopted_family_record_id uuid,
    ADD COLUMN adopted_family_revision uuid,
    ADD COLUMN adopted_department_name text,
    ADD COLUMN adopted_department_business_at date,
    ADD COLUMN adopted_department_source_version uuid,
    ADD COLUMN adopted_department_record_id uuid,
    ADD COLUMN adopted_department_revision uuid,
    ADD COLUMN adopted_job_name text,
    ADD COLUMN adopted_job_business_at date,
    ADD COLUMN adopted_job_source_version uuid,
    ADD COLUMN adopted_job_record_id uuid,
    ADD COLUMN adopted_job_revision uuid,
    ADD COLUMN adopted_location_name text,
    ADD COLUMN adopted_location_business_at date,
    ADD COLUMN adopted_location_source_version uuid,
    ADD COLUMN adopted_location_record_id uuid,
    ADD COLUMN adopted_location_revision uuid,
    ADD COLUMN adopted_grade_name text,
    ADD COLUMN adopted_grade_business_at date,
    ADD COLUMN adopted_grade_source_version uuid,
    ADD COLUMN adopted_grade_record_id uuid,
    ADD COLUMN adopted_grade_revision uuid;

ALTER TABLE staffing.position_revision DISABLE TRIGGER immutable_revision;

UPDATE staffing.position_revision row SET (record_date,record_end,record_type,record_reason,record_reason_label,data_name,data_name_en,data_department_id,data_department_id_present,data_job_id,data_job_id_present,data_location_id,data_location_id_present,data_grade_id,data_grade_id_present,summary_source_version,summary_action,summary_recorded_at,summary_subject_id,summary_display_name,summary_login,summary_identity_kind,summary_instant,adopted_family_family_id,adopted_family_date,adopted_family_source,adopted_family_record_id,adopted_family_revision,adopted_department_name,adopted_department_business_at,adopted_department_source_version,adopted_department_record_id,adopted_department_revision,adopted_job_name,adopted_job_business_at,adopted_job_source_version,adopted_job_record_id,adopted_job_revision,adopted_location_name,adopted_location_business_at,adopted_location_source_version,adopted_location_record_id,adopted_location_revision,adopted_grade_name,adopted_grade_business_at,adopted_grade_source_version,adopted_grade_record_id,adopted_grade_revision)=(SELECT * FROM staffing.position_revision_fields(row.fact));

ALTER TABLE staffing.position_revision ENABLE TRIGGER immutable_revision;

CREATE VIEW staffing.position_record_details AS
SELECT t.instance_id,t.object_id,t.record_id,t.revision,jsonb_build_object('id',t.record_id,
        'revision',t.revision,
        'date',t.record_date,
        'end',coalesce(t.record_end::text,''),
        'type',t.record_type,
        'reason',t.record_reason,
        'reasonLabel',t.record_reason_label,
        'summary',jsonb_build_object('sourceVersion',coalesce(t.summary_source_version::text,''),
        'action',t.summary_action,
        'recordedAt',t.summary_recorded_at,
        'subjectId',coalesce(t.summary_subject_id::text,''),
        'displayName',t.summary_display_name,
        'login',t.summary_login,
        'identityKind',t.summary_identity_kind),
        'adoption',jsonb_build_object('familyId',coalesce(t.adopted_family_family_id::text,''),
        'date',coalesce(t.adopted_family_date::text,''),
        'source',coalesce(t.adopted_family_source::text,''),
        'recordId',coalesce(t.adopted_family_record_id::text,''),
        'revision',coalesce(t.adopted_family_revision::text,'')),
        'data',jsonb_strip_nulls(jsonb_build_object('name',t.data_name,
        'nameEn',t.data_name_en,
        'departmentId',CASE WHEN t.data_department_id_present THEN coalesce(t.data_department_id::text,'') END,
        'jobId',CASE WHEN t.data_job_id_present THEN coalesce(t.data_job_id::text,'') END,
        'locationId',CASE WHEN t.data_location_id_present THEN coalesce(t.data_location_id::text,'') END,
        'gradeId',CASE WHEN t.data_grade_id_present THEN coalesce(t.data_grade_id::text,'') END))) || CASE WHEN t.adopted_department_source_version IS NOT NULL OR t.adopted_job_source_version IS NOT NULL OR t.adopted_location_source_version IS NOT NULL OR t.adopted_grade_source_version IS NOT NULL THEN jsonb_build_object('positionRefs',jsonb_strip_nulls(jsonb_build_object('departmentId',CASE WHEN t.adopted_department_source_version IS NOT NULL THEN jsonb_build_object('name',t.adopted_department_name,
        'businessAt',t.adopted_department_business_at,
        'sourceVersion',t.adopted_department_source_version,
        'recordId',t.adopted_department_record_id,
        'revision',t.adopted_department_revision) END,
        'jobId',CASE WHEN t.adopted_job_source_version IS NOT NULL THEN jsonb_build_object('name',t.adopted_job_name,
        'businessAt',t.adopted_job_business_at,
        'sourceVersion',t.adopted_job_source_version,
        'recordId',t.adopted_job_record_id,
        'revision',t.adopted_job_revision) END,
        'locationId',CASE WHEN t.adopted_location_source_version IS NOT NULL THEN jsonb_build_object('name',t.adopted_location_name,
        'businessAt',t.adopted_location_business_at,
        'sourceVersion',t.adopted_location_source_version,
        'recordId',t.adopted_location_record_id,
        'revision',t.adopted_location_revision) END,
        'gradeId',CASE WHEN t.adopted_grade_source_version IS NOT NULL THEN jsonb_build_object('name',t.adopted_grade_name,
        'businessAt',t.adopted_grade_business_at,
        'sourceVersion',t.adopted_grade_source_version,
        'recordId',t.adopted_grade_record_id,
        'revision',t.adopted_grade_revision) END))) ELSE '{}'::jsonb END AS record_value FROM staffing.position_revision t;

CREATE TABLE staffing.position_source_member (
    instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
    ordinal integer NOT NULL CHECK(ordinal>0), record_id uuid NOT NULL, revision uuid NOT NULL,
    PRIMARY KEY(instance_id,object_id,source_id,record_id), UNIQUE(instance_id,object_id,source_id,ordinal),
    FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.position_source(instance_id,object_id,source_id),
    FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.position_revision(instance_id,object_id,record_id,revision) DEFERRABLE INITIALLY DEFERRED
);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_source s WHERE s.timeline_recorded AND
        (jsonb_typeof(s.snapshot->'records') IS DISTINCT FROM 'array' OR EXISTS (
            SELECT FROM jsonb_array_elements(CASE WHEN jsonb_typeof(s.snapshot->'records')='array' THEN s.snapshot->'records' ELSE '[]'::jsonb END) m
            LEFT JOIN staffing.position_revision r ON (r.instance_id,r.object_id)=(s.instance_id,s.object_id)
                AND r.record_id::text=m->>'id' AND r.revision::text=m->>'revision'
            GROUP BY m->>'id' HAVING count(*)<>1 OR count(r.record_id)<>1));
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_source.snapshot.records=%',n; END IF;
END $$;
-- +goose StatementEnd

INSERT INTO staffing.position_source_member
SELECT s.instance_id,s.object_id,s.source_id,g.ordinal::integer,r.record_id,r.revision
FROM staffing.position_source s CROSS JOIN LATERAL jsonb_array_elements(s.snapshot->'records') WITH ORDINALITY g(value,ordinal)
JOIN staffing.position_revision r ON (r.instance_id,r.object_id)=(s.instance_id,s.object_id)
    AND (r.record_id,r.revision)=((g.value->>'id')::uuid,(g.value->>'revision')::uuid);

CREATE VIEW staffing.position_publication AS
SELECT s.instance_id,s.object_id,s.source_id,
    CASE WHEN s.timeline_recorded THEN jsonb_build_object('kind','position','id',s.object_id,'enterprise',h.enterprise_id,'code',h.code,
        'source',s.source_id,'number',s.source_no,'records',(SELECT coalesce(jsonb_agg(r.record_value ORDER BY m.ordinal),'[]'::jsonb)
        FROM staffing.position_source_member m JOIN staffing.position_record_details r USING(instance_id,object_id,record_id,revision)
        WHERE (m.instance_id,m.object_id,m.source_id)=(s.instance_id,s.object_id,s.source_id))) ELSE '{}'::jsonb END AS publication
FROM staffing.position_source s JOIN staffing.position h ON (h.instance_id,h.id)=(s.instance_id,s.object_id);

ALTER TABLE staffing.position_read ADD COLUMN revision uuid;

UPDATE staffing.position_read t SET revision=m.revision FROM staffing.position_source_member m
WHERE (m.instance_id,m.object_id,m.source_id,m.record_id)=(t.instance_id,t.object_id,t.source_id,t.record_id);

CREATE VIEW staffing.position_current_record AS
SELECT t.instance_id,t.enterprise_id,t.object_id,t.source_id,t.record_id,t.start_date,t.end_date,t.active,t.revision,
    r.record_value AS record_value
FROM staffing.position_read t JOIN staffing.position_record_details r USING(instance_id,object_id,record_id,revision);

-- +goose StatementBegin
CREATE FUNCTION pg_temp.staffing_differences(old_value jsonb,new_value jsonb,field text)
RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE k text; i integer;
BEGIN
    IF old_value IS NOT DISTINCT FROM new_value THEN RETURN; END IF;
    IF jsonb_typeof(old_value)='object' AND jsonb_typeof(new_value)='object' THEN
        FOR k IN SELECT jsonb_object_keys(old_value||new_value) LOOP
            RETURN QUERY SELECT * FROM pg_temp.staffing_differences(old_value->k,new_value->k,field||'.'||k);
        END LOOP;
    ELSIF jsonb_typeof(old_value)='array' AND jsonb_typeof(new_value)='array' THEN
        FOR i IN 0..greatest(jsonb_array_length(old_value),jsonb_array_length(new_value))-1 LOOP
            RETURN QUERY SELECT * FROM pg_temp.staffing_differences(old_value->i,new_value->i,format('%s[%s]',field,i+1));
        END LOOP;
    ELSE RETURN NEXT field;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (
    SELECT field,count(*) AS n FROM (
        SELECT d.field FROM (
                SELECT t.query AS old_value,v.criteria AS new_value FROM staffing.job_selection t JOIN staffing.job_selection_criteria v USING(instance_id,session_id,id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_selection.query') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.result AS old_value,v.receipt AS new_value FROM staffing.job_terminal t JOIN staffing.job_receipt v USING(instance_id,subject_id,submission_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_terminal.result') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.event AS old_value,v.published_event AS new_value FROM staffing.job_outbox t JOIN staffing.job_publication_event v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_outbox.event') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.query AS old_value,v.criteria AS new_value FROM staffing.position_selection t JOIN staffing.position_selection_criteria v USING(instance_id,session_id,id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_selection.query') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.result AS old_value,v.receipt AS new_value FROM staffing.position_terminal t JOIN staffing.position_receipt v USING(instance_id,subject_id,submission_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_terminal.result') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.event AS old_value,v.published_event AS new_value FROM staffing.position_outbox t JOIN staffing.position_publication_event v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_outbox.event') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.operation AS old_value,v.command AS new_value FROM staffing.job_source t JOIN staffing.job_submission_details v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_source.operation') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.operator AS old_value,v.actor AS new_value FROM staffing.job_source t JOIN staffing.job_submission_details v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_source.operator') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.operation AS old_value,v.command AS new_value FROM staffing.position_source t JOIN staffing.position_submission_details v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_source.operation') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.operator AS old_value,v.actor AS new_value FROM staffing.position_source t JOIN staffing.position_submission_details v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_source.operator') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.fact AS old_value,v.record_value AS new_value FROM staffing.job_revision t JOIN staffing.job_record_details v USING(instance_id,object_id,record_id,revision)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_revision.fact') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT s.snapshot AS old_value,v.publication AS new_value FROM staffing.job_source s LEFT JOIN staffing.job_publication v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_source.snapshot') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT h.head AS old_value,v.publication AS new_value FROM staffing.job h LEFT JOIN staffing.job_publication v ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job.head') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.fact AS old_value,c.record_value AS new_value FROM staffing.job_read t LEFT JOIN staffing.job_current_record c USING(instance_id,object_id,source_id,record_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.job_read.fact') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.fact AS old_value,v.record_value AS new_value FROM staffing.position_revision t JOIN staffing.position_record_details v USING(instance_id,object_id,record_id,revision)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_revision.fact') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT s.snapshot AS old_value,v.publication AS new_value FROM staffing.position_source s LEFT JOIN staffing.position_publication v USING(instance_id,object_id,source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_source.snapshot') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT h.head AS old_value,v.publication AS new_value FROM staffing.position h LEFT JOIN staffing.position_publication v ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position.head') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
        UNION ALL
        SELECT d.field FROM (
                SELECT t.fact AS old_value,c.record_value AS new_value FROM staffing.position_read t LEFT JOIN staffing.position_current_record c USING(instance_id,object_id,source_id,record_id)) row
            CROSS JOIN LATERAL pg_temp.staffing_differences(row.old_value,row.new_value,'staffing.position_read.fact') d(field)
            WHERE row.old_value IS DISTINCT FROM row.new_value
    ) mismatch GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing publication mismatch (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

DROP FUNCTION pg_temp.staffing_differences(jsonb,jsonb,text);

-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (
        SELECT 'staffing.job_revision.fact.date' AS field,count(*) AS n FROM (SELECT FROM staffing.job_revision WHERE record_date IS NULL OR record_end<=record_date) invalid
        UNION ALL
        SELECT 'staffing.job_revision.fact.type' AS field,count(*) AS n FROM (SELECT FROM staffing.job_revision WHERE record_type IS NULL OR record_type NOT IN ('CREATE','CHANGE','DEACTIVATE','REACTIVATE')) invalid
        UNION ALL
        SELECT 'staffing.job_revision.fact.reason' AS field,count(*) AS n FROM (SELECT FROM staffing.job_revision WHERE record_reason IS NULL) invalid
        UNION ALL
        SELECT 'staffing.job_revision.fact.summary.recordedAt' AS field,count(*) AS n FROM (SELECT FROM staffing.job_revision WHERE nullif(summary_recorded_at,'') IS NOT NULL AND summary_instant IS NULL) invalid
        UNION ALL
        SELECT 'staffing.job_read.fact' AS field,count(*) AS n FROM (SELECT FROM staffing.job_read d LEFT JOIN staffing.job_revision r USING(instance_id,object_id,record_id,revision) WHERE d.revision IS NULL OR d.start_date IS DISTINCT FROM r.record_date OR d.end_date IS DISTINCT FROM r.record_end OR d.active IS DISTINCT FROM (r.record_type<>'DEACTIVATE')) invalid
        UNION ALL
        SELECT 'staffing.job.head' AS field,count(*) AS n FROM (SELECT FROM staffing.job h JOIN staffing.job_source s ON (s.instance_id,s.object_id,s.source_id)=(h.instance_id,h.id,h.source_id) WHERE s.source_no<>h.source_no OR (s.timeline_recorded AND h.first_date::text IS DISTINCT FROM s.snapshot#>>'{records,0,date}')) invalid
        UNION ALL
        SELECT 'staffing.job_terminal.result.outcome' AS field,count(*) AS n FROM (SELECT FROM staffing.job_terminal WHERE outcome IS NULL OR outcome NOT IN ('accepted','rejected','no_change','not_applied')) invalid
        UNION ALL
        SELECT 'staffing.job_terminal.result.failure' AS field,count(*) AS n FROM (SELECT FROM staffing.job_terminal WHERE (outcome='rejected' AND num_nonnulls(failure_code,failure_message,failure_status)<>3) OR (outcome<>'rejected' AND num_nonnulls(failure_code,failure_message,failure_status,failure_field)>0)) invalid
        UNION ALL
        SELECT 'staffing.job_read.fact.data.jobFamilyId' AS field,count(*) AS n FROM (SELECT FROM staffing.job_read d JOIN staffing.job_revision r USING(instance_id,object_id,record_id,revision) WHERE d.family_id IS DISTINCT FROM r.data_job_family_id) invalid
        UNION ALL
        SELECT 'staffing.job_source.snapshot.records.functionEvidence' AS field,count(*) AS n FROM (SELECT FROM staffing.job_source_member d WHERE num_nonnulls(d.legacy_function_source,d.legacy_function_record,d.legacy_function_revision)>0 AND NOT EXISTS(SELECT FROM staffing.job_function_legacy l WHERE (l.instance_id,l.object_id,l.source_id,l.record_id,l.revision)=(d.instance_id,d.object_id,d.legacy_function_source,d.legacy_function_record,d.legacy_function_revision))) invalid
        UNION ALL
        SELECT 'staffing.job_read.fact.functionEvidence' AS field,count(*) AS n FROM (SELECT FROM staffing.job_read d WHERE num_nonnulls(d.legacy_function_source,d.legacy_function_record,d.legacy_function_revision)>0 AND NOT EXISTS(SELECT FROM staffing.job_function_legacy l WHERE (l.instance_id,l.object_id,l.source_id,l.record_id,l.revision)=(d.instance_id,d.object_id,d.legacy_function_source,d.legacy_function_record,d.legacy_function_revision))) invalid
    ) invalid WHERE n>0;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'invalid staffing fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.job_source_member FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.job_requested_grade FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

-- +goose StatementBegin
CREATE FUNCTION staffing.job_publication_seal() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    PERFORM FROM staffing.job_source WHERE (instance_id,object_id,source_id)=(NEW.instance_id,NEW.object_id,NEW.source_id) FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown job publication'; END IF;
    IF TG_TABLE_NAME<>'job_outbox' AND EXISTS (SELECT FROM staffing.job_outbox e
        WHERE (e.instance_id,e.object_id,e.source_id)=(NEW.instance_id,NEW.object_id,NEW.source_id)) THEN
        RAISE EXCEPTION 'job publication already sealed';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.job_source_member FOR EACH ROW EXECUTE FUNCTION staffing.job_publication_seal();

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.job_requested_grade FOR EACH ROW EXECUTE FUNCTION staffing.job_publication_seal();

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.job_outbox FOR EACH ROW EXECUTE FUNCTION staffing.job_publication_seal();

ALTER TABLE staffing.job_source_member
    ADD CONSTRAINT job_source_member_legacy_complete CHECK(num_nonnulls(legacy_function_source,legacy_function_record,legacy_function_revision) IN (0,3)),
    ADD FOREIGN KEY (instance_id,object_id,legacy_function_source,legacy_function_record,legacy_function_revision)
    REFERENCES staffing.job_function_legacy(instance_id,object_id,source_id,record_id,revision);

ALTER TABLE staffing.job_read
    ADD CONSTRAINT job_read_legacy_complete CHECK(num_nonnulls(legacy_function_source,legacy_function_record,legacy_function_revision) IN (0,3)),
    ADD FOREIGN KEY (instance_id,object_id,legacy_function_source,legacy_function_record,legacy_function_revision)
    REFERENCES staffing.job_function_legacy(instance_id,object_id,source_id,record_id,revision);

ALTER TABLE staffing.job_revision
    ALTER COLUMN record_date SET NOT NULL, ALTER COLUMN record_type SET NOT NULL, ALTER COLUMN record_reason SET NOT NULL,
    ADD CHECK(record_end IS NULL OR record_end>record_date), DROP COLUMN fact;
ALTER TABLE staffing.job_read ALTER COLUMN revision SET NOT NULL,
    ADD FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.job_revision(instance_id,object_id,record_id,revision),
    DROP COLUMN fact;
ALTER TABLE staffing.job_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator;
ALTER TABLE staffing.job DROP COLUMN head;
ALTER TABLE staffing.job_terminal ALTER COLUMN outcome SET NOT NULL,
    ADD CHECK(outcome IN ('accepted','rejected','no_change','not_applied')),
    ADD CHECK((outcome='rejected' AND failure_code IS NOT NULL AND failure_message IS NOT NULL AND failure_status IS NOT NULL)
        OR (outcome<>'rejected' AND failure_code IS NULL AND failure_message IS NULL AND failure_status IS NULL AND failure_field IS NULL)),
    DROP COLUMN result;
ALTER TABLE staffing.job_outbox DROP COLUMN event;
ALTER TABLE staffing.job_selection DROP COLUMN query;
GRANT SELECT,INSERT ON staffing.job_source_member, staffing.job_requested_grade TO chnhcm_app;
GRANT SELECT ON staffing.job_record_details,staffing.job_publication,staffing.job_current_record,staffing.job_receipt,
    staffing.job_selection_criteria,staffing.job_publication_event,staffing.job_submission_details TO chnhcm_app;

-- A requested change can be absent, explicitly null, empty, or assigned.
ALTER TABLE staffing.job_source
    ALTER COLUMN change_name_state SET NOT NULL,
    ADD CHECK((change_name_state IN (0,1) AND change_name IS NULL) OR (change_name_state=2 AND change_name='') OR (change_name_state=3 AND change_name IS NOT NULL)),
    ALTER COLUMN change_name_en_state SET NOT NULL,
    ADD CHECK((change_name_en_state IN (0,1) AND change_name_en IS NULL) OR (change_name_en_state=2 AND change_name_en='') OR (change_name_en_state=3 AND change_name_en IS NOT NULL)),
    ALTER COLUMN change_description_state SET NOT NULL,
    ADD CHECK((change_description_state IN (0,1) AND change_description IS NULL) OR (change_description_state=2 AND change_description='') OR (change_description_state=3 AND change_description IS NOT NULL)),
    ALTER COLUMN change_responsibilities_state SET NOT NULL,
    ADD CHECK((change_responsibilities_state IN (0,1) AND change_responsibilities IS NULL) OR (change_responsibilities_state=2 AND change_responsibilities='') OR (change_responsibilities_state=3 AND change_responsibilities IS NOT NULL)),
    ALTER COLUMN change_requirements_state SET NOT NULL,
    ADD CHECK((change_requirements_state IN (0,1) AND change_requirements IS NULL) OR (change_requirements_state=2 AND change_requirements='') OR (change_requirements_state=3 AND change_requirements IS NOT NULL)),
    ALTER COLUMN change_job_family_id_state SET NOT NULL,
    ADD CHECK((change_job_family_id_state IN (0,1) AND change_job_family_id IS NULL) OR (change_job_family_id_state=2 AND change_job_family_id IS NULL) OR (change_job_family_id_state=3 AND change_job_family_id IS NOT NULL)),
    ALTER COLUMN change_job_function_id_state SET NOT NULL,
    ADD CHECK((change_job_function_id_state IN (0,1) AND change_job_function_id IS NULL) OR (change_job_function_id_state=2 AND change_job_function_id IS NULL) OR (change_job_function_id_state=3 AND change_job_function_id IS NOT NULL)),
    ALTER COLUMN change_department_id_state SET NOT NULL,
    ADD CHECK((change_department_id_state IN (0,1) AND change_department_id IS NULL) OR (change_department_id_state=2 AND change_department_id IS NULL) OR (change_department_id_state=3 AND change_department_id IS NOT NULL)),
    ALTER COLUMN change_job_id_state SET NOT NULL,
    ADD CHECK((change_job_id_state IN (0,1) AND change_job_id IS NULL) OR (change_job_id_state=2 AND change_job_id IS NULL) OR (change_job_id_state=3 AND change_job_id IS NOT NULL)),
    ALTER COLUMN change_location_id_state SET NOT NULL,
    ADD CHECK((change_location_id_state IN (0,1) AND change_location_id IS NULL) OR (change_location_id_state=2 AND change_location_id IS NULL) OR (change_location_id_state=3 AND change_location_id IS NOT NULL)),
    ALTER COLUMN change_grade_id_state SET NOT NULL,
    ADD CHECK((change_grade_id_state IN (0,1) AND change_grade_id IS NULL) OR (change_grade_id_state=2 AND change_grade_id IS NULL) OR (change_grade_id_state=3 AND change_grade_id IS NOT NULL));

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_terminal t WHERE t.source_version IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.job_source r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.source_id=t.source_version);
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_terminal.result.source_version=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.job_terminal ADD FOREIGN KEY(instance_id,object_id,source_version) REFERENCES staffing.job_source(instance_id,object_id,source_id);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_terminal t WHERE t.original_source_version IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.job_source r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.source_id=t.original_source_version);
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_terminal.result.original_source_version=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.job_terminal ADD FOREIGN KEY(instance_id,object_id,original_source_version) REFERENCES staffing.job_source(instance_id,object_id,source_id);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_terminal t WHERE t.selected_record_revision IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.job_revision r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.revision=t.selected_record_revision AND r.record_id=t.selected_record_id);
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_terminal.result.selected_record_revision=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.job_terminal ADD FOREIGN KEY(instance_id,object_id,selected_record_id,selected_record_revision) REFERENCES staffing.job_revision(instance_id,object_id,record_id,revision);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.job_terminal t WHERE t.deleted_record_revision IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.job_revision r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.revision=t.deleted_record_revision AND r.record_id=t.deleted_record_id);
    IF n>0 THEN RAISE EXCEPTION 'staffing.job_terminal.result.deleted_record_revision=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.job_terminal ADD FOREIGN KEY(instance_id,object_id,deleted_record_id,deleted_record_revision) REFERENCES staffing.job_revision(instance_id,object_id,record_id,revision);

CREATE INDEX job_revision_job_family_id ON staffing.job_revision(instance_id,data_job_family_id,object_id,record_id,revision) WHERE data_job_family_id IS NOT NULL;

CREATE INDEX job_revision_job_function_id ON staffing.job_revision(instance_id,data_job_function_id,object_id,record_id,revision) WHERE data_job_function_id IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (
        SELECT 'staffing.position_revision.fact.date' AS field,count(*) AS n FROM (SELECT FROM staffing.position_revision WHERE record_date IS NULL OR record_end<=record_date) invalid
        UNION ALL
        SELECT 'staffing.position_revision.fact.type' AS field,count(*) AS n FROM (SELECT FROM staffing.position_revision WHERE record_type IS NULL OR record_type NOT IN ('CREATE','CHANGE','DEACTIVATE','REACTIVATE')) invalid
        UNION ALL
        SELECT 'staffing.position_revision.fact.reason' AS field,count(*) AS n FROM (SELECT FROM staffing.position_revision WHERE record_reason IS NULL) invalid
        UNION ALL
        SELECT 'staffing.position_revision.fact.summary.recordedAt' AS field,count(*) AS n FROM (SELECT FROM staffing.position_revision WHERE nullif(summary_recorded_at,'') IS NOT NULL AND summary_instant IS NULL) invalid
        UNION ALL
        SELECT 'staffing.position_read.fact' AS field,count(*) AS n FROM (SELECT FROM staffing.position_read d LEFT JOIN staffing.position_revision r USING(instance_id,object_id,record_id,revision) WHERE d.revision IS NULL OR d.start_date IS DISTINCT FROM r.record_date OR d.end_date IS DISTINCT FROM r.record_end OR d.active IS DISTINCT FROM (r.record_type<>'DEACTIVATE')) invalid
        UNION ALL
        SELECT 'staffing.position.head' AS field,count(*) AS n FROM (SELECT FROM staffing.position h JOIN staffing.position_source s ON (s.instance_id,s.object_id,s.source_id)=(h.instance_id,h.id,h.source_id) WHERE s.source_no<>h.source_no OR (s.timeline_recorded AND h.first_date::text IS DISTINCT FROM s.snapshot#>>'{records,0,date}')) invalid
        UNION ALL
        SELECT 'staffing.position_terminal.result.outcome' AS field,count(*) AS n FROM (SELECT FROM staffing.position_terminal WHERE outcome IS NULL OR outcome NOT IN ('accepted','rejected','no_change','not_applied')) invalid
        UNION ALL
        SELECT 'staffing.position_terminal.result.failure' AS field,count(*) AS n FROM (SELECT FROM staffing.position_terminal WHERE (outcome='rejected' AND num_nonnulls(failure_code,failure_message,failure_status)<>3) OR (outcome<>'rejected' AND num_nonnulls(failure_code,failure_message,failure_status,failure_field)>0)) invalid
    ) invalid WHERE n>0;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'invalid staffing fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.position_source_member FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

CREATE TRIGGER immutable_member BEFORE UPDATE OR DELETE ON staffing.position_requested_grade FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

-- +goose StatementBegin
CREATE FUNCTION staffing.position_publication_seal() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    PERFORM FROM staffing.position_source WHERE (instance_id,object_id,source_id)=(NEW.instance_id,NEW.object_id,NEW.source_id) FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown position publication'; END IF;
    IF TG_TABLE_NAME<>'position_outbox' AND EXISTS (SELECT FROM staffing.position_outbox e
        WHERE (e.instance_id,e.object_id,e.source_id)=(NEW.instance_id,NEW.object_id,NEW.source_id)) THEN
        RAISE EXCEPTION 'position publication already sealed';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.position_source_member FOR EACH ROW EXECUTE FUNCTION staffing.position_publication_seal();

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.position_requested_grade FOR EACH ROW EXECUTE FUNCTION staffing.position_publication_seal();

CREATE TRIGGER publication_seal BEFORE INSERT ON staffing.position_outbox FOR EACH ROW EXECUTE FUNCTION staffing.position_publication_seal();

ALTER TABLE staffing.position_revision
    ALTER COLUMN record_date SET NOT NULL, ALTER COLUMN record_type SET NOT NULL, ALTER COLUMN record_reason SET NOT NULL,
    ADD CHECK(record_end IS NULL OR record_end>record_date), DROP COLUMN fact;
ALTER TABLE staffing.position_read ALTER COLUMN revision SET NOT NULL,
    ADD FOREIGN KEY(instance_id,object_id,record_id,revision) REFERENCES staffing.position_revision(instance_id,object_id,record_id,revision),
    DROP COLUMN fact;
ALTER TABLE staffing.position_source DROP COLUMN snapshot, DROP COLUMN operation, DROP COLUMN operator;
ALTER TABLE staffing.position DROP COLUMN head;
ALTER TABLE staffing.position_terminal ALTER COLUMN outcome SET NOT NULL,
    ADD CHECK(outcome IN ('accepted','rejected','no_change','not_applied')),
    ADD CHECK((outcome='rejected' AND failure_code IS NOT NULL AND failure_message IS NOT NULL AND failure_status IS NOT NULL)
        OR (outcome<>'rejected' AND failure_code IS NULL AND failure_message IS NULL AND failure_status IS NULL AND failure_field IS NULL)),
    DROP COLUMN result;
ALTER TABLE staffing.position_outbox DROP COLUMN event;
ALTER TABLE staffing.position_selection DROP COLUMN query;
GRANT SELECT,INSERT ON staffing.position_source_member, staffing.position_requested_grade TO chnhcm_app;
GRANT SELECT ON staffing.position_record_details,staffing.position_publication,staffing.position_current_record,staffing.position_receipt,
    staffing.position_selection_criteria,staffing.position_publication_event,staffing.position_submission_details TO chnhcm_app;

-- A requested change can be absent, explicitly null, empty, or assigned.
ALTER TABLE staffing.position_source
    ALTER COLUMN change_name_state SET NOT NULL,
    ADD CHECK((change_name_state IN (0,1) AND change_name IS NULL) OR (change_name_state=2 AND change_name='') OR (change_name_state=3 AND change_name IS NOT NULL)),
    ALTER COLUMN change_name_en_state SET NOT NULL,
    ADD CHECK((change_name_en_state IN (0,1) AND change_name_en IS NULL) OR (change_name_en_state=2 AND change_name_en='') OR (change_name_en_state=3 AND change_name_en IS NOT NULL)),
    ALTER COLUMN change_description_state SET NOT NULL,
    ADD CHECK((change_description_state IN (0,1) AND change_description IS NULL) OR (change_description_state=2 AND change_description='') OR (change_description_state=3 AND change_description IS NOT NULL)),
    ALTER COLUMN change_responsibilities_state SET NOT NULL,
    ADD CHECK((change_responsibilities_state IN (0,1) AND change_responsibilities IS NULL) OR (change_responsibilities_state=2 AND change_responsibilities='') OR (change_responsibilities_state=3 AND change_responsibilities IS NOT NULL)),
    ALTER COLUMN change_requirements_state SET NOT NULL,
    ADD CHECK((change_requirements_state IN (0,1) AND change_requirements IS NULL) OR (change_requirements_state=2 AND change_requirements='') OR (change_requirements_state=3 AND change_requirements IS NOT NULL)),
    ALTER COLUMN change_job_family_id_state SET NOT NULL,
    ADD CHECK((change_job_family_id_state IN (0,1) AND change_job_family_id IS NULL) OR (change_job_family_id_state=2 AND change_job_family_id IS NULL) OR (change_job_family_id_state=3 AND change_job_family_id IS NOT NULL)),
    ALTER COLUMN change_job_function_id_state SET NOT NULL,
    ADD CHECK((change_job_function_id_state IN (0,1) AND change_job_function_id IS NULL) OR (change_job_function_id_state=2 AND change_job_function_id IS NULL) OR (change_job_function_id_state=3 AND change_job_function_id IS NOT NULL)),
    ALTER COLUMN change_department_id_state SET NOT NULL,
    ADD CHECK((change_department_id_state IN (0,1) AND change_department_id IS NULL) OR (change_department_id_state=2 AND change_department_id IS NULL) OR (change_department_id_state=3 AND change_department_id IS NOT NULL)),
    ALTER COLUMN change_job_id_state SET NOT NULL,
    ADD CHECK((change_job_id_state IN (0,1) AND change_job_id IS NULL) OR (change_job_id_state=2 AND change_job_id IS NULL) OR (change_job_id_state=3 AND change_job_id IS NOT NULL)),
    ALTER COLUMN change_location_id_state SET NOT NULL,
    ADD CHECK((change_location_id_state IN (0,1) AND change_location_id IS NULL) OR (change_location_id_state=2 AND change_location_id IS NULL) OR (change_location_id_state=3 AND change_location_id IS NOT NULL)),
    ALTER COLUMN change_grade_id_state SET NOT NULL,
    ADD CHECK((change_grade_id_state IN (0,1) AND change_grade_id IS NULL) OR (change_grade_id_state=2 AND change_grade_id IS NULL) OR (change_grade_id_state=3 AND change_grade_id IS NOT NULL));

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_terminal t WHERE t.source_version IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.position_source r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.source_id=t.source_version);
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_terminal.result.source_version=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.position_terminal ADD FOREIGN KEY(instance_id,object_id,source_version) REFERENCES staffing.position_source(instance_id,object_id,source_id);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_terminal t WHERE t.original_source_version IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.position_source r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.source_id=t.original_source_version);
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_terminal.result.original_source_version=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.position_terminal ADD FOREIGN KEY(instance_id,object_id,original_source_version) REFERENCES staffing.position_source(instance_id,object_id,source_id);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_terminal t WHERE t.selected_record_revision IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.position_revision r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.revision=t.selected_record_revision AND r.record_id=t.selected_record_id);
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_terminal.result.selected_record_revision=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.position_terminal ADD FOREIGN KEY(instance_id,object_id,selected_record_id,selected_record_revision) REFERENCES staffing.position_revision(instance_id,object_id,record_id,revision);

-- +goose StatementBegin
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM staffing.position_terminal t WHERE t.deleted_record_revision IS NOT NULL AND NOT EXISTS (
        SELECT FROM staffing.position_revision r WHERE (r.instance_id,r.object_id)=(t.instance_id,t.object_id) AND r.revision=t.deleted_record_revision AND r.record_id=t.deleted_record_id);
    IF n>0 THEN RAISE EXCEPTION 'staffing.position_terminal.result.deleted_record_revision=%',n; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.position_terminal ADD FOREIGN KEY(instance_id,object_id,deleted_record_id,deleted_record_revision) REFERENCES staffing.position_revision(instance_id,object_id,record_id,revision);

CREATE INDEX position_revision_department_id ON staffing.position_revision(instance_id,data_department_id,object_id,record_id,revision) WHERE data_department_id IS NOT NULL;

CREATE INDEX position_revision_job_id ON staffing.position_revision(instance_id,data_job_id,object_id,record_id,revision) WHERE data_job_id IS NOT NULL;

CREATE INDEX position_revision_location_id ON staffing.position_revision(instance_id,data_location_id,object_id,record_id,revision) WHERE data_location_id IS NOT NULL;

CREATE INDEX position_revision_grade_id ON staffing.position_revision(instance_id,data_grade_id,object_id,record_id,revision) WHERE data_grade_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION staffing.job_write_submission(instance uuid,object uuid,source uuid,number bigint,subject uuid,submission uuid,
    input_digest bytea,command jsonb,actor jsonb,occurred_at timestamptz) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO staffing.job_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,recorded_at,
        command_object_id,legacy_operation_type,grade_list_provided,grade_replacement_provided,changes_provided,classification_provided,
        command_object_spelling,input_action,input_code,input_name,input_description,input_responsibilities,
        input_requirements,input_operation_type,input_operation_reason,input_deactivation_reason,input_reactivation_reason,input_reference_q,
        input_object_id,input_expected_source_version,input_record_id,input_expected_record_revision,input_anchor_record_id,input_job_family_id,
        input_job_function_id,input_department_id,input_job_id,input_location_id,input_grade_id,input_deactivation_record_id,
        input_deactivation_revision,input_reactivation_record_id,input_reactivation_revision,input_effective_date,input_new_effective_date,input_deactivation_date,
        input_reactivation_date,input_reference_page,input_reference_page_size,input_object_id_spelling,input_expected_source_version_spelling,input_record_id_spelling,
        input_expected_record_revision_spelling,input_anchor_record_id_spelling,input_job_family_id_spelling,input_job_function_id_spelling,input_department_id_spelling,input_job_id_spelling,
        input_location_id_spelling,input_grade_id_spelling,input_deactivation_record_id_spelling,input_deactivation_revision_spelling,input_reactivation_record_id_spelling,input_reactivation_revision_spelling,
        classification_operation_type,classification_operation_reason,change_name,change_name_state,change_name_en,change_name_en_state,
        change_description,change_description_state,change_responsibilities,change_responsibilities_state,change_requirements,change_requirements_state,
        change_job_family_id,change_job_family_id_state,change_job_family_id_spelling,change_job_function_id,change_job_function_id_state,change_job_function_id_spelling,
        change_department_id,change_department_id_state,change_department_id_spelling,change_job_id,change_job_id_state,change_job_id_spelling,
        change_location_id,change_location_id_state,change_location_id_spelling,change_grade_id,change_grade_id_state,change_grade_id_spelling,
        operator_subject_id,operator_kind,operator_identity_evidence,operator_display_name,operator_display_name_present,operator_login,
        operator_login_present)
    SELECT instance,object,source,number,subject,submission,input_digest,occurred_at,o.*,a.*
    FROM staffing.catalog_operation_fields(command) o,staffing.catalog_operator_fields(actor) a;
    INSERT INTO staffing.job_requested_grade(instance_id,object_id,source_id,is_replacement,ordinal,grade_id,submitted_grade_id)
    SELECT instance,object,source,l.replacement,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
        CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END
    FROM (VALUES (false,command#>'{Input,gradeIds}'),(true,command#>'{Input,changes,gradeIds}')) l(replacement,ids)
    CROSS JOIN LATERAL jsonb_array_elements(l.ids) WITH ORDINALITY g(value,ordinal);
    IF NOT EXISTS (SELECT FROM staffing.job_submission_details d
        WHERE (d.instance_id,d.object_id,d.source_id)=(instance,object,source)
        AND d.command=$8 AND d.actor=$9) THEN
        RAISE EXCEPTION 'job submission fields differ from the accepted command';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.job_write_revision(instance uuid,object uuid,record uuid,rev uuid,source uuid,decided jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.job_revision(instance_id,object_id,record_id,revision,source_id,
        record_date,record_end,record_type,record_reason,record_reason_label,data_name,
        data_name_en,data_responsibilities,data_requirements,data_job_family_id,data_job_family_id_present,data_job_function_id,
        data_job_function_id_present,summary_source_version,summary_action,summary_recorded_at,summary_subject_id,summary_display_name,
        summary_login,summary_identity_kind,summary_instant,adopted_family_family_id,adopted_family_date,adopted_family_source,
        adopted_family_record_id,adopted_family_revision,function_function_id,function_business_at,function_source_version,function_record_id,
        function_revision)
    SELECT instance,object,record,rev,source,r.* FROM staffing.job_revision_fields(decided) r
    ON CONFLICT(instance_id,object_id,record_id,revision) DO NOTHING;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.job_write_members(instance uuid,object uuid,source uuid,records jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.job_source_member(instance_id,object_id,source_id,ordinal,record_id,revision,legacy_function_source,legacy_function_record,legacy_function_revision)
    SELECT instance,object,source,m.ordinal::integer,(m.value->>'id')::uuid,(m.value->>'revision')::uuid,
        CASE WHEN m.value ? 'functionEvidence' AND NOT ((m.value->'functionEvidence') ? 'functionId')
            AND m.value->'functionEvidence' IS DISTINCT FROM r.record_value->'functionEvidence' THEN (m.value#>>'{functionEvidence,sourceVersion}')::uuid END,
        CASE WHEN m.value ? 'functionEvidence' AND NOT ((m.value->'functionEvidence') ? 'functionId')
            AND m.value->'functionEvidence' IS DISTINCT FROM r.record_value->'functionEvidence' THEN (m.value#>>'{functionEvidence,recordId}')::uuid END,
        CASE WHEN m.value ? 'functionEvidence' AND NOT ((m.value->'functionEvidence') ? 'functionId')
            AND m.value->'functionEvidence' IS DISTINCT FROM r.record_value->'functionEvidence' THEN (m.value#>>'{functionEvidence,revision}')::uuid END
    FROM jsonb_array_elements(records) WITH ORDINALITY m(value,ordinal) LEFT JOIN staffing.job_record_details r ON (r.instance_id,r.object_id,r.record_id,r.revision)=(instance,object,(m.value->>'id')::uuid,(m.value->>'revision')::uuid);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.job_close_submission(instance uuid,subject uuid,submission uuid,input_digest bytea,decision jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.job_terminal(instance_id,subject_id,submission_id,digest,
        object_id,source_version,original_source_version,selected_record_id,selected_record_revision,deleted_record_id,
        deleted_record_revision,outcome,action,failure_status,failure_code,failure_message,
        failure_field)
    SELECT instance,subject,submission,input_digest,r.* FROM staffing.catalog_receipt_fields(decision) r;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.job_save_selection(instance uuid,session uuid,draft uuid,rev uuid,day date,criteria jsonb,
    included uuid[],excluded_ids uuid[],expiry timestamptz,is_cancelled boolean) RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.job_selection(instance_id,session_id,id,revision,business_date,members,excluded,expires_at,cancelled,
        filter_q,filter_status,filter_job_family_id,filter_job_function_id,filter_job_function_missing,filter_scope_department_id,
        filter_include_descendants,filter_filter_field,filter_filter_operator,filter_filter_value,filter_sort,filter_page,
        filter_page_size,filter_job_family_id_spelling,filter_job_function_id_spelling,filter_scope_department_id_spelling)
    SELECT instance,session,draft,rev,day,included,excluded_ids,expiry,is_cancelled,q.* FROM staffing.catalog_selection_fields(criteria) q
    ON CONFLICT(instance_id,session_id,id) DO UPDATE SET revision=excluded.revision,excluded=excluded.excluded,cancelled=excluded.cancelled;
$$;
-- +goose StatementEnd

CREATE VIEW staffing.job_published_head AS
SELECT h.instance_id,h.enterprise_id,h.id,h.code,h.source_id,h.source_no,h.first_date,v.publication
FROM staffing.job h JOIN staffing.job_publication v ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id);

GRANT SELECT ON staffing.job_published_head TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION staffing.position_write_submission(instance uuid,object uuid,source uuid,number bigint,subject uuid,submission uuid,
    input_digest bytea,command jsonb,actor jsonb,occurred_at timestamptz) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO staffing.position_source(instance_id,object_id,source_id,source_no,subject_id,submission_id,digest,recorded_at,
        command_object_id,legacy_operation_type,grade_list_provided,grade_replacement_provided,changes_provided,classification_provided,
        command_object_spelling,input_action,input_code,input_name,input_description,input_responsibilities,
        input_requirements,input_operation_type,input_operation_reason,input_deactivation_reason,input_reactivation_reason,input_reference_q,
        input_object_id,input_expected_source_version,input_record_id,input_expected_record_revision,input_anchor_record_id,input_job_family_id,
        input_job_function_id,input_department_id,input_job_id,input_location_id,input_grade_id,input_deactivation_record_id,
        input_deactivation_revision,input_reactivation_record_id,input_reactivation_revision,input_effective_date,input_new_effective_date,input_deactivation_date,
        input_reactivation_date,input_reference_page,input_reference_page_size,input_object_id_spelling,input_expected_source_version_spelling,input_record_id_spelling,
        input_expected_record_revision_spelling,input_anchor_record_id_spelling,input_job_family_id_spelling,input_job_function_id_spelling,input_department_id_spelling,input_job_id_spelling,
        input_location_id_spelling,input_grade_id_spelling,input_deactivation_record_id_spelling,input_deactivation_revision_spelling,input_reactivation_record_id_spelling,input_reactivation_revision_spelling,
        classification_operation_type,classification_operation_reason,change_name,change_name_state,change_name_en,change_name_en_state,
        change_description,change_description_state,change_responsibilities,change_responsibilities_state,change_requirements,change_requirements_state,
        change_job_family_id,change_job_family_id_state,change_job_family_id_spelling,change_job_function_id,change_job_function_id_state,change_job_function_id_spelling,
        change_department_id,change_department_id_state,change_department_id_spelling,change_job_id,change_job_id_state,change_job_id_spelling,
        change_location_id,change_location_id_state,change_location_id_spelling,change_grade_id,change_grade_id_state,change_grade_id_spelling,
        operator_subject_id,operator_kind,operator_identity_evidence,operator_display_name,operator_display_name_present,operator_login,
        operator_login_present)
    SELECT instance,object,source,number,subject,submission,input_digest,occurred_at,o.*,a.*
    FROM staffing.catalog_operation_fields(command) o,staffing.catalog_operator_fields(actor) a;
    INSERT INTO staffing.position_requested_grade(instance_id,object_id,source_id,is_replacement,ordinal,grade_id,submitted_grade_id)
    SELECT instance,object,source,l.replacement,g.ordinal::integer,btrim(g.value#>>'{}')::uuid,
        CASE WHEN g.value#>>'{}'<>(btrim(g.value#>>'{}')::uuid)::text THEN g.value#>>'{}' END
    FROM (VALUES (false,command#>'{Input,gradeIds}'),(true,command#>'{Input,changes,gradeIds}')) l(replacement,ids)
    CROSS JOIN LATERAL jsonb_array_elements(l.ids) WITH ORDINALITY g(value,ordinal);
    IF NOT EXISTS (SELECT FROM staffing.position_submission_details d
        WHERE (d.instance_id,d.object_id,d.source_id)=(instance,object,source)
        AND d.command=$8 AND d.actor=$9) THEN
        RAISE EXCEPTION 'position submission fields differ from the accepted command';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.position_write_revision(instance uuid,object uuid,record uuid,rev uuid,source uuid,decided jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.position_revision(instance_id,object_id,record_id,revision,source_id,
        record_date,record_end,record_type,record_reason,record_reason_label,data_name,
        data_name_en,data_department_id,data_department_id_present,data_job_id,data_job_id_present,data_location_id,
        data_location_id_present,data_grade_id,data_grade_id_present,summary_source_version,summary_action,summary_recorded_at,
        summary_subject_id,summary_display_name,summary_login,summary_identity_kind,summary_instant,adopted_family_family_id,
        adopted_family_date,adopted_family_source,adopted_family_record_id,adopted_family_revision,adopted_department_name,adopted_department_business_at,
        adopted_department_source_version,adopted_department_record_id,adopted_department_revision,adopted_job_name,adopted_job_business_at,adopted_job_source_version,
        adopted_job_record_id,adopted_job_revision,adopted_location_name,adopted_location_business_at,adopted_location_source_version,adopted_location_record_id,
        adopted_location_revision,adopted_grade_name,adopted_grade_business_at,adopted_grade_source_version,adopted_grade_record_id,adopted_grade_revision)
    SELECT instance,object,record,rev,source,r.* FROM staffing.position_revision_fields(decided) r
    ON CONFLICT(instance_id,object_id,record_id,revision) DO NOTHING;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.position_write_members(instance uuid,object uuid,source uuid,records jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.position_source_member(instance_id,object_id,source_id,ordinal,record_id,revision)
    SELECT instance,object,source,m.ordinal::integer,(m.value->>'id')::uuid,(m.value->>'revision')::uuid
    FROM jsonb_array_elements(records) WITH ORDINALITY m(value,ordinal);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.position_close_submission(instance uuid,subject uuid,submission uuid,input_digest bytea,decision jsonb)
RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.position_terminal(instance_id,subject_id,submission_id,digest,
        object_id,source_version,original_source_version,selected_record_id,selected_record_revision,deleted_record_id,
        deleted_record_revision,outcome,action,failure_status,failure_code,failure_message,
        failure_field)
    SELECT instance,subject,submission,input_digest,r.* FROM staffing.catalog_receipt_fields(decision) r;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.position_save_selection(instance uuid,session uuid,draft uuid,rev uuid,day date,criteria jsonb,
    included uuid[],excluded_ids uuid[],expiry timestamptz,is_cancelled boolean) RETURNS void LANGUAGE sql AS $$
    INSERT INTO staffing.position_selection(instance_id,session_id,id,revision,business_date,members,excluded,expires_at,cancelled,
        filter_q,filter_status,filter_job_family_id,filter_job_function_id,filter_job_function_missing,filter_scope_department_id,
        filter_include_descendants,filter_filter_field,filter_filter_operator,filter_filter_value,filter_sort,filter_page,
        filter_page_size,filter_job_family_id_spelling,filter_job_function_id_spelling,filter_scope_department_id_spelling)
    SELECT instance,session,draft,rev,day,included,excluded_ids,expiry,is_cancelled,q.* FROM staffing.catalog_selection_fields(criteria) q
    ON CONFLICT(instance_id,session_id,id) DO UPDATE SET revision=excluded.revision,excluded=excluded.excluded,cancelled=excluded.cancelled;
$$;
-- +goose StatementEnd

CREATE VIEW staffing.position_published_head AS
SELECT h.instance_id,h.enterprise_id,h.id,h.code,h.source_id,h.source_no,h.first_date,v.publication
FROM staffing.position h JOIN staffing.position_publication v ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id);

GRANT SELECT ON staffing.position_published_head TO chnhcm_app;

-- +goose Down
SELECT 1/0;
