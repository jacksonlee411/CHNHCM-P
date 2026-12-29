package postgres

import (
	"context"
	"reflect"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.RegularService = (*Store)(nil)

func sameSet(a, b []string) bool {
	a = slices.Clone(a)
	b = slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b) && len(slices.Compact(a)) == len(b)
}
func (s *Store) Quote(ctx context.Context, in p.QuoteRequest) (p.QuoteResult, error) {
	v, err := s.quote(ctx, in, nil, nil)
	return v, adoptionFailure(err)
}

func (s *Store) PayrollQuote(ctx context.Context, in p.QuoteRequest) (p.QuoteResult, bool, error) {
	var unavailable bool
	var version string
	once, _ := ctx.Value(proposalQuoteKey{}).(*proposalQuote)
	var day string
	var e error
	if once != nil {
		day, e = policyDay(ctx)
		if e != nil {
			return p.QuoteResult{}, false, adoptionFailure(e)
		}
	}
	v, e := s.quote(ctx, in, &version, &unavailable)
	if once != nil && e == nil && !unavailable && in.Expected == "" && in.Purpose == "payroll" && !once.started {
		tx, err := dbtx.Require(ctx)
		if err != nil {
			return p.QuoteResult{}, false, adoptionFailure(err)
		}
		if tx == once.tx && s.guard == once.owner.guard && s.Instance == once.owner.Instance {
			once.started = true
			once.checked = v
			once.checked.Lines = slices.Clone(v.Lines)
			once.checked.Obligation.AuthorityRevisions = slices.Clone(v.Obligation.AuthorityRevisions)
			once.assignments = slices.Clone(in.Assignments)
			once.day, once.version = day, version
		}
	}
	if unavailable {
		return p.QuoteResult{}, false, nil
	}
	return v, e == nil, adoptionFailure(e)
}
func (s *Store) quote(ctx context.Context, in p.QuoteRequest, personVersion *string, unavailable *bool) (p.QuoteResult, error) {
	s = s.checkIdentities()
	var zero p.QuoteResult
	if in.Purpose != "payroll" && in.Purpose != "tax" || !ids(in.Person) || in.Expected != "" && !ids(in.Expected) || len(in.Assignments) == 0 || !ids(in.Assignments...) {
		return zero, invalid()
	}
	if _, e := s.enterprise(ctx, s.guard); e != nil {
		return zero, e
	}
	if _, e := monthPeriod(in.Month); e != nil {
		return zero, e
	}
	head, e := s.Current(ctx, in.Person, in.Month)
	if e != nil {
		return zero, e
	}
	if unavailable != nil && (head == nil || in.Expected != "" && head.Revision != in.Expected) {
		*unavailable = true
		return zero, nil
	}
	if head == nil || in.Expected != "" && head.Revision != in.Expected {
		return zero, conflict()
	}
	if head.Person != in.Person || head.Month != in.Month {
		return zero, verificationFailure{}
	}
	if e = s.matchObligation(ctx, *head, true); e != nil {
		return zero, e
	}
	if e = s.sourceLock(ctx, head.Authority, false); e != nil {
		return zero, e
	}
	ctx = s.lockedQuote(ctx, head.Authority, head.Person)
	q, e := s.OriginalQuote(ctx, in.Person, in.Month, head.Revision)
	if e != nil {
		return zero, e
	}
	if !reflect.DeepEqual(*head, q.Obligation) {
		return zero, verificationFailure{}
	}
	if e = s.matchAssessment(ctx, q); e != nil {
		return zero, e
	}
	a, e := s.calculate(ctx, s.guard, *head, &q)
	if e != nil {
		return zero, e
	}
	same, e := s.sameSources(ctx, a, q)
	if e != nil {
		return zero, e
	}
	if !same {
		if unavailable != nil {
			*unavailable = true
			return zero, nil
		}
		return zero, conflict()
	}
	var assignments []string
	for _, u := range a.uses {
		if !slices.Contains(assignments, u.post.Assignment) {
			assignments = append(assignments, u.post.Assignment)
		}
	}
	if !sameSet(assignments, in.Assignments) {
		if unavailable != nil {
			*unavailable = true
			return zero, nil
		}
		return zero, conflict()
	}
	for i := range q.Lines {
		l := &q.Lines[i]
		current := a.quote.Lines[i]
		l.Status, l.Proof = current.Status, current.Proof
		l.PayrollCents, l.CollectedCents, l.ReservedCents = current.PayrollCents, current.CollectedCents, current.ReservedCents
		l.AvailableCents, l.ExcessCents = current.AvailableCents, current.ExcessCents
	}
	if e = s.verifyCurrentLines(ctx, q.Obligation, q.Lines); e != nil {
		return zero, e
	}
	if e = s.retained(ctx, head.Person, a.personVersion); e != nil {
		return zero, e
	}
	if personVersion != nil {
		*personVersion = a.personVersion
	}
	if in.Purpose == "tax" {
		return taxEvidence(q)
	}
	return q, nil
}
func (s *Store) refresh(ctx context.Context, b p.Obligation) (p.QuoteResult, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return p.QuoteResult{}, e
	}
	rows, e := tx.Query(ctx, "SELECT DISTINCT assignment_id::text FROM contribution.assignment_use WHERE instance_id=$1 AND revision=$2", s.Instance, b.Revision)
	if e != nil {
		return p.QuoteResult{}, dependencyFailure(e)
	}
	list, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return p.QuoteResult{}, dependencyFailure(e)
	}
	return s.Quote(ctx, p.QuoteRequest{Person: b.Person, Month: b.Month, Expected: b.Revision, Purpose: "payroll", Assignments: list})
}

