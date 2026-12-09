package postgres

import (
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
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

func TestHRServiceBasicPayAdjustment(t *testing.T) {
	id := foundation.NewID
	instance, enterprise, plan := id(), id(), id()
	now := time.Now()
	day := now.In(foundation.Shanghai).Format(time.DateOnly)
	fact := access.HRServiceFact{InstanceID: instance, EnterpriseID: enterprise, ObjectKind: "assignment",
		ObjectID: id(), Revision: id(), Day: day, AreaID: id(), SubareaID: id()}
	point := &access.HRServiceSelection{Area: access.HRServiceUnit{ID: fact.AreaID}, Subarea: &access.HRServiceUnit{ID: fact.SubareaID}}
	service := func(action, field string) access.Grant {
		return access.Grant{Action: action, ScopeKind: access.HRServiceScopeKind, ScopeID: instance, HRService: point,
			ReadFields: []string{field}, WriteFields: []string{field}}
	}
	job := service(access.HRServiceAssignmentRead, "arrangement")
	amount := service(access.HRServicePayRead, "amount")
	maintain := service(access.HRServicePayMaintain, "amount")
	term := access.QueryTerm{Assignment: fact.ObjectID, CurrentDay: day}
	adjust := queryRule{action: "basepay.adjust", actions: []string{"basepay.adjust", "basepay.use"}, write: []string{"amount", "reason"},
		payScope: &access.PayScope{PlanMode: "list", Plans: []access.ScopeValue{{ID: plan}}}}
	deny := queryRule{action: "basepay.read", deny: true}
	for _, tc := range []struct {
		name        string
		grants      []access.Grant
		rules       []queryRule
		read, write bool
	}{
		{"上海经办与指定计划", []access.Grant{job, amount, maintain}, []queryRule{adjust}, true, true},
		{"独立金额查阅", []access.Grant{job, amount}, []queryRule{adjust}, true, false},
		{"缺少金额字段读权", []access.Grant{job, maintain}, []queryRule{adjust}, false, false},
		{"缺少任期查阅", []access.Grant{amount, maintain}, []queryRule{adjust}, false, false},
		{"缺少计划职责", []access.Grant{job, amount, maintain}, nil, true, false},
		{"金额显式拒绝", []access.Grant{job, amount, maintain}, []queryRule{adjust, deny}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &guard{p: access.Principal{InstanceID: instance}, now: now, grants: tc.grants}
			rights, err := servicePayRights(t.Context(), g, enterprise, term, fact, func(use salaryUse) bool {
				use.service = true
				return salaryAllowed(tc.rules, use, now)
			})
			if err != nil || rights.CanRead("read") != tc.read || rights.CanRead("history") ||
				rights.MayWrite("adjust", true, "amount", "reason") != tc.write ||
				rights.Write("adjust", plan, true, "amount", "reason") != tc.write ||
				rights.Write("adjust", id(), true, "amount") || rights.Write("adjust", plan, true, "amount", "note") ||
				rights.Write("adjust", plan, false, "amount") || rights.Write("first", plan, true, "amount") ||
				rights.WriteAllowance("adjust", plan, true) {
				t.Fatalf("任期、金额、调薪操作或准用计划不符: %v", err)
			}
		})
	}
}
