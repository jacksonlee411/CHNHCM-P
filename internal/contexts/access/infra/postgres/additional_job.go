package postgres

import (
	"context"
	"slices"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// The subject guard already locked the versions used in the schedule. A
// later record must still describe the exact duty and scope first issued.
// Resolve the original and current role together, before accepting any period.
func (g *guard) loadAdditionalJobs(ctx context.Context) error {
	var ids []string
	for _, w := range g.special {
		if w.permission.ScopeKind == access.AdditionalJobScope {
			ids = append(ids, w.permission.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := g.tx.Query(ctx, `SELECT i.grant_id,s.version_id,r.actions,f.read_fields,f.write_fields,
 t.person_id,t.employer_id,t.department_id,
 NOT EXISTS (
 SELECT FROM access.grant_configuration_period b
 JOIN access.policy_version c ON (c.instance_id,c.kind,c.version_id)=(b.instance_id,'role',b.role_id)
 WHERE b.instance_id=i.instance_id AND b.grant_id=i.grant_id AND b.operation<>'revoke'
 AND (c.actions<>r.actions OR b.scope_id<>s.version_id OR c.definition_id<>r.definition_id))
 FROM access.grant_revision i JOIN access.grant_assignment a USING(instance_id,grant_id)
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(i.instance_id,'role',i.role_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(i.instance_id,'scope',i.scope_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(i.instance_id,'fields',i.fields_id)
 JOIN access.direct_hire_scope t ON (t.instance_id,t.version_id)=(s.instance_id,s.version_id)
 WHERE i.instance_id=$1 AND a.principal_id=$2 AND i.revision=1 AND i.grant_id=ANY($3::uuid[])
 AND a.purpose='assignment' AND a.source='duty' AND s.scope_kind='additional_job' AND s.scope_id=s.version_id`, g.p.InstanceID, g.p.ID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	type issued struct {
		scope, action string
		target        hireTarget
	}
	byGrant := map[string]issued{}
	if g.hireTargets == nil {
		g.hireTargets = map[string]hireTarget{}
	}
	for rows.Next() {
		var key string
		var v issued
		var actions, read, write []string
		var valid bool
		if err = rows.Scan(&key, &v.scope, &actions, &read, &write, &v.target.person, &v.target.employer, &v.target.department, &valid); err != nil {
			return err
		}
		if _, seen := byGrant[key]; seen || !valid || len(actions) != 1 || !app.ValidAdditionalJobFields(actions[0], read, write) {
			byGrant[key] = issued{}
			continue
		}
		v.action = actions[0]
		byGrant[key] = v
	}
	if err = rows.Err(); err != nil {
		return err
	}
	kept := g.special[:0]
	for _, w := range g.special {
		p := w.permission
		if p.ScopeKind == access.AdditionalJobScope {
			v := byGrant[p.ID]
			if v.scope != p.ScopeID || v.action != p.Action || !app.ValidAdditionalJobFields(p.Action, p.ReadFields, p.WriteFields) {
				continue
			}
			g.hireTargets[p.ScopeID] = v.target
		}
		kept = append(kept, w)
	}
	g.special = kept
	return nil
}

func (s *Store) additionalAllowed(ctx context.Context, tx pgx.Tx, actor, action string, t hireTarget, candidate bool, fields []string) (bool, error) {
	g, err := queryGuard(ctx, tx, actor)
	if err != nil {
		return false, err
	}
	if candidate || g.p.InstanceID != s.Instance || t.person == "" || t.employer == "" || t.department == "" {
		return false, nil
	}
	at, err := g.observe()
	if err != nil {
		return false, err
	}
	retain := g.additionalUse(action, t, fields, at)
	if retain == nil {
		return false, nil
	}
	g.queryChecks = append(g.queryChecks, retain)
	return true, nil
}

// Only matching windows can affect continuity of this exact duty.
func (g *guard) additionalUse(action string, t hireTarget, fields []string, at time.Time) func(time.Time) bool {
	var matches []timedGrant
	var changes []time.Time
	for _, w := range g.special {
		p := w.permission
		if p.Action == action && p.ScopeKind == access.AdditionalJobScope && g.hireTargets[p.ScopeID] == t && domain.ContainsAll(p.ReadFields, fields) {
			matches = append(matches, w)
			changes = append(changes, w.from, w.until)
		}
	}
	live := func(now time.Time) bool {
		return slices.ContainsFunc(matches, func(w timedGrant) bool {
			return !now.Before(w.from) && (w.until.IsZero() || now.Before(w.until))
		})
	}
	if !live(at) {
		return nil
	}
	return domain.RetainUse(at, changes, live)
}

// AdditionalJobTargets keeps the caller's order. A target is usable only
// when both exact duties are live at the same database instant.
func (s *Store) AdditionalJobTargets(ctx context.Context, tx pgx.Tx, actor, person, employer string, ids []string) ([]string, error) {
	g, err := queryGuard(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if g.p.InstanceID != s.Instance || person == "" || employer == "" || len(ids) > 64 {
		return nil, denied()
	}
	if len(ids) == 0 {
		return nil, nil
	}
	at, err := g.observe()
	if err != nil {
		return nil, err
	}
	var selected []string
	for _, id := range ids {
		if id == "" {
			return nil, denied()
		}
		t := hireTarget{person, employer, id}
		write := g.additionalUse(access.AdditionalJob, t, nil, at)
		if write == nil {
			continue
		}
		read := g.additionalUse(access.AdditionalJobTarget, t, nil, at)
		if read != nil {
			g.queryChecks = append(g.queryChecks, write, read)
			selected = append(selected, id)
		}
	}
	return selected, nil
}
