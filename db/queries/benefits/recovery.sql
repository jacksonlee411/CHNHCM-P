-- name: CommandClosed :one
SELECT EXISTS (SELECT FROM benefits.closed_request
 WHERE instance_id = $1 AND subject_id = $2 AND operation = $3 AND request_id = $4);

-- name: CloseCommand :exec
INSERT INTO benefits.closed_request (instance_id, subject_id, operation, request_id)
VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING;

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
