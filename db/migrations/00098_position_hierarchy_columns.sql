-- +goose Up
LOCK TABLE staffing.position_hierarchy_version, staffing.position_hierarchy_outbox,
    staffing.position_hierarchy_terminal IN ACCESS EXCLUSIVE MODE;

ALTER TABLE staffing.position_hierarchy_version
    ADD COLUMN operator_subject_id uuid,
    ADD COLUMN operator_display_name text,
    ADD COLUMN operator_login text,
    ADD COLUMN operator_kind text,
    ADD COLUMN operator_identity_evidence text,
    ADD COLUMN operator_display_name_present boolean NOT NULL DEFAULT false,
    ADD COLUMN operator_login_present boolean NOT NULL DEFAULT false;
ALTER TABLE staffing.position_hierarchy_outbox
    ADD COLUMN event_type text,
    ADD COLUMN original_purpose text;
ALTER TABLE staffing.position_hierarchy_terminal
    ADD COLUMN outcome text,
    ADD COLUMN hierarchy_id uuid,
    ADD COLUMN source_id uuid,
    ADD COLUMN action text,
    ADD COLUMN failure_status integer,
    ADD COLUMN failure_code text,
    ADD COLUMN failure_message text,
    ADD COLUMN failure_field text,
    ADD COLUMN original_purpose text;

-- Some early reporting publications have no operator evidence or carry only
-- the original purpose. Preserve the evidence those publications actually had.
ALTER TABLE staffing.position_hierarchy_version DISABLE TRIGGER immutable_version;
UPDATE staffing.position_hierarchy_version SET
    operator_subject_id = CASE WHEN pg_input_is_valid(operator->>'subjectId','uuid') THEN (operator->>'subjectId')::uuid END,
    operator_display_name = operator->>'displayName',
    operator_login = operator->>'login',
    operator_kind = operator->>'kind',
    operator_identity_evidence = operator->>'identityEvidence',
    operator_display_name_present = operator ? 'displayName', operator_login_present = operator ? 'login';
ALTER TABLE staffing.position_hierarchy_version ENABLE TRIGGER immutable_version;

ALTER TABLE staffing.position_hierarchy_outbox DISABLE TRIGGER immutable_event;
UPDATE staffing.position_hierarchy_outbox SET event_type=event->>'type', original_purpose=event->>'purpose';
ALTER TABLE staffing.position_hierarchy_outbox ENABLE TRIGGER immutable_event;

ALTER TABLE staffing.position_hierarchy_terminal DISABLE TRIGGER immutable_terminal;
UPDATE staffing.position_hierarchy_terminal SET
    outcome=result->>'outcome', action=result->>'action', original_purpose=result->>'purpose',
    hierarchy_id=CASE WHEN pg_input_is_valid(result->>'objectId','uuid') THEN (result->>'objectId')::uuid END,
    source_id=CASE WHEN pg_input_is_valid(result->>'sourceVersion','uuid') THEN (result->>'sourceVersion')::uuid END,
    failure_status=CASE WHEN pg_input_is_valid(result->>'failureStatus','integer') THEN (result->>'failureStatus')::integer END,
    failure_code=result->'failure'->>'code', failure_message=result->'failure'->>'message', failure_field=result->'failure'->>'field';
ALTER TABLE staffing.position_hierarchy_terminal ENABLE TRIGGER immutable_terminal;

