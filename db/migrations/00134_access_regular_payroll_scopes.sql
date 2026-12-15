-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
  'payroll_source_assignment','benefit_enrollment_person','direct_hire',
  'tax_principal','contribution_principal','tax_withholding','tax_withholding_all','contribution_account','contribution_account_all')),
 ADD CONSTRAINT statutory_scope_key CHECK (scope_kind NOT IN
 ('tax_principal','contribution_principal','tax_withholding','tax_withholding_all','contribution_account','contribution_account_all')
 OR scope_id=version_id);

CREATE TABLE access.statutory_scope (
 instance_id uuid NOT NULL, version_id uuid NOT NULL,
 kind text GENERATED ALWAYS AS ('scope'::text) STORED,
 target_kind text NOT NULL CHECK(target_kind IN ('tax_principal','contribution_principal',
  'tax_withholding','tax_withholding_all','contribution_account','contribution_account_all')),
 target_id uuid NOT NULL, business_at date NOT NULL CHECK(business_at BETWEEN DATE '0001-01-01' AND DATE '9999-12-31'),
 person_id uuid,
 CHECK ((target_kind IN ('tax_withholding','contribution_account'))=(person_id IS NOT NULL)),
 PRIMARY KEY(instance_id,version_id),
 FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version
);
CREATE TRIGGER immutable_statutory_scope BEFORE UPDATE OR DELETE ON access.statutory_scope
 FOR EACH ROW EXECUTE FUNCTION access.protect_security_event();
GRANT SELECT,INSERT ON access.statutory_scope TO chnhcm_app;

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_regular_payroll_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT COALESCE(CASE
 WHEN action IN ('payroll.reverse','payroll.accumulator.read','payroll.accumulator.configure','payroll.accumulator.opening','payroll.accumulator.correct')
 THEN scope_kind='payroll_attribution' AND scope_id=instance_id AND read_fields=ARRAY['amount'] AND cardinality(write_fields)=0
 WHEN scope_kind='tax_principal' THEN scope_id IS NOT NULL AND
  ((action='tax.setup.read' AND read_fields=ARRAY['taxSetup'] AND cardinality(write_fields)=0)
    OR (action='tax.setup' AND cardinality(read_fields)=0 AND write_fields=ARRAY['taxSetup']))
 WHEN scope_kind='contribution_principal' THEN scope_id IS NOT NULL AND
  ((action='contribution.setup.read' AND read_fields=ARRAY['contributionSetup'] AND cardinality(write_fields)=0)
    OR (action='contribution.setup' AND cardinality(read_fields)=0 AND write_fields=ARRAY['contributionSetup']))
 WHEN scope_kind IN ('tax_withholding','tax_withholding_all') THEN scope_id IS NOT NULL AND
  ((action='tax.read' AND read_fields=ARRAY['taxBasis'] AND cardinality(write_fields)=0)
   OR (cardinality(read_fields)=0 AND CASE action
     WHEN 'tax.identity' THEN write_fields=ARRAY['taxBasis']
     WHEN 'tax.opening' THEN write_fields=ARRAY['taxOpening']
     WHEN 'tax.correct' THEN write_fields=ARRAY['taxBasis'] OR write_fields=ARRAY['taxOpening']
       OR (cardinality(write_fields)=2 AND write_fields @> ARRAY['taxBasis','taxOpening'])
     WHEN 'tax.evaluate' THEN cardinality(write_fields)=0
     WHEN 'tax.recognize' THEN cardinality(write_fields)=0
     ELSE false END))
 WHEN scope_kind IN ('contribution_account','contribution_account_all') THEN scope_id IS NOT NULL AND
  ((action='contribution.read' AND cardinality(write_fields)=0 AND (read_fields=ARRAY['contributionBasis']
   OR (cardinality(read_fields)=2 AND read_fields @> ARRAY['contributionBasis','contributionEmployerAmount'])))
   OR (action='contribution.enroll' AND cardinality(read_fields)=0 AND write_fields=ARRAY['contributionBasis'])
   OR (action IN ('contribution.determine','contribution.reassess') AND cardinality(read_fields)=0 AND cardinality(write_fields)=0))
 WHEN (action LIKE 'tax.%' AND action<>'tax.assess') OR (action LIKE 'contribution.%' AND action<>'contribution.assess')
   OR action LIKE 'payroll.accumulator.%' OR (read_fields || write_fields) && ARRAY['taxSetup','taxBasis','taxOpening','contributionSetup','contributionBasis','contributionEmployerAmount'] THEN false
 ELSE access.valid_pre_regular_payroll_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END,false)
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
