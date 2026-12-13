//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	comp "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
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
	if v := preview("2027-04-02", "create", "", 200); v["allowed"] != true || len(v) != 2 || len(v["sourceComponents"].([]any)) != 1 {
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

func TestPayrollRuleSourceDirectory321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 纯规则人员选用原额")
	x.permitPayroll()
	group := x.payGroup("321-DIR", "CALENDAR", 10)
	def := group["definitionId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	rd := func() string {
		return grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	}
	wr := func() string {
		return grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	}
	const apr, may, jun = "2027-04-01", "2027-05-01", "2027-06-01"
	plan := func(code, from string, items ...planBody) planBody {
		cmd := newPlan210(code, planBody{"mode": "ENTERPRISE"}, items...)
		cmd["effectiveDate"] = from
		return x.b.call("POST", plans210, cmd, foundation.NewID(), 200)
	}
	a0 := fixed210("DAY-A", "同名津贴", "120", "MONTH")
	b0 := fixed210("DAY-B", "同名津贴", "300", "MONTH")
	p := plan("EARLY", apr, a0)
	plan("LATE", may, b0)
	next := fixed210("DAY-A2", "同名津贴", "220", "MONTH")
	x.b.call("POST", resultPath210(plans210, p), command210("ADD", p, may, planBody{"components": []planBody{next}}), foundation.NewID(), 200)
	role := rd()
	preview := func(day, from, action, source string) planBody {
		return rulePreview(m.clerk, def, day, from, action, source, 200)
	}
	absent := func(v planBody) {
		t.Helper()
		if _, ok := v["sourceComponents"]; ok {
			t.Fatal("不应披露来源选项", v)
		}
	}
	check := func(v planBody, plans map[string]string) {
		t.Helper()
		rows, ok := v["sourceComponents"].([]any)
		if v["allowed"] != true || !ok || len(rows) != len(plans) {
			t.Fatal("纯规则角色目录", v, plans)
		}
		for _, raw := range rows {
			row := raw.(planBody)
			if len(row) != 5 || row["id"] == nil || row["name"] == nil || row["purpose"] == nil || row["planCode"] != plans[row["code"].(string)] {
				t.Fatal("应仅返回期间内的组成项五字段", row)
			}
		}
	}
	absent(preview(apr, apr, "create", ""))
	maintain := wr()
	absent(preview(apr, "", "create", ""))
	m.clerk.call("GET", payrollAPI+"/setup", nil, "", 403)
	check(preview(apr, apr, "create", ""), map[string]string{"BASIC": "BASIC-223", "DAY-A": "EARLY", "DAY-A2": "EARLY", "DAY-B": "LATE"})
	check(preview(apr, may, "create", ""), map[string]string{"BASIC": "BASIC-223", "DAY-A2": "EARLY", "DAY-B": "LATE"})
	item := planBody{"id": foundation.NewID(), "code": "FROM", "name": "工资原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": b0["id"]}
	form := planBody{"action": "create", "definitionId": def, "from": may, "elements": []planBody{item}}
	reject := func(cmd planBody, status int) {
		t.Helper()
		n := ruleCounts(x)
		m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), status)
		if ruleCounts(x) != n {
			t.Fatal("无效来源或撤权写入", n, ruleCounts(x))
		}
	}
	m.revoke(maintain)
	reject(form, 403)
	wr()
	m.revoke(role)
	reject(form, 403)
	rd()
	item["sourceComponentId"] = a0["id"]
	reject(form, 422)
	item["sourceComponentId"] = foundation.NewID()
	reject(form, 422)
	item["sourceComponentId"] = b0["id"]
	late := m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 200)
	form["action"], form["id"], form["expectedRevision"], form["from"] = "insert", late["id"], late["revision"], apr
	check(preview(may, apr, "insert", ""), map[string]string{"BASIC": "BASIC-223", "DAY-A": "EARLY"})
	reject(form, 422)
	item["sourceComponentId"] = a0["id"]
	early := m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 200)
	absent(preview(may, apr, "delete", early["revision"].(string)))
	// The June insertion inherits May's pair, not the April view or
	// the latest registered revision. A later plan owns the same ID.
	other := fixed210("DIFFERENT", "同名津贴", "300", "MONTH")
	other["id"] = b0["id"]
	plan("OTHER", jun, other)
	check(preview(apr, jun, "insert", ""), map[string]string{"BASIC": "BASIC-223", "DAY-A2": "EARLY"})
	form["expectedRevision"], form["from"] = early["revision"], jun
	reject(form, 422)
	item["sourceComponentId"] = b0["id"]
	originalID := item["id"]
	item["id"] = foundation.NewID()
	reject(form, 422)
	item["id"] = originalID
	kept := m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 200)
	origin := m.clerk.call("GET", ruleAPI+"/"+late["id"].(string)+"/revisions/"+late["revision"].(string), nil, "", 200)
	if origin["elements"].([]any)[0].(planBody)["sourceComponentId"] != b0["id"] {
		t.Fatal("原件换源", origin)
	}

	// Remove every option from June by introducing second owners for the two
	// remaining components, then check the exact retained pair and its restoration.
	basic := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+jun, nil, "", 200)
	duplicateBasic := fixed210("ALT", "原基本额的同号", "50", "MONTH")
	duplicateBasic["id"] = component210(basic["record"].(planBody), "BASIC")["id"]
	duplicateNext := fixed210("ALT-2", "原津贴的同号", "50", "MONTH")
	duplicateNext["id"] = next["id"]
	plan("DUP", "2027-12-01", duplicateBasic, duplicateNext)
	check(preview(apr, jun, "correct", kept["revision"].(string)), map[string]string{})
	form["action"], form["expectedRevision"], form["sourceRevision"] = "correct", kept["revision"], kept["revision"]
	item["name"] = "保留来源"
	replacement := m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 200)
	form["action"], form["expectedRevision"], form["sourceRevision"] = "delete", replacement["revision"], replacement["revision"]
	removed := m.clerk.call("POST", ruleAPI, form, foundation.NewID(), 200)
	if got := ruleRows(t, m.clerk, def, jun); len(got) != 1 || got[0]["revision"] != late["revision"] {
		t.Fatal("删除六月后实际恢复五月", got)
	}
	t.Log("退出后更正、删除恢复", replacement["revision"], removed["revision"])
	t.Log("四月、五月、六月实际覆盖原号，稳定原项目、重号组成项", early["revision"], late["revision"], kept["revision"], originalID, b0["id"])
}

