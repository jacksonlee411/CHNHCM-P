package postgres

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"sync"

	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"time"
)

// Only a verified original on this transaction's unfiltered head
// can be reused. The access decision is still made for each projection.
func (s *Store) legacyTaxOriginal(ctx context.Context, u *unit, person, month, revision string) (*tax.Assessment, error) {
	if old := u.exitLegacy; old != nil && old.Person == person && old.Month == month && old.Revision == revision {
		return old, nil
	}
	return s.Tax.Original(ctx, person, month, revision)
}

// Older snapshots identify both original revisions but omit their confirmation times.
func (s *Store) statutoryTimes(ctx context.Context, u *unit, v *p.Settlement) error {
	link, err := s.regularLink(ctx, u, v.Candidate)
	if err != nil {
		return err
	}
	if link.proposal != "" {
		return nil
	}
	if v.Tax.RecordedAt == "" {
		original, err := s.legacyTaxOriginal(ctx, u, v.Person, v.Month, v.Tax.Revision)
		if err != nil {
			return err
		}
		v.Tax.RecordedAt = original.RecordedAt
	}
	if v.Contribution.RecordedAt == "" {
		original, err := s.Contributions.Original(ctx, v.Person, v.Month, v.Contribution.Revision)
		if err != nil {
			return err
		}
		v.Contribution.RecordedAt = original.RecordedAt
	}
	return nil
}

func (s *Store) settlementSourcesChanged(ctx context.Context, u *unit, v p.Settlement) (bool, error) {
	var membershipChanged bool
	if !v.BonusOnly {
		current, err := s.currentSettlementMembers(ctx, u, v.Person, p.PayPeriod{ID: v.Period, Month: v.Month}, false)
		if err != nil {
			return false, err
		}
		original := make([]string, len(v.Trials))
		for i, trial := range v.Trials {
			original[i] = trial.Assignment
		}
		slices.Sort(original)
		if !slices.Equal(original, current) {
			for _, id := range current {
				canRead, err := s.periodPermit(ctx, u, "read", id, monthPeriod(v.Month))
				if err != nil {
					return false, err
				}
				if !canRead {
					return false, forbidden()
				}
			}
			membershipChanged = true
		}
	}
	link, err := s.regularLink(ctx, u, v.Candidate)
	if err != nil {
		return false, err
	}
	if v.BonusOnly && v.ID != v.Candidate {
		return false, s.checkBonusExecution(ctx, u, v)
	}
	if link.proposal != "" && v.ID != v.Candidate {
		return membershipChanged, s.checkExecution(ctx, u, v)
	}
	// A pending plan covers the whole statutory roster even if the new
	// assignment has no wage source. A changed roster cannot be reassessed
	// against the old quote. Sealed results still verify every source above.
	if link.proposal != "" {
		roster, e := s.forecastRoster(ctx, v.Person, v.Month)
		if e != nil {
			return false, e
		}
		for _, post := range roster {
			if slices.ContainsFunc(v.Trials, func(t p.Trial) bool { return t.Assignment == post }) {
				continue
			}
			_, rights, e := s.assignmentRights(ctx, u, post, false)
			if e != nil {
				return false, e
			}
			canRead, e := s.periodPermit(ctx, u, "read", post, monthPeriod(v.Month))
			if e != nil {
				return false, e
			}
			if !canRead || !rights.CanRead("history") {
				return false, forbidden()
			}
			membershipChanged = true
		}
	}
	if membershipChanged {
		return true, nil
	}
	for _, trial := range v.Trials {
		if err := u.tx.QueryRow(ctx, "SELECT status FROM payroll.trial WHERE instance_id=$1 AND id=$2", s.Instance, trial.ID).Scan(&trial.Status); err != nil {
			return false, err
		}
		if err := s.currentStatus(ctx, u, trial.Assignment, &trial); err != nil {
			return false, err
		}
		if trial.Status == "STALE" {
			return true, nil
		}
	}
	if link.proposal != "" {
		service, e := s.RegularTax(ctx, u.guard)
		if e != nil {
			return false, e
		}
		_, e = service.PayrollAssessment(ctx, link.assessment, true)
		return false, e
	}
	tax, err := s.Tax.Current(ctx, v.Person, v.Month)
	if err != nil {
		return false, err
	}
	contribution, err := s.Contributions.Current(ctx, v.Person, v.Month)
	if err != nil {
		return false, err
	}
	return tax == nil || tax.Revision != v.Tax.Revision || contribution == nil || contribution.Revision != v.Contribution.Revision, nil
}

