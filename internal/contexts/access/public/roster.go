package public

import "context"

// RosterCandidateReader is for the personnel stage of a payroll balance
// selection after its complete staffing census. It preserves ReadCandidate
// isolation when the parent already owns every source needed for a trial.
type RosterCandidateReader interface {
	ReadRosterCandidate(context.Context, func(context.Context, Guard) (bool, error)) error
}
