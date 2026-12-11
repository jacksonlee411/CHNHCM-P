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

type EnrollmentOption struct {
	ID, Name string
}

type Enrollments interface {
	CurrentEnrollments(ctx context.Context, person string) ([]Enrollment, error)
	OriginalEnrollment(ctx context.Context, person, enrollment, revision string) (Enrollment, error)
	// EnrollmentOptions requires current read and creation permissions for the person.
	// The enrollment command validates the complete interval under the write lock.
	EnrollmentOptions(ctx context.Context, person, startOn string) ([]EnrollmentOption, error)
}
