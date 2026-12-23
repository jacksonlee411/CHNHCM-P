package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// SeparateDecision is internal to the joint payroll transaction. The public
// HTTP assessment commands do not accept a decision, an amount or a seal.
type SeparateDecision struct {
	Confirmation
	Request string
	Source  f.PairedOriginal
}
type SeparateService interface {
	// LegacySeparate returns the exact pre-pairing source or nil for an absent,
	// incomplete, regular or already paired revision. It never follows the head.
	LegacySeparate(ctx context.Context, person, month, revision string) (*Assessment, error)
	BeginSeparate(ctx context.Context, subject string) (string, error)
	SeparateAdopted(ctx context.Context, result, previous string, original Assessment) (bool, error)
	// SeparateCurrent reports whether all responsibility pairs are present.
	// An empty head is complete. It is distinct from an incomplete original.
	SeparateCurrent(ctx context.Context, person, month string) (*Assessment, bool, error)
	CheckSeparate(context.Context, string, string) (bool, error)
	SeparateOriginal(context.Context, string) (f.PairedOriginal, error)
	AcceptSeparate(ctx context.Context, person, assignment, month, subject, operator string, refs []string, in SeparateDecision) (Assessment, error)
}
