package postgres

import (
	"slices"
	"strings"
	"testing"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Synthetic adoptions only. M09 owns the lookup and proof of both originals.
func bonusApplicationFixture(actions ...string) (*guard, access.BonusApplicationPlans) {
	id := foundation.NewID
	instance, enterprise, plan := id(), id(), id()
	g := &guard{p: access.Principal{ID: id(), InstanceID: instance}, sourceEnterprise: enterprise}
	fact := func(day string) access.PaySourceFact {
		return access.PaySourceFact{InstanceID: instance, EnterpriseID: enterprise, Kind: "compplan", ObjectID: plan,
			BusinessAt: day, SourceVersion: id(), RecordID: id(), Revision: id()}
	}
	for _, action := range append([]string{"bonus.read"}, actions...) {
		g.grants = append(g.grants, access.Grant{ID: id(), ScopeKind: "enterprise", ScopeID: enterprise, Action: action, ReadFields: []string{"amount"}})
	}
	for _, action := range []string{"compplan.read", "compplan.history.read"} {
		for _, field := range []string{"scope", "components", "amount", "percentage"} {
			g.grants = append(g.grants, access.Grant{ID: id(), ScopeKind: "compplan", ScopeID: plan, Action: action, ReadFields: []string{field}})
		}
	}
	return g, access.BonusApplicationPlans{Qualification: fact("2026-06-30"), Target: fact("2026-12-31")}
}

func TestBonusApplicationDuties(t *testing.T) {
	const read, draft, withdraw, accept = access.BonusApplicationRead, access.BonusApplicationDraft, access.BonusApplicationWithdraw, access.BonusApplicationAccept
	for _, tc := range []struct {
		name         string
		grants, want []string
	}{
		{"legacy", strings.Fields("bonus.manage bonus.allocate bonus.grant bonus.budget bonus.performance"), nil},
		{"no read", []string{draft, withdraw, accept, "bonus.grant"}, nil},
		{"read only", []string{read}, []string{read}},
		{"draft without grant", []string{read, draft}, []string{read, draft}},
		{"withdraw only", []string{read, withdraw}, []string{read, withdraw}},
		{"accept without grant", []string{read, accept}, []string{read}},
		{"independent recipient", []string{read, accept, "bonus.grant"}, []string{read, accept}},
		{"both", []string{read, draft, withdraw, accept, "bonus.grant"}, []string{read, draft, withdraw, accept}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, plans := bonusApplicationFixture(tc.grants...)
			for _, action := range []string{read, draft, withdraw, accept, "bonus.grant", "bonus.application.approve"} {
				ok, err := access.BonusApplicationAccess(t.Context(), g, action, plans)
				if err != nil || ok != slices.Contains(tc.want, action) {
					t.Fatalf("%s: %v %v", action, ok, err)
				}
			}
		})
	}
}

func TestBonusApplicationFactsAndScope(t *testing.T) {
	id := foundation.NewID
	const action = access.BonusApplicationRead
	g, plans := bonusApplicationFixture(action)
	check := func(p access.BonusApplicationPlans, want bool) {
		t.Helper()
		ok, err := access.BonusApplicationAccess(t.Context(), g, action, p)
		if err != nil || ok != want {
			t.Fatalf("got %v %v want %v: %+v", ok, err, want, p)
		}
	}
	check(plans, true)
	same := plans
	same.Target = same.Qualification
	same.Target.BusinessAt = plans.Target.BusinessAt
	check(same, true)
	for _, change := range []func(*access.PaySourceFact){
		func(f *access.PaySourceFact) { f.InstanceID = id() },
		func(f *access.PaySourceFact) { f.EnterpriseID = id() },
		func(f *access.PaySourceFact) { f.Kind = "grade" },
		func(f *access.PaySourceFact) { f.ObjectID = id() },
		func(f *access.PaySourceFact) { f.BusinessAt = "2026-02-29" },
		func(f *access.PaySourceFact) { f.RecordID = "" },
		func(f *access.PaySourceFact) { f.SourceVersion = "" },
		func(f *access.PaySourceFact) { f.Revision = "" },
	} {
		p := plans
		change(&p.Qualification)
		check(p, false)
		p = plans
		change(&p.Target)
		check(p, false)
	}
	for _, in := range []access.Intent{
		{Action: action, EnterpriseID: g.sourceEnterprise, Kind: "object"},
		{Action: action, EnterpriseID: g.sourceEnterprise, Kind: "session"},
		{Action: action, Kind: "bonus-application", EnterpriseID: g.sourceEnterprise, BonusApplication: &plans, PermissionOnly: true, BUID: id()},
		{Kind: "object", Action: "bonus.read", EnterpriseID: g.sourceEnterprise, Requirements: []access.Intent{{Action: action, EnterpriseID: g.sourceEnterprise, ItemID: "draft"}}},
	} {
		if d, err := g.Decide(t.Context(), in); err != nil || d.Allowed {
			t.Fatal(in, d, err)
		}
	}
	for _, i := range []int{0, 1} {
		old := g.grants[i]
		g.grants[i].ScopeID = id()
		check(plans, false)
		g.grants[i] = old
		g.grants[i].ScopeKind = "bu"
		check(plans, false)
		g.grants[i] = old
		g.grants[i].ReadFields = nil
		check(plans, false)
		g.grants[i] = old
		g.grants[i].WriteFields = []string{"amount"}
		check(plans, false)
		g.grants[i] = old
	}
}

