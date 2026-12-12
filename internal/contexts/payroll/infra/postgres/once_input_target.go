package postgres

import (
	"context"
	"errors"
	"maps"
	"math/big"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) resolveOnceInput(ctx context.Context, u *unit, in p.OnceInputData, listing bool, correction *inputCorrectionSource) (record onceInputRecord, err error) {
	record.OnceInputData = in
	t := in.Target
	if !f.ValidID(t.Assignment) || !f.ValidID(t.Calendar) || !f.ValidID(t.Period) || !f.ValidID(t.Element) || !f.ValidDate(t.BusinessAt) {
		return record, field("target", "请选择实际任职、所属期、已发布日历、项目和业务日")
	}
	calendar, err := scanCalendar(u.tx.QueryRow(ctx, calendarQuery+` WHERE c.instance_id=$1 AND c.id=$2 AND c.period_id=$3
ORDER BY r.ordinal DESC LIMIT 1`, s.Instance, t.Calendar, t.Period))
	if errors.Is(err, pgx.ErrNoRows) || err == nil && calendar.Deleted {
		return record, missing()
	}
	if err != nil {
		return record, err
	}
	period := monthPeriod(calendar.Month)
	if !period.Includes(t.BusinessAt) {
		return record, field("businessAt", "业务日必须在所选工资期内")
	}
	active, err := s.activeWindows(ctx, u, t.Assignment, period)
	if err != nil {
		return record, err
	}
	working, ok := activePeriodAt(active, t.BusinessAt)
	if !ok {
		return record, field("businessAt", "所选业务日没有有效任职")
	}
	parts, err := s.inputCalendarMembers(ctx, u, t.Assignment, t.Period, calendar.Group, dayPeriod(t.BusinessAt))
	if err != nil {
		return record, err
	}
	idx := slices.IndexFunc(parts, func(part memberWindow) bool {
		return part.basis.Calendar.ID == t.Calendar && part.span.Includes(t.BusinessAt)
	})
	if idx < 0 {
		return record, field("calendarId", "所选日历与业务日的实际发薪归属不一致")
	}
	member := parts[idx]
	program, found, err := s.calculationProgramAt(ctx, u, member.basis.Group.Definition, t.BusinessAt)
	if err != nil {
		return record, err
	}
	item := slices.IndexFunc(program.Elements, func(element p.CalculationElement) bool { return element.ID == t.Element })
	if !found || item < 0 {
		return record, field("elementId", "所选工资项目不在当日的实际处理列表中")
	}
	directive := d.InputDirective(in.Directive)
	if directive != d.StopInput && in.StopUntil != "" || directive != d.OverrideInput && in.OverrideTarget != "" {
		return record, field("directive", "请仅填写该计薪指令适用的目标和日期")
	}
	record.CalendarRevision = calendar.Revision
	record.window = dayPeriod(t.BusinessAt)
	switch directive {
	case d.StopInput:
		record.window = period
		if in.StopUntil != "" {
			if !f.ValidDate(in.StopUntil) || in.StopUntil <= t.BusinessAt {
				return record, field("stopUntil", "截止日须晚于业务日")
			}
			record.window = f.Period{From: t.BusinessAt, Until: min(in.StopUntil, period.Until)}
		}
	case d.OverrideInput:
		parts, err := s.inputCalendarMembers(ctx, u, t.Assignment, t.Period, calendar.Group, working)
		if err != nil {
			return record, err
		}
		windows, err := s.trialProgramWindows(ctx, u, parts)
		if err != nil {
			return record, err
		}
		instances, err := calculationInstances(windows)
		if err != nil {
			return record, err
		}
		index := slices.IndexFunc(instances, func(instance calculationInstance) bool {
			if instance.element.ID != t.Element || instance.window.parts[0].basis.Calendar.ID != t.Calendar {
				return false
			}
			_, found := configuredMemberAt(instance.window.parts, t.BusinessAt)
			return found
		})
		if index < 0 {
			return record, field("overrideTarget", "请选择该日历上处理列表的普通计算目标")
		}
		instance := instances[index]
		targets := []string{instance.window.instance}
		if instance.rule.Method == d.AdoptedAmount {
			// A published calendar exclusion cannot be overridden by an
			// input. Do not offer a quote which no longer has this target.
			if slices.Contains(calendar.ExcludedElements, t.Element) {
				return record, field("overrideTarget", "该日历已排除所选工资项目，无法覆盖原额")
			}
			periods, err := s.adoptedOverrideTargets(ctx, u, t.Assignment, instance.element.SourceComponent, t.BusinessAt)
			if err != nil {
				return record, err
			}
			record.overridePeriods = periods
			targets = slices.Sorted(maps.Keys(periods))
		}
		chosen := in.OverrideTarget
		if chosen == "" && (len(targets) == 1 || listing && len(targets) > 0) {
			chosen = targets[0]
		}
		if !slices.Contains(targets, chosen) {
			return record, field("overrideTarget", "请选择该日历上处理列表的普通计算目标")
		}
		record.OverrideTarget = chosen
		if listing {
			record.overrideOptions = targets
		}
		record.window = f.Period{From: instance.window.parts[0].span.From, Until: instance.window.parts[len(instance.window.parts)-1].span.Until}
	}
	if !listing {
		record = record.forOverride(record.OverrideTarget)
	}
	for _, segment := range active {
		span := f.Period{From: max(segment.From, record.window.From), Until: min(segment.Until, record.window.Until)}
		if !span.Valid() {
			continue
		}
		owned, err := s.allocationWindows(ctx, u, t.Assignment, span)
		if err != nil {
			return record, err
		}
		for _, part := range owned {
			group := part.basis.Group
			if group.ID == calendar.Group {
				record.scope = append(record.scope, onceInputAttribution{Period: part.span,
					PayrollAttribution: a.PayrollAttribution{Payer: group.Employer, Definition: group.Definition, Group: group.ID}})
			}
		}
	}
	if len(record.scope) == 0 {
		return record, field("calendarId", "一次计薪输入必须对应实际计薪归属")
	}
	// Resolve the instance and its full coverage before retaining any value
	// from a partial projection, just as the draft preview does.
	if correction != nil {
		record.OnceInputData, err = correction.correctionData(record)
		if err != nil {
			return record, err
		}
	}
	// A read-only search for a correction target may precede the draft.
	if !listing || in.Value != nil || (directive != d.AddInput && directive != d.OverrideInput) {
		if _, err = onceInputValue(record.OnceInputData, program.Elements[item].Unit); err != nil {
			return record, err
		}
	}
	return record, nil
}

