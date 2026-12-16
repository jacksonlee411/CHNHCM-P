package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// M04 checks assignment visibility against the current head, including when
// reading a past day. After a successful lookup in this read, a subsequent
// failure on that assignment cannot establish ordinary absence. Track only
// the success, never cache an assignment or skip a check.
type forecastAssignments struct {
	st.PayAssignments
	seen   map[string]bool
	absent *f.Fault
}

// Keep error classification stable when a caller also checks the lookup.
type forecastLookupFailure struct{ error }

func (e forecastLookupFailure) Unwrap() error { return e.error }

func (r *forecastAssignments) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	post, err := r.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	if err == nil {
		r.seen[id] = true
		return post, nil
	}
	if fault, ok := err.(*f.Fault); ok && !r.seen[id] && fault.Status == 404 && fault.Code == "ASSIGNMENT_UNAVAILABLE" {
		// Classify only the direct reply. Never forward provider text or
		// infer absence from a fault found inside a period-level error.
		return st.PayAssignment{}, r.absent
	}
	return st.PayAssignment{}, forecastLookupFailure{rightsFailure(err)}
}

func (s *Store) forecastAbsence(err error) bool {
	r, ok := s.Assignments.(*forecastAssignments)
	return ok && err == r.absent
}

func (s *Store) forecastReader(authorized ...p.Trial) *Store {
	reader := *s
	seen := make(map[string]bool)
	for _, trial := range authorized {
		seen[trial.Assignment] = true
	}
	reader.Assignments = &forecastAssignments{
		PayAssignments: s.Assignments, seen: seen,
		absent: f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选工资资料不可用"),
	}
	return &reader
}
