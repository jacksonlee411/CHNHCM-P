//go:build integration

package bootstrap_test

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"
)

func TestDepartmentPath133CursorAndCompleteSelection(t *testing.T) {
	f := fresh(t)
	b := f.login("admin", f.password)
	other := f.login("admin", f.password)
	bu := b.call("POST", "/api/v1/business-units", createBody("PATH133_BU", "2026-01-01"), foundation.NewID(), 201)["buId"].(string)
	ids := []string{}
	for i := 0; i < 25; i++ {
		body := departmentCreateBody(fmt.Sprintf("PATH133_%02d", i), bu)
		body["name"] = "路径匹配"
		ids = append(ids, b.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)["departmentId"].(string))
	}
	in := org.DepartmentListInput{Page: 1, PageSize: 20, Sort: "code", Filter: &org.ColumnFilter{Field: "departmentPath", Operator: "contains", Value: "路径匹配"}}
	origin, _ := url.Parse(f.server.URL)
	first, e := f.runtime.Department.List(f.ctx, foundation.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value}, in)
	must(t, e)
	if len(first.Items) != 20 || !first.HasMore || first.NextCursor == "" {
		t.Fatal("path boundary", len(first.Items), first.HasMore)
	}
	endpoint := "/api/v1/departments?filterField=departmentPath&filterOperator=contains&filterValue=" + url.QueryEscape("路径匹配") + "&cursor=" + url.QueryEscape(first.NextCursor) + "&page=2"
	second := b.call("GET", endpoint, nil, "", 200)
	if second["count"] != nil || len(second["items"].([]any)) != 5 || second["items"].([]any)[0].(map[string]any)["id"] != ids[20] {
		t.Fatal("path continuation", second)
	}
	other.call("GET", endpoint, nil, "", 409)
	start := b.call("POST", "/api/v1/departments/selection/start", map[string]any{"query": map[string]any{"filterField": "departmentPath", "filterOperator": "contains", "filterValue": "路径匹配"}, "selection": map[string]any{"mode": "allMatching", "excludedIds": []string{}}, "page": 1, "pageSize": 20}, "", 200)
	if start["summary"].(map[string]any)["selectedCount"] != float64(25) {
		t.Fatal("full path selection truncated", start)
	}
	// The first fetched window can contain no matches. The ordinary page must
	// continue through the same capture, and a full selection must still exhaust it.
	body := departmentCreateBody("PATH133_ZZ", bu)
	body["name"] = "稀疏末项"
	last := b.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)["departmentId"]
	sparse := b.call("GET", "/api/v1/departments?filterField=departmentPath&filterOperator=contains&filterValue="+url.QueryEscape("稀疏末项"), nil, "", 200)
	if items := sparse["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != last || sparse["hasMore"] != false {
		t.Fatal("sparse path stopped after an empty first window", sparse)
	}
	selected := b.call("POST", "/api/v1/departments/selection/start", map[string]any{"query": map[string]any{"filterField": "departmentPath", "filterOperator": "contains", "filterValue": "稀疏末项"}, "selection": map[string]any{"mode": "allMatching", "excludedIds": []string{}}, "page": 1, "pageSize": 20}, "", 200)
	if selected["summary"].(map[string]any)["selectedCount"] != float64(1) {
		t.Fatal("sparse complete selection differs", selected)
	}
}

