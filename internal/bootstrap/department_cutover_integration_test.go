//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestDepartmentCutoverReviewFromCreationReceipts(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	bu := admin.call("POST", "/api/v1/business-units", createBody("CUTOVER_BU", "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	root := admin.call("POST", "/api/v1/departments", departmentCreateBody("CUTOVER_ROOT", bu), foundation.NewID(), 201)
	childBody := departmentCreateBody("CUTOVER_CHILD", bu)
	childBody["parentDepartmentId"] = root["departmentId"]
	child := admin.call("POST", "/api/v1/departments", childBody, foundation.NewID(), 201)
	before := departmentFacts(f)
	report, err := bootstrap.ReviewDepartmentCutover(f.ctx, f.admin, f.instance, "2026-07-01")
	must(t, err)
	if !foundation.ValidID(report.EnterpriseID) || report.InstanceID != f.instance || len(report.Conflicts) != 0 || len(report.Assignments) != 2 {
		t.Fatalf("cutover report: %+v", report)
	}
	for _, assignment := range report.Assignments {
		receipt := root
		if assignment.DepartmentID == child["departmentId"] {
			receipt = child
			if assignment.Mode != "inherit" || assignment.Parent != root["departmentId"] || assignment.DesignatedBU != "" {
				t.Fatalf("child ownership: %+v", assignment)
			}
		} else if assignment.DepartmentID != root["departmentId"] || assignment.Mode != "designated" || assignment.DesignatedBU != bu {
			t.Fatalf("root ownership: %+v", assignment)
		}
		if assignment.Start != "2026-07-01" || assignment.End != "" || assignment.OriginalBU != bu ||
			assignment.Source != receipt["sourceVersion"] || assignment.RecordID != receipt["targetRecordId"] ||
			assignment.Revision != receipt["targetRevision"] || !foundation.ValidID(assignment.MemberID) || !foundation.ValidID(assignment.MemberSource) {
			t.Fatalf("assignment does not match original: %+v, %v", assignment, receipt)
		}
	}
	if after := departmentFacts(f); !reflect.DeepEqual(after, before) {
		t.Fatalf("read-only cutover review changed business history: %v -> %v", before, after)
	}
}
