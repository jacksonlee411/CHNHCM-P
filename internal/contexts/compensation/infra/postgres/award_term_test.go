package postgres

import (
	"context"
	"errors"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type routingGuard struct {
	access.Guard
	cause error
}

func (g *routingGuard) UseError() error { return g.cause }

func (routingGuard) Principal() access.Principal { return access.Principal{ID: "clerk"} }

type routingSource struct {
	st.PayAssignments
	err      error
	read     bool
	guard    *routingGuard
	checkErr error
}

func (s routingSource) PayAssignment(context.Context, string, string, string, string, string, bool) (st.PayAssignment, error) {
	return st.PayAssignment{Assignment: "assignment"}, s.err
}
func (s routingSource) BasePayRights(context.Context, string, access.QueryTerm) (access.BasePayRights, error) {
	return access.BasePayRights{ReadAccess: func(string) bool { s.guard.cause = s.checkErr; return s.read }}, nil
}
func (routingSource) HRServiceBasePayRights(context.Context, string, string, access.QueryTerm, access.HRServiceFact) (access.BasePayRights, error) {
	return access.BasePayRights{ReadAccess: func(string) bool { return true }}, nil
}

func TestBasePayServiceOnlyAfterCompletedDenial(t *testing.T) {
	storage := errors.New("failed to load assignment")
	for _, tc := range []struct {
		name              string
		err               error
		ordinary, service bool
	}{
		{"ordinary", nil, true, false},
		{"no amount right", nil, false, true},
		{"no term right", st.PayAssignmentDenied, false, true},
		{"missing assignment", st.PayAssignmentAbsent, false, false},
		{"missing source", st.PayAssignmentUnpublished, false, false},
		{"unclassified 404", foundation.Fail(404, "NOT_FOUND", ""), false, false},
		{"storage", storage, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := routingSource{err: tc.err, read: tc.ordinary, guard: &routingGuard{}}
			calls := 0
			s := Store{Assignments: source, PayAccessControl: source, ServicePayAssignment: func(context.Context, access.Guard, string, string, string, string, bool) (st.PayAssignment, access.HRServiceFact, error) {
				calls++
				return st.PayAssignment{Assignment: "assignment"}, access.HRServiceFact{}, nil
			}}
			u := &unit{guard: source.guard, today: "2026-12-21"}
			_, _, salary, err := s.basePayTerm(context.Background(), u, "assignment", "2026-11-01", false)
			if (calls == 1) != tc.service || calls > 1 || salary != tc.ordinary || (err == nil) != (tc.service || tc.ordinary) {
				t.Fatal(calls, salary, err)
			}
			if tc.err == storage && !errors.Is(err, storage) {
				t.Fatal("lost database error")
			}
			if err != nil && tc.err != storage {
				if f, ok := fault(err); !ok || f.Status != 404 || f.Code != unavailable().Error() {
					t.Fatal("external error changed", err)
				}
			}
		})
	}
}

func TestBasePayReadFailureDoesNotTryService(t *testing.T) {
	storage := errors.New("time unavailable")
	g := &routingGuard{}
	source := routingSource{guard: g, checkErr: storage}
	s := Store{Assignments: source, PayAccessControl: source, ServicePayAssignment: func(context.Context, access.Guard, string, string, string, string, bool) (st.PayAssignment, access.HRServiceFact, error) {
		t.Fatal("attempted fallback after incomplete permission check")
		return st.PayAssignment{}, access.HRServiceFact{}, nil
	}}
	_, _, _, err := s.basePayTerm(context.Background(), &unit{guard: g}, "assignment", "2026-11-01", false)
	if !errors.Is(err, storage) {
		t.Fatal(err)
	}
}

func TestBonusServiceSourceDistinguishesIncompletePost(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		hidden bool
	}{
		{st.PayAssignmentDenied, true}, {st.PayAssignmentAbsent, false}, {st.PayAssignmentUnpublished, false}, {foundation.Fail(404, "UNCLASSIFIED", ""), false},
	} {
		source := routingSource{err: tc.cause, guard: &routingGuard{}}
		s := Store{Assignments: source, PayAccessControl: source}
		var b c.BonusBasis
		var src bonusServiceSource
		src.day, src.fact.Assignment = "2026-11-30", "auxiliary"
		err := s.projectBonusService(context.Background(), &unit{guard: source.guard, today: "2026-12-21"}, &b, bonusServiceSources{src}, true)
		if (err == nil) != tc.hidden || len(b.HRSources) != 0 {
			t.Fatalf("service projection for %v, got %v", tc.cause, err)
		}
	}
}
