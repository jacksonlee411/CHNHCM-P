package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"testing"
	"time"
)

func TestRegularExpiryAndGroup(t *testing.T) {
	id := foundation.NewID
	now := time.Now()
	g := guard{sourceEnterprise: id(), p: access.Principal{InstanceID: id()}}
	payer, def, group := id(), id(), id()
	p := access.Grant{ID: id(), ScopeKind: "payroll_attribution", ScopeID: g.p.InstanceID, Action: "payroll.reverse", ReadFields: []string{"amount"}, Attribution: &access.PayrollScope{Payer: access.ScopeValue{ID: payer}, Definition: access.ScopeValue{ID: def}, Groups: []access.ScopeValue{{ID: group}}}}
	second := p
	second.Attribution = &access.PayrollScope{Payer: p.Attribution.Payer, Definition: p.Attribution.Definition, Groups: []access.ScopeValue{{ID: id()}}}
	g.windows = []timedGrant{{p, now, now.Add(time.Minute)}, {second, now, time.Time{}}}
	g.selectAt(now)
	in := access.Intent{Kind: "payroll-target", Action: p.Action, EnterpriseID: g.sourceEnterprise, Attribution: &access.PayrollAttribution{Payer: payer, Definition: def, Group: group}}
	d, e := g.Decide(t.Context(), in)
	if e != nil || !d.Allowed {
		t.Fatal("actual group denied", e)
	}
	in.Attribution.Group = id()
	if g.evaluate(in).Allowed {
		t.Fatal("another group")
	}
	in.Attribution.Group = second.Attribution.Groups[0].ID
	g.selectAt(now.Add(time.Minute))
	g.changedWindow = true
	if g.ValidateUse() == nil {
		t.Fatal("expiry evaded by mutating input")
	}
}

func TestStatutorySnapshot(t *testing.T) {
	id := foundation.NewID
	now := time.Now()
	g := guard{sourceEnterprise: id(), p: access.Principal{InstanceID: id()}}
	f := access.StatutoryFact{InstanceID: g.p.InstanceID, EnterpriseID: g.sourceEnterprise, PersonID: id(), ScopeKind: "tax_withholding", ScopeID: id(), BusinessAt: "2025-07-01", Period: foundation.Period{From: "2025-07-01"}, SourceVersion: id()}
	p := access.Grant{ID: id(), ScopeID: id(), StatutoryTargetID: f.ScopeID, StatutoryPersonID: f.PersonID, ScopeKind: f.ScopeKind, Action: "tax.correct", WriteFields: []string{"taxBasis"}}
	second := p
	second.WriteFields = []string{"taxOpening"}
	second.StatutoryPersonID = id()
	g.windows = []timedGrant{{p, now, now.Add(time.Minute)}, {second, now, time.Time{}}}
	g.selectAt(now)
	fields := []string{"taxBasis"}
	d, e := g.Decide(t.Context(), access.Intent{Kind: "statutory", Action: p.Action, EnterpriseID: g.sourceEnterprise, Statutory: &f, Fields: fields})
	if e != nil || !d.Allowed {
		t.Fatal("complete action denied", e)
	}
	f.PersonID = second.StatutoryPersonID
	fields[0] = "taxOpening"
	d.WriteFields[0] = "taxOpening"
	g.selectAt(now.Add(time.Minute))
	g.changedWindow = true
	if g.ValidateUse() == nil {
		t.Fatal("expired decision reused a new fact")
	}
}
