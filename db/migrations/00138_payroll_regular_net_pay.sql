-- +goose Up
-- The person-period head and frozen originals remain the existing M10 facts.
-- A plan can be evaluated repeatedly. Only a seal consumes the new sources.
CREATE TABLE payroll.income_proposal (
    instance_id uuid NOT NULL, id uuid NOT NULL, revision uuid NOT NULL, person_id uuid NOT NULL,
    period_id uuid NOT NULL, assignment_id uuid NOT NULL, authority_id uuid NOT NULL, previous_result uuid,
    planned_date date NOT NULL, planned_order bigint NOT NULL CHECK(planned_order>0),
    contribution_revision uuid NOT NULL, contribution_assignment uuid NOT NULL, gross bigint NOT NULL, personal bigint NOT NULL,
    subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,revision), UNIQUE(instance_id,id,revision),
    FOREIGN KEY(instance_id,period_id) REFERENCES payroll.pay_period(instance_id,id),
    FOREIGN KEY(instance_id,previous_result) REFERENCES payroll.sealed_result(instance_id,id),
    CHECK(gross>personal AND personal>=0)
);
CREATE TABLE payroll.income_trial (
    instance_id uuid NOT NULL, proposal_id uuid NOT NULL, position integer NOT NULL CHECK(position>0),
    assignment_id uuid NOT NULL, trial_id uuid NOT NULL,
    PRIMARY KEY(instance_id,proposal_id,position), UNIQUE(instance_id,proposal_id,assignment_id),
    UNIQUE(instance_id,proposal_id,trial_id),
    FOREIGN KEY(instance_id,proposal_id) REFERENCES payroll.income_proposal,
    FOREIGN KEY(instance_id,trial_id) REFERENCES payroll.trial(instance_id,id)
);
CREATE TABLE payroll.income_member (
    instance_id uuid NOT NULL, id uuid NOT NULL, proposal_id uuid NOT NULL, trial_id uuid NOT NULL,
    line_number integer NOT NULL CHECK(line_number>0), kind text NOT NULL CHECK(kind IN ('salary','fixed','add','benefit')),
    source_id uuid NOT NULL, source_revision uuid NOT NULL, assignment_id uuid NOT NULL,
    payer_id uuid NOT NULL, period daterange NOT NULL CHECK(NOT isempty(period)),
    item text NOT NULL, cents bigint NOT NULL CHECK(cents>=0),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,proposal_id,trial_id,line_number),
    FOREIGN KEY(instance_id,proposal_id,trial_id) REFERENCES payroll.income_trial(instance_id,proposal_id,trial_id)
);
CREATE TABLE payroll.regular_candidate (
    instance_id uuid NOT NULL, candidate_id uuid NOT NULL, proposal_id uuid NOT NULL, proposal_revision uuid NOT NULL,
    tax_revision uuid NOT NULL, tax_member uuid NOT NULL, contribution_revision uuid NOT NULL, deduction_line uuid NOT NULL,
    PRIMARY KEY(instance_id,candidate_id), UNIQUE(instance_id,deduction_line),
    FOREIGN KEY(instance_id,candidate_id) REFERENCES payroll.settlement_candidate(instance_id,id),
    FOREIGN KEY(instance_id,proposal_id,proposal_revision) REFERENCES payroll.income_proposal(instance_id,id,revision)
);
CREATE TABLE payroll.regular_seal (
    instance_id uuid NOT NULL, result_id uuid NOT NULL, proposal_id uuid NOT NULL, commitment_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,result_id), UNIQUE(instance_id,proposal_id), UNIQUE(instance_id,commitment_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.sealed_result(instance_id,id),
    FOREIGN KEY(instance_id,proposal_id) REFERENCES payroll.income_proposal
);
CREATE TABLE payroll.regular_allocation (
    instance_id uuid NOT NULL, result_id uuid NOT NULL, obligation_id uuid NOT NULL, obligation_revision uuid NOT NULL,
    allocation_id uuid NOT NULL, carried boolean NOT NULL, cents bigint NOT NULL CHECK(cents>0),
    PRIMARY KEY(instance_id,result_id,obligation_id), UNIQUE(instance_id,result_id,allocation_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.regular_seal
);
CREATE TABLE payroll.regular_reversal (
    instance_id uuid NOT NULL, original_id uuid NOT NULL, successor_id uuid NOT NULL,
    subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,original_id), UNIQUE(instance_id,successor_id),
    FOREIGN KEY(instance_id,original_id) REFERENCES payroll.regular_seal,
    FOREIGN KEY(instance_id,successor_id) REFERENCES payroll.sealed_result(instance_id,id)
);
-- One serial history per stable cost, original month and payroll purpose.
-- A carrying result references the original debit and consumes no cents.
CREATE TABLE payroll.personal_cost_entry (
    instance_id uuid NOT NULL, id uuid NOT NULL, result_id uuid NOT NULL,
    cost_id uuid NOT NULL, month date NOT NULL CHECK(extract(day FROM month)=1),
    purpose text NOT NULL CHECK(purpose='personal-deduction'), sequence bigint NOT NULL CHECK(sequence>0),
    adoption_id uuid NOT NULL, original_id uuid, reversed_id uuid, cents bigint NOT NULL,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id,cost_id),
    UNIQUE(instance_id,cost_id,month,purpose,sequence), UNIQUE(instance_id,reversed_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES payroll.sealed_result,
    FOREIGN KEY(instance_id,adoption_id) REFERENCES payroll.benefit_deduction_adoption,
    FOREIGN KEY(instance_id,original_id) REFERENCES payroll.personal_cost_entry,
    FOREIGN KEY(instance_id,reversed_id) REFERENCES payroll.personal_cost_entry,
    CHECK ((cents>0 AND original_id IS NULL AND reversed_id IS NULL)
        OR (cents=0 AND original_id IS NOT NULL AND reversed_id IS NULL)
        OR (cents<0 AND original_id IS NULL AND reversed_id IS NOT NULL))
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.personal_cost_entry FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.personal_cost_entry TO chnhcm_app;
CREATE TABLE payroll.regular_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
    kind text NOT NULL, action text NOT NULL, original_id uuid NOT NULL, revision uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,subject_id,request_id)
);
CREATE TABLE payroll.balance_definition (
    instance_id uuid NOT NULL, id uuid NOT NULL, revision uuid NOT NULL, previous uuid,
    operation text NOT NULL CHECK(operation IN ('create','correct','delete')),
    period daterange NOT NULL CHECK(NOT isempty(period)), code text NOT NULL, name text NOT NULL,
    dimension text NOT NULL CHECK(dimension IN ('person','assignment')), currency text NOT NULL CHECK(currency='CNY'),
    stage text NOT NULL CHECK(stage IN ('gross','personal','tax','net')),
    subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,id,revision),
    FOREIGN KEY(instance_id,id,previous) REFERENCES payroll.balance_definition(instance_id,id,revision)
);
CREATE TABLE payroll.balance_member (
    instance_id uuid NOT NULL, revision uuid NOT NULL, member text NOT NULL, sign integer NOT NULL CHECK(sign IN (-1,1)),
    position integer NOT NULL CONSTRAINT balance_member_positive CHECK(position>0),
    PRIMARY KEY(instance_id,revision,member),
    CONSTRAINT balance_member_order UNIQUE(instance_id,revision,position),
    FOREIGN KEY(instance_id,revision) REFERENCES payroll.balance_definition
);
CREATE TABLE payroll.balance_batch (
    instance_id uuid NOT NULL, id uuid NOT NULL, person_id uuid NOT NULL, payer_id uuid NOT NULL,
    month date NOT NULL CHECK(extract(day FROM month)=1), sequence bigint NOT NULL CHECK(sequence>0),
    kind text NOT NULL CHECK(kind IN ('opening','seal','reverse','correct')), source_id uuid NOT NULL,
    previous uuid, subject_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,person_id,payer_id,sequence),
    UNIQUE(instance_id,payer_id,source_id),
    FOREIGN KEY(instance_id,previous) REFERENCES payroll.balance_batch
);
CREATE TABLE payroll.balance_attribution (
    instance_id uuid NOT NULL, batch_id uuid NOT NULL, assignment_id uuid NOT NULL,
    assignment_source text NOT NULL CHECK(assignment_source<>''), period daterange NOT NULL,
    payer_id uuid NOT NULL, definition_id uuid NOT NULL, definition_revision uuid NOT NULL,
    group_id uuid NOT NULL, group_revision uuid NOT NULL, membership_revision uuid NOT NULL,
    percent numeric NOT NULL CHECK(percent>0 AND percent<=100),
    CHECK(NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)),
    PRIMARY KEY(instance_id,batch_id,assignment_id,period,group_id,membership_revision),
    CONSTRAINT balance_attribution_batch FOREIGN KEY(instance_id,batch_id) REFERENCES payroll.balance_batch
);
CREATE TABLE payroll.balance_entry (
    instance_id uuid NOT NULL, batch_id uuid NOT NULL, position integer NOT NULL CHECK(position>0),
    definition_revision uuid NOT NULL, assignment_id uuid, source_line text NOT NULL,
    member text NOT NULL, cents bigint NOT NULL,
    PRIMARY KEY(instance_id,batch_id,position), UNIQUE(instance_id,batch_id,definition_revision,source_line,member),
    FOREIGN KEY(instance_id,batch_id) REFERENCES payroll.balance_batch,
    FOREIGN KEY(instance_id,definition_revision) REFERENCES payroll.balance_definition
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.income_proposal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.income_proposal TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.income_trial FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.income_trial TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.income_member FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.income_member TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.regular_candidate FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.regular_candidate TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.regular_seal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.regular_seal TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.regular_allocation FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.regular_allocation TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.regular_reversal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.regular_reversal TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.regular_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.regular_receipt TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.balance_definition FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.balance_definition TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.balance_member FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.balance_member TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.balance_batch FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.balance_batch TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.balance_attribution FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.balance_attribution TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.balance_entry FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.balance_entry TO chnhcm_app;

-- +goose Down
SELECT 1/0;
