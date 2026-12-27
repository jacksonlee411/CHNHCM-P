package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.Proposals = (*Store)(nil)

type proposalState struct {
	p.Proposal
	Month, Authority, Contribution, ContributionAssignment string
	Original                                               []p.Trial
	Members                                                []incomeSource
	MemberIDs                                              []string
}

func (s *Store) proposal(ctx context.Context, id, revision string) (proposalState, error) {
	var v proposalState
	if !f.ValidID(id) || !f.ValidID(revision) {
		return v, missing()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, err
	}
	err = tx.QueryRow(ctx, `SELECT q.id::text,q.revision::text,q.person_id::text,q.assignment_id::text,q.period_id::text,to_char(m.month,'YYYY-MM'),
 q.authority_id::text,coalesce(q.previous_result::text,''),to_char(q.planned_date,'YYYY-MM-DD'),q.planned_order,
 q.contribution_revision::text,q.contribution_assignment::text,q.gross,q.personal,to_jsonb(q.recorded_at)#>>'{}'
 FROM payroll.income_proposal q JOIN payroll.pay_period m ON (m.instance_id,m.id)=(q.instance_id,q.period_id)
 WHERE q.instance_id=$1 AND q.id=$2 AND q.revision=$3`, s.Instance, id, revision).Scan(&v.ID, &v.Revision, &v.Person, &v.Assignment, &v.Period, &v.Month, &v.Authority, &v.Previous, &v.PlannedDate, &v.Order, &v.Contribution, &v.ContributionAssignment, &v.Gross, &v.Personal, &v.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, missing()
	}
	if err != nil {
		return v, err
	}
	prepared := s.sealPlan(ctx, tx, id, revision)
	projection := "payroll.trial_original_result(t.instance_id,t.id)"
	if prepared != nil {
		projection = "t.id::text"
	}
	rows, err := tx.Query(ctx, `SELECT `+projection+`,t.status,t.period_id::text
 FROM payroll.income_trial i JOIN payroll.trial t ON (i.instance_id,i.trial_id,i.assignment_id)=(t.instance_id,t.id,t.assignment_id)
 WHERE i.instance_id=$1 AND i.proposal_id=$2 ORDER BY i.position`, s.Instance, id)
	if err != nil {
		return v, err
	}
	v.Original, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.Trial, error) {
		trial, e := prepared.readTrial(row)
		v.Trials = append(v.Trials, trial.ID)
		return trial, e
	})
	if err != nil {
		return v, err
	}
	rows, err = tx.Query(ctx, `SELECT id::text,trial_id::text,line_number,kind,source_id::text,source_revision::text,assignment_id::text,payer_id::text,
 to_char(lower(period),'YYYY-MM-DD'),to_char(upper(period),'YYYY-MM-DD'),item,cents
 FROM payroll.income_member WHERE instance_id=$1 AND proposal_id=$2 ORDER BY assignment_id,line_number`, s.Instance, id)
	if err != nil {
		return v, err
	}
	v.Members, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (incomeSource, error) {
		var member string
		var m incomeSource
		e := row.Scan(&member, &m.Trial, &m.Number, &m.Kind, &m.ID, &m.Revision, &m.Assignment, &m.Payer, &m.Period.From, &m.Period.Until, &m.Item, &m.Cents)
		v.MemberIDs = append(v.MemberIDs, member)
		if m.Kind == "add" {
			v.Additional = append(v.Additional, m.ID)
		}
		return m, e
	})
	if err == nil && (len(v.Original) == 0 || len(v.Members) == 0) {
		return v, notRegular()
	}
	return v, err
}

