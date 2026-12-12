//go:build integration

package bootstrap_test

import (
	"net/url"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollRuleDefinitionSearch129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 规则同名定义")
	x.permitPayroll()
	m := newQueryManager(x.f, x.sample.bu)
	const name = "月薪同名方案"
	defs := map[string]any{}
	for _, code := range []string{"SAME-A", "SAME-B", "SAME-C"} {
		d := x.b.call("POST", payrollAPI+"/definitions", planBody{"code": code, "name": name, "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, foundation.NewID(), 200)
		g := x.b.call("POST", payrollAPI+"/groups", planBody{"code": "G-" + code, "name": code + "工资组", "from": "2026-11-01", "definitionId": d["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
		if code == "SAME-B" {
			continue
		}
		grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
		defs[code] = d["id"]
	}
	search := func(term, page string) planBody {
		t.Helper()
		return m.clerk.call("GET", ruleAPI+"/definitions?businessAt=2027-04-01&pageSize=1&page="+page+"&search="+url.QueryEscape(term), nil, "", 200)
	}
	for page, code := range map[string]string{"1": "SAME-A", "2": "SAME-C"} {
		res := search(name, page)
		if res["total"] != float64(2) || len(res["items"].([]any)) != 1 {
			t.Fatal("获权定义须在分页前计数", res)
		}
		item := res["items"].([]any)[0].(planBody)
		if item["definitionId"] != defs[code] || item["code"] != code || item["name"] != name || search(code, "1")["total"] != float64(1) {
			t.Fatal("同名定义按真实编号选择", item)
		}
		if rows := ruleRows(t, m.clerk, defs[code].(string), "2027-04-01"); len(rows) != 0 {
			t.Fatal(rows)
		}
	}
	for _, term := range []string{"SAME-B", "SAME-D"} {
		if got := search(term, "1"); got["total"] != float64(0) || len(got["items"].([]any)) != 0 {
			t.Fatal("隐藏编号与陌生编号应相同", got)
		}
	}
	t.Logf("可见同名定义 %v，隐藏与未知各零条", defs)
}

func rulePayerTimeline129(t *testing.T) (*payrollCase, *queryManager, string, func(string, string) planBody) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "321 规则跨责任主体")
	x.permitPayroll()
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	q := h.create("PAY-Q-129", "CN", "legal_person")["id"].(string)
	x.declare226(q, "payroll")
	const code = "RULE-SPAN"
	group := x.payGroup(code, "CALENDAR", 10)
	def := group["definitionId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	move := func(from, payer string) planBody {
		t.Helper()
		group = x.b.call("POST", payrollAPI+"/groups", planBody{"id": group["id"], "expectedVersion": group["revision"], "from": from, "code": code, "name": "无人组", "definitionId": def, "employerId": payer, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
		return group
	}
	return x, m, q, move
}

func checkRuleCreatePreview321(t *testing.T, got planBody, want bool) bool {
	t.Helper()
	if !want {
		return got["allowed"] == false && len(got) == 1
	}
	rows, ok := got["sourceComponents"].([]any)
	return got["allowed"] == true && len(got) == 2 && ok && len(rows) == 1 && rows[0].(planBody)["purpose"] == "BASE_PAY"
}

func TestPayrollRuleProspectivePayer129(t *testing.T) {
	x, m, q, move := rulePayerTimeline129(t)
	const day, change, back = "2027-04-01", "2027-05-16", "2027-06-01"
	move(change, q)
	group := move(back, x.sample.entity)
	def := group["definitionId"].(string)
	preview := func(from string, want bool) {
		t.Helper()
		if got := rulePreview(m.clerk, def, day, from, "create", "", 200); !checkRuleCreatePreview321(t, got, want) {
			t.Fatal("应按拟日实际全期裁定可办", from, got)
		}
	}
	preview(back, true)
	preview(change, false)
	if got := m.clerk.call("GET", ruleAPI+"/definitions?businessAt="+change, nil, "", 200); got["total"] != float64(0) {
		t.Fatal("无人组改主体后原授权不能选择该定义", got)
	}
	cmd := planBody{"action": "create", "definitionId": def, "from": change, "elements": []planBody{{"id": foundation.NewID(), "code": "TRANSFER", "name": "跨组定额", "method": "FIXED", "proration": "NONE", "amount": "100"}}}
	m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 403)
	if got := ruleCounts(x); got != [3]int{} {
		t.Fatal(got)
	}
	// Issue Q on a real current attribution, then restore the P/Q/P timeline.
	group = move("2026-11-01", q)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	move("2026-11-01", x.sample.entity)
	preview(change, false)
	group = move("2026-11-01", q)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	move("2026-11-01", x.sample.entity)
	preview(change, true)
	created := m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	if got := ruleRows(t, m.clerk, def, day); len(got) != 0 {
		t.Fatal("未来头不应替代查询日空态", got)
	}
	if v := rulePreview(m.clerk, def, day, day, "insert", "", 200); v["programId"] != created["id"] || v["expectedRevision"] != created["revision"] {
		t.Fatal("已有未来头必须沿原号新增", v)
	}
	t.Logf("同组 %v 的 P/Q/P 为 %s / %s / %s，规则 %v，实写 %v", group["id"], x.sample.entity, q, x.sample.entity, created["revision"], ruleCounts(x))
}

func TestPayrollRuleFuturePayerReadRevoked129(t *testing.T) {
	x, m, q, move := rulePayerTimeline129(t)
	const day, change, back = "2027-04-01", "2027-05-16", "2027-06-01"
	// Q's earlier attribution lets the manager restore read access without
	// changing any group revision between preview and either save.
	const prior = "2026-11-02"
	qGroup := move(prior, q)
	move("2026-11-03", x.sample.entity)
	move(change, q)
	group := move(back, x.sample.entity)
	def := group["definitionId"].(string)
	start, err := time.ParseInLocation(time.DateOnly, prior, foundation.Shanghai)
	must(t, err)
	grantRead := func() string {
		t.Helper()
		return grantCalculationRoleFrom(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, &start, qGroup)
	}
	write := grantCalculationRoleFrom(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, &start, qGroup)
	read := grantRead()
	form := planBody{"action": "create", "definitionId": def, "from": day, "elements": []planBody{
		{"id": foundation.NewID(), "code": "FUTURE-Q", "name": "跨主体定额", "method": "FIXED", "proration": "NONE", "amount": "100"},
	}}
	preview := func(from string, allowed bool) {
		t.Helper()
		if got := rulePreview(m.clerk, def, day, from, "create", "", 200); !checkRuleCreatePreview321(t, got, allowed) {
			t.Fatal("首次规则应核实际生效日起的全部付款主体", from, got)
		}
	}
	preview(day, true)
	m.revoke(read)
	key := foundation.NewID()
	m.clerk.call("POST", ruleAPI, form, key, 403)
	if counts := ruleCounts(x); counts != [3]int{} {
		t.Fatal("仅撤未来 Q 的规则读后不得新增规则头、修订或成功回执", counts)
	}
	receipt := ruleAPI + "/receipts/" + key
	m.clerk.call("GET", receipt, nil, "", 404)
	preview(day, false)
	preview(back, true)
	restored := grantRead()
	preview(day, true)
	created := m.clerk.call("POST", ruleAPI, form, key, 200)
	replay := m.clerk.call("GET", receipt, nil, "", 200)
	result, _ := replay["result"].(planBody)
	if replay["requestId"] != key || created["from"] != day || created["revision"] == nil ||
		result["revision"] != created["revision"] || result["id"] != created["id"] || ruleCounts(x) != [3]int{1, 1, 1} {
		t.Fatal("只恢复 Q 读后，同表单原请求应产生唯一规则、修订和成功回执", created, replay, ruleCounts(x))
	}
	t.Logf("同组 %v 从 %s 起 P/Q/P 为 %s / %s / %s，Q 维护 %s 保留，仅读授予 %s 撤回，403 后三项为零。恢复读 %s，原请求 %s，规则 %v 修订 %v，实写 %v",
		group["id"], day, x.sample.entity, q, x.sample.entity, write, read, restored, key, created["id"], created["revision"], ruleCounts(x))
}

func TestPayrollRuleDeletionOriginalPayer129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 删除规则的历史付款主体")
	x.permitPayroll()
	const start, split, end = "2026-11-01", "2026-11-16", "2026-12-01"
	aGroup := x.payGroup("RULE-HISTORY-A", "CALENDAR", 10)
	def := aGroup["definitionId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	grantRead := func(group planBody) string {
		return grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	}
	grantWrite := func(group planBody) {
		grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	}
	grantRead(aGroup)
	grantWrite(aGroup)
	element := planBody{"id": foundation.NewID(), "code": "HISTORY", "name": "按期固定额", "method": "FIXED", "proration": "NONE", "amount": "120"}
	create := planBody{"action": "create", "definitionId": def, "from": start, "elements": []planBody{element}}
	v1 := m.clerk.call("POST", ruleAPI, create, foundation.NewID(), 200)
	id := v1["id"].(string)
	insert := planBody{"action": "insert", "id": id, "definitionId": def, "expectedRevision": v1["revision"], "from": split, "elements": []planBody{element}}
	key := foundation.NewID()
	v2 := m.clerk.call("POST", ruleAPI, insert, key, 200)
	newGroup := func(code, from string) planBody {
		t.Helper()
		return x.b.call("POST", payrollAPI+"/groups", planBody{"code": code, "name": code + "无人组", "from": from, "definitionId": def, "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	}
	bGroup := newGroup("RULE-HISTORY-B", split)
	bRead := grantRead(bGroup)
	grantWrite(bGroup)
	v3 := m.clerk.call("POST", ruleAPI, planBody{"action": "insert", "id": id, "definitionId": def, "expectedRevision": v2["revision"], "from": end, "elements": []planBody{element}}, foundation.NewID(), 200)
	cGroup := newGroup("RULE-HISTORY-C", end)
	cRead := grantRead(cGroup)
	grantWrite(cGroup)
	del := planBody{"action": "delete", "id": id, "definitionId": def, "expectedRevision": v3["revision"], "sourceRevision": v2["revision"], "from": split}
	delKey := foundation.NewID()
	log := m.clerk.call("POST", ruleAPI, del, delKey, 200)
	if log["deleted"] != true || log["previousRevision"] != v3["revision"] || log["sourceRevision"] != v2["revision"] || log["operator"] != m.account || log["from"] != split || log["until"] != end {
		t.Fatal("登记前版应是 V3", log)
	}
	m.revoke(cRead)
	original := func(value planBody, status int) planBody {
		t.Helper()
		return m.clerk.call("GET", ruleAPI+"/"+id+"/revisions/"+value["revision"].(string), nil, "", status)
	}
	check := func(status int) {
		t.Helper()
		for _, item := range []struct {
			value, command planBody
			key            string
		}{{v2, insert, key}, {log, del, delKey}} {
			row := original(item.value, status)
			got := m.clerk.call("POST", ruleAPI, item.command, item.key, status)
			receipt := m.clerk.call("GET", ruleAPI+"/receipts/"+item.key, nil, "", status)
			if status == 200 {
				for _, v := range []planBody{row, got, receipt["result"].(planBody)} {
					if v["from"] != split || v["until"] != end {
						t.Fatal("原件、重送与回执应还原被删段，不能扩大为恢复影响范围", v)
					}
					if v["deleted"] == true {
						if v["operator"] != m.account || v["sourceRevision"] != v2["revision"] {
							t.Fatal("删除日志未携带办理人和确切前像", v)
						}
						if source := m.clerk.call("GET", ruleAPI+"/"+id+"/revisions/"+v["sourceRevision"].(string), nil, "", 200); source["revision"] != v2["revision"] || source["from"] != split {
							t.Fatal("按删除日志无法查回所删行", source)
						}
					}
					if v["revision"] != item.value["revision"] || v["previousRevision"] == v3["revision"] {
						t.Fatal("原件不可泄露未获权的远期登记头", v)
					}
				}
			}
		}
	}
	original(v3, 404)
	check(200)
	original(v1, 200)
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	q := h.create("HISTORY-Q-129", "CN", "legal_person")["id"].(string)
	x.declare226(q, "payroll")
	newB := x.b.call("POST", payrollAPI+"/groups", planBody{"id": bGroup["id"], "expectedVersion": bGroup["revision"], "code": "RULE-HISTORY-B", "name": "追溯改归 Q 的无人组", "from": split, "definitionId": def, "employerId": q, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	check(200)
	original(v1, 404)
	m.revoke(bRead)
	grantRead(newB)
	check(404)
	original(v1, 200)
	if counts := ruleCounts(x); counts != [3]int{1, 4, 4} {
		t.Fatal("历史与同键查回不能写入", counts)
	}
	t.Logf("原 P %s，追溯 Q %s，组 %v，V1 %v，V2 %v，V3 %v，删除 %v，旧键 %s / %s", x.sample.entity, q, bGroup["id"], v1["revision"], v2["revision"], v3["revision"], log["revision"], key, delKey)
}

func TestPayrollPayerHistoryFollowsOriginalScope129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 主体开关历史组范围")
	x.permitPayroll()
	const day = "2027-04-01"
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	q := h.create("PAYER-Q129", "CN", "legal_person")["id"].(string)
	x.declare226(q, "payroll")
	groupA := x.payGroup("OPTION-A", "CALENDAR", 10)
	groupB := x.payGroup("OPTION-B", "CALENDAR", 10)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA, groupB)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, groupA, groupB)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA)
	base := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	rev := func(v planBody) string { return base + "/revisions/" + v["revision"].(string) }
	save := func(previous planBody, value bool) planBody {
		form := planBody{"from": day, "eligibilityOverride": value}
		if previous != nil {
			form["expectedRevision"] = previous["revision"]
		}
		return x.b.call("POST", base, form, foundation.NewID(), 200)
	}
	first := save(nil, true)
	second := save(first, false)
	removed := x.b.call("POST", base, planBody{"from": day, "delete": true, "expectedRevision": second["revision"]}, foundation.NewID(), 200)
	active := save(removed, true)
	move := func(payer string) {
		groupB = x.b.call("POST", payrollAPI+"/groups", planBody{"id": groupB["id"], "expectedVersion": groupB["revision"], "from": day, "code": "OPTION-B", "name": "追溯变更的组", "definitionId": groupB["definitionId"], "employerId": payer, "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	}
	move(q)
	for _, v := range []planBody{first, second, removed} {
		m.clerk.call("GET", rev(v), nil, "", 404)
		x.b.call("GET", rev(v), nil, "", 200)
	}
	for _, path := range []string{base + "?businessAt=" + day, rev(active)} {
		got := m.clerk.call("GET", path, nil, "", 200)
		if got["revision"] != active["revision"] || got["previousRevision"] != nil {
			t.Fatal("当前可读不得带出无权历史修订", got)
		}
	}
	changed := save(active, false)
	move(x.sample.entity)
	m.clerk.call("GET", rev(changed), nil, "", 404)
	original := m.clerk.call("GET", rev(active), nil, "", 200)
	if original["eligibilityOverride"] != true || original["previousRevision"] != nil {
		t.Fatal("更正时仅甲组有权，后续追溯不应改写", original)
	}
	t.Logf("甲乙原号 %v / %v，删除 %v，甲组原号 %v，当前 %v", first["revision"], second["revision"], removed["revision"], active["revision"], changed["revision"])
}

func TestPayrollRuleInsertLosesRead321(t *testing.T) {
	x, m, q, move := rulePayerTimeline129(t)
	const prior, apr, may, jun = "2026-11-02", "2027-04-01", "2027-05-01", "2027-06-01"
	qGroup := move(prior, q)
	move("2026-11-03", x.sample.entity)
	group := move(may, q)
	def := group["definitionId"].(string)
	start, err := time.ParseInLocation(time.DateOnly, prior, foundation.Shanghai)
	must(t, err)
	read := grantCalculationRoleFrom(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, &start, qGroup)
	grantCalculationRoleFrom(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, &start, qGroup)
	item := planBody{"id": foundation.NewID(), "code": "PS", "name": "制度甲", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR"}
	basic := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+apr, nil, "", 200)
	id := component210(basic["record"].(planBody), "BASIC")["id"]
	item["sourceComponentId"] = id
	cmd := planBody{"definitionId": def, "from": apr, "action": "create", "elements": []planBody{item}}
	first := m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	alt := fixed210("DIFF", "次月乙", "300", "MONTH")
	x.b.call("POST", plans210, newPlan210("OTHER", planBody{"mode": "ENTERPRISE"}, alt), foundation.NewID(), 200)
	cmd["id"], cmd["from"], cmd["action"], cmd["expectedRevision"] = first["id"], may, "insert", first["revision"]
	item["sourceComponentId"] = alt["id"]
	next := m.clerk.call("POST", ruleAPI, cmd, foundation.NewID(), 200)
	cmd["from"], cmd["expectedRevision"] = jun, next["revision"]
	preview := func() planBody { return rulePreview(m.clerk, def, apr, jun, "insert", "", 200) }
	before := preview()
	if before["allowed"] != true || len(before["sourceComponents"].([]any)) != 2 || ruleRows(t, m.clerk, def, jun)[0]["revision"] != next["revision"] {
		t.Fatal("拟日原版和获权候选不符", before)
	}
	m.revoke(read)
	if got := ruleRows(t, m.clerk, def, apr); len(got) != 1 || got[0]["revision"] != first["revision"] || got[0]["elements"].([]any)[0].(planBody)["sourceComponentId"] != id {
		t.Fatal("本期甲应可读", got)
	}
	if got := preview(); got["allowed"] != false || len(got) != 1 {
		t.Fatal("已失拟日权限仍披露候选或头", got)
	}
	m.clerk.call("GET", ruleAPI+"?definitionId="+def+"&businessAt="+jun, nil, "", 404)
	key := foundation.NewID()
	counts := ruleCounts(x)
	m.clerk.call("POST", ruleAPI, cmd, key, 403)
	m.clerk.call("GET", ruleAPI+"/receipts/"+key, nil, "", 404)
	if counts != ruleCounts(x) {
		t.Fatal("撤权后旧表单新增成功写入")
	}
	t.Log("仅撤后段读，四五月修订及零新增对照", first["revision"], next["revision"], counts)
}
