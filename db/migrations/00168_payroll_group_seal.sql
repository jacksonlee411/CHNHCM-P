-- +goose Up
-- The header is the successful command receipt. All monetary facts remain
-- in the existing individual originals and their owning ledgers.
CREATE TABLE payroll.group_seal (
    instance_id uuid NOT NULL, id uuid NOT NULL, run_id uuid NOT NULL, revision uuid NOT NULL,
    task_id uuid NOT NULL, step uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
    payload bytea NOT NULL CHECK(octet_length(payload)=32), people integer NOT NULL CHECK(people>0),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id),
    UNIQUE(instance_id,run_id),
    UNIQUE(instance_id,revision,id),
    UNIQUE(instance_id,subject_id,request_id),
    FOREIGN KEY(instance_id,run_id,revision) REFERENCES payroll.group_roster(instance_id,run_id,revision),
    FOREIGN KEY(instance_id,revision,task_id) REFERENCES payroll.group_task(instance_id,revision,id)
);
CREATE TABLE payroll.group_seal_member (
    instance_id uuid NOT NULL, seal_id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL,
    attempt uuid NOT NULL, result_id uuid NOT NULL,
    PRIMARY KEY(instance_id,seal_id,person_id),
    UNIQUE(instance_id,seal_id,result_id),
    FOREIGN KEY(instance_id,revision,seal_id) REFERENCES payroll.group_seal(instance_id,revision,id),
    FOREIGN KEY(instance_id,revision,person_id) REFERENCES payroll.group_roster_member(instance_id,revision,person_id),
    FOREIGN KEY(instance_id,person_id,attempt) REFERENCES payroll.group_attempt(instance_id,person_id,attempt),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.sealed_result
);
CREATE INDEX group_seal_member_result ON payroll.group_seal_member(instance_id,result_id);
GRANT SELECT,INSERT ON payroll.group_seal,payroll.group_seal_member TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_seal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_seal_member FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Payroll group seals retain links to original results'; END $$;
-- +goose StatementEnd
