//go:build integration || localchannel

package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// IndependentIncome is issued by the withholding source. The channel
// administrator supplies the original values independently from payroll.
type IndependentIncome = d.WithholdingRecord

func (s *RegularStore) lockIndependentIncome(ctx context.Context, in IndependentIncome) error {
	if !f.ValidID(in.Person) || !f.ValidID(in.Authority) || !f.ValidID(in.Result) || strings.TrimSpace(in.Event) == "" || strings.TrimSpace(in.Line) == "" || strings.TrimSpace(in.Revision) == "" || strings.TrimSpace(in.PaymentEvent) == "" || !f.ValidDate(in.PaidOn) {
		return pending()
	}
	return dbtx.Lock(ctx, "tax/original/"+s.Instance+"/"+in.Result)
}

func (s *RegularStore) storeIndependentIncome(ctx context.Context, in IndependentIncome) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.income_evidence(instance_id,event_id,line_id,revision,person_id,authority_id,result_id,payment_event,paid_on,gross,personal,withheld,net)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT DO NOTHING`, s.Instance, in.Event, in.Line, in.Revision, in.Person, in.Authority, in.Result, in.PaymentEvent, in.PaidOn, in.Gross, in.Personal, in.Tax, in.Net)
	if err != nil {
		return err
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.income_evidence WHERE instance_id=$1 AND event_id=$2 AND line_id=$3 AND revision=$4 AND person_id=$5 AND authority_id=$6 AND result_id=$7 AND payment_event=$8 AND paid_on=$9 AND gross=$10 AND personal=$11 AND withheld=$12 AND net=$13)`, s.Instance, in.Event, in.Line, in.Revision, in.Person, in.Authority, in.Result, in.PaymentEvent, in.PaidOn, in.Gross, in.Personal, in.Tax, in.Net).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return pending()
	}
	return nil
}

// LocalPromiseRef names the specific regular promise on every signed
// submission. This is a reference, never a second payroll calculation.
type LocalPromiseRef struct {
	ID, Revision, Result, Person, Period, Authority string
}

// Lock the ledger before reading payment evidence. The commitment must
// still belong to this person and this exact assessment after the wait.
func (s *RegularStore) localPromise(ctx context.Context, ref LocalPromiseRef) (d.Promise, bool, error) {
	var empty d.Promise
	if !f.ValidID(ref.ID) || !f.ValidID(ref.Revision) || !f.ValidID(ref.Result) || !f.ValidID(ref.Person) || !f.ValidID(ref.Period) || !f.ValidID(ref.Authority) {
		return empty, false, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, false, err
	}
	// Resolve the immutable assessment first. Recheck the exact promise,
	// result, account, original opening and status after acquiring the locks.
	var ledger string
	if err = tx.QueryRow(ctx, `SELECT ledger_id::text FROM tax.regular_assessment
 WHERE instance_id=$1 AND revision=$2 AND period_id=$3`, s.Instance, ref.Revision, ref.Period).Scan(&ledger); err != nil {
		return empty, false, originalError(err)
	}
	l, err := s.lockLedgerOpening(ctx, ledger)
	if err != nil {
		return empty, false, err
	}
	if l.Person != ref.Person || l.Authority != ref.Authority {
		return empty, false, pending()
	}

	var v d.Promise
	var version, order int64
	var status string
	err = tx.QueryRow(ctx, promisedAmounts+`,t.ledger_version,t.planned_order,
 coalesce((SELECT CASE WHEN e.ledger_id=t.ledger_id AND e.sequence=t.ledger_version+1 AND e.income_date=t.planned_date
 AND e.income_order=t.planned_order THEN 'confirmed' ELSE 'invalid' END FROM tax.ledger_entry e
 WHERE e.instance_id=c.instance_id AND e.commitment_id=c.id),'pending')`+
		promisedAssessment+`
 AND c.revision=$5 AND t.period_id=$6 AND t.opening_revision=$7
 AND NOT EXISTS(SELECT FROM tax.promise_release r WHERE r.instance_id=c.instance_id AND r.commitment_id=c.id)`,
		s.Instance, ref.ID, l.ID, ref.Result, ref.Revision, ref.Period, l.Origin).Scan(&v.Person, &v.Authority, &v.Result, &v.Period, &v.PlannedDate,
		&v.Gross, &v.Personal, &v.Tax, &v.Net, &version, &order, &status)
	if err != nil {
		return empty, false, originalError(err)
	}
	if status == "invalid" {
		return empty, false, pending()
	}
	confirmed := status == "confirmed"
	if !confirmed {
		// The selected commitment is not released. It must be pending at
		// the tip of this account, never an inconsistent or foreign entry.

		err = tx.QueryRow(ctx, `SELECT coalesce(tip.sequence,1),coalesce(to_char(tip.income_date,'YYYY-MM-DD'),''),coalesce(tip.income_order,0)
 FROM (VALUES(1)) seed(n) LEFT JOIN LATERAL
 (SELECT sequence,income_date,income_order FROM tax.ledger_entry WHERE instance_id=$1 AND ledger_id=$2 ORDER BY sequence DESC LIMIT 1) tip ON true`,
			s.Instance, l.ID).Scan(&l.Version, &l.LastDate, &l.LastOrder)
		if err != nil {
			return empty, false, err
		}
		if l.Version != version || !l.AcceptsIncome(v.PlannedDate, order) {
			return empty, false, pending()
		}
	}
	v, err = s.promiseTransfers(ctx, tx, l, anchor{commitment: ref.ID, result: ref.Result, period: ref.Period}, v)
	return v, confirmed, err
}

// Payment operators cannot supply an alternate person, result or value
// date. The bank still checks the actual request, lines and references.
func (s *RegularStore) CheckLocalPayment(ctx context.Context, ref LocalPromiseRef, paidOn string, credit []payment.CreditLine) error {
	v, _, err := s.localPromise(ctx, ref)
	if err != nil {
		return err
	}
	if v.PlannedDate != paidOn {
		return pending()
	}
	if credit != nil {
		return v.CheckTransferLines(observedPayment(payment.Evidence{Lines: credit}).Lines)
	}
	return nil
}

// Accepted proof remains replayable even after the corresponding payment
// is reversed. A new proof requires a complete and unreversed transfer.
func (s *RegularStore) AcceptLocalIncome(ctx context.Context, ref LocalPromiseRef, in IndependentIncome) error {
	v, confirmed, err := s.localPromise(ctx, ref)
	if err != nil {
		return err
	}
	if err = v.CheckRecord(in); err != nil {
		return err
	}
	if err = s.lockIndependentIncome(ctx, in); err != nil {
		return err
	}
	previous, err := s.incomeOriginal(ctx, ref.Result)
	if err == nil {
		if previous != in {
			return pending()
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if confirmed || s.Payments == nil {
		return pending()
	}
	evidence, err := s.Payments.PaymentEvidence(ctx, ref.Person, ref.Period, ref.Result)
	if err != nil {
		return VerificationFailure(err)
	}
	if !evidence.Occupied || !evidence.Complete || evidence.Reversed {
		return pending()
	}
	if err = v.CheckRecognition(observedPayment(evidence), in); err != nil {
		return err
	}
	return s.storeIndependentIncome(ctx, in)
}
