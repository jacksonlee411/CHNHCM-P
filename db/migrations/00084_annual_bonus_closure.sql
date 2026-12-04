-- +goose Up
ALTER TABLE compensation.bonus_allocation
 DROP CONSTRAINT bonus_allocation_state_check,
 ADD CONSTRAINT bonus_allocation_state_check CHECK (state IN ('RESERVED','RELEASED','GRANTED','WITHDRAWN','EXITED')),
 ADD CONSTRAINT bonus_exit_evidence CHECK (state <> 'EXITED' OR (cents = 0 AND btrim(reason) <> ''));

CREATE TABLE compensation.bonus_cycle_closure (
 instance_id uuid NOT NULL,
 cycle_id uuid NOT NULL,
 operator_id uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,cycle_id),
 FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.bonus_cycle(instance_id,id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.bonus_cycle_closure
 FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.bonus_cycle_closure TO chnhcm_app;

-- +goose Down
SELECT 1/0;
