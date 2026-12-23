package postgres

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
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
	opening d.Totals
}
type anchor struct {
	id, result, period, commitment string
	sequence                       int64
	entry                          p.LedgerEntry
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
	err = tx.QueryRow(ctx, `SELECT l.person_id::text,l.scope_id::text,w.authority_id::text,l.income_year::text,l.income_class,l.currency
 FROM tax.ledger l JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(l.instance_id,l.scope_id)
 WHERE l.instance_id=$1 AND l.id=$2`, s.Instance, id).Scan(&l.Person, &l.Withholding, &l.Authority, &l.Year, &l.IncomeClass, &l.Currency)
	if err != nil {
		return l, originalError(err)
	}
	if err = dbtx.Lock(ctx, "tax/source/"+s.Instance+"/"+l.Authority); err != nil {
		return l, err
	}
	if err = dbtx.Lock(ctx, "tax/deductions/"+s.Instance+"/"+l.Person); err != nil {
		return l, err
	}
	if err = dbtx.Lock(ctx, "tax/ledger/"+s.Instance+"/"+id); err != nil {
		return l, err
	}
	// A zero opening needs its own verified record. A deleted or ambiguous
	// opening must not expose an older revision as the current one.
	rows, err := tx.Query(ctx, `SELECT o.revision::text,o.no_prior,coalesce(to_char(o.through_month,'YYYY-MM'),''),
 (SELECT count(*) FROM tax.opening_month m WHERE (m.instance_id,m.revision)=(o.instance_id,o.revision))
 FROM tax.opening o JOIN tax.source_record r USING(instance_id,revision)
 WHERE o.instance_id=$1 AND o.ledger_id=$2 AND r.scope_id=$3 AND r.person_id=$4 AND r.action<>'delete'
 AND NOT EXISTS (SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)`, s.Instance, id, l.Withholding, l.Person)
	if err != nil {
		return l, err
	}
	var zero bool
	var count int
	_, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (int, error) {
		return 0, row.Scan(&l.Origin, &zero, &l.OpeningThrough, &count)
	})
	if errors.Is(err, pgx.ErrTooManyRows) {
		return l, pending()
	}
	if err != nil {
		return l, originalError(err)
	}
	if zero {
		if count != 0 {
			return l, pending()
		}
		l.NoPriorEvidence = l.Origin
	} else {
		if !f.ValidDate(l.OpeningThrough+"-01") || l.OpeningThrough[:4] != l.Year {
			return l, pending()
		}
		months, _ := strconv.Atoi(l.OpeningThrough[5:])
		if count != months {
			return l, pending()
		}
		l.OpeningRevision = l.Origin
		err = tx.QueryRow(ctx, `SELECT sum(income),sum(exempt),sum(expenses),sum(special),sum(additional),sum(other_amount),sum(relief),sum(withheld)
 FROM tax.opening_month WHERE instance_id=$1 AND revision=$2 AND month BETWEEN $3 AND $4 HAVING count(*)=$5`, s.Instance, l.Origin, l.Year+"-01-01", l.OpeningThrough+"-01", months).Scan(totalFields(&l.Totals)...)
		if err != nil {
			return l, originalError(err)
		}
	}
	if _, ok := l.Totals.Increase(d.Totals{}); !ok {
		return l, pending()
	}
	l.opening = l.Totals
	l.Version = 1
	return l, nil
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
	rows, err := tx.Query(ctx, `SELECT e.id::text,c.result_id::text,a.period_id::text,c.id::text,e.sequence,
 c.revision::text,e.recorded_at,a.current_gross,a.deducted,a.current_tax,
 to_char(e.income_date,'YYYY-MM-DD'),e.income_order,a.opening_revision::text,a.ledger_version,
 a.income,a.exempt,a.expenses,a.special,a.additional,a.other_amount,a.relief,a.withheld,
 to_char(a.planned_date,'YYYY-MM-DD'),a.planned_order
 FROM tax.ledger_entry e JOIN tax.promise c ON (c.instance_id,c.id)=(e.instance_id,e.commitment_id)
 JOIN tax.regular_assessment a ON (a.instance_id,a.revision,a.ledger_id)=(c.instance_id,c.revision,e.ledger_id)
 WHERE e.instance_id=$1 AND e.ledger_id=$2 AND ($3::bigint=0 OR e.sequence<=$3) ORDER BY e.sequence`, s.Instance, id, through)
	if err != nil {
		return l, err
	}
	l.Confirmed, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (anchor, error) {
		var v anchor
		var origin, date, planned string
		var plannedOrder, gross, deducted, tax int64
		var recorded time.Time
		previous := l.Ledger
		var base, order int64
		args := []any{&v.id, &v.result, &v.period, &v.commitment, &v.sequence, &v.entry.Assessment, &recorded, &gross, &deducted, &tax, &date, &order, &origin, &base}
		args = append(args, totalFields(&l.Totals)...)
		if err := r.Scan(append(args, &planned, &plannedOrder)...); err != nil {
			return v, err
		}
		if date != planned || order != plannedOrder || recorded.IsZero() || base != l.Version || v.sequence != base+1 || origin != l.Origin || !previous.AcceptsIncome(date, order) {
			return v, pending()
		}
		delta, ok := l.Totals.Increase(previous.Totals)
		if !ok || delta.Income != gross || delta.Special != deducted || delta.Withheld != tax {
			return v, pending()
		}
		v.entry.Recognition, v.entry.Commitment, v.entry.Sequence = v.id, v.commitment, v.sequence
		v.entry.Date, v.entry.Order, v.entry.RecordedAt = date, order, recorded.UTC().Format(time.RFC3339Nano)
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
	if err := s.checkOpeningUses(ctx, l); err != nil && !keepChecking(err) {
		return err
	}
	all := slices.Clone(l.Confirmed)
	if current != nil {
		all = append(all, *current)
	}
	if len(all) == 0 {
		return invalid
	}
	if s.Payments == nil || s.CheckSources == nil || s.Employment == nil {
		return f.Fail(503, "M11_VERIFICATION", "所得原件暂时无法核实")
	}
	for _, v := range all {
		if err := s.checkTaxUse(ctx, l, v, history); err != nil && !keepChecking(err) {
			return err
		}
		// Only the exact pending promise being offset may rely on the
		// original payer qualification. Other entries still need current checks.
		reversing := selected != nil && selected.reversing && current != nil && v.result == current.result && v.commitment == selected.commitment
		if err := s.CheckSources(ctx, v.result, reversing); err != nil && !keepChecking(err) {
			return err
		}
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
