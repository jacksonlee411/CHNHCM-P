package postgres

import (
	"errors"
	"slices"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBonusApplicationBothAdoptions(t *testing.T) {
	const read, accept = access.BonusApplicationRead, access.BonusApplicationAccept
	g, plans := bonusApplicationFixture(read, accept, "bonus.grant")
	plans.Target = plans.Qualification
	check := func(action string, pair access.BonusApplicationPlans, want bool) {
		t.Helper()
		if ok, err := access.BonusApplicationAccess(t.Context(), g, action, pair); err != nil || ok != want {
			t.Fatalf("%s: got %v, %v, want %v for %+v", action, ok, err, want, pair)
		}
	}
	check(accept, plans, true)
	check(accept, access.BonusApplicationPlans{Qualification: plans.Qualification}, false)
	check(accept, access.BonusApplicationPlans{Target: plans.Target}, false)

	// New request after losing accept. M09 checks who owns the receipt.
	g = &guard{p: g.p, sourceEnterprise: g.sourceEnterprise, grants: slices.DeleteFunc(slices.Clone(g.grants), func(v access.Grant) bool {
		return v.Action == accept
	})}
	check(read, plans, true)
	check(accept, plans, false)
}

func TestBonusApplicationAdditionalPlanRead(t *testing.T) {
	now := time.Date(2027, 4, 1, 10, 0, 0, 0, foundation.Shanghai)
	end := now.Add(time.Hour)
	for _, expired := range []string{"compplan.read", "compplan.history.read"} {
		for _, tc := range []struct {
			name                  string
			qualification, target bool
			replacement           string
			allowed               bool
		}{
			{"permission only", false, false, "", true},
			{"qualification", true, false, "", false},
			{"target", false, true, "", false},
			{"both", true, true, "", false},
			{"other plan", true, true, "other", false},
			{"same plan", true, true, "same", true},
		} {
			t.Run(expired+"/"+tc.name, func(t *testing.T) {
				g, plans := bonusProjectionFixture(t, now, end, expired, "name", tc.replacement, false)
				read := func(fact access.PaySourceFact) {
					t.Helper()
					d, err := access.PaySourceRead(t.Context(), g, fact, true)
					if err != nil || !d.Allowed || !slices.Contains(d.ReadFields, "name") {
						t.Fatal("expected historical name", d, err)
					}
				}
				if tc.qualification {
					read(plans.Qualification)
				}
				if tc.target {
					read(plans.Target)
				}
				checkBonusProjectionExpiry(t, g, end, tc.allowed)
			})
		}
	}
}

// The current projection includes code and name. The historical projection
// only includes name in addition to the four permanent application fields.
func TestBonusApplicationCurrentAndHistoricalReads(t *testing.T) {
	const current, history = "compplan.read", "compplan.history.read"
	now := time.Date(2027, 4, 1, 10, 0, 0, 0, foundation.Shanghai)
	end := now.Add(time.Hour)
	for _, tc := range []struct {
		name, expired, field     string
		readCurrent, readHistory bool
		replacement              string
		allowed                  bool
	}{
		{"permission only", current, "name", false, false, "", true},
		{"current name", current, "name", true, false, "", false},
		{"current code", current, "code", true, false, "", false},
		{"same plan", current, "name", true, false, "same", true},
		{"another plan", current, "name", true, false, "other", false},
		{"history does not use current code", current, "code", false, true, "", true},
		{"retain first read", current, "code", true, true, "", false},
		{"current does not use historical name", history, "name", true, false, "", true},
		{"retain last read", history, "name", true, true, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, plans := bonusProjectionFixture(t, now, end, tc.expired, tc.field, tc.replacement, true)
			read := func(fact access.PaySourceFact, historical bool) {
				t.Helper()
				d, err := access.PaySourceRead(t.Context(), g, fact, historical)
				if err != nil || !d.Allowed || !slices.Contains(d.ReadFields, "name") || slices.Contains(d.ReadFields, "code") == historical {
					t.Fatal("unexpected plan projection", historical, d, err)
				}
			}
			if tc.readCurrent {
				live := plans.Target
				live.BusinessAt = "2027-04-01"
				live.RecordID, live.Revision, live.SourceVersion = foundation.NewID(), foundation.NewID(), foundation.NewID()
				read(live, false)
			}
			if tc.readHistory {
				read(plans.Qualification, true)
			}
			checkBonusProjectionExpiry(t, g, end, tc.allowed)
		})
	}
}

func bonusProjectionFixture(t *testing.T, now, end time.Time, expired, expiringField, replacement string, includeCode bool) (*guard, access.BonusApplicationPlans) {
	t.Helper()
	g, plans := bonusApplicationFixture(access.BonusApplicationRead)
	g.now = now
	for _, v := range g.grants {
		g.windows = append(g.windows, timedGrant{permission: v})
	}
	add := func(action, field string) {
		v := access.Grant{ID: foundation.NewID(), ScopeKind: "compplan", ScopeID: plans.Target.ObjectID, Action: action, ReadFields: []string{field}}
		w := timedGrant{permission: v}
		if action == expired && field == expiringField {
			w.until = end
			if replacement != "" {
				v.ID = foundation.NewID()
				if replacement == "other" {
					v.ScopeID = foundation.NewID()
				}
				g.windows = append(g.windows, timedGrant{permission: v, from: end})
			}
		}
		g.windows = append(g.windows, w)
	}
	if includeCode {
		add("compplan.read", "code")
	}
	add("compplan.read", "name")
	add("compplan.history.read", "name")
	g.selectAt(now)
	if ok, err := access.BonusApplicationAccess(t.Context(), g, access.BonusApplicationRead, plans); err != nil || !ok {
		t.Fatal("application", ok, err)
	}
	return g, plans
}

func checkBonusProjectionExpiry(t *testing.T, g *guard, end time.Time, allowed bool) {
	t.Helper()
	if err := g.validateUseAt(end.Add(-time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	err := g.validateUseAt(end)
	if allowed {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	var fault *foundation.Fault
	if !errors.As(err, &fault) || fault.Status != 403 || fault.Code != "ACCESS_DENIED" {
		t.Fatalf("expected projection denial, got %v", err)
	}
}
