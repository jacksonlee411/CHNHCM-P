package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The enterprise duty can cover legacy wages without group evidence. Every
// other decision is made for the exact action, assignment and original groups.
func (s *Store) requireSettlementScope(ctx context.Context, u *unit, action string, v p.Settlement) error {
	enterprise, err := u.statutoryPermission(ctx, "payroll."+action)
	if err != nil || enterprise {
		return err
	}
	if len(v.Trials) == 0 {
		return forbidden()
	}
	for _, trial := range v.Trials {
		ok, err := s.settlementTrialPermit(ctx, u, action, v, trial)
		if err != nil {
			return err
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

func (s *Store) settlementTrialPermit(ctx context.Context, u *unit, action string, v p.Settlement, t p.Trial) (bool, error) {
	regular := slices.DeleteFunc(slices.Clone(t.Attributions), func(p p.AttributionSegment) bool { return p.BonusGrant != "" })
	evidence := slices.Clone(regular)
	bonuses := map[string][]p.AttributionSegment{}
	for _, line := range t.Lines {
		if line.Member == nil || !line.Period.Valid() || line.Until == "" {
			return false, nil
		}
		part := memberSegment(line.Period, line.Member)
		if line.Bonus == nil {
			evidence = append(evidence, part)
		} else {
			bonuses[line.Bonus.ID] = append(bonuses[line.Bonus.ID], part)
		}
	}
	for grant, parts := range bonuses {
		day := parts[0].Period
		if grant == "" || slices.ContainsFunc(parts, func(part p.AttributionSegment) bool { return part.Period != day }) || len(completeOriginalShares(parts, day)) == 0 {
			return false, nil
		}
	}
	if len(evidence) == 0 {
		// A supplement with only bonus wages must identify them as such in its original.
		if len(bonuses) == 0 || len(t.Attributions) == 0 {
			return false, nil
		}
	} else {
		month := monthPeriod(t.Month)
		covers := func(w f.Period) bool {
			return len(completeOriginalShares(regular, w)) != 0 || len(completeOriginalShares(evidence, w)) != 0
		}
		if !covers(month) {
			source := t.AssignmentSource
			// A bonus supplement can replace the trial's assignment version with
			// the grant-day version. Only the original regular trial can shorten
			// the month for regular wages, including days without monetary lines.
			for v.BonusOnly && v.Previous != "" {
				previous, err := s.previousSettlement(ctx, u, v)
				if err != nil {
					return false, err
				}
				i := slices.IndexFunc(previous.Trials, func(original p.Trial) bool { return original.Assignment == t.Assignment })
				if i == -1 {
					return false, nil
				}
				source, v = previous.Trials[i].AssignmentSource, previous
			}
			if !f.ValidID(source) {
				return false, nil
			}
			active, err := s.Assignments.OriginalPayPeriods(ctx, t.Assignment, source, month)
			if err != nil || len(active) == 0 {
				return false, err
			}
			for _, span := range active {
				if !covers(span) {
					return false, nil
				}
			}
		}
	}
	return u.permitsOriginalFacts(ctx, action, t, t.Attributions)
}

func (s *Store) authorizeSettlementCommand(ctx context.Context, u *unit, v p.Settlement, action string) error {
	if err := s.authorizeSettlement(ctx, u, v, true, action != "cancel"); err != nil {
		return err
	}
	return s.requireSettlementScope(ctx, u, "seal", v)
}

// Before a candidate exists, use the server's entire selection. Check group
// ownership before resolving calendars, adopting pay or writing any trials.
func (s *Store) requirePreparation(ctx context.Context, u *unit, month string, prior p.Settlement, ids []string, grants []c.BonusGrant, bonusOnly bool) error {
	enterprise, err := u.statutoryPermission(ctx, "payroll.seal")
	if err != nil {
		return err
	}
	if err := s.authorizeSettlementTrials(ctx, u, prior.Trials, true); err != nil {
		return err
	}
	covered := false
	for _, id := range ids {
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
		if enterprise {
			continue
		}
		if bonusOnly {
			hasWages, err := s.checkBonusPreparation(ctx, u, id, prior, grants)
			if err != nil {
				return err
			}
			covered = covered || hasWages
			continue
		}
		if err := s.requireSealPeriod(ctx, u, id, monthPeriod(month)); err != nil {
			return err
		}
		covered = true
	}
	if !enterprise && !covered {
		return forbidden()
	}
	return nil
}

func (s *Store) requireSealPeriod(ctx context.Context, u *unit, id string, span f.Period) error {
	facts, err := s.attributions(ctx, u, id, span)
	if err != nil {
		return err
	}
	ok, err := u.permitsAttributions(ctx, "seal", id, facts)
	if err != nil {
		return err
	}
	if !ok {
		return forbidden()
	}
	return nil
}

// A supplement keeps the untouched original wages. Only new or changed
// grants take the attribution in force on their award day.
func (s *Store) checkBonusPreparation(ctx context.Context, u *unit, id string, prior p.Settlement, grants []c.BonusGrant) (bool, error) {
	retained, known, _, err := s.retainedBonusTrial(ctx, id, prior, grants)
	if err != nil {
		return false, err
	}
	hasWages := len(retained.Lines) != 0
	if hasWages {
		if !known {
			return false, forbidden()
		}
		if err := includeBonusAttributions(&retained); err != nil {
			return false, forbidden()
		}
		ok, err := s.settlementTrialPermit(ctx, u, "seal", prior, retained)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, forbidden()
		}
	}
	kept := bonusRevisions(retained.Lines)
	for _, grant := range grants {
		if _, ok := kept[grant.ID]; ok || grant.Assignment != id {
			continue
		}
		include, err := s.payableBonus(ctx, u, grant)
		if err != nil {
			return false, err
		}
		if !include {
			continue
		}
		day, err := time.Parse(time.DateOnly, grant.Effective)
		if err != nil {
			return false, err
		}
		span := f.Period{From: grant.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		if err := s.requireSealPeriod(ctx, u, id, span); err != nil {
			return false, err
		}
		hasWages = true
	}
	return hasWages, nil
}

func settlementActionAvailable(err error) (bool, error) {
	var fault *f.Fault
	if errors.As(err, &fault) && (fault.Status == 403 || fault.Status == 404 || fault.Status == 409 || fault.Status == 422) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) canPrepareSettlement(ctx context.Context, u *unit, person, month string, prior p.Settlement, bonusOnly bool) (bool, error) {
	if !u.access.Run {
		return false, nil
	}
	ids, grants, err := s.settlementInputs(ctx, u, person, month, prior, bonusOnly)
	if err == nil {
		err = s.requirePreparation(ctx, u, month, prior, ids, grants, bonusOnly)
	}
	return settlementActionAvailable(err)
}
