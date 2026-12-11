-- +goose Up
ALTER TABLE worktime.publication
    ADD COLUMN status text NOT NULL DEFAULT 'confirmed',
    ALTER COLUMN days DROP NOT NULL,
    ADD CHECK ((status = 'confirmed' AND days IS NOT NULL)
        OR (status = 'withdrawn' AND previous_revision IS NOT NULL AND days IS NULL
            AND date_count IS NULL AND absence_revision IS NULL)),
    ADD UNIQUE (instance_id, revision, month, status);

CREATE TABLE worktime.publication_coverage (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    month date NOT NULL,
    status text NOT NULL DEFAULT 'confirmed' CHECK (status = 'confirmed'),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)
        AND extract(day FROM month) = 1 AND lower(period) >= month AND upper(period) <= (month + interval '1 month')::date),
    PRIMARY KEY (instance_id, revision, period),
    FOREIGN KEY (instance_id, revision, month, status) REFERENCES worktime.publication (instance_id, revision, month, status),
    EXCLUDE USING gist (instance_id WITH =, revision WITH =, period WITH &&)
);
CREATE TRIGGER immutable_publication_coverage BEFORE UPDATE OR DELETE ON worktime.publication_coverage
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT, INSERT ON worktime.publication_coverage TO chnhcm_app;

CREATE SCHEMA benefits;
GRANT USAGE ON SCHEMA benefits TO chnhcm_app;

CREATE TABLE benefits.plan_option (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    name text NOT NULL CHECK (btrim(name) <> ''),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    PRIMARY KEY (instance_id, id)
);

CREATE TABLE benefits.enrollment (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    person_id uuid NOT NULL,
    option_id uuid NOT NULL,
    PRIMARY KEY (instance_id, id),
    FOREIGN KEY (instance_id, option_id) REFERENCES benefits.plan_option (instance_id, id)
);
CREATE INDEX benefit_enrollment_person ON benefits.enrollment (instance_id, person_id, option_id, id);

CREATE TABLE benefits.enrollment_revision (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    enrollment_id uuid NOT NULL,
    previous_revision uuid,
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    deleted boolean NOT NULL CHECK (NOT deleted OR previous_revision IS NOT NULL),
    subject_id uuid NOT NULL,
    operator_name text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id, revision),
    UNIQUE (instance_id, enrollment_id, revision),
    UNIQUE (instance_id, enrollment_id, previous_revision),
    FOREIGN KEY (instance_id, enrollment_id) REFERENCES benefits.enrollment (instance_id, id),
    FOREIGN KEY (instance_id, enrollment_id, previous_revision)
        REFERENCES benefits.enrollment_revision (instance_id, enrollment_id, revision),
    CHECK (previous_revision <> revision)
);
CREATE UNIQUE INDEX enrollment_first_revision ON benefits.enrollment_revision (instance_id, enrollment_id)
    WHERE previous_revision IS NULL;

CREATE TABLE benefits.cost (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    enrollment_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    purpose text NOT NULL CHECK (purpose = 'personal_deduction'),
    assignment_id uuid NOT NULL,
    currency text NOT NULL CHECK (currency = 'CNY'),
    PRIMARY KEY (instance_id, id),
    UNIQUE (instance_id, id, enrollment_id),
    UNIQUE (instance_id, enrollment_id, month, purpose),
    FOREIGN KEY (instance_id, enrollment_id) REFERENCES benefits.enrollment (instance_id, id)
);
CREATE INDEX benefit_cost_pay_month ON benefits.cost (instance_id, assignment_id, month, purpose);

CREATE TABLE benefits.cost_revision (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    cost_id uuid NOT NULL,
    previous_revision uuid,
    enrollment_id uuid NOT NULL,
    enrollment_revision uuid NOT NULL,
    assignment_source uuid NOT NULL,
    business_at date NOT NULL,
    status text NOT NULL,
    personal_cents bigint CHECK (personal_cents >= 0),
    employer_cents bigint CHECK (employer_cents >= 0),
    subject_id uuid NOT NULL,
    operator_name text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id, revision),
    UNIQUE (instance_id, cost_id, revision),
    UNIQUE (instance_id, cost_id, previous_revision),
    FOREIGN KEY (instance_id, cost_id, enrollment_id) REFERENCES benefits.cost (instance_id, id, enrollment_id),
    FOREIGN KEY (instance_id, cost_id, previous_revision)
        REFERENCES benefits.cost_revision (instance_id, cost_id, revision),
    FOREIGN KEY (instance_id, enrollment_id, enrollment_revision)
        REFERENCES benefits.enrollment_revision (instance_id, enrollment_id, revision),
    CHECK (previous_revision <> revision),
    CHECK ((status = 'confirmed' AND personal_cents IS NOT NULL AND employer_cents IS NOT NULL)
        OR (status = 'withdrawn' AND previous_revision IS NOT NULL AND personal_cents IS NULL AND employer_cents IS NULL))
);
CREATE UNIQUE INDEX cost_first_revision ON benefits.cost_revision (instance_id, cost_id) WHERE previous_revision IS NULL;

CREATE TABLE benefits.command_receipt (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    operation text NOT NULL CHECK (btrim(operation) <> ''),
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    enrollment_revision uuid,
    cost_revision uuid,
    CHECK (num_nonnulls(enrollment_revision, cost_revision) = 1),
    PRIMARY KEY (instance_id, subject_id, operation, request_id),
    FOREIGN KEY (instance_id, enrollment_revision) REFERENCES benefits.enrollment_revision (instance_id, revision),
    FOREIGN KEY (instance_id, cost_revision) REFERENCES benefits.cost_revision (instance_id, revision)
);

-- +goose StatementBegin
CREATE FUNCTION benefits.immutable_source() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'benefit sources are immutable';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER immutable_option BEFORE UPDATE OR DELETE ON benefits.plan_option
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
CREATE TRIGGER immutable_enrollment BEFORE UPDATE OR DELETE ON benefits.enrollment
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
CREATE TRIGGER immutable_enrollment_revision BEFORE UPDATE OR DELETE ON benefits.enrollment_revision
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
CREATE TRIGGER immutable_cost BEFORE UPDATE OR DELETE ON benefits.cost
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
CREATE TRIGGER immutable_cost_revision BEFORE UPDATE OR DELETE ON benefits.cost_revision
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
CREATE TRIGGER immutable_command_receipt BEFORE UPDATE OR DELETE ON benefits.command_receipt
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
GRANT SELECT, INSERT ON ALL TABLES IN SCHEMA benefits TO chnhcm_app;

-- +goose Down
SELECT 1/0;
