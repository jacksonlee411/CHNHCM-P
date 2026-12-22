package postgres

import (
	"context"
	"errors"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type settlementGuard struct {
	a.Guard
	action     string
	enterprise bool
	fields     []string
	groups     map[a.PayrollAttribution]bool
}

func (g settlementGuard) Decide(_ context.Context, in a.Intent) (a.Decision, error) {
	if in.Kind != "payroll-target" || in.Action != g.action || in.EnterpriseID != "enterprise" {
		return a.Decision{}, nil
	}
	ok := g.enterprise && in.Attribution == nil && in.PayrollAssignment == ""
	if in.Attribution != nil && in.PayrollAssignment != "" {
		ok = g.groups[*in.Attribution]
	}
	return a.Decision{Allowed: ok, ReadFields: g.fields}, nil
}

func TestSettlementScopeRequiresEveryOriginalAndAmount(t *testing.T) {
	aGroup := a.PayrollAttribution{Payer: "payer", Definition: "monthly", Group: "a"}
	bGroup := a.PayrollAttribution{Payer: "payer", Definition: "monthly", Group: "b"}
	month := monthPeriod("2027-04")
	part := func(g a.PayrollAttribution) p.AttributionSegment {
		return p.AttributionSegment{Period: month, Payer: g.Payer, Definition: g.Definition, Group: g.Group,
			Membership: "membership", GroupRevision: "group revision", DefinitionRevision: "definition revision", Percent: "100"}
	}
	primary := p.Trial{Assignment: "main", TrialRef: p.TrialRef{Month: "2027-04"}, Attributions: []p.AttributionSegment{part(aGroup)}}
	side := p.Trial{Assignment: "side", TrialRef: primary.TrialRef, Attributions: []p.AttributionSegment{part(bGroup)}}
	mixed := primary
	mixed.Attributions = []p.AttributionSegment{part(aGroup), part(bGroup)}
	mixed.Attributions[0].Percent, mixed.Attributions[1].Percent = "60", "40"
	incomplete := primary
	incomplete.Attributions = []p.AttributionSegment{part(aGroup)}
	incomplete.Attributions[0].From = "2027-04-16"
	legacyBonus := primary
	legacyBonus.Lines = []p.Line{{Period: f.Period{From: "2027-04-01", Until: "2027-04-02"}, Bonus: &p.BonusBasis{ID: "grant"}, Member: &p.MemberBasis{
		Membership: "bonus membership", Percent: "100", Group: p.Group{Revision: "group revision", GroupInput: p.GroupInput{Employer: bGroup.Payer, Definition: bGroup.Definition, ID: bGroup.Group}},
		Processing: &p.Definition{Revision: "definition revision"}}}}
	unproved := p.Trial{Assignment: "main", TrialRef: p.TrialRef{Month: "2027-04"}}
	s := new(Store)
	for _, action := range []string{"seal", "publish"} {
		g := settlementGuard{action: "payroll." + action, fields: []string{"amount"}, groups: map[a.PayrollAttribution]bool{aGroup: true}}
		check := func(allowed bool, trials ...p.Trial) {
			t.Helper()
			err := s.requireSettlementScope(t.Context(), &unit{guard: g, enterprise: "enterprise"}, action, p.Settlement{Trials: trials})
			if (err == nil) != allowed {
				t.Fatalf("%s %v: %v", action, trials, err)
			}
			var fault *f.Fault
			if err != nil && (!errors.As(err, &fault) || fault.Status != 403) {
				t.Fatalf("按组动作拒绝应 403, %v", err)
			}
		}
		check(true, primary)
		check(false)
		check(false, unproved)
		check(false, incomplete)
		for _, target := range [][]p.Trial{{primary, side}, {mixed}, {legacyBonus}} {
			check(false, target...)
		}
		g.groups[a.PayrollAttribution{Payer: "another", Definition: bGroup.Definition, Group: bGroup.Group}] = true
		g.groups[a.PayrollAttribution{Payer: bGroup.Payer, Definition: "other", Group: bGroup.Group}] = true
		check(false, mixed)
		g.groups[bGroup] = true
		for _, target := range [][]p.Trial{{primary, side}, {mixed}, {legacyBonus}} {
			check(true, target...)
		}
		g.fields = nil
		check(false, primary)
		g.enterprise = true
		check(false, unproved)
		g.fields = []string{"amount"}
		check(true, unproved)
		g.action = "payroll.read"
		check(false, primary)
	}
}

func TestSettlementCapabilitiesRequireLocalDecision(t *testing.T) {
	for _, local := range []error{forbidden(), missing(), conflict("changed"), invalid("invalid")} {
		if ok, err := settlementActionAvailable(local); ok || err != nil {
			t.Fatal(local)
		}
		var fault *f.Fault
		if !errors.As(local, &fault) {
			t.Fatal(local)
		}
		for _, err := range []error{fault, errors.Join(local, fault), errors.Join(fault, local)} {
			if ok, e := settlementActionAvailable(err); ok || e != err || IsResultHidden(err) {
				t.Fatal("suppressed dependency", err)
			}
		}
	}
}
