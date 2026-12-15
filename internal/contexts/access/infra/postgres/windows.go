package postgres

import (
	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"maps"
	"slices"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type buQueryUse struct {
	access.ReadPlan
	sameResult func(access.ReadPlan) bool
}

type timedGrant struct {
	permission  access.Grant
	from, until time.Time
}

func (g *guard) selectAt(now time.Time) {
	g.grants = nil
	g.readActions = nil
	g.boundary = time.Time{}
	for _, term := range g.windows {
		next := term.until
		if now.Before(term.from) {
			next = term.from
		} else if term.until.IsZero() || now.Before(term.until) {
			g.grants = append(g.grants, term.permission)
		}
		if next.After(now) && (g.boundary.IsZero() || next.Before(g.boundary)) {
			g.boundary = next
		}
	}
}

func (g *guard) refresh() {
	if !g.boundary.IsZero() {
		if now := time.Now(); !now.Before(g.boundary) {
			g.selectAt(now)
			g.changedWindow = true
		}
	}
}

func coversDecision(now, used access.Decision) bool {
	return now.Allowed && domain.ContainsAll(now.ReadFields, used.ReadFields) && domain.ContainsAll(now.WriteFields, used.WriteFields)
}

// ValidateUse runs after all waits in the original transaction. If a window
// closed while a caller used a decision, the caller must roll back its writes.
func (g *guard) ValidateUse() error {
	now := time.Now()
	if g.hasQueryUse() {
		// Match the clock which established the session and the database windows.
		// The outer request supplies one timestamp after all waits, including for nested guards.
		if err := g.tx.QueryRow(g.requestContext, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
	}
	return g.validateUseAt(now)
}

func (g *guard) hasQueryUse() bool {
	return g.queryLoaded || len(g.queryChecks) > 0 || slices.ContainsFunc(g.dependents, (*guard).hasQueryUse)
}

func (g *guard) validateUseAt(now time.Time) error {
	for _, nested := range g.dependents {
		if err := nested.validateUseAt(now); err != nil {
			return err
		}
	}
	if g.queryLoaded && !now.Before(g.sessionUntil) {
		return denied()
	}
	for _, check := range g.queryChecks {
		if !check(now) {
			return foundation.Fail(403, "ACCESS_DENIED", "查询授权已变化，请重新查询")
		}
	}
	g.refresh()
	if !g.changedWindow {
		return nil
	}
	// A BU selection binds the effective membership and field projection. An
	// equivalent grant or a change to a different action leaves it valid.
	for _, used := range g.buReadPlans {
		live, _ := g.projectReads(used.Enterprise, used.At, used.Action, false)
		if sameReadSet(used.Allowed, live.Allowed) && maps.EqualFunc(used.Fields, live.Fields, sameReadSet) {
			continue
		}
		// An expanded BU scope may include rows outside the captured snapshot.
		// For the captured scope, only actual query membership and fields matter.
		if !used.Allowed.All && (live.Allowed.All || !domain.ContainsAll(used.Allowed.BUs, live.Allowed.BUs)) || !used.sameResult(live) {
			return access.ErrReadScopeChanged
		}
	}
	for _, check := range g.checks {
		if !check(g) {
			return foundation.Fail(403, "ACCESS_DENIED", "当前授权已到期")
		}
	}
	g.changedWindow = false
	return nil
}

func (g *guard) Grants() []access.Grant {
	g.refresh()
	used := append([]access.Grant{}, g.grants...)
	g.retainProjection(used)
	// Do not share a mutable caller projection with either the current
	// permissions or the commit-time evidence retained above.
	out := slices.Clone(used)
	for i := range out {
		p := &out[i]
		p.ReadFields = slices.Clone(p.ReadFields)
		p.WriteFields = slices.Clone(p.WriteFields)
		if p.Attribution != nil {
			v := *p.Attribution
			v.Payer.Ancestors = slices.Clone(v.Payer.Ancestors)
			v.Definition.Ancestors = slices.Clone(v.Definition.Ancestors)
			v.Groups = slices.Clone(v.Groups)
			for i := range v.Groups {
				v.Groups[i].Ancestors = slices.Clone(v.Groups[i].Ancestors)
			}
			p.Attribution = &v
		}
		if p.HRService != nil {
			v := *p.HRService
			if v.Subarea != nil {
				u := *v.Subarea
				v.Subarea = &u
			}
			p.HRService = &v
		}
	}
	return out
}

// A caller that compiles predicates from an entire projection may have used any
// field in it. An equivalent surviving grant continues to cover the projection.
func (g *guard) retainProjection(used []access.Grant) {
	if g.boundary.IsZero() {
		return
	}
	g.checks = append(g.checks, func(current *guard) bool {
		for _, old := range used {
			covered := false
			for _, live := range current.grants {
				if app.CoversHRService(live.HRService, old.HRService) && app.CoversPayrollScope(live.Attribution, old.Attribution) && old.Action == live.Action && old.ScopeKind == live.ScopeKind && old.ScopeID == live.ScopeID && domain.ContainsAll(live.ReadFields, old.ReadFields) && domain.ContainsAll(live.WriteFields, old.WriteFields) {
					covered = true
					break
				}
			}
			if !covered {
				return false
			}
		}
		return true
	})
}

func sameReadSet(a, b access.ReadSet) bool {
	if a.All || b.All {
		return a.All && b.All
	}
	return slices.Equal(a.BUs, b.BUs) && slices.Equal(a.Departments, b.Departments)
}
