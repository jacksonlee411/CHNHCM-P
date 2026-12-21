package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestEmploymentDayAndIndependentGrant(t *testing.T) {
	cut := time.Date(2026, 12, 22, 0, 0, 0, 0, foundation.Shanghai)
	start, end := cut.Add(-time.Second), cut.Add(3*time.Second)
	late := cut.Add(time.Second)
	post := access.QueryTerm{Assignment: "A", Person: "P", Employer: "E", Department: "D", CurrentDepartment: "D", CurrentDay: "2026-12-21", DepartmentIsCurrent: true}
	ordered := queryRule{scope: "department", scopeID: "D", assignment: "A"}
	directed := queryRule{scope: "instance", assignment: "A", department: "D"}
	independent := queryRule{scope: "person", scopeID: "P", assignment: "A"}
	deny := queryRule{scope: "department", scopeID: "other", assignment: "A", deny: true, from: &cut, until: &late}
	other := deny
	other.assignment = "B"
	next := independent
	next.from = &late
	exact := independent
	exact.from = &cut
	for _, tc := range []struct {
		name        string
		rules       []queryRule
		history, ok bool
	}{
		{"department", []queryRule{ordered}, false, false},
		{"ordinary current predicate", []queryRule{directed}, false, false},
		{"historical business predicate", []queryRule{directed}, true, true},
		{"other complete grant", []queryRule{ordered, independent}, false, true},
		{"same instant successor", []queryRule{directed, exact}, false, true},
		{"not covered from midnight", []queryRule{ordered, next}, false, false},
		{"possible temporary deny", []queryRule{independent, deny}, false, false},
		{"different assignment deny", []queryRule{independent, other}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := post
			term.DepartmentIsCurrent = !tc.history
			g := &guard{now: start}
			set, err := (&Store{}).directedRules(t.Context(), g, tc.rules, term, false, false)
			if err != nil || !set.authorize(g, employmentAllowed) {
				t.Fatal("initial", err)
			}
			if err := g.validateUseAt(end); (err == nil) != tc.ok {
				t.Fatalf("want valid %t got %v", tc.ok, err)
			}
		})
	}
}

func TestDirectedOnlyDoesNotGainPopulation(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, foundation.Shanghai)
	term := access.QueryTerm{Assignment: "A", Person: "P", Employer: "E", CurrentDepartment: "D", Department: "D", CurrentDay: "2026-12-21"}
	population := queryRule{action: "basepay.read", scope: "assignment_population", fields: []string{"amount"}, payScope: &access.PayScope{PlanMode: "none", Departments: []access.ScopeValue{{ID: "D"}}}}
	individual := queryRule{action: "basepay.read", scope: "department", scopeID: "D", assignment: "A", fields: []string{"amount"}}
	for _, tc := range []struct {
		name                 string
		directed, individual bool
		want                 bool
	}{
		{"population allowed", false, false, true}, {"original directed only", true, false, false}, {"directed still readable", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{now: at, departmentPaths: map[[2]string][]string{{term.CurrentDay, "D"}: {"D"}}}
			term.DirectedOnly = tc.directed
			rules := []queryRule{population}
			if tc.individual {
				rules = append(rules, individual)
			}
			set, err := (&Store{}).directedRules(t.Context(), g, rules, term, false, true)
			if err != nil {
				t.Fatal(err)
			}
			got := set.authorize(g, func(rules []queryRule, now time.Time) bool {
				return salaryAllowed(rules, salaryUse{action: "read"}, now)
			})
			if got != tc.want {
				t.Fatalf("read=%t", got)
			}
			if got && g.validateUseAt(at.AddDate(0, 0, 1)) == nil {
				t.Fatal("expired department evidence survived")
			}
		})
	}
}

func TestSalaryUseAcrossWindows(t *testing.T) {
	start := time.Now()
	end, middle, after := start.Add(time.Second), start.Add(2*time.Second), start.Add(3*time.Second)
	full := queryRule{action: "basepay.adjust", actions: []string{"basepay.adjust", "basepay.use"}, write: []string{"amount", "reason"}, payScope: &access.PayScope{PlanMode: "all"}}
	first, next, late, deny, partial := full, full, full, full, full
	first.until = &end
	next.from = &end
	late.from = &middle
	deny.from, deny.until, deny.deny = &end, &middle, true
	partial.from, partial.write = &end, []string{"amount"}
	for _, tc := range []struct {
		name  string
		start time.Time
		rules []queryRule
		ok    bool
	}{
		{"gap", start, []queryRule{first, late}, false},
		{"seamless", start, []queryRule{first, next}, true},
		{"independent", start, []queryRule{first, late, full}, true},
		{"incomplete temporary duty", start, []queryRule{first, partial, late}, false},
		{"transient denial", start, []queryRule{full, deny}, false},
		{"first use after gap", middle, []queryRule{first, late}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{now: tc.start}
			set := directedRules{today: tc.rules}
			if !set.authorize(g, func(rules []queryRule, at time.Time) bool {
				return salaryAllowed(rules, salaryUse{action: "adjust", plan: "A", adopt: true, fields: []string{"amount", "reason"}}, at)
			}) {
				t.Fatal("initial")
			}
			if err := g.validateUseAt(after); (err == nil) != tc.ok {
				t.Fatalf("valid=%t got %v", tc.ok, err)
			}
		})
	}
}

func TestHistoryFieldsCannotBeStitched(t *testing.T) {
	amount := queryRule{action: "basepay.history", fields: []string{"amount"}}
	history := queryRule{action: "basepay.history", fields: []string{"awardHistory"}}
	full := queryRule{action: "basepay.history", fields: []string{"amount", "awardHistory"}}
	imported := amount
	imported.imported = true
	deny := queryRule{action: "basepay.history", deny: true}
	use := salaryUse{action: "history"}
	for _, tc := range []struct {
		name  string
		rules []queryRule
		want  bool
	}{
		{"split fields", []queryRule{amount, history}, false},
		{"both fields", []queryRule{full}, true},
		{"original imported format", []queryRule{imported}, true},
		{"deny needs no read fields", []queryRule{full, deny}, false},
	} {
		if got := salaryAllowed(tc.rules, use, time.Now()); got != tc.want {
			t.Errorf("%s: got %t", tc.name, got)
		}
	}
}

type brokenClock struct {
	pgx.Tx
	err error
}

func (b brokenClock) QueryRow(context.Context, string, ...any) pgx.Row { return b }
func (b brokenClock) Scan(...any) error                                { return b.err }

func TestTimedDecisionKeepsClockError(t *testing.T) {
	boom := errors.New("clock unavailable")
	at := time.Now()
	end := at.Add(time.Hour)
	g := &guard{tx: brokenClock{err: boom}, now: at, requestContext: t.Context()}
	set := directedRules{today: []queryRule{{action: "basepay.read", fields: []string{"amount"}, until: &end}}}
	if set.authorize(g, func(rules []queryRule, now time.Time) bool {
		return salaryAllowed(rules, salaryUse{action: "read"}, now)
	}) {
		t.Fatal("confirmed without the database clock")
	}
	if g.UseError() != boom || g.ValidateUse() != boom {
		t.Fatal("lost database failure")
	}
}
