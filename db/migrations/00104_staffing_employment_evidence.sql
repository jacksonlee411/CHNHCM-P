-- +goose Up
LOCK TABLE staffing.appointment_version,staffing.assignment_segment,staffing.employment_action_revision,
    staffing.duty_observation_revision IN ACCESS EXCLUSIVE MODE;

-- Compare old names and types before conversion. Only the static contract and counts enter errors.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.staffing_field_errors(doc jsonb, shape jsonb, prefix text) RETURNS SETOF text
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE item record; child jsonb; expected text; actual text; scalar text;
BEGIN
    IF doc IS NULL THEN RETURN; END IF;
    IF jsonb_typeof(shape)='object' THEN
        IF jsonb_typeof(doc)='null' THEN RETURN; END IF;
        IF jsonb_typeof(doc)<>'object' THEN RETURN NEXT prefix; RETURN; END IF;
        FOR item IN SELECT * FROM jsonb_each(doc) LOOP
            child:=shape->item.key;
            IF child IS NULL THEN RETURN NEXT prefix||'.'||item.key;
            ELSE RETURN QUERY SELECT * FROM pg_temp.staffing_field_errors(item.value,child,prefix||'.'||item.key); END IF;
        END LOOP;
    ELSIF jsonb_typeof(shape)='array' THEN
        IF jsonb_typeof(doc)='null' THEN RETURN; END IF;
        IF jsonb_typeof(doc)<>'array' THEN RETURN NEXT prefix; RETURN; END IF;
        FOR child IN SELECT value FROM jsonb_array_elements(doc) LOOP
            IF child='null'::jsonb THEN RETURN NEXT prefix||'[]';
            ELSE RETURN QUERY SELECT * FROM pg_temp.staffing_field_errors(child,shape->0,prefix||'[]'); END IF;
        END LOOP;
    ELSE
        expected:=shape#>>'{}'; actual:=jsonb_typeof(doc); scalar:=doc#>>'{}';
        IF actual='null' AND (prefix LIKE '%.displayName' OR prefix LIKE '%.login') THEN RETURN; END IF;
        IF (CASE expected WHEN 'boolean' THEN actual<>'boolean'
            WHEN 'integer' THEN actual<>'number' OR NOT pg_input_is_valid(scalar,'integer')
            WHEN 'uuid' THEN actual<>'string' OR scalar !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            WHEN 'date' THEN actual<>'string' OR scalar !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(scalar,'date')
            ELSE actual<>'string' END) THEN RETURN NEXT prefix; END IF;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ DECLARE problems text;
