package postgres

import (
	"context"
	"errors"
	"time"

	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type regularCandidate struct {
	proposal, revision, assessment, member, contribution, deduction string
}

func (s *Store) regularLink(ctx context.Context, u *unit, id string) (regularCandidate, error) {
	c, _, err := s.regularLinkWithSource(ctx, u, id, nil)
	return c, err
}

// An existing personal result may be adopted by a group later. A negative
// answer only skips the source lookup for this projection, never a later read.
// For reversals the candidate belongs to the original, the result to the reversal.
func (s *Store) regularLinkWithSource(ctx context.Context, u *unit, id string, result *p.Settlement) (regularCandidate, bool, error) {
	const fields = `SELECT proposal_id::text,proposal_revision::text,tax_revision::text,tax_member::text,contribution_revision::text,deduction_line::text`
	const source = `,EXISTS(SELECT FROM payroll.group_seal_member WHERE instance_id=$1 AND result_id=$3)`
	const candidate = `
 FROM payroll.regular_candidate WHERE instance_id=$1 AND candidate_id=$2`
	var c regularCandidate
	var linked bool
	var row pgx.Row
	dest := []any{&c.proposal, &c.revision, &c.assessment, &c.member, &c.contribution, &c.deduction}
	if result != nil && result.State == "SEALED" {
		row = u.tx.QueryRow(ctx, fields+source+candidate, s.Instance, id, result.ID)
		dest = append(dest, &linked)
	} else {
		row = u.tx.QueryRow(ctx, fields+candidate, s.Instance, id)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return regularCandidate{}, false, nil
	}
	return c, linked, err
}

type regularReview struct {
	p.Settlement
	plan       proposalState
	quote      contrib.QuoteResult
	assessment tax.AssessmentRef
	tax        tax.RegularService
}

func (s *Store) regularReview(ctx context.Context, u *unit, assignment, person, period string, head p.Settlement, c regularCandidate, confirming bool) (regularReview, error) {
	r, err := s.regularBasis(ctx, u, assignment, person, period, head, c, confirming)
	if err != nil {
		return r, err
	}
	return r, s.requireSettlementScope(ctx, u, "seal", r.Settlement)
}

// regularBasis never grants permission to prepare or seal a result.
// In verification mode it recomputes from existing inputs without syncing them.
func (s *Store) regularBasis(ctx context.Context, u *unit, assignment, person, period string, head p.Settlement, c regularCandidate, verifyOnly bool) (regularReview, error) {
	var r regularReview
	if s.RegularTax == nil || s.RegularContributions == nil {
		return r, notRegular()
	}
	plan, err := s.proposal(ctx, c.proposal, c.revision)
	if err != nil {
		return r, err
	}
	if plan.Person != person || plan.Assignment != assignment || plan.Period != period || plan.Previous != head.ID || c.contribution != "" && plan.Contribution != c.contribution {
		return r, notRegular()
	}
	posts := make([]string, 0, len(plan.Original))
	for _, t := range plan.Original {
		posts = append(posts, t.Assignment)
	}
	if !verifyOnly {
		if err = s.requirePreparation(ctx, u, plan.Month, head, posts, nil, false); err != nil {
			return r, err
		}
	}
	r.tax, err = s.RegularTax(ctx, u.guard)
	if err != nil {
		return r, err
	}
	a, err := r.tax.OriginalAssessment(ctx, c.assessment)
	if err != nil {
		return r, err
	}
	if a.Proposal != plan.ID || a.ProposalRevision != plan.Revision || a.Assignment != assignment || a.Member != c.member {
		return r, notRegular()
	}
	// A concurrent tax evaluation protects the same terms in shared mode
	// before taking the person's tax lock. Do not upgrade a shared term
	// while holding that downstream lock. Reuse this transaction's roster.
	members, err := s.settlementMembers(ctx, u, plan.Person, p.PayPeriod{ID: plan.Period, Month: plan.Month}, true, head.Trials...)
	if err != nil {
		return r, err
	}
	original, err := r.tax.PayrollAssessment(ctx, a.ID, true)
	if err != nil {
		return r, err
	}
	b, q, err := s.proposeWithMembers(ctx, u, &plan, head, verifyOnly, members)
	if err != nil {
		return r, err
	}
	o := q.Obligation
	if original.Authority != plan.Authority || original.Person != person || original.Month != plan.Month || original.AmountCents != a.MonthTax || o.Person != person || o.Month != plan.Month || o.Revision != plan.Contribution || o.Assignment != plan.ContributionAssignment {
		return r, notRegular()
	}
	r.plan, r.quote, r.assessment = plan, q, a
	r.Settlement = p.Settlement{Person: person, Period: period, Month: plan.Month, Previous: head.ID, Trials: plan.Original,
		Tax:          p.StatutoryBasis{Revision: a.ID, RecordedAt: original.RecordedAt, Authority: original.Authority, Assignment: a.Assignment, Amount: a.MonthTax, Evidence: original.Evidence, Kind: original.BasisKind, Region: original.Region},
		Contribution: p.StatutoryBasis{Revision: o.Revision, RecordedAt: o.RecordedAt, Authority: o.Authority, Assignment: o.Assignment, Amount: o.AmountCents, Employer: o.EmployerCents, Evidence: o.Evidence, Kind: o.BasisKind, Region: o.Region}}
	if err = issueBalances(&r.Settlement, b, head); err != nil {
		return r, err
	}
	if r.GrossCents != original.GrossCents || r.GrossDelta != plan.Gross || r.NetDelta != plan.Gross-plan.Personal-a.Tax {
		return r, notRegular()
	}
	return r, nil
}

func (s *Store) prepareRegular(ctx context.Context, u *unit, assignment, person string, head p.Settlement, in p.SettlementCommand) (p.Settlement, error) {
	var generated bool
	if err := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.group_attempt WHERE instance_id=$1 AND proposal_id=$2 AND generated)`, s.Instance, in.Proposal).Scan(&generated); err != nil {
		return p.Settlement{}, err
	}
	if generated {
		return p.Settlement{}, notRegular()
	}
	c := regularCandidate{proposal: in.Proposal, revision: in.Revision, assessment: in.Assessment, member: in.Member}
	r, err := s.regularReview(ctx, u, assignment, person, in.Period, head, c, false)
	if err != nil {
		return p.Settlement{}, err
	}
	c.deduction = f.NewID()
	return s.persistRegularCandidate(ctx, u, r, c, false)
}
func (s *Store) persistRegularCandidate(ctx context.Context, u *unit, r regularReview, c regularCandidate, seal bool) (p.Settlement, error) {
	v := r.Settlement
	v.ID, v.State, v.Operator, v.Time = f.NewID(), "PENDING", u.operator, time.Now().UTC().Format(time.RFC3339Nano)
	v.Candidate = v.ID
	var batch pgx.Batch
	batch.Queue(insertCandidate, s.Instance, v.ID, v.Period, v.Person, v)
	batch.Queue(`INSERT INTO payroll.regular_candidate(instance_id,candidate_id,proposal_id,proposal_revision,tax_revision,tax_member,contribution_revision,deduction_line)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, v.ID, c.proposal, c.revision, c.assessment, c.member, r.plan.Contribution, c.deduction)
	if seal {
		return v, u.tx.SendBatch(ctx, &batch).Close()
	}
	for _, q := range batch.QueuedQueries {
		if _, err := u.tx.Exec(ctx, q.SQL, q.Arguments...); err != nil {
			return v, err
		}
	}
	return v, nil
}

