package public

import "context"

// StatutoryIdentities returns a retained identity only for an authorized
// statutory operation. It cannot enumerate or grant access to personnel.
type StatutoryIdentities interface {
	StatutoryPerson(context.Context, string) (Summary, error)
	// SameStatutoryIdentity compares the adopted revision with the locked
	// head, including all intervening identities. Missing evidence is an error.
	SameStatutoryIdentity(ctx context.Context, person, adopted, head string) (bool, error)
}
