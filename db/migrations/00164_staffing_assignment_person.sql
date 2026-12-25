-- +goose Up
-- The complete assignment census includes the primary record (zero).
-- The positive record number uniqueness constraint remains unchanged.
CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id);

-- +goose Down
DROP INDEX staffing.assignment_by_person;