// Use the pre-directory catalog only to seed a historical rule whose
// component already had two owners. All subsequent reads use today's feed.
type priorRuleCatalog321 struct{ comp.DeliveryFeed }

func (feed priorRuleCatalog321) RuleSources(ctx context.Context, enterprise string, _ foundation.Period) ([]comp.PayComponent, error) {
	return feed.PayComponents(ctx, enterprise, "")
}

func TestPayrollRuleLaterAmbiguity321(t *testing.T) { checkRuleOwners321(t, "A", "B") }
func TestPayrollRuleReverseOwners321(t *testing.T)  { checkRuleOwners321(t, "B", "A") }
func TestPayrollRuleLegacyOwners321(t *testing.T)   { checkRuleOwners321(t, "AB", "") }

func checkRuleOwners321(t *testing.T, registered, added string) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "321 原额来源跨制度重号")
	const apr, may = "2027-04-01", "2027-05-01"
	x.award("FIRST", apr, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	group := x.payGroup("321-OWNER", "CALENDAR", 10)
	x.membership(group, apr, "主岗归组", "")
	ca := x.memberCalendar(group, "2027-04", "", "", "")
	cb := x.memberCalendar(group, "2027-05", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	source := fixed210("A-321", "甲原额", "120", "MONTH")
	source["entitlement"] = "ASSIGNMENT"
	other := fixed210("B-321", "乙原额", "300", "MONTH")
	other["id"], other["entitlement"] = source["id"], "ASSIGNMENT"
	planB := newPlan210("B-321", planBody{"mode": "ENTERPRISE"}, other)
	planB["effectiveDate"] = may
	var p, q planBody
	register := func(which string) {
		switch which {
		case "A":
			p = x.b.call("POST", plans210, newPlan210("A-321", planBody{"mode": "ENTERPRISE"}, source), foundation.NewID(), 200)
		case "B":
			q = x.b.call("POST", plans210, planB, foundation.NewID(), 200)
		}
	}
	for _, owner := range registered {
		register(string(owner))
	}
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": source["id"], "purpose": "RECURRING_ALLOWANCE", "item": "MEAL", "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, foundation.NewID(), 200)
	element := foundation.NewID()
	item := planBody{"id": element, "code": "ADOPT", "name": "原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": source["id"]}
	ratio := planBody{"id": foundation.NewID(), "code": "PCT", "name": "原额百分之十", "method": "PERCENTAGE", "percent": "10", "proration": "CALENDAR", "bases": []planBody{{"elementId": element, "scope": "COVERED"}}}
	command := planBody{"definitionId": group["definitionId"], "action": "create", "from": apr, "elements": []planBody{item, ratio}}
	save := func(status int) planBody { return x.b.call("POST", ruleAPI, command, foundation.NewID(), status) }
	var version planBody
	if added == "" {
		original := ruleCounts(x)
		save(422)
		if ruleCounts(x) != original {
			t.Fatal("重号后误建规则")
		}
		func() {
			store := x.f.runtime.Payroll.(*payrollpg.Store)
			current := store.Feed
			defer func() { store.Feed = current }()
			store.Feed = priorRuleCatalog321{current}
			version = save(200)
		}()
	} else {
		version = save(200)
	}
	trial := x.run(ca["periodId"].(string), foundation.NewID())
	if trial["gross"] != "8000.00" {
		t.Fatal("没有该原额时的独立工资", trial["gross"])
	}
	register(added)
	original := x.b.call("GET", ruleAPI+"/"+version["id"].(string)+"/revisions/"+version["revision"].(string), nil, "", 200)
	if original["elements"].([]any)[0].(planBody)["sourceComponentId"] != source["id"] {
		t.Fatal("重号后原引用丢失")
	}
	request := planBody{"planId": q["objectId"], "componentId": other["id"], "planRevision": q["revision"], "payAssignment": x.id, "from": may, "mode": "FIXED", "amount": "300"}
	if registered == "B" {
		request["validThrough"] = may
	}
	allowance := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", request, foundation.NewID(), 200)
	month := cb["periodId"].(string)
	options := x.b.call("POST", payrollAPI+"/inputs/target-query", planBody{"periodId": month, "businessAt": may, "directive": "OVERRIDE"}, "", 200)["items"].([]any)
	for _, raw := range options {
		if raw.(planBody)["elementId"] == element {
			t.Fatal("原额所属制度不明时不应提供覆盖目标", raw)
		}
	}
	if got := x.run(ca["periodId"].(string), foundation.NewID()); got["gross"] != "8000.00" {
		t.Fatal("已有重号但四月没有相应原额", got["gross"])
	}
	before := costRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": month}, foundation.NewID(), 409)
	if costRows321(x) != before {
		t.Fatal("歧义原额误写试算", before, costRows321(x))
	}
	blocked := x.b.call("GET", payrollAPI+"/workbench?period="+month+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if blocked["canRun"] != false || blocked["issue"] == nil || blocked["combinedGross"] != nil {
		t.Fatal("应按本岗待核", blocked)
	}
	target := planBody{"assignmentId": x.id, "periodId": month, "calendarId": cb["id"], "elementId": element, "businessAt": may}
	for _, targetID := range []string{"", "award/" + allowance["allowanceId"].(string)} {
		x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "overrideTarget": targetID, "value": planBody{"amount": "300"}}, foundation.NewID(), 422)
	}
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 0 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 0 {
		t.Fatal("歧义覆盖已写入")
	}
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": group["id"], "month": "2027-05", "payDate": cb["payDate"], "expectedVersion": cb["revision"], "excludedElements": []string{element}}, foundation.NewID(), 200)
	if got := x.run(month, foundation.NewID()); got["gross"] != "8000.00" {
		t.Fatal("全段排除不应误挡其他工资", got["gross"])
	}
	old := x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
	if old["gross"] != "8000.00" {
		t.Fatal("原件意外变化", old["gross"])
	}
	t.Log("保存前后登记", registered, added, "规则、甲、乙、同号、原试算", version["revision"], p["objectId"], q["objectId"], source["id"], trial["id"])
}

