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
	// Most prerequisites follow from coverage alone. Keep the accepted
	// input set for the rare case where a downstream cut needs an exact
	// preceding amount. The workbench never records a wage or adoption.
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
		current.records, current.application = records, applied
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
		current.applies = instance.rule.AppliesIn(int(month.Month()))
		if independent || !current.applies {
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
						quote := source.Delivery.Effective
						member, found := configuredMemberAt(window.parts, part.From)
						mapping := mappingAt(mappings, part.From)
						if !found || mappingIssue(quote, mapping) != "" {
							return payrollSourcesPending, nil
						}
						current.sources = append(current.sources, p.Line{
							Member: &member.basis, Period: part, Award: quote.ID, Component: quote.Component,
							Frequency: quote.Frequency, Amount: quote.Amount, Mapping: *mapping,
						})
						if quote.Frequency == "DAY" {
							undated, issue, err := s.timePortionStatus(ctx, u, assignment, calendar.Month, "attendance", part, coverage)
							if issue != "" || err != nil {
								return issue, err
							}
							if undated > 0 {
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
				if undated > 0 {
					current.undated = append(current.undated, ordinary)
				}
				if issue != "" || err != nil {
					return issue, err
				}
			}
		}
	}
	err = work.checkUndatedBasis(calendar.Month, coverage, instances, facts)
	if inputTargetUnavailable(err) {
		return payrollSourcesPending, nil
	}
	return "", err
}

// A positive quantity without dates may be used over its full span. A
// narrower downstream basis needs the actual preceding amounts, since
// a derived zero can be split even when the original count could not.
// Check just the affected expressions and all their preceding instances.
func (c configuredTrial) checkUndatedBasis(month string, coverage f.Period, instances []calculationInstance, facts []precedingAvailability) error {
	if !slices.ContainsFunc(facts, func(fact precedingAvailability) bool { return fact.check }) {
		return nil
	}
	for i := len(instances) - 1; i >= 0; i-- {
		if facts[i].check && facts[i].applies {
			for _, base := range instances[i].bases {
				facts[base].check = true
			}
		}
	}
	// Reading the source catalog uses the month. A confirmation covers
	// just the live assignment, as in the corresponding trial.
	c.period = coverage
	c.checkingBasis = true
	c.trial = &p.Trial{Assignment: c.assignment, TrialRef: p.TrialRef{Month: month}}
	var err error
	c.absence, err = c.store.worktimeHead(c.ctx, c.unit, c.assignment, month, "absence")
	if err != nil {
		return err
	}
	processed := make([][]configuredEarning, len(instances))
	for i, instance := range instances {
		fact := facts[i]
		if !fact.check {
			continue
		}
		c.adopted = fact.sources
		processed[i], err = c.instanceEarnings(instance, fact.applies, fact.records, fact.application, processed)
		if err != nil {
			return err
		}
	}
	return nil
}

// Keep the same distinction as calculationBasisCuts and processedBasis:
// ordinary sources cut the next rule, dated inputs stay on their own day.
type precedingAvailability struct {
	records        map[string]onceInputRecord
	application    d.InputApplication
	sources        []p.Line
	applies, check bool
	undated        []f.Period
	present        bool
	cuts           []string
	days           []string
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
		// Even a full-period reference can need a shorter paid slice
		// when dated inputs share covered rounding with an undated count.
		// Only a covered reference carries that count to the next rule.
		for _, original := range prior.undated {
			if !original.Overlaps(span) {
				continue
			}
			if original.From < span.From || original.Until > span.Until {
				fct.check = true
			}
			if ref.Scope == string(d.CoveredBasis) && !slices.Contains(fct.undated, span) {
				fct.undated = append(fct.undated, span)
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
