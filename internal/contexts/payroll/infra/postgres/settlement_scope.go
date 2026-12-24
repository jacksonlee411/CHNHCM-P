package postgres

import (
	"context"
	"reflect"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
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
		ok, err := s.originalGroupPermit(ctx, u, action, v, trial)
		if err != nil {
			return err
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

// Reading and processing a wage by group both require a complete original.
func (s *Store) originalGroupPermit(ctx context.Context, u *unit, action string, v p.Settlement, t p.Trial) (bool, error) {
	known, e := s.originalGroupComplete(ctx, u, v, t)
	if e != nil || !known {
		return false, e
	}
	return u.permitsOriginalFacts(ctx, action, t, t.Attributions)
}

func (s *Store) originalGroupComplete(ctx context.Context, u *unit, v p.Settlement, t p.Trial) (bool, error) {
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
		if len(bonuses) == 0 {
			return false, nil
		}
		if len(t.Attributions) == 0 {
			_, hasRegular, err := s.regularTrialOrigin(ctx, u, v, t)
			if err != nil || hasRegular {
				return false, err
			}
		}
	} else {
		month := monthPeriod(t.Month)
		covers := func(w f.Period) bool {
			return len(completeOriginalShares(regular, w)) != 0 || len(completeOriginalShares(evidence, w)) != 0
		}
		if !covers(month) {
			source, _, err := s.regularTrialOrigin(ctx, u, v, t)
			if err != nil || !f.ValidID(source) {
				return false, err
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
	return true, nil
}

// Separate bonus payments can carry forward regular wages while recording a
// new assignment version on the bonus day. Use the original regular version
// to establish a shorter pay period, including on a standalone trial read.
func (s *Store) regularTrialOrigin(ctx context.Context, u *unit, v p.Settlement, t p.Trial) (source string, hasRegular bool, err error) {
	if v.ID == "" && f.ValidID(t.ID) && slices.ContainsFunc(t.Lines, func(l p.Line) bool { return l.Bonus != nil }) {
		var predecessors []string
		var regular bool
		err = u.tx.QueryRow(ctx, `SELECT COALESCE(array_agg(DISTINCT COALESCE(o.previous::text,'')) FILTER (WHERE o.bonus_only), ARRAY[]::text[]),
			COALESCE(bool_or(NOT COALESCE(o.bonus_only,false)),false)
			FROM payroll.candidate_trial ct JOIN payroll.candidate_original o USING (instance_id,candidate_id)
			WHERE ct.instance_id=$1 AND ct.trial_id=$2`, s.Instance, t.ID).Scan(&predecessors, &regular)
		if err != nil || len(predecessors) > 1 || regular && len(predecessors) != 0 {
			return "", true, err
		}
		if len(predecessors) == 1 {
			v = p.Settlement{BonusOnly: true, Previous: predecessors[0], Person: t.Person, Period: t.PeriodID}
		}
	}
	if v.BonusOnly && u.reviewHistory == nil {
		u.reviewHistory = map[string]p.Settlement{}
	}
	for v.BonusOnly {
		if v.Previous == "" {
			return "", false, nil
		}
		previous, err := s.previousSettlement(ctx, u, v)
		if err != nil {
			return "", true, err
		}
		i := slices.IndexFunc(previous.Trials, func(original p.Trial) bool { return original.Assignment == t.Assignment })
		if i < 0 {
			return "", false, nil
		}
		t, v = previous.Trials[i], previous
	}
	return t.AssignmentSource, true, nil
}

func (s *Store) authorizeSettlementCommand(ctx context.Context, u *unit, v p.Settlement, action string) error {
	return s.checkSettlementAction(ctx, u, v, action, false)
}

// Only settlementReceipt can identify an original recorded before migration
// 160. Replaying it requires the original payroll actions and today's scope,
// without granting access to a new assessment or a new confirmation.
func (s *Store) checkSettlementAction(ctx context.Context, u *unit, v p.Settlement, action string, legacyReceipt bool) error {
	var previous p.Settlement
	if v.BonusOnly {
		if v.Previous != "" {
			if u.reviewHistory == nil {
				u.reviewHistory = map[string]p.Settlement{}
			}
			var e error
			previous, e = s.previousSettlement(ctx, u, v)
			if e != nil {
				return e
			}
		}
		if u.action == "settlement" {
			ids := make([]string, 0, len(v.Trials)+len(previous.Trials))
			for _, w := range []p.Settlement{v, previous} {
				for _, t := range w.Trials {
					ids = append(ids, t.Assignment)
				}
			}
			slices.Sort(ids)
			for _, id := range slices.Compact(ids) {
				if e := tryBonusLock(ctx, u, "base-pay/term/"+s.Instance+"/"+id, false); e != nil {
					return e
				}
			}
		}
	}
	link, err := s.regularLink(ctx, u, v.Candidate)
	if err != nil {
		return err
	}
	run := action == "prepare" || link.proposal == ""
	if err := s.authorizeSettlement(ctx, u, v, run, run && action != "cancel"); err != nil {
		return err
	}
	if v.BonusOnly {
		if !legacyReceipt && action != "cancel" {
			if err := u.requireSeparateAccess(ctx); err != nil {
				return err
			}
		}
		if v.Previous != "" {
			if err = s.requireSettlementScope(ctx, u, "seal", previous); err != nil {
				return err
			}
		}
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
	// Preflight the original read and run duties before loading new
	// sources. A regular preparation then locks old and candidate terms
	// together and rechecks the original before making any adoption.
	if err := s.authorizeTrialScope(ctx, u, prior.Trials, true, bonusOnly); err != nil {
		return err
	}
	if bonusOnly {
		if err := u.requireSeparateAccess(ctx); err != nil {
			return err
		}
		if prior.ID != "" && !enterprise {
			if err := s.requireSettlementScope(ctx, u, "seal", prior); err != nil {
				return err
			}
		}
	}
	covered, bonusChanged := false, false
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
		if bonusOnly {
			hasWages, changed, err := s.checkBonusPreparation(ctx, u, id, prior, grants, enterprise)
			if err != nil {
				return err
			}
			covered = covered || hasWages
			bonusChanged = bonusChanged || changed
			continue
		}
		if !enterprise {
			if err := s.requireSealPeriod(ctx, u, id, monthPeriod(month)); err != nil {
				return err
			}
		}
		covered = true
	}
	if !enterprise && !covered {
		return forbidden()
	}
	if bonusOnly && !bonusChanged && !prior.BonusOnly {
		return conflict(noPendingBonus)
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
func (s *Store) checkBonusPreparation(ctx context.Context, u *unit, id string, prior p.Settlement, grants []c.BonusGrant, enterprise bool) (hasWages, changed bool, err error) {
	retained, known, changed, err := s.retainedBonusTrial(ctx, u, id, prior, grants)
	if err != nil {
		return false, false, err
	}
	hasWages = len(retained.Lines) != 0
	if hasWages && !enterprise {
		if !known {
			return false, false, forbidden()
		}
		if err := includeBonusAttributions(&retained); err != nil {
			return false, false, forbidden()
		}
		ok, err := s.originalGroupPermit(ctx, u, "seal", prior, retained)
		if err != nil {
			return false, false, err
		}
		if !ok {
			return false, false, forbidden()
		}
	}
	kept := bonusRevisions(retained.Lines)
	permitted := map[string]bool{}
	for _, grant := range grants {
		if _, ok := kept[grant.ID]; ok || grant.Assignment != id {
			continue
		}
		if !enterprise && !permitted[grant.Effective] {
			permitted[grant.Effective] = true
			day, err := time.Parse(time.DateOnly, grant.Effective)
			if err != nil {
				return false, false, err
			}
			span := f.Period{From: grant.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
			if err := s.requireSealPeriod(ctx, u, id, span); err != nil {
				return false, false, err
			}
		}
		hasWages, changed = true, true
	}
	return hasWages, changed, nil
}

func settlementActionAvailable(err error) (bool, error) {
	if IsResultHidden(err) || unavailablePlan(err) || tax.IsAdoptionChanged(err) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) canPrepareSettlement(ctx context.Context, u *unit, person string, calendar p.PayPeriod, prior p.Settlement, bonusOnly bool) (bool, error) {
	if !u.access.Run {
		return false, nil
	}
	ids, grants, err := s.settlementInputs(ctx, u, person, calendar, prior, bonusOnly)
	if err == nil {
		err = s.requirePreparation(ctx, u, calendar.Month, prior, ids, grants, bonusOnly)
	}
	return settlementActionAvailable(err)
}

// Confirmation rechecks each payer through the same public purpose check as
// the calculation. Cancellation only needs the authority over the original.
func (s *Store) checkConfirmationPayers(ctx context.Context, u *unit, v p.Settlement) error {
	if err := payerCheckAccess(ctx, u); err != nil {
		return err
	}
	for _, trial := range v.Trials {
		term, _, err := s.assignmentRights(ctx, u, trial.Assignment, false)
		if err != nil {
			return err
		}
		for _, part := range trial.Attributions {
			current, err := s.payerForAssignment(ctx, u, term, part.Payer, part.Period)
			if err != nil {
				return err
			}
			// A split line retains the payer evidence of its entire member window.
			for _, line := range trial.Lines {
				if line.Member != nil && line.Period.Overlaps(part.Period) && memberSegment(part.Period, line.Member) == part && !reflect.DeepEqual(current, line.Member.Legal) {
					return conflict("付款用途已变更，请重新试算")
				}
			}
		}
	}
	return nil
}
