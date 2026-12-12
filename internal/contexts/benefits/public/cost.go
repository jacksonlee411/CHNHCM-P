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
