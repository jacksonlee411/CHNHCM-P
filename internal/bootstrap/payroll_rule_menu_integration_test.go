//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"net/url"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

const ruleAPI = payrollAPI + "/rules"

func ruleCounts(x *payrollCase) [3]int {
	return [3]int{
		x.f.scalar("SELECT count(*) FROM payroll.calculation_program WHERE instance_id=$1", x.f.instance),
		x.f.scalar("SELECT count(*) FROM payroll.calculation_program_revision WHERE instance_id=$1", x.f.instance),
		x.f.scalar("SELECT count(*) FROM payroll.calculation_program_receipt WHERE instance_id=$1", x.f.instance),
	}
}

func ruleRows(t *testing.T, b *browser, definition, day string) []planBody {
	t.Helper()
	resp, err := b.client.Get(b.f.server.URL + ruleAPI + "?definitionId=" + definition + "&businessAt=" + day)
	must(t, err)
	defer resp.Body.Close()
	var rows []planBody
	if resp.StatusCode != 200 {
		t.Fatalf("所选日期规则读取返回 %d", resp.StatusCode)
	}
	must(t, json.NewDecoder(resp.Body).Decode(&rows))
	return rows
}

func rulePreview(b *browser, definition, day, from, action, source string, status int) planBody {
	b.f.t.Helper()
	q := url.Values{"definitionId": {definition}, "businessAt": {day}, "action": {action}}
	if from != "" {
		q.Set("from", from)
	}
	if source != "" {
		q.Set("sourceRevision", source)
	}
	return b.call("GET", ruleAPI+"/maintenance-context?"+q.Encode(), nil, "", status)
}

