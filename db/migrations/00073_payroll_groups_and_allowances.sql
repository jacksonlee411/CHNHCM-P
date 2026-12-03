-- +goose Up
-- Keep the released monthly calendars and trial JSON intact. Existing bookmarks
-- use the same ID to locate the month after member calendars are introduced.
CREATE TABLE payroll.pay_period (
    instance_id uuid NOT NULL, id uuid NOT NULL, month date NOT NULL CHECK (extract(day FROM month)=1),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,month)
);
INSERT INTO payroll.pay_period SELECT instance_id,id,month FROM payroll.calendar_period;
ALTER TABLE payroll.trial DROP CONSTRAINT trial_instance_id_calendar_id_fkey;
ALTER TABLE payroll.trial RENAME COLUMN calendar_id TO period_id;
ALTER TABLE payroll.trial ADD FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period;

CREATE TABLE payroll.pay_definition (
    instance_id uuid NOT NULL, id uuid NOT NULL, revision uuid NOT NULL, valid_period daterange NOT NULL,
    name text NOT NULL, frequency text NOT NULL CHECK(frequency='MONTH'), currency text NOT NULL CHECK(currency='CNY'),
    run_type text NOT NULL CHECK(run_type='REGULAR'), rule_version text NOT NULL,
    code text NOT NULL, deleted boolean NOT NULL DEFAULT false, ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY(instance_id,revision), CHECK(NOT isempty(valid_period) AND lower_inc(valid_period))
);
CREATE INDEX payroll_definition_dates ON payroll.pay_definition(instance_id,id,lower(valid_period),ordinal DESC);
CREATE VIEW payroll.definition_period AS
 SELECT r.*,daterange(lower(valid_period),lead(lower(valid_period)) OVER(PARTITION BY instance_id,id ORDER BY lower(valid_period)),'[)') AS period
 FROM (SELECT DISTINCT ON(instance_id,id,lower(valid_period)) * FROM payroll.pay_definition
 ORDER BY instance_id,id,lower(valid_period),ordinal DESC) r WHERE NOT deleted;
CREATE TABLE payroll.pay_group (
    instance_id uuid NOT NULL, id uuid NOT NULL, code text NOT NULL,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,code)
);
CREATE TABLE payroll.group_revision (
    instance_id uuid NOT NULL, group_id uuid NOT NULL, effective_date date NOT NULL, revision uuid NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY, deleted boolean NOT NULL, details jsonb NOT NULL,
    definition_revision uuid NOT NULL, employer_id uuid NOT NULL,
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,group_id) REFERENCES payroll.pay_group,
    FOREIGN KEY(instance_id,definition_revision) REFERENCES payroll.pay_definition(instance_id,revision)
);
CREATE INDEX payroll_group_history ON payroll.group_revision(instance_id,group_id,effective_date,ordinal DESC);
CREATE VIEW payroll.group_period AS
 SELECT instance_id,group_id,revision,details,employer_id,definition_revision,
   daterange(effective_date,lead(effective_date) OVER(PARTITION BY instance_id,group_id ORDER BY effective_date),'[)') AS period
 FROM (SELECT DISTINCT ON(instance_id,group_id,effective_date) * FROM payroll.group_revision
       ORDER BY instance_id,group_id,effective_date,ordinal DESC) r WHERE NOT deleted;

