package postgres

import (
	"context"
	"reflect"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func TestCompactReadUsesSameCurrentScopeAndFieldUnions(t *testing.T) {
	ent, bu, dept, source, record, rev := "12345678-abcd-4123-8123-123456789ab1", "12345678-abcd-4123-8123-123456789ab2", "12345678-abcd-4123-8123-123456789ab3", "12345678-abcd-4123-8123-123456789ab4", "12345678-abcd-4123-8123-123456789ab5", "12345678-abcd-4123-8123-123456789ab6"
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.UTC)
	g := &guard{grants: []access.Grant{{Action: "department.read", ScopeKind: "bu", ScopeID: bu, ReadFields: []string{"code", "name"}}, {Action: "department.reference.read", ScopeKind: "department", ScopeID: dept, ReadFields: []string{"name"}}, {Action: "department.read", ScopeKind: "department", ScopeID: dept, ReadFields: []string{"departmentPath"}}, {Action: "department.record.correct", ScopeKind: "enterprise", ScopeID: ent, WriteFields: []string{"name"}}}}
	target := access.DepartmentTarget{EnterpriseID: ent, DepartmentID: dept, ScopeFact: access.ScopeFact{ManagementBUID: bu, CurrentSourceVersion: source, RecordID: record, Revision: rev, Mode: "current_record", BusinessDate: "2026-11-06", EvaluatedAt: now}}
	for _, action := range []string{"department.read", "department.reference.read", "bu.read"} {
		for index, change := range []func(*access.DepartmentTarget){func(*access.DepartmentTarget) {}, func(v *access.DepartmentTarget) { v.ScopeFact.ManagementBUID = "12345678-abcd-4123-8123-123456789ab7" }, func(v *access.DepartmentTarget) { v.DepartmentID = "12345678-abcd-4123-8123-123456789ab8" }, func(v *access.DepartmentTarget) { v.ScopeFact.BusinessDate = "2026-11-05" }, func(v *access.DepartmentTarget) { v.ScopeFact.CurrentSourceVersion = "invalid" }} {
			v := target
			change(&v)
			in := access.Intent{Action: action, Kind: "object", EnterpriseID: ent, DepartmentTarget: &v}
			want := []string{}
			if index < 3 {
				if action == "department.reference.read" && index != 2 {
					want = []string{"name"}
				}
				if action == "department.read" {
					if index == 0 {
						want = []string{"code", "departmentPath", "name"}
					}
					if index == 1 {
						want = []string{"departmentPath"}
					}
					if index == 2 {
						want = []string{"code", "name"}
					}
				}
			}
			results, err := g.DecideReads(context.Background(), []access.ReadIntent{{EnterpriseID: in.EnterpriseID, DepartmentTarget: &v, Action: action, Kind: "object"}})
			if err != nil || len(results.Index) != 1 {
				t.Fatal(err, results)
			}
			got := results.Values[results.Index[0]]
			if got.Allowed != (len(want) > 0) || !reflect.DeepEqual(got.ReadFields, want) || len(got.WriteFields) != 0 {
				t.Fatal("incorrect current scope/field decision", action, index, got, want)
			}
		}
	}
}

func TestCommandRequiresOneCompleteGrantPerRequirement(t *testing.T) {
	g := &guard{grants: []access.Grant{
		{Action: "bu.record.correct", ScopeKind: "enterprise", ScopeID: "e", WriteFields: []string{"name"}},
		{Action: "bu.record.correct", ScopeKind: "enterprise", ScopeID: "e", WriteFields: []string{"nameEn"}},
	}}
	in := access.Intent{Action: "bu.record.correct", EnterpriseID: "e", Fields: []string{"name", "nameEn"}}
	if g.evaluate(in).Allowed {
		t.Fatal("partial grants were combined")
	}
	in.Fields = []string{"name"}
	if !g.evaluate(in).Allowed {
		t.Fatal("complete grant was rejected")
	}
	in.Requirements = []access.Intent{{Action: "bu.record.correct", EnterpriseID: "other", ItemID: "second", Fields: []string{"name"}}}
	if d := g.evaluate(in); d.Allowed || d.DeniedItemID != "second" {
		t.Fatal("required scope was bypassed", d)
	}
}