// Separate bonus candidates preserve earlier regular wages. Project only the
// changed bonuses and their retained original, as confirmation itself does.
func (s *Store) candidateNeedsRecalculation(ctx context.Context, u *unit, v p.Settlement, currentBonus func() (p.Settlement, error)) (bool, error) {
	ready, err := s.candidateTrialsReady(ctx, u, v, false)
	if err != nil || !ready {
		return !ready, err
	}
	if !v.BonusOnly {
		return s.settlementSourcesChanged(ctx, u, v)
	}
	checked, err := currentBonus()
	if err != nil {
		return false, err
	}
	same, err := s.sameSettlementBasis(ctx, v, checked)
	return !same, err
}

// A reader may still see the original after losing access to a current
// source. Its current state can only be reported when those facts are visible.
func visibleSourceChange(changed bool, err error) (needsReview, sourcesVisible bool, failure error) {
	if err == nil {
		return changed, true, nil
	}
	if tax.IsAdoptionChanged(err) || IsIncomeSourceChanged(err) {
		return true, true, nil
	}
	switch localCode(err) {
	case "M10_UNAVAILABLE", "M10_FORBIDDEN", "ASSIGNMENT_UNAVAILABLE":
		return false, false, nil
	case "M10_CONFLICT", "M10_INPUT":
		return true, true, nil
	}
	return false, false, err
}

// Discard only an independently hidden history row. Keep every successful
// use, including a preceding result used to compute the actual difference.
func optionalHistory(ctx context.Context, u *unit, verify func(context.Context, *unit) error) (bool, error) {
	reader, ok := u.guard.(a.CandidateReader)
	if !ok {
		return false, notRegular()
	}
	visible := false
	err := reader.ReadCandidate(ctx, func(inner context.Context, g a.Guard) (bool, error) {
		tx, e := dbtx.Require(inner)
		if e != nil {
			return false, e
		}
		trial := *u
		trial.guard, trial.tx = g, tx
		e = verify(inner, &trial)
		if IsResultHidden(e) {
			return false, nil
		}
		visible = e == nil
		return visible, e
	})
	return visible && err == nil, err
}

// The previous published slip may be several corrections older than the
// previous result. Verify both the relational link and the original returned
// on replay. Never substitute the latest visible slip for the actual one.
func (s *Store) precedingSlip(ctx context.Context, u *unit, v p.Settlement, issued *p.Payslip) (string, error) {
	var id, sealed, link string
	var prior *p.Settlement
	var slip *p.Payslip
	e := u.tx.QueryRow(ctx, `SELECT s.id::text,r.id::text,coalesce(s.previous_slip::text,''),payroll.sealed_original_result(r.instance_id,r.id),payroll.slip_original_value(s.instance_id,s.id)
 FROM payroll.sealed_result current_result JOIN payroll.sealed_result r USING(instance_id,person_id,period_id)
 JOIN payroll.payslip s ON (s.instance_id,s.result_id)=(r.instance_id,r.id)
 WHERE current_result.instance_id=$1 AND current_result.id=$2 AND current_result.person_id=$3 AND current_result.period_id=$4
 AND r.ordinal<current_result.ordinal ORDER BY r.ordinal DESC LIMIT 1`, s.Instance, v.ID, v.Person, v.Period).Scan(&id, &sealed, &link, &prior, &slip)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return "", e
	}
	if issued != nil && (issued.Result != v.ID || issued.Replaces != id || !f.ValidID(issued.ID)) {
		return "", conflict("工资单与原确认记录不一致")
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	if prior == nil || prior.ID != sealed || prior.Person != v.Person || prior.Period != v.Period || len(prior.Trials) == 0 ||
		slip == nil || slip.ID != id || slip.Result != sealed || slip.Replaces != link {
		return "", conflict("前一张工资单或确认记录不完整")
	}
	if e = s.authorizeSettlement(ctx, u, *prior, false, false); e != nil {
		return "", e
	}
	return id, nil
}

