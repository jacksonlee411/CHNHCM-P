package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"testing"
	"time"
)

func TestFirstBusinessPolicy(t *testing.T) {
	instance := foundation.NewID()
	policy := access.PersonPolicyCommand{InstanceID: instance, RequestID: foundation.NewID(), Operation: "set", Registration: true, HireCheck: true, ValidUntil: time.Now().Truncate(time.Second).Add(time.Hour), OrdinaryDays: 30, EvidenceDays: 60, MaterialDays: 10, MaterialEvidenceDays: 20, ContactDays: 15, ContactEvidenceDays: 45}
	if !validPersonnelPolicy(instance, policy) {
		t.Fatal("full declaration rejected")
	}
	limit := policy
	limit.ValidUntil = time.Date(9999, 11, 2, 0, 0, 0, 0, foundation.Shanghai)
	if !validPersonnelPolicy(instance, limit) {
		t.Fatal("December 31 cutoff rejected")
	}
	limit.ValidUntil = limit.ValidUntil.Add(time.Microsecond)
	if validPersonnelPolicy(instance, limit) {
		t.Fatal("unrepresentable cutoff accepted")
	}
	for _, edit := range []func(*access.PersonPolicyCommand){
		func(c *access.PersonPolicyCommand) { c.Operation = "stop"; c.Expected = foundation.NewID() },
		func(c *access.PersonPolicyCommand) { c.EvidenceDays = 213503982 },
		func(c *access.PersonPolicyCommand) { c.MaterialEvidenceDays = 213503982 },
		func(c *access.PersonPolicyCommand) { c.ContactEvidenceDays = 213503982 },
		func(c *access.PersonPolicyCommand) { c.Registration = false }, func(c *access.PersonPolicyCommand) { c.HireCheck = false },
		func(c *access.PersonPolicyCommand) { c.ValidUntil = time.Time{} }, func(c *access.PersonPolicyCommand) { c.InstanceID = foundation.NewID() },
		func(c *access.PersonPolicyCommand) { c.OrdinaryDays = 0 }, func(c *access.PersonPolicyCommand) { c.MaterialDays = 0 }, func(c *access.PersonPolicyCommand) { c.ContactDays = 0 },
		func(c *access.PersonPolicyCommand) { c.EvidenceDays = 29 }, func(c *access.PersonPolicyCommand) { c.MaterialEvidenceDays = 9 }, func(c *access.PersonPolicyCommand) { c.ContactEvidenceDays = 14 },
	} {
		bad := policy
		edit(&bad)
		if validPersonnelPolicy(instance, bad) {
			t.Fatal("bad policy accepted")
		}
	}
}
func TestFirstBusinessCompositeScope(t *testing.T) {
	target := hireTarget{"p", "e", "d"}
	for _, test := range []struct {
		want               hireTarget
		candidate, allowed bool
	}{
		{target, false, true}, {hireTarget{}, false, false}, {hireTarget{}, true, true},
		{hireTarget{"p", "", ""}, true, true}, {hireTarget{"p", "", ""}, false, false},
		{hireTarget{"p2", "e", "d"}, true, false}, {hireTarget{"p", "e2", "d"}, false, false}, {hireTarget{"p", "e", "d2"}, false, false},
	} {
		if target.matches(test.want, test.candidate) != test.allowed {
			t.Errorf("%+v", test)
		}
	}
}

func TestIdentityOverlappingWindows(t *testing.T) {
	now := time.Now()
	end := now.Add(3 * time.Second)
	person := foundation.NewID()
	window := func(from, until time.Time, fields ...string) timedGrant {
		return timedGrant{permission: access.Grant{Action: access.CheckHireIdentity, ScopeKind: "person", ScopeID: person, ReadFields: fields}, from: from, until: until}
	}
	for _, complete := range []bool{true, false} {
		second := []string{"name"}
		if complete {
			second = append(second, "document")
		}
		g := guard{special: []timedGrant{window(now, end, "name", "document"), window(end.Add(-time.Second), time.Time{}, second...), window(end.Add(-time.Second), time.Time{}, "document")}}
		auth := access.PersonAccess{At: now.Add(-time.Microsecond)}
		if e := g.personnelTerms(t.Context(), &auth); e != nil {
			t.Fatal(e)
		}
		check := func() bool { return auth.Allows(access.CheckHireIdentity, person, "name", "document") }
		if check() {
			t.Fatal("premature grant")
		}
		auth.At = now
		if !check() || len(g.queryChecks) != 1 {
			t.Fatal("missing original grant")
		}
		auth.At = end
		if check() != complete || g.queryChecks[0](end) != complete {
			t.Fatalf("incorrect overlap for complete=%v", complete)
		}
	}
}
