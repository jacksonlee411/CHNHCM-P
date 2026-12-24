package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

var errDuplicateStatutoryScope = errors.New("duplicate statutory scope original")

// StatutoryGuard is a projection within the caller's transaction. The full
// guard is still required when an operation also uses non-statutory rights.
func (s *Store) StatutoryGuard(ctx context.Context, tx pgx.Tx, c access.Credentials, actions []string) (access.Guard, error) {
	if len(actions) == 0 || slices.ContainsFunc(actions, func(a string) bool { return !app.IsStatutoryAction(a) }) {
		return nil, managementDenied()
	}
	return s.authenticatedGuard(ctx, tx, c, statutoryObjectGrants, actions...)
}

// Both projected and full guards check the immutable first issue. A missing
// or mismatched pair cannot turn into an all-person or enterprise grant.
func (g *guard) loadRegularBindings(ctx context.Context) error {
	var ids []string
	for _, w := range g.windows {
		if app.IsRegularDuty(w.permission.Action) {
			ids = append(ids, w.permission.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := g.tx.Query(ctx, `SELECT i.grant_id,s.scope_kind,s.scope_id,r.actions,CASE WHEN s.scope_id=s.version_id AND t.kind='scope' AND t.target_kind=s.scope_kind THEN t.target_id END,t.person_id
 FROM access.grant_revision i
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(i.instance_id,'scope',i.scope_id)
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(i.instance_id,'role',i.role_id)
 LEFT JOIN access.statutory_scope t ON (t.instance_id,t.version_id)=(i.instance_id,s.version_id)
 WHERE i.instance_id=$1 AND i.revision=1 AND i.grant_id=ANY($2::uuid[])`, g.p.InstanceID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	type binding struct {
		kind, id       string
		actions        []string
		target, person *string
	}
	originals := map[string]binding{}
	for rows.Next() {
		var id string
		var b binding
		if err = rows.Scan(&id, &b.kind, &b.id, &b.actions, &b.target, &b.person); err != nil {
			return err
		}
		if _, exists := originals[id]; exists {
			return errDuplicateStatutoryScope
		}
		originals[id] = b
	}
	if err = rows.Err(); err != nil {
		return err
	}
	kept := g.windows[:0]
	for _, w := range g.windows {
		p := &w.permission
		if app.IsRegularDuty(p.Action) {
			b := originals[p.ID]
			if b.kind != p.ScopeKind || b.id != p.ScopeID || !slices.Equal(b.actions, []string{p.Action}) {
				continue
			}
			if app.IsStatutoryAction(p.Action) {
				if b.target == nil || app.StatutoryPerson(b.kind) != (b.person != nil) {
					continue
				}
				p.StatutoryTargetID = *b.target
				if b.person != nil {
					p.StatutoryPersonID = *b.person
				}
				if !app.ValidStatutoryGrant(*p) {
					continue
				}
			}
		}
		kept = append(kept, w)
	}
	g.windows = kept
	return nil
}

func (g *guard) regularGroupDecision(in access.Intent) access.Decision {
	a := in.Attribution
	want := access.Intent{Action: in.Action, Kind: "payroll-target", EnterpriseID: g.sourceEnterprise, Attribution: a, PayrollAssignment: in.PayrollAssignment, PayrollGroup: in.PayrollGroup, PermissionOnly: in.PermissionOnly}
	if !reflect.DeepEqual(want, in) || !foundation.ValidID(g.sourceEnterprise) || a == nil || !foundation.ValidID(a.Payer) || !foundation.ValidID(a.Definition) || !foundation.ValidID(a.Group) ||
		in.PayrollGroup != "" && in.PayrollGroup != a.Group || in.PayrollAssignment != "" && !foundation.ValidID(in.PayrollAssignment) {
		return access.Decision{}
	}
	for _, p := range g.grants {
		v := p.Attribution
		if p.Action == in.Action && p.ScopeKind == "payroll_attribution" && p.ScopeID == g.p.InstanceID && v != nil && v.Payer.ID == a.Payer && v.Definition.ID == a.Definition &&
			slices.ContainsFunc(v.Groups, func(s access.ScopeValue) bool { return s.ID == a.Group }) && slices.Equal(p.ReadFields, []string{"amount"}) && len(p.WriteFields) == 0 {
			return access.Decision{Allowed: true, ReadFields: []string{"amount"}}
		}
	}
	return access.Decision{}
}

// Select only requested actions before locking, retaining future windows.
func readStatutoryGrants(ctx context.Context, tx pgx.Tx, instance, subject string, actions []string) ([]generated.ReadGrantsRow, error) {
	rows, err := tx.Query(ctx, `WITH bindings AS MATERIALIZED (
 SELECT b.grant_id,b.purpose,b.role_id,b.scope_id,b.fields_id,b.valid_from,b.valid_until,
        origin.scope_kind AS original_kind,origin.scope_id AS original_id
 FROM access.grant_configuration_period b
 JOIN access.grant_assignment a USING(instance_id,grant_id)
 JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(b.instance_id,b.grant_id,1)
 JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(b.instance_id,'scope',issued.scope_id)
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(b.instance_id,'role',b.role_id)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke' AND a.attribution_selection_id IS NULL
 AND b.purpose IN ('tax','contribution') AND cardinality(r.actions)=1 AND r.actions[1]=ANY($3::text[]) AND b.purpose=split_part(r.actions[1],'.',1)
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
 AND op.action=ANY($3::text[]) AND b.purpose=split_part(op.action,'.',1)`,
		instance, subject, actions)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (generated.ReadGrantsRow, error) {
		var g generated.ReadGrantsRow
		err := row.Scan(&g.GrantID, &g.Purpose, &g.ScopeKind, &g.ScopeID, &g.Action, &g.ReadFields, &g.WriteFields, &g.ValidFrom, &g.ValidUntil)
		return g, err
	})
}

// A workspace flag is a navigation hint only. Re-evaluate the requested
// action with one complete matching scope at every boundary. No grant list
// leaves the guard and a change to another duty cannot invalidate the flag.
func (g *guard) payrollWorkspace(in access.Intent) access.Decision {
	if !foundation.ValidID(g.sourceEnterprise) || !reflect.DeepEqual(in, access.Intent{Kind: "payroll-workspace", Action: in.Action, EnterpriseID: g.sourceEnterprise}) {
		return access.Decision{}
	}
	const read = "payroll.read"
	const acc = "payroll.accumulator.read"
	var required []string
	switch in.Action {
	case "payroll.seal", "payroll.reverse":
		required = []string{read, in.Action}
	case acc:
		required = []string{acc}
	case "payroll.accumulator.configure", "payroll.accumulator.opening", "payroll.accumulator.correct":
		required = []string{read, acc, in.Action}
	default:
		return access.Decision{}
	}
	allowed := func(action string, fact *access.PayrollAttribution) bool {
		d := g.evaluate(access.Intent{Kind: "payroll-target", EnterpriseID: in.EnterpriseID, Action: action, Attribution: fact})
		return d.Allowed && slices.Contains(d.ReadFields, "amount")
	}
	if allowed(in.Action, nil) {
		return access.Decision{Allowed: true}
	}
	for _, grant := range g.grants {
		scope := grant.Attribution
		if grant.Action != in.Action || scope == nil {
			continue
		}
		for _, group := range scope.Groups {
			fact := access.PayrollAttribution{Payer: scope.Payer.ID, Definition: scope.Definition.ID, Group: group.ID}
			if !slices.ContainsFunc(required, func(action string) bool { return !allowed(action, &fact) }) {
				return access.Decision{Allowed: true}
			}
		}
	}
	return access.Decision{}
}
