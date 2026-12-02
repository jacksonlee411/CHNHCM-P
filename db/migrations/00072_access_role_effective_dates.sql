-- +goose Up
CREATE TABLE access.role_identity (
 instance_id uuid NOT NULL, role_id uuid NOT NULL,
 PRIMARY KEY(instance_id,role_id)
);
CREATE TABLE access.role_record (
 instance_id uuid NOT NULL, role_id uuid NOT NULL, record_id uuid NOT NULL,
 effective_on date NOT NULL, config_id uuid NOT NULL, inactive boolean NOT NULL DEFAULT false,
 kind text GENERATED ALWAYS AS ('role'::text) STORED,
 PRIMARY KEY(instance_id,role_id,record_id), UNIQUE(instance_id,role_id,effective_on),
 FOREIGN KEY(instance_id,role_id) REFERENCES access.role_identity,
 FOREIGN KEY(instance_id,kind,config_id) REFERENCES access.policy_version
);
CREATE TABLE access.role_record_history (
 instance_id uuid NOT NULL, role_id uuid NOT NULL, record_id uuid NOT NULL,
 config_id uuid NOT NULL, effective_on date NOT NULL, inactive boolean NOT NULL DEFAULT false, operation text NOT NULL
 CHECK(operation IN ('cutover','add','correct','delete')), actor_id uuid, request_id uuid,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,config_id,operation),
 FOREIGN KEY(instance_id,role_id) REFERENCES access.role_identity
);
-- A publication time or a version number does not establish the first effective date.
CREATE TEMP TABLE managed_role_choices ON COMMIT DROP AS
 SELECT v.instance_id,v.definition_id,v.version_id,p.scope_id,p.fields_id,v.disabled_at
 FROM access.policy_version v JOIN access.management_publication p USING(instance_id,kind,version_id)
 WHERE v.kind='role';
CREATE TEMP TABLE live_role_bindings ON COMMIT DROP AS
 SELECT a.instance_id,b.role_id,b.scope_id,b.fields_id,a.purpose,'grant/'||a.grant_id||'/'||a.revision||'/'||b.role_id||'/'||b.scope_id||'/'||b.fields_id AS binding
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 WHERE b.operation<>'revoke' AND (a.valid_until IS NULL OR a.valid_until>statement_timestamp())
 UNION ALL SELECT instance_id,role_id,scope_id,fields_id,'mandate','mandate/'||id||'/'||role_id||'/'||scope_id||'/'||fields_id FROM access.management_mandate
 WHERE revoked_at IS NULL AND (valid_until IS NULL OR valid_until>statement_timestamp());
CREATE TABLE access.role_cutover (
 instance_id uuid NOT NULL,role_id uuid NOT NULL,config_id uuid NOT NULL,bindings text[] NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),database_operator name NOT NULL DEFAULT session_user,
 PRIMARY KEY(instance_id,role_id)
);
INSERT INTO access.role_cutover(instance_id,role_id,config_id,bindings)
 SELECT "instanceId","roleId","configId",bindings FROM jsonb_to_recordset(
 coalesce(nullif(current_setting('chnhcm.role_cutover',true),''),'[]')::jsonb)
 AS choice("instanceId" uuid,"roleId" uuid,"configId" uuid,bindings text[]);
