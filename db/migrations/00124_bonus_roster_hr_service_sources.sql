-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF (SELECT is_applied FROM public.goose_db_version WHERE version_id=123 ORDER BY id DESC LIMIT 1) IS DISTINCT FROM true THEN
        RAISE EXCEPTION '00124 requires applied migration 00123';
    END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE compensation.bonus_roster_hr_service (
    instance_id uuid NOT NULL,
    line_id uuid NOT NULL,
    version integer NOT NULL,
    token text NOT NULL CHECK (token ~ '^[0-9a-f]{64}$'),
    PRIMARY KEY (instance_id,line_id,version),
    FOREIGN KEY (instance_id,line_id,version) REFERENCES compensation.bonus_roster(instance_id,line_id,version)
);
CREATE TABLE compensation.bonus_roster_hr_service_source (
    instance_id uuid NOT NULL,
    line_id uuid NOT NULL,
    version integer NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('qualification','month_end')),
    business_day date NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('unregistered','employment','assignment')),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    publication uuid,
    record_id uuid,
    revision uuid,
    area_id uuid,
    area_name text,
    area_source uuid,
    area_record uuid,
    area_revision uuid,
    subarea_id uuid,
    subarea_name text,
    subarea_source uuid,
    subarea_record uuid,
    subarea_revision uuid,
    PRIMARY KEY (instance_id,line_id,version,purpose,business_day,assignment_id),
    FOREIGN KEY (instance_id,line_id,version) REFERENCES compensation.bonus_roster_hr_service(instance_id,line_id,version),
    CHECK (period @> business_day),
    CHECK (num_nonnulls(publication,record_id,revision,area_id,area_source,area_record,area_revision)
           = CASE WHEN source_kind='unregistered' THEN 0 ELSE 7 END),
    CHECK (num_nonnulls(subarea_id,subarea_source,subarea_record,subarea_revision) IN (0,4)),
    CHECK (subarea_id IS NULL OR (area_id IS NOT NULL AND subarea_id<>area_id))
);
CREATE TRIGGER immutable_bonus_hr_service BEFORE UPDATE OR DELETE ON compensation.bonus_roster_hr_service
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_bonus_hr_service_source BEFORE UPDATE OR DELETE ON compensation.bonus_roster_hr_service_source
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT, INSERT ON compensation.bonus_roster_hr_service,compensation.bonus_roster_hr_service_source TO chnhcm_app;

ALTER FUNCTION compensation.bonus_roster_basis(compensation.bonus_roster) RENAME TO bonus_roster_fields;
-- +goose StatementBegin
CREATE FUNCTION compensation.bonus_roster_basis(r compensation.bonus_roster) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
    SELECT compensation.bonus_roster_fields(r) || coalesce((
        SELECT jsonb_build_object('serviceBasisToken', h.token) FROM compensation.bonus_roster_hr_service h
        WHERE (h.instance_id,h.line_id,h.version)=(r.instance_id,r.line_id,r.version)
    ),'{}'::jsonb)
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
