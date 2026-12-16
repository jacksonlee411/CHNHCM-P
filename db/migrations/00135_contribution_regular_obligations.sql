-- +goose Up
-- Only the upgrader may install this suffix. Legacy summaries retain their
-- original identities and carry no implicit per-kind allocations.
CREATE TABLE contribution.source_record (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    revision uuid NOT NULL,
    previous uuid,
    category text NOT NULL CHECK(category IN ('policy','account','enrollment','proof')),
    operation text NOT NULL CHECK(operation IN ('create','correct','delete')),
    authority_id uuid NOT NULL,
    period daterange NOT NULL CHECK(NOT isempty(period) AND lower(period) IS NOT NULL),
    subject_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,revision),
    UNIQUE(instance_id,id,revision),
    UNIQUE NULLS NOT DISTINCT(instance_id,id,previous),
    FOREIGN KEY(instance_id,id,previous) REFERENCES contribution.source_record(instance_id,id,revision),
    CHECK((previous IS NULL)=(operation='create') AND previous IS DISTINCT FROM revision)
);
CREATE INDEX contribution_source_owner ON contribution.source_record(instance_id,category,authority_id);
-- A configuration selection adopts the legal principal, never a person's
-- BU/location bindings. Personal applicability is recorded in assignment_use.
CREATE TABLE contribution.source_purpose_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL,
    purpose_role text NOT NULL CHECK(purpose_role IN ('contribution','employer')),
    period daterange NOT NULL CHECK(NOT isempty(period) AND lower(period) IS NOT NULL),
    entity_version uuid NOT NULL, entity_revision uuid NOT NULL,
    purpose_version uuid NOT NULL, declaration_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,purpose_role,period),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record
);
CREATE TABLE contribution.policy (
    instance_id uuid NOT NULL, revision uuid NOT NULL,
    kind text NOT NULL CHECK(kind IN ('pension','medical','unemployment','injury','housing')),
    region text NOT NULL, published date NOT NULL, reference text NOT NULL,
    lower_cents bigint NOT NULL CHECK(lower_cents>0), upper_cents bigint NOT NULL CHECK(upper_cents>=lower_cents),
    employee_bps int NOT NULL CHECK(employee_bps BETWEEN 0 AND 10000),
    employer_bps int NOT NULL CHECK(employer_bps BETWEEN 0 AND 10000),
    PRIMARY KEY(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record
);
CREATE TABLE contribution.agency_account (
    instance_id uuid NOT NULL, revision uuid NOT NULL, employer_id uuid NOT NULL,
    region text NOT NULL, scheme text NOT NULL CHECK(scheme IN ('social','housing')),
    code text NOT NULL, name text NOT NULL, unit_bps int NOT NULL,
    PRIMARY KEY(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record
);
CREATE TABLE contribution.enrollment (
    instance_id uuid NOT NULL, revision uuid NOT NULL, account_id uuid NOT NULL, account_version uuid NOT NULL,
    person_id uuid NOT NULL, employment_id uuid NOT NULL, assignment_id uuid NOT NULL, assignment_source uuid NOT NULL,
    kind text NOT NULL CHECK(kind IN ('pension','medical','unemployment','injury','housing')),
    eligibility text NOT NULL CHECK(eligibility IN ('enrolled','exempt')),
    income_source uuid NOT NULL, income_year int NOT NULL, declared_cents bigint NOT NULL CHECK(declared_cents>=0),
    PRIMARY KEY(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record,
    FOREIGN KEY(instance_id,account_id,account_version) REFERENCES contribution.source_record(instance_id,id,revision)
);
CREATE INDEX contribution_enrollment_owner ON contribution.enrollment(instance_id,person_id,account_id);
CREATE TABLE contribution.proof (
    instance_id uuid NOT NULL, revision uuid NOT NULL, enrollment_id uuid NOT NULL, enrollment_version uuid NOT NULL,
    origin text NOT NULL, event_id text NOT NULL, line_id text NOT NULL, source_version text NOT NULL,
    status text NOT NULL CHECK(status IN ('paid','unpaid')), business_day date NOT NULL,
    amount_cents bigint NOT NULL CHECK(amount_cents>=0),
    PRIMARY KEY(instance_id,revision),
    UNIQUE(instance_id,origin,event_id,line_id,source_version),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.source_record,
    FOREIGN KEY(instance_id,enrollment_id,enrollment_version) REFERENCES contribution.source_record(instance_id,id,revision),
    CHECK((status='paid')=(amount_cents>0))
);
CREATE TABLE contribution.command_receipt (
    instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, action text NOT NULL,
    object_id uuid NOT NULL, revision uuid NOT NULL, digest bytea NOT NULL CHECK(octet_length(digest)=32),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,subject_id,request_id)
);
CREATE TABLE contribution.regular_assessment (
    instance_id uuid NOT NULL, revision uuid NOT NULL, person_version uuid NOT NULL,
    PRIMARY KEY(instance_id,revision),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.obligation
);
CREATE TABLE contribution.assignment_use (
    instance_id uuid NOT NULL, revision uuid NOT NULL, assignment_id uuid NOT NULL, assignment_source uuid NOT NULL,
    employment_id uuid NOT NULL, employer_id uuid NOT NULL, bu_id uuid, location_id uuid, period daterange NOT NULL,
    entity_version uuid NOT NULL, entity_revision uuid NOT NULL, purpose_version uuid NOT NULL,
    declaration_revision uuid NOT NULL, bindings uuid[] NOT NULL,
    PRIMARY KEY(instance_id,revision,assignment_id,period),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.regular_assessment,
    CHECK(NOT isempty(period) AND lower(period) IS NOT NULL AND upper(period) IS NOT NULL)
);
CREATE TABLE contribution.obligation_account (
    instance_id uuid NOT NULL, id uuid NOT NULL, authority_id uuid NOT NULL, person_id uuid NOT NULL,
    region text NOT NULL, kind text NOT NULL, month date NOT NULL CHECK(extract(day FROM month)=1),
    currency text NOT NULL CHECK(currency='CNY'), account_id uuid NOT NULL,
    PRIMARY KEY(instance_id,id),
    UNIQUE(instance_id,authority_id,person_id,region,kind,month,currency)
);
CREATE TABLE contribution.obligation_line (
    instance_id uuid NOT NULL, summary_revision uuid NOT NULL, obligation_id uuid NOT NULL, revision uuid NOT NULL, previous uuid,
    enrollment_version uuid NOT NULL, policy_version uuid NOT NULL, base_version uuid NOT NULL, proof_version uuid,
    base_cents bigint NOT NULL CHECK(base_cents>=0),
    employee_cents bigint NOT NULL CHECK(employee_cents>=0), employer_cents bigint NOT NULL CHECK(employer_cents>=0),
    delta_cents bigint NOT NULL, employer_delta_cents bigint NOT NULL,
    payroll_cents bigint NOT NULL CHECK(payroll_cents>=0), collected_cents bigint NOT NULL CHECK(collected_cents>=0),
    reserved_cents bigint NOT NULL CHECK(reserved_cents>=0),
    PRIMARY KEY(instance_id,revision),
    UNIQUE(instance_id,base_version),
    UNIQUE(instance_id,summary_revision,obligation_id),
    UNIQUE(instance_id,obligation_id,revision),
    UNIQUE NULLS NOT DISTINCT(instance_id,obligation_id,previous),
    FOREIGN KEY(instance_id,obligation_id,previous) REFERENCES contribution.obligation_line(instance_id,obligation_id,revision),
    FOREIGN KEY(instance_id,summary_revision) REFERENCES contribution.regular_assessment,
    FOREIGN KEY(instance_id,obligation_id) REFERENCES contribution.obligation_account,
    FOREIGN KEY(instance_id,enrollment_version) REFERENCES contribution.enrollment,
    FOREIGN KEY(instance_id,policy_version) REFERENCES contribution.policy,
    FOREIGN KEY(instance_id,proof_version) REFERENCES contribution.proof
);
CREATE TABLE contribution.collection (
    instance_id uuid NOT NULL, id uuid NOT NULL, obligation_id uuid NOT NULL, revision uuid NOT NULL,
    source_kind text NOT NULL CHECK(source_kind IN ('payroll','other','reservation')),
    movement_id uuid NOT NULL, source_line uuid NOT NULL, original_id uuid, cents bigint NOT NULL,
    PRIMARY KEY(instance_id,id),
    UNIQUE(instance_id,obligation_id,id),
    UNIQUE(instance_id,source_kind,movement_id,source_line,obligation_id),
    UNIQUE(instance_id,original_id),
    FOREIGN KEY(instance_id,obligation_id,revision) REFERENCES contribution.obligation_line(instance_id,obligation_id,revision),
    FOREIGN KEY(instance_id,obligation_id,original_id) REFERENCES contribution.collection(instance_id,obligation_id,id),
    CHECK((original_id IS NULL AND cents>0) OR (original_id IS NOT NULL AND cents<0 AND original_id<>id))
);
CREATE TABLE contribution.reservation_review (
    instance_id uuid NOT NULL, reservation_id uuid NOT NULL, revision uuid NOT NULL,
    PRIMARY KEY(instance_id,reservation_id,revision),
    FOREIGN KEY(instance_id,reservation_id) REFERENCES contribution.collection,
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.obligation_line
);
CREATE TABLE contribution.regular_adoption (
    instance_id uuid NOT NULL, result_id uuid NOT NULL, revision uuid NOT NULL,
    proposal_id uuid NOT NULL, proposal_version uuid NOT NULL, assignment_id uuid NOT NULL, pay_line uuid NOT NULL,
    reversal boolean NOT NULL, PRIMARY KEY(instance_id,result_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES contribution.settlement_outbox(instance_id,result_id),
    FOREIGN KEY(instance_id,revision) REFERENCES contribution.regular_assessment
);
CREATE TABLE contribution.adoption_line (
    instance_id uuid NOT NULL, result_id uuid NOT NULL, obligation_id uuid NOT NULL, revision uuid NOT NULL,
    allocation_id uuid, carried boolean NOT NULL, proof_version uuid,
    payroll_cents bigint NOT NULL, collected_cents bigint NOT NULL, reserved_cents bigint NOT NULL,
    PRIMARY KEY(instance_id,result_id,obligation_id),
    FOREIGN KEY(instance_id,result_id) REFERENCES contribution.regular_adoption,
    FOREIGN KEY(instance_id,obligation_id,revision) REFERENCES contribution.obligation_line(instance_id,obligation_id,revision),
    FOREIGN KEY(instance_id,obligation_id,allocation_id) REFERENCES contribution.collection(instance_id,obligation_id,id),
    FOREIGN KEY(instance_id,proof_version) REFERENCES contribution.proof,
    CHECK(NOT carried OR allocation_id IS NOT NULL)
);

-- +goose StatementBegin
DO $$
DECLARE name text;
BEGIN
    FOREACH name IN ARRAY ARRAY['source_record','source_purpose_use','policy','agency_account','enrollment','proof','command_receipt',
        'regular_assessment','assignment_use','obligation_account','obligation_line','collection','reservation_review',
        'regular_adoption','adoption_line']
    LOOP
        EXECUTE format('CREATE TRIGGER immutable_regular BEFORE UPDATE OR DELETE ON contribution.%I FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()',name);
        EXECUTE format('GRANT SELECT, INSERT ON contribution.%I TO chnhcm_app',name);
    END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'retain original contribution sources and collections'; END $$;
-- +goose StatementEnd
