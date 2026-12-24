package postgres

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// A RegularStore is constructed for one authorized operation. Each resolver
// reuses the caller's transaction and guard. No domain opens its own pool.
type RegularStore struct {
	// Bound only for a public operator. Internal ledger operations run
	// under their caller's own authorization and have no operator session.
	authorizeReceipt func(context.Context, p.Receipt) (p.Receipt, error)
	WageUse          func(context.Context, p.Plan, string, []p.SourceSlice) ([]p.SourceSlice, error)
	*Store
	Payments      pay.EvidenceReader
	Posts         st.StatutorySources
	Principal     func(context.Context, string, f.Period, string) ([]p.PrincipalUse, error)
	PlanMatches   func(context.Context, p.Plan) (bool, error)
	Plan          func(context.Context, string, string) (p.Plan, error)
	Employment    func(context.Context, string, string, f.Period) ([]p.SourceSlice, error)
	Contributions func(context.Context, p.Plan) (ContributionBasis, error)
	CheckSources  func(ctx context.Context, result string, reversing bool) error
}

type ContributionBasis struct {
	Revision string
	Expected []string
	Proofs   []ContributionProof
}

type ContributionProof struct {
	TransferHousing                                                                                                                    bool `json:"transferHousing,omitempty"`
	Person, Month, Account, Kind, Obligation, Revision, ProofRevision, Origin, Event, Line, SourceVersion, Status, PaidOn, BusinessDay string
	Paid, Limit                                                                                                                        int64
}

type accountState struct {
	d.Ledger
	ID, Origin, Authority string
	Confirmed             []anchor
	// Projection-only fields stay out of the persisted assessment digest.
	opening  d.Totals
	claimed  map[deductionLineKey]int64
	selected map[deductionUnit]bool
	check    *deductionCheck
}
type anchor struct {
	id, result, period, commitment                    string
	sequence                                          int64
	entry                                             p.LedgerEntry
	rules                                             taxRulePair
	origin, policy, proposal, proposalRevision, month string
	base                                              int64
	postCount                                         int
	deductionDelta                                    d.Totals
	digest                                            []byte
}

// Read the immutable adoption once, together with the promise. For a
// confirmed prefix the statement covers all entries in sequence order.
const anchorColumns = `c.id::text,c.result_id::text,a.period_id::text,a.revision::text,a.ledger_version,
 a.opening_revision::text,to_char(a.planned_date,'YYYY-MM-DD'),a.planned_order,
 a.registration_revision::text,a.identity_revision::text,a.policy_revision::text,
 a.proposal_id::text,a.proposal_revision::text,to_char(q.month,'YYYY-MM'),q.authority_use_count,a.deduction_digest`

// Bind the unique revision before checking the ledger. Otherwise a
// nested loop can traverse every assessment on that ledger for each
// entry. Keep the ordered revision lookup used by OriginalCommitment.
const anchorAssessment = ` CROSS JOIN LATERAL (
 SELECT instance_id,revision,period_id,ledger_id,ledger_version,opening_revision,
 planned_date,planned_order,registration_revision,identity_revision,policy_revision,
 proposal_id,proposal_revision,current_gross,deducted,current_tax,deduction_digest,
 income,exempt,expenses,special,additional,other_amount,relief,withheld
 FROM tax.regular_assessment
 WHERE instance_id=c.instance_id AND revision=ANY(ARRAY[c.revision])
 ORDER BY revision LIMIT 1
 ) a JOIN tax.assessment q ON (q.instance_id,q.revision)=(a.instance_id,a.revision) `

func (v *anchor) fields() []any {
	return []any{&v.commitment, &v.result, &v.period, &v.entry.Assessment, &v.base,
		&v.origin, &v.entry.Date, &v.entry.Order, &v.rules.registration, &v.rules.identity, &v.policy,
		&v.proposal, &v.proposalRevision, &v.month, &v.postCount, &v.digest}
}

func originalError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return pending()
	}
	return err
}

