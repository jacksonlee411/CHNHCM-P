package postgres

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestRetainedReadContinuity(t *testing.T) {
	start := time.Now().Add(time.Minute)
	cut, end := start.Add(time.Second), start.Add(4*time.Second)
	ent, bu := foundation.NewID(), foundation.NewID()
	read := access.Grant{Action: "bu.read", ScopeKind: "bu", ScopeID: bu, ReadFields: []string{"code", "name"}}
	parent := read
	parent.ScopeKind, parent.ScopeID = "enterprise", ent
	in := access.ReadIntent{Action: read.Action, Kind: "object", EnterpriseID: ent, BUID: bu}
	for _, tc := range []struct {
		name      string
		successor access.Grant
		delay     time.Duration
		ok        bool
	}{
		{"gap", read, time.Second, false},
		{"endpoint", read, time.Microsecond, false},
		{"same instant", read, 0, true},
		{"independent", parent, -time.Second, true},
		{"broader successor", parent, 0, true},
	} {
		for _, kind := range []string{"single", "batch", "projection", "selection"} {
			// A BU selection rejects newly eligible rows outside the original snapshot.
			if kind == "selection" && tc.name == "broader successor" {
				continue
			}
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				g := &guard{now: start, windows: []timedGrant{{permission: read, until: cut}, {permission: tc.successor, from: cut.Add(tc.delay)}}}
				g.selectAt(start)
				switch kind {
				case "single":
					d, err := g.Decide(t.Context(), in.Intent())
					if err != nil || !d.Allowed {
						t.Fatal("initial", err)
					}
				case "batch":
					d, err := g.DecideReads(t.Context(), []access.ReadIntent{in})
					if err != nil || !d.Values[d.Index[0]].Allowed {
						t.Fatal("initial", err)
					}
				case "projection":
					p, err := g.PlanReads(t.Context(), ent, start, access.BURead)
					if err != nil || !p.Allowed.Contains(bu, "") {
						t.Fatal("initial", err)
					}
				case "selection":
					p, err := g.PlanBUQuery(t.Context(), ent, start, func(p access.ReadPlan) bool { return p.Fields["name"].Contains(bu, "") })
					if err != nil || !p.Allowed.Contains(bu, "") {
						t.Fatal("initial", err)
					}
				}
				outer := &guard{dependents: []*guard{g}}
				if err := outer.validateUseAt(start); err != nil {
					t.Fatal(err)
				}
				if err := outer.projectionCopy().validateUseAt(end); (err == nil) != tc.ok {
					t.Fatal("授权收答期间连续性", err)
				}
				if !outer.lastObserved.Equal(start) || !g.lastObserved.Equal(start) || !g.boundary.Equal(cut) || g.useFailure != nil || !g.scheduledActions[read.Action] {
					t.Fatal("预估收答上界改变实际钟或覆盖授权")
				}
				if err := outer.projectionCopy().validateUseAt(start.Add(time.Microsecond)); err != nil {
					t.Fatal("上界掩盖后续实际钟", err)
				}
				if err := outer.projectionCopy().validateUseAt(start.Add(-time.Microsecond)); err == nil {
					t.Fatal("未拒绝实际时钟倒退")
				}
				if err := outer.validateUseAt(end); (err == nil) != tc.ok {
					t.Fatalf("continuous=%t, got %v", tc.ok, err)
				}
				if err := g.validateUseAt(end.Add(time.Minute)); (err == nil) != tc.ok {
					t.Fatalf("recheck continuous=%t, got %v", tc.ok, err)
				}
			})
		}
	}
}

