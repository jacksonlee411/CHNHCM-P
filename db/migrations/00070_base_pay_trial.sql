-- +goose Up
CREATE TABLE compensation.award_delivery (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, purpose text NOT NULL CHECK (purpose='BASE_PAY'),
    version bigint NOT NULL CHECK(version>0), delivery_id uuid NOT NULL, award_id uuid NOT NULL, revision uuid NOT NULL,
    predecessor uuid, envelope jsonb NOT NULL,
    PRIMARY KEY(instance_id,assignment_id,purpose,version), UNIQUE(instance_id,delivery_id),
    UNIQUE(instance_id,award_id,revision,purpose),
    FOREIGN KEY(instance_id,assignment_id,award_id,revision) REFERENCES compensation.award_revision(instance_id,assignment_id,award_id,revision),
    FOREIGN KEY(instance_id,predecessor) REFERENCES compensation.award_delivery(instance_id,delivery_id)
);
CREATE TABLE compensation.delivery_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, delivery_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,subject_id,request_id), FOREIGN KEY(instance_id,delivery_id) REFERENCES compensation.award_delivery(instance_id,delivery_id)
);
CREATE TABLE compensation.delivery_outbox (
    instance_id uuid NOT NULL, delivery_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,delivery_id), FOREIGN KEY(instance_id,delivery_id) REFERENCES compensation.award_delivery(instance_id,delivery_id)
);
CREATE TRIGGER immutable_delivery BEFORE UPDATE OR DELETE ON compensation.award_delivery FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_receipt BEFORE UPDATE OR DELETE ON compensation.delivery_receipt FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_event BEFORE UPDATE OR DELETE ON compensation.delivery_outbox FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.award_delivery,compensation.delivery_receipt,compensation.delivery_outbox TO chnhcm_app;

CREATE SCHEMA payroll;
GRANT USAGE ON SCHEMA payroll TO chnhcm_app;
-- Versioned defaults for the single basic-pay earning and calendar; every
-- trial fixes these identities independently of the M09 component or plan.
CREATE TABLE payroll.basic_scheme (
    instance_id uuid PRIMARY KEY, calendar_id uuid NOT NULL, calendar_name text NOT NULL,
    item_code text NOT NULL CHECK(item_code='BASIC'), currency text NOT NULL CHECK(currency='CNY'),
    rule_version text NOT NULL, places integer NOT NULL CHECK(places=2)
);
CREATE TABLE payroll.calendar_period (
    instance_id uuid NOT NULL, id uuid NOT NULL, month date NOT NULL CHECK(extract(day from month)=1),
    basis text NOT NULL CHECK(basis IN ('WEEKDAYS','CALENDAR')), days date[] NOT NULL CHECK(cardinality(days)>0),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,month), FOREIGN KEY(instance_id) REFERENCES payroll.basic_scheme
);
-- A single CNY calendar, earning item and monthly rule are in use in this stage.
CREATE TABLE payroll.mapping (
    instance_id uuid NOT NULL, component_id uuid NOT NULL, purpose text NOT NULL CHECK(purpose='BASE_PAY'),
    effective_date date NOT NULL, revision uuid NOT NULL, ordinal bigint GENERATED ALWAYS AS IDENTITY,
    frequency text NOT NULL CHECK(frequency IN ('MONTH','YEAR')), factor integer NOT NULL CHECK(factor BETWEEN 1 AND 366),
    item text NOT NULL CHECK(item='BASIC'), PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id) REFERENCES payroll.basic_scheme
);
CREATE INDEX payroll_mapping_at ON payroll.mapping(instance_id,component_id,purpose,effective_date DESC,ordinal DESC);
CREATE TABLE payroll.allocation (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, person_id uuid NOT NULL, employer_id uuid NOT NULL,
    revision uuid NOT NULL, assignment_source uuid NOT NULL, PRIMARY KEY(instance_id,assignment_id), UNIQUE(instance_id,revision)
);
CREATE TABLE payroll.progress (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, received bigint NOT NULL DEFAULT 0, adopted bigint NOT NULL DEFAULT 0,
    CHECK(adopted BETWEEN 0 AND received), PRIMARY KEY(instance_id,assignment_id)
);
CREATE TABLE payroll.inbox (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, version bigint NOT NULL, delivery_id uuid NOT NULL,
    envelope jsonb NOT NULL, issue text NOT NULL DEFAULT '',
    PRIMARY KEY(instance_id,assignment_id,version), UNIQUE(instance_id,delivery_id)
);
CREATE TABLE payroll.delivery_conflict (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, version bigint NOT NULL, claimed_delivery uuid NOT NULL,
    reason text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,assignment_id,version,claimed_delivery)
);
CREATE TABLE payroll.adoption (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, version bigint NOT NULL, id uuid NOT NULL,
    mappings jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,assignment_id,version), UNIQUE(instance_id,id),
    FOREIGN KEY(instance_id,assignment_id,version) REFERENCES payroll.inbox
);
CREATE TABLE payroll.input (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, period daterange NOT NULL CHECK(NOT isempty(period)),
    version bigint NOT NULL, FOREIGN KEY(instance_id,assignment_id,version) REFERENCES payroll.adoption,
    EXCLUDE USING gist(instance_id WITH =,assignment_id WITH =,period WITH &&)
);
CREATE TABLE payroll.trial (
    instance_id uuid NOT NULL, id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
    assignment_id uuid NOT NULL, calendar_id uuid NOT NULL, result jsonb NOT NULL, status text NOT NULL CHECK(status IN ('READY','STALE','CANCELLED')),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,subject_id,request_id),
    FOREIGN KEY(instance_id,calendar_id) REFERENCES payroll.calendar_period
);
CREATE INDEX payroll_trial_by_term ON payroll.trial(instance_id,assignment_id,recorded_at DESC);
-- +goose StatementBegin
CREATE FUNCTION payroll.immutable_fact() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'immutable payroll fact' USING ERRCODE='55000'; END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_scheme BEFORE UPDATE OR DELETE ON payroll.basic_scheme FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_adoption BEFORE UPDATE OR DELETE ON payroll.adoption FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_period BEFORE UPDATE OR DELETE ON payroll.calendar_period FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_mapping BEFORE UPDATE OR DELETE ON payroll.mapping FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON ALL TABLES IN SCHEMA payroll TO chnhcm_app;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA payroll TO chnhcm_app;
GRANT UPDATE(received,adopted) ON payroll.progress TO chnhcm_app;
GRANT UPDATE(issue) ON payroll.inbox TO chnhcm_app;
GRANT UPDATE(status) ON payroll.trial TO chnhcm_app;
GRANT DELETE ON payroll.input TO chnhcm_app;

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_trial_permission;
-- +goose StatementBegin
CREATE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN split_part(action,'.',1) IN ('payroll','awarddelivery') THEN
    scope_kind='enterprise' AND action IN ('payroll.read','payroll.run','payroll.configure','awarddelivery.send')
    AND read_fields <@ ARRAY['amount'] AND cardinality(write_fields)=0
 ELSE access.valid_pre_trial_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd
-- +goose Down
SELECT 1/0;
