-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF (SELECT is_applied FROM public.goose_db_version WHERE version_id=121 ORDER BY id DESC LIMIT 1) IS DISTINCT FROM true THEN
        RAISE EXCEPTION '00123 requires applied migration 00121';
    END IF;
END $$;
-- +goose StatementEnd

-- A FOLLOW allowance reuses the payer facts adopted by its own decision.
-- A plan correction must never substitute the employee's later service area.
CREATE TABLE compensation.allowance_hr_service_subject (
    instance_id uuid NOT NULL,
    allowance_revision uuid NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('unregistered','employment','assignment')),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    publication uuid,
    record_id uuid,
    revision uuid,
    area_id uuid,
    area_source uuid,
    area_record uuid,
    area_revision uuid,
    subarea_id uuid,
    subarea_source uuid,
    subarea_record uuid,
    subarea_revision uuid,
    PRIMARY KEY(instance_id,allowance_revision),
    FOREIGN KEY(instance_id,allowance_revision) REFERENCES compensation.allowance_revision(instance_id,id),
    CHECK (num_nonnulls(publication,record_id,revision,area_id,area_source,area_record,area_revision)
           = CASE WHEN source_kind='unregistered' THEN 0 ELSE 7 END),
    CHECK (num_nonnulls(subarea_id,subarea_source,subarea_record,subarea_revision) IN (0,4)),
    CHECK (subarea_id IS NULL OR (area_id IS NOT NULL AND subarea_id<>area_id))
);
CREATE TRIGGER immutable_allowance_hr_service BEFORE UPDATE OR DELETE ON compensation.allowance_hr_service_subject
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.allowance_hr_service_subject TO chnhcm_app;

-- +goose Down
SELECT 1/0;
