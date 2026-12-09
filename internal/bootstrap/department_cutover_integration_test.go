//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"github.com/jackc/pgx/v5/pgxpool"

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

	// Recreate the preceding schema in this test's private container, keeping
	// all business compact sources and actual API receipts from above.
	f.exec("DROP TABLE organization.department_management_period, organization.department_management_policy, organization.department_management_cutover")
	f.exec("DELETE FROM public.goose_db_version WHERE version_id=115")
	cfg := f.admin.Config()
	cfg.ConnConfig.RuntimeParams["chnhcm.department_cutover_date"] = "2026-07-01"
	upgrader, err := pgxpool.NewWithConfig(f.ctx, cfg)
	must(t, err)
	defer upgrader.Close()
	for attempt := 0; attempt < 2; attempt++ {
		must(t, bootstrap.Migrate(f.ctx, upgrader, migrations.Files))
		if after := departmentFacts(f); !reflect.DeepEqual(after, before) {
			t.Fatalf("conversion changed compact business history: %v -> %v", before, after)
		}
		if f.scalar("SELECT count(*) FROM organization.department_management_policy") != 2 ||
			f.scalar("SELECT count(*) FROM organization.department_management_cutover WHERE business_date='2026-07-01'") != 1 {
			t.Fatal("expected one cutover and one policy for each original revision")
		}
		detailPath := "/api/v1/departments/" + child["departmentId"].(string)
		current := admin.call("GET", detailPath, nil, "", 200)
		original := admin.call("GET", detailPath+"?sourceVersion="+child["sourceVersion"].(string), nil, "", 200)
		nowRow := current["timeline"].([]any)[0].(map[string]any)
		oldRow := original["timeline"].([]any)[0].(map[string]any)
		if nowRow["managementMode"] != "inherit" || nowRow["managementBuId"] != bu || oldRow["managementMode"] != nil || oldRow["managementBuId"] != bu || oldRow["revision"] != child["targetRevision"] {
			t.Fatalf("current and original department policy differ from the adopted facts: current %v, original %v", nowRow, oldRow)
		}
		for _, tc := range []struct {
			day, owner string
			receipt    map[string]any
		}{{"2026-06-30", child["departmentId"].(string), child}, {"2026-07-01", root["departmentId"].(string), root}} {
			var actual, owner, record, revision string
			err := upgrader.QueryRow(f.ctx, `SELECT actual_bu::text, specifying_department::text, specifying_record::text, specifying_revision::text
				FROM organization.department_management_period WHERE instance_id=$1 AND department_id=$2
				AND daterange(start_on,end_before,'[)') @> $3::date`, f.instance, child["departmentId"], tc.day).Scan(&actual, &owner, &record, &revision)
			must(t, err)
			if actual != bu || owner != tc.owner || record != tc.receipt["targetRecordId"] || revision != tc.receipt["targetRevision"] {
				t.Fatalf("date %s original attribution %s/%s/%s/%s", tc.day, actual, owner, record, revision)
			}
		}
	}
}