// IncomePlanMatches checks only the immutable identity of a proposal.
// Never resolve a foreign plan's status or its protected source rows.
func (s *Store) IncomePlanMatches(ctx context.Context, plan tax.Plan) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.income_proposal
 WHERE instance_id=$1 AND id=$2 AND revision=$3 AND person_id=$4 AND authority_id=$5 AND assignment_id=$6)`,
		s.Instance, plan.ID, plan.Revision, plan.Person, plan.Authority, plan.Assignment).Scan(&ok)
	return ok, err
}

// ProtectedIncome is an internal port for M11. The caller authorizes the
// resolved person and withholding scope before exposing any information.
func (s *Store) ProtectedIncome(ctx context.Context, id, revision string) (tax.Plan, error) {
	v, err := s.proposal(ctx, id, revision)
	if err != nil {
		return tax.Plan{}, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return tax.Plan{}, err
	}
	u := &unit{tx: tx}
	if err = s.protectEarnings(ctx, u, v.Original); err != nil {
		return tax.Plan{}, err
	}
	if err = s.checkOriginalPayers(ctx, u, v.Original); err != nil {
		return tax.Plan{}, err
	}
	for _, trial := range v.Original {
		if err = s.checkEarnedSources(ctx, u, trial); err != nil {
			return tax.Plan{}, err
		}
	}
	return buildProtectedIncome(v, false)
}

// CheckIncomeCollection is called only for a new evaluation or commitment.
// The contribution owner has checked the person, month and predecessor.
func (s *Store) CheckIncomeCollection(q contrib.QuoteResult, previous int64) error {
	return checkPayrollBalance(q, previous)
}

func buildProtectedIncome(v proposalState, adopted bool) (tax.Plan, error) {
	out := tax.Plan{ID: v.ID, Revision: v.Revision, Person: v.Person, Period: v.Period, Month: v.Month, PlannedDate: v.PlannedDate, Order: v.Order, Authority: v.Authority,
		Assignment: v.Assignment, ContributionRevision: v.Contribution, Previous: v.Previous, Personal: v.Personal}
	for _, t := range v.Original {
		if t.Status != "READY" && !(adopted && (t.Status == "STALE" || t.Status == "CANCELLED")) || t.Person != v.Person || t.PeriodID != v.Period || !supportedDecisions(t) {
			return tax.Plan{}, notRegular()
		}
		out.Assignments = append(out.Assignments, t.Assignment)
	}
	left := v.Gross
	social := v.Personal
	for i, line := range v.Members {
		if line.Kind == "benefit" {
			if line.Cents <= 0 || line.Cents > social {
				return tax.Plan{}, notRegular()
			}
			social -= line.Cents
			out.Debits = append(out.Debits, tax.NetTransfer{Assignment: line.Assignment, Payer: line.Payer, Cents: line.Cents})
			continue
		}
		if line.Cents > left {
			return tax.Plan{}, notRegular()
		}
		left -= line.Cents
		out.Lines = append(out.Lines, tax.PlanLine{ID: v.MemberIDs[i], Revision: line.Revision, Assignment: line.Assignment, Payer: line.Payer, Cents: line.Cents})
	}
	if social > 0 {
		assignment := v.ContributionAssignment
		out.Debits = append(out.Debits, tax.NetTransfer{Assignment: assignment, Cents: social})
	}
	if left != 0 {
		return tax.Plan{}, notRegular()
	}
	return out, nil
}

func (s *Store) proposalRead(ctx context.Context, u *unit, assignment, id, rev string) (p.Proposal, error) {
	v, err := s.proposal(ctx, id, rev)
	if err != nil {
		return p.Proposal{}, err
	}
	if v.Assignment != assignment {
		return p.Proposal{}, missing()
	}
	snap := p.Settlement{Person: v.Person, Period: v.Period, Month: v.Month, Previous: v.Previous, Trials: v.Original}
	if err = s.authorizeSettlement(ctx, u, snap, u.action != "read", u.action != "read"); err != nil {
		return p.Proposal{}, err
	}
	// Projection must not alter the original used for assessment and sealing.
	v.Additional = nil
	for _, m := range v.Members {
		if m.Kind != "add" {
			continue
		}
		ok, err := s.readCalculationInput(ctx, u, m.ID, m.Revision)
		if err != nil {
			return p.Proposal{}, err
		}
		if ok {
			v.Additional = append(v.Additional, m.ID)
		}
	}
	return v.Proposal, nil
}
func (s *Store) OriginalProposal(ctx context.Context, cred f.Credentials, assignment, id, rev string, passive bool) (out p.Proposal, err error) {
	err = s.withSession(ctx, cred, "read", passive, func(ctx context.Context, u *unit) error {
		var e error
		out, e = s.proposalRead(ctx, u, assignment, id, rev)
		return e
	})
	return readOriginalResult(out, err)
}

func (s *Store) saveProposal(ctx context.Context, u *unit, v proposalState) error {
	_, err := u.tx.Exec(ctx, `INSERT INTO payroll.income_proposal(instance_id,id,revision,person_id,period_id,assignment_id,authority_id,previous_result,
 planned_date,planned_order,contribution_revision,gross,personal,subject_id,contribution_assignment)
 VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,'')::uuid,$9,$10,$11,$12,$13,$14,$15)`, s.Instance, v.ID, v.Revision, v.Person, v.Period, v.Assignment, v.Authority, v.Previous, v.PlannedDate, v.Order, v.Contribution, v.Gross, v.Personal, u.subject, v.ContributionAssignment)
	if err != nil {
		return err
	}
	for i, t := range v.Original {
		if _, err = u.tx.Exec(ctx, `INSERT INTO payroll.income_trial(instance_id,proposal_id,position,assignment_id,trial_id)
 VALUES($1,$2,$3,$4,$5)`, s.Instance, v.ID, i+1, t.Assignment, t.ID); err != nil {
			return err
		}
	}
	for _, m := range v.Members {
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.income_member(instance_id,id,proposal_id,trial_id,line_number,kind,source_id,source_revision,assignment_id,payer_id,period,item,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,daterange($11::date,$12::date,'[)'),$13,$14)`, s.Instance, f.NewID(), v.ID, m.Trial, m.Number, m.Kind, m.ID, m.Revision, m.Assignment, m.Payer, m.Period.From, m.Period.Until, m.Item, m.Cents)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) proposeBasis(ctx context.Context, u *unit, v *proposalState, head p.Settlement, confirming bool) (issueBasis, contrib.QuoteResult, error) {
	var b issueBasis
	var q contrib.QuoteResult
	if s.RegularContributions == nil || v.Previous != head.ID {
		return b, q, notRegular()
	}
	members, err := s.settlementMembers(ctx, u, v.Person, p.PayPeriod{ID: v.Period, Month: v.Month}, true, head.Trials...)
	if err != nil {
		return b, q, err
	}
	return s.proposeWithMembers(ctx, u, v, head, confirming, members)
}

