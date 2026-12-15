package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"testing"
	"time"
)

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
