package postgres

import (
	"context"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"github.com/jackc/pgx/v5"
)

// Check the shared prerequisites of every payroll computation before
// looking up an original, including the two grants for payer evidence.
func forecastPrerequisites(ctx context.Context, u *unit) error {
	if !u.access.Run {
		return forbidden()
	}
	return payerCheckAccess(ctx, u)
}

func payerCheckAccess(ctx context.Context, u *unit) error {
	allowed, err := a.RuleAllowed(ctx, u.guard, u.enterprise, "legalpurpose.check")
	if err != nil {
		return rightsFailure(err)
	}
	if !allowed {
		return forbidden()
	}
	d, err := u.guard.Decide(ctx, a.Intent{Kind: "legalentity", EnterpriseID: u.enterprise, Action: "legalentity.read"})
	if err != nil {
		return rightsFailure(err)
	}
	if !d.Allowed || !slices.Contains(d.ReadFields, "name") {
		return forbidden()
	}
	return nil
}

// Only a domain rejection of the selected original is local to that row.
// Store, session and guard errors fail the whole request.
func unavailablePlan(err error) bool {
	switch localCode(err) {
	case "ASSIGNMENT_UNAVAILABLE", "M10_UNAVAILABLE", "M10_CONFLICT", "M10_INPUT", "M10_INCOME_CHANGED":
		return true
	}
	return false
}

