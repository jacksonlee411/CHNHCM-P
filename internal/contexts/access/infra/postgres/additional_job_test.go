package postgres

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestEmploymentDepartmentDeliveryDay(t *testing.T) {
	before := time.Date(2026, 12, 31, 23, 59, 59, 0, foundation.Shanghai)
	after := before.Add(time.Second)
	dept := queryRule{scope: "department", scopeID: "d"}
	person := queryRule{scope: "person", scopeID: "p"}
	expired := person
	expired.until = &after
	for _, tc := range []struct {
		name  string
		start time.Time
		fact  string
		rules []queryRule
		allow bool
	}{
		{"old fact", before, "2026-12-31", []queryRule{dept}, false},
		{"old cache new request", after, "2026-12-31", []queryRule{dept}, false},
		{"late lookup", after, "2027-01-01", []queryRule{dept}, true},
		{"same day", after, "2027-01-01", []queryRule{dept}, true},
		{"independent", before, "2026-12-31", []queryRule{dept, person}, true},
		{"other expired", before, "2026-12-31", []queryRule{dept, expired}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{now: tc.start}
			term := access.QueryTerm{Assignment: "j", CurrentDay: tc.fact, CurrentDepartment: "d", Person: "p"}
			set, err := (&Store{}).directedRules(context.Background(), g, tc.rules, term, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if !set.authorize(g, employmentAllowed) {
				if tc.name == "old cache new request" {
					return
				}
				t.Fatal("initial read denied")
			}
			parent := &guard{dependents: []*guard{g}}
			if (parent.validateUseAt(after) == nil) != tc.allow {
				t.Fatal("wrong nested decision")
			}
		})
	}
	for _, term := range []access.QueryTerm{{CurrentDay: "2027-01-01", CurrentDepartment: "d"}, {Assignment: "j", CurrentDepartment: "d"}, {Assignment: "j", CurrentDay: "2027-01-01"}} {
		g := &guard{now: after}
		set, err := (&Store{}).directedRules(context.Background(), g, []queryRule{dept}, term, false, false)
		if err != nil || set.authorize(g, employmentAllowed) {
			t.Fatal("incomplete department fact")
		}
	}
}

func TestAmbiguousHireScope(t *testing.T) {
	const version = "scope1"
	k := definitionKey{"scope", version}
	for _, kind := range []string{access.DirectHireScope, access.AdditionalJobScope} {
		for _, duplicate := range []string{"person1", "person2"} {
			m := &manager{root: true, versions: map[definitionKey]access.Definition{k: {ID: version, Kind: "scope", TargetKind: kind, TargetID: version}}}
			targets := []access.Target{{Kind: "person", ID: "person1", Name: "P1"}, {Kind: "person", ID: "person2", Name: "P2"}, {Kind: "employer", ID: "e", Name: "E"}, {Kind: "department", ID: "d", Name: "D"}}
			m.setHireScope(version, hireTarget{"person1", "e", "d"}, false)
			if len(m.hireLabels(targets)) != len(targets)+1 {
				t.Fatal("lost unique label")
			}
			m.setHireScope(version, hireTarget{duplicate, "e", "d"}, true)
			if m.checkHireScope(m.versions[k]) == nil || len(m.hireLabels(targets)) != len(targets) || m.versions[k].HirePersonID != "" {
				t.Fatal("ambiguous scope selectable")
			}
		}
	}
}
