package postgres

import (
	"context"
	"fmt"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// A receipt is scoped to one request, even if the same operator corrected
// the same source several times with identical permissions.
func (s *Store) matchReceipt(ctx context.Context, subject string, r *checkedReceipt) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.command_receipt AS original
 WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3 AND action=$4
 AND object_id=$5 AND revision=$6 AND digest=$7)`, s.Instance, subject, r.RequestID, r.Original.Kind+"/"+r.Action, r.Original.ID, r.Original.Revision, r.digest).Scan(&valid)
	if err != nil {
		return dependencyFailure(err)
	}
	if !valid {
		return missing()
	}
	return nil
}

// A header without its exact details cannot be treated as an absent
// account by directory, balance or capability readers. Only the original
// receipt check conceals the structural absence as an unseen request.
type incompleteSource struct{ verificationFailure }

// Check the period and the source of each scope actually passed to X03.
// Deletion inherits the preceding details, without adopting a new declaration.
func (s *Store) matchRecord(ctx context.Context, v record) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	version := v.Revision
	if v.Action == "delete" {
		version = v.Previous
	}
	var ok bool
	query := `SELECT EXISTS(SELECT FROM contribution.source_record AS src
 WHERE instance_id=$1 AND id=$2 AND revision=$3 AND category=$4 AND operation=$5 AND subject_id=$6
 AND authority_id=$7 AND coalesce(previous::text,'')=$8 AND period=daterange($9::date,nullif($10,'')::date,'[)')`
	args := []any{s.Instance, v.ID, v.Revision, v.kind, v.Action, v.Subject, v.Authority, v.Previous, v.From, v.Until}
	switch v.kind {
	case "proof":
		query += ` AND EXISTS (SELECT FROM contribution.proof p JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(p.instance_id,p.enrollment_version)
   WHERE p.instance_id=$1 AND p.revision=$11 AND p.enrollment_id=$12 AND p.enrollment_version=$13 AND e.person_id=$14 AND e.account_id=$15
   AND p.origin=$16 AND p.event_id=$17 AND p.line_id=$18 AND p.source_version=$19 AND p.status=$20 AND p.business_day=$21 AND p.amount_cents=$22)`
		q := v.Proof
		args = append(args, version, q.Enrollment, q.EnrollmentVersion, v.person, v.account, q.Origin, q.Event, q.Line, q.Version, q.Status, q.BusinessDay, q.Amount)
	case "enrollment":
		query += ` AND EXISTS(SELECT FROM contribution.enrollment WHERE instance_id=$1 AND revision=$11 AND person_id=$12 AND account_id=$13
 AND assignment_id=$14 AND assignment_source=$15 AND kind=$16 AND account_version=$17
 AND eligibility=$18 AND income_source=$19 AND income_year=$20 AND declared_cents=$21 AND employment_id=$22)`
		e := v.Enrollment
		args = append(args, version, v.person, v.account, e.Assignment, e.AssignmentSource, e.Kind, e.AccountVersion, e.Eligibility, e.IncomeSource, e.IncomeYear, e.Declared, v.employment)
	case "account", "policy":
		query += ` AND EXISTS(SELECT FROM contribution.source_purpose_use WHERE instance_id=$1 AND revision=$11 AND purpose_role='contribution' AND purpose_version=$12)`
		args = append(args, version, v.PurposeVersion)
		if v.kind == "account" {
			query += ` AND EXISTS(SELECT FROM contribution.agency_account WHERE instance_id=$1 AND revision=$11 AND employer_id=$13
 AND region=$15 AND scheme=$16 AND code=$17 AND name=$18 AND unit_bps=$19)
 AND EXISTS(SELECT FROM contribution.source_purpose_use WHERE instance_id=$1 AND revision=$11 AND purpose_role='employer' AND purpose_version=$14)`
			args = append(args, v.Account.Employer, v.Account.EmployerPurposeVersion, v.Account.Region, v.Account.Scheme, v.Account.Code, v.Account.Name, v.Account.Unit)
		} else {
			query += ` AND EXISTS(SELECT FROM contribution.policy WHERE instance_id=$1 AND revision=$11 AND kind=$13 AND region=$14
 AND published=$15 AND reference=$16 AND lower_cents=$17 AND upper_cents=$18 AND employee_bps=$19 AND employer_bps=$20)`
			rule := v.Policy
			args = append(args, rule.Kind, rule.Region, rule.Published, rule.Reference, rule.Lower, rule.Upper, rule.Employee, rule.Employer)
		}
	}
	args = append(args, v.RecordedAt)
	query += fmt.Sprintf(" AND to_jsonb(src.recorded_at)#>>'{}'=$%d", len(args))
	if err = tx.QueryRow(ctx, query+")", args...).Scan(&ok); err != nil {
		return dependencyFailure(err)
	}
	if !ok {
		return incompleteSource{}
	}
	return nil
}

func (s *Store) matchAssessment(ctx context.Context, q p.QuoteResult) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	b := q.Obligation
	for _, l := range q.Lines {
		var ok bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.obligation_line AS item
 JOIN contribution.obligation_account a ON (a.instance_id,a.id)=(item.instance_id,item.obligation_id)
 JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(item.instance_id,item.enrollment_version)
 JOIN contribution.source_record src ON (src.instance_id,src.revision)=(e.instance_id,e.revision)
 JOIN contribution.policy t ON (t.instance_id,t.revision)=(item.instance_id,item.policy_version)
 JOIN contribution.source_record pol ON (pol.instance_id,pol.revision)=(t.instance_id,t.revision)
 WHERE item.instance_id=$1 AND item.summary_revision=$2 AND item.obligation_id=$3 AND item.revision=$4
 AND coalesce(item.previous::text,'')=$5 AND a.kind=$6 AND a.account_id=$7 AND a.authority_id=$8 AND a.person_id=$9 AND a.month=$10
 AND src.id=$11 AND e.revision=$12 AND e.assignment_id=$13 AND e.account_version=$14
 AND item.policy_version=$15 AND item.base_version=$16 AND coalesce(item.proof_version::text,'')=$17
 AND item.employee_cents=$18 AND item.employer_cents=$19 AND item.base_cents=$20
 AND item.delta_cents=$21 AND item.employer_delta_cents=$22 AND item.payroll_cents=$23 AND item.collected_cents=$24 AND item.reserved_cents=$25
 AND CASE WHEN EXISTS(SELECT FROM contribution.reservation_review x WHERE x.instance_id=item.instance_id AND x.revision=item.revision)
 THEN 'pending' ELSE e.eligibility END=$26
 AND pol.id=$27 AND e.declared_cents=$28 AND t.employee_bps=$29 AND t.employer_bps=$30 AND e.income_year=CASE WHEN $31::boolean THEN 2025 ELSE 2024 END)`,
			s.Instance, b.Revision, l.ID, l.Revision, l.Previous, l.Kind, l.Account, b.Authority, b.Person, b.Month+"-01", l.Enrollment, l.EnrollmentVersion, l.Assignment, l.AccountVersion, l.PolicyVersion, l.BaseVersion, l.Proof.Revision, l.EmployeeCents, l.EmployerCents, l.BaseCents, l.DeltaCents, l.EmployerDeltaCents, l.PayrollCents, l.CollectedCents, l.ReservedCents, l.Status, l.Policy, l.DeclaredCents, l.EmployeeBPS, l.EmployerBPS, l.Transferred).Scan(&ok)
		if err != nil {
			return dependencyFailure(err)
		}
		if !ok {
			return missing()
		}
	}
	return nil
}
