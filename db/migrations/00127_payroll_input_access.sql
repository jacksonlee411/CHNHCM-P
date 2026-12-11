-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
  'payroll_source_assignment'));

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_payroll_input_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action='payroll.rule.read' THEN scope_kind='payroll_attribution' AND scope_id=instance_id
   AND read_fields=ARRAY['payrollRule'] AND cardinality(write_fields)=0
 WHEN action='payroll.rule.maintain' THEN scope_kind='payroll_attribution' AND scope_id=instance_id
   AND cardinality(read_fields)=0 AND write_fields=ARRAY['payrollRule']
 WHEN action='payroll.input.read' THEN scope_kind='payroll_attribution' AND scope_id=instance_id
   AND cardinality(read_fields)>0 AND read_fields<@ARRAY['inputOperation','inputAmount','quantity','inputUnit','inputRate','inputTarget']
   AND cardinality(write_fields)=0
 WHEN action IN ('payroll.input.submit','payroll.input.correct') THEN scope_kind='payroll_attribution' AND scope_id=instance_id
   AND cardinality(read_fields)=0 AND cardinality(write_fields)>0
   AND write_fields<@ARRAY['inputOperation','inputAmount','quantity','inputUnit','inputRate','inputTarget']
   AND (action<>'payroll.input.submit' OR write_fields@>ARRAY['inputOperation'])
 WHEN action='payroll.input.withdraw' THEN scope_kind='payroll_attribution' AND scope_id=instance_id
   AND cardinality(read_fields)=0 AND cardinality(write_fields)=0
 WHEN action IN ('worktime.attendance.read','worktime.absence.read') THEN scope_kind IN ('enterprise','payroll_source_assignment')
   AND read_fields@>ARRAY['quantity'] AND read_fields<@ARRAY['quantity','workDates','sourceAudit'] AND cardinality(write_fields)=0
 WHEN action='benefits.deduction.read' THEN scope_kind IN ('enterprise','payroll_source_assignment')
   AND read_fields@>ARRAY['deductionAmount'] AND read_fields<@ARRAY['deductionAmount','sourceAudit'] AND cardinality(write_fields)=0
 WHEN action IN ('worktime.attendance.withdraw','worktime.absence.withdraw','benefits.deduction.withdraw') THEN
   scope_kind IN ('enterprise','payroll_source_assignment') AND cardinality(read_fields)=0 AND cardinality(write_fields)=0
 WHEN action IN ('benefits.deduction.confirm','benefits.deduction.correct') THEN
   scope_kind IN ('enterprise','payroll_source_assignment') AND cardinality(read_fields)=0 AND write_fields=ARRAY['deductionAmount']
 WHEN scope_kind='payroll_source_assignment' THEN false
 ELSE access.valid_pre_payroll_input_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
