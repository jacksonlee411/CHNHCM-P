package postgres

import (
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	"context"
	"maps"
	"slices"
)

// Personal includes both statutory contributions and benefit deductions.
// Use the unprojected trial originals so the viewer's access to benefit
// details cannot change either the statutory check or the net allocation.
func (plan *proposalState) personalContribution() (int64, error) {
	amount := plan.Personal
	if amount < 0 {
		return 0, missing()
	}
	for _, trial := range plan.Original {
		for _, line := range trial.Lines {
			if cost := line.Benefit; cost != nil {
				if cost.Cents <= 0 || cost.Cents > amount {
					return 0, missing()
				}
				amount -= cost.Cents
			}
		}
	}
	return amount, nil
}

func (plan *proposalState) matchesSealedAmounts(head *p.Settlement) bool {
	contribution, err := plan.personalContribution()
	return err == nil && contribution == head.Contribution.Amount && plan.ContributionAssignment == head.Contribution.Assignment &&
		plan.Gross == head.GrossCents && plan.Gross-plan.Personal-head.Tax.Amount == head.NetCents
}

// A prior result is never a credit for part of a person's pay. Require
// the same full regular proposal and an intact, current adoption in all
// three ledgers. Read-only verification under the person-period lock.
// A different result remains an explicit item for the payroll clerk.
func (s *Store) retainedWage(ctx context.Context, u *unit, item groupItem, head p.Settlement) (regularCandidate, bool, error) {
	var none regularCandidate
	if e := s.authorizeSettlement(ctx, u, head, true, true); e != nil {
		return none, false, e
	}
	if head.Person != item.Person || head.Period != u.segment.period || head.Month != u.segment.month ||
		head.BonusOnly || head.Previous != "" || head.State != "SEALED" {
		return none, false, nil
	}
	ref, e := s.regularLink(ctx, u, head.Candidate)
	if e != nil {
		return none, false, e
	}
	if ref.proposal == "" || ref.assessment != head.Tax.Revision || ref.contribution != head.Contribution.Revision {
		return none, false, nil
	}
	chosen := item.input
	if chosen.Proposal != "" && (chosen.Person != item.Person || chosen.Proposal != ref.proposal || chosen.Revision != ref.revision ||
		chosen.Assessment != ref.assessment || chosen.Member != ref.member) {
		return none, false, nil
	}
	plan, e := s.proposal(ctx, ref.proposal, ref.revision)
	if e != nil {
		return none, false, e
	}
	if plan.Previous != head.Previous || plan.Person != head.Person || plan.Period != head.Period || plan.Contribution != ref.contribution ||
		!plan.matchesSealedAmounts(&head) {
		return none, false, missing()
	}
	posts := map[string]bool{}
	for _, m := range item.Segments {
		if m.PayDate != plan.PlannedDate {
			return none, false, nil
		}
		posts[m.Assignment] = true
	}
	originals := map[string]string{}
	for _, t := range plan.Original {
		originals[t.Assignment] = t.ID
	}
	if len(posts) != len(originals) || len(head.Trials) != len(posts) {
		return none, false, nil
	}
	for _, t := range head.Trials {
		if !posts[t.Assignment] || originals[t.Assignment] != t.ID {
			return none, false, nil
		}
	}
	current, e := s.settlementMembers(ctx, u, item.Person, p.PayPeriod{ID: head.Period, Month: head.Month}, true, head.Trials...)
	if e != nil {
		return none, false, e
	}
	if !slices.Equal(slices.Sorted(maps.Keys(posts)), slices.Sorted(slices.Values(current))) {
		return none, false, nil
	}
	if _, e = s.proposalRead(ctx, u, plan.Assignment, ref.proposal, ref.revision); e != nil {
		return none, false, e
	}
	// Complete all source checks even when the first one detects a known
	// change. An unrelated read error must still roll back this segment.
	social := s.RegularContributions(u.guard)
	changed := false
	for _, check := range []func() error{
		func() error { return s.CheckIncomeAdoption(ctx, u.guard, head.ID) },
		func() error { return s.checkExecution(ctx, u, head) },
		func() error { return social.CheckAdoption(ctx, head.ID) },
	} {
		if e = check(); e != nil {
			if IsIncomeSourceChanged(e) || tax.IsAdoptionChanged(e) || contrib.IsAdoptionChanged(e) {
				changed = true
				continue
			}
			return none, false, e
		}
	}
	if changed {
		return none, false, nil
	}
	actual, e := social.Adoption(ctx, head.ID)
	if e != nil {
		return none, false, e
	}
	if actual.Result != head.ID || actual.Previous != head.Previous || actual.Proposal != ref.proposal || actual.ProposalVersion != ref.revision ||
		actual.PayLine != ref.deduction || actual.MonthCents != head.Contribution.Amount || actual.Assignment != head.Contribution.Assignment ||
		actual.Quote.Obligation.Revision != ref.contribution {
		return none, false, missing()
	}
	return ref, true, nil
}
