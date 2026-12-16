package postgres

import (
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Include a denial which could start matching after a department change.
// Never disregard the assignment, person or employer parts of the predicate.
func (r queryRule) possibleDepartmentDeny(t access.QueryTerm) bool {
	if !r.deny || r.payScope != nil || (r.scope != "department" && r.department == "") {
		return false
	}
	if r.scope == "department" {
		r.scope = "instance"
	}
	r.department = ""
	return r.matches(t, false)
}

func completeDepartment(t access.QueryTerm) bool {
	return t.Assignment != "" && t.CurrentDepartment != "" && foundation.ValidDate(t.CurrentDay)
}

// Payroll callers use the current department for both a directed scope and
// an imported department predicate. Dated employment history has different
// semantics and must not pass through this salary-only filter.
func (g *guard) authorizeSalaryRead(t access.QueryTerm, all, matched []queryRule, use salaryUse) bool {
	action := "basepay." + use.action
	var independent, eligible, denials []queryRule
	for _, r := range all {
		if r.action == action && r.possibleDepartmentDeny(t) {
			denials = append(denials, r)
		}
	}
	dependent := len(denials) > 0
	for _, r := range matched {
		if r.action != action {
			continue
		}
		if r.scope == "department" || r.department != "" {
			dependent = true
			if !completeDepartment(t) || (r.department != "" && t.Department != t.CurrentDepartment) {
				continue
			}
		} else {
			independent = append(independent, r)
		}
		eligible = append(eligible, r)
	}
	check := func(now time.Time, final bool) bool {
		if dependent && (!completeDepartment(t) || len(denials) > 0 && t.Department != t.CurrentDepartment || final && g.departmentDay(now) != t.CurrentDay) {
			for _, r := range denials {
				if r.live(now) {
					return false
				}
			}
			return salaryAllowed(independent, use, now)
		}
		return salaryAllowed(eligible, use, now)
	}
	if !check(g.now, false) {
		return false
	}
	if dependent || hasQueryWindow(eligible) {
		g.queryChecks = append(g.queryChecks, func(now time.Time) bool { return check(now, true) })
	}
	return true
}
