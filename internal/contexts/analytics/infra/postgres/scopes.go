package postgres

import (
	"errors"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	r "chnhcm.local/chnhcm/internal/contexts/analytics/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (u *inquiry) currentUnregistered(assignment string) (a.HRServiceUnregisteredReport, bool, error) {
	t, active, err := u.store.Staffing.HRServiceReportTermAt(u.ctx, assignment, u.today)
	if err != nil || !active {
		return a.HRServiceUnregisteredReport{}, false, err
	}
	fact, err := u.store.Staffing.HRServiceAt(u.ctx, t.Employment, t.Assignment, u.today)
	if err != nil || fact.SourceKind != "unregistered" {
		return a.HRServiceUnregisteredReport{}, false, err
	}
	return u.unregistered(t), true, nil
}

// An authorized zero-row query can survive revocation of a different catalog
// scope. Resolve only the requested display filters and ask X03 for the same
// output purpose. This live proof does not change saved publication extents.
func (u *inquiry) namedFilterCovered(q r.Filter, action string) (bool, error) {
	areas, err := u.filterUnits(q.ReportDay, "", q.Area)
	if err != nil {
		return false, err
	}
	matched := false
	for _, area := range areas {
		scope := a.HRServiceReportScope{InstanceID: u.instance, EnterpriseID: u.enterprise, ReportDay: reference(q), Kind: a.HRServiceScopeKind, ScopeID: area, IncludeSubareas: q.Scope == "subtree"}
		var children = []string{""}
		if q.Scope == "child" {
			children, err = u.filterUnits(q.ReportDay, area, q.Subarea)
			if err != nil {
				return false, err
			}
		}
		for _, child := range children {
			matched = true
			scope.SubareaID = child
			ok, err := a.HRServiceReportScopeAllowed(u.ctx, u.guard, action, scope)
			if err != nil || !ok {
				return false, err
			}
		}
	}
	return matched, nil
}

func (u *inquiry) filterUnits(day, parent, value string) ([]string, error) {
	q := a.HRServiceDirectoryQuery{Day: day, Children: parent != "", AreaID: parent}
	if f.ValidID(value) {
		if q.Children {
			q.SubareaID = value
		} else {
			q.AreaID = value
		}
	} else {
		q.Search = value
	}
	choices, err := u.store.Directory(u.ctx, q)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, choice := range choices {
		unit := &choice.Area
		if q.Children {
			unit = choice.Subarea
		}
		if unit != nil && (value == unit.ID || value == unit.Name) {
			ids = append(ids, unit.ID)
		}
	}
	return ids, nil
}

func (u *inquiry) publicationScopes(q r.Filter) ([]a.HRServiceReportScope, error) {
	var terms []a.HRServiceUnregisteredReport
	if q.Mode == "daily" {
		err := u.eachTerm(u.today, func(t st.HRServiceReportTerm) (bool, error) {
			witness, ok, e := u.currentUnregistered(t.Assignment)
			if ok {
				terms = append(terms, witness)
			}
			return false, e
		})
		if err != nil {
			return nil, err
		}
	}
	scopes, err := u.guard.HRServiceReportPublishScopes(u.ctx, u.enterprise, reference(q), terms...)
	if err != nil {
		return nil, err
	}
	// Preserve every extent returned by X03, including a whole tree when
	// publication covered that tree. A display filter cannot narrow this proof.
	if len(scopes) == 0 {
		return nil, denied()
	}
	return scopes, nil
}

func (u *inquiry) checkEmptyScopes(h header, actions []string) error {
	rows, err := u.tx.Query(u.ctx, `SELECT enterprise_id,scope_kind,scope_id,coalesce(subarea_id::text,''),
		include_subareas,coalesce(person_id::text,''),coalesce(employer_id::text,'')
		FROM analytics.hr_report_scope WHERE instance_id=$1 AND report_id=$2 ORDER BY ordinal`, u.instance, h.ID)
	if err != nil {
		return err
	}
	scopes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (a.HRServiceReportScope, error) {
		s := a.HRServiceReportScope{InstanceID: u.instance, ReportDay: reference(h.q)}
		err := row.Scan(&s.EnterpriseID, &s.Kind, &s.ScopeID, &s.SubareaID, &s.IncludeSubareas, &s.PersonID, &s.EmployerID)
		return s, err
	})
	if err != nil {
		return err
	}
	if len(scopes) == 0 || len(scopes) != h.scopeCount {
		return errors.New("incomplete HR report publication scope")
	}
	for _, scope := range scopes {
		if scope.EnterpriseID != u.enterprise || !scope.Valid(u.instance) {
			return errors.New("invalid HR report publication scope")
		}
		var witnesses []a.HRServiceUnregisteredReport
		if scope.Kind == "assignment" {
			witness, ok, e := u.currentUnregistered(scope.ScopeID)
			if e != nil {
				return e
			}
			if !ok {
				return denied()
			}
			witnesses = append(witnesses, witness)
		}
		for _, action := range actions {
			ok, err := a.HRServiceReportScopeAllowed(u.ctx, u.guard, action, scope, witnesses...)
			if err != nil {
				return err
			}
			if !ok {
				return denied()
			}
		}
	}
	return nil
}
