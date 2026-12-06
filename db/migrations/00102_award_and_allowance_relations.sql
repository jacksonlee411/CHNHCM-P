-- +goose Up
LOCK TABLE compensation.award_revision, compensation.award_delivery, compensation.allowance_revision, compensation.allowance_outbox,
  compensation.award_comparison IN ACCESS EXCLUSIVE MODE;
-- compensation.award_revision.adoption
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_award_revision_adoption(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{fullTimeAmount}')::numeric, (doc#>>'{fullTimeFactor}')::numeric, (doc#>>'{currency}'), (doc#>>'{frequency}'),
   (doc#>>'{unit}'), (doc#>>'{precision}')::smallint, (doc#>>'{businessAt}')::date, (doc#>>'{originalBand}')::decimal, CASE
   WHEN (doc#>'{term}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{term}'))='null' THEN false ELSE true END,
   nullif((doc#>>'{term,personId}'),'')::uuid, nullif((doc#>>'{term,assignmentId}'),'')::uuid, nullif((doc#>>'{term,employmentId}'),
   '')::uuid, nullif((doc#>>'{term,employerId}'),'')::uuid, nullif((doc#>>'{term,assignmentSource}'),'')::uuid,
   nullif((doc#>>'{term,departmentId}'),'')::uuid, nullif((doc#>>'{term,jobId}'),'')::uuid, (doc#>>'{term,familyId}')::uuid,
   (doc#>>'{term,jobSource}')::uuid, (doc#>>'{term,jobRevision}')::uuid, (doc#>>'{term,gradeId}')::uuid, (doc#>>'{term,jobRecord}')::uuid,
   (doc#>>'{term,gradeSource}')::uuid, (doc#>>'{term,gradeAdoption}')::uuid, (doc#>>'{term,gradeName}'), (doc#>>'{term,segmentFrom}')::date,
   (doc#>>'{term,segmentUntil}')::date, (doc#>>'{term,from}')::date, (doc#>>'{term,until}')::date, (doc#>>'{term,active}')::boolean, CASE
   WHEN (doc#>'{basis}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{basis}'))='null' THEN false ELSE true END, (doc#>>'{basis,currency}'),
   (doc#>>'{basis,frequency}'), (doc#>>'{basis,unit}'), (doc#>>'{basis,planName}'), (doc#>>'{basis,planCode}'),
   (doc#>>'{basis,componentName}'), (doc#>>'{basis,grade}'), (doc#>>'{basis,token}'), (doc#>>'{basis,fixed}')::numeric,
   (doc#>>'{basis,minimum}')::numeric, (doc#>>'{basis,guidance}')::numeric, (doc#>>'{basis,maximum}')::numeric,
   (doc#>>'{basis,planId}')::uuid, (doc#>>'{basis,planSource}')::uuid, (doc#>>'{basis,planRecord}')::uuid,
   (doc#>>'{basis,planRevision}')::uuid, (doc#>>'{basis,scopeVersion}')::uuid, (doc#>>'{basis,componentId}')::uuid,
   (doc#>>'{basis,rateId}')::uuid, (doc#>>'{basis,rateSource}')::uuid, (doc#>>'{basis,rateRecord}')::uuid,
   (doc#>>'{basis,rateRevision}')::uuid, (doc#>>'{basis,recommendationRank}')::integer, CASE WHEN (doc#>'{basis,targets}') IS NULL
   THEN NULL WHEN jsonb_typeof((doc#>'{basis,targets}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{basis,targets}'),'null'::jsonb)),0), CASE WHEN (doc#>'{basis,allowances}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{basis,allowances}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{basis,allowances}'),'null'::jsonb)),0), CASE WHEN (doc#>'{sources}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{sources}'))='null' THEN false ELSE true END, CASE WHEN (doc#>'{sources,grade}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{sources,grade}'))='null' THEN false ELSE true END, (doc#>>'{sources,grade,open}')::boolean,
   (doc#>>'{sources,grade,businessAt}')::date, (doc#>>'{sources,grade,sourceVersion}')::uuid, (doc#>>'{sources,grade,recordId}')::uuid,
   (doc#>>'{sources,grade,revision}')::uuid, CASE WHEN (doc#>'{sources,jobFamily}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{sources,jobFamily}'))='null' THEN false ELSE true END, (doc#>>'{sources,jobFamily,open}')::boolean,
   (doc#>>'{sources,jobFamily,businessAt}')::date, (doc#>>'{sources,jobFamily,sourceVersion}')::uuid,
   (doc#>>'{sources,jobFamily,recordId}')::uuid, (doc#>>'{sources,jobFamily,revision}')::uuid, CASE
   WHEN (doc#>'{sources,legalEntity}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{sources,legalEntity}'))='null' THEN false ELSE true END,
   (doc#>>'{sources,legalEntity,open}')::boolean, (doc#>>'{sources,legalEntity,businessAt}')::date,
   (doc#>>'{sources,legalEntity,sourceVersion}')::uuid, (doc#>>'{sources,legalEntity,recordId}')::uuid,
   (doc#>>'{sources,legalEntity,revision}')::uuid;
 PERFORM (t00.value#>>'{name}'), (t00.value#>>'{percentage}')::numeric, (t00.value#>>'{amount}')::numeric
   FROM jsonb_array_elements(nullif((doc#>'{basis,targets}'),'null'::jsonb)) AS t00(value);
 PERFORM (t01.value#>>'{name}'), (t01.value#>>'{amount}')::numeric FROM jsonb_array_elements(nullif((doc#>'{basis,allowances}'),
   'null'::jsonb)) AS t01(value);
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{basis,targets}'),'null'::jsonb)) AS v00(value)
   WHERE (v00.value#>'{name}') IS NULL OR (v00.value#>'{name}')='null'::jsonb OR (v00.value#>'{percentage}') IS NULL
   OR (v00.value#>'{percentage}')='null'::jsonb OR (v00.value#>'{amount}') IS NULL OR (v00.value#>'{amount}')='null'::jsonb)
   THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{basis,allowances}'),'null'::jsonb)) AS v01(value)
   WHERE (v01.value#>'{name}') IS NULL OR (v01.value#>'{name}')='null'::jsonb OR (v01.value#>'{amount}') IS NULL
   OR (v01.value#>'{amount}')='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_revision WHERE NOT pg_temp.valid_award_revision_adoption(adoption);
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_revision.adoption unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_award_revision_adoption(jsonb);

ALTER TABLE compensation.award_revision
 ADD COLUMN full_time_amount numeric, ADD COLUMN full_time_factor numeric, ADD COLUMN currency text,
 ADD COLUMN frequency text, ADD COLUMN unit text, ADD COLUMN places smallint,
 ADD COLUMN business_at date, ADD COLUMN original_band decimal, ADD COLUMN has_term boolean,
 ADD COLUMN term_person_id uuid, ADD COLUMN term_assignment_id uuid, ADD COLUMN term_employment_id uuid,
 ADD COLUMN term_employer_id uuid, ADD COLUMN term_assignment_source uuid, ADD COLUMN term_department_id uuid,
 ADD COLUMN term_job_id uuid, ADD COLUMN term_family_id uuid, ADD COLUMN term_job_source uuid,
 ADD COLUMN term_job_revision uuid, ADD COLUMN term_grade_id uuid, ADD COLUMN term_job_record uuid,
 ADD COLUMN term_grade_source uuid, ADD COLUMN term_grade_adoption uuid, ADD COLUMN term_grade_name text,
 ADD COLUMN term_segment_from date, ADD COLUMN term_segment_until date, ADD COLUMN term_from date,
 ADD COLUMN term_until date, ADD COLUMN term_active boolean, ADD COLUMN has_basis boolean,
 ADD COLUMN basis_currency text, ADD COLUMN basis_frequency text, ADD COLUMN basis_unit text,
 ADD COLUMN basis_plan_name text, ADD COLUMN basis_plan_code text, ADD COLUMN basis_component_name text,
 ADD COLUMN basis_grade text, ADD COLUMN basis_token text, ADD COLUMN basis_fixed numeric,
 ADD COLUMN basis_minimum numeric, ADD COLUMN basis_guidance numeric, ADD COLUMN basis_maximum numeric,
 ADD COLUMN basis_plan_id uuid, ADD COLUMN basis_plan_source uuid, ADD COLUMN basis_plan_record uuid,
 ADD COLUMN basis_plan_revision uuid, ADD COLUMN basis_scope_version uuid, ADD COLUMN basis_component_id uuid,
 ADD COLUMN basis_rate_id uuid, ADD COLUMN basis_rate_source uuid, ADD COLUMN basis_rate_record uuid,
 ADD COLUMN basis_rate_revision uuid, ADD COLUMN recommendation_rank integer, ADD COLUMN has_targets boolean,
 ADD COLUMN targets_count integer, ADD COLUMN has_allowances boolean, ADD COLUMN allowances_count integer,
 ADD COLUMN has_sources boolean, ADD COLUMN has_grade_reference boolean, ADD COLUMN grade_open boolean,
 ADD COLUMN grade_business_at date, ADD COLUMN grade_source_version uuid, ADD COLUMN grade_record_id uuid,
 ADD COLUMN grade_revision uuid, ADD COLUMN has_family_reference boolean, ADD COLUMN family_open boolean,
 ADD COLUMN family_business_at date, ADD COLUMN family_source_version uuid, ADD COLUMN family_record_id uuid,
 ADD COLUMN family_revision uuid, ADD COLUMN has_entity_reference boolean, ADD COLUMN entity_open boolean,
 ADD COLUMN entity_business_at date, ADD COLUMN entity_source_version uuid, ADD COLUMN entity_record_id uuid,
 ADD COLUMN entity_revision uuid;

CREATE TABLE compensation.award_adopted_target (
 instance_id uuid NOT NULL, award_id uuid NOT NULL, revision uuid NOT NULL,
 target_ordinal bigint NOT NULL, name text NOT NULL, percentage numeric NOT NULL,
 amount numeric NOT NULL, PRIMARY KEY(instance_id, award_id, revision, target_ordinal), FOREIGN KEY(instance_id, award_id, revision)
   REFERENCES compensation.award_revision(instance_id, award_id, revision),
 CHECK(target_ordinal>0)
);
CREATE TABLE compensation.award_adopted_allowance (
 instance_id uuid NOT NULL, award_id uuid NOT NULL, revision uuid NOT NULL,
 allowance_ordinal bigint NOT NULL, name text NOT NULL, amount numeric NOT NULL,
 PRIMARY KEY(instance_id, award_id, revision, allowance_ordinal), FOREIGN KEY(instance_id, award_id, revision)
   REFERENCES compensation.award_revision(instance_id, award_id, revision), CHECK(allowance_ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.award_revision_columns(doc jsonb) RETURNS TABLE(
 full_time_amount numeric, full_time_factor numeric, currency text, frequency text,
 unit text, places smallint, business_at date, original_band decimal,
 has_term boolean, term_person_id uuid, term_assignment_id uuid, term_employment_id uuid,
 term_employer_id uuid, term_assignment_source uuid, term_department_id uuid, term_job_id uuid,
 term_family_id uuid, term_job_source uuid, term_job_revision uuid, term_grade_id uuid,
 term_job_record uuid, term_grade_source uuid, term_grade_adoption uuid, term_grade_name text,
 term_segment_from date, term_segment_until date, term_from date, term_until date,
 term_active boolean, has_basis boolean, basis_currency text, basis_frequency text,
 basis_unit text, basis_plan_name text, basis_plan_code text, basis_component_name text,
 basis_grade text, basis_token text, basis_fixed numeric, basis_minimum numeric,
 basis_guidance numeric, basis_maximum numeric, basis_plan_id uuid, basis_plan_source uuid,
 basis_plan_record uuid, basis_plan_revision uuid, basis_scope_version uuid, basis_component_id uuid,
 basis_rate_id uuid, basis_rate_source uuid, basis_rate_record uuid, basis_rate_revision uuid,
 recommendation_rank integer, has_targets boolean, targets_count integer, has_allowances boolean,
 allowances_count integer, has_sources boolean, has_grade_reference boolean, grade_open boolean,
 grade_business_at date, grade_source_version uuid, grade_record_id uuid, grade_revision uuid,
 has_family_reference boolean, family_open boolean, family_business_at date, family_source_version uuid,
 family_record_id uuid, family_revision uuid, has_entity_reference boolean, entity_open boolean,
 entity_business_at date, entity_source_version uuid, entity_record_id uuid, entity_revision uuid)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{fullTimeAmount}')::numeric, (doc#>>'{fullTimeFactor}')::numeric, (doc#>>'{currency}'),
  (doc#>>'{frequency}'), (doc#>>'{unit}'), (doc#>>'{precision}')::smallint,
  (doc#>>'{businessAt}')::date, (doc#>>'{originalBand}')::decimal, CASE WHEN (doc#>'{term}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{term}'))='null' THEN false ELSE true END,
  nullif((doc#>>'{term,personId}'),'')::uuid, nullif((doc#>>'{term,assignmentId}'),'')::uuid, nullif((doc#>>'{term,employmentId}'),
    '')::uuid,
  nullif((doc#>>'{term,employerId}'),'')::uuid, nullif((doc#>>'{term,assignmentSource}'),'')::uuid, nullif((doc#>>'{term,departmentId}'),
    '')::uuid,
  nullif((doc#>>'{term,jobId}'),'')::uuid, (doc#>>'{term,familyId}')::uuid, (doc#>>'{term,jobSource}')::uuid,
  (doc#>>'{term,jobRevision}')::uuid, (doc#>>'{term,gradeId}')::uuid, (doc#>>'{term,jobRecord}')::uuid,
  (doc#>>'{term,gradeSource}')::uuid, (doc#>>'{term,gradeAdoption}')::uuid, (doc#>>'{term,gradeName}'),
  (doc#>>'{term,segmentFrom}')::date, (doc#>>'{term,segmentUntil}')::date, (doc#>>'{term,from}')::date,
  (doc#>>'{term,until}')::date, (doc#>>'{term,active}')::boolean, CASE WHEN (doc#>'{basis}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{basis}'))='null' THEN false ELSE true END,
  (doc#>>'{basis,currency}'), (doc#>>'{basis,frequency}'), (doc#>>'{basis,unit}'),
  (doc#>>'{basis,planName}'), (doc#>>'{basis,planCode}'), (doc#>>'{basis,componentName}'),
  (doc#>>'{basis,grade}'), (doc#>>'{basis,token}'), (doc#>>'{basis,fixed}')::numeric,
  (doc#>>'{basis,minimum}')::numeric, (doc#>>'{basis,guidance}')::numeric, (doc#>>'{basis,maximum}')::numeric,
  (doc#>>'{basis,planId}')::uuid, (doc#>>'{basis,planSource}')::uuid, (doc#>>'{basis,planRecord}')::uuid,
  (doc#>>'{basis,planRevision}')::uuid, (doc#>>'{basis,scopeVersion}')::uuid, (doc#>>'{basis,componentId}')::uuid,
  (doc#>>'{basis,rateId}')::uuid, (doc#>>'{basis,rateSource}')::uuid, (doc#>>'{basis,rateRecord}')::uuid,
  (doc#>>'{basis,rateRevision}')::uuid, (doc#>>'{basis,recommendationRank}')::integer, CASE WHEN (doc#>'{basis,targets}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{basis,targets}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{basis,targets}'),'null'::jsonb)),0), CASE WHEN (doc#>'{basis,allowances}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{basis,allowances}'))='null' THEN false ELSE true END,
    coalesce(jsonb_array_length(nullif((doc#>'{basis,allowances}'),'null'::jsonb)),0),
  CASE WHEN (doc#>'{sources}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{sources}'))='null' THEN false ELSE true END, CASE
    WHEN (doc#>'{sources,grade}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{sources,grade}'))='null' THEN false ELSE true END,
    (doc#>>'{sources,grade,open}')::boolean,
  (doc#>>'{sources,grade,businessAt}')::date, (doc#>>'{sources,grade,sourceVersion}')::uuid, (doc#>>'{sources,grade,recordId}')::uuid,
  (doc#>>'{sources,grade,revision}')::uuid, CASE WHEN (doc#>'{sources,jobFamily}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{sources,jobFamily}'))='null' THEN false ELSE true END, (doc#>>'{sources,jobFamily,open}')::boolean,
  (doc#>>'{sources,jobFamily,businessAt}')::date, (doc#>>'{sources,jobFamily,sourceVersion}')::uuid,
    (doc#>>'{sources,jobFamily,recordId}')::uuid,
  (doc#>>'{sources,jobFamily,revision}')::uuid, CASE WHEN (doc#>'{sources,legalEntity}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{sources,legalEntity}'))='null' THEN false ELSE true END, (doc#>>'{sources,legalEntity,open}')::boolean,
  (doc#>>'{sources,legalEntity,businessAt}')::date, (doc#>>'{sources,legalEntity,sourceVersion}')::uuid,
    (doc#>>'{sources,legalEntity,recordId}')::uuid,
  (doc#>>'{sources,legalEntity,revision}')::uuid
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.award_adoption(r compensation.award_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'fullTimeAmount', r.full_time_amount::text, 'fullTimeFactor', r.full_time_factor::text, 'currency', r.currency,
    'frequency', r.frequency, 'unit', r.unit, 'precision', r.places,
    'businessAt', r.business_at::text, 'originalBand', r.original_band)) ||
   CASE WHEN r.has_term THEN jsonb_build_object('term',CASE WHEN r.has_term THEN (jsonb_strip_nulls(jsonb_build_object(
    'personId', coalesce(r.term_person_id::text,''), 'assignmentId', coalesce(r.term_assignment_id::text,''), 'employmentId',
      coalesce(r.term_employment_id::text,''),
    'employerId', coalesce(r.term_employer_id::text,''), 'assignmentSource', coalesce(r.term_assignment_source::text,''), 'departmentId',
      coalesce(r.term_department_id::text,''),
    'jobId', coalesce(r.term_job_id::text,''), 'familyId', r.term_family_id::text, 'jobSource', r.term_job_source::text,
    'jobRevision', r.term_job_revision::text, 'gradeId', r.term_grade_id::text, 'jobRecord', r.term_job_record::text,
    'gradeSource', r.term_grade_source::text, 'gradeAdoption', r.term_grade_adoption::text, 'gradeName', r.term_grade_name,
    'segmentFrom', r.term_segment_from::text, 'segmentUntil', r.term_segment_until::text, 'from', r.term_from::text,
    'until', r.term_until::text, 'active', r.term_active))) WHEN r.has_term IS FALSE THEN 'null'::jsonb END) WHEN r.has_term IS FALSE
      THEN jsonb_build_object('term',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_basis THEN jsonb_build_object('basis',CASE WHEN r.has_basis THEN (jsonb_strip_nulls(jsonb_build_object(
    'currency', r.basis_currency, 'frequency', r.basis_frequency, 'unit', r.basis_unit,
    'planName', r.basis_plan_name, 'planCode', r.basis_plan_code, 'componentName', r.basis_component_name,
    'grade', r.basis_grade, 'token', r.basis_token, 'fixed', r.basis_fixed::text,
    'minimum', r.basis_minimum::text, 'guidance', r.basis_guidance::text, 'maximum', r.basis_maximum::text,
    'planId', r.basis_plan_id::text, 'planSource', r.basis_plan_source::text, 'planRecord', r.basis_plan_record::text,
    'planRevision', r.basis_plan_revision::text, 'scopeVersion', r.basis_scope_version::text, 'componentId', r.basis_component_id::text,
    'rateId', r.basis_rate_id::text, 'rateSource', r.basis_rate_source::text, 'rateRecord', r.basis_rate_record::text,
    'rateRevision', r.basis_rate_revision::text, 'recommendationRank', r.recommendation_rank)) ||
   CASE WHEN r.has_targets THEN jsonb_build_object('targets',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'name', c1.name, 'percentage', c1.percentage::text, 'amount', c1.amount::text))) ORDER BY c1.target_ordinal),'[]'::jsonb)
      FROM compensation.award_adopted_target c1
     WHERE (c1.instance_id, c1.award_id, c1.revision)=(r.instance_id, r.award_id, r.revision))) WHEN r.has_targets IS FALSE
       THEN jsonb_build_object('targets',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_allowances THEN jsonb_build_object('allowances',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'name', c1.name, 'amount', c1.amount::text))) ORDER BY c1.allowance_ordinal),'[]'::jsonb) FROM compensation.award_adopted_allowance c1
     WHERE (c1.instance_id, c1.award_id, c1.revision)=(r.instance_id, r.award_id, r.revision))) WHEN r.has_allowances IS FALSE
       THEN jsonb_build_object('allowances',NULL) ELSE '{}'::jsonb END) WHEN r.has_basis IS FALSE THEN 'null'::jsonb END)
       WHEN r.has_basis IS FALSE THEN jsonb_build_object('basis',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_sources THEN jsonb_build_object('sources',CASE WHEN r.has_sources THEN (CASE WHEN r.has_grade_reference
     THEN jsonb_build_object('grade',CASE WHEN r.has_grade_reference THEN (jsonb_strip_nulls(jsonb_build_object(
    'open', r.grade_open, 'businessAt', r.grade_business_at::text, 'sourceVersion', r.grade_source_version::text,
    'recordId', r.grade_record_id::text, 'revision', r.grade_revision::text))) WHEN r.has_grade_reference IS FALSE THEN 'null'::jsonb END)
      WHEN r.has_grade_reference IS FALSE THEN jsonb_build_object('grade',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_family_reference THEN jsonb_build_object('jobFamily',CASE WHEN r.has_family_reference
     THEN (jsonb_strip_nulls(jsonb_build_object(
    'open', r.family_open, 'businessAt', r.family_business_at::text, 'sourceVersion', r.family_source_version::text,
    'recordId', r.family_record_id::text, 'revision', r.family_revision::text))) WHEN r.has_family_reference IS FALSE
      THEN 'null'::jsonb END) WHEN r.has_family_reference IS FALSE THEN jsonb_build_object('jobFamily',NULL) ELSE '{}'::jsonb END ||
   CASE WHEN r.has_entity_reference THEN jsonb_build_object('legalEntity',CASE WHEN r.has_entity_reference
     THEN (jsonb_strip_nulls(jsonb_build_object(
    'open', r.entity_open, 'businessAt', r.entity_business_at::text, 'sourceVersion', r.entity_source_version::text,
    'recordId', r.entity_record_id::text, 'revision', r.entity_revision::text))) WHEN r.has_entity_reference IS FALSE
      THEN 'null'::jsonb END) WHEN r.has_entity_reference IS FALSE THEN jsonb_build_object('legalEntity',NULL) ELSE '{}'::jsonb END)
      WHEN r.has_sources IS FALSE THEN 'null'::jsonb END) WHEN r.has_sources IS FALSE THEN jsonb_build_object('sources',NULL)
      ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.award_revision_members(p_instance_id uuid, p_award_id uuid, p_revision uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.award_adopted_target (instance_id, award_id, revision, target_ordinal, name, percentage, amount)
 SELECT p_instance_id, p_award_id, p_revision, e3.pos, (e3.doc#>>'{name}'), (e3.doc#>>'{percentage}')::numeric,
   (e3.doc#>>'{amount}')::numeric
 FROM jsonb_array_elements(nullif((doc#>'{basis,targets}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
 INSERT INTO compensation.award_adopted_allowance (instance_id, award_id, revision, allowance_ordinal, name, amount)
 SELECT p_instance_id, p_award_id, p_revision, e3.pos, (e3.doc#>>'{name}'), (e3.doc#>>'{amount}')::numeric
 FROM jsonb_array_elements(nullif((doc#>'{basis,allowances}'),'null'::jsonb)) WITH ORDINALITY AS e3(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.award_revision DISABLE TRIGGER immutable_revision;
UPDATE compensation.award_revision p SET (full_time_amount, full_time_factor, currency, frequency, unit, places, business_at, original_band,
  has_term, term_person_id, term_assignment_id, term_employment_id, term_employer_id, term_assignment_source, term_department_id,
  term_job_id, term_family_id, term_job_source, term_job_revision, term_grade_id, term_job_record, term_grade_source, term_grade_adoption,
  term_grade_name, term_segment_from, term_segment_until, term_from, term_until, term_active, has_basis, basis_currency, basis_frequency,
  basis_unit, basis_plan_name, basis_plan_code, basis_component_name, basis_grade, basis_token, basis_fixed, basis_minimum, basis_guidance,
  basis_maximum, basis_plan_id, basis_plan_source, basis_plan_record, basis_plan_revision, basis_scope_version, basis_component_id,
  basis_rate_id, basis_rate_source, basis_rate_record, basis_rate_revision, recommendation_rank, has_targets, targets_count, has_allowances,
  allowances_count, has_sources, has_grade_reference, grade_open, grade_business_at, grade_source_version, grade_record_id, grade_revision,
  has_family_reference, family_open, family_business_at, family_source_version, family_record_id, family_revision, has_entity_reference,
  entity_open, entity_business_at, entity_source_version, entity_record_id, entity_revision) = (SELECT *
  FROM compensation.award_revision_columns(p.adoption));
ALTER TABLE compensation.award_revision ENABLE TRIGGER immutable_revision;
SELECT compensation.award_revision_members(p.instance_id, p.award_id, p.revision, p.adoption) FROM compensation.award_revision p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_revision p WHERE p.adoption IS DISTINCT FROM compensation.award_adoption(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_revision.adoption reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.award_revision DROP COLUMN adoption;
ALTER TABLE compensation.award_revision ALTER targets_count SET NOT NULL, ALTER allowances_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.award_adopted_target FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.award_adopted_target_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.targets_count INTO STRICT expected FROM compensation.award_revision p WHERE (p.instance_id, p.award_id,
    p.revision)=(NEW.instance_id, NEW.award_id, NEW.revision);
  IF NEW.target_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.award_adopted_target'; END IF;
 ELSIF NEW.targets_count<>(SELECT count(*) FROM compensation.award_adopted_target c WHERE (c.instance_id, c.award_id,
   c.revision)=(NEW.instance_id, NEW.award_id, NEW.revision)) THEN
  RAISE EXCEPTION 'incomplete compensation.award_adopted_target';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.award_adopted_target FOR EACH ROW EXECUTE FUNCTION compensation.award_adopted_target_check_members();
CREATE CONSTRAINT TRIGGER complete_award_adopted_target AFTER INSERT ON compensation.award_revision DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.award_adopted_target_check_members();
GRANT SELECT,INSERT ON compensation.award_adopted_target TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.award_adopted_allowance FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.award_adopted_allowance_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.allowances_count INTO STRICT expected FROM compensation.award_revision p WHERE (p.instance_id, p.award_id,
    p.revision)=(NEW.instance_id, NEW.award_id, NEW.revision);
  IF NEW.allowance_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.award_adopted_allowance'; END IF;
 ELSIF NEW.allowances_count<>(SELECT count(*) FROM compensation.award_adopted_allowance c WHERE (c.instance_id, c.award_id,
   c.revision)=(NEW.instance_id, NEW.award_id, NEW.revision)) THEN
  RAISE EXCEPTION 'incomplete compensation.award_adopted_allowance';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.award_adopted_allowance FOR EACH ROW EXECUTE FUNCTION compensation.award_adopted_allowance_check_members();
CREATE CONSTRAINT TRIGGER complete_award_adopted_allowance AFTER INSERT ON compensation.award_revision DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.award_adopted_allowance_check_members();
GRANT SELECT,INSERT ON compensation.award_adopted_allowance TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_award_adoption(p_instance_id uuid, p_assignment_id uuid, p_award_id uuid, p_revision uuid,
  p_effective_date date, p_amount numeric, p_previous uuid, p_action text, p_reason text, p_note text, p_operator_id uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.award_revision (
  instance_id, assignment_id, award_id, revision, effective_date, amount,
  previous, action, reason, note, operator_id, full_time_amount,
  full_time_factor, currency, frequency, unit, places, business_at,
  original_band, has_term, term_person_id, term_assignment_id, term_employment_id, term_employer_id,
  term_assignment_source, term_department_id, term_job_id, term_family_id, term_job_source, term_job_revision,
  term_grade_id, term_job_record, term_grade_source, term_grade_adoption, term_grade_name, term_segment_from,
  term_segment_until, term_from, term_until, term_active, has_basis, basis_currency,
  basis_frequency, basis_unit, basis_plan_name, basis_plan_code, basis_component_name, basis_grade,
  basis_token, basis_fixed, basis_minimum, basis_guidance, basis_maximum, basis_plan_id,
  basis_plan_source, basis_plan_record, basis_plan_revision, basis_scope_version, basis_component_id, basis_rate_id,
  basis_rate_source, basis_rate_record, basis_rate_revision, recommendation_rank, has_targets, targets_count,
  has_allowances, allowances_count, has_sources, has_grade_reference, grade_open, grade_business_at,
  grade_source_version, grade_record_id, grade_revision, has_family_reference, family_open, family_business_at,
  family_source_version, family_record_id, family_revision, has_entity_reference, entity_open, entity_business_at,
  entity_source_version, entity_record_id, entity_revision)
 SELECT p_instance_id, p_assignment_id, p_award_id, p_revision, p_effective_date, p_amount,
  p_previous, p_action, p_reason, p_note, p_operator_id, s.full_time_amount,
  s.full_time_factor, s.currency, s.frequency, s.unit, s.places, s.business_at,
  s.original_band, s.has_term, s.term_person_id, s.term_assignment_id, s.term_employment_id, s.term_employer_id,
  s.term_assignment_source, s.term_department_id, s.term_job_id, s.term_family_id, s.term_job_source, s.term_job_revision,
  s.term_grade_id, s.term_job_record, s.term_grade_source, s.term_grade_adoption, s.term_grade_name, s.term_segment_from,
  s.term_segment_until, s.term_from, s.term_until, s.term_active, s.has_basis, s.basis_currency,
  s.basis_frequency, s.basis_unit, s.basis_plan_name, s.basis_plan_code, s.basis_component_name, s.basis_grade,
  s.basis_token, s.basis_fixed, s.basis_minimum, s.basis_guidance, s.basis_maximum, s.basis_plan_id,
  s.basis_plan_source, s.basis_plan_record, s.basis_plan_revision, s.basis_scope_version, s.basis_component_id, s.basis_rate_id,
  s.basis_rate_source, s.basis_rate_record, s.basis_rate_revision, s.recommendation_rank, s.has_targets, s.targets_count,
  s.has_allowances, s.allowances_count, s.has_sources, s.has_grade_reference, s.grade_open, s.grade_business_at,
  s.grade_source_version, s.grade_record_id, s.grade_revision, s.has_family_reference, s.family_open, s.family_business_at,
  s.family_source_version, s.family_record_id, s.family_revision, s.has_entity_reference, s.entity_open, s.entity_business_at,
  s.entity_source_version, s.entity_record_id, s.entity_revision FROM compensation.award_revision_columns(doc) s;
 PERFORM compensation.award_revision_members(p_instance_id, p_award_id, p_revision, doc);
END
$$;
-- +goose StatementEnd

-- compensation.award_delivery.envelope
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_award_delivery_envelope(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{personId}')::uuid, (doc#>>'{employerId}')::uuid, (doc#>>'{assignmentSource}')::uuid, (doc#>>'{from}')::date,
   (doc#>>'{until}')::date, (doc#>>'{decisionDate}')::date, (doc#>>'{recordedAt}')::timestamptz, (doc#>>'{action}'), (doc#>>'{reason}'),
   nullif((doc#>>'{original,planId}'),'')::uuid, nullif((doc#>>'{original,planRevision}'),'')::uuid,
   nullif((doc#>>'{original,rateRevision}'),'')::uuid, nullif((doc#>>'{original,componentId}'),'')::uuid, (doc#>>'{original,currency}'),
   (doc#>>'{original,frequency}'), (doc#>>'{original,unit}'), (doc#>>'{original,componentName}'), (doc#>>'{original,amount}')::numeric,
   CASE WHEN (doc#>'{original,appliedSteps}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{original,appliedSteps}'))='null' THEN false
   ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)),0), CASE
   WHEN (doc#>'{effective}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{effective}'))='null' THEN false ELSE true END,
   nullif((doc#>>'{effective,awardId}'),'')::uuid, nullif((doc#>>'{effective,revision}'),'')::uuid, nullif((doc#>>'{effective,planId}'),
   '')::uuid, nullif((doc#>>'{effective,planRevision}'),'')::uuid, nullif((doc#>>'{effective,rateRevision}'),'')::uuid,
   nullif((doc#>>'{effective,componentId}'),'')::uuid, (doc#>>'{effective,currency}'), (doc#>>'{effective,frequency}'),
   (doc#>>'{effective,unit}'), (doc#>>'{effective,componentName}'), (doc#>>'{effective,amount}')::numeric, CASE
   WHEN (doc#>'{effective,appliedSteps}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{effective,appliedSteps}'))='null' THEN false
   ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{effective,appliedSteps}'),'null'::jsonb)),0);
 PERFORM (t00.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) AS t00(value);
 PERFORM (t01.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{effective,appliedSteps}'),'null'::jsonb)) AS t01(value);
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) AS v00(value) WHERE v00.value IS NULL
   OR v00.value='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{effective,appliedSteps}'),'null'::jsonb)) AS v01(value) WHERE v01.value IS NULL
   OR v01.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_delivery WHERE NOT pg_temp.valid_award_delivery_envelope(envelope);
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_delivery.envelope unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_award_delivery_envelope(jsonb);

ALTER TABLE compensation.award_delivery
 ADD COLUMN person_id uuid, ADD COLUMN employer_id uuid, ADD COLUMN assignment_source uuid,
 ADD COLUMN period_from date, ADD COLUMN period_until date, ADD COLUMN decision_date date,
 ADD COLUMN occurred_at timestamptz, ADD COLUMN action text, ADD COLUMN reason text,
 ADD COLUMN original_plan_id uuid, ADD COLUMN original_plan_revision uuid, ADD COLUMN original_rate_revision uuid,
 ADD COLUMN original_component_id uuid, ADD COLUMN original_currency text, ADD COLUMN original_frequency text,
 ADD COLUMN original_unit text, ADD COLUMN original_component_name text, ADD COLUMN original_amount numeric,
 ADD COLUMN has_original_steps boolean, ADD COLUMN original_steps_count integer, ADD COLUMN has_effective boolean,
 ADD COLUMN effective_award_id uuid, ADD COLUMN effective_revision uuid, ADD COLUMN effective_plan_id uuid,
 ADD COLUMN effective_plan_revision uuid, ADD COLUMN effective_rate_revision uuid, ADD COLUMN effective_component_id uuid,
 ADD COLUMN effective_currency text, ADD COLUMN effective_frequency text, ADD COLUMN effective_unit text,
 ADD COLUMN effective_component_name text, ADD COLUMN effective_amount numeric, ADD COLUMN has_effective_steps boolean,
 ADD COLUMN effective_steps_count integer;

CREATE TABLE compensation.award_original_quote_step (
 instance_id uuid NOT NULL, assignment_id uuid NOT NULL, purpose text NOT NULL,
 version bigint NOT NULL, step_ordinal bigint NOT NULL, step text NOT NULL,
 PRIMARY KEY(instance_id, assignment_id, purpose, version, step_ordinal), FOREIGN KEY(instance_id, assignment_id, purpose, version)
   REFERENCES compensation.award_delivery(instance_id, assignment_id, purpose, version), CHECK(step_ordinal>0)
);
CREATE TABLE compensation.award_effective_quote_step (
 instance_id uuid NOT NULL, assignment_id uuid NOT NULL, purpose text NOT NULL,
 version bigint NOT NULL, step_ordinal bigint NOT NULL, step text NOT NULL,
 PRIMARY KEY(instance_id, assignment_id, purpose, version, step_ordinal), FOREIGN KEY(instance_id, assignment_id, purpose, version)
   REFERENCES compensation.award_delivery(instance_id, assignment_id, purpose, version), CHECK(step_ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.award_delivery_columns(doc jsonb) RETURNS TABLE(
 person_id uuid, employer_id uuid, assignment_source uuid, period_from date,
 period_until date, decision_date date, occurred_at timestamptz, action text,
 reason text, original_plan_id uuid, original_plan_revision uuid, original_rate_revision uuid,
 original_component_id uuid, original_currency text, original_frequency text, original_unit text,
 original_component_name text, original_amount numeric, has_original_steps boolean, original_steps_count integer,
 has_effective boolean, effective_award_id uuid, effective_revision uuid, effective_plan_id uuid,
 effective_plan_revision uuid, effective_rate_revision uuid, effective_component_id uuid, effective_currency text,
 effective_frequency text, effective_unit text, effective_component_name text, effective_amount numeric,
 has_effective_steps boolean, effective_steps_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{personId}')::uuid, (doc#>>'{employerId}')::uuid, (doc#>>'{assignmentSource}')::uuid,
  (doc#>>'{from}')::date, (doc#>>'{until}')::date, (doc#>>'{decisionDate}')::date,
  (doc#>>'{recordedAt}')::timestamptz, (doc#>>'{action}'), (doc#>>'{reason}'),
  nullif((doc#>>'{original,planId}'),'')::uuid, nullif((doc#>>'{original,planRevision}'),'')::uuid,
    nullif((doc#>>'{original,rateRevision}'),'')::uuid,
  nullif((doc#>>'{original,componentId}'),'')::uuid, (doc#>>'{original,currency}'), (doc#>>'{original,frequency}'),
  (doc#>>'{original,unit}'), (doc#>>'{original,componentName}'), (doc#>>'{original,amount}')::numeric,
  CASE WHEN (doc#>'{original,appliedSteps}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{original,appliedSteps}'))='null' THEN false
    ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)),0), CASE
    WHEN (doc#>'{effective}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{effective}'))='null' THEN false ELSE true END,
  nullif((doc#>>'{effective,awardId}'),'')::uuid, nullif((doc#>>'{effective,revision}'),'')::uuid, nullif((doc#>>'{effective,planId}'),
    '')::uuid,
  nullif((doc#>>'{effective,planRevision}'),'')::uuid, nullif((doc#>>'{effective,rateRevision}'),'')::uuid,
    nullif((doc#>>'{effective,componentId}'),'')::uuid,
  (doc#>>'{effective,currency}'), (doc#>>'{effective,frequency}'), (doc#>>'{effective,unit}'),
  (doc#>>'{effective,componentName}'), (doc#>>'{effective,amount}')::numeric, CASE WHEN (doc#>'{effective,appliedSteps}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{effective,appliedSteps}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{effective,appliedSteps}'),'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.award_delivery_event(r compensation.award_delivery) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'instanceId', r.instance_id::text, 'version', r.version, 'deliveryId', r.delivery_id::text,
    'personId', r.person_id::text, 'employerId', r.employer_id::text, 'assignmentSource', r.assignment_source::text,
    'from', r.period_from::text, 'until', r.period_until::text, 'decisionDate', r.decision_date::text,
    'recordedAt', CASE WHEN r.occurred_at IS NOT NULL THEN rtrim(rtrim(to_char(r.occurred_at AT TIME ZONE 'UTC',
      'YYYY-MM-DD"T"HH24:MI:SS.US'),'0'),'.') || 'Z' END, 'action', r.action, 'reason', r.reason,
    'assignmentId', r.assignment_id::text, 'purpose', r.purpose, 'predecessor', r.predecessor::text)) ||
   jsonb_build_object('original', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', r.award_id::text, 'revision', r.revision::text, 'planId', coalesce(r.original_plan_id::text,''),
    'planRevision', coalesce(r.original_plan_revision::text,''), 'rateRevision', coalesce(r.original_rate_revision::text,''), 'componentId',
      coalesce(r.original_component_id::text,''),
    'currency', r.original_currency, 'frequency', r.original_frequency, 'unit', r.original_unit,
    'componentName', r.original_component_name, 'amount', r.original_amount::text)) ||
   CASE WHEN r.has_original_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.award_original_quote_step c1
     WHERE (c1.instance_id, c1.assignment_id, c1.purpose, c1.version)=(r.instance_id, r.assignment_id, r.purpose, r.version)))
       WHEN r.has_original_steps IS FALSE THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END)) ||
   CASE WHEN r.has_effective THEN jsonb_build_object('effective',CASE WHEN r.has_effective THEN (jsonb_strip_nulls(jsonb_build_object(
    'awardId', coalesce(r.effective_award_id::text,''), 'revision', coalesce(r.effective_revision::text,''), 'planId',
      coalesce(r.effective_plan_id::text,''),
    'planRevision', coalesce(r.effective_plan_revision::text,''), 'rateRevision', coalesce(r.effective_rate_revision::text,''),
      'componentId', coalesce(r.effective_component_id::text,''),
    'currency', r.effective_currency, 'frequency', r.effective_frequency, 'unit', r.effective_unit,
    'componentName', r.effective_component_name, 'amount', r.effective_amount::text)) ||
   CASE WHEN r.has_effective_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.award_effective_quote_step c1
     WHERE (c1.instance_id, c1.assignment_id, c1.purpose, c1.version)=(r.instance_id, r.assignment_id, r.purpose, r.version)))
       WHEN r.has_effective_steps IS FALSE THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END) WHEN r.has_effective IS FALSE
       THEN 'null'::jsonb END) WHEN r.has_effective IS FALSE THEN jsonb_build_object('effective',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.award_delivery_members(p_instance_id uuid, p_assignment_id uuid, p_purpose text, p_version bigint,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.award_original_quote_step (instance_id, assignment_id, purpose, version, step_ordinal, step)
 SELECT p_instance_id, p_assignment_id, p_purpose, p_version, e4.pos, (e4.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
 INSERT INTO compensation.award_effective_quote_step (instance_id, assignment_id, purpose, version, step_ordinal, step)
 SELECT p_instance_id, p_assignment_id, p_purpose, p_version, e4.pos, (e4.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{effective,appliedSteps}'),'null'::jsonb)) WITH ORDINALITY AS e4(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.award_delivery DISABLE TRIGGER immutable_delivery;
UPDATE compensation.award_delivery p SET (person_id, employer_id, assignment_source, period_from, period_until, decision_date, occurred_at,
  action, reason, original_plan_id, original_plan_revision, original_rate_revision, original_component_id, original_currency,
  original_frequency, original_unit, original_component_name, original_amount, has_original_steps, original_steps_count, has_effective,
  effective_award_id, effective_revision, effective_plan_id, effective_plan_revision, effective_rate_revision, effective_component_id,
  effective_currency, effective_frequency, effective_unit, effective_component_name, effective_amount, has_effective_steps,
  effective_steps_count) = (SELECT * FROM compensation.award_delivery_columns(p.envelope));
ALTER TABLE compensation.award_delivery ENABLE TRIGGER immutable_delivery;
SELECT compensation.award_delivery_members(p.instance_id, p.assignment_id, p.purpose, p.version, p.envelope)
  FROM compensation.award_delivery p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_delivery p WHERE p.envelope IS DISTINCT FROM compensation.award_delivery_event(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_delivery.envelope reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.award_delivery DROP COLUMN envelope;
ALTER TABLE compensation.award_delivery ALTER original_steps_count SET NOT NULL, ALTER effective_steps_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.award_original_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.award_original_quote_step_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.original_steps_count INTO STRICT expected FROM compensation.award_delivery p WHERE (p.instance_id, p.assignment_id, p.purpose,
    p.version)=(NEW.instance_id, NEW.assignment_id, NEW.purpose, NEW.version);
  IF NEW.step_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.award_original_quote_step'; END IF;
 ELSIF NEW.original_steps_count<>(SELECT count(*) FROM compensation.award_original_quote_step c WHERE (c.instance_id, c.assignment_id,
   c.purpose, c.version)=(NEW.instance_id, NEW.assignment_id, NEW.purpose, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.award_original_quote_step';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.award_original_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.award_original_quote_step_check_members();
CREATE CONSTRAINT TRIGGER complete_award_original_quote_step AFTER INSERT ON compensation.award_delivery DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.award_original_quote_step_check_members();
GRANT SELECT,INSERT ON compensation.award_original_quote_step TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.award_effective_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.award_effective_quote_step_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.effective_steps_count INTO STRICT expected FROM compensation.award_delivery p WHERE (p.instance_id, p.assignment_id, p.purpose,
    p.version)=(NEW.instance_id, NEW.assignment_id, NEW.purpose, NEW.version);
  IF NEW.step_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.award_effective_quote_step'; END IF;
 ELSIF NEW.effective_steps_count<>(SELECT count(*) FROM compensation.award_effective_quote_step c WHERE (c.instance_id, c.assignment_id,
   c.purpose, c.version)=(NEW.instance_id, NEW.assignment_id, NEW.purpose, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.award_effective_quote_step';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.award_effective_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.award_effective_quote_step_check_members();
CREATE CONSTRAINT TRIGGER complete_award_effective_quote_step AFTER INSERT ON compensation.award_delivery DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.award_effective_quote_step_check_members();
GRANT SELECT,INSERT ON compensation.award_effective_quote_step TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_award_delivery_event(p_instance_id uuid, p_assignment_id uuid, p_purpose text, p_version bigint,
  p_delivery_id uuid, p_award_id uuid, p_revision uuid, p_predecessor uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.award_delivery (
  instance_id, assignment_id, purpose, version, delivery_id, award_id,
  revision, predecessor, person_id, employer_id, assignment_source, period_from,
  period_until, decision_date, occurred_at, action, reason, original_plan_id,
  original_plan_revision, original_rate_revision, original_component_id, original_currency, original_frequency, original_unit,
  original_component_name, original_amount, has_original_steps, original_steps_count, has_effective, effective_award_id,
  effective_revision, effective_plan_id, effective_plan_revision, effective_rate_revision, effective_component_id, effective_currency,
  effective_frequency, effective_unit, effective_component_name, effective_amount, has_effective_steps, effective_steps_count)
 SELECT p_instance_id, p_assignment_id, p_purpose, p_version, p_delivery_id, p_award_id,
  p_revision, p_predecessor, s.person_id, s.employer_id, s.assignment_source, s.period_from,
  s.period_until, s.decision_date, s.occurred_at, s.action, s.reason, s.original_plan_id,
  s.original_plan_revision, s.original_rate_revision, s.original_component_id, s.original_currency, s.original_frequency, s.original_unit,
  s.original_component_name, s.original_amount, s.has_original_steps, s.original_steps_count, s.has_effective, s.effective_award_id,
  s.effective_revision, s.effective_plan_id, s.effective_plan_revision, s.effective_rate_revision, s.effective_component_id,
    s.effective_currency,
  s.effective_frequency, s.effective_unit, s.effective_component_name, s.effective_amount, s.has_effective_steps, s.effective_steps_count
    FROM compensation.award_delivery_columns(doc) s;
 PERFORM compensation.award_delivery_members(p_instance_id, p_assignment_id, p_purpose, p_version, doc);
END
$$;
-- +goose StatementEnd

-- compensation.allowance_revision.fact
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_allowance_revision_fact(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{until}')::date, (doc#>>'{entitlement}'), (doc#>>'{mode}'), (doc#>>'{assignmentSource}')::uuid,
   (doc#>>'{scopeVersion}')::uuid, (doc#>>'{planSource}')::uuid, (doc#>>'{operator}'), (doc#>>'{recordedAt}')::timestamptz, CASE
   WHEN (doc#>'{subjects}') IS NULL THEN NULL WHEN jsonb_typeof((doc#>'{subjects}'))='null' THEN false ELSE true END,
   nullif((doc#>>'{subjects,grade}'),'')::uuid, nullif((doc#>>'{subjects,jobFamily}'),'')::uuid, nullif((doc#>>'{subjects,legalEntity}'),
   '')::uuid, nullif((doc#>>'{quote,planRevision}'),'')::uuid, nullif((doc#>>'{quote,rateRevision}'),'')::uuid,
   nullif((doc#>>'{quote,componentId}'),'')::uuid, (doc#>>'{quote,currency}'), (doc#>>'{quote,frequency}'), (doc#>>'{quote,unit}'),
   (doc#>>'{quote,componentName}'), (doc#>>'{quote,amount}')::numeric, CASE WHEN (doc#>'{quote,appliedSteps}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{quote,appliedSteps}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{quote,appliedSteps}'),'null'::jsonb)),0), (doc#>>'{withdraw}')::boolean;
 PERFORM (t00.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{quote,appliedSteps}'),'null'::jsonb)) AS t00(value);
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{quote,appliedSteps}'),'null'::jsonb)) AS v00(value) WHERE v00.value IS NULL
   OR v00.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.allowance_revision WHERE NOT pg_temp.valid_allowance_revision_fact(fact);
 IF n>0 THEN RAISE EXCEPTION 'compensation.allowance_revision.fact unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_allowance_revision_fact(jsonb);

ALTER TABLE compensation.allowance_revision
 ADD COLUMN until_date date, ADD COLUMN entitlement text, ADD COLUMN mode text,
 ADD COLUMN assignment_source uuid, ADD COLUMN scope_version uuid, ADD COLUMN plan_source uuid,
 ADD COLUMN operator_login text, ADD COLUMN decision_time timestamptz, ADD COLUMN has_subjects boolean,
 ADD COLUMN subject_grade uuid, ADD COLUMN subject_family uuid, ADD COLUMN subject_entity uuid,
 ADD COLUMN quote_plan_revision uuid, ADD COLUMN quote_rate_revision uuid, ADD COLUMN quote_component_id uuid,
 ADD COLUMN quote_currency text, ADD COLUMN quote_frequency text, ADD COLUMN quote_unit text,
 ADD COLUMN quote_component_name text, ADD COLUMN quote_amount numeric, ADD COLUMN has_quote_steps boolean,
 ADD COLUMN quote_steps_count integer, ADD COLUMN withdraw boolean;

CREATE TABLE compensation.allowance_quote_step (
 instance_id uuid NOT NULL, id uuid NOT NULL, step_ordinal bigint NOT NULL,
 step text NOT NULL, PRIMARY KEY(instance_id, id, step_ordinal), FOREIGN KEY(instance_id, id)
   REFERENCES compensation.allowance_revision(instance_id, id),
 CHECK(step_ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_revision_columns(doc jsonb) RETURNS TABLE(
 until_date date, entitlement text, mode text, assignment_source uuid,
 scope_version uuid, plan_source uuid, operator_login text, decision_time timestamptz,
 has_subjects boolean, subject_grade uuid, subject_family uuid, subject_entity uuid,
 quote_plan_revision uuid, quote_rate_revision uuid, quote_component_id uuid, quote_currency text,
 quote_frequency text, quote_unit text, quote_component_name text, quote_amount numeric,
 has_quote_steps boolean, quote_steps_count integer, withdraw boolean)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{until}')::date, (doc#>>'{entitlement}'), (doc#>>'{mode}'),
  (doc#>>'{assignmentSource}')::uuid, (doc#>>'{scopeVersion}')::uuid, (doc#>>'{planSource}')::uuid,
  (doc#>>'{operator}'), (doc#>>'{recordedAt}')::timestamptz, CASE WHEN (doc#>'{subjects}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{subjects}'))='null' THEN false ELSE true END,
  nullif((doc#>>'{subjects,grade}'),'')::uuid, nullif((doc#>>'{subjects,jobFamily}'),'')::uuid, nullif((doc#>>'{subjects,legalEntity}'),
    '')::uuid,
  nullif((doc#>>'{quote,planRevision}'),'')::uuid, nullif((doc#>>'{quote,rateRevision}'),'')::uuid, nullif((doc#>>'{quote,componentId}'),
    '')::uuid,
  (doc#>>'{quote,currency}'), (doc#>>'{quote,frequency}'), (doc#>>'{quote,unit}'),
  (doc#>>'{quote,componentName}'), (doc#>>'{quote,amount}')::numeric, CASE WHEN (doc#>'{quote,appliedSteps}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{quote,appliedSteps}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{quote,appliedSteps}'),'null'::jsonb)),0), (doc#>>'{withdraw}')::boolean
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_decision(r compensation.allowance_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'allowanceId', r.source_id::text, 'revision', r.id::text, 'from', r.from_date::text,
    'payAssignment', r.pay_assignment::text, 'until', r.until_date::text, 'entitlement', r.entitlement,
    'mode', r.mode, 'assignmentSource', r.assignment_source::text, 'scopeVersion', r.scope_version::text,
    'planSource', r.plan_source::text, 'operator', r.operator_login, 'recordedAt', CASE WHEN r.decision_time IS NOT NULL
      THEN rtrim(rtrim(to_char(r.decision_time AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US'),'0'),'.') || 'Z' END,
    'withdraw', r.withdraw)) ||
   jsonb_build_object('quote', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', r.source_id::text, 'revision', r.id::text, 'planId', r.plan_id::text,
    'planRevision', coalesce(r.quote_plan_revision::text,''), 'rateRevision', coalesce(r.quote_rate_revision::text,''), 'componentId',
      coalesce(r.quote_component_id::text,''),
    'currency', r.quote_currency, 'frequency', r.quote_frequency, 'unit', r.quote_unit,
    'componentName', r.quote_component_name, 'amount', r.quote_amount::text)) ||
   CASE WHEN r.has_quote_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.allowance_quote_step c1
     WHERE (c1.instance_id, c1.id)=(r.instance_id, r.id))) WHEN r.has_quote_steps IS FALSE THEN jsonb_build_object('appliedSteps',NULL)
       ELSE '{}'::jsonb END)) ||
   CASE WHEN r.has_subjects THEN jsonb_build_object('subjects',CASE WHEN r.has_subjects THEN (jsonb_strip_nulls(jsonb_build_object(
    'grade', coalesce(r.subject_grade::text,''), 'jobFamily', coalesce(r.subject_family::text,''), 'legalEntity',
      coalesce(r.subject_entity::text,'')))) WHEN r.has_subjects IS FALSE THEN 'null'::jsonb END) WHEN r.has_subjects IS FALSE
      THEN jsonb_build_object('subjects',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_revision_members(p_instance_id uuid, p_id uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.allowance_quote_step (instance_id, id, step_ordinal, step)
 SELECT p_instance_id, p_id, e2.pos, (e2.doc #>> '{}')
 FROM jsonb_array_elements(nullif((doc#>'{quote,appliedSteps}'),'null'::jsonb)) WITH ORDINALITY AS e2(doc,pos);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.allowance_revision DISABLE TRIGGER immutable_revision;
UPDATE compensation.allowance_revision p SET (until_date, entitlement, mode, assignment_source, scope_version, plan_source, operator_login,
  decision_time, has_subjects, subject_grade, subject_family, subject_entity, quote_plan_revision, quote_rate_revision, quote_component_id,
  quote_currency, quote_frequency, quote_unit, quote_component_name, quote_amount, has_quote_steps, quote_steps_count,
  withdraw) = (SELECT * FROM compensation.allowance_revision_columns(p.fact));
ALTER TABLE compensation.allowance_revision ENABLE TRIGGER immutable_revision;
SELECT compensation.allowance_revision_members(p.instance_id, p.id, p.fact) FROM compensation.allowance_revision p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.allowance_revision p WHERE p.fact IS DISTINCT FROM compensation.allowance_decision(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.allowance_revision.fact reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.allowance_revision DROP COLUMN fact;
ALTER TABLE compensation.allowance_revision ALTER quote_steps_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.allowance_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_quote_step_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.quote_steps_count INTO STRICT expected FROM compensation.allowance_revision p WHERE (p.instance_id, p.id)=(NEW.instance_id,
    NEW.id);
  IF NEW.step_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.allowance_quote_step'; END IF;
 ELSIF NEW.quote_steps_count<>(SELECT count(*) FROM compensation.allowance_quote_step c WHERE (c.instance_id, c.id)=(NEW.instance_id,
   NEW.id)) THEN
  RAISE EXCEPTION 'incomplete compensation.allowance_quote_step';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.allowance_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.allowance_quote_step_check_members();
CREATE CONSTRAINT TRIGGER complete_allowance_quote_step AFTER INSERT ON compensation.allowance_revision DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.allowance_quote_step_check_members();
GRANT SELECT,INSERT ON compensation.allowance_quote_step TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_allowance_decision(p_instance_id uuid, p_source_id uuid, p_id uuid, p_from_date date, p_plan_id uuid,
  p_pay_assignment uuid, doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.allowance_revision (
  instance_id, source_id, id, from_date, plan_id, pay_assignment,
  until_date, entitlement, mode, assignment_source, scope_version, plan_source,
  operator_login, decision_time, has_subjects, subject_grade, subject_family, subject_entity,
  quote_plan_revision, quote_rate_revision, quote_component_id, quote_currency, quote_frequency, quote_unit,
  quote_component_name, quote_amount, has_quote_steps, quote_steps_count, withdraw)
 SELECT p_instance_id, p_source_id, p_id, p_from_date, p_plan_id, p_pay_assignment,
  s.until_date, s.entitlement, s.mode, s.assignment_source, s.scope_version, s.plan_source,
  s.operator_login, s.decision_time, s.has_subjects, s.subject_grade, s.subject_family, s.subject_entity,
  s.quote_plan_revision, s.quote_rate_revision, s.quote_component_id, s.quote_currency, s.quote_frequency, s.quote_unit,
  s.quote_component_name, s.quote_amount, s.has_quote_steps, s.quote_steps_count, s.withdraw
    FROM compensation.allowance_revision_columns(doc) s;
 PERFORM compensation.allowance_revision_members(p_instance_id, p_id, doc);
END
$$;
-- +goose StatementEnd

-- compensation.allowance_outbox.envelope
-- +goose StatementBegin
CREATE FUNCTION pg_temp.valid_allowance_outbox_envelope(doc jsonb) RETURNS boolean
LANGUAGE plpgsql  AS $$
BEGIN
 PERFORM (doc#>>'{personId}')::uuid, (doc#>>'{employerId}')::uuid, (doc#>>'{assignmentSource}')::uuid, (doc#>>'{from}')::date,
   (doc#>>'{until}')::date, (doc#>>'{decisionDate}')::date, (doc#>>'{recordedAt}')::timestamptz, (doc#>>'{action}'), (doc#>>'{reason}'),
   (doc#>>'{assignmentId}')::uuid, (doc#>>'{purpose}'), (doc#>>'{predecessor}')::uuid, nullif((doc#>>'{original,awardId}'),'')::uuid,
   nullif((doc#>>'{original,revision}'),'')::uuid, nullif((doc#>>'{original,planId}'),'')::uuid, nullif((doc#>>'{original,planRevision}'),
   '')::uuid, nullif((doc#>>'{original,rateRevision}'),'')::uuid, nullif((doc#>>'{original,componentId}'),'')::uuid,
   (doc#>>'{original,currency}'), (doc#>>'{original,frequency}'), (doc#>>'{original,unit}'), (doc#>>'{original,componentName}'),
   (doc#>>'{original,amount}')::numeric, CASE WHEN (doc#>'{original,appliedSteps}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{original,appliedSteps}'))='null' THEN false ELSE true END,
   coalesce(jsonb_array_length(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)),0), CASE WHEN (doc#>'{parts}') IS NULL THEN NULL
   WHEN jsonb_typeof((doc#>'{parts}'))='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{parts}'),'null'::jsonb)),
   0);
 PERFORM (t00.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) AS t00(value);
 PERFORM (t01.value#>>'{from}')::date, (t01.value#>>'{until}')::date, (t01.value#>>'{assignmentId}')::uuid,
   (t01.value#>>'{assignmentSource}')::uuid, (t01.value#>>'{scopeVersion}')::uuid, (t01.value#>>'{planSource}')::uuid,
   (t01.value#>>'{entitlement}'), (t01.value#>>'{mode}'), (t01.value#>>'{issue}'), nullif((t01.value#>>'{quote,awardId}'),'')::uuid,
   nullif((t01.value#>>'{quote,revision}'),'')::uuid, nullif((t01.value#>>'{quote,planId}'),'')::uuid,
   nullif((t01.value#>>'{quote,planRevision}'),'')::uuid, nullif((t01.value#>>'{quote,rateRevision}'),'')::uuid,
   nullif((t01.value#>>'{quote,componentId}'),'')::uuid, (t01.value#>>'{quote,currency}'), (t01.value#>>'{quote,frequency}'),
   (t01.value#>>'{quote,unit}'), (t01.value#>>'{quote,componentName}'), (t01.value#>>'{quote,amount}')::numeric, CASE
   WHEN (t01.value#>'{quote,appliedSteps}') IS NULL THEN NULL WHEN jsonb_typeof((t01.value#>'{quote,appliedSteps}'))='null' THEN false
   ELSE true END, coalesce(jsonb_array_length(nullif((t01.value#>'{quote,appliedSteps}'),'null'::jsonb)),0)
   FROM jsonb_array_elements(nullif((doc#>'{parts}'),'null'::jsonb)) AS t01(value);
 PERFORM (t740.value #>> '{}') FROM jsonb_array_elements(nullif((doc#>'{parts}'),'null'::jsonb)) AS t01(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((t01.value#>'{quote,appliedSteps}'),'null'::jsonb)) AS t740(value);
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)) AS v00(value) WHERE v00.value IS NULL
   OR v00.value='null'::jsonb) THEN RETURN false; END IF;
 IF EXISTS(SELECT FROM jsonb_array_elements(nullif((doc#>'{parts}'),'null'::jsonb)) AS v01(value) CROSS
   JOIN LATERAL jsonb_array_elements(nullif((v01.value#>'{quote,appliedSteps}'),'null'::jsonb)) AS v740(value) WHERE v740.value IS NULL
   OR v740.value='null'::jsonb) THEN RETURN false; END IF;
 RETURN true;
EXCEPTION WHEN data_exception THEN RETURN false;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.allowance_outbox WHERE NOT pg_temp.valid_allowance_outbox_envelope(envelope);
 IF n>0 THEN RAISE EXCEPTION 'compensation.allowance_outbox.envelope unmapped types (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.valid_allowance_outbox_envelope(jsonb);

ALTER TABLE compensation.allowance_outbox
 ADD COLUMN person_id uuid, ADD COLUMN employer_id uuid, ADD COLUMN assignment_source uuid,
 ADD COLUMN period_from date, ADD COLUMN period_until date, ADD COLUMN decision_date date,
 ADD COLUMN occurred_at timestamptz, ADD COLUMN action text, ADD COLUMN reason text,
 ADD COLUMN assignment_id uuid, ADD COLUMN purpose text, ADD COLUMN predecessor uuid,
 ADD COLUMN original_award_id uuid, ADD COLUMN original_revision uuid, ADD COLUMN original_plan_id uuid,
 ADD COLUMN original_plan_revision uuid, ADD COLUMN original_rate_revision uuid, ADD COLUMN original_component_id uuid,
 ADD COLUMN original_currency text, ADD COLUMN original_frequency text, ADD COLUMN original_unit text,
 ADD COLUMN original_component_name text, ADD COLUMN original_amount numeric, ADD COLUMN has_original_steps boolean,
 ADD COLUMN original_steps_count integer, ADD COLUMN has_parts boolean, ADD COLUMN parts_count integer;

CREATE TABLE compensation.allowance_event_quote_step (
 instance_id uuid NOT NULL, source_id uuid NOT NULL, version bigint NOT NULL,
 step_ordinal bigint NOT NULL, step text NOT NULL, PRIMARY KEY(instance_id, source_id, version, step_ordinal),
 FOREIGN KEY(instance_id, source_id, version) REFERENCES compensation.allowance_outbox(instance_id, source_id, version),
   CHECK(step_ordinal>0)
);
CREATE TABLE compensation.allowance_event_part (
 instance_id uuid NOT NULL, source_id uuid NOT NULL, version bigint NOT NULL,
 part_ordinal bigint NOT NULL, part_from date, part_until date,
 assignment_id uuid, assignment_source uuid, scope_version uuid,
 plan_source uuid, entitlement text, mode text,
 issue text, quote_award_id uuid, quote_revision uuid,
 quote_plan_id uuid, quote_plan_revision uuid, quote_rate_revision uuid,
 quote_component_id uuid, quote_currency text, quote_frequency text,
 quote_unit text, quote_component_name text, quote_amount numeric,
 has_quote_steps boolean, quote_steps_count integer NOT NULL, PRIMARY KEY(instance_id, source_id, version, part_ordinal),
 FOREIGN KEY(instance_id, source_id, version) REFERENCES compensation.allowance_outbox(instance_id, source_id, version),
   CHECK(part_ordinal>0)
);
CREATE TABLE compensation.allowance_part_quote_step (
 instance_id uuid NOT NULL, source_id uuid NOT NULL, version bigint NOT NULL,
 part_ordinal bigint NOT NULL, step_ordinal bigint NOT NULL, step text NOT NULL,
 PRIMARY KEY(instance_id, source_id, version, part_ordinal, step_ordinal), FOREIGN KEY(instance_id, source_id, version, part_ordinal)
   REFERENCES compensation.allowance_event_part(instance_id, source_id, version, part_ordinal), CHECK(step_ordinal>0)
);

-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_outbox_columns(doc jsonb) RETURNS TABLE(
 person_id uuid, employer_id uuid, assignment_source uuid, period_from date,
 period_until date, decision_date date, occurred_at timestamptz, action text,
 reason text, assignment_id uuid, purpose text, predecessor uuid,
 original_award_id uuid, original_revision uuid, original_plan_id uuid, original_plan_revision uuid,
 original_rate_revision uuid, original_component_id uuid, original_currency text, original_frequency text,
 original_unit text, original_component_name text, original_amount numeric, has_original_steps boolean,
 original_steps_count integer, has_parts boolean, parts_count integer)
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (doc#>>'{personId}')::uuid, (doc#>>'{employerId}')::uuid, (doc#>>'{assignmentSource}')::uuid,
  (doc#>>'{from}')::date, (doc#>>'{until}')::date, (doc#>>'{decisionDate}')::date,
  (doc#>>'{recordedAt}')::timestamptz, (doc#>>'{action}'), (doc#>>'{reason}'),
  (doc#>>'{assignmentId}')::uuid, (doc#>>'{purpose}'), (doc#>>'{predecessor}')::uuid,
  nullif((doc#>>'{original,awardId}'),'')::uuid, nullif((doc#>>'{original,revision}'),'')::uuid, nullif((doc#>>'{original,planId}'),
    '')::uuid,
  nullif((doc#>>'{original,planRevision}'),'')::uuid, nullif((doc#>>'{original,rateRevision}'),'')::uuid,
    nullif((doc#>>'{original,componentId}'),'')::uuid,
  (doc#>>'{original,currency}'), (doc#>>'{original,frequency}'), (doc#>>'{original,unit}'),
  (doc#>>'{original,componentName}'), (doc#>>'{original,amount}')::numeric, CASE WHEN (doc#>'{original,appliedSteps}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{original,appliedSteps}'))='null' THEN false ELSE true END,
  coalesce(jsonb_array_length(nullif((doc#>'{original,appliedSteps}'),'null'::jsonb)),0), CASE WHEN (doc#>'{parts}') IS NULL THEN NULL
    WHEN jsonb_typeof((doc#>'{parts}'))='null' THEN false ELSE true END, coalesce(jsonb_array_length(nullif((doc#>'{parts}'),
    'null'::jsonb)),0)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_delivery_event(r compensation.allowance_outbox) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'instanceId', r.instance_id::text, 'version', r.version, 'deliveryId', r.delivery_id::text,
    'personId', r.person_id::text, 'employerId', r.employer_id::text, 'assignmentSource', r.assignment_source::text,
    'from', r.period_from::text, 'until', r.period_until::text, 'decisionDate', r.decision_date::text,
    'recordedAt', CASE WHEN r.occurred_at IS NOT NULL THEN rtrim(rtrim(to_char(r.occurred_at AT TIME ZONE 'UTC',
      'YYYY-MM-DD"T"HH24:MI:SS.US'),'0'),'.') || 'Z' END, 'action', r.action, 'reason', r.reason,
    'sourceId', r.source_id::text, 'assignmentId', r.assignment_id::text, 'purpose', r.purpose,
    'predecessor', r.predecessor::text)) ||
   jsonb_build_object('original', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', coalesce(r.original_award_id::text,''), 'revision', coalesce(r.original_revision::text,''), 'planId',
      coalesce(r.original_plan_id::text,''),
    'planRevision', coalesce(r.original_plan_revision::text,''), 'rateRevision', coalesce(r.original_rate_revision::text,''), 'componentId',
      coalesce(r.original_component_id::text,''),
    'currency', r.original_currency, 'frequency', r.original_frequency, 'unit', r.original_unit,
    'componentName', r.original_component_name, 'amount', r.original_amount::text)) ||
   CASE WHEN r.has_original_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.allowance_event_quote_step c1
     WHERE (c1.instance_id, c1.source_id, c1.version)=(r.instance_id, r.source_id, r.version))) WHEN r.has_original_steps IS FALSE
       THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END)) ||
   CASE WHEN r.has_parts THEN jsonb_build_object('parts',(SELECT coalesce(jsonb_agg((jsonb_strip_nulls(jsonb_build_object(
    'from', c1.part_from::text, 'until', c1.part_until::text, 'assignmentId', c1.assignment_id::text,
    'assignmentSource', c1.assignment_source::text, 'scopeVersion', c1.scope_version::text, 'planSource', c1.plan_source::text,
    'entitlement', c1.entitlement, 'mode', c1.mode, 'issue', c1.issue)) ||
   jsonb_build_object('quote', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', coalesce(c1.quote_award_id::text,''), 'revision', coalesce(c1.quote_revision::text,''), 'planId',
      coalesce(c1.quote_plan_id::text,''),
    'planRevision', coalesce(c1.quote_plan_revision::text,''), 'rateRevision', coalesce(c1.quote_rate_revision::text,''), 'componentId',
      coalesce(c1.quote_component_id::text,''),
    'currency', c1.quote_currency, 'frequency', c1.quote_frequency, 'unit', c1.quote_unit,
    'componentName', c1.quote_component_name, 'amount', c1.quote_amount::text)) ||
   CASE WHEN c1.has_quote_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c2.step ORDER BY c2.step_ordinal),
     '[]'::jsonb) FROM compensation.allowance_part_quote_step c2
     WHERE (c2.instance_id, c2.source_id, c2.version, c2.part_ordinal)=(c1.instance_id, c1.source_id, c1.version, c1.part_ordinal)))
       WHEN c1.has_quote_steps IS FALSE THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END))) ORDER BY c1.part_ordinal),
       '[]'::jsonb) FROM compensation.allowance_event_part c1
     WHERE (c1.instance_id, c1.source_id, c1.version)=(r.instance_id, r.source_id, r.version))) WHEN r.has_parts IS FALSE
       THEN jsonb_build_object('parts',NULL) ELSE '{}'::jsonb END)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_outbox_members(p_instance_id uuid, p_source_id uuid, p_version bigint, doc jsonb) RETURNS void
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
   (e3.doc#>>'{assignmentId}')::uuid, (e3.doc#>>'{assignmentSource}')::uuid, (e3.doc#>>'{scopeVersion}')::uuid,
   (e3.doc#>>'{planSource}')::uuid, (e3.doc#>>'{entitlement}'), (e3.doc#>>'{mode}'), (e3.doc#>>'{issue}'),
   nullif((e3.doc#>>'{quote,awardId}'),'')::uuid, nullif((e3.doc#>>'{quote,revision}'),'')::uuid, nullif((e3.doc#>>'{quote,planId}'),
   '')::uuid, nullif((e3.doc#>>'{quote,planRevision}'),'')::uuid, nullif((e3.doc#>>'{quote,rateRevision}'),'')::uuid,
   nullif((e3.doc#>>'{quote,componentId}'),'')::uuid, (e3.doc#>>'{quote,currency}'), (e3.doc#>>'{quote,frequency}'),
   (e3.doc#>>'{quote,unit}'), (e3.doc#>>'{quote,componentName}'), (e3.doc#>>'{quote,amount}')::numeric, CASE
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

ALTER TABLE compensation.allowance_outbox DISABLE TRIGGER immutable_event;
UPDATE compensation.allowance_outbox p SET (person_id, employer_id, assignment_source, period_from, period_until, decision_date,
  occurred_at, action, reason, assignment_id, purpose, predecessor, original_award_id, original_revision, original_plan_id,
  original_plan_revision, original_rate_revision, original_component_id, original_currency, original_frequency, original_unit,
  original_component_name, original_amount, has_original_steps, original_steps_count, has_parts, parts_count) = (SELECT *
  FROM compensation.allowance_outbox_columns(p.envelope));
ALTER TABLE compensation.allowance_outbox ENABLE TRIGGER immutable_event;
SELECT compensation.allowance_outbox_members(p.instance_id, p.source_id, p.version, p.envelope) FROM compensation.allowance_outbox p;

-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.allowance_outbox p WHERE p.envelope IS DISTINCT FROM compensation.allowance_delivery_event(p);
 IF n>0 THEN RAISE EXCEPTION 'compensation.allowance_outbox.envelope reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.allowance_outbox DROP COLUMN envelope;
ALTER TABLE compensation.allowance_outbox ALTER original_steps_count SET NOT NULL, ALTER parts_count SET NOT NULL;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.allowance_event_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_event_quote_step_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.original_steps_count INTO STRICT expected FROM compensation.allowance_outbox p WHERE (p.instance_id, p.source_id,
    p.version)=(NEW.instance_id, NEW.source_id, NEW.version);
  IF NEW.step_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.allowance_event_quote_step'; END IF;
 ELSIF NEW.original_steps_count<>(SELECT count(*) FROM compensation.allowance_event_quote_step c WHERE (c.instance_id, c.source_id,
   c.version)=(NEW.instance_id, NEW.source_id, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.allowance_event_quote_step';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.allowance_event_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.allowance_event_quote_step_check_members();
CREATE CONSTRAINT TRIGGER complete_allowance_event_quote_step AFTER INSERT ON compensation.allowance_outbox DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.allowance_event_quote_step_check_members();
GRANT SELECT,INSERT ON compensation.allowance_event_quote_step TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.allowance_event_part FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_event_part_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.parts_count INTO STRICT expected FROM compensation.allowance_outbox p WHERE (p.instance_id, p.source_id,
    p.version)=(NEW.instance_id, NEW.source_id, NEW.version);
  IF NEW.part_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.allowance_event_part'; END IF;
 ELSIF NEW.parts_count<>(SELECT count(*) FROM compensation.allowance_event_part c WHERE (c.instance_id, c.source_id,
   c.version)=(NEW.instance_id, NEW.source_id, NEW.version)) THEN
  RAISE EXCEPTION 'incomplete compensation.allowance_event_part';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.allowance_event_part FOR EACH ROW EXECUTE FUNCTION compensation.allowance_event_part_check_members();
CREATE CONSTRAINT TRIGGER complete_allowance_event_part AFTER INSERT ON compensation.allowance_outbox DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.allowance_event_part_check_members();
GRANT SELECT,INSERT ON compensation.allowance_event_part TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.allowance_part_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_part_quote_step_check_members() RETURNS trigger
LANGUAGE plpgsql  AS $$
DECLARE expected integer; BEGIN
 IF TG_WHEN='BEFORE' THEN
  SELECT p.quote_steps_count INTO STRICT expected FROM compensation.allowance_event_part p WHERE (p.instance_id, p.source_id, p.version,
    p.part_ordinal)=(NEW.instance_id, NEW.source_id, NEW.version, NEW.part_ordinal);
  IF NEW.step_ordinal>expected THEN RAISE EXCEPTION 'sealed compensation.allowance_part_quote_step'; END IF;
 ELSIF NEW.quote_steps_count<>(SELECT count(*) FROM compensation.allowance_part_quote_step c WHERE (c.instance_id, c.source_id, c.version,
   c.part_ordinal)=(NEW.instance_id, NEW.source_id, NEW.version, NEW.part_ordinal)) THEN
  RAISE EXCEPTION 'incomplete compensation.allowance_part_quote_step';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER member_insert BEFORE INSERT ON compensation.allowance_part_quote_step FOR EACH ROW EXECUTE FUNCTION compensation.allowance_part_quote_step_check_members();
CREATE CONSTRAINT TRIGGER complete_allowance_part_quote_step AFTER INSERT ON compensation.allowance_event_part DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION compensation.allowance_part_quote_step_check_members();
GRANT SELECT,INSERT ON compensation.allowance_part_quote_step TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.insert_allowance_delivery_event(p_instance_id uuid, p_source_id uuid, p_version bigint, p_delivery_id uuid,
  doc jsonb) RETURNS void
LANGUAGE plpgsql  AS $$
BEGIN
 INSERT INTO compensation.allowance_outbox (
  instance_id, source_id, version, delivery_id, person_id, employer_id,
  assignment_source, period_from, period_until, decision_date, occurred_at, action,
  reason, assignment_id, purpose, predecessor, original_award_id, original_revision,
  original_plan_id, original_plan_revision, original_rate_revision, original_component_id, original_currency, original_frequency,
  original_unit, original_component_name, original_amount, has_original_steps, original_steps_count, has_parts,
  parts_count)
 SELECT p_instance_id, p_source_id, p_version, p_delivery_id, s.person_id, s.employer_id,
  s.assignment_source, s.period_from, s.period_until, s.decision_date, s.occurred_at, s.action,
  s.reason, s.assignment_id, s.purpose, s.predecessor, s.original_award_id, s.original_revision,
  s.original_plan_id, s.original_plan_revision, s.original_rate_revision, s.original_component_id, s.original_currency,
    s.original_frequency,
  s.original_unit, s.original_component_name, s.original_amount, s.has_original_steps, s.original_steps_count, s.has_parts,
  s.parts_count FROM compensation.allowance_outbox_columns(doc) s;
 PERFORM compensation.allowance_outbox_members(p_instance_id, p_source_id, p_version, doc);
END
$$;
-- +goose StatementEnd

ALTER TABLE compensation.award_comparison ADD COLUMN operator_subject uuid, ADD COLUMN operator_name text, ADD COLUMN operator_login text,
 ADD COLUMN operator_kind text, ADD COLUMN operator_evidence text, ADD COLUMN name_provided boolean NOT NULL DEFAULT true,
 ADD COLUMN login_provided boolean NOT NULL DEFAULT true;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_comparison WHERE operator_snapshot ? 'subjectId'
   AND NOT pg_input_is_valid(operator_snapshot->>'subjectId','uuid');
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_comparison.operator_snapshot invalid subject (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.award_comparison DISABLE TRIGGER immutable_comparison;
UPDATE compensation.award_comparison SET operator_subject=(operator_snapshot->>'subjectId')::uuid,
  operator_name=operator_snapshot->>'displayName',
 operator_login=operator_snapshot->>'login', operator_kind=operator_snapshot->>'kind',
   operator_evidence=operator_snapshot->>'identityEvidence',
 name_provided=operator_snapshot ? 'displayName', login_provided=operator_snapshot ? 'login';
ALTER TABLE compensation.award_comparison ENABLE TRIGGER immutable_comparison;
-- +goose StatementBegin
DO $$ DECLARE n bigint; BEGIN
 SELECT count(*) INTO n FROM compensation.award_comparison WHERE operator_snapshot IS DISTINCT FROM
  (jsonb_strip_nulls(jsonb_build_object('subjectId',operator_subject,'kind',operator_kind,'identityEvidence',operator_evidence))
   || CASE WHEN name_provided THEN jsonb_build_object('displayName',operator_name) ELSE '{}'::jsonb END
   || CASE WHEN login_provided THEN jsonb_build_object('login',operator_login) ELSE '{}'::jsonb END);
 IF n>0 THEN RAISE EXCEPTION 'compensation.award_comparison.operator_snapshot reconciliation (rows): %',n; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE compensation.award_comparison DROP COLUMN operator_snapshot;
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_delivery_header(r compensation.allowance_outbox) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'instanceId', r.instance_id::text, 'version', r.version, 'deliveryId', r.delivery_id::text,
    'personId', r.person_id::text, 'employerId', r.employer_id::text, 'assignmentSource', r.assignment_source::text,
    'from', r.period_from::text, 'until', r.period_until::text, 'decisionDate', r.decision_date::text,
    'recordedAt', CASE WHEN r.occurred_at IS NOT NULL THEN rtrim(rtrim(to_char(r.occurred_at AT TIME ZONE 'UTC',
      'YYYY-MM-DD"T"HH24:MI:SS.US'),'0'),'.') || 'Z' END, 'action', r.action, 'reason', r.reason,
    'sourceId', r.source_id::text, 'assignmentId', r.assignment_id::text, 'purpose', r.purpose,
    'predecessor', r.predecessor::text)) ||
   jsonb_build_object('original', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', coalesce(r.original_award_id::text,''), 'revision', coalesce(r.original_revision::text,''), 'planId',
      coalesce(r.original_plan_id::text,''),
    'planRevision', coalesce(r.original_plan_revision::text,''), 'rateRevision', coalesce(r.original_rate_revision::text,''), 'componentId',
      coalesce(r.original_component_id::text,''),
    'currency', r.original_currency, 'frequency', r.original_frequency, 'unit', r.original_unit,
    'componentName', r.original_component_name, 'amount', r.original_amount::text)) ||
   CASE WHEN r.has_original_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.allowance_event_quote_step c1
     WHERE (c1.instance_id, c1.source_id, c1.version)=(r.instance_id, r.source_id, r.version))) WHEN r.has_original_steps IS FALSE
       THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END)))
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION compensation.allowance_part_original(p compensation.allowance_event_part) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT (jsonb_strip_nulls(jsonb_build_object(
    'from', p.part_from::text, 'until', p.part_until::text, 'assignmentId', p.assignment_id::text,
    'assignmentSource', p.assignment_source::text, 'scopeVersion', p.scope_version::text, 'planSource', p.plan_source::text,
    'entitlement', p.entitlement, 'mode', p.mode, 'issue', p.issue)) ||
   jsonb_build_object('quote', (jsonb_strip_nulls(jsonb_build_object(
    'awardId', coalesce(p.quote_award_id::text,''), 'revision', coalesce(p.quote_revision::text,''), 'planId',
      coalesce(p.quote_plan_id::text,''),
    'planRevision', coalesce(p.quote_plan_revision::text,''), 'rateRevision', coalesce(p.quote_rate_revision::text,''), 'componentId',
      coalesce(p.quote_component_id::text,''),
    'currency', p.quote_currency, 'frequency', p.quote_frequency, 'unit', p.quote_unit,
    'componentName', p.quote_component_name, 'amount', p.quote_amount::text)) ||
   CASE WHEN p.has_quote_steps THEN jsonb_build_object('appliedSteps',(SELECT coalesce(jsonb_agg(c1.step ORDER BY c1.step_ordinal),
     '[]'::jsonb) FROM compensation.allowance_part_quote_step c1
     WHERE (c1.instance_id, c1.source_id, c1.version, c1.part_ordinal)=(p.instance_id, p.source_id, p.version, p.part_ordinal)))
       WHEN p.has_quote_steps IS FALSE THEN jsonb_build_object('appliedSteps',NULL) ELSE '{}'::jsonb END)))
$$;
-- +goose StatementEnd
CREATE INDEX event_part_assignment_period ON compensation.allowance_event_part(instance_id,assignment_id,part_from,part_until);
-- +goose Down
SELECT 1/0;
