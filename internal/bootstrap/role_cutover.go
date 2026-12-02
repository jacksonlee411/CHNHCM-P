package bootstrap

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RoleCutoverReview reads legacy facts without opening the new application on an old schema.
// The binding tokens include immutable permission references and the latest personal revision.
func RoleCutoverReview(ctx context.Context, p *pgxpool.Pool) (json.RawMessage, error) {
	var result json.RawMessage
	err := p.QueryRow(ctx, `WITH candidates AS (
 SELECT v.instance_id,v.definition_id,v.version_id,p.name,v.actions,v.disabled_at,p.scope_id,p.fields_id,f.read_fields,f.write_fields
 FROM access.management_publication p JOIN access.policy_version v USING(instance_id,kind,version_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(p.instance_id,'fields',p.fields_id) WHERE p.kind='role'),
 bindings AS (
 SELECT a.instance_id,a.principal_id,a.source,a.valid_from,a.valid_until,b.role_id,b.scope_id,b.fields_id,'grant/'||a.grant_id||'/'||a.revision||'/'||b.role_id||'/'||b.scope_id||'/'||b.fields_id token
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 WHERE b.operation<>'revoke' AND (a.valid_until IS NULL OR a.valid_until>statement_timestamp())
 UNION ALL SELECT instance_id,principal_id,'mandate',NULL,valid_until,role_id,scope_id,fields_id,'mandate/'||id||'/'||role_id||'/'||scope_id||'/'||fields_id FROM access.management_mandate WHERE revoked_at IS NULL AND (valid_until IS NULL OR valid_until>statement_timestamp())),
 identities AS (SELECT DISTINCT instance_id,definition_id FROM candidates)
 SELECT coalesce(jsonb_agg(jsonb_build_object('instanceId',i.instance_id,'roleId',i.definition_id,
 'configurations',(SELECT jsonb_agg(to_jsonb(c)-'instance_id'-'definition_id' ORDER BY c.version_id) FROM candidates c WHERE (c.instance_id,c.definition_id)=(i.instance_id,i.definition_id)),
 'holders',(SELECT coalesce(jsonb_agg(jsonb_build_object('login',a.login,'source',b.source,'from',b.valid_from,'until',b.valid_until,'binding',b.token,'actions',c.actions,'scopeId',b.scope_id,'read',f.read_fields,'write',f.write_fields) ORDER BY b.token),'[]'::jsonb)
 FROM bindings b JOIN candidates c ON (c.instance_id,c.version_id)=(b.instance_id,b.role_id)
 JOIN access.principal a ON (a.instance_id,a.principal_id)=(b.instance_id,b.principal_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(b.instance_id,'fields',b.fields_id)
 WHERE (c.instance_id,c.definition_id)=(i.instance_id,i.definition_id))) ORDER BY i.instance_id,i.definition_id),'[]'::jsonb)
 FROM identities i`).Scan(&result)
	return result, err
}