func (s *Store) confirmRegular(ctx context.Context, u *unit, assignment string, v, head p.Settlement, c regularCandidate) (p.Settlement, error) {
	if v.BonusOnly || v.Previous != head.ID || v.Tax.Revision != c.assessment || v.Contribution.Revision != c.contribution {
		return v, notRegular()
	}
	ready, err := s.candidateTrialsReady(ctx, u, v, true)
	if err != nil {
		return v, err
	}
	if !ready {
		return v, notRegular()
	}
	r, err := s.regularReview(ctx, u, assignment, v.Person, v.Period, head, c, true)
	if err != nil {
		return v, err
	}
	// Timestamp columns are projected from the adopted originals.
	v.Tax.RecordedAt, v.Contribution.RecordedAt = r.Tax.RecordedAt, r.Contribution.RecordedAt
	same, err := s.sameSettlementBasis(ctx, v, r.Settlement)
	if err != nil {
		return v, err
	}
	if !same {
		return v, notRegular()
	}
	return s.commitRegular(ctx, u, v, head, c, r)
}
func (s *Store) commitRegular(ctx context.Context, u *unit, v, head p.Settlement, c regularCandidate, r regularReview) (p.Settlement, error) {
	var err error
	v.ID, v.State, v.Operator, v.Time = f.NewID(), "SEALED", u.operator, time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = u.tx.Exec(ctx, insertSeal, s.Instance, v.ID, v.Period, v.Person, v.Candidate, v.Previous, v); err != nil {
		return v, err
	}
	req := tax.CommitRequest{AssessmentRef: r.assessment, Result: v.ID, Previous: v.Previous, Person: v.Person, Period: v.Period, Gross: v.GrossDelta, Personal: r.plan.Personal, Net: v.NetDelta}
	for _, n := range v.Net {
		if n.Delta > 0 {
			req.Transfers = append(req.Transfers, tax.NetTransfer{Assignment: n.Assignment, Payer: n.Payer, Cents: n.Delta})
		}
	}
	promise, err := r.tax.Commit(ctx, req)
	if err != nil {
		return v, err
	}
	if promise.Result != v.ID || promise.Revision != c.assessment || promise.Member != c.member || promise.Status != "pending" {
		return v, notRegular()
	}
	social := s.RegularContributions(u.guard)
	apply := contrib.ApplyRequest{Quote: r.quote, Result: v.ID, Previous: v.Previous, Proposal: c.proposal, ProposalVersion: c.revision, Assignment: v.Contribution.Assignment, PayLine: c.deduction, MonthCents: v.Contribution.Amount, DeltaCents: v.Contribution.Amount - head.Contribution.Amount}
	if v.Previous != "" {
		prior, e := social.Adoption(ctx, v.Previous)
		if e != nil {
			return v, e
		}
		if prior.Result != v.Previous || prior.MonthCents != head.Contribution.Amount {
			return v, notRegular()
		}
		apply.Prior = prior.PriorIDs()
	}
	adoption, err := social.ReserveAndApply(ctx, apply)
	if err != nil {
		return v, err
	}
	if adoption.Result != v.ID || adoption.Previous != v.Previous || adoption.PayLine != c.deduction || adoption.MonthCents != apply.MonthCents || adoption.DeltaCents != apply.DeltaCents {
		return v, notRegular()
	}
	_, err = u.tx.Exec(ctx, `INSERT INTO payroll.regular_seal(instance_id,result_id,proposal_id,commitment_id) VALUES($1,$2,$3,$4)`, s.Instance, v.ID, c.proposal, promise.ID)
	if err != nil {
		return v, err
	}
	month, delta := apply.MonthCents, apply.DeltaCents
	for _, line := range adoption.Lines {
		if line.Cents <= 0 || line.Cents > month {
			return v, notRegular()
		}
		month -= line.Cents
		if !line.Carried {
			delta -= line.Cents
		}
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.regular_allocation(instance_id,result_id,obligation_id,obligation_revision,allocation_id,carried,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Instance, v.ID, line.Obligation, line.Revision, line.ID, line.Carried, line.Cents)
		if err != nil {
			return v, err
		}
	}
	if month != 0 || delta != 0 {
		return v, notRegular()
	}
	if err = s.applyCosts(ctx, u, v, v.ID, false); err != nil {
		return v, err
	}
	if err = s.postBalances(ctx, u, v, head, r.plan); err != nil {
		return v, err
	}
	return v, s.publishSettlement(ctx, u, v)
}

