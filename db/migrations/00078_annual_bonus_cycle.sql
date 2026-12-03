-- +goose Up
CREATE TABLE compensation.bonus_cycle (
 instance_id uuid NOT NULL, id uuid NOT NULL, enterprise_id uuid NOT NULL,
 policy jsonb NOT NULL, PRIMARY KEY(instance_id,id)
);
CREATE TABLE compensation.bonus_line (
 instance_id uuid NOT NULL, id uuid NOT NULL, cycle_id uuid NOT NULL, person_id uuid NOT NULL,
 PRIMARY KEY(instance_id,id), UNIQUE(instance_id,cycle_id,person_id),
 FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle
);
CREATE TABLE compensation.bonus_roster (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL CHECK(version>0),
 basis jsonb NOT NULL, operator_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,line_id,version), FOREIGN KEY(instance_id,line_id) REFERENCES compensation.bonus_line
);
CREATE TABLE compensation.bonus_funding (
 instance_id uuid NOT NULL, cycle_id uuid NOT NULL, reference text NOT NULL, cents bigint NOT NULL CHECK(cents>0),
 PRIMARY KEY(instance_id,reference), FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle
);
CREATE TABLE compensation.bonus_allocation (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL CHECK(version>0), roster_version integer NOT NULL,
 state text NOT NULL CHECK(state IN ('RESERVED','RELEASED','GRANTED')), cents bigint NOT NULL CHECK(cents>=0),
 reason text NOT NULL, operator_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,line_id,version), FOREIGN KEY(instance_id,line_id,roster_version) REFERENCES compensation.bonus_roster
);
CREATE TABLE compensation.bonus_grant (
 instance_id uuid NOT NULL, id uuid NOT NULL, line_id uuid NOT NULL, allocation_version integer NOT NULL,
 assignment_id uuid NOT NULL, effective_date date NOT NULL, fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,id), UNIQUE(instance_id,line_id),
 FOREIGN KEY(instance_id,line_id,allocation_version) REFERENCES compensation.bonus_allocation
);
CREATE INDEX bonus_grant_by_term ON compensation.bonus_grant(instance_id,assignment_id,effective_date);
CREATE TABLE compensation.bonus_outbox (
 instance_id uuid NOT NULL, grant_id uuid NOT NULL, PRIMARY KEY(instance_id,grant_id),
 FOREIGN KEY(instance_id,grant_id) REFERENCES compensation.bonus_grant
);
CREATE TABLE compensation.bonus_receipt (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
 fact jsonb NOT NULL, PRIMARY KEY(instance_id,subject_id,request_id)
);
ALTER TABLE payroll.mapping DROP CONSTRAINT mapping_check, DROP CONSTRAINT mapping_frequency_check,
 ADD CHECK ((purpose='BASE_PAY' AND item IN ('BASIC','REG-BASE') AND frequency IN ('YEAR','MONTH')) OR
 (purpose='RECURRING_ALLOWANCE' AND item IN ('ALLOWANCE','MEAL') AND frequency IN ('YEAR','MONTH','DAY')) OR
 (purpose='ONE_TIME_BONUS' AND item='BONUS' AND frequency='ONCE' AND factor=1));
CREATE TABLE payroll.bonus_adoption (
 instance_id uuid NOT NULL, grant_id uuid NOT NULL, id uuid NOT NULL, fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,grant_id), UNIQUE(instance_id,id)
);
CREATE TABLE payroll.bonus_consumption (
 instance_id uuid NOT NULL, grant_id uuid NOT NULL, purpose text NOT NULL CHECK(purpose='ONE_TIME_BONUS'),
 original_result uuid NOT NULL, PRIMARY KEY(instance_id,grant_id,purpose),
 FOREIGN KEY(instance_id,grant_id) REFERENCES payroll.bonus_adoption,
 FOREIGN KEY(instance_id,original_result) REFERENCES payroll.sealed_result
);
-- +goose StatementBegin
DO $$
DECLARE rel regclass;
BEGIN
 FOREACH rel IN ARRAY ARRAY['compensation.bonus_cycle'::regclass,'compensation.bonus_line','compensation.bonus_roster','compensation.bonus_allocation',
 'compensation.bonus_funding','compensation.bonus_grant','compensation.bonus_outbox','compensation.bonus_receipt','payroll.bonus_adoption','payroll.bonus_consumption']
 LOOP
  EXECUTE format('CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON %s FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact()',rel);
  EXECUTE format('GRANT SELECT,INSERT ON %s TO chnhcm_app',rel);
 END LOOP;
END $$;
-- +goose StatementEnd
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_bonus_permission;
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS
 'SELECT access.valid_pre_bonus_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 OR (scope_kind=''enterprise'' AND action IN (''bonus.read'',''bonus.manage'',''bonus.allocate'',''bonus.grant'',''bonus.budget'',''bonus.performance'')
 AND read_fields=ARRAY[''amount''] AND cardinality(write_fields)=0)';
-- +goose Down
SELECT 1/0;
