-- +goose Up
CREATE TABLE compensation.raise_allocation (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL CHECK(version>0),
 state text NOT NULL CHECK(state IN ('RESERVED','RELEASED','CONFIRMED')),
 parts jsonb NOT NULL, costs jsonb NOT NULL, basis_token text NOT NULL,
 award_id uuid, revision uuid, submission_id uuid,
 operator_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(instance_id,line_id,version),
 FOREIGN KEY(instance_id,line_id) REFERENCES compensation.raise_line,
 FOREIGN KEY(instance_id,award_id,revision) REFERENCES compensation.award_revision,
 CHECK ((state='CONFIRMED')=(award_id IS NOT NULL) AND (award_id IS NULL)=(revision IS NULL) AND (revision IS NULL)=(submission_id IS NULL))
);
CREATE UNIQUE INDEX raise_confirm_line ON compensation.raise_allocation(instance_id,line_id) WHERE state='CONFIRMED';
CREATE UNIQUE INDEX raise_confirm_award ON compensation.raise_allocation(instance_id,award_id) WHERE state='CONFIRMED';
CREATE TABLE compensation.raise_budget_entry (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL, reference text NOT NULL,
 reserved_delta bigint NOT NULL, committed_delta bigint NOT NULL,
 PRIMARY KEY(instance_id,line_id,version,reference),
 FOREIGN KEY(instance_id,line_id,version) REFERENCES compensation.raise_allocation,
 FOREIGN KEY(instance_id,reference) REFERENCES compensation.raise_pool,
 CHECK(reserved_delta<>0 OR committed_delta<>0)
);
CREATE INDEX raise_budget_by_pool ON compensation.raise_budget_entry(instance_id,reference);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.raise_allocation FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.raise_budget_entry FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.raise_allocation,compensation.raise_budget_entry TO chnhcm_app;
-- +goose Down
SELECT 1/0;
