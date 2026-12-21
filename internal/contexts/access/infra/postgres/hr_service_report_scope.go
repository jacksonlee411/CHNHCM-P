package postgres

import (
	"cmp"
	"context"
	"slices"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

// Enumerate the maximal extents of the actual publish/summary intersection.
// Positive decisions are retained by the guard for its final commit check.
func (g *guard) HRServiceReportPublishScopes(ctx context.Context, enterprise, day string, terms ...access.HRServiceUnregisteredReport) ([]access.HRServiceReportScope, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := g.refresh(); err != nil {
		return nil, err
	}
	accepted := map[access.HRServiceReportScope]bool{}
	add := func(scope access.HRServiceReportScope, term ...access.HRServiceUnregisteredReport) error {
		if accepted[scope] {
			return nil
		}
		ok, err := access.HRServiceReportScopeAllowed(ctx, g, access.HRServiceReportPublish, scope, term...)
		accepted[scope] = ok
		return err
	}
	for _, grant := range g.grants {
		scope, ok := app.ReportGrantScope(grant, g.p.InstanceID, enterprise, day)
		if ok {
			if err := add(scope); err != nil {
				return nil, err
			}
		}
	}
	base := access.HRServiceReportScope{InstanceID: g.p.InstanceID, EnterpriseID: enterprise, Kind: "enterprise", ScopeID: enterprise}
	if day == "" && !accepted[base] {
		for _, term := range terms {
			o := term.Object
			person, employer := base, base
			person.Kind, person.ScopeID = "person", o.PersonID
			employer.Kind, employer.ScopeID = "employer", o.EmployerID
			if o.EnterpriseID != enterprise || accepted[person] || accepted[employer] {
				continue
			}
			scope := base
			scope.Kind, scope.ScopeID, scope.PersonID, scope.EmployerID = "assignment", o.AssignmentID, o.PersonID, o.EmployerID
			if err := add(scope, term); err != nil {
				return nil, err
			}
		}
	}
	var scopes []access.HRServiceReportScope
	for s, ok := range accepted {
		if !ok || s != base && s.Kind != access.HRServiceScopeKind && accepted[base] {
			continue
		}
		if s.Kind == access.HRServiceScopeKind && !s.IncludeSubareas {
			tree := s
			tree.SubareaID, tree.IncludeSubareas = "", true
			if accepted[tree] {
				continue
			}
		}
		scopes = append(scopes, s)
	}
	slices.SortFunc(scopes, func(a, b access.HRServiceReportScope) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ScopeID, b.ScopeID), cmp.Compare(a.SubareaID, b.SubareaID))
	})
	return scopes, nil
}
