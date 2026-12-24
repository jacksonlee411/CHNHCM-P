-- +goose Up
-- Preserve exactly what the upgrader found. An upgrade digest cannot
-- attest to a missing declaration before this snapshot was taken.
LOCK TABLE tax.regular_assessment,tax.deduction_basis,tax.deduction_use IN ACCESS EXCLUSIVE MODE;
ALTER TABLE tax.regular_assessment
    ADD COLUMN deduction_digest bytea,
    ADD COLUMN deduction_at_upgrade boolean;
ALTER TABLE tax.regular_assessment DISABLE TRIGGER immutable_fact;
WITH declarations AS MATERIALIZED (
    SELECT instance_id,revision,
           string_agg(E'\nB|'||deduction_revision::text,'' ORDER BY deduction_revision) AS lines
    FROM tax.deduction_basis
    GROUP BY instance_id,revision
), enjoyed AS MATERIALIZED (
    SELECT instance_id,revision,
           string_agg(E'\nU|'||deduction_revision::text||'|'||to_char(month,'YYYY-MM-DD')||
                      '|'||cents::text||'|'||share_bps::text,'' ORDER BY deduction_revision,month) AS lines
    FROM tax.deduction_use
    WHERE assessment_revision IS NOT NULL
    GROUP BY instance_id,revision
)
UPDATE tax.regular_assessment target
SET deduction_at_upgrade=true, deduction_digest=sha256(convert_to(
    a.instance_id::text||'|'||a.revision::text||coalesce(d.lines,'')||coalesce(u.lines,''),'UTF8'))
FROM tax.regular_assessment a
LEFT JOIN declarations d USING(instance_id,revision)
LEFT JOIN enjoyed u USING(instance_id,revision)
WHERE (target.instance_id,target.revision)=(a.instance_id,a.revision);
ALTER TABLE tax.regular_assessment ENABLE TRIGGER immutable_fact;
ALTER TABLE tax.regular_assessment
    ALTER COLUMN deduction_digest SET NOT NULL,
    ALTER COLUMN deduction_at_upgrade SET NOT NULL,
    ADD CONSTRAINT deduction_digest_length CHECK (octet_length(deduction_digest)=32);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT FROM tax.regular_assessment) THEN
        RAISE EXCEPTION 'cannot discard retained deduction checks';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE tax.regular_assessment DROP COLUMN deduction_digest, DROP COLUMN deduction_at_upgrade;
