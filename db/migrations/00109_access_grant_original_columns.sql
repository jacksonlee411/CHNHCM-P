-- +goose Up
LOCK TABLE access.grant_revision,access.query_target,access.grant_assignment,access.management_mandate IN ACCESS EXCLUSIVE MODE;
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
        SELECT ROW(instance_id,grant_id)::text identity,field FROM access.query_target
        CROSS JOIN LATERAL pg_temp.original_field_issues(pay_scope,'{"planMode":"text","departments":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"grades":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"plans":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.query_target.pay_scope') field WHERE pay_scope IS NOT NULL
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM access.management_mandate
        CROSS JOIN LATERAL pg_temp.original_field_issues(pay_scope,'{"planMode":"text","departments":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"grades":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"plans":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.management_mandate.pay_scope') field WHERE pay_scope IS NOT NULL
        UNION ALL
        SELECT ROW(instance_id,grant_id)::text identity,field FROM access.grant_assignment
        CROSS JOIN LATERAL pg_temp.original_field_issues(attribution,'{"payer":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"definition":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"groups":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.grant_assignment.attribution') field WHERE attribution IS NOT NULL
        UNION ALL
        SELECT ROW(instance_id,id)::text identity,field FROM access.management_mandate
        CROSS JOIN LATERAL pg_temp.original_field_issues(attribution,'{"payer":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"definition":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"groups":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.management_mandate.attribution') field WHERE attribution IS NOT NULL
        UNION ALL
        SELECT ROW(instance_id,grant_id,revision)::text identity,field FROM access.grant_revision
        CROSS JOIN LATERAL pg_temp.original_field_issues(command->'PayScope','{"planMode":"text","departments":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"grades":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}],"plans":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.grant_revision.command.PayScope') field
        WHERE command ? 'PayScope' AND command->'PayScope'<>'null'::jsonb
        UNION ALL
        SELECT ROW(instance_id,grant_id,revision)::text identity,field FROM access.grant_revision
        CROSS JOIN LATERAL pg_temp.original_field_issues(command->'Attribution','{"payer":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"definition":{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"},"groups":[{"id":"uuid","?revision":"text","?code":"text","?name":"text","?measure":"text","?path":"text","?unit":"text","?unitName":"text","?children":"bool","?mayIncludeChildren":"bool"}]}'::jsonb,'access.grant_revision.command.Attribution') field
        WHERE command ? 'Attribution' AND command->'Attribution'<>'null'::jsonb
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM
        (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counted;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped original fields (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.freeze_scope_original() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'immutable authorization original' USING ERRCODE='55000'; END
$$;
-- +goose StatementEnd

CREATE TABLE access.authorization_selection(
    instance_id uuid NOT NULL,selection_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN ('salary','attribution')),
    grant_id uuid,mandate_id uuid,command_request uuid,PRIMARY KEY(instance_id,selection_id),
    CHECK(num_nonnulls(grant_id,mandate_id,command_request)=1),
    UNIQUE(instance_id,kind,grant_id),UNIQUE(instance_id,kind,mandate_id),UNIQUE(instance_id,kind,command_request),
    UNIQUE(instance_id,selection_id,grant_id),UNIQUE(instance_id,selection_id,mandate_id),
    FOREIGN KEY(instance_id,grant_id) REFERENCES access.grant_assignment(instance_id,grant_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY(instance_id,mandate_id) REFERENCES access.management_mandate(instance_id,id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY(instance_id,command_request) REFERENCES access.grant_revision(instance_id,request_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.authorization_selection FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.authorization_selection TO chnhcm_app;
CREATE TABLE access.salary_selection (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    "plan_mode" text,
    "departments_count" integer CHECK("departments_count">=-1),
    "grades_count" integer CHECK("grades_count">=-1),
    "plans_count" integer CHECK("plans_count">=-1),
    PRIMARY KEY (instance_id, selection_id),
    FOREIGN KEY (instance_id, selection_id) REFERENCES access.authorization_selection (instance_id, selection_id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, selection_id, departments_count),
    UNIQUE (instance_id, selection_id, grades_count),
    UNIQUE (instance_id, selection_id, plans_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.salary_selection FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.salary_selection TO chnhcm_app;
CREATE TABLE access.salary_scope_department (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "id" uuid,
    "revision" text,
    "code" text,
    "name" text,
    "measure" text,
    "path" text,
    "unit" text,
    "unit_name" text,
    "children" boolean,
    "may_include_children" boolean,
    PRIMARY KEY (instance_id, selection_id, position1),
    FOREIGN KEY (instance_id, selection_id, member_count) REFERENCES access.salary_selection (instance_id, selection_id, departments_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.salary_scope_department FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.salary_scope_department TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_department_value(p_instance_id uuid, p_selection_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."id") ||
        CASE WHEN a."revision" IS NOT NULL THEN jsonb_build_object('revision', a."revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."code" IS NOT NULL THEN jsonb_build_object('code', a."code") ELSE '{}'::jsonb END ||
        CASE WHEN a."name" IS NOT NULL THEN jsonb_build_object('name', a."name") ELSE '{}'::jsonb END ||
        CASE WHEN a."measure" IS NOT NULL THEN jsonb_build_object('measure', a."measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."path" IS NOT NULL THEN jsonb_build_object('path', a."path") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit" IS NOT NULL THEN jsonb_build_object('unit', a."unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."children" IS NOT NULL THEN jsonb_build_object('children', a."children") ELSE '{}'::jsonb END ||
        CASE WHEN a."may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."may_include_children") ELSE '{}'::jsonb END)
FROM access.salary_scope_department a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_department_store(p_instance_id uuid, p_selection_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.salary_scope_department (
        instance_id, selection_id, position1, member_count, "id", "revision", "code", "name", "measure", "path", "unit", "unit_name", "children", "may_include_children")
    VALUES (
        p_instance_id,
        p_selection_id,
        p_position1,
        p_count,
        ((v->'id') #>> '{}')::uuid,
        ((v->'revision') #>> '{}')::text,
        ((v->'code') #>> '{}')::text,
        ((v->'name') #>> '{}')::text,
        ((v->'measure') #>> '{}')::text,
        ((v->'path') #>> '{}')::text,
        ((v->'unit') #>> '{}')::text,
        ((v->'unitName') #>> '{}')::text,
        ((v->'children') #>> '{}')::boolean,
        ((v->'mayIncludeChildren') #>> '{}')::boolean);
END
$$;
-- +goose StatementEnd
CREATE TABLE access.salary_scope_grade (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "id" uuid,
    "revision" text,
    "code" text,
    "name" text,
    "measure" text,
    "path" text,
    "unit" text,
    "unit_name" text,
    "children" boolean,
    "may_include_children" boolean,
    PRIMARY KEY (instance_id, selection_id, position1),
    FOREIGN KEY (instance_id, selection_id, member_count) REFERENCES access.salary_selection (instance_id, selection_id, grades_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.salary_scope_grade FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.salary_scope_grade TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_grade_value(p_instance_id uuid, p_selection_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."id") ||
        CASE WHEN a."revision" IS NOT NULL THEN jsonb_build_object('revision', a."revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."code" IS NOT NULL THEN jsonb_build_object('code', a."code") ELSE '{}'::jsonb END ||
        CASE WHEN a."name" IS NOT NULL THEN jsonb_build_object('name', a."name") ELSE '{}'::jsonb END ||
        CASE WHEN a."measure" IS NOT NULL THEN jsonb_build_object('measure', a."measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."path" IS NOT NULL THEN jsonb_build_object('path', a."path") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit" IS NOT NULL THEN jsonb_build_object('unit', a."unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."children" IS NOT NULL THEN jsonb_build_object('children', a."children") ELSE '{}'::jsonb END ||
        CASE WHEN a."may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."may_include_children") ELSE '{}'::jsonb END)
FROM access.salary_scope_grade a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_grade_store(p_instance_id uuid, p_selection_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.salary_scope_grade (
        instance_id, selection_id, position1, member_count, "id", "revision", "code", "name", "measure", "path", "unit", "unit_name", "children", "may_include_children")
    VALUES (
        p_instance_id,
        p_selection_id,
        p_position1,
        p_count,
        ((v->'id') #>> '{}')::uuid,
        ((v->'revision') #>> '{}')::text,
        ((v->'code') #>> '{}')::text,
        ((v->'name') #>> '{}')::text,
        ((v->'measure') #>> '{}')::text,
        ((v->'path') #>> '{}')::text,
        ((v->'unit') #>> '{}')::text,
        ((v->'unitName') #>> '{}')::text,
        ((v->'children') #>> '{}')::boolean,
        ((v->'mayIncludeChildren') #>> '{}')::boolean);
END
$$;
-- +goose StatementEnd
CREATE TABLE access.salary_scope_plan (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "id" uuid,
    "revision" text,
    "code" text,
    "name" text,
    "measure" text,
    "path" text,
    "unit" text,
    "unit_name" text,
    "children" boolean,
    "may_include_children" boolean,
    PRIMARY KEY (instance_id, selection_id, position1),
    FOREIGN KEY (instance_id, selection_id, member_count) REFERENCES access.salary_selection (instance_id, selection_id, plans_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.salary_scope_plan FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.salary_scope_plan TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_plan_value(p_instance_id uuid, p_selection_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."id") ||
        CASE WHEN a."revision" IS NOT NULL THEN jsonb_build_object('revision', a."revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."code" IS NOT NULL THEN jsonb_build_object('code', a."code") ELSE '{}'::jsonb END ||
        CASE WHEN a."name" IS NOT NULL THEN jsonb_build_object('name', a."name") ELSE '{}'::jsonb END ||
        CASE WHEN a."measure" IS NOT NULL THEN jsonb_build_object('measure', a."measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."path" IS NOT NULL THEN jsonb_build_object('path', a."path") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit" IS NOT NULL THEN jsonb_build_object('unit', a."unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."children" IS NOT NULL THEN jsonb_build_object('children', a."children") ELSE '{}'::jsonb END ||
        CASE WHEN a."may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."may_include_children") ELSE '{}'::jsonb END)
FROM access.salary_scope_plan a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_scope_plan_store(p_instance_id uuid, p_selection_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.salary_scope_plan (
        instance_id, selection_id, position1, member_count, "id", "revision", "code", "name", "measure", "path", "unit", "unit_name", "children", "may_include_children")
    VALUES (
        p_instance_id,
        p_selection_id,
        p_position1,
        p_count,
        ((v->'id') #>> '{}')::uuid,
        ((v->'revision') #>> '{}')::text,
        ((v->'code') #>> '{}')::text,
        ((v->'name') #>> '{}')::text,
        ((v->'measure') #>> '{}')::text,
        ((v->'path') #>> '{}')::text,
        ((v->'unit') #>> '{}')::text,
        ((v->'unitName') #>> '{}')::text,
        ((v->'children') #>> '{}')::boolean,
        ((v->'mayIncludeChildren') #>> '{}')::boolean);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_selection_value(p_instance_id uuid, p_selection_id uuid) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
SELECT (jsonb_build_object('planMode', a."plan_mode", 'departments', CASE WHEN a."departments_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(access.salary_scope_department_value(b.instance_id, b.selection_id, b.position1) ORDER BY b.position1) FROM access.salary_scope_department b WHERE b.instance_id=a.instance_id AND b.selection_id=a.selection_id),'[]'::jsonb) END, 'grades', CASE WHEN a."grades_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(access.salary_scope_grade_value(b.instance_id, b.selection_id, b.position1) ORDER BY b.position1) FROM access.salary_scope_grade b WHERE b.instance_id=a.instance_id AND b.selection_id=a.selection_id),'[]'::jsonb) END, 'plans', CASE WHEN a."plans_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(access.salary_scope_plan_value(b.instance_id, b.selection_id, b.position1) ORDER BY b.position1) FROM access.salary_scope_plan b WHERE b.instance_id=a.instance_id AND b.selection_id=a.selection_id),'[]'::jsonb) END))
FROM access.salary_selection a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_selection_store(p_instance_id uuid, p_selection_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.salary_selection (
        instance_id, selection_id, "plan_mode", "departments_count", "grades_count", "plans_count")
    VALUES (
        p_instance_id,
        p_selection_id,
        ((v->'planMode') #>> '{}')::text,
        CASE WHEN jsonb_typeof((v->'departments'))='array' THEN jsonb_array_length((v->'departments')) WHEN (v->'departments')='null'::jsonb THEN -1 END,
        CASE WHEN jsonb_typeof((v->'grades'))='array' THEN jsonb_array_length((v->'grades')) WHEN (v->'grades')='null'::jsonb THEN -1 END,
        CASE WHEN jsonb_typeof((v->'plans'))='array' THEN jsonb_array_length((v->'plans')) WHEN (v->'plans')='null'::jsonb THEN -1 END);
    PERFORM access.salary_scope_department_store(p_instance_id, p_selection_id, n::integer,jsonb_array_length((v->'departments')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'departments'))='array' THEN (v->'departments') END) WITH ORDINALITY items(member,n);
    PERFORM access.salary_scope_grade_store(p_instance_id, p_selection_id, n::integer,jsonb_array_length((v->'grades')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'grades'))='array' THEN (v->'grades') END) WITH ORDINALITY items(member,n);
    PERFORM access.salary_scope_plan_store(p_instance_id, p_selection_id, n::integer,jsonb_array_length((v->'plans')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'plans'))='array' THEN (v->'plans') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.salary_selection_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.departments_count,0),0) <> (SELECT count(*) FROM access.salary_scope_department d WHERE d.instance_id=NEW.instance_id AND d.selection_id=NEW.selection_id) OR
       greatest(coalesce(NEW.grades_count,0),0) <> (SELECT count(*) FROM access.salary_scope_grade d WHERE d.instance_id=NEW.instance_id AND d.selection_id=NEW.selection_id) OR
       greatest(coalesce(NEW.plans_count,0),0) <> (SELECT count(*) FROM access.salary_scope_plan d WHERE d.instance_id=NEW.instance_id AND d.selection_id=NEW.selection_id) THEN RAISE EXCEPTION 'incomplete access.salary_selection members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON access.salary_selection DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION access.salary_selection_complete();
-- +goose StatementBegin
CREATE FUNCTION access.capture_salary(inst uuid,grant_owner uuid,mandate_owner uuid,request_owner uuid,v jsonb) RETURNS uuid
LANGUAGE plpgsql AS $$
DECLARE selection uuid;
BEGIN
    IF v IS NULL OR v='null'::jsonb THEN RETURN NULL; END IF;
    selection:=gen_random_uuid();
    INSERT INTO access.authorization_selection(instance_id,selection_id,kind,grant_id,mandate_id,command_request)
        VALUES(inst,selection,'salary',grant_owner,mandate_owner,request_owner);
    PERFORM access.salary_selection_store(inst,selection,v);
    IF access.salary_selection_value(inst,selection) IS DISTINCT FROM v THEN
        RAISE EXCEPTION 'unmapped salary selection';
    END IF;
    RETURN selection;
END
$$;
-- +goose StatementEnd
CREATE TABLE access.attribution_selection (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    "payer_id" uuid,
    "payer_revision" text,
    "payer_code" text,
    "payer_name" text,
    "payer_measure" text,
    "payer_path" text,
    "payer_unit" text,
    "payer_unit_name" text,
    "payer_children" boolean,
    "payer_may_include_children" boolean,
    "definition_id" uuid,
    "definition_revision" text,
    "definition_code" text,
    "definition_name" text,
    "definition_measure" text,
    "definition_path" text,
    "definition_unit" text,
    "definition_unit_name" text,
    "definition_children" boolean,
    "definition_may_include_children" boolean,
    "groups_count" integer CHECK("groups_count">=-1),
    PRIMARY KEY (instance_id, selection_id),
    FOREIGN KEY (instance_id, selection_id) REFERENCES access.authorization_selection (instance_id, selection_id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (instance_id, selection_id, groups_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.attribution_selection FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.attribution_selection TO chnhcm_app;
CREATE TABLE access.attribution_group (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    position1 integer NOT NULL,
    member_count integer NOT NULL CHECK(position1 BETWEEN 1 AND member_count),
    "id" uuid,
    "revision" text,
    "code" text,
    "name" text,
    "measure" text,
    "path" text,
    "unit" text,
    "unit_name" text,
    "children" boolean,
    "may_include_children" boolean,
    PRIMARY KEY (instance_id, selection_id, position1),
    FOREIGN KEY (instance_id, selection_id, member_count) REFERENCES access.attribution_selection (instance_id, selection_id, groups_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.attribution_group FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.attribution_group TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION access.attribution_group_value(p_instance_id uuid, p_selection_id uuid, p_position1 integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('id', a."id") ||
        CASE WHEN a."revision" IS NOT NULL THEN jsonb_build_object('revision', a."revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."code" IS NOT NULL THEN jsonb_build_object('code', a."code") ELSE '{}'::jsonb END ||
        CASE WHEN a."name" IS NOT NULL THEN jsonb_build_object('name', a."name") ELSE '{}'::jsonb END ||
        CASE WHEN a."measure" IS NOT NULL THEN jsonb_build_object('measure', a."measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."path" IS NOT NULL THEN jsonb_build_object('path', a."path") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit" IS NOT NULL THEN jsonb_build_object('unit', a."unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."children" IS NOT NULL THEN jsonb_build_object('children', a."children") ELSE '{}'::jsonb END ||
        CASE WHEN a."may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."may_include_children") ELSE '{}'::jsonb END)
FROM access.attribution_group a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id AND a.position1=p_position1
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.attribution_group_store(p_instance_id uuid, p_selection_id uuid, p_position1 integer, p_count integer, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.attribution_group (
        instance_id, selection_id, position1, member_count, "id", "revision", "code", "name", "measure", "path", "unit", "unit_name", "children", "may_include_children")
    VALUES (
        p_instance_id,
        p_selection_id,
        p_position1,
        p_count,
        ((v->'id') #>> '{}')::uuid,
        ((v->'revision') #>> '{}')::text,
        ((v->'code') #>> '{}')::text,
        ((v->'name') #>> '{}')::text,
        ((v->'measure') #>> '{}')::text,
        ((v->'path') #>> '{}')::text,
        ((v->'unit') #>> '{}')::text,
        ((v->'unitName') #>> '{}')::text,
        ((v->'children') #>> '{}')::boolean,
        ((v->'mayIncludeChildren') #>> '{}')::boolean);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.attribution_selection_value(p_instance_id uuid, p_selection_id uuid) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
SELECT (jsonb_build_object('payer', (jsonb_build_object('id', a."payer_id") ||
        CASE WHEN a."payer_revision" IS NOT NULL THEN jsonb_build_object('revision', a."payer_revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_code" IS NOT NULL THEN jsonb_build_object('code', a."payer_code") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_name" IS NOT NULL THEN jsonb_build_object('name', a."payer_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_measure" IS NOT NULL THEN jsonb_build_object('measure', a."payer_measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_path" IS NOT NULL THEN jsonb_build_object('path', a."payer_path") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_unit" IS NOT NULL THEN jsonb_build_object('unit', a."payer_unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."payer_unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_children" IS NOT NULL THEN jsonb_build_object('children', a."payer_children") ELSE '{}'::jsonb END ||
        CASE WHEN a."payer_may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."payer_may_include_children") ELSE '{}'::jsonb END), 'definition', (jsonb_build_object('id', a."definition_id") ||
        CASE WHEN a."definition_revision" IS NOT NULL THEN jsonb_build_object('revision', a."definition_revision") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_code" IS NOT NULL THEN jsonb_build_object('code', a."definition_code") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_name" IS NOT NULL THEN jsonb_build_object('name', a."definition_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_measure" IS NOT NULL THEN jsonb_build_object('measure', a."definition_measure") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_path" IS NOT NULL THEN jsonb_build_object('path', a."definition_path") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_unit" IS NOT NULL THEN jsonb_build_object('unit', a."definition_unit") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_unit_name" IS NOT NULL THEN jsonb_build_object('unitName', a."definition_unit_name") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_children" IS NOT NULL THEN jsonb_build_object('children', a."definition_children") ELSE '{}'::jsonb END ||
        CASE WHEN a."definition_may_include_children" IS NOT NULL THEN jsonb_build_object('mayIncludeChildren', a."definition_may_include_children") ELSE '{}'::jsonb END), 'groups', CASE WHEN a."groups_count"=-1 THEN 'null'::jsonb ELSE coalesce((SELECT jsonb_agg(access.attribution_group_value(b.instance_id, b.selection_id, b.position1) ORDER BY b.position1) FROM access.attribution_group b WHERE b.instance_id=a.instance_id AND b.selection_id=a.selection_id),'[]'::jsonb) END))
FROM access.attribution_selection a WHERE a.instance_id=p_instance_id AND a.selection_id=p_selection_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.attribution_selection_store(p_instance_id uuid, p_selection_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.attribution_selection (
        instance_id, selection_id, "payer_id", "payer_revision", "payer_code", "payer_name", "payer_measure", "payer_path", "payer_unit", "payer_unit_name", "payer_children", "payer_may_include_children", "definition_id", "definition_revision", "definition_code", "definition_name", "definition_measure", "definition_path", "definition_unit", "definition_unit_name", "definition_children", "definition_may_include_children", "groups_count")
    VALUES (
        p_instance_id,
        p_selection_id,
        (((v->'payer')->'id') #>> '{}')::uuid,
        (((v->'payer')->'revision') #>> '{}')::text,
        (((v->'payer')->'code') #>> '{}')::text,
        (((v->'payer')->'name') #>> '{}')::text,
        (((v->'payer')->'measure') #>> '{}')::text,
        (((v->'payer')->'path') #>> '{}')::text,
        (((v->'payer')->'unit') #>> '{}')::text,
        (((v->'payer')->'unitName') #>> '{}')::text,
        (((v->'payer')->'children') #>> '{}')::boolean,
        (((v->'payer')->'mayIncludeChildren') #>> '{}')::boolean,
        (((v->'definition')->'id') #>> '{}')::uuid,
        (((v->'definition')->'revision') #>> '{}')::text,
        (((v->'definition')->'code') #>> '{}')::text,
        (((v->'definition')->'name') #>> '{}')::text,
        (((v->'definition')->'measure') #>> '{}')::text,
        (((v->'definition')->'path') #>> '{}')::text,
        (((v->'definition')->'unit') #>> '{}')::text,
        (((v->'definition')->'unitName') #>> '{}')::text,
        (((v->'definition')->'children') #>> '{}')::boolean,
        (((v->'definition')->'mayIncludeChildren') #>> '{}')::boolean,
        CASE WHEN jsonb_typeof((v->'groups'))='array' THEN jsonb_array_length((v->'groups')) WHEN (v->'groups')='null'::jsonb THEN -1 END);
    PERFORM access.attribution_group_store(p_instance_id, p_selection_id, n::integer,jsonb_array_length((v->'groups')), member)
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof((v->'groups'))='array' THEN (v->'groups') END) WITH ORDINALITY items(member,n);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.attribution_selection_complete() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF greatest(coalesce(NEW.groups_count,0),0) <> (SELECT count(*) FROM access.attribution_group d WHERE d.instance_id=NEW.instance_id AND d.selection_id=NEW.selection_id) THEN RAISE EXCEPTION 'incomplete access.attribution_selection members' USING ERRCODE='23514'; END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON access.attribution_selection DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION access.attribution_selection_complete();
-- +goose StatementBegin
CREATE FUNCTION access.capture_attribution(inst uuid,grant_owner uuid,mandate_owner uuid,request_owner uuid,v jsonb) RETURNS uuid
LANGUAGE plpgsql AS $$
DECLARE selection uuid;
BEGIN
    IF v IS NULL OR v='null'::jsonb THEN RETURN NULL; END IF;
    selection:=gen_random_uuid();
    INSERT INTO access.authorization_selection(instance_id,selection_id,kind,grant_id,mandate_id,command_request)
        VALUES(inst,selection,'attribution',grant_owner,mandate_owner,request_owner);
    PERFORM access.attribution_selection_store(inst,selection,v);
    IF access.attribution_selection_value(inst,selection) IS DISTINCT FROM v THEN
        RAISE EXCEPTION 'unmapped attribution selection';
    END IF;
    RETURN selection;
END
$$;
-- +goose StatementEnd

ALTER TABLE access.attribution_selection ADD CHECK(payer_id IS NOT NULL AND definition_id IS NOT NULL AND groups_count IS NOT NULL AND groups_count>0);
ALTER TABLE access.attribution_group ADD UNIQUE(instance_id,selection_id,id);
ALTER TABLE access.query_target ADD salary_selection_id uuid;
ALTER TABLE access.query_target DISABLE TRIGGER immutable_query_target;
UPDATE access.query_target SET salary_selection_id=access.capture_salary(instance_id,grant_id,NULL,NULL,pay_scope) WHERE pay_scope IS NOT NULL;
ALTER TABLE access.query_target ENABLE TRIGGER immutable_query_target;
ALTER TABLE access.query_target ADD FOREIGN KEY(instance_id,salary_selection_id) REFERENCES access.salary_selection(instance_id,selection_id),
    ADD FOREIGN KEY(instance_id,salary_selection_id,grant_id) REFERENCES access.authorization_selection(instance_id,selection_id,grant_id);
ALTER TABLE access.management_mandate ADD salary_selection_id uuid;
ALTER TABLE access.management_mandate DISABLE TRIGGER immutable_management_mandate;
UPDATE access.management_mandate SET salary_selection_id=access.capture_salary(instance_id,NULL,id,NULL,pay_scope) WHERE pay_scope IS NOT NULL;
ALTER TABLE access.management_mandate ENABLE TRIGGER immutable_management_mandate;
ALTER TABLE access.management_mandate ADD FOREIGN KEY(instance_id,salary_selection_id) REFERENCES access.salary_selection(instance_id,selection_id),
    ADD FOREIGN KEY(instance_id,salary_selection_id,id) REFERENCES access.authorization_selection(instance_id,selection_id,mandate_id);
ALTER TABLE access.grant_assignment ADD attribution_selection_id uuid;
ALTER TABLE access.grant_assignment DISABLE TRIGGER immutable_assignment;
UPDATE access.grant_assignment SET attribution_selection_id=access.capture_attribution(instance_id,grant_id,NULL,NULL,attribution) WHERE attribution IS NOT NULL;
ALTER TABLE access.grant_assignment ENABLE TRIGGER immutable_assignment;
ALTER TABLE access.grant_assignment ADD FOREIGN KEY(instance_id,attribution_selection_id) REFERENCES access.attribution_selection(instance_id,selection_id),
    ADD FOREIGN KEY(instance_id,attribution_selection_id,grant_id) REFERENCES access.authorization_selection(instance_id,selection_id,grant_id);
ALTER TABLE access.management_mandate ADD attribution_selection_id uuid;
ALTER TABLE access.management_mandate DISABLE TRIGGER immutable_management_mandate;
UPDATE access.management_mandate SET attribution_selection_id=access.capture_attribution(instance_id,NULL,id,NULL,attribution) WHERE attribution IS NOT NULL;
ALTER TABLE access.management_mandate ENABLE TRIGGER immutable_management_mandate;
ALTER TABLE access.management_mandate ADD FOREIGN KEY(instance_id,attribution_selection_id) REFERENCES access.attribution_selection(instance_id,selection_id),
    ADD FOREIGN KEY(instance_id,attribution_selection_id,id) REFERENCES access.authorization_selection(instance_id,selection_id,mandate_id);
ALTER TABLE access.grant_revision ADD UNIQUE(instance_id,request_id,grant_id);
CREATE TABLE access.assignment_input (
    instance_id uuid NOT NULL,
    request_id uuid NOT NULL,
    "operation" text,
    "id" uuid NOT NULL,
    "subject" uuid NOT NULL,
    "actor" uuid,
    "expected_revision" bigint,
    "target_version" uuid,
    "query_target" uuid,
    "starts_on_issue" boolean,
    "binding_role" uuid,
    "binding_scope" uuid,
    "binding_fields" uuid,
    "source" text,
    "purpose" text,
    "valid_from" timestamptz,
    "valid_from_fraction" numeric,
    "valid_from_zone" text,
    "valid_until" timestamptz,
    "valid_until_fraction" numeric,
    "valid_until_zone" text,
    valid_from_present boolean NOT NULL,
    valid_until_present boolean NOT NULL,
    salary_selection_present boolean NOT NULL,
    payroll_selection_present boolean NOT NULL,
    "salary_selection" uuid,
    "payroll_selection" uuid,
    CHECK (valid_from_present OR valid_from IS NULL),
    CHECK (valid_until_present OR valid_until IS NULL),
    CHECK (salary_selection_present OR salary_selection IS NULL),
    CHECK (payroll_selection_present OR payroll_selection IS NULL),
    PRIMARY KEY (instance_id, request_id),
    FOREIGN KEY (instance_id, request_id, id) REFERENCES access.grant_revision (instance_id, request_id, grant_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.assignment_input FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.assignment_input TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION access.assignment_input_value(p_instance_id uuid, p_request_id uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT (jsonb_build_object('Operation', a."operation", 'ID', a."id", 'Subject', a."subject", 'RequestID', a."request_id", 'Actor', coalesce(a."actor"::text,''), 'ExpectedRevision', a."expected_revision", 'Binding', (jsonb_build_object('Role', coalesce(a."binding_role"::text,''), 'Scope', coalesce(a."binding_scope"::text,''), 'Fields', coalesce(a."binding_fields"::text,''))), 'Source', a."source") ||
        jsonb_build_object('Purpose', a."purpose") ||
        CASE WHEN a."target_version" IS NOT NULL THEN jsonb_build_object('TargetVersion', a."target_version") ELSE '{}'::jsonb END ||
        CASE WHEN a."query_target" IS NOT NULL THEN jsonb_build_object('QueryTarget', a."query_target") ELSE '{}'::jsonb END ||
        CASE WHEN a."starts_on_issue" IS NOT NULL THEN jsonb_build_object('StartsOnIssue', a."starts_on_issue") ELSE '{}'::jsonb END ||
        CASE WHEN a."valid_from" IS NOT NULL THEN jsonb_build_object('ValidFrom', to_char((a."valid_from" AT TIME ZONE 'UTC') + CASE WHEN a."valid_from_zone"='Z' THEN interval '0' ELSE a."valid_from_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."valid_from_fraction"::text,2),'') || a."valid_from_zone") ELSE '{}'::jsonb END ||
        CASE WHEN a."valid_until" IS NOT NULL THEN jsonb_build_object('ValidUntil', to_char((a."valid_until" AT TIME ZONE 'UTC') + CASE WHEN a."valid_until_zone"='Z' THEN interval '0' ELSE a."valid_until_zone"::interval END,'YYYY-MM-DD"T"HH24:MI:SS') || coalesce(substr(a."valid_until_fraction"::text,2),'') || a."valid_until_zone") ELSE '{}'::jsonb END ||
        CASE WHEN a."salary_selection" IS NOT NULL THEN jsonb_build_object('salarySelection', a."salary_selection") ELSE '{}'::jsonb END ||
        CASE WHEN a."payroll_selection" IS NOT NULL THEN jsonb_build_object('payrollSelection', a."payroll_selection") ELSE '{}'::jsonb END)
FROM access.assignment_input a WHERE a.instance_id=p_instance_id AND a.request_id=p_request_id
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.assignment_input_store(p_instance_id uuid, p_request_id uuid, v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO access.assignment_input (
        instance_id, request_id, "operation", "id", "subject", "actor", "expected_revision", "target_version", "query_target", "starts_on_issue", "binding_role", "binding_scope", "binding_fields", "source", "purpose", "valid_from", "valid_from_fraction", "valid_from_zone", "valid_until", "valid_until_fraction", "valid_until_zone", valid_from_present, valid_until_present, salary_selection_present, payroll_selection_present, "salary_selection", "payroll_selection")
    VALUES (
        p_instance_id,
        p_request_id,
        ((v->'Operation') #>> '{}')::text,
        ((v->'ID') #>> '{}')::uuid,
        ((v->'Subject') #>> '{}')::uuid,
        nullif((v->'Actor') #>> '{}','')::uuid,
        ((v->'ExpectedRevision') #>> '{}')::bigint,
        ((v->'TargetVersion') #>> '{}')::uuid,
        ((v->'QueryTarget') #>> '{}')::uuid,
        ((v->'StartsOnIssue') #>> '{}')::boolean,
        nullif(((v->'Binding')->'Role') #>> '{}','')::uuid,
        nullif(((v->'Binding')->'Scope') #>> '{}','')::uuid,
        nullif(((v->'Binding')->'Fields') #>> '{}','')::uuid,
        ((v->'Source') #>> '{}')::text,
        ((v->'Purpose') #>> '{}')::text,
        regexp_replace(((v->'ValidFrom') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'ValidFrom') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'ValidFrom') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        regexp_replace(((v->'ValidUntil') #>> '{}'),'\.[0-9]+','')::timestamptz,
        ('0.'||substring(((v->'ValidUntil') #>> '{}') FROM '\.([0-9]+)'))::numeric,
        substring(((v->'ValidUntil') #>> '{}') FROM '(Z|[+-][0-9]{2}:[0-9]{2})$'),
        (v->>'validFromPresent')::boolean,
        (v->>'validUntilPresent')::boolean,
        (v->>'salarySelectionPresent')::boolean,
        (v->>'payrollSelectionPresent')::boolean,
        ((v->'salarySelection') #>> '{}')::uuid,
        ((v->'payrollSelection') #>> '{}')::uuid);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.command_fields(v jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
SELECT (v-'Attribution'-'PayScope'-'ValidFrom'-'ValidUntil')
    || CASE WHEN v ? 'ValidFrom' AND v->'ValidFrom' <> 'null'::jsonb THEN jsonb_build_object('ValidFrom',v->'ValidFrom') ELSE '{}'::jsonb END
    || CASE WHEN v ? 'ValidUntil' AND v->'ValidUntil' <> 'null'::jsonb THEN jsonb_build_object('ValidUntil',v->'ValidUntil') ELSE '{}'::jsonb END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.capture_assignment_input(inst uuid,grant_owner uuid,request uuid,v jsonb) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE fields jsonb:=access.command_fields(v); salary uuid; payroll uuid;
BEGIN
    IF v IS NULL THEN RETURN; END IF;
    fields:=fields||jsonb_build_object('validFromPresent',v ? 'ValidFrom','validUntilPresent',v ? 'ValidUntil',
        'salarySelectionPresent',v ? 'PayScope','payrollSelectionPresent',v ? 'Attribution');
    IF v ? 'PayScope' AND v->'PayScope' <> 'null'::jsonb THEN
        SELECT t.salary_selection_id INTO salary FROM access.query_target t WHERE (t.instance_id,t.grant_id)=(inst,grant_owner);
        IF access.salary_selection_value(inst,salary) IS DISTINCT FROM v->'PayScope' THEN
            salary:=access.capture_salary(inst,NULL,NULL,request,v->'PayScope');
        END IF;
        fields:=fields||jsonb_build_object('salarySelection',salary);
    END IF;
    IF v ? 'Attribution' AND v->'Attribution' <> 'null'::jsonb THEN
        SELECT g.attribution_selection_id INTO payroll FROM access.grant_assignment g WHERE (g.instance_id,g.grant_id)=(inst,grant_owner);
        IF access.attribution_selection_value(inst,payroll) IS DISTINCT FROM v->'Attribution' THEN
            payroll:=access.capture_attribution(inst,NULL,NULL,request,v->'Attribution');
        END IF;
        fields:=fields||jsonb_build_object('payrollSelection',payroll);
    END IF;
    PERFORM access.assignment_input_store(inst,request,fields);
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.original_command(inst uuid,request uuid) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
SELECT (v-'salarySelection'-'payrollSelection') ||
    CASE WHEN a.valid_from_present THEN jsonb_build_object('ValidFrom',v->'ValidFrom') ELSE '{}'::jsonb END ||
    CASE WHEN a.valid_until_present THEN jsonb_build_object('ValidUntil',v->'ValidUntil') ELSE '{}'::jsonb END ||
    CASE WHEN a.salary_selection_present THEN jsonb_build_object('PayScope',access.salary_selection_value(inst,a.salary_selection)) ELSE '{}'::jsonb END ||
    CASE WHEN a.payroll_selection_present THEN jsonb_build_object('Attribution',access.attribution_selection_value(inst,a.payroll_selection)) ELSE '{}'::jsonb END
FROM access.assignment_input a CROSS JOIN LATERAL access.assignment_input_value(inst,request) x(v)
WHERE (a.instance_id,a.request_id)=(inst,request)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE issues text;
BEGIN
    WITH invalid AS (
        SELECT ROW(instance_id,grant_id,revision)::text identity,field FROM access.grant_revision
        CROSS JOIN LATERAL pg_temp.original_field_issues(access.command_fields(command),'{"Operation":"text","ID":"uuid","Subject":"uuid","RequestID":"uuid","Actor":"uuid0","ExpectedRevision":"number","?TargetVersion":"uuid","?QueryTarget":"uuid","?StartsOnIssue":"bool","Binding":{"Role":"uuid0","Scope":"uuid0","Fields":"uuid0"},"Source":"text","Purpose":"text","?ValidFrom":"instant","?ValidUntil":"instant"}'::jsonb,'access.grant_revision.command') field WHERE command IS NOT NULL
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM
        (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counted;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped original fields (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd
SELECT access.capture_assignment_input(instance_id,grant_id,request_id,command) FROM access.grant_revision WHERE command IS NOT NULL;
-- +goose StatementBegin
DO $$
DECLARE errors text;
BEGIN
    SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO errors FROM (
        SELECT 'access.query_target.pay_scope' field,count(*) n FROM access.query_target WHERE pay_scope IS DISTINCT FROM access.salary_selection_value(instance_id,salary_selection_id)
        UNION ALL
        SELECT 'access.management_mandate.pay_scope' field,count(*) n FROM access.management_mandate WHERE pay_scope IS DISTINCT FROM access.salary_selection_value(instance_id,salary_selection_id)
        UNION ALL
        SELECT 'access.grant_assignment.attribution' field,count(*) n FROM access.grant_assignment WHERE attribution IS DISTINCT FROM access.attribution_selection_value(instance_id,attribution_selection_id)
        UNION ALL
        SELECT 'access.management_mandate.attribution' field,count(*) n FROM access.management_mandate WHERE attribution IS DISTINCT FROM access.attribution_selection_value(instance_id,attribution_selection_id)
        UNION ALL
        SELECT 'access.grant_revision.command' field,count(*) n FROM access.grant_revision WHERE command IS DISTINCT FROM access.original_command(instance_id,request_id)
    ) totals WHERE n>0;
    IF errors IS NOT NULL THEN RAISE EXCEPTION 'original reconciliation (rows): %',errors; END IF;
END $$;
-- +goose StatementEnd
SET CONSTRAINTS ALL IMMEDIATE;

-- +goose StatementBegin
CREATE FUNCTION access.check_input_selection_owners() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT FROM access.authorization_selection s WHERE s.instance_id=NEW.instance_id
       AND s.selection_id IN (NEW.salary_selection,NEW.payroll_selection)
       AND NOT (coalesce(s.grant_id=NEW.id,false) OR coalesce(s.command_request=NEW.request_id,false))) THEN
        RAISE EXCEPTION 'scope belongs to a different grant or submission' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER input_selection_owner AFTER INSERT ON access.assignment_input DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION access.check_input_selection_owners();
ALTER TABLE access.assignment_input ADD FOREIGN KEY(instance_id,salary_selection) REFERENCES access.salary_selection(instance_id,selection_id),
    ADD FOREIGN KEY(instance_id,payroll_selection) REFERENCES access.attribution_selection(instance_id,selection_id);
ALTER TABLE access.grant_assignment DROP CONSTRAINT grant_assignment_check1,
    ADD CHECK(attribution_selection_id IS NULL OR purpose='payroll' AND source IN ('duty','proxy'));
ALTER TABLE access.management_mandate DROP CONSTRAINT management_mandate_attribution_check;
ALTER TABLE access.query_target DROP CONSTRAINT pay_scope_predicate;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.check_query_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actions text[]; family text; origin text; target access.query_target; population boolean;
BEGIN
 SELECT r.actions,a.purpose,a.source INTO STRICT actions,family,origin FROM access.policy_version r,access.grant_assignment a
 WHERE (r.instance_id,r.kind,r.version_id)=(NEW.instance_id,'role',NEW.role_id)
 AND (a.instance_id,a.grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT * INTO target FROM access.query_target WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT scope_kind='assignment_population' INTO STRICT population FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF population OR (SELECT plan_mode FROM access.salary_selection WHERE (instance_id,selection_id)=(target.instance_id,target.salary_selection_id))='none' THEN
  IF NOT population OR ((SELECT plan_mode FROM access.salary_selection WHERE (instance_id,selection_id)=(target.instance_id,target.salary_selection_id))) IS DISTINCT FROM 'none' OR target.purpose<>family
     OR origin NOT IN ('duty','proxy') OR NOT ((family='employment' AND actions @> ARRAY['employment.read','employment.directory'] AND actions <@ ARRAY['employment.read','employment.directory'])
     OR (family='basepay' AND 'basepay.read'=ANY(actions) AND actions <@ ARRAY['basepay.read','basepay.history'])) THEN
   RAISE EXCEPTION 'incomplete assignment population' USING ERRCODE='23514';
  END IF;
 ELSIF target.salary_selection_id IS NOT NULL THEN
  IF family<>'basepay' OR origin NOT IN ('duty','proxy') OR NOT actions <@ ARRAY['basepay.first','basepay.adjust','basepay.correct','basepay.withdraw','basepay.use'] THEN
   RAISE EXCEPTION 'invalid salary duty binding' USING ERRCODE='23514';
  END IF;
 ELSIF target.grant_id IS NOT NULL OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1) IN ('directory','employment','basepay')) THEN
  IF target.grant_id IS NULL OR target.purpose<>family OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1)<>family)
   OR (origin IN ('duty','proxy') AND (target.selected_version IS NULL OR (family='directory' AND cardinality(target.person_ids) IS DISTINCT FROM 1)
      OR (family<>'directory' AND target.assignment_id IS NULL))) THEN
   RAISE EXCEPTION 'incomplete directed grant %', NEW.grant_id USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.check_population_mandate() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE population boolean;
BEGIN
 SELECT scope_kind='assignment_population' INTO STRICT population FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF population IS DISTINCT FROM coalesce((SELECT plan_mode FROM access.salary_selection WHERE (instance_id,selection_id)=(NEW.instance_id,NEW.salary_selection_id))='none',false) OR
 (population AND NOT coalesce((SELECT departments_count>0 AND grades_count>=0 AND plans_count=0 FROM access.salary_selection WHERE (instance_id,selection_id)=(NEW.instance_id,NEW.salary_selection_id)),false))
 THEN RAISE EXCEPTION 'incomplete assignment population mandate' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.check_attribution_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE scoped boolean; selected boolean;
BEGIN
 SELECT scope_kind='payroll_attribution' INTO STRICT scoped FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF TG_TABLE_NAME='grant_revision' THEN
 SELECT attribution_selection_id IS NOT NULL INTO STRICT selected FROM access.grant_assignment WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 ELSE
 selected := NEW.attribution_selection_id IS NOT NULL;
 END IF;
 IF scoped<>selected THEN RAISE EXCEPTION 'payroll attribution must match the issued scope' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.allowed_query_selection(inst uuid,selection uuid,purpose text,denied boolean) RETURNS boolean
LANGUAGE sql VOLATILE AS $$
SELECT EXISTS(SELECT FROM access.salary_selection s WHERE (s.instance_id,s.selection_id)=(inst,selection)
    AND s.departments_count>0 AND s.grades_count>=0 AND ((purpose IN ('employment','basepay') AND NOT denied AND s.plan_mode='none' AND s.plans_count=0)
        OR (purpose='basepay' AND ((s.plan_mode='list' AND s.plans_count>0) OR (s.plan_mode='all' AND s.plans_count=0)))))
$$;
-- +goose StatementEnd

ALTER TABLE access.query_target ADD CONSTRAINT pay_scope_predicate CHECK (
    (salary_selection_id IS NULL AND (purpose<>'basepay' OR assignment_id IS NOT NULL)
        AND (purpose='directory' OR (NOT denied AND source_version IS NULL AND item_id IS NULL)))
    OR (salary_selection_id IS NOT NULL AND assignment_id IS NULL AND plan_id IS NULL AND employer_id IS NULL
        AND department_id IS NULL AND person_ids IS NULL AND source_version IS NULL AND item_id IS NULL AND selected_version IS NULL
        ));
-- pg_restore replays table data before restoring deferred triggers and foreign keys.
-- Keep the local shape in the CHECK and validate the referenced immutable selection
-- only when the transaction's complete set of objects is visible.
-- +goose StatementBegin
CREATE FUNCTION access.check_query_selection_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.salary_selection_id IS NOT NULL AND NOT access.allowed_query_selection(NEW.instance_id,NEW.salary_selection_id,NEW.purpose,NEW.denied) THEN
        RAISE EXCEPTION 'invalid salary query selection' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_query_selection AFTER INSERT ON access.query_target DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION access.check_query_selection_members();
CREATE OR REPLACE VIEW access.grant_configuration_period AS
 SELECT a.instance_id,a.grant_id,a.principal_id,a.purpose,b.operation,rb.period,
 rb.config_id AS role_id,CASE WHEN b.scope_id=rb.original_scope THEN rb.scope_id ELSE b.scope_id END AS scope_id,coalesce(rb.fields_id,b.fields_id) AS fields_id,
 -- A committed immediate grant remains started across small clock corrections.
 -- The original issue time stays on grant_assignment, and future role days still apply.
 greatest(CASE WHEN original.starts_on_issue THEN NULL ELSE a.valid_from END,
 lower(rb.period)::timestamp AT TIME ZONE 'Asia/Shanghai') AS valid_from,
 least(a.valid_until,upper(rb.period)::timestamp AT TIME ZONE 'Asia/Shanghai') AS valid_until
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(a.instance_id,a.grant_id,1)
 LEFT JOIN access.assignment_input original ON (original.instance_id,original.request_id)=(issued.instance_id,issued.request_id)
 JOIN access.role_binding_period rb ON (rb.instance_id,rb.original_id)=(a.instance_id,b.role_id);
ALTER TABLE access.query_target DROP COLUMN pay_scope;
ALTER TABLE access.management_mandate DROP COLUMN pay_scope,DROP COLUMN attribution;
ALTER TABLE access.grant_assignment DROP COLUMN attribution;
ALTER TABLE access.grant_revision DROP COLUMN command;
DROP FUNCTION access.valid_attribution(jsonb);
-- +goose Down
SELECT 1/0;
