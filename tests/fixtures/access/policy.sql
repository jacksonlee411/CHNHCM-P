-- Disposable test databases only. Business regression cases describe concrete
-- permissions with this projection. Every edit creates real policy versions
-- and a real revision, so the product Guard exercises the production schema.
CREATE OR REPLACE VIEW access.subject_grant AS
 SELECT instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields
 FROM access.bound_permission WHERE purpose NOT IN ('directory','employment','basepay');
CREATE OR REPLACE FUNCTION access.edit_fixture_grant() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v uuid:=gen_random_uuid(); n bigint; op text;
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE access.grant_assignment SET revision=revision+1
   WHERE instance_id=OLD.instance_id AND grant_id=OLD.grant_id RETURNING revision INTO STRICT n;
  INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation)
   SELECT instance_id,grant_id,n,role_id,scope_id,fields_id,'revoke' FROM access.grant_revision
   WHERE instance_id=OLD.instance_id AND grant_id=OLD.grant_id AND revision=n-1;
  RETURN OLD;
 END IF;
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,actions)
  VALUES(NEW.instance_id,'role',v,v,1,ARRAY[NEW.action]);
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,scope_kind,scope_id)
  VALUES(NEW.instance_id,'scope',v,v,1,NEW.scope_kind,NEW.scope_id);
 INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,read_fields,write_fields)
  VALUES(NEW.instance_id,'fields',v,v,1,NEW.read_fields,NEW.write_fields);
 INSERT INTO access.grant_assignment(instance_id,grant_id,principal_id,source,purpose,revision)
 VALUES(NEW.instance_id,NEW.grant_id,NEW.principal_id,'development',split_part(NEW.action,'.',1),1)
 ON CONFLICT(instance_id,grant_id) DO UPDATE SET revision=access.grant_assignment.revision+1
 RETURNING revision INTO n;
 op:=CASE WHEN n=1 THEN 'issue' ELSE 'adopt' END;
 INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation)
 VALUES(NEW.instance_id,NEW.grant_id,n,v,v,v,op);
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER edit_fixture INSTEAD OF INSERT OR UPDATE OR DELETE ON access.subject_grant
 FOR EACH ROW EXECUTE FUNCTION access.edit_fixture_grant();

-- The disposable fixture accepts historical policy examples. Runtime readers and
-- the administrator API use the versioned authority and never install these views.
CREATE OR REPLACE VIEW access.fixture_person_grant AS
 SELECT * FROM access.person_grant
 UNION ALL SELECT instance_id,principal_id,grant_id,'read','directory',read_fields,source_version,person_ids,denied,valid_until,item_id
 FROM access.query_permission WHERE action='directory.read';
CREATE OR REPLACE VIEW access.fixture_employment_grant AS
 SELECT * FROM access.employment_grant
 UNION ALL SELECT instance_id,principal_id,grant_id,split_part(action,'.',2),read_fields,person_ids[1],employer_id,department_id,valid_until
 FROM access.query_permission WHERE purpose='employment' AND assignment_id IS NULL;
CREATE OR REPLACE VIEW access.fixture_base_pay_grant AS
 SELECT instance_id,principal_id,assignment_id,split_part(action,'.',2) action,plan_id FROM access.query_permission WHERE purpose='basepay';
CREATE OR REPLACE FUNCTION access.edit_fixture_query() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE original uuid; next_rev bigint; i uuid; p uuid; gid uuid; op text; fs text[]; ids uuid[];
 employer uuid; department uuid; term uuid; plan uuid; deny boolean:=false; src uuid; item uuid; expiry timestamptz;
