-- +goose Up
-- Keep all published grants and policy versions unchanged. A personal-only
-- field set is still valid, but cannot authorize a two-amount command.
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[])
 RENAME TO valid_pre_benefit_employer_amount_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action IN ('benefits.deduction.read','benefits.deduction.confirm','benefits.deduction.correct','benefits.deduction.withdraw')
 THEN COALESCE(scope_kind IN ('enterprise','payroll_source_assignment') AND scope_id IS NOT NULL AND
   CASE action
   WHEN 'benefits.deduction.read' THEN
     cardinality(write_fields)=0 AND read_fields@>ARRAY['deductionAmount']
     AND read_fields<@ARRAY['deductionAmount','employerAmount','sourceAudit']
     -- Keep 00127's set semantics on already admissible personal reads.
     AND (NOT ('employerAmount'=ANY(read_fields)) OR
          cardinality(read_fields)=2+('sourceAudit'=ANY(read_fields))::int)
   WHEN 'benefits.deduction.withdraw' THEN cardinality(read_fields)=0 AND cardinality(write_fields)=0
   ELSE cardinality(read_fields)=0 AND
     (write_fields=ARRAY['deductionAmount'] OR
      (cardinality(write_fields)=2 AND write_fields@>ARRAY['deductionAmount','employerAmount']))
   END, false)
 WHEN action LIKE 'benefits.deduction.%' OR 'employerAmount'=ANY(read_fields) OR 'employerAmount'=ANY(write_fields) THEN false
 ELSE access.valid_pre_benefit_employer_amount_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
