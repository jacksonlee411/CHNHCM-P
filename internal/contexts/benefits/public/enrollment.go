package public

import (
	"context"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
)

// Enrollment is a person-scoped benefit original. The caller must apply
// current read permissions before returning it to the requesting user.
type Enrollment struct {
	ID, Revision, Previous     string
	Person, Option, OptionName string
	Effective                  foundation.Period
	Deleted                    bool
	Operator                   string
	RecordedAt                 time.Time
}

type Enrollments interface {
	EnrollmentOptions(ctx context.Context, person, day string) ([]EnrollmentOption, error)
	CurrentEnrollments(ctx context.Context, person string) ([]Enrollment, error)
	OriginalEnrollment(ctx context.Context, person, enrollment, revision string) (Enrollment, error)
}

type EnrollmentOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