CREATE TABLE payroll.member_calendar (
    instance_id uuid NOT NULL, id uuid NOT NULL, group_id uuid NOT NULL, period_id uuid NOT NULL,
    run_type text NOT NULL CHECK(run_type='REGULAR'),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,group_id,period_id,run_type),
    FOREIGN KEY(instance_id,group_id) REFERENCES payroll.pay_group, FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period
);
CREATE TABLE payroll.calendar_revision (
    instance_id uuid NOT NULL, calendar_id uuid NOT NULL, revision uuid NOT NULL, group_revision uuid NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY, deleted boolean NOT NULL,
    basis text NOT NULL CHECK(basis IN ('WEEKDAYS','CALENDAR')), days date[] NOT NULL CHECK(cardinality(days)>0),
    pay_date date NOT NULL, adjustment text NOT NULL,
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,calendar_id) REFERENCES payroll.member_calendar,
    FOREIGN KEY(instance_id,group_revision) REFERENCES payroll.group_revision(instance_id,revision)
);
CREATE INDEX payroll_calendar_history ON payroll.calendar_revision(instance_id,calendar_id,ordinal DESC);
CREATE TABLE payroll.membership_revision (
    instance_id uuid NOT NULL, assignment_id uuid NOT NULL, purpose text NOT NULL CHECK(purpose='REGULAR'),
    person_id uuid NOT NULL, assignment_source uuid NOT NULL, effective_date date NOT NULL, revision uuid NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY, details jsonb NOT NULL,
    PRIMARY KEY(instance_id,revision)
);
CREATE INDEX payroll_membership_history ON payroll.membership_revision(instance_id,assignment_id,purpose,effective_date,ordinal DESC);
CREATE VIEW payroll.membership_period AS
 SELECT instance_id,assignment_id,purpose,revision,person_id,assignment_source,details,
   daterange(effective_date,lead(effective_date) OVER(PARTITION BY instance_id,assignment_id,purpose ORDER BY effective_date),'[)') AS period
 FROM (SELECT DISTINCT ON(instance_id,assignment_id,purpose,effective_date) * FROM payroll.membership_revision
       ORDER BY instance_id,assignment_id,purpose,effective_date,ordinal DESC) r;
CREATE TABLE payroll.setup_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, operation text NOT NULL,
    target uuid NOT NULL, revision uuid NOT NULL, digest bytea NOT NULL, result jsonb NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), operator_name text NOT NULL,
    PRIMARY KEY(instance_id,subject_id,request_id), UNIQUE(instance_id,revision)
);
CREATE TRIGGER immutable_period BEFORE UPDATE OR DELETE ON payroll.pay_period FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_definition BEFORE UPDATE OR DELETE ON payroll.pay_definition FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_group BEFORE UPDATE OR DELETE ON payroll.pay_group FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_group_revision BEFORE UPDATE OR DELETE ON payroll.group_revision FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_calendar BEFORE UPDATE OR DELETE ON payroll.member_calendar FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_calendar_revision BEFORE UPDATE OR DELETE ON payroll.calendar_revision FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_membership BEFORE UPDATE OR DELETE ON payroll.membership_revision FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_receipt BEFORE UPDATE OR DELETE ON payroll.setup_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.pay_period,payroll.pay_definition,payroll.pay_group,payroll.group_revision,
    payroll.member_calendar,payroll.calendar_revision,payroll.membership_revision,payroll.setup_receipt TO chnhcm_app;
GRANT SELECT ON payroll.definition_period,payroll.group_period,payroll.membership_period TO chnhcm_app;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA payroll TO chnhcm_app;
ALTER TABLE payroll.mapping DROP CONSTRAINT mapping_item_check, DROP CONSTRAINT mapping_purpose_check;
ALTER TABLE payroll.mapping ADD CHECK ((purpose='BASE_PAY' AND item IN ('BASIC','REG-BASE'))
    OR (purpose='RECURRING_ALLOWANCE' AND item IN ('ALLOWANCE','MEAL')));
CREATE TABLE payroll.mapping_deletion (
    instance_id uuid NOT NULL, revision uuid NOT NULL, removed_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES payroll.mapping(instance_id,revision),
    FOREIGN KEY(instance_id,removed_revision) REFERENCES payroll.mapping(instance_id,revision)
);
CREATE TRIGGER immutable_deletion BEFORE UPDATE OR DELETE ON payroll.mapping_deletion FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.mapping_deletion TO chnhcm_app;
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer','payroll_member','payroll_group'));
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_pay_group_permission;
-- +goose StatementBegin
CREATE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE WHEN action IN ('payroll.read','payroll.run','payroll.assign','payroll.group','payroll.calendar')
 THEN (scope_kind='enterprise' OR (scope_kind='payroll_member' AND action IN ('payroll.read','payroll.run','payroll.assign'))
     OR (scope_kind='payroll_group' AND action IN ('payroll.group','payroll.calendar')))
 AND read_fields <@ ARRAY['amount'] AND cardinality(write_fields)=0
 ELSE access.valid_pre_pay_group_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd
