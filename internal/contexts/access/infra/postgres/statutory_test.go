package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"strings"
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

func TestRegularGrantsDoNotAliasGuard(t *testing.T) {
	id := foundation.NewID
	g := guard{sourceEnterprise: id(), p: access.Principal{InstanceID: id()}}
	f := access.StatutoryFact{InstanceID: g.p.InstanceID, EnterpriseID: g.sourceEnterprise, PersonID: id(), ScopeKind: "tax_withholding", ScopeID: id(), BusinessAt: "2025-07-01", Period: foundation.Period{From: "2025-07-01"}, SourceVersion: id()}
	group := access.PayrollAttribution{Payer: id(), Definition: id(), Group: id()}
	grants := []access.Grant{
		{ID: id(), ScopeID: id(), StatutoryTargetID: f.ScopeID, StatutoryPersonID: f.PersonID, ScopeKind: f.ScopeKind, Action: "tax.correct", WriteFields: []string{"taxBasis"}},
		{ID: id(), ScopeKind: "payroll_attribution", ScopeID: g.p.InstanceID, Action: "payroll.reverse", ReadFields: []string{"amount"}, Attribution: &access.PayrollScope{Payer: access.ScopeValue{ID: group.Payer}, Definition: access.ScopeValue{ID: group.Definition}, Groups: []access.ScopeValue{{ID: group.Group, Ancestors: []string{"root"}}}}},
		{ID: id(), HRService: &access.HRServiceSelection{Subarea: &access.HRServiceUnit{Name: "原名"}}},
	}
	g.grants = grants
	projection := g.Grants()
	projection[0].WriteFields[0] = "taxOpening"
	group.Group = id()
	projection[1].Attribution.Groups[0].ID = group.Group
	projection[1].Attribution.Groups[0].Ancestors[0] = "changed"
	projection[2].HRService.Subarea.Name = "改名"
	d, e := access.StatutoryAccess(t.Context(), &g, "tax.correct", f, []string{"taxOpening"})
	if e != nil || d.Allowed {
		t.Fatal("returned write fields changed guard", e)
	}
	d, e = g.Decide(t.Context(), access.Intent{Kind: "payroll-target", Action: "payroll.reverse", EnterpriseID: g.sourceEnterprise, Attribution: &group})
	if e != nil || d.Allowed {
		t.Fatal("returned group changed guard", e)
	}
	if grants[1].Attribution.Groups[0].Ancestors[0] != "root" || grants[2].HRService.Subarea.Name != "原名" {
		t.Fatal("nested grant data shared")
	}
}

func TestStatutoryRoleIdentityAcrossIdlePeriods(t *testing.T) {
	id := foundation.NewID
	person, target, role := id(), id(), id()
	makeScope := func(kind, subject string) access.Definition {
		return access.Definition{Kind: "scope", ID: id(), TargetKind: kind, TargetID: target, StatutoryPersonID: access.OptionalText(subject)}
	}
	specific := makeScope("tax_withholding", person)
	enterprise := makeScope("enterprise", "")
	for _, tc := range []struct {
		a, b          access.Definition
		before, after string
	}{
		{specific, makeScope("tax_withholding_all", ""), "tax.read", "tax.read"},
		{specific, makeScope("tax_withholding", id()), "tax.read", "tax.read"},
		{specific, enterprise, "tax.read", "tax.assess"},
		{enterprise, specific, "tax.assess", "tax.read"},
		{specific, specific, "tax.read", "tax.evaluate"},
	} {
		old := access.Definition{Kind: "role", ID: id(), DefinitionID: role, Scope: tc.a.ID, EffectiveOn: "1900-01-01", Actions: []string{tc.before}}
		m := manager{root: true, today: "2026-12-15", schedules: map[string][]access.Definition{role: {old}}, published: map[definitionKey]bool{}, versions: map[definitionKey]access.Definition{}}
		for _, d := range []access.Definition{tc.a, tc.b, old} {
			key := definitionKey{d.Kind, d.ID}
			m.versions[key] = d
			m.published[key] = true
		}
		next := old
		next.Scope = tc.b.ID
		next.Actions = []string{tc.after}
		next.EffectiveOn = "2099-01-01"
		for _, op := range []string{"role.add", "role.correct"} {
			_, e := m.saveRoleRecord(access.ManagementCommand{Operation: op}, next)
			if fault, ok := e.(*foundation.Fault); !ok || fault.Code != "ACCESS_INPUT" || !strings.Contains(fault.Message, "另建角色") {
				t.Fatalf("idle role repurposed: %s %+v %v", op, tc, e)
			}
		}
	}
}

