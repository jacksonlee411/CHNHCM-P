-- +goose Up
-- A correction or removal adds a source revision. Scope identity survives
-- registration changes. A legal principal cannot acquire a second scope.
CREATE TABLE tax.withholding_scope (
    instance_id uuid NOT NULL, id uuid NOT NULL, authority_id uuid NOT NULL,
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,authority_id)
);
CREATE TABLE tax.source_record (
    instance_id uuid NOT NULL, id uuid NOT NULL, revision uuid NOT NULL, previous uuid,
    kind text NOT NULL CHECK(kind IN ('registration','identity','policy','deduction','opening')),
    action text NOT NULL CHECK(action IN ('create','correct','delete')),
    scope_id uuid NOT NULL, person_id uuid, period daterange NOT NULL CHECK(NOT isempty(period) AND lower(period) IS NOT NULL),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), operator_id uuid NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,id,revision),
    UNIQUE NULLS NOT DISTINCT(instance_id,id,previous),
    FOREIGN KEY(instance_id,id,previous) REFERENCES tax.source_record(instance_id,id,revision),
    FOREIGN KEY(instance_id,scope_id) REFERENCES tax.withholding_scope,
    CHECK ((action='create')=(previous IS NULL)),
    CHECK ((kind IN ('registration','policy'))=(person_id IS NULL))
);
CREATE INDEX tax_source_person ON tax.source_record(instance_id,scope_id,person_id,kind,ordinal DESC);
CREATE TABLE tax.withholding_registration (
    instance_id uuid NOT NULL, revision uuid NOT NULL, region text NOT NULL, registration_no text NOT NULL,
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record
);
CREATE TABLE tax.source_purpose_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL, period daterange NOT NULL,
    entity_version uuid NOT NULL, entity_revision uuid NOT NULL, purpose_version uuid NOT NULL, declaration_revision uuid NOT NULL,
    CHECK (NOT isempty(period) AND lower(period) IS NOT NULL),
    PRIMARY KEY(instance_id,revision,period), FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record
);
CREATE TABLE tax.tax_identity (
    instance_id uuid NOT NULL, revision uuid NOT NULL, assignment_id uuid NOT NULL,
    assignment_source uuid NOT NULL, registration_revision uuid NOT NULL, residence text NOT NULL,
    expense_method text NOT NULL, evidence text NOT NULL,
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record,
    FOREIGN KEY(instance_id,registration_revision) REFERENCES tax.withholding_registration
);
CREATE TABLE tax.tax_policy (
    instance_id uuid NOT NULL, revision uuid NOT NULL, region text NOT NULL, published date NOT NULL,
    reference text NOT NULL, monthly_expense bigint NOT NULL CHECK(monthly_expense>0),
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record
);
CREATE TABLE tax.rate_bracket (
    instance_id uuid NOT NULL, revision uuid NOT NULL, position integer NOT NULL CHECK(position>0),
    ceiling bigint NOT NULL CHECK(ceiling>=0), rate_bps bigint NOT NULL CHECK(rate_bps BETWEEN 1 AND 10000),
    quick bigint NOT NULL CHECK(quick>=0),
    PRIMARY KEY(instance_id,revision,position), FOREIGN KEY(instance_id,revision) REFERENCES tax.tax_policy
);
-- Independently imported synthetic evidence. No application writer.
CREATE TABLE tax.deduction_evidence (
    instance_id uuid NOT NULL, proof_id text NOT NULL, revision text NOT NULL,
    person_id uuid NOT NULL, category text NOT NULL, item text NOT NULL, beneficiary text NOT NULL,
    period daterange NOT NULL CHECK(NOT isempty(period) AND lower(period) IS NOT NULL),
    share_bps integer NOT NULL CHECK(share_bps BETWEEN 1 AND 10000),
    ceiling bigint NOT NULL CHECK(ceiling>0), enjoyed bigint NOT NULL CHECK(enjoyed BETWEEN 0 AND ceiling),
    verified boolean NOT NULL, issued_at timestamptz NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY(instance_id,proof_id,revision), UNIQUE(instance_id,ordinal)
);
CREATE TABLE tax.deduction (
    instance_id uuid NOT NULL, revision uuid NOT NULL, category text NOT NULL, item text NOT NULL,
    beneficiary text NOT NULL, proof_id text NOT NULL, proof_revision text NOT NULL,
    share_bps integer NOT NULL CHECK(share_bps BETWEEN 1 AND 10000), monthly_cents bigint NOT NULL CHECK(monthly_cents>=0),
    PRIMARY KEY(instance_id,revision), FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record
);
CREATE TABLE tax.ledger (
    instance_id uuid NOT NULL, id uuid NOT NULL, person_id uuid NOT NULL, scope_id uuid NOT NULL,
    income_year integer NOT NULL CHECK(income_year BETWEEN 1 AND 9999), income_class text NOT NULL CHECK(income_class='WAGES'),
    currency text NOT NULL CHECK(currency='CNY'),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,person_id,scope_id,income_year,income_class,currency),
    FOREIGN KEY(instance_id,scope_id) REFERENCES tax.withholding_scope
);
CREATE TABLE tax.opening (
    instance_id uuid NOT NULL, revision uuid NOT NULL, ledger_id uuid NOT NULL, origin text NOT NULL,
    no_prior boolean NOT NULL, through_month date,
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,ledger_id,origin),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record,
    FOREIGN KEY(instance_id,ledger_id) REFERENCES tax.ledger,
    CHECK(no_prior=(through_month IS NULL))
);
CREATE TABLE tax.opening_month (
    instance_id uuid NOT NULL, revision uuid NOT NULL, month date NOT NULL CHECK(extract(day FROM month)=1),
    source_line text NOT NULL, employed boolean NOT NULL,
    income bigint NOT NULL, exempt bigint NOT NULL, expenses bigint NOT NULL, special bigint NOT NULL,
    additional bigint NOT NULL, other_amount bigint NOT NULL, relief bigint NOT NULL, withheld bigint NOT NULL,
    PRIMARY KEY(instance_id,revision,month), UNIQUE(instance_id,revision,source_line),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.opening,
    CHECK(least(income,exempt,expenses,special,additional,other_amount,relief,withheld)>=0)
);
CREATE TABLE tax.regular_assessment (
    instance_id uuid NOT NULL, revision uuid NOT NULL, ledger_id uuid NOT NULL, ledger_version bigint NOT NULL,
    opening_revision uuid NOT NULL, identity_revision uuid NOT NULL, registration_revision uuid NOT NULL, policy_revision uuid NOT NULL,
    proposal_id uuid NOT NULL, proposal_revision uuid NOT NULL, contribution_revision uuid NOT NULL,
    period_id uuid NOT NULL, previous_result uuid, member_id uuid NOT NULL, planned_date date NOT NULL,
    planned_order bigint NOT NULL CHECK(planned_order>0), basis_digest bytea NOT NULL,
    current_gross bigint NOT NULL, current_personal bigint NOT NULL, current_tax bigint NOT NULL, current_net bigint NOT NULL,
    income bigint NOT NULL, exempt bigint NOT NULL, expenses bigint NOT NULL, special bigint NOT NULL,
    additional bigint NOT NULL, other_amount bigint NOT NULL, relief bigint NOT NULL, withheld bigint NOT NULL,
    taxable bigint NOT NULL, theoretical bigint NOT NULL, difference bigint NOT NULL, deducted bigint NOT NULL,
    floor_cents bigint NOT NULL, ceiling bigint NOT NULL, rate_bps bigint NOT NULL, quick bigint NOT NULL,
    PRIMARY KEY(instance_id,revision), UNIQUE(instance_id,member_id),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.assessment(instance_id,revision),
    FOREIGN KEY(instance_id,ledger_id) REFERENCES tax.ledger,
    FOREIGN KEY(instance_id,opening_revision) REFERENCES tax.opening,
    FOREIGN KEY(instance_id,identity_revision) REFERENCES tax.tax_identity,
    FOREIGN KEY(instance_id,registration_revision) REFERENCES tax.withholding_registration,
    FOREIGN KEY(instance_id,policy_revision) REFERENCES tax.tax_policy,
    CHECK(current_net>0 AND current_net=current_gross-current_personal-current_tax)
);
CREATE TABLE tax.income_line (
    instance_id uuid NOT NULL, revision uuid NOT NULL, source_id uuid NOT NULL, source_revision uuid NOT NULL,
    assignment_id uuid NOT NULL, payer_id uuid NOT NULL, cents bigint NOT NULL,
    PRIMARY KEY(instance_id,revision,source_id),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.regular_assessment
);
CREATE TABLE tax.applied_proof (
    instance_id uuid NOT NULL, revision uuid NOT NULL, obligation_id uuid NOT NULL, obligation_revision uuid NOT NULL,
    account_id uuid NOT NULL, kind text NOT NULL, month date NOT NULL, proof_revision uuid NOT NULL,
    origin text NOT NULL, event_id text NOT NULL, line_id text NOT NULL, source_version text NOT NULL, business_day date NOT NULL, paid_on date,
    status text NOT NULL CHECK(status IN ('paid','unpaid')), paid bigint NOT NULL, ceiling bigint NOT NULL,
    PRIMARY KEY(instance_id,revision,obligation_id), UNIQUE(instance_id,revision,kind,month),
    UNIQUE(instance_id,revision,origin,event_id,line_id),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.regular_assessment,
    CHECK((status='paid')=(paid_on IS NOT NULL))
);
CREATE TABLE tax.promise (
    instance_id uuid NOT NULL, id uuid NOT NULL, revision uuid NOT NULL, result_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,id), UNIQUE(instance_id,result_id), UNIQUE(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.regular_assessment
);
CREATE TABLE tax.promise_payee (
    instance_id uuid NOT NULL, commitment_id uuid NOT NULL, assignment_id uuid NOT NULL,
    payer_id uuid NOT NULL, cents bigint NOT NULL CHECK(cents>0),
    line_id uuid NOT NULL, UNIQUE(instance_id,line_id),
    PRIMARY KEY(instance_id,commitment_id,assignment_id,payer_id),
    FOREIGN KEY(instance_id,commitment_id) REFERENCES tax.promise
);
-- Tax evidence is preloaded through the independent fixture only.
CREATE TABLE tax.income_evidence (
    instance_id uuid NOT NULL, event_id text NOT NULL, line_id text NOT NULL, revision text NOT NULL,
    person_id uuid NOT NULL, authority_id uuid NOT NULL, result_id uuid NOT NULL,
    payment_event text NOT NULL, paid_on date NOT NULL, gross bigint NOT NULL, personal bigint NOT NULL,
    withheld bigint NOT NULL, net bigint NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,event_id,line_id), UNIQUE(instance_id,result_id)
);
CREATE TABLE tax.ledger_entry (
    instance_id uuid NOT NULL, ledger_id uuid NOT NULL, sequence bigint NOT NULL CHECK(sequence>0),
    id uuid NOT NULL, commitment_id uuid NOT NULL, income_date date NOT NULL, income_order bigint NOT NULL,
    event_id text NOT NULL, line_id text NOT NULL, payment_event text NOT NULL, payment_revision text NOT NULL,
    payment_request uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,ledger_id,sequence), UNIQUE(instance_id,id), UNIQUE(instance_id,commitment_id),
    UNIQUE(instance_id,ledger_id,income_date,income_order),
    UNIQUE(instance_id,event_id,line_id), UNIQUE(instance_id,payment_event), UNIQUE(instance_id,payment_request),
    FOREIGN KEY(instance_id,ledger_id) REFERENCES tax.ledger,
    FOREIGN KEY(instance_id,commitment_id) REFERENCES tax.promise,
    FOREIGN KEY(instance_id,event_id,line_id) REFERENCES tax.income_evidence
);
CREATE TABLE tax.payment_use (
    instance_id uuid NOT NULL, recognition_id uuid NOT NULL, line_id uuid NOT NULL, reference text NOT NULL,
    assignment_id uuid NOT NULL, payer_id uuid NOT NULL, cents bigint NOT NULL CHECK(cents>0),
    PRIMARY KEY(instance_id,line_id), UNIQUE(instance_id,reference),
    FOREIGN KEY(instance_id,recognition_id) REFERENCES tax.ledger_entry(instance_id,id)
);
CREATE TABLE tax.promise_release (
    instance_id uuid NOT NULL, commitment_id uuid NOT NULL, result_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,commitment_id), UNIQUE(instance_id,result_id),
    FOREIGN KEY(instance_id,commitment_id) REFERENCES tax.promise
);
CREATE TABLE tax.command_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
    action text NOT NULL, kind text NOT NULL, original_id uuid NOT NULL, revision uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,subject_id,request_id)
);
-- Even an explicit no-deductions declaration has an adopted revision.
CREATE TABLE tax.deduction_basis (
    instance_id uuid NOT NULL, revision uuid NOT NULL, deduction_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,deduction_revision),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.regular_assessment,
    FOREIGN KEY(instance_id,deduction_revision) REFERENCES tax.deduction
);
CREATE TABLE tax.deduction_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL, deduction_revision uuid NOT NULL, month date NOT NULL,
    opening_revision uuid, assessment_revision uuid,
    CHECK((opening_revision=revision AND assessment_revision IS NULL AND opening_revision IS NOT NULL) OR (assessment_revision=revision AND opening_revision IS NULL AND assessment_revision IS NOT NULL)),
    FOREIGN KEY(instance_id,opening_revision) REFERENCES tax.opening,
    FOREIGN KEY(instance_id,assessment_revision) REFERENCES tax.regular_assessment,
    cents bigint NOT NULL CHECK(cents>0), share_bps integer NOT NULL CHECK(share_bps BETWEEN 1 AND 10000),
    PRIMARY KEY(instance_id,revision,deduction_revision,month),
    FOREIGN KEY(instance_id,deduction_revision) REFERENCES tax.deduction
);
CREATE TABLE tax.assignment_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL, assignment_id uuid NOT NULL, source_id uuid NOT NULL,
    employer_id uuid NOT NULL, period daterange NOT NULL CHECK(NOT isempty(period)),
    entity_version uuid NOT NULL, entity_revision uuid NOT NULL, bu_id uuid, location_id uuid,
    binding_1 uuid, binding_2 uuid, CHECK (binding_2 IS NULL OR binding_1 IS NOT NULL),
    purpose_version uuid NOT NULL, declaration_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,assignment_id,period),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.regular_assessment
);