// The existing normalized settlement original remains authoritative for
// amounts. Project the separate regular links only after payroll access.
func (s *Store) regularProjection(ctx context.Context, u *unit, v *p.Settlement) (bool, error) {
	c, linked, err := s.regularLinkWithSource(ctx, u, v.Candidate, v)
	if err != nil {
		return false, err
	}
	var reversed string
	if c.proposal == "" && v.Previous != "" && v.GrossDelta < 0 {
		var original string
		err = u.tx.QueryRow(ctx, `SELECT r.original_id::text,s.candidate_id::text FROM payroll.regular_reversal r JOIN payroll.sealed_result s ON (s.instance_id,s.id)=(r.instance_id,r.original_id)
 JOIN payroll.sealed_result successor ON (successor.instance_id,successor.id)=(r.instance_id,r.successor_id)
 WHERE r.instance_id=$1 AND successor.candidate_id=$2`, s.Instance, v.Candidate).Scan(&reversed, &original)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		c, linked, err = s.regularLinkWithSource(ctx, u, original, v)
		if err != nil {
			return false, err
		}
		if c.proposal == "" || reversed != v.Previous {
			return false, notRegular()
		}
	}
	if c.proposal == "" {
		return false, nil
	}
	plan, err := s.proposal(ctx, c.proposal, c.revision)
	if err != nil {
		return false, err
	}
	if plan.Person != v.Person || plan.Period != v.Period || v.Tax.Revision != c.assessment || v.Contribution.Revision != c.contribution {
		return false, notRegular()
	}
	ref := &p.RegularSettlement{Proposal: c.proposal, Revision: c.revision, PlannedDate: plan.PlannedDate, Capabilities: map[string]p.Capability{
		"confirm": {Allowed: v.CanConfirm}, "cancel": {Allowed: v.CanCancel}, "publish": {Allowed: v.CanPublish},
	}}
	personal := plan.Personal
	if reversed != "" {
		personal = -personal
		ref.Reverses = reversed
	}
	ref.Current = p.RegularAmounts{Gross: v.GrossDelta, Personal: personal, Tax: v.GrossDelta - personal - v.NetDelta, Net: v.NetDelta}
	ref.Month = p.RegularAmounts{Gross: v.GrossCents, Personal: v.GrossCents - v.NetCents - v.Tax.Amount, Tax: v.Tax.Amount, Net: v.NetCents}
	if linked {
		ref.Seals, err = s.sourceSeals(ctx, u, *v)
		if err != nil {
			return false, err
		}
	}
	v.Regular = ref
	// Wage read access does not confer either set of statutory source rights.
	v.Tax = restrictBasis(v.Tax, false)
	v.Contribution = restrictBasis(v.Contribution, false)
	return true, nil
}

