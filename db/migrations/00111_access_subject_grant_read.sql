-- +goose Up
-- +goose StatementBegin
-- A freshly populated instance can have hundreds of grants before ANALYZE.
-- Keep the locked policy versions from being rescanned for each grant. These
-- planner settings apply only while this subject's grants are being read.
CREATE FUNCTION access.read_subject_grants(p_instance uuid, p_principal uuid)
RETURNS TABLE (
    grant_id uuid, attribution jsonb, scope_kind text, scope_id text, action text,
    read_fields text[], write_fields text[], purpose text, valid_from timestamptz, valid_until timestamptz
)
LANGUAGE sql VOLATILE SECURITY INVOKER
SET enable_nestloop = off
SET jit = off
AS $function$
WITH bindings AS MATERIALIZED (
 SELECT instance_id,grant_id,purpose,valid_from,valid_until,role_id,scope_id,fields_id
 FROM access.grant_configuration_period c
 WHERE c.instance_id=p_instance AND c.principal_id=p_principal AND c.operation<>'revoke'
), locked AS MATERIALIZED (
 SELECT v.kind,v.version_id,v.actions,v.scope_kind,v.scope_id,v.read_fields,v.write_fields,v.disabled_at
 FROM access.policy_version v WHERE v.instance_id=p_instance AND (v.kind,v.version_id) IN (
 SELECT 'role',role_id FROM bindings UNION ALL SELECT 'scope',scope_id FROM bindings
 UNION ALL SELECT 'fields',fields_id FROM bindings
 ) ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE OF v
)
SELECT b.grant_id,access.attribution_selection_value(a.instance_id,a.attribution_selection_id)::jsonb AS attribution,s.scope_kind::text AS scope_kind,s.scope_id::text AS scope_id,op.action::text AS action,
 f.read_fields,f.write_fields,b.purpose,b.valid_from::timestamptz AS valid_from,b.valid_until::timestamptz AS valid_until
FROM bindings b JOIN access.grant_assignment a USING(instance_id,grant_id)
JOIN locked r ON r.kind='role' AND r.version_id=b.role_id AND r.disabled_at IS NULL
JOIN locked s ON s.kind='scope' AND s.version_id=b.scope_id AND s.disabled_at IS NULL
JOIN locked f ON f.kind='fields' AND f.version_id=b.fields_id AND f.disabled_at IS NULL
CROSS JOIN LATERAL unnest(r.actions) op(action)
ORDER BY b.grant_id,op.action
$function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION access.read_subject_grants(uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION access.read_subject_grants(uuid,uuid) TO chnhcm_app;
-- +goose Down
SELECT 1/0;