CREATE TABLE tax.source_assignment_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL, assignment_id uuid NOT NULL, source_id uuid NOT NULL,
    employer_id uuid NOT NULL, period daterange NOT NULL CHECK(NOT isempty(period)),
    entity_version uuid NOT NULL, entity_revision uuid NOT NULL, bu_id uuid, location_id uuid,
    binding_1 uuid, binding_2 uuid, CHECK (binding_2 IS NULL OR binding_1 IS NOT NULL),
    purpose_version uuid NOT NULL, declaration_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,assignment_id,period),
    FOREIGN KEY(instance_id,revision) REFERENCES tax.source_record
);

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.withholding_scope FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.withholding_scope TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.source_record FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.source_record TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.withholding_registration FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.withholding_registration TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.source_purpose_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.source_purpose_use TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.tax_identity FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.tax_identity TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.tax_policy FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.tax_policy TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.rate_bracket FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.rate_bracket TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.deduction_evidence FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT ON tax.deduction_evidence TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.deduction FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.deduction TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.ledger FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.ledger TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.opening FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.opening TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.opening_month FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.opening_month TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.regular_assessment FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.regular_assessment TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.income_line FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.income_line TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.applied_proof FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.applied_proof TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.promise FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.promise TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.promise_payee FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.promise_payee TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.income_evidence FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT ON tax.income_evidence TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.ledger_entry FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.ledger_entry TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.payment_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.payment_use TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.promise_release FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.promise_release TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.command_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.command_receipt TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.deduction_basis FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.deduction_basis TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.deduction_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.deduction_use TO chnhcm_app;
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.assignment_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.assignment_use TO chnhcm_app;

CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.source_assignment_use FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.source_assignment_use TO chnhcm_app;

-- +goose Down
SELECT 1/0;
