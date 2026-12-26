package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func (s *RegularStore) OriginalAssessment(ctx context.Context, id string) (p.AssessmentRef, error) {
	var v p.AssessmentRef
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, err
	}
	if !f.ValidID(id) {
		return v, pending()
	}
	v, err = scanPayrollAssessment(tx.QueryRow(ctx, assessmentOriginalSQL+" AND a.revision=$2", s.Instance, id))
	if err != nil {
		return p.AssessmentRef{}, originalError(err)
	}
	return v, nil
}

func (s *RegularStore) Assess(ctx context.Context, subject, operator, key string, in p.EvaluateRequest) (p.AssessmentRef, error) {
	var v p.AssessmentRef
	r, err := s.receipt(ctx, subject, key, "evaluate", "assessment", in)
	if err != nil {
		return v, err
	}
	if r.original != "" {
		return s.OriginalAssessment(ctx, r.revision)
	}
	b, err := s.resolve(ctx, in, nil)
	if err != nil {
		return v, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, err
	}
	digest, err := b.digest()
	if err != nil {
		return v, err
	}
	t, l, plan := b.Output, b.Account, b.Plan
	v = p.AssessmentRef{ID: f.NewID(), Proposal: in.Proposal, ProposalRevision: in.Revision, Member: f.NewID(), Assignment: plan.Assignment, Version: l.Version, Tax: t.Tax, MonthTax: b.PriorTax + t.Tax}
	// Keep the pre-existing result and outbox source identity. Consumers read
	// the monthly amount; the extension records the exact incremental member.
	_, err = tx.Exec(ctx, `INSERT INTO tax.assessment(instance_id,person_id,month,revision,subject_id,request_id,digest,
 assignment_id,authority_id,region,evidence,basis_kind,operator_name,amount_cents,gross_cents,authority_use_count)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'APPROVED',$12,$13,$14,$15)`,
		s.Instance, l.Person, plan.Month+"-01", v.ID, subject, key, r.digest, plan.Assignment, plan.Authority, b.Region, plan.Revision, operator, v.MonthTax, b.PriorGross+t.Gross, len(b.Slices))
	if err != nil {
		return p.AssessmentRef{}, err
	}
	for i, span := range b.Slices {
		_, err = tx.Exec(ctx, `INSERT INTO tax.assessment_authority_use(instance_id,revision,position,use_count,purpose_version,declaration_revision)
 VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, v.ID, i+1, len(b.Slices), span.PurposeVersion, span.Declaration)
		if err != nil {
			return p.AssessmentRef{}, err
		}
	}
	var floor int64
	for _, br := range b.Policy.Brackets {
		if br == t.Bracket {
			break
		}
		floor = br.Upper
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.regular_assessment(instance_id,revision,ledger_id,ledger_version,opening_revision,
 identity_revision,registration_revision,policy_revision,proposal_id,proposal_revision,contribution_revision,
 period_id,previous_result,member_id,planned_date,planned_order,basis_digest,current_gross,current_personal,current_tax,current_net,
 income,exempt,expenses,special,additional,other_amount,relief,withheld,taxable,theoretical,difference,deducted,floor_cents,ceiling,rate_bps,quick,deduction_digest,deduction_at_upgrade)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,nullif($13,'')::uuid,$14,$15,$16,$17,$18,$19,$20,$21,
 $22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36,$37,$38,false)`,
		s.Instance, v.ID, l.ID, l.Version, l.Origin, b.Input.IdentityRevision, b.Registration, b.Policy.Revision, plan.ID, plan.Revision, plan.ContributionRevision,
		plan.Period, plan.Previous, v.Member, plan.PlannedDate, plan.Order, digest, t.Gross, plan.Personal, t.Tax, t.Gross-plan.Personal-t.Tax,
		t.Income, t.Exempt, t.Expenses, t.Special, t.Additional, t.Other, t.Relief, t.Withheld, t.Taxable, t.Theoretical, t.Difference, t.Deducted, floor, t.Upper, t.RateBPS, t.Quick, deductionDigest(s.Instance, v.ID, b.Declarations, b.Deductions))
	if err != nil {
		return p.AssessmentRef{}, err
	}
	if err = s.saveDetails(ctx, v.ID, b); err != nil {
		return p.AssessmentRef{}, err
	}
	if err = s.saveReceipt(ctx, r, v.ID, v.ID); err != nil {
		return p.AssessmentRef{}, err
	}
	return v, nil
}

func (s *RegularStore) saveDetails(ctx context.Context, revision string, b assessmentBasis) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	for _, span := range b.Slices {
		var bindings [2]string
		if len(span.Bindings) > len(bindings) {
			return pending()
		}
		copy(bindings[:], span.Bindings)
		_, err = tx.Exec(ctx, `INSERT INTO tax.assignment_use(instance_id,revision,assignment_id,source_id,employer_id,period,purpose_version,declaration_revision,
 entity_version,entity_revision,bu_id,location_id,binding_1,binding_2)
 VALUES($1,$2,$3,$4,$5,daterange($6::date,nullif($7,'')::date,'[)'),$8,$9,$10,$11,nullif($12,'')::uuid,nullif($13,'')::uuid,nullif($14,'')::uuid,nullif($15,'')::uuid)`,
			s.Instance, revision, span.Assignment, span.Source, span.Employer, span.From, span.Until, span.PurposeVersion, span.Declaration,
			span.EntityVersion, span.EntityRevision, span.BU, span.Location, bindings[0], bindings[1])
		if err != nil {
			return err
		}
	}
	for _, line := range b.Plan.Lines {
		_, err = tx.Exec(ctx, `INSERT INTO tax.income_line(instance_id,revision,source_id,source_revision,assignment_id,payer_id,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Instance, revision, line.ID, line.Revision, line.Assignment, line.Payer, line.Cents)
		if err != nil {
			return err
		}
	}
	for _, pr := range b.Contributions.Proofs {
		_, err = tx.Exec(ctx, `INSERT INTO tax.applied_proof(instance_id,revision,obligation_id,obligation_revision,account_id,kind,month,proof_revision,
 event_id,line_id,source_version,paid_on,status,paid,ceiling,origin,business_day)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,nullif($12,'')::date,$13,$14,$15,$16,$17)`, s.Instance, revision, pr.Obligation, pr.Revision, pr.Account, pr.Kind, pr.Month+"-01", pr.ProofRevision, pr.Event, pr.Line, pr.SourceVersion, pr.PaidOn, pr.Status, pr.Paid, pr.Limit, pr.Origin, pr.BusinessDay)
		if err != nil {
			return err
		}
	}
	for _, ref := range b.Declarations {
		if _, err = tx.Exec(ctx, `INSERT INTO tax.deduction_basis(instance_id,revision,deduction_revision) VALUES($1,$2,$3)`, s.Instance, revision, ref); err != nil {
			return err
		}
	}
	for _, ded := range b.Deductions {
		_, err = tx.Exec(ctx, `INSERT INTO tax.deduction_use(instance_id,revision,assessment_revision,deduction_revision,month,cents,share_bps)
 VALUES($1,$2,$2,$3,$4,$5,$6)`, s.Instance, revision, ded.Revision, ded.Month+"-01", ded.Amount, ded.Share)
		if err != nil {
			return err
		}
	}
	return nil
}

const assessmentOriginalSQL = `SELECT a.revision::text,a.proposal_id::text,a.proposal_revision::text,a.member_id::text,
 b.assignment_id::text,a.ledger_version,a.current_tax,b.amount_cents
 FROM tax.regular_assessment a JOIN tax.assessment b USING(instance_id,revision)
 WHERE a.instance_id=$1`

func scanPayrollAssessment(row interface{ Scan(...any) error }) (v p.AssessmentRef, e error) {
	e = row.Scan(&v.ID, &v.Proposal, &v.ProposalRevision, &v.Member, &v.Assignment, &v.Version, &v.Tax, &v.MonthTax)
	return
}
func (s *RegularStore) PayrollAssessments(ctx context.Context, ids []string) (map[string]p.AssessmentRef, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	out := make(map[string]p.AssessmentRef, len(ids))
	for _, id := range ids {
		if !f.ValidID(id) {
			return nil, pending()
		}
	}
	rows, e := tx.Query(ctx, assessmentOriginalSQL+" AND a.revision=ANY($2::uuid[])", s.Instance, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		v, e := scanPayrollAssessment(rows)
		if e != nil {
			return nil, originalError(e)
		}
		out[v.ID] = v
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			return nil, originalError(pgx.ErrNoRows)
		}
	}
	return out, nil
}
