package postgres

import (
	"context"
	"math/big"
	"slices"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func usesAdoptedComponent(line p.Line, element p.CalculationElement, members []memberWindow) bool {
	return element.Method == string(d.AdoptedAmount) && line.Component == element.SourceComponent &&
		line.Member != nil && line.Bonus == nil && line.ResultItem != "ABSENCE" && slices.ContainsFunc(members, func(member memberWindow) bool {
		return line.Member.Calendar.ID == member.basis.Calendar.ID && member.span.Overlaps(line.Period)
	})
}

func (c *configuredTrial) unclaimedAdoptions(instances []calculationInstance) ([]p.Line, error) {
	out := make([]p.Line, 0, len(c.adopted))
	for _, original := range c.adopted {
		var claimed []f.Period
		var cuts []string
		for _, instance := range instances {
			if !usesAdoptedComponent(original, instance.element, instance.window.parts) {
				continue
			}
			for _, member := range instance.window.parts {
				if member.basis.Calendar.ID == original.Member.Calendar.ID && member.span.Overlaps(original.Period) {
					claimed = append(claimed, member.span)
					cuts = append(cuts, member.span.From, member.span.Until)
				}
			}
		}
		for _, span := range original.Period.Split(cuts) {
			if slices.ContainsFunc(claimed, func(window f.Period) bool { return window.Includes(span.From) }) {
				continue
			}
			line, err := c.adoptionSlice(original, span)
			if err != nil {
				return nil, err
			}
			out = append(out, line)
		}
	}
	return out, nil
}

func adoptedInstance(award string) string { return "award/" + award }

func (c *configuredTrial) adoptedEarnings(window trialProgramWindow, item p.CalculationElement, application d.InputApplication) ([]configuredEarning, error) {
	var values []configuredEarning
	for _, source := range c.adopted {
		if !usesAdoptedComponent(source, item, window.parts) {
			continue
		}
		for _, member := range window.parts {
			if member.basis.Calendar.ID != source.Member.Calendar.ID || !source.Period.Overlaps(member.span) || slices.Contains(member.basis.Calendar.ExcludedElements, item.ID) {
				continue
			}
			if source.Allowance != nil && !member.allows(item.SourceComponent) {
				continue
			}
			basis := f.Period{From: max(member.span.From, source.From), Until: min(member.span.Until, source.Until)}
			instance := adoptedInstance(source.Award)
			for _, span := range application.OrdinaryWindows(instance, basis) {
				line, err := c.adoptionSlice(source, span)
				if err != nil {
					return nil, err
				}
				exact, ok := new(big.Rat).SetString(line.Exact)
				share, valid := new(big.Rat).SetString(line.Member.Percent)
				if !ok || !valid || share.Sign() <= 0 {
					return nil, conflict("已采用的工资原额或归组份额不可用")
				}
				baseValue := new(big.Rat).Mul(exact, big.NewRat(100, 1))
				baseValue.Quo(baseValue, share)
				full, err := adoptedFullAmount(line)
				if err != nil {
					return nil, err
				}
				trace := calculationTrace(window.program, item, instance, d.CalculationBasis{FullAmount: full}, exact)
				trace.ProgramRevision = member.calculationRevision
				line.Calculation, line.ResultItem, line.ResultName = &trace, item.Code, item.Name
				values = append(values, configuredEarning{line: line, amount: baseValue, fullAmount: full, proration: "CALENDAR"})
			}
		}
	}
	return values, nil
}

func adoptedFullAmount(line p.Line) (*big.Rat, error) {
	if line.Frequency == "DAY" && line.Time != nil {
		return d.Daily(line.Amount, line.Time.Days)
	}
	denominator := line.Member.Calendar.Denominator
	return d.Portion(line.Amount, line.Mapping.Factor, denominator, denominator)
}

func (c *configuredTrial) adoptionSlice(line p.Line, span f.Period) (p.Line, error) {
	if line.Period == span {
		return line, nil
	}
	if line.Member == nil {
		return line, conflict("工资来源缺少原成员日历")
	}
	calendar := line.Member.Calendar
	days := coveredDays(calendar.Days, span)
	var exact *big.Rat
	var err error
	if line.Frequency == "DAY" && line.Time != nil {
		original, err := c.store.worktimeOrigin(c.ctx, c.trial.Assignment, c.trial.Month, line.Time.Kind, line.Time.Revision)
		if err != nil {
			return line, err
		}
		days, err = attendanceDays(&original, span, line.Period)
		if err != nil {
			message, accessErr := c.store.timeIssue(c.ctx, c.unit, c.trial.Assignment, c.trial.Month, line.Time.Kind, line.Time.Revision, err.Error())
			if accessErr != nil {
				return line, accessErr
			}
			return line, conflict(message)
		}
		exact, err = d.Daily(line.Amount, days)
		if err != nil {
			return line, err
		}
	} else {
		exact, err = d.Portion(line.Amount, line.Mapping.Factor, days, calendar.Denominator)
		if err != nil {
			return line, err
		}
	}
	share, valid := new(big.Rat).SetString(line.Member.Percent)
	if !valid {
		return line, conflict("工资原采用的归组份额不可用")
	}
	exact.Mul(exact, share).Quo(exact, big.NewRat(100, 1))
	line.Period, line.Covered, line.Exact, line.DisplayAmount = span, days, exact.RatString(), exact.FloatString(2)
	return line, nil
}

func (s *Store) adoptedOverrideTargets(ctx context.Context, assignment, component, day string) ([]string, error) {
	rows, err := s.Feed.PeriodDeliveries(ctx, dayPeriod(day), assignment)
	if err != nil {
		return nil, err
	}
	var targets []string
	for _, row := range rows {
		quote := row.Delivery.Effective
		if row.Bonus == nil && quote != nil && quote.Component == component && f.ValidID(quote.ID) {
			targets = append(targets, adoptedInstance(quote.ID))
		}
	}
	slices.Sort(targets)
	return slices.Compact(targets), nil
}