func (s *Store) forecastChoices(ctx context.Context, u *unit, q p.RegularBrowse) ([]p.RegularChoice, error) {
	s = s.forecastReader()
	if err := forecastPrerequisites(ctx, u); err != nil {
		return nil, err
	}
	term, _, err := s.assignmentRights(ctx, u, q.Assignment, false)
	if err != nil {
		return nil, err
	}
	month, err := s.periodMonth(ctx, u, q.Period)
	if err != nil {
		return nil, err
	}
	if err = s.lockForecast(ctx, term.Person, q.Period); err != nil {
		return nil, err
	}
	head, err := s.forecastHead(ctx, u, term.Person, q.Period, month)
	// The requested assignment is already visible. A missing prerequisite
	// for the complete current payroll is an action denial on this selector.
	// Exact lookups independently mask both unknown and unauthorized IDs.
	if IsResultHidden(err) {
		return nil, forbidden()
	}
	if err != nil {
		return nil, err
	}
	members := contributingAssignments(u.selection.posts)
	if !slices.Contains(members, q.Assignment) {
		return nil, missing()
	}
	rows, err := u.tx.Query(ctx, `SELECT id::text,revision::text FROM payroll.income_proposal
 WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND person_id=$4 AND planned_date=$5
 AND previous_result IS NOT DISTINCT FROM nullif($6,'')::uuid ORDER BY planned_date,planned_order,id,revision`, s.Instance, q.Assignment, q.Period, term.Person, q.Day, head.ID)
	if err != nil {
		return nil, err
	}
	refs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]string, error) { var v [2]string; return v, r.Scan(&v[0], &v[1]) })
	if err != nil || len(refs) == 0 {
		return nil, err
	}

	// A trial can occur in several proposals. Lock the union once in the
	// same order as confirmation before examining individual proposals.
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r[0])
	}
	if _, err = u.tx.Exec(ctx, `SELECT id FROM payroll.trial t WHERE instance_id=$1 AND id IN (
 SELECT trial_id FROM payroll.income_trial WHERE instance_id=$1 AND proposal_id=ANY($2::uuid[]))
 ORDER BY id FOR SHARE OF t`, s.Instance, ids); err != nil {
		return nil, err
	}
	// The union of trial rows is locked above. Identical references share
	// a recomputation only inside this transaction. Each original still has
	// to match every amount and member of the independently verified plan.
	verified := map[string]proposalState{}
	var out []p.RegularChoice
	payers := map[string]bool{}
	for _, r := range refs {
		plan, err := s.proposal(ctx, r[0], r[1])
		if unavailablePlan(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		key := strings.Join(plan.Trials, "/")
		if prior, ok := verified[key]; !ok || !sameForecastSources(prior, plan) {
			basis, err := s.forecastPlan(ctx, u, plan, head, regularCandidate{}, "")
			if unavailablePlan(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			basis.includePayers(payers, head)
			verified[key] = basis.plan
		}
		out = append(out, p.RegularChoice{ID: plan.ID, Revision: plan.Revision, Kind: q.Purpose, Assignment: plan.Assignment, Person: plan.Person, Period: plan.Period, PlannedDate: plan.PlannedDate, Order: plan.Order, RecordedAt: plan.RecordedAt, Capabilities: choiceAction("forecast", true)})
	}
	if err = s.forecastPrefixes(ctx, u, term.Person, month, payers); err != nil {
		if IsResultHidden(err) {
			return nil, forbidden()
		}
		return nil, err
	}
	return out, nil
}

func sameForecastSources(a, b proposalState) bool {
	return a.Person == b.Person && a.Period == b.Period && a.Month == b.Month && a.Assignment == b.Assignment &&
		a.Authority == b.Authority && a.Previous == b.Previous && a.PlannedDate == b.PlannedDate && a.Order == b.Order &&
		a.Contribution == b.Contribution && a.ContributionAssignment == b.ContributionAssignment && a.Gross == b.Gross && a.Personal == b.Personal &&
		slices.Equal(a.Trials, b.Trials) && slices.Equal(a.Additional, b.Additional) && slices.Equal(a.Members, b.Members)
}

// This is an access hint on a readable pending candidate. It neither
// reassesses the tax ledger nor reserves a sequence or the right to seal.
func (s *Store) forecastEntry(ctx context.Context, u *unit, v p.Settlement, plan proposalState) error {
	if err := forecastPrerequisites(ctx, u); err != nil {
		return err
	}
	if err := s.forecastAccess(ctx, u, v); err != nil {
		return err
	}
	if err := s.forecastAccess(ctx, u, p.Settlement{Person: plan.Person, Period: plan.Period, Month: plan.Month, Trials: plan.Original}); err != nil {
		return err
	}
	if v.Previous != "" {
		prior, err := s.previousSettlement(ctx, u, v)
		if err != nil {
			return err
		}
		if err = s.forecastAccess(ctx, u, prior); err != nil {
			return err
		}
	}
	if err := s.checkForecastRoster(ctx, u, v.Person, p.PayPeriod{ID: v.Period, Month: v.Month}, false); err != nil {
		return err
	}
	posts, err := forecastPosts(plan.Original)
	if err != nil {
		return err
	}
	for payer := range posts {
		if _, err = s.currentOpeningScope(ctx, u, v.Person, payer, v.Month, ""); err != nil {
			return err
		}
		var seq int64
		if err = u.tx.QueryRow(ctx, "SELECT coalesce(max(sequence),0) FROM payroll.balance_batch WHERE instance_id=$1 AND person_id=$2 AND payer_id=$3", s.Instance, v.Person, payer).Scan(&seq); err != nil {
			return err
		}
		if seq > 0 {
			if err = s.authorizeBalancePrefix(ctx, u, p.BalanceQuery{Person: v.Person, Payer: payer, To: v.Month, Sequence: seq}); err != nil {
				return err
			}
		}
	}
	payers := map[string]bool{}
	for _, n := range v.Net {
		payers[n.Payer] = true
	}
	for _, m := range plan.Members {
		payers[m.Payer] = true
	}
	for payer := range payers {
		if len(posts[payer]) == 0 {
			return balanceConflict()
		}
	}
	return s.checkForecastHandoff(ctx, u, v.Person, v.Month, payers)
}

// A new payer may have a current assignment without any wage source.
// Read the unfiltered person-period first. Never use this set as result rows.
func (s *Store) forecastRoster(ctx context.Context, person, month string) ([]string, error) {
	if s.BalancePosts == nil {
		return nil, missing()
	}
	span := monthPeriod(month)
	posts, err := s.BalancePosts.StatutoryPeriods(ctx, person, span)
	if err != nil {
		return nil, rightsFailure(err)
	}
	ids := make([]string, 0, len(posts))
	for _, post := range posts {
		if post.Person != person || !post.Overlaps(span) || post.Source == "" || post.Assignment == "" {
			return nil, missing()
		}
		ids = append(ids, post.Assignment)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// Absence of contributors is a business conflict only after verifying
// access to the current roster, including rehires without a wage source.
func (s *Store) checkForecastRoster(ctx context.Context, u *unit, person string, calendar p.PayPeriod, lock bool) error {
	prior := u.forecasting
	u.forecasting = true
	defer func() { u.forecasting = prior }()
	members, err := s.currentSettlementMembers(ctx, u, person, calendar, lock)
	if err != nil {
		return err
	}
	hasWages := len(members) != 0
	month := calendar.Month
	roster, err := s.forecastRoster(ctx, person, month)
	if err != nil {
		return err
	}
	members = append(roster, members...)
	slices.Sort(members)
	members = slices.Compact(members)
	for _, id := range members {
		// A group permission also reads M04. Resolve employment through
		// the protected lookup before checking dated group permissions.
		_, rights, err := s.assignmentRights(ctx, u, id, false)
		if err != nil {
			return err
		}
		if !rights.CanRead("history") {
			return forbidden()
		}
		if err := s.requirePeriodRun(ctx, u, id, month); err != nil {
			return err
		}
		facts, err := s.attributions(ctx, u, id, monthPeriod(month))
		if err != nil {
			return err
		}
		ok, err := u.balancePermit(ctx, id, "", facts)
		if err != nil {
			return err
		}
		if !ok {
			return missing()
		}
	}
	if !hasWages {
		return conflict("工资期没有有效任职和已确认待遇")
	}
	return nil
}
