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
	err error
}

func (p *forecastPostFixture) PayAssignment(_ context.Context, _, _, id, _, _ string, _ bool) (st.PayAssignment, error) {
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
			posts.err = hidden
			if _, err := get("unseen"); err != hidden {
				t.Fatal("unseen assignment", err)
			}
			if base.Assignments != posts {
				t.Fatal("shared store changed")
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
