package postgres

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
)

func (op *Operator) EquivalentPayroll(ctx context.Context, old, next string, oldLines, nextLines []string) (bool, error) {
	if err := op.allowAssessment(ctx, old, ""); err != nil {
		return false, err
	}
	if err := op.allowAssessment(ctx, next, ""); err != nil {
		return false, err
	}
	if old == next || len(oldLines) == 0 || len(oldLines) != len(nextLines) {
		return false, nil
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var same bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS((SELECT ledger_id,ledger_version,opening_revision,identity_revision,registration_revision,policy_revision,contribution_revision,period_id,previous_result,planned_date,planned_order,current_gross,current_personal,current_tax,current_net,income,exempt,expenses,special,additional,other_amount,relief,withheld,taxable,theoretical,difference,deducted,floor_cents,ceiling,rate_bps,quick FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT ledger_id,ledger_version,opening_revision,identity_revision,registration_revision,policy_revision,contribution_revision,period_id,previous_result,planned_date,planned_order,current_gross,current_personal,current_tax,current_net,income,exempt,expenses,special,additional,other_amount,relief,withheld,taxable,theoretical,difference,deducted,floor_cents,ceiling,rate_bps,quick FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT ledger_id,ledger_version,opening_revision,identity_revision,registration_revision,policy_revision,contribution_revision,period_id,previous_result,planned_date,planned_order,current_gross,current_personal,current_tax,current_net,income,exempt,expenses,special,additional,other_amount,relief,withheld,taxable,theoretical,difference,deducted,floor_cents,ceiling,rate_bps,quick FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT ledger_id,ledger_version,opening_revision,identity_revision,registration_revision,policy_revision,contribution_revision,period_id,previous_result,planned_date,planned_order,current_gross,current_personal,current_tax,current_net,income,exempt,expenses,special,additional,other_amount,relief,withheld,taxable,theoretical,difference,deducted,floor_cents,ceiling,rate_bps,quick FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT person_id,month,assignment_id,authority_id,region,basis_kind,amount_cents,gross_cents,authority_use_count FROM tax.assessment WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT person_id,month,assignment_id,authority_id,region,basis_kind,amount_cents,gross_cents,authority_use_count FROM tax.assessment WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT person_id,month,assignment_id,authority_id,region,basis_kind,amount_cents,gross_cents,authority_use_count FROM tax.assessment WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT person_id,month,assignment_id,authority_id,region,basis_kind,amount_cents,gross_cents,authority_use_count FROM tax.assessment WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT position,use_count,purpose_version,declaration_revision FROM tax.assessment_authority_use WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT position,use_count,purpose_version,declaration_revision FROM tax.assessment_authority_use WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT position,use_count,purpose_version,declaration_revision FROM tax.assessment_authority_use WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT position,use_count,purpose_version,declaration_revision FROM tax.assessment_authority_use WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT assignment_id,source_id,employer_id,period,entity_version,entity_revision,bu_id,location_id,binding_1,binding_2,purpose_version,declaration_revision FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT assignment_id,source_id,employer_id,period,entity_version,entity_revision,bu_id,location_id,binding_1,binding_2,purpose_version,declaration_revision FROM tax.assignment_use WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT assignment_id,source_id,employer_id,period,entity_version,entity_revision,bu_id,location_id,binding_1,binding_2,purpose_version,declaration_revision FROM tax.assignment_use WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT assignment_id,source_id,employer_id,period,entity_version,entity_revision,bu_id,location_id,binding_1,binding_2,purpose_version,declaration_revision FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT m.n,source_revision,assignment_id,payer_id,cents FROM tax.income_line LEFT JOIN unnest($4::uuid[]) WITH ORDINALITY m(item,n) ON m.item=source_id WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT m.n,source_revision,assignment_id,payer_id,cents FROM tax.income_line LEFT JOIN unnest($5::uuid[]) WITH ORDINALITY m(item,n) ON m.item=source_id WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT m.n,source_revision,assignment_id,payer_id,cents FROM tax.income_line LEFT JOIN unnest($5::uuid[]) WITH ORDINALITY m(item,n) ON m.item=source_id WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT m.n,source_revision,assignment_id,payer_id,cents FROM tax.income_line LEFT JOIN unnest($4::uuid[]) WITH ORDINALITY m(item,n) ON m.item=source_id WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT obligation_id,obligation_revision,account_id,kind,month,proof_revision,origin,event_id,line_id,source_version,business_day,paid_on,status,paid,ceiling FROM tax.applied_proof WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT obligation_id,obligation_revision,account_id,kind,month,proof_revision,origin,event_id,line_id,source_version,business_day,paid_on,status,paid,ceiling FROM tax.applied_proof WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT obligation_id,obligation_revision,account_id,kind,month,proof_revision,origin,event_id,line_id,source_version,business_day,paid_on,status,paid,ceiling FROM tax.applied_proof WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT obligation_id,obligation_revision,account_id,kind,month,proof_revision,origin,event_id,line_id,source_version,business_day,paid_on,status,paid,ceiling FROM tax.applied_proof WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT deduction_revision FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT deduction_revision FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT deduction_revision FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT deduction_revision FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2))
 AND NOT EXISTS((SELECT deduction_revision,month,opening_revision,cents,share_bps FROM tax.deduction_use WHERE instance_id=$1 AND revision=$2 EXCEPT ALL SELECT deduction_revision,month,opening_revision,cents,share_bps FROM tax.deduction_use WHERE instance_id=$1 AND revision=$3)
 UNION ALL (SELECT deduction_revision,month,opening_revision,cents,share_bps FROM tax.deduction_use WHERE instance_id=$1 AND revision=$3 EXCEPT ALL SELECT deduction_revision,month,opening_revision,cents,share_bps FROM tax.deduction_use WHERE instance_id=$1 AND revision=$2))
 AND (SELECT count(*) FROM tax.income_line WHERE instance_id=$1 AND revision=$2 AND source_id=ANY($4::uuid[]))=cardinality($4)
 AND (SELECT count(*) FROM tax.income_line WHERE instance_id=$1 AND revision=$3 AND source_id=ANY($5::uuid[]))=cardinality($5)`, op.Instance, old, next, oldLines, nextLines).Scan(&same)
	return same, err
}