func TestBonusApplicationWindows(t *testing.T) {
	const read, accept = access.BonusApplicationRead, access.BonusApplicationAccept
	now := time.Date(2027, 4, 1, 10, 0, 0, 0, foundation.Shanghai)
	end := now.Add(time.Hour)
	// Lose each duty or one side of each original's required read intersection.
	base, _ := bonusApplicationFixture(read, accept, "bonus.grant")
	for index, grant := range base.grants {
		for _, replacement := range []string{"none", "other", "same", "partial"} {
			t.Run(grant.Action+"/"+grant.ReadFields[0]+"/"+replacement, func(t *testing.T) {
				g, plans := bonusApplicationFixture(read, accept, "bonus.grant")
				g.now = now
				for i, v := range g.grants {
					w := timedGrant{permission: v, from: now}
					if i == index {
						w.until = end
					}
					g.windows = append(g.windows, w)
				}
				if replacement != "none" {
					other := g.grants[index]
					other.ID = foundation.NewID()
					switch replacement {
					case "other":
						other.ScopeID = foundation.NewID()
					case "partial":
						other.ReadFields = []string{"name"}
					}
					g.windows = append(g.windows, timedGrant{permission: other})
				}
				g.selectAt(now)
				if ok, err := access.BonusApplicationAccess(t.Context(), g, accept, plans); err != nil || !ok {
					t.Fatal("initial", err)
				}
				if err := g.validateUseAt(end.Add(-time.Nanosecond)); err != nil {
					t.Fatal(err)
				}
				want := replacement == "same"
				if err := g.validateUseAt(end); (err == nil) != want {
					t.Fatalf("end: %v, want allowed %v", err, want)
				}
				g.now = end
				if ok, err := access.BonusApplicationAccess(t.Context(), g, accept, plans); err != nil || ok != want {
					t.Fatal("resubmit", ok, err)
				}
				if grant.Action == accept || grant.Action == "bonus.grant" {
					if ok, err := access.BonusApplicationAccess(t.Context(), g, read, plans); err != nil || !ok {
						t.Fatal("original read", ok, err)
					}
				}
			})
		}
	}
}