CREATE TABLE payroll.trial_batch (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, period_id uuid NOT NULL,
 assignments uuid[] NOT NULL, trials uuid[] NOT NULL, CHECK(cardinality(assignments)=cardinality(trials) AND cardinality(trials)>1),
 PRIMARY KEY(instance_id,subject_id,request_id), FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period
);
CREATE TRIGGER immutable_batch BEFORE UPDATE OR DELETE ON payroll.trial_batch FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_batch TO chnhcm_app;
CREATE TABLE compensation.allowance (
 instance_id uuid NOT NULL,id uuid NOT NULL,person_id uuid NOT NULL,component_id uuid NOT NULL,
 entitlement text NOT NULL CHECK(entitlement IN ('PERSON','ASSIGNMENT')),term_id uuid,
 CHECK((term_id IS NULL)=(entitlement='PERSON')),
 PRIMARY KEY(instance_id,id), UNIQUE NULLS NOT DISTINCT(instance_id,person_id,component_id,term_id)
);
CREATE TABLE compensation.allowance_revision (
 instance_id uuid NOT NULL,source_id uuid NOT NULL,id uuid NOT NULL,from_date date NOT NULL,plan_id uuid NOT NULL,pay_assignment uuid NOT NULL,
 ordinal bigint GENERATED ALWAYS AS IDENTITY,fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,id),FOREIGN KEY(instance_id,source_id) REFERENCES compensation.allowance,
 FOREIGN KEY(instance_id,plan_id) REFERENCES compensation.plan(instance_id,id)
);
CREATE INDEX allowance_dates ON compensation.allowance_revision(instance_id,source_id,from_date,ordinal DESC);
CREATE INDEX allowance_payers ON compensation.allowance_revision(instance_id,pay_assignment,source_id);
CREATE TABLE compensation.allowance_outbox (
 instance_id uuid NOT NULL,source_id uuid NOT NULL,version bigint NOT NULL CHECK(version>0),delivery_id uuid NOT NULL,
 envelope jsonb NOT NULL,PRIMARY KEY(instance_id,source_id,version),UNIQUE(instance_id,delivery_id),
 FOREIGN KEY(instance_id,source_id) REFERENCES compensation.allowance
);
CREATE TABLE compensation.allowance_receipt (
 instance_id uuid NOT NULL,subject_id uuid NOT NULL,request_id uuid NOT NULL,digest bytea NOT NULL,revision uuid NOT NULL,
 PRIMARY KEY(instance_id,subject_id,request_id),FOREIGN KEY(instance_id,revision) REFERENCES compensation.allowance_revision(instance_id,id)
);
CREATE TRIGGER immutable_benefit BEFORE UPDATE OR DELETE ON compensation.allowance FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_revision BEFORE UPDATE OR DELETE ON compensation.allowance_revision FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_event BEFORE UPDATE OR DELETE ON compensation.allowance_outbox FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_receipt BEFORE UPDATE OR DELETE ON compensation.allowance_receipt FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.allowance,compensation.allowance_revision,compensation.allowance_outbox,compensation.allowance_receipt TO chnhcm_app;
GRANT USAGE ON SEQUENCE compensation.allowance_revision_ordinal_seq TO chnhcm_app;
-- Base-pay streams retain their historical assignment UUID as their source.
ALTER TABLE payroll.inbox RENAME COLUMN assignment_id TO source_id;
ALTER TABLE payroll.adoption RENAME COLUMN assignment_id TO source_id;
ALTER TABLE payroll.progress RENAME COLUMN assignment_id TO source_id;
ALTER TABLE payroll.delivery_conflict RENAME COLUMN assignment_id TO source_id;
ALTER TABLE payroll.input RENAME COLUMN assignment_id TO source_id;
ALTER TABLE payroll.input ADD COLUMN assignment_id uuid, ADD COLUMN part_index integer CHECK(part_index>=0);
UPDATE payroll.input SET assignment_id=source_id;
ALTER TABLE payroll.input ALTER COLUMN assignment_id SET NOT NULL;
CREATE INDEX payroll_input_by_pay_assignment ON payroll.input(instance_id,assignment_id);
ALTER TABLE payroll.mapping DROP CONSTRAINT mapping_frequency_check, ADD CHECK(frequency IN ('YEAR','MONTH','DAY'));
-- +goose Down
SELECT 1/0;