type settlementLinks struct {
	candidate, seal, reversed, matches      bool
	commitment, member, planned, originalID string
}

func (l settlementLinks) regular() bool {
	return l.candidate && l.seal && l.matches
}

func (s *Store) readSettlementLinks(ctx context.Context, u *unit, v p.Settlement) (settlementLinks, error) {
	var l settlementLinks
	err := u.tx.QueryRow(ctx, `SELECT c.candidate_id IS NOT NULL,s.result_id IS NOT NULL,
 EXISTS(SELECT FROM payroll.regular_reversal x WHERE x.instance_id=r.instance_id AND x.original_id=r.id),
 coalesce((SELECT x.original_id::text FROM payroll.regular_reversal x WHERE x.instance_id=r.instance_id AND x.successor_id=r.id),''),
 coalesce(c.proposal_id=s.proposal_id AND c.tax_revision::text=$4 AND c.contribution_revision::text=$5
 AND p.previous_result IS NOT DISTINCT FROM r.previous_result
 AND p.contribution_revision=c.contribution_revision AND p.person_id=r.person_id AND p.period_id=r.period_id,false),
 coalesce(s.commitment_id::text,''),coalesce(c.tax_member::text,''),coalesce(to_char(p.planned_date,'YYYY-MM-DD'),'')
 FROM payroll.sealed_result r
 LEFT JOIN payroll.regular_candidate c ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id)
 LEFT JOIN payroll.regular_seal s ON (s.instance_id,s.result_id)=(r.instance_id,r.id)
 LEFT JOIN payroll.income_proposal p ON (p.instance_id,p.id,p.revision)=(c.instance_id,c.proposal_id,c.proposal_revision)
 WHERE r.instance_id=$1 AND r.id=$2 AND r.candidate_id=$3`, s.Instance, v.ID, v.Candidate, v.Tax.Revision, v.Contribution.Revision).
		Scan(&l.candidate, &l.seal, &l.reversed, &l.originalID, &l.matches, &l.commitment, &l.member, &l.planned)
	return l, err
}

func (s *Store) verifiedCommitment(ctx context.Context, u *unit, v p.Settlement, l settlementLinks) (tax.RegularService, error) {
	if !l.regular() || s.RegularTax == nil {
		return nil, notRegular()
	}
	service, err := s.RegularTax(ctx, u.guard)
	if err != nil {
		return nil, err
	}
	original, err := service.OriginalCommitment(ctx, l.commitment)
	if err != nil {
		return nil, err
	}
	if original.ID != l.commitment || original.Result != v.ID || original.Revision != v.Tax.Revision || original.Member != l.member || original.PlannedDate != l.planned || original.ReleaseResult != "" || original.Status != "pending" && original.Status != "confirmed" {
		return nil, notRegular()
	}
	return service, nil
}

func (s *Store) checkExecution(ctx context.Context, u *unit, v p.Settlement) error {
	l, err := s.readSettlementLinks(ctx, u, v)
	if err != nil {
		return err
	}
	if l.reversed || l.originalID != "" {
		return notRegular()
	}
	if v.BonusOnly {
		if l.candidate || l.seal {
			return notRegular()
		}
		return s.checkBonusExecution(ctx, u, v)
	}
	if !l.candidate && !l.seal {
		// Only an intact pair of pre-regular bases proves an old wage.
		ok, err := s.legacyBases(ctx, v)
		if err != nil {
			return err
		}
		if !ok {
			return notRegular()
		}
		return nil
	}
	service, err := s.verifiedCommitment(ctx, u, v, l)
	if err != nil {
		return err
	}
	return service.CheckAdoption(ctx, v.ID)
}