-- +goose StatementBegin
DO $$
DECLARE conflict uuid;
BEGIN
 IF EXISTS(SELECT FROM access.role_cutover d WHERE NOT EXISTS(SELECT FROM managed_role_choices c
  WHERE (c.instance_id,c.definition_id,c.version_id)=(d.instance_id,d.role_id,d.config_id) AND c.disabled_at IS NULL)
  OR ARRAY(SELECT DISTINCT unnest(d.bindings) ORDER BY 1) IS DISTINCT FROM ARRAY(SELECT b.binding FROM live_role_bindings b JOIN managed_role_choices c
    ON (c.instance_id,c.version_id)=(b.instance_id,b.role_id) WHERE (c.instance_id,c.definition_id)=(d.instance_id,d.role_id) ORDER BY b.binding)) THEN
  RAISE EXCEPTION 'the reviewed role or its bindings changed; rerun role-cutover-review';
 END IF;
 SELECT c.definition_id INTO conflict FROM managed_role_choices c JOIN live_role_bindings b
 ON (b.instance_id,b.role_id)=(c.instance_id,c.version_id)
 WHERE NOT EXISTS(SELECT FROM access.role_cutover d WHERE (d.instance_id,d.role_id)=(c.instance_id,c.definition_id)) AND c.disabled_at IS NULL AND (b.fields_id<>c.fields_id OR b.scope_id<>c.scope_id) LIMIT 1;
 IF conflict IS NOT NULL THEN RAISE EXCEPTION 'role % has non-equivalent personal bindings; reconcile the cutover permissions first',conflict; END IF;
 SELECT definition_id INTO conflict FROM managed_role_choices c LEFT JOIN live_role_bindings b
 ON (b.instance_id,b.role_id)=(c.instance_id,c.version_id)
 WHERE NOT EXISTS(SELECT FROM access.role_cutover d WHERE (d.instance_id,d.role_id)=(c.instance_id,c.definition_id))
 GROUP BY c.instance_id,c.definition_id
 HAVING count(DISTINCT c.version_id) FILTER(WHERE b.role_id IS NOT NULL AND c.disabled_at IS NULL)>1
 OR (count(b.role_id) FILTER(WHERE c.disabled_at IS NULL)=0 AND count(DISTINCT c.version_id) FILTER(WHERE c.disabled_at IS NULL)>1)
 OR (count(b.role_id) FILTER(WHERE c.disabled_at IS NOT NULL)>0 AND count(*) FILTER(WHERE c.disabled_at IS NULL)>0)
 LIMIT 1;
 IF conflict IS NOT NULL THEN RAISE EXCEPTION 'role % has conflicting prior configurations; confirm the cutover and reconcile live grants before retrying',conflict; END IF;
