package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// CheckAppliedProofs is the tax half of the real payroll source check.
// The contribution owner supplies only the original employee lines first
// charged here. All carried lines were inspected on their own earlier
// results in verifyChain. A difference is an unverified original, never
// affirmative evidence that an otherwise valid adoption has changed.
func (s *Store) CheckAppliedProofs(ctx context.Context, result string, plan p.Plan, expected []ContributionProof) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var b assessmentBasis
	var rev string
	err = tx.QueryRow(ctx, `SELECT a.revision::text, to_char(a.planned_date,'YYYY-MM-DD'),w.region,
 i.housing_average_2024_cents,coalesce(i.housing_average_2024_proof,'')
 FROM tax.promise c JOIN tax.regular_assessment a USING(instance_id,revision)
 JOIN tax.assessment u USING(instance_id,revision)
 JOIN tax.ledger l ON (l.instance_id,l.id,l.person_id)=(a.instance_id,a.ledger_id,u.person_id)
 JOIN tax.withholding_scope h ON (h.instance_id,h.id,h.authority_id)=(l.instance_id,l.scope_id,u.authority_id)
 JOIN tax.tax_identity i ON (i.instance_id,i.revision,i.registration_revision)=(a.instance_id,a.identity_revision,a.registration_revision)
 JOIN tax.source_record r ON (r.instance_id,r.revision,r.scope_id,r.person_id)=(a.instance_id,i.revision,h.id,u.person_id)
 JOIN tax.withholding_registration w ON (w.instance_id,w.revision,w.region)=(a.instance_id,a.registration_revision,u.region)
 WHERE c.instance_id=$1 AND c.result_id=$2 AND u.person_id=$3 AND u.month=$4
 AND a.proposal_id=$5 AND a.proposal_revision=$6 AND a.contribution_revision=$7 AND coalesce(a.previous_result::text,'')=$8
 AND r.kind='identity' AND r.action<>'delete' AND r.period @> a.planned_date
 AND i.residence='resident' AND i.expense_method='monthly' AND l.income_year=extract(year from a.planned_date)
 AND EXISTS(SELECT FROM tax.assignment_use v WHERE v.instance_id=a.instance_id AND v.revision=a.revision
 AND v.assignment_id=i.assignment_id AND v.source_id=i.assignment_source AND v.employer_id=u.authority_id
 AND lower(v.period)<=a.planned_date AND upper(v.period)>date_trunc('year',a.planned_date)::date)`,
		s.Instance, result, plan.Person, plan.Month+"-01", plan.ID, plan.Revision, plan.ContributionRevision, plan.Previous).Scan(&rev, &b.Input.Date, &b.Region, &b.HousingAverage2024, &b.HousingProof2024)
	if err != nil {
		return originalError(err)
	}
	rows, err := tx.Query(ctx, `SELECT obligation_id::text,obligation_revision::text,account_id::text,kind,month::text,
 proof_revision::text,origin,event_id,line_id,source_version,business_day::text,coalesce(paid_on::text,''),status,paid,ceiling
 FROM tax.applied_proof WHERE instance_id=$1 AND revision=$2`, s.Instance, rev)
	if err != nil {
		return err
	}
	actual, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ContributionProof, error) {
		v := ContributionProof{Person: plan.Person}
		e := row.Scan(&v.Obligation, &v.Revision, &v.Account, &v.Kind, &v.Month, &v.ProofRevision, &v.Origin, &v.Event, &v.Line, &v.SourceVersion, &v.BusinessDay, &v.PaidOn, &v.Status, &v.Paid, &v.Limit)
		return v, e
	})
	if err != nil {
		return err
	}
	if len(actual) != len(expected) {
		return pending()
	}
	byID := make(map[string]ContributionProof, len(actual))
	for _, a := range actual {
		byID[a.Obligation] = a
	}
	for _, v := range expected {
		if v.Person != plan.Person || v.Month != plan.Month || v.BusinessDay > b.Input.Date {
			return pending()
		}
		if err = b.applyHousingLimit(&v); err != nil {
			return err
		}
		// The enrollment basis comes from the independently checked
		// M12 original. M11 stored the resulting ceiling, not the flag.
		v.TransferHousing = false
		v.Month += "-01"
		if a, ok := byID[v.Obligation]; !ok || a != v {
			return pending()
		}
		delete(byID, v.Obligation)
	}
	return nil
}
