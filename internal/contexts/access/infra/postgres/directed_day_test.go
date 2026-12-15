package postgres

import (
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestSalaryDirectedDelivery(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 59, 59, 0, foundation.Shanghai)
	next := now.Add(time.Second)
	fact := access.QueryTerm{Assignment: "j", Person: "p", Employer: "u", Department: "old", CurrentDepartment: "old", CurrentDay: "2026-12-31"}
	dep := queryRule{scope: "department", scopeID: "old", assignment: "j", action: "basepay.read", fields: []string{"amount"}}
	imported := dep
	imported.scope, imported.department, imported.imported = "instance", "old", true
	employee := dep
	employee.scope, employee.scopeID = "person", "p"
	expiring := employee
	expiring.until = &next
	history := dep
	history.action = "basepay.history"
	history.fields = []string{"awardHistory", "amount"}
	// These direct deny rules are fault injection. PostgreSQL rejects them.
	denied := imported
	denied.department, denied.deny = "new", true
	other := denied
	other.assignment = "k"
	for _, tc := range []struct {
		name, action, day string
		rules             []queryRule
		initial, final    bool
	}{
		{"department", "read", fact.CurrentDay, []queryRule{dep}, true, false},
		{"imported", "read", fact.CurrentDay, []queryRule{imported}, true, false},
		{"original", "history", fact.CurrentDay, []queryRule{employee, history}, true, false},
		{"independent", "read", fact.CurrentDay, []queryRule{dep, employee}, true, true},
		{"expired", "read", fact.CurrentDay, []queryRule{dep, expiring}, true, false},
		{"new denial", "read", fact.CurrentDay, []queryRule{employee, denied}, true, false},
		{"unrelated", "read", fact.CurrentDay, []queryRule{employee, other}, true, true},
		{"missing day", "read", "", []queryRule{dep}, false, false},
		{"no department needed", "read", "", []queryRule{employee}, true, true},
		{"new fact", "read", "2027-01-01", []queryRule{dep}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{now: now}
			term := fact
			term.CurrentDay = tc.day
			var matched []queryRule
			for _, r := range tc.rules {
				if r.matches(term, false) {
					matched = append(matched, r)
				}
			}
			if got := g.authorizeSalaryRead(term, tc.rules, matched, salaryUse{action: tc.action}); got != tc.initial {
				t.Fatalf("initial %v", got)
			}
			if tc.initial && (g.validateUseAt(next) == nil) != tc.final {
				t.Fatal("wrong delivery")
			}
		})
	}
}