func TestPayrollRuleDefinitionNormalAccess129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则菜单权限")
	x.permitPayroll()
	const day, later = "2027-04-01", "2027-05-01"
	group := x.payGroup("RULE-MENU-A", "CALENDAR", 10)
	definition := group["definitionId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	readRole := func(subject string) string {
		return grantCalculationRole(m, subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	}
	writeRole := func(subject string) string {
		return grantCalculationRole(m, subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	}
	readRole(x.b.subject)
	writeRole(x.b.subject)
	menu := func(want bool) {
		t.Helper()
		if got := m.clerk.call("GET", payrollAPI+"/access", nil, "", 200); got["ruleRead"] != want || got["read"] == true || got["configure"] == true {
			t.Fatal("规则导航应独立按当前读权判定", got)
		}
	}
	choices := func(when string) []any {
		t.Helper()
		return m.clerk.call("GET", ruleAPI+"/definitions?businessAt="+when, nil, "", 200)["items"].([]any)
	}
	menu(false)
	read := readRole(m.account)
	menu(true)
	m.clerk.call("GET", payrollAPI+"/setup", nil, "", 403)
	if len(choices("2026-10-31")) != 0 {
		t.Fatal("首个组生效前应无候选")
	}
	items := choices(day)
	if len(items) != 1 || len(items[0].(planBody)) != 3 || items[0].(planBody)["definitionId"] != definition {
		t.Fatal("仅显示获权编号、名称和稳定号", items)
	}
	if rows := ruleRows(t, m.clerk, definition, day); rows == nil || len(rows) != 0 {
		t.Fatal("获权空态应返回空数组", rows)
	}
	m.clerk.call("GET", ruleAPI+"?definitionId="+foundation.NewID()+"&businessAt="+day, nil, "", 404)
	preview := func(from, action, source string, status int) planBody {
		t.Helper()
		return rulePreview(m.clerk, definition, day, from, action, source, status)
	}
	if v := preview("", "create", "", 200); v["defaultEffectiveDate"] != "1900-01-01" || v["allowed"] != false {
		t.Fatal("首次建议不能给出可办权", v)
	}
	if v := preview(day, "create", "", 200); v["allowed"] != false || len(v) != 1 {
		t.Fatal("纯读不得创建", v)
	}
	element := planBody{"id": foundation.NewID(), "code": "MENU-RULE", "name": "实际定义内的规则", "method": "FIXED", "proration": "NONE", "amount": "100"}
	form := planBody{"action": "create", "definitionId": definition, "from": day, "elements": []planBody{element}}
	maintain := writeRole(m.account)
	if v := preview("2027-04-02", "create", "", 200); v["allowed"] != true || len(v) != 1 {
		t.Fatal("首建不携带并发头", v)
	}
	m.revoke(read)
	menu(false)
	preview(day, "create", "", 404)
	m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 403)
	read = readRole(m.account)
	for _, val := range []any{nil, "", "not-a-date", "absent"} {
		bad := maps.Clone(form)
		bad["from"] = val
		if val == "absent" {
			delete(bad, "from")
		}
		m.clerk.call("POST", ruleAPI, bad, foundation.NewID(), 422)
	}
	legacy := maps.Clone(form)
	delete(legacy, "action")
	m.clerk.call("POST", ruleAPI, legacy, foundation.NewID(), 422)
	if got := ruleCounts(x); got != [3]int{} {
		t.Fatal("拒绝的首次办理有写入", got)
	}
	key := foundation.NewID()
	receipt := ruleAPI + "/receipts/" + key
	m.clerk.call("GET", receipt, nil, "", 404)
	first := m.clerk.call("POST", ruleAPI, form, key, 200)
	id, v1 := first["id"].(string), first["revision"].(string)
	original := ruleAPI + "/" + id + "/revisions/" + v1
	x.b.call("GET", receipt, nil, "", 404)
	insert := maps.Clone(form)
	insert["id"], insert["expectedRevision"], insert["action"], insert["from"] = id, v1, "insert", later
	second := x.b.call("POST", ruleAPI, insert, foundation.NewID(), 200)
	v2 := second["revision"].(string)
	if first["until"] != nil || second["until"] != nil {
		t.Fatal("新建时两次均无后续有效段", first, second)
	}
	for _, v := range []planBody{ruleRows(t, m.clerk, definition, day)[0], m.clerk.call("GET", original, nil, "", 200)} {
		if v["revision"] != v1 || v["from"] != day || v["until"] != later {
			t.Fatal("新增后当日查询与原件应按当前段返回首版截止日", v)
		}
	}
	for _, at := range []struct{ day, revision string }{{"2027-04-30", v1}, {later, v2}} {
		rows := ruleRows(t, m.clerk, definition, at.day)
		if len(rows) != 1 || rows[0]["revision"] != at.revision {
			t.Fatalf("截止日前一日及当天应各命中唯一适用修订，%s 得 %v", at.day, rows)
		}
	}
	if v := preview(day, "correct", v1, 200); v["allowed"] != true || v["programId"] != id || v["expectedRevision"] != v2 {
		t.Fatal("更正 V1 时并发头应为 V2", v)
	}
	if v := preview("", "create", "", 200); v["defaultEffectiveDate"] != "1900-01-01" || len(v) != 2 {
		t.Fatal("建议不披露是否已有头", v)
	}
	change := maps.Clone(insert)
	change["expectedRevision"] = v2
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 409)
	change["action"], change["sourceRevision"] = "correct", v1
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 409)
	change["action"], change["sourceRevision"], change["from"] = "delete", v2, day
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 409)
	change["action"], change["sourceRevision"], change["expectedRevision"] = "correct", v1, v1
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 409)
	change["expectedRevision"] = v2
	m.revoke(maintain)
	menu(true)
	if v := preview(day, "correct", v1, 200); v["allowed"] != false || len(v) != 1 {
		t.Fatal("撤维护不再给头", v)
	}
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 403)
	m.clerk.call("GET", original, nil, "", 200)
	m.clerk.call("POST", ruleAPI, form, key, 200)
	m.clerk.call("POST", ruleAPI, change, key, 409)
	maintain = writeRole(m.account)
	m.revoke(read)
	menu(false)
	if len(choices(day)) != 0 {
		t.Fatal("撤读后候选仍可见")
	}
	preview(day, "correct", v1, 404)
	m.clerk.call("GET", original, nil, "", 404)
	m.clerk.call("GET", receipt, nil, "", 404)
	m.clerk.call("POST", ruleAPI, change, key, 404)
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 403)
	m.revoke(maintain)
	readRole(m.account)
	if got := m.clerk.call("GET", receipt, nil, "", 200); got["requestId"] != key || got["result"].(planBody)["revision"] != v1 {
		t.Fatal("应仅凭原键查到首次成功修订", got)
	}
	if got := ruleCounts(x); got != [3]int{1, 2, 2} {
		t.Fatal("错配、撤权和同号回执均不得新增", got)
	}
	writeRole(m.account)
	newElement := maps.Clone(element)
	newElement["amount"] = "130"
	change["elements"] = []planBody{newElement}
	corrected := m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 200)
	if corrected["from"] != day || corrected["until"] != later {
		t.Fatal("更正不得跨过下一段起日", corrected)
	}
	change["expectedRevision"] = corrected["revision"]
	m.clerk.call("POST", ruleAPI, change, foundation.NewID(), 409)
	change["action"], change["sourceRevision"], change["from"] = "delete", v2, later
	delete(change, "elements")
	deleteKey := foundation.NewID()
	tombstone := m.clerk.call("POST", ruleAPI, change, deleteKey, 200)
	deleted := m.clerk.call("GET", ruleAPI+"/"+id+"/revisions/"+tombstone["revision"].(string), nil, "", 200)
	recovered := m.clerk.call("GET", ruleAPI+"/receipts/"+deleteKey, nil, "", 200)["result"].(planBody)
	for _, result := range []planBody{tombstone, deleted, recovered} {
		if result["operator"] != m.account || result["operator"] == x.b.subject || result["sourceRevision"] != v2 || result["previousRevision"] != corrected["revision"] {
			t.Fatal("异人删除须分别记录删除人、被删原版及登记前版", result)
		}
	}
	x.b.call("GET", ruleAPI+"/receipts/"+deleteKey, nil, "", 404)
	if got := m.clerk.call("GET", receipt, nil, "", 200)["result"].(planBody); got["revision"] != v1 || got["elements"].([]any)[0].(planBody)["amount"] != "100" || got["until"] != later {
		t.Fatal("更正、删除后应查回真实首版", got)
	}
	if v := ruleRows(t, m.clerk, definition, later)[0]; v["revision"] != corrected["revision"] || v["until"] != nil {
		t.Fatal("删除后续段后更正版恢复无截止日，不能改写已被替换的首版", v)
	}
	if got := ruleCounts(x); got != [3]int{1, 4, 4} {
		t.Fatal("有效动作数量", got)
	}
	t.Logf("定义 %s，规则 %s，首键 %s，首版 %s，新增 %s，更正 %v，删除 %v，写入 %v", definition, id, key, v1, v2, corrected["revision"], tombstone["revision"], ruleCounts(x))
}
