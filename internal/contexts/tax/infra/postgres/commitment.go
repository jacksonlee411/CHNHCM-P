package postgres

import (
	"bytes"
	"context"
	"math"

	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var _ p.RegularService = (*RegularStore)(nil)

func checkTransfers(lines []p.NetTransfer, net int64) error {
	var sum int64
	seen := map[[2]string]bool{}
	for _, line := range lines {
		k := [2]string{line.Assignment, line.Payer}
		if !f.ValidID(line.Assignment) || !f.ValidID(line.Payer) || seen[k] || line.Cents <= 0 || line.Cents > math.MaxInt64-sum {
			return pending()
		}
		sum += line.Cents
		seen[k] = true
	}
	if sum != net || net <= 0 {
		return pending()
	}
	return nil
}

func (s *RegularStore) Commit(ctx context.Context, in p.CommitRequest) (p.Commitment, error) {
	var empty p.Commitment
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	if err = checkTransfers(in.Transfers, in.Net); err != nil {
		return empty, err
	}
	a, err := s.OriginalAssessment(ctx, in.ID)
	if err != nil {
		return empty, err
	}
	if a != in.AssessmentRef || !f.ValidID(in.Result) {
		return empty, pending()
	}
	b, err := s.reassess(ctx, a)
	if err != nil {
		return empty, err
	}
	plan := b.Plan
	if err = validateTransfers(plan, a.Tax, in.Transfers); err != nil {
		return empty, err
	}
	if in.Previous != plan.Previous || in.Person != plan.Person || in.Period != plan.Period ||
		in.Gross != b.Output.Gross || in.Personal != plan.Personal || in.Net != in.Gross-in.Personal-a.Tax || a.Tax != b.Output.Tax || a.MonthTax != b.PriorTax+a.Tax {
		return empty, pending()
	}
	id := f.NewID()
	tag, err := tx.Exec(ctx, `INSERT INTO tax.promise(instance_id,id,revision,result_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, s.Instance, id, in.ID, in.Result)
	if err != nil {
		return empty, err
	}
	if tag.RowsAffected() != 1 {
		return empty, pending()
	}
	for _, t := range in.Transfers {
		_, err = tx.Exec(ctx, `INSERT INTO tax.promise_payee(instance_id,commitment_id,assignment_id,payer_id,cents,line_id) VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, id, t.Assignment, t.Payer, t.Cents, f.NewID())
		if err != nil {
			return empty, err
		}
	}
	if err = s.commitEvent(ctx, plan.Person, plan.Month, in.Result, in.Previous, plan.Authority, a.ID, a.MonthTax, a.Tax); err != nil {
		return empty, err
	}
	return s.OriginalCommitment(ctx, id)
}

