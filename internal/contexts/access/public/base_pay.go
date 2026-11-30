package public

import "context"

// The caller first establishes employment visibility for the selected term.
// A restricted plan grant applies only to that plan.
type BasePayRights struct {
	Retain                                                  func(action, plan string) `json:"-"`
	Read, History, First, Adjust, Correct, Withdraw, UseAll bool
	Plans                                                   map[string]bool
}
type QueryTerm struct{ Assignment, Person, Employer, Department, CurrentDepartment string }

type BasePayAuthorizer interface {
	BasePayRights(context.Context, string, QueryTerm) (BasePayRights, error)
}

// Allows records only the positive permission used by the caller. The guard
// checks the same action and concrete term at the end of the transaction.
func (r BasePayRights) Allows(action, plan string) bool {
	var ok bool
	switch action {
	case "read":
		ok = r.Read
	case "history":
		ok = r.History
	case "first":
		ok = r.First
	case "adjust":
		ok = r.Adjust
	case "correct":
		ok = r.Correct
	case "withdraw":
		ok = r.Withdraw
	case "use":
		if plan == "" {
			ok = r.UseAll || len(r.Plans) > 0
		} else {
			ok = r.UseAll || r.Plans[plan]
		}
	}
	if ok && r.Retain != nil {
		r.Retain(action, plan)
	}
	return ok
}