func TestPayrollRuleOverrideScope321(t *testing.T) { checkRuleOverrideScope321(t, false) }
func TestPayrollRuleFollowScope321(t *testing.T)   { checkRuleOverrideScope321(t, true) }

func checkRuleOverrideScope321(t *testing.T, follow bool) {
	t.Helper()
	const day, month, inputs = "2027-04-01", "2027-04", payrollAPI + "/inputs"
	x := newPayrollNamed(t, "MONTH", "321 日历与制度覆盖范围")
	base := x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("TARGET-321", "CALENDAR", 10)
	x.membership(g, day, "四月受聘", "")
	cal := x.memberCalendar(g, month, "", "", "")
	period := cal["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputCorrect, nil, []string{"inputAmount"}, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, g)
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	source := component210(plan["record"].(planBody), "BASIC")["id"]
	asOf, amount, ref := day, "8300", "award/"+base["awardId"].(string)
	var standard, missingStandard planBody
	if follow {
		// An explicitly quoted zero remains a valid override target.
		fixed := fixed210("ZERO", "随计划的零元标准", "0", "MONTH")
		fixed["entitlement"] = "ASSIGNMENT"
		plan = x.b.call("POST", plans210, newPlan210("FOLLOW-321", planBody{"mode": "ENTERPRISE"}, fixed), foundation.NewID(), 200)
		standard = fixed
		source = fixed["id"]
		x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": source, "purpose": "RECURRING_ALLOWANCE", "item": "MEAL", "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, foundation.NewID(), 200)
		decision := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{"planId": plan["objectId"], "componentId": source, "planRevision": plan["revision"], "payAssignment": x.id, "from": day, "mode": "FOLLOW"}, foundation.NewID(), 200)
		asOf, amount, ref = "2027-04-16", "300", "award/"+decision["allowanceId"].(string)
	}
	element := foundation.NewID()
	item := planBody{"id": element, "code": "ORIGINAL", "name": "原额", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": source}
	x.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": g["definitionId"], "from": day, "elements": []planBody{item}}, foundation.NewID(), 200)
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": element, "businessAt": asOf}

	list := func(want bool) {
		t.Helper()
		got := x.b.call("POST", inputs+"/target-query", planBody{"periodId": period, "businessAt": asOf, "directive": "OVERRIDE"}, "", 200)["items"].([]any)
		if !want {
			if len(got) != 0 {
				t.Fatal("没有实际覆盖目标", got)
			}
			return
		}
		if len(got) != 1 {
			t.Fatal("应有一个实际目标", got)
		}
		refs := got[0].(planBody)["overrideTargets"].([]any)
		if len(refs) != 1 || refs[0] != ref {
			t.Fatal("唯一目标原额", refs)
		}
	}
	list(true)
	key := foundation.NewID()
	cmd := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "value": planBody{"amount": amount}}
	accepted := x.b.call("POST", inputs, cmd, key, 200)
	name := inputs + "/" + accepted["id"].(string)
	if accepted["overrideTarget"] != ref {
		t.Fatal("自动选择错误")
	}
	trial := x.run(period, foundation.NewID())
	if trial["gross"] != "8300.00" {
		t.Fatal("唯一归属覆盖金额", trial["gross"])
	}
	counts := func() [3]int {
		return [3]int{x.f.scalar("SELECT count(*) FROM payroll.once_input"), x.f.scalar("SELECT count(*) FROM payroll.once_input_revision"), x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt")}
	}
	blocked := func() {
		t.Helper()
		before := counts()
		list(false)
		for _, id := range []string{"", ref} {
			newInput := maps.Clone(cmd)
			newInput["entryKey"], newInput["overrideTarget"] = foundation.NewID(), id
			x.b.call("POST", inputs, newInput, foundation.NewID(), 422)
			x.b.call("POST", name+"/revisions", planBody{"expectedRevision": accepted["revision"], "target": target, "directive": "OVERRIDE", "overrideTarget": id, "value": planBody{"amount": "8400"}}, foundation.NewID(), 422)
		}
		if got := x.b.call("POST", inputs, cmd, key, 200); got["revision"] != accepted["revision"] || before != counts() {
			t.Fatal("原号重送或拒绝后多写", before, counts())
		}
	}

	if follow {
		other := fixed210("ELSE", "无关津贴", "100", "MONTH")
		change := command210("ADD", plan, asOf, planBody{"components": []planBody{other}})
		missingStandard = x.b.call("POST", resultPath210(plans210, plan), change, foundation.NewID(), 200)
		blocked()
		asOf = "2027-04-15"
		list(true)
	} else {
		publish := func(exclusions []string) {
			cal = x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": g["id"], "month": month, "payDate": cal["payDate"], "expectedVersion": cal["revision"], "excludedElements": exclusions}, foundation.NewID(), 200)
		}
		publish([]string{element})
		blocked()
		publish([]string{})
		list(true)
		// No May inputs exist. A June owner with the same component
		// must invalidate this original even without a change in delivery.
		may := x.memberCalendar(g, "2027-05", "", "", "")["periodId"].(string)
		cleanKey := foundation.NewID()
		clean := x.run(may, cleanKey)
		cleanPath := payrollAPI + "/trials/" + clean["id"].(string)
		if prior := x.b.call("GET", cleanPath, nil, "", 200); prior["status"] != "READY" || prior["gross"] != "8000.00" || len(prior["lines"].([]any)) == 0 {
			t.Fatal("五月原额", prior["status"], prior["gross"])
		}
		other := fixed210("ALT", "别的制度原号", "300", "MONTH")
		other["id"] = source
		cmdPlan := newPlan210("ALT-321", planBody{"mode": "ENTERPRISE"}, other)
		cmdPlan["effectiveDate"] = "2027-06-01"
		x.b.call("POST", plans210, cmdPlan, foundation.NewID(), 200)
		blocked()

		x.b.call("POST", x.term+"/trials", planBody{"periodId": may}, foundation.NewID(), 409)
		after := x.b.call("GET", cleanPath, nil, "", 200)
		if after["status"] != "STALE" || after["gross"] != "8000.00" || !reflect.DeepEqual(after["lines"], clean["lines"]) || x.run(may, cleanKey)["id"] != clean["id"] {
			t.Fatal("无输入的原号或状态", after["status"], after["gross"])
		}
		t.Log("无手工输入，重号前后 READY 转 STALE，原号与原 8000.00 采用不变", clean["id"])
	}
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	read := x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
	if read["gross"] != "8300.00" || read["status"] != "STALE" || !reflect.DeepEqual(read["lines"], trial["lines"]) {
		t.Fatal("旧试算丢失原额")
	}
	withdrawn := x.b.call("POST", name+"/withdrawals", planBody{"expectedRevision": accepted["revision"]}, foundation.NewID(), 200)
	t.Log("随计划", follow, "核定、输入、原试算、撤回、写入", ref, accepted["revision"], trial["id"], withdrawn["revision"], counts())
	if follow {
		checkAbsenceAfterRejectedTrial321(t, x, g, period, missingStandard, standard)
	}
}