func (s *RegularStore) commitEvent(ctx context.Context, person, month, result, previous, authority, revision string, amount, delta int64) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO tax.commitment(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents)
 VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, s.Instance, person, month+"-01", result, previous, authority, revision, amount, delta)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pending()
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.settlement_outbox(instance_id,result_id,source_revision) VALUES($1,$2,$3)`, s.Instance, result, revision)
	return err
}

func (s *RegularStore) forResult(ctx context.Context, result string) (accountState, anchor, error) {
	var l accountState
	var a anchor
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return l, a, err
	}
	var id string
	var cumulative d.Totals
	err = tx.QueryRow(ctx, `SELECT `+anchorColumns+`,a.ledger_id::text,a.exempt,a.additional,a.other_amount,a.relief
 FROM tax.promise c `+anchorAssessment+`
 WHERE c.instance_id=$1 AND c.result_id=$2`, s.Instance, result).Scan(append(a.fields(), &id, &cumulative.Exempt, &cumulative.Additional, &cumulative.Other, &cumulative.Relief)...)
	if err != nil {
		return l, a, originalError(err)
	}
	l, err = s.lockLedger(ctx, id, 0)
	if err == nil && a.base == l.Version {
		prior := d.Totals{Exempt: l.Exempt, Additional: l.Additional, Other: l.Other, Relief: l.Relief}
		var ok bool
		a.deductionDelta, ok = cumulative.Increase(prior)
		if !ok {
			return l, a, pending()
		}
	}
	return l, a, err
}

func (s *RegularStore) CheckAdoption(ctx context.Context, result string) error {
	l, a, err := s.forResult(ctx, result)
	if err != nil {
		return err
	}
	return s.adoptionState(ctx, l, a, nil)
}

// The same check feeds the current settlement desk and the promise preview.
// Even an invalid historical prefix must not mask a later verification error.
func (s *RegularStore) adoptionState(ctx context.Context, l accountState, a anchor, selected *paymentCheck) error {
	for _, v := range l.Confirmed {
		if v.result == a.result {
			if v.commitment != a.commitment || v.period != a.period || v.entry.Assessment != a.entry.Assessment {
				return pending()
			}
			return s.verifyChain(ctx, l, nil, true, selected)
		}
	}
	c, err := s.OriginalCommitment(ctx, a.commitment)
	if err != nil {
		return err
	}
	if c.Status != "pending" || !l.Pending {
		return pending()
	}
	if c.Revision != a.entry.Assessment || c.Result != a.result || a.base != l.Version {
		return pending()
	}
	return s.verifyChain(ctx, l, &a, true, selected)
}

// Payroll also holds its execution and publication guards. No new instruction
// can be claimed while the payment-period lock is held.
func (s *RegularStore) Reverse(ctx context.Context, result, successor string) error {
	l, a, err := s.forResult(ctx, result)
	if err != nil {
		return err
	}
	if !l.Pending || !f.ValidID(successor) || s.Payments == nil {
		return pending()
	}
	c, err := s.OriginalCommitment(ctx, a.commitment)
	if err != nil {
		return err
	}
	if c.Status != "pending" {
		return pending()
	}
	if c.Revision != a.entry.Assessment || c.Result != a.result || a.base != l.Version {
		return pending()
	}
	// Reuse the verified observation under the same payment lock.
	check := paymentCheck{commitment: a.commitment, occupied: true, reversing: true}
	if err = s.verifyChain(ctx, l, &a, false, &check); err != nil {
		return err
	}
	if check.occupied {
		return pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var month string
	var amount, delta int64
	err = tx.QueryRow(ctx, `SELECT to_char(month,'YYYY-MM'),amount_cents,delta_cents FROM tax.commitment
 WHERE instance_id=$1 AND result_id=$2 AND entry_kind='adopted'`, s.Instance, result).Scan(&month, &amount, &delta)
	if err != nil {
		return originalError(err)
	}
	if delta < 0 || amount < delta {
		return pending()
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.promise_release(instance_id,commitment_id,result_id) VALUES($1,$2,$3)`, s.Instance, c.ID, successor)
	if err != nil {
		return err
	}
	return s.commitEvent(ctx, l.Person, month, successor, result, l.Authority, c.Revision, amount-delta, -delta)
}

