-- +goose Up
-- A step is an exclusive claim, rotated on progress, pause and reassignment.
-- Neither the claim nor a frozen roster carries any permission.
CREATE TABLE payroll.group_task (
    instance_id uuid NOT NULL, id uuid NOT NULL, run_id uuid NOT NULL, revision uuid NOT NULL,
    state text NOT NULL CHECK(state IN ('RUNNING','PAUSED','DONE','STOPPED')),
    mode text NOT NULL CHECK(mode IN ('FULL','CHANGES')),
    actor uuid NOT NULL, step uuid NOT NULL, subject_id uuid NOT NULL,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id),
    UNIQUE(instance_id,revision,id),
    FOREIGN KEY(instance_id,run_id,revision) REFERENCES payroll.group_roster(instance_id,run_id,revision)
);
CREATE UNIQUE INDEX group_task_open ON payroll.group_task(instance_id,run_id) WHERE state IN ('RUNNING','PAUSED');
CREATE TABLE payroll.group_task_item (
    instance_id uuid NOT NULL, task_id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL,
    state text NOT NULL CHECK(state IN ('WAITING','PROCESSING','CALCULATED','INCOMPLETE')),
    step uuid,
    selected_proposal uuid, selected_revision uuid, selected_assessment uuid, selected_member uuid,
    PRIMARY KEY(instance_id,task_id,person_id),
    FOREIGN KEY(instance_id,revision,task_id) REFERENCES payroll.group_task(instance_id,revision,id),
    FOREIGN KEY(instance_id,revision,person_id) REFERENCES payroll.group_roster_member,
    FOREIGN KEY(instance_id,selected_proposal,selected_revision) REFERENCES payroll.income_proposal(instance_id,id,revision),
    CHECK ((state='PROCESSING')=(step IS NOT NULL)),
    CHECK (num_nonnulls(selected_proposal,selected_revision,selected_assessment,selected_member) IN (0,4))
);
CREATE INDEX group_task_wait ON payroll.group_task_item(instance_id,task_id,state,person_id);
-- An attempt owns only the reference to the M10 proposal and the particular
-- assessment approved by M11. Wage trials and M12 adoption stay at source.
CREATE TABLE payroll.group_attempt (
    instance_id uuid NOT NULL, task_id uuid NOT NULL, person_id uuid NOT NULL,
    attempt uuid NOT NULL, subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    generated boolean NOT NULL CHECK (NOT generated OR issue=''), issue text NOT NULL, proposal_id uuid, proposal_revision uuid, tax_revision uuid, tax_member uuid,
    PRIMARY KEY(instance_id,attempt),
    UNIQUE(instance_id,task_id,person_id),
    UNIQUE(instance_id,person_id,attempt),
    FOREIGN KEY(instance_id,task_id,person_id) REFERENCES payroll.group_task_item,
    FOREIGN KEY(instance_id,proposal_id,proposal_revision) REFERENCES payroll.income_proposal(instance_id,id,revision),
    CHECK (num_nonnulls(proposal_id,proposal_revision,tax_revision,tax_member) = CASE WHEN issue='' THEN 4 ELSE 0 END)
);
CREATE INDEX group_attempt_proposal ON payroll.group_attempt(instance_id,proposal_id) WHERE proposal_id IS NOT NULL;
CREATE TABLE payroll.group_adoption (
    instance_id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL, attempt uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,person_id),
    FOREIGN KEY(instance_id,revision,person_id) REFERENCES payroll.group_roster_member,
    FOREIGN KEY(instance_id,person_id,attempt) REFERENCES payroll.group_attempt(instance_id,person_id,attempt)
);
CREATE TABLE payroll.group_task_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
    action text NOT NULL CHECK(action IN ('start','advance','pause','resume','changes')),
    payload bytea NOT NULL CHECK(octet_length(payload)=32),
    task_id uuid NOT NULL, step uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    state text NOT NULL CHECK(state IN ('RUNNING','PAUSED','DONE')),
    waiting integer NOT NULL CHECK(waiting>=0), processing integer NOT NULL CHECK(processing>=0),
    incomplete integer NOT NULL CHECK(incomplete>=0), calculated integer NOT NULL CHECK(calculated>=0),
    PRIMARY KEY(instance_id,subject_id,request_id),
    FOREIGN KEY(instance_id,task_id) REFERENCES payroll.group_task
);
GRANT SELECT,INSERT,UPDATE(state,actor,step) ON payroll.group_task TO chnhcm_app;
GRANT SELECT,INSERT,UPDATE(state,step,selected_proposal,selected_revision,selected_assessment,selected_member) ON payroll.group_task_item TO chnhcm_app;
GRANT SELECT,INSERT ON payroll.group_attempt,payroll.group_task_receipt TO chnhcm_app;
GRANT SELECT,INSERT,UPDATE(attempt) ON payroll.group_adoption TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_attempt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_task_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

-- +goose Down
SELECT 1/0;