// Lock the original owner, deductions and ledger in the same order for
// recognition and for evidence intake. Both require an intact opening.
func (s *RegularStore) lockLedgerOpening(ctx context.Context, id string) (accountState, error) {
	var l accountState
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return l, err
	}
	if !f.ValidID(id) {
		return l, pending()
	}
	l.ID = id
	var seq bool
	err = tx.QueryRow(ctx, `SELECT l.person_id::text,l.scope_id::text,w.authority_id::text,l.income_year::text,l.income_class,l.currency,current_setting('enable_seqscan')::boolean
 FROM tax.ledger l JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(l.instance_id,l.scope_id)
 WHERE l.instance_id=$1 AND l.id=$2`, s.Instance, id).Scan(&l.Person, &l.Withholding, &l.Authority, &l.Year, &l.IncomeClass, &l.Currency, &seq)
	if err != nil {
		return l, originalError(err)
	}
	// Keep the same transaction-wide advisory locks and their order.
	// Do not take the opening snapshot until the last wait has finished.
	// The three lookups are keyed by ledger or by exact revision. On
	// small or recently imported ledgers, even a prepared plan can visit
	// every other person's months. Scope the setting to this lookup.
	// Always consume all three locks, including when seqscan is already off.
	_, err = tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT pg_advisory_xact_lock(hashtextextended(k,0))
 FROM unnest($1::text[]) WITH ORDINALITY AS locks(k,pos) ORDER BY pos
)
SELECT count(*), CASE WHEN $2 THEN set_config('enable_seqscan','off',true) END FROM locked`, []string{
		"tax/source/" + s.Instance + "/" + l.Authority,
		"tax/deductions/" + s.Instance + "/" + l.Person,
		"tax/ledger/" + s.Instance + "/" + id,
	}, seq)
	if err != nil {
		return l, err
	}
	err = s.readLedgerOpening(ctx, tx, id, &l)
	if seq {
		if _, restore := tx.Exec(ctx, "SET LOCAL enable_seqscan=on"); restore != nil {
			return l, errors.Join(err, restore)
		}
	}
	return l, err
}

func (s *RegularStore) readLedgerOpening(ctx context.Context, tx pgx.Tx, id string, l *accountState) error {
	// A zero opening needs its own verified record. A deleted or ambiguous
	// opening must not expose an older revision as the current one.
	// The unique (instance, id, previous) key admits at most one
	// successor. Keep the lookup ordered by previous so a long revision
	// chain is not rescanned in ordinal order for each prior version.
	// The source FK binds a successor to the same ID even on deletion.
	// Resolve heads before reading months. Otherwise a custom plan can
	// aggregate every superseded opening first. Count all months as
	// well as those in range before accepting their sums.
	rows, err := tx.Query(ctx, `WITH candidates AS MATERIALIZED (
 SELECT o.revision,o.no_prior,o.through_month FROM tax.opening o WHERE o.instance_id=$1 AND o.ledger_id=$2
), originals AS MATERIALIZED (
 SELECT r.revision,r.id,c.no_prior,c.through_month FROM candidates c CROSS JOIN LATERAL (
  SELECT revision,id,scope_id,person_id,kind,action FROM tax.source_record
  WHERE instance_id=$1 AND revision=c.revision OFFSET 0
 ) r WHERE r.scope_id=$3 AND r.person_id=$4 AND r.kind='opening' AND r.action<>'delete'
), heads AS MATERIALIZED (
 SELECT o.revision,o.no_prior,o.through_month FROM originals o LEFT JOIN LATERAL (
  SELECT n.previous FROM tax.source_record n
  WHERE n.instance_id=$1 AND n.id=o.id AND n.previous=ANY(ARRAY[o.revision])
  ORDER BY n.previous LIMIT 1
 ) successor ON true WHERE successor.previous IS NULL
)
SELECT c.revision::text,c.no_prior,coalesce(to_char(c.through_month,'YYYY-MM'),''),m.*
 FROM heads c
 CROSS JOIN LATERAL (
 SELECT count(*),count(*) FILTER(WHERE month >= $5::date AND month<=c.through_month),
  coalesce(sum(income),0),coalesce(sum(exempt),0),coalesce(sum(expenses),0),coalesce(sum(special),0),
  coalesce(sum(additional),0),coalesce(sum(other_amount),0),coalesce(sum(relief),0),coalesce(sum(withheld),0)
 FROM tax.opening_month WHERE instance_id=$1 AND revision=c.revision
 ) m`, s.Instance, id, l.Withholding, l.Person, l.Year+"-01-01")
	if err != nil {
		return err
	}
	var zero bool
	var count, inRange int
	fields := append([]any{&l.Origin, &zero, &l.OpeningThrough, &count, &inRange}, totalFields(&l.Totals)...)
	_, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (int, error) {
		return 0, row.Scan(fields...)
	})
	if errors.Is(err, pgx.ErrTooManyRows) {
		return pending()
	}
	if err != nil {
		return originalError(err)
	}
	if zero {
		if count != 0 {
			return pending()
		}
		l.NoPriorEvidence = l.Origin
	} else {
		if !f.ValidDate(l.OpeningThrough+"-01") || l.OpeningThrough[:4] != l.Year {
			return pending()
		}
		months, _ := strconv.Atoi(l.OpeningThrough[5:])
		if count != months || inRange != months {
			return pending()
		}
		l.OpeningRevision = l.Origin

	}
	if _, ok := l.Totals.Increase(d.Totals{}); !ok {
		return pending()
	}
	l.opening = l.Totals
	l.Version = 1
	return nil
}

func (s *RegularStore) lockLedger(ctx context.Context, id string, through int64) (accountState, error) {
	if through < 0 {
		return accountState{}, pending()
	}
	l, err := s.lockLedgerOpening(ctx, id)
	if err != nil {
		return l, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return l, err
	}
	rows, err := tx.Query(ctx, `SELECT `+anchorColumns+`,e.id::text,e.sequence,
 e.recorded_at,a.current_gross,a.deducted,a.current_tax,to_char(e.income_date,'YYYY-MM-DD'),e.income_order,
 a.income,a.exempt,a.expenses,a.special,a.additional,a.other_amount,a.relief,a.withheld
 FROM tax.ledger_entry e CROSS JOIN LATERAL (
 SELECT instance_id,id,result_id,revision FROM tax.promise
 WHERE instance_id=e.instance_id AND id=ANY(ARRAY[e.commitment_id])
 ORDER BY id LIMIT 1
 ) c `+anchorAssessment+`
 WHERE e.ledger_id=a.ledger_id AND e.instance_id=$1 AND e.ledger_id=$2 AND ($3::bigint=0 OR e.sequence<=$3) ORDER BY e.sequence`, s.Instance, id, through)
	if err != nil {
		return l, err
	}
	l.Confirmed, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (anchor, error) {
		var v anchor
		var date string
		var order, gross, deducted, tax int64
		var recorded time.Time
		previous := l.Ledger
		args := append(v.fields(), &v.id, &v.sequence, &recorded, &gross, &deducted, &tax, &date, &order)
		if err := r.Scan(append(args, totalFields(&l.Totals)...)...); err != nil {
			return v, err
		}
		if date != v.entry.Date || order != v.entry.Order || recorded.IsZero() || v.base != l.Version || v.sequence != v.base+1 || v.origin != l.Origin || !previous.AcceptsIncome(date, order) {
			return v, pending()
		}
		delta, ok := l.Totals.Increase(previous.Totals)
		if !ok || delta.Income != gross || delta.Special != deducted || delta.Withheld != tax {
			return v, pending()
		}
		v.entry.Recognition, v.entry.Commitment, v.entry.Sequence = v.id, v.commitment, v.sequence
		v.entry.RecordedAt = recorded.UTC().Format(time.RFC3339Nano)
		v.deductionDelta = delta
		v.entry.Current, v.entry.Cumulative = amounts(delta), amounts(l.Totals)
		l.Version, l.LastDate, l.LastOrder = v.sequence, date, order
		return v, nil
	})
	if err != nil {
		return l, err
	}
	// A join must not silently discard a missing adoption at the end.
	var last int64
	if err = tx.QueryRow(ctx, `SELECT coalesce(max(sequence),1) FROM tax.ledger_entry WHERE instance_id=$1 AND ledger_id=$2 AND ($3::bigint=0 OR sequence<=$3)`, s.Instance, id, through).Scan(&last); err != nil {
		return l, err
	}
	if last != l.Version || through != 0 && through != l.Version {
		return l, pending()
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.promise c JOIN tax.regular_assessment a USING(instance_id,revision)
 WHERE c.instance_id=$1 AND a.ledger_id=$2 AND NOT EXISTS(SELECT FROM tax.ledger_entry e WHERE e.instance_id=c.instance_id AND e.commitment_id=c.id)
 AND NOT EXISTS(SELECT FROM tax.promise_release r WHERE r.instance_id=c.instance_id AND r.commitment_id=c.id))`, s.Instance, id).Scan(&l.Pending)
	return l, err
}

