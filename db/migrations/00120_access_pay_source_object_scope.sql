-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade'));

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_pay_source_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN scope_kind IN ('compplan','graderate','grade')
 THEN action IN (scope_kind||'.read',scope_kind||'.history.read') AND cardinality(read_fields)>0 AND cardinality(write_fields)=0
 AND access.valid_pre_pay_source_permission(instance_id,'enterprise',scope_id,action,read_fields,write_fields)
 ELSE access.valid_pre_pay_source_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