func TestReadDictionaryPreservesLargeGrantSetsAndInvalidScopeDenials(t *testing.T) {
	id := func(last string) string { return "12345678-abcd-4123-8123-123456789a" + last }
	ent, bu, a, b, other := id("b1"), id("b2"), id("b3"), id("b4"), id("b5")
	grants := make([]access.Grant, 64)
	for i := range grants {
		grants[i] = access.Grant{Action: "department.read", ScopeKind: "department", ScopeID: other, ReadFields: []string{"code"}}
	}
	grants = append(grants, access.Grant{Action: "department.read", ScopeKind: "department", ScopeID: a, ReadFields: []string{"name"}}, access.Grant{Action: "department.read", ScopeKind: "department", ScopeID: b, ReadFields: []string{"departmentPath"}})
	g := &guard{grants: grants}
	first := access.DepartmentTarget{EnterpriseID: ent, DepartmentID: a, ScopeFact: access.ScopeFact{Mode: "current_record", ManagementBUID: bu, CurrentSourceVersion: id("b6"), RecordID: id("b7"), Revision: id("b8"), BusinessDate: "2026-11-08", EvaluatedAt: time.Date(2026, 11, 8, 4, 0, 0, 0, time.UTC)}}
	second, bad, day := first, first, first
	second.DepartmentID = b
	bad.ScopeFact.Revision = "invalid"
	day.ScopeFact.BusinessDate = "2026-11-09"
	inputs := []access.ReadIntent{}
	for _, target := range []*access.DepartmentTarget{&first, &first, &second, &bad, &day} {
		inputs = append(inputs, access.ReadIntent{DepartmentTarget: target, EnterpriseID: ent, Action: "department.read", Kind: "object"})
	}
	got, err := g.DecideReads(context.Background(), inputs)
	if err != nil || len(got.Index) != 5 {
		t.Fatal(err, got)
	}
	for i, want := range [][]string{{"name"}, {"name"}, {"departmentPath"}, {}, {}} {
		decision := got.Values[got.Index[i]]
		if decision.Allowed != (i < 3) || !reflect.DeepEqual(decision.ReadFields, want) {
			t.Fatalf("scope %d: %+v", i, decision)
		}
	}
	if got.Index[0] != got.Index[1] || got.Index[0] == got.Index[2] {
		t.Fatal("grant sequence dictionary lost identity")
	}
	// A new request with different current grants cannot reuse the old union.
	g = &guard{}
	denied, err := g.DecideReads(context.Background(), inputs[:1])
	if err != nil || denied.Values[denied.Index[0]].Allowed {
		t.Fatal("read union survived revocation", err)
	}
}

func TestAssignmentWindowUsesServiceTimeForReadAndWrite(t *testing.T) {
	from := time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC)
	until := from.Add(time.Hour)
	obj := "12345678-abcd-4123-8123-123456789ab1"
	g := &guard{windows: []timedGrant{
		{access.Grant{Action: "bu.read", ScopeKind: "enterprise", ScopeID: obj, ReadFields: []string{"name"}}, from, until},
		{access.Grant{Action: "bu.record.correct", ScopeKind: "enterprise", ScopeID: obj, WriteFields: []string{"name"}}, from, until},
	}}
	for _, tc := range []struct {
		at      time.Time
		allowed bool
	}{{from.Add(-time.Microsecond), false}, {from, true}, {until.Add(-time.Microsecond), true}, {until, false}} {
		g.selectAt(tc.at)
		for _, intent := range []access.Intent{{Action: "bu.read", EnterpriseID: obj}, {Action: "bu.record.correct", EnterpriseID: obj, Fields: []string{"name"}}} {
			if g.evaluate(intent).Allowed != tc.allowed {
				t.Fatal(tc.at, intent.Action)
			}
		}
	}
}

func TestPermissionOnlyRechecksTheRequestedFields(t *testing.T) {
	obj := "12345678-abcd-4123-8123-123456789ab1"
	surviving := access.Grant{Action: "bu.record.correct", ScopeKind: "enterprise", ScopeID: obj, WriteFields: []string{"name"}}
	proxy := surviving
	proxy.WriteFields = []string{"name", "nameEn"}
	g := &guard{grants: []access.Grant{surviving, proxy}, boundary: time.Now().Add(time.Hour)}
	in := access.Intent{Action: surviving.Action, EnterpriseID: obj, Fields: []string{"name"}, PermissionOnly: true}
	d, err := g.Decide(context.Background(), in)
	if err != nil || !d.Allowed || len(d.WriteFields) != 0 {
		t.Fatal(d, err)
	}
	g.grants, g.changedWindow = []access.Grant{surviving}, true
	if err := g.ValidateUse(); err != nil {
		t.Fatal("the remaining grant still covers the command", err)
	}
	g.grants, g.changedWindow = nil, true
	if err := g.ValidateUse(); err == nil {
		t.Fatal("command remained allowed after its last grant")
	}
}