func checkAbsenceAfterRejectedTrial321(t *testing.T, x *payrollCase, group planBody, period string, missingStandard, standard planBody) {
	t.Helper()
	// No override remains. BASIC is payable before the 16th, when the
	// second half of the allowance loses its applicable plan standard.
	const day, reason = "2027-04-01", "缺少本段适用的待遇资格或计划标准"
	side := x.secondPost(day)
	side.award("FIRST", day, "2200", nil)
	side.membership(group, day, "兼岗任用", "")
	x.recover()
	side.recover()
	source := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month=2027-04", planBody{"days": 1, "dates": []string{"2027-04-09"}}, foundation.NewID(), 200)
	adoptions := func() int {
		return x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", source["revision"])
	}
	if adoptions() != 0 {
		t.Fatal("新缺勤在试算前已有采用")
	}
	desk := payrollAPI + "/workbench?period=" + period + "&assignment=" + x.id
	row := x.b.call("GET", desk, nil, "", 200)["terms"].([]any)[0].(planBody)
	t.Log("缺待遇标准工作台", row["canRun"], row["issue"], row["combinedGross"])
	if row["canRun"] != false || row["issue"] != reason || row["combinedGross"] != nil {
		t.Error("工作台应标待遇缺标准并收起合计", row["canRun"], row["issue"], row["combinedGross"])
	}
	cmd := planBody{"periodId": period}
	reject := func(path string, body planBody) string {
		t.Helper()
		before, key := trialRows321(x), foundation.NewID()
		blocked := x.b.call("POST", path, body, key, 409)
		after := trialRows321(x)
		t.Log("后段待遇待核", path, key, source["revision"], blocked["message"], before, after, adoptions())
		if blocked["message"] != reason || before != after || adoptions() != 0 {
			t.Errorf("待遇拒算须保留原收件且无新工资和假勤采用，%v → %v，缺勤采用 %d", before, after, adoptions())
		}
		return key
	}
	both := planBody{"periodId": period, "assignments": []string{x.id, side.id}}
	batchKey := reject(payrollAPI+"/trial-batches", both)
	x.b.call("GET", payrollAPI+"/trial-batches/"+batchKey, nil, "", 404)
	prepareKey := reject(x.term+"/settlement/prepare", cmd)
	if x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", prepareKey) != 0 {
		t.Fatal("未准备成功却写入准备回执")
	}
	key := reject(x.term+"/trials", cmd)
	receipt := payrollAPI + "/trial-receipts/" + key
	x.b.call("GET", receipt, nil, "", 404)

	correct := command210("CORRECT", missingStandard, "", planBody{"components": []planBody{standard}})
	fixed := x.b.call("POST", resultPath210(plans210, missingStandard), correct, foundation.NewID(), 200)
	trial := x.run(period, key)
	if trial["gross"] != "7733.33" || trial["absenceRevision"] != source["revision"] {
		t.Fatal("补回零元待遇后应扣 8000/30", trial["gross"], trial["absenceRevision"])
	}
	var adoption string
	for _, raw := range trial["lines"].([]any) {
		line := raw.(planBody)
		if line["resultItem"] == "ABSENCE" && line["displayAmount"] == "-266.67" {
			basis := line["time"].(planBody)
			if basis["revision"] == source["revision"] {
				adoption, _ = basis["adoptionId"].(string)
			}
		}
	}
	after := trialRows321(x)
	if adoption == "" || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1 AND id=$2", source["revision"], adoption) != 1 ||
		x.b.call("GET", receipt, nil, "", 200)["id"] != trial["id"] || x.run(period, key)["id"] != trial["id"] || adoptions() != 1 || trialRows321(x) != after {
		t.Fatal("原键重试、查回和重送须指向同一工资及唯一缺勤采用", trial["id"], adoption)
	}
	t.Log("补标准原键复算，标准、缺勤、采用、试算、金额", key, fixed["revision"], source["revision"], adoption, trial["id"], trial["gross"], after)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "9933.33", "0")
	batch := x.b.call("POST", payrollAPI+"/trial-batches", both, batchKey, 200)
	prepared := x.b.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
	saved := trialRows321(x)
	again := x.b.call("POST", payrollAPI+"/trial-batches", both, batchKey, 200)
	copyOf := x.b.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
	batchIDs := func(result planBody) map[string]any {
		ids := map[string]any{}
		for _, raw := range result["trials"].([]any) {
			trial := raw.(planBody)
			ids[trial["assignmentId"].(string)] = trial["id"]
		}
		return ids
	}
	if len(batchIDs(batch)) != 2 || !maps.Equal(batchIDs(batch), batchIDs(again)) || prepared["grossCents"] != float64(993333) || prepared["id"] != copyOf["id"] || trialRows321(x) != saved || adoptions() != 1 {
		t.Fatal("原批及准备键应可补办且重送无新增", batchKey, prepareKey, prepared["id"], prepared["grossCents"], saved, trialRows321(x), adoptions())
	}
	t.Log("补标准批、准备原键与候选，采用一笔", batchKey, prepareKey, prepared["id"], prepared["grossCents"], saved)
}
