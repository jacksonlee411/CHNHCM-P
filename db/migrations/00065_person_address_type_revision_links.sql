-- +goose Up
-- Old snapshots keep their original values. They have no recorded predecessor.
ALTER TABLE personnel.address_type_revision
 ADD COLUMN previous_revision uuid,
 ADD CONSTRAINT address_type_previous_revision FOREIGN KEY(instance_id,item_id,previous_revision)
   REFERENCES personnel.address_type_revision(instance_id,item_id,revision),
 ADD CONSTRAINT address_type_distinct_previous CHECK (previous_revision <> revision),
 ADD CONSTRAINT address_type_single_successor UNIQUE(instance_id,item_id,previous_revision);

-- +goose Down
-- Dropping these links would discard the evidence for later corrections.
SELECT 1/0;
