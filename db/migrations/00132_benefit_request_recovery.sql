-- +goose Up
-- A negative resolution fences a late request without inventing its input
-- or creating a successful command_receipt.
CREATE TABLE benefits.closed_request (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    operation text NOT NULL CHECK (operation IN
        ('enroll','correct_enrollment','delete_enrollment','confirm_cost','correct_cost','withdraw_cost')),
    request_id uuid NOT NULL,
    target_id uuid NOT NULL, -- enrollment person or cost assignment
    enrollment_id uuid,
    month date,
    closed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (CASE WHEN operation IN ('enroll','correct_enrollment','delete_enrollment')
        THEN enrollment_id IS NULL AND month IS NULL
        ELSE enrollment_id IS NOT NULL AND month IS NOT NULL AND extract(day FROM month) = 1 END),
    UNIQUE NULLS NOT DISTINCT (instance_id, subject_id, operation, request_id, target_id, enrollment_id, month)
);
CREATE TRIGGER immutable_closed_request BEFORE UPDATE OR DELETE ON benefits.closed_request
    FOR EACH ROW EXECUTE FUNCTION benefits.immutable_source();
GRANT SELECT, INSERT ON benefits.closed_request TO chnhcm_app;

CREATE TABLE benefits.people_query (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    session_id uuid NOT NULL,
    ref uuid NOT NULL,
    keyword text NOT NULL CHECK (char_length(keyword) BETWEEN 1 AND 200),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (instance_id, session_id, subject_id, ref)
);
CREATE INDEX people_query_expiry ON benefits.people_query (instance_id, expires_at);
GRANT SELECT, INSERT, DELETE ON benefits.people_query TO chnhcm_app;

-- +goose Down
SELECT 1/0;
