package domain

import "chnhcm.local/chnhcm/internal/foundation"

type CostStatus string

const (
	CostConfirmed CostStatus = "confirmed"
	CostWithdrawn CostStatus = "withdrawn"

	PersonalDeductionPurpose = "personal_deduction"
)

type CostShares struct {
	PersonalCents int64
	EmployerCents int64
}

// ParseCostShares requires each share to be explicit, including a zero share.
func ParseCostShares(personal, employer string) (CostShares, error) {
	personalCents, err := foundation.CNYCents(personal)
	if err != nil {
		return CostShares{}, &foundation.Fault{Status: 422, Code: "BENEFIT_COST_AMOUNT", Field: "personalAmount", Message: err.Error()}
	}
	employerCents, err := foundation.CNYCents(employer)
	if err != nil {
		return CostShares{}, &foundation.Fault{Status: 422, Code: "BENEFIT_COST_AMOUNT", Field: "employerAmount", Message: err.Error()}
	}
	return CostShares{PersonalCents: personalCents, EmployerCents: employerCents}, nil
}

type CostKey struct {
	Enrollment string
	Month      string
	Purpose    string
}

// Cost retains one original revision. The cost identity and actual pay
// assignment survive amount corrections and withdrawal.
type Cost struct {
	ID, Revision, Previous       string
	Key                          CostKey
	EnrollmentRevision           string
	Person, Option               string
	Assignment, AssignmentSource string
	BusinessAt                   string
	Status                       CostStatus
	Shares                       *CostShares
}

// AssignmentBasis is the actual assignment obtained for the business date.
type AssignmentBasis struct {
	ID, Person, Source string
	Effective          foundation.Period
	Active             bool
}

// ValidateConfirmation uses the current cost for the business key, the current
// enrollment, and the actual assignment read inside the writing transaction.
func (next Cost) ValidateConfirmation(current *Cost, enrollment Enrollment, assignment AssignmentBasis) error {
	if !foundation.ValidID(next.ID) || !foundation.ValidID(next.Revision) ||
		!foundation.ValidDate(next.BusinessAt) || next.Key.Month != next.BusinessAt[:7] ||
		next.Key.Purpose != PersonalDeductionPurpose || next.Status != CostConfirmed || next.Shares == nil ||
		next.Shares.PersonalCents < 0 || next.Shares.EmployerCents < 0 {
		return foundation.Fail(422, "BENEFIT_COST_INPUT", "请填写所属月、业务日和明确的个人及单位费用")
	}
	if current == nil {
		if next.Previous != "" {
			return costChanged()
		}
	} else {
		if next.ID != current.ID || next.Key != current.Key || next.Previous != current.Revision || next.Revision == current.Revision {
			return costChanged()
		}
		if next.Assignment != current.Assignment {
			return foundation.Fail(422, "BENEFIT_COST_ASSIGNMENT_FIXED", "已确认费用须沿原发薪任职办理")
		}
	}
	if !foundation.ValidID(enrollment.ID) || !foundation.ValidID(enrollment.Revision) ||
		!foundation.ValidID(enrollment.Person) || !foundation.ValidID(enrollment.Option) ||
		enrollment.Deleted || !enrollment.Effective.Valid() || !enrollment.Effective.Includes(next.BusinessAt) ||
		next.Key.Enrollment != enrollment.ID || next.EnrollmentRevision != enrollment.Revision ||
		next.Person != enrollment.Person || next.Option != enrollment.Option {
		return foundation.Fail(422, "BENEFIT_COST_ENROLLMENT", "业务日须在所选原参与的当前有效期间内")
	}
	if !foundation.ValidID(assignment.ID) || !foundation.ValidID(assignment.Source) ||
		!assignment.Active || !assignment.Effective.Valid() || !assignment.Effective.Includes(next.BusinessAt) ||
		next.Assignment != assignment.ID || next.AssignmentSource != assignment.Source || next.Person != assignment.Person {
		return foundation.Fail(422, "BENEFIT_COST_ASSIGNMENT", "业务日须在该人员所选发薪任职的实际在岗期间内")
	}
	if current != nil && current.Status == CostConfirmed && current.Shares != nil &&
		next.BusinessAt == current.BusinessAt && next.EnrollmentRevision == current.EnrollmentRevision &&
		next.AssignmentSource == current.AssignmentSource && *next.Shares == *current.Shares {
		return foundation.Fail(422, "BENEFIT_COST_UNCHANGED", "确认费用没有变化")
	}
	return nil
}

func (current Cost) Withdraw(expected, revision string) (Cost, error) {
	if current.Status != CostConfirmed || expected != current.Revision {
		return Cost{}, costChanged()
	}
	if !foundation.ValidID(revision) || revision == current.Revision {
		return Cost{}, foundation.Fail(422, "BENEFIT_COST_REVISION", "撤回须建立新的费用原件")
	}
	next := current
	next.Previous = current.Revision
	next.Revision = revision
	next.Status = CostWithdrawn
	next.Shares = nil
	return next, nil
}

func (cost Cost) PersonalDeduction() (cents int64, applicable bool) {
	if cost.Status != CostConfirmed || cost.Key.Purpose != PersonalDeductionPurpose ||
		cost.Shares == nil || cost.Shares.PersonalCents <= 0 {
		return 0, false
	}
	return cost.Shares.PersonalCents, true
}

func costChanged() error {
	return foundation.Fail(409, "BENEFIT_COST_CHANGED", "确认费用已变化，请重读原件")
}
