package postgres

import (
	"context"
	"maps"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type periodCandidate struct {
	person     string
	deliveries []c.PeriodDelivery
	active     []f.Period
	configured bool
	blocked    bool
	hasProgram bool
	benefit    bool
	current    bool
}

// The workbench and wage commands use this set before projecting any results.
// An unreadable contributing post still prevents showing a partial person total.
func (s *Store) periodCandidates(ctx context.Context, u *unit, calendar p.PayPeriod, person string, lockTerms bool) (map[string]periodCandidate, error) {
	period := monthPeriod(calendar.Month)
	deliveries, err := s.Feed.PeriodDeliveries(ctx, period, "")
	if err != nil {
		return nil, err
	}
	posts := map[string]periodCandidate{}
	for _, input := range deliveries {
		if person != "" && input.Delivery.Person != person {
			continue
		}
		if input.Bonus != nil {
			include, err := s.payableBonus(ctx, u, *input.Bonus)
			if err != nil {
				return nil, err
			}
			if !include {
				continue
			}
		}
		id := input.Delivery.Assignment
		post := posts[id]
		post.person = input.Delivery.Person
		post.deliveries = append(post.deliveries, input)
		posts[id] = post
	}
	configured, err := s.possibleCalculatedPosts(ctx, u, calendar.ID, person, period)
	if err != nil {
		return nil, err
	}
	for id, person := range configured {
		post := posts[id]
		post.person = person
		posts[id] = post
	}
	possibleBenefits, err := s.benefitAssignments(ctx, u, person, period)
	if err != nil {
		return nil, err
	}
	for id, person := range possibleBenefits {
		post := posts[id]
		post.person = person
		posts[id] = post
	}
	assignments := slices.Sorted(maps.Keys(posts))
	if lockTerms {
		if err := s.lockPayAssignments(ctx, assignments...); err != nil {
			return nil, err
		}
	}
	for _, id := range assignments {
		post := posts[id]
		post.active, err = s.activeWindows(ctx, u, id, period)
		if hidden(err) {
			post.current = true
			posts[id] = post
			continue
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
			excluded, err := s.onlyExcludedSources(ctx, u, id, calendar, post.deliveries, post.active, post.hasProgram)
			if err != nil {
				return nil, err
			}
			post.current = !excluded
		}
		posts[id] = post
	}
	if len(possibleBenefits) > 0 {
		if err := s.loadBenefitCandidates(ctx, u, calendar, posts, assignments, possibleBenefits); err != nil {
			return nil, err
		}
	}
	return posts, nil
}

func (s *Store) benefitAssignments(ctx context.Context, u *unit, person string, period f.Period) (map[string]string, error) {
	if s.Benefits == nil {
		return nil, nil
	}
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT assignment_id::text,person_id::text FROM payroll.membership_period
WHERE instance_id=$1 AND purpose='REGULAR' AND period && daterange($2::date,$3::date,'[)')
AND ($4='' OR person_id=nullif($4,'')::uuid)`, s.Instance, period.From, period.Until, person)
	if err != nil {
		return nil, err
	}
	return periodAssignments(rows)
}

func (s *Store) loadBenefitCandidates(ctx context.Context, u *unit, calendar p.PayPeriod, posts map[string]periodCandidate, assignments []string, possible map[string]string) error {
	for _, id := range assignments {
		if len(posts[id].active) != 0 {
			if _, err := s.worktimeHead(ctx, u, id, calendar.Month, "absence"); err != nil {
				return err
			}
		}
	}
	for _, id := range assignments {
		post := posts[id]
		if _, ok := possible[id]; !ok || len(post.active) == 0 {
			continue
		}
		costs, err := s.benefitCosts(ctx, u, id, calendar.Month)
		if err != nil {
			return err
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
