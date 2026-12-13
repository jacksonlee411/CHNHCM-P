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
	facts := basisPrerequisites(instances, int(month.Month()))
	for i, instance := range instances {
		window, item := instance.window, instance.element
		current := &facts[i]
		independent := item.QuantityKind == "" && !current.check
		if independent && !slices.ContainsFunc(inputs, func(r onceInputRecord) bool {
			return r.Target.Element == item.ID && (r.Directive == "OVERRIDE" || r.Value != nil && r.Value.Unit != "")
		}) {
			continue
		}
		records, applied, err := work.applicableInputs(window, item)
		if inputTargetUnavailable(err) {
			return payrollSourcesPending, nil
		}
		if err != nil {
			return "", err
		}
		current.records, current.application = records, applied
		for _, input := range applied.Applied {
			part, ok := configuredMemberAt(window.parts, input.BusinessAt)
			if !ok {
				return payrollSourcesPending, nil
			}
			_, err := onceInputValue(records[input.ID].OnceInputData, window.elementLabel(part, item).Unit)
			if err != nil {
				return payrollSourcesPending, nil
			}
		}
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
						quote := source.Delivery.Effective
						member, found := configuredMemberAt(window.parts, part.From)
						mapping := mappingAt(mappings, part.From)
						if !found || mappingIssue(quote, mapping) != "" {
							return payrollSourcesPending, nil
						}
						current.sources = append(current.sources, p.Line{
							Member: &member.basis, Period: part, Award: quote.ID, Revision: quote.Revision, Component: quote.Component,
							Frequency: quote.Frequency, Amount: quote.Amount, Mapping: *mapping,
						})
						if quote.Frequency == "DAY" {
							issue, err := s.timePortionIssue(ctx, u, assignment, calendar.Month, "attendance", part, coverage)
							if issue != "" || err != nil {
								return issue, err
							}
						}
					}
				}
			}
			continue
		}
		if item.QuantityKind == "" {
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
			for _, ordinary := range applied.OrdinaryWindows(window.instance, member.span) {
				issue, err := s.timePortionIssue(ctx, u, assignment, calendar.Month, item.QuantityKind, ordinary, coverage)
				if issue != "" || err != nil {
					return issue, err
				}
			}
		}
	}
	err = work.checkConfiguredBases(calendar.Month, coverage, instances, facts)
	if inputTargetUnavailable(err) {
		return payrollSourcesPending, nil
	}
	return "", err
}

// Use the same amounts, paid dates and cuts as the trial for each active
// rule that draws on earlier items. Propagating raw dates alone would lose
// the effect of rounding, including a dated addition that paid zero.
type basisPrerequisite struct {
	records        map[string]onceInputRecord
	application    d.InputApplication
	sources        []p.Line
	applies, check bool
}

func basisPrerequisites(instances []calculationInstance, month int) []basisPrerequisite {
	facts := make([]basisPrerequisite, len(instances))
	for i, instance := range instances {
		facts[i].applies = instance.rule.AppliesIn(month)
		if facts[i].applies && len(instance.bases) != 0 {
			facts[i].check = true
			for _, index := range instance.bases {
				// An off-month item can still supply a once-only input.
				facts[index].check = true
			}
		}
	}
	return facts
}

func (c configuredTrial) checkConfiguredBases(month string, coverage f.Period, instances []calculationInstance, facts []basisPrerequisite) error {
	if !slices.ContainsFunc(facts, func(fact basisPrerequisite) bool { return fact.check }) {
		return nil
	}
	// Reading the source catalog uses the month. A confirmation covers
	// just the live assignment, as in the corresponding trial.
	c.period = coverage
	c.checkingBasis = true
	c.trial = &p.Trial{Assignment: c.assignment, TrialRef: p.TrialRef{Month: month}}
	processed := make([][]configuredEarning, len(instances))
	for i, instance := range instances {
		fact := facts[i]
		if !fact.check {
			continue
		}
		c.adopted = fact.sources
		var err error
		if fact.applies && (instance.element.QuantityKind != "" || slices.ContainsFunc(fact.sources, func(line p.Line) bool { return line.Frequency == "DAY" })) {
			c.absence, err = c.store.worktimeHead(c.ctx, c.unit, c.assignment, month, "absence")
			if err != nil {
				return err
			}
		}
		processed[i], err = c.instanceEarnings(instance, fact.applies, fact.records, fact.application, processed)
		if err != nil {
			return err
		}
	}
	return nil
}
