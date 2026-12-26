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

// StatutoryRoster reads the same ordered census in one transaction. The
// result at each index is independent so callers retain their error order.
// Use the returned context for PayAssignment in the same read transaction.
// It carries only locked M04 facts. It never carries a decision.
type StatutoryRoster interface {
	PayPopulation(context.Context, []string, foundation.Period, string) (context.Context, []StatutoryEntry, error)
}

// IndividualPayReader allows an individual census and later assignment
// reads to share locked facts in one read-only traversal, never decisions.
type IndividualPayReader interface {
	IndividualPayReads(ctx context.Context, period foundation.Period, today, person string) context.Context
}

type StatutoryEntry struct {
	Periods []StatutoryPeriod
	Err     error
}

// InactiveAssignments confirms the exclusion of specific membership rows.
// It cannot establish that an entire person is inactive or grant access.
type InactiveAssignments interface {
	ConfirmInactiveAssignments(context.Context, string, foundation.Period, []string) (bool, error)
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

// StatutoryTransfers confirms the origin of a particular published main
// assignment under the person's census lock. The previous employer and
// their records never leave staffing.
type StatutoryTransfers interface {
	TransferredEmployment(context.Context, StatutoryPeriod, string) (bool, error)
}

// PayrollCensus holds the complete dated employment facts across a single
// group payroll transaction, including its item savepoints. Callers may
// write payroll results, never change staffing via this context.
type PayrollCensus interface {
	PayrollPopulation(context.Context, []string, foundation.Period, string) (context.Context, []StatutoryEntry, error)
}

// StatutoryBatch is the ordered equivalent of StatutoryPeriods for a
// set of people in one statutory transaction. It grants no read access.
type StatutoryBatch interface {
	StatutoryBatch(context.Context, []string, foundation.Period) ([]StatutoryEntry, error)
}
