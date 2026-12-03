-- +goose Up
CREATE SCHEMA worktime;
CREATE SCHEMA tax;
CREATE SCHEMA contribution;
CREATE SCHEMA payment;
CREATE SCHEMA cost;
GRANT USAGE ON SCHEMA worktime,tax,contribution,payment,cost TO chnhcm_app;

-- Confirmed time and its publication share the same immutable revision.
CREATE TABLE worktime.publication (
    instance_id uuid NOT NULL, revision uuid NOT NULL, assignment_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month)=1),
    kind text NOT NULL CHECK (kind IN ('attendance','absence')),
    version bigint NOT NULL CHECK (version>0), subject_id uuid NOT NULL, request_id uuid NOT NULL,
    digest bytea NOT NULL, fact jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,assignment_id,month,kind,version),
    UNIQUE(instance_id,subject_id,request_id)
);
CREATE TABLE payroll.time_adoption (
    instance_id uuid NOT NULL, source_revision uuid NOT NULL, id uuid NOT NULL,
    assignment_id uuid NOT NULL, month date NOT NULL, kind text NOT NULL,
    PRIMARY KEY(instance_id,source_revision), UNIQUE(instance_id,id)
);

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_settlement_permission;
-- +goose StatementBegin
CREATE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action IN ('worktime.attendance','worktime.absence') THEN scope_kind='enterprise' AND read_fields=ARRAY['quantity'] AND cardinality(write_fields)=0
 WHEN action IN ('tax.assess','contribution.assess','payroll.seal','payroll.publish','payment.reconcile','cost.post')
 THEN scope_kind='enterprise' AND read_fields=ARRAY['amount'] AND cardinality(write_fields)=0
 ELSE access.valid_pre_settlement_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd

CREATE TRIGGER immutable_publication BEFORE UPDATE OR DELETE ON worktime.publication FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_time_adoption BEFORE UPDATE OR DELETE ON payroll.time_adoption FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON worktime.publication,payroll.time_adoption TO chnhcm_app;

CREATE TABLE tax.assessment (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, month date NOT NULL,
    revision uuid NOT NULL, ordinal bigint GENERATED ALWAYS AS IDENTITY, fact jsonb NOT NULL,
    subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,subject_id,request_id)
);
CREATE INDEX assessment_head ON tax.assessment(instance_id,person_id,month,ordinal DESC);
CREATE TABLE tax.commitment (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, month date NOT NULL,
    result_id uuid NOT NULL, previous_result uuid, authority_id uuid NOT NULL,
    source_revision uuid NOT NULL, amount_cents bigint NOT NULL, delta_cents bigint NOT NULL,
    PRIMARY KEY(instance_id,result_id), UNIQUE NULLS NOT DISTINCT(instance_id,person_id,month,previous_result),
    FOREIGN KEY(instance_id,source_revision) REFERENCES tax.assessment
);
CREATE TRIGGER immutable_assessment BEFORE UPDATE OR DELETE ON tax.assessment FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_commitment BEFORE UPDATE OR DELETE ON tax.commitment FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.assessment,tax.commitment TO chnhcm_app;
GRANT USAGE ON SEQUENCE tax.assessment_ordinal_seq TO chnhcm_app;

CREATE TABLE contribution.obligation (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, month date NOT NULL,
    revision uuid NOT NULL, ordinal bigint GENERATED ALWAYS AS IDENTITY, fact jsonb NOT NULL,
    subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,subject_id,request_id)
);
CREATE INDEX obligation_head ON contribution.obligation(instance_id,person_id,month,ordinal DESC);
CREATE TABLE contribution.deduction (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, month date NOT NULL,
    result_id uuid NOT NULL, previous_result uuid, authority_id uuid NOT NULL,
    source_revision uuid NOT NULL, amount_cents bigint NOT NULL, delta_cents bigint NOT NULL,
    PRIMARY KEY(instance_id,result_id), UNIQUE NULLS NOT DISTINCT(instance_id,person_id,month,previous_result),
    FOREIGN KEY(instance_id,source_revision) REFERENCES contribution.obligation
);
CREATE TRIGGER immutable_obligation BEFORE UPDATE OR DELETE ON contribution.obligation FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_deduction BEFORE UPDATE OR DELETE ON contribution.deduction FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON contribution.obligation,contribution.deduction TO chnhcm_app;
GRANT USAGE ON SEQUENCE contribution.obligation_ordinal_seq TO chnhcm_app;