// The same version and all protected inputs are required for preparation
// and commitment. A historical projection reads the original on its own.
func (s *RegularStore) reassess(ctx context.Context, a p.AssessmentRef) (assessmentBasis, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return assessmentBasis{}, err
	}
	// Read only immutable originals. Taking the submitting operator's
	// request lock here would invert the order used for first evaluation.
	in := p.EvaluateRequest{Proposal: a.Proposal, Revision: a.ProposalRevision, ExpectedVersion: a.Version}
	var original, submitted, receipt []byte
	var postCount int
	check := deductionCheck{revision: a.ID}
	err = tx.QueryRow(ctx, `SELECT r.ledger_id::text,r.opening_revision::text,r.basis_digest,a.digest,c.digest,r.deduction_digest,r.exempt,r.additional,r.other_amount,r.relief,a.authority_use_count
 FROM tax.regular_assessment r
 JOIN tax.assessment a USING(instance_id,revision)
 JOIN tax.command_receipt c ON (c.instance_id,c.subject_id,c.request_id)=(a.instance_id,a.subject_id,a.request_id)
 WHERE r.instance_id=$1 AND r.revision=$2 AND c.action='evaluate' AND c.kind='assessment'
 AND c.original_id=r.revision AND c.revision=r.revision`, s.Instance, a.ID).Scan(&in.Ledger, &in.OpeningRevision, &original, &submitted, &receipt, &check.digest, &check.cumulative.Exempt, &check.cumulative.Additional, &check.cumulative.Other, &check.cumulative.Relief, &postCount)
	if err != nil {
		return assessmentBasis{}, originalError(err)
	}
	// A pre-selection request never proved the caller chose this opening,
	// even if the resulting assessment stored the very same revision.
	expected, err := commandDigest("evaluate", "assessment", in)
	if err != nil {
		return assessmentBasis{}, err
	}
	if !bytes.Equal(expected, submitted) || !bytes.Equal(expected, receipt) {
		return assessmentBasis{}, pending()
	}
	uses, err := s.assessmentSlices(ctx, a.ID)
	if err != nil {
		return assessmentBasis{}, err
	}
	// Missing originals never qualify for automatic recalculation.
	if postCount == 0 || len(uses) != postCount {
		return assessmentBasis{}, pending()
	}
	b, err := s.resolve(ctx, in, &check)
	if err != nil {
		return assessmentBasis{}, err
	}
	if !equivalentUses(uses, b.Slices) {
		return assessmentBasis{}, adoptionChanged()
	}
	digest, err := b.digest()
	if err != nil {
		return assessmentBasis{}, err
	}
	// The old digest preserved the exact order of the annual resolver.
	// Never re-hash a missing wage interval using evidence from today.
	if !bytes.Equal(original, digest) && sameAssignments(uses, b.annual) {
		prior := b
		prior.Slices = b.annual
		digest, err = prior.digest()
		if err != nil {
			return assessmentBasis{}, err
		}
	}
	if !bytes.Equal(original, digest) || a.Tax != b.Output.Tax || a.MonthTax != b.PriorTax+a.Tax {
		return assessmentBasis{}, adoptionChanged()
	}
	if !check.matches(b) {
		return assessmentBasis{}, pending()
	}
	return b, nil
}
func (s *RegularStore) PayrollAssessment(ctx context.Context, id string, current bool) (p.Assessment, error) {
	var out p.Assessment
	a, err := s.OriginalAssessment(ctx, id)
	if err != nil {
		return out, err
	}
	if current {
		if _, err = s.reassess(ctx, a); err != nil {
			return out, err
		}
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	err = scanOriginal(tx.QueryRow(ctx, "SELECT "+originalColumns+" FROM tax.assessment b WHERE instance_id=$1 AND revision=$2", s.Instance, id), &out)
	if err != nil {
		return p.Assessment{}, originalError(err)
	}
	return out, nil
}

// PayrollAssessmentEligible filters only decisions owned by the tax ledger.
// A busy payroll source or a failure to prove its state aborts the whole page.
func (s *RegularStore) PayrollAssessmentEligible(ctx context.Context, id string) (bool, error) {
	_, err := s.PayrollAssessment(ctx, id, true)
	return assessmentEligible(err)
}
func assessmentEligible(err error) (bool, error) {
	if decisionOf(err) != 0 || p.IsAdoptionChanged(err) {
		return false, nil
	}
	return err == nil, err
}

// ProposalAssessments is a protected M10 selector, not a general tax search.
// The caller authorizes the exact payroll proposal and all of its members.
func (s *RegularStore) ProposalAssessments(ctx context.Context, proposal, revision, assignment string) ([]p.AssessmentRef, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT r.revision::text,r.member_id::text FROM tax.regular_assessment r JOIN tax.assessment b USING(instance_id,revision)
 WHERE r.instance_id=$1 AND r.proposal_id=$2 AND r.proposal_revision=$3 AND b.assignment_id=$4 ORDER BY b.ordinal DESC`, s.Instance, proposal, revision, assignment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []p.AssessmentRef
	for rows.Next() {
		var v p.AssessmentRef
		if err = rows.Scan(&v.ID, &v.Member); err != nil {
			return nil, err
		}
		refs = append(refs, v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return refs, nil
}
