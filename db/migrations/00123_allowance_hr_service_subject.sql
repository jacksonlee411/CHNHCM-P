-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF (SELECT is_applied FROM public.goose_db_version WHERE version_id=121 ORDER BY id DESC LIMIT 1) IS DISTINCT FROM true THEN
        RAISE EXCEPTION '00123 requires applied migration 00121';
    END IF;
END $$;
-- +goose StatementEnd

-- A FOLLOW allowance reuses the payer facts adopted by its own decision.
-- A plan correction must never substitute the employee's later service area.
CREATE TABLE compensation.allowance_hr_service_subject (
    instance_id uuid NOT NULL,
    allowance_revision uuid NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('unregistered','employment','assignment')),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    publication uuid,
    record_id uuid,
    revision uuid,
    area_name text,
    subarea_name text,
    area_id uuid,
    area_source uuid,
    area_record uuid,
    area_revision uuid,
    subarea_id uuid,
    subarea_source uuid,
    subarea_record uuid,
    subarea_revision uuid,
    PRIMARY KEY(instance_id,allowance_revision),
    FOREIGN KEY(instance_id,allowance_revision) REFERENCES compensation.allowance_revision(instance_id,id),
    CHECK (num_nonnulls(publication,record_id,revision,area_id,area_source,area_record,area_revision)
           = CASE WHEN source_kind='unregistered' THEN 0 ELSE 7 END),
    CHECK (num_nonnulls(subarea_id,subarea_source,subarea_record,subarea_revision) IN (0,4)),
    CHECK (subarea_id IS NULL OR (area_id IS NOT NULL AND subarea_id<>area_id))
);
CREATE TRIGGER immutable_allowance_hr_service BEFORE UPDATE OR DELETE ON compensation.allowance_hr_service_subject
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.allowance_hr_service_subject TO chnhcm_app;

-- A repriced FOLLOW part can retain its reason while its standard and sources are unavailable.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION compensation.allowance_outbox_members(p_instance_id uuid, p_source_id uuid, p_version bigint, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.allowance_event_quote_step (instance_id, source_id, version, step_ordinal, step)
 SELECT p_instance_id, p_source_id, p_version, e3.pos, (e3.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
 INSERT INTO compensation.allowance_event_part (instance_id, source_id, version, part_ordinal, part_from, part_until, assignment_id,
   assignment_source, scope_version, plan_source, entitlement, mode, issue, quote_award_id, quote_revision, quote_plan_id,
   quote_plan_revision, quote_rate_revision, quote_component_id, quote_currency, quote_frequency, quote_unit, quote_component_name,
   quote_amount, has_quote_steps, quote_steps_count)
 SELECT p_instance_id, p_source_id, p_version, e3.pos, (e3.doc#>>'{from}')::date, (e3.doc#>>'{until}')::date,
   (e3.doc#>>'{assignmentId}')::uuid, (e3.doc#>>'{assignmentSource}')::uuid, nullif((e3.doc#>>'{scopeVersion}'),'')::uuid,
   nullif((e3.doc#>>'{planSource}'),'')::uuid, (e3.doc#>>'{entitlement}'), (e3.doc#>>'{mode}'), (e3.doc#>>'{issue}'),
   nullif((e3.doc#>>'{quote,awardId}'),'')::uuid, nullif((e3.doc#>>'{quote,revision}'),'')::uuid, nullif((e3.doc#>>'{quote,planId}'),
   '')::uuid, nullif((e3.doc#>>'{quote,planRevision}'),'')::uuid, nullif((e3.doc#>>'{quote,rateRevision}'),'')::uuid,
   nullif((e3.doc#>>'{quote,componentId}'),'')::uuid, (e3.doc#>>'{quote,currency}'), (e3.doc#>>'{quote,frequency}'),
   (e3.doc#>>'{quote,unit}'), (e3.doc#>>'{quote,componentName}'), nullif((e3.doc#>>'{quote,amount}'),'')::numeric, CASE
   WHEN (e3.doc#>'{quote,appliedSteps}') IS NULL THEN NULL WHEN jsonb_typeof((e3.doc#>'{quote,appliedSteps}'))='null' THEN false
   ELSE true END, coalesce(jsonb_array_length(nullif((e3.doc#>'{quote,appliedSteps}'),'null'::jsonb)),0)
 FROM jsonb_array_elements(nullif((doc#>'{parts}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
 INSERT INTO compensation.allowance_part_quote_step (instance_id, source_id, version, part_ordinal, step_ordinal, step)
 SELECT p_instance_id, p_source_id, p_version, e3.pos, e4.pos, (e4.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{parts}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos)
 CROSS JOIN LATERAL jsonb_array_elements(nullif((e3.doc#>'{quote,appliedSteps}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