func (s *Store) inputCalendarMembers(ctx context.Context, u *unit, assignment, period, group string, span f.Period) ([]memberWindow, error) {
	parts, err := s.allocationWindows(ctx, u, assignment, span)
	if err != nil {
		return nil, err
	}
	parts = slices.DeleteFunc(parts, func(part memberWindow) bool { return part.basis.Group.ID != group })
	return s.membersWithCalendars(ctx, u, period, parts)
}

func onceInputValue(input p.OnceInputData, unit string) (*big.Rat, error) {
	value := d.InputValue{}
	if input.Value != nil {
		value = d.InputValue(*input.Value)
	}
	return d.InputDirective(input.Directive).Value(value, unit)
}

func activePeriodAt(periods []f.Period, day string) (f.Period, bool) {
	if index := slices.IndexFunc(periods, func(period f.Period) bool { return period.Includes(day) }); index >= 0 {
		return periods[index], true
	}
	return f.Period{}, false
}

func dayPeriod(day string) f.Period {
	at, _ := time.Parse(time.DateOnly, day)
	return f.Period{From: day, Until: at.AddDate(0, 0, 1).Format(time.DateOnly)}
}

// Use the effective M09 quote segment containing the input day. A
// preview can have several choices, each with its own actual dates.
func (record onceInputRecord) forOverride(id string) onceInputRecord {
	span, ok := record.overridePeriods[id]
	if !ok {
		return record
	}
	record.OverrideTarget = id
	record.window.From = max(record.window.From, span.From)
	if span.Until != "" {
		record.window.Until = min(record.window.Until, span.Until)
	}
	// A write constructs attributions after the intersection.
	// For a listing, clip the already resolved group spans per choice.
	owned := record.scope
	record.scope = nil
	for _, a := range owned {
		a.From = max(a.From, record.window.From)
		a.Until = min(a.Until, record.window.Until)
		if a.Period.Valid() {
			record.scope = append(record.scope, a)
		}
	}
	return record
}
