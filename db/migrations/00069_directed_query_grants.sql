-- +goose Up
LOCK TABLE access.person_grant,access.employment_grant,access.base_pay_grant IN ACCESS EXCLUSIVE MODE;

ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer'));

-- One immutable predicate belongs to one grant, also when its reusable role is adopted again.
CREATE TABLE access.query_target (
 instance_id uuid NOT NULL, grant_id uuid NOT NULL, purpose text NOT NULL CHECK(purpose IN ('directory','employment','basepay')),
 person_ids uuid[], employer_id uuid, department_id uuid, assignment_id uuid, plan_id uuid,
 denied boolean NOT NULL DEFAULT false, source_version uuid, item_id uuid, selected_version uuid,
 PRIMARY KEY(instance_id,grant_id), FOREIGN KEY(instance_id,grant_id) REFERENCES access.grant_assignment,
 CHECK(purpose='directory' OR (NOT denied AND source_version IS NULL AND item_id IS NULL)),
 CHECK(purpose='basepay' OR plan_id IS NULL), CHECK(purpose<>'basepay' OR assignment_id IS NOT NULL),
 CHECK(purpose<>'directory' OR (assignment_id IS NULL AND department_id IS NULL AND employer_id IS NULL))
);
CREATE TRIGGER immutable_query_target BEFORE UPDATE OR DELETE ON access.query_target
 FOR EACH ROW EXECUTE FUNCTION access.protect_security_event();
GRANT SELECT,INSERT ON access.query_target TO chnhcm_app;

-- Keep the deployed checks for every pre-existing business action.
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_object_permission;
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS
 'SELECT CASE WHEN split_part(action,''.'',1) IN (''directory'',''employment'',''basepay'')
 THEN scope_kind IN (''instance'',''enterprise'',''department'',''person'',''employer'') AND cardinality(write_fields)=0
 AND action IN (''directory.read'',''employment.read'',''employment.directory'',''basepay.read'',''basepay.history'',''basepay.first'',''basepay.adjust'',''basepay.correct'',''basepay.withdraw'',''basepay.use'')
 ELSE access.valid_object_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END';

-- +goose StatementBegin
CREATE FUNCTION access.check_query_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actions text[]; family text; origin text; target access.query_target;
BEGIN
 SELECT r.actions,a.purpose,a.source INTO STRICT actions,family,origin FROM access.policy_version r,access.grant_assignment a
 WHERE (r.instance_id,r.kind,r.version_id)=(NEW.instance_id,'role',NEW.role_id)
 AND (a.instance_id,a.grant_id)=(NEW.instance_id,NEW.grant_id);
 SELECT * INTO target FROM access.query_target WHERE (instance_id,grant_id)=(NEW.instance_id,NEW.grant_id);
 IF target.grant_id IS NOT NULL OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1) IN ('directory','employment','basepay')) THEN
  IF target.grant_id IS NULL OR target.purpose<>family OR EXISTS(SELECT FROM unnest(actions) op WHERE split_part(op,'.',1)<>family)
   OR (origin IN ('duty','proxy') AND (target.selected_version IS NULL OR (family='directory' AND cardinality(target.person_ids) IS DISTINCT FROM 1)
      OR (family<>'directory' AND target.assignment_id IS NULL))) THEN
   RAISE EXCEPTION 'incomplete directed grant %', NEW.grant_id USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER check_query_binding BEFORE INSERT ON access.grant_revision FOR EACH ROW EXECUTE FUNCTION access.check_query_binding();
CREATE VIEW access.query_permission AS
 SELECT b.*,t.person_ids,t.employer_id,t.department_id,t.assignment_id,t.plan_id,t.denied,t.source_version,t.item_id
 FROM access.bound_permission b JOIN access.query_target t USING(instance_id,grant_id) WHERE b.purpose=t.purpose;
GRANT SELECT ON access.query_permission TO chnhcm_app;

-- Imported rows have no recorded grantor or issue time. This loader is restricted to the upgrader and explicit fixture setup.
-- +goose StatementBegin
CREATE FUNCTION access.import_query_grant(inst uuid,subject uuid,id uuid,origin text,op text,fields text[],ids uuid[],
 employer uuid,department uuid,term uuid,plan uuid,deny boolean,src uuid,item uuid,expiry timestamptz) RETURNS void LANGUAGE plpgsql AS $$
