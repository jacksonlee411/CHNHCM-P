package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"github.com/jackc/pgx/v5"
)

// The original is still readable under its own accepted scope. The
// second check covers what this command can remove today. Both decisions
// must authorize the same complete change to the same proposed target.
func (s *Store) decideInputChange(ctx context.Context, u *unit, operation string, next InputPolicyFact, prior *onceInputRecord, effect onceInputEffect, fields []string) (a.Decision, error) {
	var original *InputPolicyFact
	if prior != nil {
		accepted := inputPolicyFact(*prior)
		original = &accepted
	}
	decide := func(previous *InputPolicyFact) (a.Decision, error) {
		return s.InputPolicy.Decide(ctx, u.guard, s.Instance, u.enterprise, operation, next, previous, fields)
	}
	decision, err := decide(original)
	if err != nil || !decision.Allowed || prior == nil || len(effect.scope) == 0 {
		return decision, err
	}
	actual := *prior
	actual.CalendarRevision, actual.scope = effect.calendarRevision, effect.scope
	fact := inputPolicyFact(actual)
	return decide(&fact)
}

// Caller holds the payroll configuration lock. An explicitly removed
// calendar alone proves there is no remaining effect on this side.
func (s *Store) priorInputCalendar(ctx context.Context, u *unit, prior onceInputRecord) (p.MemberCalendar, error) {
	t := prior.Target
	cal, err := scanCalendar(u.tx.QueryRow(ctx, calendarQuery+` WHERE c.instance_id=$1 AND c.id=$2 AND c.period_id=$3
 ORDER BY r.ordinal DESC LIMIT 1`, s.Instance, t.Calendar, t.Period))
	if errors.Is(err, pgx.ErrNoRows) {
		return cal, conflict("无法核对一次输入原成员日历")
	}
	return cal, err
}

// Reuse trial instances, including their dated labels and basis changes.
// Intersect with each existing membership separately: a gap is not a new
// allocation, and a gap outside the accepted window is immaterial.
func (s *Store) currentInputEffect(ctx context.Context, u *unit, prior onceInputRecord, cal p.MemberCalendar) (out onceInputEffect, err error) {
	if cal.Deleted {
		return out, nil
	}
	active, err := s.activeWindows(ctx, u, prior.Target.Assignment, prior.window)
	if err != nil {
		return out, err
	}
	var members []memberWindow
	for _, period := range active {
		intervals, err := s.membershipWindows(ctx, u, prior.Target.Assignment, period)
		if err != nil {
			return out, err
		}
		for _, m := range intervals {
			if !slices.ContainsFunc(m.m.Shares, func(share p.AssignedShare) bool { return share.Group == cal.Group }) {
				continue
			}
			parts, err := s.inputAllocationWindows(ctx, u, prior.Target.Assignment, m.span)
			if err != nil {
				return out, err
			}
			for _, part := range parts {
				if part.basis.Group.ID == cal.Group {
					part.basis.Calendar = cal
					members = append(members, part)
				}
			}
		}
	}
	programs, err := s.trialProgramWindows(ctx, u, members)
	if err != nil {
		return out, err
	}
	instances, err := calculationInstances(programs)
	if err != nil {
		return out, err
	}
	trial := configuredTrial{store: s, unit: u, ctx: ctx, period: monthPeriod(cal.Month), assignment: prior.Target.Assignment}
	var parts []onceInputAttribution
	for _, instance := range instances {
		if instance.element.ID != prior.Target.Element {
			continue
		}
		segments, err := trial.affectedInputScope(instance, prior)
		if err != nil {
			return out, err
		}
		parts = append(parts, segments...)
	}
	slices.SortFunc(parts, func(a, b onceInputAttribution) int { return strings.Compare(a.From, b.From) })
	for _, part := range inputCoverage(parts) {
		if err = out.add(prior, cal.Revision, cal.Group, part); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (c *configuredTrial) affectedInputScope(instance calculationInstance, prior onceInputRecord) ([]onceInputAttribution, error) {
	parts, item := instance.window.parts, instance.element
	if prior.Directive == string(d.StopInput) {
		var scope []onceInputAttribution
		for _, part := range parts {
			segments, err := c.stopOccurrences([]memberWindow{part}, item, prior)
			if err != nil {
				return nil, err
			}
			for _, seg := range segments {
				scope = append(scope, overrideCoverage([]memberWindow{part}, seg.Window).scope...)
			}
		}
		return scope, nil
	}
	day := prior.Target.BusinessAt
	part, found := configuredMemberAt(parts, day)
	if !found {
		return nil, nil
	}
	allowed, err := c.elementPermits(part, item, true, day, prior.OverrideTarget)
	if err != nil || !allowed {
		return nil, err
	}
	span := prior.window
	if prior.Directive == string(d.OverrideInput) {
		// Match the trial's retained ordinary instance, including its
		// original attribution. A replacement that now needs review
		// cannot suppress an unrelated current target.
		if item.Method != string(d.AdoptedAmount) {
			location, ok := instance.window.retainedOverride(prior)
			if !ok {
				return nil, nil
			}
			return location.scope, nil
		}
		if !strings.HasPrefix(prior.OverrideTarget, "award/") {
			return nil, nil
		}
		sources, err := c.calculationSources(item.SourceComponent)
		if err != nil {
			return nil, err
		}
		actual, source := currentAdoptedOverride(sources, prior.OverrideTarget, day, span)
		if source == nil {
			return nil, nil
		}
		span = actual
	}
	return overrideCoverage(parts, span).scope, nil
}
