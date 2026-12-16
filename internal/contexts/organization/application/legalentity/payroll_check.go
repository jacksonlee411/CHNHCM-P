package legalentity

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// CheckPayrollQualification is only used by the guarded wage-payer check.
func CheckPayrollQualification(in org.PurposeCheck, source, version string, records []ActiveRecord, rows []org.LegalPurpose, active func(string, string, f.Period) (bool, error)) ([]org.LegalAdoption, bool, error) {
	if in.Role != "payroll" || in.Adopted != nil || in.Expected != "" {
		return nil, false, f.Fail(400, "M02_INVALID_INPUT", "工资付款用途参数无效")
	}
	return checkQualificationEvidence(in, source, version, records, rows, false, active)
}