func TestIndexedReadsPreserveScopeAndUsedFields(t *testing.T) {
	ctx := context.Background()
	const ent = "12345678-abcd-4123-8123-123456789ab1"
	const bu = "12345678-abcd-4123-8123-123456789ab2"
	const dep = "12345678-abcd-4123-8123-123456789ab3"
	const other = "12345678-abcd-4123-8123-123456789ab4"
	now := time.Date(2026, 11, 8, 16, 0, 0, 0, time.UTC)
	target := access.DepartmentTarget{EnterpriseID: ent, DepartmentID: dep, ScopeFact: access.ScopeFact{Mode: "current_record", ManagementBUID: bu, CurrentSourceVersion: dep, RecordID: dep, Revision: dep, BusinessDate: "2026-11-09", EvaluatedAt: now}}
	moved, badDay, foreign := target, target, target
	moved.ScopeFact.ManagementBUID = other
	badDay.ScopeFact.BusinessDate = "2026-11-08"
	foreign.EnterpriseID = other
	for _, action := range []string{"department.read", "department.reference.read", "bu.read", "bu.reference.read"} {
		scope := func(kind, id, field string) access.Grant {
			return access.Grant{Action: action, ScopeKind: kind, ScopeID: id, ReadFields: []string{field, "nameEn", "englishName"}, WriteFields: []string{"nameEn"}}
		}
		g := &guard{now: now, windows: []timedGrant{
			{permission: scope("enterprise", ent, "code")},
			{permission: scope("bu", bu, "name"), until: now.Add(time.Second)},
			{permission: scope("department", dep, "status")},
			{permission: scope("person", dep, "amount")},
		}}
		g.selectAt(now)
		var inputs []access.ReadIntent
		if action == "bu.read" || action == "bu.reference.read" {
			for _, pair := range [][2]string{{ent, bu}, {ent, other}, {other, other}, {ent, bu}} {
				inputs = append(inputs, access.ReadIntent{Action: action, EnterpriseID: pair[0], BUID: pair[1], Kind: "reference"})
			}
		} else {
			for _, v := range []*access.DepartmentTarget{&target, &moved, &badDay, &foreign, &target} {
				inputs = append(inputs, access.ReadIntent{Action: action, EnterpriseID: ent, DepartmentTarget: v, Kind: "object"})
			}
		}
		got, err := g.DecideReads(ctx, inputs)
		if err != nil || len(got.Index) != len(inputs) {
			t.Fatal(err, got)
		}
		for i, r := range inputs {
			d := got.Values[got.Index[i]]
			if want := g.evaluate(r.Intent()); !reflect.DeepEqual(want, d) || (i == 2 && d.Allowed) || len(d.WriteFields) != 0 {
				t.Fatalf("%s row %d: %+v want %+v", action, i, d, want)
			}
		}
		if got.Index[0] != got.Index[len(inputs)-1] || len(g.checks) != 3 {
			t.Fatal("shared decisions lost an independently used target", got.Index, len(g.checks))
		}
		// Reusing a result or a target must not rewrite a prior check.
		for i := range got.Values {
			clear(got.Values[i].ReadFields)
		}
		copyTarget := target
		target.ScopeFact.ManagementBUID = other
		if err = g.advanceTo(now.Add(time.Second)); err == nil {
			t.Fatal("lost a required field while crossing the second batch", action)
		}
		target = copyTarget
	}
}

