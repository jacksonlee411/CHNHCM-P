-- +goose Up
-- New evidence belongs to one immutable identity revision. Never
-- fabricate a previous year's salary for an existing taxpayer.
ALTER TABLE tax.tax_identity
    ADD COLUMN housing_average_2024_cents bigint,
    ADD COLUMN housing_average_2024_proof text,
    ADD CONSTRAINT housing_average_2024_evidence CHECK (
      (housing_average_2024_cents IS NULL AND housing_average_2024_proof IS NULL)
      OR (housing_average_2024_cents IS NOT NULL AND housing_average_2024_cents > 0
          AND housing_average_2024_proof IS NOT NULL AND length(btrim(housing_average_2024_proof)) BETWEEN 1 AND 500)
    );

-- +goose Down
SELECT 1/0;
