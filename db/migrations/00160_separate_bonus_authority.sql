-- +goose Up
-- No old candidate, adopted revision or historical officer is inferred.
-- The original revision is the authority for whether M10 was consulted.
-- Existing revisions predate this check. Zero is reserved for unconsumed awards.
ALTER TABLE compensation.bonus_revision_outbox ADD COLUMN bonus_scope_size integer
    CHECK (bonus_scope_size >= 0);

CREATE INDEX bonus_grant_person_period ON compensation.bonus_grant(instance_id,person_id,effective_date,id);

-- One immutable anchor for each out-of-band customer publication. Prefixes
-- include even unused instruments, expired appointments and withdrawals.
CREATE TABLE payroll.bonus_register (
    instance_id uuid NOT NULL,
    edition bigint NOT NULL CHECK (edition>0),
    appointments integer NOT NULL CHECK (appointments>0),
    originals integer NOT NULL CHECK (originals>=0),
    withdrawals integer NOT NULL CHECK (withdrawals>=0),
    digest bytea NOT NULL CHECK (octet_length(digest)=32),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(instance_id,edition)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.bonus_register
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.bonus_register TO chnhcm_app;

-- A statement's original earning lines, actual grants and prior publication
-- are fixed by this first candidate, even if it is subsequently cancelled.
CREATE TABLE payroll.bonus_statement (
    instance_id uuid NOT NULL,
    pair_id uuid NOT NULL,
    candidate_id uuid NOT NULL,
    statement_hash text NOT NULL CHECK (statement_hash ~ '^[a-f0-9]{64}$'),
    tax_original uuid NOT NULL,
    contribution_original uuid NOT NULL,
    prior_tax_original uuid,
    prior_contribution_original uuid,
    PRIMARY KEY (instance_id,pair_id),
    UNIQUE (instance_id,candidate_id),
    UNIQUE (instance_id,tax_original),
    UNIQUE (instance_id,contribution_original),
    FOREIGN KEY (instance_id,candidate_id) REFERENCES payroll.settlement_candidate
      DEFERRABLE INITIALLY DEFERRED,
    CHECK (tax_original<>contribution_original)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.bonus_statement
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.bonus_statement TO chnhcm_app;

-- Actual effective segments are independent of the membership revision.
CREATE TABLE payroll.bonus_statement_segment (
    instance_id uuid NOT NULL,
    pair_id uuid NOT NULL,
    previous_side boolean NOT NULL,
    position integer NOT NULL CHECK (position>0),
    assignment_id uuid NOT NULL,
    assignment_source text NOT NULL,
    record_number integer NOT NULL CHECK (record_number>=0),
    active daterange NOT NULL CHECK (NOT isempty(active) AND NOT lower_inf(active) AND NOT upper_inf(active)),
    bu text NOT NULL,
    location text NOT NULL,
    tax_uses uuid[] NOT NULL,
    contribution_uses uuid[] NOT NULL,
    PRIMARY KEY(instance_id,pair_id,previous_side,position),
    FOREIGN KEY(instance_id,pair_id) REFERENCES payroll.bonus_statement
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.bonus_statement_segment
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.bonus_statement_segment TO chnhcm_app;

-- Historical scopes only apply to new separate payments.
ALTER TABLE payroll.settlement_receipt ADD COLUMN bonus_scope_size integer
    CHECK (bonus_scope_size IS NULL OR (bonus_scope_size>0 AND response_state IS NOT NULL AND response_state IN ('PENDING','SEALED')));

-- Reference the original objects only. Permissions are checked on each use.
CREATE TABLE payroll.bonus_review_scope (
    instance_id uuid NOT NULL,
    source_kind text NOT NULL,
    source_id uuid NOT NULL,
    position integer NOT NULL CHECK (position>0),
    original_result uuid,
    original_candidate uuid,
    assignment_id uuid NOT NULL,
    proposed boolean NOT NULL,
    payer_id uuid,
    definition_id uuid,
    group_id uuid,
    PRIMARY KEY(instance_id,source_kind,source_id,position),
    FOREIGN KEY(instance_id,original_result) REFERENCES payroll.sealed_result,
    FOREIGN KEY(instance_id,original_candidate) REFERENCES payroll.settlement_candidate,
    CHECK (CASE source_kind
        WHEN 'grant' THEN original_result IS NOT NULL AND original_candidate IS NULL
        WHEN 'prepare' THEN NOT proposed AND original_candidate IS NOT NULL AND original_candidate=source_id AND original_result IS NULL
        WHEN 'confirm' THEN NOT proposed AND original_result IS NOT NULL AND original_result=source_id AND original_candidate IS NULL
        ELSE false END),
    CHECK(num_nonnulls(payer_id,definition_id,group_id) IN (0,3))
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.bonus_review_scope
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.bonus_review_scope TO chnhcm_app;

-- The monetary decision, employee, month, assignment, authority, region,
-- reference, operator and ordered purpose pairs belong to the revision itself.
CREATE TABLE tax.bonus_source (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    original_id uuid NOT NULL,
    source_version integer NOT NULL CHECK (source_version>0),
    pair_id uuid NOT NULL,
    counterpart_id uuid NOT NULL,
    statement_hash text NOT NULL CHECK (statement_hash ~ '^[a-f0-9]{64}$'),
    appointment_id uuid NOT NULL,
    issuer_id uuid NOT NULL,
    trusted_from timestamptz NOT NULL,
    trusted_until timestamptz NOT NULL,
    issued_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    public_key bytea NOT NULL CHECK (octet_length(public_key)=32),
    signature bytea NOT NULL CHECK (octet_length(signature)=64),
    PRIMARY KEY (instance_id,revision),
    UNIQUE (instance_id,original_id),
    UNIQUE (instance_id,pair_id),
    FOREIGN KEY (instance_id,revision) REFERENCES tax.assessment,
    CHECK (original_id<>counterpart_id),
    CHECK (trusted_from<=issued_at AND issued_at<expires_at AND expires_at<=trusted_until)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON tax.bonus_source
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.bonus_source TO chnhcm_app;

-- The monetary decision, employee, month, assignment, authority, region,
-- reference, operator and ordered purpose pairs belong to the revision itself.
CREATE TABLE contribution.bonus_source (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    original_id uuid NOT NULL,
    source_version integer NOT NULL CHECK (source_version>0),
    pair_id uuid NOT NULL,
    counterpart_id uuid NOT NULL,
    statement_hash text NOT NULL CHECK (statement_hash ~ '^[a-f0-9]{64}$'),
    appointment_id uuid NOT NULL,
    issuer_id uuid NOT NULL,
    trusted_from timestamptz NOT NULL,
    trusted_until timestamptz NOT NULL,
    issued_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    public_key bytea NOT NULL CHECK (octet_length(public_key)=32),
    signature bytea NOT NULL CHECK (octet_length(signature)=64),
    employer_reference text NOT NULL CHECK (length(btrim(employer_reference)) BETWEEN 1 AND 500),
    PRIMARY KEY (instance_id,revision),
    UNIQUE (instance_id,original_id),
    UNIQUE (instance_id,pair_id),
    FOREIGN KEY (instance_id,revision) REFERENCES contribution.obligation,
    CHECK (original_id<>counterpart_id),
    CHECK (trusted_from<=issued_at AND issued_at<expires_at AND expires_at<=trusted_until)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON contribution.bonus_source
 FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON contribution.bonus_source TO chnhcm_app;

-- +goose Down
SELECT 1/0;
