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
	service      bool // Current amount already authorized by the HR service duties.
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
	var legacyAction, legacyUse bool
	complete := u.service && u.action == "read"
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
				// Migration 00069 stored amount for both original read actions.
				// A managed history role also requires the history field.
				if u.action == "read" || u.action == "history" {
					if !slices.Contains(r.fields, "amount") || u.action == "history" && !r.imported && !slices.Contains(r.fields, "awardHistory") {
						continue
					}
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
			if action && r.deny {
				return false
			}
			if r.scope == "assignment_population" && r.payScope.PlanMode == "none" && action && slices.Contains(r.fields, "amount") && (u.action == "read" || slices.Contains(r.fields, "awardHistory")) {
				complete = true
			}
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
	return complete || !u.service && legacyAction && (!u.adopt || legacyUse)
}

func (s *Store) BasePayRights(ctx context.Context, subject string, t access.QueryTerm) (out access.BasePayRights, err error) {
	return s.basePayRights(ctx, subject, t, "", nil)
}

func (s *Store) HRServiceBasePayRights(ctx context.Context, subject, enterprise string, t access.QueryTerm, fact access.HRServiceFact) (access.BasePayRights, error) {
	return s.basePayRights(ctx, subject, t, enterprise, &fact)
}

func (s *Store) basePayRights(ctx context.Context, subject string, t access.QueryTerm, enterprise string, service *access.HRServiceFact) (out access.BasePayRights, err error) {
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
	// During a verified census only. For a concrete assignment neither
	// a permit nor a denial for another explicit assignment can match,
	// even at midnight. Unrestricted predicates always apply alongside it.
	if idx := g.salaryByPost; idx != nil && t.Assignment != "" {
		rules = append(slices.Clip(idx[t.Assignment]), idx[""]...)
	}
	matched, err := s.salaryRules(ctx, g, rules, t)
	if err != nil {
		return out, err
	}
	directed := matched.importedOnly()
	assess := func(set directedRules, u salaryUse) bool {
		return set.salaryDecision(g, u)
	}
	if service != nil {
		return servicePayRights(ctx, g, enterprise, t, *service, func(use salaryUse) bool {
			use.service = true
			return assess(matched, use)
		})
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
		return assess(matched, salaryUse{action: action, plan: plan, adopt: adopt, fields: fields})
	}
	out.MayWriteAllowance = func(plan string) bool {
		return directed.authorize(g, func(rules []queryRule, now time.Time) bool {
			return slices.ContainsFunc(salaryWriteActions, func(action string) bool {
				return salaryAllowed(rules, salaryUse{action: action, plan: plan, adopt: true}, now)
			})
		})
	}
	out.WriteAllowance = func(action, plan string, adopt bool) bool {
		return foundation.ValidID(plan) && slices.Contains(salaryWriteActions, action) &&
			assess(directed, salaryUse{action: action, plan: plan, adopt: adopt})
	}
	return out, nil
}

func servicePayRights(ctx context.Context, g access.Guard, enterprise string, term access.QueryTerm, fact access.HRServiceFact, assess func(salaryUse) bool) (out access.BasePayRights, err error) {
	readable, err := access.HRServiceAssignmentReadable(ctx, g, enterprise, term, fact)
	if err != nil {
		return out, err
	}
	use := access.HRServiceUse{Fact: fact}
	if readable {
		readable, err = access.HRServiceAllowed(ctx, g, access.HRServicePayRead, use)
		if err != nil {
			return out, err
		}
	}
	read := func(action string) bool {
		return readable && action == "read" && assess(salaryUse{action: action})
	}
	out.ReadAccess = read
	adjust := func(action, plan string, adopt bool, fields []string) bool {
		if action != "adjust" || !adopt || !slices.Contains(fields, "amount") || !read("read") ||
			!assess(salaryUse{action: action, plan: plan, adopt: true, fields: fields}) {
			return false
		}
		allowed, err := access.HRServiceAllowed(ctx, g, access.HRServicePayMaintain, use)
		return err == nil && allowed
	}
	out.MayWrite = func(action string, adopt bool, fields ...string) bool {
		return adjust(action, "", adopt, fields)
	}
	out.Write = func(action, plan string, adopt bool, fields ...string) bool {
		return foundation.ValidID(plan) && adjust(action, plan, adopt, fields)
	}
	out.MayWriteAllowance = func(string) bool { return false }
	out.WriteAllowance = func(string, string, bool) bool { return false }
	return out, nil
}

// The ordinary salary reader and management inquiry must match the
// same assignments, population scopes, fields, and dated denials.
func (s *Store) salaryRules(ctx context.Context, g *guard, rules []queryRule, t access.QueryTerm) (directedRules, error) {
	var applicable []queryRule
	for _, r := range rules {
		if strings.HasPrefix(r.action, "basepay.") {
			applicable = append(applicable, r)
		}
	}
	return s.directedRules(ctx, g, applicable, t, false, true)
}
func (set directedRules) salaryDecision(g *guard, u salaryUse) bool {
	u.fields = slices.Clone(u.fields)
	return set.authorize(g, func(rules []queryRule, now time.Time) bool { return salaryAllowed(rules, u, now) })
}
