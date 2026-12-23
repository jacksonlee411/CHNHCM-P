package postgres

import (
	"context"
	"errors"

	people "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Only explicit local decisions may suppress a choice. Matching a public
// fault by status or code after traversing dependencies is ambiguous.
type decision int

const (
	deniedAccess decision = iota + 1
	noPost
	noBasis
	protectedOriginal
	assessmentSelection
)

func (d decision) Error() string { return d.Unwrap().Error() }
func (d decision) Unwrap() error {
	switch d {
	case deniedAccess:
		return f.Fail(403, "M11_ACCESS", "当前人员或扣缴范围不可用")
	case noPost:
		return f.Fail(409, "M11_NO_EMPLOYMENT", "该期间没有本扣缴主体的任职")
	case protectedOriginal:
		return f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
	default:
		return f.Fail(409, "M11_PENDING", "请核对扣缴原件、账户和实际所得")
	}
}
func denied() error       { return deniedAccess }
func pending() error      { return noBasis }
func NoEmployment() error { return noPost }

// IsAssessmentSelection accepts only the original decision of AssignmentAssessment.
// A wrapper, another service or a joined error cannot authorize this response.
func IsAssessmentSelection(err error) bool {
	d, ok := err.(decision)
	return ok && d == assessmentSelection
}

func decisionOf(err error) decision {
	for ; err != nil; err = errors.Unwrap(err) {
		if d, ok := err.(decision); ok {
			return d
		}
	}
	return 0
}

func unavailable(err error) bool {
	switch decisionOf(err) {
	case deniedAccess, noPost, protectedOriginal:
		return true
	}
	return false
}

// Only errors coming directly from this transaction's guard qualify.
func guardFailure(err error) error {
	if v, ok := err.(*f.Fault); ok && v.Status == 403 && v.Code == "ACCESS_DENIED" {
		return f.Fail(403, "ACCESS_DENIED", "查询授权已变化，请重新查询")
	}
	return VerificationFailure(err)
}

// Keep the cause for diagnostics, but never forward internal dependency
// messages. Multiple causes cannot identify a single recoverable state.
func VerificationFailure(err error) error {
	if err == nil {
		return nil
	}
	if loginRequired(err) {
		return errors.Join(f.Fail(401, "AUTH_REQUIRED", "请登录后继续"), err)
	}
	status := 503
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if fault, ok := cause.(*f.Fault); ok {
			if fault.Status == 409 {
				status = 409
			}
			break
		}
	}
	return errors.Join(f.Fail(status, "M11_VERIFICATION", "所得原件暂时无法核实"), err)
}

// All leaves, including the original behind an upstream public error,
// must independently identify an expired session.
func loginRequired(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if multi, ok := err.(interface{ Unwrap() []error }); ok {
			parts := multi.Unwrap()
			for _, part := range parts {
				if !loginRequired(part) {
					return false
				}
			}
			return len(parts) > 0
		}
		if v, ok := err.(*f.Fault); ok {
			return v.Status == 401 && v.Code == "AUTH_REQUIRED"
		}
	}
	return false
}

func (op *Operator) person(ctx context.Context, id string) (people.Summary, error) {
	v, err := op.directory.People.StatutoryPerson(ctx, id)
	if err != nil {
		// This specific response of the M01 lookup includes expired retention.
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			if fault, ok := cause.(*f.Fault); ok && fault.Status == 404 && fault.Code == "STATUTORY_PERSON" {
				return people.Summary{}, denied()
			}
		}
		return people.Summary{}, VerificationFailure(err)
	}
	if v.ID != id || !f.ValidID(id) || !f.ValidID(v.SourceVersion) || v.Number == "" || v.Name == "" {
		return people.Summary{}, pending()
	}
	return v, nil
}
