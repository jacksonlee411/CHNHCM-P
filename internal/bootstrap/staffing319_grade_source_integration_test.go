//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestStaffing319NamedGradeRead(t *testing.T) {
	m := managed(t)
	admin := m.login("admin", m.fixture.password)
	h := staffing307{t, m.fixture, admin}
	const grades = "/api/v1/grades"
	create := func(code string) map[string]any {
		t.Helper()
		receipt := admin.call("POST", grades, map[string]any{
			"code": code, "name": "职级 " + code, "effectiveDate": "2020-01-01",
			"operationType": "CREATE", "operationReason": "NEW_GRADE",
		}, foundation.NewID(), 201)
		return h.detail("grade", receipt["objectId"].(string), "")
	}
	grade := create("P5")
	other := create("P6")
	id := grade["id"].(string)
	detail := grades + "/" + id
	original := detail + "?sourceVersion=" + grade["headSourceVersion"].(string) + "&selectedRecordId=" + rec307(grade)["recordId"].(string)
	h.correct("grade", grade, map[string]any{"name": "新名称", "description": "配置读者可见的说明"}, nil, 200)

	password := foundation.NewID()
	subject := m.create("grade319", m.instance, password)
	clerk := m.login("grade319", password)
	issue := func(label, action string, fields []string) string {
		t.Helper()
		role := m.cmd(m.root, access.ManagementCommand{
			Operation: "role.add",
			Version:   &access.Definition{Kind: "role", Name: label, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &access.Definition{Kind: "scope", Name: label + "范围", TargetKind: "grade", TargetID: id},
			NewFields: &access.Definition{Kind: "fields", Name: label + "字段", Read: fields},
		}, 200)["target"].(string)
		return m.cmd(m.root, access.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
	}
	revoke := func(grant string) {
		t.Helper()
		m.cmd(m.root, access.ManagementCommand{Operation: "grant.revoke", ID: grant, Subject: subject, Revision: 1}, 200)
	}
	denied := func(path string) {
		t.Helper()
		status, _, err := clerk.response("GET", path, nil, "")
		must(t, err)
		if status != 403 && status != 404 {
			t.Fatalf("%s: got %d, want denied or hidden", path, status)
		}
	}
	checkName := func(row map[string]any, name string) {
		t.Helper()
		if row["name"] != name {
			t.Fatalf("wrong grade name: %v", row)
		}
		for _, key := range []string{"code", "description", "effectiveDate", "endExclusive", "endInclusive", "status", "state", "operationType", "operationReason"} {
			if _, ok := row[key]; ok {
				t.Fatalf("unexpected grade field %s: %v", key, row)
			}
		}
	}

	clerk.call("GET", grades+"/context", nil, "", 403)
	read := issue("P5 名称", "grade.read", []string{"name"})
	clerk.call("GET", grades+"/context", nil, "", 200)
	for _, query := range []string{"", "?q=P", "?sort=name", "?page=2&pageSize=20"} {
		list := clerk.call("GET", grades+query, nil, "", 200)
		rows := list["items"].([]any)
		wantCount, wantRows := 1, 1
		switch query {
		case "?q=P":
			// The matching code is hidden and the visible name contains no P.
			wantCount, wantRows = 0, 0
		case "?page=2&pageSize=20":
			wantRows = 0
		}
		if list["totalCount"] != float64(wantCount) || len(rows) != wantRows {
			t.Fatalf("wrong authorized page %s: %v", query, list)
		}
		if wantRows != 0 {
			row := rows[0].(map[string]any)
			if row["id"] != id || !reflect.DeepEqual(list["capabilities"].(map[string]any)["readFields"], []any{"name"}) {
				t.Fatalf("wrong object or columns: %v", list)
			}
			checkName(row, "新名称")
		}
	}
	nav := clerk.call("GET", detail+"/navigation", nil, "", 200)
	if nav["position"] != float64(1) || nav["totalCount"] != float64(1) || nav["previousId"] != nil || nav["nextId"] != nil {
		t.Fatalf("unexpected navigation: %v", nav)
	}
	now := clerk.call("GET", detail, nil, "", 200)
	checkName(rec307(now), "新名称")
	if _, ok := rec307(now)["operationSummary"]; ok {
		t.Fatal("只获授名称时返回了操作摘要")
	}
	if _, ok := now["code"]; ok {
		t.Fatal("职级详情返回了未获授的编码")
	}
	denied(grades + "/" + other["id"].(string))
	denied(original)
	denied(detail + "/changes")

	history := issue("P5 历史字段", "grade.history.read", []string{"name", "description"})
	past := clerk.call("GET", original, nil, "", 200)
	checkName(rec307(past), rec307(grade)["name"].(string))
	if past["resolvedSourceVersion"] != grade["headSourceVersion"] || rec307(past)["revision"] != rec307(grade)["revision"] {
		t.Fatalf("wrong original grade revision: %v", past)
	}
	log := clerk.call("GET", detail+"/changes", nil, "", 200)
	if !reflect.DeepEqual(log["readFields"], []any{"name"}) || log["total"] != float64(2) {
		t.Fatalf("unexpected history projection: %v", log)
	}
	revoke(history)
	denied(original)
	denied(detail + "/changes")
	checkName(rec307(clerk.call("GET", detail, nil, "", 200)), "新名称")
	revoke(read)
	clerk.call("GET", grades+"/context", nil, "", 403)
	denied(grades)
	denied(detail)
	if rec307(admin.call("GET", original, nil, "", 200))["revision"] != rec307(grade)["revision"] {
		t.Fatal("原职级修订发生变化")
	}

	// With no date field, opening another row in the head timeline requires
	// history permission. Its fields may be narrower than the current fields.
	h.add("grade", h.refresh("grade", grade), "ADD", "2022-01-01", map[string]any{"name": "后继名称"}, 200)
	currentGrant := issue("P5 当前名称与说明", "grade.read", []string{"name", "description"})
	headRecord := detail + "?selectedRecordId=" + rec307(grade)["recordId"].(string)
	denied(headRecord)
	pastGrant := issue("P5 历史仅名称", "grade.history.read", []string{"name"})
	checkName(rec307(clerk.call("GET", headRecord, nil, "", 200)), "新名称")
	live := rec307(clerk.call("GET", detail, nil, "", 200))
	if live["name"] != "后继名称" || live["description"] != "配置读者可见的说明" {
		t.Fatalf("当前字段裁剪错误：%v", live)
	}
	revoke(pastGrant)
	denied(headRecord)
	revoke(currentGrant)

}