func (s *Store) SettlementView(ctx context.Context, cred f.Credentials, id, period string, passive bool) (out p.SettlementView, err error) {
	if !f.ValidID(period) {
		return out, invalid("请选择工资期")
	}
	err = s.withSession(ctx, cred, "read", passive, func(ctx context.Context, u *unit) error {
		term, rights, e := s.assignmentRights(ctx, u, id, false)
		if e != nil {
			return e
		}
		if !rights.CanRead("history") {
			return forbidden()
		}
		out.Month, e = s.periodMonth(ctx, u, period)
		if e != nil {
			return e
		}
		visible, e := s.periodPermit(ctx, u, "read", id, monthPeriod(out.Month))
		if e != nil {
			return e
		}
		if visible {
			if reader, ok := s.Assignments.(st.IndividualPayReader); ok {
				ctx = reader.IndividualPayReads(ctx, monthPeriod(out.Month), u.today, term.Person)
			}
			if _, e = s.periodCandidates(ctx, u, p.PayPeriod{ID: period, Month: out.Month}, term.Person, false); e != nil {
				return e
			}
		} else {
			trials, e := s.periodTrials(ctx, u, id, p.PayPeriod{ID: period, Month: out.Month}, trialList{originalsOnly: true})
			if e != nil {
				return e
			}
			if len(trials) == 0 {
				return missing()
			}
		}
		for op, flag := range map[string]*bool{"tax.assess": &out.CanTax, "contribution.assess": &out.CanContribute, "payment.reconcile": &out.CanPay, "cost.post": &out.CanPost} {
			*flag, e = u.statutoryPermission(ctx, op)
			if e != nil {
				return e
			}
		}
		head, e := s.settlementHead(ctx, u, term.Person, period)
		if e != nil {
			return e
		}
		// PersonBonuses holds the M09 month lock for this transaction. Share
		// only the published facts for this one person and month. Keep the
		// preparation probe separate from the actual pending comparison.
		desk := *s
		fetch := s.PersonBonuses
		span := monthPeriod(out.Month)
		desk.PersonBonuses = func(inner context.Context, person string, period f.Period) ([]c.BonusGrant, error) {
			if !visible || person != term.Person || period != span {
				return fetch(inner, person, period)
			}
			return u.selection.bonuses, nil
		}
		s := &desk
		u.reviewHistory = map[string]p.Settlement{}
		u.deskOriginals = map[[2]string]separateOriginals{}
		currentBonus := sync.OnceValues(func() (p.Settlement, error) {
			return s.snapshot(ctx, u, term.Person, out.Month, period, head, false, true)
		})
		if visible {
			out.CanSeal, e = s.canPrepareSettlement(ctx, u, term.Person, p.PayPeriod{ID: period, Month: out.Month}, head, false)
			if e != nil {
				return e
			}
		}
		if visible && s.BonusEdition != 0 {
			out.CanCheckBonus, e = s.canPrepareSettlement(ctx, u, term.Person, p.PayPeriod{ID: period, Month: out.Month}, head, true)
			if e == nil && out.CanCheckBonus {
				probe := *u
				probe.bonusCheck = &bonusCheck{}
				_, issue := s.snapshot(ctx, &probe, term.Person, out.Month, period, head, false, true)
				out.CanPrepareBonus, e = settlementActionAvailable(issue)
			}
		}
		if e != nil {
			return e
		}
		rows, e := u.tx.Query(ctx, `SELECT payroll.candidate_original_result(c.instance_id,c.id),CASE WHEN x.id IS NOT NULL THEN 'CANCELLED' WHEN r.id IS NOT NULL THEN 'CONFIRMED'
   WHEN coalesce((SELECT b.previous::text FROM payroll.candidate_original b WHERE b.instance_id=c.instance_id AND b.candidate_id=c.id),'') <> coalesce((SELECT h.id::text FROM payroll.sealed_result h WHERE h.instance_id=c.instance_id AND h.person_id=c.person_id AND h.period_id=c.period_id ORDER BY h.ordinal DESC LIMIT 1),'') THEN 'SUPERSEDED' ELSE 'PENDING' END
   FROM payroll.settlement_candidate c LEFT JOIN payroll.candidate_cancellation x USING(instance_id,id)
   LEFT JOIN payroll.sealed_result r ON (r.instance_id,r.candidate_id)=(c.instance_id,c.id)
   WHERE c.instance_id=$1 AND c.person_id=$2 AND c.period_id=$3 ORDER BY c.created_at DESC`, s.Instance, term.Person, period)
		if e != nil {
			return e
		}
		candidates, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v p.Settlement, e error) { e = r.Scan(&v, &v.State); return })
		if e != nil {
			return e
		}
		for _, v := range candidates {
			var forecast bool
			shown, err := optionalHistory(ctx, u, func(ctx context.Context, u *unit) error {
				return s.authorizeSettlement(ctx, u, v, false, false)
			})
			if err != nil {
				return err
			}
			if !shown {
				continue
			}
			if e = s.statutoryTimes(ctx, u, &v); e != nil {
				return e
			}
			if v.State == "PENDING" {
				// Candidates and their predecessor are separate READ COMMITTED
				// statements. Never compare a successor with an earlier head.
				if visible && v.Previous != head.ID {
					return conflict("工资封存记录已变化，请重新读取")
				}
				link, err := s.regularLink(ctx, u, v.ID)
				if err != nil {
					return err
				}
				reader := s
				if link.proposal != "" {
					// authorizeSettlement already read each original. Keep
					// tracking through the current-source and forecast checks.
					reader = s.forecastReader(v.Trials...)
				}
				var sourcesVisible bool
				if visible {
					v.NeedsRecalculation, sourcesVisible, e = visibleSourceChange(reader.candidateNeedsRecalculation(ctx, u, v, currentBonus))
					if e != nil {
						return e
					}
				}
				// Cancellation is governed by the original candidate, including
				// its original filing post, even after current scope changes.
				v.CanCancel, e = settlementActionAvailable(s.authorizeSettlementCommand(ctx, u, v, "cancel"))
				if e != nil {
					return e
				}
				if link.proposal != "" {
					plan, err := s.proposal(ctx, link.proposal, link.revision)
					if err != nil {
						return err
					}
					if err = s.checkOriginalPayers(ctx, u, plan.Original); err != nil {
						return err
					}
					v.CanCancel = v.CanCancel && plan.Assignment == id
					if visible {
						e = reader.forecastEntry(ctx, u, v, plan)
						forecast = e == nil
						if IsResultHidden(e) || unavailablePlan(e) {
							e = nil
						}
						if e != nil {
							return e
						}
					}
				}
				if v.CanCancel && sourcesVisible && !v.NeedsRecalculation && head.ID == v.Previous && (link.proposal != "" || v.BonusOnly) {
					if v.BonusOnly {
						if out.CanCheckBonus {
							v.CanConfirm, e = settlementActionAvailable(s.authorizeSettlementCommand(ctx, u, v, "confirm"))
						}
					} else {
						v.CanConfirm, e = settlementActionAvailable(s.authorizeSettlementTrials(ctx, u, head.Trials, link.proposal == ""))
					}
					if e != nil {
						return e
					}
					if v.CanConfirm && link.proposal != "" {
						v.CanConfirm, e = settlementActionAvailable(s.checkConfirmationPayers(ctx, u, v))
						if e != nil {
							return e
						}
					}
				}
			}
			if e = s.projectSettlement(ctx, u, &v); e != nil {
				return e
			}
			if v.State == "PENDING" && v.Regular != nil {
				v.Regular.Capabilities["forecast"] = p.Capability{Allowed: forecast}
			}
			out.Candidates = append(out.Candidates, v)
		}
		rows, e = u.tx.Query(ctx, `SELECT payroll.sealed_original_result(r.instance_id,r.id),payroll.slip_original_value(s.instance_id,s.id),coalesce(s.id::text,''),coalesce(s.previous_slip::text,'') FROM payroll.sealed_result r LEFT JOIN payroll.payslip s ON (s.instance_id,s.result_id)=(r.instance_id,r.id)
  WHERE r.instance_id=$1 AND r.person_id=$2 AND r.period_id=$3 ORDER BY r.ordinal DESC`, s.Instance, term.Person, period)
		if e != nil {
			return e
		}
		type entry struct {
			result        p.Settlement
			slip          *p.Payslip
			slipID, prior string
		}
		results, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v entry, e error) {
			e = r.Scan(&v.result, &v.slip, &v.slipID, &v.prior)
			return
		})
		if e != nil {
			return e
		}
		for i, row := range results {
			shown, err := optionalHistory(ctx, u, func(ctx context.Context, u *unit) error {
				return s.authorizeSettlement(ctx, u, row.result, false, false)
			})
			if err != nil {
				return err
			}
			if !shown {
				// Both fulfillment desks require every confirmed original in
				// the period. Do not offer either route for a partial history.
				out.CanPay, out.CanPost = false, false
				continue
			}
			if row.slipID != "" && (row.slip == nil || row.slip.ID != row.slipID || row.slip.Replaces != row.prior) {
				return conflict("工资单原件不完整")
			}
			if row.slip != nil || visible && i == 0 {
				canUse, err := optionalHistory(ctx, u, func(ctx context.Context, u *unit) error {
					if row.slip == nil {
						if e := s.requireSettlementScope(ctx, u, "publish", row.result); e != nil {
							return e
						}
					}
					_, e := s.precedingSlip(ctx, u, row.result, row.slip)
					return e
				})
				if err != nil {
					return err
				}
				if row.slip == nil {
					row.result.CanPublish = canUse
					out.CanPublish = canUse
				} else if !canUse {
					row.slip = nil
				}
			}
			if visible && i == 0 {
				var visible bool
				out.NeedsReview, visible, e = visibleSourceChange(s.settlementSourcesChanged(ctx, u, row.result))
				if e != nil {
					return e
				}
				if !visible || out.NeedsReview {
					row.result.CanPublish = false
					out.CanPublish = false
				}
			}
			if !visible && i == 0 {
				out.NeedsReview, e = s.reviewAfterExit(ctx, u, row.result, head, term.Person, period, out.Month)
				if e != nil {
					return e
				}
			}
			if e = s.statutoryTimes(ctx, u, &row.result); e != nil {
				return e
			}
			if e = s.projectSettlement(ctx, u, &row.result); e != nil {
				return e
			}
			out.Results = append(out.Results, row.result)
			if row.slip != nil {
				out.Slips = append(out.Slips, *row.slip)
			}
		}
		return nil
	})
	return readOriginalResult(out, err)
}