func totalFields(t *d.Totals) []any {
	return []any{&t.Income, &t.Exempt, &t.Expenses, &t.Special, &t.Additional, &t.Other, &t.Relief, &t.Withheld}
}

// Lock every dependent payment period in one order. Do not cross accounts
// merely because a person also had a different legal withholding agent.
func (s *RegularStore) checkChain(ctx context.Context, l accountState, current *anchor) error {
	return s.verifyChain(ctx, l, current, false, nil)
}

// Only a requested preview or recognition receives the exact evidence
// already checked under the payment lock. No second read or cached ledger.
type paymentCheck struct {
	reversing  bool
	occupied   bool
	commitment string
	payment    d.Payment
	record     d.WithholdingRecord
}

// A changed original is a reason to stop a new adoption, but does not
// waive verification of a later original. Keep the selected use's
// current-vs-historical rules intact and reject the changed chain at
// the end. A subsequent unknown failure always takes precedence.
func (s *RegularStore) verifyChain(ctx context.Context, l accountState, current *anchor, history bool, selected *paymentCheck) error {
	var invalid error
	keepChecking := func(err error) bool {
		if !isAdoptionChange(err) {
			return false
		}
		invalid = err
		return true
	}
	uses := newDeductionHistory()
	uses.selected = l.selected
	verifyDeductions := func() error {
		if l.claimed != nil && !maps.Equal(l.claimed, uses.amounts) {
			return pending()
		}
		if l.check != nil {
			return l.check.original.includesPrevious(uses)
		}
		return nil
	}
	if err := s.openingDeductions(ctx, l, uses); err != nil && !keepChecking(err) {
		return err
	}
	all := slices.Clone(l.Confirmed)
	if current != nil {
		all = append(all, *current)
	}
	if len(all) == 0 {
		if err := verifyDeductions(); err != nil {
			return err
		}
		return invalid
	}
	if s.Payments == nil || s.CheckSources == nil || s.Employment == nil {
		return f.Fail(503, "M11_VERIFICATION", "所得原件暂时无法核实")
	}
	var corrections filingRevisions
	for _, v := range all {
		if err := s.checkTaxUse(ctx, l, v, history, &corrections, uses); err != nil && !keepChecking(err) {
			return err
		}
		// Only the exact pending promise being offset may rely on the
		// original payer qualification. Other entries still need current checks.
		reversing := selected != nil && selected.reversing && current != nil && v.result == current.result && v.commitment == selected.commitment
		if err := s.CheckSources(ctx, v.result, reversing); err != nil && !keepChecking(err) {
			return err
		}
	}
	if err := verifyDeductions(); err != nil {
		return err
	}
	slices.SortFunc(all, func(a, b anchor) int { return strings.Compare(a.period, b.period) })
	for _, v := range all {
		ev, err := s.Payments.PaymentEvidence(ctx, l.Person, v.period, v.result)
		if err != nil {
			return VerificationFailure(err)
		}
		if ev.Person != l.Person || ev.Period != v.period || ev.Result != v.result ||
			(ev.Complete || ev.Reversed) && !ev.Occupied || ev.Reversed && ev.Complete {
			return pending()
		}
		capture := selected != nil && v.commitment == selected.commitment
		observed, record, err := s.matchPayment(ctx, l, v, ev)
		if err != nil {
			if !keepChecking(err) {
				return err
			}
			continue
		}
		if capture {
			selected.occupied = ev.Occupied
			selected.payment, selected.record = observed, record
		}
	}
	return invalid
}

