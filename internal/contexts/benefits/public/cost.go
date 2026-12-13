// Package public exposes benefit originals for their authorized consumers.
package public

import (
	"context"
	"time"
)

type CostStatus string

const (
	CostConfirmed CostStatus = "confirmed"
	CostWithdrawn CostStatus = "withdrawn"
)

// PersonalCost is a revision of a benefit cost for one actual pay assignment.
// PersonalCents is absent on withdrawal and may explicitly be zero on confirmation.
type PersonalCost struct {
	ID, Revision, Previous       string
	Person, Option               string
	Enrollment, EnrollmentSource string
	Assignment, AssignmentSource string
	Month, BusinessAt, Purpose   string
	Currency                     string
	Status                       CostStatus
	PersonalCents                *int64
	RecordedAt                   time.Time
}

// PersonalCosts participates in the caller's transaction. The consumer applies
// its own adoption rules and field authorization before disclosing a source.
type PersonalCosts interface {
	CurrentPersonalCosts(ctx context.Context, assignment, month string) ([]PersonalCost, error)
	OriginalPersonalCost(ctx context.Context, assignment, month, cost, revision string) (PersonalCost, error)
}

// PersonalCostAssignment identifies a pay assignment with at least one current
// positive personal deduction. Amounts and revisions remain per cost.
type PersonalCostAssignment struct {
	Person, Assignment string
}

// PersonalCostAssignments runs in the caller's READ COMMITTED transaction.
// An empty person selects the whole month. Discover only seeds the lock order.
// After acquiring prerequisites, call Positive even for an empty discovery,
// restart if the set changed, then read individual costs in assignment order.
// Positive and CurrentPersonalCosts protect the instance month until tx end.
type PersonalCostAssignments interface {
	DiscoverPersonalCostAssignments(ctx context.Context, month, person string) ([]PersonalCostAssignment, error)
	PositivePersonalCostAssignments(ctx context.Context, month, person string) ([]PersonalCostAssignment, error)
}
