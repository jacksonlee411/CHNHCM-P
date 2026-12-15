package postgres

import (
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
		{"late lookup", before, "2027-01-01", []queryRule{dept}, true},
		{"same day", after, "2027-01-01", []queryRule{dept}, true},
		{"independent", before, "2026-12-31", []queryRule{dept, person}, true},
		{"other expired", before, "2026-12-31", []queryRule{dept, expired}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{now: tc.start}
			term := access.QueryTerm{Assignment: "j", CurrentDay: tc.fact, CurrentDepartment: "d", Person: "p"}
			if !g.authorizeEmployment(tc.rules, term, false) {
				t.Fatal("initial read denied")
			}
			parent := &guard{dependents: []*guard{g}}
			if (parent.validateUseAt(after) == nil) != tc.allow {
				t.Fatal("wrong nested decision")
			}
		})
	}
	for _, term := range []access.QueryTerm{{CurrentDay: "2027-01-01", CurrentDepartment: "d"}, {Assignment: "j", CurrentDepartment: "d"}, {Assignment: "j", CurrentDay: "2027-01-01"}} {
		if (&guard{now: after}).authorizeEmployment([]queryRule{dept}, term, false) {
			t.Fatal("incomplete department fact")
		}
	}
}
