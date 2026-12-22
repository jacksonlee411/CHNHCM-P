package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Source reads a specific immutable revision. Callers check the returned
// record and its original scope before disclosing any fields.
func (s *RegularStore) Source(ctx context.Context, kind, id, rev string) (p.Source, error) {
	var v p.Source
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, err
	}
	if !f.ValidID(rev) || !f.ValidID(id) {
		return v, pending()
	}
	err = tx.QueryRow(ctx, `SELECT r.id::text,r.revision::text,coalesce(r.previous::text,''),r.kind,r.action,r.operator_id::text,to_jsonb(r.recorded_at)#>>'{}',
 w.authority_id::text,w.id::text,coalesce(r.person_id::text,''),to_char(lower(r.period),'YYYY-MM-DD'),coalesce(to_char(upper(r.period),'YYYY-MM-DD'),'')
 FROM tax.source_record r JOIN tax.withholding_scope w ON (r.instance_id,r.scope_id)=(w.instance_id,w.id)
 WHERE r.instance_id=$1 AND r.kind=$2 AND r.id=$3 AND r.revision=$4`, s.Instance, kind, id, rev).Scan(&v.ID, &v.Revision, &v.Previous, &v.Kind, &v.Action, &v.Subject, &v.RecordedAt, &v.Authority, &v.Scope, &v.Person, &v.From, &v.Until)
	if err != nil {
		return v, originalError(err)
	}
	v.Capabilities = map[string]p.Capability{}
	if v.Action == "delete" {
		return v, nil
	}
	if kind == "registration" || kind == "policy" {
		spans, e := s.principal(ctx, rev)
		if e != nil {
			return v, e
		}
		if len(spans) == 0 {
			return v, pending()
		}
		v.PurposeVersion = spans[0].PurposeVersion
		if e = validatePrincipal(v.Period, v.PurposeVersion, spans); e != nil {
			return v, e
		}
	}
	switch kind {
	case "registration":
		x := new(p.Registration)
		err = tx.QueryRow(ctx, `SELECT region,registration_no FROM tax.withholding_registration WHERE instance_id=$1 AND revision=$2`, s.Instance, rev).Scan(&x.Region, &x.Number)
		v.Registration = x
	case "identity":
		x := new(p.Identity)
		err = tx.QueryRow(ctx, `SELECT assignment_id::text,registration_revision::text,residence,expense_method,evidence,housing_average_2024_cents,coalesce(housing_average_2024_proof,'') FROM tax.tax_identity WHERE instance_id=$1 AND revision=$2`, s.Instance, rev).Scan(&x.Assignment, &x.Registration, &x.Residence, &x.Method, &x.Evidence, &x.HousingAverage2024, &x.HousingProof2024)
		v.Identity = x
	case "policy":
		x := new(p.Policy)
		err = tx.QueryRow(ctx, `SELECT region,reference,to_char(published,'YYYY-MM-DD'),monthly_expense FROM tax.tax_policy WHERE instance_id=$1 AND revision=$2`, s.Instance, rev).Scan(&x.Region, &x.Reference, &x.Published, &x.MonthlyExpense)
		if err != nil {
			return v, originalError(err)
		}
		rows, e := tx.Query(ctx, `SELECT ceiling,rate_bps,quick FROM tax.rate_bracket WHERE instance_id=$1 AND revision=$2 ORDER BY position`, s.Instance, rev)
		if e != nil {
			return v, e
		}
		x.Brackets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[p.Bracket])
		v.Policy = x
	case "deduction":
		x := new(p.Deduction)
		err = tx.QueryRow(ctx, `SELECT category,item,beneficiary,proof_id,proof_revision,share_bps,monthly_cents FROM tax.deduction WHERE instance_id=$1 AND revision=$2`, s.Instance, rev).Scan(&x.Category, &x.Item, &x.Beneficiary, &x.Proof, &x.Revision, &x.Share, &x.Amount)
		v.Deduction = x
	case "opening":
		x := new(p.Opening)
		err = tx.QueryRow(ctx, `SELECT ledger_id::text,origin,no_prior,coalesce(to_char(through_month,'YYYY-MM'),'') FROM tax.opening WHERE instance_id=$1 AND revision=$2`, s.Instance, rev).Scan(&v.Ledger, &x.Origin, &x.NoPrior, &x.Through)
		if err != nil {
			return v, originalError(err)
		}
		rows, e := tx.Query(ctx, `SELECT to_char(month,'YYYY-MM'),source_line,employed,income,exempt,expenses,special,additional,other_amount,relief,withheld FROM tax.opening_month WHERE instance_id=$1 AND revision=$2 ORDER BY month`, s.Instance, rev)
		if e != nil {
			return v, e
		}
		x.Months, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.OpeningMonth, error) {
			var m p.OpeningMonth
			e := r.Scan(&m.Month, &m.Line, &m.Employed, &m.Income, &m.Exempt, &m.Expenses, &m.Special, &m.Additional, &m.Other, &m.Relief, &m.Withheld)
			return m, e
		})
		if err != nil {
			return v, err
		}
		if x.Months == nil {
			x.Months = []p.OpeningMonth{}
		}
		for i, m := range x.Months {
			rows, e = tx.Query(ctx, `SELECT deduction_revision::text,cents,share_bps FROM tax.deduction_use WHERE instance_id=$1 AND opening_revision=$2 AND month=$3 ORDER BY deduction_revision`, s.Instance, rev, m.Month+"-01")
			if e != nil {
				return v, e
			}
			x.Months[i].Uses, err = pgx.CollectRows(rows, pgx.RowToStructByPos[p.DeductionUse])
			if err != nil {
				return v, err
			}
		}
		v.Opening = x
	default:
		return v, pending()
	}
	return v, originalError(err)
}
