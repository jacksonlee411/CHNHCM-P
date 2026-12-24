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

func restoreDepartmentManagementPredecessor(f *fixture) {
	f.t.Helper()
	removeEmptyRegularPayrollFixture(f)
	// The isolated fixture was initialized after 00133. Only roll back
	// its empty structures: a ledger containing 00133 must include 00115.
	if f.scalar(`SELECT (SELECT count(*) FROM access.direct_hire_scope)
		+ (SELECT count(*) FROM access.person_policy_revision)
		+ (SELECT count(*) FROM access.policy_version WHERE scope_kind='direct_hire'
		   OR actions && ARRAY['registration.register','hire.check','hire.direct','hire.direct.history'])`) != 0 {
		f.t.Fatal("department predecessor would remove first-business originals")
	}
	f.exec(`DROP TABLE access.direct_hire_scope, access.person_policy_revision;
		DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
		ALTER FUNCTION access.valid_pre_first_business_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_permission;
		ALTER TABLE access.policy_version DROP CONSTRAINT direct_hire_key,
			DROP CONSTRAINT policy_version_scope_kind_check,
			ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
			('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
			 'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service','compplan','graderate','grade',
			 'payroll_source_assignment','benefit_enrollment_person'));
		DELETE FROM public.goose_db_version WHERE version_id=133;
		DROP FUNCTION organization.department_management_bu_at(uuid,uuid,date,uuid);
		DROP TABLE organization.department_management_period, organization.department_management_policy, organization.department_management_cutover;
		DELETE FROM public.goose_db_version WHERE version_id=115`)
}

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
	restoreDepartmentManagementPredecessor(f)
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
			payDepartmentAtCutover327(t, f, tc.day, child["departmentId"].(string), root["departmentId"].(string), bu)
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

