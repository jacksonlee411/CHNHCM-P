package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Read just the dated ownership, before examining calendars or monetary inputs.
// Every live interval must have a continuous membership and a full allocation.
func (s *Store) attributions(ctx context.Context, u *unit, id string, span f.Period) ([]a.PayrollAttribution, error) {
	if u.bonusAssignments == nil {
		return s.readAttributions(ctx, u, id, span)
	}
	key := choiceGroupKey{id, span}
	if facts, ok := u.bonusAssignments[key]; ok {
		return facts, nil
	}
	facts, err := s.readAttributions(ctx, u, id, span)
	if err == nil {
		u.bonusAssignments[key] = facts
	}
	return facts, err
}

func (s *Store) readAttributions(ctx context.Context, u *unit, id string, span f.Period) ([]a.PayrollAttribution, error) {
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
			if s.missingAllocation(err) {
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

func (s *Store) missingAllocation(err error) bool {
	if _, forecast := s.Assignments.(*forecastAssignments); forecast {
		return localCode(err) == "M10_CONFLICT"
	}
	var fault *f.Fault
	return errors.As(err, &fault) && fault.Status == 409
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
		for i, share := range m.m.Shares {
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
					return nil, conflict(from + " 起缺少有效薪资组或工资定义")
				}
				if share.Employer != g.group.Employer {
					return nil, conflict(from + " 起支付主体已变化，请复核计薪归属")
				}
				from = g.span.Until
				out = append(out, memberWindow{sharePosition: i + 1, shareLegal: share.Legal, override: share.Eligibility, span: g.span, basis: p.MemberBasis{Membership: m.m.Revision, Reason: m.m.Basis, AssignmentSource: m.m.Source, Group: g.group, Percent: share.Percent, Legal: share.Legal}})
			}
			if from != m.span.Until {
				return nil, conflict(from + " 起缺少有效薪资组")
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

// Only a successful trial can transfer the relation locks taken by this
// exact, non-locking projection. No person's membership is cached.
type choiceShareReader struct {
	parent   pgx.Tx
	retained bool
}

const choiceRevisionSQL = `SELECT o.revision::text,$3::date::text,$4::date::text,greatest(o.shares_count,0),
 coalesce(a.position1,0),coalesce(a.group_id::text,''),coalesce(a.employer_id::text,''),coalesce(a.percent::text,'')
 FROM payroll.membership_original o LEFT JOIN payroll.membership_share a USING(instance_id,revision)
 WHERE o.instance_id=$1 AND o.revision=$2 ORDER BY a.position1`

type choiceProjection struct {
	key     choiceGroupKey
	windows []membershipWindow
	err     error
}

// The first authorized lookup on this assignment can send the sole
// revision read immediately after the job. Keep its outcome private until
// ActivePayPeriods has checked every intervening change to the job.
func (s *Store) followChoiceJob(u *unit, assignment string, span f.Period) {
	if u.choiceShares == nil || u.choiceShares.retained || len(u.choiceGroups) == 0 {
		return
	}
	tx, ok := u.tx.(interface {
		OnRosterJob(func(*pgx.Batch, string, string, string))
	})
	if !ok {
		return
	}
	tx.OnRosterJob(func(batch *pgx.Batch, id, day, until string) {
		if id != assignment || day != span.From || until != "" && until < span.Until {
			return
		}
		result := &choiceProjection{key: choiceGroupKey{id, span}}
		args := []any{s.Instance, u.choiceRevision, span.From, span.Until}
		if result.queue(u, u.tx, batch, choiceRevisionSQL, args) {
			u.choiceRead = result
		}
	})
}

func (v *choiceProjection) queue(u *unit, tx pgx.Tx, b *pgx.Batch, statement string, args []any) bool {
	g, ok := u.guard.(interface{ QueueRosterValidation(*pgx.Batch, pgx.Tx) bool })
	if !ok {
		return false
	}
	var tail pgx.Batch
	tail.Queue(statement, args...).Query(func(rows pgx.Rows) error {
		v.windows, v.err = readChoiceMemberships(rows)
		if v.key == (choiceGroupKey{}) {
			return v.err
		}
		return rows.Err()
	})
	if !g.QueueRosterValidation(&tail, tx) {
		return false
	}
	b.QueuedQueries = append(b.QueuedQueries, tail.QueuedQueries...)
	return true
}

// The initial census has already checked the latest revisions. Fetch
// shares only when the ordinary employment check has passed. Selecting
// people does not consume calendars, payment histories or monetary lines.
func (s *Store) choiceMembershipWindows(ctx context.Context, u *unit, id string, span f.Period) ([]membershipWindow, error) {
	tx := u.tx
	if r := u.choiceShares; r != nil {
		if trial, ok := tx.(interface {
			IsSavepointOf(pgx.Tx) bool
			OnRelease(func())
		}); ok && trial.IsSavepointOf(r.parent) {
			if r.retained {
				// Payroll configuration is held by the parent throughout. This
				// SELECT cannot obtain new row locks or change a business fact.
				tx = r.parent
			} else {
				trial.OnRelease(func() { r.retained = true })
			}
		}
	}
	if result := u.choiceRead; result != nil {
		u.choiceRead = nil
		if result.key != (choiceGroupKey{id, span}) {
			return nil, missing()
		}
		return result.windows, result.err
	}
	statement := `SELECT m.revision::text,lower(m.period * daterange($3::date,$4::date,'[)'))::text,
 upper(m.period * daterange($3::date,$4::date,'[)'))::text,greatest(o.shares_count,0),
 coalesce(a.position1,0),coalesce(a.group_id::text,''),coalesce(a.employer_id::text,''),coalesce(a.percent::text,'')
 FROM payroll.membership_period m JOIN payroll.membership_original o USING(instance_id,revision)
 LEFT JOIN payroll.membership_share a USING(instance_id,revision)
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.purpose='REGULAR' AND m.period && daterange($3::date,$4::date,'[)')
 ORDER BY lower(m.period),a.position1`
	args := []any{s.Instance, id, span.From, span.Until}
	// openingShares checked that this sole post belongs to the candidate
	// and that the period is within the month covered by this revision.
	if u.choiceRevision != "" {
		statement = choiceRevisionSQL
		args[1] = u.choiceRevision
	}
	// Only use the parent after a previous successful trial has retained
	// this exact projection's table locks. Read no other assignments here.
	// Inside a new savepoint, pair only the single-revision read.
	// Skip the first lookup that must still load a group. Any later group
	// lookup invalidates the observation, even inside this savepoint.
	if tx != u.tx || (u.choiceRevision != "" && len(u.choiceGroups) > 0) {
		var batch pgx.Batch
		var result choiceProjection
		if result.queue(u, tx, &batch, statement, args) {
			if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
				return nil, err
			}
			return result.windows, result.err
		}
	}
	rows, err := tx.Query(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readChoiceMemberships(rows)
}

func readChoiceMemberships(rows pgx.Rows) ([]membershipWindow, error) {
	var err error
	var windows []membershipWindow
	left := 0
	for rows.Next() {
		var w membershipWindow
		var share p.AssignedShare
		var count, pos int
		if err = rows.Scan(&w.m.Revision, &w.span.From, &w.span.Until, &count, &pos, &share.Group, &share.Employer, &share.Percent); err != nil {
			return nil, err
		}
		// The original projection decodes absent, null and empty lists
		// as zero shares. Preserve their place in allocationWindows so
		// that earlier gaps and invalid shares still take precedence.
		if pos == 0 && count == 0 && left == 0 {
			windows = append(windows, w)
			continue
		}
		if pos == 1 {
			if left != 0 || count <= 0 {
				return nil, missing()
			}
			windows = append(windows, w)
			left = count
		}
		if left < 1 || len(windows) == 0 {
			return nil, missing()
		}
		current := &windows[len(windows)-1]
		if current.m.Revision != w.m.Revision || current.span != w.span || pos != len(current.m.Shares)+1 || pos+left-1 != count {
			return nil, missing()
		}
		current.m.Shares = append(current.m.Shares, share)
		left--
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if left != 0 {
		return nil, missing()
	}
	return windows, nil
}

func (s *Store) membershipWindows(ctx context.Context, u *unit, id string, span f.Period) ([]membershipWindow, error) {
	if terms, ok := u.segment.terms(id, span); ok {
		return terms, nil
	}
	if u.choiceGroups != nil && span.Until != "" {
		return s.choiceMembershipWindows(ctx, u, id, span)
	}
	desk := lockedDeskPeriods(ctx, u)
	key := choiceGroupKey{id, span}
	if desk != nil {
		if saved, ok := desk.memberships[key]; ok {
			return saved, nil
		}
	}
	rows, e := u.tx.Query(ctx, `SELECT payroll.membership_original_value(instance_id,revision),lower(period * daterange($3::date,nullif($4,'')::date,'[)'))::text,coalesce(upper(period * daterange($3::date,nullif($4,'')::date,'[)'))::text,'')
 FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND purpose='REGULAR' AND period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	windows, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v membershipWindow, err error) {
		err = r.Scan(&v.m, &v.span.From, &v.span.Until)
		return
	})
	if err == nil && desk != nil && len(windows) > 0 {
		desk.memberships[key] = windows
	}
	return windows, err
}

type choiceGroupKey struct {
	id   string
	span f.Period
}

func (s *Store) groupWindows(ctx context.Context, u *unit, id string, span f.Period) ([]groupWindow, error) {
	key := choiceGroupKey{id, span}
	groups := u.choiceGroups
	desk := lockedDeskPeriods(ctx, u)
	if desk != nil {
		groups = desk.groups
	}
	if value, ok := groups[key]; ok {
		return value, nil
	}
	rows, e := u.tx.Query(ctx, `SELECT payroll.group_original_value(instance_id,revision),lower(period * daterange($3::date,nullif($4,'')::date,'[)'))::text,coalesce(upper(period * daterange($3::date,nullif($4,'')::date,'[)'))::text,'')
 FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	windows, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v groupWindow, e error) {
		e = r.Scan(&v.group, &v.span.From, &v.span.Until)
		return
	})
	if err == nil && groups != nil && (desk == nil || len(windows) > 0) {
		groups[key] = windows
	}
	return windows, err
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
			return false, rightsFailure(e)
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
		return false, rightsFailure(err)
	}
	facts, err := s.attributions(ctx, u, id, span)
	if err != nil {
		return false, err
	}
	return u.permitsAttributions(ctx, action, id, facts)
}

func (s *Store) legacyTrialSegments(ctx context.Context, u *unit, v p.Settlement, t p.Trial) ([]p.AttributionSegment, bool, error) {
	month := monthPeriod(t.Month)
	if full := reconstructLegacySegments(t.Lines, month); len(full) > 0 {
		return full, true, nil
	}
	source, hasRegular, err := s.regularTrialOrigin(ctx, u, v, t)
	if err != nil || !f.ValidID(source) {
		pureBonus := !hasRegular && len(t.Lines) > 0 && !slices.ContainsFunc(t.Lines, func(l p.Line) bool { return l.Bonus == nil })
		return nil, pureBonus, err
	}
	active, err := s.Assignments.OriginalPayPeriods(ctx, t.Assignment, source, month)
	if err != nil {
		return nil, false, err
	}
	var out []p.AttributionSegment
	for _, window := range active {
		parts := reconstructLegacySegments(t.Lines, window)
		if len(parts) == 0 {
			return nil, false, nil
		}
		out = append(out, parts...)
	}
	return out, len(out) > 0, nil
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
	return s.originalGroupPermit(ctx, u, action, p.Settlement{}, t)
}

func (u *unit) permitsOriginalFacts(ctx context.Context, action string, t p.Trial, segments []p.AttributionSegment) (bool, error) {
	return u.permitsAttributions(ctx, action, t.Assignment, originalAttributions(t, segments))
}
func originalAttributions(t p.Trial, segments []p.AttributionSegment) []a.PayrollAttribution {
	var facts []a.PayrollAttribution
	for _, part := range segments {
		facts = append(facts, a.PayrollAttribution{Payer: part.Payer, Definition: part.Definition, Group: part.Group})
	}
	// Previously sealed bonus supplements can have complete regular segments
	// but omit the group of a separately paid bonus.
	for _, line := range t.Lines {
		if line.Member == nil {
			return nil
		}
		g := line.Member.Group
		facts = append(facts, a.PayrollAttribution{Payer: g.Employer, Definition: g.Definition, Group: g.ID})
	}
	return facts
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
