-- +goose Up
LOCK TABLE payroll.inbox,payroll.adoption,payroll.bonus_adoption IN ACCESS EXCLUSIVE MODE;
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
DO $$
DECLARE issues text;
BEGIN
    WITH invalid AS (
        SELECT ROW(instance_id,delivery_id)::text identity,field FROM payroll.inbox
        CROSS JOIN LATERAL pg_temp.original_field_issues(envelope,'{"deliveryId":"uuid","instanceId":"uuid","assignmentId":"uuid","personId":"uuid","employerId":"uuid","assignmentSource":"uuid0","?sourceId":"uuid","version":"number","purpose":"text","?predecessor":"uuid","from":"date","?until":"date","action":"text","reason":"text","decisionDate":"date","recordedAt":"instant","original":{"awardId":"uuid0","revision":"uuid0","?currency":"text","?frequency":"text","?unit":"text","amount":"decimal0","planId":"uuid0","planRevision":"uuid0","rateRevision":"uuid0","componentId":"uuid0","componentName":"text","appliedSteps":["text"]},"?effective":{"awardId":"uuid0","revision":"uuid0","?currency":"text","?frequency":"text","?unit":"text","amount":"decimal0","planId":"uuid0","planRevision":"uuid0","rateRevision":"uuid0","componentId":"uuid0","componentName":"text","appliedSteps":["text"]},"?parts":[{"from":"date","?until":"date","assignmentId":"uuid0","assignmentSource":"uuid0","entitlement":"text","mode":"text","scopeVersion":"uuid0","planSource":"uuid0","quote":{"awardId":"uuid0","revision":"uuid0","?currency":"text","?frequency":"text","?unit":"text","amount":"decimal0","planId":"uuid0","planRevision":"uuid0","rateRevision":"uuid0","componentId":"uuid0","componentName":"text","appliedSteps":["text"]},"?issue":"text"}]}'::jsonb,'payroll.inbox.envelope') field
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM payroll.adoption
        CROSS JOIN LATERAL pg_temp.original_field_issues(mappings,'[{"revision":"uuid","from":"date","?item":"text","frequency":"text","factor":"int","?deleted":"bool"}]'::jsonb,'payroll.adoption.mappings') field
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM payroll.bonus_adoption
        CROSS JOIN LATERAL pg_temp.original_field_issues(fact,'{"grantId":"uuid","?revisionId":"uuid","?version":"int","?withdrawn":"bool","cycleId":"uuid","lineId":"uuid","rosterVersion":"int","assignmentId":"uuid","personId":"uuid","effectiveDate":"date","componentId":"uuid","name":"text","amountCents":"number"}'::jsonb,'payroll.bonus_adoption.fact') field
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM
        (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counted;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped original fields (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE payroll.received_delivery (
    instance_id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    "assignment_id" uuid,
    "person_id" uuid,
    "employer_id" uuid,
    "assignment_source" uuid,
    "source_id" uuid,
    "version" bigint,
    "purpose" text,
    "predecessor" uuid,
    "from" date,
    "until" date,
    "action" text,
    "reason" text,
    "decision_date" date,
    "recorded_at" timestamptz,
    "recorded_at_fraction" numeric,
    "recorded_at_zone" text,
    "original_award_id" uuid,
    "original_revision" uuid,
    "original_currency" text,
    "original_frequency" text,
    "original_unit" text,
    "original_amount" numeric,
    "original_plan_id" uuid,
    "original_plan_revision" uuid,
    "original_rate_revision" uuid,
    "original_component_id" uuid,
    "original_component_name" text,
    "original_applied_steps_count" integer CHECK("original_applied_steps_count">=-1),
    "effective_award_id" uuid,
    "effective_revision" uuid,
    "effective_currency" text,
    "effective_frequency" text,
    "effective_unit" text,
    "effective_amount" numeric,
    "effective_plan_id" uuid,
    "effective_plan_revision" uuid,
    "effective_rate_revision" uuid,
    "effective_component_id" uuid,
    "effective_component_name" text,
    "effective_applied_steps_count" integer CHECK("effective_applied_steps_count">=-1),
    "effective_present" boolean NOT NULL,
    "parts_count" integer CHECK("parts_count">=-1),
    PRIMARY KEY (instance_id, delivery_id),
    FOREIGN KEY (instance_id, delivery_id) REFERENCES payroll.inbox (instance_id, delivery_id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, delivery_id, original_applied_steps_count),
    UNIQUE (instance_id, delivery_id, effective_applied_steps_count),
    UNIQUE (instance_id, delivery_id, parts_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.received_delivery FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.received_delivery TO chnhcm_app;
CREATE TABLE payroll.received_original_step (
    instance_id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "value" text,
    PRIMARY KEY (instance_id, delivery_id, position1),
    FOREIGN KEY (instance_id, delivery_id, member_count) REFERENCES payroll.received_delivery (instance_id, delivery_id, original_applied_steps_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.received_original_step FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.received_original_step TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.received_original_step_value(p_instance_id uuid, p_delivery_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.received_original_step a WHERE a.instance_id=p_instance_id AND a.delivery_id=p_delivery_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_original_step_store(p_instance_id uuid, p_delivery_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.received_original_step (
        instance_id, delivery_id, position1, member_count, "value")
    VALUES (
        p_instance_id,
        p_delivery_id,
        p_position1,
        p_count,
        (v #>> '{}')::text);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.received_effective_step (
    instance_id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "value" text,
    PRIMARY KEY (instance_id, delivery_id, position1),
    FOREIGN KEY (instance_id, delivery_id, member_count) REFERENCES payroll.received_delivery (instance_id, delivery_id, effective_applied_steps_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.received_effective_step FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.received_effective_step TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.received_effective_step_value(p_instance_id uuid, p_delivery_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.received_effective_step a WHERE a.instance_id=p_instance_id AND a.delivery_id=p_delivery_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_effective_step_store(p_instance_id uuid, p_delivery_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.received_effective_step (
        instance_id, delivery_id, position1, member_count, "value")
    VALUES (
        p_instance_id,
        p_delivery_id,
        p_position1,
        p_count,
        (v #>> '{}')::text);
END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.received_delivery_part (
    instance_id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    "assignment_id" uuid,
    "assignment_source" uuid,
    "entitlement" text,
    "mode" text,
    "scope_version" uuid,
    "plan_source" uuid,
    "quote_award_id" uuid,
    "quote_revision" uuid,
    "quote_currency" text,
    "quote_frequency" text,
    "quote_unit" text,
    "quote_amount" numeric,
    "quote_plan_id" uuid,
    "quote_plan_revision" uuid,
    "quote_rate_revision" uuid,
    "quote_component_id" uuid,
    "quote_component_name" text,
    "quote_applied_steps_count" integer CHECK("quote_applied_steps_count">=-1),
    "issue" text,
    PRIMARY KEY (instance_id, delivery_id, position1),
    FOREIGN KEY (instance_id, delivery_id, member_count) REFERENCES payroll.received_delivery (instance_id, delivery_id, parts_count),
    UNIQUE (instance_id, delivery_id, position1, quote_applied_steps_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.received_delivery_part FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.received_delivery_part TO chnhcm_app;
CREATE TABLE payroll.received_part_step (
    instance_id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    member_count integer NOT NULL CHECK(position2 BETWEEN 1 AND member_count),
    "value" text,
    PRIMARY KEY (instance_id, delivery_id, position1, position2),
    FOREIGN KEY (instance_id, delivery_id, position1, member_count) REFERENCES payroll.received_delivery_part (instance_id, delivery_id, position1, quote_applied_steps_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.received_part_step FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.received_part_step TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.received_part_step_value(p_instance_id uuid, p_delivery_id uuid, p_position1 integer, p_position2 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.received_part_step a WHERE a.instance_id=p_instance_id AND a.delivery_id=p_delivery_id AND a.position1=p_position1 AND a.position2=p_position2
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_part_step_store(p_instance_id uuid, p_delivery_id uuid, p_position1 integer, p_position2 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.received_part_step (
        instance_id, delivery_id, position1, position2, member_count, "value")
    VALUES (
        p_instance_id,
        p_delivery_id,
        p_position1,
        p_position2,
        p_count,
        (v #>> '{}')::text);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_part_value(p_instance_id uuid, p_delivery_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'assignmentId', coalesce(a."assignment_id"::text,''), 'assignmentSource', coalesce(a."assignment_source"::text,''), 'entitlement', a."entitlement", 'mode', a."mode", 'scopeVersion', coalesce(a."scope_version"::text,''), 'planSource', coalesce(a."plan_source"::text,''), 'quote', (jsonb_build_object('awardId', coalesce(a."quote_award_id"::text,''), 'revision', coalesce(a."quote_revision"::text,''), 'amount', coalesce(a."quote_amount"::text,''), 'planId', coalesce(a."quote_plan_id"::text,''), 'planRevision', coalesce(a."quote_plan_revision"::text,''), 'rateRevision', coalesce(a."quote_rate_revision"::text,''), 'componentId', coalesce(a."quote_component_id"::text,''), 'componentName', a."quote_component_name") ||
        jsonb_build_object('appliedSteps', CASE WHEN a."quote_applied_steps_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.received_part_step_value(b.instance_id, b.delivery_id, b.position1, b.position2) ORDER BY b.position2) FROM payroll.received_part_step b WHERE b.instance_id=a.instance_id AND b.delivery_id=a.delivery_id AND b.position1=a.position1),'[]'::jsonb) END) ||
        CASE WHEN a."quote_currency" IS NOT NULL THEN jsonb_build_object('currency', a."quote_currency") ELSE '{}'::jsonb END ||
        CASE WHEN a."quote_frequency" IS NOT NULL THEN jsonb_build_object('frequency', a."quote_frequency") ELSE '{}'::jsonb END ||
        CASE WHEN a."quote_unit" IS NOT NULL THEN jsonb_build_object('unit', a."quote_unit") ELSE '{}'::jsonb END)) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."issue" IS NOT NULL THEN jsonb_build_object('issue', a."issue") ELSE '{}'::jsonb END)
FROM payroll.received_delivery_part a WHERE a.instance_id=p_instance_id AND a.delivery_id=p_delivery_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_part_store(p_instance_id uuid, p_delivery_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.received_delivery_part (
        instance_id, delivery_id, position1, member_count, "from", "until", "assignment_id", "assignment_source", "entitlement", "mode", "scope_version", "plan_source", "quote_award_id", "quote_revision", "quote_currency", "quote_frequency", "quote_unit", "quote_amount", "quote_plan_id", "quote_plan_revision", "quote_rate_revision", "quote_component_id", "quote_component_name", "quote_applied_steps_count", "issue")
    VALUES (
        p_instance_id,
        p_delivery_id,
        p_position1,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        nullif((v->'assignmentId') #>> '{}','')::uuid,
        nullif((v->'assignmentSource') #>> '{}','')::uuid,
        ((v->'entitlement') #>> '{}')::text,
        ((v->'mode') #>> '{}')::text,
        nullif((v->'scopeVersion') #>> '{}','')::uuid,
        nullif((v->'planSource') #>> '{}','')::uuid,
        nullif(((v->'quote')->'awardId') #>> '{}','')::uuid,
        nullif(((v->'quote')->'revision') #>> '{}','')::uuid,
        (((v->'quote')->'currency') #>> '{}')::text,
        (((v->'quote')->'frequency') #>> '{}')::text,
        (((v->'quote')->'unit') #>> '{}')::text,
        nullif(((v->'quote')->'amount') #>> '{}','')::numeric,
        nullif(((v->'quote')->'planId') #>> '{}','')::uuid,
        nullif(((v->'quote')->'planRevision') #>> '{}','')::uuid,
        nullif(((v->'quote')->'rateRevision') #>> '{}','')::uuid,
        nullif(((v->'quote')->'componentId') #>> '{}','')::uuid,
        (((v->'quote')->'componentName') #>> '{}')::text,
        CASE WHEN jsonb_typeof(((v->'quote')->'appliedSteps'))='array' THEN jsonb_array_length(((v->'quote')->'appliedSteps')) WHEN ((v->'quote')->'appliedSteps')='null'::jsonb THEN -1 END,
        ((v->'issue') #>> '{}')::text);
    PERFORM payroll.received_part_step_store(p_instance_id, p_delivery_id, p_position1, n::integer,jsonb_array_length(((v->'quote')->'appliedSteps')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(((v->'quote')->'appliedSteps'))='array' THEN ((v->'quote')->'appliedSteps') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_part_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.quote_applied_steps_count,0),0) <> (SELECT count(*) FROM payroll.received_part_step d WHERE d.instance_id=NEW.instance_id AND d.delivery_id=NEW.delivery_id AND d.position1=NEW.position1) THEN RAISE EXCEPTION 'incomplete payroll.received_delivery_part members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.received_delivery_part DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.received_delivery_part_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_value(p_instance_id uuid, p_delivery_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('deliveryId', a."delivery_id", 'instanceId', a."instance_id", 'assignmentId', a."assignment_id", 'personId', a."person_id", 'employerId', a."employer_id", 'assignmentSource', coalesce(a."assignment_source"::text,''), 'version', a."version", 'purpose', a."purpose") ||
        jsonb_build_object('from', a."from", 'action', a."action", 'reason', a."reason", 'decisionDate', a."decision_date", 'recordedAt', to_char((a."recorded_at" AT TIME ZONE 'UTC') + CASE WHEN a."recorded_at_zone"='Z' THEN interval '0' ELSE a."recorded_at_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."recorded_at_fraction"::text,2),'') || a."recorded_at_zone", 'original', (jsonb_build_object('awardId', coalesce(a."original_award_id"::text,''), 'revision', coalesce(a."original_revision"::text,''), 'amount', coalesce(a."original_amount"::text,''), 'planId', coalesce(a."original_plan_id"::text,''), 'planRevision', coalesce(a."original_plan_revision"::text,''), 'rateRevision', coalesce(a."original_rate_revision"::text,''), 'componentId', coalesce(a."original_component_id"::text,''), 'componentName', a."original_component_name") ||
        jsonb_build_object('appliedSteps', CASE WHEN a."original_applied_steps_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.received_original_step_value(b.instance_id, b.delivery_id, b.position1) ORDER BY b.position1) FROM payroll.received_original_step b WHERE b.instance_id=a.instance_id AND b.delivery_id=a.delivery_id),'[]'::jsonb) END) ||
        CASE WHEN a."original_currency" IS NOT NULL THEN jsonb_build_object('currency', a."original_currency") ELSE '{}'::jsonb END ||
        CASE WHEN a."original_frequency" IS NOT NULL THEN jsonb_build_object('frequency', a."original_frequency") ELSE '{}'::jsonb END ||
        CASE WHEN a."original_unit" IS NOT NULL THEN jsonb_build_object('unit', a."original_unit") ELSE '{}'::jsonb END)) ||
        CASE WHEN a."source_id" IS NOT NULL THEN jsonb_build_object('sourceId', a."source_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."predecessor" IS NOT NULL THEN jsonb_build_object('predecessor', a."predecessor") ELSE '{}'::jsonb END ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."effective_present" THEN jsonb_build_object('effective', (jsonb_build_object('awardId', coalesce(a."effective_award_id"::text,''), 'revision', coalesce(a."effective_revision"::text,''), 'amount', coalesce(a."effective_amount"::text,''), 'planId', coalesce(a."effective_plan_id"::text,''), 'planRevision', coalesce(a."effective_plan_revision"::text,''), 'rateRevision', coalesce(a."effective_rate_revision"::text,''), 'componentId', coalesce(a."effective_component_id"::text,''), 'componentName', a."effective_component_name") ||
        jsonb_build_object('appliedSteps', CASE WHEN a."effective_applied_steps_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.received_effective_step_value(b.instance_id, b.delivery_id, b.position1) ORDER BY b.position1) FROM payroll.received_effective_step b WHERE b.instance_id=a.instance_id AND b.delivery_id=a.delivery_id),'[]'::jsonb) END) ||
        CASE WHEN a."effective_currency" IS NOT NULL THEN jsonb_build_object('currency', a."effective_currency") ELSE '{}'::jsonb END ||
        CASE WHEN a."effective_frequency" IS NOT NULL THEN jsonb_build_object('frequency', a."effective_frequency") ELSE '{}'::jsonb END ||
        CASE WHEN a."effective_unit" IS NOT NULL THEN jsonb_build_object('unit', a."effective_unit") ELSE '{}'::jsonb END)) ELSE '{}'::jsonb END ||
        CASE WHEN a."parts_count" IS NOT NULL THEN jsonb_build_object('parts', CASE WHEN a."parts_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.received_delivery_part_value(b.instance_id, b.delivery_id, b.position1) ORDER BY b.position1) FROM payroll.received_delivery_part b WHERE b.instance_id=a.instance_id AND b.delivery_id=a.delivery_id),'[]'::jsonb) END) ELSE '{}'::jsonb END)
FROM payroll.received_delivery a WHERE a.instance_id=p_instance_id AND a.delivery_id=p_delivery_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_store(p_instance_id uuid, p_delivery_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.received_delivery (
        instance_id, delivery_id, "assignment_id", "person_id", "employer_id", "assignment_source", "source_id", "version", "purpose", "predecessor", "from", "until", "action", "reason", "decision_date", "recorded_at", "recorded_at_fraction", "recorded_at_zone", "original_award_id", "original_revision", "original_currency", "original_frequency", "original_unit", "original_amount", "original_plan_id", "original_plan_revision", "original_rate_revision", "original_component_id", "original_component_name", "original_applied_steps_count", "effective_award_id", "effective_revision", "effective_currency", "effective_frequency", "effective_unit", "effective_amount", "effective_plan_id", "effective_plan_revision", "effective_rate_revision", "effective_component_id", "effective_component_name", "effective_applied_steps_count", "effective_present", "parts_count")
    VALUES (
        p_instance_id,
        p_delivery_id,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'personId') #>> '{}')::uuid,
        ((v->'employerId') #>> '{}')::uuid,
        nullif((v->'assignmentSource') #>> '{}','')::uuid,
        ((v->'sourceId') #>> '{}')::uuid,
        ((v->'version') #>> '{}')::bigint,
        ((v->'purpose') #>> '{}')::text,
        ((v->'predecessor') #>> '{}')::uuid,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        ((v->'action') #>> '{}')::text,
        ((v->'reason') #>> '{}')::text,
        ((v->'decisionDate') #>> '{}')::date,
        regexp_replace(((v->'recordedAt') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'recordedAt') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'recordedAt') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        nullif(((v->'original')->'awardId') #>> '{}','')::uuid,
        nullif(((v->'original')->'revision') #>> '{}','')::uuid,
        (((v->'original')->'currency') #>> '{}')::text,
        (((v->'original')->'frequency') #>> '{}')::text,
        (((v->'original')->'unit') #>> '{}')::text,
        nullif(((v->'original')->'amount') #>> '{}','')::numeric,
        nullif(((v->'original')->'planId') #>> '{}','')::uuid,
        nullif(((v->'original')->'planRevision') #>> '{}','')::uuid,
        nullif(((v->'original')->'rateRevision') #>> '{}','')::uuid,
        nullif(((v->'original')->'componentId') #>> '{}','')::uuid,
        (((v->'original')->'componentName') #>> '{}')::text,
        CASE WHEN jsonb_typeof(((v->'original')->'appliedSteps'))='array' THEN jsonb_array_length(((v->'original')->'appliedSteps')) WHEN ((v->'original')->'appliedSteps')='null'::jsonb THEN -1 END,
        nullif(((v->'effective')->'awardId') #>> '{}','')::uuid,
        nullif(((v->'effective')->'revision') #>> '{}','')::uuid,
        (((v->'effective')->'currency') #>> '{}')::text,
        (((v->'effective')->'frequency') #>> '{}')::text,
        (((v->'effective')->'unit') #>> '{}')::text,
        nullif(((v->'effective')->'amount') #>> '{}','')::numeric,
        nullif(((v->'effective')->'planId') #>> '{}','')::uuid,
        nullif(((v->'effective')->'planRevision') #>> '{}','')::uuid,
        nullif(((v->'effective')->'rateRevision') #>> '{}','')::uuid,
        nullif(((v->'effective')->'componentId') #>> '{}','')::uuid,
        (((v->'effective')->'componentName') #>> '{}')::text,
        CASE WHEN jsonb_typeof(((v->'effective')->'appliedSteps'))='array' THEN jsonb_array_length(((v->'effective')->'appliedSteps')) WHEN ((v->'effective')->'appliedSteps')='null'::jsonb THEN -1 END,
        coalesce(v ? 'effective',false),
        CASE WHEN jsonb_typeof((v->'parts'))='array' THEN jsonb_array_length((v->'parts')) WHEN (v->'parts')='null'::jsonb THEN -1 END);
    PERFORM payroll.received_original_step_store(p_instance_id, p_delivery_id, n::integer,jsonb_array_length(((v->'original')->'appliedSteps')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(((v->'original')->'appliedSteps'))='array' THEN ((v->'original')->'appliedSteps') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.received_effective_step_store(p_instance_id, p_delivery_id, n::integer,jsonb_array_length(((v->'effective')->'appliedSteps')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(((v->'effective')->'appliedSteps'))='array' THEN ((v->'effective')->'appliedSteps') END) WITH ORDINALITY items(member,n);
    PERFORM payroll.received_delivery_part_store(p_instance_id, p_delivery_id, n::integer,jsonb_array_length((v->'parts')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'parts'))='array' THEN (v->'parts') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.received_delivery_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.original_applied_steps_count,0),0) <> (SELECT count(*) FROM payroll.received_original_step d WHERE d.instance_id=NEW.instance_id AND d.delivery_id=NEW.delivery_id) OR
       greatest(coalesce(NEW.effective_applied_steps_count,0),0) <> (SELECT count(*) FROM payroll.received_effective_step d WHERE d.instance_id=NEW.instance_id AND d.delivery_id=NEW.delivery_id) OR
       greatest(coalesce(NEW.parts_count,0),0) <> (SELECT count(*) FROM payroll.received_delivery_part d WHERE d.instance_id=NEW.instance_id AND d.delivery_id=NEW.delivery_id) THEN RAISE EXCEPTION 'incomplete payroll.received_delivery members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.received_delivery DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.received_delivery_complete();
SELECT payroll.received_delivery_store(instance_id,delivery_id,envelope) FROM payroll.inbox;

CREATE TABLE payroll.adoption_basis (
    instance_id uuid NOT NULL,
    adoption_id uuid NOT NULL,
    "member_count" integer CHECK("member_count">=-1),
    PRIMARY KEY (instance_id, adoption_id),
    FOREIGN KEY (instance_id, adoption_id) REFERENCES payroll.adoption (instance_id, id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, adoption_id, member_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.adoption_basis FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.adoption_basis TO chnhcm_app;
CREATE TABLE payroll.adopted_mapping (
    instance_id uuid NOT NULL,
    adoption_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "revision" uuid,
    "from" date,
    "item" text,
    "frequency" text,
    "factor" integer,
    "deleted" boolean,
    PRIMARY KEY (instance_id, adoption_id, position1),
    FOREIGN KEY (instance_id, adoption_id, member_count) REFERENCES payroll.adoption_basis (instance_id, adoption_id, member_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.adopted_mapping FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.adopted_mapping TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.adopted_mapping_value(p_instance_id uuid, p_adoption_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('revision', a."revision", 'from', a."from", 'frequency', a."frequency", 'factor', a."factor") ||
        CASE WHEN a."item" IS NOT NULL THEN jsonb_build_object('item', a."item") ELSE '{}'::jsonb END ||
        CASE WHEN a."deleted" IS NOT NULL THEN jsonb_build_object('deleted', a."deleted") ELSE '{}'::jsonb END)
FROM payroll.adopted_mapping a WHERE a.instance_id=p_instance_id AND a.adoption_id=p_adoption_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.adopted_mapping_store(p_instance_id uuid, p_adoption_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.adopted_mapping (
        instance_id, adoption_id, position1, member_count, "revision", "from", "item", "frequency", "factor", "deleted")
    VALUES (
        p_instance_id,
        p_adoption_id,
        p_position1,
        p_count,
        ((v->'revision') #>> '{}')::uuid,
        ((v->'from') #>> '{}')::date,
        ((v->'item') #>> '{}')::text,
        ((v->'frequency') #>> '{}')::text,
        ((v->'factor') #>> '{}')::integer,
        ((v->'deleted') #>> '{}')::boolean);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.adoption_basis_value(p_instance_id uuid, p_adoption_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE WHEN a."member_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.adopted_mapping_value(b.instance_id, b.adoption_id, b.position1) ORDER BY b.position1) FROM payroll.adopted_mapping b WHERE b.instance_id=a.instance_id AND b.adoption_id=a.adoption_id),'[]'::jsonb) END
FROM payroll.adoption_basis a WHERE a.instance_id=p_instance_id AND a.adoption_id=p_adoption_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.adoption_basis_store(p_instance_id uuid, p_adoption_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.adoption_basis (
        instance_id, adoption_id, "member_count")
    VALUES (
        p_instance_id,
        p_adoption_id,
        CASE WHEN jsonb_typeof(v)='array' THEN jsonb_array_length(v) WHEN v='null'::jsonb THEN -1 END);
    PERFORM payroll.adopted_mapping_store(p_instance_id, p_adoption_id, n::integer,jsonb_array_length(v), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(v)='array' THEN v END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.adoption_basis_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.member_count,0),0) <> (SELECT count(*) FROM payroll.adopted_mapping d WHERE d.instance_id=NEW.instance_id AND d.adoption_id=NEW.adoption_id) THEN RAISE EXCEPTION 'incomplete payroll.adoption_basis members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.adoption_basis DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.adoption_basis_complete();
SELECT payroll.adoption_basis_store(instance_id,id,mappings) FROM payroll.adoption;

CREATE TABLE payroll.adopted_bonus (
    instance_id uuid NOT NULL,
    adoption_id uuid NOT NULL,
    "grant_id" uuid,
    "revision_id" uuid,
    "version" integer,
    "withdrawn" boolean,
    "cycle_id" uuid,
    "line_id" uuid,
    "roster_version" integer,
    "assignment_id" uuid,
    "person_id" uuid,
    "effective_date" date,
    "component_id" uuid,
    "name" text,
    "amount_cents" bigint,
    PRIMARY KEY (instance_id, adoption_id),
    FOREIGN KEY (instance_id, adoption_id) REFERENCES payroll.bonus_adoption (instance_id, id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.adopted_bonus FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.adopted_bonus TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.adopted_bonus_value(p_instance_id uuid, p_adoption_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('grantId', a."grant_id", 'cycleId', a."cycle_id", 'lineId', a."line_id", 'rosterVersion', a."roster_version", 'assignmentId', a."assignment_id", 'personId', a."person_id", 'effectiveDate', a."effective_date", 'componentId', a."component_id") ||
        jsonb_build_object('name', a."name", 'amountCents', a."amount_cents") ||
        CASE WHEN a."revision_id" IS NOT NULL THEN jsonb_build_object('revisionId', a."revision_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."version" IS NOT NULL THEN jsonb_build_object('version', a."version") ELSE '{}'::jsonb END ||
        CASE WHEN a."withdrawn" IS NOT NULL THEN jsonb_build_object('withdrawn', a."withdrawn") ELSE '{}'::jsonb END)
FROM payroll.adopted_bonus a WHERE a.instance_id=p_instance_id AND a.adoption_id=p_adoption_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.adopted_bonus_store(p_instance_id uuid, p_adoption_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.adopted_bonus (
        instance_id, adoption_id, "grant_id", "revision_id", "version", "withdrawn", "cycle_id", "line_id", "roster_version", "assignment_id", "person_id", "effective_date", "component_id", "name", "amount_cents")
    VALUES (
        p_instance_id,
        p_adoption_id,
        ((v->'grantId') #>> '{}')::uuid,
        ((v->'revisionId') #>> '{}')::uuid,
        ((v->'version') #>> '{}')::integer,
        ((v->'withdrawn') #>> '{}')::boolean,
        ((v->'cycleId') #>> '{}')::uuid,
        ((v->'lineId') #>> '{}')::uuid,
        ((v->'rosterVersion') #>> '{}')::integer,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'personId') #>> '{}')::uuid,
        ((v->'effectiveDate') #>> '{}')::date,
        ((v->'componentId') #>> '{}')::uuid,
        ((v->'name') #>> '{}')::text,
        ((v->'amountCents') #>> '{}')::bigint);
END
$$;
-- +goose StatementEnd
SELECT payroll.adopted_bonus_store(instance_id,id,fact) FROM payroll.bonus_adoption;
-- +goose StatementBegin
DO $$
DECLARE errors text;
BEGIN
    SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO errors FROM (
        SELECT 'payroll.inbox.envelope' field,count(*) n FROM payroll.inbox WHERE envelope IS DISTINCT FROM payroll.received_delivery_value(instance_id,delivery_id)
        UNION ALL
        SELECT 'payroll.adoption.mappings' field,count(*) n FROM payroll.adoption WHERE mappings IS DISTINCT FROM payroll.adoption_basis_value(instance_id,id)
        UNION ALL
        SELECT 'payroll.bonus_adoption.fact' field,count(*) n FROM payroll.bonus_adoption WHERE fact IS DISTINCT FROM payroll.adopted_bonus_value(instance_id,id)
    ) totals WHERE n>0;
    IF errors IS NOT NULL THEN RAISE EXCEPTION 'original reconciliation (rows): %',errors; END IF;
END $$;
-- +goose StatementEnd
SET CONSTRAINTS ALL IMMEDIATE;
-- The original 00079 generated key already has consumers. Keep its values,
-- primary key and incoming foreign keys when removing its JSON expression.
ALTER TABLE payroll.bonus_adoption ALTER COLUMN source_revision DROP EXPRESSION;
ALTER TABLE payroll.adopted_mapping ADD FOREIGN KEY (instance_id,revision) REFERENCES payroll.mapping(instance_id,revision);
ALTER TABLE payroll.adopted_bonus ADD CHECK (amount_cents>=0 AND roster_version>0);
ALTER TABLE payroll.received_delivery ADD CHECK (version>0);
ALTER TABLE payroll.received_delivery ADD stream_id uuid GENERATED ALWAYS AS (coalesce(source_id,assignment_id)) STORED,
    ADD UNIQUE(instance_id,delivery_id,stream_id,version);
ALTER TABLE payroll.inbox ADD FOREIGN KEY(instance_id,delivery_id,source_id,version)
    REFERENCES payroll.received_delivery(instance_id,delivery_id,stream_id,version) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.adopted_bonus ADD adopted_source_revision uuid GENERATED ALWAYS AS (coalesce(revision_id,grant_id)) STORED,
    ADD UNIQUE(instance_id,adoption_id,grant_id,adopted_source_revision);
ALTER TABLE payroll.bonus_adoption ADD FOREIGN KEY(instance_id,id,grant_id,source_revision)
    REFERENCES payroll.adopted_bonus(instance_id,adoption_id,grant_id,adopted_source_revision) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.inbox ADD FOREIGN KEY(instance_id,delivery_id) REFERENCES payroll.received_delivery(instance_id,delivery_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.adoption ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.adoption_basis(instance_id,adoption_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.bonus_adoption ADD FOREIGN KEY(instance_id,id) REFERENCES payroll.adopted_bonus(instance_id,adoption_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.inbox DROP COLUMN envelope;
ALTER TABLE payroll.adoption DROP COLUMN mappings;
ALTER TABLE payroll.bonus_adoption DROP COLUMN fact;
-- +goose Down
SELECT 1/0;