BEGIN
    WITH invalid(field,identity) AS (
        SELECT bad,t.ctid FROM staffing.appointment_version t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.members,
            '[{"arrival":"date",
                "bu":{"id":"uuid","name":"text"},
                "department":{"id":"uuid","name":"text"},
                "employer":{"id":"uuid","name":"text"},
                "job":{"id":"uuid","name":"text"},"lastDay":"date","line":"uuid",
                "location":{"id":"uuid","name":"text"},"person":"uuid",
                "position":{"id":"uuid","name":"text"},"lineRevision":"uuid"}]'::jsonb,'appointment_version.members') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.assignment_segment t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.adoption,
            '{"coverageSource":"text","departmentId":"text","departmentName":"text","departmentRevision":"text","departmentSource":"text","from":"date","handoverSource":"text","jobId":"text","jobName":"text","jobRevision":"text","jobSource":"text","policy":"text","policyVersion":"text","position":"text","positionName":"text","positionRevision":"text","positionSource":"text","quotaRevision":"text","quotaSource":"text","recruitingCoverage":"text","replenishmentSource":"text","seats":"integer","successionSource":"text","until":"date"}'::jsonb,'assignment_segment.adoption') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.assignment_segment t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.grade_ref,
            '{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"}'::jsonb,'assignment_segment.grade_ref') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.assignment_segment t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.location_ref,
            '{"id":"uuid","name":"text","revision":"uuid","sourceVersion":"text"}'::jsonb,'assignment_segment.location_ref') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.duty_observation_revision t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.fact,
            '{"dispatch":{"line":"uuid","lineRevision":"uuid","source":"text","version":"text"},"dispatchNumber":"text","from":"date","id":"uuid","issuer":"text","number":"text","observedThrough":"date","position":"text","positionName":"text","until":"date","version":"text"}'::jsonb,'duty_observation_revision.fact') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.employment_action_revision t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.adoption,
            '{"department":"text","departmentSource":"text","departmentRevision":"text","originalRevision":"uuid","plannedPosition":"uuid","primaryAssignment":"uuid","primaryEmployment":"uuid","primaryPurpose":"text","reason":"text","state":"text","trialStart":"date",
                "previous":{"action":"uuid","revision":"uuid"},
                "rehireOf":{"action":"uuid","revision":"uuid"},
                "managerExit":{"action":"uuid","revision":"uuid"},
                "noticeRef":{"action":"uuid","revision":"uuid"},
                "requires":{"action":"uuid","department":"text","job":"text","location":"text","position":"text","revision":"uuid"},
                "sources":{"decision":{"line":"uuid","lineRevision":"uuid","source":"text","version":"text"},
                "grade":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},
                "identity":{"documentId":"uuid","documentRevision":"uuid","inspectionRevision":"uuid","personId":"uuid","personVersion":"uuid"},"legal":[{"bindings":["uuid"],"declaration":"uuid","entityName":"text","entityRevision":"uuid","entityVersion":"uuid","from":"date","purposeVersion":"uuid","until":"date"}],
                "offer":{"number":"text","offer":"uuid","version":"text"},"rule":"text","segments":[{"coverageSource":"text","departmentId":"text","departmentName":"text","departmentRevision":"text","departmentSource":"text","from":"date","handoverSource":"text","jobId":"text","jobName":"text","jobRevision":"text","jobSource":"text","policy":"text","policyVersion":"text","position":"text","positionName":"text","positionRevision":"text","positionSource":"text","quotaRevision":"text","quotaSource":"text","recruitingCoverage":"text","replenishmentSource":"text","seats":"integer","successionSource":"text","until":"date"}]},
                "secondary":{"grade":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},"legal":[{"bindings":["uuid"],"declaration":"uuid","entityName":"text","entityRevision":"uuid","entityVersion":"uuid","from":"date","purposeVersion":"uuid","until":"date"}],"relationshipPrimary":"boolean","segments":[{"coverageSource":"text","departmentId":"text","departmentName":"text","departmentRevision":"text","departmentSource":"text","from":"date","handoverSource":"text","jobId":"text","jobName":"text","jobRevision":"text","jobSource":"text","policy":"text","policyVersion":"text","position":"text","positionName":"text","positionRevision":"text","positionSource":"text","quotaRevision":"text","quotaSource":"text","recruitingCoverage":"text","replenishmentSource":"text","seats":"integer","successionSource":"text","until":"date"}]},
                "transfer":{"after":{"department":"text",
                "duty":{"dispatch":{"line":"uuid","lineRevision":"uuid","source":"text","version":"text"},"dispatchNumber":"text","from":"date","id":"uuid","issuer":"text","number":"text","observedThrough":"date","position":"text","positionName":"text","until":"date","version":"text"},"job":"text","position":"text","segments":[{"coverageSource":"text","departmentId":"text","departmentName":"text","departmentRevision":"text","departmentSource":"text","from":"date","handoverSource":"text","jobId":"text","jobName":"text","jobRevision":"text","jobSource":"text","policy":"text","policyVersion":"text","position":"text","positionName":"text","positionRevision":"text","positionSource":"text","quotaRevision":"text","quotaSource":"text","recruitingCoverage":"text","replenishmentSource":"text","seats":"integer","successionSource":"text","until":"date"}],
                "succession":{"assignment":"text","continues":"boolean","from":"date","id":"uuid","name":"text","recordNumber":"integer","sourceVersion":"text","until":"date"}},
                "afterGrade":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},"beforeDepartment":"text","beforeDepartmentName":"text",
                "beforeGrade":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},"beforeJob":"text","beforeJobName":"text","beforePosition":"text","beforePositionName":"text"},
                "locationChange":{"after":{"id":"uuid","name":"text","revision":"uuid","sourceVersion":"text"},
                "before":{"id":"uuid","name":"text","revision":"uuid","sourceVersion":"text"},"legal":[{"bindings":["uuid"],"declaration":"uuid","entityName":"text","entityRevision":"uuid","entityVersion":"uuid","from":"date","purposeVersion":"uuid","until":"date"}],"reason":"text",
                "replaced":{"id":"uuid","name":"text","revision":"uuid","sourceVersion":"text"}},
                "promotion":{"after":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},
                "before":{"id":"uuid","job":"text","jobRevision":"text","jobSource":"text","name":"text","revision":"uuid","sourceVersion":"text"},"department":"text","departmentName":"text","priorSource":"uuid","reason":"text","withdrawal":"text",
                "withdrawalBasis":{"action":"uuid","revision":"uuid"}},
                "probation":{"afterAction":"uuid","afterRevision":"uuid","attribution":"text","department":"text","departmentName":"text","departmentRevision":"text","departmentSource":"text","start":"date"},
                "manager":{"from":"date","manager":"text","name":"text","purpose":"text","recordNumber":"integer","until":"date"},
                "exit":{"date":"date","firstInactive":"date","meaning":"text"}}'::jsonb,'employment_action_revision.adoption') bad
        UNION ALL SELECT bad,t.ctid FROM staffing.employment_action_revision t CROSS JOIN LATERAL pg_temp.staffing_field_errors(t.operator_snapshot,
            '{"displayName":"text","identityEvidence":"text","kind":"text","login":"text","subjectId":"uuid"}'::jsonb,'employment_action_revision.operator_snapshot') bad
    ) SELECT string_agg(field||'='||cnt,', ' ORDER BY field) INTO problems FROM
        (SELECT field,count(DISTINCT identity) cnt FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing unmapped fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.appointment_version ADD COLUMN issuing_transaction xid8 NOT NULL DEFAULT pg_current_xact_id();
ALTER TABLE staffing.employment_action_revision ADD COLUMN issuing_transaction xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE TABLE staffing.appointment_member (
    instance_id uuid NOT NULL, source uuid NOT NULL, version uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
    roster_arrival date, roster_bu_is_object boolean, roster_bu_id uuid, roster_bu_name text,
    roster_department_is_object boolean, roster_department_id uuid,
    roster_department_name text, roster_employer_is_object boolean, roster_employer_id uuid,
    roster_employer_name text, roster_job_is_object boolean, roster_job_id uuid,
    roster_job_name text, roster_last_day date, roster_line uuid,
    roster_location_is_object boolean, roster_location_id uuid, roster_location_name text,
    roster_person uuid, roster_position_is_object boolean, roster_position_id uuid,
    roster_position_name text, roster_line_revision uuid,
    PRIMARY KEY(instance_id,source,version,ordinal),
    FOREIGN KEY(instance_id,source,version) REFERENCES staffing.appointment_version
);

CREATE INDEX appointment_member_person ON staffing.appointment_member(instance_id,source,roster_person,roster_line);

-- +goose StatementBegin
CREATE FUNCTION staffing.appointment_row(p staffing.appointment_member) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
            'arrival',p.roster_arrival, 'lastDay',p.roster_last_day, 'line',p.roster_line,
            'person',p.roster_person, 'lineRevision',p.roster_line_revision))
        || CASE WHEN p.roster_bu_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('bu',CASE WHEN p.roster_bu_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_bu_id, 'name',p.roster_bu_name)) END) END
        || CASE WHEN p.roster_department_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('department',CASE WHEN p.roster_department_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_department_id, 'name',p.roster_department_name)) END) END
        || CASE WHEN p.roster_employer_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('employer',CASE WHEN p.roster_employer_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_employer_id, 'name',p.roster_employer_name)) END) END
        || CASE WHEN p.roster_job_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('job',CASE WHEN p.roster_job_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_job_id, 'name',p.roster_job_name)) END) END
        || CASE WHEN p.roster_location_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('location',CASE WHEN p.roster_location_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_location_id, 'name',p.roster_location_name)) END) END
        || CASE WHEN p.roster_position_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('position',CASE WHEN p.roster_position_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.roster_position_id, 'name',p.roster_position_name)) END) END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_appointment_members(i uuid, original uuid, edition uuid, members jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    INSERT INTO staffing.appointment_member(instance_id,source,version,ordinal,
        roster_arrival, roster_bu_is_object, roster_bu_id, roster_bu_name, roster_department_is_object,
        roster_department_id, roster_department_name, roster_employer_is_object, roster_employer_id,
        roster_employer_name, roster_job_is_object, roster_job_id, roster_job_name, roster_last_day,
        roster_line, roster_location_is_object, roster_location_id, roster_location_name, roster_person,
        roster_position_is_object, roster_position_id, roster_position_name, roster_line_revision)
    SELECT i,original,edition,m.ordinal,
        (m.doc#>>'{arrival}')::date, jsonb_typeof(m.doc#>'{bu}')='object', (m.doc#>>'{bu,id}')::uuid,
        (m.doc#>>'{bu,name}'), jsonb_typeof(m.doc#>'{department}')='object',
        (m.doc#>>'{department,id}')::uuid, (m.doc#>>'{department,name}'),
        jsonb_typeof(m.doc#>'{employer}')='object', (m.doc#>>'{employer,id}')::uuid,
        (m.doc#>>'{employer,name}'), jsonb_typeof(m.doc#>'{job}')='object', (m.doc#>>'{job,id}')::uuid,
        (m.doc#>>'{job,name}'), (m.doc#>>'{lastDay}')::date, (m.doc#>>'{line}')::uuid,
        jsonb_typeof(m.doc#>'{location}')='object', (m.doc#>>'{location,id}')::uuid,
        (m.doc#>>'{location,name}'), (m.doc#>>'{person}')::uuid, jsonb_typeof(m.doc#>'{position}')='object',
        (m.doc#>>'{position,id}')::uuid, (m.doc#>>'{position,name}'), (m.doc#>>'{lineRevision}')::uuid
    FROM jsonb_array_elements(members) WITH ORDINALITY m(doc,ordinal)
$$;
-- +goose StatementEnd

ALTER TABLE staffing.assignment_segment
    ADD COLUMN adopted_coverage_source text, ADD COLUMN adopted_department_id text,
    ADD COLUMN adopted_department_name text, ADD COLUMN adopted_department_revision text,
    ADD COLUMN adopted_department_source text, ADD COLUMN adopted_from date,
    ADD COLUMN adopted_handover_source text, ADD COLUMN adopted_job_id text,
    ADD COLUMN adopted_job_name text, ADD COLUMN adopted_job_revision text,
    ADD COLUMN adopted_job_source text, ADD COLUMN adopted_policy text,
    ADD COLUMN adopted_policy_version text, ADD COLUMN adopted_position text,
    ADD COLUMN adopted_position_name text, ADD COLUMN adopted_position_revision text,
    ADD COLUMN adopted_position_source text, ADD COLUMN adopted_quota_revision text,
    ADD COLUMN adopted_quota_source text, ADD COLUMN adopted_recruiting_coverage text,
    ADD COLUMN adopted_replenishment_source text, ADD COLUMN adopted_seats integer,
    ADD COLUMN adopted_succession_source text, ADD COLUMN adopted_until date,
    ADD COLUMN grade_id uuid, ADD COLUMN grade_job text, ADD COLUMN grade_job_revision text,
    ADD COLUMN grade_job_source text, ADD COLUMN grade_name text,
    ADD COLUMN grade_revision uuid, ADD COLUMN grade_source_version text,
    ADD COLUMN place_id uuid, ADD COLUMN place_name text, ADD COLUMN place_revision uuid,
    ADD COLUMN place_source_version text, ADD COLUMN grade_is_object boolean,
    ADD COLUMN place_is_object boolean;

-- +goose StatementBegin
CREATE FUNCTION staffing.segment_adoption(p staffing.assignment_segment) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
            'coverageSource',p.adopted_coverage_source, 'departmentId',p.adopted_department_id,
            'departmentName',p.adopted_department_name, 'departmentRevision',p.adopted_department_revision,
            'departmentSource',p.adopted_department_source, 'from',p.adopted_from,
            'handoverSource',p.adopted_handover_source, 'jobId',p.adopted_job_id, 'jobName',p.adopted_job_name,
            'jobRevision',p.adopted_job_revision, 'jobSource',p.adopted_job_source, 'policy',p.adopted_policy,
            'policyVersion',p.adopted_policy_version, 'position',p.adopted_position,
            'positionName',p.adopted_position_name, 'positionRevision',p.adopted_position_revision,
            'positionSource',p.adopted_position_source, 'quotaRevision',p.adopted_quota_revision,
            'quotaSource',p.adopted_quota_source, 'recruitingCoverage',p.adopted_recruiting_coverage,
            'replenishmentSource',p.adopted_replenishment_source, 'seats',p.adopted_seats,
            'successionSource',p.adopted_succession_source, 'until',p.adopted_until))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.grade_reference(p staffing.assignment_segment) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.grade_is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'id',p.grade_id, 'job',p.grade_job, 'jobRevision',p.grade_job_revision,
            'jobSource',p.grade_job_source, 'name',p.grade_name, 'revision',p.grade_revision,
            'sourceVersion',p.grade_source_version))) WHEN p.grade_is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.place_reference(p staffing.assignment_segment) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.place_is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'id',p.place_id, 'name',p.place_name, 'revision',p.place_revision,
            'sourceVersion',p.place_source_version))) WHEN p.place_is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

ALTER TABLE staffing.duty_observation_revision
    ADD COLUMN paper_dispatch_is_object boolean, ADD COLUMN paper_dispatch_line uuid,
    ADD COLUMN paper_dispatch_line_revision uuid, ADD COLUMN paper_dispatch_source text,
    ADD COLUMN paper_dispatch_version text, ADD COLUMN paper_dispatch_number text,
    ADD COLUMN paper_from date, ADD COLUMN paper_id uuid, ADD COLUMN paper_issuer text,
    ADD COLUMN paper_number text, ADD COLUMN paper_observed_through date,
    ADD COLUMN paper_position text, ADD COLUMN paper_position_name text,
    ADD COLUMN paper_until date, ADD COLUMN paper_version text;

-- +goose StatementBegin
CREATE FUNCTION staffing.duty_evidence(p staffing.duty_observation_revision) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
            'dispatchNumber',p.paper_dispatch_number, 'from',p.paper_from, 'id',p.paper_id,
            'issuer',p.paper_issuer, 'number',p.paper_number, 'observedThrough',p.paper_observed_through,
            'position',p.paper_position, 'positionName',p.paper_position_name, 'until',p.paper_until,
            'version',p.paper_version))
        || CASE WHEN p.paper_dispatch_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('dispatch',CASE WHEN p.paper_dispatch_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'line',p.paper_dispatch_line, 'lineRevision',p.paper_dispatch_line_revision,
            'source',p.paper_dispatch_source, 'version',p.paper_dispatch_version)) END) END
$$;
-- +goose StatementEnd