func TestDepartmentAdoptedTransferPublishesInheritedPeriods(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	makeBU := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	}
	a, b, c, futureBU := makeBU("TRANSFER_A"), makeBU("TRANSFER_B"), makeBU("TRANSFER_C"), makeBU("TRANSFER_FUTURE")
	department := func(code string, parent map[string]any) map[string]any {
		input := departmentCreateBody(code, a)
		if parent != nil {
			input["parentDepartmentId"] = parent["departmentId"]
		}
		return admin.call("POST", "/api/v1/departments", input, foundation.NewID(), 201)
	}
	root := department("TRANSFER_ROOT", nil)
	child := department("TRANSFER_CHILD", root)
	grandchild := department("TRANSFER_GRANDCHILD", child)
	explicit := department("TRANSFER_EXPLICIT", child)
	untouched := department("TRANSFER_UNTOUCHED", explicit)
	future := department("TRANSFER_FUTURE_LEAF", explicit)
	restoreDepartmentManagementPredecessor(f)
	cfg := f.admin.Config()
	cfg.ConnConfig.RuntimeParams["chnhcm.department_cutover_date"] = "2026-07-01"
	upgrader, err := pgxpool.NewWithConfig(f.ctx, cfg)
	must(t, err)
	defer upgrader.Close()
	must(t, bootstrap.Migrate(f.ctx, upgrader, migrations.Files))
	path := func(receipt map[string]any) string { return "/api/v1/departments/" + receipt["departmentId"].(string) }
	command := func(receipt map[string]any, day, bu string) map[string]any {
		return map[string]any{
			"expectedSourceVersion": receipt["sourceVersion"], "anchorRecordId": receipt["targetRecordId"],
			"effectiveDate": day, "operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT",
			"changes": map[string]any{"managementBuId": bu},
		}
	}
	cReceipt := admin.call("POST", path(explicit)+"/records", command(explicit, "2026-07-15", c), foundation.NewID(), 201)
	admin.call("POST", path(future)+"/records", command(future, "2026-11-01", futureBU), foundation.NewID(), 201)
	before := departmentFacts(f)
	bad := command(root, "2026-08-01", futureBU)
	bad["action"] = "ADD"
	denial := admin.call("POST", path(root)+"/preview", bad, "", 409)
	if denial["code"] != "M02_DEPARTMENT_BU_ANCESTOR_CONFLICT" {
		t.Fatalf("preview of future ancestor conflict: %+v", denial)
	}
	delete(bad, "action")
	denial = admin.call("POST", path(root)+"/records", bad, foundation.NewID(), 409)
	if denial["code"] != "M02_DEPARTMENT_BU_ANCESTOR_CONFLICT" {
		t.Fatalf("save of future ancestor conflict: %+v", denial)
	}
	afterRejection := departmentFacts(f)
	for _, key := range []string{"sources", "members", "events", "changes", "paths", "department", "department_hierarchy_relation"} {
		if afterRejection[key] != before[key] {
			t.Fatalf("refused command changed %s: %v -> %v", key, before, afterRejection)
		}
	}

	good := command(root, "2026-08-01", b)
	good["action"] = "ADD"
	admin.call("POST", path(root)+"/preview", good, "", 200)
	delete(good, "action")
	request := foundation.NewID()
	saved := admin.call("POST", path(root)+"/records", good, request, 201)
	again := admin.call("POST", path(root)+"/records", good, request, 201)
	if saved["sourceVersion"] != again["sourceVersion"] || saved["targetRevision"] != again["targetRevision"] {
		t.Fatalf("same request acquired a new revision: %v -> %v", saved, again)
	}
	if after := departmentFacts(f); after["events"] != before["events"]+1 {
		t.Fatalf("the root command must publish one event: %v -> %v", before, after)
	}
	for _, tc := range []struct {
		department, owner map[string]any
		day, bu           string
	}{
		{root, root, "2026-07-31", a}, {root, saved, "2026-08-01", b},
		{child, root, "2026-07-31", a}, {child, saved, "2026-08-01", b},
		{grandchild, saved, "2026-08-01", b},
		{explicit, cReceipt, "2026-08-01", c}, {untouched, cReceipt, "2026-08-01", c},
	} {
		var actual, owner, record string
		err = upgrader.QueryRow(f.ctx, `SELECT actual_bu::text,specifying_department::text,specifying_record::text
			FROM organization.department_management_period WHERE instance_id=$1 AND department_id=$2
			AND daterange(start_on,end_before,'[)') @> $3::date`, f.instance, tc.department["departmentId"], tc.day).
			Scan(&actual, &owner, &record)
		must(t, err)
		if actual != tc.bu || owner != tc.owner["departmentId"] || record != tc.owner["targetRecordId"] {
			t.Fatalf("wrong assignment on %s for %s: %s/%s/%s", tc.day, tc.department["departmentId"], actual, owner, record)
		}
	}
	original := admin.call("GET", path(child)+"?sourceVersion="+child["sourceVersion"].(string), nil, "", 200)["selectedRecord"].(map[string]any)
	if original["managementBuId"] != a || original["revision"] != child["targetRevision"] || original["managementMode"] != nil {
		t.Fatalf("the original child's receipt changed: %v", original)
	}
	query := admin.call("GET", "/api/v1/departments?q=TRANSFER_CHILD", nil, "", 200)
	items := query["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["managementBu"].(map[string]any)["id"] != b {
		t.Fatalf("normal list must use the actual management unit: %v", items)
	}
	reader := f.login("reader", f.readPassword)
	_, err = f.admin.Exec(f.ctx, `UPDATE access.subject_grant SET scope_kind='bu',scope_id=$3
		WHERE instance_id=$1 AND principal_id=$2 AND action IN ('department.read','department.history.read')`,
		f.instance, reader.subject, a)
	must(t, err)
	if oldBU := reader.call("GET", "/api/v1/departments?q=TRANSFER_CHILD", nil, "", 200); oldBU["count"] != float64(0) {
		t.Fatalf("old-unit reader still sees the transferred child: %v", oldBU)
	}
	reader.call("GET", path(child)+"?sourceVersion="+child["sourceVersion"].(string), nil, "", 404)
}

