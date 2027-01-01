package postgres

import (
	"context"
	"reflect"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// New writes require a usable predecessor. A historical reader additionally
// needs to know whether the source was positively established to have changed.
func (s *Store) requireActiveAdoption(ctx context.Context, result string) error {
	err := s.CheckAdoption(ctx, result)
	if p.IsAdoptionChanged(err) {
		return conflict()
	}
	return err
}

// CheckAdoption never promotes a dependency error to confirmed invalidity.
// Do not return on the first difference: a later proof, allocation or guard
// may be unavailable, in which case no conclusion can be delivered.
func (s *Store) CheckAdoption(ctx context.Context, result string) error {
	changed, err := s.adoptionState(ctx, result, nil)
	if err != nil {
		return adoptionFailure(err)
	}
	if changed {
		return p.ChangedAdoption()
	}
	return nil
}

// CheckTaxAdoption returns the employee proof lines actually used by
// this taxable result. The original remains verifiable after a correction.
// A carried allocation belongs to an earlier taxable result in the chain.
func (s *Store) CheckTaxAdoption(ctx context.Context, result string) (p.AllocationResult, bool, error) {
	var booked p.AllocationResult
	changed, err := s.adoptionState(ctx, result, &booked)
	if err != nil {
		return p.AllocationResult{}, false, adoptionFailure(err)
	}
	projected, err := taxEvidence(booked.Quote)
	if err != nil {
		return p.AllocationResult{}, false, adoptionFailure(err)
	}
	var fresh []p.ObligationLine
	for _, line := range projected.Lines {
		if line.EmployeeCents == 0 {
			continue
		}
		i := slices.IndexFunc(booked.Lines, func(a p.Allocation) bool { return a.Obligation == line.ID })
		if i < 0 || booked.Lines[i].Original != "" {
			return p.AllocationResult{}, false, adoptionFailure(missing())
		}
		if !booked.Lines[i].Carried {
			fresh = append(fresh, line)
		}
	}
	projected.Lines = fresh
	return p.AllocationResult{Result: result, Previous: booked.Previous, Proposal: booked.Proposal, ProposalVersion: booked.ProposalVersion, Quote: projected}, changed, nil
}

func (s *Store) adoptionState(ctx context.Context, result string, adopted *p.AllocationResult) (bool, error) {
	s = s.checkIdentities()
	if _, err := s.enterprise(ctx, s.guard); err != nil {
		return false, err
	}
	original, err := s.readBooked(ctx, result)
	if err != nil {
		return false, err
	}
	b := original.Quote.Obligation
	head, err := s.Current(ctx, b.Person, b.Month)
	if err != nil {
		return false, err
	}
	if head == nil {
		return false, missing()
	}
	if head.Person != b.Person || head.Month != b.Month {
		return false, verificationFailure{}
	}
	if err = s.matchObligation(ctx, *head, true); err != nil {
		return false, err
	}
	if err = s.sourceLock(ctx, head.Authority, false); err != nil {
		return false, err
	}
	// Keep the exact projection verified for each revision. A second read
	// would introduce a new, unverified input to the change decision.
	uses, err := s.verifiedUses(ctx, b)
	if err != nil {
		return false, err
	}
	var posts adoptionPosts
	q := original.Quote
	if head.Revision != b.Revision {
		posts.original = uses
		q, err = s.OriginalQuote(ctx, b.Person, b.Month, head.Revision)
		if err != nil {
			return false, err
		}
		if !reflect.DeepEqual(*head, q.Obligation) {
			return false, verificationFailure{}
		}
		if err = s.matchAssessment(ctx, q); err != nil {
			return false, err
		}
		if uses, err = s.verifiedUses(ctx, *head); err != nil {
			return false, err
		}
	}
	posts.head = uses
	now, err := s.calculateWithOriginals(ctx, s.guard, *head, &q, &posts)
	if err != nil {
		return false, err
	}
	// The current census has taken the person lock. Validate the transfer
	// on each adopted publication, independently of today's enrollment.
	// A new publication is allowed to supersede an earlier complete one.
	if !posts.vacant {
		if err = s.verifyOriginalTransfer(ctx, q, posts.head); err != nil {
			return false, err
		}
	}
	if head.Revision != b.Revision {
		// A complete later assessment does not prove the employee evidence
		// retained for the original payroll deduction.
		if _, err = s.samePerson(ctx, b, now.personVersion); err != nil {
			return false, err
		}
	}
	if len(posts.original) > 0 {
		if err = s.verifyOriginalTransfer(ctx, original.Quote, posts.original); err != nil {
			return false, err
		}
	}
	same, err := s.compareSources(ctx, now, q, uses)
	if err != nil {
		return false, err
	}
	reversed, err := s.verifyCollections(ctx, original)
	if err != nil {
		return false, err
	}
	changed := posts.vacant || reversed || head.Revision != b.Revision || !same
	for i, line := range now.quote.Lines {
		prior := original.Quote.Lines[i]
		if line.EmployeeCents > 0 && line.Proof.Status == "unknown" {
			return false, missing()
		}
		if line.Proof != prior.Proof || line.EmployeeCents != line.PayrollCents || line.ReservedCents != 0 || line.CollectedCents != 0 {
			changed = true
		}
	}
	if err = s.retained(ctx, b.Person, now.personVersion); err != nil {
		return false, err
	}
	if err = accessFailure(s.guard.ValidateUse()); err != nil {
		return false, err
	}
	if adopted != nil {
		*adopted = original.AllocationResult
	}
	return changed, nil
}

func (s *Store) verifyOriginalTransfer(ctx context.Context, q p.QuoteResult, uses []use) error {
	if len(q.Lines) == 0 {
		return missing()
	}
	if !q.Lines[0].Transferred {
		return nil
	}
	post, err := originalPost(uses, q.Obligation.Person, q.Obligation.Assignment)
	if err != nil {
		return err
	}
	return s.verifyAdoptedIncome(ctx, post, q.Lines[0].Period, 2025)
}

func (s *Store) verifiedUses(ctx context.Context, b p.Obligation) ([]use, error) {
	uses, err := s.adoptedUses(ctx, b)
	if err != nil {
		return nil, err
	}
	if err = s.validateUses(ctx, b, uses); err != nil {
		return nil, err
	}
	return uses, nil
}

// The ordered purpose references and the original assignments must cover the same month.
func (s *Store) validateUses(ctx context.Context, b p.Obligation, uses []use) error {
	originals, ok := s.Posts.(st.OriginalStatutorySources)
	if !ok {
		return verificationFailure{}
	}
	period, err := monthPeriod(b.Month)
	if err != nil {
		return err
	}
	if len(uses) == 0 || len(uses)*2 != len(b.AuthorityRevisions) {
		return missing()
	}
	var assignment, end, employer, source, employment string
	var prev use
	found := false
	for i, u := range uses {
		x, y := u.post, u.purpose
		if !x.Period.Valid() || !covers(period, x.Period) || !ids(x.Assignment, x.Source, x.Employment, x.Employer, y.EntityVersion, y.EntityRevision, y.PurposeVersion, y.Declaration) || !ids(y.Bindings...) || y.PurposeVersion != b.AuthorityRevisions[2*i] || y.Declaration != b.AuthorityRevisions[2*i+1] {
			return missing()
		}
		if y.EntityVersion != uses[0].purpose.EntityVersion || y.PurposeVersion != uses[0].purpose.PurposeVersion {
			return missing()
		}
		if i == 0 {
			employer = x.Employer
		}
		if employer != x.Employer {
			return missing()
		}
		if x.Assignment != assignment {
			if i > 0 && end != period.Until {
				return missing()
			}
			assignment, end = x.Assignment, period.From
		} else if x.Source != prev.post.Source || x.Employment != prev.post.Employment {
			return missing()
		}
		if end != x.From {
			return missing()
		}
		// Person belongs to the original obligation, not the current head.
		x.Person = b.Person
		valid, e := originals.OriginalStatutoryPeriod(ctx, x)
		if e != nil {
			return dependencyFailure(e)
		}
		if !valid {
			return missing()
		}
		if assignment == b.Assignment {
			found = true
			source, employment = x.Source, x.Employment
		}
		end, prev = x.Until, u
	}
	if !found || end != period.Until {
		return missing()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT count(*)=5 AND bool_and(e.assignment_id=$3 AND e.assignment_source=$4 AND e.employment_id=$5
 AND a.employer_id=$6 AND e.person_id=$7 AND a.region=$8 AND ((a.scheme='housing')=(e.kind='housing')))
 FROM contribution.obligation_line l
 JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(l.instance_id,l.enrollment_version)
 JOIN contribution.agency_account a ON (a.instance_id,a.revision)=(l.instance_id,e.account_version)
 WHERE l.instance_id=$1 AND l.summary_revision=$2`, s.Instance, b.Revision, b.Assignment, source, employment, employer, b.Person, b.Region).Scan(&valid)
	if err != nil {
		return dependencyFailure(err)
	}
	if !valid {
		return missing()
	}
	return nil
}

type bookedResult struct {
	p.AllocationResult
	reversal bool
}

// Read the links that the normal projection need not expose, including the
// exact payroll line that originated each positive or negative movement.
func (s *Store) booked(ctx context.Context, v p.AllocationResult) (bookedResult, error) {
	var zero bookedResult
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	b := v.Quote.Obligation
	if v.Assignment != b.Assignment {
		return zero, missing()
	}
	var reversal, ok bool
	err = tx.QueryRow(ctx, `SELECT a.reversal,
 d.authority_id=$3 AND o.source_revision=a.revision
 AND d.person_id=$5 AND d.month=$6 AND d.source_revision=$7 AND a.revision=d.source_revision
 AND coalesce(d.previous_result::text,'')=$8 AND a.proposal_id=$9 AND a.proposal_version=$10
 AND a.assignment_id=$11 AND a.pay_line=$12 AND d.amount_cents=$13 AND d.delta_cents=$14
 AND (SELECT count(*) FROM contribution.adoption_line l WHERE l.instance_id=a.instance_id AND l.result_id=a.result_id)=$4
 AND NOT EXISTS (
  SELECT FROM contribution.adoption_line l
  JOIN contribution.obligation_line r ON r.instance_id=l.instance_id AND r.revision=l.revision
  LEFT JOIN contribution.collection c ON c.instance_id=l.instance_id AND c.id=l.allocation_id
  WHERE l.instance_id=a.instance_id AND l.result_id=a.result_id AND (
   r.summary_revision<>a.revision OR l.obligation_id<>r.obligation_id OR
   (r.employee_cents=0 AND (l.proof_version IS NOT NULL OR l.allocation_id IS NOT NULL)) OR
   (r.employee_cents>0 AND (l.proof_version IS NULL OR c.id IS NULL OR c.source_kind<>'payroll'
    OR c.revision<>l.revision OR c.obligation_id<>l.obligation_id OR
    (NOT l.carried AND (c.movement_id<>a.result_id OR c.source_line<>a.pay_line))))))
 AND NOT EXISTS (
  SELECT FROM contribution.collection c WHERE c.instance_id=a.instance_id AND c.movement_id=a.result_id AND c.source_kind='payroll'
  AND NOT EXISTS (SELECT FROM contribution.adoption_line l WHERE l.instance_id=c.instance_id AND l.result_id=a.result_id AND NOT l.carried AND l.allocation_id=c.id))
 FROM contribution.regular_adoption a
 JOIN contribution.deduction d USING(instance_id,result_id)
 JOIN contribution.settlement_outbox o USING(instance_id,result_id)
 WHERE a.instance_id=$1 AND a.result_id=$2 AND d.entry_kind='adopted'`, s.Instance, v.Result, b.Authority, len(v.Quote.Lines), b.Person, b.Month+"-01", b.Revision,
		v.Previous, v.Proposal, v.ProposalVersion, v.Assignment, v.PayLine, v.MonthCents, v.DeltaCents).Scan(&reversal, &ok)
	if err != nil {
		return zero, dependencyFailure(err)
	}
	if !ok {
		return zero, verificationFailure{}
	}
	if err = s.matchBooking(ctx, v, reversal); err != nil {
		return zero, err
	}
	var total, delta int64
	index := 0
	for _, l := range v.Quote.Lines {
		if l.ReservedCents != 0 || l.CollectedCents != 0 {
			return zero, missing()
		}
		if l.EmployeeCents == 0 {
			if l.PayrollCents != 0 || l.Proof.Status != "not_due" {
				return zero, missing()
			}
			continue
		}
		if index >= len(v.Lines) || l.Proof.Status != "paid" && l.Proof.Status != "unpaid" {
			return zero, missing()
		}
		line := v.Lines[index]
		index++
		if line.Obligation != l.ID || line.Revision != l.Revision {
			return zero, missing()
		}
		expected := l.EmployeeCents
		if reversal && !line.Carried {
			expected = -expected
		}
		if line.Cents != expected || (line.Original != "") != (expected < 0) {
			return zero, missing()
		}
		if !line.Carried {
			delta += line.Cents
		}
		if expected > 0 {
			total += line.Cents
		}
		if (line.Carried || reversal) && l.PayrollCents != l.EmployeeCents || !line.Carried && !reversal && l.PayrollCents != 0 {
			return zero, missing()
		}
	}
	if index != len(v.Lines) || v.MonthCents != total || v.DeltaCents != delta {
		return zero, missing()
	}
	return bookedResult{v, reversal}, nil
}

// A carried allocation must be the immediately preceding positive allocation.
// A fresh issue following a full reversal has its own version and proof.
func (v bookedResult) follows(prev bookedResult) bool {
	b, old := v.Quote.Obligation, prev.Quote.Obligation
	if v.Previous != prev.Result || b.Month != old.Month || b.Person != old.Person {
		return false
	}
	if !v.reversal && prev.reversal && prev.MonthCents == 0 {
		return !slices.ContainsFunc(v.Lines, func(l p.Allocation) bool { return l.Carried })
	}
	if b.Revision != old.Revision || len(v.Lines) != len(prev.Lines) {
		return false
	}
	if v.reversal && (prev.reversal || v.Proposal != prev.Proposal || v.ProposalVersion != prev.ProposalVersion || v.PayLine != prev.PayLine || v.DeltaCents != -prev.DeltaCents) {
		return false
	}
	for i, l := range v.Quote.Lines {
		if l.Proof != prev.Quote.Lines[i].Proof {
			return false
		}
	}
	for i, l := range v.Lines {
		prior := prev.Lines[i]
		if v.reversal && !prior.Carried {
			if l.Original != prior.ID || l.Cents != -prior.Cents || l.Carried {
				return false
			}
		} else if !l.Carried || l.ID != prior.ID || l.Cents != prior.Cents || prior.Original != "" {
			return false
		}
	}
	return true
}

func (s *Store) verifyCollections(ctx context.Context, target bookedResult) (bool, error) {
	original := target.AllocationResult
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if err = s.verifyPayrollLines(ctx, original); err != nil {
		return false, err
	}
	prior := target
	seen := map[string]bool{original.Result: true}
	for prior.Previous != "" {
		if seen[prior.Previous] {
			return false, missing()
		}
		seen[prior.Previous] = true
		prev, err := s.readBooked(ctx, prior.Previous)
		if err != nil {
			return false, err
		}
		if !prior.follows(prev) {
			return false, missing()
		}
		prior = prev
	}
	if prior.reversal || slices.ContainsFunc(prior.Lines, func(l p.Allocation) bool { return l.Carried }) {
		return false, missing()
	}
	var undo string
	err = tx.QueryRow(ctx, `SELECT coalesce((SELECT d.result_id::text
 FROM contribution.deduction d JOIN contribution.regular_adoption a USING(instance_id,result_id)
 WHERE d.instance_id=$1 AND d.previous_result=$2 AND d.entry_kind='adopted' AND a.reversal),'')`, s.Instance, original.Result).Scan(&undo)
	if err != nil {
		return false, dependencyFailure(err)
	}
	if err = s.checkSuccessor(ctx, target, undo); err != nil {
		return false, err
	}
	if undo != "" {
		next, err := s.readBooked(ctx, undo)
		if err != nil {
			return false, err
		}
		if !next.reversal || !next.follows(target) {
			return false, missing()
		}
	}
	for _, line := range original.Lines {
		if line.Original != "" {
			continue
		}
		var release string
		err = tx.QueryRow(ctx, `SELECT coalesce((SELECT movement_id::text FROM contribution.collection WHERE instance_id=$1 AND original_id=$2),'')`, s.Instance, line.ID).Scan(&release)
		if err != nil {
			return false, dependencyFailure(err)
		}
		if line.Carried && release != "" || !line.Carried && release != undo {
			return false, missing()
		}
	}
	return target.reversal || undo != "", nil
}

// The live balance sums all movements of each stable obligation, including
// those issued against other revisions. Every payroll movement needs a
// matching original application, even after another wage was issued.
func (s *Store) verifyPayrollLines(ctx context.Context, original p.AllocationResult) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	b := original.Quote.Obligation
	var broken bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM contribution.collection c
 JOIN contribution.obligation_line base ON (base.instance_id,base.obligation_id)=(c.instance_id,c.obligation_id)
 WHERE base.instance_id=$1 AND base.summary_revision=$2 AND c.source_kind='payroll' AND NOT EXISTS (
 SELECT FROM contribution.regular_adoption a
 JOIN contribution.deduction d USING(instance_id,result_id)
 JOIN contribution.adoption_line l USING(instance_id,result_id)
 JOIN contribution.obligation_line r ON (r.instance_id,r.revision)=(l.instance_id,l.revision)
 WHERE (a.instance_id,a.result_id,a.pay_line)=(c.instance_id,c.movement_id,c.source_line)
 AND (l.obligation_id,l.revision,l.allocation_id)=(c.obligation_id,c.revision,c.id)
 AND l.proof_version IS NOT NULL AND NOT l.carried AND r.summary_revision=a.revision
 AND d.source_revision=a.revision AND d.entry_kind='adopted' AND d.person_id=$3 AND d.month=$4
 AND ((NOT a.reversal AND c.original_id IS NULL AND c.cents=r.employee_cents) OR
 (a.reversal AND c.cents=-r.employee_cents AND EXISTS (
 SELECT FROM contribution.collection p WHERE p.instance_id=c.instance_id AND p.id=c.original_id
 AND p.source_kind='payroll' AND p.movement_id=d.previous_result AND p.source_line=c.source_line
 AND p.original_id IS NULL AND p.cents=-c.cents AND p.revision=c.revision)))))`,
		s.Instance, b.Revision, b.Person, b.Month+"-01").Scan(&broken)
	if err != nil {
		return dependencyFailure(err)
	}
	if broken {
		return missing()
	}
	return nil
}

// The monthly computation first selects revisions and then reads their
// values. A different valid record on the second read is not proof of a
// change. Check only the live inputs, never impose currency on an original.
func (s *Store) verifyCurrentLine(ctx context.Context, b p.Obligation, l p.ObligationLine) error {
	return s.verifyCurrentLines(ctx, b, []p.ObligationLine{l})
}

func (s *Store) verifyCurrentLines(ctx context.Context, b p.Obligation, lines []p.ObligationLine) error {
	const query = `WITH live AS (
 SELECT r.id,r.revision,r.category FROM contribution.source_record r
 WHERE r.instance_id=$1 AND r.authority_id=$2 AND r.period @> daterange($3::date,$4::date,'[)')
 AND r.revision IN ($5,$6,$7,nullif($8,'')::uuid) AND ` + currentRevisionByID + `
 )
 SELECT EXISTS (
 SELECT FROM live er
 JOIN contribution.enrollment e ON e.instance_id=$1 AND e.revision=er.revision
 JOIN live ar ON ar.revision=e.account_version AND ar.id=e.account_id
 JOIN live pr ON pr.revision=$7 AND pr.id=$9
 JOIN contribution.policy t ON t.instance_id=$1 AND t.revision=pr.revision
 WHERE er.id=$10 AND er.revision=$5 AND er.category='enrollment'
 AND ar.id=$11 AND ar.revision=$6 AND ar.category='account' AND pr.category='policy'
 AND e.person_id=$12 AND e.assignment_id=$13 AND e.kind=$14 AND t.kind=e.kind AND t.region=$15
 AND e.declared_cents=$29 AND t.employee_bps=$30 AND t.employer_bps=$31 AND e.income_year=CASE WHEN $32::boolean THEN 2025 ELSE 2024 END
 AND t.published<=(clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
 AND (nullif($8,'') IS NULL OR EXISTS(
 SELECT FROM live qr JOIN contribution.proof q ON q.instance_id=$1 AND q.revision=qr.revision
 WHERE qr.category='proof' AND qr.revision=nullif($8,'')::uuid AND qr.id=nullif($16,'')::uuid
 AND q.enrollment_id=er.id AND q.status=$17 AND q.amount_cents=$18
 AND q.origin=$19 AND q.event_id=$20 AND q.line_id=$21 AND q.source_version=$22
 AND q.business_day=nullif($23,'')::date AND CASE WHEN q.status='paid' THEN q.business_day::text ELSE '' END=$24))
 AND (SELECT coalesce(sum(c.cents) FILTER(WHERE c.source_kind='payroll'),0)=$26
 AND coalesce(sum(c.cents) FILTER(WHERE c.source_kind='other'),0)=$27
 AND coalesce(sum(c.cents) FILTER(WHERE c.source_kind='reservation'),0)=$28
 FROM contribution.collection c WHERE c.instance_id=$1 AND c.obligation_id=$25))`
	return s.checkQuoteLines(ctx, b.Authority, lines, query, func(l p.ObligationLine) []any {
		return []any{s.Instance, b.Authority, l.Period.From, l.Period.Until, l.EnrollmentVersion, l.AccountVersion, l.PolicyVersion, l.Proof.Revision,
			l.Policy, l.Enrollment, l.Account, b.Person, b.Assignment, l.Kind, b.Region, l.Proof.ID, l.Proof.Status, l.Proof.AmountCents,
			l.Proof.Origin, l.Proof.Event, l.Proof.Line, l.Proof.SourceVersion, l.Proof.BusinessDay, l.Proof.PaidOn,
			l.ID, l.PayrollCents, l.CollectedCents, l.ReservedCents, l.DeclaredCents, l.EmployeeBPS, l.EmployerBPS, l.Transferred}
	}, func() error { return verificationFailure{} })
}
