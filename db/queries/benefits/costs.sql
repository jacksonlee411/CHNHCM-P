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
