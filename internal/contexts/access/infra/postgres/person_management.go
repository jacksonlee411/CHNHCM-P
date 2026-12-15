package postgres

import (
	"context"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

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
