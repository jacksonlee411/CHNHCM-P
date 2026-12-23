package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"

	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type request struct {
	subject, key, action, kind string
	digest                     []byte
	original, revision         string
}

func commandDigest(action, kind string, input any) ([]byte, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(append([]byte(action+"/"+kind+"/"), data...))
	return hash[:], nil
}

func (s *RegularStore) receipt(ctx context.Context, subject, key, action, kind string, input any) (request, error) {
	var r request
	if !f.ValidID(subject) || !f.ValidID(key) {
		return r, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return r, err
	}
	if err = dbtx.Lock(ctx, "tax/request/"+s.Instance+"/"+subject+"/"+key); err != nil {
		return r, err
	}
	digest, err := commandDigest(action, kind, input)
	if err != nil {
		return r, err
	}
	r = request{subject: subject, key: key, action: action, kind: kind, digest: digest}
	var prior []byte
	var saved p.Receipt
	saved.RequestID = key
	err = tx.QueryRow(ctx, `SELECT digest,original_id::text,revision::text,action,kind FROM tax.command_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, subject, key).Scan(&prior, &r.original, &r.revision, &saved.Action, &saved.Original.Kind)
	if err == nil {
		if s.authorizeReceipt != nil {
			saved.Original.ID, saved.Original.Revision = r.original, r.revision
			if _, err = s.authorizeReceipt(ctx, saved); err != nil {
				return request{}, err
			}
		}
		if !bytes.Equal(prior, r.digest) {
			return request{}, pending()
		}
		return r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return request{}, err
	}
	var used bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.assessment WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)`, s.Instance, subject, key).Scan(&used)
	if err != nil {
		return request{}, err
	}
	if used {
		return request{}, pending()
	}
	return r, nil
}

func (s *RegularStore) saveReceipt(ctx context.Context, r request, id, revision string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.command_receipt(instance_id,subject_id,request_id,digest,action,kind,original_id,revision)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, r.subject, r.key, r.digest, r.action, r.kind, id, revision)
	return err
}

const promisedAmounts = `SELECT b.person_id::text,b.authority_id::text,c.result_id::text,t.period_id::text,to_char(t.planned_date,'YYYY-MM-DD'),
 t.current_gross,t.current_personal,t.current_tax,t.current_net`
const promisedAssessment = `
 FROM tax.promise c JOIN tax.regular_assessment t USING(instance_id,revision)
 JOIN tax.assessment b USING(instance_id,revision)
 WHERE c.instance_id=$1 AND c.id=$2 AND t.ledger_id=$3 AND c.result_id=$4`

func (s *RegularStore) paymentPromise(ctx context.Context, l accountState, a anchor) (d.Promise, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return d.Promise{}, err
	}
	var v d.Promise
	err = tx.QueryRow(ctx, promisedAmounts+promisedAssessment, s.Instance, a.commitment, l.ID, a.result).Scan(
		&v.Person, &v.Authority, &v.Result, &v.Period, &v.PlannedDate, &v.Gross, &v.Personal, &v.Tax, &v.Net)
	if err != nil {
		return v, originalError(err)
	}
	return s.promiseTransfers(ctx, tx, l, a, v)
}

func (s *RegularStore) promiseTransfers(ctx context.Context, tx pgx.Tx, l accountState, a anchor, v d.Promise) (d.Promise, error) {
	if v.Person != l.Person || v.Authority != l.Authority || v.Period != a.period || s.Payments == nil {
		return v, pending()
	}
	rows, err := tx.Query(ctx, `SELECT assignment_id::text,payer_id::text,cents FROM tax.promise_payee WHERE instance_id=$1 AND commitment_id=$2 ORDER BY assignment_id,payer_id`, s.Instance, a.commitment)
	if err != nil {
		return v, err
	}
	v.Transfers, err = pgx.CollectRows(rows, pgx.RowToStructByPos[d.Transfer])
	if err != nil {
		return v, err
	}
	return v, nil
}

func observedPayment(ev payment.Evidence) d.Payment {
	pay := d.Payment{Person: ev.Person, Period: ev.Period, Result: ev.Result, Event: ev.Event, Revision: ev.Revision, Request: ev.Request, PaidOn: ev.PaidOn, Complete: ev.Complete}
	for _, line := range ev.Lines {
		pay.Lines = append(pay.Lines, d.ClearedLine{Transfer: d.Transfer{Assignment: line.Assignment, Payer: line.Payer, Cents: line.Cents}, Line: line.Line, Reference: line.Reference})
	}
	return pay
}

