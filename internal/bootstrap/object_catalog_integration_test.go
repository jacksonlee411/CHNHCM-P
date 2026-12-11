//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestAccessManagementBusinessObjectCatalog(t *testing.T) {
	f := fresh(t)
	const path = "/api/v1/object-catalog"
	admin := f.login("admin", f.password)
	reader := f.login("reader", f.readPassword)
	reader.call("GET", path, nil, "", 403)
	reader.call("GET", path+"/unknown", nil, "", 403)
	response, err := http.Get(f.server.URL + path)
	must(t, err)
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatalf("anonymous status %d", response.StatusCode)
	}
	response, err = admin.client.Get(f.server.URL + path)
	must(t, err)
	defer response.Body.Close()
	var rows []map[string]any
	must(t, json.NewDecoder(response.Body).Decode(&rows))
	names := map[string]string{}
	for _, row := range rows {
		key, _ := row["key"].(string)
		name, _ := row["name"].(string)
		if _, exists := names[key]; exists || key == "" || name == "" {
			t.Fatalf("无效的类型身份 %q %q", key, name)
		}
		names[key] = name
		for field := range row {
			switch field {
			case "key", "name", "aliases", "module", "model", "menu", "unit", "identity", "dates", "parent",
				"roles", "entrySummary", "lifecycle", "selection", "verifiedScope", "reviewConditions",
				"contract", "pageSource", "serverSource", "testCases", "evidence":
			default:
				t.Fatalf("unpublished field %q disclosed", field)
			}
		}
		for _, field := range []string{"roles", "entrySummary", "lifecycle", "selection", "verifiedScope",
			"reviewConditions", "contract", "pageSource", "serverSource"} {
			if value, ok := row[field].(string); !ok || strings.TrimSpace(value) == "" {
				t.Fatalf("%s missing column %s", key, field)
			}
		}
		for _, field := range []string{"testCases", "evidence"} {
			if values, ok := row[field].([]any); !ok || len(values) == 0 {
				t.Fatalf("%s missing references %s", key, field)
			}
		}
		detail := admin.call("GET", path+"/"+key, nil, "", 200)
		if !reflect.DeepEqual(detail["object"], row) || detail["entryUnavailable"] == true {
			t.Fatalf("%s: list/detail projection or entry lookup failed", key)
		}
		if key == "payTrial" && (row["serverSource"] != "internal/contexts/payroll/infra/postgres/trial.go" ||
			!strings.Contains(row["roles"].(string), "核算员")) {
			t.Fatal("工资试算未带实际办理角色及结果实现")
		}
		if key == "payGroup" && (name != "薪资组" || !reflect.DeepEqual(row["aliases"], []any{"工资组", "Pay Group", "PayrollGroup"})) {
			t.Fatal("薪资组未沿用同一目录项及其可检索别名")
		}
		menu := row["menu"].(string)
		if strings.Contains(menu, "人员名录") || strings.Contains(row["entrySummary"].(string), "人员名录") {
			t.Fatalf("%s 的现行入口仍指向人员名录", key)
		}
		if detail["entryPath"] == "/personnel/employees" && menu != "人员 → 人员" && !strings.HasPrefix(menu, "人员 → 人员 → ") {
			t.Fatalf("%s 的目录路径与人员入口不符: %s", key, menu)
		}
	}
	if names["payTrial"] != "工资试算" || names["contract"] != "工作关系合同" || names["payDelivery"] != "基本工资核定下发" {
		t.Fatal("missing shipped object types")
	}
	if names["bonusFunding"] != "年度奖金拨付" || names["accountingPeriod"] != "会计期间" {
		t.Fatal("工资和奖金目录缺少正式登记")
	}
	admin.call("GET", path+"/unknown", nil, "", 404)
	bu := admin.call("GET", path+"/bu", nil, "", 200)
	if bu["entryPath"] != "/settings/organization/business-units" {
		t.Fatal("missing authorized entry")
	}
	appointed := access.RecoveryCommand{Instance: f.instance, Request: foundation.NewID(), Operation: "bootstrap", Login: "catalog-governor", Password: foundation.NewID(), Operator: "目录验收", Reason: "核对独立客户管理员资格", MaxProxyDays: new(3)}
	_, err = bootstrap.RecoverManagement(f.ctx, f.admin, f.instance, appointed)
	must(t, err)
	governor := f.login(appointed.Login, appointed.Password)
	for _, pair := range []struct{ key, parent, entry string }{
		{"component", "薪酬计划", "/settings/compensation/plans"},
		{"payCalendar", "薪资组", "/payroll/config/calendars"},
		{"paymentLine", "工资付款请求", "/payroll/workbench"},
		{"payrollJournalLine", "工资成本凭证", "/payroll/workbench"},
		{"bonusFunding", "年度奖金周期", "/compensation/bonus-cycles"},
		{"accountingPeriod", "", "/payroll/workbench"},
	} {
		detail := path + "/" + pair.key
		reader.call("GET", detail, nil, "", 403)
		if got := admin.call("GET", detail, nil, "", 200)["entryPath"]; got != pair.entry {
			t.Fatalf("%s 的管理员办理入口为 %v", pair.key, got)
		}
		item := governor.call("GET", detail, nil, "", 200)
		parentName, _ := item["parentName"].(string)
		if parentName != pair.parent || item["entryPath"] != nil || item["entryUnavailable"] != nil {
			t.Fatalf("%s 的目录和办理权限未独立裁决", pair.key)
		}
	}
	if !viewMgmt(t, governor, "context").CanReadObjectCatalog || viewMgmt(t, reader, "context").CanReadObjectCatalog {
		t.Fatal("incorrect catalog menu authorization")
	}
}
