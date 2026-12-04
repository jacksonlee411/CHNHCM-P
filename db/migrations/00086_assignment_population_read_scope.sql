-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer','payroll_member','payroll_group','payroll_attribution','assignment_population'));
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_population_permission;
-- +goose StatementBegin
CREATE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN scope_kind='assignment_population' THEN scope_id=instance_id AND cardinality(write_fields)=0 AND
 ((action IN ('employment.read','employment.directory') AND read_fields @> ARRAY['arrangement','basis'] AND read_fields <@ ARRAY['arrangement','basis'])
 OR ((action='basepay.read' OR (action='basepay.history' AND 'awardHistory'=ANY(read_fields))) AND read_fields @> ARRAY['amount'] AND read_fields <@ ARRAY['amount','awardHistory']))
 ELSE access.valid_pre_population_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd
ALTER TABLE access.query_target DROP CONSTRAINT pay_scope_predicate,
 ADD CONSTRAINT pay_scope_predicate CHECK (
 (pay_scope IS NULL AND (purpose <> 'basepay' OR assignment_id IS NOT NULL)
 AND (purpose='directory' OR (NOT denied AND source_version IS NULL AND item_id IS NULL)))
 OR (pay_scope IS NOT NULL AND assignment_id IS NULL AND plan_id IS NULL
 AND employer_id IS NULL AND department_id IS NULL AND person_ids IS NULL
 AND source_version IS NULL AND item_id IS NULL AND selected_version IS NULL
 AND jsonb_typeof(pay_scope)='object' AND pay_scope ?& ARRAY['departments','grades','plans','planMode']
 AND jsonb_array_length(pay_scope->'departments')>0 AND jsonb_typeof(pay_scope->'grades')='array'
 AND ((purpose IN ('employment','basepay') AND NOT denied AND pay_scope->>'planMode'='none' AND pay_scope->'plans'='[]'::jsonb)
 OR (purpose='basepay' AND ((pay_scope->>'planMode'='list' AND jsonb_array_length(pay_scope->'plans')>0)
 OR (pay_scope->>'planMode'='all' AND pay_scope->'plans'='[]'::jsonb))))));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.check_query_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actions text[]; family text; origin text; target access.query_target; population boolean;
BEGIN
 SELECT r.actions,a.purpose,a.source INTO STRICT actions,family,origin FROM access.policy_version r,access.grant_assignment a
 WHERE (r.instance_id,r.kind,r.version_id)=(NEW.instance_id,'role',NEW.role_id)
 AND (a.instance_id,a.grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT * INTO target FROM access.query_target WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT scope_kind='assignment_population' INTO STRICT population FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF population OR target.pay_scope->>'planMode'='none' THEN
  IF NOT population OR (target.pay_scope->>'planMode') IS DISTINCT FROM 'none' OR target.purpose<>family
     OR origin NOT IN ('duty','proxy') OR NOT ((family='employment' AND actions @> ARRAY['employment.read','employment.directory'] AND actions <@ ARRAY['employment.read','employment.directory'])
     OR (family='basepay' AND 'basepay.read'=ANY(actions) AND actions <@ ARRAY['basepay.read','basepay.history'])) THEN
   RAISE EXCEPTION 'incomplete assignment population' USING ERRCODE='23514';
  END IF;
 ELSIF target.pay_scope IS NOT NULL THEN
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
-- +goose StatementBegin
CREATE FUNCTION access.check_population_mandate() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE population boolean;
BEGIN
 SELECT scope_kind='assignment_population' INTO STRICT population FROM access.policy_version
 WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',NEW.scope_id);
 IF population IS DISTINCT FROM coalesce(NEW.pay_scope->>'planMode'='none',false) OR
 (population AND NOT coalesce(jsonb_array_length(NEW.pay_scope->'departments')>0 AND jsonb_typeof(NEW.pay_scope->'grades')='array' AND NEW.pay_scope->'plans'='[]'::jsonb,false))
 THEN RAISE EXCEPTION 'incomplete assignment population mandate' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER population_mandate BEFORE INSERT ON access.management_mandate FOR EACH ROW EXECUTE FUNCTION access.check_population_mandate();
-- +goose Down
SELECT 1/0;
