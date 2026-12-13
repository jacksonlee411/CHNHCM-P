package postgres

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

const regularEligibility = "REGULAR"
const baseEligibility = "BASE_ONLY"
const exceptPrefix = "EXCEPT:"

func (s *Store) validateEligibility(ctx context.Context, u *unit, choice, day string) error {
	if choice == regularEligibility || choice == baseEligibility {
		return nil
	}
	choices, err := s.eligibilityChoices(ctx, u)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(choices, func(v p.EligibilityChoice) bool {
		return v.ID == choice && v.From <= day && (v.Until == "" || day < v.Until)
	}) {
		return field("eligibility", "请选择生效日适用的项目资格组")
	}
	return nil
}

func (m memberWindow) selection() string {
	return cmp.Or(m.override, m.basis.Group.Eligibility, regularEligibility)
}

func (m memberWindow) allows(component string) bool {
	selection := m.selection()
	if selection == regularEligibility {
		return true
	}
	excluded, ok := strings.CutPrefix(selection, exceptPrefix)
	return ok && f.ValidID(excluded) && excluded != component
}

// Ordinary earnings can be excluded while an absence deduction is still due.
// Keep the member calendars for that check after locking the time slots.
func (s *Store) ordinarySourcesExcluded(ctx context.Context, u *unit, id string, period p.PayPeriod, inputs []c.PeriodDelivery, active []f.Period, hasProgram bool) (bool, []memberWindow, error) {
	if len(inputs) == 0 || slices.ContainsFunc(inputs, func(in c.PeriodDelivery) bool {
		return in.Delivery.Effective == nil || in.Delivery.Purpose != c.AllowancePurpose && (!hasProgram || in.Delivery.Purpose != c.BasePayPurpose)
	}) {
		return false, nil, nil
	}
	var members []memberWindow
	for _, window := range active {
		actual, err := s.memberWindows(ctx, u, id, period.ID, window)
		if err != nil {
			var fault *f.Fault
			if errors.As(err, &fault) && fault.Status < 500 {
				return false, nil, nil
			}
			return false, nil, err
		}
		members = append(members, actual...)
	}
	var rules map[adoptedSourceScope][]adoptedSourceRule
	if hasProgram {
		var err error
		rules, err = s.adoptedSourceRules(ctx, u, id, period, members)
		if err != nil {
			return false, nil, err
		}
	}
	excluded := !slices.ContainsFunc(inputs, func(in c.PeriodDelivery) bool {
		return len(ordinarySourcePeriods(in, members, rules)) > 0
	})
	if !excluded {
		return false, nil, nil
	}
	return true, members, nil
}

// An unverified confirmation stays in scope for rechecking. A verified
// zero or an absence outside this salary's payable days adds no member.
func (s *Store) needsSalaryDeduction(ctx context.Context, u *unit, head WorktimeObservation, active []f.Period, inputs []c.PeriodDelivery, members []memberWindow) (bool, error) {
	if head.Publication == nil || len(members) == 0 {
		return false, nil
	}
	covered := false
	for _, in := range inputs {
		if !baseWithAbsence(in.Delivery) {
			continue
		}
		for _, member := range members {
			if !member.span.Overlaps(in.Period) {
				continue
			}
			covered = true
			if absenceDays(head, member, in.Period) > 0 {
				return true, nil
			}
		}
	}
	if !covered {
		return false, nil
	}
	valid, err := s.timeCoverageMatches(ctx, u, head, active)
	return !valid, err
}

func (s *Store) elementDecisions(ctx context.Context, u *unit, period f.Period, members []memberWindow, inputs []c.PeriodDelivery) ([]p.ElementDecision, error) {
	catalog, err := s.allowanceComponents(ctx, u, period)
	if err != nil {
		return nil, err
	}
	assigned := map[string][]c.PeriodDelivery{}
	for _, in := range inputs {
		if in.Delivery.Purpose == c.AllowancePurpose && in.Delivery.Effective != nil {
			id := in.Delivery.Effective.Component
			assigned[id] = append(assigned[id], in)
			catalog.component(id)
		}
	}
	out := []p.ElementDecision{}
	for _, id := range slices.Sorted(maps.Keys(catalog.components)) {
		item := catalog.components[id]
		if len(item.mappings) == 0 && len(assigned[id]) == 0 {
			continue
		}
		var allocations []f.Period
		for _, in := range assigned[id] {
			allocations = append(allocations, in.Period)
		}
		for _, member := range members {
			for _, w := range item.qualificationWindows(member.span, allocations) {
				selection := member.selection()
				selectionName := "常规工资及已核给待遇"
				if selection == baseEligibility {
					selectionName = "基本工资"
				} else if except, ok := strings.CutPrefix(selection, exceptPrefix); ok {
					var originalName string
					for _, in := range assigned[except] {
						if in.Period.Includes(w.From) {
							originalName = in.Delivery.Effective.ComponentName
							break
						}
					}
					selectionName = "常规（除" + cmp.Or(catalog.label(except, w.From, originalName), "原选津贴") + "）"
				}
				decision := p.ElementDecision{Period: w.Period, Membership: member.basis.Membership, Group: member.basis.Group.ID, GroupRevision: member.basis.Group.Revision,
					CalendarRevision: member.basis.Calendar.Revision, Selection: selection, SelectionName: selectionName, Inherited: member.override == "",
					Component: id, Name: catalog.label(id, w.From, ""), Outcome: "UNASSIGNED"}
				if w.mapping != nil {
					decision.Mapping = w.mapping.Revision
				}
				if !w.assigned {
					out = append(out, decision)
					continue
				}
				for _, in := range assigned[id] {
					if !in.Period.Includes(w.From) {
						continue
					}
					v := decision
					event := in.Delivery
					v.Source, v.Delivery, v.Version = event.Source, event.ID, event.Version
					v.Award, v.Revision, v.Name = event.Effective.ID, event.Effective.Revision, catalog.label(id, w.From, event.Effective.ComponentName)
					v.Outcome = "EXCLUDED"
					if member.allows(id) {
						v.Outcome = "INCLUDED"
					}
					out = append(out, v)
				}
			}
		}
	}
	// Resolve only receipts that actually exist for these immutable delivery versions.
	type receipt struct {
		received bool
		adoption string
	}
	receipts := map[string]receipt{}
	for i := range out {
		v := &out[i]
		if v.Delivery == "" {
			continue
		}
		r, ok := receipts[v.Delivery]
		if !ok {
			err = u.tx.QueryRow(ctx, `SELECT i.delivery_id IS NOT NULL,coalesce(a.id::text,'')
				FROM (VALUES($1::uuid,$2::uuid)) original(instance_id,delivery_id)
				LEFT JOIN payroll.inbox i USING(instance_id,delivery_id)
				LEFT JOIN payroll.adoption a ON (a.instance_id,a.source_id,a.version)=(i.instance_id,i.source_id,i.version)`,
				s.Instance, v.Delivery).Scan(&r.received, &r.adoption)
			if err != nil {
				return nil, err
			}
			receipts[v.Delivery] = r
		}
		v.Received, v.Adoption = r.received, r.adoption
	}
	return out, nil
}

// Current salary readers can see permitted amounts. Historical entitlement evidence has its own read scope.
func projectEligibility(t *p.Trial, history bool) {
	if history {
		return
	}
	t.Eligibility = nil
	t.AllowanceVersions = nil
	t.AllowanceWindows = nil
	for i := range t.Lines {
		if member := t.Lines[i].Member; member != nil && strings.HasPrefix(member.Group.Eligibility, exceptPrefix) {
			member.Group.Eligibility = ""
		}
	}
}