func (s *Store) authorizedResult(ctx context.Context, u *unit, id, action string) (v p.Settlement, e error) {
	if !f.ValidID(id) {
		return v, missing()
	}
	if action != "payroll.publish" && action != "payroll.reverse" {
		if e = u.requireSettlement(ctx, action); e != nil {
			return v, e
		}
	}
	e = u.tx.QueryRow(ctx, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&v)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, missing()
	}
	if e != nil {
		return v, e
	}
	if e = s.authorizeSettlement(ctx, u, v, false, false); e != nil {
		return v, e
	}
	if action == "payroll.publish" || action == "payroll.reverse" {
		if e = s.requireSettlementScope(ctx, u, action[len("payroll."):], v); e != nil {
			return v, e
		}
	}
	e = dbtx.Lock(ctx, "payroll/settle/"+s.Instance+"/"+v.Person+"/"+v.Period)
	return v, e
}
func (s *Store) PublishPayslip(ctx context.Context, cred f.Credentials, id, key string) (out p.Payslip, err error) {
	err = s.within(ctx, cred, "settlement", func(ctx context.Context, u *unit) error {
		v, e := s.authorizedResult(ctx, u, id, "payroll.publish")
		if e != nil {
			return e
		}
		previous, e := s.precedingSlip(ctx, u, v, nil)
		if e != nil {
			return e
		}
		out, e = receipt(ctx, s, u, key, "publish", id, func() (slip p.Payslip, e error) {
			e = u.tx.QueryRow(ctx, "SELECT payroll.slip_original_value(instance_id,id) FROM payroll.payslip WHERE instance_id=$1 AND result_id=$2", s.Instance, id).Scan(&slip)
			if e == nil {
				return slip, nil
			}
			if !errors.Is(e, pgx.ErrNoRows) {
				return slip, e
			}
			head, e := s.settlementHead(ctx, u, v.Person, v.Period)
			if e != nil {
				return slip, e
			}
			if head.ID != id {
				return slip, conflict("请发布当前确认结果的工资单")
			}
			if e = s.checkExecution(ctx, u, v); e != nil {
				return slip, e
			}
			slip.Replaces = previous
			slip.ID = f.NewID()
			slip.Result = id
			slip.Operator = u.operator
			slip.RecordedAt = time.Now().UTC().Format(time.RFC3339Nano)
			slip.Channel = "INTERNAL"
			_, e = u.tx.Exec(ctx, insertSlip, s.Instance, slip.ID, id, slip.Replaces, slip)
			return slip, e
		})
		if e == nil {
			var matches bool
			if err := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.payslip s WHERE instance_id=$1 AND id=$2 AND result_id=$3
 AND coalesce(s.previous_slip::text,'')=$4 AND payroll.slip_original_value(instance_id,id)=$5::jsonb)`, s.Instance, out.ID, id, previous, out).Scan(&matches); err != nil {
				return err
			}
			if !matches || out.Result != id || out.Replaces != previous {
				return conflict("工资单与原确认记录不一致")
			}
		}
		return e
	})
	return committedResult(out, err)
}

// WithResult projects an authorized, sealed source into a downstream command.
// Collection and cost posting can refer to any earlier paid or posted
// assignment in this person-period. Lock the series first, then check the
// full original scope once for each distinct trial, including later heads.
func (s *Store) authorizeFulfillmentHistory(ctx context.Context, u *unit, v p.Settlement) error {
	rows, err := u.tx.Query(ctx, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND person_id=$2 AND period_id=$3 AND id<>$4 AND id IS DISTINCT FROM nullif($5,'')::uuid ORDER BY ordinal", s.Instance, v.Person, v.Period, v.ID, v.Previous)
	if err != nil {
		return err
	}
	originals, err := pgx.CollectRows(rows, pgx.RowTo[p.Settlement])
	if err != nil {
		return err
	}
	// authorizedResult has already validated the immediate predecessor.
	// Reuse only its immutable trials. Recheck access under the series lock.
	if v.Previous != "" {
		prior, ok := u.reviewHistory[v.Previous]
		if !ok || prior.ID != v.Previous {
			return conflict("工资差额前件不完整")
		}
		originals = append(originals, prior)
	}
	seen := map[string]bool{}
	for _, t := range v.Trials {
		seen[t.ID] = true
	}
	var trials []p.Trial
	for _, r := range originals {
		if len(r.Trials) == 0 || r.Person != v.Person || r.Period != v.Period {
			return conflict("工资历史原件不完整")
		}
		for _, t := range r.Trials {
			if t.ID == "" {
				return conflict("工资历史试算原件不完整")
			}
			if !seen[t.ID] {
				seen[t.ID] = true
				trials = append(trials, t)
			}
		}
	}
	return s.authorizeSettlementTrials(ctx, u, trials, false)
}

// Submission of new payment and cost instructions requires the current head.
// Reconciliation of an already sent instruction always uses its original ID.
func (s *Store) WithResult(ctx context.Context, cred f.Credentials, id, action string, use p.ResultUse, fn func(context.Context, string, p.Settlement, bool, func() error) error) error {
	mode := "settlement"
	switch use {
	case p.ReceiptResult:
		if cred.Write {
			return forbidden()
		}
		mode = "receipt"
	case p.OriginalResult, p.CurrentResult:
	default:
		return forbidden()
	}
	return s.within(ctx, cred, mode, func(ctx context.Context, u *unit) error {
		u.reviewHistory = map[string]p.Settlement{}
		v, e := s.authorizedResult(ctx, u, id, action)
		if e != nil {
			return e
		}
		if e = s.authorizeFulfillmentHistory(ctx, u, v); e != nil {
			return e
		}
		current := true
		if use == p.CurrentResult {
			head, e := s.settlementHead(ctx, u, v.Person, v.Period)
			if e != nil {
				return e
			}
			current = head.ID == id
		}
		// Pass the guard through the authenticated receipt lookup. Only a new
		// instruction checks current evidence, under the same transaction.
		return fn(ctx, u.subject, v, current, func() error { return s.checkNewInstruction(ctx, u, v, action) })
	})
}

// SettlementEvents replays the original publications for one authorized result
// and its predecessors. A missing publication must stop downstream adoption.
func (s *Store) SettlementEvents(ctx context.Context, through string) ([]p.SettlementEvent, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT e.event_id::text, payroll.sealed_original_result(r.instance_id,r.id),
 EXISTS(SELECT FROM payroll.regular_reversal x WHERE (x.instance_id,x.successor_id)=(r.instance_id,r.id)) FROM payroll.sealed_result head
		JOIN payroll.sealed_result r ON (r.instance_id,r.person_id,r.period_id)=(head.instance_id,head.person_id,head.period_id)
		LEFT JOIN payroll.settlement_outbox e ON (e.instance_id,e.result_id)=(r.instance_id,r.id)
		WHERE head.instance_id=$1 AND head.id=$2 AND r.ordinal<=head.ordinal ORDER BY r.ordinal`, s.Instance, through)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (event p.SettlementEvent, err error) {
		err = row.Scan(&event.ID, &event.Result, &event.Reversal)
		if err == nil && event.Result.Contribution.Employer != 0 {
			event.ContributionPayer = contributionCostPayer(event.Result)
		}
		return
	})
}

// The seal admits one payer among the bearing assignment's gross earnings.
// Excluded allowances and zero balances retained from older results may name other payers.
func contributionCostPayer(v p.Settlement) string {
	for _, trial := range v.Trials {
		if trial.Assignment != v.Contribution.Assignment {
			continue
		}
		for _, line := range trial.Lines {
			if includedInGross(line) && line.Member != nil {
				return line.Member.Group.Employer
			}
		}
	}
	return ""
}
