package postgres

import (
	"context"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// CatalogGuard covers fixed country and area imports, including references
// to earlier country versions. A new guard is built in every transaction.
func (s *Store) CatalogGuard(ctx context.Context, tx pgx.Tx, c access.Credentials) (access.Guard, error) {
	return s.authenticatedGuard(ctx, tx, c, catalogObjectGrants)
}

// matchesGrant requires an instance scope for both catalog intents. Project
// ReadGrants' original-scope checks for that case, retaining every role
// period and the same ordered policy locks. The guard checks action purpose,
// fields and continuity, including future windows, after the locks return.
func readCatalogGrants(ctx context.Context, tx pgx.Tx, instance, subject string) ([]generated.ReadGrantsRow, error) {
	// On a new installation, the grant tables still have their empty
	// migration statistics. As in read_subject_grants, avoid a nested loop
	// over every role for every revision. Restore the caller's own setting
	// before any session or business reads. Errors abort the transaction.
	var prior string
	if err := tx.QueryRow(ctx, "WITH prior AS MATERIALIZED (SELECT current_setting('enable_nestloop') AS value) SELECT value,set_config('enable_nestloop','off',true) FROM prior").Scan(&prior, nil); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `-- name: ReadCatalogGrants
WITH bindings AS MATERIALIZED (
 SELECT b.grant_id,b.purpose,b.role_id,b.scope_id,b.fields_id,b.valid_from,b.valid_until
 FROM access.grant_configuration_period b
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.purpose IN ('country','geoarea') AND b.operation<>'revoke'
 AND b.grant_id=ANY(ARRAY(SELECT a.grant_id FROM access.grant_assignment a
       WHERE a.instance_id=$1 AND a.principal_id=$2 AND a.purpose IN ('country','geoarea') AND a.attribution_selection_id IS NULL))
 -- One issued revision and one (instance, kind, version) key. Keep
 -- that key's ordering visible even with fresh table statistics.
 AND (SELECT origin.scope_kind NOT IN ('hr_service','compplan','graderate','grade','payroll_source_assignment','benefit_enrollment_person')
       FROM access.policy_version origin WHERE origin.instance_id=$1 AND origin.kind='scope'
       AND origin.version_id=ANY(ARRAY[(
          SELECT scope_id FROM access.grant_revision issued
          WHERE issued.instance_id=$1 AND issued.grant_id=b.grant_id AND issued.revision=1
       )])
       ORDER BY origin.version_id LIMIT 1)
), locked AS MATERIALIZED (
 SELECT v.kind,v.version_id,v.actions,v.scope_kind,v.scope_id,v.read_fields,v.write_fields,v.disabled_at
 FROM access.policy_version v WHERE v.instance_id=$1 AND (v.kind,v.version_id) IN (
 SELECT 'role',role_id FROM bindings UNION ALL SELECT 'scope',scope_id FROM bindings
 UNION ALL SELECT 'fields',fields_id FROM bindings
 ) ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE OF v
)
SELECT b.grant_id,b.purpose,s.scope_kind,s.scope_id,op.action,f.read_fields,f.write_fields,b.valid_from,b.valid_until
 FROM bindings b
 JOIN locked r ON r.kind='role' AND r.version_id=b.role_id AND r.disabled_at IS NULL
 JOIN locked s ON s.kind='scope' AND s.version_id=b.scope_id AND s.disabled_at IS NULL
 JOIN locked f ON f.kind='fields' AND f.version_id=b.fields_id AND f.disabled_at IS NULL
 CROSS JOIN LATERAL unnest(r.actions) op(action)
 WHERE s.scope_kind='instance' AND s.scope_id=$1
 ORDER BY b.grant_id,op.action`, instance, subject)
	if err != nil {
		return nil, err
	}
	grants, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (generated.ReadGrantsRow, error) {
		var g generated.ReadGrantsRow
		err := row.Scan(&g.GrantID, &g.Purpose, &g.ScopeKind, &g.ScopeID, &g.Action, &g.ReadFields, &g.WriteFields, &g.ValidFrom, &g.ValidUntil)
		return g, err
	})
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('enable_nestloop',$1,true)", prior); err != nil {
		return nil, err
	}
	return grants, nil
}
