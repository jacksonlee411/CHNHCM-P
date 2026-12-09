-- +goose Up
CREATE TABLE organization.hr_management_request_closure (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL,
 closed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,subject_id,request_id)
);
CREATE TRIGGER immutable_hr_management_request_closure BEFORE UPDATE OR DELETE
 ON organization.hr_management_request_closure FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
GRANT SELECT, INSERT ON organization.hr_management_request_closure TO chnhcm_app;

-- +goose Down
SELECT 1/0;
