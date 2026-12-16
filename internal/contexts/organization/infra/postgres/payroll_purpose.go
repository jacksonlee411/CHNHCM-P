package postgres

import (
	"context"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// CheckPayrollPurpose verifies a single payer for the authorized payroll
// operation. A historical adoption is compared only by its owner.
func (s *Store) CheckPayrollPurpose(ctx context.Context, guard access.Guard, entity string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
	if in.Role != "payroll" || in.Adopted != nil || in.Expected != "" {
		return nil, f.Fail(400, "M02_INVALID_INPUT", "工资付款用途参数无效")
	}
	return s.guardedQualification(ctx, guard, entity, in, false)
}
