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
	required := make([][]int, len(instances))
	needed := make([]bool, len(instances))
	for i, instance := range instances {
		for _, ref := range instance.element.Bases {
			if needsOriginalBasis(ref, needsUnroundedBasis(instance.rule)) {
				index := instance.bases[ref.Element]
				required[i] = append(required[i], index)
				needed[index] = true
			}
		}
	}
	present := make([]bool, len(instances))
	assignedDays := make([][]string, len(instances))
	for i, instance := range instances {
		window, item := instance.window, instance.element
		if !needed[i] && len(required[i]) == 0 && item.QuantityKind == "" {
			continue
		}
		records, applied, err := work.applicableInputs(window, item)
		if err != nil {
			return "", err
		}
		present[i] = len(applied.Applied) > 0
		if needed[i] {
			for _, input := range applied.Applied {
				value, err := onceInputValue(records[input.ID].OnceInputData, item.Unit)
				if err != nil {
					return "", err
				}
				if value.Sign() > 0 {
					assignedDays[i] = append(assignedDays[i], input.BusinessAt)
				}
			}
		}
		if !instance.rule.AppliesIn(int(month.Month())) {
			continue
		}
		if instance.rule.Method == d.AdoptedAmount {
			sources, err := work.calculationSources(item.SourceComponent)
			if err != nil {
				return "", err
			}
			for _, source := range sources {
				if quotedAmountAvailable(source) && ordinaryAdoption(source, window, item, applied) {
					present[i] = true
					break
				}
			}
			continue
		}
		for _, member := range window.parts {
			allowed, err := work.elementPermits(member, item, false, member.span.From, "")
			if err != nil {
				return "", err
			}
			if !allowed {
				continue
			}
			for _, span := range applied.OrdinaryWindows(window.instance, member.span) {
				for _, index := range required[i] {
					// A positive dated input contributes exactly on its own day.
					// It cannot stand for an unprorated full-period value.
					if !present[index] || item.Proration == "CALENDAR" && needsUnroundedBasis(instance.rule) &&
						slices.ContainsFunc(assignedDays[index], span.Includes) &&
						coveredDays(member.basis.Calendar.Days, span) != member.basis.Calendar.Denominator {
						return payrollSourcesPending, nil
					}
				}
				present[i] = true
				if item.QuantityKind == "" {
					continue
				}
				issue, err := s.timePortionIssue(ctx, u, assignment, calendar.Month, item.QuantityKind, span, coverage)
				if issue != "" || err != nil {
					return issue, err
				}
			}
		}
	}
	return "", nil
}