BEGIN
 IF TG_OP<>'INSERT' THEN
  i:=OLD.instance_id; p:=OLD.principal_id;
  CASE TG_TABLE_NAME
  WHEN 'fixture_person_grant' THEN
   IF (OLD.action,OLD.purpose)=('read','directory') THEN original:=OLD.grant_id;
   ELSE DELETE FROM access.person_grant WHERE (instance_id,principal_id,grant_id)=(i,p,OLD.grant_id); END IF;
  WHEN 'fixture_employment_grant' THEN
   IF OLD.action IN ('read','directory') THEN original:=OLD.grant_id;
   ELSE DELETE FROM access.employment_grant WHERE (instance_id,grant_id)=(i,OLD.grant_id); END IF;
  ELSE SELECT grant_id INTO STRICT original FROM access.query_permission WHERE instance_id=i AND principal_id=p AND assignment_id=OLD.assignment_id
   AND action='basepay.'||OLD.action AND plan_id IS NOT DISTINCT FROM OLD.plan_id;
  END CASE;
  IF original IS NOT NULL THEN
   UPDATE access.grant_assignment SET revision=revision+1 WHERE (instance_id,grant_id)=(i,original) RETURNING revision INTO STRICT next_rev;
   INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation)
   SELECT i,original,next_rev,role_id,scope_id,fields_id,'revoke' FROM access.grant_revision WHERE (instance_id,grant_id,revision)=(i,original,next_rev-1);
   UPDATE access.policy_guard SET policy_no=policy_no+1 WHERE (instance_id,principal_id)=(i,p);
  END IF;
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 i:=NEW.instance_id; p:=NEW.principal_id;
 CASE TG_TABLE_NAME
 WHEN 'fixture_person_grant' THEN
  gid:=coalesce(NEW.grant_id,gen_random_uuid());deny:=coalesce(NEW.denied,false);
  IF (NEW.action,NEW.purpose)<>('read','directory') THEN
   INSERT INTO access.person_grant VALUES(i,p,gid,NEW.action,NEW.purpose,NEW.fields,NEW.source_version,NEW.person_ids,deny,NEW.expires_at,NEW.item_id);
   RETURN NEW;
  END IF;
  op:='directory.read';fs:=NEW.fields;ids:=NEW.person_ids;src:=NEW.source_version;item:=NEW.item_id;expiry:=NEW.expires_at;
 WHEN 'fixture_employment_grant' THEN
  gid:=coalesce(NEW.grant_id,gen_random_uuid());
  IF NEW.action NOT IN ('read','directory') THEN
   INSERT INTO access.employment_grant VALUES(i,p,gid,NEW.action,NEW.fields,NEW.person_id,NEW.employer_id,NEW.department_id,NEW.expires_at);
   RETURN NEW;
  END IF;
  op:='employment.'||NEW.action; fs:=NEW.fields;ids:=CASE WHEN NEW.person_id IS NOT NULL THEN ARRAY[NEW.person_id] END;
  employer:=NEW.employer_id; department:=NEW.department_id;expiry:=NEW.expires_at;
 ELSE gid:=gen_random_uuid();op:='basepay.'||NEW.action;term:=NEW.assignment_id;plan:=NEW.plan_id;fs:=ARRAY['amount'];
 END CASE;
 IF EXISTS(SELECT FROM access.grant_assignment WHERE instance_id=i AND grant_id=gid) THEN gid:=gen_random_uuid(); END IF;
 PERFORM access.import_query_grant(i,p,gid,'development',op,fs,ids,employer,department,term,plan,deny,src,item,expiry);
 UPDATE access.policy_guard SET policy_no=policy_no+1 WHERE (instance_id,principal_id)=(i,p);
 IF TG_TABLE_NAME<>'fixture_base_pay_grant' THEN NEW.grant_id:=gid; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER edit_query INSTEAD OF INSERT OR UPDATE OR DELETE ON access.fixture_person_grant FOR EACH ROW EXECUTE FUNCTION access.edit_fixture_query();
CREATE OR REPLACE TRIGGER edit_query INSTEAD OF INSERT OR UPDATE OR DELETE ON access.fixture_employment_grant FOR EACH ROW EXECUTE FUNCTION access.edit_fixture_query();
CREATE OR REPLACE TRIGGER edit_query INSTEAD OF INSERT OR UPDATE OR DELETE ON access.fixture_base_pay_grant FOR EACH ROW EXECUTE FUNCTION access.edit_fixture_query();
