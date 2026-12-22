package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type forecastPostFixture struct {
	st.PayAssignments
	err           error
	failOn, calls int
}

func (p *forecastPostFixture) PayAssignment(_ context.Context, _, _, id, _, _ string, _ bool) (st.PayAssignment, error) {
	p.calls++
	if p.failOn > 0 && p.calls != p.failOn {
		return st.PayAssignment{Assignment: id, Active: true, NextChange: "2025-06-15"}, nil
	}
	return st.PayAssignment{Assignment: id}, p.err
}

func TestForecastRepeatedAssignment(t *testing.T) {
	hidden := f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-absence")
	expired := f.Fail(401, "AUTH_REQUIRED", "private-session")
	unknown := f.Fail(409, "M10_CONFLICT", "private-conflict")
	for _, order := range [][2]string{{"unpaid", "original"}, {"original", "unpaid"}} {
		for _, cause := range []error{hidden, expired, unknown, errors.Join(hidden, unknown), errors.Join(unknown, hidden), errors.Join(expired, hidden), errors.Join(hidden, expired)} {
			posts := &forecastPostFixture{}
			base := &Store{Assignments: posts}
			reader := base.forecastReader()
			get := func(id string) (st.PayAssignment, error) {
				return reader.Assignments.PayAssignment(context.Background(), "enterprise", "operator", id, "2025-07-01", "2025-07-31", false)
			}
			for _, id := range order {
				if post, err := get(id); err != nil || post.Assignment != id {
					t.Fatal("first lookup", order, id, err)
				}
			}
			posts.err = cause
			for _, id := range order {
				post, err := get(id)
				code, status := "M10_VERIFICATION", 503
				if cause == expired {
					code, status = "AUTH_REQUIRED", 401
				}
				var fault *f.Fault
				for _, result := range []error{err, rightsFailure(err)} {
					if !errors.Is(result, cause) || !errors.As(result, &fault) || fault.Code != code || fault.Status != status || IsResultHidden(result) || unavailablePlan(result) || !reflect.ValueOf(post).IsZero() {
						t.Fatal(order, id, cause, result, post)
					}
				}
			}
			posts.err = st.PayAssignmentDenied
			_, absent := get("unseen")
			if !IsResultHidden(absent) || !unavailablePlan(absent) || IsResultHidden(hidden) || unavailablePlan(hidden) ||
				!reader.forecastAbsence(absent) || reader.forecastAbsence(hidden) || base.forecastReader().forecastAbsence(absent) ||
				reader.forecastAbsence(errors.Join(absent, unknown)) || reader.forecastAbsence(errors.Join(unknown, absent)) {
				t.Fatal("unseen assignment", absent)
			}
			if base.Assignments != posts {
				t.Fatal("shared store changed")
			}
		}
	}
}

func TestForecastSegmentAndMonthRechecks(t *testing.T) {
	june := f.Period{From: "2025-06-01", Until: "2025-07-01"}
	july := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	hidden := f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-absence")
	hidden.Field = "private-field"
	broken := f.Fail(409, "M10_CONFLICT", "private-change")
	for _, spans := range [][]f.Period{{june, july}, {july, june}} {
		for _, cause := range []error{st.PayAssignmentDenied, hidden, errors.Join(hidden, broken), errors.Join(broken, hidden)} {
			for n := 1; n <= 3; n++ {
				posts := &forecastPostFixture{err: cause, failOn: n}
				reader := (&Store{Assignments: posts}).forecastReader()
				for _, span := range spans {
					active, err := st.ActivePayPeriods(context.Background(), reader.Assignments, "enterprise", "operator", "post", "2025-08-01", span)
					if err == nil {
						if len(active) != 1 || active[0] != span {
							t.Fatal("incomplete period", active)
						}
						continue
					}
					var fault *f.Fault
					first := n == 1 && cause == st.PayAssignmentDenied
					if active != nil || reader.forecastAbsence(err) != first || !errors.As(err, &fault) || fault.Message == hidden.Message || fault.Field != "" {
						t.Fatal("segment classification", n, span, active, err)
					}
					if !first && (!errors.Is(err, cause) || fault.Status != 503 || fault.Code != "M10_VERIFICATION") {
						t.Fatal("lost recheck failure", n, span, err)
					}
					break
				}
				if posts.calls != n {
					t.Fatal("unexpected number of segments", n, posts.calls)
				}
			}
		}
	}
}

func TestForecastAllocationConflict(t *testing.T) {
	reader := (&Store{}).forecastReader()
	absent := conflict("未归组")
	failure := f.Fail(409, "M10_CONFLICT", "private-conflict")
	if !reader.missingAllocation(absent) {
		t.Fatal("lost local decision")
	}
	for _, err := range []error{failure, errors.Join(absent, failure), errors.Join(failure, absent)} {
		if reader.missingAllocation(err) {
			t.Fatal("ambiguous allocation", err)
		}
	}
}
