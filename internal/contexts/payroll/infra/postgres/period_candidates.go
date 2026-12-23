package postgres

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type periodCandidate struct {
	denied      bool
	person      string
	deliveries  []c.PeriodDelivery
	active      []f.Period
	configured  bool
	blocked     bool
	hasProgram  bool
	benefit     bool
	deduction   bool
	current     bool
	history     bool
	historyOnly bool
}

// One transaction processes one regular wage scope. Do not discover more
// people or take more employment locks after reading protected costs.
type candidateSelection struct {
	// These facts may only be reused by the desk that selected them.
	// Include negative consumption results for checked withdrawals.
	withdrawals           map[string]bool
	byPost                map[string][]c.BonusGrant
	period, month, person string
	posts                 map[string]periodCandidate
	positive              map[string]string
	bonuses               []c.BonusGrant
}

// deskGrants also records a negative lookup. A historical trial can
// outlive its last current item without making that post a contributor.
func (sel *candidateSelection) deskGrants(id string, v *p.Trial) ([]c.BonusGrant, bool) {
	if sel == nil || sel.byPost == nil || sel.month != v.Month || id != v.Assignment || v.Person == "" || sel.person != "" && sel.person != v.Person {
		return nil, false
	}
	if post, found := sel.posts[id]; found && post.person != v.Person {
		return nil, false
	}
	grants := sel.byPost[id]
	for _, g := range grants {
		if g.Person != v.Person || g.Assignment != id {
			return nil, false
		}
	}
	return grants, true
}

func (s *Store) recheckCostAssignments(ctx context.Context, u *unit) error {
	sel := u.selection
	if sel == nil {
		return nil
	}
	return s.checkCostAssignments(ctx, sel)
}

func (s *Store) checkCostAssignments(ctx context.Context, sel *candidateSelection) error {
	locked, err := s.benefitAssignments(ctx, sel.person, sel.month, true)
	if err != nil {
		return err
	}
	if !maps.Equal(locked, sel.positive) {
		return conflict("本期办理范围已变化，请重新读取")
	}
	return nil
}

func addCandidateOwner(posts map[string]periodCandidate, id, person string) error {
	post := posts[id]
	if !f.ValidID(person) || !f.ValidID(id) || post.person != "" && post.person != person {
		return conflict("工资任职归属不一致，请重新核对")
	}
	post.person = person
	posts[id] = post
	return nil
}

