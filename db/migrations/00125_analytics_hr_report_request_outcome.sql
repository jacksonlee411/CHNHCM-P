-- +goose Up
CREATE TABLE analytics.hr_report_request_outcome (
    instance_id uuid NOT NULL,
    actor uuid NOT NULL,
    request_kind text NOT NULL CHECK (request_kind IN ('publish','export')),
    request_id uuid NOT NULL,
    applied boolean NOT NULL,
    PRIMARY KEY(instance_id,actor,request_kind,request_id)
);
INSERT INTO analytics.hr_report_request_outcome(instance_id,actor,request_kind,request_id,applied)
SELECT instance_id,actor,'publish',request_id,true FROM analytics.hr_report_receipt
UNION ALL SELECT instance_id,actor,'export',request_id,true FROM analytics.hr_report_export;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_request_outcome
FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
GRANT SELECT, INSERT ON analytics.hr_report_request_outcome TO chnhcm_app;

-- +goose Down
SELECT 1/0;
