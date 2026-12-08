package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Read just the dated ownership, before examining calendars or monetary inputs.
// Every live interval must have a continuous membership and a full allocation.
func (s *Store) attributions(ctx context.Context, u *unit, id string, span f.Period) ([]a.PayrollAttribution, error) {
	term, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, u.today, u.today, false)
	if err != nil {
		return nil, err
	}
	span.From = max(span.From, term.From)
	if term.Until != "" {
		span.Until = min(span.Until, term.Until)
	}
	if term.Cancelled || !span.Valid() {
		return nil, nil
	}
	windows, err := s.activeWindows(ctx, u, id, span)
	if err != nil {
		return nil, err
	}
	var out []a.PayrollAttribution
	for _, w := range windows {
		parts, err := s.allocationWindows(ctx, u, id, w)
		if err != nil {
			var fault *f.Fault
			if errors.As(err, &fault) && fault.Status == 409 {
				return nil, nil
			}
			return nil, err
		}
		for _, part := range parts {
			group := part.basis.Group
			out = append(out, a.PayrollAttribution{Payer: group.Employer, Definition: group.Definition, Group: group.ID})
		}
	}
	return out, nil
}

// Both scope checks and salary calculation use every share of every active day.
// Calendar and monetary facts are only resolved after the scope is established.
func (s *Store) allocationWindows(ctx context.Context, u *unit, id string, span f.Period) ([]memberWindow, error) {
	members, err := s.membershipWindows(ctx, u, id, span)
	if err != nil {
		return nil, err
	}
	var out []memberWindow
	next := span.From
	for _, m := range members {
		if next != m.span.From {
			return nil, conflict(next + " 起缺少任职计薪归属")
		}
		next = m.span.Until
		sum := new(big.Rat)
		for _, share := range m.m.Shares {
			percent, ok := new(big.Rat).SetString(share.Percent)
			if !ok || percent.Sign() <= 0 {
				return nil, conflict("归组比例无效")
			}
			sum.Add(sum, percent)
			groups, err := s.groupWindows(ctx, u, share.Group, m.span)
			if err != nil {
				return nil, err
			}
			from := m.span.From
			for _, g := range groups {
				if from != g.span.From || g.group.Definition == "" {
					return nil, conflict(from + " 起缺少有效工资组或工资定义")
				}
				if share.Employer != g.group.Employer {
					return nil, conflict(from + " 起支付主体已变化，请复核计薪归属")
				}
				from = g.span.Until
				out = append(out, memberWindow{g.span, p.MemberBasis{Membership: m.m.Revision, Reason: m.m.Basis, AssignmentSource: m.m.Source, Group: g.group, Percent: share.Percent, Legal: share.Legal}})
			}
			if from != m.span.Until {
				return nil, conflict(from + " 起缺少有效工资组")
			}
		}
		if sum.Cmp(big.NewRat(100, 1)) != 0 {
			return nil, conflict(m.span.From + " 起本任职分配未达 100%")
		}
	}
	if next != span.Until {
		return nil, conflict(next + " 起缺少任职计薪归属")
	}
	return out, nil
}

type membershipWindow struct {
	m    p.Membership
	span f.Period
}

func (s *Store) membershipWindows(ctx context.Context, u *unit, id string, span f.Period) ([]membershipWindow, error) {
	rows, e := u.tx.Query(ctx, `SELECT payroll.membership_original_value(instance_id,revision),lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND purpose='REGULAR' AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v membershipWindow, err error) {
		err = r.Scan(&v.m, &v.span.From, &v.span.Until)
		return
	})
}
func (s *Store) groupWindows(ctx context.Context, u *unit, id string, span f.Period) ([]groupWindow, error) {
	rows, e := u.tx.Query(ctx, `SELECT payroll.group_original_value(instance_id,revision),lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v groupWindow, e error) {
		e = r.Scan(&v.group, &v.span.From, &v.span.Until)
		return
	})
}