func TestDepartmentCreateInheritsAndReturnsToParentManagement(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	makeBU := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	}
	a, b, c := makeBU("INHERIT_A"), makeBU("INHERIT_B"), makeBU("INHERIT_C")
	rootBody := departmentCreateBody("INHERIT_ROOT", a)
	rootBody["managementMode"] = "designated"
	root := admin.call("POST", "/api/v1/departments", rootBody, foundation.NewID(), 201)
	path := func(receipt map[string]any) string { return "/api/v1/departments/" + receipt["departmentId"].(string) }
	change := func(receipt map[string]any, day string, fields map[string]any) map[string]any {
		return map[string]any{
			"expectedSourceVersion": receipt["sourceVersion"], "anchorRecordId": receipt["targetRecordId"],
			"effectiveDate": day, "operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT", "changes": fields,
		}
	}
	admin.call("POST", path(root)+"/records", change(root, "2026-06-01", map[string]any{"managementBuId": b}), foundation.NewID(), 201)
	parentLookup := map[string]any{"context": map[string]any{"mode": "create", "effectiveDate": "2026-07-01"}, "q": "INHERIT_ROOT", "pageSize": 20}
	p := admin.call("POST", "/api/v1/departments/references/parents", parentLookup, "", 200)
	if items := p["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != root["departmentId"] {
		t.Fatalf("parent-first lookup: %v", p)
	}
	buLookup := map[string]any{
		"context": map[string]any{"mode": "create", "effectiveDate": "2026-07-01", "managementMode": "inherit", "parentDepartmentId": root["departmentId"]},
		"page":    1, "pageSize": 20,
	}
	buLabel := admin.call("POST", "/api/v1/departments/references/business-units", buLookup, "", 200)
	if ref, ok := buLabel["selectedReference"].(map[string]any); !ok || ref["id"] != b {
		t.Fatalf("expected the parent's BU at the proposed date: %v", buLabel)
	}
	childBody := departmentCreateBody("INHERIT_DEFAULT", "")
	delete(childBody, "managementBuId")
	childBody["parentDepartmentId"] = root["departmentId"]
	childBody["effectiveDate"] = "2026-07-01"
	child := admin.call("POST", "/api/v1/departments", childBody, foundation.NewID(), 201)
	check := func(url, want string, mode string) {
		t.Helper()
		record := admin.call("GET", url, nil, "", 200)["selectedRecord"].(map[string]any)
		if record["managementBuId"] != want || record["managementMode"] != mode {
			t.Fatalf("wrong actual BU or mode at %s: %v", url, record)
		}
	}
	check(path(child), b, "inherit")

	explicitBody := departmentCreateBody("INHERIT_EXPLICIT", c)
	explicitBody["managementMode"] = "designated"
	explicitBody["parentDepartmentId"] = root["departmentId"]
	explicitBody["effectiveDate"] = "2026-07-01"
	explicit := admin.call("POST", "/api/v1/departments", explicitBody, foundation.NewID(), 201)
	check(path(explicit), c, "designated")
	input := change(explicit, "2026-08-01", map[string]any{"managementMode": "inherit"})
	input["action"] = "ADD"
	admin.call("POST", path(explicit)+"/preview", input, "", 200)
	delete(input, "action")
	result := admin.call("POST", path(explicit)+"/records", input, foundation.NewID(), 201)
	check(path(explicit), b, "inherit")
	check(path(explicit)+"?sourceVersion="+explicit["sourceVersion"].(string), c, "designated")
	for day, want := range map[string]string{"2026-07-31": c, "2026-08-01": b} {
		var actual, owner string
		err := f.admin.QueryRow(f.ctx, `SELECT actual_bu::text,specifying_department::text
			FROM organization.department_management_period WHERE instance_id=$1 AND department_id=$2
			AND daterange(start_on,end_before,'[)') @> $3::date`, f.instance, result["departmentId"], day).Scan(&actual, &owner)
		must(t, err)
		if actual != want || day == "2026-08-01" && owner != root["departmentId"] {
			t.Fatalf("wrong inherited management on %s: %s/%s", day, actual, owner)
		}
	}
}
