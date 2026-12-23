package postgres

import (
	"cmp"
	"context"
	"math/big"
	"slices"
	"time"

	comp "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type adoptedSourceRule struct {
	span        f.Period
	ordinary    bool
	application d.InputApplication
}

type adoptedSourceScope struct {
	calendar, component string
}

func (s *Store) adoptedSourceRules(ctx context.Context, u *unit, assignment string, calendar p.PayPeriod, members []memberWindow) (map[adoptedSourceScope][]adoptedSourceRule, error) {
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil || len(windows) == 0 {
		return nil, err
	}
	instances, err := calculationInstances(windows)
	if err != nil || !slices.ContainsFunc(instances, func(v calculationInstance) bool { return v.rule.Method == d.AdoptedAmount }) {
		return nil, err
	}
	month, err := time.Parse("2006-01", calendar.Month)
	if err != nil {
		return nil, err
	}
	inputs, err := s.currentOnceInputs(ctx, u, assignment, calendar.ID)
	if err != nil {
		return nil, err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, assignment: assignment, period: monthPeriod(calendar.Month), inputs: inputs}
	out := make(map[adoptedSourceScope][]adoptedSourceRule)
	for _, instance := range instances {
		if instance.rule.Method != d.AdoptedAmount {
			continue
		}
		element, window := instance.element, instance.window
		_, application, err := work.applicableInputs(window, element)
		if err != nil {
			return nil, err
		}
		for _, member := range window.parts {
			key := adoptedSourceScope{calendar: member.basis.Calendar.ID, component: element.SourceComponent}
			out[key] = append(out[key], adoptedSourceRule{span: member.span, application: application,
				ordinary: instance.rule.AppliesIn(int(month.Month())) && !slices.Contains(member.basis.Calendar.ExcludedElements, element.ID)})
		}
	}
	return out, nil
}

func ordinarySourcePeriods(input comp.PeriodDelivery, members []memberWindow, rules map[adoptedSourceScope][]adoptedSourceRule) []f.Period {
	quote := input.Delivery.Effective
	var out []f.Period
	for _, member := range members {
		span := f.Period{From: max(input.Period.From, member.span.From), Until: member.span.Until}
		if input.Period.Until != "" {
			span.Until = min(span.Until, input.Period.Until)
		}
		if !span.Valid() || input.Delivery.Purpose == comp.AllowancePurpose && !member.allows(quote.Component) {
			continue
		}
		branches := rules[adoptedSourceScope{calendar: member.basis.Calendar.ID, component: quote.Component}]
		var cuts []string
		for _, branch := range branches {
			cuts = append(cuts, branch.span.From, branch.span.Until)
		}
		for _, part := range span.Split(cuts) {
			index := slices.IndexFunc(branches, func(branch adoptedSourceRule) bool { return branch.span.Includes(part.From) })
			if index < 0 {
				out = append(out, part)
			} else if branch := branches[index]; branch.ordinary {
				out = append(out, branch.application.OrdinaryWindows(adoptedInstance(quote.ID), part)...)
			}
		}
	}
	// A single period can appear for parallel calendars with the same paid dates.
	slices.SortFunc(out, func(a, b f.Period) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.Until, b.Until))
	})
	return slices.Compact(out)
}