func (s *RegularStore) incomeOriginal(ctx context.Context, result string) (d.WithholdingRecord, error) {
	var rec d.WithholdingRecord
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return rec, err
	}
	err = tx.QueryRow(ctx, `SELECT person_id::text,authority_id::text,result_id::text,event_id,line_id,revision,payment_event,
 to_char(paid_on,'YYYY-MM-DD'),gross,personal,withheld,net FROM tax.income_evidence WHERE instance_id=$1 AND result_id=$2`, s.Instance, result).Scan(
		&rec.Person, &rec.Authority, &rec.Result, &rec.Event, &rec.Line, &rec.Revision, &rec.PaymentEvent, &rec.PaidOn, &rec.Gross, &rec.Personal, &rec.Tax, &rec.Net)
	return rec, err
}

func (s *RegularStore) matchPayment(ctx context.Context, l accountState, a anchor, ev payment.Evidence) (d.Payment, d.WithholdingRecord, error) {
	var pay d.Payment
	var rec d.WithholdingRecord
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return pay, rec, err
	}
	v, err := s.paymentPromise(ctx, l, a)
	if err != nil {
		return pay, rec, err
	}
	pay = observedPayment(ev)
	rec, err = s.incomeOriginal(ctx, a.result)
	missing := errors.Is(err, pgx.ErrNoRows)
	if err != nil && (!missing || a.id != "") {
		return pay, rec, originalError(err)
	}
	if a.id == "" {
		// Registration can precede the first credit. Verify each original
		// as soon as it exists. Only a matched pair is ready to recognize.
		if !missing {
			if err = v.CheckRecord(rec); err != nil {
				return pay, rec, err
			}
		}
		if ev.Reversed {
			return pay, rec, adoptionChanged()
		}
		if !pay.Complete {
			return d.Payment{}, d.WithholdingRecord{}, nil
		}
		if missing {
			return d.Payment{}, d.WithholdingRecord{}, v.CheckPayment(pay)
		}
	} else {
		// Reversal no longer projects a live cleared payment. The original
		// recognition must still be proved from the adopted tax records.
		original := d.Payment{Person: l.Person, Period: a.period, Result: a.result, Complete: true}
		err = tx.QueryRow(ctx, `SELECT payment_event,payment_revision,payment_request::text,to_char(income_date,'YYYY-MM-DD')
 FROM tax.ledger_entry WHERE instance_id=$1 AND id=$2 AND ledger_id=$3 AND commitment_id=$4 AND event_id=$5 AND line_id=$6`,
			s.Instance, a.id, l.ID, a.commitment, rec.Event, rec.Line).Scan(&original.Event, &original.Revision, &original.Request, &original.PaidOn)
		if err != nil {
			return pay, rec, originalError(err)
		}
		rows, err := tx.Query(ctx, `SELECT line_id::text,reference,assignment_id::text,payer_id::text,cents
 FROM tax.payment_use WHERE instance_id=$1 AND recognition_id=$2 ORDER BY line_id`, s.Instance, a.id)
		if err != nil {
			return pay, rec, err
		}
		original.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d.ClearedLine, error) {
			var line d.ClearedLine
			err := row.Scan(&line.Line, &line.Reference, &line.Assignment, &line.Payer, &line.Cents)
			return line, err
		})
		if err != nil {
			return pay, rec, err
		}
		if err = v.CheckRecognition(original, rec); err != nil {
			return pay, rec, err
		}
		if ev.Reversed {
			return pay, rec, adoptionChanged()
		}
		if original.Request != pay.Request || original.Revision != pay.Revision || len(pay.Lines) != len(original.Lines) {
			return pay, rec, pending()
		}
		for _, line := range pay.Lines {
			if !slices.Contains(original.Lines, line) {
				return pay, rec, pending()
			}
		}
	}
	if err = v.CheckRecognition(pay, rec); err != nil {
		return pay, rec, err
	}
	return pay, rec, nil
}

