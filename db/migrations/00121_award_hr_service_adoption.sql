-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM (VALUES (102), (118)) dep(version)
        WHERE (SELECT is_applied FROM public.goose_db_version
               WHERE version_id=dep.version ORDER BY id DESC LIMIT 1) IS DISTINCT FROM true) THEN
        RAISE EXCEPTION '00121 requires applied migrations 00102 and 00118';
    END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE compensation.award_hr_service_adoption (
    instance_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    award_id uuid NOT NULL,
    revision uuid NOT NULL,
    employment_id uuid NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('employment','assignment','unregistered')),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    publication uuid,
    record_id uuid,
    record_revision uuid,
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
    PRIMARY KEY (instance_id,award_id,revision),
    FOREIGN KEY (instance_id,assignment_id,award_id,revision)
        REFERENCES compensation.award_revision(instance_id,assignment_id,award_id,revision),
    CHECK (num_nonnulls(publication,record_id,record_revision,area_id,area_name,area_source,area_record,area_revision)
           = CASE WHEN source_kind='unregistered' THEN 0 ELSE 8 END),
    CHECK (num_nonnulls(subarea_id,subarea_name,subarea_source,subarea_record,subarea_revision) IN (0,5)),
    CHECK (subarea_id IS NULL OR area_id IS NOT NULL AND subarea_id <> area_id)
);
CREATE TRIGGER immutable_award_hr_service BEFORE UPDATE OR DELETE ON compensation.award_hr_service_adoption
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT, INSERT ON compensation.award_hr_service_adoption TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION compensation.award_hr_service_original(r compensation.award_revision) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
 SELECT jsonb_strip_nulls(jsonb_build_object('employmentId',a.employment_id,'assignmentId',a.assignment_id,
     'sourceKind',a.source_kind,'from',lower(a.period),'until',upper(a.period),
     'sourceVersion',a.publication,'recordId',a.record_id,'revision',a.record_revision,
     'areaId',a.area_id,'areaName',a.area_name,'areaSource',a.area_source,'areaRecord',a.area_record,'areaRevision',a.area_revision,
     'subareaId',a.subarea_id,'subareaName',a.subarea_name,'subareaSource',a.subarea_source,'subareaRecord',a.subarea_record,'subareaRevision',a.subarea_revision))
 FROM compensation.award_hr_service_adoption a WHERE (a.instance_id,a.award_id,a.revision)=(r.instance_id,r.award_id,r.revision)
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
