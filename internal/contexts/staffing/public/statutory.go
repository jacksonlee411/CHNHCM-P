package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// StatutoryPeriod is an intersection with the requested interval. TermUntil
// is the first inactive day of the assignment, independent of that clipping.
type StatutoryPeriod struct {
	foundation.Period
	RecordNumber                                     int // immutable employment record number, for an authorized selector
	Person, Employment, Employer, Assignment, Source string
	BU, Location, TermFrom, TermUntil                string
}

// StatutorySources is for use within an authorized payroll, contribution or
// tax transaction. It does not grant directory access to the caller.
type StatutorySources interface {
	StatutoryPeriods(ctx context.Context, person string, period foundation.Period) ([]StatutoryPeriod, error)
}

// StatutoryCandidates supplies internal owner keys only. The consumer must
// verify access and current assignment sources before exposing any row.
type StatutoryCandidates interface {
	StatutoryCandidates(context.Context, string, foundation.Period) ([]string, error)
}

// OriginalStatutorySources verifies an adopted subperiod of a published
// assignment in the caller's authorized transaction. It grants no read access.
type OriginalStatutorySources interface {
	OriginalStatutoryPeriod(context.Context, StatutoryPeriod) (bool, error)
}

// StatutoryVacancies supplies evidence for checking an existing adoption
// when the current roster has no rows. It cannot authorize a new assessment.
type StatutoryVacancies interface {
	StatutoryMonthVacant(ctx context.Context, person string, period foundation.Period, assignments []string) (bool, error)
	OriginalPayPeriods(ctx context.Context, assignment, source string, period foundation.Period) ([]foundation.Period, error)
}
