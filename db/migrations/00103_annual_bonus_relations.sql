-- +goose Up
LOCK TABLE compensation.bonus_cycle, compensation.bonus_roster, compensation.bonus_grant, compensation.bonus_grant_revision,
  compensation.bonus_receipt IN ACCESS EXCLUSIVE MODE;
-- compensation.bonus_cycle.policy
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_bonus_cycle_policy(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{name}'), (doc#>>'{participation}'), (doc#>>'{planId}')::uuid, (doc#>>'{componentId}')::uuid, (doc#>>'{periodFrom}')::date,
   (doc#>>'{periodThrough}')::date, (doc#>>'{censusDate}')::date, (doc#>>'{qualificationDate}')::date, (doc#>>'{targetDate}')::date,
   (doc#>>'{effectiveDate}')::date, (doc#>>'{openDate}')::date, (doc#>>'{closeDate}')::date, (doc#>>'{personLimitCents}')::bigint,
   (doc#>>'{capCents}')::bigint, (doc#>>'{departmentPools}')::boolean, (doc#>>'{synthetic}')::boolean;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_cycle WHERE NOT pg_temp.valid_bonus_cycle_policy(policy);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_cycle.policy unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_bonus_cycle_policy(jsonb);

ALTER TABLE compensation.bonus_cycle
 ADD COLUMN name text, ADD COLUMN participation text, ADD COLUMN plan_id uuid,
 ADD COLUMN component_id uuid, ADD COLUMN period_from date, ADD COLUMN period_through date,
 ADD COLUMN census_date date, ADD COLUMN qualification_date date, ADD COLUMN target_date date,
 ADD COLUMN effective_date date, ADD COLUMN open_date date, ADD COLUMN close_date date,
 ADD COLUMN person_limit_cents bigint, ADD COLUMN cap_cents bigint, ADD COLUMN department_pools boolean,
 ADD COLUMN synthetic boolean;


-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_cycle_columns(doc jsonb) RETURNS TABLE(
 name text, participation text, plan_id uuid, component_id uuid,
 period_from date, period_through date, census_date date, qualification_date date,
 target_date date, effective_date date, open_date date, close_date date,
 person_limit_cents bigint, cap_cents bigint, department_pools boolean, synthetic boolean)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{name}'), (doc#>>'{participation}'), (doc#>>'{planId}')::uuid,
  (doc#>>'{componentId}')::uuid, (doc#>>'{periodFrom}')::date, (doc#>>'{periodThrough}')::date,
  (doc#>>'{censusDate}')::date, (doc#>>'{qualificationDate}')::date, (doc#>>'{targetDate}')::date,
  (doc#>>'{effectiveDate}')::date, (doc#>>'{openDate}')::date, (doc#>>'{closeDate}')::date,
  (doc#>>'{personLimitCents}')::bigint, (doc#>>'{capCents}')::bigint, (doc#>>'{departmentPools}')::boolean,
  (doc#>>'{synthetic}')::boolean
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_policy(r compensation.bonus_cycle) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'name', r.name, 'participation', r.participation, 'planId', r.plan_id::text,
    'componentId', r.component_id::text, 'periodFrom', r.period_from::text, 'periodThrough', r.period_through::text,
    'censusDate', r.census_date::text, 'qualificationDate', r.qualification_date::text, 'targetDate', r.target_date::text,
    'effectiveDate', r.effective_date::text, 'openDate', r.open_date::text, 'closeDate', r.close_date::text,
    'personLimitCents', r.person_limit_cents, 'capCents', r.cap_cents, 'departmentPools', r.department_pools,
    'synthetic', r.synthetic)))
$$;
-- +goose StatementEnd


ALTER TABLE compensation.bonus_cycle DISABLE TRIGGER immutable_fact;
UPDATE compensation.bonus_cycle p SET (name, participation, plan_id, component_id, period_from, period_through, census_date,
  qualification_date, target_date, effective_date, open_date, close_date, person_limit_cents, cap_cents, department_pools,
  synthetic) = (SELECT * FROM compensation.bonus_cycle_columns(p.policy));
ALTER TABLE compensation.bonus_cycle ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_cycle p WHERE p.policy IS DISTINCT FROM compensation.bonus_policy(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_cycle.policy reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_cycle DROP COLUMN policy;


-- +goose StatementBegin
CREATE FUNCTION compensation.insert_bonus_policy(p_instance_id uuid, p_id uuid, p_enterprise_id uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_cycle (
  instance_id, id, enterprise_id, name, participation, plan_id,
  component_id, period_from, period_through, census_date, qualification_date, target_date,
  effective_date, open_date, close_date, person_limit_cents, cap_cents, department_pools,
  synthetic)
 SELECT p_instance_id, p_id, p_enterprise_id, s.name, s.participation, s.plan_id,
  s.component_id, s.period_from, s.period_through, s.census_date, s.qualification_date, s.target_date,
  s.effective_date, s.open_date, s.close_date, s.person_limit_cents, s.cap_cents, s.department_pools,
  s.synthetic FROM compensation.bonus_cycle_columns(doc) s;
END
$$;
-- +goose StatementEnd

-- compensation.bonus_roster.basis
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_bonus_roster_basis(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM CASE WHEN (doc#>'{posts}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{posts}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{posts}'),'null'::jsonb)),0), CASE WHEN (doc#>'{service}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{service}'))='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{service}'),
   'null'::jsonb)),0), (doc#>>'{assignmentId}')::uuid, (doc#>>'{baseAwardId}')::uuid, (doc#>>'{baseRevision}')::uuid,
   nullif((doc#>>'{planRevision}'),'')::uuid, nullif((doc#>>'{scopeVersion}'),'')::uuid, nullif((doc#>>'{targetRevision}'),'')::uuid,
   (doc#>>'{base}')::numeric, (doc#>>'{coefficient}')::numeric, nullif((doc#>>'{percent}'),'')::numeric, (doc#>>'{performanceRef}'),
   (doc#>>'{issue}'), (doc#>>'{serviceMonths}')::integer, (doc#>>'{totalMonths}')::integer, (doc#>>'{uncappedCents}')::bigint,
   (doc#>>'{suggestedCents}')::bigint;
 PERFORM (t00.value#>>'{assignmentId}')::uuid, (t00.value#>>'{recordNumber}')::integer, nullif((t00.value#>>'{qualificationSource}'),
   '')::uuid, nullif((t00.value#>>'{censusSource}'),'')::uuid, (t00.value#>>'{status}'), (t00.value#>>'{departmentId}')::uuid, CASE
   WHEN (t00.value#>'{matchedGroups}') IS NULL THEN NULL WHEN jsonb_typeof((t00.value#>'{matchedGroups}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((t00.value#>'{matchedGroups}'),'null'::jsonb)),0) FROM jsonb_array_elements(nullif((doc#>'{posts}'),
   'null'::jsonb)) AS t00(value);
 PERFORM (t740.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{posts}'),'null'::jsonb)) AS t00(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((t00.value#>'{matchedGroups}'),'null'::jsonb)) AS t740(value);
 PERFORM (t01.value#>>'{day}')::date, (t01.value#>>'{assignmentId}')::uuid, (t01.value#>>'{sourceVersion}')::uuid
   FROM jsonb_array_elements(nullif((doc#>'{service}'),'null'::jsonb)) AS t01(value);
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{posts}'),'null'::jsonb)) AS v00(value)
   WHERE (v00.value#>'{assignmentId}') IS NULL OR (v00.value#>'{assignmentId}')='null'::jsonb OR (v00.value#>'{recordNumber}') IS NULL
   OR (v00.value#>'{recordNumber}')='null'::jsonb OR (v00.value#>'{status}') IS NULL OR (v00.value#>'{status}')='null'::jsonb)
   THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{posts}'),'null'::jsonb)) AS v00(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((v00.value#>'{matchedGroups}'),'null'::jsonb)) AS v740(value) WHERE v740.value IS NULL
   OR v740.value='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{service}'),'null'::jsonb)) AS v01(value) WHERE (v01.value#>'{day}') IS NULL
   OR (v01.value#>'{day}')='null'::jsonb OR (v01.value#>'{assignmentId}') IS NULL OR (v01.value#>'{assignmentId}')='null'::jsonb
   OR (v01.value#>'{sourceVersion}') IS NULL OR (v01.value#>'{sourceVersion}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_roster WHERE NOT pg_temp.valid_bonus_roster_basis(basis);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_roster.basis unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_bonus_roster_basis(jsonb);

ALTER TABLE compensation.bonus_roster
 ADD COLUMN has_posts boolean, ADD COLUMN posts_count integer, ADD COLUMN has_service boolean,
 ADD COLUMN service_count integer, ADD COLUMN assignment_id uuid, ADD COLUMN base_award_id uuid,
 ADD COLUMN base_revision uuid, ADD COLUMN plan_revision uuid, ADD COLUMN scope_version uuid,
 ADD COLUMN target_revision uuid, ADD COLUMN base numeric, ADD COLUMN coefficient numeric,
 ADD COLUMN percent numeric, ADD COLUMN performance_ref text, ADD COLUMN issue text,
 ADD COLUMN service_months integer, ADD COLUMN total_months integer, ADD COLUMN uncapped_cents bigint,
 ADD COLUMN suggested_cents bigint;

CREATE TABLE compensation.bonus_qualifying_post (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL,
 post_ordinal bigint NOT NULL, assignment_id uuid NOT NULL, record_number integer NOT NULL,
 qualification_source uuid, census_source uuid, status text NOT NULL,
 department_id uuid, has_groups boolean, groups_count integer NOT NULL,
 PRIMARY KEY(instance_id, line_id, version, post_ordinal), FOREIGN KEY(instance_id, line_id, version)
   REFERENCES compensation.bonus_roster(instance_id, line_id, version), CHECK(post_ordinal>0)
);
CREATE TABLE compensation.bonus_post_group (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL,
 post_ordinal bigint NOT NULL, group_ordinal bigint NOT NULL, group_name text NOT NULL,
 PRIMARY KEY(instance_id, line_id, version, post_ordinal, group_ordinal), FOREIGN KEY(instance_id, line_id, version, post_ordinal)
   REFERENCES compensation.bonus_qualifying_post(instance_id, line_id, version, post_ordinal), CHECK(group_ordinal>0)
);
CREATE TABLE compensation.bonus_service_month (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL,
 month_ordinal bigint NOT NULL, service_day date NOT NULL, assignment_id uuid NOT NULL,
 source_version uuid NOT NULL, PRIMARY KEY(instance_id, line_id, version, month_ordinal), FOREIGN KEY(instance_id, line_id, version)
   REFERENCES compensation.bonus_roster(instance_id, line_id, version),
 CHECK(month_ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_roster_columns(doc jsonb) RETURNS TABLE(
 has_posts boolean, posts_count integer, has_service boolean, service_count integer,
 assignment_id uuid, base_award_id uuid, base_revision uuid, plan_revision uuid,
 scope_version uuid, target_revision uuid, base numeric, coefficient numeric,
 percent numeric, performance_ref text, issue text, service_months integer,
 total_months integer, uncapped_cents bigint, suggested_cents bigint)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT CASE WHEN (doc#>'{posts}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{posts}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{posts}'),'null'::jsonb)),0), CASE WHEN (doc#>'{service}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{service}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{service}'),'null'::jsonb)),0), (doc#>>'{assignmentId}')::uuid, (doc#>>'{baseAwardId}')::uuid,
  (doc#>>'{baseRevision}')::uuid, nullif((doc#>>'{planRevision}'),'')::uuid, nullif((doc#>>'{scopeVersion}'),'')::uuid,
  nullif((doc#>>'{targetRevision}'),'')::uuid, (doc#>>'{base}')::numeric, (doc#>>'{coefficient}')::numeric,
  nullif((doc#>>'{percent}'),'')::numeric, (doc#>>'{performanceRef}'), (doc#>>'{issue}'),
  (doc#>>'{serviceMonths}')::integer, (doc#>>'{totalMonths}')::integer, (doc#>>'{uncappedCents}')::bigint,
  (doc#>>'{suggestedCents}')::bigint
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_roster_basis(r compensation.bonus_roster) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'assignmentId', r.assignment_id::text, 'baseAwardId', r.base_award_id::text, 'baseRevision', r.base_revision::text,
    'planRevision', coalesce(r.plan_revision::text,''), 'scopeVersion', coalesce(r.scope_version::text,''), 'targetRevision',
      coalesce(r.target_revision::text,''),
    'base', r.base::text, 'coefficient', r.coefficient::text, 'percent', coalesce(r.percent::text,''),
    'performanceRef', r.performance_ref, 'issue', r.issue, 'serviceMonths', r.service_months,
    'totalMonths', r.total_months, 'uncappedCents', r.uncapped_cents, 'suggestedCents', r.suggested_cents)) ||
   CASE WHEN r.has_posts THEN jsonb_build_object('posts',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'assignmentId', c1.assignment_id::text, 'recordNumber', c1.record_number, 'qualificationSource', coalesce(c1.qualification_source::text,
      ''),
    'censusSource', coalesce(c1.census_source::text,''), 'status', c1.status, 'departmentId', c1.department_id::text)) ||
   CASE WHEN c1.has_groups THEN jsonb_build_object('matchedGroups',(SELECT coalesce(jsonb_agg(c2.group_name ORDER BY c2.group_ordinal),
     '[]'::jsonb) FROM compensation.bonus_post_group c2
     WHERE (c2.instance_id, c2.line_id, c2.version, c2.post_ordinal)=(c1.instance_id, c1.line_id, c1.version, c1.post_ordinal)))
       WHEN c1.has_groups IS FALSE THEN jsonb_build_object('matchedGroups',NULL) ELSE '{}'::jsonb END) ORDER BY c1.post_ordinal),
       '[]'::jsonb) FROM compensation.bonus_qualifying_post c1
     WHERE (c1.instance_id, c1.line_id, c1.version)=(r.instance_id, r.line_id, r.version))) WHEN r.has_posts IS FALSE
       THEN jsonb_build_object('posts',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_service THEN jsonb_build_object('service',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'day', c1.service_day::text, 'assignmentId', c1.assignment_id::text, 'sourceVersion', c1.source_version::text)))
      ORDER BY c1.month_ordinal),'[]'::jsonb) FROM compensation.bonus_service_month c1
     WHERE (c1.instance_id, c1.line_id, c1.version)=(r.instance_id, r.line_id, r.version))) WHEN r.has_service IS FALSE
       THEN jsonb_build_object('service',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_roster_members(p_instance_id uuid, p_line_id uuid, p_version integer, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_qualifying_post (instance_id, line_id, version, post_ordinal, assignment_id, record_number,
   qualification_source, census_source, status, department_id, has_groups, groups_count)
 SELECT p_instance_id, p_line_id, p_version, e3.pos, (e3.doc#>>'{assignmentId}')::uuid, (e3.doc#>>'{recordNumber}')::integer,
   nullif((e3.doc#>>'{qualificationSource}'),'')::uuid, nullif((e3.doc#>>'{censusSource}'),'')::uuid, (e3.doc#>>'{status}'),
   (e3.doc#>>'{departmentId}')::uuid, CASE WHEN (e3.doc#>'{matchedGroups}') IS NULL THEN NULL
   WHEN jsonb_typeof((e3.doc#>'{matchedGroups}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((e3.doc#>'{matchedGroups}'),'null'::jsonb)),0)
 FROM jsonb_array_elements(nullif((doc#>'{posts}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
 INSERT INTO compensation.bonus_post_group (instance_id, line_id, version, post_ordinal, group_ordinal, group_name)
 SELECT p_instance_id, p_line_id, p_version, e3.pos, e4.pos, (e4.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{posts}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos)
 CROSS JOIN LATERAL jsonb_array_elements(nullif((e3.doc#>'{matchedGroups}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
 INSERT INTO compensation.bonus_service_month (instance_id, line_id, version, month_ordinal, service_day, assignment_id, source_version)
 SELECT p_instance_id, p_line_id, p_version, e3.pos, (e3.doc#>>'{day}')::date, (e3.doc#>>'{assignmentId}')::uuid,
   (e3.doc#>>'{sourceVersion}')::uuid
 FROM jsonb_array_elements(nullif((doc#>'{service}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.bonus_roster DISABLE TRIGGER immutable_fact;
UPDATE compensation.bonus_roster p SET (has_posts, posts_count, has_service, service_count, assignment_id, base_award_id, base_revision,
  plan_revision, scope_version, target_revision, base, coefficient, percent, performance_ref, issue, service_months, total_months,
  uncapped_cents, suggested_cents) = (SELECT * FROM compensation.bonus_roster_columns(p.basis));
ALTER TABLE compensation.bonus_roster ENABLE TRIGGER immutable_fact;
SELECT compensation.bonus_roster_members(p.instance_id, p.line_id, p.version, p.basis) FROM compensation.bonus_roster p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_roster p WHERE p.basis IS DISTINCT FROM compensation.bonus_roster_basis(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_roster.basis reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_roster DROP COLUMN basis;
ALTER TABLE compensation.bonus_roster ALTER posts_count SET NOT NULL, ALTER service_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.bonus_qualifying_post FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_qualifying_post_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.posts_count INTO STRICT expected FROM compensation.bonus_roster p WHERE (p.instance_id, p.line_id, p.version)=(NEW.instance_id,
    NEW.line_id, NEW.version);
  IF NEW.post_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.bonus_qualifying_post'; END IF;
 ELSIF NEW.posts_count<>(SELECT count(*) FROM compensation.bonus_qualifying_post c WHERE (c.instance_id, c.line_id,
   c.version)=(NEW.instance_id, NEW.line_id, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.bonus_qualifying_post';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.bonus_qualifying_post FOR EACH ROW EXECUTE FUNCTION compensation.bonus_qualifying_post_check_members();
CREATE CONSTRAINT TRIGGER complete_bonus_qualifying_post AFTER INSERT ON compensation.bonus_roster DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.bonus_qualifying_post_check_members();
GRANT SELECT,INSERT ON compensation.bonus_qualifying_post TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.bonus_post_group FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_post_group_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.groups_count INTO STRICT expected FROM compensation.bonus_qualifying_post p WHERE (p.instance_id, p.line_id, p.version,
    p.post_ordinal)=(NEW.instance_id, NEW.line_id, NEW.version, NEW.post_ordinal);
  IF NEW.group_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.bonus_post_group'; END IF;
 ELSIF NEW.groups_count<>(SELECT count(*) FROM compensation.bonus_post_group c WHERE (c.instance_id, c.line_id, c.version,
   c.post_ordinal)=(NEW.instance_id, NEW.line_id, NEW.version, NEW.post_ordinal)) THEN
  RAISE EXCEPTION 'incomplete compensation.bonus_post_group';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.bonus_post_group FOR EACH ROW EXECUTE FUNCTION compensation.bonus_post_group_check_members();
CREATE CONSTRAINT TRIGGER complete_bonus_post_group AFTER INSERT ON compensation.bonus_qualifying_post DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.bonus_post_group_check_members();
GRANT SELECT,INSERT ON compensation.bonus_post_group TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.bonus_service_month FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_service_month_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.service_count INTO STRICT expected FROM compensation.bonus_roster p WHERE (p.instance_id, p.line_id, p.version)=(NEW.instance_id,
    NEW.line_id, NEW.version);
  IF NEW.month_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.bonus_service_month'; END IF;
 ELSIF NEW.service_count<>(SELECT count(*) FROM compensation.bonus_service_month c WHERE (c.instance_id, c.line_id,
   c.version)=(NEW.instance_id, NEW.line_id, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.bonus_service_month';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.bonus_service_month FOR EACH ROW EXECUTE FUNCTION compensation.bonus_service_month_check_members();
CREATE CONSTRAINT TRIGGER complete_bonus_service_month AFTER INSERT ON compensation.bonus_roster DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.bonus_service_month_check_members();
GRANT SELECT,INSERT ON compensation.bonus_service_month TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_bonus_roster_basis(p_instance_id uuid, p_line_id uuid, p_version integer, p_operator_id uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_roster (
  instance_id, line_id, version, operator_id, has_posts, posts_count,
  has_service, service_count, assignment_id, base_award_id, base_revision, plan_revision,
  scope_version, target_revision, base, coefficient, percent, performance_ref,
  issue, service_months, total_months, uncapped_cents, suggested_cents)
 SELECT p_instance_id, p_line_id, p_version, p_operator_id, s.has_posts, s.posts_count,
  s.has_service, s.service_count, s.assignment_id, s.base_award_id, s.base_revision, s.plan_revision,
  s.scope_version, s.target_revision, s.base, s.coefficient, s.percent, s.performance_ref,
  s.issue, s.service_months, s.total_months, s.uncapped_cents, s.suggested_cents FROM compensation.bonus_roster_columns(doc) s;
 PERFORM compensation.bonus_roster_members(p_instance_id, p_line_id, p_version, doc);
END
$$;
-- +goose StatementEnd

-- compensation.bonus_grant.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_bonus_grant_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{revisionId}')::uuid, (doc#>>'{version}')::integer, (doc#>>'{withdrawn}')::boolean, (doc#>>'{cycleId}')::uuid,
   (doc#>>'{personId}')::uuid, (doc#>>'{rosterVersion}')::integer, (doc#>>'{componentId}')::uuid, (doc#>>'{name}'),
   (doc#>>'{amountCents}')::bigint;
 IF EXISTS(SELECT WHERE (doc#>'{cycleId}') IS NULL OR (doc#>'{cycleId}')='null'::jsonb OR (doc#>'{personId}') IS NULL
   OR (doc#>'{personId}')='null'::jsonb OR (doc#>'{rosterVersion}') IS NULL OR (doc#>'{rosterVersion}')='null'::jsonb
   OR (doc#>'{componentId}') IS NULL OR (doc#>'{componentId}')='null'::jsonb OR (doc#>'{name}') IS NULL OR (doc#>'{name}')='null'::jsonb
   OR (doc#>'{amountCents}') IS NULL OR (doc#>'{amountCents}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_grant WHERE NOT pg_temp.valid_bonus_grant_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_bonus_grant_fact(jsonb);

ALTER TABLE compensation.bonus_grant
 ADD COLUMN revision_id uuid, ADD COLUMN grant_version integer, ADD COLUMN withdrawn boolean,
 ADD COLUMN cycle_id uuid, ADD COLUMN person_id uuid, ADD COLUMN roster_version integer,
 ADD COLUMN component_id uuid, ADD COLUMN name text, ADD COLUMN amount_cents bigint;


-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_grant_columns(doc jsonb) RETURNS TABLE(
 revision_id uuid, grant_version integer, withdrawn boolean, cycle_id uuid,
 person_id uuid, roster_version integer, component_id uuid, name text,
 amount_cents bigint)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{revisionId}')::uuid, (doc#>>'{version}')::integer, (doc#>>'{withdrawn}')::boolean,
  (doc#>>'{cycleId}')::uuid, (doc#>>'{personId}')::uuid, (doc#>>'{rosterVersion}')::integer,
  (doc#>>'{componentId}')::uuid, (doc#>>'{name}'), (doc#>>'{amountCents}')::bigint
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_original_grant(r compensation.bonus_grant) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'grantId', r.id::text, 'lineId', r.line_id::text, 'revisionId', r.revision_id::text,
    'version', r.grant_version, 'withdrawn', r.withdrawn, 'cycleId', r.cycle_id::text,
    'personId', r.person_id::text, 'rosterVersion', r.roster_version, 'assignmentId', r.assignment_id::text,
    'effectiveDate', r.effective_date::text, 'componentId', r.component_id::text, 'name', r.name,
    'amountCents', r.amount_cents)))
$$;
-- +goose StatementEnd


ALTER TABLE compensation.bonus_grant DISABLE TRIGGER immutable_fact;
UPDATE compensation.bonus_grant p SET (revision_id, grant_version, withdrawn, cycle_id, person_id, roster_version, component_id, name,
  amount_cents) = (SELECT * FROM compensation.bonus_grant_columns(p.fact));
ALTER TABLE compensation.bonus_grant ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_grant p WHERE p.fact IS DISTINCT FROM compensation.bonus_original_grant(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_grant DROP COLUMN fact;
ALTER TABLE compensation.bonus_grant ALTER cycle_id SET NOT NULL, ALTER person_id SET NOT NULL, ALTER roster_version SET NOT NULL,
  ALTER component_id SET NOT NULL, ALTER name SET NOT NULL, ALTER amount_cents SET NOT NULL;


-- +goose StatementBegin
CREATE FUNCTION compensation.insert_bonus_original_grant(p_instance_id uuid, p_id uuid, p_line_id uuid, p_allocation_version integer,
  p_assignment_id uuid, p_effective_date date, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_grant (
  instance_id, id, line_id, allocation_version, assignment_id, effective_date,
  revision_id, grant_version, withdrawn, cycle_id, person_id, roster_version,
  component_id, name, amount_cents)
 SELECT p_instance_id, p_id, p_line_id, p_allocation_version, p_assignment_id, p_effective_date,
  s.revision_id, s.grant_version, s.withdrawn, s.cycle_id, s.person_id, s.roster_version,
  s.component_id, s.name, s.amount_cents FROM compensation.bonus_grant_columns(doc) s;
END
$$;
-- +goose StatementEnd

-- compensation.bonus_grant_revision.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_bonus_grant_revision_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{withdrawn}')::boolean, (doc#>>'{cycleId}')::uuid, (doc#>>'{personId}')::uuid, (doc#>>'{rosterVersion}')::integer,
   (doc#>>'{assignmentId}')::uuid, (doc#>>'{effectiveDate}')::date, (doc#>>'{componentId}')::uuid, (doc#>>'{name}'),
   (doc#>>'{amountCents}')::bigint;
 IF EXISTS(SELECT WHERE (doc#>'{cycleId}') IS NULL OR (doc#>'{cycleId}')='null'::jsonb OR (doc#>'{personId}') IS NULL
   OR (doc#>'{personId}')='null'::jsonb OR (doc#>'{rosterVersion}') IS NULL OR (doc#>'{rosterVersion}')='null'::jsonb
   OR (doc#>'{assignmentId}') IS NULL OR (doc#>'{assignmentId}')='null'::jsonb OR (doc#>'{effectiveDate}') IS NULL
   OR (doc#>'{effectiveDate}')='null'::jsonb OR (doc#>'{componentId}') IS NULL OR (doc#>'{componentId}')='null'::jsonb
   OR (doc#>'{name}') IS NULL OR (doc#>'{name}')='null'::jsonb OR (doc#>'{amountCents}') IS NULL OR (doc#>'{amountCents}')='null'::jsonb)
   THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_grant_revision WHERE NOT pg_temp.valid_bonus_grant_revision_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant_revision.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_bonus_grant_revision_fact(jsonb);

ALTER TABLE compensation.bonus_grant_revision
 ADD COLUMN withdrawn boolean, ADD COLUMN cycle_id uuid, ADD COLUMN person_id uuid,
 ADD COLUMN roster_version integer, ADD COLUMN assignment_id uuid, ADD COLUMN effective_date date,
 ADD COLUMN component_id uuid, ADD COLUMN name text, ADD COLUMN amount_cents bigint;


-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_grant_revision_columns(doc jsonb) RETURNS TABLE(
 withdrawn boolean, cycle_id uuid, person_id uuid, roster_version integer,
 assignment_id uuid, effective_date date, component_id uuid, name text,
 amount_cents bigint)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{withdrawn}')::boolean, (doc#>>'{cycleId}')::uuid, (doc#>>'{personId}')::uuid,
  (doc#>>'{rosterVersion}')::integer, (doc#>>'{assignmentId}')::uuid, (doc#>>'{effectiveDate}')::date,
  (doc#>>'{componentId}')::uuid, (doc#>>'{name}'), (doc#>>'{amountCents}')::bigint
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_revised_grant(r compensation.bonus_grant_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'grantId', r.grant_id::text, 'lineId', r.line_id::text, 'revisionId', r.id::text,
    'version', r.version, 'withdrawn', r.withdrawn, 'cycleId', r.cycle_id::text,
    'personId', r.person_id::text, 'rosterVersion', r.roster_version, 'assignmentId', r.assignment_id::text,
    'effectiveDate', r.effective_date::text, 'componentId', r.component_id::text, 'name', r.name,
    'amountCents', r.amount_cents)))
$$;
-- +goose StatementEnd


ALTER TABLE compensation.bonus_grant_revision DISABLE TRIGGER immutable_fact;
UPDATE compensation.bonus_grant_revision p SET (withdrawn, cycle_id, person_id, roster_version, assignment_id, effective_date, component_id,
  name, amount_cents) = (SELECT * FROM compensation.bonus_grant_revision_columns(p.fact));
ALTER TABLE compensation.bonus_grant_revision ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_grant_revision p WHERE p.fact IS DISTINCT FROM compensation.bonus_revised_grant(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant_revision.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_grant_revision DROP COLUMN fact;
ALTER TABLE compensation.bonus_grant_revision ALTER cycle_id SET NOT NULL, ALTER person_id SET NOT NULL, ALTER roster_version SET NOT NULL,
  ALTER assignment_id SET NOT NULL, ALTER effective_date SET NOT NULL, ALTER component_id SET NOT NULL, ALTER name SET NOT NULL,
  ALTER amount_cents SET NOT NULL;


-- +goose StatementBegin
CREATE FUNCTION compensation.insert_bonus_revised_grant(p_instance_id uuid, p_grant_id uuid, p_id uuid, p_version integer, p_line_id uuid,
  p_allocation_version integer, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_grant_revision (
  instance_id, grant_id, id, version, line_id, allocation_version,
  withdrawn, cycle_id, person_id, roster_version, assignment_id, effective_date,
  component_id, name, amount_cents)
 SELECT p_instance_id, p_grant_id, p_id, p_version, p_line_id, p_allocation_version,
  s.withdrawn, s.cycle_id, s.person_id, s.roster_version, s.assignment_id, s.effective_date,
  s.component_id, s.name, s.amount_cents FROM compensation.bonus_grant_revision_columns(doc) s;
END
$$;
-- +goose StatementEnd

-- compensation.bonus_receipt.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_bonus_receipt_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{cycleId}')::uuid, (doc#>>'{action}'), (doc#>>'{lineId}')::uuid, (doc#>>'{grantId}')::uuid, (doc#>>'{revisionId}')::uuid,
   (doc#>>'{rosterVersion}')::integer;
 IF EXISTS(SELECT WHERE (doc#>'{cycleId}') IS NULL OR (doc#>'{cycleId}')='null'::jsonb OR (doc#>'{action}') IS NULL
   OR (doc#>'{action}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_receipt WHERE NOT pg_temp.valid_bonus_receipt_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_receipt.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_bonus_receipt_fact(jsonb);

ALTER TABLE compensation.bonus_receipt
 ADD COLUMN cycle_id uuid, ADD COLUMN action text, ADD COLUMN line_id uuid,
 ADD COLUMN grant_id uuid, ADD COLUMN revision_id uuid, ADD COLUMN roster_version integer;


-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_receipt_columns(doc jsonb) RETURNS TABLE(
 cycle_id uuid, action text, line_id uuid, grant_id uuid,
 revision_id uuid, roster_version integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{cycleId}')::uuid, (doc#>>'{action}'), (doc#>>'{lineId}')::uuid,
  (doc#>>'{grantId}')::uuid, (doc#>>'{revisionId}')::uuid, (doc#>>'{rosterVersion}')::integer
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_command_result(r compensation.bonus_receipt) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'cycleId', r.cycle_id::text, 'action', r.action, 'lineId', r.line_id::text,
    'grantId', r.grant_id::text, 'revisionId', r.revision_id::text, 'rosterVersion', r.roster_version)))
$$;
-- +goose StatementEnd


ALTER TABLE compensation.bonus_receipt DISABLE TRIGGER immutable_fact;
UPDATE compensation.bonus_receipt p SET (cycle_id, action, line_id, grant_id, revision_id, roster_version) = (SELECT *
  FROM compensation.bonus_receipt_columns(p.fact));
ALTER TABLE compensation.bonus_receipt ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_receipt p WHERE p.fact IS DISTINCT FROM compensation.bonus_command_result(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_receipt.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_receipt DROP COLUMN fact;
ALTER TABLE compensation.bonus_receipt ALTER cycle_id SET NOT NULL, ALTER action SET NOT NULL;


-- +goose StatementBegin
CREATE FUNCTION compensation.insert_bonus_command_result(p_instance_id uuid, p_subject_id uuid, p_request_id uuid, p_digest bytea,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.bonus_receipt (
  instance_id, subject_id, request_id, digest, cycle_id, action,
  line_id, grant_id, revision_id, roster_version)
 SELECT p_instance_id, p_subject_id, p_request_id, p_digest, s.cycle_id, s.action,
  s.line_id, s.grant_id, s.revision_id, s.roster_version FROM compensation.bonus_receipt_columns(doc) s;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.bonus_grant g
 WHERE NOT EXISTS (SELECT FROM compensation.bonus_line l JOIN compensation.bonus_roster r
   ON (r.instance_id,r.line_id)=(l.instance_id,l.id)
   WHERE (l.instance_id,l.id,l.cycle_id,r.version)=(g.instance_id,g.line_id,g.cycle_id,g.roster_version));
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant.fact unmatched roster or cycle (rows): %',n; END IF;
 SELECT count(*) INTO n FROM compensation.bonus_grant_revision g
 WHERE NOT EXISTS (SELECT FROM compensation.bonus_line l JOIN compensation.bonus_roster r
   ON (r.instance_id,r.line_id)=(l.instance_id,l.id)
   WHERE (l.instance_id,l.id,l.cycle_id,r.version)=(g.instance_id,g.line_id,g.cycle_id,g.roster_version));
 IF n>0 THEN RAISE EXCEPTION 'compensation.bonus_grant_revision.fact unmatched roster or cycle (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.bonus_grant ADD FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle(instance_id,id),
 ADD FOREIGN KEY(instance_id,line_id,roster_version) REFERENCES compensation.bonus_roster(instance_id,line_id,version);
ALTER TABLE compensation.bonus_grant_revision ADD FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle(instance_id,id),
 ADD FOREIGN KEY(instance_id,line_id,roster_version) REFERENCES compensation.bonus_roster(instance_id,line_id,version);
CREATE INDEX qualifying_post_department ON compensation.bonus_qualifying_post(instance_id,department_id,line_id);
CREATE INDEX bonus_grant_assignment ON compensation.bonus_grant_revision(instance_id,assignment_id,grant_id,version);
-- +goose Down
SELECT 1/0;