ALTER TABLE staffing.employment_action_revision
    ADD COLUMN entry_department text, ADD COLUMN entry_department_source text,
    ADD COLUMN entry_department_revision text, ADD COLUMN entry_original_revision uuid,
    ADD COLUMN entry_planned_position uuid, ADD COLUMN entry_primary_assignment uuid,
    ADD COLUMN entry_primary_employment uuid, ADD COLUMN entry_primary_purpose text,
    ADD COLUMN entry_reason text, ADD COLUMN entry_state text,
    ADD COLUMN entry_trial_start date, ADD COLUMN entry_previous_is_object boolean,
    ADD COLUMN entry_previous_action uuid, ADD COLUMN entry_previous_revision uuid,
    ADD COLUMN entry_rehire_of_is_object boolean, ADD COLUMN entry_rehire_of_action uuid,
    ADD COLUMN entry_rehire_of_revision uuid, ADD COLUMN entry_manager_exit_is_object boolean,
    ADD COLUMN entry_manager_exit_action uuid, ADD COLUMN entry_manager_exit_revision uuid,
    ADD COLUMN entry_notice_ref_is_object boolean, ADD COLUMN entry_notice_ref_action uuid,
    ADD COLUMN entry_notice_ref_revision uuid, ADD COLUMN entry_requires_is_object boolean,
    ADD COLUMN entry_requires_action uuid, ADD COLUMN entry_requires_department text,
    ADD COLUMN entry_requires_job text, ADD COLUMN entry_requires_location text,
    ADD COLUMN entry_requires_position text, ADD COLUMN entry_requires_revision uuid,
    ADD COLUMN operator_display_name_recorded boolean, ADD COLUMN operator_display_name text,
    ADD COLUMN operator_identity_evidence text, ADD COLUMN operator_kind text,
    ADD COLUMN operator_login_recorded boolean, ADD COLUMN operator_login text,
    ADD COLUMN operator_subject_id uuid, ADD COLUMN operator_is_object boolean;

