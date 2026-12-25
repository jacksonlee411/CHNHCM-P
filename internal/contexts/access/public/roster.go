package public

import "context"

// RosterCandidateReader is for the personnel stage of a payroll balance
// selection after its complete staffing census. It preserves ReadCandidate
// isolation when the parent already owns every source needed for a trial.
type RosterCandidateReader interface {
	ReadRosterCandidate(context.Context, func(context.Context, Guard) (bool, error)) error
}

// GroupCandidateReader checks payroll roster entries in order. A trial
// can only consume payroll and employment decisions. No results are ready
// for publication until all trials and the common final validation succeed.
type GroupCandidateReader interface {
	ReadGroupCandidates(context.Context, int, func(context.Context, Guard, int) (bool, error)) error
}
