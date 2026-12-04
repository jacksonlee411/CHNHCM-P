package application

import (
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func ContainsScopeID(values []access.ScopeValue, id string) bool {
	return slices.ContainsFunc(values, func(v access.ScopeValue) bool { return v.ID == id })
}
func IncludesDepartment(roots []access.ScopeValue, id string, ancestors []string, children bool) bool {
	return slices.ContainsFunc(roots, func(root access.ScopeValue) bool {
		return root.ID == id && (!children || root.Children) || root.Children && slices.Contains(ancestors, root.ID)
	})
}

// Partial selections may still acquire a required grade. On save, an empty
// grade selection covers every grade and needs a ceiling with that breadth.
func CoversPayScope(ceiling, proposed *access.PayScope, departments map[string]access.ScopeValue, partial bool) bool {
	if proposed == nil || ceiling == nil {
		return proposed == nil && ceiling == nil
	}
	if (ceiling.PlanMode == "none") != (proposed.PlanMode == "none") {
		return false
	}
	for _, d := range proposed.Departments {
		if !IncludesDepartment(ceiling.Departments, d.ID, departments[d.ID].Ancestors, d.Children) {
			return false
		}
	}
	if len(ceiling.Grades) > 0 {
		if !partial && len(proposed.Grades) == 0 {
			return false
		}
		for _, g := range proposed.Grades {
			if !ContainsScopeID(ceiling.Grades, g.ID) {
				return false
			}
		}
	}
	if ceiling.PlanMode != "all" {
		if proposed.PlanMode == "all" {
			return false
		}
		for _, p := range proposed.Plans {
			if !ContainsScopeID(ceiling.Plans, p.ID) {
				return false
			}
		}
	}
	return true
}

func CoversPayrollScope(ceiling, proposed *access.PayrollScope) bool {
	if ceiling == nil || proposed == nil {
		return ceiling == proposed
	}
	if ceiling.Payer.ID != proposed.Payer.ID || ceiling.Definition.ID != proposed.Definition.ID {
		return false
	}
	for _, group := range proposed.Groups {
		if !ContainsScopeID(ceiling.Groups, group.ID) {
			return false
		}
	}
	return true
}
