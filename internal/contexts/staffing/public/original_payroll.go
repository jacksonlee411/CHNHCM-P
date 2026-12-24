package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// OriginalPayrollSources is for the caller's authorized payroll transaction.
// The caller supplies the actual trial's frozen assignment revision and pay
// interval. A different valid revision cannot establish the trial's adoption.
type OriginalPayrollSources interface {
	OriginalPayrollPeriods(ctx context.Context, person, assignment, source string, period foundation.Period) ([]StatutoryPeriod, error)
}

// BonusDaySources identifies the published assignment covering an actual
// award day. An exit first effective later cannot replace that day's source.
type BonusDaySources interface {
	BonusDaySource(ctx context.Context, post PayAssignment, day string) (string, error)
}
