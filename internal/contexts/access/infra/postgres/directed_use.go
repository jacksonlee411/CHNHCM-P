package postgres

import (
	"context"
	"slices"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// today is based on the locked assignment. If its management day changes,
// keep independent permissions and every denial that could now apply. A
// caller must read fresh business facts to use a new department or grade.
type directedRules struct {
	today, withoutDepartment []queryRule
	day                      string
	dated                    bool
}

func (g *guard) departmentDay(at time.Time) string {
	if g.departmentCalendar != nil {
		return g.departmentCalendar(at)
	}
	return at.In(foundation.Shanghai).Format(time.DateOnly)
}

func (r queryRule) needsDepartment(t access.QueryTerm, salary bool) bool {
	return r.scope == "department" || r.payScope != nil || r.department != "" && (salary || t.DepartmentIsCurrent)
}

// A transfer can only change department-based parts of a predicate, never
// the individual, employer, assignment, business segment or operation.
func (r queryRule) couldDeny(t access.QueryTerm, salary bool) bool {
	if !r.deny || !r.needsDepartment(t, salary) {
		return false
	}
	if r.scope == "department" {
		r.scope = "instance"
	}
	if salary || t.DepartmentIsCurrent {
		r.department = ""
	}
	return r.matches(t, false)
}

func (s *Store) directedRules(ctx context.Context, g *guard, rules []queryRule, t access.QueryTerm, capability, salary bool) (directedRules, error) {
	set := directedRules{day: t.CurrentDay}
	concrete := !(capability && t == (access.QueryTerm{}))
	for _, r := range rules {
		if salary && t.DirectedOnly && r.payScope != nil {
			continue
		}
		dependent := concrete && r.needsDepartment(t, salary)
		if dependent && r.couldDeny(t, salary) {
			set.withoutDepartment = append(set.withoutDepartment, r)
			set.dated = true
		}
		if !r.matches(t, capability) {
			continue
		}
		if dependent {
			if t.Assignment == "" || t.CurrentDepartment == "" || !foundation.ValidDate(t.CurrentDay) ||
				(t.DepartmentIsCurrent || salary && r.department != "") && t.Department != t.CurrentDepartment {
				// A missing required fact can never supply a permit or remove a denial.
				if r.deny {
					set.today = append(set.today, r)
				}
				continue
			}
			if r.payScope != nil {
				ok, err := s.matchesResponsibility(ctx, g, r.payScope, t)
				if err != nil {
					return directedRules{}, err
				}
				if !ok {
					continue
				}
			}
			set.dated = true
		} else {
			set.withoutDepartment = append(set.withoutDepartment, r)
		}
		set.today = append(set.today, r)
	}
	return set, nil
}

func ruleChanges(rules []queryRule, after time.Time) []time.Time {
	var points []time.Time
	for _, r := range rules {
		if r.from != nil && r.from.After(after) {
			points = append(points, *r.from)
		}
		if r.until != nil && r.until.After(after) {
			points = append(points, *r.until)
		}
	}
	return points
}

// Authorize at use, not at authentication or creation of a salary form.
// Timeless grants need no extra SQL. A pending day change is a real boundary
// even if the next grant starts only after midnight.
func (set directedRules) authorize(g *guard, decide func([]queryRule, time.Time) bool) bool {
	if g.useFailure != nil {
		return false
	}
	changes := ruleChanges(set.today, g.now)
	if set.dated {
		changes = append(changes, ruleChanges(set.withoutDepartment, g.now)...)
	}
	if len(changes) == 0 && !set.dated {
		return decide(set.today, g.now)
	}
	at, err := g.observe()
	if err != nil {
		return false
	}
	if set.dated {
		local := at.In(foundation.Shanghai)
		midnight := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, foundation.Shanghai)
		changes = append(changes, midnight)
	}
	allowed := func(now time.Time) bool {
		if set.dated && g.departmentDay(now) != set.day {
			return decide(set.withoutDepartment, now)
		}
		return decide(set.today, now)
	}
	if !allowed(at) {
		return false
	}
	g.queryChecks = append(g.queryChecks, domain.RetainUse(at, changes, allowed))
	return true
}

func employmentAllowed(rules []queryRule, at time.Time) bool {
	permit := false
	for _, r := range rules {
		if !r.live(at) {
			continue
		}
		if r.deny {
			return false
		}
		permit = true
	}
	return permit
}

func (set directedRules) importedOnly() directedRules {
	keep := func(r queryRule) bool { return !r.imported || r.payScope != nil }
	return directedRules{day: set.day, dated: set.dated,
		today:             slices.DeleteFunc(slices.Clone(set.today), keep),
		withoutDepartment: slices.DeleteFunc(slices.Clone(set.withoutDepartment), keep)}
}
