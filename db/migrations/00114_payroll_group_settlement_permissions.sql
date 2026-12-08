-- +goose Up
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_group_settlement_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN scope_kind='payroll_attribution' AND action IN ('payroll.seal','payroll.publish')
 THEN scope_id=instance_id AND read_fields=ARRAY['amount'] AND cardinality(write_fields)=0
 ELSE access.valid_pre_group_settlement_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
