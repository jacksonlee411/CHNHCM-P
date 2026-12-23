package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// SeparateDecision is internal to the joint payroll transaction. The public
// HTTP assessment commands do not accept a decision, an amount or a seal.
type SeparateDecision struct {
	Confirmation
	Request           string
	Source            f.PairedOriginal
	EmployerReference string
}
type SeparateSource struct {
	f.PairedOriginal
	EmployerReference string
}

type SeparateService interface {
	BeginSeparate(ctx context.Context, subject string) (string, error)
	SeparateAdopted(ctx context.Context, result, previous string, original Obligation) (bool, error)
	CheckSeparate(context.Context, string, string) (bool, error)
	SeparateOriginal(context.Context, string) (SeparateSource, error)
	AcceptSeparate(ctx context.Context, person, assignment, month, subject, operator string, refs []string, in SeparateDecision) (Obligation, error)
}
