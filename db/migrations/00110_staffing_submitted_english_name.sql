-- +goose Up
-- The first 00105 acceptance build compared complete commands before dropping the old
-- columns. A database that completed that build had no top-level submitted English names.
-- Corrected 00105 also retains names supplied by the older public contract.
ALTER TABLE staffing.job_source
    ADD COLUMN IF NOT EXISTS submitted_name_en text,
    ADD COLUMN IF NOT EXISTS submitted_name_en_present boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT job_submitted_name_presence CHECK (submitted_name_en_present OR submitted_name_en IS NULL);

ALTER TABLE staffing.position_source
    ADD COLUMN IF NOT EXISTS submitted_name_en text,
    ADD COLUMN IF NOT EXISTS submitted_name_en_present boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT position_submitted_name_presence CHECK (submitted_name_en_present OR submitted_name_en IS NULL);

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('staffing.job_submission_fields') IS NULL THEN
        ALTER VIEW staffing.job_submission_details RENAME TO job_submission_fields;
    END IF;
    IF to_regclass('staffing.position_submission_fields') IS NULL THEN
        ALTER VIEW staffing.position_submission_details RENAME TO position_submission_fields;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW staffing.job_submission_details AS
SELECT f.instance_id, f.object_id, f.source_id,
       CASE WHEN s.submitted_name_en_present THEN
           jsonb_set(f.command, '{Input,nameEn}', coalesce(to_jsonb(s.submitted_name_en), 'null'::jsonb))
       ELSE f.command END AS command,
       f.actor
FROM staffing.job_submission_fields f
JOIN staffing.job_source s USING (instance_id, object_id, source_id);

CREATE OR REPLACE VIEW staffing.position_submission_details AS
SELECT f.instance_id, f.object_id, f.source_id,
       CASE WHEN s.submitted_name_en_present THEN
           jsonb_set(f.command, '{Input,nameEn}', coalesce(to_jsonb(s.submitted_name_en), 'null'::jsonb))
       ELSE f.command END AS command,
       f.actor
FROM staffing.position_submission_fields f
JOIN staffing.position_source s USING (instance_id, object_id, source_id);

REVOKE SELECT ON staffing.job_submission_fields, staffing.position_submission_fields FROM chnhcm_app;
GRANT SELECT ON staffing.job_submission_details, staffing.position_submission_details TO chnhcm_app;

-- +goose Down
SELECT 1/0;
