package postgres

import (
	"errors"
	"maps"
	"slices"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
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
	g.readIndex = nil
	g.boundary = time.Time{}
	clear(g.scheduledActions)
	for _, term := range g.windows {
		next := term.until
		if now.Before(term.from) {
			next = term.from
		} else if term.until.IsZero() || now.Before(term.until) {
			g.grants = append(g.grants, term.permission)
		}
		if next.After(now) {
			if g.scheduledActions == nil {
				g.scheduledActions = make(map[string]bool)
			}
			g.scheduledActions[term.permission.Action] = true
			if g.boundary.IsZero() || next.Before(g.boundary) {
				g.boundary = next
			}
		}
	}
}

// now is the authentication timestamp used for session activity. A new
// decision or a final check needs the database instant after any waits.
func (g *guard) observe() (time.Time, error) {
	if g.useFailure != nil {
		return time.Time{}, g.useFailure
	}
	at := g.now
	if g.tx != nil {
		if err := g.tx.QueryRow(g.requestContext, "SELECT clock_timestamp()").Scan(&at); err != nil {
			g.useFailure = err
			return time.Time{}, err
		}
	} else if at.IsZero() {
		at = time.Now()
	}
	if err := g.observeTime(at); err != nil {
		return time.Time{}, err
	}
	return at, nil
}

func (g *guard) observeTime(at time.Time) error {
	if g.useFailure != nil {
		return g.useFailure
	}
	if at.Before(g.now) || at.Before(g.lastObserved) {
		g.useFailure = errors.New("authorization clock moved backwards")
		return g.useFailure
	}
	g.lastObserved = at
	return nil
}

// A plan or a single-action organization read only consults the named
// actions. Changes to other actions are checked on their next use or at
// the transaction boundary, never by issuing a clock query for each row.
func (g *guard) refreshActions(actions ...string) error {
	for _, action := range actions {
		if g.scheduledActions[action] {
			return g.refresh()
		}
	}
	return g.useFailure
}

func (g *guard) refresh() error {
	if g.boundary.IsZero() {
		return g.useFailure
	}
	at, err := g.observe()
	if err != nil {
		return err
	}
	return g.advanceTo(at)
}

// Advance the old dependencies before registering new ones. A handover at
// one instant is evaluated once, with all simultaneous changes applied.
func (g *guard) advanceTo(at time.Time) error {
	if g.useFailure != nil {
		return g.useFailure
	}
	for g.changedWindow || !g.boundary.IsZero() && !at.Before(g.boundary) {
		if !g.changedWindow {
			g.selectAt(g.boundary)
		}
		if err := g.checkProjection(); err != nil {
			g.useFailure = err
			return err
		}
		g.changedWindow = false
	}
	return nil
}

func coversDecision(now, used access.Decision) bool {
	return now.Allowed && domain.ContainsAll(now.ReadFields, used.ReadFields) && domain.ContainsAll(now.WriteFields, used.WriteFields)
}

const validateSessionSQL = `SELECT clock_timestamp(),least(idle_expires_at,absolute_expires_at)
 FROM access.session WHERE instance_id=$1 AND session_id=$2 AND revoked_at IS NULL`

// ValidateUse runs after all waits in the original transaction. If a window
// closed while a caller used a decision, the caller must roll back its writes.
func (g *guard) ValidateUse() error {
	if g.useFailure != nil {
		return g.useFailure
	}
	if g.tx != nil && g.sessionLife != nil && !g.sessionLife.locked {
		// Passive requests do not extend idle time. Read the current limit
		// in this transaction, including a renewal already visible to it.
		var at time.Time
		err := g.tx.QueryRow(g.requestContext, validateSessionSQL, g.p.InstanceID, g.p.SessionID).Scan(&at, &g.sessionLife.until)
		if errors.Is(err, pgx.ErrNoRows) {
			err = denied()
		} else if err == nil && !at.Before(g.sessionLife.until) {
			at, g.sessionLife.until, err = syncExpiredSession(g.requestContext, g.tx, g.p.InstanceID, g.p.SessionID, at)
		}
		if err != nil {
			g.useFailure = err
			return err
		}
		return g.validateUseAt(at)
	}
	at, err := g.observe()
	if err != nil {
		return err
	}
	return g.validateUseAt(at)
}

func (g *guard) validateUseAt(now time.Time) (err error) {
	if g.useFailure != nil {
		return g.useFailure
	}
	defer func() { g.useFailure = err }()
	if now.Before(g.lastObserved) || now.Before(g.now) {
		return errors.New("authorization clock moved backwards")
	}
	g.lastObserved = now
	for _, nested := range g.dependents {
		if g.sessionLife != nil && nested.sessionLife != nil && nested.p.SessionID == g.p.SessionID && nested.p.InstanceID == g.p.InstanceID {
			nested.sessionLife.until = g.sessionLife.until
		}
		if err := nested.validateUseAt(now); err != nil {
			return err
		}
	}
	if g.sessionLife != nil && !now.Before(g.sessionLife.until) {
		return denied()
	}
	for _, check := range g.queryChecks {
		if !check(now) {
			return foundation.Fail(403, "ACCESS_DENIED", "查询授权已变化，请重新查询")
		}
	}
	return g.advanceTo(now)
}

func (g *guard) checkProjection() error {
	// A BU selection binds the effective membership and field projection. An
	// equivalent grant or a change to a different action leaves it valid.
	for _, used := range g.buReadPlans {
		live := g.projectReads(used.Enterprise, used.At, used.Action)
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
	return nil
}

func (g *guard) Grants() []access.Grant {
	if g.refresh() != nil {
		return nil
	}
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

func coversRetainedGrant(live, old access.Grant) bool {
	if live.Action != old.Action {
		return false
	}
	if app.IsStatutoryAction(old.Action) {
		return app.CoversStatutoryGrant(live, old)
	}
	return old.ScopeKind == live.ScopeKind && old.ScopeID == live.ScopeID &&
		app.CoversHRService(live.HRService, old.HRService) && app.CoversPayrollScope(live.Attribution, old.Attribution) &&
		domain.ContainsAll(live.ReadFields, old.ReadFields) && domain.ContainsAll(live.WriteFields, old.WriteFields)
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
				if coversRetainedGrant(live, old) {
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

// The input is the last fully checked state. Re-evaluate retained uses on
// independent copies, including intermediate handovers. A lapse remains a
// failure even if a later grant restores access, so the predicate on the
// whole interval is monotone.
func (g *guard) projectionCopy() *guard {
	v := *g
	v.scheduledActions = nil
	v.dependents = nil
	if g.sessionLife != nil {
		life := *g.sessionLife
		v.sessionLife = &life
	}
	for _, child := range g.dependents {
		v.dependents = append(v.dependents, child.projectionCopy())
	}
	return &v
}

// Preserve the actual sample for the next clock regression check. A slow
// reply may cross a boundary, but its upper bound is not a new clock sample.
func (g *guard) ValidateUseWindow() (time.Time, time.Time, error) {
	if g.tx == nil {
		return time.Time{}, time.Time{}, denied()
	}
	start := time.Now()
	if err := g.ValidateUse(); err != nil {
		return time.Time{}, time.Time{}, err
	}
	at := g.lastObserved
	through := at.Add(time.Since(start) + time.Microsecond)
	if err := g.projectionCopy().validateUseAt(through); err != nil {
		g.useFailure = err
		return time.Time{}, time.Time{}, err
	}
	return at, through, g.requestContext.Err()
}