// reviewAfterExit is called for the physical head only, after the reader
// has proved current access to all originals. A current post, even outside
// payroll, ends this inquiry before we follow any tax or payment chain.
func (s *Store) reviewAfterExit(ctx context.Context, u *unit, v, head p.Settlement, person, period, month string) (bool, error) {
	if v.State != "SEALED" || v.ID != head.ID || v.Candidate != head.Candidate || v.Person != person || v.Period != period || v.Month != month {
		return false, conflict("工资确认原件已变化，请刷新")
	}
	if v.BonusOnly {
		return false, nil
	}
	l, err := s.readSettlementLinks(ctx, u, v)
	if err != nil {
		return false, err
	}
	if l.reversed {
		// An offset already exists, so the original can no longer be the head.
		return false, notRegular()
	}
	if l.originalID != "" {
		if l.candidate || l.seal || l.originalID != v.Previous {
			return false, notRegular()
		}
		return false, s.checkExitOffset(ctx, u, v)
	}
	if !l.candidate && !l.seal {
		// The pre-regular tax port excludes regular revisions. Missing both
		// links is never in itself proof of an old wage.
		old, err := s.Tax.Original(ctx, person, month, v.Tax.Revision)
		if err != nil {
			return false, err
		}
		if old == nil || old.Revision != v.Tax.Revision || old.Person != person || old.Month != month || old.AmountCents != v.Tax.Amount {
			return false, notRegular()
		}
		u.exitLegacy = old
		return false, nil
	}
	if !l.regular() || s.BalancePosts == nil {
		return false, notRegular()
	}
	posts, err := s.BalancePosts.StatutoryPeriods(ctx, person, monthPeriod(month))
	if err != nil || len(posts) != 0 {
		return false, err
	}
	service, err := s.verifiedCommitment(ctx, u, v, l)
	if err != nil {
		return false, err
	}
	err = service.CheckAdoption(ctx, v.ID)
	if tax.IsAdoptionChanged(err) {
		return true, nil
	}
	if err == nil {
		return false, conflict("原工资与当前任职依据不一致，请核对")
	}
	return false, err
}

// Offsets retain the original tax and contribution revisions. Amounts
// and trials on the offset can belong to an earlier point in the month.
func (s *Store) checkExitOffset(ctx context.Context, u *unit, v p.Settlement) error {
	prior, err := s.previousSettlement(ctx, u, v)
	if err != nil {
		return err
	}
	if prior.State != "SEALED" || prior.BonusOnly || prior.Tax.Revision != v.Tax.Revision || prior.Contribution.Revision != v.Contribution.Revision ||
		v.GrossDelta != -prior.GrossDelta || v.NetDelta != -prior.NetDelta {
		return notRegular()
	}
	if s.RegularTax == nil {
		return notRegular()
	}
	var id, member, planned string
	err = u.tx.QueryRow(ctx, `SELECT s.commitment_id::text,c.tax_member::text,to_char(p.planned_date,'YYYY-MM-DD')
 FROM payroll.sealed_result r
 JOIN payroll.regular_seal s ON (s.instance_id,s.result_id)=(r.instance_id,r.id)
 JOIN payroll.regular_candidate c ON (c.instance_id,c.candidate_id,c.proposal_id)=(r.instance_id,r.candidate_id,s.proposal_id)
 JOIN payroll.income_proposal p ON (p.instance_id,p.id,p.revision)=(c.instance_id,c.proposal_id,c.proposal_revision)
 WHERE r.instance_id=$1 AND r.id=$2 AND r.candidate_id=$3 AND c.tax_revision=$4 AND c.contribution_revision=$5
 AND p.previous_result IS NOT DISTINCT FROM r.previous_result AND p.contribution_revision=c.contribution_revision
 AND p.person_id=r.person_id AND p.period_id=r.period_id`, s.Instance, prior.ID, prior.Candidate, v.Tax.Revision, v.Contribution.Revision).Scan(&id, &member, &planned)
	if err == pgx.ErrNoRows {
		return notRegular()
	}
	if err != nil {
		return err
	}
	service, err := s.RegularTax(ctx, u.guard)
	if err != nil {
		return err
	}
	commitment, err := service.OriginalCommitment(ctx, id)
	if err != nil {
		return err
	}
	if commitment.ID != id || commitment.Member != member || commitment.Result != prior.ID || commitment.Revision != prior.Tax.Revision ||
		commitment.PlannedDate != planned || commitment.Status != "released" || commitment.ReleaseResult != v.ID ||
		commitment.Recognition != "" || commitment.IncomeDate != "" {
		return notRegular()
	}
	return nil
}
