-- +goose Up
-- Historical person-based lines and root-pool allocations keep their original identities.
ALTER TABLE compensation.bonus_line
 DROP CONSTRAINT bonus_line_instance_id_cycle_id_person_id_key,
 ADD COLUMN participant_assignment uuid,
 ADD UNIQUE NULLS NOT DISTINCT (instance_id,cycle_id,person_id,participant_assignment);
ALTER TABLE compensation.bonus_allocation
 DROP CONSTRAINT bonus_allocation_state_check,
 ADD CHECK (state IN ('RESERVED','RELEASED','GRANTED','WITHDRAWN')),
 ADD COLUMN department_pool uuid;

CREATE TABLE compensation.bonus_grant_revision (
 instance_id uuid NOT NULL, grant_id uuid NOT NULL, id uuid NOT NULL, version integer NOT NULL CHECK(version>=2),
 line_id uuid NOT NULL, allocation_version integer NOT NULL, fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,id), UNIQUE(instance_id,grant_id,version),
 FOREIGN KEY(instance_id,grant_id) REFERENCES compensation.bonus_grant,
 FOREIGN KEY(instance_id,line_id,allocation_version) REFERENCES compensation.bonus_allocation
);
CREATE TABLE compensation.bonus_revision_outbox (
 instance_id uuid NOT NULL, revision_id uuid NOT NULL, PRIMARY KEY(instance_id,revision_id),
 FOREIGN KEY(instance_id,revision_id) REFERENCES compensation.bonus_grant_revision
);
CREATE TABLE compensation.bonus_pool_transfer (
 instance_id uuid NOT NULL, id uuid NOT NULL, cycle_id uuid NOT NULL, department_id uuid NOT NULL,
 cents bigint NOT NULL CHECK(cents<>0), reference text NOT NULL, operator_id uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), PRIMARY KEY(instance_id,id),
 UNIQUE(instance_id,reference), FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle
);

-- The first adoption of an older grant used the grant's own ID as its source revision.
ALTER TABLE payroll.bonus_consumption DROP CONSTRAINT bonus_consumption_instance_id_grant_id_fkey;
ALTER TABLE payroll.bonus_adoption DROP CONSTRAINT bonus_adoption_pkey,
 ADD COLUMN source_revision uuid GENERATED ALWAYS AS (coalesce((fact->>'revisionId')::uuid,grant_id)) STORED,
 ADD PRIMARY KEY(instance_id,grant_id,source_revision);
ALTER TABLE payroll.bonus_consumption ADD COLUMN first_revision uuid,
 ADD COLUMN adopted_revision uuid GENERATED ALWAYS AS (coalesce(first_revision,grant_id)) STORED,
 ADD FOREIGN KEY(instance_id,grant_id,adopted_revision) REFERENCES payroll.bonus_adoption(instance_id,grant_id,source_revision);

CREATE TABLE payment.payroll_recovery (
 instance_id uuid NOT NULL, id uuid NOT NULL, result_id uuid NOT NULL, person_id uuid NOT NULL,
 period_id uuid NOT NULL, attempt_id uuid NOT NULL, line_id uuid NOT NULL, cents bigint NOT NULL CHECK(cents>0),
 reference text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,id), UNIQUE(instance_id,reference),
 FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.attempt
);
-- +goose StatementBegin
DO $$
DECLARE rel regclass;
BEGIN
 FOREACH rel IN ARRAY ARRAY['compensation.bonus_grant_revision'::regclass,'compensation.bonus_revision_outbox',
 'compensation.bonus_pool_transfer','payment.payroll_recovery'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON %s FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact()',rel);
  EXECUTE format('GRANT SELECT,INSERT ON %s TO chnhcm_app',rel);
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
SELECT 1/0;