func TestCompleteGrantRequiredBeforeCombiningFields(t *testing.T) {
	const action = "bu.record.correct"
	g := &guard{}
	in := access.Intent{Action: action, EnterpriseID: "enterprise", Fields: []string{"name", "code"}}
	for _, field := range in.Fields {
		g.grants = append(g.grants, access.Grant{ScopeKind: "enterprise", ScopeID: in.EnterpriseID, Action: action, WriteFields: []string{field}, ReadFields: []string{"unrelated"}})
	}
	if got := g.evaluate(in); got.Allowed || len(got.ReadFields) != 0 {
		t.Fatal(got)
	}
	g.grants = append(g.grants, access.Grant{ScopeKind: "enterprise", ScopeID: in.EnterpriseID, Action: action, WriteFields: in.Fields, ReadFields: []string{"name", "code", "name"}})
	if got := g.evaluate(in); !got.Allowed || !reflect.DeepEqual(got.ReadFields, []string{"code", "name"}) {
		t.Fatal(got)
	}
	in.Requirements = []access.Intent{{Action: action, EnterpriseID: "other", ItemID: "first"}, {Action: action, EnterpriseID: "other", ItemID: "second"}}
	if got := g.evaluate(in); got.Allowed || got.DeniedItemID != "first" {
		t.Fatal(got)
	}
}

// Reuse one guard and its cached grant index. Only the second BU's fields
// change initially. When a field used by the first batch expires, no result
// from a later call may be delivered.
func TestIndexedReadBatchesFollowGrantWindows(t *testing.T) {
	const ent = "12345678-abcd-4123-8123-123456789ab1"
	const first = "12345678-abcd-4123-8123-123456789ab2"
	const second = "12345678-abcd-4123-8123-123456789ab3"
	ctx := context.Background()
	start := time.Date(2026, 11, 8, 16, 0, 0, 0, time.UTC)
	grant := func(id, field string) access.Grant {
		return access.Grant{Action: "bu.read", ScopeKind: "bu", ScopeID: id, ReadFields: []string{field}}
	}
	g := &guard{now: start, windows: []timedGrant{
		{permission: grant(first, "name"), until: start.Add(2 * time.Second)},
		{permission: grant(second, "code"), until: start.Add(time.Second)},
		{permission: grant(second, "status"), from: start.Add(time.Second)},
	}}
	g.selectAt(start)
	read := func(id string) access.ReadIntent {
		return access.ReadIntent{Action: "bu.read", Kind: "object", EnterpriseID: ent, BUID: id}
	}
	for i, id := range []string{first, second} {
		g.now = start.Add(time.Duration(i) * time.Second)
		in := read(id)
		batch, err := g.DecideReads(ctx, []access.ReadIntent{in})
		if err != nil || len(batch.Index) != 1 {
			t.Fatalf("batch %d unavailable: %v", i, err)
		}
		got := batch.Values[batch.Index[0]]
		want := g.evaluate(in.Intent())
		field := []string{"name", "status"}[i]
		if !got.Allowed || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(got.ReadFields, []string{field}) {
			t.Fatalf("batch %d: %+v want %+v", i, got, want)
		}
	}
	g.now = start.Add(2 * time.Second)
	if batch, err := g.DecideReads(ctx, []access.ReadIntent{read(second)}); err == nil || len(batch.Index) != 0 || len(batch.Values) != 0 || g.ValidateUse() == nil {
		t.Fatal("used field expired but a later batch was returned")
	}
}

// Cancel only once the guard has retained a real, allowed decision. A
// one-item batch then detects cancellation in the final context check.
type cancelProjectedRead struct {
	context.Context
	guard  *guard
	cancel context.CancelFunc
}

func (c cancelProjectedRead) Err() error {
	if len(c.guard.checks) > 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestCancellationAfterLastProjectedReadReturnsNothing(t *testing.T) {
	const ent = "12345678-abcd-4123-8123-123456789ab1"
	const id = "12345678-abcd-4123-8123-123456789ab2"
	now := time.Date(2026, 11, 8, 16, 0, 0, 0, time.UTC)
	g := &guard{now: now, windows: []timedGrant{{permission: access.Grant{ScopeKind: "bu", ScopeID: id, Action: "bu.read", ReadFields: []string{"name"}}, until: now.Add(time.Minute)}}}
	g.selectAt(now)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, err := g.DecideReads(cancelProjectedRead{ctx, g, cancel}, []access.ReadIntent{{Action: "bu.read", Kind: "object", EnterpriseID: ent, BUID: id}})
	if len(g.checks) != 1 || err != context.Canceled || !reflect.DeepEqual(out, access.ReadDecisions{}) {
		t.Fatal("cancelled projection returned decisions", out, err)
	}
}
