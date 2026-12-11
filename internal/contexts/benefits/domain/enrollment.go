package domain

import (
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

// Enrollment is one revision of a person's participation in a benefit option.
// Its dates belong to the person independently of any pay assignment.
type Enrollment struct {
	ID, Revision, Previous string
	Person, Option         string
	Effective              foundation.Period
	Deleted                bool
}

type EnrollmentCosts struct {
	EverConfirmed bool
	CurrentDays   []string
}

// ValidateChange takes the current enrollment and cost facts read under the
// participation lock. The caller also serializes enrollment changes for the
// same person and option when checking other current enrollments.
func (next Enrollment) ValidateChange(current *Enrollment, others []Enrollment, costs EnrollmentCosts) error {
	if !foundation.ValidID(next.ID) || !foundation.ValidID(next.Revision) ||
		!foundation.ValidID(next.Person) || !foundation.ValidID(next.Option) || !next.Effective.Valid() {
		return foundation.Fail(422, "BENEFIT_ENROLLMENT_INPUT", "请选择人员、福利选项和有效的参与期间")
	}
	if current == nil {
		if next.Previous != "" || next.Deleted {
			return enrollmentChanged()
		}
	} else if current.Deleted || next.ID != current.ID || next.Person != current.Person ||
		next.Option != current.Option || next.Previous != current.Revision || next.Revision == current.Revision {
		return enrollmentChanged()
	}
	if next.Deleted {
		if costs.EverConfirmed || len(costs.CurrentDays) > 0 {
			return foundation.Fail(409, "BENEFIT_ENROLLMENT_COST_HISTORY", "此参与已有确认费用，请从费用原件办理")
		}
		if next.Effective != current.Effective {
			return foundation.Fail(422, "BENEFIT_ENROLLMENT_DELETE", "删除记录须保留原参与期间")
		}
		return nil
	}
	if current != nil && next.Effective == current.Effective {
		return foundation.Fail(422, "BENEFIT_ENROLLMENT_UNCHANGED", "参与期间没有变化")
	}
	if slices.ContainsFunc(others, func(other Enrollment) bool {
		return !other.Deleted && other.ID != next.ID && other.Person == next.Person &&
			other.Option == next.Option && next.Effective.Overlaps(other.Effective)
	}) {
		return foundation.Fail(409, "BENEFIT_ENROLLMENT_OVERLAP", "此人已有同一选项的重叠参与期间")
	}
	for _, day := range costs.CurrentDays {
		if !next.Effective.Includes(day) {
			return foundation.Fail(409, "BENEFIT_ENROLLMENT_COST_DATE", "参与期间须保留当前已确认费用的业务日")
		}
	}
	return nil
}

func enrollmentChanged() error {
	return foundation.Fail(409, "BENEFIT_ENROLLMENT_CHANGED", "参与记录已变化，请重读原件")
}