func TestDepartmentPath133ExplicitStatusCompleteSelection(t *testing.T) {
	f := fresh(t)
	admin := f.login("admin", f.password)
	reader := f.login("reader", f.readPassword)
	ctx := admin.call("GET", "/api/v1/organization/context", nil, "", 200)
	today, err := time.ParseInLocation("2006-01-02", ctx["currentDate"].(string), foundation.Shanghai)
	must(t, err)
	day := func(delta int) string { return today.AddDate(0, 0, delta).Format("2006-01-02") }
	bu := admin.call("POST", "/api/v1/business-units", createBody("PATH_STATUS_BU", day(-60)), foundation.NewID(), 201)["buId"].(string)
	seed := func(code, name, from string) map[string]any {
		t.Helper()
		body := departmentCreateBody(code, bu)
		body["name"], body["effectiveDate"] = name, from
		return admin.call("POST", "/api/v1/departments", body, foundation.NewID(), 201)
	}
	const term = "路径状态用例"
	a := seed("PATH_STATUS_A", term+"甲", day(-45))["departmentId"].(string)
	b := seed("PATH_STATUS_B", term+"乙", day(-45))["departmentId"].(string)
	stopped := seed("PATH_STATUS_C", term+"停", day(-45))
	inactive := stopped["departmentId"].(string)
	admin.call("POST", "/api/v1/departments/"+inactive+"/deactivate", map[string]any{
		"expectedSourceVersion": stopped["sourceVersion"], "anchorRecordId": stopped["targetRecordId"],
		"effectiveDate": day(-10), "operationType": "DEACTIVATE", "operationReason": "ORG_RESTRUCTURING",
	}, foundation.NewID(), 201)
	future := seed("PATH_STATUS_D", term+"待", day(10))["departmentId"].(string)
	seed("PATH_STATUS_OTHER", "不匹配的部门", day(-45))
	idsOf := func(t *testing.T, reply map[string]any, wantStatus string) []string {
		t.Helper()
		items := reply["items"].([]any)
		ids := make([]string, 0, len(items))
		for _, raw := range items {
			row := raw.(map[string]any)
			if wantStatus != "all" && row["status"] != wantStatus {
				t.Fatalf("list returned wrong business status: %v", row)
			}
			ids = append(ids, row["id"].(string))
		}
		return ids
	}
	for _, tc := range []struct {
		status string
		want   []string
	}{
		{"all", []string{a, b, inactive, future}},
		{"active", []string{a, b}},
		{"inactive", []string{inactive}},
		{"not_effective", []string{future}},
	} {
		t.Run(tc.status, func(t *testing.T) {
			query := map[string]any{"status": tc.status, "filterField": "departmentPath", "filterOperator": "contains", "filterValue": term}
			params := url.Values{"sort": []string{"code"}}
			for k, v := range query {
				params.Set(k, v.(string))
			}
			page := reader.call("GET", "/api/v1/departments?"+params.Encode(), nil, "", 200)
			if got := idsOf(t, page, tc.status); !slices.Equal(got, tc.want) || page["hasMore"] != false {
				t.Fatalf("ordinary list identities = %v, want %v", got, tc.want)
			}
			result := reader.call("POST", "/api/v1/departments/selection/start", map[string]any{
				"query": query, "selection": map[string]any{"mode": "allMatching", "excludedIds": []string{}},
				"page": 1, "pageSize": 20, "sort": "code",
			}, "", 200)
			summary := result["summary"].(map[string]any)
			draft := summary["draftId"].(string)
			t.Cleanup(func() {
				reader.call("POST", "/api/v1/departments/selection/cancel", map[string]any{"draftId": draft, "expectedRevision": summary["revision"]}, "", 204)
			})
			if summary["selectedCount"] != float64(len(tc.want)) {
				t.Fatalf("allMatching count = %v, want %v", summary["selectedCount"], len(tc.want))
			}
			if got := idsOf(t, result["page"].(map[string]any), tc.status); !slices.Equal(got, tc.want) {
				t.Fatalf("selection page identities = %v, want %v", got, tc.want)
			}
			rows, err := f.admin.Query(f.ctx, `SELECT member::text
				FROM organization.department_selection_block b
				CROSS JOIN LATERAL unnest(b.members) WITH ORDINALITY AS picked(member, ord)
				WHERE b.instance_id=$1::uuid AND b.draft_id=$2::uuid AND get_bit(b.selected,ord::int-1)=1 ORDER BY member::text`, f.instance, draft)
			must(t, err)
			defer rows.Close()
			var actual []string
			for rows.Next() {
				var id string
				must(t, rows.Scan(&id))
				actual = append(actual, id)
			}
			must(t, rows.Err())
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(actual, want) {
				t.Fatalf("stored full selection identities = %v, want %v", actual, want)
			}
		})
	}
	q := map[string]any{"status": "active", "filterField": "departmentPath", "filterOperator": "contains", "filterValue": term}
	t.Run("explicit_selected_identity", func(t *testing.T) {
		start := func(id string, code int) map[string]any {
			t.Helper()
			status, v, e := reader.response("POST", "/api/v1/departments/selection/start", map[string]any{
				"query": q, "selection": map[string]any{"mode": "explicit", "ids": []string{id}},
				"page": 1, "pageSize": 20,
			}, "")
			must(t, e)
			if status != code {
				t.Fatalf("explicit status = %d (%v), want %d", status, v["code"], code)
			}
			return v
		}
		v := start(b, 200)
		summary := v["summary"].(map[string]any)
		draft := summary["draftId"].(string)
		t.Cleanup(func() {
			reader.call("POST", "/api/v1/departments/selection/cancel",
				map[string]any{"draftId": draft, "expectedRevision": summary["revision"]}, "", 204)
		})
		if selected := v["selectedIds"].([]any); len(selected) != 1 || selected[0] != b {
			t.Fatalf("explicit selection did not retain only the matching identity: %v", selected)
		}
		start(inactive, 400)
	})
	t.Run("status_read_denial", func(t *testing.T) {
		change, err := f.admin.Exec(f.ctx, `UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'status')
			WHERE instance_id=$1 AND principal_id=$2 AND action='department.read' AND 'status'=ANY(read_fields)`, f.instance, reader.subject)
		must(t, err)
		if change.RowsAffected() == 0 {
			t.Fatal("the reader did not have a removable explicit status field")
		}
		plain := reader.call("GET", "/api/v1/departments?filterField=code&filterOperator=equals&filterValue=PATH_STATUS_A", nil, "", 200)
		if got := plain["items"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != a || got[0].(map[string]any)["status"] != nil {
			t.Fatalf("missing field permission changed object visibility: %v", got)
		}
		values := url.Values{"sort": []string{"code"}}
		for k, v := range q {
			values.Set(k, v.(string))
		}
		deniedGET := reader.call("GET", "/api/v1/departments?"+values.Encode(), nil, "", 403)
		deniedStart := reader.call("POST", "/api/v1/departments/selection/start", map[string]any{
			"query": q, "selection": map[string]any{"mode": "allMatching", "excludedIds": []string{}}, "page": 1, "pageSize": 20,
		}, "", 403)
		if deniedGET["code"] != "ACCESS_DENIED" || deniedStart["code"] != "ACCESS_DENIED" {
			t.Fatalf("explicit status query did not preserve access denial: %v / %v", deniedGET, deniedStart)
		}
	})
}
