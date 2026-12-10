//go:build integration

package bootstrap_test

import (
	"reflect"
	"slices"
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
	issue := func(target, label, action string, fields []string) string {
		t.Helper()
		role := m.cmd(m.root, access.ManagementCommand{
			Operation: "role.add",
			Version:   &access.Definition{Kind: "role", Name: label, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &access.Definition{Kind: "scope", Name: label + "范围", TargetKind: "grade", TargetID: target},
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
	read := issue(id, "P5 名称", "grade.read", []string{"name"})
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

	history := issue(id, "P5 历史字段", "grade.history.read", []string{"name", "description"})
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
	currentGrant := issue(id, "P5 当前名称与说明", "grade.read", []string{"name", "description"})
	headRecord := detail + "?selectedRecordId=" + rec307(grade)["recordId"].(string)
	denied(headRecord)
	pastGrant := issue(id, "P5 历史仅名称", "grade.history.read", []string{"name"})
	checkName(rec307(clerk.call("GET", headRecord, nil, "", 200)), "新名称")
	live := rec307(clerk.call("GET", detail, nil, "", 200))
	if live["name"] != "后继名称" || live["description"] != "配置读者可见的说明" {
		t.Fatalf("当前字段裁剪错误：%v", live)
	}
	revoke(pastGrant)
	denied(headRecord)
	revoke(currentGrant)

	t.Run("fixed-selection", func(t *testing.T) {
		p6 := other["id"].(string)
		names := []string{"name"}
		p5Grant := issue(id, "固定选择 P5", "grade.read", names)
		selectDraft := func(op, draft string, query, edit map[string]any, status int) map[string]any {
			t.Helper()
			body := map[string]any{"draftId": draft, "query": query}
			for key, value := range edit {
				body[key] = value
			}
			return clerk.call("POST", grades+"/selection/"+op, body, "", status)
		}
		check := func(got map[string]any, members, excluded []string) {
			t.Helper()
			for key, want := range map[string][]string{"members": members, "excludedIds": excluded} {
				have, ok := got[key].([]any)
				if !ok || len(have) != len(want) {
					t.Fatalf("unexpected %s, got %v, want %v", key, got, want)
				}
				for _, id := range want {
					if !slices.Contains(have, any(id)) {
						t.Fatalf("missing %s in %s: %v", id, key, got)
					}
				}
			}
			if got["count"] != float64(len(members)-len(excluded)) {
				t.Fatalf("wrong count: %v", got)
			}
		}
		edit := func(revision any, excluded ...string) map[string]any {
			return map[string]any{"expectedRevision": revision, "excludedIds": append([]string{}, excluded...)}
		}
		all := map[string]any{}
		query := map[string]any{"q": "后继", "sort": "name"}
		fixed, empty := foundation.NewID(), foundation.NewID()
		emptyFilter := map[string]any{"filterField": "name", "filterOperator": "equals", "filterValue": "尚无匹配"}
		check(selectDraft("start", empty, emptyFilter, nil, 200), nil, nil)
		check(selectDraft("resolve", empty, emptyFilter, nil, 200), nil, nil)
		first := selectDraft("start", fixed, query, nil, 200)
		check(first, []string{id}, nil)
		check(selectDraft("resolve", fixed, map[string]any{"q": "后继", "sort": "-name", "page": 2}, nil, 200), []string{id}, nil)
		selectDraft("resolve", fixed, all, nil, 409)
		p6Grant := issue(p6, "固定选择 P6", "grade.read", names)
		h.correct("grade", h.refresh("grade", grade), map[string]any{"name": "P5 已改名"}, nil, 200)
		h.correct("grade", h.refresh("grade", other), map[string]any{"name": "后继 P6"}, nil, 200)
		list := clerk.call("GET", grades+"?q=后继", nil, "", 200)
		if list["totalCount"] != float64(1) || list["items"].([]any)[0].(map[string]any)["id"] != p6 {
			t.Fatalf("current query should match only P6: %v", list)
		}
		check(selectDraft("start", fixed, query, nil, 200), []string{id}, nil)
		check(selectDraft("resolve", fixed, query, nil, 200), []string{id}, nil)
		// P5 remains readable by description, but not by the keyword's fields.
		desc := issue(id, "固定选择 P5 说明", "grade.read", []string{"description"})
		revoke(p5Grant)
		check(selectDraft("resolve", fixed, query, nil, 200), nil, nil)
		revoke(p6Grant)
		selectDraft("resolve", fixed, query, nil, 403)
		selectDraft("resolve", empty, emptyFilter, nil, 403)
		revoke(desc)
		selectDraft("resolve", fixed, query, nil, 403)

		p5Grant = issue(id, "恢复 P5", "grade.read", names)
		p6Grant = issue(p6, "恢复 P6", "grade.read", names)
		both := []string{id, p6}
		draft := foundation.NewID()
		full := selectDraft("start", draft, all, map[string]any{"initialIds": []string{id}}, 200)
		check(full, both, []string{p6})
		revoke(p6Grant)
		partial := selectDraft("resolve", draft, all, nil, 200)
		check(partial, []string{id}, nil)
		check(selectDraft("start", draft, all, nil, 200), []string{id}, nil)
		if partial["revision"] == full["revision"] {
			t.Fatal("the partial view must not replace exclusions for a full view")
		}
		csvBody := map[string]any{"draftId": draft, "query": all, "expectedRevision": partial["revision"]}
		csv307(t, clerk, grades+"/export", csvBody, 403)
		csvBody["expectedRevision"] = full["revision"].(string) + ".bad"
		csv307(t, clerk, grades+"/export", csvBody, 409)
		selectDraft("resolve", draft, all, edit(partial["revision"], p6), 400)
		p6Grant = issue(p6, "旧画面后恢复 P6", "grade.read", names)
		selectDraft("resolve", draft, all, edit(partial["revision"], id), 409)
		unchanged := selectDraft("resolve", draft, all, nil, 200)
		check(unchanged, both, []string{p6})
		if unchanged["revision"] != full["revision"] {
			t.Fatal("an obsolete edit changed the stored draft")
		}
		revoke(p6Grant)
		partial = selectDraft("resolve", draft, all, nil, 200)
		modified := selectDraft("resolve", draft, all, edit(partial["revision"], id), 200)
		check(modified, []string{id}, []string{id})
		if same := selectDraft("resolve", draft, all, edit(modified["revision"], id, id), 200); same["revision"] != modified["revision"] {
			t.Fatal("repeating the same exclusions changed the revision")
		}
		p6Grant = issue(p6, "保留 P6 排除", "grade.read", names)
		restored := selectDraft("resolve", draft, all, nil, 200)
		check(restored, both, both)
		check(selectDraft("resolve", draft, all, edit(restored["revision"]), 200), both, nil)
		selectDraft("resolve", draft, all, edit(full["revision"]), 409)
		csvBody["expectedRevision"] = full["revision"]
		csv307(t, clerk, grades+"/export", csvBody, 409)
		// The other session cannot resolve or cancel this session's capture.
		otherSession := m.login("grade319", password)
		foreign := otherSession.call("POST", grades+"/selection/resolve", map[string]any{"draftId": draft, "query": all}, "", 200)
		check(foreign, nil, nil)
		if foreign["state"] != "cancelled" {
			t.Fatal("another session obtained the draft")
		}
		check(selectDraft("resolve", draft, all, nil, 200), both, nil)
		revoke(p5Grant)
		revoke(p6Grant)
		cancelled := selectDraft("cancel", draft, all, nil, 200)
		check(cancelled, nil, nil)
		again := selectDraft("cancel", draft, all, nil, 200)
		if cancelled["state"] != "cancelled" || !reflect.DeepEqual(cancelled, again) {
			t.Fatalf("unexpected cancellation receipt: %v, %v", cancelled, again)
		}
		selectDraft("resolve", draft, all, nil, 409)
	})

}
