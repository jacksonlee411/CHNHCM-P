-- name: LockCostMonthForRead :exec
SELECT pg_advisory_xact_lock_shared(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: CurrentPersonalCosts :many
SELECT sqlc.embed(c), sqlc.embed(r), e.person_id, e.option_id
FROM benefits.cost c
JOIN benefits.enrollment e ON (e.instance_id, e.id) = (c.instance_id, c.enrollment_id)
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.assignment_id = sqlc.arg(assignment_id)
    AND c.month = sqlc.arg(month) AND c.purpose = sqlc.arg(purpose)
    AND NOT EXISTS (
        SELECT FROM benefits.cost_revision successor
        WHERE (successor.instance_id, successor.cost_id, successor.previous_revision) = (r.instance_id, r.cost_id, r.revision)
    )
ORDER BY c.id;

-- name: OriginalPersonalCost :one
SELECT sqlc.embed(c), sqlc.embed(r), e.person_id, e.option_id
FROM benefits.cost c
JOIN benefits.enrollment e ON (e.instance_id, e.id) = (c.instance_id, c.enrollment_id)
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.assignment_id = sqlc.arg(assignment_id)
    AND c.month = sqlc.arg(month) AND c.purpose = sqlc.arg(purpose)
    AND c.id = sqlc.arg(cost_id) AND r.revision = sqlc.arg(revision);

-- name: PositivePersonalCostAssignments :many
SELECT DISTINCT e.person_id, c.assignment_id
FROM benefits.cost c
JOIN benefits.enrollment e ON (e.instance_id, e.id) = (c.instance_id, c.enrollment_id)
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.month = sqlc.arg(month)
    AND (sqlc.narg(person_id)::uuid IS NULL OR e.person_id = sqlc.narg(person_id)::uuid)
    AND c.purpose = sqlc.arg(purpose)
    AND NOT EXISTS (
        SELECT FROM benefits.cost_revision successor
        WHERE (successor.instance_id, successor.cost_id, successor.previous_revision) = (r.instance_id, r.cost_id, r.revision)
    )
    AND r.status = 'confirmed' AND r.personal_cents > 0
ORDER BY e.person_id, c.assignment_id;
