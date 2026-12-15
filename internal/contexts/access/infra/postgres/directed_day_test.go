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
	incomplete := employee
	incomplete.fields = []string{"awardHistory"}
	shortHistory := employee
	shortHistory.action = "basepay.history"
	legacyHistory := shortHistory
	legacyHistory.imported, legacyHistory.scope = true, "instance"
	noAmountDeny := incomplete
	noAmountDeny.deny = true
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
		{"missing amount", "read", fact.CurrentDay, []queryRule{incomplete}, false, false},
		{"short current fallback", "read", fact.CurrentDay, []queryRule{dep, incomplete}, true, false},
		{"short history fallback", "history", fact.CurrentDay, []queryRule{history, shortHistory}, true, false},
		{"legacy history", "history", fact.CurrentDay, []queryRule{legacyHistory}, true, true},
		{"denial without amount", "read", fact.CurrentDay, []queryRule{employee, noAmountDeny}, false, false},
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

func TestImportedEmploymentDepartmentDelivery(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 59, 59, 0, foundation.Shanghai)
	next := now.Add(time.Second)
	today := access.QueryTerm{Assignment: "j", Person: "p", Employer: "e", CurrentDepartment: "old", Department: "old", CurrentDay: "2026-12-31", DepartmentIsCurrent: true}
	independent := queryRule{scope: "person", scopeID: "p"}
	imported := queryRule{scope: "instance", department: "old", imported: true}
	future := imported
	future.deny, future.department = true, "new"
	other := future
	other.employer = "other"
	wrongPerson := future
	wrongPerson.ids = []string{"other"}
	if !future.possibleDepartmentDeny(today) || other.possibleDepartmentDeny(today) || wrongPerson.possibleDepartmentDeny(today) {
		t.Fatal("wrong possible department deny predicate")
	}
	current := imported
	current.deny = true
	for _, c := range []struct {
		name           string
		rules          []queryRule
		initial, final bool
	}{
		{"imported only", []queryRule{imported}, true, false},
		{"independent", []queryRule{independent, imported}, true, true},
		{"current denial", []queryRule{independent, current}, false, false},
		{"possible denial tomorrow", []queryRule{independent, future}, true, false},
		{"future denial alone", []queryRule{future}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := &guard{now: now}
			if g.authorizeEmployment(c.rules, today, false) != c.initial || c.initial && ((g.validateUseAt(next) == nil) != c.final) {
				t.Fatal("wrong current department decision")
			}
		})
	}
}
