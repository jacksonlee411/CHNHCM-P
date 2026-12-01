-- +goose Up
-- A missing comparison row denotes a legacy decision. A null side in a
-- recorded comparison denotes a known absence of salary at that operation.
CREATE TABLE compensation.award_comparison (
    instance_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    award_id uuid NOT NULL,
    revision uuid NOT NULL,
    previous_change uuid,
    before_award uuid,
    before_revision uuid,
    after_award uuid,
    after_revision uuid,
    operator_snapshot jsonb NOT NULL,
    PRIMARY KEY (instance_id, assignment_id, award_id, revision),
    CHECK ((before_award IS NULL) = (before_revision IS NULL)),
    CHECK ((after_award IS NULL) = (after_revision IS NULL)),
    FOREIGN KEY (instance_id, assignment_id, award_id, revision) REFERENCES compensation.award_revision(instance_id, assignment_id, award_id, revision),
    FOREIGN KEY (instance_id, assignment_id, before_award, before_revision) REFERENCES compensation.award_revision(instance_id, assignment_id, award_id, revision),
    FOREIGN KEY (instance_id, assignment_id, after_award, after_revision) REFERENCES compensation.award_revision(instance_id, assignment_id, award_id, revision)
);
CREATE TRIGGER immutable_comparison BEFORE UPDATE OR DELETE ON compensation.award_comparison
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT, INSERT ON compensation.award_comparison TO chnhcm_app;
-- +goose Down
SELECT 1/0;
