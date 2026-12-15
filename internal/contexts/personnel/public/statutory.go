package public

import "context"

// StatutoryIdentities returns a retained identity only for an authorized
// statutory operation. It cannot enumerate or grant access to personnel.
type StatutoryIdentities interface {
	StatutoryPerson(context.Context, string) (Summary, error)
}
