package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) resolveOnceInput(ctx context.Context, u *unit, in p.OnceInputData) (record onceInputRecord, err error) {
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
	parts, err := s.memberWindows(ctx, u, t.Assignment, t.Period, working)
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
	value := d.InputValue{}
	if in.Value != nil {
		value = d.InputValue(*in.Value)
	}
	directive := d.InputDirective(in.Directive)
	if _, err = directive.Value(value, program.Elements[item].Unit); err != nil {
		return record, err
	}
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
		if in.OverrideTarget != "" && in.OverrideTarget != program.ID+"/"+t.Element {
			return record, field("overrideTarget", "请选择该日历上处理列表的普通计算目标")
		}
		record.OverrideTarget = program.ID + "/" + t.Element
		record.window = f.Period{From: max(program.From, member.span.From), Until: member.span.Until}
		var end string
		err = u.tx.QueryRow(ctx, `SELECT coalesce(upper(period)::text,'') FROM payroll.calculation_program_period
WHERE instance_id=$1 AND revision=$2`, s.Instance, program.Revision).Scan(&end)
		if err != nil {
			return record, err
		}
		if end != "" {
			record.window.Until = min(end, record.window.Until)
		}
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
	return record, nil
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
