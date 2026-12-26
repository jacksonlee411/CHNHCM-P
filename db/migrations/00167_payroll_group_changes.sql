-- +goose Up
-- M11 resolves outstanding commitments by the selected payroll ledgers.
-- An assessment remains keyed by its original revision.
CREATE INDEX regular_assessment_by_ledger ON tax.regular_assessment(instance_id,ledger_id,revision);
-- M12 looks up every proof version by enrollment, including replacements.
CREATE INDEX proof_by_enrollment ON contribution.proof(instance_id,enrollment_id,revision);
CREATE INDEX tax_source_by_person ON tax.source_record(instance_id,person_id,scope_id) INCLUDE(revision);

-- References to the inputs used for calculation remain in the original
-- trials, proposal, assessment and obligation. A change marker is only a
-- way to find candidates for revalidation, never permission to seal.
CREATE TABLE payroll.group_input_check (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, attempt uuid NOT NULL,
    family text NOT NULL CHECK(family IN ('ROSTER','WAGES','ELIGIBILITY','TIME','BENEFIT','PROGRAM','RULE','INPUT','TAX','CONTRIBUTION','PRIOR')),
    stamp bytea NOT NULL CHECK(octet_length(stamp)=32),
    PRIMARY KEY(instance_id,attempt,family),
    FOREIGN KEY(instance_id,person_id,attempt) REFERENCES payroll.group_attempt(instance_id,person_id,attempt)
);
CREATE TABLE payroll.group_change (
    instance_id uuid NOT NULL, task_id uuid NOT NULL, person_id uuid NOT NULL, previous_attempt uuid NOT NULL,
    input_stamp bytea NOT NULL CHECK(octet_length(input_stamp)=32),
    PRIMARY KEY(instance_id,task_id,person_id),
    FOREIGN KEY(instance_id,task_id,person_id) REFERENCES payroll.group_task_item,
    FOREIGN KEY(instance_id,person_id,previous_attempt) REFERENCES payroll.group_attempt(instance_id,person_id,attempt)
);
CREATE TABLE payroll.group_change_cause (
    instance_id uuid NOT NULL, task_id uuid NOT NULL, person_id uuid NOT NULL, family text NOT NULL,
    PRIMARY KEY(instance_id,task_id,person_id,family),
    FOREIGN KEY(instance_id,task_id,person_id) REFERENCES payroll.group_change
);
GRANT SELECT,INSERT ON payroll.group_input_check,payroll.group_change,payroll.group_change_cause TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_input_check FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_change FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_change_cause FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

-- An append-only chain binds the next selection to the verified prefix.
-- The full calculation is rolled back. Only progress is retained.
CREATE TABLE payroll.group_comparison (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
 task_id uuid NOT NULL, previous uuid, request_hash bytea NOT NULL CHECK(octet_length(request_hash)=32),
 inputs bytea NOT NULL CHECK(octet_length(inputs)=32),
 checked integer NOT NULL CHECK(checked>0), matched boolean NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,subject_id,request_id),
 UNIQUE(instance_id,subject_id,task_id,request_id),
 FOREIGN KEY(instance_id,task_id) REFERENCES payroll.group_task,
 FOREIGN KEY(instance_id,subject_id,task_id,previous) REFERENCES payroll.group_comparison(instance_id,subject_id,task_id,request_id)
);
GRANT SELECT,INSERT ON payroll.group_comparison TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_comparison FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

CREATE TABLE payroll.group_archive (
 instance_id uuid NOT NULL, run_id uuid NOT NULL, revision uuid NOT NULL,
 version uuid NOT NULL, previous uuid, subject_id uuid NOT NULL, request_id uuid NOT NULL,
 archived boolean NOT NULL, records integer NOT NULL CHECK(records>0),
 original_hash bytea NOT NULL CHECK(octet_length(original_hash)=32),
 request_hash bytea NOT NULL CHECK(octet_length(request_hash)=32),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,run_id,version),
 UNIQUE NULLS NOT DISTINCT (instance_id,run_id,previous),
 UNIQUE(instance_id,subject_id,request_id),
 FOREIGN KEY(instance_id,run_id,revision) REFERENCES payroll.group_roster(instance_id,run_id,revision),
 FOREIGN KEY(instance_id,run_id,previous) REFERENCES payroll.group_archive(instance_id,run_id,version)
);
GRANT SELECT,INSERT ON payroll.group_archive TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_archive FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

-- +goose Down
SELECT 1/0;
