package department

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
)

func TestProjectedReadRejectsChangedScopeAndUnplannedIntent(t *testing.T) {
	target := access.DepartmentTarget{EnterpriseID: "enterprise", DepartmentID: "department", ScopeFact: access.ScopeFact{Mode: "current_record", ManagementBUID: "bu", CurrentSourceVersion: "source", RecordID: "record", Revision: "revision", BusinessDate: "2026-11-06", EvaluatedAt: time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)}}
	frozen := target
	g := projectedReads{decisions: []access.Decision{{Allowed: true}, {Allowed: false}}, departments: []projectedDepartmentReads{{target: &frozen, object: 0, reference: 1}}, snapshot: d.Snapshot{Departments: []d.Timeline{{ID: "department"}}}.Indexed(), bus: map[string]projectedBUReads{"bu": {enterprise: "enterprise", reference: 1}}}
	for _, v := range []struct{ action, kind, id string }{{"department.read", "object", "object"}, {"department.reference.read", "reference", "reference"}} {
		got, err := g.Decide(context.Background(), intent(target, v.action, v.kind, nil))
		if err != nil || got.Allowed != (v.id != "reference") {
			t.Fatalf("projection lost distinct decision: %s: %+v %v", v.id, got, err)
		}
	}
	for _, change := range []func(*access.Intent){
		func(v *access.Intent) { v.DepartmentTarget.ScopeFact.CurrentSourceVersion = "new-source" },
		func(v *access.Intent) { v.DepartmentTarget.ScopeFact.ManagementBUID = "other-bu" },
		func(v *access.Intent) { v.DepartmentTarget.ScopeFact.BusinessDate = "2026-11-07" },
		func(v *access.Intent) {
			v.DepartmentTarget.ScopeFact.EvaluatedAt = target.ScopeFact.EvaluatedAt.Add(time.Second)
		},
		func(v *access.Intent) { v.DepartmentTarget.ScopeFact.Revision = "new-revision" },
		func(v *access.Intent) { v.EnterpriseID = "other-enterprise" },
		func(v *access.Intent) { v.BUID = "bu" },
		func(v *access.Intent) { v.Kind = "history" },
		func(v *access.Intent) { v.Action = "department.history.read" },
		func(v *access.Intent) { v.Fields = []string{"name"} },
	} {
		in := intent(target, "department.read", "object", nil)
		change(&in)
		if _, err := g.Decide(context.Background(), in); err == nil {
			t.Fatalf("accepted unplanned scope or intent: %+v", in)
		}
	}
	for _, in := range []access.Intent{{EnterpriseID: "other-enterprise", BUID: "bu", Action: "bu.reference.read", Kind: "reference"}, {EnterpriseID: "enterprise", BUID: "bu", Action: "bu.read", Kind: "object"}} {
		if _, err := g.Decide(context.Background(), in); err == nil {
			t.Fatal("accepted unplanned BU scope or purpose")
		}
	}
}

func TestDepartmentScopeUsesActualInheritedBU(t *testing.T) {
	timeline := d.Timeline{ID: "child", Enterprise: "enterprise", Source: "child-source",
		Records: []d.Record{{ID: "child-original", Revision: "child-revision", Date: "2026-01-01", State: "active", Data: d.Data{BU: "A"}}},
		Management: []d.ManagementPeriod{
			{Start: "2026-01-01", End: "2026-07-01", Source: d.ManagementSource{BU: "A", DepartmentID: "child"}},
			{Start: "2026-07-01", Source: d.ManagementSource{BU: "B", DepartmentID: "root"}},
		},
	}
	for _, tc := range []struct{ day, bu string }{{"2026-06-30", "A"}, {"2026-07-01", "B"}} {
		now, err := time.ParseInLocation("2006-01-02", tc.day, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		fact := factOnDay(timeline, now, tc.day, "").ScopeFact
		if fact.ManagementBUID != tc.bu || fact.RecordID != "child-original" || fact.Revision != "child-revision" || PositionScope(timeline, now).ManagementBUID != tc.bu {
			t.Fatalf("scope on %s: %+v", tc.day, fact)
		}
	}
}
