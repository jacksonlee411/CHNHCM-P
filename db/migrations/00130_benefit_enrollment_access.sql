-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
  'payroll_source_assignment','benefit_enrollment_person'));

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_benefit_enrollment_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action LIKE 'benefits.enrollment.%' AND (scope_kind IS DISTINCT FROM 'benefit_enrollment_person' OR scope_id IS NULL) THEN false
 WHEN action='benefits.enrollment.read' THEN cardinality(write_fields)=0
   AND read_fields@>ARRAY['enrollmentOption','enrollmentPeriod']
   AND read_fields<@ARRAY['enrollmentOption','enrollmentPeriod','enrollmentAudit']
   AND cardinality(read_fields)=CASE WHEN 'enrollmentAudit'=ANY(read_fields) THEN 3 ELSE 2 END
 WHEN action='benefits.enrollment.create' THEN cardinality(read_fields)=0 AND cardinality(write_fields)=2
   AND write_fields@>ARRAY['enrollmentOption','enrollmentPeriod']
 WHEN action='benefits.enrollment.correct' THEN cardinality(read_fields)=0 AND write_fields=ARRAY['enrollmentPeriod']
 WHEN action='benefits.enrollment.delete' THEN cardinality(read_fields)=0 AND cardinality(write_fields)=0
 WHEN scope_kind='benefit_enrollment_person' OR action LIKE 'benefits.enrollment.%' THEN false
 ELSE access.valid_pre_benefit_enrollment_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