DECLARE family text:=split_part(op,'.',1);
BEGIN
 IF origin NOT IN ('migration','development') THEN RAISE EXCEPTION 'invalid import origin'; END IF;
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,actions)
 VALUES(inst,'role',id,id,1,ARRAY[op]);
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,scope_kind,scope_id)
 VALUES(inst,'scope',id,id,1,'instance',inst);
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,read_fields,write_fields)
 VALUES(inst,'fields',id,id,1,fields,'{}');
 INSERT INTO access.grant_assignment(instance_id,principal_id,grant_id,source,purpose,valid_until,revision)
 VALUES(inst,subject,id,origin,family,expiry,1);
 INSERT INTO access.query_target(instance_id,grant_id,purpose,person_ids,employer_id,department_id,assignment_id,plan_id,denied,source_version,item_id)
 VALUES(inst,id,family,ids,employer,department,term,plan,deny,src,item);
 INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation) VALUES(inst,id,1,id,id,id,'issue');
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION access.import_query_grant(uuid,uuid,uuid,text,text,text[],uuid[],uuid,uuid,uuid,uuid,boolean,uuid,uuid,timestamptz) FROM PUBLIC;

CREATE TEMP TABLE original_query_grants ON COMMIT DROP AS
 SELECT instance_id,principal_id,grant_id,'directory.read' op,fields,person_ids,NULL::uuid employer_id,NULL::uuid department_id,
 NULL::uuid assignment_id,NULL::uuid plan_id,denied,source_version,item_id,expires_at FROM access.person_grant WHERE (action,purpose)=('read','directory')
 UNION ALL SELECT instance_id,principal_id,grant_id,'employment.'||action,fields,CASE WHEN person_id IS NOT NULL THEN ARRAY[person_id] END,
 employer_id,department_id,NULL,NULL,false,NULL,NULL,expires_at FROM access.employment_grant WHERE action IN ('read','directory')
 UNION ALL SELECT instance_id,principal_id,md5(concat_ws('/','basepay',instance_id,principal_id,assignment_id,action,coalesce(plan_id::text,'*')))::uuid,
 'basepay.'||action,ARRAY['amount'],NULL,NULL,NULL,assignment_id,plan_id,false,NULL,NULL,NULL FROM access.base_pay_grant;
SELECT access.import_query_grant(instance_id,principal_id,grant_id,'migration',op,fields,person_ids,employer_id,department_id,
 assignment_id,plan_id,denied,source_version,item_id,expires_at) FROM original_query_grants;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(WITH migrated AS (SELECT instance_id,principal_id,grant_id,action,read_fields,person_ids,employer_id,department_id,
 assignment_id,plan_id,denied,source_version,item_id,valid_until FROM access.query_permission)
 (TABLE original_query_grants EXCEPT ALL TABLE migrated) UNION ALL (TABLE migrated EXCEPT ALL TABLE original_query_grants)) THEN
 RAISE EXCEPTION 'directed grant conversion changed source rights';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE access.person_grant DISABLE TRIGGER guard_person_grant;
ALTER TABLE access.employment_grant DISABLE TRIGGER guard_employment_grant;
DELETE FROM access.person_grant WHERE (action,purpose)=('read','directory');
DELETE FROM access.employment_grant WHERE action IN ('read','directory');
ALTER TABLE access.person_grant ENABLE TRIGGER guard_person_grant;
ALTER TABLE access.employment_grant ENABLE TRIGGER guard_employment_grant;
ALTER TABLE access.person_grant ADD CONSTRAINT directory_grants_moved CHECK((action,purpose)<>('read','directory'));
ALTER TABLE access.employment_grant ADD CONSTRAINT employment_query_grants_moved CHECK(action NOT IN ('read','directory'));
DROP TABLE access.base_pay_grant;
ANALYZE access.grant_assignment;
ANALYZE access.query_target;
-- +goose Down
SELECT 1/0;
