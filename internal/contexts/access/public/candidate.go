package public

import "context"

// CandidateReader isolates an optional, read-only projection. The caller must
// establish the complete census first. Returning false may discard only a
// confirmed non-member, never a failed read or a previously relied-on result.
type CandidateReader interface {
	CheckCandidates(context.Context) error
	ReadCandidate(context.Context, func(context.Context, Guard) (bool, error)) error
}
