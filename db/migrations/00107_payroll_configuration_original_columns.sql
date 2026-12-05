-- +goose Up
LOCK TABLE payroll.group_revision,payroll.membership_revision,payroll.setup_receipt IN ACCESS EXCLUSIVE MODE;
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
        SELECT ROW(instance_id,revision)::text identity,field FROM payroll.group_revision
        CROSS JOIN LATERAL pg_temp.original_field_issues(details,'{"?definitionId":"uuid","?eligibility":"text","?id":"uuid","?expectedVersion":"uuid","from":"date","code":"text","name":"text","employerId":"uuid","?bu":"uuid","?location":"text","basis":"text","payDay":"int","?delete":"bool","revision":"uuid","definitionName":"text","definitionRevision":"uuid","employerName":"text","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]}'::jsonb,'payroll.group_revision.details') field
        UNION ALL
        SELECT ROW(instance_id,revision)::text identity,field FROM payroll.membership_revision
        CROSS JOIN LATERAL pg_temp.original_field_issues(details,'{"recordNumber":"int","assignmentId":"uuid","assignmentSource":"uuid","revision":"uuid","from":"date","basis":"text","shares":[{"groupId":"uuid","percent":"decimal","groupRevision":"uuid","employerId":"uuid","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]}]}'::jsonb,'payroll.membership_revision.details') field
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM
        (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counted;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped original fields (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE issues text;
BEGIN
    WITH invalid AS (SELECT instance_id,subject_id,request_id,k FROM payroll.setup_receipt
        CROSS JOIN LATERAL pg_temp.original_field_issues(result,CASE operation
        WHEN 'group' THEN '{"?definitionId":"uuid","?eligibility":"text","?id":"uuid","?expectedVersion":"uuid","from":"date","code":"text","name":"text","employerId":"uuid","?bu":"uuid","?location":"text","basis":"text","payDay":"int","?delete":"bool","revision":"uuid","definitionName":"text","definitionRevision":"uuid","employerName":"text","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]}'::jsonb
        WHEN 'membership' THEN '{"recordNumber":"int","assignmentId":"uuid","assignmentSource":"uuid","revision":"uuid","from":"date","basis":"text","shares":[{"groupId":"uuid","percent":"decimal","groupRevision":"uuid","employerId":"uuid","legal":[{"from":"date","?until":"date","?entityName":"text","entityVersion":"uuid","entityRevision":"uuid","purposeVersion":"uuid","declaration":"uuid","bindings":["uuid"]}]}]}'::jsonb
        WHEN 'calendar' THEN '{"id":"uuid","month":"text","basis":"text","denominator":"int","periodId":"uuid","revision":"uuid","groupId":"uuid","groupRevision":"uuid","payDate":"date","?adjustment":"text","days":["date"],"?deleted":"bool","?unchanged":"bool"}'::jsonb
        WHEN 'definition' THEN '{"id":"uuid","revision":"uuid","?expectedVersion":"uuid","code":"text","name":"text","from":"date","frequency":"text","currency":"text","runType":"text","?rule":"text","?delete":"bool"}'::jsonb
        WHEN 'mapping' THEN '{"revision":"uuid","from":"date","?item":"text","frequency":"text","factor":"int","?deleted":"bool"}'::jsonb
        ELSE 'null'::jsonb END,'payroll.setup_receipt.result') k)
    SELECT string_agg(k||'='||n,', ' ORDER BY k) INTO issues FROM
        (SELECT k,count(DISTINCT (instance_id,subject_id,request_id)) n FROM invalid GROUP BY k) s;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped setup receipts (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd
CREATE TABLE payroll.group_original (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    "definition_id" uuid,
    "eligibility" text,
    "id" uuid,
    "expected_version" uuid,
    "from" date,
    "code" text,
    "name" text,
    "employer_id" uuid,
    "bu" uuid,
    "location" text,
    "basis" text,
    "pay_day" integer,
    "delete" boolean,
    "definition_name" text,
    "definition_revision" uuid,
    "employer_name" text,
    "legal_count" integer CHECK("legal_count">=-1),
    PRIMARY KEY (instance_id, revision),
    FOREIGN KEY (instance_id, revision) REFERENCES payroll.group_revision (instance_id, revision) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, revision, legal_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.group_original TO chnhcm_app;
CREATE TABLE payroll.group_payer_use (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "from" date,
    "until" date,
    "entity_name" text,
    "entity_version" uuid,
    "entity_revision" uuid,
    "purpose_version" uuid,
    "declaration" uuid,
    "bindings_count" integer CHECK("bindings_count">=-1),
    PRIMARY KEY (instance_id, revision, position1),
    FOREIGN KEY (instance_id, revision, member_count) REFERENCES payroll.group_original (instance_id, revision, legal_count),
    UNIQUE (instance_id, revision, position1, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_payer_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.group_payer_use TO chnhcm_app;
CREATE TABLE payroll.group_use_binding (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    member_count integer NOT NULL CHECK(position2 BETWEEN 1 AND member_count),
    "value" uuid,
    PRIMARY KEY (instance_id, revision, position1, position2),
    FOREIGN KEY (instance_id, revision, position1, member_count) REFERENCES payroll.group_payer_use (instance_id, revision, position1, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_use_binding FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.group_use_binding TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.group_use_binding_value(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.group_use_binding a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1 AND a.position2=p_position2
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_use_binding_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.group_use_binding (
        instance_id, revision, position1, position2, member_count, "value")
    VALUES (
        p_instance_id,
        p_revision,
        p_position1,
        p_position2,
        p_count,
        (v #>> '{}')::uuid);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_payer_use_value(p_instance_id uuid, p_revision uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'entityVersion', a."entity_version", 'entityRevision', a."entity_revision", 'purposeVersion', a."purpose_version", 'declaration', a."declaration", 'bindings', CASE WHEN a."bindings_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.group_use_binding_value(b.instance_id, b.revision, b.position1, b.position2) ORDER BY b.position2) FROM payroll.group_use_binding b WHERE b.instance_id=a.instance_id AND b.revision=a.revision AND b.position1=a.position1),'[]'::jsonb) END) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."entity_name" IS NOT NULL THEN jsonb_build_object('entityName', a."entity_name") ELSE '{}'::jsonb END)
FROM payroll.group_payer_use a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_payer_use_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.group_payer_use (
        instance_id, revision, position1, member_count, "from", "until", "entity_name", "entity_version", "entity_revision", "purpose_version", "declaration", "bindings_count")
    VALUES (
        p_instance_id,
        p_revision,
        p_position1,
        p_count,
        ((v->'from') #>> '{}')::date,
        ((v->'until') #>> '{}')::date,
        ((v->'entityName') #>> '{}')::text,
        ((v->'entityVersion') #>> '{}')::uuid,
        ((v->'entityRevision') #>> '{}')::uuid,
        ((v->'purposeVersion') #>> '{}')::uuid,
        ((v->'declaration') #>> '{}')::uuid,
        CASE WHEN jsonb_typeof((v->'bindings'))='array' THEN jsonb_array_length((v->'bindings')) WHEN (v->'bindings')='null'::jsonb THEN -1 END);
    PERFORM payroll.group_use_binding_store(p_instance_id, p_revision, p_position1, n::integer,jsonb_array_length((v->'bindings')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'bindings'))='array' THEN (v->'bindings') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_payer_use_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.bindings_count,0),0) <> (SELECT count(*) FROM payroll.group_use_binding d WHERE d.instance_id=NEW.instance_id AND d.revision=NEW.revision AND d.position1=NEW.position1) THEN RAISE EXCEPTION 'incomplete payroll.group_payer_use members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.group_payer_use DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.group_payer_use_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.group_original_value(p_instance_id uuid, p_revision uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'code', a."code", 'name', a."name", 'employerId', a."employer_id", 'basis', a."basis", 'payDay', a."pay_day", 'revision', a."revision", 'definitionName', a."definition_name") ||
        jsonb_build_object('definitionRevision', a."definition_revision", 'employerName', a."employer_name", 'legal', CASE WHEN a."legal_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.group_payer_use_value(b.instance_id, b.revision, b.position1) ORDER BY b.position1) FROM payroll.group_payer_use b WHERE b.instance_id=a.instance_id AND b.revision=a.revision),'[]'::jsonb) END) ||
        CASE WHEN a."definition_id" IS NOT NULL THEN jsonb_build_object('definitionId', a."definition_id") ELSE '{}'::jsonb END ||
        CASE WHEN a."eligibility" IS NOT NULL THEN jsonb_build_object('eligibility', a."eligibility") ELSE '{}'::jsonb END ||
        CASE WHEN a."id" IS NOT NULL THEN jsonb_build_object('id', a."id") ELSE '{}'::jsonb END ||
        CASE WHEN a."expected_version" IS NOT NULL THEN jsonb_build_object('expectedVersion', a."expected_version") ELSE '{}'::jsonb END ||
        CASE WHEN a."bu" IS NOT NULL THEN jsonb_build_object('bu', a."bu") ELSE '{}'::jsonb END ||
        CASE WHEN a."location" IS NOT NULL THEN jsonb_build_object('location', a."location") ELSE '{}'::jsonb END ||
        CASE WHEN a."delete" IS NOT NULL THEN jsonb_build_object('delete', a."delete") ELSE '{}'::jsonb END)
FROM payroll.group_original a WHERE a.instance_id=p_instance_id AND a.revision=p_revision
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_original_store(p_instance_id uuid, p_revision uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.group_original (
        instance_id, revision, "definition_id", "eligibility", "id", "expected_version", "from", "code", "name", "employer_id", "bu", "location", "basis", "pay_day", "delete", "definition_name", "definition_revision", "employer_name", "legal_count")
    VALUES (
        p_instance_id,
        p_revision,
        ((v->'definitionId') #>> '{}')::uuid,
        ((v->'eligibility') #>> '{}')::text,
        ((v->'id') #>> '{}')::uuid,
        ((v->'expectedVersion') #>> '{}')::uuid,
        ((v->'from') #>> '{}')::date,
        ((v->'code') #>> '{}')::text,
        ((v->'name') #>> '{}')::text,
        ((v->'employerId') #>> '{}')::uuid,
        ((v->'bu') #>> '{}')::uuid,
        ((v->'location') #>> '{}')::text,
        ((v->'basis') #>> '{}')::text,
        ((v->'payDay') #>> '{}')::integer,
        ((v->'delete') #>> '{}')::boolean,
        ((v->'definitionName') #>> '{}')::text,
        ((v->'definitionRevision') #>> '{}')::uuid,
        ((v->'employerName') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'legal'))='array' THEN jsonb_array_length((v->'legal')) WHEN (v->'legal')='null'::jsonb THEN -1 END);
    PERFORM payroll.group_payer_use_store(p_instance_id, p_revision, n::integer,jsonb_array_length((v->'legal')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'legal'))='array' THEN (v->'legal') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.group_original_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.legal_count,0),0) <> (SELECT count(*) FROM payroll.group_payer_use d WHERE d.instance_id=NEW.instance_id AND d.revision=NEW.revision) THEN RAISE EXCEPTION 'incomplete payroll.group_original members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.group_original DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.group_original_complete();

SELECT payroll.group_original_store(instance_id,revision,details) FROM payroll.group_revision;
CREATE TABLE payroll.membership_original (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    "record_number" integer,
    "assignment_id" uuid,
    "assignment_source" uuid,
    "from" date,
    "basis" text,
    "shares_count" integer CHECK("shares_count">=-1),
    PRIMARY KEY (instance_id, revision),
    FOREIGN KEY (instance_id, revision) REFERENCES payroll.membership_revision (instance_id, revision) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, revision, shares_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.membership_original FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.membership_original TO chnhcm_app;
CREATE TABLE payroll.membership_share (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "group_id" uuid,
    "percent" numeric,
    "group_revision" uuid,
    "employer_id" uuid,
    "legal_count" integer CHECK("legal_count">=-1),
    PRIMARY KEY (instance_id, revision, position1),
    FOREIGN KEY (instance_id, revision, member_count) REFERENCES payroll.membership_original (instance_id, revision, shares_count),
    UNIQUE (instance_id, revision, position1, legal_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.membership_share FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.membership_share TO chnhcm_app;
CREATE TABLE payroll.share_payer_use (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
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
    PRIMARY KEY (instance_id, revision, position1, position2),
    FOREIGN KEY (instance_id, revision, position1, member_count) REFERENCES payroll.membership_share (instance_id, revision, position1, legal_count),
    UNIQUE (instance_id, revision, position1, position2, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.share_payer_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.share_payer_use TO chnhcm_app;
CREATE TABLE payroll.share_use_binding (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position1 integer NOT NULL,
    position2 integer NOT NULL,
    position3 integer NOT NULL,
    member_count integer NOT NULL CHECK(position3 BETWEEN 1 AND member_count),
    "value" uuid,
    PRIMARY KEY (instance_id, revision, position1, position2, position3),
    FOREIGN KEY (instance_id, revision, position1, position2, member_count) REFERENCES payroll.share_payer_use (instance_id, revision, position1, position2, bindings_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.share_use_binding FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.share_use_binding TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payroll.share_use_binding_value(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer, p_position3 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT to_jsonb(a."value")
FROM payroll.share_use_binding a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1 AND a.position2=p_position2 AND a.position3=p_position3
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.share_use_binding_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer, p_position3 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.share_use_binding (
        instance_id, revision, position1, position2, position3, member_count, "value")
    VALUES (
        p_instance_id,
        p_revision,
        p_position1,
        p_position2,
        p_position3,
        p_count,
        (v #>> '{}')::uuid);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.share_payer_use_value(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('from', a."from", 'entityVersion', a."entity_version", 'entityRevision', a."entity_revision", 'purposeVersion', a."purpose_version", 'declaration', a."declaration", 'bindings', CASE WHEN a."bindings_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.share_use_binding_value(b.instance_id, b.revision, b.position1, b.position2, b.position3) ORDER BY b.position3) FROM payroll.share_use_binding b WHERE b.instance_id=a.instance_id AND b.revision=a.revision AND b.position1=a.position1 AND b.position2=a.position2),'[]'::jsonb) END) ||
        CASE WHEN a."until" IS NOT NULL THEN jsonb_build_object('until', a."until") ELSE '{}'::jsonb END ||
        CASE WHEN a."entity_name" IS NOT NULL THEN jsonb_build_object('entityName', a."entity_name") ELSE '{}'::jsonb END)
FROM payroll.share_payer_use a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1 AND a.position2=p_position2
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.share_payer_use_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_position2 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.share_payer_use (
        instance_id, revision, position1, position2, member_count, "from", "until", "entity_name", "entity_version", "entity_revision", "purpose_version", "declaration", "bindings_count")
    VALUES (
        p_instance_id,
        p_revision,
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
    PERFORM payroll.share_use_binding_store(p_instance_id, p_revision, p_position1, p_position2, n::integer,jsonb_array_length((v->'bindings')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'bindings'))='array' THEN (v->'bindings') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.share_payer_use_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.bindings_count,0),0) <> (SELECT count(*) FROM payroll.share_use_binding d WHERE d.instance_id=NEW.instance_id AND d.revision=NEW.revision AND d.position1=NEW.position1 AND d.position2=NEW.position2) THEN RAISE EXCEPTION 'incomplete payroll.share_payer_use members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.share_payer_use DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.share_payer_use_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_share_value(p_instance_id uuid, p_revision uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('groupId', a."group_id", 'percent', a."percent"::text, 'groupRevision', a."group_revision", 'employerId', a."employer_id", 'legal', CASE WHEN a."legal_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.share_payer_use_value(b.instance_id, b.revision, b.position1, b.position2) ORDER BY b.position2) FROM payroll.share_payer_use b WHERE b.instance_id=a.instance_id AND b.revision=a.revision AND b.position1=a.position1),'[]'::jsonb) END))
FROM payroll.membership_share a WHERE a.instance_id=p_instance_id AND a.revision=p_revision AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_share_store(p_instance_id uuid, p_revision uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.membership_share (
        instance_id, revision, position1, member_count, "group_id", "percent", "group_revision", "employer_id", "legal_count")
    VALUES (
        p_instance_id,
        p_revision,
        p_position1,
        p_count,
        ((v->'groupId') #>> '{}')::uuid,
        ((v->'percent') #>> '{}')::numeric,
        ((v->'groupRevision') #>> '{}')::uuid,
        ((v->'employerId') #>> '{}')::uuid,
        CASE WHEN jsonb_typeof((v->'legal'))='array' THEN jsonb_array_length((v->'legal')) WHEN (v->'legal')='null'::jsonb THEN -1 END);
    PERFORM payroll.share_payer_use_store(p_instance_id, p_revision, p_position1, n::integer,jsonb_array_length((v->'legal')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'legal'))='array' THEN (v->'legal') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_share_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.legal_count,0),0) <> (SELECT count(*) FROM payroll.share_payer_use d WHERE d.instance_id=NEW.instance_id AND d.revision=NEW.revision AND d.position1=NEW.position1) THEN RAISE EXCEPTION 'incomplete payroll.membership_share members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.membership_share DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.membership_share_complete();
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_original_value(p_instance_id uuid, p_revision uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('recordNumber', a."record_number", 'assignmentId', a."assignment_id", 'assignmentSource', a."assignment_source", 'revision', a."revision", 'from', a."from", 'basis', a."basis", 'shares', CASE WHEN a."shares_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(payroll.membership_share_value(b.instance_id, b.revision, b.position1) ORDER BY b.position1) FROM payroll.membership_share b WHERE b.instance_id=a.instance_id AND b.revision=a.revision),'[]'::jsonb) END))
FROM payroll.membership_original a WHERE a.instance_id=p_instance_id AND a.revision=p_revision
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_original_store(p_instance_id uuid, p_revision uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO payroll.membership_original (
        instance_id, revision, "record_number", "assignment_id", "assignment_source", "from", "basis", "shares_count")
    VALUES (
        p_instance_id,
        p_revision,
        ((v->'recordNumber') #>> '{}')::integer,
        ((v->'assignmentId') #>> '{}')::uuid,
        ((v->'assignmentSource') #>> '{}')::uuid,
        ((v->'from') #>> '{}')::date,
        ((v->'basis') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'shares'))='array' THEN jsonb_array_length((v->'shares')) WHEN (v->'shares')='null'::jsonb THEN -1 END);
    PERFORM payroll.membership_share_store(p_instance_id, p_revision, n::integer,jsonb_array_length((v->'shares')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'shares'))='array' THEN (v->'shares') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.membership_original_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.shares_count,0),0) <> (SELECT count(*) FROM payroll.membership_share d WHERE d.instance_id=NEW.instance_id AND d.revision=NEW.revision) THEN RAISE EXCEPTION 'incomplete payroll.membership_original members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payroll.membership_original DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payroll.membership_original_complete();

SELECT payroll.membership_original_store(instance_id,revision,details) FROM payroll.membership_revision;

ALTER TABLE payroll.setup_receipt
    ADD group_result uuid, ADD membership_result uuid, ADD calendar_result uuid, ADD definition_result uuid, ADD mapping_result uuid,
    ADD calendar_unchanged boolean, ADD definition_expected uuid, ADD definition_rule_present boolean, ADD mapping_item_present boolean;
ALTER TABLE payroll.setup_receipt DISABLE TRIGGER immutable_receipt;
UPDATE payroll.setup_receipt SET
    group_result=CASE WHEN operation='group' THEN (result->>'revision')::uuid END,
    membership_result=CASE WHEN operation='membership' THEN (result->>'revision')::uuid END,
    calendar_result=CASE WHEN operation='calendar' THEN (result->>'revision')::uuid END,
    definition_result=CASE WHEN operation='definition' THEN (result->>'revision')::uuid END,
    mapping_result=CASE WHEN operation='mapping' THEN (result->>'revision')::uuid END,
    calendar_unchanged=(result->>'unchanged')::boolean, definition_expected=CASE WHEN operation='definition' THEN (result->>'expectedVersion')::uuid END,
    definition_rule_present=CASE WHEN operation='definition' THEN result ? 'rule' END,
    mapping_item_present=CASE WHEN operation='mapping' THEN result ? 'item' END;
ALTER TABLE payroll.setup_receipt ENABLE TRIGGER immutable_receipt;
-- +goose StatementBegin
CREATE FUNCTION payroll.calendar_original_value(inst uuid, rev uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT jsonb_strip_nulls(jsonb_build_object('id',c.id,'month',to_char(p.month,'YYYY-MM'),'basis',r.basis,'denominator',cardinality(r.days),
    'periodId',p.id,'revision',r.revision,'groupId',c.group_id,'groupRevision',r.group_revision,'payDate',r.pay_date,
    'adjustment',nullif(r.adjustment,''),'days',r.days,'deleted',nullif(r.deleted,false)))
FROM payroll.calendar_revision r JOIN payroll.member_calendar c ON (c.instance_id,c.id)=(r.instance_id,r.calendar_id)
JOIN payroll.pay_period p ON (p.instance_id,p.id)=(c.instance_id,c.period_id)
WHERE (r.instance_id,r.revision)=(inst,rev)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payroll.setup_result(inst uuid, subject uuid, request uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT CASE s.operation
    WHEN 'group' THEN payroll.group_original_value(inst,s.group_result)
    WHEN 'membership' THEN payroll.membership_original_value(inst,s.membership_result)
    WHEN 'calendar' THEN payroll.calendar_original_value(inst,s.calendar_result)
        || jsonb_strip_nulls(jsonb_build_object('unchanged',s.calendar_unchanged))
    WHEN 'mapping' THEN (SELECT jsonb_strip_nulls(jsonb_build_object('revision',m.revision,'from',m.effective_date,
        'frequency',m.frequency,'factor',m.factor,'item',CASE WHEN s.mapping_item_present THEN m.item END,
        'deleted',CASE WHEN d.revision IS NOT NULL THEN true END))
        FROM payroll.mapping m LEFT JOIN payroll.mapping_deletion d USING(instance_id,revision)
        WHERE (m.instance_id,m.revision)=(inst,s.mapping_result))
    WHEN 'definition' THEN (SELECT jsonb_strip_nulls(jsonb_build_object('id',d.id,'revision',d.revision,'code',d.code,'name',d.name,
        'from',lower(d.valid_period),'currency',d.currency,'frequency',d.frequency,'runType',d.run_type,'expectedVersion',s.definition_expected,
        'rule',CASE WHEN s.definition_rule_present THEN d.rule_version END,'delete',nullif(d.deleted,false)))
        FROM payroll.pay_definition d WHERE (d.instance_id,d.revision)=(inst,s.definition_result)) END
FROM payroll.setup_receipt s WHERE (s.instance_id,s.subject_id,s.request_id)=(inst,subject,request)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE errors text;
BEGIN
    SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO errors FROM (
        SELECT 'payroll.group_revision.details' field,count(*) n FROM payroll.group_revision WHERE details IS DISTINCT FROM payroll.group_original_value(instance_id,revision)
        UNION ALL
        SELECT 'payroll.membership_revision.details' field,count(*) n FROM payroll.membership_revision WHERE details IS DISTINCT FROM payroll.membership_original_value(instance_id,revision)
        UNION ALL
        SELECT 'payroll.setup_receipt.result' field,count(*) n FROM payroll.setup_receipt WHERE result IS DISTINCT FROM payroll.setup_result(instance_id,subject_id,request_id)
    ) totals WHERE n>0;
    IF errors IS NOT NULL THEN RAISE EXCEPTION 'original reconciliation (rows): %',errors; END IF;
END $$;
-- +goose StatementEnd
SET CONSTRAINTS ALL IMMEDIATE;

ALTER TABLE payroll.group_original ADD CHECK(pay_day BETWEEN 1 AND 31);
ALTER TABLE payroll.membership_share ADD CHECK(percent>0 AND percent<=100),
    ADD FOREIGN KEY(instance_id,group_revision) REFERENCES payroll.group_revision(instance_id,revision);
ALTER TABLE payroll.group_revision ADD FOREIGN KEY(instance_id,revision) REFERENCES payroll.group_original DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.membership_revision ADD FOREIGN KEY(instance_id,revision) REFERENCES payroll.membership_original DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE payroll.setup_receipt
    ADD CHECK (num_nonnulls(group_result,membership_result,calendar_result,definition_result,mapping_result)=1
        AND CASE operation WHEN 'group' THEN group_result IS NOT NULL WHEN 'membership' THEN membership_result IS NOT NULL
            WHEN 'calendar' THEN calendar_result IS NOT NULL WHEN 'definition' THEN definition_result IS NOT NULL
            WHEN 'mapping' THEN mapping_result IS NOT NULL ELSE false END),
    ADD FOREIGN KEY(instance_id,group_result) REFERENCES payroll.group_revision(instance_id,revision),
    ADD FOREIGN KEY(instance_id,membership_result) REFERENCES payroll.membership_revision(instance_id,revision),
    ADD FOREIGN KEY(instance_id,calendar_result) REFERENCES payroll.calendar_revision(instance_id,revision),
    ADD FOREIGN KEY(instance_id,definition_result) REFERENCES payroll.pay_definition(instance_id,revision),
    ADD FOREIGN KEY(instance_id,mapping_result) REFERENCES payroll.mapping(instance_id,revision);
DROP VIEW payroll.group_period,payroll.membership_period;
ALTER TABLE payroll.group_revision DROP COLUMN details;
ALTER TABLE payroll.membership_revision DROP COLUMN details;
ALTER TABLE payroll.setup_receipt DROP COLUMN result;
CREATE VIEW payroll.group_period AS
    SELECT r.instance_id,r.group_id,r.revision,r.employer_id,r.definition_revision,g.code,g.name,g.definition_id,g.bu,g.location,
        daterange(r.effective_date,lead(r.effective_date) OVER(PARTITION BY r.instance_id,r.group_id ORDER BY r.effective_date),'[)') period
    FROM (SELECT DISTINCT ON(instance_id,group_id,effective_date) * FROM payroll.group_revision
        ORDER BY instance_id,group_id,effective_date,ordinal DESC) r
    JOIN payroll.group_original g USING(instance_id,revision) WHERE NOT r.deleted;
CREATE VIEW payroll.membership_period AS
    SELECT r.instance_id,r.assignment_id,r.purpose,r.revision,r.person_id,r.assignment_source,m.record_number,m.basis,
        daterange(r.effective_date,lead(r.effective_date) OVER(PARTITION BY r.instance_id,r.assignment_id,r.purpose ORDER BY r.effective_date),'[)') period
    FROM (SELECT DISTINCT ON(instance_id,assignment_id,purpose,effective_date) * FROM payroll.membership_revision
        ORDER BY instance_id,assignment_id,purpose,effective_date,ordinal DESC) r JOIN payroll.membership_original m USING(instance_id,revision);
GRANT SELECT ON payroll.group_period,payroll.membership_period TO chnhcm_app;
-- +goose Down
SELECT 1/0;
