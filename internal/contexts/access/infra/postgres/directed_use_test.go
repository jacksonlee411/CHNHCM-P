package postgres

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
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

func employmentAssignments326(count int) []queryRule {
	rules := make([]queryRule, count)
	for i := range rules {
		rules[i] = queryRule{action: "employment.read", scope: "instance", fields: []string{"arrangement", "basis"}, assignment: strconv.Itoa(i)}
	}
	return rules
}

// An assignment predicate must be preserved for direct and department
// grants, including a denial that could become applicable after midnight.
func TestEmploymentAssignmentSelection326(t *testing.T) {
	s := new(Store)
	rules := employmentAssignments326(1000)
	cut := time.Date(2026, 12, 23, 0, 0, 0, 0, foundation.Shanghai)
	current := access.QueryTerm{Assignment: "999", Person: "P", Department: "D", CurrentDepartment: "D", CurrentDay: "2026-12-22", DepartmentIsCurrent: true}
	for _, tc := range []struct {
		label                 string
		term                  access.QueryTerm
		capability            bool
		extra                 queryRule
		permitted, continuous bool
	}{
		{"first", access.QueryTerm{Assignment: "0"}, false, queryRule{}, true, true},
		{"last", current, false, queryRule{}, true, true},
		{"unknown", access.QueryTerm{Assignment: "1000"}, false, queryRule{}, false, false},
		{"general grant", access.QueryTerm{Assignment: "1000"}, false, queryRule{scope: "instance", fields: []string{"arrangement", "basis"}}, true, true},
		{"capability", access.QueryTerm{}, true, queryRule{}, true, true},
		{"partial capability", access.QueryTerm{Person: "P"}, true, queryRule{}, false, false},
		{"specific denial", current, false, queryRule{scope: "instance", deny: true, assignment: "999"}, false, false},
		{"all assignments denied", current, false, queryRule{scope: "instance", deny: true}, false, false},
		{"same post at midnight", current, false, queryRule{scope: "department", scopeID: "other", deny: true, assignment: "999", from: &cut}, true, false},
		{"other post at midnight", current, false, queryRule{scope: "department", scopeID: "other", deny: true, assignment: "998", from: &cut}, true, true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			g := &guard{now: cut.Add(-time.Second)}
			if tc.extra.scope != "" {
				tc.extra.action = "employment.read"
			}
			all := append(rules, tc.extra)
			allowed, err := s.employmentDecision(t.Context(), g, all, "read", tc.term, tc.capability)
			if err != nil || allowed != tc.permitted {
				t.Fatalf("allowed=%t err=%v", allowed, err)
			}
			if allowed && (g.validateUseAt(cut) == nil) != tc.continuous {
				t.Fatal("wrong continuity at day change")
			}
			// Exercise the indexed path through the same public query, with
			// the same time boundary and independently specified outcomes.
			tx := &timeTx326{now: cut.Add(-time.Second)}
			indexed := &guard{tx: tx, now: tx.now, queryLoaded: true, query: all}
			indexed.indexEmployment(all)
			ctx := dbtx.With(indexed.Bind(t.Context()), tx)
			got, e := s.EmploymentQuery(ctx, tx, indexed.p.ID, "read", tc.term, tc.capability)
			if e != nil || got != tc.permitted || got && (indexed.validateUseAt(cut) == nil) != tc.continuous {
				t.Fatalf("indexed employment query allowed=%t err=%v", got, e)
			}
		})
	}
}

func BenchmarkEmploymentAssignment326(b *testing.B) {
	s := new(Store)
	for _, n := range []int{20, 84, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			rules := employmentAssignments326(n)
			post := access.QueryTerm{Assignment: rules[n-1].assignment}
			g := &guard{now: time.Now()}
			b.ReportAllocs()
			for b.Loop() {
				ok, e := s.employmentDecision(b.Context(), g, rules, "read", post, false)
				if !ok || e != nil {
					b.Fatal(ok, e)
				}
			}
		})
	}
}

func TestPayrollSalaryIndex331(t *testing.T) {
	cut := time.Date(2026, 1, 31, 16, 0, 0, 0, time.UTC)
	term := access.QueryTerm{Assignment: "p", Person: "person", DirectedOnly: true, CurrentDay: "2026-01-31"}
	s := new(Store)
	for _, tc := range []struct {
		name, allow, deny         string
		later, permit, continuous bool
	}{
		{"other assignment permit", "q", "", false, false, false},
		{"unrestricted grant", "", "q", false, true, true},
		{"unrestricted denial", "p", "", false, false, false},
		{"later denial", "p", "p", true, true, false},
		{"later denial elsewhere", "p", "q", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, index := range []bool{false, true} {
				rules := []queryRule{
					{action: "employment.read", scope: "instance", assignment: "p"},
					{action: "basepay.read", scope: "instance", assignment: "p", fields: []string{"amount"}},
					{action: "basepay.history", scope: "instance", assignment: tc.allow, fields: []string{"amount", "awardHistory"}},
					{action: "basepay.history", scope: "instance", assignment: tc.deny, deny: true},
				}
				if tc.later {
					rules[3].from = &cut
				}
				tx := &timeTx326{now: cut.Add(-time.Second)}
				g := &guard{tx: tx, now: tx.now, queryLoaded: true, query: rules}
				if index {
					g.indexEmployment(rules)
				}
				ctx := dbtx.With(g.Bind(t.Context()), tx)
				rights, e := s.BasePayRights(ctx, g.p.ID, term)
				if e != nil || !rights.CanRead("read") || rights.CanRead("history") != tc.permit || g.UseError() != nil {
					t.Fatalf("index=%t wrong read or history: %v", index, e)
				}
				if tc.permit && (g.validateUseAt(cut) == nil) != tc.continuous {
					t.Fatalf("index=%t wrong continuity", index)
				}
			}
		})
	}
}