func (s *RegularStore) OriginalCommitment(ctx context.Context, id string) (p.Commitment, error) {
	var v p.Commitment
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, err
	}
	if !f.ValidID(id) {
		return v, pending()
	}
	err = tx.QueryRow(ctx, `SELECT c.id::text,a.member_id::text,c.result_id::text,c.revision::text,to_char(a.planned_date,'YYYY-MM-DD'),
 coalesce(r.result_id::text,''),coalesce(e.id::text,''),coalesce(to_char(e.income_date,'YYYY-MM-DD'),''),
 CASE WHEN r.result_id IS NOT NULL THEN 'released' WHEN e.id IS NULL THEN 'pending' ELSE 'confirmed' END
 FROM tax.promise c
 JOIN LATERAL (SELECT member_id,planned_date FROM tax.regular_assessment
  -- Keep the revision as an ordered lookup key. With a plain equality
  -- on a fresh table PostgreSQL can prefer the member index by instance.
  WHERE instance_id=c.instance_id AND revision=ANY(ARRAY[c.revision])
  ORDER BY revision LIMIT 1) a ON true
 LEFT JOIN tax.ledger_entry e ON (e.instance_id,e.commitment_id)=(c.instance_id,c.id)
 LEFT JOIN tax.promise_release r ON (r.instance_id,r.commitment_id)=(c.instance_id,c.id)
 WHERE c.instance_id=$1 AND c.id=$2`, s.Instance, id).Scan(&v.ID, &v.Member, &v.Result, &v.Revision, &v.PlannedDate, &v.ReleaseResult, &v.Recognition, &v.IncomeDate, &v.Status)
	if err != nil {
		return p.Commitment{}, originalError(err)
	}
	return v, nil
}

func (s *RegularStore) RecognizeIncome(ctx context.Context, subject, key, id string, in p.RecognitionRequest) (p.Commitment, error) {
	var empty p.Commitment
	receipt, err := s.receipt(ctx, subject, key, "recognize", "recognition", struct {
		ID      string
		Request p.RecognitionRequest
	}{id, in})
	if err != nil {
		return empty, err
	}
	v, err := s.OriginalCommitment(ctx, id)
	if err != nil {
		return empty, err
	}
	if v.Member != in.Member || v.Revision != in.Expected {
		return empty, pending()
	}
	if receipt.original != "" {
		if v.Recognition != receipt.original {
			return empty, pending()
		}
		return v, nil
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	a := anchor{result: v.Result, commitment: id}
	var ledger, origin string
	var version, order int64
	err = tx.QueryRow(ctx, `SELECT ledger_id::text,period_id::text,ledger_version,opening_revision::text,planned_order FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2`, s.Instance, v.Revision).Scan(&ledger, &a.period, &version, &origin, &order)
	if err != nil {
		return empty, originalError(err)
	}
	l, err := s.lockLedger(ctx, ledger, 0)
	if err != nil {
		return empty, err
	}
	v, err = s.OriginalCommitment(ctx, id)
	if err != nil {
		return empty, err
	}
	if v.Status == "confirmed" {
		if err = s.checkChain(ctx, l, nil); err != nil {
			return empty, err
		}
		if err = s.saveReceipt(ctx, receipt, v.Recognition, v.Revision); err != nil {
			return p.Commitment{}, err
		}
		return v, nil
	}
	if v.Status != "pending" || !l.Pending || l.Version != version || l.Origin != origin || v.PlannedDate < l.LastDate || v.PlannedDate == l.LastDate && order <= l.LastOrder {
		return empty, pending()
	}
	check := paymentCheck{commitment: a.commitment}
	if err = s.verifyChain(ctx, l, &a, false, &check); err != nil {
		return empty, err
	}
	if !check.payment.Complete {
		return empty, pending()
	}
	pay, rec := check.payment, check.record
	original := f.NewID()
	tag, err := tx.Exec(ctx, `INSERT INTO tax.ledger_entry(instance_id,ledger_id,sequence,id,commitment_id,income_date,income_order,event_id,line_id,payment_event,payment_revision,payment_request)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`, s.Instance, l.ID, l.Version+1, original, id, pay.PaidOn, order, rec.Event, rec.Line, pay.Event, pay.Revision, pay.Request)
	if err != nil {
		return empty, err
	}
	if tag.RowsAffected() != 1 {
		return empty, pending()
	}
	for _, line := range pay.Lines {
		tag, err = tx.Exec(ctx, `INSERT INTO tax.payment_use(instance_id,recognition_id,line_id,reference,assignment_id,payer_id,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, s.Instance, original, line.Line, line.Reference, line.Assignment, line.Payer, line.Cents)
		if err != nil {
			return empty, err
		}
		if tag.RowsAffected() != 1 {
			return empty, pending()
		}
	}
	v.Status, v.Recognition, v.IncomeDate = "confirmed", original, pay.PaidOn
	if err = s.saveReceipt(ctx, receipt, original, v.Revision); err != nil {
		return p.Commitment{}, err
	}
	return v, nil
}
