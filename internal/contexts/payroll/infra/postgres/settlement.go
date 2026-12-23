package postgres

import (
	"bytes"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"

	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"time"
)

func (u *unit) statutoryPermission(ctx context.Context, action string) (bool, error) {
	d, e := u.guard.Decide(ctx, a.Intent{Action: action, Kind: "payroll-target", EnterpriseID: u.enterprise})
	return d.Allowed && slices.Contains(d.ReadFields, "amount"), rightsFailure(e)
}
func (u *unit) requireSettlement(ctx context.Context, action string) error {
	ok, e := u.statutoryPermission(ctx, action)
	if e != nil {
		return e
	}
	if !ok {
		return forbidden()
	}
	return nil
}
func (s *Store) settlementMembers(ctx context.Context, u *unit, person string, calendar p.PayPeriod, lock bool, prior ...p.Trial) ([]string, error) {
	required, e := s.currentSettlementMembers(ctx, u, person, calendar, lock, prior...)
	if e == nil && len(required) == 0 {
		return nil, conflict("工资期没有有效任职和已确认待遇")
	}
	return required, e
}

// An empty roster blocks new wages. Reading an existing result still has to
// verify its adopted tax, contribution and payment originals.
func (s *Store) currentSettlementMembers(ctx context.Context, u *unit, person string, calendar p.PayPeriod, lock bool, prior ...p.Trial) ([]string, error) {
	posts, e := s.periodCandidates(ctx, u, calendar, person, lock, prior...)
	if e != nil {
		return nil, e
	}
	required := contributingAssignments(posts)
	for _, id := range required {
		if _, _, err := s.assignmentRights(ctx, u, id, false); err != nil {
			return nil, err
		}
	}
	return required, nil
}
func (s *Store) settlementHead(ctx context.Context, u *unit, person, period string) (v p.Settlement, e error) {
	e = u.tx.QueryRow(ctx, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND period_id=$2 AND person_id=$3 ORDER BY ordinal DESC LIMIT 1", s.Instance, period, person).Scan(&v)
	if errors.Is(e, pgx.ErrNoRows) {
		return p.Settlement{}, nil
	}
	if e == nil {
		e = s.checkSealedOriginal(ctx, u, v)
	}
	return
}

// The amount delta comes from the candidate original, while the
// publication chain is recorded separately. A disagreement is a missing
// business basis, never evidence that a predecessor can be skipped.
func (s *Store) checkSealedOriginal(ctx context.Context, u *unit, v p.Settlement) error {
	if !f.ValidID(v.ID) || !f.ValidID(v.Candidate) || len(v.Trials) == 0 {
		return conflict("工资确认原件不完整")
	}
	var valid bool
	err := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.sealed_result r
 JOIN payroll.candidate_original c ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id)
 WHERE r.instance_id=$1 AND r.id=$2 AND r.candidate_id=$3 AND r.person_id=$4 AND r.period_id=$5
 AND r.previous_result IS NOT DISTINCT FROM c.previous
 AND coalesce(r.previous_result::text,'')=$6
 AND r.previous_result IS NOT DISTINCT FROM
 (SELECT prior.id FROM payroll.sealed_result prior WHERE (prior.instance_id,prior.person_id,prior.period_id)=(r.instance_id,r.person_id,r.period_id) AND prior.ordinal<r.ordinal ORDER BY prior.ordinal DESC LIMIT 1))`,
		s.Instance, v.ID, v.Candidate, v.Person, v.Period, v.Previous).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return conflict("工资确认与差额前件不一致")
	}
	return nil
}

func (s *Store) previousSettlement(ctx context.Context, u *unit, v p.Settlement) (previous p.Settlement, err error) {
	// M09 changes and M10 commands follow the same chain across posts and actions.
	// Reuse only verified originals inside this transaction, never decisions.
	if prior, ok := u.reviewHistory[v.Previous]; ok && prior.Period == v.Period && prior.Person == v.Person {
		return prior, nil
	}
	err = u.tx.QueryRow(ctx, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND id=$2 AND person_id=$3 AND period_id=$4", s.Instance, v.Previous, v.Person, v.Period).Scan(&previous)
	if errors.Is(err, pgx.ErrNoRows) {
		err = conflict("工资差额前件不完整")
	}
	if err == nil {
		if previous.ID != v.Previous {
			return previous, conflict("工资差额前件不一致")
		}
		err = s.checkSealedOriginal(ctx, u, previous)
		if err == nil && u.reviewHistory != nil {
			u.reviewHistory[v.Previous] = previous
		}
	}
	return previous, err
}

func (s *Store) candidateTrialsReady(ctx context.Context, u *unit, candidate p.Settlement, forConfirmation bool) (bool, error) {
	query := `SELECT t.id::text,t.status FROM payroll.candidate_trial ct
		JOIN payroll.trial t ON (t.instance_id,t.id)=(ct.instance_id,ct.trial_id)
		WHERE ct.instance_id=$1 AND ct.candidate_id=$2 ORDER BY t.id`
	if forConfirmation {
		query += " FOR SHARE OF t"
	}
	rows, err := u.tx.Query(ctx, query, s.Instance, candidate.ID)
	if err != nil {
		return false, err
	}
	states := map[string]string{}
	var id, status string
	_, err = pgx.ForEachRow(rows, []any{&id, &status}, func() error {
		states[id] = status
		return nil
	})
	if err != nil || len(states) == 0 || len(states) != len(candidate.Trials) {
		return false, err
	}
	for _, trial := range candidate.Trials {
		trial.Status = states[trial.ID]
		if trial.Status == "STALE" {
			if err := s.currentStatus(ctx, u, trial.Assignment, &trial); err != nil {
				return false, err
			}
		}
		if trial.Status != "READY" {
			return false, nil
		}
	}
	return true, nil
}

func (s *Store) authorizeSettlement(ctx context.Context, u *unit, v p.Settlement, write, runPrevious bool) error {
	if v.ID != "" && len(v.Trials) == 0 {
		return conflict("工资试算原件不完整")
	}
	if v.Candidate != "" && v.ID != v.Candidate {
		if err := s.checkSealedOriginal(ctx, u, v); err != nil {
			return err
		}
	}
	var prior []p.Trial
	if v.Previous != "" {
		// Earnings and net deltas carry the preceding result's amounts even
		// when that assignment or its group is absent from the new result.
		previous, err := s.previousSettlement(ctx, u, v)
		if err != nil {
			return err
		}
		prior = previous.Trials
	}
	// A replay starts with the saved original, without going through
	// periodCandidates. It must acquire the same set in the same global
	// order before checking either version. Separate bonuses use their
	// own nonblocking admission, including the original assignments.
	ordered := !v.BonusOnly && u.action == "settlement" && (write || runPrevious)
	if ordered {
		var ids []string
		if runPrevious {
			for _, t := range prior {
				ids = append(ids, t.Assignment)
			}
		}
		if write {
			for _, t := range v.Trials {
				ids = append(ids, t.Assignment)
			}
		}
		if err := s.lockPayAssignments(ctx, ids...); err != nil {
			return err
		}
	}
	if err := s.authorizeTrialScope(ctx, u, prior, runPrevious, runPrevious && !ordered); err != nil {
		return err
	}
	return s.authorizeTrialScope(ctx, u, v.Trials, write, write && !ordered)
}

func (s *Store) authorizeSettlementTrials(ctx context.Context, u *unit, trials []p.Trial, write bool) error {
	return s.authorizeTrialScope(ctx, u, trials, write, write)
}

func (s *Store) authorizeTrialScope(ctx context.Context, u *unit, trials []p.Trial, write, lock bool) error {
	// Within this single read, the assignment and current history field
	// are common to all its revisions. Always check each trial's original
	// payroll attribution, even where a post occurs more than once.
	checked := make(map[string]bool)
	for _, t := range trials {
		if !write && !lock && checked[t.Assignment] {
			if err := s.requireOriginal(ctx, u, t, false); err != nil {
				return err
			}
			continue
		}
		_, rights, e := s.assignmentRights(ctx, u, t.Assignment, lock && u.action == "settlement")
		// This assignment is already identified by a saved trial. A vanished
		// assignment is inconsistent evidence, not a discretionary history row.
		if e == st.PayAssignmentAbsent {
			return rightsFailure(e)
		}
		if e != nil {
			return e
		}
		if !rights.CanRead("history") {
			return forbidden()
		}
		if !write && !lock {
			checked[t.Assignment] = true
		}
		if e = s.requireOriginal(ctx, u, t, write); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) settlementInputs(ctx context.Context, u *unit, person string, calendar p.PayPeriod, prior p.Settlement, bonusOnly bool) ([]string, []c.BonusGrant, error) {
	var ids []string
	var grants []c.BonusGrant
	var e error
	if bonusOnly {
		all, err := s.PersonBonuses(ctx, person, monthPeriod(calendar.Month))
		if err != nil {
			return nil, nil, err
		}
		seen := map[string]bool{}
		for _, g := range all {
			if seen[g.ID] || g.Person != person {
				return nil, nil, conflict("奖金授予原件不完整")
			}
			seen[g.ID] = true
			if u.bonusCheck != nil && u.bonusCheck.next.ID == g.ID {
				if g != u.bonusCheck.before {
					return nil, nil, conflict("原授予已经变化")
				}
				g = u.bonusCheck.next
			}
			grants = append(grants, g)
		}
		grants, err = s.consumableBonuses(ctx, u, grants)
		if err != nil {
			return nil, nil, err
		}
		for _, g := range grants {
			ids = append(ids, g.Assignment)
		}
		if u.bonusCheck != nil && u.bonusCheck.next.ID != "" && !seen[u.bonusCheck.next.ID] {
			return nil, nil, conflict("缺少原授予")
		}
		for _, t := range prior.Trials {
			ids = append(ids, t.Assignment)
			for _, l := range t.Lines {
				if l.Bonus != nil && !seen[l.Bonus.ID] {
					return nil, nil, conflict("原采用的授予缺少有效来源")
				}
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		if u.action == "settlement" {
			for _, id := range ids {
				if err := tryBonusLock(ctx, u, "base-pay/term/"+s.Instance+"/"+id, false); err != nil {
					return nil, nil, err
				}
			}
		}
	} else {
		ids, e = s.settlementMembers(ctx, u, person, calendar, u.action == "settlement", prior.Trials...)
		if e != nil {
			return nil, nil, e
		}
	}
	return ids, grants, nil
}

func (s *Store) snapshot(ctx context.Context, u *unit, person, month, period string, prior p.Settlement, persist, bonusOnly bool) (out p.Settlement, err error) {
	ids, grants, e := s.settlementInputs(ctx, u, person, p.PayPeriod{ID: period, Month: month}, prior, bonusOnly)
	if e != nil {
		return out, e
	}
	if bonusOnly && u.action == "settlement" {
		// The person, configuration and all participating assignments are
		// locked now. Share only the attribution facts within this snapshot.
		u.bonusAssignments = make(map[choiceGroupKey][]a.PayrollAttribution, len(ids))
		if u.bonusCheck == nil {
			u.bonusPeriodIDs = ids
		}
	}
	if persist || u.bonusCheck != nil {
		if e := s.requirePreparation(ctx, u, month, prior, ids, grants, bonusOnly); e != nil {
			return out, e
		}
	}
	out = p.Settlement{ID: f.NewID(), Person: person, Period: period, Month: month, Previous: prior.ID, State: "PENDING", Operator: u.operator, Time: time.Now().UTC().Format(time.RFC3339Nano)}
	out.Candidate = out.ID
	out.BonusOnly = bonusOnly
	hasNewBonus := false
	for _, id := range ids {
		if u.action != "read" {
			if err := s.requirePeriodRun(ctx, u, id, month); err != nil {
				return out, err
			}
		}
		var trial p.Trial
		if bonusOnly {
			var added bool
			trial, added, e = s.separateBonusTrial(ctx, u, id, person, period, month, prior, grants, persist)
			hasNewBonus = hasNewBonus || added
		} else {
			var issue error
			trial, issue, e = s.calculate(ctx, u, id, period, f.NewID(), persist)
			if e == nil {
				e = issue
			}
		}
		if e != nil {
			return out, e
		}
		if bonusOnly && len(trial.Lines) == 0 {
			continue
		}
		out.Trials = append(out.Trials, trial)
	}
	if bonusOnly && !hasNewBonus && !prior.BonusOnly {
		return out, conflict(noPendingBonus)
	}
	if e = s.authorizeSettlement(ctx, u, out, u.action != "read", false); e != nil {
		return out, e
	}
	if persist || u.bonusCheck != nil {
		if e = s.requireSettlementScope(ctx, u, "seal", out); e != nil {
			return out, e
		}
	}
	if bonusOnly {
		if e = s.checkSeparate(ctx, u, &out, prior, persist, hasNewBonus); e != nil {
			return out, e
		}
		if u.bonusCheck != nil || e != nil {
			return out, e
		}
		return out, s.recheckCostAssignments(ctx, u)
	}
	tax, e := s.Tax.Current(ctx, person, month)
	if e != nil {
		return out, e
	}
	if tax == nil {
		return out, conflict("待补本期扣缴主体和适用税务评估")
	}
	obligation, e := s.Contributions.Current(ctx, person, month)
	if e != nil {
		return out, e
	}
	if s.RegularObligations != nil && obligation != nil {
		regular, e := s.RegularObligations(ctx, person, month, obligation.Revision)
		if e != nil {
			return out, e
		}
		if regular {
			return out, notRegular()
		}
	}
	if obligation == nil {
		return out, conflict("待补本期参缴义务")
	}
	// Batch-two open trials have no right to consume either half of a
	// separate award. A signed pair is usable only through checkSeparate.
	if s.BonusTax != nil {
		original, err := s.BonusTax.SeparateOriginal(ctx, tax.Revision)
		if err != nil {
			return out, err
		}
		if original.Pair != "" {
			return out, noEvidence()
		}
	}
	if s.BonusContributions != nil {
		original, err := s.BonusContributions.SeparateOriginal(ctx, obligation.Revision)
		if err != nil {
			return out, err
		}
		if original.Pair != "" {
			return out, noEvidence()
		}
	}
	if e = s.checkUnpairedHead(ctx, u, person, period, tax.Revision, obligation.Revision); e != nil {
		return out, e
	}
	for _, t := range out.Trials {
		// Every earning post must share the withholding responsibility. The
		// contribution declaration applies to its designated bearing post.
		checked := map[f.Period]bool{}
		for _, line := range t.Lines {
			if checked[line.Period] {
				continue
			}
			checked[line.Period] = true
			post, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, t.Assignment, line.From, u.today, false)
			if e != nil {
				return out, e
			}
			for _, basis := range []struct {
				role, entity, assignment string
				refs                     []string
			}{{"withholding", tax.Authority, tax.Assignment, tax.AuthorityRevisions}, {"contribution", obligation.Authority, obligation.Assignment, obligation.AuthorityRevisions}} {
				if basis.role == "contribution" && basis.assignment != t.Assignment {
					continue
				}
				facts, e := s.Purposes.CheckPurpose(ctx, u.cred, basis.entity, org.PurposeCheck{Role: basis.role, Period: line.Period, BU: post.BU, Location: post.Location})
				if e != nil {
					return out, e
				}
				for _, ref := range facts {
					if !slices.Contains(basis.refs, ref.PurposeVersion) || !slices.Contains(basis.refs, ref.Declaration) {
						return out, conflict("扣缴或参缴责任版本已变化，请重核税费依据")
					}
				}
			}
		}
	}
	out.Tax = p.StatutoryBasis{Revision: tax.Revision, RecordedAt: tax.RecordedAt, Authority: tax.Authority, Assignment: tax.Assignment, Amount: tax.AmountCents, Evidence: tax.Evidence, Kind: tax.BasisKind, Region: tax.Region}
	out.Contribution = p.StatutoryBasis{Revision: obligation.Revision, RecordedAt: obligation.RecordedAt, Authority: obligation.Authority, Assignment: obligation.Assignment, Amount: obligation.AmountCents, Employer: obligation.EmployerCents, Evidence: obligation.Evidence, Kind: obligation.BasisKind, Region: obligation.Region}
	if e = completeBalances(&out, &prior); e != nil {
		return out, e
	}
	if out.GrossCents != tax.GrossCents {
		return out, conflict("工资总额与适用税务评估不符，请重新评估")
	}
	return out, s.recheckCostAssignments(ctx, u)
}
func sameSettlementInputs(a, b p.Settlement) bool {
	// Receipt IDs are allocated per trial. Compare the frozen business inputs
	// and every line including zero amounts and rule/calendar/source references.
	for _, v := range []*p.Settlement{&a, &b} {
		v.ID = ""
		v.Candidate = ""
		v.Operator = ""
		v.Time = ""
		v.State = ""
		v.CanConfirm, v.CanCancel, v.CanPublish, v.NeedsRecalculation = false, false, false, false
		v.Trials = slices.Clone(v.Trials)
		for i := range v.Trials {
			v.Trials[i].ID = ""
			v.Trials[i].Submission = ""
		}
	}
	// Compare legacy originals on the evidence their writer actually stored.
	// Monetary lines still compare their exact group, membership, calendar and
	// source revisions. Both modern snapshots must match every regular segment.
	for i := range a.Trials {
		if i >= len(b.Trials) || a.Trials[i].Assignment != b.Trials[i].Assignment {
			return false
		}
		left, right := &a.Trials[i], &b.Trials[i]
		if left.Eligibility == nil || right.Eligibility == nil {
			// The pre-126 writer had no per-element record. Compare every original
			// amount, allocation, source and calendar that it did record.
			left.Eligibility, right.Eligibility = nil, nil
		}
		if len(left.Attributions) == 0 || len(right.Attributions) == 0 {
			left.Attributions, right.Attributions = nil, nil
		} else if a.BonusOnly && b.BonusOnly {
			// Separately paid bonus segments repeat the frozen bonus line.
			// Originals from before that annotation still have the same line.
			for _, t := range []*p.Trial{left, right} {
				t.Attributions = slices.DeleteFunc(slices.Clone(t.Attributions), func(part p.AttributionSegment) bool { return part.BonusGrant != "" })
			}
		}
		if len(left.Attributions) == len(right.Attributions) {
			left.Attributions = slices.Clone(left.Attributions)
			right.Attributions = slices.Clone(right.Attributions)
			for j, old := range left.Attributions {
				if old.CalendarRevision == "" || right.Attributions[j].CalendarRevision == "" {
					left.Attributions[j].CalendarRevision, right.Attributions[j].CalendarRevision = "", ""
				}
			}
		}
	}
	x, e := json.Marshal(a)
	y, err := json.Marshal(b)
	return e == nil && err == nil && bytes.Equal(x, y)
}
func receipt[T any](ctx context.Context, s *Store, u *unit, key, path string, body any, write func() (T, error)) (T, error) {
	var zero T
	if err := s.lockPayrollRequest(ctx, u, key, true); err != nil {
		return zero, err
	}
	return dbtx.RecordedCommand(ctx, pgx.Identifier{"payroll", "settlement_receipt"}, s.Instance, u.subject, key, path, body, readSettlementReceipt, saveSettlementReceipt, write)
}

func (s *Store) SettlementAction(ctx context.Context, cred f.Credentials, id, action, key string, in p.SettlementCommand) (out p.Settlement, err error) {
	regular := in.Proposal != "" || in.Revision != "" || in.Assessment != "" || in.Member != ""
	if regular && (action != "prepare" || in.BonusOnly || !f.ValidID(in.Proposal) || !f.ValidID(in.Revision) || !f.ValidID(in.Assessment) || !f.ValidID(in.Member)) {
		return out, invalid("请核对拟发清单与评估原号")
	}
	if !f.ValidID(in.Period) || (action != "prepare" && !f.ValidID(in.Candidate)) || action == "prepare" && in.Candidate != "" {
		return out, invalid("请选择工资期及所办候选")
	}
	err = s.within(ctx, cred, "settlement", func(ctx context.Context, u *unit) error {
		term, _, e := s.assignmentRights(ctx, u, id, false)
		if e != nil {
			return e
		}
		month, e := s.periodMonth(ctx, u, in.Period)
		if e != nil {
			return e
		}
		if e = dbtx.Lock(ctx, "payroll/settle/"+s.Instance+"/"+term.Person+"/"+in.Period); e != nil {
			return e
		}
		written := false
		out, e = receipt(ctx, s, u, key, action+"/"+id, in, func() (v p.Settlement, e error) {
			written = true
			head, e := s.settlementHead(ctx, u, term.Person, in.Period)
			if e != nil {
				return v, e
			}
			if action == "prepare" {
				if regular {
					return s.prepareRegular(ctx, u, id, term.Person, head, in)
				}
				v, e = s.snapshot(ctx, u, term.Person, month, in.Period, head, true, in.BonusOnly)
				if e != nil {
					return v, e
				}
				if head.ID != "" {
					base := head
					base.BonusOnly = v.BonusOnly
					base.Previous = v.Previous
					base.GrossDelta = v.GrossDelta
					base.NetDelta = v.NetDelta
					base.Earnings = sortedBalances(base.Earnings, base.Earnings)
					base.Net = sortedBalances(base.Net, base.Net)
					same, err := s.sameSettlementBasis(ctx, base, v)
					if err != nil {
						return v, err
					}
					if same {
						return v, conflict("来源、工资及税费均无变化")
					}
				}
				_, e = u.tx.Exec(ctx, insertCandidate, s.Instance, v.ID, v.Period, v.Person, v)
				if e == nil && v.BonusOnly {
					e = s.saveWageReview(ctx, u, action, v)
				}
				return v, e
			}
			var completed bool
			e = u.tx.QueryRow(ctx, `SELECT payroll.candidate_original_result(c.instance_id,c.id), EXISTS(SELECT FROM payroll.sealed_result r WHERE r.instance_id=c.instance_id AND r.candidate_id=c.id)
      OR EXISTS(SELECT FROM payroll.candidate_cancellation x WHERE (x.instance_id,x.id)=(c.instance_id,c.id))
      FROM payroll.settlement_candidate c WHERE c.instance_id=$1 AND c.id=$2 AND c.period_id=$3 AND c.person_id=$4`, s.Instance, in.Candidate, in.Period, term.Person).Scan(&v, &completed)
			if errors.Is(e, pgx.ErrNoRows) {
				return v, missing()
			}
			if e != nil {
				return v, e
			}
			if action == "confirm" && !v.BonusOnly {
				if _, e = s.periodCandidates(ctx, u, p.PayPeriod{ID: in.Period, Month: month}, term.Person, true, slices.Concat(v.Trials, head.Trials)...); e != nil {
					return v, e
				}
			}
			if e = s.authorizeSettlementCommand(ctx, u, v, action); e != nil {
				return v, e
			}
			if completed {
				return v, conflict("所选候选已办理")
			}
			if action == "cancel" {
				link, err := s.regularLink(ctx, u, v.ID)
				if err != nil {
					return v, err
				}
				if link.proposal != "" {
					plan, err := s.proposal(ctx, link.proposal, link.revision)
					if err != nil {
						return v, err
					}
					if plan.Assignment != id || plan.Person != term.Person || plan.Period != in.Period {
						return v, missing()
					}
				}
				v.State = "CANCELLED"
				_, e = u.tx.Exec(ctx, "INSERT INTO payroll.candidate_cancellation(instance_id,id,subject_id) VALUES($1,$2,$3)", s.Instance, v.ID, u.subject)
				return v, e
			}
			if action != "confirm" {
				return v, invalid("工资办理动作无效")
			}
			link, e := s.regularLink(ctx, u, v.ID)
			if e != nil {
				return v, e
			}
			if link.proposal != "" {
				return s.confirmRegular(ctx, u, id, v, head, link)
			}
			// Only the candidate and its authorized predecessor can explain
			// this refusal. A newer head may cover a different pay group.
			if v.Previous == head.ID && openOnlyBatch2(v, head) {
				return v, conflict("本批新增计薪规则、一次输入及福利扣费仅作开放核对")
			}
			if !v.BonusOnly {
				return v, notRegular()
			}
			if v.Previous != head.ID {
				return v, conflict("上一确认结果已变化，请重新核算")
			}
			checked, e := s.snapshot(ctx, u, term.Person, month, in.Period, head, false, v.BonusOnly)
			if e != nil {
				return v, e
			}
			if e = s.statutoryTimes(ctx, u, &v); e != nil {
				return v, e
			}
			same, e := s.sameSettlementBasis(ctx, v, checked)
			if e != nil {
				return v, e
			}
			if !same {
				return v, conflict("工资、日历或来源已变化，请重新核算")
			}
			ready, e := s.candidateTrialsReady(ctx, u, v, true)
			if e != nil {
				return v, e
			}
			if !ready {
				return v, conflict("原试算已取消或需重新计算")
			}
			v.ID = f.NewID()
			v.State = "SEALED"
			v.Operator = u.operator
			v.Time = time.Now().UTC().Format(time.RFC3339Nano)
			e = s.seal(ctx, u, v)
			if e == nil && v.BonusOnly {
				e = s.saveWageReview(ctx, u, action, v)
			}
			return v, e
		})
		if e != nil {
			return e
		}
		// lockPayrollRequest already checked the recorded action, its scope
		// and every original before comparing the digest. Only a fresh write
		// needs its resulting originals authorized here.
		if written {
			if e = s.authorizeSettlementCommand(ctx, u, out, action); e != nil {
				return e
			}
		}
		if e = s.statutoryTimes(ctx, u, &out); e != nil {
			return e
		}
		return s.projectSettlement(ctx, u, &out)
	})
	return committedResult(out, err)
}

func openOnlyBatch2(candidate, prior p.Settlement) bool {
	if candidate.BonusOnly {
		return false
	}
	usesBatch2 := func(trial p.Trial) bool {
		return slices.ContainsFunc(trial.CalculationDecisions, func(decision p.CalculationDecision) bool {
			return decision.InputRevision != "" || decision.AdoptedAmountAffected
		}) || slices.ContainsFunc(trial.Lines, func(line p.Line) bool {
			return line.Benefit != nil || line.Calculation != nil
		})
	}
	return slices.ContainsFunc(candidate.Trials, usesBatch2) || slices.ContainsFunc(prior.Trials, usesBatch2)
}
func (s *Store) seal(ctx context.Context, u *unit, v p.Settlement) error {
	_, e := u.tx.Exec(ctx, insertSeal, s.Instance, v.ID, v.Period, v.Person, v.Candidate, v.Previous, v)
	if e != nil {
		return e
	}
	if e = s.consumeBonuses(ctx, u, v); e != nil {
		return e
	}
	if e = s.Tax.Adopt(ctx, v.Person, v.Month, v.Tax.Revision, v.ID, v.Previous, v.GrossCents); e != nil {
		return e
	}
	if e = s.Contributions.Adopt(ctx, v.Person, v.Month, v.Contribution.Revision, v.ID, v.Previous, v.GrossCents); e != nil {
		return e
	}
	for _, trial := range v.Trials {
		for _, line := range trial.Lines {
			b := line.Allowance
			if b == nil || b.Entitlement != "PERSON" || line.Frequency != "MONTH" {
				continue
			}
			_, e = u.tx.Exec(ctx, `INSERT INTO payroll.formal_allowance(instance_id,source_id,purpose,entitlement_month,person_id,original_result)
    VALUES($1,$2,'RECURRING_ALLOWANCE',$3,$4,$5) ON CONFLICT DO NOTHING`, s.Instance, b.Source, b.Month+"-01", v.Person, v.ID)
			if e != nil {
				return e
			}
			var same bool
			e = u.tx.QueryRow(ctx, `SELECT a.person_id=$4 AND r.period_id=$5 FROM payroll.formal_allowance a JOIN payroll.sealed_result r ON (r.instance_id,r.id)=(a.instance_id,a.original_result)
       WHERE a.instance_id=$1 AND a.source_id=$2 AND a.entitlement_month=$3 AND a.purpose='RECURRING_ALLOWANCE'`, s.Instance, b.Source, b.Month+"-01", v.Person, v.Period).Scan(&same)
			if e != nil {
				return e
			}
			if !same {
				return conflict("此项津贴本月已有正式采用")
			}
		}
	}
	return s.publishSettlement(ctx, u, v)
}
func (s *Store) publishSettlement(ctx context.Context, u *unit, v p.Settlement) error {
	var e error
	for _, n := range v.Net {
		if n.Delta == 0 {
			continue
		}
		if _, e = u.tx.Exec(ctx, "INSERT INTO payroll.payable(instance_id,id,result_id,assignment_id,payer_id,delta_cents) VALUES($1,$2,$3,$4,$5,$6)", s.Instance, f.NewID(), v.ID, n.Assignment, n.Payer, n.Delta); e != nil {
			return e
		}
	}
	_, e = u.tx.Exec(ctx, "INSERT INTO payroll.settlement_outbox(instance_id,result_id) VALUES($1,$2)", s.Instance, v.ID)
	return e
}