END $$;
-- +goose StatementEnd
INSERT INTO access.role_identity SELECT DISTINCT instance_id,definition_id FROM managed_role_choices;
INSERT INTO access.role_record(instance_id,role_id,record_id,effective_on,config_id)
 SELECT DISTINCT ON(c.instance_id,c.definition_id) c.instance_id,c.definition_id,c.version_id,
 (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date,c.version_id
 FROM managed_role_choices c LEFT JOIN live_role_bindings b ON (b.instance_id,b.role_id)=(c.instance_id,c.version_id)
 LEFT JOIN access.role_cutover d ON (d.instance_id,d.role_id)=(c.instance_id,c.definition_id)
 WHERE c.disabled_at IS NULL AND (d.role_id IS NULL OR d.config_id=c.version_id) ORDER BY c.instance_id,c.definition_id,(b.role_id IS NOT NULL) DESC,c.version_id;
INSERT INTO access.role_record_history(instance_id,role_id,record_id,config_id,effective_on,operation)
 SELECT instance_id,role_id,record_id,config_id,effective_on,'cutover' FROM access.role_record;

-- Reviewed choices must still fit every retained personal target and the domain permissions.
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM access.role_cutover d JOIN managed_role_choices chosen ON chosen.instance_id=d.instance_id AND chosen.version_id=d.config_id
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(d.instance_id,'role',d.config_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(d.instance_id,'fields',chosen.fields_id)
 JOIN managed_role_choices old ON (old.instance_id,old.definition_id)=(d.instance_id,d.role_id)
 JOIN live_role_bindings b ON (b.instance_id,b.role_id)=(old.instance_id,old.version_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(b.instance_id,'scope',b.scope_id)
 JOIN access.policy_version target ON (target.instance_id,target.kind,target.version_id)=(chosen.instance_id,'scope',chosen.scope_id)
 CROSS JOIN LATERAL unnest(r.actions) op(action) WHERE ((b.purpose IN ('directory','employment','basepay') OR b.scope_id<>old.scope_id)
 AND (target.scope_kind,target.scope_id) IS DISTINCT FROM (s.scope_kind,s.scope_id)) OR NOT access.valid_permission(d.instance_id,s.scope_kind,s.scope_id,op.action,f.read_fields,f.write_fields)) THEN
 RAISE EXCEPTION 'selected role configuration does not fit an existing personal scope'; END IF;
END $$;
-- +goose StatementEnd
-- A unique start and its next chronological start determine non-overlapping half-open periods.
CREATE VIEW access.role_period AS
 SELECT instance_id,role_id,record_id,config_id,inactive,
 daterange(effective_on,lead(effective_on) OVER(PARTITION BY instance_id,role_id ORDER BY effective_on),'[)') AS period
 FROM access.role_record;
CREATE VIEW access.role_binding_period AS
 SELECT v.instance_id,v.version_id AS original_id,p.config_id,p.period,pub.scope_id,pub.fields_id,original.scope_id AS original_scope
 FROM access.policy_version v JOIN access.role_period p ON (p.instance_id,p.role_id)=(v.instance_id,v.definition_id)
 JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(v.instance_id,'role',p.config_id)
 JOIN access.management_publication original ON (original.instance_id,original.kind,original.version_id)=(v.instance_id,'role',v.version_id)
 WHERE v.kind='role' AND NOT p.inactive
 UNION ALL
 SELECT v.instance_id,v.version_id,v.version_id,daterange(NULL,NULL,'[)'),NULL::uuid,NULL::uuid,NULL::uuid
 FROM access.policy_version v WHERE v.kind='role' AND NOT EXISTS(SELECT FROM access.role_identity i
 WHERE (i.instance_id,i.role_id)=(v.instance_id,v.definition_id));
CREATE VIEW access.grant_configuration_period AS
 SELECT a.instance_id,a.grant_id,a.principal_id,a.purpose,b.operation,rb.period,
 rb.config_id AS role_id,CASE WHEN b.scope_id=rb.original_scope THEN rb.scope_id ELSE b.scope_id END AS scope_id,coalesce(rb.fields_id,b.fields_id) AS fields_id,
 -- A committed immediate grant remains started across small clock corrections.
 -- The original issue time stays on grant_assignment, and future role days still apply.
 greatest(CASE WHEN issued.command->>'StartsOnIssue'='true' THEN NULL ELSE a.valid_from END,
 lower(rb.period)::timestamp AT TIME ZONE 'Asia/Shanghai') AS valid_from,
 least(a.valid_until,upper(rb.period)::timestamp AT TIME ZONE 'Asia/Shanghai') AS valid_until
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(a.instance_id,a.grant_id,1)
 JOIN access.role_binding_period rb ON (rb.instance_id,rb.original_id)=(a.instance_id,b.role_id);
CREATE OR REPLACE VIEW access.bound_permission AS
 SELECT b.instance_id,b.grant_id,b.principal_id,s.scope_kind,s.scope_id,op.action,f.read_fields,f.write_fields,
 b.purpose,b.valid_from,b.valid_until
 FROM access.grant_configuration_period b
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(b.instance_id,'role',b.role_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(b.instance_id,'scope',b.scope_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(b.instance_id,'fields',b.fields_id)
 CROSS JOIN LATERAL unnest(r.actions) op(action)
 WHERE b.operation<>'revoke' AND r.disabled_at IS NULL AND s.disabled_at IS NULL AND f.disabled_at IS NULL
 AND b.period @> (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date;
GRANT SELECT ON access.role_identity,access.role_record,access.role_record_history,access.role_period,
 access.role_binding_period,access.grant_configuration_period TO chnhcm_app;
GRANT INSERT ON access.role_identity,access.role_record_history TO chnhcm_app;
GRANT INSERT,UPDATE,DELETE ON access.role_record TO chnhcm_app;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'role effective-date history requires a forward migration'; END $$;
-- +goose StatementEnd
