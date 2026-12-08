package department

import (
	"context"
	"reflect"
	"testing"
)

func cutoverTimeline(id, parent string, rows ...Record) Timeline {
	for i := range rows {
		rows[i].Data.Parent = parent
	}
	return relation(Timeline{ID: id, Enterprise: "enterprise", Source: "source-" + id, Records: rows})
}

func TestCutoverPreservesSourceAndScheduledChanges(t *testing.T) {
	const start, change, adoption = "2026-01-01", "2026-09-01", "2026-07-01"
	r1 := first("early", start, change, "原部门", "")
	r2 := row("later", change, "", "原部门", "")
	r2.Data.BU = otherBU
	root := cutoverTimeline("root", "", r1, r2)
	r1.ID, r1.Revision = "child1", "rev-child1"
	r2.ID, r2.Revision = "child2", "rev-child2"
	child := cutoverTimeline("child", "root", r1, r2)
	s := Snapshot{Departments: []Timeline{root, child}, BusinessUnits: []BusinessUnit{
		{ID: testBU, Records: []BURecord{{Date: start, State: "active"}}},
		{ID: otherBU, Records: []BURecord{{Date: start, State: "active"}}},
	}}
	report, err := ReviewManagementCutover(context.Background(), s, adoption)
	if err != nil || len(report.Conflicts) != 0 || len(report.Assignments) != 4 {
		t.Fatalf("review = %+v, error = %v", report, err)
	}
	got := report.Assignments[0]
	r := child.Records[0]
	want := CutoverAssignment{DepartmentID: child.ID, Source: child.Source, RecordID: r.ID, Revision: r.Revision,
		MemberSource: r.Data.Member.Source, MemberID: r.Data.Member.MemberID, Start: adoption, End: change,
		Parent: "root", OriginalBU: testBU, Mode: ManagementInherited}
	if got != want || report.Assignments[1].OriginalBU != otherBU || report.Assignments[1].Start != change ||
		report.Assignments[2].DesignatedBU != testBU || report.Assignments[3].DesignatedBU != otherBU ||
		root.Records[0].Date != start || child.Records[0].Date != start {
		t.Fatalf("legacy sources, mode or future BU differ: %+v", report.Assignments)
	}
	// A future root change with no matching child change cannot be converted.
	child.Records = child.Records[:1]
	child.Records[0].End = ""
	s.Departments[1] = child
	report, err = ReviewManagementCutover(context.Background(), s, adoption)
	wantConflict := CutoverConflict{Code: "M02_DEPARTMENT_PARENT_INVALID", DepartmentID: "child", Source: child.Source,
		RecordID: r.ID, Revision: r.Revision, DependencyID: "root", Start: change}
	if err != nil || len(report.Assignments) != 0 || !reflect.DeepEqual(report.Conflicts, []CutoverConflict{wantConflict}) {
		t.Fatalf("partial conversion or wrong conflict: %+v, %v", report, err)
	}
}

func TestCutoverSkipsClosedPeriodsAndRejectsUnavailableParent(t *testing.T) {
	const start, stop, resume = "2026-01-01", "2026-05-01", "2026-09-01"
	before := first("before", start, stop, "子部门", "absent")
	inactive := row("stop", stop, resume, "子部门", "absent")
	inactive.State = "inactive"
	future := row("resume", resume, "", "子部门", "parent")
	child := Timeline{ID: "child", Source: "child-head", Records: []Record{before, inactive, future}}
	parent := Timeline{ID: "parent", Source: "parent-head", Records: []Record{first("p", start, "", "上级", "")}}
	s := Snapshot{Departments: []Timeline{parent, child}, BusinessUnits: []BusinessUnit{{ID: testBU, Records: []BURecord{{Date: start, State: "active"}}}}}
	res, err := ReviewManagementCutover(context.Background(), s, stop)
	if err != nil || len(res.Conflicts) != 0 || len(res.Assignments) != 2 || res.Assignments[0].Start != resume {
		t.Fatalf("old or inactive periods entered cutover: %+v, %v", res, err)
	}
	s.Departments[0].Records[0].State = "inactive"
	res, err = ReviewManagementCutover(context.Background(), s, stop)
	if err != nil || len(res.Conflicts) != 1 || res.Conflicts[0].Start != resume || len(res.Assignments) != 0 {
		t.Fatalf("inactive parent accepted: %+v, %v", res, err)
	}
	if _, err := ReviewManagementCutover(context.Background(), s, "2026-02-30"); err == nil {
		t.Fatal("invalid business date accepted")
	}
}
