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
func TestDepartmentManagedParentCandidateUsesDatedScope(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	reader := f.login("reader", f.readPassword)
	mkBU := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	}
	a, b, c, d := mkBU("R2_A"), mkBU("R2_B"), mkBU("R2_C"), mkBU("R2_D")
	dep := func(code, bu string, parent map[string]any) map[string]any {
		body := departmentCreateBody(code, bu)
		body["managementMode"] = "designated"
		if parent != nil {
			body["parentDepartmentId"] = parent["departmentId"]
		}
		if bu == "" {
			delete(body, "managementBuId")
			body["managementMode"] = "inherit"
		}
		return admin.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)
	}
	path := func(v map[string]any) string { return "/api/v1/departments/" + v["departmentId"].(string) }
	add := func(v map[string]any, day string, changes map[string]any) map[string]any {
		return map[string]any{"expectedSourceVersion": v["sourceVersion"], "anchorRecordId": v["targetRecordId"], "effectiveDate": day,
			"operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT", "changes": changes}
	}
	query := func(target map[string]any, day, term string) map[string]any {
		return map[string]any{"context": map[string]any{"mode": "maintain", "departmentId": target["departmentId"], "expectedSourceVersion": target["sourceVersion"],
			"action": "ADD", "operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT", "anchorRecordId": target["targetRecordId"], "effectiveDate": day},
			"q": term, "pageSize": 20}
	}
	root := dep("R2_ROOT_PREV_A", a, nil)
	second := dep("R2_SECOND", "", root)
	moving := dep("R2_MOVING_CHILD", "", root)
	current := admin.call("GET", path(moving), nil, "", 200)["selectedRecord"].(map[string]any)
	if current["managementBuId"] != a {
		t.Fatalf("initial BU differs: %v", current)
	}
	admin.call("POST", path(root)+"/records", add(root, "2026-04-01", map[string]any{"managementBuId": b}), foundation.NewID(), 201)
	alt := dep("R2_B_PARENT", b, nil)
	future := dep("R2_D_FUTURE_C", d, nil)
	admin.call("POST", path(future)+"/records", add(future, "2027-01-01", map[string]any{"managementBuId": c}), foundation.NewID(), 201)
	separate := dep("R2_OTHER_C", c, nil)
	t.Run("full-period-candidate-rejects-future-ancestor-overlap", func(t *testing.T) {
		candidates := admin.call("POST", "/api/v1/departments/references/parents", query(separate, "2026-09-01", "R2_D_FUTURE_C"), "", 200)["items"].([]any)
		r := admin.call("POST", path(separate)+"/records", add(separate, "2026-09-01", map[string]any{"parentDepartmentId": future["departmentId"]}), foundation.NewID(), 409)
		if len(candidates) != 0 || r["code"] != "M02_DEPARTMENT_BU_ANCESTOR_CONFLICT" {
			t.Fatalf("future collision incorrectly passed: %v %v", candidates, r)
		}
		t.Log("full interval excludes future-conflicting D parent and save denies")
	})
	t.Run("b-only-reference-matches-same-bu-reparent-after-inherited-move", func(t *testing.T) {
		_, e := f.admin.Exec(f.ctx, `UPDATE access.subject_grant
    SET scope_kind='bu', scope_id=$3 WHERE instance_id=$1 AND principal_id=$2 AND action='bu.reference.read'`,
			f.instance, reader.subject, b)
		must(t, e)
		for _, item := range []struct {
			action string
			fields []string
		}{
			{"department.record.add", []string{"effectiveDate", "parentDepartmentId", "operationType", "operationReason"}},
			{"department.reassign", []string{"parentDepartmentId"}},
		} {
			_, e = f.admin.Exec(f.ctx, `INSERT INTO access.subject_grant
       (instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
       VALUES($1,$2,$3,'bu',$4,$5,ARRAY[]::text[],$6)`, f.instance, foundation.NewID(), reader.subject, b, item.action, item.fields)
			must(t, e)
		}
		shown := reader.call("GET", path(moving), nil, "", 200)["selectedRecord"].(map[string]any)
		if shown["managementBuId"] != b || shown["managementMode"] != "inherit" {
			t.Fatalf("wrong current scope: %v", shown)
		}
		q := query(moving, "2026-10-01", "R2_B_PARENT")
		cs, v, e := reader.response("POST", "/api/v1/departments/references/parents", q, "")
		must(t, e)
		saved, w, e := reader.response("POST", path(moving)+"/records", add(moving, "2026-10-01", map[string]any{"parentDepartmentId": alt["departmentId"]}), foundation.NewID())
		must(t, e)
		t.Logf("candidate expected 200 B parent, actual %d %v %v; saved %d %v", cs, v["code"], v["items"], saved, w["code"])
		if saved != 201 {
			t.Fatalf("control repair could not save the valid reparent: %s", w["message"])
		}
		read := reader.call("GET", path(moving)+"?sourceVersion="+w["sourceVersion"].(string)+"&selectedRecordId="+w["targetRecordId"].(string), nil, "", 200)["selectedRecord"].(map[string]any)
		if read["managementBuId"] != b || read["parentDepartmentId"] != alt["departmentId"] {
			t.Fatalf("accepted record wrong: %v", read)
		}
		items, _ := v["items"].([]any)
		if cs != 200 || len(items) != 1 || items[0].(map[string]any)["id"] != alt["departmentId"] {
			t.Fatalf("valid reparent was unavailable through normal scoped candidate list")
		}
	})
	t.Run("stopped-recorded-bu-does-not-block-valid-actual-bu-choice", func(t *testing.T) {
		at := "/api/v1/business-units/" + a
		buDetail := admin.call("GET", at, nil, "", 200)
		row := buDetail["selectedRecord"].(map[string]any)
		stop := map[string]any{"expectedSourceVersion": buDetail["headSourceVersion"], "anchorRecordId": row["recordId"], "effectiveDate": "2026-07-15", "operationType": "DEACTIVATE", "operationReason": "ORG_RESTRUCTURING"}
		status, v, e := admin.response("POST", at+"/deactivate", stop, foundation.NewID())
		must(t, e)
		if status != 201 {
			t.Fatalf("cannot seed stopped A after it ceased actual management: %d %v %v", status, v["code"], v["message"])
		}
		ask := query(second, "2026-11-01", "R2_C")
		ask["page"] = 1
		cs, v, e := admin.response("POST", "/api/v1/departments/references/business-units", ask, "")
		must(t, e)
		actual, w, e := admin.response("POST", path(second)+"/records", add(second, "2026-11-01", map[string]any{"managementBuId": c}), foundation.NewID())
		must(t, e)
		t.Logf("A stops after B took over, candidate C expected 200 one eligible, actual %d %v %v; save %d %v", cs, v["code"], v["items"], actual, w["code"])
		if actual != 201 {
			t.Fatalf("explicit C control save failed %v", w["message"])
		}
		items, _ := v["items"].([]any)
		if cs != 200 || len(items) != 1 || items[0].(map[string]any)["id"] != c {
			t.Fatalf("legitimate C candidate missing after inactive A")
		}
	})
}
func TestDepartmentManagementPolicyFollowsRetimedRecord(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	mkBU := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), foundation.NewID(), 201)["buId"].(string)
	}
	b, c, d := mkBU("R3_B"), mkBU("R3_C"), mkBU("R3_D")
	dep := func(code, bu string, parent map[string]any) map[string]any {
		body := departmentCreateBody(code, bu)
		body["managementMode"] = "designated"
		if parent != nil {
			body["parentDepartmentId"] = parent["departmentId"]
		}
		if bu == "" {
			delete(body, "managementBuId")
			body["managementMode"] = "inherit"
		}
		return admin.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)
	}
	folder := func(v map[string]any) string { return "/api/v1/departments/" + v["departmentId"].(string) }
	cmd := func(v map[string]any, day, typ, reason string) map[string]any {
		return map[string]any{"expectedSourceVersion": v["sourceVersion"], "anchorRecordId": v["targetRecordId"], "effectiveDate": day, "operationType": typ, "operationReason": reason}
	}
	add := func(v map[string]any, day string, change map[string]any) map[string]any {
		body := cmd(v, day, "CHANGE", "ORGANIZATION_REASSIGNMENT")
		body["changes"] = change
		return admin.call("POST", folder(v)+"/records", body, foundation.NewID(), 201)
	}
	actual := func(t *testing.T, v map[string]any, day, bu string) {
		t.Helper()
		var m string
		e := f.admin.QueryRow(f.ctx, `SELECT actual_bu::text FROM organization.department_management_period
        WHERE instance_id=$1 AND department_id=$2 AND daterange(start_on,end_before,'[)') @> $3::date`,
			f.instance, v["departmentId"], day).Scan(&m)
		if e != nil || m != bu {
			t.Fatalf("wrong actual BU at %s: got %s expected %s, err %v", day, m, bu, e)
		}
	}
	source := func(t *testing.T, v map[string]any, day, mode, bu string) {
		t.Helper()
		read := admin.call("GET", folder(v)+"?sourceVersion="+v["sourceVersion"].(string)+"&selectedRecordId="+v["targetRecordId"].(string), nil, "", 200)["selectedRecord"].(map[string]any)
		if read["managementBuId"] != bu || read["managementMode"] != mode || read["effectiveDate"] != day || read["revision"] != v["targetRevision"] {
			t.Fatalf("original-source view off contract: %v", read)
		}
	}
	root := dep("R3_ROOT", b, nil)
	for _, kind := range []string{"REDATE", "CORRECT"} {
		t.Run("advance-inheritance-through-parent-change-"+kind, func(t *testing.T) {
			// The parent will transfer midway through the interval newly brought into inheritance.
			child := dep("R3_"+kind, c, root)
			if kind == "REDATE" {
				add(root, "2026-08-15", map[string]any{"managementBuId": d})
			}
			switchReceipt := add(child, "2026-09-01", map[string]any{"managementMode": "inherit"})
			actual(t, child, "2026-08-14", c)
			actual(t, child, "2026-08-15", c)
			actual(t, child, "2026-09-01", d)
			source(t, child, "2026-01-01", "designated", c)
			source(t, switchReceipt, "2026-09-01", "inherit", d)
			input := map[string]any{"expectedSourceVersion": switchReceipt["sourceVersion"], "expectedRecordRevision": switchReceipt["targetRevision"], "newEffectiveDate": "2026-08-01"}
			if kind == "CORRECT" {
				input["changes"] = map[string]any{"name": "独立核对的继承更正"}
			}
			input["action"], input["recordId"] = kind, switchReceipt["targetRecordId"]
			preview, r, e := admin.response("POST", folder(child)+"/preview", input, "")
			must(t, e)
			delete(input, "action")
			delete(input, "recordId")
			actionPath := map[string]string{"REDATE": "redate", "CORRECT": "correct"}[kind]
			save, w, e := admin.response("POST", folder(child)+"/records/"+switchReceipt["targetRecordId"].(string)+"/"+actionPath, input, foundation.NewID())
			must(t, e)
			t.Logf("%s expected pv=200 save=200, actual pv=%d %v save=%d %v", kind, preview, r["code"], save, w["code"])
			source(t, child, "2026-01-01", "designated", c)
			source(t, switchReceipt, "2026-09-01", "inherit", d)
			if preview != 200 || save != 200 {
				actual(t, child, "2026-08-14", c)
				actual(t, child, "2026-08-15", c)
				t.Fatalf("advancing inherited record before parent transfer was refused %v / %v", r["message"], w["message"])
			}
			source(t, w, "2026-08-01", "inherit", b)
			actual(t, child, "2026-08-14", b)
			actual(t, child, "2026-08-15", d)
		})
	}
	t.Run("inactive-scope-original-then-reactivation-follows-new-actual", func(t *testing.T) {
		child := dep("R3_RETURN", "", root)
		stop := admin.call("POST", folder(child)+"/deactivate", cmd(child, "2026-07-01", "DEACTIVATE", "ORG_RESTRUCTURING"), foundation.NewID(), 201)
		detail := admin.call("GET", folder(child), nil, "", 200)
		inactive := detail["selectedRecord"].(map[string]any)
		if inactive["managementBuId"] != b {
			t.Fatalf("inactive scope did not retain its real last BU B: %v", inactive)
		}
		lifecycle := detail["lifecycleContext"].(map[string]any)
		defaults := lifecycle["defaults"].(map[string]any)
		if lifecycle["operationType"] != "REACTIVATE" || defaults["managementMode"] != "inherit" || defaults["parentDepartmentId"] != root["departmentId"] {
			t.Fatalf("reactivation defaults lost the last active policy: %v", lifecycle)
		}
		resume := admin.call("POST", folder(child)+"/reactivate", cmd(stop, "2026-10-01", "REACTIVATE", "BUSINESS_RESUMPTION"), foundation.NewID(), 201)
		actual(t, child, "2026-06-30", b)
		actual(t, child, "2026-10-01", d)
		source(t, child, "2026-01-01", "inherit", b)
		source(t, resume, "2026-10-01", "inherit", d)
		t.Log("inactive read held B and real reactivation used D, old adopted source B preserved")
	})
}
