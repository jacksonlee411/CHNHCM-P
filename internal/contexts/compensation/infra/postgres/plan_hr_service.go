package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func serviceDimension(kind string) bool {
	return kind == cfg.HRServiceArea || kind == cfg.HRServiceSubarea
}

func (s *Store) serviceScopeMembers(ctx context.Context, u *unit, spec cfg.Scope, period f.Period) (map[cfg.Choice]cfg.Member, error) {
	selected := make(map[cfg.Choice]org.HRManagementChoice)
	var areas []string
	for _, choice := range spec.Choices {
		if !serviceDimension(choice.Dimension) {
			continue
		}
		if len(selected) == 0 {
			if err := access.RequireHRServiceCatalog(ctx, u.guard, u.enterprise.ID, access.HRServiceCatalogRead); err != nil {
				return nil, err
			}
		}
		rows, _, err := s.ServiceDirectory.HRManagementChoices(ctx, org.HRManagementChoiceQuery{BusinessAt: period.From, Children: choice.Dimension == cfg.HRServiceSubarea, IDs: []string{choice.ID}, Page: 1})
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, d.Invalid("scope", "所选 HR 管理范围在计划起始日不可用")
		}
		selected[choice] = rows[0]
		areas = append(areas, rows[0].Target.AreaID)
	}
	if len(areas) == 0 {
		return nil, nil
	}
	slices.Sort(areas)
	if err := s.ServiceDirectory.LockHRManagementAreas(ctx, slices.Compact(areas)); err != nil {
		return nil, err
	}
	members := make(map[cfg.Choice]cfg.Member, len(selected))
	for choice, row := range selected {
		parts, err := s.ServiceDirectory.HRManagementCoverage(ctx, row.Target, period)
		if err != nil {
			if problem, ok := fault(err); ok && problem.Status == 404 {
				return nil, d.Invalid("scope", "所选 HR 管理范围未覆盖完整计划期间")
			}
			return nil, err
		}
		if len(parts) == 0 {
			return nil, d.Invalid("scope", "所选 HR 管理范围未覆盖完整计划期间")
		}
		original := row.Area
		if row.Subarea != nil {
			original = *row.Subarea
		}
		// A concurrent directory correction between selection and locking
		// cannot pair an older label with the new original.
		if parts[0].Area != row.Area || (row.Subarea != nil && (parts[0].Subarea == nil || *parts[0].Subarea != original)) {
			return nil, d.Conflict()
		}
		members[choice] = cfg.Member{Choice: choice, Code: row.Code, Name: row.Name, Source: original.SourceVersion, Record: original.RecordID, Revision: original.Revision}
	}
	return members, nil
}

func (s *Store) PlanServiceChoices(ctx context.Context, cred f.Credentials, day, dim, search string, page int) (items []c.ScopeMember, more bool, err error) {
	if !serviceDimension(dim) {
		return nil, false, d.Invalid("dimension", "请选择 HR 管理范围或子范围")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := access.RequireHRServiceCatalog(ctx, u.guard, u.enterprise.ID, access.HRServiceCatalogRead); e != nil {
			return e
		}
		rows, next, e := s.ServiceDirectory.HRManagementChoices(ctx, org.HRManagementChoiceQuery{BusinessAt: day, Children: dim == cfg.HRServiceSubarea, Search: search, Page: page})
		if e != nil {
			return e
		}
		items = make([]c.ScopeMember, 0, len(rows))
		for _, row := range rows {
			id, name := row.Area.ID, row.Name
			if row.Subarea != nil {
				id, name = row.Subarea.ID, row.ParentName+" / "+row.Name
			}
			items = append(items, c.ScopeMember{Dimension: dim, ID: id, Code: row.Code, Name: name})
		}
		more = next
		return nil
	})
	return
}
