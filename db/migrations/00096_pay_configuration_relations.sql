-- +goose Up
LOCK TABLE compensation.grade_rate_revision, compensation.plan_revision, configuration.plan_scope_version,
  configuration.plan_recommendation_revision, compensation.grade_rate_receipt, compensation.plan_receipt, compensation.grade_rate_version,
  compensation.grade_rate_outbox, compensation.plan_version, compensation.plan_outbox IN ACCESS EXCLUSIVE MODE;
DROP VIEW configuration.plan_recommendation_period;

-- compensation.grade_rate_revision.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_grade_rate_revision_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{start}')::date, (doc#>>'{validThrough}')::date, (doc#>>'{active}')::boolean, (doc#>>'{operation}'), (doc#>>'{reason}'),
   (doc#>>'{data,amounts,form}'), (doc#>>'{data,amounts,amount}')::numeric, (doc#>>'{data,amounts,minimum}')::numeric,
   (doc#>>'{data,amounts,guidance}')::numeric, (doc#>>'{data,amounts,maximum}')::numeric, (doc#>>'{data,grade,businessAt}')::date,
   (doc#>>'{data,grade,sourceVersion}')::uuid, (doc#>>'{data,grade,recordId}')::uuid, (doc#>>'{data,grade,revision}')::uuid,
   (doc#>>'{data,grade,name}'), (doc#>>'{data,grade,code}');
 IF EXISTS(SELECT WHERE (doc#>'{start}') IS NULL OR (doc#>'{start}')='null'::jsonb OR (doc#>'{active}') IS NULL
   OR (doc#>'{active}')='null'::jsonb OR (doc#>'{operation}') IS NULL OR (doc#>'{operation}')='null'::jsonb
   OR (doc#>'{data,amounts,form}') IS NULL OR (doc#>'{data,amounts,form}')='null'::jsonb OR (doc#>'{data,grade,businessAt}') IS NULL
   OR (doc#>'{data,grade,businessAt}')='null'::jsonb OR (doc#>'{data,grade,sourceVersion}') IS NULL
   OR (doc#>'{data,grade,sourceVersion}')='null'::jsonb OR (doc#>'{data,grade,recordId}') IS NULL
   OR (doc#>'{data,grade,recordId}')='null'::jsonb OR (doc#>'{data,grade,revision}') IS NULL
   OR (doc#>'{data,grade,revision}')='null'::jsonb OR (doc#>'{data,grade,name}') IS NULL OR (doc#>'{data,grade,name}')='null'::jsonb
   OR (doc#>'{data,grade,code}') IS NULL OR (doc#>'{data,grade,code}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_revision WHERE NOT pg_temp.valid_grade_rate_revision_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_revision.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_grade_rate_revision_fact(jsonb);

ALTER TABLE compensation.grade_rate_revision
 ADD COLUMN start_date date, ADD COLUMN valid_through date, ADD COLUMN active boolean,
 ADD COLUMN operation text, ADD COLUMN reason text, ADD COLUMN form text,
 ADD COLUMN amount numeric, ADD COLUMN minimum numeric, ADD COLUMN guidance numeric,
 ADD COLUMN maximum numeric, ADD COLUMN grade_business_at date, ADD COLUMN grade_source_version uuid,
 ADD COLUMN grade_record_id uuid, ADD COLUMN grade_revision uuid, ADD COLUMN grade_name text,
 ADD COLUMN grade_code text;


-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_revision_columns(doc jsonb) RETURNS TABLE(
 start_date date, valid_through date, active boolean, operation text,
 reason text, form text, amount numeric, minimum numeric,
 guidance numeric, maximum numeric, grade_business_at date, grade_source_version uuid,
 grade_record_id uuid, grade_revision uuid, grade_name text, grade_code text)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{start}')::date, (doc#>>'{validThrough}')::date, (doc#>>'{active}')::boolean,
  (doc#>>'{operation}'), (doc#>>'{reason}'), (doc#>>'{data,amounts,form}'),
  (doc#>>'{data,amounts,amount}')::numeric, (doc#>>'{data,amounts,minimum}')::numeric, (doc#>>'{data,amounts,guidance}')::numeric,
  (doc#>>'{data,amounts,maximum}')::numeric, (doc#>>'{data,grade,businessAt}')::date, (doc#>>'{data,grade,sourceVersion}')::uuid,
  (doc#>>'{data,grade,recordId}')::uuid, (doc#>>'{data,grade,revision}')::uuid, (doc#>>'{data,grade,name}'),
  (doc#>>'{data,grade,code}')
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_record(r compensation.grade_rate_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'id', r.record_id::text, 'revision', r.revision::text, 'start', r.start_date::text,
    'validThrough', r.valid_through::text, 'active', r.active, 'operation', r.operation,
    'reason', r.reason)) ||
   jsonb_build_object('data', (jsonb_build_object('amounts', (jsonb_strip_nulls(jsonb_build_object(
    'form', r.form, 'amount', r.amount::text, 'minimum', r.minimum::text,
    'guidance', r.guidance::text, 'maximum', r.maximum::text)))) ||
   jsonb_build_object('grade', (jsonb_strip_nulls(jsonb_build_object(
    'businessAt', r.grade_business_at::text, 'sourceVersion', r.grade_source_version::text, 'recordId', r.grade_record_id::text,
    'revision', r.grade_revision::text, 'name', r.grade_name, 'code', r.grade_code)))))))
$$;
-- +goose StatementEnd


ALTER TABLE compensation.grade_rate_revision DISABLE TRIGGER immutable_revision;
UPDATE compensation.grade_rate_revision p SET (start_date, valid_through, active, operation, reason, form, amount, minimum, guidance,
  maximum, grade_business_at, grade_source_version, grade_record_id, grade_revision, grade_name, grade_code) = (SELECT *
  FROM compensation.grade_rate_revision_columns(p.fact));
ALTER TABLE compensation.grade_rate_revision ENABLE TRIGGER immutable_revision;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_revision p WHERE p.fact IS DISTINCT FROM compensation.grade_rate_record(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_revision.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.grade_rate_revision DROP COLUMN fact;
ALTER TABLE compensation.grade_rate_revision ALTER start_date SET NOT NULL, ALTER active SET NOT NULL, ALTER operation SET NOT NULL,
  ALTER form SET NOT NULL, ALTER grade_business_at SET NOT NULL, ALTER grade_source_version SET NOT NULL,
  ALTER grade_record_id SET NOT NULL, ALTER grade_revision SET NOT NULL, ALTER grade_name SET NOT NULL, ALTER grade_code SET NOT NULL;


-- +goose StatementBegin
CREATE FUNCTION compensation.insert_grade_rate_record(p_instance_id uuid, p_rate_id uuid, p_record_id uuid, p_revision uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.grade_rate_revision (
  instance_id, rate_id, record_id, revision, start_date, valid_through,
  active, operation, reason, form, amount, minimum,
  guidance, maximum, grade_business_at, grade_source_version, grade_record_id, grade_revision,
  grade_name, grade_code)
 SELECT p_instance_id, p_rate_id, p_record_id, p_revision, s.start_date, s.valid_through,
  s.active, s.operation, s.reason, s.form, s.amount, s.minimum,
  s.guidance, s.maximum, s.grade_business_at, s.grade_source_version, s.grade_record_id, s.grade_revision,
  s.grade_name, s.grade_code FROM compensation.grade_rate_revision_columns(doc) s;
END
$$;
-- +goose StatementEnd

-- compensation.plan_revision.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_plan_revision_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{start}')::date, (doc#>>'{validThrough}')::date, (doc#>>'{active}')::boolean, (doc#>>'{operation}'), (doc#>>'{reason}'),
   (doc#>>'{data,name}'), (doc#>>'{data,description}'), (doc#>>'{data,scopeVersion}')::uuid, CASE WHEN (doc#>'{data,components}') IS NULL
   THEN NULL WHEN jsonb_typeof((doc#>'{data,components}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{data,components}'),'null'::jsonb)),0);
 PERFORM (t00.value#>>'{id}')::uuid, (t00.value#>>'{code}'), (t00.value#>>'{name}'), (t00.value#>>'{nature}'), (t00.value#>>'{currency}'),
   (t00.value#>>'{frequency}'), (t00.value#>>'{unit}'), (t00.value#>>'{precision}')::smallint, (t00.value#>>'{method}'),
   (t00.value#>>'{amount}')::numeric, (t00.value#>>'{baseId}')::uuid, (t00.value#>>'{percent}')::numeric, (t00.value#>>'{rounding}'),
   (t00.value#>>'{entitlement}'), CASE WHEN (t00.value#>'{rates}') IS NULL THEN NULL WHEN jsonb_typeof((t00.value#>'{rates}'))='null'
   THEN false ELSE true END, coalesce(jsonb_array_length(nullif((t00.value#>'{rates}'),'null'::jsonb)),0), CASE
   WHEN (t00.value#>'{basis}') IS NULL THEN NULL WHEN jsonb_typeof((t00.value#>'{basis}'))='null' THEN false ELSE true END,
   (t00.value#>>'{basis,id}')::uuid, (t00.value#>>'{basis,name}'), CASE WHEN (t00.value#>'{basis,members}') IS NULL THEN NULL
   WHEN jsonb_typeof((t00.value#>'{basis,members}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((t00.value#>'{basis,members}'),'null'::jsonb)),0)
   FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS t00(value);
 PERFORM (t840.value#>>'{gradeId}')::uuid, (t840.value#>>'{rateId}')::uuid, (t840.value#>>'{adopted,businessAt}')::date,
   (t840.value#>>'{adopted,head}')::uuid, (t840.value#>>'{adopted,sourceVersion}')::uuid, (t840.value#>>'{adopted,recordId}')::uuid,
   (t840.value#>>'{adopted,revision}')::uuid FROM jsonb_array_elements(nullif((doc#>'{data,components}'),
   'null'::jsonb)) AS t00(value) CROSS JOIN LATERAL jsonb_array_elements(nullif((t00.value#>'{rates}'),'null'::jsonb)) AS t840(value);
 PERFORM (t841.value #>> '{}')::uuid FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS t00(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((t00.value#>'{basis,members}'),'null'::jsonb)) AS t841(value);
 IF EXISTS(SELECT WHERE (doc#>'{start}') IS NULL OR (doc#>'{start}')='null'::jsonb OR (doc#>'{active}') IS NULL
   OR (doc#>'{active}')='null'::jsonb OR (doc#>'{operation}') IS NULL OR (doc#>'{operation}')='null'::jsonb OR (doc#>'{data,name}') IS NULL
   OR (doc#>'{data,name}')='null'::jsonb OR (doc#>'{data,scopeVersion}') IS NULL OR (doc#>'{data,scopeVersion}')='null'::jsonb)
   THEN RETURN false; END IF;
 IF EXISTS(SELECT WHERE EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) item
   GROUP BY (item#>>'{id}')::uuid HAVING count(*)>1)) THEN RETURN false; END IF;
 IF EXISTS(SELECT WHERE EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) item
   GROUP BY (item#>>'{code}') HAVING count(*)>1)) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS v00(value)
   WHERE (v00.value#>'{id}') IS NULL OR (v00.value#>'{id}')='null'::jsonb OR (v00.value#>'{code}') IS NULL
   OR (v00.value#>'{code}')='null'::jsonb OR (v00.value#>'{name}') IS NULL OR (v00.value#>'{name}')='null'::jsonb
   OR (v00.value#>'{nature}') IS NULL OR (v00.value#>'{nature}')='null'::jsonb OR (v00.value#>'{currency}') IS NULL
   OR (v00.value#>'{currency}')='null'::jsonb OR (v00.value#>'{frequency}') IS NULL OR (v00.value#>'{frequency}')='null'::jsonb
   OR (v00.value#>'{unit}') IS NULL OR (v00.value#>'{unit}')='null'::jsonb OR (v00.value#>'{precision}') IS NULL
   OR (v00.value#>'{precision}')='null'::jsonb OR (v00.value#>'{method}') IS NULL OR (v00.value#>'{method}')='null'::jsonb)
   THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS v00(value) WHERE EXISTS(SELECT
   FROM jsonb_array_elements(nullif((v00.value#>'{rates}'),'null'::jsonb)) item GROUP BY (item#>>'{gradeId}')::uuid HAVING count(*)>1))
   THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS v00(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((v00.value#>'{rates}'),'null'::jsonb)) AS v840(value) WHERE (v840.value#>'{gradeId}') IS NULL
   OR (v840.value#>'{gradeId}')='null'::jsonb OR (v840.value#>'{rateId}') IS NULL OR (v840.value#>'{rateId}')='null'::jsonb
   OR (v840.value#>'{adopted,businessAt}') IS NULL OR (v840.value#>'{adopted,businessAt}')='null'::jsonb
   OR (v840.value#>'{adopted,head}') IS NULL OR (v840.value#>'{adopted,head}')='null'::jsonb
   OR (v840.value#>'{adopted,sourceVersion}') IS NULL OR (v840.value#>'{adopted,sourceVersion}')='null'::jsonb
   OR (v840.value#>'{adopted,recordId}') IS NULL OR (v840.value#>'{adopted,recordId}')='null'::jsonb
   OR (v840.value#>'{adopted,revision}') IS NULL OR (v840.value#>'{adopted,revision}')='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS v00(value) WHERE EXISTS(SELECT
   FROM jsonb_array_elements(nullif((v00.value#>'{basis,members}'),'null'::jsonb)) item GROUP BY (item #>> '{}')::uuid HAVING count(*)>1))
   THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) AS v00(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((v00.value#>'{basis,members}'),'null'::jsonb)) AS v841(value) WHERE v841.value IS NULL
   OR v841.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_revision WHERE NOT pg_temp.valid_plan_revision_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_revision.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_plan_revision_fact(jsonb);

ALTER TABLE compensation.plan_revision
 ADD COLUMN start_date date, ADD COLUMN valid_through date, ADD COLUMN active boolean,
 ADD COLUMN operation text, ADD COLUMN reason text, ADD COLUMN name text,
 ADD COLUMN description text, ADD COLUMN scope_version uuid, ADD COLUMN has_components boolean,
 ADD COLUMN components_count integer;

CREATE TABLE compensation.plan_component (
 instance_id uuid NOT NULL, plan_id uuid NOT NULL, record_id uuid NOT NULL,
 revision uuid NOT NULL, component_ordinal bigint NOT NULL, component_id uuid NOT NULL,
 code text NOT NULL, name text NOT NULL, nature text NOT NULL,
 currency text NOT NULL, frequency text NOT NULL, unit text NOT NULL,
 places smallint NOT NULL, method text NOT NULL, amount numeric,
 base_id uuid, percent numeric, rounding text,
 entitlement text, has_rates boolean, rates_count integer NOT NULL,
 has_basis boolean, basis_id uuid, basis_name text,
 has_members boolean, members_count integer NOT NULL, PRIMARY KEY(instance_id, plan_id, record_id, revision, component_ordinal),
 FOREIGN KEY(instance_id, plan_id, record_id, revision) REFERENCES compensation.plan_revision(instance_id, plan_id, record_id, revision),
   CHECK(component_ordinal>0), UNIQUE(instance_id, plan_id, record_id, revision, component_id),
 UNIQUE(instance_id, plan_id, record_id, revision, code)
);
CREATE TABLE compensation.plan_component_rate (
 instance_id uuid NOT NULL, plan_id uuid NOT NULL, record_id uuid NOT NULL,
 revision uuid NOT NULL, component_ordinal bigint NOT NULL, rate_ordinal bigint NOT NULL,
 grade_id uuid NOT NULL, rate_id uuid NOT NULL, business_at date NOT NULL,
 rate_head uuid NOT NULL, source_version uuid NOT NULL, rate_record_id uuid NOT NULL,
 adopted_revision uuid NOT NULL, PRIMARY KEY(instance_id, plan_id, record_id, revision, component_ordinal, rate_ordinal),
   FOREIGN KEY(instance_id, plan_id, record_id, revision, component_ordinal) REFERENCES compensation.plan_component(instance_id, plan_id,
   record_id, revision, component_ordinal),
 CHECK(rate_ordinal>0), UNIQUE(instance_id, plan_id, record_id, revision, component_ordinal, grade_id)
);
CREATE TABLE compensation.plan_basis_member (
 instance_id uuid NOT NULL, plan_id uuid NOT NULL, record_id uuid NOT NULL,
 revision uuid NOT NULL, component_ordinal bigint NOT NULL, member_ordinal bigint NOT NULL,
 member_id uuid NOT NULL, PRIMARY KEY(instance_id, plan_id, record_id, revision, component_ordinal, member_ordinal),
   FOREIGN KEY(instance_id, plan_id, record_id, revision, component_ordinal) REFERENCES compensation.plan_component(instance_id, plan_id,
   record_id, revision, component_ordinal),
 CHECK(member_ordinal>0), UNIQUE(instance_id, plan_id, record_id, revision, component_ordinal, member_id)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.plan_revision_columns(doc jsonb) RETURNS TABLE(
 start_date date, valid_through date, active boolean, operation text,
 reason text, name text, description text, scope_version uuid,
 has_components boolean, components_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{start}')::date, (doc#>>'{validThrough}')::date, (doc#>>'{active}')::boolean,
  (doc#>>'{operation}'), (doc#>>'{reason}'), (doc#>>'{data,name}'),
  (doc#>>'{data,description}'), (doc#>>'{data,scopeVersion}')::uuid, CASE WHEN (doc#>'{data,components}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{data,components}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{data,components}'),'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_record(r compensation.plan_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'id', r.record_id::text, 'revision', r.revision::text, 'start', r.start_date::text,
    'validThrough', r.valid_through::text, 'active', r.active, 'operation', r.operation,
    'reason', r.reason)) ||
   jsonb_build_object('data', (jsonb_strip_nulls(jsonb_build_object(
    'name', r.name, 'description', r.description, 'scopeVersion', r.scope_version::text)) ||
   CASE WHEN r.has_components THEN jsonb_build_object('components',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'id', c1.component_id::text, 'code', c1.code, 'name', c1.name,
    'nature', c1.nature, 'currency', c1.currency, 'frequency', c1.frequency,
    'unit', c1.unit, 'precision', c1.places, 'method', c1.method,
    'amount', c1.amount::text, 'baseId', c1.base_id::text, 'percent', c1.percent::text,
    'rounding', c1.rounding, 'entitlement', c1.entitlement)) ||
   CASE WHEN c1.has_rates THEN jsonb_build_object('rates',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'gradeId', c2.grade_id::text, 'rateId', c2.rate_id::text)) ||
   jsonb_build_object('adopted', (jsonb_strip_nulls(jsonb_build_object(
    'businessAt', c2.business_at::text, 'head', c2.rate_head::text, 'sourceVersion', c2.source_version::text,
    'recordId', c2.rate_record_id::text, 'revision', c2.adopted_revision::text))))) ORDER BY c2.rate_ordinal),'[]'::jsonb)
      FROM compensation.plan_component_rate c2
     WHERE (c2.instance_id, c2.plan_id, c2.record_id, c2.revision, c2.component_ordinal)=(c1.instance_id, c1.plan_id, c1.record_id,
       c1.revision, c1.component_ordinal))) WHEN c1.has_rates IS FALSE THEN jsonb_build_object('rates',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN c1.has_basis THEN jsonb_build_object('basis',CASE WHEN c1.has_basis THEN (jsonb_strip_nulls(jsonb_build_object(
    'id', c1.basis_id::text, 'name', c1.basis_name)) ||
   CASE WHEN c1.has_members THEN jsonb_build_object('members',(SELECT coalesce(jsonb_agg(c2.member_id::text ORDER BY c2.member_ordinal),
     '[]'::jsonb) FROM compensation.plan_basis_member c2
     WHERE (c2.instance_id, c2.plan_id, c2.record_id, c2.revision, c2.component_ordinal)=(c1.instance_id, c1.plan_id, c1.record_id,
       c1.revision, c1.component_ordinal))) WHEN c1.has_members IS FALSE THEN jsonb_build_object('members',NULL) ELSE '{}'::jsonb END)
       WHEN c1.has_basis IS FALSE THEN 'null'::jsonb END) WHEN c1.has_basis IS FALSE THEN jsonb_build_object('basis',NULL)
       ELSE '{}'::jsonb END) ORDER BY c1.component_ordinal),'[]'::jsonb) FROM compensation.plan_component c1
     WHERE (c1.instance_id, c1.plan_id, c1.record_id, c1.revision)=(r.instance_id, r.plan_id, r.record_id, r.revision)))
       WHEN r.has_components IS FALSE THEN jsonb_build_object('components',NULL) ELSE '{}'::jsonb END)))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.plan_revision_members(p_instance_id uuid, p_plan_id uuid, p_record_id uuid, p_revision uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.plan_component (instance_id, plan_id, record_id, revision, component_ordinal, component_id, code, name, nature,
   currency, frequency, unit, places, method, amount, base_id, percent, rounding, entitlement, has_rates, rates_count, has_basis, basis_id,
   basis_name, has_members, members_count)
 SELECT p_instance_id, p_plan_id, p_record_id, p_revision, e4.pos, (e4.doc#>>'{id}')::uuid, (e4.doc#>>'{code}'), (e4.doc#>>'{name}'),
   (e4.doc#>>'{nature}'), (e4.doc#>>'{currency}'), (e4.doc#>>'{frequency}'), (e4.doc#>>'{unit}'), (e4.doc#>>'{precision}')::smallint,
   (e4.doc#>>'{method}'), (e4.doc#>>'{amount}')::numeric, (e4.doc#>>'{baseId}')::uuid, (e4.doc#>>'{percent}')::numeric,
   (e4.doc#>>'{rounding}'), (e4.doc#>>'{entitlement}'), CASE WHEN (e4.doc#>'{rates}') IS NULL THEN NULL
   WHEN jsonb_typeof((e4.doc#>'{rates}'))='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif((e4.doc#>'{rates}'),
   'null'::jsonb)),0), CASE WHEN (e4.doc#>'{basis}') IS NULL THEN NULL WHEN jsonb_typeof((e4.doc#>'{basis}'))='null' THEN false
   ELSE true END, (e4.doc#>>'{basis,id}')::uuid, (e4.doc#>>'{basis,name}'), CASE WHEN (e4.doc#>'{basis,members}') IS NULL THEN NULL
   WHEN jsonb_typeof((e4.doc#>'{basis,members}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((e4.doc#>'{basis,members}'),'null'::jsonb)),0)
 FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
 INSERT INTO compensation.plan_component_rate (instance_id, plan_id, record_id, revision, component_ordinal, rate_ordinal, grade_id,
   rate_id, business_at, rate_head, source_version, rate_record_id, adopted_revision)
 SELECT p_instance_id, p_plan_id, p_record_id, p_revision, e4.pos, e5.pos, (e5.doc#>>'{gradeId}')::uuid, (e5.doc#>>'{rateId}')::uuid,
   (e5.doc#>>'{adopted,businessAt}')::date, (e5.doc#>>'{adopted,head}')::uuid, (e5.doc#>>'{adopted,sourceVersion}')::uuid,
   (e5.doc#>>'{adopted,recordId}')::uuid, (e5.doc#>>'{adopted,revision}')::uuid
 FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos)
 CROSS JOIN LATERAL jsonb_array_elements(nullif((e4.doc#>'{rates}'),'null'::jsonb)) WITH ORDINALITY AS e5(doc,pos);
 INSERT INTO compensation.plan_basis_member (instance_id, plan_id, record_id, revision, component_ordinal, member_ordinal, member_id)
 SELECT p_instance_id, p_plan_id, p_record_id, p_revision, e4.pos, e5.pos, (e5.doc #>> '{}')::uuid
 FROM jsonb_array_elements(nullif((doc#>'{data,components}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos)
 CROSS JOIN LATERAL jsonb_array_elements(nullif((e4.doc#>'{basis,members}'),'null'::jsonb)) WITH ORDINALITY AS e5(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.plan_revision DISABLE TRIGGER immutable_revision;
UPDATE compensation.plan_revision p SET (start_date, valid_through, active, operation, reason, name, description, scope_version,
  has_components, components_count) = (SELECT * FROM compensation.plan_revision_columns(p.fact));
ALTER TABLE compensation.plan_revision ENABLE TRIGGER immutable_revision;
SELECT compensation.plan_revision_members(p.instance_id, p.plan_id, p.record_id, p.revision, p.fact) FROM compensation.plan_revision p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_revision p WHERE p.fact IS DISTINCT FROM compensation.plan_record(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_revision.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.plan_revision DROP COLUMN fact;
ALTER TABLE compensation.plan_revision ALTER start_date SET NOT NULL, ALTER active SET NOT NULL, ALTER operation SET NOT NULL,
  ALTER name SET NOT NULL, ALTER scope_version SET NOT NULL, ALTER components_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.plan_component FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_component_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.components_count INTO STRICT expected FROM compensation.plan_revision p WHERE (p.instance_id, p.plan_id, p.record_id,
    p.revision)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision);
  IF NEW.component_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.plan_component'; END IF;
 ELSIF NEW.components_count<>(SELECT count(*) FROM compensation.plan_component c WHERE (c.instance_id, c.plan_id, c.record_id,
   c.revision)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision)) THEN
  RAISE EXCEPTION 'incomplete compensation.plan_component';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.plan_component FOR EACH ROW EXECUTE FUNCTION compensation.plan_component_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_component AFTER INSERT ON compensation.plan_revision DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.plan_component_check_members();
GRANT SELECT,INSERT ON compensation.plan_component TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.plan_component_rate FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_component_rate_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.rates_count INTO STRICT expected FROM compensation.plan_component p WHERE (p.instance_id, p.plan_id, p.record_id, p.revision,
    p.component_ordinal)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision, NEW.component_ordinal);
  IF NEW.rate_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.plan_component_rate'; END IF;
 ELSIF NEW.rates_count<>(SELECT count(*) FROM compensation.plan_component_rate c WHERE (c.instance_id, c.plan_id, c.record_id, c.revision,
   c.component_ordinal)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision, NEW.component_ordinal)) THEN
  RAISE EXCEPTION 'incomplete compensation.plan_component_rate';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.plan_component_rate FOR EACH ROW EXECUTE FUNCTION compensation.plan_component_rate_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_component_rate AFTER INSERT ON compensation.plan_component DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.plan_component_rate_check_members();
GRANT SELECT,INSERT ON compensation.plan_component_rate TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.plan_basis_member FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_basis_member_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.members_count INTO STRICT expected FROM compensation.plan_component p WHERE (p.instance_id, p.plan_id, p.record_id, p.revision,
    p.component_ordinal)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision, NEW.component_ordinal);
  IF NEW.member_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.plan_basis_member'; END IF;
 ELSIF NEW.members_count<>(SELECT count(*) FROM compensation.plan_basis_member c WHERE (c.instance_id, c.plan_id, c.record_id, c.revision,
   c.component_ordinal)=(NEW.instance_id, NEW.plan_id, NEW.record_id, NEW.revision, NEW.component_ordinal)) THEN
  RAISE EXCEPTION 'incomplete compensation.plan_basis_member';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.plan_basis_member FOR EACH ROW EXECUTE FUNCTION compensation.plan_basis_member_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_basis_member AFTER INSERT ON compensation.plan_component DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.plan_basis_member_check_members();
GRANT SELECT,INSERT ON compensation.plan_basis_member TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_plan_record(p_instance_id uuid, p_plan_id uuid, p_record_id uuid, p_revision uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.plan_revision (
  instance_id, plan_id, record_id, revision, start_date, valid_through,
  active, operation, reason, name, description, scope_version,
  has_components, components_count)
 SELECT p_instance_id, p_plan_id, p_record_id, p_revision, s.start_date, s.valid_through,
  s.active, s.operation, s.reason, s.name, s.description, s.scope_version,
  s.has_components, s.components_count FROM compensation.plan_revision_columns(doc) s;
 PERFORM compensation.plan_revision_members(p_instance_id, p_plan_id, p_record_id, p_revision, doc);
END
$$;
-- +goose StatementEnd

-- configuration.plan_scope_version.policy
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_plan_scope_version_policy(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{mode}'), (doc#>>'{observedFor,from}')::date, (doc#>>'{observedFor,until}')::date, CASE WHEN (doc#>'{members}') IS NULL
   THEN NULL WHEN jsonb_typeof((doc#>'{members}'))='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{members}'),
   'null'::jsonb)),0);
 PERFORM (t00.value#>>'{group}'), (t00.value#>>'{dimension}'), (t00.value#>>'{id}')::uuid, (t00.value#>>'{exclude}')::boolean,
   (t00.value#>>'{code}'), (t00.value#>>'{name}'), (t00.value#>>'{sourceVersion}')::uuid, (t00.value#>>'{recordId}')::uuid,
   (t00.value#>>'{revision}')::uuid FROM jsonb_array_elements(nullif((doc#>'{members}'),'null'::jsonb)) AS t00(value);
 IF EXISTS(SELECT WHERE (doc#>'{mode}') IS NULL OR (doc#>'{mode}')='null'::jsonb OR (doc#>'{observedFor,from}') IS NULL
   OR (doc#>'{observedFor,from}')='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{members}'),'null'::jsonb)) AS v00(value)
   WHERE (v00.value#>'{dimension}') IS NULL OR (v00.value#>'{dimension}')='null'::jsonb OR (v00.value#>'{id}') IS NULL
   OR (v00.value#>'{id}')='null'::jsonb OR (v00.value#>'{sourceVersion}') IS NULL OR (v00.value#>'{sourceVersion}')='null'::jsonb
   OR (v00.value#>'{recordId}') IS NULL OR (v00.value#>'{recordId}')='null'::jsonb OR (v00.value#>'{revision}') IS NULL
   OR (v00.value#>'{revision}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM configuration.plan_scope_version WHERE NOT pg_temp.valid_plan_scope_version_policy(policy);
 IF n>0 THEN RAISE EXCEPTION 'configuration.plan_scope_version.policy unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_plan_scope_version_policy(jsonb);

ALTER TABLE configuration.plan_scope_version
 ADD COLUMN mode text, ADD COLUMN observed_from date, ADD COLUMN observed_until date,
 ADD COLUMN has_members boolean, ADD COLUMN members_count integer;

CREATE TABLE configuration.plan_scope_member (
 instance_id uuid NOT NULL, enterprise_id uuid NOT NULL, plan_id uuid NOT NULL,
 version uuid NOT NULL, ordinal bigint NOT NULL, group_name text,
 dimension text NOT NULL, target_id uuid NOT NULL, excluded boolean,
 code text, name text, adopted_source uuid NOT NULL,
 adopted_record uuid NOT NULL, adopted_revision uuid NOT NULL, PRIMARY KEY(instance_id, enterprise_id, plan_id, version, ordinal),
 FOREIGN KEY(instance_id, enterprise_id, plan_id, version) REFERENCES configuration.plan_scope_version(instance_id, enterprise_id, plan_id,
   version), CHECK(ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION configuration.plan_scope_version_columns(doc jsonb) RETURNS TABLE(
 mode text, observed_from date, observed_until date, has_members boolean,
 members_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{mode}'), (doc#>>'{observedFor,from}')::date, (doc#>>'{observedFor,until}')::date,
  CASE WHEN (doc#>'{members}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{members}'))='null' THEN false ELSE true END,
    coalesce(jsonb_array_length(nullif((doc#>'{members}'),'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION configuration.plan_scope_original(r configuration.plan_scope_version) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'version', r.version::text, 'mode', r.mode)) ||
   jsonb_build_object('observedFor', (jsonb_strip_nulls(jsonb_build_object(
    'from', r.observed_from::text, 'until', r.observed_until::text)))) ||
   CASE WHEN r.has_members THEN jsonb_build_object('members',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'group', c1.group_name, 'dimension', c1.dimension, 'id', c1.target_id::text,
    'exclude', c1.excluded, 'code', c1.code, 'name', c1.name,
    'sourceVersion', c1.adopted_source::text, 'recordId', c1.adopted_record::text, 'revision', c1.adopted_revision::text)))
      ORDER BY c1.ordinal),'[]'::jsonb) FROM configuration.plan_scope_member c1
     WHERE (c1.instance_id, c1.enterprise_id, c1.plan_id, c1.version)=(r.instance_id, r.enterprise_id, r.plan_id, r.version)))
       WHEN r.has_members IS FALSE THEN jsonb_build_object('members',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION configuration.plan_scope_version_members(p_instance_id uuid, p_enterprise_id uuid, p_plan_id uuid, p_version uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO configuration.plan_scope_member (instance_id, enterprise_id, plan_id, version, ordinal, group_name, dimension, target_id,
   excluded, code, name, adopted_source, adopted_record, adopted_revision)
 SELECT p_instance_id, p_enterprise_id, p_plan_id, p_version, e4.pos, (e4.doc#>>'{group}'), (e4.doc#>>'{dimension}'),
   (e4.doc#>>'{id}')::uuid, (e4.doc#>>'{exclude}')::boolean, (e4.doc#>>'{code}'), (e4.doc#>>'{name}'), (e4.doc#>>'{sourceVersion}')::uuid,
   (e4.doc#>>'{recordId}')::uuid, (e4.doc#>>'{revision}')::uuid
 FROM jsonb_array_elements(nullif((doc#>'{members}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE configuration.plan_scope_version DISABLE TRIGGER immutable_scope_version;
UPDATE configuration.plan_scope_version p SET (mode, observed_from, observed_until, has_members, members_count) = (SELECT *
  FROM configuration.plan_scope_version_columns(p.policy));
ALTER TABLE configuration.plan_scope_version ENABLE TRIGGER immutable_scope_version;
SELECT configuration.plan_scope_version_members(p.instance_id, p.enterprise_id, p.plan_id, p.version, p.policy)
  FROM configuration.plan_scope_version p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM configuration.plan_scope_version p WHERE p.policy IS DISTINCT FROM configuration.plan_scope_original(p);
 IF n>0 THEN RAISE EXCEPTION 'configuration.plan_scope_version.policy reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE configuration.plan_scope_version DROP COLUMN policy;
ALTER TABLE configuration.plan_scope_version ALTER mode SET NOT NULL, ALTER observed_from SET NOT NULL, ALTER members_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON configuration.plan_scope_member FOR EACH ROW EXECUTE FUNCTION configuration.immutable_policy();
-- +goose StatementBegin
CREATE FUNCTION configuration.plan_scope_member_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.members_count INTO STRICT expected FROM configuration.plan_scope_version p WHERE (p.instance_id, p.enterprise_id, p.plan_id,
    p.version)=(NEW.instance_id, NEW.enterprise_id, NEW.plan_id, NEW.version);
  IF NEW.ordinal>expected THEN RAISE EXCEPTION 'sealed configuration.plan_scope_member'; END IF;
 ELSIF NEW.members_count<>(SELECT count(*) FROM configuration.plan_scope_member c WHERE (c.instance_id, c.enterprise_id, c.plan_id,
   c.version)=(NEW.instance_id, NEW.enterprise_id, NEW.plan_id, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete configuration.plan_scope_member';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON configuration.plan_scope_member FOR EACH ROW EXECUTE FUNCTION configuration.plan_scope_member_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_scope_member AFTER INSERT ON configuration.plan_scope_version DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION configuration.plan_scope_member_check_members();
GRANT SELECT,INSERT ON configuration.plan_scope_member TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION configuration.insert_plan_scope(p_instance_id uuid, p_enterprise_id uuid, p_plan_id uuid, p_version uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO configuration.plan_scope_version (
  instance_id, enterprise_id, plan_id, version, mode, observed_from,
  observed_until, has_members, members_count)
 SELECT p_instance_id, p_enterprise_id, p_plan_id, p_version, s.mode, s.observed_from,
  s.observed_until, s.has_members, s.members_count FROM configuration.plan_scope_version_columns(doc) s;
 PERFORM configuration.plan_scope_version_members(p_instance_id, p_enterprise_id, p_plan_id, p_version, doc);
END
$$;
-- +goose StatementEnd

-- configuration.plan_recommendation_revision.entries
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_plan_recommendation_revision_entries(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM CASE WHEN doc IS NULL THEN NULL WHEN jsonb_typeof(doc)='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif(doc,
   'null'::jsonb)),0);
 PERFORM (t00.value#>>'{planId}')::uuid, (t00.value#>>'{priority}')::integer, (t00.value#>>'{name}'), (t00.value#>>'{planRevision}')::uuid,
   (t00.value#>>'{scopeVersion}')::uuid FROM jsonb_array_elements(nullif(doc,'null'::jsonb)) AS t00(value);
 IF EXISTS(SELECT WHERE EXISTS(SELECT FROM jsonb_array_elements(nullif(doc,'null'::jsonb)) item
   GROUP BY (item#>>'{planId}')::uuid HAVING count(*)>1)) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif(doc,'null'::jsonb)) AS v00(value) WHERE (v00.value#>'{planId}') IS NULL
   OR (v00.value#>'{planId}')='null'::jsonb OR (v00.value#>'{priority}') IS NULL OR (v00.value#>'{priority}')='null'::jsonb
   OR (v00.value#>'{name}') IS NULL OR (v00.value#>'{name}')='null'::jsonb OR (v00.value#>'{planRevision}') IS NULL
   OR (v00.value#>'{planRevision}')='null'::jsonb OR (v00.value#>'{scopeVersion}') IS NULL OR (v00.value#>'{scopeVersion}')='null'::jsonb)
   THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM configuration.plan_recommendation_revision
   WHERE NOT pg_temp.valid_plan_recommendation_revision_entries(entries);
 IF n>0 THEN RAISE EXCEPTION 'configuration.plan_recommendation_revision.entries unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_plan_recommendation_revision_entries(jsonb);

ALTER TABLE configuration.plan_recommendation_revision
 ADD COLUMN has_entries boolean, ADD COLUMN entries_count integer;

CREATE TABLE configuration.plan_recommendation_entry (
 instance_id uuid NOT NULL, enterprise_id uuid NOT NULL, revision uuid NOT NULL,
 ordinal bigint NOT NULL, plan_id uuid NOT NULL, priority integer NOT NULL,
 name text NOT NULL, plan_revision uuid NOT NULL, scope_version uuid NOT NULL,
 PRIMARY KEY(instance_id, enterprise_id, revision, ordinal), FOREIGN KEY(instance_id, enterprise_id, revision)
   REFERENCES configuration.plan_recommendation_revision(instance_id, enterprise_id, revision), CHECK(ordinal>0),
 UNIQUE(instance_id, enterprise_id, revision, plan_id)
);

-- +goose StatementBegin
CREATE FUNCTION configuration.plan_recommendation_revision_columns(doc jsonb) RETURNS TABLE(
 has_entries boolean, entries_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT CASE WHEN doc IS NULL THEN NULL WHEN jsonb_typeof(doc)='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif(doc,
   'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION configuration.recommendation_entries(r configuration.plan_recommendation_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (CASE WHEN r.has_entries THEN jsonb_build_object('',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'planId', c1.plan_id::text, 'priority', c1.priority, 'name', c1.name,
    'planRevision', c1.plan_revision::text, 'scopeVersion', c1.scope_version::text))) ORDER BY c1.ordinal),'[]'::jsonb)
      FROM configuration.plan_recommendation_entry c1
     WHERE (c1.instance_id, c1.enterprise_id, c1.revision)=(r.instance_id, r.enterprise_id, r.revision))) WHEN r.has_entries IS FALSE
       THEN jsonb_build_object('',NULL) ELSE '{}'::jsonb END)->''
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION configuration.plan_recommendation_revision_members(p_instance_id uuid, p_enterprise_id uuid, p_revision uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO configuration.plan_recommendation_entry (instance_id, enterprise_id, revision, ordinal, plan_id, priority, name, plan_revision,
   scope_version)
 SELECT p_instance_id, p_enterprise_id, p_revision, e3.pos, (e3.doc#>>'{planId}')::uuid, (e3.doc#>>'{priority}')::integer,
   (e3.doc#>>'{name}'), (e3.doc#>>'{planRevision}')::uuid, (e3.doc#>>'{scopeVersion}')::uuid
 FROM jsonb_array_elements(nullif(doc,'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE configuration.plan_recommendation_revision DISABLE TRIGGER immutable_recommendation;
UPDATE configuration.plan_recommendation_revision p SET (has_entries, entries_count) = (SELECT *
  FROM configuration.plan_recommendation_revision_columns(p.entries));
ALTER TABLE configuration.plan_recommendation_revision ENABLE TRIGGER immutable_recommendation;
SELECT configuration.plan_recommendation_revision_members(p.instance_id, p.enterprise_id, p.revision, p.entries)
  FROM configuration.plan_recommendation_revision p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM configuration.plan_recommendation_revision p WHERE p.entries IS DISTINCT
   FROM configuration.recommendation_entries(p);
 IF n>0 THEN RAISE EXCEPTION 'configuration.plan_recommendation_revision.entries reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE configuration.plan_recommendation_revision DROP COLUMN entries;
ALTER TABLE configuration.plan_recommendation_revision ALTER entries_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON configuration.plan_recommendation_entry FOR EACH ROW EXECUTE FUNCTION configuration.immutable_policy();
-- +goose StatementBegin
CREATE FUNCTION configuration.plan_recommendation_entry_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.entries_count INTO STRICT expected FROM configuration.plan_recommendation_revision p WHERE (p.instance_id, p.enterprise_id,
    p.revision)=(NEW.instance_id, NEW.enterprise_id, NEW.revision);
  IF NEW.ordinal>expected THEN RAISE EXCEPTION 'sealed configuration.plan_recommendation_entry'; END IF;
 ELSIF NEW.entries_count<>(SELECT count(*) FROM configuration.plan_recommendation_entry c WHERE (c.instance_id, c.enterprise_id,
   c.revision)=(NEW.instance_id, NEW.enterprise_id, NEW.revision)) THEN
  RAISE EXCEPTION 'incomplete configuration.plan_recommendation_entry';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON configuration.plan_recommendation_entry FOR EACH ROW EXECUTE FUNCTION configuration.plan_recommendation_entry_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_recommendation_entry AFTER INSERT ON configuration.plan_recommendation_revision DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION configuration.plan_recommendation_entry_check_members();
GRANT SELECT,INSERT ON configuration.plan_recommendation_entry TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION configuration.insert_plan_recommendation(p_instance_id uuid, p_enterprise_id uuid, p_revision uuid, p_effective_date date,
  p_deleted boolean, p_subject_id uuid, p_request_id uuid, p_digest bytea, p_operator_name text, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO configuration.plan_recommendation_revision (
  instance_id, enterprise_id, revision, effective_date, deleted, subject_id,
  request_id, digest, operator_name, has_entries, entries_count)
 SELECT p_instance_id, p_enterprise_id, p_revision, p_effective_date, p_deleted, p_subject_id,
  p_request_id, p_digest, p_operator_name, s.has_entries, s.entries_count FROM configuration.plan_recommendation_revision_columns(doc) s;
 PERFORM configuration.plan_recommendation_revision_members(p_instance_id, p_enterprise_id, p_revision, doc);
END
$$;
-- +goose StatementEnd

-- compensation.grade_rate_receipt.result
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_grade_rate_receipt_result(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{outcome}'), (doc#>>'{message}'), (doc#>>'{objectId}')::uuid, (doc#>>'{sourceVersion}')::uuid, (doc#>>'{recordId}')::uuid,
   (doc#>>'{revision}')::uuid, (doc#>>'{originalSource}')::uuid, (doc#>>'{openOriginal}')::boolean, (doc#>>'{businessAt}')::date,
   (doc#>>'{deleted}')::boolean, CASE WHEN (doc#>'{applicable}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{applicable}'))='null'
   THEN false ELSE true END, (doc#>>'{applicable,open}')::boolean, (doc#>>'{applicable,businessAt}')::date,
   (doc#>>'{applicable,sourceVersion}')::uuid, (doc#>>'{applicable,recordId}')::uuid, (doc#>>'{applicable,revision}')::uuid, CASE
   WHEN (doc#>'{failure}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{failure}'))='null' THEN false ELSE true END,
   (doc#>>'{failure,code}'), (doc#>>'{failure,message}'), (doc#>>'{failure,field}'), (doc#>>'{httpStatus}')::integer, (doc#>>'{action}'),
   CASE WHEN (doc#>'{fields}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{fields}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{fields}'),'null'::jsonb)),0);
 PERFORM (t00.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) AS t00(value);
 IF EXISTS(SELECT WHERE (doc#>'{outcome}') IS NULL OR (doc#>'{outcome}')='null'::jsonb OR (doc#>'{action}') IS NULL
   OR (doc#>'{action}')='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) AS v00(value) WHERE v00.value IS NULL
   OR v00.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_receipt WHERE NOT pg_temp.valid_grade_rate_receipt_result(result);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_receipt.result unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_grade_rate_receipt_result(jsonb);

ALTER TABLE compensation.grade_rate_receipt
 ADD COLUMN outcome text, ADD COLUMN message text, ADD COLUMN object_id uuid,
 ADD COLUMN source_version uuid, ADD COLUMN record_id uuid, ADD COLUMN revision uuid,
 ADD COLUMN original_source uuid, ADD COLUMN open_original boolean, ADD COLUMN business_at date,
 ADD COLUMN deleted boolean, ADD COLUMN has_applicable boolean, ADD COLUMN applicable_open boolean,
 ADD COLUMN applicable_day date, ADD COLUMN applicable_source uuid, ADD COLUMN applicable_record uuid,
 ADD COLUMN applicable_revision uuid, ADD COLUMN has_failure boolean, ADD COLUMN failure_code text,
 ADD COLUMN failure_message text, ADD COLUMN failure_field text, ADD COLUMN http_status integer,
 ADD COLUMN action text, ADD COLUMN has_fields boolean, ADD COLUMN fields_count integer;

CREATE TABLE compensation.grade_rate_receipt_field (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, submission_id uuid NOT NULL,
 ordinal bigint NOT NULL, field_name text NOT NULL, PRIMARY KEY(instance_id, subject_id, submission_id, ordinal),
 FOREIGN KEY(instance_id, subject_id, submission_id) REFERENCES compensation.grade_rate_receipt(instance_id, subject_id, submission_id),
   CHECK(ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_receipt_columns(doc jsonb) RETURNS TABLE(
 outcome text, message text, object_id uuid, source_version uuid,
 record_id uuid, revision uuid, original_source uuid, open_original boolean,
 business_at date, deleted boolean, has_applicable boolean, applicable_open boolean,
 applicable_day date, applicable_source uuid, applicable_record uuid, applicable_revision uuid,
 has_failure boolean, failure_code text, failure_message text, failure_field text,
 http_status integer, action text, has_fields boolean, fields_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{outcome}'), (doc#>>'{message}'), (doc#>>'{objectId}')::uuid,
  (doc#>>'{sourceVersion}')::uuid, (doc#>>'{recordId}')::uuid, (doc#>>'{revision}')::uuid,
  (doc#>>'{originalSource}')::uuid, (doc#>>'{openOriginal}')::boolean, (doc#>>'{businessAt}')::date,
  (doc#>>'{deleted}')::boolean, CASE WHEN (doc#>'{applicable}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{applicable}'))='null'
    THEN false ELSE true END, (doc#>>'{applicable,open}')::boolean,
  (doc#>>'{applicable,businessAt}')::date, (doc#>>'{applicable,sourceVersion}')::uuid, (doc#>>'{applicable,recordId}')::uuid,
  (doc#>>'{applicable,revision}')::uuid, CASE WHEN (doc#>'{failure}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{failure}'))='null'
    THEN false ELSE true END, (doc#>>'{failure,code}'),
  (doc#>>'{failure,message}'), (doc#>>'{failure,field}'), (doc#>>'{httpStatus}')::integer,
  (doc#>>'{action}'), CASE WHEN (doc#>'{fields}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{fields}'))='null' THEN false ELSE true END,
    coalesce(jsonb_array_length(nullif((doc#>'{fields}'),'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_result(r compensation.grade_rate_receipt) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'submissionId', r.submission_id::text, 'outcome', r.outcome, 'message', r.message,
    'objectId', r.object_id::text, 'sourceVersion', r.source_version::text, 'recordId', r.record_id::text,
    'revision', r.revision::text, 'originalSource', r.original_source::text, 'openOriginal', r.open_original,
    'businessAt', r.business_at::text, 'deleted', r.deleted, 'httpStatus', r.http_status,
    'action', r.action)) ||
   CASE WHEN r.has_applicable THEN jsonb_build_object('applicable',CASE WHEN r.has_applicable THEN (jsonb_strip_nulls(jsonb_build_object(
    'open', r.applicable_open, 'businessAt', r.applicable_day::text, 'sourceVersion', r.applicable_source::text,
    'recordId', r.applicable_record::text, 'revision', r.applicable_revision::text))) WHEN r.has_applicable IS FALSE
      THEN 'null'::jsonb END) WHEN r.has_applicable IS FALSE THEN jsonb_build_object('applicable',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_failure THEN jsonb_build_object('failure',CASE WHEN r.has_failure THEN (jsonb_strip_nulls(jsonb_build_object(
    'code', r.failure_code, 'message', r.failure_message, 'field', r.failure_field))) WHEN r.has_failure IS FALSE THEN 'null'::jsonb END)
      WHEN r.has_failure IS FALSE THEN jsonb_build_object('failure',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_fields THEN jsonb_build_object('fields',(SELECT coalesce(jsonb_agg(c1.field_name ORDER BY c1.ordinal),'[]'::jsonb)
     FROM compensation.grade_rate_receipt_field c1
     WHERE (c1.instance_id, c1.subject_id, c1.submission_id)=(r.instance_id, r.subject_id, r.submission_id))) WHEN r.has_fields IS FALSE
       THEN jsonb_build_object('fields',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_receipt_members(p_instance_id uuid, p_subject_id uuid, p_submission_id uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.grade_rate_receipt_field (instance_id, subject_id, submission_id, ordinal, field_name)
 SELECT p_instance_id, p_subject_id, p_submission_id, e3.pos, (e3.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.grade_rate_receipt DISABLE TRIGGER immutable_receipt;
UPDATE compensation.grade_rate_receipt p SET (outcome, message, object_id, source_version, record_id, revision, original_source,
  open_original, business_at, deleted, has_applicable, applicable_open, applicable_day, applicable_source, applicable_record,
  applicable_revision, has_failure, failure_code, failure_message, failure_field, http_status, action, has_fields,
  fields_count) = (SELECT * FROM compensation.grade_rate_receipt_columns(p.result));
ALTER TABLE compensation.grade_rate_receipt ENABLE TRIGGER immutable_receipt;
SELECT compensation.grade_rate_receipt_members(p.instance_id, p.subject_id, p.submission_id, p.result)
  FROM compensation.grade_rate_receipt p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_receipt p WHERE p.result IS DISTINCT FROM compensation.grade_rate_result(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_receipt.result reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.grade_rate_receipt DROP COLUMN result;
ALTER TABLE compensation.grade_rate_receipt ALTER outcome SET NOT NULL, ALTER action SET NOT NULL, ALTER fields_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.grade_rate_receipt_field FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.grade_rate_receipt_field_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.fields_count INTO STRICT expected FROM compensation.grade_rate_receipt p WHERE (p.instance_id, p.subject_id,
    p.submission_id)=(NEW.instance_id, NEW.subject_id, NEW.submission_id);
  IF NEW.ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.grade_rate_receipt_field'; END IF;
 ELSIF NEW.fields_count<>(SELECT count(*) FROM compensation.grade_rate_receipt_field c WHERE (c.instance_id, c.subject_id,
   c.submission_id)=(NEW.instance_id, NEW.subject_id, NEW.submission_id)) THEN
  RAISE EXCEPTION 'incomplete compensation.grade_rate_receipt_field';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.grade_rate_receipt_field FOR EACH ROW EXECUTE FUNCTION compensation.grade_rate_receipt_field_check_members();
CREATE CONSTRAINT TRIGGER complete_grade_rate_receipt_field AFTER INSERT ON compensation.grade_rate_receipt DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.grade_rate_receipt_field_check_members();
GRANT SELECT,INSERT ON compensation.grade_rate_receipt_field TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_grade_rate_result(p_instance_id uuid, p_subject_id uuid, p_submission_id uuid, p_digest bytea,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.grade_rate_receipt (
  instance_id, subject_id, submission_id, digest, outcome, message,
  object_id, source_version, record_id, revision, original_source, open_original,
  business_at, deleted, has_applicable, applicable_open, applicable_day, applicable_source,
  applicable_record, applicable_revision, has_failure, failure_code, failure_message, failure_field,
  http_status, action, has_fields, fields_count)
 SELECT p_instance_id, p_subject_id, p_submission_id, p_digest, s.outcome, s.message,
  s.object_id, s.source_version, s.record_id, s.revision, s.original_source, s.open_original,
  s.business_at, s.deleted, s.has_applicable, s.applicable_open, s.applicable_day, s.applicable_source,
  s.applicable_record, s.applicable_revision, s.has_failure, s.failure_code, s.failure_message, s.failure_field,
  s.http_status, s.action, s.has_fields, s.fields_count FROM compensation.grade_rate_receipt_columns(doc) s;
 PERFORM compensation.grade_rate_receipt_members(p_instance_id, p_subject_id, p_submission_id, doc);
END
$$;
-- +goose StatementEnd

-- compensation.plan_receipt.result
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_plan_receipt_result(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{outcome}'), (doc#>>'{message}'), (doc#>>'{objectId}')::uuid, (doc#>>'{sourceVersion}')::uuid, (doc#>>'{recordId}')::uuid,
   (doc#>>'{revision}')::uuid, (doc#>>'{originalSource}')::uuid, (doc#>>'{openOriginal}')::boolean, (doc#>>'{businessAt}')::date,
   (doc#>>'{deleted}')::boolean, CASE WHEN (doc#>'{applicable}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{applicable}'))='null'
   THEN false ELSE true END, (doc#>>'{applicable,open}')::boolean, (doc#>>'{applicable,businessAt}')::date,
   (doc#>>'{applicable,sourceVersion}')::uuid, (doc#>>'{applicable,recordId}')::uuid, (doc#>>'{applicable,revision}')::uuid, CASE
   WHEN (doc#>'{failure}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{failure}'))='null' THEN false ELSE true END,
   (doc#>>'{failure,code}'), (doc#>>'{failure,message}'), (doc#>>'{failure,field}'), (doc#>>'{httpStatus}')::integer, (doc#>>'{action}'),
   CASE WHEN (doc#>'{fields}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{fields}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{fields}'),'null'::jsonb)),0);
 PERFORM (t00.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) AS t00(value);
 IF EXISTS(SELECT WHERE (doc#>'{outcome}') IS NULL OR (doc#>'{outcome}')='null'::jsonb OR (doc#>'{action}') IS NULL
   OR (doc#>'{action}')='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) AS v00(value) WHERE v00.value IS NULL
   OR v00.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_receipt WHERE NOT pg_temp.valid_plan_receipt_result(result);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_receipt.result unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_plan_receipt_result(jsonb);

ALTER TABLE compensation.plan_receipt
 ADD COLUMN outcome text, ADD COLUMN message text, ADD COLUMN object_id uuid,
 ADD COLUMN source_version uuid, ADD COLUMN record_id uuid, ADD COLUMN revision uuid,
 ADD COLUMN original_source uuid, ADD COLUMN open_original boolean, ADD COLUMN business_at date,
 ADD COLUMN deleted boolean, ADD COLUMN has_applicable boolean, ADD COLUMN applicable_open boolean,
 ADD COLUMN applicable_day date, ADD COLUMN applicable_source uuid, ADD COLUMN applicable_record uuid,
 ADD COLUMN applicable_revision uuid, ADD COLUMN has_failure boolean, ADD COLUMN failure_code text,
 ADD COLUMN failure_message text, ADD COLUMN failure_field text, ADD COLUMN http_status integer,
 ADD COLUMN action text, ADD COLUMN has_fields boolean, ADD COLUMN fields_count integer;

CREATE TABLE compensation.plan_receipt_field (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, submission_id uuid NOT NULL,
 ordinal bigint NOT NULL, field_name text NOT NULL, PRIMARY KEY(instance_id, subject_id, submission_id, ordinal),
 FOREIGN KEY(instance_id, subject_id, submission_id) REFERENCES compensation.plan_receipt(instance_id, subject_id, submission_id),
   CHECK(ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.plan_receipt_columns(doc jsonb) RETURNS TABLE(
 outcome text, message text, object_id uuid, source_version uuid,
 record_id uuid, revision uuid, original_source uuid, open_original boolean,
 business_at date, deleted boolean, has_applicable boolean, applicable_open boolean,
 applicable_day date, applicable_source uuid, applicable_record uuid, applicable_revision uuid,
 has_failure boolean, failure_code text, failure_message text, failure_field text,
 http_status integer, action text, has_fields boolean, fields_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{outcome}'), (doc#>>'{message}'), (doc#>>'{objectId}')::uuid,
  (doc#>>'{sourceVersion}')::uuid, (doc#>>'{recordId}')::uuid, (doc#>>'{revision}')::uuid,
  (doc#>>'{originalSource}')::uuid, (doc#>>'{openOriginal}')::boolean, (doc#>>'{businessAt}')::date,
  (doc#>>'{deleted}')::boolean, CASE WHEN (doc#>'{applicable}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{applicable}'))='null'
    THEN false ELSE true END, (doc#>>'{applicable,open}')::boolean,
  (doc#>>'{applicable,businessAt}')::date, (doc#>>'{applicable,sourceVersion}')::uuid, (doc#>>'{applicable,recordId}')::uuid,
  (doc#>>'{applicable,revision}')::uuid, CASE WHEN (doc#>'{failure}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{failure}'))='null'
    THEN false ELSE true END, (doc#>>'{failure,code}'),
  (doc#>>'{failure,message}'), (doc#>>'{failure,field}'), (doc#>>'{httpStatus}')::integer,
  (doc#>>'{action}'), CASE WHEN (doc#>'{fields}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{fields}'))='null' THEN false ELSE true END,
    coalesce(jsonb_array_length(nullif((doc#>'{fields}'),'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_result(r compensation.plan_receipt) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'submissionId', r.submission_id::text, 'outcome', r.outcome, 'message', r.message,
    'objectId', r.object_id::text, 'sourceVersion', r.source_version::text, 'recordId', r.record_id::text,
    'revision', r.revision::text, 'originalSource', r.original_source::text, 'openOriginal', r.open_original,
    'businessAt', r.business_at::text, 'deleted', r.deleted, 'httpStatus', r.http_status,
    'action', r.action)) ||
   CASE WHEN r.has_applicable THEN jsonb_build_object('applicable',CASE WHEN r.has_applicable THEN (jsonb_strip_nulls(jsonb_build_object(
    'open', r.applicable_open, 'businessAt', r.applicable_day::text, 'sourceVersion', r.applicable_source::text,
    'recordId', r.applicable_record::text, 'revision', r.applicable_revision::text))) WHEN r.has_applicable IS FALSE
      THEN 'null'::jsonb END) WHEN r.has_applicable IS FALSE THEN jsonb_build_object('applicable',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_failure THEN jsonb_build_object('failure',CASE WHEN r.has_failure THEN (jsonb_strip_nulls(jsonb_build_object(
    'code', r.failure_code, 'message', r.failure_message, 'field', r.failure_field))) WHEN r.has_failure IS FALSE THEN 'null'::jsonb END)
      WHEN r.has_failure IS FALSE THEN jsonb_build_object('failure',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_fields THEN jsonb_build_object('fields',(SELECT coalesce(jsonb_agg(c1.field_name ORDER BY c1.ordinal),'[]'::jsonb)
     FROM compensation.plan_receipt_field c1
     WHERE (c1.instance_id, c1.subject_id, c1.submission_id)=(r.instance_id, r.subject_id, r.submission_id))) WHEN r.has_fields IS FALSE
       THEN jsonb_build_object('fields',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.plan_receipt_members(p_instance_id uuid, p_subject_id uuid, p_submission_id uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.plan_receipt_field (instance_id, subject_id, submission_id, ordinal, field_name)
 SELECT p_instance_id, p_subject_id, p_submission_id, e3.pos, (e3.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{fields}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.plan_receipt DISABLE TRIGGER immutable_receipt;
UPDATE compensation.plan_receipt p SET (outcome, message, object_id, source_version, record_id, revision, original_source, open_original,
  business_at, deleted, has_applicable, applicable_open, applicable_day, applicable_source, applicable_record, applicable_revision,
  has_failure, failure_code, failure_message, failure_field, http_status, action, has_fields, fields_count) = (SELECT *
  FROM compensation.plan_receipt_columns(p.result));
ALTER TABLE compensation.plan_receipt ENABLE TRIGGER immutable_receipt;
SELECT compensation.plan_receipt_members(p.instance_id, p.subject_id, p.submission_id, p.result) FROM compensation.plan_receipt p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_receipt p WHERE p.result IS DISTINCT FROM compensation.plan_result(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_receipt.result reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.plan_receipt DROP COLUMN result;
ALTER TABLE compensation.plan_receipt ALTER outcome SET NOT NULL, ALTER action SET NOT NULL, ALTER fields_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.plan_receipt_field FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.plan_receipt_field_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.fields_count INTO STRICT expected FROM compensation.plan_receipt p WHERE (p.instance_id, p.subject_id,
    p.submission_id)=(NEW.instance_id, NEW.subject_id, NEW.submission_id);
  IF NEW.ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.plan_receipt_field'; END IF;
 ELSIF NEW.fields_count<>(SELECT count(*) FROM compensation.plan_receipt_field c WHERE (c.instance_id, c.subject_id,
   c.submission_id)=(NEW.instance_id, NEW.subject_id, NEW.submission_id)) THEN
  RAISE EXCEPTION 'incomplete compensation.plan_receipt_field';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.plan_receipt_field FOR EACH ROW EXECUTE FUNCTION compensation.plan_receipt_field_check_members();
CREATE CONSTRAINT TRIGGER complete_plan_receipt_field AFTER INSERT ON compensation.plan_receipt DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.plan_receipt_field_check_members();
GRANT SELECT,INSERT ON compensation.plan_receipt_field TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_plan_result(p_instance_id uuid, p_subject_id uuid, p_submission_id uuid, p_digest bytea,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.plan_receipt (
  instance_id, subject_id, submission_id, digest, outcome, message,
  object_id, source_version, record_id, revision, original_source, open_original,
  business_at, deleted, has_applicable, applicable_open, applicable_day, applicable_source,
  applicable_record, applicable_revision, has_failure, failure_code, failure_message, failure_field,
  http_status, action, has_fields, fields_count)
 SELECT p_instance_id, p_subject_id, p_submission_id, p_digest, s.outcome, s.message,
  s.object_id, s.source_version, s.record_id, s.revision, s.original_source, s.open_original,
  s.business_at, s.deleted, s.has_applicable, s.applicable_open, s.applicable_day, s.applicable_source,
  s.applicable_record, s.applicable_revision, s.has_failure, s.failure_code, s.failure_message, s.failure_field,
  s.http_status, s.action, s.has_fields, s.fields_count FROM compensation.plan_receipt_columns(doc) s;
 PERFORM compensation.plan_receipt_members(p_instance_id, p_subject_id, p_submission_id, doc);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.grade_rate_version ADD COLUMN operator_subject uuid, ADD COLUMN operator_name text, ADD COLUMN operator_login text,
 ADD COLUMN operator_kind text, ADD COLUMN operator_evidence text, ADD COLUMN name_provided boolean NOT NULL DEFAULT true,
 ADD COLUMN login_provided boolean NOT NULL DEFAULT true;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_version WHERE operator ? 'subjectId' AND NOT pg_input_is_valid(operator->>'subjectId',
   'uuid');
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_version.operator invalid subject (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.grade_rate_version DISABLE TRIGGER immutable_version;
UPDATE compensation.grade_rate_version SET operator_subject=(operator->>'subjectId')::uuid, operator_name=operator->>'displayName',
 operator_login=operator->>'login', operator_kind=operator->>'kind', operator_evidence=operator->>'identityEvidence',
 name_provided=operator ? 'displayName', login_provided=operator ? 'login';
ALTER TABLE compensation.grade_rate_version ENABLE TRIGGER immutable_version;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_version WHERE operator IS DISTINCT FROM
  (jsonb_strip_nulls(jsonb_build_object('subjectId',operator_subject,'kind',operator_kind,'identityEvidence',operator_evidence))
   || CASE WHEN name_provided THEN jsonb_build_object('displayName',operator_name) ELSE '{}'::jsonb END
   || CASE WHEN login_provided THEN jsonb_build_object('login',operator_login) ELSE '{}'::jsonb END);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_version.operator reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.grade_rate_version DROP COLUMN operator;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.grade_rate_outbox e LEFT JOIN compensation.grade_rate_version v
 ON (v.instance_id,v.rate_id,v.id)=(e.instance_id,e.rate_id,e.version)
 WHERE e.event IS DISTINCT FROM jsonb_build_object('type','GradeRateChanged','sourceVersion',v.id,'recordId',v.record_id);
 IF n>0 THEN RAISE EXCEPTION 'compensation.grade_rate_outbox.event reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.grade_rate_outbox DROP COLUMN event;
CREATE VIEW compensation.grade_rate_event AS
 SELECT e.instance_id,e.rate_id,e.version,v.record_id,'GradeRateChanged'::text AS event_type
 FROM compensation.grade_rate_outbox e JOIN compensation.grade_rate_version v ON (v.instance_id,v.rate_id,v.id)=(e.instance_id,e.rate_id,
   e.version);
GRANT SELECT ON compensation.grade_rate_event TO chnhcm_app;
ALTER TABLE compensation.grade_rate_receipt ADD CHECK(outcome IN ('accepted','no_change','not_applied','rejected')),
 ADD CHECK ((digest IS NULL)=(outcome='not_applied'));

ALTER TABLE compensation.plan_version ADD COLUMN operator_subject uuid, ADD COLUMN operator_name text, ADD COLUMN operator_login text,
 ADD COLUMN operator_kind text, ADD COLUMN operator_evidence text, ADD COLUMN name_provided boolean NOT NULL DEFAULT true,
 ADD COLUMN login_provided boolean NOT NULL DEFAULT true;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_version WHERE operator ? 'subjectId' AND NOT pg_input_is_valid(operator->>'subjectId',
   'uuid');
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_version.operator invalid subject (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.plan_version DISABLE TRIGGER immutable_version;
UPDATE compensation.plan_version SET operator_subject=(operator->>'subjectId')::uuid, operator_name=operator->>'displayName',
 operator_login=operator->>'login', operator_kind=operator->>'kind', operator_evidence=operator->>'identityEvidence',
 name_provided=operator ? 'displayName', login_provided=operator ? 'login';
ALTER TABLE compensation.plan_version ENABLE TRIGGER immutable_version;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_version WHERE operator IS DISTINCT FROM
  (jsonb_strip_nulls(jsonb_build_object('subjectId',operator_subject,'kind',operator_kind,'identityEvidence',operator_evidence))
   || CASE WHEN name_provided THEN jsonb_build_object('displayName',operator_name) ELSE '{}'::jsonb END
   || CASE WHEN login_provided THEN jsonb_build_object('login',operator_login) ELSE '{}'::jsonb END);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_version.operator reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.plan_version DROP COLUMN operator;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.plan_outbox e LEFT JOIN compensation.plan_version v
 ON (v.instance_id,v.plan_id,v.id)=(e.instance_id,e.plan_id,e.version)
 WHERE e.event IS DISTINCT FROM jsonb_build_object('type','CompensationPlanChanged','sourceVersion',v.id,'recordId',v.record_id);
 IF n>0 THEN RAISE EXCEPTION 'compensation.plan_outbox.event reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.plan_outbox DROP COLUMN event;
CREATE VIEW compensation.plan_event AS
 SELECT e.instance_id,e.plan_id,e.version,v.record_id,'CompensationPlanChanged'::text AS event_type
 FROM compensation.plan_outbox e JOIN compensation.plan_version v ON (v.instance_id,v.plan_id,v.id)=(e.instance_id,e.plan_id,e.version);
GRANT SELECT ON compensation.plan_event TO chnhcm_app;
ALTER TABLE compensation.plan_receipt ADD CHECK(outcome IN ('accepted','no_change','not_applied','rejected')),
 ADD CHECK ((digest IS NULL)=(outcome='not_applied'));
CREATE VIEW configuration.plan_recommendation_period AS
 SELECT instance_id,enterprise_id,revision,effective_date,deleted,subject_id,request_id,digest,operator_name,recorded_at,ordinal,
   daterange(effective_date,lead(effective_date) OVER
   (PARTITION BY instance_id,enterprise_id ORDER BY effective_date),'[)') AS period FROM
 (SELECT DISTINCT ON(instance_id,enterprise_id,effective_date) instance_id,enterprise_id,revision,effective_date,deleted,subject_id,
   request_id,digest,operator_name,recorded_at,ordinal
  FROM configuration.plan_recommendation_revision ORDER BY instance_id,enterprise_id,effective_date,ordinal DESC) chosen WHERE NOT deleted;
GRANT SELECT ON configuration.plan_recommendation_period TO chnhcm_app;

-- +goose Down
SELECT 1/0;
