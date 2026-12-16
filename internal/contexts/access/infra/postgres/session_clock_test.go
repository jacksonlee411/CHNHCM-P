package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"testing"
	"time"
)

func TestPlanRowDoesNotRewindChildAuthorization(t *testing.T) {
	const enterprise = "00000000-0000-4000-8000-000000000001"
	const bu = "00000000-0000-4000-8000-000000000002"
	start := time.Date(2026, 11, 9, 8, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	parent := &guard{now: start.Add(-time.Second), grants: []access.Grant{
		{Action: "bu.read", ScopeKind: "bu", ScopeID: bu, ReadFields: []string{"code"}},
	}}
	plan, err := parent.PlanReads(t.Context(), enterprise, start, access.BURead)
	if err != nil {
		t.Fatal(err)
	}
	child := &guard{now: start, member: "child", queryChecks: []func(time.Time) bool{
		func(at time.Time) bool { return !at.Before(start) && at.Before(end) },
	}}
	parent.dependents = []*guard{child}
	row := access.ReadIntent{Action: "bu.read", Kind: "object", EnterpriseID: enterprise, BUID: bu}
	checkRow := func() {
		t.Helper()
		got, err := parent.DecidePlan(t.Context(), plan, row)
		if err != nil || !got.Allowed || len(got.ReadFields) != 1 || got.ReadFields[0] != "code" {
			t.Fatalf("parent row used a child decision at the wrong time: %+v %v", got, err)
		}
	}
	checkRow()
	if err := parent.validateUseAt(start); err != nil {
		t.Fatal("live child rejected", err)
	}
	if err := parent.validateUseAt(end); err == nil {
		t.Fatal("expired child accepted at final check")
	}
	checkRow()
	parent.collectSessions(make(map[sessionKey]bool), sessionClock{})
	if err := parent.validateUseAt(end); err != nil {
		t.Fatal("rolled-back child affected final check", err)
	}
}

func TestSessionDecisionClock(t *testing.T) {
	boundary := time.Now().Add(time.Hour)
	for _, replace := range []bool{true, false} {
		permission := access.Grant{Action: "bu.read", ScopeKind: "enterprise", ScopeID: "a", ReadFields: []string{"name"}}
		child := &guard{now: boundary.Add(-time.Second), windows: []timedGrant{{permission, time.Time{}, boundary}}}
		if replace {
			child.windows = append(child.windows, timedGrant{permission, boundary, time.Time{}})
		}
		child.selectAt(child.now)
		if len(child.Grants()) != 1 {
			t.Fatal("missing initial grant")
		}
		parent := &guard{dependents: []*guard{child}}
		if (parent.validateUseAt(boundary) == nil) != replace {
			t.Fatal("final database clock did not control nested grant expiry")
		}
	}
	start := time.Now().Add(-time.Hour)
	g := &guard{now: start.Add(-time.Second), windows: []timedGrant{{access.Grant{Action: "bu.read"}, start, time.Time{}}}}
	g.selectAt(g.now)
	if len(g.Grants()) != 0 {
		t.Fatal("host clock activated a future grant")
	}
}

func TestEmploymentGrantStrictDeadline(t *testing.T) {
	end := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	before := end.Add(-time.Microsecond)
	g := &guard{}
	if g.retainEmploymentGrant(end, &end) || !g.retainEmploymentGrant(end, nil) || len(g.queryChecks) != 0 {
		t.Fatal("expired or permanent grant was retained as a finite decision")
	}
	if !g.retainEmploymentGrant(before, &end) || g.validateUseAt(before) != nil || g.validateUseAt(end) == nil {
		t.Fatal("the grant must expire exactly at its upper bound")
	}
}
