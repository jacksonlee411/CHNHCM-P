package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var salaryWriteActions = []string{"first", "adjust", "correct", "withdraw"}

type salaryUse struct {
	action, plan string
	adopt        bool
	fields       []string
}

// Only imported salary permissions have the historical action-plus-plan
// semantics. Each newly issued duty carries its own actions, fields and list.
func salaryAllowed(rules []queryRule, u salaryUse, now time.Time) bool {
	if u.plan != "" || u.action == "read" || u.action == "history" {
		return salaryPlanAllowed(rules, u, now)
	}
	// For admission one usable plan suffices. A deny on plan B cannot hide
	// the action for plan A. The wildcard covers plans outside every named list.
	plans := map[string]bool{"*": true}
	for _, r := range rules {
		if r.payScope != nil {
			for _, p := range r.payScope.Plans {
				plans[p.ID] = true
			}
		} else if r.plan != "" {
			plans[r.plan] = true
		}
	}
	for plan := range plans {
		u.plan = plan
		if salaryPlanAllowed(rules, u, now) {
			return true
		}
	}
	return false
}

func salaryPlanAllowed(rules []queryRule, u salaryUse, now time.Time) bool {
	var legacyAction, legacyUse, complete bool
	for _, r := range rules {
		if !r.live(now) {
			continue
		}
		action := r.action == "basepay."+u.action
		if r.payScope == nil {
			if action && (u.action == "read" || u.action == "history" || r.imported) {
				if r.deny {
					return false
				}
				legacyAction = true
			}
			if r.imported && r.action == "basepay.use" && (r.plan == "" || r.plan == u.plan) {
				if r.deny && u.adopt {
					return false
				}
				legacyUse = true
			}
			continue
		}
		if u.action == "read" || u.action == "history" {
			continue
		}
		scope := r.payScope
		if u.plan != "" && scope.PlanMode != "all" && !app.ContainsScopeID(scope.Plans, u.plan) {
			continue
		}
		if r.deny && (action || u.adopt && r.action == "basepay.use") {
			return false
		}
		if action && (!u.adopt || slices.Contains(r.actions, "basepay.use")) && domain.ContainsAll(r.write, u.fields) {
			complete = true
		}
	}
	return complete || legacyAction && (!u.adopt || legacyUse)
}

func (s *Store) BasePayRights(ctx context.Context, subject string, t access.QueryTerm) (out access.BasePayRights, err error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return out, errors.New("salary authorization requires guarded transaction")
	}
	g, err := queryGuard(ctx, tx, subject)
	if err != nil {
		return out, err
	}
	rules, err := g.queryRules(ctx)
	if err != nil {
		return out, err
	}
	var matched, directed []queryRule
	var lineage []string
	loaded := false
	for _, r := range rules {
		if !strings.HasPrefix(r.action, "basepay.") || !r.matches(t, false) {
			continue
		}
		if scope := r.payScope; scope != nil {
			if t.CurrentDepartment == "" || t.CurrentDay == "" || len(scope.Grades) > 0 && !app.ContainsScopeID(scope.Grades, t.CurrentGrade) {
				continue
			}
			if !loaded {
				lineage, err = s.DepartmentLineage(ctx, t.CurrentDepartment, t.CurrentDay)
				if err != nil {
					return out, err
				}
				loaded = true
			}
			if len(lineage) == 0 || !app.IncludesDepartment(scope.Departments, t.CurrentDepartment, lineage, false) {
				continue
			}
		}
		if r.payScope == nil && r.imported {
			directed = append(directed, r)
		}
		matched = append(matched, r)
	}
	retain := func(rules []queryRule, check func(time.Time) bool) bool {
		if !check(g.now) {
			return false
		}
		g.rememberQuery(rules, check)
		return true
	}
	assess := func(rules []queryRule, u salaryUse) bool {
		return retain(rules, func(now time.Time) bool { return salaryAllowed(rules, u, now) })
	}
	out.ReadAccess = func(action string) bool {
		return (action == "read" || action == "history") && assess(matched, salaryUse{action: action})
	}
	out.MayWrite = func(action string, adopt bool, fields ...string) bool {
		return slices.Contains(salaryWriteActions, action) && assess(matched, salaryUse{action: action, adopt: adopt, fields: fields})
	}
	out.Write = func(action, plan string, adopt bool, fields ...string) bool {
		if !foundation.ValidID(plan) || !slices.Contains(salaryWriteActions, action) {
			return false
		}
		if !assess(matched, salaryUse{action: action, plan: plan, adopt: adopt, fields: fields}) {
			return false
		}
		if loaded {
			// A new management day needs fresh M04/M02 facts. Roll back a request
			// that has waited across midnight so it can be retried on the new day.
			day := g.now.In(foundation.Shanghai).Format(time.DateOnly)
			g.queryChecks = append(g.queryChecks, func(now time.Time) bool { return now.In(foundation.Shanghai).Format(time.DateOnly) == day })
		}
		return true
	}
	out.MayWriteAllowance = func(plan string) bool {
		return retain(directed, func(now time.Time) bool {
			return slices.ContainsFunc(salaryWriteActions, func(action string) bool {
				return salaryAllowed(directed, salaryUse{action: action, plan: plan, adopt: true}, now)
			})
		})
	}
	out.WriteAllowance = func(action, plan string, adopt bool) bool {
		return foundation.ValidID(plan) && slices.Contains(salaryWriteActions, action) &&
			assess(directed, salaryUse{action: action, plan: plan, adopt: adopt})
	}
	return out, nil
}
