//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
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
	var rows []map[string]string
	must(t, json.NewDecoder(response.Body).Decode(&rows))
	names := map[string]string{}
	for _, row := range rows {
		for field := range row {
			switch field {
			case "key", "name", "module", "model", "menu", "unit", "identity", "dates", "parent":
			default:
				t.Fatalf("project or instance field %q disclosed", field)
			}
		}
		if _, exists := names[row["key"]]; exists {
			t.Fatal("重复类型键", row["key"])
		}
		names[row["key"]] = row["name"]
		detail := admin.call("GET", path+"/"+row["key"], nil, "", 200)
		if detail["entryUnavailable"] == true {
			t.Fatalf("%s: unknown entry mapping or source read error", row["key"])
		}
	}
	if names["payTrial"] != "工资试算" || names["contract"] != "工作关系合同" || names["payDelivery"] != "基本工资核定下发" {
		t.Fatal("missing shipped object types")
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
	item := governor.call("GET", path+"/component", nil, "", 200)
	if item["parentName"] != "薪酬计划" || item["entryPath"] != nil || item["entryUnavailable"] != nil {
		t.Fatalf("目录和业务权限未独立裁决: %v", item)
	}
	if !viewMgmt(t, governor, "context").CanReadObjectCatalog || viewMgmt(t, reader, "context").CanReadObjectCatalog {
		t.Fatal("incorrect catalog menu authorization")
	}
}
