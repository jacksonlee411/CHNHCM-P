-- +goose Up
-- Keep the original primary and direct-successor keys. A ledger may start
-- consuming an identity after several revisions of the same business number.
CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal);

-- +goose Down
DROP INDEX tax.tax_source_order;
