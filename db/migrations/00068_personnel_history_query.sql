-- +goose Up
CREATE TABLE personnel.history_query (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    session_id uuid NOT NULL,
    person_id uuid NOT NULL,
    assignment_id uuid,
    ref uuid PRIMARY KEY,
    expires_at timestamptz NOT NULL DEFAULT clock_timestamp() + interval '30 minutes',
    scope jsonb NOT NULL
);
CREATE INDEX history_query_expiry ON personnel.history_query(expires_at);
GRANT SELECT, INSERT, DELETE ON personnel.history_query TO chnhcm_app;
-- +goose Down
DROP TABLE personnel.history_query;
