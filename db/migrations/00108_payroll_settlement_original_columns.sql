-- +goose Up
LOCK TABLE payroll.trial,payroll.settlement_candidate,payroll.sealed_result,payroll.payslip,payroll.settlement_receipt IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pg_temp.original_field_issues(v jsonb, shape jsonb, path text)
RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE
    k text;
    spec jsonb;
    member jsonb;
    label text;
    raw text := v #>> '{}';
    valid boolean;
BEGIN
    CASE jsonb_typeof(shape)
    WHEN 'object' THEN
        IF jsonb_typeof(v) IS DISTINCT FROM 'object' THEN RETURN NEXT path; RETURN; END IF;
        FOR k IN SELECT jsonb_object_keys(v) LOOP
            IF NOT (shape ? k OR shape ? ('?'||k)) THEN RETURN NEXT path||'.'||k; END IF;
        END LOOP;
        FOR k,spec IN SELECT * FROM jsonb_each(shape) LOOP
            IF left(k,1)='?' THEN
                k:=substr(k,2);
                IF NOT v ? k THEN CONTINUE; END IF;
            END IF;
            RETURN QUERY SELECT * FROM pg_temp.original_field_issues(v->k,spec,path||'.'||k);
        END LOOP;
    WHEN 'array' THEN
        IF v='null'::jsonb THEN RETURN; END IF;
        IF jsonb_typeof(v) IS DISTINCT FROM 'array' THEN RETURN NEXT path; RETURN; END IF;
        FOR member IN SELECT value FROM jsonb_array_elements(v) LOOP
            RETURN QUERY SELECT * FROM pg_temp.original_field_issues(member,shape->0,path||'[]');
        END LOOP;
    ELSE
        label:=shape#>>'{}';
        valid:=CASE label
            WHEN 'instant' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})$' AND pg_input_is_valid(raw,'timestamptz')
            WHEN 'ratio' THEN jsonb_typeof(v)='string' AND raw ~ '^-?[0-9]+(/[1-9][0-9]*)?$'
            WHEN 'int' THEN jsonb_typeof(v)='number' AND raw ~ '^-?[0-9]+$' AND pg_input_is_valid(raw,'integer')
            WHEN 'bool' THEN jsonb_typeof(v)='boolean'
            WHEN 'date' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' AND pg_input_is_valid(raw,'date')
            WHEN 'date0' THEN jsonb_typeof(v)='string' AND (raw='' OR raw ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' AND pg_input_is_valid(raw,'date'))
            WHEN 'decimal' THEN jsonb_typeof(v)='string' AND raw ~ '^-?[0-9]+(\.[0-9]+)?$' AND pg_input_is_valid(raw,'numeric')
            WHEN 'decimal0' THEN jsonb_typeof(v)='string' AND (raw='' OR raw ~ '^-?[0-9]+(\.[0-9]+)?$' AND pg_input_is_valid(raw,'numeric'))
            WHEN 'uuid0' THEN jsonb_typeof(v)='string' AND (raw='' OR raw ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$')
            WHEN 'number' THEN jsonb_typeof(v)='number' AND raw ~ '^-?[0-9]+$' AND pg_input_is_valid(raw,'bigint')
            WHEN 'text' THEN jsonb_typeof(v)='string'
            WHEN 'uuid' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            WHEN 'month' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9]{4}-[0-9]{2}$' AND pg_input_is_valid(raw||'-01','date')
            WHEN 'cents' THEN jsonb_typeof(v)='number' AND raw ~ '^-?[0-9]+$' AND pg_input_is_valid(raw,'bigint')
            WHEN 'timestamp' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'timestamptz')
            ELSE false END;
        IF valid IS NOT TRUE THEN RETURN NEXT path; END IF;
    END CASE;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_allowance_inputs(v jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
SELECT CASE WHEN jsonb_typeof(v->'allowanceVersions')='object' THEN
    jsonb_set(v,'{allowanceVersions}',coalesce((SELECT jsonb_agg(jsonb_build_object('sourceId',key,'version',value) ORDER BY key)
    FROM jsonb_each(v->'allowanceVersions')),'[]'::jsonb)) ELSE v END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.processing_original_value(inst uuid,rev uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT jsonb_strip_nulls(jsonb_build_object('id',id,'revision',revision,'code',code,'name',name,'from',lower(valid_period),
    'frequency',frequency,'currency',currency,'runType',run_type,'rule',nullif(rule_version,''),'delete',nullif(deleted,false)))
FROM payroll.pay_definition WHERE (instance_id,revision)=(inst,rev)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE issues text;
BEGIN
    WITH invalid AS (
        SELECT ROW(instance_id,id)::text identity,field FROM payroll.trial
        CROSS JOIN LATERAL pg_temp.original_field_issues(payroll.trial_allowance_inputs(result),'{"id":"uuid","status":"text","month":"text","?periodId":"uuid","calendarId":"uuid0","item":"text","submissionId":"uuid","watermark":"number","assignmentId":"uuid","personId":"uuid","allocationId":"uuid0","assignmentSource":"uuid0","employerId":"uuid","calendar":{"id":"uuid0","month":"text","basis":"text","denominator":"int"},"calendarName":"text","rule":"text","lines":[{"from":"date","?until":"date","awardId":"uuid0","revision":"uuid0","deliveryId":"uuid0","adoptionId":"uuid0","version":"number","componentId":"uuid0","currency":"text","unit":"text","frequency":"text","amount":"decimal0","appliedSteps":["text"],"mapping":{"revision":"uuid","from":"date","?item":"text","frequency":"text","factor":"int","?deleted":"bool"},"covered":"int","exact":"ratio","?bonus":{"?revisionId":"uuid","?withdrawn":"bool","?assignmentId":"uuid","grantId":"uuid","cycleId":"uuid","lineId":"uuid","rosterVersion":"int","name":"text","amountCents":"number"},"?displayAmount":"decimal","?time":{"revision":"uuid","adoptionId":"uuid","kind":"text","days":"int"},"?resultItem":"text","?allowance":{"sourceId":"uuid","name":"text","mode":"text","entitlement":"text","entitlementMonth":"text","planRevision":"uuid0","planSource":"uuid0","scopeVersion":"uuid0","assignmentSource":"uuid0"},"?member":{"?processing":{"id":"uuid","revision":"uuid","?expectedVersion":"uuid","code":"text","name":"text","from":"date","frequency":"text","currency":"text","runType":"text","?rule":"text","?delete":"bool"},"membershipRevision":"uuid","selectionBasis":"text","assignmentSource":"uuid0","group":{"?definitionId":"uuid","?eligibility":"text","?id":"uuid","?expectedVersion":"uuid","from":"date","code":"text","name":"text","employerId":"uuid","?bu":"uuid","?location":"text","basis":"text","payDay":"int","?delete":"bool","revision":"uuid","definitionName":"text","definitionRevision":"uuid","employerName":"text","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]},"calendar":{"id":"uuid","month":"text","basis":"text","denominator":"int","periodId":"uuid","revision":"uuid","groupId":"uuid","groupRevision":"uuid","payDate":"date","?adjustment":"text","days":["date"],"?deleted":"bool","?unchanged":"bool"},"percent":"decimal","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]}}],"gross":"decimal","?attributions":[{"from":"date","?until":"date","?bonusGrantId":"uuid","?calendarRevision":"uuid","payerId":"uuid","definitionId":"uuid","groupId":"uuid","membershipRevision":"uuid","groupRevision":"uuid","definitionRevision":"uuid","percent":"decimal"}],"?attendanceRevision":"uuid","?absenceRevision":"uuid","?allowanceWindows":[{"from":"date","?until":"date"}],"?allowanceVersions":[{"sourceId":"uuid","version":"number"}]}'::jsonb,'payroll.trial.result') field
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM payroll.settlement_candidate
        CROSS JOIN LATERAL pg_temp.original_field_issues(fact-'trials','{"?bonusOnly":"bool","id":"uuid","candidateId":"uuid","?previous":"uuid","personId":"uuid","periodId":"uuid","month":"text","state":"text","recordedAt":"instant","operator":"text","tax":{"?recordedAt":"instant","revision":"uuid0","authorityId":"uuid0","assignmentId":"uuid0","amountCents":"number","?employerCents":"number","evidence":"text","basisKind":"text","region":"text"},"contribution":{"?recordedAt":"instant","revision":"uuid0","authorityId":"uuid0","assignmentId":"uuid0","amountCents":"number","?employerCents":"number","evidence":"text","basisKind":"text","region":"text"},"earnings":[{"assignmentId":"uuid","payerId":"uuid","item":"text","cents":"number","deltaCents":"number"}],"net":[{"assignmentId":"uuid","payerId":"uuid","item":"text","cents":"number","deltaCents":"number"}],"grossCents":"number","netCents":"number","grossDeltaCents":"number","netDeltaCents":"number"}'::jsonb,'payroll.settlement_candidate.fact') field
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM payroll.payslip
        CROSS JOIN LATERAL pg_temp.original_field_issues(fact,'{"id":"uuid","resultId":"uuid","?replaces":"uuid","recordedAt":"instant","operator":"text","channel":"text"}'::jsonb,'payroll.payslip.fact') field
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM
        (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counted;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped original fields (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd
CREATE TABLE payroll.trial_original (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    "status" text,
    "month" text,
    "period_id" uuid,
    "calendar_id" uuid,
    "item" text,
    "submission_id" uuid,
    "watermark" bigint,
    "assignment_id" uuid,
    "person_id" uuid,
    "allocation_id" uuid,
    "assignment_source" uuid,
    "employer_id" uuid,
    "calendar_basis_id" uuid,
    "calendar_month" text,
    "calendar_basis" text,
    "calendar_denominator" integer,
    "calendar_name" text,
    "rule" text,
    "lines_count" integer CHECK("lines_count">=-1),
    "gross" numeric,
    "attributions_count" integer CHECK("attributions_count">=-1),
    "attendance_revision" uuid,
    "absence_revision" uuid,
    "allowance_windows_count" integer CHECK("allowance_windows_count">=-1),
    "allowance_versions_count" integer CHECK("allowance_versions_count">=-1),
    PRIMARY KEY (instance_id, trial_id),
    FOREIGN KEY (instance_id, trial_id) REFERENCES payroll.trial (instance_id, id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, trial_id, lines_count),
    UNIQUE (instance_id, trial_id, attributions_count),
    UNIQUE (instance_id, trial_id, allowance_windows_count),
    UNIQUE (instance_id, trial_id, allowance_versions_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_original TO chnhcm_app;
CREATE TABLE payroll.trial_earning_line (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    "award_id" uuid,
    "revision" uuid,
    "delivery_id" uuid,
    "adoption_id" uuid,
    "version" bigint,
    "component_id" uuid,
    "currency" text,
    "unit" text,
    "frequency" text,
    "amount" numeric,
    "applied_steps_count" integer CHECK("applied_steps_count">=-1),
    "mapping_revision" uuid,
    "mapping_from" date,
    "mapping_item" text,
    "mapping_frequency" text,
    "mapping_factor" integer,
    "mapping_deleted" boolean,
    "covered" integer,
    "exact_numerator" numeric,
    "exact_denominator" numeric,
    "bonus_revision_id" uuid,
    "bonus_withdrawn" boolean,
    "bonus_assignment_id" uuid,
    "bonus_grant_id" uuid,
    "bonus_cycle_id" uuid,
    "bonus_line_id" uuid,
    "bonus_roster_version" integer,
    "bonus_name" text,
    "bonus_amount_cents" bigint,
    "bonus_present" boolean NOT NULL,
    "display_amount" numeric,
    "time_revision" uuid,
    "time_adoption_id" uuid,
    "time_kind" text,
    "time_days" integer,
    "time_present" boolean NOT NULL,
    "result_item" text,
    "allowance_source_id" uuid,
    "allowance_name" text,
    "allowance_mode" text,
    "allowance_entitlement" text,
    "allowance_entitlement_month" text,
    "allowance_plan_revision" uuid,
    "allowance_plan_source" uuid,
    "allowance_scope_version" uuid,
    "allowance_assignment_source" uuid,
    "allowance_present" boolean NOT NULL,
    "member_processing_revision" uuid,
    "member_membership_revision" uuid,
    "member_selection_basis" text,
    "member_assignment_source" uuid,
    "member_group_revision" uuid,
    "member_calendar_revision" uuid,
    "member_percent" numeric,
    "member_legal_count" integer CHECK("member_legal_count">=-1),
    "member_present" boolean NOT NULL,
    PRIMARY KEY (instance_id, trial_id, position1),
    FOREIGN KEY (instance_id, trial_id, member_count) REFERENCES payroll.trial_original (instance_id, trial_id, lines_count),
    FOREIGN KEY(instance_id,member_processing_revision) REFERENCES payroll.pay_definition(instance_id,revision),
    FOREIGN KEY(instance_id,member_group_revision) REFERENCES payroll.group_revision(instance_id,revision),
    FOREIGN KEY(instance_id,member_calendar_revision) REFERENCES payroll.calendar_revision(instance_id,revision),
    UNIQUE (instance_id, trial_id, position1, applied_steps_count),
    UNIQUE (instance_id, trial_id, position1, member_legal_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_earning_line FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_earning_line TO chnhcm_app;
CREATE TABLE payroll.trial_applied_step (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    member_count integer NOT NULL CHECK(position2 BETWEEN 1 AND member_count),
    "value" text,
    PRIMARY KEY (instance_id, trial_id, position1, position2),
    FOREIGN KEY (instance_id, trial_id, position1, member_count) REFERENCES payroll.trial_earning_line (instance_id, trial_id, position1, applied_steps_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_applied_step FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_applied_step TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_applied_step_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.trial_applied_step a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1 AND a.position2=p_position2
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_applied_step_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_applied_step (
        instance_id, trial_id, position1, position2, member_count, "value")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_position2,
        p_count,
        (v #>> '{}')::text);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.trial_line_payer_use (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    member_count integer NOT NULL CHECK(position2 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    "entity_name" text,
    "entity_version" uuid,
    "entity_revision" uuid,
    "purpose_version" uuid,
    "declaration" uuid,
    "bindings_count" integer CHECK("bindings_count">=-1),
    PRIMARY KEY (instance_id, trial_id, position1, position2),
    FOREIGN KEY (instance_id, trial_id, position1, member_count) REFERENCES payroll.trial_earning_line (instance_id, trial_id, position1, member_legal_count),
    UNIQUE (instance_id, trial_id, position1, position2, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_line_payer_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_line_payer_use TO chnhcm_app;
CREATE TABLE payroll.trial_line_use_binding (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    position3 integer NOT NULL,
    member_count integer NOT NULL CHECK(position3 BETWEEN 1 AND member_count),
    "value" uuid,
    PRIMARY KEY (instance_id, trial_id, position1, position2, position3),
    FOREIGN KEY (instance_id, trial_id, position1, position2, member_count) REFERENCES payroll.trial_line_payer_use (instance_id, trial_id, position1, position2, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_line_use_binding FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_line_use_binding TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_line_use_binding_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer, p_position3 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.trial_line_use_binding a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1 AND a.position2=p_position2 AND a.position3=p_position3
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_line_use_binding_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer, p_position3 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_line_use_binding (
        instance_id, trial_id, position1, position2, position3, member_count, "value")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_position2,
        p_position3,
        p_count,
        (v #>> '{}')::uuid);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_line_payer_use_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'entityVersion', a."entity_version", 'entityRevision', a."entity_revision", 'purposeVersion', a."purpose_version", 'declaration', a."declaration", 'bindings', CASE WHEN a."bindings_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_line_use_binding_value(b.instance_id, b.trial_id, b.position1, b.position2, b.position3) ORDER BY b.position3) FROM payroll.trial_line_use_binding b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id AND b.position1=a.position1 AND b.position2=a.position2),'[]'::jsonb) END) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."entity_name" IS NOT NULL THEN jsonb_build_object('entityName', a."entity_name") ELSE '{}'::jsonb END)
FROM payroll.trial_line_payer_use a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1 AND a.position2=p_position2
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_line_payer_use_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_position2 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_line_payer_use (
        instance_id, trial_id, position1, position2, member_count, "from", "until", "entity_name", "entity_version", "entity_revision", "purpose_version", "declaration", "bindings_count")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_position2,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        ((v->'entityName') #>> '{}')::text,
        ((v->'entityVersion') #>> '{}')::uuid,
        ((v->'entityRevision') #>> '{}')::uuid,
        ((v->'purposeVersion') #>> '{}')::uuid,
        ((v->'declaration') #>> '{}')::uuid,
        CASE WHEN jsonb_typeof((v->'bindings'))='array' THEN jsonb_array_length((v->'bindings')) WHEN (v->'bindings')='null'::jsonb THEN -1 END);
    PERFORM payroll.trial_line_use_binding_store(p_instance_id, p_trial_id, p_position1, p_position2, n::integer,jsonb_array_length((v->'bindings')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'bindings'))='array' THEN (v->'bindings') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_line_payer_use_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.bindings_count,0),0) <> (SELECT count(*) FROM payroll.trial_line_use_binding d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id AND d.position1=NEW.position1 AND d.position2=NEW.position2) THEN RAISE EXCEPTION 'incomplete payroll.trial_line_payer_use members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.trial_line_payer_use DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.trial_line_payer_use_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_earning_line_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'awardId', coalesce(a."award_id"::text,''), 'revision', coalesce(a."revision"::text,''), 'deliveryId', coalesce(a."delivery_id"::text,''), 'adoptionId', coalesce(a."adoption_id"::text,''), 'version', a."version", 'componentId', coalesce(a."component_id"::text,''), 'currency', a."currency") ||
        jsonb_build_object('unit', a."unit", 'frequency', a."frequency", 'amount', coalesce(a."amount"::text,''), 'appliedSteps', CASE WHEN a."applied_steps_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_applied_step_value(b.instance_id, b.trial_id, b.position1, b.position2) ORDER BY b.position2) FROM payroll.trial_applied_step b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id AND b.position1=a.position1),'[]'::jsonb) END, 'mapping', (jsonb_build_object('revision', a."mapping_revision", 'from', a."mapping_from", 'frequency', a."mapping_frequency", 'factor', a."mapping_factor") ||
        CASE WHEN a."mapping_item" IS NOT NULL THEN jsonb_build_object('item', a."mapping_item") ELSE '{}'::jsonb END ||
        CASE WHEN a."mapping_deleted" IS NOT NULL THEN jsonb_build_object('deleted', a."mapping_deleted") ELSE '{}'::jsonb END), 'covered', a."covered", 'exact', a."exact_numerator"::text || coalesce('/'||a."exact_denominator"::text,'')) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."bonus_present" THEN jsonb_build_object('bonus', (jsonb_build_object('grantId', a."bonus_grant_id", 'cycleId', a."bonus_cycle_id", 'lineId', a."bonus_line_id", 'rosterVersion', a."bonus_roster_version", 'name', a."bonus_name", 'amountCents', a."bonus_amount_cents") ||
        CASE WHEN a."bonus_revision_id" IS NOT NULL THEN jsonb_build_object('revisionId', a."bonus_revision_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."bonus_withdrawn" IS NOT NULL THEN jsonb_build_object('withdrawn', a."bonus_withdrawn") ELSE '{}'::jsonb END ||
        CASE WHEN a."bonus_assignment_id" IS NOT NULL THEN jsonb_build_object('assignmentId', a."bonus_assignment_id") ELSE '{}'::jsonb END)) ELSE '{}'::jsonb END ||
        CASE WHEN a."display_amount" IS NOT NULL THEN jsonb_build_object('displayAmount', a."display_amount"::text) ELSE '{}'::jsonb END ||
        CASE WHEN a."time_present" THEN jsonb_build_object('time', (jsonb_build_object('revision', a."time_revision", 'adoptionId', a."time_adoption_id", 'kind', a."time_kind", 'days', a."time_days"))) ELSE '{}'::jsonb END ||
        CASE WHEN a."result_item" IS NOT NULL THEN jsonb_build_object('resultItem', a."result_item") ELSE '{}'::jsonb END ||
        CASE WHEN a."allowance_present" THEN jsonb_build_object('allowance', (jsonb_build_object('sourceId', a."allowance_source_id", 'name', a."allowance_name", 'mode', a."allowance_mode", 'entitlement', a."allowance_entitlement", 'entitlementMonth', a."allowance_entitlement_month", 'planRevision', coalesce(a."allowance_plan_revision"::text,''), 'planSource', coalesce(a."allowance_plan_source"::text,''), 'scopeVersion', coalesce(a."allowance_scope_version"::text,'')) ||
        jsonb_build_object('assignmentSource', coalesce(a."allowance_assignment_source"::text,'')))) ELSE '{}'::jsonb END ||
        CASE WHEN a."member_present" THEN jsonb_build_object('member', (jsonb_build_object('membershipRevision', a."member_membership_revision", 'selectionBasis', a."member_selection_basis", 'assignmentSource', coalesce(a."member_assignment_source"::text,''), 'group', payroll.group_original_value(a.instance_id,a."member_group_revision"), 'calendar', payroll.calendar_original_value(a.instance_id,a."member_calendar_revision"), 'percent', a."member_percent"::text, 'legal', CASE WHEN a."member_legal_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_line_payer_use_value(b.instance_id, b.trial_id, b.position1, b.position2) ORDER BY b.position2) FROM payroll.trial_line_payer_use b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id AND b.position1=a.position1),'[]'::jsonb) END) ||
        CASE WHEN a."member_processing_revision" IS NOT NULL THEN jsonb_build_object('processing', payroll.processing_original_value(a.instance_id,a."member_processing_revision")) ELSE '{}'::jsonb END)) ELSE '{}'::jsonb END)
FROM payroll.trial_earning_line a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_earning_line_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_earning_line (
        instance_id, trial_id, position1, member_count, "from", "until", "award_id", "revision", "delivery_id", "adoption_id", "version", "component_id", "currency", "unit", "frequency", "amount", "applied_steps_count", "mapping_revision", "mapping_from", "mapping_item", "mapping_frequency", "mapping_factor", "mapping_deleted", "covered", "exact_numerator", "exact_denominator", "bonus_revision_id", "bonus_withdrawn", "bonus_assignment_id", "bonus_grant_id", "bonus_cycle_id", "bonus_line_id", "bonus_roster_version", "bonus_name", "bonus_amount_cents", "bonus_present", "display_amount", "time_revision", "time_adoption_id", "time_kind", "time_days", "time_present", "result_item", "allowance_source_id", "allowance_name", "allowance_mode", "allowance_entitlement", "allowance_entitlement_month", "allowance_plan_revision", "allowance_plan_source", "allowance_scope_version", "allowance_assignment_source", "allowance_present", "member_processing_revision", "member_membership_revision", "member_selection_basis", "member_assignment_source", "member_group_revision", "member_calendar_revision", "member_percent", "member_legal_count", "member_present")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        nullif((v->'awardId') #>> '{}','')::uuid,
        nullif((v->'revision') #>> '{}','')::uuid,
        nullif((v->'deliveryId') #>> '{}','')::uuid,
        nullif((v->'adoptionId') #>> '{}','')::uuid,
        ((v->'version') #>> '{}')::bigint,
        nullif((v->'componentId') #>> '{}','')::uuid,
        ((v->'currency') #>> '{}')::text,
        ((v->'unit') #>> '{}')::text,
        ((v->'frequency') #>> '{}')::text,
        nullif((v->'amount') #>> '{}','')::numeric,
        CASE WHEN jsonb_typeof((v->'appliedSteps'))='array' THEN jsonb_array_length((v->'appliedSteps')) WHEN (v->'appliedSteps')='null'::jsonb THEN -1 END,
        (((v->'mapping')->'revision') #>> '{}')::uuid,
        (((v->'mapping')->'from') #>> '{}')::date,
        (((v->'mapping')->'item') #>> '{}')::text,
        (((v->'mapping')->'frequency') #>> '{}')::text,
        (((v->'mapping')->'factor') #>> '{}')::integer,
        (((v->'mapping')->'deleted') #>> '{}')::boolean,
        ((v->'covered') #>> '{}')::integer,
        split_part(((v->'exact') #>> '{}'),'/',1)::numeric,
        nullif(split_part(((v->'exact') #>> '{}'),'/',2),'')::numeric,
        (((v->'bonus')->'revisionId') #>> '{}')::uuid,
        (((v->'bonus')->'withdrawn') #>> '{}')::boolean,
        (((v->'bonus')->'assignmentId') #>> '{}')::uuid,
        (((v->'bonus')->'grantId') #>> '{}')::uuid,
        (((v->'bonus')->'cycleId') #>> '{}')::uuid,
        (((v->'bonus')->'lineId') #>> '{}')::uuid,
        (((v->'bonus')->'rosterVersion') #>> '{}')::integer,
        (((v->'bonus')->'name') #>> '{}')::text,
        (((v->'bonus')->'amountCents') #>> '{}')::bigint,
        coalesce(v ? 'bonus',false),
        ((v->'displayAmount') #>> '{}')::numeric,
        (((v->'time')->'revision') #>> '{}')::uuid,
        (((v->'time')->'adoptionId') #>> '{}')::uuid,
        (((v->'time')->'kind') #>> '{}')::text,
        (((v->'time')->'days') #>> '{}')::integer,
        coalesce(v ? 'time',false),
        ((v->'resultItem') #>> '{}')::text,
        (((v->'allowance')->'sourceId') #>> '{}')::uuid,
        (((v->'allowance')->'name') #>> '{}')::text,
        (((v->'allowance')->'mode') #>> '{}')::text,
        (((v->'allowance')->'entitlement') #>> '{}')::text,
        (((v->'allowance')->'entitlementMonth') #>> '{}')::text,
        nullif(((v->'allowance')->'planRevision') #>> '{}','')::uuid,
        nullif(((v->'allowance')->'planSource') #>> '{}','')::uuid,
        nullif(((v->'allowance')->'scopeVersion') #>> '{}','')::uuid,
        nullif(((v->'allowance')->'assignmentSource') #>> '{}','')::uuid,
        coalesce(v ? 'allowance',false),
        (((v->'member')->'processing')->>'revision')::uuid,
        (((v->'member')->'membershipRevision') #>> '{}')::uuid,
        (((v->'member')->'selectionBasis') #>> '{}')::text,
        nullif(((v->'member')->'assignmentSource') #>> '{}','')::uuid,
        (((v->'member')->'group')->>'revision')::uuid,
        (((v->'member')->'calendar')->>'revision')::uuid,
        (((v->'member')->'percent') #>> '{}')::numeric,
        CASE WHEN jsonb_typeof(((v->'member')->'legal'))='array' THEN jsonb_array_length(((v->'member')->'legal')) WHEN ((v->'member')->'legal')='null'::jsonb THEN -1 END,
        coalesce(v ? 'member',false));
    PERFORM payroll.trial_applied_step_store(p_instance_id, p_trial_id, p_position1, n::integer,jsonb_array_length((v->'appliedSteps')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'appliedSteps'))='array' THEN (v->'appliedSteps') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_line_payer_use_store(p_instance_id, p_trial_id, p_position1, n::integer,jsonb_array_length(((v->'member')->'legal')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(((v->'member')->'legal'))='array' THEN ((v->'member')->'legal') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_earning_line_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.applied_steps_count,0),0) <> (SELECT count(*) FROM payroll.trial_applied_step d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id AND d.position1=NEW.position1) OR
       greatest(coalesce(NEW.member_legal_count,0),0) <> (SELECT count(*) FROM payroll.trial_line_payer_use d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id AND d.position1=NEW.position1) THEN RAISE EXCEPTION 'incomplete payroll.trial_earning_line members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.trial_earning_line DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.trial_earning_line_complete();
CREATE TABLE payroll.trial_attribution_segment (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    "bonus_grant_id" uuid,
    "calendar_revision" uuid,
    "payer_id" uuid,
    "definition_id" uuid,
    "group_id" uuid,
    "membership_revision" uuid,
    "group_revision" uuid,
    "definition_revision" uuid,
    "percent" numeric,
    PRIMARY KEY (instance_id, trial_id, position1),
    FOREIGN KEY (instance_id, trial_id, member_count) REFERENCES payroll.trial_original (instance_id, trial_id, attributions_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_attribution_segment FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_attribution_segment TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_attribution_segment_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'payerId', a."payer_id", 'definitionId', a."definition_id", 'groupId', a."group_id", 'membershipRevision', a."membership_revision", 'groupRevision', a."group_revision", 'definitionRevision', a."definition_revision", 'percent', a."percent"::text) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."bonus_grant_id" IS NOT NULL THEN jsonb_build_object('bonusGrantId', a."bonus_grant_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."calendar_revision" IS NOT NULL THEN jsonb_build_object('calendarRevision', a."calendar_revision") ELSE '{}'::jsonb END)
FROM payroll.trial_attribution_segment a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_attribution_segment_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_attribution_segment (
        instance_id, trial_id, position1, member_count, "from", "until", "bonus_grant_id", "calendar_revision", "payer_id", "definition_id", "group_id", "membership_revision", "group_revision", "definition_revision", "percent")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        ((v->'bonusGrantId') #>> '{}')::uuid,
        ((v->'calendarRevision') #>> '{}')::uuid,
        ((v->'payerId') #>> '{}')::uuid,
        ((v->'definitionId') #>> '{}')::uuid,
        ((v->'groupId') #>> '{}')::uuid,
        ((v->'membershipRevision') #>> '{}')::uuid,
        ((v->'groupRevision') #>> '{}')::uuid,
        ((v->'definitionRevision') #>> '{}')::uuid,
        ((v->'percent') #>> '{}')::numeric);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.trial_allowance_window (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    PRIMARY KEY (instance_id, trial_id, position1),
    FOREIGN KEY (instance_id, trial_id, member_count) REFERENCES payroll.trial_original (instance_id, trial_id, allowance_windows_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_allowance_window FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_allowance_window TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_allowance_window_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from") ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END)
FROM payroll.trial_allowance_window a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_allowance_window_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_allowance_window (
        instance_id, trial_id, position1, member_count, "from", "until")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.trial_allowance_watermark (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "source_id" uuid,
    "version" bigint,
    PRIMARY KEY (instance_id, trial_id, position1),
    FOREIGN KEY (instance_id, trial_id, member_count) REFERENCES payroll.trial_original (instance_id, trial_id, allowance_versions_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_allowance_watermark FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_allowance_watermark TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_allowance_watermark_value(p_instance_id uuid, p_trial_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('sourceId', a."source_id", 'version', a."version"))
FROM payroll.trial_allowance_watermark a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_allowance_watermark_store(p_instance_id uuid, p_trial_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_allowance_watermark (
        instance_id, trial_id, position1, member_count, "source_id", "version")
    VALUES (
        p_instance_id,
        p_trial_id,
        p_position1,
        p_count,
        ((v->'sourceId') #>> '{}')::uuid,
        ((v->'version') #>> '{}')::bigint);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_original_value(p_instance_id uuid, p_trial_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."trial_id", 'status', a."status", 'month', a."month", 'calendarId', coalesce(a."calendar_id"::text,''), 'item', a."item", 'submissionId', a."submission_id", 'watermark', a."watermark", 'assignmentId', a."assignment_id") ||
        jsonb_build_object('personId', a."person_id", 'allocationId', coalesce(a."allocation_id"::text,''), 'assignmentSource', coalesce(a."assignment_source"::text,''), 'employerId', a."employer_id", 'calendar', (jsonb_build_object('id', coalesce(a."calendar_basis_id"::text,''), 'month', a."calendar_month", 'basis', a."calendar_basis", 'denominator', a."calendar_denominator")), 'calendarName', a."calendar_name", 'rule', a."rule", 'lines', CASE WHEN a."lines_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_earning_line_value(b.instance_id, b.trial_id, b.position1) ORDER BY b.position1) FROM payroll.trial_earning_line b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id),'[]'::jsonb) END) ||
        jsonb_build_object('gross', a."gross"::text) ||
        CASE WHEN a."period_id" IS NOT NULL THEN jsonb_build_object('periodId', a."period_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."attributions_count" IS NOT NULL THEN jsonb_build_object('attributions', CASE WHEN a."attributions_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_attribution_segment_value(b.instance_id, b.trial_id, b.position1) ORDER BY b.position1) FROM payroll.trial_attribution_segment b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id),'[]'::jsonb) END) ELSE '{}'::jsonb END ||
        CASE WHEN a."attendance_revision" IS NOT NULL THEN jsonb_build_object('attendanceRevision', a."attendance_revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."absence_revision" IS NOT NULL THEN jsonb_build_object('absenceRevision', a."absence_revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."allowance_windows_count" IS NOT NULL THEN jsonb_build_object('allowanceWindows', CASE WHEN a."allowance_windows_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_allowance_window_value(b.instance_id, b.trial_id, b.position1) ORDER BY b.position1) FROM payroll.trial_allowance_window b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id),'[]'::jsonb) END) ELSE '{}'::jsonb END ||
        CASE WHEN a."allowance_versions_count" IS NOT NULL THEN jsonb_build_object('allowanceVersions', CASE WHEN a."allowance_versions_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.trial_allowance_watermark_value(b.instance_id, b.trial_id, b.position1) ORDER BY b.position1) FROM payroll.trial_allowance_watermark b WHERE b.instance_id=a.instance_id AND b.trial_id=a.trial_id),'[]'::jsonb) END) ELSE '{}'::jsonb END)
FROM payroll.trial_original a WHERE a.instance_id=p_instance_id AND a.trial_id=p_trial_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_original_store(p_instance_id uuid, p_trial_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.trial_original (
        instance_id, trial_id, "status", "month", "period_id", "calendar_id", "item", "submission_id", "watermark", "assignment_id", "person_id", "allocation_id", "assignment_source", "employer_id", "calendar_basis_id", "calendar_month", "calendar_basis", "calendar_denominator", "calendar_name", "rule", "lines_count", "gross", "attributions_count", "attendance_revision", "absence_revision", "allowance_windows_count", "allowance_versions_count")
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
        CASE WHEN jsonb_typeof((v->'allowanceVersions'))='array' THEN jsonb_array_length((v->'allowanceVersions')) WHEN (v->'allowanceVersions')='null'::jsonb THEN -1 END);
    PERFORM payroll.trial_earning_line_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'lines')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'lines'))='array' THEN (v->'lines') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_attribution_segment_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'attributions')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'attributions'))='array' THEN (v->'attributions') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_allowance_window_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'allowanceWindows')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'allowanceWindows'))='array' THEN (v->'allowanceWindows') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.trial_allowance_watermark_store(p_instance_id, p_trial_id, n::integer,jsonb_array_length((v->'allowanceVersions')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'allowanceVersions'))='array' THEN (v->'allowanceVersions') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_original_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.lines_count,0),0) <> (SELECT count(*) FROM payroll.trial_earning_line d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.attributions_count,0),0) <> (SELECT count(*) FROM payroll.trial_attribution_segment d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.allowance_windows_count,0),0) <> (SELECT count(*) FROM payroll.trial_allowance_window d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) OR
       greatest(coalesce(NEW.allowance_versions_count,0),0) <> (SELECT count(*) FROM payroll.trial_allowance_watermark d WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id) THEN RAISE EXCEPTION 'incomplete payroll.trial_original members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.trial_original DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.trial_original_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.trial_original_result(inst uuid,trial uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE WHEN jsonb_typeof(v->'allowanceVersions')='array' THEN jsonb_set(v,'{allowanceVersions}',
    coalesce((SELECT jsonb_object_agg(w.source_id::text,w.version) FROM payroll.trial_allowance_watermark w
        WHERE (w.instance_id,w.trial_id)=(inst,trial)),'{}'::jsonb)) ELSE v END
FROM payroll.trial_original_value(inst,trial) original(v)
$$;
-- +goose StatementEnd
SELECT payroll.trial_original_store(instance_id,id,payroll.trial_allowance_inputs(result)) FROM payroll.trial;
CREATE TABLE payroll.candidate_original (
    instance_id uuid NOT NULL,
    candidate_id uuid NOT NULL,
    "bonus_only" boolean,
    "previous" uuid,
    "person_id" uuid,
    "period_id" uuid,
    "month" text,
    "state" text,
    "recorded_at" timestamptz,
    "recorded_at_fraction" numeric,
    "recorded_at_zone" text,
    "operator" text,
    "trials_count" integer CHECK("trials_count">=-1),
    "tax_recorded_at" timestamptz,
    "tax_recorded_at_fraction" numeric,
    "tax_recorded_at_zone" text,
    "tax_revision" uuid,
    "tax_authority_id" uuid,
    "tax_assignment_id" uuid,
    "tax_amount_cents" bigint,
    "tax_employer_cents" bigint,
    "tax_evidence" text,
    "tax_basis_kind" text,
    "tax_region" text,
    "contribution_recorded_at" timestamptz,
    "contribution_recorded_at_fraction" numeric,
    "contribution_recorded_at_zone" text,
    "contribution_revision" uuid,
    "contribution_authority_id" uuid,
    "contribution_assignment_id" uuid,
    "contribution_amount_cents" bigint,
    "contribution_employer_cents" bigint,
    "contribution_evidence" text,
    "contribution_basis_kind" text,
    "contribution_region" text,
    "earnings_count" integer CHECK("earnings_count">=-1),
    "net_count" integer CHECK("net_count">=-1),
    "gross_cents" bigint,
    "net_cents" bigint,
    "gross_delta_cents" bigint,
    "net_delta_cents" bigint,
    PRIMARY KEY (instance_id, candidate_id),
    FOREIGN KEY (instance_id, candidate_id) REFERENCES payroll.settlement_candidate (instance_id, id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, candidate_id, trials_count),
    UNIQUE (instance_id, candidate_id, earnings_count),
    UNIQUE (instance_id, candidate_id, net_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.candidate_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.candidate_original TO chnhcm_app;
CREATE TABLE payroll.candidate_trial (
    instance_id uuid NOT NULL,
    candidate_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "trial_id" uuid,
    PRIMARY KEY (instance_id, candidate_id, position1),
    FOREIGN KEY (instance_id, candidate_id, member_count) REFERENCES payroll.candidate_original (instance_id, candidate_id, trials_count),
    FOREIGN KEY(instance_id,trial_id) REFERENCES payroll.trial(instance_id,id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.candidate_trial FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.candidate_trial TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_trial_value(p_instance_id uuid, p_candidate_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('trial', payroll.trial_original_result(a.instance_id,a."trial_id")))
FROM payroll.candidate_trial a WHERE a.instance_id=p_instance_id AND a.candidate_id=p_candidate_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_trial_store(p_instance_id uuid, p_candidate_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.candidate_trial (
        instance_id, candidate_id, position1, member_count, "trial_id")
    VALUES (
        p_instance_id,
        p_candidate_id,
        p_position1,
        p_count,
        ((v->'trial')->>'id')::uuid);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.candidate_earning (
    instance_id uuid NOT NULL,
    candidate_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "assignment_id" uuid,
    "payer_id" uuid,
    "item" text,
    "cents" bigint,
    "delta_cents" bigint,
    PRIMARY KEY (instance_id, candidate_id, position1),
    FOREIGN KEY (instance_id, candidate_id, member_count) REFERENCES payroll.candidate_original (instance_id, candidate_id, earnings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.candidate_earning FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.candidate_earning TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_earning_value(p_instance_id uuid, p_candidate_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('assignmentId', a."assignment_id", 'payerId', a."payer_id", 'item', a."item", 'cents', a."cents", 'deltaCents', a."delta_cents"))
FROM payroll.candidate_earning a WHERE a.instance_id=p_instance_id AND a.candidate_id=p_candidate_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_earning_store(p_instance_id uuid, p_candidate_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.candidate_earning (
        instance_id, candidate_id, position1, member_count, "assignment_id", "payer_id", "item", "cents", "delta_cents")
    VALUES (
        p_instance_id,
        p_candidate_id,
        p_position1,
        p_count,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'payerId') #>> '{}')::uuid,
        ((v->'item') #>> '{}')::text,
        ((v->'cents') #>> '{}')::bigint,
        ((v->'deltaCents') #>> '{}')::bigint);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.candidate_net (
    instance_id uuid NOT NULL,
    candidate_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "assignment_id" uuid,
    "payer_id" uuid,
    "item" text,
    "cents" bigint,
    "delta_cents" bigint,
    PRIMARY KEY (instance_id, candidate_id, position1),
    FOREIGN KEY (instance_id, candidate_id, member_count) REFERENCES payroll.candidate_original (instance_id, candidate_id, net_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.candidate_net FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.candidate_net TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_net_value(p_instance_id uuid, p_candidate_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('assignmentId', a."assignment_id", 'payerId', a."payer_id", 'item', a."item", 'cents', a."cents", 'deltaCents', a."delta_cents"))
FROM payroll.candidate_net a WHERE a.instance_id=p_instance_id AND a.candidate_id=p_candidate_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_net_store(p_instance_id uuid, p_candidate_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.candidate_net (
        instance_id, candidate_id, position1, member_count, "assignment_id", "payer_id", "item", "cents", "delta_cents")
    VALUES (
        p_instance_id,
        p_candidate_id,
        p_position1,
        p_count,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'payerId') #>> '{}')::uuid,
        ((v->'item') #>> '{}')::text,
        ((v->'cents') #>> '{}')::bigint,
        ((v->'deltaCents') #>> '{}')::bigint);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_original_value(p_instance_id uuid, p_candidate_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."candidate_id", 'candidateId', a."candidate_id", 'personId', a."person_id", 'periodId', a."period_id", 'month', a."month", 'state', a."state", 'recordedAt', to_char((a."recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."recorded_at_zone"='Z' THEN interval '0' ELSE a."recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."recorded_at_fraction"::text,2),'') || a."recorded_at_zone", 'operator', a."operator") ||
        jsonb_build_object('trials', CASE WHEN a."trials_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.candidate_trial_value(b.instance_id, b.candidate_id, b.position1) ORDER BY b.position1) FROM payroll.candidate_trial b WHERE b.instance_id=a.instance_id AND b.candidate_id=a.candidate_id),'[]'::jsonb) END, 'tax', (jsonb_build_object('revision', coalesce(a."tax_revision"::text,''), 'authorityId', coalesce(a."tax_authority_id"::text,''), 'assignmentId', coalesce(a."tax_assignment_id"::text,''), 'amountCents', a."tax_amount_cents", 'evidence', a."tax_evidence", 'basisKind', a."tax_basis_kind", 'region', a."tax_region") ||
        CASE WHEN a."tax_recorded_at" IS NOT NULL THEN jsonb_build_object('recordedAt', to_char((a."tax_recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."tax_recorded_at_zone"='Z' THEN interval '0' ELSE a."tax_recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."tax_recorded_at_fraction"::text,2),'') || a."tax_recorded_at_zone") ELSE '{}'::jsonb END ||
        CASE WHEN a."tax_employer_cents" IS NOT NULL THEN jsonb_build_object('employerCents', a."tax_employer_cents") ELSE '{}'::jsonb END), 'contribution', (jsonb_build_object('revision', coalesce(a."contribution_revision"::text,''), 'authorityId', coalesce(a."contribution_authority_id"::text,''), 'assignmentId', coalesce(a."contribution_assignment_id"::text,''), 'amountCents', a."contribution_amount_cents", 'evidence', a."contribution_evidence", 'basisKind', a."contribution_basis_kind", 'region', a."contribution_region") ||
        CASE WHEN a."contribution_recorded_at" IS NOT NULL THEN jsonb_build_object('recordedAt', to_char((a."contribution_recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."contribution_recorded_at_zone"='Z' THEN interval '0' ELSE a."contribution_recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."contribution_recorded_at_fraction"::text,2),'') || a."contribution_recorded_at_zone") ELSE '{}'::jsonb END ||
        CASE WHEN a."contribution_employer_cents" IS NOT NULL THEN jsonb_build_object('employerCents', a."contribution_employer_cents") ELSE '{}'::jsonb END), 'earnings', CASE WHEN a."earnings_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.candidate_earning_value(b.instance_id, b.candidate_id, b.position1) ORDER BY b.position1) FROM payroll.candidate_earning b WHERE b.instance_id=a.instance_id AND b.candidate_id=a.candidate_id),'[]'::jsonb) END, 'net', CASE WHEN a."net_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.candidate_net_value(b.instance_id, b.candidate_id, b.position1) ORDER BY b.position1) FROM payroll.candidate_net b WHERE b.instance_id=a.instance_id AND b.candidate_id=a.candidate_id),'[]'::jsonb) END, 'grossCents', a."gross_cents", 'netCents', a."net_cents", 'grossDeltaCents', a."gross_delta_cents") ||
        jsonb_build_object('netDeltaCents', a."net_delta_cents") ||
        CASE WHEN a."bonus_only" IS NOT NULL THEN jsonb_build_object('bonusOnly', a."bonus_only") ELSE '{}'::jsonb END ||
        CASE WHEN a."previous" IS NOT NULL THEN jsonb_build_object('previous', a."previous") ELSE '{}'::jsonb END)
FROM payroll.candidate_original a WHERE a.instance_id=p_instance_id AND a.candidate_id=p_candidate_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_original_store(p_instance_id uuid, p_candidate_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.candidate_original (
        instance_id, candidate_id, "bonus_only", "previous", "person_id", "period_id", "month", "state", "recorded_at", "recorded_at_fraction", "recorded_at_zone", "operator", "trials_count", "tax_recorded_at", "tax_recorded_at_fraction", "tax_recorded_at_zone", "tax_revision", "tax_authority_id", "tax_assignment_id", "tax_amount_cents", "tax_employer_cents", "tax_evidence", "tax_basis_kind", "tax_region", "contribution_recorded_at", "contribution_recorded_at_fraction", "contribution_recorded_at_zone", "contribution_revision", "contribution_authority_id", "contribution_assignment_id", "contribution_amount_cents", "contribution_employer_cents", "contribution_evidence", "contribution_basis_kind", "contribution_region", "earnings_count", "net_count", "gross_cents", "net_cents", "gross_delta_cents", "net_delta_cents")
    VALUES (
        p_instance_id,
        p_candidate_id,
        ((v->'bonusOnly') #>> '{}')::boolean,
        ((v->'previous') #>> '{}')::uuid,
        ((v->'personId') #>> '{}')::uuid,
        ((v->'periodId') #>> '{}')::uuid,
        ((v->'month') #>> '{}')::text,
        ((v->'state') #>> '{}')::text,
        regexp_replace(((v->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        ((v->'operator') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'trials'))='array' THEN jsonb_array_length((v->'trials')) WHEN (v->'trials')='null'::jsonb THEN -1 END,
        regexp_replace((((v->'tax')->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring((((v->'tax')->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring((((v->'tax')->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        nullif(((v->'tax')->'revision') #>> '{}','')::uuid,
        nullif(((v->'tax')->'authorityId') #>> '{}','')::uuid,
        nullif(((v->'tax')->'assignmentId') #>> '{}','')::uuid,
        (((v->'tax')->'amountCents') #>> '{}')::bigint,
        (((v->'tax')->'employerCents') #>> '{}')::bigint,
        (((v->'tax')->'evidence') #>> '{}')::text,
        (((v->'tax')->'basisKind') #>> '{}')::text,
        (((v->'tax')->'region') #>> '{}')::text,
        regexp_replace((((v->'contribution')->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring((((v->'contribution')->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring((((v->'contribution')->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        nullif(((v->'contribution')->'revision') #>> '{}','')::uuid,
        nullif(((v->'contribution')->'authorityId') #>> '{}','')::uuid,
        nullif(((v->'contribution')->'assignmentId') #>> '{}','')::uuid,
        (((v->'contribution')->'amountCents') #>> '{}')::bigint,
        (((v->'contribution')->'employerCents') #>> '{}')::bigint,
        (((v->'contribution')->'evidence') #>> '{}')::text,
        (((v->'contribution')->'basisKind') #>> '{}')::text,
        (((v->'contribution')->'region') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'earnings'))='array' THEN jsonb_array_length((v->'earnings')) WHEN (v->'earnings')='null'::jsonb THEN -1 END,
        CASE WHEN jsonb_typeof((v->'net'))='array' THEN jsonb_array_length((v->'net')) WHEN (v->'net')='null'::jsonb THEN -1 END,
        ((v->'grossCents') #>> '{}')::bigint,
        ((v->'netCents') #>> '{}')::bigint,
        ((v->'grossDeltaCents') #>> '{}')::bigint,
        ((v->'netDeltaCents') #>> '{}')::bigint);
    PERFORM payroll.candidate_trial_store(p_instance_id, p_candidate_id, n::integer,jsonb_array_length((v->'trials')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'trials'))='array' THEN (v->'trials') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.candidate_earning_store(p_instance_id, p_candidate_id, n::integer,jsonb_array_length((v->'earnings')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'earnings'))='array' THEN (v->'earnings') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.candidate_net_store(p_instance_id, p_candidate_id, n::integer,jsonb_array_length((v->'net')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'net'))='array' THEN (v->'net') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_original_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.trials_count,0),0) <> (SELECT count(*) FROM payroll.candidate_trial d WHERE d.instance_id=NEW.instance_id AND d.candidate_id=NEW.candidate_id) OR
       greatest(coalesce(NEW.earnings_count,0),0) <> (SELECT count(*) FROM payroll.candidate_earning d WHERE d.instance_id=NEW.instance_id AND d.candidate_id=NEW.candidate_id) OR
       greatest(coalesce(NEW.net_count,0),0) <> (SELECT count(*) FROM payroll.candidate_net d WHERE d.instance_id=NEW.instance_id AND d.candidate_id=NEW.candidate_id) THEN RAISE EXCEPTION 'incomplete payroll.candidate_original members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.candidate_original DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.candidate_original_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_members(v jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
SELECT CASE WHEN jsonb_typeof(v->'trials')='array' THEN jsonb_set(v,'{trials}',coalesce((
    SELECT jsonb_agg(jsonb_build_object('trial',tr) ORDER BY n) FROM jsonb_array_elements(v->'trials') WITH ORDINALITY m(tr,n)),'[]'::jsonb)) ELSE v END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.candidate_original_result(inst uuid,candidate uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE WHEN jsonb_typeof(v->'trials')='array' THEN jsonb_set(v,'{trials}',coalesce((
    SELECT jsonb_agg(tr->'trial' ORDER BY n) FROM jsonb_array_elements(v->'trials') WITH ORDINALITY m(tr,n)),'[]'::jsonb)) ELSE v END
FROM payroll.candidate_original_value(inst,candidate) original(v)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE affected bigint;
BEGIN
    SELECT count(*) INTO affected FROM payroll.settlement_candidate c WHERE jsonb_typeof(fact->'trials') IS DISTINCT FROM 'array'
      OR EXISTS(SELECT FROM jsonb_array_elements(fact->'trials') t WHERE NOT pg_input_is_valid(t->>'id','uuid')
        OR t IS DISTINCT FROM payroll.trial_original_result(c.instance_id,(t->>'id')::uuid));
    IF affected>0 THEN RAISE EXCEPTION 'payroll.settlement_candidate.fact.trials (rows): %',affected; END IF;
END $$;
-- +goose StatementEnd
SELECT payroll.candidate_original_store(instance_id,id,payroll.candidate_members(fact)) FROM payroll.settlement_candidate;
CREATE TABLE payroll.seal_original (
    instance_id uuid NOT NULL,
    result_id uuid NOT NULL,
    "candidate_id" uuid,
    "state" text,
    "recorded_at" timestamptz,
    "recorded_at_fraction" numeric,
    "recorded_at_zone" text,
    "operator" text,
    PRIMARY KEY (instance_id, result_id),
    FOREIGN KEY (instance_id, result_id) REFERENCES payroll.sealed_result (instance_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.seal_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.seal_original TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.seal_original_value(p_instance_id uuid, p_result_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."result_id", 'candidateId', a."candidate_id", 'state', a."state", 'recordedAt', to_char((a."recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."recorded_at_zone"='Z' THEN interval '0' ELSE a."recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."recorded_at_fraction"::text,2),'') || a."recorded_at_zone", 'operator', a."operator"))
FROM payroll.seal_original a WHERE a.instance_id=p_instance_id AND a.result_id=p_result_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.seal_original_store(p_instance_id uuid, p_result_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.seal_original (
        instance_id, result_id, "candidate_id", "state", "recorded_at", "recorded_at_fraction", "recorded_at_zone", "operator")
    VALUES (
        p_instance_id,
        p_result_id,
        ((v->'candidateId') #>> '{}')::uuid,
        ((v->'state') #>> '{}')::text,
        regexp_replace(((v->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        ((v->'operator') #>> '{}')::text);
END
$$;
-- +goose StatementEnd
SELECT payroll.seal_original_store(instance_id,id,fact) FROM payroll.sealed_result;
-- +goose StatementBegin
CREATE FUNCTION payroll.sealed_original_result(inst uuid,result uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT payroll.candidate_original_result(inst,r.candidate_id) || payroll.seal_original_value(inst,result)
FROM payroll.sealed_result r WHERE (r.instance_id,r.id)=(inst,result)
$$;
-- +goose StatementEnd
CREATE TABLE payroll.slip_original (
    instance_id uuid NOT NULL,
    slip_id uuid NOT NULL,
    "result_id" uuid,
    "replaces" uuid,
    "recorded_at" timestamptz,
    "recorded_at_fraction" numeric,
    "recorded_at_zone" text,
    "operator" text,
    "channel" text,
    PRIMARY KEY (instance_id, slip_id),
    FOREIGN KEY (instance_id, slip_id) REFERENCES payroll.payslip (instance_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.slip_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.slip_original TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.slip_original_value(p_instance_id uuid, p_slip_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."slip_id", 'resultId', a."result_id", 'recordedAt', to_char((a."recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."recorded_at_zone"='Z' THEN interval '0' ELSE a."recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."recorded_at_fraction"::text,2),'') || a."recorded_at_zone", 'operator', a."operator", 'channel', a."channel") ||
        CASE WHEN a."replaces" IS NOT NULL THEN jsonb_build_object('replaces', a."replaces") ELSE '{}'::jsonb END)
FROM payroll.slip_original a WHERE a.instance_id=p_instance_id AND a.slip_id=p_slip_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.slip_original_store(p_instance_id uuid, p_slip_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.slip_original (
        instance_id, slip_id, "result_id", "replaces", "recorded_at", "recorded_at_fraction", "recorded_at_zone", "operator", "channel")
    VALUES (
        p_instance_id,
        p_slip_id,
        ((v->'resultId') #>> '{}')::uuid,
        ((v->'replaces') #>> '{}')::uuid,
        regexp_replace(((v->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        ((v->'operator') #>> '{}')::text,
        ((v->'channel') #>> '{}')::text);
END
$$;
-- +goose StatementEnd
SELECT payroll.slip_original_store(instance_id,id,fact) FROM payroll.payslip;
ALTER TABLE payroll.settlement_receipt ADD candidate_response uuid, ADD sealed_response uuid, ADD slip_response uuid, ADD response_state text;
ALTER TABLE payroll.settlement_receipt DISABLE TRIGGER immutable_settlement_receipt;
UPDATE payroll.settlement_receipt SET candidate_response=CASE WHEN fact->>'state' IN ('CANCELLED','PENDING') THEN (fact->>'id')::uuid END,
    sealed_response=CASE WHEN fact->>'state'='SEALED' THEN (fact->>'id')::uuid END,
    slip_response=CASE WHEN fact ? 'resultId' THEN (fact->>'id')::uuid END,response_state=fact->>'state';
ALTER TABLE payroll.settlement_receipt ENABLE TRIGGER immutable_settlement_receipt;
-- +goose StatementBegin
CREATE FUNCTION payroll.settlement_response(inst uuid,subject uuid,request uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE WHEN candidate_response IS NOT NULL THEN payroll.candidate_original_result(inst,candidate_response) || jsonb_build_object('state',response_state)
    WHEN sealed_response IS NOT NULL THEN payroll.sealed_original_result(inst,sealed_response)
    WHEN slip_response IS NOT NULL THEN payroll.slip_original_value(inst,slip_response) END
FROM payroll.settlement_receipt WHERE (instance_id,subject_id,request_id)=(inst,subject,request)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE errors text;
BEGIN
    SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO errors FROM (
        SELECT 'payroll.trial.result' field,count(*) n FROM payroll.trial WHERE result IS DISTINCT FROM payroll.trial_original_result(instance_id,id)
        UNION ALL
        SELECT 'payroll.settlement_candidate.fact' field,count(*) n FROM payroll.settlement_candidate WHERE fact IS DISTINCT FROM payroll.candidate_original_result(instance_id,id)
        UNION ALL
        SELECT 'payroll.sealed_result.fact' field,count(*) n FROM payroll.sealed_result WHERE fact IS DISTINCT FROM payroll.sealed_original_result(instance_id,id)
        UNION ALL
        SELECT 'payroll.payslip.fact' field,count(*) n FROM payroll.payslip WHERE fact IS DISTINCT FROM payroll.slip_original_value(instance_id,id)
        UNION ALL
        SELECT 'payroll.settlement_receipt.fact' field,count(*) n FROM payroll.settlement_receipt WHERE fact IS DISTINCT FROM payroll.settlement_response(instance_id,subject_id,request_id)
    ) totals WHERE n>0;
    IF errors IS NOT NULL THEN RAISE EXCEPTION 'original reconciliation (rows): %',errors; END IF;
END $$;
-- +goose StatementEnd
SET CONSTRAINTS ALL IMMEDIATE;
ALTER TABLE payroll.trial DROP COLUMN result, ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.trial_original(instance_id,trial_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.settlement_candidate DROP COLUMN fact, ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.candidate_original(instance_id,candidate_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.sealed_result DROP COLUMN fact, ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.seal_original(instance_id,result_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.payslip DROP COLUMN fact, ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.slip_original(instance_id,slip_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.settlement_receipt DROP COLUMN fact, ADD CHECK(num_nonnulls(candidate_response,sealed_response,slip_response)=1),
    ADD FOREIGN KEY(instance_id,candidate_response) REFERENCES payroll.settlement_candidate(instance_id,id),
    ADD FOREIGN KEY(instance_id,sealed_response) REFERENCES payroll.sealed_result(instance_id,id),
    ADD FOREIGN KEY(instance_id,slip_response) REFERENCES payroll.payslip(instance_id,id);
ALTER TABLE payroll.trial_allowance_watermark ADD UNIQUE(instance_id,trial_id,source_id);
CREATE INDEX trial_earning_component_dates ON payroll.trial_earning_line(instance_id,component_id,"from",until);
CREATE INDEX trial_group_attribution_dates ON payroll.trial_attribution_segment(instance_id,group_id,"from",until);
-- +goose Down
SELECT 1/0;
