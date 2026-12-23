-- name: FindLogin :one
SELECT p.principal_id,p.login,p.state,c.iterations,c.salt,c.password_hash
FROM access.principal p JOIN access.credential c USING(instance_id,principal_id)
WHERE p.instance_id=$1 AND p.normalized_login=$2;

-- name: LockPolicyShared :one
SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR SHARE;

-- name: LockPolicyExclusive :one
SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE;

-- name: ReadGrants :many
-- The guard holds the subject row before locking the referenced policy versions.
SELECT g.grant_id::uuid AS grant_id,g.attribution::jsonb AS attribution,g.scope_kind::text AS scope_kind,
 g.scope_id::text AS scope_id,g.action::text AS action,g.read_fields::text[] AS read_fields,
 g.write_fields::text[] AS write_fields,g.purpose::text AS purpose,
 g.valid_from::timestamptz AS valid_from,g.valid_until::timestamptz AS valid_until
FROM access.read_subject_grants(sqlc.arg(instance_id)::uuid,sqlc.arg(principal_id)::uuid) g
JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(sqlc.arg(instance_id)::uuid,g.grant_id,1)
JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(issued.instance_id,'scope',issued.scope_id)
WHERE (g.scope_kind='hr_service')=(origin.scope_kind='hr_service')
 AND ((g.scope_kind NOT IN ('compplan','graderate','grade','payroll_source_assignment','benefit_enrollment_person')
   AND origin.scope_kind NOT IN ('compplan','graderate','grade','payroll_source_assignment','benefit_enrollment_person'))
 OR (g.scope_kind=origin.scope_kind AND g.scope_id=origin.scope_id::text))
ORDER BY g.grant_id,g.action;

-- name: FindSessionSubject :one
SELECT principal_id FROM access.session WHERE instance_id=$1 AND token_digest=$2;

-- name: ReadSession :one
SELECT s.session_id,s.principal_id,p.login,p.state,s.csrf_value,s.idle_expires_at,s.absolute_expires_at,s.revoked_at,clock_timestamp()::timestamptz AS observed_at
FROM access.session s JOIN access.principal p USING(instance_id,principal_id)
WHERE s.instance_id=$1 AND s.token_digest=$2;

-- name: TouchSession :exec
UPDATE access.session SET last_seen_at=GREATEST(last_seen_at,sqlc.arg(accessed_at)::timestamptz),idle_expires_at=GREATEST(idle_expires_at,LEAST(sqlc.arg(accessed_at)::timestamptz+interval '30 minutes',absolute_expires_at))
WHERE instance_id=$1 AND session_id=$2;

-- name: EndSession :exec
UPDATE access.session SET revoked_at=clock_timestamp() WHERE instance_id=$1 AND session_id=$2 AND revoked_at IS NULL;
