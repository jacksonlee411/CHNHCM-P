package public

import "context"

// RosterCandidateReader is for the personnel stage of a payroll balance
// selection after its complete staffing census. It preserves ReadCandidate
// isolation when the parent already owns every source needed for a trial.
type RosterCandidateReader interface {
	// Read in census order. For each retained person, call publish after
	// validation and lock handoff and before reading the next person.
	ReadRosterCandidates(ctx context.Context, count int, read func(context.Context, Guard, int) (bool, error), publish func(int) error) error
}

// GroupCandidateReader checks payroll roster entries in order. A trial
// can only consume payroll and employment decisions. No results are ready
// for publication until all trials and the common final validation succeed.
type GroupCandidateReader interface {
	ReadGroupCandidates(context.Context, int, func(context.Context, Guard, int) (bool, error)) error
}

// PayrollItemWriter isolates a single person's payroll calculations, using
// the current subject, transaction and all source-specific permissions.
// A rejected item retains neither its writes nor grants. Any error aborts
// the parent operation. The parent must authorize recording the issue.
type PayrollItemWriter interface {
	RunPayrollItem(context.Context, func(context.Context, Guard) (bool, error)) error
}