func (s *Store) latestResult(ctx context.Context, b p.Obligation) (string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return "", e
	}
	rows, e := tx.Query(ctx, `SELECT c.result_id::text FROM contribution.deduction c WHERE c.instance_id=$1 AND c.person_id=$2 AND c.month=$3 AND c.entry_kind='adopted'
 AND NOT EXISTS(SELECT FROM contribution.deduction n WHERE n.instance_id=c.instance_id AND n.previous_result=c.result_id AND n.entry_kind='adopted')`, s.Instance, b.Person, b.Month+"-01")
	if e != nil {
		return "", dependencyFailure(e)
	}
	result, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
	if e != nil && e != pgx.ErrNoRows {
		return "", dependencyFailure(e)
	}
	var ok bool
	e = tx.QueryRow(ctx, `SELECT CASE WHEN $4::text='' THEN count(*)=0 ELSE
 count(*) FILTER(WHERE NOT EXISTS(SELECT FROM contribution.deduction n WHERE n.instance_id=d.instance_id AND n.previous_result=d.result_id AND n.entry_kind='adopted'))=1
 AND bool_or(d.result_id::text=$4 AND NOT EXISTS(SELECT FROM contribution.deduction n WHERE n.instance_id=d.instance_id AND n.previous_result=d.result_id AND n.entry_kind='adopted')) END
 FROM contribution.deduction d WHERE d.instance_id=$1 AND d.person_id=$2 AND d.month=$3 AND d.entry_kind='adopted'`, s.Instance, b.Person, b.Month+"-01", result).Scan(&ok)
	if e != nil {
		return "", dependencyFailure(e)
	}
	if !ok {
		return "", verificationFailure{}
	}
	return result, nil
}
func (s *Store) active(ctx context.Context, line p.Allocation) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	var active bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.collection c WHERE c.instance_id=$1 AND c.id=$2 AND c.obligation_id=$3
 AND c.revision=$4 AND c.cents=$5 AND c.source_kind='payroll' AND c.original_id IS NULL
 AND NOT EXISTS(SELECT FROM contribution.collection n WHERE n.instance_id=c.instance_id AND n.original_id=c.id))`, s.Instance, line.ID, line.Obligation, line.Revision, line.Cents).Scan(&active)
	if e != nil {
		return dependencyFailure(e)
	}
	if !active {
		return conflict()
	}
	return nil
}

// The head of the result chain may be a reversal. Only still-active
// positive allocations from that head are eligible for carry-forward.
// This does not make a reversal executable by downstream consumers.
func (s *Store) priorForApply(ctx context.Context, last string, now p.QuoteResult) ([]p.Allocation, error) {
	if last == "" {
		return nil, nil
	}
	saved, e := s.readBooked(ctx, last)
	if e != nil {
		return nil, e
	}
	prev := saved.AllocationResult
	if prev.Quote.Obligation.Person != now.Obligation.Person || prev.Quote.Obligation.Month != now.Obligation.Month {
		return nil, verificationFailure{}
	}
	if !saved.reversal {
		if e = s.requireActiveAdoption(ctx, last); e != nil {
			return nil, e
		}
	} else {
		// A reversal may release the balance without authorizing another
		// deduction. Verify the full predecessor before removing its offsets.
		// Its proof may legitimately differ from the new quote.
		if _, err := s.verifiedUses(ctx, prev.Quote.Obligation); err != nil {
			return nil, err
		}
		if _, err := s.verifyCollections(ctx, saved); err != nil {
			return nil, err
		}
		// Negative rows are the offsets of the last positive movements.
		// Earlier positive rows are retained by reference, never posted again.
		prev.Lines = slices.DeleteFunc(prev.Lines, func(v p.Allocation) bool { return !v.Carried })
		if prev.MonthCents == 0 && len(prev.Lines) == 0 {
			return nil, nil
		}
	}
	for i, l := range now.Lines {
		if l.Proof != prev.Quote.Lines[i].Proof {
			return nil, conflict()
		}
	}
	b := now.Obligation
	if prev.Quote.Obligation.Revision != b.Revision || prev.Assignment != b.Assignment || prev.MonthCents != b.AmountCents {
		return nil, conflict()
	}
	var sum int64
	for _, line := range prev.Lines {
		if e = s.active(ctx, line); e != nil {
			return nil, e
		}
		sum += line.Cents
	}
	if sum != prev.MonthCents {
		return nil, conflict()
	}
	return prev.Lines, nil
}

func (s *Store) ReserveAndApply(ctx context.Context, in p.ApplyRequest) (p.AllocationResult, error) {
	v, err := s.reserveAndApply(ctx, in)
	return v, adoptionFailure(err)
}

func (s *Store) reserveAndApply(ctx context.Context, in p.ApplyRequest) (p.AllocationResult, error) {
	s = s.checkIdentities()
	var zero p.AllocationResult
	b := in.Quote.Obligation
	if !ids(in.Result, in.Proposal, in.ProposalVersion, in.Assignment, in.PayLine, b.Revision) || in.Previous != "" && !ids(in.Previous) || !ids(in.Prior...) {
		return zero, invalid()
	}
	current, e := s.refresh(ctx, b)
	if e != nil {
		return zero, e
	}
	if !reflect.DeepEqual(current, in.Quote) || in.MonthCents != b.AmountCents || in.Assignment != b.Assignment {
		return zero, conflict()
	}
	last, e := s.latestResult(ctx, b)
	if e != nil {
		return zero, e
	}
	if in.Previous != last || in.Result == last {
		return zero, conflict()
	}
	out := p.AllocationResult{Result: in.Result, Previous: last, Proposal: in.Proposal, ProposalVersion: in.ProposalVersion, Assignment: in.Assignment, PayLine: in.PayLine, MonthCents: in.MonthCents, Quote: current}
	prior := map[string]p.Allocation{}
	active, e := s.priorForApply(ctx, last, current)
	if e != nil {
		return zero, e
	}
	var keys []string
	for _, line := range active {
		prior[line.Obligation] = line
		keys = append(keys, line.ID)
	}
	if !sameSet(in.Prior, keys) {
		return zero, conflict()
	}
	for _, l := range current.Lines {
		if l.CollectedCents != 0 || l.ReservedCents != 0 || l.ExcessCents != 0 || l.Proof.Status == "unknown" {
			return zero, conflict()
		}
		if l.EmployeeCents == 0 {
			continue
		}
		if line, ok := prior[l.ID]; ok {
			if line.Cents != l.EmployeeCents || line.Cents != l.PayrollCents || line.Revision != l.Revision {
				return zero, conflict()
			}
			line.Carried = true
			out.Lines = append(out.Lines, line)
		} else {
			if len(prior) != 0 || l.AvailableCents != l.EmployeeCents || l.PayrollCents != 0 {
				return zero, conflict()
			}
			out.Lines = append(out.Lines, p.Allocation{ID: f.NewID(), Obligation: l.ID, Revision: l.Revision, Cents: l.EmployeeCents})
			out.DeltaCents += l.EmployeeCents
		}
	}
	if out.DeltaCents != in.DeltaCents {
		return zero, conflict()
	}
	if e = s.retained(ctx, b.Person, ""); e != nil {
		return zero, e
	}
	if e = s.insertAdoption(ctx, out, false); e != nil {
		return zero, e
	}
	return out, nil
}
func (s *Store) insertAdoption(ctx context.Context, out p.AllocationResult, reversal bool) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	var batch pgx.Batch
	b := out.Quote.Obligation
	batch.Queue(`INSERT INTO contribution.deduction(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents)
 VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9)`, s.Instance, b.Person, b.Month+"-01", out.Result, out.Previous, b.Authority, b.Revision, out.MonthCents, out.DeltaCents)
	batch.Queue("INSERT INTO contribution.settlement_outbox(instance_id,result_id,source_revision) VALUES($1,$2,$3)", s.Instance, out.Result, b.Revision)
	batch.Queue("INSERT INTO contribution.regular_adoption VALUES($1,$2,$3,$4,$5,$6,$7,$8)", s.Instance, out.Result, b.Revision, out.Proposal, out.ProposalVersion, out.Assignment, out.PayLine, reversal)
	for _, l := range out.Quote.Lines {
		var id string
		for _, line := range out.Lines {
			if line.Obligation != l.ID {
				continue
			}
			id = line.ID
			if !line.Carried {
				batch.Queue(`INSERT INTO contribution.collection VALUES($1,$2,$3,$4,'payroll',$5,$6,nullif($7,'')::uuid,$8)`,
					s.Instance, line.ID, l.ID, l.Revision, out.Result, out.PayLine, line.Original, line.Cents)
			}
			batch.Queue(`INSERT INTO contribution.adoption_line VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::uuid,$8,$9,$10)`,
				s.Instance, out.Result, l.ID, l.Revision, line.ID, line.Carried, l.Proof.Revision, l.PayrollCents, l.CollectedCents, l.ReservedCents)
		}
		if id == "" {
			batch.Queue(`INSERT INTO contribution.adoption_line VALUES($1,$2,$3,$4,NULL,false,nullif($5,'')::uuid,$6,$7,$8)`,
				s.Instance, out.Result, l.ID, l.Revision, l.Proof.Revision, l.PayrollCents, l.CollectedCents, l.ReservedCents)
		}
	}

	// All checks precede these adjacent writes for one result. Keep
	// ordinary operations and reversals on the single-statement path.
	setup, _ := ctx.Value(setupKey{}).(*payrollSetup)
	if !reversal && setup != nil && setup.verifiedProofs != nil && setup.instance == s.Instance && setup.tx == tx {
		return tx.SendBatch(ctx, &batch).Close()
	}
	for _, q := range batch.QueuedQueries {
		if _, err := tx.Exec(ctx, q.SQL, q.Arguments...); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Adoption(ctx context.Context, result string) (p.AllocationResult, error) {
	saved, err := s.readBooked(ctx, result)
	return saved.AllocationResult, adoptionFailure(err)
}
func (s *Store) readBooked(ctx context.Context, result string) (bookedResult, error) {
	v, err := s.adoptionRows(ctx, result)
	if err != nil {
		return bookedResult{}, err
	}
	return s.booked(ctx, v)
}
func (s *Store) adoptionRows(ctx context.Context, result string) (p.AllocationResult, error) {
	var zero, out p.AllocationResult
	if !ids(result) {
		return zero, missing()
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return zero, e
	}
	var person, month, version string
	out.Result = result
	e = tx.QueryRow(ctx, `SELECT c.person_id::text,to_char(c.month,'YYYY-MM'),a.revision::text,coalesce(c.previous_result::text,''),
 a.proposal_id::text,a.proposal_version::text,a.assignment_id::text,a.pay_line::text,c.amount_cents,c.delta_cents
 FROM contribution.regular_adoption a JOIN contribution.deduction c USING(instance_id,result_id)
 WHERE a.instance_id=$1 AND a.result_id=$2 AND c.entry_kind='adopted' AND c.source_revision=a.revision`, s.Instance, result).Scan(&person, &month, &version, &out.Previous, &out.Proposal, &out.ProposalVersion, &out.Assignment, &out.PayLine, &out.MonthCents, &out.DeltaCents)
	if e == pgx.ErrNoRows {
		return zero, missing()
	}
	if e != nil {
		return zero, dependencyFailure(e)
	}
	out.Quote, e = s.OriginalQuote(ctx, person, month, version)
	if e != nil {
		return zero, e
	}
	for i := range out.Quote.Lines {
		l := &out.Quote.Lines[i]
		if e = s.restoreEligibility(ctx, l); e != nil {
			return zero, e
		}
		var alloc p.Allocation
		var proof string
		e = tx.QueryRow(ctx, `SELECT coalesce(a.proof_version::text,''),a.payroll_cents,a.collected_cents,a.reserved_cents,
 coalesce(c.id::text,''),coalesce(c.revision::text,''),coalesce(c.original_id::text,''),coalesce(c.cents,0),a.carried
 FROM contribution.adoption_line a LEFT JOIN contribution.collection c ON c.instance_id=a.instance_id AND c.id=a.allocation_id
 WHERE a.instance_id=$1 AND a.result_id=$2 AND a.obligation_id=$3 AND a.revision=$4`, s.Instance, result, l.ID, l.Revision).Scan(&proof, &l.PayrollCents, &l.CollectedCents, &l.ReservedCents, &alloc.ID, &alloc.Revision, &alloc.Original, &alloc.Cents, &alloc.Carried)
		if e != nil {
			return zero, dependencyFailure(e)
		}
		if l.EmployeeCents == 0 && (proof != "" || alloc != (p.Allocation{})) {
			return zero, verificationFailure{}
		}
		if l.Proof, e = s.proof(ctx, *l, proof, false); e != nil {
			return zero, e
		}
		if e = balance(l); e != nil {
			return zero, e
		}
		if alloc.ID != "" {
			alloc.Obligation = l.ID
			out.Lines = append(out.Lines, alloc)
		}
	}
	return out, nil
}

func (s *Store) Reverse(ctx context.Context, in p.ReverseRequest) (p.AllocationResult, error) {
	v, err := s.reverse(ctx, in)
	return v, adoptionFailure(err)
}

func (s *Store) reverse(ctx context.Context, in p.ReverseRequest) (p.AllocationResult, error) {
	s = s.checkIdentities()
	var zero p.AllocationResult
	if !ids(in.Person, in.Original, in.Result, in.Revision) || in.Original == in.Result {
		return zero, invalid()
	}
	original, e := s.Adoption(ctx, in.Original)
	if e != nil {
		return zero, e
	}
	b := original.Quote.Obligation
	if b.Person != in.Person || b.Month != in.Month || b.Revision != in.Revision || !slices.Equal(original.Lines, in.Lines) || in.DeltaCents != -original.DeltaCents {
		return zero, conflict()
	}
	if e = s.requireActiveAdoption(ctx, in.Original); e != nil {
		return zero, e
	}
	last, e := s.latestResult(ctx, b)
	if e != nil {
		return zero, e
	}
	if last != in.Original {
		return zero, conflict()
	}
	reverse := original
	reverse.Quote, e = s.refresh(ctx, b)
	if e != nil {
		return zero, e
	}
	if !reflect.DeepEqual(reverse.Quote.Obligation, b) {
		return zero, verificationFailure{}
	}
	for i, l := range reverse.Quote.Lines {
		prior := original.Quote.Lines[i]
		// Compare immutable data after accounting for the payroll amount posted since the initial quote.
		prior.PayrollCents = prior.EmployeeCents
		prior.AvailableCents = 0
		if prior != l {
			return zero, verificationFailure{}
		}
	}
	for _, line := range original.Lines {
		if e = s.active(ctx, line); e != nil {
			return zero, e
		}
	}
	reverse.Result, reverse.Previous, reverse.DeltaCents = in.Result, in.Original, in.DeltaCents
	reverse.MonthCents += in.DeltaCents
	reverse.Lines = nil
	for _, l := range original.Lines {
		if l.Carried {
			reverse.Lines = append(reverse.Lines, l)
			continue
		}
		l.ID, l.Original, l.Cents = f.NewID(), l.ID, -l.Cents
		reverse.Lines = append(reverse.Lines, l)
	}
	if e = s.insertAdoption(ctx, reverse, true); e != nil {
		return zero, e
	}
	return reverse, nil
}

// Tax consumes employee obligations and their own evidence. A tax projection
// cannot be used as a payroll reservation or reveal employer costs.
func taxEvidence(q p.QuoteResult) (p.QuoteResult, error) {
	b := q.Obligation
	out := p.QuoteResult{Obligation: p.Obligation{Person: b.Person, Month: b.Month, Authority: b.Authority, Revision: b.Revision, Region: b.Region, AmountCents: b.AmountCents}}
	for _, l := range q.Lines {
		// Only the owner can compare the two assessment lines. In
		// the supported transfer month the housing contributions must
		// be positive and equal. Never project the employer's cost.
		if l.Transferred && l.Kind == "housing" && (l.EmployeeCents <= 0 || l.EmployerCents != l.EmployeeCents) {
			return p.QuoteResult{}, conflict()
		}
		out.Lines = append(out.Lines, p.ObligationLine{Transferred: l.Transferred, ID: l.ID, Revision: l.Revision, Account: l.Account, AccountVersion: l.AccountVersion, Kind: l.Kind, Period: l.Period, Status: l.Status, EmployeeCents: l.EmployeeCents, Proof: l.Proof})
	}
	return out, nil
}

// Charge and withholding use the same live balances. Between the two
// projections only the wage proposal is persisted. Keep the quotation
// private to this item and its actual transaction. A different request,
// day, caller or revision must re-enter the ordinary locked verification.
type proposalQuoteKey struct{}
type proposalQuote struct {
	owner             *Store
	tx                pgx.Tx
	started, consumed bool
	checked           p.QuoteResult
	assignments       []string
	day, version      string
}

func (s *Store) ForIncomeProposal(ctx context.Context) (context.Context, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return ctx, e
	}
	if s.guard == nil {
		return ctx, verificationFailure{}
	}
	return context.WithValue(ctx, proposalQuoteKey{}, &proposalQuote{owner: s, tx: tx}), nil
}
func (s *Store) incomeProjection(ctx context.Context, in p.QuoteRequest, previous, day string, version *string) (p.QuoteResult, error) {
	once, _ := ctx.Value(proposalQuoteKey{}).(*proposalQuote)
	if once != nil && once.started && !once.consumed {
		once.consumed = true
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return p.QuoteResult{}, e
		}
		b := once.checked.Obligation
		if previous == "" && once.tx == tx && once.owner.Instance == s.Instance && once.owner.guard == s.guard && once.day == day &&
			b.Person == in.Person && b.Month == in.Month && b.Revision == in.Expected && sameSet(once.assignments, in.Assignments) {
			*version = once.version
			return once.checked, nil
		}
	}
	return s.quote(ctx, in, version, nil)
}
