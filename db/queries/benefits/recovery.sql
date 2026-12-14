-- name: CommandClosed :one
SELECT EXISTS (SELECT FROM benefits.closed_request
 WHERE instance_id = $1 AND subject_id = $2 AND operation = $3 AND request_id = $4
   AND target_id = $5 AND enrollment_id IS NOT DISTINCT FROM sqlc.narg(enrollment_id)::uuid
   AND month IS NOT DISTINCT FROM sqlc.narg(month)::date);

-- name: CloseCommand :exec
INSERT INTO benefits.closed_request (instance_id, subject_id, operation, request_id, target_id, enrollment_id, month)
VALUES ($1,$2,$3,$4,$5,sqlc.narg(enrollment_id),sqlc.narg(month)) ON CONFLICT DO NOTHING;

-- name: ReceiptForTarget :one
SELECT EXISTS (
    SELECT FROM benefits.command_receipt r
    LEFT JOIN benefits.enrollment_revision er ON (er.instance_id,er.revision) = (r.instance_id,r.enrollment_revision)
    LEFT JOIN benefits.enrollment e ON (e.instance_id,e.id) = (er.instance_id,er.enrollment_id)
    LEFT JOIN benefits.cost_revision cr ON (cr.instance_id,cr.revision) = (r.instance_id,r.cost_revision)
    LEFT JOIN benefits.cost c ON (c.instance_id,c.id) = (cr.instance_id,cr.cost_id)
    WHERE r.instance_id = $1 AND r.subject_id = $2 AND r.operation = $3 AND r.request_id = $4
        AND (e.person_id = sqlc.arg(target_id)::uuid OR
             (c.assignment_id = sqlc.arg(target_id)::uuid AND c.enrollment_id = sqlc.narg(enrollment_id)::uuid AND c.month = sqlc.narg(month)::date)));

-- name: CreatePeopleQuery :exec
INSERT INTO benefits.people_query (instance_id, subject_id, session_id, ref, keyword, expires_at)
VALUES ($1,$2,$3,$4,$5,clock_timestamp()+interval '30 minutes');

-- name: PeopleKeyword :one
SELECT keyword FROM benefits.people_query
WHERE instance_id = $1 AND subject_id = $2 AND session_id = $3 AND ref = $4 AND expires_at > clock_timestamp();

-- name: DropPeopleQueries :exec
DELETE FROM benefits.people_query WHERE instance_id = $1 AND session_id = $2;

-- name: SweepPeopleQueries :exec
DELETE FROM benefits.people_query WHERE instance_id = $1 AND expires_at <= clock_timestamp();
