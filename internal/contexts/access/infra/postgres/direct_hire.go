package postgres

import (
	"context"
	"slices"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

type hireTarget struct{ person, employer, department string }

func (t hireTarget) matches(want hireTarget, candidate bool) bool {
	match := func(id, actual string) bool { return id != "" && (id == actual || candidate && actual == "") }
	return match(t.person, want.person) && match(t.employer, want.employer) && match(t.department, want.department)
}

func (g *guard) loadHireTargets(ctx context.Context) error {
	var ids []string
	for _, w := range g.special {
		if w.permission.ScopeKind == access.DirectHireScope {
			ids = append(ids, w.permission.ScopeID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, e := g.tx.Query(ctx, `SELECT version_id,person_id,employer_id,department_id FROM access.direct_hire_scope
 WHERE instance_id=$1 AND version_id=ANY($2::uuid[])`, g.p.InstanceID, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	g.hireTargets = make(map[string]hireTarget)
	for rows.Next() {
		var k string
		var t hireTarget
		if e = rows.Scan(&k, &t.person, &t.employer, &t.department); e != nil {
			return e
		}
		if _, duplicate := g.hireTargets[k]; duplicate {
			// Never choose a person from ambiguous scope details.
			t = hireTarget{}
		}
		g.hireTargets[k] = t
	}
	return rows.Err()
}

func (s *Store) directAllowed(ctx context.Context, tx pgx.Tx, actor, action string, t hireTarget, candidate bool, fields []string) (bool, error) {
	g, e := queryGuard(ctx, tx, actor)
	if e != nil {
		return false, e
	}
	if g.p.InstanceID != s.Instance || !candidate && (t.person == "" || t.employer == "" || t.department == "") {
		return false, nil
	}
	legacy := "hire"
	if action == access.DirectHireHistory {
		legacy = "history"
	}
	// An existing general grant still covers its original duties. Keep this
	// one-way fallback out of all other EmploymentAllowed calls.
	var now time.Time
	var general bool
	var until *time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp(),count(*)>0,CASE WHEN bool_or(expires_at IS NULL) THEN NULL ELSE max(expires_at) END
 FROM access.employment_grant WHERE instance_id=$1 AND principal_id=$2 AND action=$3
 AND (($7 AND $4='') OR person_id IS NULL OR person_id=NULLIF($4,'')::uuid)
 AND (($7 AND $5='') OR employer_id IS NULL OR employer_id=NULLIF($5,'')::uuid)
 AND (($7 AND $6='') OR department_id IS NULL OR department_id=NULLIF($6,'')::uuid)
 AND fields @> coalesce($8::text[], '{}'::text[]) AND fields @> ARRAY['arrangement','basis']`,
		s.Instance, actor, legacy, t.person, t.employer, t.department, candidate, fields).Scan(&now, &general, &until)
	if e != nil {
		return false, e
	}
	fields = slices.Clone(fields)
	valid := func(at time.Time) bool {
		if general && (until == nil || at.Before(*until)) {
			return true
		}
		for _, w := range g.special {
			p := w.permission
			if p.Action == action && p.ScopeKind == access.DirectHireScope && !at.Before(w.from) && (w.until.IsZero() || at.Before(w.until)) &&
				domain.ContainsAll(p.ReadFields, []string{"arrangement", "basis"}) && domain.ContainsAll(p.ReadFields, fields) &&
				g.hireTargets[p.ScopeID].matches(t, candidate) {
				return true
			}
		}
		return false
	}
	if !valid(now) {
		return false, nil
	}
	g.queryChecks = append(g.queryChecks, valid)
	return true, nil
}