func (s *Store) includeTrialOwners(ctx context.Context, u *unit, period, person string, posts map[string]periodCandidate) error {
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT t.assignment_id::text,o.person_id::text
	FROM payroll.trial t JOIN payroll.trial_original o ON (o.instance_id,o.trial_id)=(t.instance_id,t.id)
	WHERE t.instance_id=$1 AND t.period_id=$2 AND ($3='' OR o.person_id=nullif($3,'')::uuid)`, s.Instance, period, person)
	if err != nil {
		return err
	}
	var id, owner string
	_, err = pgx.ForEachRow(rows, []any{&id, &owner}, func() error {
		_, exists := posts[id]
		if err := addCandidateOwner(posts, id, owner); err != nil {
			return err
		}
		post := posts[id]
		post.history = true
		post.historyOnly = !exists
		posts[id] = post
		return nil
	})
	return err
}

// The workbench and wage commands use this set before projecting any results.
// An unreadable contributing post still prevents showing a partial person total.
func (s *Store) periodCandidates(ctx context.Context, u *unit, calendar p.PayPeriod, person string, lockTerms bool, originals ...p.Trial) (map[string]periodCandidate, error) {
	return s.selectPeriodCandidates(ctx, u, calendar, c.DeliverySelection{Person: person}, lockTerms, originals...)
}

func (s *Store) selectPeriodCandidates(ctx context.Context, u *unit, calendar p.PayPeriod, selection c.DeliverySelection, lockTerms bool, originals ...p.Trial) (map[string]periodCandidate, error) {
	if !selection.Valid() || selection.Assignment != "" {
		return nil, conflict("请明确工资人员范围")
	}
	person := selection.Person
	if sel := u.selection; sel != nil {
		if sel.period != calendar.ID || sel.person != person || sel.month != calendar.Month {
			return nil, conflict("本期办理范围已变化，请重新读取")
		}
		return sel.posts, nil
	}
	period := monthPeriod(calendar.Month)
	deliveries, err := s.Feed.PeriodDeliveries(ctx, period, selection)
	if err != nil {
		return nil, err
	}
	var grants []c.BonusGrant
	for _, input := range deliveries {
		if person != "" && input.Delivery.Person != person {
			return nil, conflict("工资任职归属不一致，请重新核对")
		}
		if input.Bonus != nil {
			grants = append(grants, *input.Bonus)
		}
	}
	consumed, err := s.consumedWithdrawals(ctx, u, grants)
	if err != nil {
		return nil, err
	}
	posts := map[string]periodCandidate{}
	for _, input := range deliveries {
		if g := input.Bonus; g != nil && g.Withdrawn && !consumed[g.ID] {
			continue
		}
		id := input.Delivery.Assignment
		if err := addCandidateOwner(posts, id, input.Delivery.Person); err != nil {
			return nil, err
		}
		post := posts[id]
		post.deliveries = append(post.deliveries, input)
		posts[id] = post
	}
	configured, err := s.possibleCalculatedPosts(ctx, u, calendar.ID, person, period)
	if err != nil {
		return nil, err
	}
	for id, person := range configured {
		if err := addCandidateOwner(posts, id, person); err != nil {
			return nil, err
		}
	}
	possibleBenefits, err := s.benefitAssignments(ctx, person, calendar.Month, false)
	if err != nil {
		return nil, err
	}
	for id, person := range possibleBenefits {
		if err := addCandidateOwner(posts, id, person); err != nil {
			return nil, err
		}
	}
	assignments := slices.Sorted(maps.Keys(posts))
	if lockTerms {
		// A correction can drop a previously paid assignment. It still
		// participates in the authorization of the delta, but not in
		// the new wage. Acquire both sets in one order across periods.
		toLock := assignments
		if len(originals) != 0 {
			toLock = slices.Clone(assignments)
			for _, old := range originals {
				toLock = append(toLock, old.Assignment)
			}
		}
		if err := s.lockPayAssignments(ctx, toLock...); err != nil {
			return nil, err
		}
	}
	// M04 position exchanges lock by person. Payroll, time and cost locks
	// have their own assignment ordering, independent of this traversal.
	excludedWindows := make(map[string][]memberWindow)
	byPerson := slices.Clone(assignments)
	slices.SortStableFunc(byPerson, func(a, b string) int { return cmp.Compare(posts[a].person, posts[b].person) })
	for _, id := range byPerson {
		post := posts[id]
		post.active, err = s.activeWindows(ctx, u, id, period)
		if err != nil && u.forecasting {
			// An unreadable old assignment must not turn into a current
			// contributor. Confirm absence from the unfiltered M04 period.
			if !s.forecastAbsence(err) {
				return nil, rightsFailure(err)
			}
			ids, e := s.forecastRoster(ctx, person, calendar.Month)
			if e != nil {
				return nil, e
			}
			if slices.Contains(ids, id) {
				return nil, forbidden()
			}
			err = nil
		}
		// Keep a denied contributor in the scope so no partial combined
		// amount is shown. Missing M04 facts invalidate the whole set.
		if err == st.PayAssignmentDenied {
			post.denied = true
			post.current = true
			posts[id] = post
			continue
		}
		if err == st.PayAssignmentAbsent || err == st.PayAssignmentUnpublished {
			return nil, rightsFailure(err)
		}
		if err != nil {
			return nil, err
		}
		if len(post.active) == 0 {
			delete(posts, id)
			continue
		}
		if _, post.hasProgram = configured[id]; post.hasProgram {
			post.configured, err = s.hasConfiguredInput(ctx, u, id, calendar, post.active)
			if inputTargetUnavailable(err) {
				// Keep the contributor in both the person scope and settlement.
				post.configured, post.blocked = true, true
			} else if err != nil {
				return nil, err
			}
		}
		post.current = post.configured
		if !post.current && len(post.deliveries) > 0 {
			excluded, members, err := s.ordinarySourcesExcluded(ctx, u, id, calendar, post.deliveries, post.active, post.hasProgram)
			if err != nil {
				return nil, err
			}
			post.current = !excluded
			if excluded && post.hasProgram {
				excludedWindows[id] = members
			}
		}
		posts[id] = post
	}
	sel := &candidateSelection{period: calendar.ID, month: calendar.Month, person: person, posts: posts, positive: possibleBenefits}
	if u.action == "read" || u.action == "refresh" {
		if person != "" {
			sel.bonuses = grants
		}
		sel.withdrawals = consumed
		sel.byPost = make(map[string][]c.BonusGrant)
		for _, g := range grants {
			sel.byPost[g.Assignment] = append(sel.byPost[g.Assignment], g)
		}
	}
	// Absence and attendance share the same M07/M08 assignment-month slot.
	for _, id := range assignments {
		post := posts[id]
		if len(post.active) > 0 {
			head, err := s.worktimeHead(ctx, u, id, calendar.Month, "absence")
			if err != nil {
				return nil, err
			}
			if members, ok := excludedWindows[id]; ok {
				post.deduction, err = s.needsSalaryDeduction(ctx, u, head, post.active, post.deliveries, members)
				if err != nil {
					return nil, err
				}
				post.current = post.deduction
				posts[id] = post
			}
		}
	}
	if err = s.checkCostAssignments(ctx, sel); err != nil {
		return nil, err
	}
	if err = s.loadBenefitCandidates(ctx, u, calendar, posts, assignments, possibleBenefits); err != nil {
		return nil, err
	}
	u.selection = sel
	return posts, nil
}

func (s *Store) benefitAssignments(ctx context.Context, person, month string, locked bool) (map[string]string, error) {
	if s.BenefitAssignments == nil {
		if s.Benefits == nil {
			return nil, nil
		}
		return nil, conflict("个人扣费归属暂不可用")
	}
	read := s.BenefitAssignments.DiscoverPersonalCostAssignments
	if locked {
		read = s.BenefitAssignments.PositivePersonalCostAssignments
	}
	rows, err := read(ctx, month, person)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		if !f.ValidID(row.Person) || !f.ValidID(row.Assignment) || person != "" && row.Person != person || out[row.Assignment] != "" && out[row.Assignment] != row.Person {
			return nil, conflict("工资任职归属不一致，请重新核对")
		}
		out[row.Assignment] = row.Person
	}
	return out, nil
}

func (s *Store) loadBenefitCandidates(ctx context.Context, u *unit, calendar p.PayPeriod, posts map[string]periodCandidate, assignments []string, possible map[string]string) error {
	for _, id := range assignments {
		post := posts[id]
		if _, ok := possible[id]; !ok || len(post.active) == 0 {
			continue
		}
		costs, err := s.benefitCosts(ctx, u, id, calendar.Month)
		if err != nil {
			return err
		}
		if len(costs) == 0 || slices.ContainsFunc(costs, func(cost p.BenefitDeduction) bool { return cost.Person != post.person }) {
			return conflict("本期办理范围已变化，请重新读取")
		}
		post.benefit = slices.ContainsFunc(costs, func(cost p.BenefitDeduction) bool {
			return slices.ContainsFunc(post.active, func(span f.Period) bool { return span.Includes(cost.BusinessAt) })
		})
		post.current = post.current || post.benefit
		posts[id] = post
	}
	return nil
}

func (s *Store) possibleCalculatedPosts(ctx context.Context, u *unit, periodID, person string, period f.Period) (map[string]string, error) {
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT m.assignment_id::text,m.person_id::text
FROM payroll.membership_period m
WHERE m.instance_id=$1 AND m.purpose='REGULAR' AND m.period && daterange($2::date,$3::date,'[)')
  AND ($4='' OR m.person_id=nullif($4,'')::uuid)
  AND (EXISTS(SELECT FROM payroll.once_input_current i WHERE i.instance_id=m.instance_id AND i.assignment_id=m.assignment_id
        AND i.period_id=$5 AND NOT i.withdrawn)
    OR EXISTS(SELECT FROM payroll.membership_share a JOIN payroll.group_period g ON (g.instance_id,g.group_id)=(a.instance_id,a.group_id)
      JOIN payroll.calculation_program p ON (p.instance_id,p.definition_id)=(g.instance_id,g.definition_id)
      JOIN payroll.calculation_program_period r ON (r.instance_id,r.program_id)=(p.instance_id,p.id)
      JOIN payroll.calculation_rule e ON (e.instance_id,e.program_revision)=(r.instance_id,r.revision)
      WHERE (a.instance_id,a.revision)=(m.instance_id,m.revision)
        AND NOT isempty(g.period * m.period * r.period * daterange($2::date,$3::date,'[)'))
        AND (e.method='ADOPTED_AMOUNT' OR NOT EXISTS(SELECT FROM payroll.calculation_month n WHERE (n.instance_id,n.program_revision,n.element_id)=(e.instance_id,e.program_revision,e.element_id))
          OR EXISTS(SELECT FROM payroll.calculation_month n WHERE (n.instance_id,n.program_revision,n.element_id)=(e.instance_id,e.program_revision,e.element_id)
            AND n.month=extract(month FROM $2::date)))) )`, s.Instance, period.From, period.Until, person, periodID)
	if err != nil {
		return nil, err
	}
	return periodAssignments(rows)
}

