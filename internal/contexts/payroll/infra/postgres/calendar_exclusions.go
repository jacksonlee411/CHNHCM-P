package postgres

import (
	"context"
	"errors"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CalendarExclusionChoices(ctx context.Context, cred f.Credentials, group, month string) (out p.CalendarExclusionChoices, err error) {
	if !f.ValidID(group) {
		return out, field("groupId", "请选择薪资组")
	}
	if _, err = d.MonthDays(month, "CALENDAR"); err != nil {
		return
	}
	err = s.within(ctx, cred, "setup", func(ctx context.Context, u *unit) error {
		ok, e := u.permits(ctx, "calendar", "", group)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
		windows, _, _, e := s.calendarRules(ctx, u, group, month)
		if e != nil {
			return e
		}
		// Unlike payPeriod, the read path must not create a period.
		prev, e := scanCalendar(u.tx.QueryRow(ctx, calendarQuery+`
 WHERE c.instance_id=$1 AND c.group_id=$2 AND p.month=$3::date AND c.run_type='REGULAR'
 ORDER BY r.ordinal DESC LIMIT 1`, s.Instance, group, month+"-01"))
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		out.Expected = prev.Revision
		out.Excluded = append([]string{}, prev.ExcludedElements...)
		out.Items, e = s.calendarExclusionItems(ctx, u, windows)
		return e
	})
	return committedResult(out, err)
}

// A rule's identity and labels require read access to its whole revision.
// The change itself affects only the parts of this group's month.
func (s *Store) calendarExclusionItems(ctx context.Context, u *unit, windows []groupWindow) ([]p.CalendarExclusionChoice, error) {
	members := make([]memberWindow, 0, len(windows))
	for _, w := range windows {
		members = append(members, memberWindow{span: w.span, basis: p.MemberBasis{Group: w.group}})
	}
	programs, err := s.trialProgramWindows(ctx, u, members)
	if err != nil {
		return nil, err
	}
	items := []p.CalendarExclusionChoice{}
	blocked := map[string]bool{}
	for _, w := range programs {
		readable := s.allowCalculationProgram(ctx, u, "read", w.program, nil, nil)
		if readable != nil && !hidden(readable) {
			return nil, readable
		}
		fact := CalculationPolicyFact{Program: w.program}
		for _, part := range w.parts {
			g := part.basis.Group
			fact.Scope = append(fact.Scope, InputPolicyScope{Period: part.span, PayrollAttribution: a.PayrollAttribution{Payer: g.Employer, Definition: g.Definition, Group: g.ID}})
		}
		if readable == nil {
			err = s.requireCalculationPolicy(ctx, u, "maintain", fact, &fact, []string{"calendarExclusions"})
			if err != nil && !hidden(err) {
				return nil, err
			}
		}
		for _, element := range w.program.Elements {
			if readable != nil || err != nil {
				blocked[element.ID] = true
			}
			if readable != nil {
				continue
			}
			for _, part := range w.parts {
				items = append(items, p.CalendarExclusionChoice{ID: element.ID, Code: element.Code, Name: element.Name, Program: w.program.ID, Revision: w.program.Revision, From: part.span.From, Until: part.span.Until})
			}
		}
	}
	for i := range items {
		items[i].Editable = !blocked[items[i].ID]
	}
	return items, nil
}

func (s *Store) checkCalendarExclusions(ctx context.Context, u *unit, windows []groupWindow, old, next []string) error {
	if slices.Equal(old, next) {
		return nil
	}
	items, err := s.calendarExclusionItems(ctx, u, windows)
	if err != nil {
		return err
	}
	return validateCalendarChanges(items, old, next)
}

func validateCalendarChanges(items []p.CalendarExclusionChoice, old, next []string) error {
	editable := map[string]bool{}
	for _, item := range items {
		editable[item.ID] = item.Editable
	}
	// An old exclusion can outlive the group's original definition. A valid
	// change to another item must never authorize dropping it.
	for _, id := range old {
		if !slices.Contains(next, id) && !editable[id] {
			return forbidden()
		}
	}
	for _, id := range next {
		if slices.Contains(old, id) {
			continue
		}
		allowed, visible := editable[id]
		if !visible {
			return field("excludedElements", "请选择本期处理列表的工资项目")
		}
		if !allowed {
			return forbidden()
		}
	}
	return nil
}
