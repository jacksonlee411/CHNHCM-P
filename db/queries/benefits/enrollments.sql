-- name: CurrentEnrollmentsForPerson :many
SELECT sqlc.embed(e), sqlc.embed(r), o.name AS option_name
FROM benefits.enrollment e
JOIN benefits.plan_option o ON (o.instance_id, o.id) = (e.instance_id, e.option_id)
JOIN benefits.enrollment_revision r ON (r.instance_id, r.enrollment_id) = (e.instance_id, e.id)
WHERE e.instance_id = sqlc.arg(instance_id) AND e.person_id = sqlc.arg(person_id)
    AND NOT EXISTS (
        SELECT FROM benefits.enrollment_revision successor
        WHERE (successor.instance_id, successor.enrollment_id, successor.previous_revision) =
            (r.instance_id, r.enrollment_id, r.revision)
    )
ORDER BY lower(r.period), e.id;

-- name: OriginalEnrollmentForPerson :one
SELECT sqlc.embed(e), sqlc.embed(r), o.name AS option_name
FROM benefits.enrollment e
JOIN benefits.plan_option o ON (o.instance_id, o.id) = (e.instance_id, e.option_id)
JOIN benefits.enrollment_revision r ON (r.instance_id, r.enrollment_id) = (e.instance_id, e.id)
WHERE e.instance_id = sqlc.arg(instance_id) AND e.person_id = sqlc.arg(person_id)
    AND e.id = sqlc.arg(enrollment_id) AND r.revision = sqlc.arg(revision);

-- name: EnrollmentOptionsAt :many
SELECT o.id, o.name
FROM benefits.plan_option o
WHERE o.instance_id = sqlc.arg(instance_id)
    AND o.period @> sqlc.arg(start_on)::date
    AND NOT EXISTS (
        SELECT FROM benefits.enrollment e
        JOIN benefits.enrollment_revision r ON (r.instance_id, r.enrollment_id) = (e.instance_id, e.id)
        WHERE e.instance_id = o.instance_id AND e.person_id = sqlc.arg(person_id) AND e.option_id = o.id
            AND r.period @> sqlc.arg(start_on)::date AND NOT r.deleted
            AND NOT EXISTS (
                SELECT FROM benefits.enrollment_revision successor
                WHERE (successor.instance_id, successor.enrollment_id, successor.previous_revision) =
                    (r.instance_id, r.enrollment_id, r.revision)
            )
    )
ORDER BY o.name, o.id;