func (u *unit) permitsAttributions(ctx context.Context, action, id string, facts []a.PayrollAttribution) (bool, error) {
	if len(facts) == 0 {
		return false, nil
	}
	seen := make(map[a.PayrollAttribution]bool)
	for _, fact := range facts {
		if fact.Payer == "" || fact.Definition == "" || fact.Group == "" {
			return false, nil
		}
		if seen[fact] {
			continue
		}
		seen[fact] = true
		d, e := u.guard.Decide(ctx, a.Intent{Kind: "payroll-target", EnterpriseID: u.enterprise, Action: "payroll." + action, PayrollAssignment: id, Attribution: &fact})
		if e != nil || !d.Allowed || action != "run" && !slices.Contains(d.ReadFields, "amount") {
			return false, e
		}
	}
	return true, nil
}
func (s *Store) periodPermit(ctx context.Context, u *unit, action, id string, span f.Period) (bool, error) {
	ok, err := u.permits(ctx, action, id, "")
	if err != nil || ok {
		return ok, err
	}
	entry, err := u.guard.Decide(ctx, a.Intent{Kind: "payroll-attribution-entry", EnterpriseID: u.enterprise, Action: "payroll." + action})
	if err != nil || !entry.Allowed {
		return false, err
	}
	facts, err := s.attributions(ctx, u, id, span)
	if err != nil {
		return false, err
	}
	return u.permitsAttributions(ctx, action, id, facts)
}

func (s *Store) legacyTrialSegments(ctx context.Context, t p.Trial) ([]p.AttributionSegment, error) {
	month := monthPeriod(t.Month)
	active := []f.Period{month}
	// A historical bonus supplement could replace the regular assignment
	// source with the bonus day's source. It cannot narrow the regular term.
	if f.ValidID(t.AssignmentSource) && !slices.ContainsFunc(t.Lines, func(l p.Line) bool { return l.Bonus != nil }) {
		var err error
		active, err = s.Assignments.OriginalPayPeriods(ctx, t.Assignment, t.AssignmentSource, month)
		if err != nil {
			return nil, err
		}
	}
	var out []p.AttributionSegment
	for _, window := range active {
		parts := reconstructLegacySegments(t.Lines, window)
		if len(parts) == 0 {
			return nil, nil
		}
		out = append(out, parts...)
	}
	return out, nil
}

// reconstructLegacySegments uses only immutable monetary line evidence. A missing
// day cannot be assumed inactive, and two earnings for one share count only once.
func reconstructLegacySegments(lines []p.Line, window f.Period) []p.AttributionSegment {
	var parts []p.AttributionSegment
	for _, line := range lines {
		if line.Bonus == nil && line.Period.Overlaps(window) {
			if line.Member == nil {
				return nil
			}
			parts = append(parts, memberSegment(line.Period, line.Member))
		}
	}
	return completeOriginalShares(parts, window)
}

func completeOriginalShares(parts []p.AttributionSegment, window f.Period) []p.AttributionSegment {
	var cuts []string
	for _, part := range parts {
		if !part.Period.Valid() || part.Until == "" {
			return nil
		}
		cuts = append(cuts, part.From, part.Until)
	}
	var segments []p.AttributionSegment
	for _, span := range window.Split(cuts) {
		shares := make(map[string]p.AttributionSegment)
		var membership string
		total := new(big.Rat)
		for _, part := range parts {
			if !part.Period.Includes(span.From) {
				continue
			}
			if part.Membership == "" || membership != "" && membership != part.Membership {
				return nil
			}
			membership = part.Membership
			part.Period = span
			if part.Payer == "" || part.Definition == "" || part.Group == "" || part.GroupRevision == "" || part.DefinitionRevision == "" {
				return nil
			}
			if prior, ok := shares[part.Group]; ok {
				if prior != part {
					return nil
				}
				continue
			}
			share, ok := new(big.Rat).SetString(part.Percent)
			if !ok || share.Sign() <= 0 {
				return nil
			}
			total.Add(total, share)
			shares[part.Group] = part
			segments = append(segments, part)
		}
		if total.Cmp(big.NewRat(100, 1)) != 0 {
			return nil
		}
	}
	return segments
}