func TestStatutoryNamesByOriginalDay(t *testing.T) {
	id := foundation.NewID
	person, target := id(), id()
	m := manager{root: true, showStatutoryLabels: true, store: &Store{}, versions: map[definitionKey]access.Definition{}}
	m.store.StatutoryTargets = func(_ context.Context, kind string, ids []string, p foundation.Period) ([]access.Target, error) {
		if p.From == "2025-07-01" {
			return nil, nil
		}
		return []access.Target{{Kind: kind, ID: target, Name: "原名" + p.From}}, nil
	}
	scopes := []access.Definition{}
	for _, day := range []access.OptionalText{"2025-06-01", "2025-07-01", "2025-08-01"} {
		d := access.Definition{Kind: "scope", ID: id(), TargetKind: "tax_withholding", TargetID: target, StatutoryAt: day, StatutoryPersonID: access.OptionalText(person)}
		m.versions[definitionKey{"scope", d.ID}] = d
		scopes = append(scopes, d)
	}
	rows, e := m.statutoryLabels()
	if e != nil {
		t.Fatal(e)
	}
	m.targets = append([]access.Target{{Kind: "person", ID: person, Name: "甲"}, {Kind: "employer", ID: target, Name: "其他用途"}}, rows...)
	for i, d := range scopes {
		got := m.scopeLabel(d)
		if i == 1 {
			if got != "原税费范围当前不可用" {
				t.Fatal(got)
			}
			continue
		}
		if !strings.Contains(got, "原名"+string(d.StatutoryAt)) || !strings.Contains(got, "指定人员 · 甲") || strings.Contains(got, target) {
			t.Fatal(got)
		}
	}
}

func TestStatutoryHandover327(t *testing.T) {
	id := foundation.NewID
	start := time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)
	stop := start.Add(time.Hour)
	target, person, other := id(), id(), id()
	tax := access.Grant{ID: id(), ScopeID: id(), ScopeKind: "tax_withholding", StatutoryTargetID: target, StatutoryPersonID: person, Action: "tax.read", ReadFields: []string{"taxBasis"}}
	all := tax
	all.ScopeKind, all.StatutoryPersonID = "tax_withholding_all", ""
	social := tax
	social.Action, social.ScopeKind, social.ReadFields = "contribution.read", "contribution_account", []string{"contributionBasis", "contributionEmployerAmount"}
	own := social
	own.ReadFields = []string{"contributionBasis"}
	setup := tax
	setup.StatutoryPersonID, setup.ScopeKind, setup.Action, setup.ReadFields = "", "tax_principal", "tax.setup.read", []string{"taxSetup"}
	correction := tax
	correction.Action, correction.ReadFields, correction.WriteFields = "tax.correct", nil, []string{"taxOpening", "taxBasis"}
	one, two := correction, correction
	one.WriteFields, two.WriteFields = correction.WriteFields[:1], correction.WriteFields[1:]
	fresh := func(v access.Grant) access.Grant { v.ID, v.ScopeID = id(), id(); return v }
	run := func(name string, from access.Grant, want bool, gap time.Duration, after ...access.Grant) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			g := &guard{now: start}
			g.windows = []timedGrant{{from, start, stop}}
			for _, v := range after {
				g.windows = append(g.windows, timedGrant{v, stop.Add(gap), time.Time{}})
			}
			g.selectAt(start)
			old := g.Grants()
			if len(old) != 1 || old[0].ScopeID != from.ScopeID {
				t.Fatal("原清单不符")
			}
			e := g.validateUseAt(stop.Add(time.Minute))
			if (e == nil) != want || !want && g.UseError() == nil {
				t.Fatalf("接替结果 %v，预期 %v", e, want)
			}
			if old[0].StatutoryPersonID != from.StatutoryPersonID || old[0].ScopeID != from.ScopeID {
				t.Fatal("改变原授予")
			}
		})
	}
	run("同人同一范围", tax, true, 0, fresh(tax))
	run("新授全员", tax, true, 0, fresh(all))
	run("全员对全员", all, true, 0, fresh(all))
	run("参缴同一账户", social, true, 0, fresh(social))
	run("含单位额", own, true, 0, fresh(social))
	run("缺单位额", social, false, 0, fresh(own))
	run("同一主体", setup, true, 0, fresh(setup))
	run("完整写权", correction, true, 0, fresh(correction))
	run("拆开写权", correction, false, 0, fresh(one), fresh(two))
	wrong := tax
	wrong.StatutoryPersonID = other
	run("两人不能接全员", all, false, 0, fresh(tax), fresh(wrong))
	run("同版错人", tax, false, 0, wrong)
	wrong = tax
	wrong.StatutoryTargetID = id()
	run("同版错账户", tax, false, 0, wrong)
	run("同号异类", tax, false, 0, social)
	run("一秒缺权", tax, false, time.Second, fresh(tax))
	for _, v := range []access.Grant{tax, all, setup} {
		bad := v
		if v.StatutoryPersonID == "" {
			bad.StatutoryPersonID = person
		} else {
			bad.StatutoryPersonID = ""
		}
		run(v.ScopeKind+"人员不符", v, false, 0, bad)
		run(v.ScopeKind+"首份不符", bad, false, 0, v)
		bad = v
		bad.ScopeID = ""
		run(v.ScopeKind+"缺定义号", bad, false, 0, bad)
	}
	g := guard{now: start, windows: []timedGrant{{tax, start, stop}, {fresh(all), stop, stop.Add(time.Second)}, {fresh(tax), stop.Add(time.Second), time.Time{}}}}
	g.selectAt(start)
	g.Grants()
	if e := g.validateUseAt(stop.Add(time.Minute)); e != nil {
		t.Fatal("两次接替原甲", e)
	}
}
