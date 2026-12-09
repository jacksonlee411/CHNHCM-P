//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

// The test only uses ordinary admin actions inside its own PostgreSQL fixture.
func TestDepartmentManagementCandidateAndActualHistory(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	mkBU := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	}
	a, b, c, d := mkBU("R1_ACTUAL_A"), mkBU("R1_ACTUAL_B"), mkBU("R1_ACTUAL_C"), mkBU("R1_ACTUAL_D")
	mkDep := func(code, day, mode, bu string, parent map[string]any) map[string]any {
		body := departmentCreateBody(code, bu)
		body["effectiveDate"], body["managementMode"] = day, mode
		if bu == "" {
			delete(body, "managementBuId")
		}
		if parent != nil {
			body["parentDepartmentId"] = parent["departmentId"]
		}
		return admin.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)
	}
	record := func(v map[string]any, day, reason string, changes map[string]any) map[string]any {
		return map[string]any{"expectedSourceVersion": v["sourceVersion"], "anchorRecordId": v["targetRecordId"], "effectiveDate": day, "operationType": "CHANGE", "operationReason": reason, "changes": changes}
	}
	path := func(v map[string]any) string { return "/api/v1/departments/" + v["departmentId"].(string) }
	root := mkDep("R1_ROOT_A", "2026-01-01", "designated", a, nil)
	inherited := mkDep("R1_INHERITED", "2026-02-01", "inherit", "", root)
	admin.call("POST", path(root)+"/records", record(root, "2026-06-01", "ORGANIZATION_REASSIGNMENT", map[string]any{"managementBuId": b}), foundation.NewID(), 201)
	other := mkDep("R1_OTHER_ROOT", "2026-01-01", "designated", d, nil)
	separate := mkDep("R1_SEPARATE", "2026-07-01", "designated", c, root)
	nested := mkDep("R1_NESTED", "2026-07-01", "designated", d, root)
	t.Run("name-maintenance-is-not-a-transfer", func(t *testing.T) {
		initial := admin.call("GET", path(inherited), nil, "", 200)["selectedRecord"].(map[string]any)
		if initial["managementBuId"] != b || initial["managementMode"] != "inherit" {
			t.Fatalf("not a transferred inherited case")
		}
		input := record(inherited, "2026-08-01", "NAME_ADJUSTMENT", map[string]any{"name": "独立评审改名子部门"})
		input["action"] = "ADD"
		preview, v, e := admin.response("POST", path(inherited)+"/preview", input, "")
		must(t, e)
		delete(input, "action")
		saved, w, e := admin.response("POST", path(inherited)+"/records", input, foundation.NewID())
		must(t, e)
		t.Logf("name-only expected preview=200 and save=201, observed preview=%d %v save=%d %v", preview, v["code"], saved, w["code"])
		if preview != 200 || saved != 201 {
			t.Fatalf("name-only unexpectedly refused: %v / %v", v["message"], w["message"])
		}
		history := func(source, record, bu string) {
			t.Helper()
			read := admin.call("GET", path(inherited)+"?sourceVersion="+source+"&selectedRecordId="+record, nil, "", 200)["selectedRecord"].(map[string]any)
			if read["managementBuId"] != bu {
				t.Fatalf("original-source readback = %v, want %s", read["managementBuId"], bu)
			}
		}
		history(w["sourceVersion"].(string), w["targetRecordId"].(string), b)
		history(inherited["sourceVersion"].(string), inherited["targetRecordId"].(string), a)

	})
	t.Run("distinct-bu-parent-candidate-matches-save", func(t *testing.T) {
		input := map[string]any{"context": map[string]any{
			"mode": "maintain", "departmentId": separate["departmentId"], "expectedSourceVersion": separate["sourceVersion"],
			"action": "ADD", "operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT",
			"anchorRecordId": separate["targetRecordId"], "effectiveDate": "2026-08-01"},
			"q": "R1_OTHER_ROOT", "pageSize": 20}
		status, v, e := admin.response("POST", "/api/v1/departments/references/parents", input, "")
		must(t, e)
		actual := admin.call("POST", path(separate)+"/records", record(separate, "2026-08-01", "ORGANIZATION_REASSIGNMENT",
			map[string]any{"parentDepartmentId": other["departmentId"]}), foundation.NewID(), 201)
		t.Logf("parent candidate status=%d, candidates=%v, actual legal save=%v", status, v["items"], actual["outcome"])
		rows, _ := v["items"].([]any)
		if status != 200 || len(rows) != 1 {
			t.Errorf("legal cross-BU parent missing from qualified candidates")
		}
	})
	t.Run("explicit-bu-must-differ-from-a-farther-ancestor", func(t *testing.T) {
		input := map[string]any{"context": map[string]any{"mode": "create", "effectiveDate": "2026-08-01", "managementMode": "designated", "parentDepartmentId": nested["departmentId"]}, "q": "R1_ACTUAL_B", "page": 1, "pageSize": 20}
		v := admin.call("POST", "/api/v1/departments/references/business-units", input, "", 200)
		body := departmentCreateBody("R1_CONFLICTING_CHILD", b)
		body["effectiveDate"], body["managementMode"], body["parentDepartmentId"] = "2026-08-01", "designated", nested["departmentId"]
		actual := admin.call("POST", "/api/v1/departments", body, foundation.NewID(), 409)
		t.Logf("grandparent's BU candidate=%v, final rejection=%v", v["items"], actual["code"])
		if len(v["items"].([]any)) != 0 {
			t.Errorf("explicit BU matching a farther ancestor was offered as eligible")
		}
	})
	t.Run("create-right-belongs-to-the-bu-the-department-will-use", func(t *testing.T) {
		clerk := f.login("reader", f.readPassword)
		_, e := f.admin.Exec(f.ctx, `INSERT INTO access.subject_grant
			(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
			VALUES($1,$2,$3,'bu',$4,'department.create',ARRAY[]::text[],
				ARRAY['code','name','managementBuId','parentDepartmentId','effectiveDate','operationType','operationReason']::text[])`,
			f.instance, foundation.NewID(), clerk.subject, c)
		must(t, e)
		parent := func(context map[string]any) []any {
			return clerk.call("POST", "/api/v1/departments/references/parents",
				map[string]any{"context": context, "q": "R1_ROOT_A", "pageSize": 20}, "", 200)["items"].([]any)
		}
		context := map[string]any{"mode": "create", "effectiveDate": "2026-08-01"}
		if items := parent(context); len(items) != 0 {
			t.Fatalf("clerk cannot create an inherited child in B: %v", items)
		}
		context["managementMode"], context["managementBuId"] = "designated", c
		if items := parent(context); len(items) != 1 || items[0].(map[string]any)["id"] != root["departmentId"] {
			t.Fatalf("explicit C may use the readable B parent: %v", items)
		}
		body := departmentCreateBody("R1_CLERK_CHILD", c)
		body["effectiveDate"], body["managementMode"], body["parentDepartmentId"] = "2026-08-01", "designated", root["departmentId"]
		actual := clerk.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)
		if actual["outcome"] != "accepted" {
			t.Fatalf("explicit C creation: %v", actual)
		}
	})
}