// members is the complete, locked selection from this transaction only.
func (s *Store) proposeWithMembers(ctx context.Context, u *unit, v *proposalState, head p.Settlement, confirming bool, members []string) (issueBasis, contrib.QuoteResult, error) {
	var b issueBasis
	var q contrib.QuoteResult
	var err error
	if s.BalancePosts == nil {
		return b, q, notRegular()
	}
	spans, e := s.BalancePosts.StatutoryPeriods(ctx, v.Person, monthPeriod(v.Month))
	if e != nil {
		return b, q, e
	}
	if len(spans) == 0 {
		return b, q, notRegular()
	}
	for _, span := range spans {
		if span.Person != v.Person || !slices.Contains(members, span.Assignment) {
			return b, q, notRegular()
		}
	}
	if !slices.Contains(members, v.Assignment) || len(members) != len(v.Trials) {
		return b, q, notRegular()
	}
	ids := slices.Clone(v.Trials)
	slices.Sort(ids)
	if len(slices.Compact(ids)) != len(v.Trials) {
		return b, q, notRegular()
	}
	trials := map[string]p.Trial{}
	for _, id := range ids {
		if !f.ValidID(id) {
			return b, q, notRegular()
		}
		var t p.Trial
		err = u.tx.QueryRow(ctx, `SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial
 WHERE instance_id=$1 AND id=$2 AND period_id=$3 AND assignment_id=ANY($4::uuid[]) FOR SHARE`, s.Instance, id, v.Period, members).Scan(&t, &t.Status, &t.PeriodID)
		if errors.Is(err, pgx.ErrNoRows) {
			return b, q, notRegular()
		}
		if err != nil {
			return b, q, err
		}
		if t.Status != "READY" || t.ID != id || trials[t.Assignment].ID != "" {
			return b, q, notRegular()
		}
		trials[t.Assignment] = t
	}
	original := p.Settlement{Person: v.Person, Period: v.Period, Month: v.Month, Previous: head.ID}
	current := original
	for _, id := range members {
		t := trials[id]
		if t.ID == "" || t.Person != v.Person {
			return b, q, notRegular()
		}
		original.Trials = append(original.Trials, t)
		// A new proposal in a group item immediately follows its own
		// locked trial. Compare the exact stored original with the just-run
		// in-memory result. No reuse for a selected proposal, a later step
		// or confirmation. Retain the complete source and authority checks.
		check, fresh := u.freshTrials[t.ID]
		if fresh && !confirming && u.segment != nil && check.Assignment == id && check.Person == v.Person && check.PeriodID == v.Period && check.ID == t.ID && check.Status == "READY" {
			current.Trials = append(current.Trials, check)
			continue
		}
		check, issue, e := s.calculateTrial(ctx, u, id, v.Period, f.NewID(), false, confirming)
		if e != nil {
			return b, q, e
		}
		if issue != nil {
			return b, q, issue
		}
		current.Trials = append(current.Trials, check)
	}
	if err = s.authorizeSettlement(ctx, u, original, !confirming, !confirming); err != nil {
		return b, q, err
	}
	same, err := s.sameSettlementBasis(ctx, original, current)
	if err != nil {
		return b, q, err
	}
	if !same {
		return b, q, notRegular()
	}
	v.Original = original.Trials
	prior := head
	if head.ID != "" && head.GrossCents == 0 {
		var offset bool
		if err = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.regular_reversal WHERE instance_id=$1 AND successor_id=$2)", s.Instance, head.ID).Scan(&offset); err != nil {
			return b, q, err
		}
		if !offset {
			return b, q, notRegular()
		}
		prior = p.Settlement{}
		original.Previous = ""
	}
	b, err = s.issue(ctx, u, original, prior, v.Additional)
	if err != nil {
		return b, q, err
	}
	if !slices.ContainsFunc(b.Current, func(t p.Trial) bool { return t.Assignment == v.Assignment }) {
		return b, q, notRegular()
	}
	v.Authority, err = s.verifyTrialPayers(ctx, u, *v, false)
	if err != nil {
		return b, q, err
	}
	// Check the selected revision at the contribution lock position.
	// Once the scope was proved stale there is no need to quote it.
	// Never interpret a failed dependency by its status or public code.
	if confirming && v.Contribution != "" {
		now, e := s.Contributions.Current(ctx, v.Person, v.Month)
		if e != nil {
			return b, q, e
		}
		if now != nil && f.ValidID(now.Revision) && now.Revision != v.Contribution {
			return b, q, notRegular()
		}
	}
	request := contrib.QuoteRequest{Purpose: "payroll", Person: v.Person, Month: v.Month, Assignments: members, Expected: v.Contribution}
	contributions := s.RegularContributions(u.guard)
	if u.segment != nil {
		source, ok := contributions.(contrib.PayrollQuoter)
		if !ok {
			return b, q, missing()
		}
		var exists bool
		q, exists, err = source.PayrollQuote(ctx, request)
		if err == nil && !exists {
			return b, q, noGroupObligation
		}
	} else {
		q, err = contributions.Quote(ctx, request)
	}
	if err != nil {
		return b, q, err
	}
	if prior.ID != "" && (head.Contribution.Revision != q.Obligation.Revision || head.Tax.Authority != v.Authority) {
		return b, q, notRegular()
	}
	if err = checkPayrollBalance(q, head.Contribution.Amount); err != nil {
		return b, q, err
	}
	personal := q.Obligation.AmountCents - head.Contribution.Amount
	if personal < 0 || personal >= b.Gross-b.Benefit {
		return b, q, notRegular()
	}
	if v.Contribution != "" && (v.ContributionAssignment != q.Obligation.Assignment || v.Gross != b.Gross || v.Personal != personal+b.Benefit || !slices.Equal(v.Members, b.Sources)) {
		return b, q, notRegular()
	}
	v.ContributionAssignment = q.Obligation.Assignment
	v.Gross, v.Personal, v.Contribution, v.Members = b.Gross, personal+b.Benefit, q.Obligation.Revision, b.Sources
	return b, q, s.recheckCostAssignments(ctx, u)
}

