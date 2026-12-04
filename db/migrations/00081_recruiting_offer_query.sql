-- +goose Up
CREATE TABLE recruiting.offer_query (
    instance_id uuid NOT NULL,
    subject uuid NOT NULL,
    session_id uuid NOT NULL,
    ref uuid NOT NULL,
    person_id uuid,
    keyword text NOT NULL CHECK (char_length(keyword) BETWEEN 1 AND 200),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (instance_id, session_id, subject, ref)
);
CREATE INDEX offer_query_expiry ON recruiting.offer_query (instance_id, expires_at);
GRANT SELECT, INSERT, DELETE ON recruiting.offer_query TO chnhcm_app;

-- +goose Down
SELECT 1/0;
