package public

import "context"

type QueryTerm struct {
	Assignment, Person, Employer, Department, CurrentDepartment, CurrentGrade, CurrentDay string
	// DirectedOnly preserves consumers of individually targeted salary rights.
	// Supplying the management date must not opt them into population duties.
	DirectedOnly bool
	// Only ordinary PayAssignment uses today's department for both fields.
	// A historical employment segment keeps its own Department.
	DepartmentIsCurrent bool
}

// BasePayRights is bound to the locked assignment and the current session.
// Write always names a concrete plan, including the original plan for disposal.
// MayWrite is for form admission only. It never authorizes a submission.
type BasePayRights struct {
	ReadAccess func(action string) bool
	MayWrite   func(action string, adopt bool, fields ...string) bool
	Write      func(action, plan string, adopt bool, fields ...string) bool

	// Individual allowances retain the existing directed term permissions.
	// A scoped base-pay duty authorizes base-pay awards only.
	MayWriteAllowance func(plan string) bool
	WriteAllowance    func(action, plan string, adopt bool) bool
}

type BasePayAuthorizer interface {
	BasePayRights(context.Context, string, QueryTerm) (BasePayRights, error)
	// HRServiceBasePayRights covers the current basic salary and a separately
	// authorized adjustment. Both sources refer to the same guarded M04 term.
	HRServiceBasePayRights(ctx context.Context, subject, enterprise string, term QueryTerm, fact HRServiceFact) (BasePayRights, error)
}

func (r BasePayRights) CanRead(action string) bool {
	return (action == "read" || action == "history") && r.ReadAccess != nil && r.ReadAccess(action)
}
