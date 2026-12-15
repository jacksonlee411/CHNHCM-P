package public

import "errors"

// ErrSessionSnapshotStale means a consistent snapshot cannot establish
// whether a concurrent request extended the idle deadline. Discard the
// entire result. Only the owner of a side-effect-free read may reauthenticate
// in a new transaction, once within the original budget, without touching
// the session again. Never replay a write or an uncertain commit.
var ErrSessionSnapshotStale = errors.New("access: stale session snapshot")
