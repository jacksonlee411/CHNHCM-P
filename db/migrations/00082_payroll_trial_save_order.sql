-- +goose Up
-- Leave released originals untouched. New inserts already hold their assignment lock.
ALTER TABLE payroll.trial ADD COLUMN save_order bigint;
CREATE SEQUENCE payroll.trial_save_order AS bigint OWNED BY payroll.trial.save_order;
ALTER TABLE payroll.trial ALTER COLUMN save_order SET DEFAULT nextval('payroll.trial_save_order');
GRANT USAGE ON SEQUENCE payroll.trial_save_order TO chnhcm_app;
CREATE INDEX trial_period_save_order ON payroll.trial
 (instance_id,period_id,assignment_id,save_order DESC NULLS LAST,recorded_at DESC,id DESC);

-- +goose Down
SELECT 1/0;
