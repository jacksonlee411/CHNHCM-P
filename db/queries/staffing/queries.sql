-- name: LoadFamilyHead :one
SELECT timeline::jsonb AS head FROM staffing.classification_current WHERE directory_kind='jobfamily' AND instance_id=sqlc.arg(instance_id)::uuid AND enterprise_id=sqlc.arg(enterprise_id)::uuid AND object_id=sqlc.arg(id)::uuid;

-- name: ListDependentJobPeriods :many
WITH dependent_jobs AS MATERIALIZED (
    SELECT DISTINCT j.instance_id, j.id, j.code, j.source_id, j.source_no
    FROM staffing.job j
    JOIN staffing.job_source_member hit ON (hit.instance_id,hit.object_id,hit.source_id)=(j.instance_id,j.id,j.source_id)
    JOIN staffing.job_revision ref ON (ref.instance_id,ref.object_id,ref.record_id,ref.revision)=(hit.instance_id,hit.object_id,hit.record_id,hit.revision)
    WHERE j.instance_id=sqlc.arg(instance_id) AND j.enterprise_id=sqlc.arg(enterprise_id)
      AND ((sqlc.arg(by_function)::boolean AND ref.data_job_function_id=sqlc.arg(reference_id)::uuid)
        OR (NOT sqlc.arg(by_function)::boolean AND ref.data_job_family_id=sqlc.arg(reference_id)::uuid
            AND ref.record_type<>'DEACTIVATE'))
)
SELECT j.id::text AS job_id, j.code, j.source_id::text AS source_id, j.source_no,
       m.record_id::text AS record_id, m.revision::text AS revision,
       r.record_date::text AS start_date, coalesce(r.record_end::text,'')::text AS end_date,
       r.record_type, coalesce(r.data_job_family_id::text,'')::text AS family_id,
       coalesce(r.data_job_function_id::text,'')::text AS function_id
FROM dependent_jobs j
JOIN staffing.job_source_member m ON (m.instance_id,m.object_id,m.source_id)=(j.instance_id,j.id,j.source_id)
JOIN staffing.job_revision r ON (r.instance_id,r.object_id,r.record_id,r.revision)=(m.instance_id,m.object_id,m.record_id,m.revision)
ORDER BY j.id,m.ordinal;

-- name: ListClassificationReferenceFacts :many
SELECT h.id::text AS object_id,h.code::text AS code,h.source_id::text AS source_id,
    r.record_id::text AS record_id,r.start_date::text AS start_date,
    COALESCE(r.end_date::text,'')::text AS end_date,r.operation_type::text AS operation_type,coalesce(r.name,'')::text AS name
FROM staffing.classification_identity h JOIN staffing.classification_read r
    ON (r.directory_kind,r.instance_id,r.object_id,r.source_id)=(h.directory_kind,h.instance_id,h.id,h.source_id)
WHERE h.directory_kind=sqlc.arg(kind)::text AND h.instance_id=sqlc.arg(instance_id)::uuid AND h.enterprise_id=sqlc.arg(enterprise_id)::uuid
ORDER BY h.code,h.id,r.start_date;
-- name: LoadFamilySource :one
SELECT timeline::jsonb AS snapshot FROM staffing.classification_timeline WHERE directory_kind='jobfamily' AND instance_id=sqlc.arg(instance_id)::uuid AND object_id=sqlc.arg(object_id)::uuid AND source_id=sqlc.arg(source_id)::uuid;
-- name: LoadJobHead :one
SELECT v.publication::jsonb FROM staffing.job h JOIN staffing.job_publication v
  ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id)
WHERE h.instance_id=$1 AND h.enterprise_id=$2 AND h.id=$3;
-- name: LoadJobSource :one
SELECT publication::jsonb FROM staffing.job_publication WHERE instance_id=$1 AND object_id=$2 AND source_id=$3;
-- name: LoadGradeHead :one
SELECT head::jsonb AS head FROM staffing.grade_current WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3;
-- name: LoadGradeSource :one
SELECT snapshot::jsonb AS snapshot FROM staffing.grade_timeline WHERE instance_id=$1 AND object_id=$2 AND source_id=$3;

-- name: LoadGradeLadderHead :one
SELECT head::jsonb AS head FROM staffing.grade_ladder_current WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3;
-- name: LoadGradeLadderSource :one
SELECT snapshot::jsonb AS snapshot FROM staffing.grade_ladder_timeline WHERE instance_id=$1 AND object_id=$2 AND source_id=$3;

-- name: ListGradeReferenceFacts :many
SELECT h.id::text AS grade_id,h.code,r.start_date::text AS start_date,
 COALESCE(r.end_date::text,'')::text AS end_date,
 COALESCE(r.operation_type,'')::text AS operation_type,
 COALESCE(r.name,'')::text AS name
FROM staffing.grade h
JOIN staffing.grade_current_record r ON (r.instance_id,r.object_id,r.source_id)=(h.instance_id,h.id,h.source_id)
WHERE h.instance_id=$1 AND h.enterprise_id=$2
ORDER BY h.code,h.id,r.start_date;

-- name: LoadPositionHead :one
SELECT v.publication::jsonb FROM staffing.position h JOIN staffing.position_publication v
  ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id)
WHERE h.instance_id=$1 AND h.enterprise_id=$2 AND h.id=$3;
-- name: LoadPositionSource :one
SELECT publication::jsonb FROM staffing.position_publication WHERE instance_id=$1 AND object_id=$2 AND source_id=$3;

-- name: LoadJobFunctionHead :one
SELECT timeline::jsonb AS head FROM staffing.classification_current WHERE directory_kind='jobfunction' AND instance_id=sqlc.arg(instance_id)::uuid AND enterprise_id=sqlc.arg(enterprise_id)::uuid AND object_id=sqlc.arg(id)::uuid;
-- name: LoadJobFunctionSource :one
SELECT timeline::jsonb AS snapshot FROM staffing.classification_timeline WHERE directory_kind='jobfunction' AND instance_id=sqlc.arg(instance_id)::uuid AND object_id=sqlc.arg(object_id)::uuid AND source_id=sqlc.arg(source_id)::uuid;

-- name: LegacyJobFunctionEvidence :many
SELECT object_id::text AS job,source_id::text AS source,record_id::text AS record,revision::text AS revision
FROM staffing.job_function_legacy
WHERE instance_id=sqlc.arg(instance)::uuid AND object_id=ANY(sqlc.arg(objects)::uuid[])
 AND source_id=ANY(sqlc.arg(sources)::uuid[]);
