package public

import "context"

type QueryTerm struct{ Assignment, Person, Employer, Department, CurrentDepartment, CurrentGrade, CurrentDay string }

// BasePayRights is bound to the locked assignment and the current session.
// Write always names a concrete plan, including the original plan for disposal.
// MayWrite is for form admission only. It never authorizes a submission.
type BasePayRights struct {
	ReadAccess func(action string) bool
	MayWrite   func(action string, adopt bool, fields ...string) bool
	Write      func(action, plan string, adopt bool, fields ...string) bool
}

type BasePayAuthorizer interface {
	BasePayRights(context.Context, string, QueryTerm) (BasePayRights, error)
}

func (r BasePayRights) Allows(action, _ string) bool {
	return (action == "read" || action == "history") && r.ReadAccess != nil && r.ReadAccess(action)
}
