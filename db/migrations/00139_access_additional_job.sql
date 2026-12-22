-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
  'payroll_source_assignment','benefit_enrollment_person','direct_hire',
  'tax_principal','contribution_principal','tax_withholding','tax_withholding_all','contribution_account','contribution_account_all','additional_job')),
 ADD CONSTRAINT additional_job_key CHECK
 (scope_kind <> 'additional_job' OR (scope_id IS NOT NULL AND scope_id=version_id));

-- Reuse the immutable person, employer and department detail from 00133.
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_additional_job_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN scope_kind='additional_job' OR action LIKE 'assignment.additional.%'
 THEN COALESCE(scope_kind='additional_job' AND scope_id IS NOT NULL AND cardinality(write_fields)=0
   AND CASE action
     WHEN 'assignment.additional.job' THEN cardinality(read_fields)=4 AND read_fields @> ARRAY['arrangement','basis','department','job']
     WHEN 'assignment.additional.target' THEN cardinality(read_fields)=2 AND read_fields @> ARRAY['arrangement','basis']
     ELSE false END, false)
 ELSE access.valid_pre_additional_job_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
