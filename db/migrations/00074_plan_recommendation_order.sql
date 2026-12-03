-- +goose Up
CREATE TABLE configuration.plan_recommendation_revision (
    instance_id uuid NOT NULL, enterprise_id uuid NOT NULL, revision uuid NOT NULL,
    ordinal bigint GENERATED ALWAYS AS IDENTITY, effective_date date NOT NULL, deleted boolean NOT NULL,
    entries jsonb NOT NULL CHECK (jsonb_typeof(entries) = 'array'),
    subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
    operator_name text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id, enterprise_id, revision), UNIQUE (instance_id, enterprise_id, subject_id, request_id)
);
CREATE INDEX recommendation_dates ON configuration.plan_recommendation_revision(instance_id,enterprise_id,effective_date,ordinal DESC);
CREATE VIEW configuration.plan_recommendation_period AS
    SELECT *, daterange(effective_date, lead(effective_date) OVER (PARTITION BY instance_id,enterprise_id ORDER BY effective_date), '[)') AS period
    FROM (SELECT DISTINCT ON(instance_id,enterprise_id,effective_date) * FROM configuration.plan_recommendation_revision
          ORDER BY instance_id,enterprise_id,effective_date,ordinal DESC) head WHERE NOT deleted;
CREATE TRIGGER immutable_recommendation BEFORE UPDATE OR DELETE ON configuration.plan_recommendation_revision
    FOR EACH ROW EXECUTE FUNCTION configuration.immutable_policy();
GRANT SELECT,INSERT ON configuration.plan_recommendation_revision TO chnhcm_app;
GRANT SELECT ON configuration.plan_recommendation_period TO chnhcm_app;
GRANT USAGE ON SEQUENCE configuration.plan_recommendation_revision_ordinal_seq TO chnhcm_app;
ALTER TABLE payroll.calendar_revision DROP CONSTRAINT calendar_revision_basis_check,
    ADD CHECK (basis IN ('WEEKDAYS','CALENDAR','MIXED'));
-- +goose Down
SELECT 1/0;