func memberSegment(span f.Period, m *p.MemberBasis) p.AttributionSegment {
	// Early group-based trials pinned the definition on the group itself.
	revision := m.Group.DefinitionRevision
	if m.Processing != nil {
		revision = m.Processing.Revision
	}
	return p.AttributionSegment{Period: span, Payer: m.Group.Employer, Definition: m.Group.Definition,
		Group: m.Group.ID, Membership: m.Membership, GroupRevision: m.Group.Revision,
		DefinitionRevision: revision, CalendarRevision: m.Calendar.Revision, Percent: m.Percent}
}

func (s *Store) originalPermit(ctx context.Context, u *unit, action string, t p.Trial) (bool, error) {
	ok, err := u.permits(ctx, action, t.Assignment, "")
	if err != nil || ok {
		return ok, err
	}
	return s.originalAttributionPermit(ctx, u, action, t)
}

func (s *Store) originalAttributionPermit(ctx context.Context, u *unit, action string, t p.Trial) (bool, error) {
	segments := t.Attributions
	if len(segments) == 0 {
		var err error
		segments, err = s.legacyTrialSegments(ctx, t)
		if err != nil {
			return false, err
		}
		if len(segments) == 0 {
			return false, nil
		}
	}
	return u.permitsOriginalFacts(ctx, action, t, segments)
}

func (u *unit) permitsOriginalFacts(ctx context.Context, action string, t p.Trial, segments []p.AttributionSegment) (bool, error) {
	var facts []a.PayrollAttribution
	for _, part := range segments {
		facts = append(facts, a.PayrollAttribution{Payer: part.Payer, Definition: part.Definition, Group: part.Group})
	}
	// Previously sealed bonus supplements can have complete regular segments
	// but omit the group of a separately paid bonus.
	for _, line := range t.Lines {
		if line.Member == nil {
			return false, nil
		}
		g := line.Member.Group
		facts = append(facts, a.PayrollAttribution{Payer: g.Employer, Definition: g.Definition, Group: g.ID})
	}
	return u.permitsAttributions(ctx, action, t.Assignment, facts)
}
func (s *Store) requireOriginal(ctx context.Context, u *unit, t p.Trial, run bool) error {
	ok, e := s.originalPermit(ctx, u, "read", t)
	if e != nil {
		return e
	}
	if !ok {
		return missing()
	}
	if run {
		ok, e = s.originalPermit(ctx, u, "run", t)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

func (s *Store) requirePeriodRun(ctx context.Context, u *unit, id, month string) error {
	for _, action := range []string{"read", "run"} {
		ok, e := s.periodPermit(ctx, u, action, id, monthPeriod(month))
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

// CanReadTimeSource runs in the source request's guarded transaction. An exact
// revision adopted in a payroll original follows that original's attribution.
func (s *Store) CanReadTimeSource(ctx context.Context, guard a.Guard, enterprise, id, month, kind, revision string) (bool, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return false, e
	}
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "payroll/config/"+s.Instance); e != nil {
		return false, e
	}
	u := &unit{guard: guard, tx: tx, subject: guard.Principal().ID, enterprise: enterprise, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}
	if revision != "" {
		rows, e := tx.Query(ctx, `SELECT payroll.trial_original_result(t.instance_id,t.id) FROM payroll.trial t JOIN payroll.trial_original o ON (o.instance_id,o.trial_id)=(t.instance_id,t.id) JOIN payroll.pay_period p ON (p.instance_id,p.id)=(t.instance_id,t.period_id)
 WHERE t.instance_id=$1 AND t.assignment_id=$2 AND p.month=($3||'-01')::date AND CASE $4 WHEN 'absenceRevision' THEN o.absence_revision WHEN 'attendanceRevision' THEN o.attendance_revision END=$5::uuid`, s.Instance, id, month, kind+"Revision", revision)
		if e != nil {
			return false, e
		}
		trials, e := pgx.CollectRows(rows, pgx.RowTo[p.Trial])
		if e != nil {
			return false, e
		}
		for _, t := range trials {
			ok, e := s.originalPermit(ctx, u, "read", t)
			if ok || e != nil {
				return ok, e
			}
		}
		if len(trials) > 0 {
			return false, nil
		}
		current, e := s.Times.Current(ctx, id, month, kind)
		if e != nil || current == nil || current.Revision != revision {
			return false, e
		}
	}
	return s.periodPermit(ctx, u, "read", id, monthPeriod(month))
}
