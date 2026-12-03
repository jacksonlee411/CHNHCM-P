-- +goose Up
-- No existing directed grant or role-effective record is rewritten.
ALTER TABLE access.query_target ADD COLUMN pay_scope jsonb,
 DROP CONSTRAINT query_target_check, DROP CONSTRAINT query_target_check2,
 ADD CONSTRAINT pay_scope_predicate CHECK (
 (pay_scope IS NULL AND (purpose <> 'basepay' OR assignment_id IS NOT NULL)
 AND (purpose='directory' OR (NOT denied AND source_version IS NULL AND item_id IS NULL)))
 OR (pay_scope IS NOT NULL AND purpose='basepay' AND assignment_id IS NULL AND plan_id IS NULL
 AND employer_id IS NULL AND department_id IS NULL AND person_ids IS NULL
 AND source_version IS NULL AND item_id IS NULL AND selected_version IS NULL
 AND jsonb_typeof(pay_scope)='object' AND pay_scope ?& ARRAY['departments','grades','plans','planMode']
 AND jsonb_array_length(pay_scope->'departments')>0 AND jsonb_typeof(pay_scope->'grades')='array'
 AND ((pay_scope->>'planMode'='list' AND jsonb_array_length(pay_scope->'plans')>0)
 OR (pay_scope->>'planMode'='all' AND pay_scope->'plans'='[]'::jsonb))));
ALTER TABLE access.management_mandate ADD COLUMN pay_scope jsonb;

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_pay_scope_permission;
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS
 'SELECT access.valid_pre_pay_scope_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 OR (scope_kind=''enterprise'' AND action IN (''basepay.first'',''basepay.adjust'',''basepay.correct'',''basepay.withdraw'',''basepay.use'')
 AND cardinality(write_fields)>0 AND write_fields <@ ARRAY[''amount'',''planId'',''componentId'',''effectiveDate'',''reason'',''note'']
 AND read_fields <@ ARRAY[''amount''])';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.check_query_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actions text[]; family text; origin text; target access.query_target;
BEGIN
 SELECT r.actions,a.purpose,a.source INTO STRICT actions,family,origin FROM access.policy_version r,access.grant_assignment a
 WHERE (r.instance_id,r.kind,r.version_id)=(NEW.instance_id,'role',NEW.role_id)
 AND (a.instance_id,a.grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT * INTO target FROM access.query_target WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 IF target.pay_scope IS NOT NULL THEN
  IF family<>'basepay' OR origin NOT IN ('duty','proxy') OR NOT actions <@ ARRAY['basepay.first','basepay.adjust','basepay.correct','basepay.withdraw','basepay.use'] THEN
   RAISE EXCEPTION 'invalid salary duty binding' USING ERRCODE='23514';
  END IF;
 ELSIF target.grant_id IS NOT NULL OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1) IN ('directory','employment','basepay')) THEN
  IF target.grant_id IS NULL OR target.purpose<>family OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1)<>family)
   OR (origin IN ('duty','proxy') AND (target.selected_version IS NULL OR (family='directory' AND cardinality(target.person_ids) IS DISTINCT FROM 1)
      OR (family<>'directory' AND target.assignment_id IS NULL))) THEN
   RAISE EXCEPTION 'incomplete directed grant %', NEW.grant_id USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
SELECT 1/0;