func (s *RegularStore) LedgerAt(ctx context.Context, id string, through int64) (p.LedgerView, error) {
	l, err := s.lockLedger(ctx, id, through)
	if err != nil {
		return p.LedgerView{}, err
	}
	return s.ledgerView(ctx, l, through)
}

func amounts(t d.Totals) p.LedgerAmounts {
	return p.LedgerAmounts{Income: t.Income, Exempt: t.Exempt, Expenses: t.Expenses, Special: t.Special, Additional: t.Additional, Other: t.Other, Relief: t.Relief, Withheld: t.Withheld}
}

func (s *RegularStore) ledgerView(ctx context.Context, l accountState, through int64) (p.LedgerView, error) {
	status := "confirmed"
	if l.Pending && through == 0 {
		status = "pending"
	}
	if err := s.verifyChain(ctx, l, nil, true, nil); err != nil {
		if !isAdoptionChange(err) {
			return p.LedgerView{}, err
		}
		status = "invalid"
	}
	out := p.LedgerView{ID: l.ID, Person: l.Person, Scope: l.Withholding, Year: l.Year, Opening: l.Origin, Version: l.Version, LastDate: l.LastDate, Status: status,
		LedgerAmounts: amounts(l.Totals), OpeningTotals: amounts(l.opening), Entries: make([]p.LedgerEntry, len(l.Confirmed))}
	for i, row := range l.Confirmed {
		out.Entries[i] = row.entry
	}
	return out, nil
}

func isAdoptionChange(err error) bool { return p.IsAdoptionChanged(err) }
func adoptionChanged() error          { return p.AdoptionChanged() }
