package postgres

import (
	"context"
	"errors"
	"maps"
	"math/big"
	"slices"
	"strings"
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
	record.availableUnit = availableInputUnit(program.Elements[item].Unit)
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
		record.overrideLocations, err = s.overrideLocations(ctx, u, in, member, program.Elements[item], working, correction)
		if err != nil {
			return record, err
		}
		targets := slices.Sorted(maps.Keys(record.overrideLocations))
		chosen := in.OverrideTarget
		if chosen == "" && correction != nil && correction.original.Target == t && program.Elements[item].Method != string(d.AdoptedAmount) {
			if _, ok := record.overrideLocations[correction.original.OverrideTarget]; ok {
				chosen = correction.original.OverrideTarget
			}
		}
		if chosen == "" && (len(targets) == 1 || listing && len(targets) > 0) {
			chosen = targets[0]
		}
		if !slices.Contains(targets, chosen) {
			return record, field("overrideTarget", "请选择该日历上处理列表的普通计算目标")
		}
		record = record.forOverride(chosen)
		if listing {
			record.overrideOptions = targets
		}
	}
	if directive != d.OverrideInput {
		for _, segment := range active {
			span := f.Period{From: max(segment.From, record.window.From), Until: min(segment.Until, record.window.Until)}
			if !span.Valid() {
				continue
			}
			owned, err := s.inputAllocationWindows(ctx, u, t.Assignment, span)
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
	}
	if len(record.scope) == 0 {
		return record, field("calendarId", "一次计薪输入必须对应实际计薪归属")
	}
	// Resolve the instance and its full coverage before retaining any value
	// from a partial projection, just as the draft preview does.
	if correction != nil && !listing {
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
	if record.Value != nil && record.Value.Unit != "" {
		record.unitProgramRevision = program.Revision
	}
	return record, nil
}

// Input resolution happens before the complete set of payers and dates
// can be authorized. Keep the conflict and withhold the underlying group's
// effective date, including when resolving a proposed replacement.
func (s *Store) inputAllocationWindows(ctx context.Context, u *unit, assignment string, span f.Period) ([]memberWindow, error) {
	parts, err := s.allocationWindows(ctx, u, assignment, span)
	var fault *f.Fault
	if errors.As(err, &fault) && fault.Status == 409 {
		return nil, conflict("计薪归属待核，请核对后重试")
	}
	return parts, err
}

func (s *Store) inputCalendarMembers(ctx context.Context, u *unit, assignment, period, group string, span f.Period) ([]memberWindow, error) {
	parts, err := s.inputAllocationWindows(ctx, u, assignment, span)
	if err != nil {
		return nil, err
	}
	parts = slices.DeleteFunc(parts, func(part memberWindow) bool { return part.basis.Group.ID != group })
	return s.membersWithCalendars(ctx, u, period, parts)
}

// Empty or blank legacy units cannot be used on a new command or trial.
// Replay uses the original domain value with the exact recorded unit.
func availableInputUnit(unit string) string {
	if strings.TrimSpace(unit) == "" {
		return ""
	}
	return unit
}

func onceInputValue(input p.OnceInputData, unit string) (*big.Rat, error) {
	value := d.InputValue{}
	if input.Value != nil {
		value = d.InputValue(*input.Value)
	}
	return d.InputDirective(input.Directive).Value(value, availableInputUnit(unit))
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

type overrideSource struct {
	f.Period
	purpose string
}

type overrideLocation struct {
	purpose string
	window  f.Period
	scope   []onceInputAttribution
}

func (record onceInputRecord) forOverride(id string) onceInputRecord {
	if loc, ok := record.overrideLocations[id]; ok {
		record.OverrideTarget = id
		record.window, record.scope = loc.window, loc.scope
	}
	return record
}

func (s *Store) overrideInstance(ctx context.Context, u *unit, t p.OnceInputTarget, parts []memberWindow) (calculationInstance, error) {
	windows, err := s.trialProgramWindows(ctx, u, parts)
	if err != nil {
		return calculationInstance{}, err
	}
	instances, err := calculationInstances(windows)
	if err != nil {
		return calculationInstance{}, err
	}
	for _, instance := range instances {
		if instance.element.ID == t.Element && instance.window.parts[0].basis.Calendar.ID == t.Calendar {
			if _, ok := configuredMemberAt(instance.window.parts, t.BusinessAt); ok {
				return instance, nil
			}
		}
	}
	return calculationInstance{}, field("overrideTarget", "请选择该日历上处理列表的普通计算目标")
}

func instancePeriod(parts []memberWindow) f.Period {
	return f.Period{From: parts[0].span.From, Until: parts[len(parts)-1].span.Until}
}

func (s *Store) overrideLocations(ctx context.Context, u *unit, in p.OnceInputData, member memberWindow, item p.CalculationElement, working f.Period, correction *inputCorrectionSource) (map[string]overrideLocation, error) {
	t := in.Target
	// Bound each target by the processing-list instance of this definition,
	// including any unrelated edits the instance survives. This copy
	// cannot establish membership or authorize any input.
	member.span = working
	rule, err := s.overrideInstance(ctx, u, t, []memberWindow{member})
	if err != nil {
		return nil, err
	}
	working = instancePeriod(rule.window.parts)
	candidates := map[string]overrideSource{"": {Period: working, purpose: "ORDINARY"}}
	if item.Method == string(d.AdoptedAmount) {
		if slices.Contains(member.basis.Calendar.ExcludedElements, t.Element) {
			return nil, field("overrideTarget", "该日历已排除所选工资项目，无法覆盖原额")
		}
		candidates, err = s.adoptedOverrideTargets(ctx, u, t.Assignment, item.SourceComponent, t.BusinessAt)
		if err != nil {
			return nil, err
		}
	}
	locations := make(map[string]overrideLocation)
	var unavailable error
	for id, source := range candidates {
		// Each quote has its own effective dates. Only real membership
		// within the intersection can contribute to the input's scope.
		span := working
		span.From = max(span.From, source.From)
		if source.Until != "" {
			span.Until = min(span.Until, source.Until)
		}
		parts, err := s.inputCalendarMembers(ctx, u, t.Assignment, t.Period, member.basis.Group.ID, span)
		if err != nil {
			if id == "" && correction != nil && inputTargetUnavailable(err) {
				return s.originalOverrideLocation(ctx, u, in, member.basis.Group.ID, span, correction.original, err)
			}
			if id != "" && id != in.OverrideTarget && inputTargetUnavailable(err) {
				unavailable = err
				continue
			}
			return nil, err
		}
		instance, err := s.overrideInstance(ctx, u, t, parts)
		if err != nil {
			return nil, err
		}
		loc := overrideCoverage(instance.window.parts, instancePeriod(instance.window.parts))
		loc.purpose = source.purpose
		if id == "" {
			id = instance.window.instance
			if correction != nil {
				old := correction.original
				// A start-based ID can survive a change of coverage.
				// Never offer the joined dates under the accepted ID.
				kept, ok := instance.window.retainedOverride(old)
				if id == old.OverrideTarget && old.Target.Assignment == t.Assignment &&
					old.Target.Calendar == t.Calendar && old.Target.Period == t.Period && old.window != loc.window {
					if !ok || !old.window.Includes(t.BusinessAt) {
						return nil, conflict("原覆盖期间或归属已变化，请撤行后重新办理")
					}
					loc = kept
				} else if old.Target == t && ok {
					locations[old.OverrideTarget] = kept
				}
			}
		}
		locations[id] = loc
	}
	if len(locations) == 0 && unavailable != nil {
		return nil, unavailable
	}
	return locations, nil
}

// Joining ordinary prices can extend an instance into days with no
// membership. Recheck only the unchanged original target in that case.
// This cannot establish eligibility for an extension or a new input.
func (s *Store) originalOverrideLocation(ctx context.Context, u *unit, in p.OnceInputData, group string, span f.Period, old onceInputRecord, unavailable error) (map[string]overrideLocation, error) {
	if old.Directive != string(d.OverrideInput) || old.Target != in.Target ||
		in.OverrideTarget != "" && in.OverrideTarget != old.OverrideTarget ||
		old.window == span || old.window.From < span.From || old.window.Until > span.Until {
		return nil, unavailable
	}
	t := in.Target
	parts, err := s.inputCalendarMembers(ctx, u, t.Assignment, t.Period, group, old.window)
	if err != nil {
		return nil, err
	}
	actual, err := s.overrideInstance(ctx, u, t, parts)
	if err != nil {
		return nil, err
	}
	kept, ok := actual.window.retainedOverride(old)
	if !ok {
		return nil, unavailable
	}
	return map[string]overrideLocation{old.OverrideTarget: kept}, nil
}

func overrideCoverage(parts []memberWindow, span f.Period) overrideLocation {
	loc := overrideLocation{window: span, purpose: "ORDINARY"}
	for _, part := range parts {
		if !part.span.Overlaps(span) {
			continue
		}
		group := part.basis.Group
		loc.scope = append(loc.scope, onceInputAttribution{
			Period:             f.Period{From: max(part.span.From, span.From), Until: min(part.span.Until, span.Until)},
			PayrollAttribution: a.PayrollAttribution{Payer: group.Employer, Definition: group.Definition, Group: group.ID},
		})
	}
	return loc
}

// An ordinary price correction may join two former instances. A replacement
// still covers exactly the dates and assignments accepted on its own revision.
func (w trialProgramWindow) retainedOverride(old onceInputRecord) (overrideLocation, bool) {
	span := instancePeriod(w.parts)
	if old.Directive != string(d.OverrideInput) || !old.window.Includes(old.Target.BusinessAt) ||
		old.OverrideTarget != w.program.ID+"/"+old.Target.Element+"/"+old.window.From ||
		old.window.From < span.From || old.window.Until > span.Until {
		return overrideLocation{}, false
	}
	kept := overrideCoverage(w.parts, old.window)
	return kept, len(kept.scope) > 0 && slices.Equal(inputCoverage(kept.scope), inputCoverage(old.scope))
}
