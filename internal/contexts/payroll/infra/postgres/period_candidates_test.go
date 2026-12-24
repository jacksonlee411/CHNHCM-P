package postgres

import (
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestDeskGrantsHistoricalPost(t *testing.T) {
	v := p.Trial{Assignment: "old", Person: "first", TrialRef: p.TrialRef{Month: "2025-07"}}
	sel := &candidateSelection{month: v.Month, person: v.Person, posts: map[string]periodCandidate{"new": {person: v.Person}}, byPost: map[string][]c.BonusGrant{"new": {{Person: v.Person, Assignment: "new"}}}}
	check := func(id string, ok bool, n int) {
		t.Helper()
		grants, known := sel.deskGrants(id, &v)
		if known != ok || len(grants) != n || len(sel.posts) != 1 {
			t.Fatal("历史试算授予范围不符", id, known, len(grants))
		}
	}
	check("old", true, 0)
	check("old", true, 0)
	check("new", false, 0)
	sel.person = "second"
	check("old", false, 0)
	sel.person = ""
	check("old", true, 0)
	sel.byPost["old"] = []c.BonusGrant{{Assignment: "old", Person: "second"}}
	check("old", false, 0)
	sel.byPost["old"][0].Person = v.Person
	check("old", true, 1)
	sel.month = "2025-08"
	check("old", false, 0)
	sel.month = v.Month
	sel.byPost = nil
	check("old", false, 0)
}