-- +goose StatementBegin
CREATE FUNCTION staffing.operator_evidence(p staffing.employment_action_revision) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.operator_is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'identityEvidence',p.operator_identity_evidence, 'kind',p.operator_kind,
            'subjectId',p.operator_subject_id))
        || CASE WHEN p.operator_display_name_recorded THEN jsonb_build_object('displayName',p.operator_display_name) ELSE '{}'::jsonb END
        || CASE WHEN p.operator_login_recorded THEN jsonb_build_object('login',p.operator_login) ELSE '{}'::jsonb END) WHEN p.operator_is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_legal_period (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL,
    used_for text NOT NULL CHECK(used_for IN ('hire','secondary','location')), ordinal integer NOT NULL CHECK(ordinal>0),
    adopted_bindings_is_list boolean, adopted_declaration uuid, adopted_entity_name text,
    adopted_entity_revision uuid, adopted_entity_version uuid, adopted_from date,
    adopted_purpose_version uuid, adopted_until date,
    PRIMARY KEY(instance_id,action_id,revision,used_for,ordinal),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

CREATE TABLE staffing.action_placement (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL,
    used_for text NOT NULL CHECK(used_for IN ('hire','secondary','transfer')), ordinal integer NOT NULL CHECK(ordinal>0),
    adopted_coverage_source text, adopted_department_id text, adopted_department_name text,
    adopted_department_revision text, adopted_department_source text, adopted_from date,
    adopted_handover_source text, adopted_job_id text, adopted_job_name text,
    adopted_job_revision text, adopted_job_source text, adopted_policy text,
    adopted_policy_version text, adopted_position text, adopted_position_name text,
    adopted_position_revision text, adopted_position_source text,
    adopted_quota_revision text, adopted_quota_source text, adopted_recruiting_coverage text,
    adopted_replenishment_source text, adopted_seats integer, adopted_succession_source text,
    adopted_until date,
    PRIMARY KEY(instance_id,action_id,revision,used_for,ordinal),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

CREATE TABLE staffing.action_legal_binding (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, used_for text NOT NULL,
    period_ordinal integer NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0), binding_id uuid NOT NULL,
    PRIMARY KEY(instance_id,action_id,revision,used_for,period_ordinal,ordinal),
    FOREIGN KEY(instance_id,action_id,revision,used_for,period_ordinal) REFERENCES staffing.action_legal_period
);

-- +goose StatementBegin
CREATE FUNCTION staffing.action_legal_periods(i uuid, a uuid, v uuid, purpose text) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
            'declaration',p.adopted_declaration, 'entityName',p.adopted_entity_name,
            'entityRevision',p.adopted_entity_revision, 'entityVersion',p.adopted_entity_version,
            'from',p.adopted_from, 'purposeVersion',p.adopted_purpose_version, 'until',p.adopted_until))
        || CASE WHEN p.adopted_bindings_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('bindings',CASE WHEN p.adopted_bindings_is_list THEN coalesce((SELECT jsonb_agg(b.binding_id ORDER BY b.ordinal) FROM staffing.action_legal_binding b WHERE (b.instance_id,b.action_id,b.revision,b.used_for,b.period_ordinal)=(p.instance_id,p.action_id,p.revision,p.used_for,p.ordinal)),'[]') END) END) ORDER BY p.ordinal),'[]') FROM staffing.action_legal_period p
    WHERE (p.instance_id,p.action_id,p.revision,p.used_for)=(i,a,v,purpose)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.action_placements(i uuid, a uuid, v uuid, purpose text) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
            'coverageSource',p.adopted_coverage_source, 'departmentId',p.adopted_department_id,
            'departmentName',p.adopted_department_name, 'departmentRevision',p.adopted_department_revision,
            'departmentSource',p.adopted_department_source, 'from',p.adopted_from,
            'handoverSource',p.adopted_handover_source, 'jobId',p.adopted_job_id, 'jobName',p.adopted_job_name,
            'jobRevision',p.adopted_job_revision, 'jobSource',p.adopted_job_source, 'policy',p.adopted_policy,
            'policyVersion',p.adopted_policy_version, 'position',p.adopted_position,
            'positionName',p.adopted_position_name, 'positionRevision',p.adopted_position_revision,
            'positionSource',p.adopted_position_source, 'quotaRevision',p.adopted_quota_revision,
            'quotaSource',p.adopted_quota_source, 'recruitingCoverage',p.adopted_recruiting_coverage,
            'replenishmentSource',p.adopted_replenishment_source, 'seats',p.adopted_seats,
            'successionSource',p.adopted_succession_source, 'until',p.adopted_until))) ORDER BY p.ordinal),'[]') FROM staffing.action_placement p
    WHERE (p.instance_id,p.action_id,p.revision,p.used_for)=(i,a,v,purpose)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_legal_periods(i uuid,a uuid,v uuid,purpose text,docs jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    INSERT INTO staffing.action_legal_period(instance_id,action_id,revision,used_for,ordinal,
        adopted_bindings_is_list, adopted_declaration, adopted_entity_name, adopted_entity_revision,
        adopted_entity_version, adopted_from, adopted_purpose_version, adopted_until)
    SELECT i,a,v,purpose,m.ordinal,
        jsonb_typeof(m.doc#>'{bindings}')='array', (m.doc#>>'{declaration}')::uuid, (m.doc#>>'{entityName}'),
        (m.doc#>>'{entityRevision}')::uuid, (m.doc#>>'{entityVersion}')::uuid, (m.doc#>>'{from}')::date,
        (m.doc#>>'{purposeVersion}')::uuid, (m.doc#>>'{until}')::date
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(docs)='array' THEN docs END) WITH ORDINALITY m(doc,ordinal);
    INSERT INTO staffing.action_legal_binding(instance_id,action_id,revision,used_for,period_ordinal,ordinal,binding_id)
    SELECT i,a,v,purpose,m.ordinal,b.ordinal,b.id::uuid
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(docs)='array' THEN docs END) WITH ORDINALITY m(doc,ordinal)
    CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.doc->'bindings')='array' THEN m.doc->'bindings' END) WITH ORDINALITY b(id,ordinal)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_action_placements(i uuid,a uuid,v uuid,purpose text,docs jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    INSERT INTO staffing.action_placement(instance_id,action_id,revision,used_for,ordinal,
        adopted_coverage_source, adopted_department_id, adopted_department_name, adopted_department_revision,
        adopted_department_source, adopted_from, adopted_handover_source, adopted_job_id, adopted_job_name,
        adopted_job_revision, adopted_job_source, adopted_policy, adopted_policy_version, adopted_position,
        adopted_position_name, adopted_position_revision, adopted_position_source, adopted_quota_revision,
        adopted_quota_source, adopted_recruiting_coverage, adopted_replenishment_source, adopted_seats,
        adopted_succession_source, adopted_until)
    SELECT i,a,v,purpose,m.ordinal,
        (m.doc#>>'{coverageSource}'), (m.doc#>>'{departmentId}'), (m.doc#>>'{departmentName}'),
        (m.doc#>>'{departmentRevision}'), (m.doc#>>'{departmentSource}'), (m.doc#>>'{from}')::date,
        (m.doc#>>'{handoverSource}'), (m.doc#>>'{jobId}'), (m.doc#>>'{jobName}'), (m.doc#>>'{jobRevision}'),
        (m.doc#>>'{jobSource}'), (m.doc#>>'{policy}'), (m.doc#>>'{policyVersion}'), (m.doc#>>'{position}'),
        (m.doc#>>'{positionName}'), (m.doc#>>'{positionRevision}'), (m.doc#>>'{positionSource}'),
        (m.doc#>>'{quotaRevision}'), (m.doc#>>'{quotaSource}'), (m.doc#>>'{recruitingCoverage}'),
        (m.doc#>>'{replenishmentSource}'), (m.doc#>>'{seats}')::integer, (m.doc#>>'{successionSource}'),
        (m.doc#>>'{until}')::date
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(docs)='array' THEN docs END) WITH ORDINALITY m(doc,ordinal)
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_hire_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_decision_is_object boolean, fact_decision_line uuid,
    fact_decision_line_revision uuid, fact_decision_source text, fact_decision_version text,
    fact_grade_is_object boolean, fact_grade_id uuid, fact_grade_job text,
    fact_grade_job_revision text, fact_grade_job_source text, fact_grade_name text,
    fact_grade_revision uuid, fact_grade_source_version text,
    fact_identity_is_object boolean, fact_identity_document_id uuid,
    fact_identity_document_revision uuid, fact_identity_inspection_revision uuid,
    fact_identity_person_id uuid, fact_identity_person_version uuid,
    fact_legal_is_list boolean, fact_offer_is_object boolean, fact_offer_number text,
    fact_offer_offer uuid, fact_offer_version text, fact_rule text,
    fact_segments_is_list boolean,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.hire_evidence(p staffing.action_hire_evidence) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'rule',p.fact_rule))
        || CASE WHEN p.fact_decision_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('decision',CASE WHEN p.fact_decision_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'line',p.fact_decision_line, 'lineRevision',p.fact_decision_line_revision,
            'source',p.fact_decision_source, 'version',p.fact_decision_version)) END) END
        || CASE WHEN p.fact_grade_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('grade',CASE WHEN p.fact_grade_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_grade_id, 'job',p.fact_grade_job, 'jobRevision',p.fact_grade_job_revision,
            'jobSource',p.fact_grade_job_source, 'name',p.fact_grade_name, 'revision',p.fact_grade_revision,
            'sourceVersion',p.fact_grade_source_version)) END) END
        || CASE WHEN p.fact_identity_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('identity',CASE WHEN p.fact_identity_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'documentId',p.fact_identity_document_id, 'documentRevision',p.fact_identity_document_revision,
            'inspectionRevision',p.fact_identity_inspection_revision, 'personId',p.fact_identity_person_id,
            'personVersion',p.fact_identity_person_version)) END) END
        || CASE WHEN p.fact_legal_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('legal',CASE WHEN p.fact_legal_is_list THEN staffing.action_legal_periods(p.instance_id,p.action_id,p.revision,'hire') END) END
        || CASE WHEN p.fact_offer_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('offer',CASE WHEN p.fact_offer_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'number',p.fact_offer_number, 'offer',p.fact_offer_offer, 'version',p.fact_offer_version)) END) END
        || CASE WHEN p.fact_segments_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('segments',CASE WHEN p.fact_segments_is_list THEN staffing.action_placements(p.instance_id,p.action_id,p.revision,'hire') END) END) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_secondary_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_grade_is_object boolean, fact_grade_id uuid, fact_grade_job text,
    fact_grade_job_revision text, fact_grade_job_source text, fact_grade_name text,
    fact_grade_revision uuid, fact_grade_source_version text, fact_legal_is_list boolean,
    fact_relationship_primary boolean, fact_segments_is_list boolean,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.secondary_evidence(p staffing.action_secondary_evidence) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'relationshipPrimary',p.fact_relationship_primary))
        || CASE WHEN p.fact_grade_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('grade',CASE WHEN p.fact_grade_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_grade_id, 'job',p.fact_grade_job, 'jobRevision',p.fact_grade_job_revision,
            'jobSource',p.fact_grade_job_source, 'name',p.fact_grade_name, 'revision',p.fact_grade_revision,
            'sourceVersion',p.fact_grade_source_version)) END) END
        || CASE WHEN p.fact_legal_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('legal',CASE WHEN p.fact_legal_is_list THEN staffing.action_legal_periods(p.instance_id,p.action_id,p.revision,'secondary') END) END
        || CASE WHEN p.fact_segments_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('segments',CASE WHEN p.fact_segments_is_list THEN staffing.action_placements(p.instance_id,p.action_id,p.revision,'secondary') END) END) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_transfer_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_after_is_object boolean, fact_after_department text,
    fact_after_duty_is_object boolean, fact_after_duty_dispatch_is_object boolean,
    fact_after_duty_dispatch_line uuid, fact_after_duty_dispatch_line_revision uuid,
    fact_after_duty_dispatch_source text, fact_after_duty_dispatch_version text,
    fact_after_duty_dispatch_number text, fact_after_duty_from date, fact_after_duty_id uuid,
    fact_after_duty_issuer text, fact_after_duty_number text,
    fact_after_duty_observed_through date, fact_after_duty_position text,
    fact_after_duty_position_name text, fact_after_duty_until date,
    fact_after_duty_version text, fact_after_job text, fact_after_position text,
    fact_after_segments_is_list boolean, fact_after_succession_is_object boolean,
    fact_after_succession_assignment text, fact_after_succession_continues boolean,
    fact_after_succession_from date, fact_after_succession_id uuid,
    fact_after_succession_name text, fact_after_succession_record_number integer,
    fact_after_succession_source_version text, fact_after_succession_until date,
    fact_after_grade_is_object boolean, fact_after_grade_id uuid, fact_after_grade_job text,
    fact_after_grade_job_revision text, fact_after_grade_job_source text,
    fact_after_grade_name text, fact_after_grade_revision uuid,
    fact_after_grade_source_version text, fact_before_department text,
    fact_before_department_name text, fact_before_grade_is_object boolean,
    fact_before_grade_id uuid, fact_before_grade_job text,
    fact_before_grade_job_revision text, fact_before_grade_job_source text,
    fact_before_grade_name text, fact_before_grade_revision uuid,
    fact_before_grade_source_version text, fact_before_job text, fact_before_job_name text,
    fact_before_position text, fact_before_position_name text,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.transfer_evidence(p staffing.action_transfer_evidence) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'beforeDepartment',p.fact_before_department, 'beforeDepartmentName',p.fact_before_department_name,
            'beforeJob',p.fact_before_job, 'beforeJobName',p.fact_before_job_name,
            'beforePosition',p.fact_before_position, 'beforePositionName',p.fact_before_position_name))
        || CASE WHEN p.fact_after_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('after',CASE WHEN p.fact_after_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'department',p.fact_after_department, 'job',p.fact_after_job, 'position',p.fact_after_position))
        || CASE WHEN p.fact_after_duty_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('duty',CASE WHEN p.fact_after_duty_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'dispatchNumber',p.fact_after_duty_dispatch_number, 'from',p.fact_after_duty_from,
            'id',p.fact_after_duty_id, 'issuer',p.fact_after_duty_issuer, 'number',p.fact_after_duty_number,
            'observedThrough',p.fact_after_duty_observed_through, 'position',p.fact_after_duty_position,
            'positionName',p.fact_after_duty_position_name, 'until',p.fact_after_duty_until,
            'version',p.fact_after_duty_version))
        || CASE WHEN p.fact_after_duty_dispatch_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('dispatch',CASE WHEN p.fact_after_duty_dispatch_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'line',p.fact_after_duty_dispatch_line, 'lineRevision',p.fact_after_duty_dispatch_line_revision,
            'source',p.fact_after_duty_dispatch_source, 'version',p.fact_after_duty_dispatch_version)) END) END END) END
        || CASE WHEN p.fact_after_segments_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('segments',CASE WHEN p.fact_after_segments_is_list THEN staffing.action_placements(p.instance_id,p.action_id,p.revision,'transfer') END) END
        || CASE WHEN p.fact_after_succession_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('succession',CASE WHEN p.fact_after_succession_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'assignment',p.fact_after_succession_assignment, 'continues',p.fact_after_succession_continues,
            'from',p.fact_after_succession_from, 'id',p.fact_after_succession_id,
            'name',p.fact_after_succession_name, 'recordNumber',p.fact_after_succession_record_number,
            'sourceVersion',p.fact_after_succession_source_version, 'until',p.fact_after_succession_until)) END) END END) END
        || CASE WHEN p.fact_after_grade_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('afterGrade',CASE WHEN p.fact_after_grade_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_after_grade_id, 'job',p.fact_after_grade_job,
            'jobRevision',p.fact_after_grade_job_revision, 'jobSource',p.fact_after_grade_job_source,
            'name',p.fact_after_grade_name, 'revision',p.fact_after_grade_revision,
            'sourceVersion',p.fact_after_grade_source_version)) END) END
        || CASE WHEN p.fact_before_grade_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('beforeGrade',CASE WHEN p.fact_before_grade_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_before_grade_id, 'job',p.fact_before_grade_job,
            'jobRevision',p.fact_before_grade_job_revision, 'jobSource',p.fact_before_grade_job_source,
            'name',p.fact_before_grade_name, 'revision',p.fact_before_grade_revision,
            'sourceVersion',p.fact_before_grade_source_version)) END) END) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_location_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_after_is_object boolean, fact_after_id uuid, fact_after_name text,
    fact_after_revision uuid, fact_after_source_version text, fact_before_is_object boolean,
    fact_before_id uuid, fact_before_name text, fact_before_revision uuid,
    fact_before_source_version text, fact_legal_is_list boolean, fact_reason text,
    fact_replaced_is_object boolean, fact_replaced_id uuid, fact_replaced_name text,
    fact_replaced_revision uuid, fact_replaced_source_version text,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.location_evidence(p staffing.action_location_evidence) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'reason',p.fact_reason))
        || CASE WHEN p.fact_after_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('after',CASE WHEN p.fact_after_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_after_id, 'name',p.fact_after_name, 'revision',p.fact_after_revision,
            'sourceVersion',p.fact_after_source_version)) END) END
        || CASE WHEN p.fact_before_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('before',CASE WHEN p.fact_before_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_before_id, 'name',p.fact_before_name, 'revision',p.fact_before_revision,
            'sourceVersion',p.fact_before_source_version)) END) END
        || CASE WHEN p.fact_legal_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('legal',CASE WHEN p.fact_legal_is_list THEN staffing.action_legal_periods(p.instance_id,p.action_id,p.revision,'location') END) END
        || CASE WHEN p.fact_replaced_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('replaced',CASE WHEN p.fact_replaced_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_replaced_id, 'name',p.fact_replaced_name, 'revision',p.fact_replaced_revision,
            'sourceVersion',p.fact_replaced_source_version)) END) END) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_promotion_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_after_is_object boolean, fact_after_id uuid, fact_after_job text,
    fact_after_job_revision text, fact_after_job_source text, fact_after_name text,
    fact_after_revision uuid, fact_after_source_version text, fact_before_is_object boolean,
    fact_before_id uuid, fact_before_job text, fact_before_job_revision text,
    fact_before_job_source text, fact_before_name text, fact_before_revision uuid,
    fact_before_source_version text, fact_department text, fact_department_name text,
    fact_prior_source uuid, fact_reason text, fact_withdrawal text,
    fact_withdrawal_basis_is_object boolean, fact_withdrawal_basis_action uuid,
    fact_withdrawal_basis_revision uuid,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.promotion_evidence(p staffing.action_promotion_evidence) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'department',p.fact_department, 'departmentName',p.fact_department_name,
            'priorSource',p.fact_prior_source, 'reason',p.fact_reason, 'withdrawal',p.fact_withdrawal))
        || CASE WHEN p.fact_after_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('after',CASE WHEN p.fact_after_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_after_id, 'job',p.fact_after_job, 'jobRevision',p.fact_after_job_revision,
            'jobSource',p.fact_after_job_source, 'name',p.fact_after_name, 'revision',p.fact_after_revision,
            'sourceVersion',p.fact_after_source_version)) END) END
        || CASE WHEN p.fact_before_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('before',CASE WHEN p.fact_before_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'id',p.fact_before_id, 'job',p.fact_before_job, 'jobRevision',p.fact_before_job_revision,
            'jobSource',p.fact_before_job_source, 'name',p.fact_before_name, 'revision',p.fact_before_revision,
            'sourceVersion',p.fact_before_source_version)) END) END
        || CASE WHEN p.fact_withdrawal_basis_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('withdrawalBasis',CASE WHEN p.fact_withdrawal_basis_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',p.fact_withdrawal_basis_action, 'revision',p.fact_withdrawal_basis_revision)) END) END) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_probation_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_after_action uuid, fact_after_revision uuid, fact_attribution text,
    fact_department text, fact_department_name text, fact_department_revision text,
    fact_department_source text, fact_start date,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.probation_evidence(p staffing.action_probation_evidence) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'afterAction',p.fact_after_action, 'afterRevision',p.fact_after_revision,
            'attribution',p.fact_attribution, 'department',p.fact_department,
            'departmentName',p.fact_department_name, 'departmentRevision',p.fact_department_revision,
            'departmentSource',p.fact_department_source, 'start',p.fact_start))) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_manager_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_from date, fact_manager text, fact_name text, fact_purpose text,
    fact_record_number integer, fact_until date,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.manager_evidence(p staffing.action_manager_evidence) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'from',p.fact_from, 'manager',p.fact_manager, 'name',p.fact_name, 'purpose',p.fact_purpose,
            'recordNumber',p.fact_record_number, 'until',p.fact_until))) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

