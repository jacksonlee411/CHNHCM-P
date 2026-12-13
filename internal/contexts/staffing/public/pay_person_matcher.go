package public

import "context"

// PayPersonMatcher checks immutable assignment ownership before payroll
// takes any per-person locks. It does not establish access or active service.
type PayPersonMatcher interface {
	// SamePayPerson requires a caller transaction and a nonempty set of
	// distinct assignment IDs. Every ID must belong to the same person in
	// this instance, including ended terms. A read failure returns an error.
	SamePayPerson(ctx context.Context, assignments []string) (bool, error)
}
