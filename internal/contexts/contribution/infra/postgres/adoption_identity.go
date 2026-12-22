package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// Compare what was actually read, including the proof used for this result.
// A later assessment or a later replacement of the proof is not a substitute.
func (s *Store) matchBooking(ctx context.Context, v p.AllocationResult, reversal bool) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	b := v.Quote.Obligation
	if len(v.Quote.Lines) != 5 {
		return verificationFailure{}
	}
	if err = s.matchObligation(ctx, b, false); err != nil {
		return err
	}
	i := 0
	for _, l := range v.Quote.Lines {
		var line p.Allocation
		if l.EmployeeCents != 0 {
			if i >= len(v.Lines) {
				return verificationFailure{}
			}
			line = v.Lines[i]
			i++
		} else if l.Proof != (p.Proof{Status: "not_due"}) {
			return verificationFailure{}
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.adoption_line item
 JOIN contribution.regular_adoption a USING(instance_id,result_id)
 JOIN contribution.obligation_line r ON (r.instance_id,r.revision)=(item.instance_id,item.revision)
 JOIN contribution.obligation_account t ON (t.instance_id,t.id)=(r.instance_id,r.obligation_id)
 JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(r.instance_id,r.enrollment_version)
 JOIN contribution.source_record er ON (er.instance_id,er.revision)=(e.instance_id,e.revision)
 JOIN contribution.policy rule ON (rule.instance_id,rule.revision)=(r.instance_id,r.policy_version)
 JOIN contribution.source_record policy ON (policy.instance_id,policy.revision)=(r.instance_id,r.policy_version)
 LEFT JOIN contribution.collection c ON (c.instance_id,c.id)=(item.instance_id,item.allocation_id)
 LEFT JOIN contribution.source_record pr ON (pr.instance_id,pr.revision)=(item.instance_id,item.proof_version)
 WHERE item.instance_id=$1 AND item.result_id=$2 AND a.reversal=$3 AND r.summary_revision=$4
 AND item.obligation_id=$5 AND item.revision=$6 AND t.kind=$7 AND t.account_id=$8 AND t.person_id=$9 AND t.month=$10
 AND er.id=$11 AND e.revision=$12 AND e.assignment_id=$13 AND e.account_version=$14
 AND r.policy_version=$15 AND r.base_version=$16 AND r.employee_cents=$17 AND r.employer_cents=$18 AND r.base_cents=$19
 AND coalesce(item.proof_version::text,'')=$20 AND coalesce(pr.id::text,'')=$21
 AND coalesce(item.allocation_id::text,'')=$22 AND item.carried=$23 AND coalesce(c.original_id::text,'')=$24
 AND coalesce(c.cents,0)=$25 AND item.payroll_cents=$26 AND item.collected_cents=$27 AND item.reserved_cents=$28
 AND r.delta_cents=$29 AND r.employer_delta_cents=$30 AND coalesce(r.previous::text,'')=$31
 AND policy.id=$32 AND e.declared_cents=$33 AND rule.employee_bps=$34 AND rule.employer_bps=$35 AND e.eligibility=$36 AND e.income_year=CASE WHEN $37::boolean THEN 2025 ELSE 2024 END)`,
			s.Instance, v.Result, reversal, b.Revision, l.ID, l.Revision, l.Kind, l.Account, b.Person, b.Month+"-01",
			l.Enrollment, l.EnrollmentVersion, b.Assignment, l.AccountVersion, l.PolicyVersion, l.BaseVersion, l.EmployeeCents, l.EmployerCents, l.BaseCents,
			l.Proof.Revision, l.Proof.ID, line.ID, line.Carried, line.Original, line.Cents, l.PayrollCents, l.CollectedCents, l.ReservedCents,
			l.DeltaCents, l.EmployerDeltaCents, l.Previous, l.Policy, l.DeclaredCents, l.EmployeeBPS, l.EmployerBPS, l.Status, l.Transferred).Scan(&valid)
		if err != nil {
			return dependencyFailure(err)
		}
		if !valid {
			return verificationFailure{}
		}
	}
	if i != len(v.Lines) {
		return verificationFailure{}
	}
	return nil
}

// A missing or substituted successor must not turn a zero-delta reversal
// into a live carry-forward. Only adopted deductions belong to this chain.
func (s *Store) checkSuccessor(ctx context.Context, target bookedResult, undo string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	b := target.Quote.Obligation
	var valid bool
	err = tx.QueryRow(ctx, `SELECT count(*)<=1 AND count(*)=count(a.result_id) AND count(*)=count(o.result_id) AND count(*)=count(b.revision)
 AND coalesce(bool_and(d.person_id=$3 AND d.month=$4 AND d.source_revision=a.revision AND b.person_id=d.person_id AND b.month=d.month AND b.assignment_id=a.assignment_id AND o.source_revision=a.revision),true)
 AND coalesce(max(d.result_id::text) FILTER(WHERE a.reversal),'')=$5
 FROM contribution.deduction AS d LEFT JOIN contribution.regular_adoption AS a USING(instance_id,result_id)
 LEFT JOIN contribution.settlement_outbox o USING(instance_id,result_id)
 LEFT JOIN contribution.obligation b ON (b.instance_id,b.revision)=(a.instance_id,a.revision)
 WHERE d.instance_id=$1 AND d.previous_result=$2 AND d.entry_kind='adopted'`,
		s.Instance, target.Result, b.Person, b.Month+"-01", undo).Scan(&valid)
	if err != nil {
		return dependencyFailure(err)
	}
	if !valid {
		return verificationFailure{}
	}
	return nil
}

func (s *Store) matchObligation(ctx context.Context, b p.Obligation, current bool) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var header bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.obligation AS h
 WHERE (NOT $16::boolean OR NOT EXISTS(SELECT FROM contribution.obligation newer
 WHERE newer.instance_id=h.instance_id AND newer.person_id=h.person_id AND newer.month=h.month AND newer.ordinal>h.ordinal))
 AND h.instance_id=$1 AND h.revision=$2 AND coalesce(h.previous_revision::text,'')=$3 AND h.person_id=$4
 AND h.assignment_id=$5 AND h.month=$6 AND h.authority_id=$7 AND h.region=$8 AND h.evidence=$9
 AND h.basis_kind=$10 AND h.amount_cents=$11 AND h.employer_cents=$12 AND h.operator_name=$13
 AND to_jsonb(h.recorded_at)#>>'{}'=$14 AND $15::text[]=ARRAY(
 SELECT ref::text FROM contribution.obligation_authority_use u CROSS JOIN LATERAL
 unnest(ARRAY[u.purpose_version,u.declaration_revision]) WITH ORDINALITY refs(ref,n)
 WHERE (u.instance_id,u.revision)=(h.instance_id,h.revision) ORDER BY u.position,n))`,
		s.Instance, b.Revision, b.Previous, b.Person, b.Assignment, b.Month+"-01", b.Authority, b.Region, b.Evidence, b.BasisKind, b.AmountCents, b.EmployerCents, b.Operator, b.RecordedAt, b.AuthorityRevisions, current).Scan(&header)
	if err != nil {
		return dependencyFailure(err)
	}
	if !header {
		return verificationFailure{}
	}
	return nil
}
