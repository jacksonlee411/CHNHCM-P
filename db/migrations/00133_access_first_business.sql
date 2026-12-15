-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
  'payroll_source_assignment','benefit_enrollment_person','direct_hire'));
ALTER TABLE access.policy_version ADD CONSTRAINT direct_hire_key CHECK (scope_kind<>'direct_hire' OR scope_id=version_id);
CREATE TABLE access.direct_hire_scope (
 instance_id uuid NOT NULL, version_id uuid NOT NULL,
 kind text GENERATED ALWAYS AS ('scope'::text) STORED,
 person_id uuid NOT NULL, employer_id uuid NOT NULL, department_id uuid NOT NULL,
 PRIMARY KEY(instance_id,version_id),
 FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version
);
CREATE TRIGGER immutable_direct_hire BEFORE UPDATE OR DELETE ON access.direct_hire_scope
 FOR EACH ROW EXECUTE FUNCTION access.protect_security_event();
GRANT SELECT,INSERT ON access.direct_hire_scope TO chnhcm_app;

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_first_business_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action IN ('hire.direct','hire.direct.history') THEN COALESCE(scope_kind='direct_hire' AND scope_id IS NOT NULL
  AND cardinality(write_fields)=0 AND cardinality(read_fields)=2 AND read_fields @> ARRAY['arrangement','basis'],false)
 WHEN action='hire.check' THEN COALESCE(scope_kind='person' AND scope_id IS NOT NULL AND cardinality(write_fields)=0
  AND read_fields @> ARRAY['name','document'] AND read_fields <@ ARRAY['name','document','missing.document','missing.expiryDate','missing.inspection'],false)
 WHEN action='registration.register' THEN COALESCE(scope_kind='enterprise' AND scope_id IS NOT NULL AND cardinality(read_fields)=0
  AND write_fields @> ARRAY['name'] AND write_fields <@ ARRAY['name','document'],false)
 WHEN scope_kind='direct_hire' OR action LIKE 'hire.%' OR action LIKE 'registration.%' THEN false
 ELSE access.valid_pre_first_business_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$$;
-- +goose StatementEnd

-- The existing person_policy is the live head. A stop keeps its predecessor's
-- durations but expires the head immediately, even on initializer replay.
CREATE TABLE access.person_policy_revision (
 instance_id uuid NOT NULL, version text NOT NULL, previous_version text,
 operation text NOT NULL CHECK(operation IN ('legacy','set','stop')),
 valid_until timestamptz NOT NULL, ordinary_days int NOT NULL CHECK(ordinary_days>0),
 evidence_days int NOT NULL CHECK(evidence_days>=ordinary_days), allow_permanent_decision boolean NOT NULL,
 material_days int NOT NULL CHECK(material_days>0), material_evidence_days int NOT NULL CHECK(material_evidence_days>=material_days),
 contact_days int NOT NULL CHECK(contact_days>0), contact_evidence_days int NOT NULL CHECK(contact_evidence_days>=contact_days),
 registration boolean NOT NULL, hire_check boolean NOT NULL,
 recorded_by text NOT NULL DEFAULT session_user, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,version),
 FOREIGN KEY(instance_id,previous_version) REFERENCES access.person_policy_revision,
 CHECK(registration=(operation<>'stop') AND hire_check=registration)
);
CREATE TRIGGER immutable_person_policy BEFORE UPDATE OR DELETE ON access.person_policy_revision
 FOR EACH ROW EXECUTE FUNCTION access.protect_security_event();
INSERT INTO access.person_policy_revision(instance_id,version,operation,valid_until,ordinary_days,evidence_days,
 allow_permanent_decision,material_days,material_evidence_days,contact_days,contact_evidence_days,registration,hire_check)
 SELECT instance_id,version,'legacy',valid_until,ordinary_days,evidence_days,allow_permanent_decision,
 material_days,material_evidence_days,contact_days,contact_evidence_days,true,true FROM access.person_policy;

-- +goose Down
SELECT 1/0;
