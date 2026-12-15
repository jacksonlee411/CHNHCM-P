package postgres

import (
	"context"
	"slices"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Select the two personnel actions before taking version locks. In particular
// hire.check shares its purpose with direct hire, which is not a personnel right.
// Keep all role periods for rechecks after waits, in the same lock order as
// read_subject_grants. The session and decision clocks are sampled afterwards.
func readPersonnelGrants(ctx context.Context, tx pgx.Tx, instance, subject string) ([]generated.ReadGrantsRow, error) {
	rows, err := tx.Query(ctx, `WITH bindings AS MATERIALIZED (
 SELECT b.grant_id,b.purpose,b.role_id,b.scope_id,b.fields_id,b.valid_from,b.valid_until,
        origin.scope_kind AS original_kind,origin.scope_id AS original_id
 FROM access.grant_configuration_period b
 JOIN access.grant_assignment a USING(instance_id,grant_id)
 JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(b.instance_id,b.grant_id,1)
 JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(b.instance_id,'scope',issued.scope_id)
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(b.instance_id,'role',b.role_id)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke' AND a.attribution_selection_id IS NULL
 AND ((b.purpose='registration' AND $3=ANY(r.actions)) OR (b.purpose='hire' AND $4=ANY(r.actions)))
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
 WHERE (s.scope_kind,s.scope_id)=(b.original_kind,b.original_id)
 AND ((op.action=$3 AND s.scope_kind='enterprise') OR (op.action=$4 AND s.scope_kind='person'))`,
		instance, subject, access.RegisterPerson, access.CheckHireIdentity)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (generated.ReadGrantsRow, error) {
		var g generated.ReadGrantsRow
		err := row.Scan(&g.GrantID, &g.Purpose, &g.ScopeKind, &g.ScopeID, &g.Action, &g.ReadFields, &g.WriteFields, &g.ValidFrom, &g.ValidUntil)
		return g, err
	})
}

// Managed rights are additional complete grants on the existing Personnel
// port. Legacy denies, source matching and purposes still apply in PersonAccess.
func (g *guard) personnelTerms(ctx context.Context, a *access.PersonAccess) error {
	var enterprise string
	for _, w := range g.special {
		if w.permission.Action == access.RegisterPerson && enterprise == "" {
			id, e := g.store.EnterpriseID(dbtx.With(ctx, g.tx))
			if e != nil {
				return e
			}
			enterprise = id
		}
	}
	for _, w := range g.special {
		p := w.permission
		// Preserve future starts as well: another complete grant may cover
		// a lock wait when the selected grant expires.
		term := access.PersonGrant{Starts: w.from, Expires: w.until}
		switch {
		case p.Action == access.RegisterPerson && p.ScopeKind == "enterprise" && p.ScopeID == enterprise && enterprise != "":
			term.Action, term.Fields = "register", p.WriteFields
		case p.Action == access.CheckHireIdentity && p.ScopeKind == "person":
			term.Action, term.Fields, term.IDs = access.CheckHireIdentity, p.ReadFields, []string{p.ScopeID}
		default:
			continue
		}
		term.Purpose = access.PersonPurpose(term.Action)
		a.Grants = append(a.Grants, term)
	}
	// Re-evaluate only the successful projection, not unrelated expired grants.
	grants, deadline := a.Grants, a.Policy.ValidUntil
	a.RetainUse = func(person, action string, fields []string) {
		fields = slices.Clone(fields)
		g.queryChecks = append(g.queryChecks, func(now time.Time) bool {
			live := access.PersonAccess{Grants: grants, At: now}
			return (deadline.IsZero() || now.Before(deadline)) && live.Allows(action, person, fields...)
		})
	}
	return nil
}
