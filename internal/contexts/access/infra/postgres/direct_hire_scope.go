package postgres

import (
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Load only for the root directory, and only after the first scope has
// actually been published. Earlier upgrade stages have no such scopes.
func (m *manager) loadHireScopes() error {
	if !m.root {
		return nil
	}
	for _, v := range m.versions {
		if v.Kind != "scope" || !employmentTriple(v.TargetKind) {
			continue
		}
		rows, e := m.tx.Query(m.ctx, "SELECT version_id,person_id,employer_id,department_id FROM access.direct_hire_scope WHERE instance_id=$1", m.instance)
		if e != nil {
			return e
		}
		defer rows.Close()
		seen := map[string]bool{}
		for rows.Next() {
			var id, person, employer, department string
			if e = rows.Scan(&id, &person, &employer, &department); e != nil {
				return e
			}
			m.setHireScope(id, hireTarget{person, employer, department}, seen[id])
			seen[id] = true
		}
		return rows.Err()
	}
	return nil
}

// Never project one arbitrary identity from an ambiguous version. Both
// publication and reissue require the three nonempty IDs from this map.
func (m *manager) setHireScope(id string, t hireTarget, duplicate bool) {
	k := definitionKey{"scope", id}
	s := m.versions[k]
	if !employmentTriple(s.TargetKind) || s.TargetID != id {
		return
	}
	if duplicate {
		t = hireTarget{}
	}
	s.HirePersonID, s.HireEmployerID, s.HireDepartmentID = t.person, t.employer, t.department
	m.versions[k] = s
}

func (m *manager) checkHireScope(d access.Definition) error {
	if !m.root || !foundation.ValidID(d.HirePersonID) || !foundation.ValidID(d.HireEmployerID) || !foundation.ValidID(d.HireDepartmentID) {
		return managementDenied()
	}
	ok, e := m.actualGrantPerson(d.HirePersonID)
	if e != nil {
		return e
	}
	if !ok {
		return managementDenied()
	}
	targets, e := m.store.Targets(m.ctx, []string{d.HireEmployerID, d.HireDepartmentID})
	if e != nil {
		return e
	}
	if !slices.ContainsFunc(targets, func(t access.Target) bool { return t.Kind == "employer" && t.ID == d.HireEmployerID }) ||
		!slices.ContainsFunc(targets, func(t access.Target) bool { return t.Kind == "department" && t.ID == d.HireDepartmentID }) {
		return managementDenied()
	}
	return nil
}
func (m *manager) hireLabels(targets []access.Target) []access.Target {
	if !m.root {
		return targets
	}
	names := map[[2]string]string{}
	for _, t := range targets {
		names[[2]string{t.Kind, t.ID}] = strings.TrimSpace(t.Code + " " + t.Name)
	}
	for _, s := range m.versions {
		if s.Kind != "scope" || !employmentTriple(s.TargetKind) {
			continue
		}
		parts := []string{names[[2]string{"person", s.HirePersonID}], names[[2]string{"employer", s.HireEmployerID}], names[[2]string{"department", s.HireDepartmentID}]}
		if !slices.Contains(parts, "") {
			targets = append(targets, access.Target{Kind: s.TargetKind, ID: s.ID, Name: strings.Join(parts, " · ")})
		}
	}
	return targets
}

// The physical detail is shared. Scope identity and action stay distinct.
func employmentTriple(kind string) bool {
	return kind == access.DirectHireScope || kind == access.AdditionalJobScope
}