func TestSessionDeadlineIncludesOrdinaryReads(t *testing.T) {
	end := time.Now().Add(time.Minute)
	g := &guard{sessionLife: &sessionLife{until: end}}
	if err := g.validateUseAt(end.Add(-time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	if err := g.validateUseAt(end); err == nil {
		t.Fatal("session survived its deadline")
	}
}

func TestActualFirstUseAndIntermediateRefresh(t *testing.T) {
	start := time.Now().Add(time.Minute)
	cut, resume := start.Add(time.Second), start.Add(2*time.Second)
	ent := foundation.NewID()
	read := access.Grant{Action: "bu.read", ScopeKind: "enterprise", ScopeID: ent, ReadFields: []string{"code", "name"}}
	for _, early := range []bool{false, true} {
		g := &guard{now: start, windows: []timedGrant{{permission: read, until: cut}, {permission: read, from: resume}}}
		g.selectAt(start)
		in := access.Intent{Action: read.Action, EnterpriseID: ent, Kind: "object"}
		if early {
			d, err := g.Decide(t.Context(), in)
			if err != nil || !d.Allowed {
				t.Fatal(err)
			}
			d.ReadFields[0] = "name"
		}
		g.now = resume
		d, err := g.Decide(t.Context(), in)
		if early {
			if err == nil || d.Allowed || g.validateUseAt(resume) == nil {
				t.Fatal("intermediate refresh erased a gap")
			}
		} else if err != nil || !d.Allowed || g.validateUseAt(resume) != nil {
			t.Fatal("first use inherited an earlier gap", err)
		}
	}
}

func TestChangedFieldIsRetainedIndependently(t *testing.T) {
	at := time.Now().Add(time.Minute)
	ent := foundation.NewID()
	read := access.Grant{Action: "bu.read", ScopeKind: "enterprise", ScopeID: ent, ReadFields: []string{"code", "name"}}
	less := read
	less.ReadFields = []string{"code"}
	cut := at.Add(time.Second)
	for _, batch := range []bool{false, true} {
		g := &guard{now: at, windows: []timedGrant{{permission: read, until: cut}, {permission: less, from: cut}}}
		g.selectAt(at)
		in := access.ReadIntent{Action: read.Action, EnterpriseID: ent, Kind: "object"}
		var d access.Decision
		if batch {
			ds, err := g.DecideReads(t.Context(), []access.ReadIntent{in})
			if err != nil {
				t.Fatal(err)
			}
			d = ds.Values[ds.Index[0]]
		} else {
			var err error
			d, err = g.Decide(t.Context(), in.Intent())
			if err != nil {
				t.Fatal(err)
			}
		}
		if len(d.ReadFields) != 2 {
			t.Fatal(d)
		}
		d.ReadFields[1] = "code"
		if g.validateUseAt(cut) == nil {
			t.Fatal("lost required field at the endpoint")
		}
	}
}

func TestReadPlanRetainsVisibleUnion(t *testing.T) {
	at := time.Now().Add(time.Minute)
	cut := at.Add(time.Second)
	ent, dept := foundation.NewID(), foundation.NewID()
	grant := func(fields ...string) access.Grant {
		return access.Grant{Action: "department.read", ScopeKind: "department", ScopeID: dept, ReadFields: fields}
	}
	g := &guard{now: at, windows: []timedGrant{
		{permission: grant("code", "name", "englishName"), until: cut},
		{permission: grant("code"), from: cut},
		{permission: grant("name"), from: cut},
	}}
	g.selectAt(at)
	p, err := g.PlanReads(t.Context(), ent, at, access.DepartmentRead)
	if err != nil || len(p.Fields) != 2 {
		t.Fatal(p.Fields, err)
	}
	if err := g.validateUseAt(cut); err != nil {
		t.Fatal("same visible union was lost", err)
	}
}

func TestPayrollUseFreezesOriginalGroup(t *testing.T) {
	at := time.Now().Add(time.Minute)
	cut := at.Add(time.Second)
	a, b := foundation.NewID(), foundation.NewID()
	fact := access.PayrollAttribution{Payer: foundation.NewID(), Definition: foundation.NewID(), Group: a}
	grant := func(group string) access.Grant {
		return access.Grant{Action: "payroll.read", ScopeKind: "payroll_attribution", ReadFields: []string{"amount"}, Attribution: &access.PayrollScope{Payer: access.ScopeValue{ID: fact.Payer}, Definition: access.ScopeValue{ID: fact.Definition}, Groups: []access.ScopeValue{{ID: group}}}}
	}
	g := &guard{now: at, windows: []timedGrant{{permission: grant(a), until: cut}, {permission: grant(b)}}}
	g.selectAt(at)
	d, err := g.Decide(t.Context(), access.Intent{Action: "payroll.read", Kind: "payroll-target", EnterpriseID: foundation.NewID(), Attribution: &fact})
	if err != nil || !d.Allowed {
		t.Fatal("initial", err)
	}
	fact.Group = b
	if g.validateUseAt(cut) == nil {
		t.Fatal("another group replaced the original payroll target")
	}
}

func TestPlanProjectsRowsWithoutPerRowClock(t *testing.T) {
	at := time.Now().Add(time.Minute)
	ent := foundation.NewID()
	g := &guard{now: at, windows: []timedGrant{
		{permission: access.Grant{Action: "bu.read", ScopeKind: "enterprise", ScopeID: ent, ReadFields: []string{"name"}}},
		{permission: access.Grant{Action: "bu.create", ScopeKind: "enterprise", ScopeID: ent}, from: at.Add(time.Hour)},
	}}
	g.selectAt(at)
	p, err := g.PlanReads(t.Context(), ent, at, access.BURead)
	if err != nil {
		t.Fatal(err)
	}
	g.tx = brokenClock{err: context.Canceled}
	for range 5 {
		d, err := g.DecidePlan(t.Context(), p, access.ReadIntent{Action: "bu.read", Kind: "object", EnterpriseID: ent, BUID: foundation.NewID()})
		if err != nil || !d.Allowed {
			t.Fatal("unexpected per-row query", err)
		}
	}
	for range 5 {
		_, err := g.Decide(t.Context(), access.Intent{Action: "bu.export", Kind: "export", BUID: foundation.NewID(), EnterpriseID: ent, PermissionOnly: true})
		if err != nil {
			t.Fatal("unrelated action triggered clock query", err)
		}
	}
	if g.ValidateUse() != context.Canceled {
		t.Fatal("terminal clock query was skipped")
	}
}

func TestDepartmentExportRetainsSelectedMember(t *testing.T) {
	at := time.Now().Add(time.Minute)
	cut := at.Add(time.Second)
	ent, bu, dept := foundation.NewID(), foundation.NewID(), foundation.NewID()
	target := access.DepartmentTarget{EnterpriseID: ent, DepartmentID: dept, ScopeFact: access.ScopeFact{
		EvaluatedAt: at, BusinessDate: at.In(foundation.Shanghai).Format(time.DateOnly),
		Mode: "current_record", ManagementBUID: bu, CurrentSourceVersion: foundation.NewID(),
		RecordID: foundation.NewID(), Revision: foundation.NewID(),
	}}
	in := access.Intent{Action: string(access.DepartmentExport), Kind: "object", EnterpriseID: ent, DepartmentTarget: &target, PermissionOnly: true}
	for _, tc := range []struct {
		covered bool
		bu      string
	}{{true, bu}, {false, foundation.NewID()}} {
		g := &guard{now: at, windows: []timedGrant{
			{permission: access.Grant{Action: in.Action, ScopeKind: "department", ScopeID: dept}, until: cut},
			{permission: access.Grant{Action: in.Action, ScopeKind: "department", ScopeID: foundation.NewID()}, until: cut},
			{permission: access.Grant{Action: in.Action, ScopeKind: "bu", ScopeID: tc.bu}},
		}}
		g.selectAt(at)
		d, err := g.Decide(t.Context(), in)
		if err != nil || !d.Allowed {
			t.Fatal("initial", err)
		}
		if err := g.validateUseAt(cut); (err == nil) != tc.covered {
			t.Fatalf("covered=%t: %v", tc.covered, err)
		}
	}
}

func TestReplayManagementDay327(t *testing.T) {
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, foundation.Shanghai)
	start := end.Add(-time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, locked := range []bool{false, true} {
		g := &guard{now: start, lastObserved: start, sessionLife: &sessionLife{until: end.Add(time.Minute), locked: locked}}
		if g.BindReplayDay("2027-01-01") == nil || g.BindReplayDay("2026-12-31") != nil {
			t.Fatal("管理日未绑定", locked)
		}
		limit, err := g.replayLimit(ctx)
		if err != nil || !limit.Equal(end) {
			t.Fatal("未锁定原零点", limit, err)
		}
		if g.validateUseAt(end.Add(-time.Microsecond)) != nil || g.validateUseAt(end) == nil {
			t.Fatal("跨午夜仍可用", locked)
		}
		g.lastObserved = end
		if _, err = g.replayLimit(ctx); err == nil {
			t.Fatal("等待跨日重算了截止", locked)
		}
	}
}

func TestExpiredSessionSynchronization327(t *testing.T) {
	first := time.Now().UTC()
	for _, tc := range []struct {
		name             string
		delta, extension time.Duration
		valid, active    bool
	}{
		{"at deadline", 0, 0, true, false},
		{"clock reversed", -time.Microsecond, 0, false, false},
		{"reversed during merge", -time.Microsecond, time.Minute, false, false},
		{"timely extension", time.Microsecond, time.Minute, true, true},
	} {
		at, until, err := synchronizedDeadline(first, first.Add(tc.delta), first.Add(tc.extension))
		if (err == nil) != tc.valid || (err == nil && at.Before(until)) != tc.active {
			t.Fatal(tc.name, at, until, err)
		}
	}
}
