-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer','payroll_member','payroll_group','payroll_attribution'));
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_attribution_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN scope_kind='payroll_attribution' THEN
 scope_id=instance_id AND action IN ('payroll.read','payroll.run') AND read_fields <@ ARRAY['amount'] AND cardinality(write_fields)=0
 ELSE access.valid_pre_attribution_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION access.valid_attribution(v jsonb) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT coalesce(jsonb_typeof(v)='object' AND (v#>>'{payer,id}')::uuid IS NOT NULL
 AND (v#>>'{definition,id}')::uuid IS NOT NULL AND jsonb_typeof(v->'groups')='array'
 AND (SELECT count(*)>0 AND count(*)=count(DISTINCT (g->>'id')::uuid) FROM jsonb_array_elements(v->'groups') g),false)
$$;
-- +goose StatementEnd
ALTER TABLE access.grant_assignment ADD COLUMN attribution jsonb CHECK(access.valid_attribution(attribution) AND purpose='payroll' AND source IN ('duty','proxy') OR attribution IS NULL);
ALTER TABLE access.management_mandate ADD COLUMN attribution jsonb CHECK(access.valid_attribution(attribution));
-- +goose StatementBegin
CREATE FUNCTION access.check_attribution_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE scoped boolean; selected boolean;
BEGIN
 SELECT scope_kind='payroll_attribution' INTO STRICT scoped FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF TG_TABLE_NAME='grant_revision' THEN
 SELECT attribution IS NOT NULL INTO STRICT selected FROM access.grant_assignment WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 ELSE
 selected := NEW.attribution IS NOT NULL;
 END IF;
 IF scoped<>selected THEN RAISE EXCEPTION 'payroll attribution must match the issued scope' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER attribution_binding BEFORE INSERT ON access.grant_revision FOR EACH ROW EXECUTE FUNCTION access.check_attribution_binding();
CREATE TRIGGER attribution_binding BEFORE INSERT ON access.management_mandate FOR EACH ROW EXECUTE FUNCTION access.check_attribution_binding();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.protect_management_mandate() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL
    OR to_jsonb(NEW)-'revoked_at' <> to_jsonb(OLD)-'revoked_at' THEN
  RAISE EXCEPTION 'management mandate terms are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
SELECT 1/0;