func usesAdoptedComponent(line p.Line, element p.CalculationElement, members []memberWindow) bool {
	return element.Method == string(d.AdoptedAmount) && line.Component == element.SourceComponent &&
		line.Member != nil && line.Bonus == nil && !isAbsenceDeduction(line) && slices.ContainsFunc(members, func(member memberWindow) bool {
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
				label := window.elementLabel(member, item)
				line.Calculation, line.ResultItem, line.ResultName = &trace, label.Code, label.Name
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
	if !c.checkingBasis && line.Period == span && (line.Frequency != "DAY" || line.Time != nil) {
		return line, nil
	}
	if line.Member == nil {
		return line, conflict("工资来源缺少原成员日历")
	}
	calendar := line.Member.Calendar
	days := coveredDays(calendar.Days, span)
	var exact *big.Rat
	var err error
	if line.Frequency == "DAY" {
		original, err := c.requireAttendance()
		if err != nil {
			return line, err
		}
		var issue string
		days, issue = attendanceDays(original, span, c.period)
		if issue != "" {
			message, accessErr := c.store.timeIssue(c.ctx, c.unit, c.trial.Assignment, c.trial.Month, original.Kind, original.Revision, issue)
			if accessErr != nil {
				return line, accessErr
			}
			return line, conflict(message)
		}
		exact, err = d.Daily(line.Amount, days)
		if err != nil {
			return line, err
		}
		line.Time, err = c.timeBasis(original)
		if err != nil {
			return line, err
		}
		c.trial.AttendanceRevision = original.Revision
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

// A source contributes only on the parts left after calendar, eligibility,
// stop and override. Both plan checks and the workbench use this scope.
func ordinaryAdoptionPeriods(row comp.PeriodDelivery, window trialProgramWindow, item p.CalculationElement, application d.InputApplication) []f.Period {
	var spans []f.Period
	for _, m := range window.parts {
		if slices.Contains(m.basis.Calendar.ExcludedElements, item.ID) || row.Delivery.Purpose == comp.AllowancePurpose && !m.allows(item.SourceComponent) {
			continue
		}
		span := f.Period{From: max(m.span.From, row.Period.From), Until: m.span.Until}
		if row.Period.Until != "" {
			span.Until = min(span.Until, row.Period.Until)
		}
		if span.Valid() {
			spans = append(spans, application.OrdinaryWindows(adoptedInstance(row.Delivery.Effective.ID), span)...)
		}
	}
	return spans
}

// A later plan may introduce the same component ID. Check only quotes
// needed by a real ordinary or override window. Unrelated or wholly
// excluded pay must not be blocked by a catalog ambiguity.
func (c *configuredTrial) checkAdoptedSources(window trialProgramWindow, item p.CalculationElement, application d.InputApplication) error {
	month, err := time.Parse(time.DateOnly, c.period.From)
	if err != nil {
		return err
	}
	regular := len(item.Months) == 0 || slices.Contains(item.Months, int(month.Month()))
	sources, err := c.calculationSources(item.SourceComponent)
	if err != nil {
		return err
	}
	var plan string
	for _, row := range sources {
		q := row.Delivery.Effective
		target := adoptedInstance(q.ID)
		needed := slices.ContainsFunc(application.Applied, func(input d.InputOccurrence) bool {
			return input.Directive == d.OverrideInput && input.OverrideTarget == target && row.Period.Includes(input.BusinessAt)
		})
		if !needed && regular {
			needed = len(ordinaryAdoptionPeriods(row, window, item, application)) > 0
		}
		if !needed {
			continue
		}
		if plan == "" {
			plan, err = c.store.Feed.ComponentPlan(c.ctx, c.unit.enterprise, item.SourceComponent)
			if err != nil {
				return err
			}
		}
		if plan == "" || q.Plan != plan {
			return conflict("工资项目的原额所属制度不明确，请核对来源组成项")
		}
	}
	return nil
}

// A missing FOLLOW standard retains the old quote ID for audit. Only
// an actual quoted amount (including an explicit zero) can be replaced.
func hasAdoptedAmount(row comp.PeriodDelivery, day string) bool {
	return row.Period.Includes(day) && quotedAmountAvailable(row)
}

func quotedAmountAvailable(row comp.PeriodDelivery) bool {
	q := row.Delivery.Effective
	return row.Bonus == nil && row.Issue == "" &&
		(row.Delivery.Purpose == comp.BasePayPurpose || row.Delivery.Purpose == comp.AllowancePurpose) &&
		q != nil && f.ValidID(q.ID) && q.Amount != ""
}

func (s *Store) adoptedOverrideTargets(ctx context.Context, u *unit, assignment, component, day string) (map[string]overrideSource, error) {
	rows, err := s.Feed.PeriodDeliveries(ctx, dayPeriod(day), comp.DeliverySelection{Assignment: assignment})
	if err != nil {
		return nil, err
	}
	targets := make(map[string]overrideSource)
	plan, err := s.Feed.ComponentPlan(ctx, u.enterprise, component)
	if err != nil || plan == "" {
		return nil, err
	}
	for _, row := range rows {
		quote := row.Delivery.Effective
		if hasAdoptedAmount(row, day) && quote.Component == component && quote.Plan == plan {
			targets[adoptedInstance(quote.ID)] = overrideSource{Period: row.Period, purpose: row.Delivery.Purpose}
		}
	}
	return targets, nil
}

// The same allowance ID can have multiple effective periods. Preserve
// the accepted scope and use only the part still covered by the quote
// effective on this input's business date.
func currentAdoptedOverride(sources []comp.PeriodDelivery, target, day string, accepted f.Period) (f.Period, *comp.Delivery) {
	for _, source := range sources {
		if !hasAdoptedAmount(source, day) || adoptedInstance(source.Delivery.Effective.ID) != target {
			continue
		}
		accepted.From = max(accepted.From, source.Period.From)
		if source.Period.Until != "" {
			accepted.Until = min(accepted.Until, source.Period.Until)
		}
		return accepted, &source.Delivery
	}
	return accepted, nil
}