-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH documents(field,instance,owner,id,old_value,new_value) AS (
        SELECT 'position_hierarchy_version.operator', instance_id,hierarchy_id,source_id,operator,
               jsonb_strip_nulls(jsonb_build_object('subjectId',operator_subject_id,'kind',operator_kind,'identityEvidence',operator_identity_evidence))
               || CASE WHEN operator_display_name_present THEN jsonb_build_object('displayName',operator_display_name) ELSE '{}'::jsonb END
               || CASE WHEN operator_login_present THEN jsonb_build_object('login',operator_login) ELSE '{}'::jsonb END
        FROM staffing.position_hierarchy_version
        UNION ALL
        SELECT 'position_hierarchy_outbox.event', e.instance_id,e.hierarchy_id,e.source_id,e.event, jsonb_strip_nulls(jsonb_build_object('purpose',e.original_purpose)) ||
               CASE WHEN e.event_type IS NULL THEN '{}'::jsonb ELSE jsonb_build_object(
                   'type',e.event_type,'hierarchyId',e.hierarchy_id,'sourceVersion',e.source_id,'versionNo',v.version_no) END
        FROM staffing.position_hierarchy_outbox e JOIN staffing.position_hierarchy_version v USING(instance_id,hierarchy_id,source_id)
        UNION ALL
        SELECT 'position_hierarchy_terminal.result', instance_id,subject_id,submission_id,result, jsonb_strip_nulls(jsonb_build_object(
            'kind','positionhierarchy','submissionId',submission_id,'outcome',outcome,'action',action,
            'purpose',original_purpose,'objectId',hierarchy_id,'sourceVersion',source_id,
            'failureStatus',failure_status,'failure',CASE WHEN failure_code IS NOT NULL THEN
                jsonb_build_object('code',failure_code,'message',failure_message,'field',failure_field) END))
        FROM staffing.position_hierarchy_terminal
    ), differences(field,instance,owner,id) AS (
        SELECT field,instance,owner,id FROM documents WHERE jsonb_typeof(old_value) IS DISTINCT FROM 'object'
        UNION ALL
        SELECT field || '.' || k,instance,owner,id FROM documents
        CROSS JOIN LATERAL jsonb_object_keys(
            (CASE WHEN jsonb_typeof(old_value)='object' THEN old_value ELSE '{}'::jsonb END) || new_value) k
        WHERE old_value->k IS DISTINCT FROM new_value->k
        UNION ALL
        SELECT 'position_hierarchy_terminal.result.outcome',instance_id,subject_id,submission_id FROM staffing.position_hierarchy_terminal
        WHERE outcome IS NULL OR outcome NOT IN ('accepted','rejected','no_change','not_applied')
        UNION ALL
        SELECT 'position_hierarchy_terminal.result.failure',instance_id,subject_id,submission_id FROM staffing.position_hierarchy_terminal
        WHERE (outcome='rejected' AND (failure_code IS NULL OR failure_message IS NULL OR failure_status IS NULL))
           OR (outcome<>'rejected' AND (failure_code IS NOT NULL OR failure_message IS NOT NULL OR failure_status IS NOT NULL OR failure_field IS NOT NULL))
        UNION ALL
        SELECT 'position_hierarchy_terminal.result.sourceVersion',t.instance_id,t.subject_id,t.submission_id FROM staffing.position_hierarchy_terminal t
        WHERE (hierarchy_id IS NULL)<>(source_id IS NULL) OR (source_id IS NOT NULL AND NOT EXISTS (
            SELECT FROM staffing.position_hierarchy_version v
            WHERE (v.instance_id,v.hierarchy_id,v.source_id)=(t.instance_id,t.hierarchy_id,t.source_id)))
    )
    SELECT string_agg(format('staffing.%s=%s',field,n), ', ' ORDER BY field) INTO problems
    FROM (SELECT field,count(DISTINCT (instance,owner,id)) AS n FROM differences GROUP BY field) counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'hierarchy publication fields differ (rows): %', problems;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.position_hierarchy_version
    ADD CONSTRAINT hierarchy_operator_display_name CHECK(operator_display_name_present OR operator_display_name IS NULL),
    ADD CONSTRAINT hierarchy_operator_login CHECK(operator_login_present OR operator_login IS NULL),
    DROP COLUMN operator;
ALTER TABLE staffing.position_hierarchy_outbox DROP COLUMN event;
ALTER TABLE staffing.position_hierarchy_terminal
    ALTER COLUMN outcome SET NOT NULL,
    ADD CONSTRAINT hierarchy_receipt_outcome CHECK(outcome IN ('accepted','rejected','no_change','not_applied')),
    ADD CONSTRAINT hierarchy_receipt_failure CHECK(
        (outcome='rejected' AND failure_status IS NOT NULL AND failure_code IS NOT NULL AND failure_message IS NOT NULL)
        OR (outcome<>'rejected' AND failure_status IS NULL AND failure_code IS NULL AND failure_message IS NULL AND failure_field IS NULL)),
    ADD CONSTRAINT hierarchy_receipt_has_source CHECK((hierarchy_id IS NULL)=(source_id IS NULL)),
    ADD CONSTRAINT hierarchy_receipt_source FOREIGN KEY(instance_id,hierarchy_id,source_id)
        REFERENCES staffing.position_hierarchy_version(instance_id,hierarchy_id,source_id),
    DROP COLUMN result;

-- The old purpose can be read as historical evidence. Today's writer publishes
-- only the reporting hierarchy and has no insert privilege on those columns.
REVOKE INSERT ON staffing.position_hierarchy_outbox, staffing.position_hierarchy_terminal FROM chnhcm_app;
GRANT INSERT(instance_id,hierarchy_id,source_id,event_type) ON staffing.position_hierarchy_outbox TO chnhcm_app;
GRANT INSERT(instance_id,subject_id,submission_id,digest,outcome,hierarchy_id,source_id,action,
    failure_status,failure_code,failure_message,failure_field) ON staffing.position_hierarchy_terminal TO chnhcm_app;

-- +goose Down
SELECT 1/0;
