-- +goose Up
CREATE TABLE payroll.group_run (
    instance_id uuid NOT NULL, id uuid NOT NULL, payer_id uuid NOT NULL, group_id uuid NOT NULL, period_id uuid NOT NULL,
    current_revision uuid NOT NULL, cancelled boolean NOT NULL DEFAULT false,
    PRIMARY KEY(instance_id,id),
    FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period(instance_id,id)
);
CREATE UNIQUE INDEX group_run_current ON payroll.group_run(instance_id,payer_id,group_id,period_id) WHERE NOT cancelled;
CREATE TABLE payroll.group_roster (
    instance_id uuid NOT NULL, run_id uuid NOT NULL, revision uuid NOT NULL, previous uuid,
    digest bytea NOT NULL CHECK(octet_length(digest)=32), people integer NOT NULL CHECK(people>0),
    segments integer NOT NULL CHECK(segments>=people), subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,run_id,revision),
    FOREIGN KEY(instance_id,run_id) REFERENCES payroll.group_run(instance_id,id),
    FOREIGN KEY(instance_id,run_id,previous) REFERENCES payroll.group_roster(instance_id,run_id,revision),
    UNIQUE NULLS NOT DISTINCT(instance_id,run_id,previous)
);
ALTER TABLE payroll.group_run ADD FOREIGN KEY(instance_id,id,current_revision)
    REFERENCES payroll.group_roster(instance_id,run_id,revision) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE payroll.group_roster_member (
    instance_id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL, issue text NOT NULL,
    PRIMARY KEY(instance_id,revision,person_id),
    FOREIGN KEY(instance_id,revision) REFERENCES payroll.group_roster(instance_id,revision)
);
CREATE TABLE payroll.group_roster_segment (
    instance_id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL, position1 integer NOT NULL CHECK(position1>0),
    assignment_id uuid NOT NULL, assignment_source uuid NOT NULL, record_number integer NOT NULL CHECK(record_number>=0),
    period daterange NOT NULL CHECK(NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)),
    membership_revision uuid, payer_id uuid, group_id uuid, group_revision uuid, definition_id uuid, definition_revision uuid,
    group_name text NOT NULL, percent text NOT NULL, calendar_revision uuid,
    entity_version text NOT NULL, entity_revision text NOT NULL, purpose_version text NOT NULL, declaration text NOT NULL,
    bindings text[] NOT NULL,
    payer_name text NOT NULL, pay_date date, denominator integer NOT NULL CHECK(denominator>=0),
    UNIQUE NULLS NOT DISTINCT(instance_id,revision,person_id,assignment_id,period,payer_id,group_id),
    PRIMARY KEY(instance_id,revision,person_id,position1),
    FOREIGN KEY(instance_id,revision,person_id) REFERENCES payroll.group_roster_member(instance_id,revision,person_id)
);
CREATE TABLE payroll.group_roster_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
    action text NOT NULL CHECK(action IN ('freeze','cancel')), payload bytea NOT NULL CHECK(octet_length(payload)=32),
    revision uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,subject_id,request_id),
    FOREIGN KEY(instance_id,revision) REFERENCES payroll.group_roster(instance_id,revision)
);
GRANT SELECT,INSERT,UPDATE(current_revision,cancelled) ON payroll.group_run TO chnhcm_app;
GRANT SELECT,INSERT ON payroll.group_roster,payroll.group_roster_member,payroll.group_roster_segment,payroll.group_roster_receipt TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_roster FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_roster_member FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_roster_segment FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.group_roster_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();

-- +goose Down
SELECT 1/0;
