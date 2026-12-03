-- +goose Up
-- Keep every original booked row. A transfer releases the previous authority
-- and books the new authority in the same successor result.
ALTER TABLE tax.commitment
    ADD COLUMN entry_kind text NOT NULL DEFAULT 'adopted' CHECK (entry_kind IN ('adopted','transfer')),
    DROP CONSTRAINT commitment_pkey,
    DROP CONSTRAINT commitment_instance_id_person_id_month_previous_result_key,
    ADD PRIMARY KEY (instance_id,result_id,authority_id,entry_kind);
CREATE UNIQUE INDEX commitment_result ON tax.commitment(instance_id,result_id) WHERE entry_kind='adopted';
CREATE UNIQUE INDEX commitment_successor ON tax.commitment(instance_id,person_id,month,previous_result)
    NULLS NOT DISTINCT WHERE entry_kind='adopted';

-- Older accepted transfers booked new minus prior to the new authority.
-- Preserve that entry and append both sides of the missing reallocation.
INSERT INTO tax.commitment
    (instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents,entry_kind)
SELECT cur.instance_id,cur.person_id,cur.month,cur.result_id,cur.previous_result,
       move.authority,move.revision,0,move.delta,'transfer'
FROM tax.commitment cur JOIN tax.commitment prior
  ON (prior.instance_id,prior.result_id)=(cur.instance_id,cur.previous_result)
CROSS JOIN LATERAL (VALUES (prior.authority_id,prior.source_revision,-prior.amount_cents),
                           (cur.authority_id,cur.source_revision,prior.amount_cents)) move(authority,revision,delta)
WHERE cur.authority_id<>prior.authority_id AND prior.amount_cents<>0;

CREATE TABLE tax.settlement_outbox (
    instance_id uuid NOT NULL, event_id uuid NOT NULL DEFAULT gen_random_uuid(), result_id uuid NOT NULL,
    source_revision uuid NOT NULL, PRIMARY KEY (instance_id,event_id), UNIQUE (instance_id,result_id),
    FOREIGN KEY (instance_id,source_revision) REFERENCES tax.assessment(instance_id,revision)
);
INSERT INTO tax.settlement_outbox(instance_id,result_id,source_revision)
SELECT instance_id,result_id,source_revision FROM tax.commitment WHERE entry_kind='adopted';

ALTER TABLE contribution.deduction
    ADD COLUMN entry_kind text NOT NULL DEFAULT 'adopted' CHECK (entry_kind IN ('adopted','transfer')),
    DROP CONSTRAINT deduction_pkey,
    DROP CONSTRAINT deduction_instance_id_person_id_month_previous_result_key,
    ADD PRIMARY KEY (instance_id,result_id,authority_id,entry_kind);
CREATE UNIQUE INDEX deduction_result ON contribution.deduction(instance_id,result_id) WHERE entry_kind='adopted';
CREATE UNIQUE INDEX deduction_successor ON contribution.deduction(instance_id,person_id,month,previous_result)
    NULLS NOT DISTINCT WHERE entry_kind='adopted';

-- Older accepted transfers booked new minus prior to the new authority.
-- Preserve that entry and append both sides of the missing reallocation.
INSERT INTO contribution.deduction
    (instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents,entry_kind)
SELECT cur.instance_id,cur.person_id,cur.month,cur.result_id,cur.previous_result,
       move.authority,move.revision,0,move.delta,'transfer'
FROM contribution.deduction cur JOIN contribution.deduction prior
  ON (prior.instance_id,prior.result_id)=(cur.instance_id,cur.previous_result)
CROSS JOIN LATERAL (VALUES (prior.authority_id,prior.source_revision,-prior.amount_cents),
                           (cur.authority_id,cur.source_revision,prior.amount_cents)) move(authority,revision,delta)
WHERE cur.authority_id<>prior.authority_id AND prior.amount_cents<>0;

CREATE TABLE contribution.settlement_outbox (
    instance_id uuid NOT NULL, event_id uuid NOT NULL DEFAULT gen_random_uuid(), result_id uuid NOT NULL,
    source_revision uuid NOT NULL, PRIMARY KEY (instance_id,event_id), UNIQUE (instance_id,result_id),
    FOREIGN KEY (instance_id,source_revision) REFERENCES contribution.obligation(instance_id,revision)
);
INSERT INTO contribution.settlement_outbox(instance_id,result_id,source_revision)
SELECT instance_id,result_id,source_revision FROM contribution.deduction WHERE entry_kind='adopted';

CREATE TABLE payroll.settlement_outbox (
    instance_id uuid NOT NULL, event_id uuid NOT NULL DEFAULT gen_random_uuid(), result_id uuid NOT NULL,
    PRIMARY KEY (instance_id,event_id), UNIQUE (instance_id,result_id),
    FOREIGN KEY (instance_id,result_id) REFERENCES payroll.sealed_result(instance_id,id)
);
INSERT INTO payroll.settlement_outbox(instance_id,result_id)
SELECT instance_id,id FROM payroll.sealed_result;

CREATE TABLE payment.settlement_inbox (
    instance_id uuid NOT NULL, event_id uuid NOT NULL, result_id uuid NOT NULL, payees jsonb NOT NULL,
    PRIMARY KEY (instance_id,event_id), UNIQUE (instance_id,result_id)
);
CREATE TABLE cost.settlement_inbox (
    instance_id uuid NOT NULL, source text NOT NULL CHECK (source IN ('payroll','tax','contribution')),
    event_id uuid NOT NULL, result_id uuid NOT NULL, source_revision uuid NOT NULL, amounts jsonb NOT NULL,
    PRIMARY KEY (instance_id,source,event_id), UNIQUE (instance_id,result_id,source)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.settlement_outbox
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.settlement_outbox TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.settlement_outbox
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.settlement_outbox TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON contribution.settlement_outbox
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON contribution.settlement_outbox TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.settlement_inbox
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.settlement_inbox TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.settlement_inbox
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.settlement_inbox TO chnhcm_app;
-- +goose Down
SELECT 1/0;
