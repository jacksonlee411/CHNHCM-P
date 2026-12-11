-- +goose Up
ALTER TABLE payroll.membership_share ADD COLUMN eligibility text;
ALTER TABLE payroll.trial_original
    ADD COLUMN eligibility_count integer CHECK (eligibility_count >= 0),
    ADD UNIQUE (instance_id, trial_id, eligibility_count);

CREATE TABLE payroll.trial_element_eligibility (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK (position BETWEEN 1 AND member_count),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)),
    membership_revision uuid NOT NULL,
    group_id uuid NOT NULL,
    group_revision uuid NOT NULL,
    calendar_revision uuid NOT NULL,
    selection text NOT NULL,
    selection_name text NOT NULL,
    inherited boolean NOT NULL,
    component_id uuid NOT NULL,
    component_name text NOT NULL,
    mapping_revision uuid,
    outcome text NOT NULL CHECK (outcome IN ('INCLUDED','EXCLUDED','UNASSIGNED')),
    source_id uuid,
    award_id uuid,
    award_revision uuid,
    delivery_id uuid,
    delivery_version bigint CHECK (delivery_version > 0),
    adoption_id uuid,
    received boolean NOT NULL,
    CHECK (NOT received OR delivery_id IS NOT NULL),
    CHECK (adoption_id IS NULL OR received),
    PRIMARY KEY(instance_id,trial_id,position),
    FOREIGN KEY(instance_id,trial_id,member_count) REFERENCES payroll.trial_original(instance_id,trial_id,eligibility_count),
    CHECK ((outcome='UNASSIGNED' AND num_nonnulls(source_id,award_id,award_revision,delivery_id,delivery_version,adoption_id)=0)
        OR (outcome<>'UNASSIGNED' AND num_nonnulls(source_id,award_id,award_revision,delivery_id,delivery_version)=5))
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_element_eligibility
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_element_eligibility TO chnhcm_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payroll.membership_share_value(p_instance_id uuid, p_revision uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('groupId', a."group_id", 'percent', a."percent"::text, 'groupRevision', a."group_revision", 'employerId', a."employer_id", 'legal', CASE WHEN a."legal_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.share_payer_use_value(b.instance_id, b.revision, b.position1, b.position2) ORDER BY b.position2) FROM payroll.share_payer_use b WHERE b.instance_id=a.instance_id AND b.revision=a.revision AND b.position1=a.position1),'[]'::jsonb) END)) || jsonb_strip_nulls(jsonb_build_object('eligibility',a.eligibility))
FROM payroll.membership_share a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payroll.membership_share_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.membership_share (
        instance_id, revision, position1, member_count, "group_id", "percent", "group_revision", "employer_id", eligibility, "legal_count")
    VALUES (
        p_instance_id,
        p_revision,
        p_position1,
        p_count,
        ((v->'groupId') #>> '{}')::uuid,
        ((v->'percent') #>> '{}')::numeric,
        ((v->'groupRevision') #>> '{}')::uuid,
        ((v->'employerId') #>> '{}')::uuid, v->>'eligibility',
        CASE WHEN jsonb_typeof((v->'legal'))='array' THEN jsonb_array_length((v->'legal')) WHEN (v->'legal')='null'::jsonb THEN -1 END);
    PERFORM payroll.share_payer_use_store(p_instance_id, p_revision, p_position1, n::integer,jsonb_array_length((v->'legal')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'legal'))='array' THEN (v->'legal') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payroll.trial_original_store(p_instance_id uuid, p_trial_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_original (
        instance_id, trial_id, "status", "month", "period_id", "calendar_id", "item", "submission_id", "watermark", "assignment_id", "person_id", "allocation_id", "assignment_source", "employer_id", "calendar_basis_id", "calendar_month", "calendar_basis", "calendar_denominator", "calendar_name", "rule", "lines_count", "gross", "attributions_count", "attendance_revision", "absence_revision", "allowance_windows_count", "allowance_versions_count", eligibility_count)
    VALUES (
        p_instance_id,
        p_trial_id,
        ((v->'status') #>> '{}')::text,
        ((v->'month') #>> '{}')::text,
        ((v->'periodId') #>> '{}')::uuid,
        nullif((v->'calendarId') #>> '{}','')::uuid,
        ((v->'item') #>> '{}')::text,
        ((v->'submissionId') #>> '{}')::uuid,
        ((v->'watermark') #>> '{}')::bigint,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'personId') #>> '{}')::uuid,
        nullif((v->'allocationId') #>> '{}','')::uuid,
        nullif((v->'assignmentSource') #>> '{}','')::uuid,
        ((v->'employerId') #>> '{}')::uuid,
        nullif(((v->'calendar')->'id') #>> '{}','')::uuid,
        (((v->'calendar')->'month') #>> '{}')::text,
        (((v->'calendar')->'basis') #>> '{}')::text,
        (((v->'calendar')->'denominator') #>> '{}')::integer,
        ((v->'calendarName') #>> '{}')::text,
        ((v->'rule') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'lines'))='array' THEN jsonb_array_length((v->'lines')) WHEN (v->'lines')='null'::jsonb THEN -1 END,
        ((v->'gross') #>> '{}')::numeric,
        CASE WHEN jsonb_typeof((v->'attributions'))='array' THEN jsonb_array_length((v->'attributions')) WHEN (v->'attributions')='null'::jsonb THEN -1 END,
        ((v->'attendanceRevision') #>> '{}')::uuid,
        ((v->'absenceRevision') #>> '{}')::uuid,
        CASE WHEN jsonb_typeof((v->'allowanceWindows'))='array' THEN jsonb_array_length((v->'allowanceWindows')) WHEN (v->'allowanceWindows')='null'::jsonb THEN -1 END,
        CASE WHEN jsonb_typeof((v->'allowanceVersions'))='array' THEN jsonb_array_length((v->'allowanceVersions')) WHEN (v->'allowanceVersions')='null'::jsonb THEN -1 END, jsonb_array_length(v->'eligibility'));
    PERFORM payroll.trial_earning_line_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'lines')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'lines'))='array' THEN (v->'lines') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_attribution_segment_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'attributions')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'attributions'))='array' THEN (v->'attributions') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_allowance_window_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'allowanceWindows')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'allowanceWindows'))='array' THEN (v->'allowanceWindows') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_allowance_watermark_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'allowanceVersions')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'allowanceVersions'))='array' THEN (v->'allowanceVersions') END) WITH ORDINALITY items(member,n);
    INSERT INTO payroll.trial_element_eligibility (
        instance_id,trial_id,position,member_count,period,membership_revision,group_id,group_revision,
        calendar_revision,selection,selection_name,inherited,component_id,component_name,mapping_revision,
        outcome,source_id,award_id,award_revision,delivery_id,delivery_version,adoption_id,received)
    SELECT p_instance_id,p_trial_id,ordinal,jsonb_array_length(v->'eligibility'),daterange((d->>'from')::date,(d->>'until')::date,'[)'),
        (d->>'membershipRevision')::uuid,(d->>'groupId')::uuid,(d->>'groupRevision')::uuid,(d->>'calendarRevision')::uuid,
        d->>'selection',d->>'selectionName',(d->>'inherited')::boolean,(d->>'componentId')::uuid,d->>'name',(d->>'mappingRevision')::uuid,
        d->>'outcome',(d->>'sourceId')::uuid,(d->>'awardId')::uuid,(d->>'revision')::uuid,(d->>'deliveryId')::uuid,
        (d->>'version')::bigint,(d->>'adoptionId')::uuid,coalesce((d->>'received')::boolean,false)
    FROM jsonb_array_elements(v->'eligibility') WITH ORDINALITY parts(d,ordinal);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payroll.trial_original_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.eligibility_count,0) <> (SELECT count(*) FROM payroll.trial_element_eligibility d
        WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.lines_count,0),0) <> (SELECT count(*) FROM payroll.trial_earning_line d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.attributions_count,0),0) <> (SELECT count(*) FROM payroll.trial_attribution_segment d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.allowance_windows_count,0),0) <> (SELECT count(*) FROM payroll.trial_allowance_window d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.allowance_versions_count,0),0) <> (SELECT count(*) FROM payroll.trial_allowance_watermark d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) THEN RAISE EXCEPTION 'incomplete payroll.trial_original members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payroll.trial_original_result(inst uuid,trial uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE WHEN jsonb_typeof(v->'allowanceVersions')='array' THEN jsonb_set(v,'{allowanceVersions}',
    coalesce((SELECT jsonb_object_agg(w.source_id::text,w.version) FROM payroll.trial_allowance_watermark w
        WHERE (w.instance_id,w.trial_id)=(inst,trial)),'{}'::jsonb)) ELSE v END ||
    coalesce((SELECT jsonb_build_object('eligibility',jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'from',lower(d.period),'until',upper(d.period),'membershipRevision',d.membership_revision,'groupId',d.group_id,
        'groupRevision',d.group_revision,'calendarRevision',d.calendar_revision,'selection',d.selection,'selectionName',d.selection_name,
        'inherited',d.inherited,'componentId',d.component_id,'name',d.component_name,'mappingRevision',d.mapping_revision,
        'outcome',d.outcome,'sourceId',d.source_id,'awardId',d.award_id,'revision',d.award_revision,
        'deliveryId',d.delivery_id,'version',d.delivery_version,'adoptionId',d.adoption_id,'received',nullif(d.received,false))) ORDER BY d.position))
        FROM payroll.trial_element_eligibility d WHERE (d.instance_id,d.trial_id)=(inst,trial) GROUP BY d.trial_id),
        (SELECT '{"eligibility":[]}'::jsonb FROM payroll.trial_original o WHERE (o.instance_id,o.trial_id)=(inst,trial) AND o.eligibility_count=0),'{}'::jsonb)
FROM payroll.trial_original_value(inst,trial) original(v)
$$;
-- +goose StatementEnd