func (s *Store) Propose(ctx context.Context, cred f.Credentials, assignment, key string, in p.ProposalCommand) (out p.Proposal, err error) {
	if !f.ValidID(key) || !f.ValidID(assignment) || !f.ValidID(in.Period) || !f.ValidDate(in.PlannedDate) || in.Order < 1 || len(in.Trials) == 0 || in.Previous != "" && !f.ValidID(in.Previous) {
		return out, notRegular()
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(append([]byte("proposal/"+assignment+"/"), raw...))
	err = s.within(ctx, cred, "settlement", func(ctx context.Context, u *unit) error {
		term, _, e := s.assignmentRights(ctx, u, assignment, false)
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
		if e = s.lockPayrollRequest(ctx, u, key, false); e != nil {
			return e
		}
		var id, rev string
		var saved []byte
		e = u.tx.QueryRow(ctx, `SELECT original_id::text,revision::text,digest FROM payroll.regular_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&id, &rev, &saved)
		if errors.Is(e, pgx.ErrNoRows) {
			head, e := s.settlementHead(ctx, u, term.Person, in.Period)
			if e != nil {
				return e
			}
			v := proposalState{Proposal: p.Proposal{ID: f.NewID(), Revision: f.NewID(), Person: term.Person, Assignment: assignment, ProposalCommand: in}, Month: month}
			if _, _, e = s.proposeBasis(ctx, u, &v, head, false); e != nil {
				return e
			}
			if e = s.saveProposal(ctx, u, v); e != nil {
				return e
			}
			id, rev = v.ID, v.Revision
			_, e = u.tx.Exec(ctx, `INSERT INTO payroll.regular_receipt(instance_id,subject_id,request_id,digest,kind,action,original_id,revision)
 VALUES($1,$2,$3,$4,'proposal','create',$5,$6)`, s.Instance, u.subject, key, digest[:], id, rev)
			if e != nil {
				return e
			}
		} else if e != nil {
			return e
		} else if !bytes.Equal(saved, digest[:]) {
			return notRegular()
		}
		out, e = s.proposalRead(ctx, u, assignment, id, rev)
		return e
	})
	return committedResult(out, err)
}

// CheckIncomeAdoption is internal to a tax-ledger check. It discloses no
// wage fields and cannot renew a reversed or replaced original.
func (s *Store) CheckIncomeAdoption(ctx context.Context, g a.Guard, result string) error {
	return s.checkIncomeAdoption(ctx, g, result, false)
}

// CheckIncomeReversal verifies the frozen evidence of the pending result.
// It cannot authorize a new adoption, payment or cost posting.
func (s *Store) CheckIncomeReversal(ctx context.Context, g a.Guard, result string) error {
	return s.checkIncomeAdoption(ctx, g, result, true)
}
func (s *Store) checkIncomeAdoption(ctx context.Context, g a.Guard, result string, reversing bool) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var id, revision string
	var reversed bool
	err = tx.QueryRow(ctx, `SELECT p.id::text,p.revision::text,
 EXISTS(SELECT FROM payroll.regular_reversal x WHERE x.instance_id=r.instance_id AND x.original_id=r.result_id)
 FROM payroll.regular_seal r JOIN payroll.income_proposal p ON (r.instance_id,r.proposal_id)=(p.instance_id,p.id)
 WHERE r.instance_id=$1 AND r.result_id=$2`, s.Instance, result).Scan(&id, &revision, &reversed)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing()
	}
	if err != nil {
		return err
	}
	v, err := s.proposal(ctx, id, revision)
	if err != nil {
		return err
	}
	u := &unit{tx: tx, guard: g}
	if err = s.protectEarnings(ctx, u, v.Original); err != nil {
		return err
	}
	if _, err = buildProtectedIncome(v, true); err != nil {
		return err
	}
	if _, err = s.verifyTrialPayers(ctx, u, v, reversing); err != nil {
		if !IsIncomeSourceChanged(err) {
			return err
		}
		reversed = true
	}
	for _, trial := range v.Original {
		if trial.Status == "CANCELLED" {
			reversed = true
		}
		if err = s.checkEarnedSources(ctx, u, trial); err != nil {
			if !IsIncomeSourceChanged(err) {
				return err
			}
			reversed = true
		}
	}
	if reversed {
		return incomeSourceChanged()
	}
	return nil
}

// IncomeChoices is only called after M11 has checked the withholding scope
// and actual person. It never exposes wage amounts, lines or trial sources.
func (s *Store) IncomeChoices(ctx context.Context, person, authority, assignment, day string) ([]tax.Choice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,revision::text,assignment_id::text,to_char(planned_date,'YYYY-MM-DD')
 FROM payroll.income_proposal q WHERE instance_id=$1 AND person_id=$2 AND authority_id=$3 AND planned_date=$4
 AND ($5::text='' OR assignment_id=nullif($5,'')::uuid)
 AND NOT EXISTS(SELECT FROM payroll.regular_seal r WHERE r.instance_id=q.instance_id AND r.proposal_id=q.id)
 ORDER BY planned_order,id`, s.Instance, person, authority, day, assignment)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (tax.Choice, error) {
		v := tax.Choice{Kind: "proposal", Person: person, Authority: authority}
		e := row.Scan(&v.ID, &v.Revision, &v.Assignment, &v.Label)
		v.Code = v.ID
		return v, e
	})
}

// Formal wages accept either a full first collection or the exact previous
// payroll collection. A different creditor or reservation requires review.
func checkPayrollBalance(q contrib.QuoteResult, previous int64) error {
	left, carried := q.Obligation.AmountCents, previous
	if left < 0 || previous < 0 || previous != 0 && previous != left || len(q.Lines) == 0 {
		return notRegular()
	}
	for _, l := range q.Lines {
		if l.CollectedCents != 0 || l.ReservedCents != 0 || l.ExcessCents != 0 || l.Proof.Status == "unknown" ||
			l.EmployeeCents < 0 || l.EmployeeCents > left || l.PayrollCents < 0 || l.PayrollCents > carried ||
			l.EmployeeCents-l.PayrollCents != l.AvailableCents || l.AvailableCents < 0 {
			return notRegular()
		}
		left -= l.EmployeeCents
		carried -= l.PayrollCents
	}
	if carried != 0 || left != 0 {
		return notRegular()
	}
	return nil
}

var noGroupObligation = errors.New("缺本期参缴义务")