func TestBonusApplicationRoleAndMandate(t *testing.T) {
	id := foundation.NewID
	scope := access.Definition{Kind: "scope", ID: id(), TargetKind: "enterprise", TargetID: id()}
	role := access.Definition{Kind: "role", ID: id(), DefinitionID: id(), Scope: scope.ID, EffectiveOn: "1900-01-01", Actions: []string{access.BonusApplicationDraft}}
	m := manager{root: true, today: "2026-12-16", schedules: map[string][]access.Definition{role.DefinitionID: {role}}, published: map[definitionKey]bool{}, versions: map[definitionKey]access.Definition{}}
	for _, d := range []access.Definition{role, scope} {
		key := definitionKey{d.Kind, d.ID}
		m.published[key] = true
		m.versions[key] = d
	}
	if _, err := m.issueRole("assign", "", role.DefinitionID, "", "", ""); err == nil {
		t.Fatal("unpinned role")
	}
	if _, err := m.issueRole("assign", "", role.DefinitionID, "", "", role.ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"bonus.grant", "bonus.read", access.BonusApplicationAccept} {
		next := role
		next.Actions = []string{action}
		next.EffectiveOn = "2028-01-01"
		for _, op := range []string{"role.add", "role.correct"} {
			_, err := m.saveRoleRecord(access.ManagementCommand{Operation: op}, next)
			if f, ok := err.(*foundation.Fault); !ok || f.Code != "ACCESS_INPUT" || !strings.Contains(f.Message, "另建角色") {
				t.Fatal(action, err)
			}
		}
		if sameSourceDuty(scope, scope, next.Actions, role.Actions) {
			t.Fatal("converted legacy role", action)
		}
	}
	m.root = false
	cap := app.ManagementCeiling{ManagementLimit: access.ManagementLimit{Owner: id(), Rights: []string{"assign"}}, TargetKind: "enterprise", TargetID: scope.TargetID, Actions: role.Actions, Read: []string{"amount"}}
	terms := app.PermissionTerms{Owner: cap.Owner, TargetKind: cap.TargetKind, TargetID: cap.TargetID, Actions: role.Actions, Read: cap.Read, Purpose: "bonus", Source: "duty"}
	other, partial := cap, cap
	other.Owner = id()
	partial.Read = nil
	m.caps = []app.ManagementCeiling{other, partial}
	if m.allowedTerm("assign", terms) {
		t.Fatal("joined mandate ceilings")
	}
	m.caps = append(m.caps, cap)
	if !m.allowedTerm("assign", terms) || m.allowedTerm("delegate", terms) {
		t.Fatal("wrong management right")
	}
}

// Each request starts from the grants still effective for that operator.
// Removing one assignment must neither remove another nor transfer its rights.
func TestBonusApplicationSeparateAssignments(t *testing.T) {
	const draft, read = access.BonusApplicationDraft, access.BonusApplicationRead
	g, plans := bonusApplicationFixture(read, draft)
	duty := g.grants[2]
	proxy := duty
	proxy.ID = foundation.NewID()
	g.grants = append(g.grants, proxy)
	check := func(action string, want bool) {
		t.Helper()
		ok, err := access.BonusApplicationAccess(t.Context(), g, action, plans)
		if err != nil || ok != want {
			t.Fatalf("%s got %v %v want %v", action, ok, err, want)
		}
	}
	check(draft, true)
	for _, id := range []string{duty.ID, proxy.ID} {
		g.grants = slices.DeleteFunc(g.grants, func(v access.Grant) bool { return v.ID == id })
		check(draft, id == duty.ID)
		check(read, true)
	}
}

func TestBonusApplicationPlanProjectionAtExpiry(t *testing.T) {
	now := time.Date(2027, 4, 1, 10, 0, 0, 0, foundation.Shanghai)
	end := now.Add(time.Hour)
	for _, field := range []string{"name", "percentage", "scope"} {
		t.Run(field, func(t *testing.T) {
			g, plans := bonusApplicationFixture(access.BonusApplicationRead)
			g.now = now
			// The current read comes from an enterprise grant, history from
			// this plan. An unrelated projection may have its own deadline.
			for _, v := range g.grants {
				if v.Action == "compplan.read" {
					v.ScopeKind = "enterprise"
					v.ScopeID = g.sourceEnterprise
				}
				w := timedGrant{permission: v}
				if v.Action == "compplan.history.read" && slices.Contains(v.ReadFields, field) {
					w.until = end
				}
				g.windows = append(g.windows, w)
			}
			for _, a := range []string{"compplan.read", "compplan.history.read"} {
				g.windows = append(g.windows, timedGrant{permission: access.Grant{ID: foundation.NewID(), ScopeKind: "compplan", ScopeID: plans.Target.ObjectID,
					Action: a, ReadFields: []string{"name"}}, until: end})
			}
			g.selectAt(now)
			if ok, err := access.BonusApplicationAccess(t.Context(), g, access.BonusApplicationRead, plans); err != nil || !ok {
				t.Fatal(ok, err)
			}
			if err := g.validateUseAt(end); (err == nil) != (field == "name") {
				t.Fatalf("expired %s: %v", field, err)
			}
		})
	}
}