func periodAssignments(rows pgx.Rows) (map[string]string, error) {
	posts := map[string]string{}
	var id, owner string
	_, err := pgx.ForEachRow(rows, []any{&id, &owner}, func() error {
		posts[id] = owner
		return nil
	})
	return posts, err
}

func (s *Store) hasConfiguredInput(ctx context.Context, u *unit, assignment string, calendar p.PayPeriod, active []f.Period) (bool, error) {
	var members []memberWindow
	for _, span := range active {
		parts, err := s.memberWindows(ctx, u, assignment, calendar.ID, span)
		if inputTargetUnavailable(err) {
			// Keep a candidate with missing prerequisites so the workbench can report it.
			return true, nil
		}
		if err != nil {
			return false, err
		}
		members = append(members, parts...)
	}
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil || len(windows) == 0 {
		return false, err
	}
	inputs, err := s.currentOnceInputs(ctx, u, assignment, calendar.ID)
	if err != nil {
		return false, err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, assignment: assignment, period: monthPeriod(calendar.Month), inputs: inputs}
	month, err := time.Parse("2006-01", calendar.Month)
	if err != nil {
		return false, err
	}
	instances, err := calculationInstances(windows)
	if err != nil {
		return false, err
	}
	found := false
	for _, instance := range instances {
		window, item := instance.window, instance.element
		_, actions, err := work.applicableInputs(window, item)
		if err != nil {
			return false, err
		}
		if len(actions.Stops)+len(actions.Applied) > 0 {
			found = true
		}
		// Later instances may still contain an invalid override.
		if found || item.Method == string(d.AdoptedAmount) || len(item.Months) > 0 && !slices.Contains(item.Months, int(month.Month())) {
			continue
		}
		for _, member := range window.parts {
			allowed, err := work.elementPermits(member, item, false, member.span.From, "")
			if err != nil {
				return false, err
			}
			if allowed {
				found = true
				break
			}
		}
	}
	return found, nil
}

func contributingAssignments(posts map[string]periodCandidate) []string {
	var assignments []string
	for id, post := range posts {
		if post.current {
			assignments = append(assignments, id)
		}
	}
	slices.Sort(assignments)
	return assignments
}