CREATE TABLE payroll.settlement_candidate (
    instance_id uuid NOT NULL, id uuid NOT NULL, period_id uuid NOT NULL, person_id uuid NOT NULL,
    fact jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period
);
CREATE INDEX settlement_candidates ON payroll.settlement_candidate(instance_id,period_id,person_id,created_at);
CREATE TABLE payroll.candidate_cancellation (
    instance_id uuid NOT NULL, id uuid NOT NULL, subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,id), FOREIGN KEY(instance_id,id) REFERENCES payroll.settlement_candidate
);
-- The confirmed result is the immutable publication for downstream consumers.
CREATE TABLE payroll.sealed_result (
    instance_id uuid NOT NULL, id uuid NOT NULL, period_id uuid NOT NULL, person_id uuid NOT NULL,
    candidate_id uuid NOT NULL, previous_result uuid, fact jsonb NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,candidate_id),
    UNIQUE NULLS NOT DISTINCT(instance_id,period_id,person_id,previous_result),
    FOREIGN KEY(instance_id,previous_result) REFERENCES payroll.sealed_result,
    FOREIGN KEY(instance_id,candidate_id) REFERENCES payroll.settlement_candidate
);
CREATE TABLE payroll.formal_allowance (
    instance_id uuid NOT NULL, source_id uuid NOT NULL, purpose text NOT NULL, entitlement_month date NOT NULL,
    person_id uuid NOT NULL, original_result uuid NOT NULL,
    PRIMARY KEY(instance_id,source_id,purpose,entitlement_month),
    FOREIGN KEY(instance_id,original_result) REFERENCES payroll.sealed_result
);
CREATE TABLE payroll.payable (
    instance_id uuid NOT NULL, id uuid NOT NULL, result_id uuid NOT NULL, assignment_id uuid NOT NULL,
    payer_id uuid NOT NULL, delta_cents bigint NOT NULL CHECK(delta_cents<>0),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id,assignment_id,payer_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.sealed_result
);
CREATE TABLE payroll.payslip (
    instance_id uuid NOT NULL,id uuid NOT NULL,result_id uuid NOT NULL,previous_slip uuid,fact jsonb NOT NULL,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.sealed_result,
    FOREIGN KEY(instance_id,previous_slip) REFERENCES payroll.payslip
);
CREATE TABLE payroll.settlement_receipt (
    instance_id uuid NOT NULL,subject_id uuid NOT NULL,request_id uuid NOT NULL,digest bytea NOT NULL,fact jsonb NOT NULL,
    PRIMARY KEY(instance_id,subject_id,request_id)
);
GRANT USAGE ON SEQUENCE payroll.sealed_result_ordinal_seq TO chnhcm_app;
CREATE TRIGGER immutable_settlement_candidate BEFORE UPDATE OR DELETE ON payroll.settlement_candidate FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.settlement_candidate TO chnhcm_app;
CREATE TRIGGER immutable_candidate_cancellation BEFORE UPDATE OR DELETE ON payroll.candidate_cancellation FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.candidate_cancellation TO chnhcm_app;
CREATE TRIGGER immutable_sealed_result BEFORE UPDATE OR DELETE ON payroll.sealed_result FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.sealed_result TO chnhcm_app;
CREATE TRIGGER immutable_formal_allowance BEFORE UPDATE OR DELETE ON payroll.formal_allowance FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.formal_allowance TO chnhcm_app;
CREATE TRIGGER immutable_payable BEFORE UPDATE OR DELETE ON payroll.payable FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.payable TO chnhcm_app;
CREATE TRIGGER immutable_payslip BEFORE UPDATE OR DELETE ON payroll.payslip FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.payslip TO chnhcm_app;
CREATE TRIGGER immutable_settlement_receipt BEFORE UPDATE OR DELETE ON payroll.settlement_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.settlement_receipt TO chnhcm_app;

CREATE TABLE payment.attempt (
    instance_id uuid NOT NULL,id uuid NOT NULL,result_id uuid NOT NULL,person_id uuid NOT NULL,period_id uuid NOT NULL,
    lines jsonb NOT NULL,recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id)
);
CREATE INDEX attempt_series ON payment.attempt(instance_id,person_id,period_id,recorded_at);
-- The local test channel retains replies under the original instruction.
CREATE TABLE payment.channel_reply (
    instance_id uuid NOT NULL,id uuid NOT NULL,attempt_id uuid NOT NULL,reference text NOT NULL,
    kind text NOT NULL CHECK(kind IN ('accepted','credit')),line_id uuid,cents bigint NOT NULL CHECK(cents>=0),
    ordinal bigint GENERATED ALWAYS AS IDENTITY, recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,reference), FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.attempt
);
CREATE TABLE payment.observation (
    instance_id uuid NOT NULL,id uuid NOT NULL,attempt_id uuid NOT NULL,channel_reply uuid,
    kind text NOT NULL CHECK(kind IN ('unknown','query','accepted','credit')),line_id uuid,cents bigint NOT NULL CHECK(cents>=0),
    ordinal bigint GENERATED ALWAYS AS IDENTITY, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,channel_reply), FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.attempt,
    FOREIGN KEY(instance_id,channel_reply) REFERENCES payment.channel_reply
);
CREATE TABLE cost.period_state (
    instance_id uuid NOT NULL,month date NOT NULL,open boolean NOT NULL,ordinal bigint GENERATED ALWAYS AS IDENTITY,
    recorded_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(instance_id,ordinal)
);
CREATE TABLE cost.journal (
    instance_id uuid NOT NULL,id uuid NOT NULL,result_id uuid NOT NULL,person_id uuid NOT NULL,period_id uuid NOT NULL,
    posting_month date NOT NULL, fact jsonb NOT NULL,ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id)
);
CREATE TABLE cost.posting_receipt (
    instance_id uuid NOT NULL,journal_id uuid NOT NULL,reference text NOT NULL,recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(instance_id,journal_id), UNIQUE(instance_id,reference), FOREIGN KEY(instance_id,journal_id) REFERENCES cost.journal
);
GRANT USAGE ON ALL SEQUENCES IN SCHEMA cost,payment TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.attempt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.attempt TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.channel_reply FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.channel_reply TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.observation FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.observation TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.period_state FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.period_state TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.journal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.journal TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.posting_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.posting_receipt TO chnhcm_app;
CREATE TABLE payment.command_receipt (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL, fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,subject_id,request_id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.command_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.command_receipt TO chnhcm_app;
CREATE TABLE cost.command_receipt (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL, fact jsonb NOT NULL,
 PRIMARY KEY(instance_id,subject_id,request_id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.command_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.command_receipt TO chnhcm_app;
-- +goose Down
SELECT 1/0;
