package public

import "context"

// EvaluationSet contains no readable ledger fields. It can be used only
// with an M11 operator in the same transaction. Every evaluation still
// checks actual tax scope, source versions, privileges and prior income.
type EvaluationSet interface {
	EvaluatePayroll(context.Context, RegularService, EvaluationTarget) (AssessmentRef, bool, error)
}

type PayrollEvaluator interface {
	PayrollEvaluations(context.Context, []string, string) (EvaluationSet, error)
}

type EvaluationTarget struct {
	Person, Authority, Assignment, PayDate, Proposal, Revision, Request string
}

// PayrollAssessmentReader resolves exact adopted references for an
// authorized group page. The caller must check the proposal and member.
type PayrollAssessmentReader interface {
	PayrollAssessments(context.Context, []string) (map[string]AssessmentRef, error)
}
