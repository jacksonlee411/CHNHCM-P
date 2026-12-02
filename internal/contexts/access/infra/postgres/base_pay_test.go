package postgres

import (
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func TestSalaryDutyCoversOneActionPlanAndFieldSet(t *testing.T) {
	now := time.Now()
	a, b := "plan-a", "plan-b"
	scope := func(plan string) *access.PayScope {
		if plan == "" {
			return &access.PayScope{PlanMode: "all"}
		}
		return &access.PayScope{PlanMode: "list", Plans: []access.ScopeValue{{ID: plan}}}
	}
	duty := func(action, plan string, adopts bool, fields ...string) queryRule {
		r := queryRule{action: "basepay." + action, payScope: scope(plan), actions: []string{"basepay." + action}, write: fields}
		if adopts {
			r.actions = append(r.actions, "basepay.use")
		}
		return r
	}
	adjustA := duty("adjust", a, true, "amount", "reason")
	denyB := duty("adjust", b, true, "amount", "reason")
	denyB.deny = true
	expired := adjustA
	expired.until = &now
	use := salaryUse{action: "adjust", plan: a, adopt: true, fields: []string{"amount", "reason"}}
	for _, tc := range []struct {
		name  string
		rules []queryRule
		plan  string
		want  bool
	}{
		{"matching duty", []queryRule{adjustA}, a, true},
		{"explicit list excludes another plan", []queryRule{adjustA}, b, false},
		{"all eligible includes a later plan", []queryRule{duty("adjust", "", true, "amount", "reason")}, b, true},
		{"two partial fields", []queryRule{duty("adjust", a, true, "amount"), duty("adjust", a, true, "reason")}, a, false},
		{"two partial actions", []queryRule{duty("adjust", a, false, "amount", "reason"), duty("use", a, true, "amount", "reason")}, a, false},
		{"another plan denied", []queryRule{adjustA, denyB}, "", true},
		{"matching deny wins", []queryRule{duty("adjust", "", true, "amount", "reason"), denyB}, b, false},
		{"legacy pair", []queryRule{{action: "basepay.adjust", imported: true}, {action: "basepay.use", plan: a, imported: true}}, a, true},
		{"legacy action cannot borrow new use", []queryRule{{action: "basepay.adjust", imported: true}, duty("use", a, true, "amount", "reason")}, a, false},
		{"new action cannot borrow legacy use", []queryRule{duty("adjust", a, false, "amount", "reason"), {action: "basepay.use", plan: a, imported: true}}, a, false},
		{"last grant expires", []queryRule{expired}, a, false},
		{"separate complete duty survives", []queryRule{expired, adjustA}, a, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := use
			u.plan = tc.plan
			if got := salaryAllowed(tc.rules, u, now); got != tc.want {
				t.Fatalf("allowed = %v, want %v", got, tc.want)
			}
		})
	}
}