CREATE TABLE staffing.action_exit_evidence (
    instance_id uuid NOT NULL, action_id uuid NOT NULL, revision uuid NOT NULL, is_object boolean NOT NULL,
    fact_date date, fact_first_inactive date, fact_meaning text,
    PRIMARY KEY(instance_id,action_id,revision),
    FOREIGN KEY (instance_id,action_id,revision) REFERENCES staffing.employment_action_revision(instance_id,action_id,revision)
);

-- +goose StatementBegin
CREATE FUNCTION staffing.exit_evidence(p staffing.action_exit_evidence) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.is_object THEN (jsonb_strip_nulls(jsonb_build_object(
            'date',p.fact_date, 'firstInactive',p.fact_first_inactive, 'meaning',p.fact_meaning))) WHEN p.is_object IS FALSE THEN 'null'::jsonb END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_action_details(i uuid,a uuid,v uuid,form jsonb) RETURNS void
LANGUAGE plpgsql VOLATILE AS $$
DECLARE doc jsonb;
BEGIN
    IF form ? 'sources' THEN
        doc := form->'sources';
        INSERT INTO staffing.action_hire_evidence(instance_id,action_id,revision,is_object,
            fact_decision_is_object, fact_decision_line, fact_decision_line_revision, fact_decision_source,
        fact_decision_version, fact_grade_is_object, fact_grade_id, fact_grade_job, fact_grade_job_revision,
        fact_grade_job_source, fact_grade_name, fact_grade_revision, fact_grade_source_version,
        fact_identity_is_object, fact_identity_document_id, fact_identity_document_revision,
        fact_identity_inspection_revision, fact_identity_person_id, fact_identity_person_version,
        fact_legal_is_list, fact_offer_is_object, fact_offer_number, fact_offer_offer, fact_offer_version,
        fact_rule, fact_segments_is_list)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            jsonb_typeof(doc#>'{decision}')='object', (doc#>>'{decision,line}')::uuid,
        (doc#>>'{decision,lineRevision}')::uuid, (doc#>>'{decision,source}'), (doc#>>'{decision,version}'),
        jsonb_typeof(doc#>'{grade}')='object', (doc#>>'{grade,id}')::uuid, (doc#>>'{grade,job}'),
        (doc#>>'{grade,jobRevision}'), (doc#>>'{grade,jobSource}'), (doc#>>'{grade,name}'),
        (doc#>>'{grade,revision}')::uuid, (doc#>>'{grade,sourceVersion}'),
        jsonb_typeof(doc#>'{identity}')='object', (doc#>>'{identity,documentId}')::uuid,
        (doc#>>'{identity,documentRevision}')::uuid, (doc#>>'{identity,inspectionRevision}')::uuid,
        (doc#>>'{identity,personId}')::uuid, (doc#>>'{identity,personVersion}')::uuid,
        jsonb_typeof(doc#>'{legal}')='array', jsonb_typeof(doc#>'{offer}')='object', (doc#>>'{offer,number}'),
        (doc#>>'{offer,offer}')::uuid, (doc#>>'{offer,version}'), (doc#>>'{rule}'),
        jsonb_typeof(doc#>'{segments}')='array');
        PERFORM staffing.record_legal_periods(i,a,v,'hire',doc->'legal');
        PERFORM staffing.record_action_placements(i,a,v,'hire',doc->'segments');
    END IF;
    IF form ? 'secondary' THEN
        doc := form->'secondary';
        INSERT INTO staffing.action_secondary_evidence(instance_id,action_id,revision,is_object,
            fact_grade_is_object, fact_grade_id, fact_grade_job, fact_grade_job_revision, fact_grade_job_source,
        fact_grade_name, fact_grade_revision, fact_grade_source_version, fact_legal_is_list,
        fact_relationship_primary, fact_segments_is_list)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            jsonb_typeof(doc#>'{grade}')='object', (doc#>>'{grade,id}')::uuid, (doc#>>'{grade,job}'),
        (doc#>>'{grade,jobRevision}'), (doc#>>'{grade,jobSource}'), (doc#>>'{grade,name}'),
        (doc#>>'{grade,revision}')::uuid, (doc#>>'{grade,sourceVersion}'),
        jsonb_typeof(doc#>'{legal}')='array', (doc#>>'{relationshipPrimary}')::boolean,
        jsonb_typeof(doc#>'{segments}')='array');
        PERFORM staffing.record_legal_periods(i,a,v,'secondary',doc->'legal');
        PERFORM staffing.record_action_placements(i,a,v,'secondary',doc->'segments');
    END IF;
    IF form ? 'transfer' THEN
        doc := form->'transfer';
        INSERT INTO staffing.action_transfer_evidence(instance_id,action_id,revision,is_object,
            fact_after_is_object, fact_after_department, fact_after_duty_is_object,
        fact_after_duty_dispatch_is_object, fact_after_duty_dispatch_line,
        fact_after_duty_dispatch_line_revision, fact_after_duty_dispatch_source,
        fact_after_duty_dispatch_version, fact_after_duty_dispatch_number, fact_after_duty_from,
        fact_after_duty_id, fact_after_duty_issuer, fact_after_duty_number, fact_after_duty_observed_through,
        fact_after_duty_position, fact_after_duty_position_name, fact_after_duty_until,
        fact_after_duty_version, fact_after_job, fact_after_position, fact_after_segments_is_list,
        fact_after_succession_is_object, fact_after_succession_assignment, fact_after_succession_continues,
        fact_after_succession_from, fact_after_succession_id, fact_after_succession_name,
        fact_after_succession_record_number, fact_after_succession_source_version,
        fact_after_succession_until, fact_after_grade_is_object, fact_after_grade_id, fact_after_grade_job,
        fact_after_grade_job_revision, fact_after_grade_job_source, fact_after_grade_name,
        fact_after_grade_revision, fact_after_grade_source_version, fact_before_department,
        fact_before_department_name, fact_before_grade_is_object, fact_before_grade_id, fact_before_grade_job,
        fact_before_grade_job_revision, fact_before_grade_job_source, fact_before_grade_name,
        fact_before_grade_revision, fact_before_grade_source_version, fact_before_job, fact_before_job_name,
        fact_before_position, fact_before_position_name)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            jsonb_typeof(doc#>'{after}')='object', (doc#>>'{after,department}'),
        jsonb_typeof(doc#>'{after,duty}')='object', jsonb_typeof(doc#>'{after,duty,dispatch}')='object',
        (doc#>>'{after,duty,dispatch,line}')::uuid, (doc#>>'{after,duty,dispatch,lineRevision}')::uuid,
        (doc#>>'{after,duty,dispatch,source}'), (doc#>>'{after,duty,dispatch,version}'),
        (doc#>>'{after,duty,dispatchNumber}'), (doc#>>'{after,duty,from}')::date,
        (doc#>>'{after,duty,id}')::uuid, (doc#>>'{after,duty,issuer}'), (doc#>>'{after,duty,number}'),
        (doc#>>'{after,duty,observedThrough}')::date, (doc#>>'{after,duty,position}'),
        (doc#>>'{after,duty,positionName}'), (doc#>>'{after,duty,until}')::date,
        (doc#>>'{after,duty,version}'), (doc#>>'{after,job}'), (doc#>>'{after,position}'),
        jsonb_typeof(doc#>'{after,segments}')='array', jsonb_typeof(doc#>'{after,succession}')='object',
        (doc#>>'{after,succession,assignment}'), (doc#>>'{after,succession,continues}')::boolean,
        (doc#>>'{after,succession,from}')::date, (doc#>>'{after,succession,id}')::uuid,
        (doc#>>'{after,succession,name}'), (doc#>>'{after,succession,recordNumber}')::integer,
        (doc#>>'{after,succession,sourceVersion}'), (doc#>>'{after,succession,until}')::date,
        jsonb_typeof(doc#>'{afterGrade}')='object', (doc#>>'{afterGrade,id}')::uuid,
        (doc#>>'{afterGrade,job}'), (doc#>>'{afterGrade,jobRevision}'), (doc#>>'{afterGrade,jobSource}'),
        (doc#>>'{afterGrade,name}'), (doc#>>'{afterGrade,revision}')::uuid,
        (doc#>>'{afterGrade,sourceVersion}'), (doc#>>'{beforeDepartment}'), (doc#>>'{beforeDepartmentName}'),
        jsonb_typeof(doc#>'{beforeGrade}')='object', (doc#>>'{beforeGrade,id}')::uuid,
        (doc#>>'{beforeGrade,job}'), (doc#>>'{beforeGrade,jobRevision}'), (doc#>>'{beforeGrade,jobSource}'),
        (doc#>>'{beforeGrade,name}'), (doc#>>'{beforeGrade,revision}')::uuid,
        (doc#>>'{beforeGrade,sourceVersion}'), (doc#>>'{beforeJob}'), (doc#>>'{beforeJobName}'),
        (doc#>>'{beforePosition}'), (doc#>>'{beforePositionName}'));
        PERFORM staffing.record_action_placements(i,a,v,'transfer',doc#>'{after,segments}');
    END IF;
    IF form ? 'locationChange' THEN
        doc := form->'locationChange';
        INSERT INTO staffing.action_location_evidence(instance_id,action_id,revision,is_object,
            fact_after_is_object, fact_after_id, fact_after_name, fact_after_revision, fact_after_source_version,
        fact_before_is_object, fact_before_id, fact_before_name, fact_before_revision,
        fact_before_source_version, fact_legal_is_list, fact_reason, fact_replaced_is_object,
        fact_replaced_id, fact_replaced_name, fact_replaced_revision, fact_replaced_source_version)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            jsonb_typeof(doc#>'{after}')='object', (doc#>>'{after,id}')::uuid, (doc#>>'{after,name}'),
        (doc#>>'{after,revision}')::uuid, (doc#>>'{after,sourceVersion}'),
        jsonb_typeof(doc#>'{before}')='object', (doc#>>'{before,id}')::uuid, (doc#>>'{before,name}'),
        (doc#>>'{before,revision}')::uuid, (doc#>>'{before,sourceVersion}'),
        jsonb_typeof(doc#>'{legal}')='array', (doc#>>'{reason}'), jsonb_typeof(doc#>'{replaced}')='object',
        (doc#>>'{replaced,id}')::uuid, (doc#>>'{replaced,name}'), (doc#>>'{replaced,revision}')::uuid,
        (doc#>>'{replaced,sourceVersion}'));
        PERFORM staffing.record_legal_periods(i,a,v,'location',doc->'legal');
    END IF;
    IF form ? 'promotion' THEN
        doc := form->'promotion';
        INSERT INTO staffing.action_promotion_evidence(instance_id,action_id,revision,is_object,
            fact_after_is_object, fact_after_id, fact_after_job, fact_after_job_revision, fact_after_job_source,
        fact_after_name, fact_after_revision, fact_after_source_version, fact_before_is_object,
        fact_before_id, fact_before_job, fact_before_job_revision, fact_before_job_source, fact_before_name,
        fact_before_revision, fact_before_source_version, fact_department, fact_department_name,
        fact_prior_source, fact_reason, fact_withdrawal, fact_withdrawal_basis_is_object,
        fact_withdrawal_basis_action, fact_withdrawal_basis_revision)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            jsonb_typeof(doc#>'{after}')='object', (doc#>>'{after,id}')::uuid, (doc#>>'{after,job}'),
        (doc#>>'{after,jobRevision}'), (doc#>>'{after,jobSource}'), (doc#>>'{after,name}'),
        (doc#>>'{after,revision}')::uuid, (doc#>>'{after,sourceVersion}'),
        jsonb_typeof(doc#>'{before}')='object', (doc#>>'{before,id}')::uuid, (doc#>>'{before,job}'),
        (doc#>>'{before,jobRevision}'), (doc#>>'{before,jobSource}'), (doc#>>'{before,name}'),
        (doc#>>'{before,revision}')::uuid, (doc#>>'{before,sourceVersion}'), (doc#>>'{department}'),
        (doc#>>'{departmentName}'), (doc#>>'{priorSource}')::uuid, (doc#>>'{reason}'), (doc#>>'{withdrawal}'),
        jsonb_typeof(doc#>'{withdrawalBasis}')='object', (doc#>>'{withdrawalBasis,action}')::uuid,
        (doc#>>'{withdrawalBasis,revision}')::uuid);
    END IF;
    IF form ? 'probation' THEN
        doc := form->'probation';
        INSERT INTO staffing.action_probation_evidence(instance_id,action_id,revision,is_object,
            fact_after_action, fact_after_revision, fact_attribution, fact_department, fact_department_name,
        fact_department_revision, fact_department_source, fact_start)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            (doc#>>'{afterAction}')::uuid, (doc#>>'{afterRevision}')::uuid, (doc#>>'{attribution}'),
        (doc#>>'{department}'), (doc#>>'{departmentName}'), (doc#>>'{departmentRevision}'),
        (doc#>>'{departmentSource}'), (doc#>>'{start}')::date);
    END IF;
    IF form ? 'manager' THEN
        doc := form->'manager';
        INSERT INTO staffing.action_manager_evidence(instance_id,action_id,revision,is_object,
            fact_from, fact_manager, fact_name, fact_purpose, fact_record_number, fact_until)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            (doc#>>'{from}')::date, (doc#>>'{manager}'), (doc#>>'{name}'), (doc#>>'{purpose}'),
        (doc#>>'{recordNumber}')::integer, (doc#>>'{until}')::date);
    END IF;
    IF form ? 'exit' THEN
        doc := form->'exit';
        INSERT INTO staffing.action_exit_evidence(instance_id,action_id,revision,is_object,
            fact_date, fact_first_inactive, fact_meaning)
        VALUES(i,a,v,jsonb_typeof(doc)='object',
            (doc#>>'{date}')::date, (doc#>>'{firstInactive}')::date, (doc#>>'{meaning}'));
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.action_evidence(r staffing.employment_action_revision) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
            'department',r.entry_department, 'departmentSource',r.entry_department_source,
            'departmentRevision',r.entry_department_revision, 'originalRevision',r.entry_original_revision,
            'plannedPosition',r.entry_planned_position, 'primaryAssignment',r.entry_primary_assignment,
            'primaryEmployment',r.entry_primary_employment, 'primaryPurpose',r.entry_primary_purpose,
            'reason',r.entry_reason, 'state',r.entry_state, 'trialStart',r.entry_trial_start))
        || CASE WHEN r.entry_previous_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('previous',CASE WHEN r.entry_previous_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',r.entry_previous_action, 'revision',r.entry_previous_revision)) END) END
        || CASE WHEN r.entry_rehire_of_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('rehireOf',CASE WHEN r.entry_rehire_of_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',r.entry_rehire_of_action, 'revision',r.entry_rehire_of_revision)) END) END
        || CASE WHEN r.entry_manager_exit_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('managerExit',CASE WHEN r.entry_manager_exit_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',r.entry_manager_exit_action, 'revision',r.entry_manager_exit_revision)) END) END
        || CASE WHEN r.entry_notice_ref_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('noticeRef',CASE WHEN r.entry_notice_ref_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',r.entry_notice_ref_action, 'revision',r.entry_notice_ref_revision)) END) END
        || CASE WHEN r.entry_requires_is_object IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('requires',CASE WHEN r.entry_requires_is_object THEN jsonb_strip_nulls(jsonb_build_object(
            'action',r.entry_requires_action, 'department',r.entry_requires_department,
            'job',r.entry_requires_job, 'location',r.entry_requires_location,
            'position',r.entry_requires_position, 'revision',r.entry_requires_revision)) END) END
        || coalesce((SELECT jsonb_build_object('sources',staffing.hire_evidence(p)) FROM staffing.action_hire_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('secondary',staffing.secondary_evidence(p)) FROM staffing.action_secondary_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('transfer',staffing.transfer_evidence(p)) FROM staffing.action_transfer_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('locationChange',staffing.location_evidence(p)) FROM staffing.action_location_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('promotion',staffing.promotion_evidence(p)) FROM staffing.action_promotion_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('probation',staffing.probation_evidence(p)) FROM staffing.action_probation_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('manager',staffing.manager_evidence(p)) FROM staffing.action_manager_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
        || coalesce((SELECT jsonb_build_object('exit',staffing.exit_evidence(p)) FROM staffing.action_exit_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)),'{}')
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    PERFORM staffing.record_appointment_members(instance_id,source,version,members) FROM staffing.appointment_version;
    PERFORM staffing.record_action_details(instance_id,action_id,revision,adoption) FROM staffing.employment_action_revision;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact;

UPDATE staffing.assignment_segment SET
    adopted_coverage_source=(adoption#>>'{coverageSource}'),
    adopted_department_id=(adoption#>>'{departmentId}'),
    adopted_department_name=(adoption#>>'{departmentName}'),
    adopted_department_revision=(adoption#>>'{departmentRevision}'),
    adopted_department_source=(adoption#>>'{departmentSource}'), adopted_from=(adoption#>>'{from}')::date,
    adopted_handover_source=(adoption#>>'{handoverSource}'), adopted_job_id=(adoption#>>'{jobId}'),
    adopted_job_name=(adoption#>>'{jobName}'), adopted_job_revision=(adoption#>>'{jobRevision}'),
    adopted_job_source=(adoption#>>'{jobSource}'), adopted_policy=(adoption#>>'{policy}'),
    adopted_policy_version=(adoption#>>'{policyVersion}'), adopted_position=(adoption#>>'{position}'),
    adopted_position_name=(adoption#>>'{positionName}'),
    adopted_position_revision=(adoption#>>'{positionRevision}'),
    adopted_position_source=(adoption#>>'{positionSource}'),
    adopted_quota_revision=(adoption#>>'{quotaRevision}'),
    adopted_quota_source=(adoption#>>'{quotaSource}'),
    adopted_recruiting_coverage=(adoption#>>'{recruitingCoverage}'),
    adopted_replenishment_source=(adoption#>>'{replenishmentSource}'),
    adopted_seats=(adoption#>>'{seats}')::integer,
    adopted_succession_source=(adoption#>>'{successionSource}'), adopted_until=(adoption#>>'{until}')::date,
    grade_id=(grade_ref#>>'{id}')::uuid, grade_job=(grade_ref#>>'{job}'),
    grade_job_revision=(grade_ref#>>'{jobRevision}'), grade_job_source=(grade_ref#>>'{jobSource}'),
    grade_name=(grade_ref#>>'{name}'), grade_revision=(grade_ref#>>'{revision}')::uuid,
    grade_source_version=(grade_ref#>>'{sourceVersion}'), place_id=(location_ref#>>'{id}')::uuid,
    place_name=(location_ref#>>'{name}'), place_revision=(location_ref#>>'{revision}')::uuid,
    place_source_version=(location_ref#>>'{sourceVersion}'),
    place_is_object=jsonb_typeof(location_ref)='object', grade_is_object=jsonb_typeof(grade_ref)='object';

ALTER TABLE staffing.assignment_segment ENABLE TRIGGER immutable_fact;

ALTER TABLE staffing.duty_observation_revision DISABLE TRIGGER immutable_fact;

UPDATE staffing.duty_observation_revision SET
    paper_dispatch_is_object=jsonb_typeof(fact#>'{dispatch}')='object',
    paper_dispatch_line=(fact#>>'{dispatch,line}')::uuid,
    paper_dispatch_line_revision=(fact#>>'{dispatch,lineRevision}')::uuid,
    paper_dispatch_source=(fact#>>'{dispatch,source}'),
    paper_dispatch_version=(fact#>>'{dispatch,version}'), paper_dispatch_number=(fact#>>'{dispatchNumber}'),
    paper_from=(fact#>>'{from}')::date, paper_id=(fact#>>'{id}')::uuid, paper_issuer=(fact#>>'{issuer}'),
    paper_number=(fact#>>'{number}'), paper_observed_through=(fact#>>'{observedThrough}')::date,
    paper_position=(fact#>>'{position}'), paper_position_name=(fact#>>'{positionName}'),
    paper_until=(fact#>>'{until}')::date, paper_version=(fact#>>'{version}');

ALTER TABLE staffing.duty_observation_revision ENABLE TRIGGER immutable_fact;

ALTER TABLE staffing.employment_action_revision DISABLE TRIGGER immutable_fact;

UPDATE staffing.employment_action_revision SET
    entry_department=(adoption#>>'{department}'), entry_department_source=(adoption#>>'{departmentSource}'),
    entry_department_revision=(adoption#>>'{departmentRevision}'),
    entry_original_revision=(adoption#>>'{originalRevision}')::uuid,
    entry_planned_position=(adoption#>>'{plannedPosition}')::uuid,
    entry_primary_assignment=(adoption#>>'{primaryAssignment}')::uuid,
    entry_primary_employment=(adoption#>>'{primaryEmployment}')::uuid,
    entry_primary_purpose=(adoption#>>'{primaryPurpose}'), entry_reason=(adoption#>>'{reason}'),
    entry_state=(adoption#>>'{state}'), entry_trial_start=(adoption#>>'{trialStart}')::date,
    entry_previous_is_object=jsonb_typeof(adoption#>'{previous}')='object',
    entry_previous_action=(adoption#>>'{previous,action}')::uuid,
    entry_previous_revision=(adoption#>>'{previous,revision}')::uuid,
    entry_rehire_of_is_object=jsonb_typeof(adoption#>'{rehireOf}')='object',
    entry_rehire_of_action=(adoption#>>'{rehireOf,action}')::uuid,
    entry_rehire_of_revision=(adoption#>>'{rehireOf,revision}')::uuid,
    entry_manager_exit_is_object=jsonb_typeof(adoption#>'{managerExit}')='object',
    entry_manager_exit_action=(adoption#>>'{managerExit,action}')::uuid,
    entry_manager_exit_revision=(adoption#>>'{managerExit,revision}')::uuid,
    entry_notice_ref_is_object=jsonb_typeof(adoption#>'{noticeRef}')='object',
    entry_notice_ref_action=(adoption#>>'{noticeRef,action}')::uuid,
    entry_notice_ref_revision=(adoption#>>'{noticeRef,revision}')::uuid,
    entry_requires_is_object=jsonb_typeof(adoption#>'{requires}')='object',
    entry_requires_action=(adoption#>>'{requires,action}')::uuid,
    entry_requires_department=(adoption#>>'{requires,department}'),
    entry_requires_job=(adoption#>>'{requires,job}'),
    entry_requires_location=(adoption#>>'{requires,location}'),
    entry_requires_position=(adoption#>>'{requires,position}'),
    entry_requires_revision=(adoption#>>'{requires,revision}')::uuid,
    operator_display_name_recorded=(operator_snapshot#>'{displayName}') IS NOT NULL,
    operator_display_name=(operator_snapshot#>>'{displayName}'),
    operator_identity_evidence=(operator_snapshot#>>'{identityEvidence}'),
    operator_kind=(operator_snapshot#>>'{kind}'),
    operator_login_recorded=(operator_snapshot#>'{login}') IS NOT NULL,
    operator_login=(operator_snapshot#>>'{login}'),
    operator_subject_id=(operator_snapshot#>>'{subjectId}')::uuid,
    operator_is_object=jsonb_typeof(operator_snapshot)='object';

ALTER TABLE staffing.employment_action_revision ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE problems text;
BEGIN
    WITH invalid(field) AS (
        SELECT 'appointment_version.members' FROM staffing.appointment_version p WHERE p.members IS DISTINCT FROM
          (SELECT coalesce(jsonb_agg(staffing.appointment_row(m) ORDER BY m.ordinal),'[]') FROM staffing.appointment_member m
           WHERE (m.instance_id,m.source,m.version)=(p.instance_id,p.source,p.version))
        UNION ALL SELECT 'assignment_segment.adoption' FROM staffing.assignment_segment p WHERE p.adoption IS DISTINCT FROM staffing.segment_adoption(p)
        UNION ALL SELECT 'assignment_segment.grade_ref' FROM staffing.assignment_segment p WHERE p.grade_ref IS DISTINCT FROM staffing.grade_reference(p)
        UNION ALL SELECT 'assignment_segment.location_ref' FROM staffing.assignment_segment p WHERE p.location_ref IS DISTINCT FROM staffing.place_reference(p)
        UNION ALL SELECT 'duty_observation_revision.fact' FROM staffing.duty_observation_revision p WHERE p.fact IS DISTINCT FROM staffing.duty_evidence(p)
        UNION ALL SELECT 'employment_action_revision.adoption' FROM staffing.employment_action_revision p WHERE p.adoption IS DISTINCT FROM staffing.action_evidence(p)
        UNION ALL SELECT 'employment_action_revision.operator_snapshot' FROM staffing.employment_action_revision p WHERE p.operator_snapshot IS DISTINCT FROM staffing.operator_evidence(p)
    ) SELECT string_agg(field||'='||cnt,', ' ORDER BY field) INTO problems FROM
        (SELECT field,count(*) cnt FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing reconciliation (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

DROP INDEX staffing.assignment_segment_position_use;
ALTER TABLE staffing.appointment_version DROP COLUMN members;
ALTER TABLE staffing.assignment_segment DROP COLUMN adoption, DROP COLUMN grade_ref, DROP COLUMN location_ref;
ALTER TABLE staffing.duty_observation_revision DROP COLUMN fact;
ALTER TABLE staffing.employment_action_revision DROP COLUMN adoption, DROP COLUMN operator_snapshot;
CREATE INDEX assignment_segment_position_use ON staffing.assignment_segment(instance_id,adopted_position)
    WHERE coalesce(adopted_position,'')<>'';

-- +goose StatementBegin
CREATE FUNCTION staffing.seal_employment_detail() RETURNS trigger
LANGUAGE plpgsql VOLATILE AS $$
BEGIN
    IF TG_TABLE_NAME='appointment_member' THEN
        IF EXISTS(SELECT FROM staffing.appointment_version p WHERE (p.instance_id,p.source,p.version)=(NEW.instance_id,NEW.source,NEW.version)
                  AND p.issuing_transaction=pg_current_xact_id()) THEN RETURN NEW; END IF;
    ELSE
        IF EXISTS(SELECT FROM staffing.employment_action_revision p WHERE (p.instance_id,p.action_id,p.revision)=(NEW.instance_id,NEW.action_id,NEW.revision)
                  AND p.issuing_transaction=pg_current_xact_id()) THEN RETURN NEW; END IF;
    END IF;
    RAISE EXCEPTION 'original employment revision already sealed';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ DECLARE tab text;
BEGIN
    FOREACH tab IN ARRAY ARRAY['appointment_member', 'action_legal_period', 'action_legal_binding', 'action_placement',
        'action_hire_evidence', 'action_secondary_evidence', 'action_transfer_evidence',
        'action_location_evidence', 'action_promotion_evidence', 'action_probation_evidence',
        'action_manager_evidence', 'action_exit_evidence'] LOOP
        EXECUTE format('CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON staffing.%I FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact()',tab);
        EXECUTE format('CREATE TRIGGER seal_original BEFORE INSERT ON staffing.%I FOR EACH ROW EXECUTE FUNCTION staffing.seal_employment_detail()',tab);
        EXECUTE format('GRANT SELECT,INSERT ON staffing.%I TO chnhcm_app',tab);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_action_revision(i uuid,assn uuid,a uuid,v uuid,prior uuid,day date,op text,notice_text text,subject uuid,recorded timestamptz,operator_form jsonb,form jsonb) RETURNS void
LANGUAGE plpgsql VOLATILE AS $$
BEGIN
    INSERT INTO staffing.employment_action_revision(instance_id,assignment_id,action_id,revision,previous_revision,
        business_date,operation,notice,actor,recorded_at,operator_is_object,
        operator_display_name_recorded, operator_display_name, operator_identity_evidence, operator_kind,
        operator_login_recorded, operator_login, operator_subject_id, entry_department,
        entry_department_source, entry_department_revision, entry_original_revision, entry_planned_position,
        entry_primary_assignment, entry_primary_employment, entry_primary_purpose, entry_reason, entry_state,
        entry_trial_start, entry_previous_is_object, entry_previous_action, entry_previous_revision,
        entry_rehire_of_is_object, entry_rehire_of_action, entry_rehire_of_revision,
        entry_manager_exit_is_object, entry_manager_exit_action, entry_manager_exit_revision,
        entry_notice_ref_is_object, entry_notice_ref_action, entry_notice_ref_revision,
        entry_requires_is_object, entry_requires_action, entry_requires_department, entry_requires_job,
        entry_requires_location, entry_requires_position, entry_requires_revision)
    VALUES(i,assn,a,v,prior,day,op,notice_text,subject,coalesce(recorded,clock_timestamp()),jsonb_typeof(operator_form)='object',
        (operator_form#>'{displayName}') IS NOT NULL, (operator_form#>>'{displayName}'),
        (operator_form#>>'{identityEvidence}'), (operator_form#>>'{kind}'),
        (operator_form#>'{login}') IS NOT NULL, (operator_form#>>'{login}'),
        (operator_form#>>'{subjectId}')::uuid,
        (form#>>'{department}'), (form#>>'{departmentSource}'), (form#>>'{departmentRevision}'),
        (form#>>'{originalRevision}')::uuid, (form#>>'{plannedPosition}')::uuid,
        (form#>>'{primaryAssignment}')::uuid, (form#>>'{primaryEmployment}')::uuid,
        (form#>>'{primaryPurpose}'), (form#>>'{reason}'), (form#>>'{state}'), (form#>>'{trialStart}')::date,
        jsonb_typeof(form#>'{previous}')='object', (form#>>'{previous,action}')::uuid,
        (form#>>'{previous,revision}')::uuid, jsonb_typeof(form#>'{rehireOf}')='object',
        (form#>>'{rehireOf,action}')::uuid, (form#>>'{rehireOf,revision}')::uuid,
        jsonb_typeof(form#>'{managerExit}')='object', (form#>>'{managerExit,action}')::uuid,
        (form#>>'{managerExit,revision}')::uuid, jsonb_typeof(form#>'{noticeRef}')='object',
        (form#>>'{noticeRef,action}')::uuid, (form#>>'{noticeRef,revision}')::uuid,
        jsonb_typeof(form#>'{requires}')='object', (form#>>'{requires,action}')::uuid,
        (form#>>'{requires,department}'), (form#>>'{requires,job}'), (form#>>'{requires,location}'),
        (form#>>'{requires,position}'), (form#>>'{requires,revision}')::uuid);
    PERFORM staffing.record_action_details(i,a,v,form);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_assignment_segment(i uuid,assn uuid,v uuid,span daterange,dep uuid,job uuid,location uuid,form jsonb,place jsonb,grade jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    INSERT INTO staffing.assignment_segment(instance_id,assignment_id,version,period,department_id,job_id,location_id,place_is_object,grade_is_object,
        adopted_coverage_source, adopted_department_id, adopted_department_name, adopted_department_revision,
        adopted_department_source, adopted_from, adopted_handover_source, adopted_job_id, adopted_job_name,
        adopted_job_revision, adopted_job_source, adopted_policy, adopted_policy_version, adopted_position,
        adopted_position_name, adopted_position_revision, adopted_position_source, adopted_quota_revision,
        adopted_quota_source, adopted_recruiting_coverage, adopted_replenishment_source, adopted_seats,
        adopted_succession_source, adopted_until, place_id, place_name, place_revision, place_source_version,
        grade_id, grade_job, grade_job_revision, grade_job_source, grade_name, grade_revision,
        grade_source_version) VALUES(i,assn,v,span,dep,job,location,jsonb_typeof(place)='object',jsonb_typeof(grade)='object',
        (form#>>'{coverageSource}'), (form#>>'{departmentId}'), (form#>>'{departmentName}'),
        (form#>>'{departmentRevision}'), (form#>>'{departmentSource}'), (form#>>'{from}')::date,
        (form#>>'{handoverSource}'), (form#>>'{jobId}'), (form#>>'{jobName}'), (form#>>'{jobRevision}'),
        (form#>>'{jobSource}'), (form#>>'{policy}'), (form#>>'{policyVersion}'), (form#>>'{position}'),
        (form#>>'{positionName}'), (form#>>'{positionRevision}'), (form#>>'{positionSource}'),
        (form#>>'{quotaRevision}'), (form#>>'{quotaSource}'), (form#>>'{recruitingCoverage}'),
        (form#>>'{replenishmentSource}'), (form#>>'{seats}')::integer, (form#>>'{successionSource}'),
        (form#>>'{until}')::date,
        (place#>>'{id}')::uuid, (place#>>'{name}'), (place#>>'{revision}')::uuid, (place#>>'{sourceVersion}'),
        (grade#>>'{id}')::uuid, (grade#>>'{job}'), (grade#>>'{jobRevision}'), (grade#>>'{jobSource}'),
        (grade#>>'{name}'), (grade#>>'{revision}')::uuid, (grade#>>'{sourceVersion}'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION staffing.record_duty_revision(i uuid,observation uuid,v uuid,prior uuid,subject uuid,submission_digest text,dispatch_ref uuid,dispatch_rev uuid,form jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    INSERT INTO staffing.duty_observation_revision(instance_id,observation_id,version,previous,actor,digest,dispatch,dispatch_version,
        paper_dispatch_is_object, paper_dispatch_line, paper_dispatch_line_revision, paper_dispatch_source,
        paper_dispatch_version, paper_dispatch_number, paper_from, paper_id, paper_issuer, paper_number,
        paper_observed_through, paper_position, paper_position_name, paper_until, paper_version) VALUES(i,observation,v,prior,subject,submission_digest,dispatch_ref,dispatch_rev,
        jsonb_typeof(form#>'{dispatch}')='object', (form#>>'{dispatch,line}')::uuid,
        (form#>>'{dispatch,lineRevision}')::uuid, (form#>>'{dispatch,source}'), (form#>>'{dispatch,version}'),
        (form#>>'{dispatchNumber}'), (form#>>'{from}')::date, (form#>>'{id}')::uuid, (form#>>'{issuer}'),
        (form#>>'{number}'), (form#>>'{observedThrough}')::date, (form#>>'{position}'),
        (form#>>'{positionName}'), (form#>>'{until}')::date, (form#>>'{version}'))
$$;
-- +goose StatementEnd

CREATE VIEW staffing.assignment_placement_details AS
    SELECT s.*,staffing.segment_adoption(s) AS adopted_targets,staffing.grade_reference(s) AS published_grade,
        staffing.place_reference(s) AS published_place FROM staffing.assignment_segment s;
CREATE VIEW staffing.duty_revision_details AS
    SELECT p.*,staffing.duty_evidence(p) AS paper_evidence FROM staffing.duty_observation_revision p;
CREATE VIEW staffing.employment_revision_details AS
    SELECT r.*,staffing.operator_evidence(r) AS recorded_operator,staffing.action_evidence(r) AS adopted_facts,
        (SELECT staffing.hire_evidence(p) FROM staffing.action_hire_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_hire,
        (SELECT staffing.secondary_evidence(p) FROM staffing.action_secondary_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_secondary,
        (SELECT staffing.transfer_evidence(p) FROM staffing.action_transfer_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_transfer,
        (SELECT staffing.location_evidence(p) FROM staffing.action_location_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_location,
        (SELECT staffing.promotion_evidence(p) FROM staffing.action_promotion_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_promotion,
        (SELECT staffing.probation_evidence(p) FROM staffing.action_probation_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_probation,
        (SELECT staffing.manager_evidence(p) FROM staffing.action_manager_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_manager,
        (SELECT staffing.exit_evidence(p) FROM staffing.action_exit_evidence p WHERE (p.instance_id,p.action_id,p.revision)=(r.instance_id,r.action_id,r.revision)) AS published_exit
    FROM staffing.employment_action_revision r;
GRANT SELECT ON staffing.assignment_placement_details,staffing.duty_revision_details,staffing.employment_revision_details TO chnhcm_app;

DROP FUNCTION pg_temp.staffing_field_errors(jsonb,jsonb,text);

-- +goose Down
SELECT 1/0;
