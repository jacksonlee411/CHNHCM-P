package postgres

import (
	"context"
	"slices"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func (s *Store) configuredPrerequisiteIssue(ctx context.Context, u *unit, assignment string, calendar p.PayPeriod, coverage f.Period, members []memberWindow) (string, error) {
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil || len(windows) == 0 {
		return "", err
	}
	month, err := time.Parse("2006-01", calendar.Month)
	if err != nil {
		return "", err
	}
	inputs, err := s.currentOnceInputs(ctx, u, assignment, calendar.ID)
	if err != nil {
		return "", err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, assignment: assignment, period: monthPeriod(calendar.Month), inputs: inputs}
	instances, err := calculationInstances(windows)
	if err != nil {
		return "", err
	}
	// Track the presence of actual preceding instances without calculating
	// wages or writing adoptions from a workbench read. Applied inputs,
	// including explicit zeros, count even outside the ordinary months.
	facts := make([]precedingAvailability, len(instances))
	referenced := make([]bool, len(instances))
	for _, instance := range instances {
		for _, index := range instance.bases {
			referenced[index] = true
		}
	}
	for i, instance := range instances {
		window, item := instance.window, instance.element
		independent := len(item.Bases) == 0 && item.QuantityKind == "" && !referenced[i]
		if independent && !slices.ContainsFunc(inputs, func(r onceInputRecord) bool {
			return r.Target.Element == item.ID && (r.Directive == "OVERRIDE" || r.Value != nil && r.Value.Unit != "")
		}) {
			continue
		}
		current := &facts[i]
		records, applied, err := work.applicableInputs(window, item)
		if inputTargetUnavailable(err) {
			return payrollSourcesPending, nil
		}
		if err != nil {
			return "", err
		}
		current.present = len(applied.Applied) > 0
		for _, input := range applied.Applied {
			part, ok := configuredMemberAt(window.parts, input.BusinessAt)
			if !ok {
				return payrollSourcesPending, nil
			}
			value, err := onceInputValue(records[input.ID].OnceInputData, window.elementLabel(part, item).Unit)
			if err != nil {
				return payrollSourcesPending, nil
			}
			if value.Sign() > 0 {
				current.days = append(current.days, input.BusinessAt)
			}
		}
		if independent || !instance.rule.AppliesIn(int(month.Month())) {
			continue
		}
		if instance.rule.Method == d.AdoptedAmount {
			sources, err := work.calculationSources(item.SourceComponent)
			if err != nil {
				return "", err
			}
			byPurpose := make(map[string][]p.Mapping)
			for _, source := range sources {
				if !quotedAmountAvailable(source) {
					continue
				}
				spans := ordinaryAdoptionPeriods(source, window, item, applied)
				if len(spans) == 0 {
					continue
				}
				purpose := source.Delivery.Purpose
				mappings, ok := byPurpose[purpose]
				if !ok {
					mappings, err = s.mappingRecords(ctx, u, item.SourceComponent, purpose, false)
					if err != nil {
						return "", err
					}
					byPurpose[purpose] = mappings
				}
				for _, span := range spans {
					for _, part := range mappingPeriods(span, mappings) {
						current.addPart(part)
						if source.Delivery.Effective.Frequency == "DAY" {
							undated, issue, err := s.timePortionStatus(ctx, u, assignment, calendar.Month, "attendance", part, coverage)
							if issue != "" || err != nil {
								return issue, err
							}
							if undated {
								current.undated = append(current.undated, part)
							}
						}
					}
				}
			}
			continue
		}
		var cuts []string
		if item.Proration == "CALENDAR" {
			for _, index := range instance.bases {
				cuts = append(cuts, facts[index].cuts...)
			}
		}
		for _, member := range window.parts {
			allowed, err := work.elementPermits(member, item, false, member.span.From, "")
			if err != nil {
				return "", err
			}
			if !allowed {
				continue
			}
			for _, ordinary := range applied.OrdinaryWindows(window.instance, member.span) {
				for _, span := range ordinary.Split(cuts) {
					if !current.include(instance, span, member.basis.Calendar, facts) {
						return payrollSourcesPending, nil
					}
				}
				if item.QuantityKind == "" {
					continue
				}
				undated, issue, err := s.timePortionStatus(ctx, u, assignment, calendar.Month, item.QuantityKind, ordinary, coverage)
				if undated {
					current.undated = append(current.undated, ordinary)
				}
				if issue != "" || err != nil {
					return issue, err
				}
			}
		}
	}
	return "", nil
}

// Keep the same distinction as calculationBasisCuts and processedBasis:
// ordinary sources cut the next rule, dated inputs stay on their own day.
type precedingAvailability struct {
	undated []f.Period
	present bool
	cuts    []string
	days    []string
}

func (fct *precedingAvailability) addPart(part f.Period) {
	fct.present = true
	fct.cuts = append(fct.cuts, part.From, part.Until)
}

func (fct *precedingAvailability) include(instance calculationInstance, span f.Period, calendar p.MemberCalendar, earlier []precedingAvailability) bool {
	item, rule := instance.element, instance.rule
	full := needsUnroundedBasis(rule)
	for _, ref := range item.Bases {
		prior := earlier[instance.bases[ref.Element]]
		if !prior.present && needsOriginalBasis(ref, full) {
			return false
		}
		// The full confirmed count proves the original interval, but
		// cannot determine which days fall in a smaller covered basis.
		if ref.Scope == string(d.CoveredBasis) {
			for _, original := range prior.undated {
				if !original.Overlaps(span) {
					continue
				}
				if original.From < span.From || original.Until > span.Until {
					return false
				}
				if rule.Percent.Sign() > 0 && !slices.Contains(fct.undated, span) {
					fct.undated = append(fct.undated, span)
				}
			}
		}
		if item.Proration != "CALENDAR" && ref.Scope != string(d.CoveredBasis) {
			continue
		}
		for _, day := range prior.days {
			if !span.Includes(day) {
				continue
			}
			if full {
				if item.Proration == "CALENDAR" && coveredDays(calendar.Days, span) != calendar.Denominator {
					return false
				}
			} else if rule.Percent.Sign() > 0 {
				if !slices.Contains(fct.days, day) {
					fct.days = append(fct.days, day)
				}
			}
		}
	}
	fct.addPart(span)
	return true
}
