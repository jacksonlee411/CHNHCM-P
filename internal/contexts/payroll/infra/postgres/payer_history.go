package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// The immediately preceding registration may belong to a different date.
// The last same-date registration is the source only if it was still live.
func (s *Store) payerAudit(ctx context.Context, u *unit, v *p.PayerCalculationOption) error {
	if v.Revision == "" {
		return nil
	}
	err := u.tx.QueryRow(ctx, `SELECT o.operator_id::text,coalesce((
 SELECT CASE WHEN NOT prior.deleted THEN prior.revision::text END
 FROM payroll.calculation_payer_option prior
 WHERE (prior.instance_id,prior.payer_id)=(o.instance_id,o.payer_id)
 AND lower(prior.effective)=lower(o.effective) AND prior.ordinal<o.ordinal
 ORDER BY prior.ordinal DESC LIMIT 1),'')
 FROM payroll.calculation_payer_option o WHERE o.instance_id=$1 AND o.payer_id=$2 AND o.revision=$3`,
		s.Instance, v.Payer, v.Revision).Scan(&v.Operator, &v.SourceRevision)
	if err != nil {
		return err
	}
	switch {
	case v.Deleted:
		v.Action = "delete"
	case v.SourceRevision != "":
		v.Action = "correct"
	case v.Predecessor == "":
		v.Action = "create"
	default:
		v.Action = "insert"
	}
	for _, ref := range []*string{&v.Predecessor, &v.SourceRevision} {
		if *ref == "" {
			continue
		}
		orig, e := s.payerOptionOriginal(ctx, u, v.Payer, *ref)
		if e == nil {
			e = s.readPayerOption(ctx, u, orig)
		}
		if hidden(e) {
			*ref = ""
			continue
		}
		if e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) PayerCalculationChanges(ctx context.Context, cred f.Credentials, payer string) (out p.PayerCalculationChanges, err error) {
	if !f.ValidID(payer) {
		return out, missing()
	}
	out.Items = []p.PayerCalculationOption{}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		rows, e := u.tx.Query(ctx, `SELECT `+payerOptionColumns+` FROM payroll.calculation_payer_option
 WHERE instance_id=$1 AND payer_id=$2 ORDER BY ordinal DESC`, s.Instance, payer)
		if e != nil {
			return e
		}
		log, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.PayerCalculationOption, error) { return scanPayerOption(row) })
		if e != nil {
			return e
		}
		for _, v := range log {
			if e = s.readPayerOption(ctx, u, v); hidden(e) {
				continue
			} else if e != nil {
				return e
			}
			if e = s.payerAudit(ctx, u, &v); e != nil {
				return e
			}
			out.Items = append(out.Items, v)
		}
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) PayerCalculationReceipt(ctx context.Context, cred f.Credentials, payer, key string) (out p.PayerCalculationReceipt, err error) {
	if !f.ValidID(payer) || !f.ValidID(key) {
		return out, missing()
	}
	err = s.withinReceipt(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		var revision string
		e := u.tx.QueryRow(ctx, `SELECT revision::text FROM payroll.calculation_payer_receipt
 WHERE instance_id=$1 AND subject_id=$2 AND payer_id=$3 AND request_id=$4`, s.Instance, u.subject, payer, key).Scan(&revision)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		v, e := s.payerOptionOriginal(ctx, u, payer, revision)
		if e == nil {
			e = s.readPayerOption(ctx, u, v)
		}
		if hidden(e) {
			return missing()
		}
		if e != nil {
			return e
		}
		out = p.PayerCalculationReceipt{Request: key, Result: v}
		return s.payerAudit(ctx, u, &out.Result)
	})
	return committedResult(out, err)
}
