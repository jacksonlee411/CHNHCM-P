package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// PayPeriodMatcher is for authorized payroll rule changes only. The caller
// supplies an assignment and a finite [From, Until) span from its own records,
// never from an external assignment lookup.
type PayPeriodMatcher interface {
	// HasActivePayDay holds the current publication stable in the caller's
	// transaction, even on a negative result. Any error requires rollback.
	// A concurrent change returns a 409 ASSIGNMENT_CHANGED foundation.Fault.
	HasActivePayDay(ctx context.Context, assignment string, span foundation.Period) (bool, error)
}
