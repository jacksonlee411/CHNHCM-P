//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollCalendarChoices321(t *testing.T) {
	u := newUnitPayroll321(t, "321 按整月核排除")
	const path = payrollAPI + "/member-calendars"
	route := path + "/exclusion-candidates?groupId=" + u.g["id"].(string) + "&month="
	get := func() planBody { t.Helper(); return u.b.call("GET", route+"2027-04", nil, "", 200) }
	u.clerk.clerk.call("GET", route+"2027-04", nil, "", 403)
	u.b.call("GET", route+"2027-13", nil, "", 422)
	periods := u.f.scalar("SELECT count(*) FROM payroll.pay_period")
	if v := u.b.call("GET", route+"2027-05", nil, "", 200); v["expectedVersion"] != nil || len(v["items"].([]any)) != 0 || u.f.scalar("SELECT count(*) FROM payroll.pay_period") != periods {
		t.Fatal(v)
	}
	meal, sub := fixed321("MEAL", "100"), fixed321("SUB", "50")
	first := u.rule(nil, start321, 200, meal)
	second := u.rule(first, middle321, 200, meal, sub)
	got := get()
	items := got["items"].([]any)
	if len(items) != 3 || got["expectedVersion"] != u.cal["revision"] {
		t.Fatal(got)
	}
	for i, item := range items {
		v := item.(planBody)
		if v["editable"] != true || v["programId"] != first["id"] || i == 0 && (v["from"] != start321 || v["until"] != middle321 || v["revision"] != first["revision"]) || i > 0 && (v["from"] != middle321 || v["until"] != "2027-05-01" || v["revision"] != second["revision"]) {
			t.Fatal(item)
		}
	}
	counts := func() [2]int {
		return [2]int{u.f.scalar("SELECT count(*) FROM payroll.calendar_revision"), u.f.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE operation='calendar'")}
	}
	save := func(prev planBody, ids []any, key string, status int) planBody {
		t.Helper()
		adjustment, _ := prev["adjustment"].(string)
		return u.b.call("POST", path, planBody{"groupId": u.g["id"], "month": "2027-04", "payDate": prev["payDate"], "adjustment": adjustment, "expectedVersion": prev["revision"], "excludedElements": ids}, key, status)
	}
	before := counts()
	// Only the processing list changes, not the calendar's optimistic lock.
	latest := u.rule(second, middle321, 200, meal)
	save(u.cal, []any{sub["id"]}, f.NewID(), 422)
	save(u.cal, []any{meal["id"], meal["id"]}, f.NewID(), 422)
	if counts() != before || len(get()["items"].([]any)) != 2 {
		t.Fatal(counts(), before)
	}
	key := f.NewID()
	ids := []any{meal["id"]}
	saved := save(u.cal, ids, key, 200)
	after := counts()
	save(u.cal, []any{}, key, 409)
	save(u.cal, ids, f.NewID(), 409)
	if replay := save(u.cal, ids, key, 200); replay["revision"] != saved["revision"] || counts() != after {
		t.Fatal(replay)
	}
	if v := get(); !reflect.DeepEqual(v["excludedElements"], ids) || v["expectedVersion"] != saved["revision"] {
		t.Fatal(v)
	}
	u.rule(latest, middle321, 409, sub)
	// A second group consumes both revisions but is outside the reader's scope.
	other := u.payGroup("OTHER-321", "CALENDAR", 10)
	if other["definitionId"] != u.g["definitionId"] {
		t.Fatal(other)
	}
	hidden := get()
	if len(hidden["items"].([]any)) != 0 || !reflect.DeepEqual(hidden["excludedElements"], ids) {
		t.Fatal(hidden)
	}
	save(saved, []any{}, f.NewID(), 403)
	read := grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	if v := get(); len(v["items"].([]any)) != 2 {
		t.Fatal(v)
	}
	u.clerk.cmd(u.clerk.root, a.ManagementCommand{Operation: "grant.revoke", Subject: u.b.subject, ID: read, Revision: 1}, 200)
	save(saved, []any{}, f.NewID(), 403)
	if counts() != after {
		t.Fatal(counts(), after)
	}
	adjusted := u.memberCalendar(u.g, "2027-04", "2027-05-11", "测试调整", saved["revision"].(string))
	if !reflect.DeepEqual(adjusted["excludedElements"], ids) {
		t.Fatal(adjusted)
	}
	after = counts()
	save(saved, ids, f.NewID(), 409)
	if v := get(); v["expectedVersion"] != adjusted["revision"] || counts() != after {
		t.Fatal(v)
	}
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	save(planBody{"revision": adjusted["revision"], "payDate": adjusted["payDate"]}, []any{}, f.NewID(), 422)
	if counts() != after {
		t.Fatal("缺少调日依据不得新增日历或回执")
	}
	cleared := save(adjusted, []any{}, f.NewID(), 200)
	current := get()
	if len(current["excludedElements"].([]any)) != 0 || cleared["payDate"] != "2027-05-11" || cleared["adjustment"] != "测试调整" || current["expectedVersion"] != cleared["revision"] || counts() != [2]int{after[0] + 1, after[1] + 1} {
		t.Fatal(cleared)
	}
	t.Log("两段规则、原日历、排除、调日、清空", first["revision"], second["revision"], u.cal["revision"], saved["revision"], adjusted["revision"], cleared["revision"])
}

// The calendar remains the same while the group moves to another definition.
// Retaining an old exclusion is legal, dropping it alongside an allowed edit is not.
func TestPayrollCalendarRetainedExclusion321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 换定义后保留日历排除")
	x.permitPayroll()
	group := x.payGroup("PG-KEEP", "CALENDAR", 10)
	m := newQueryManager(x.f, x.sample.bu)
	const path = payrollAPI + "/member-calendars"
	candidates := path + "/exclusion-candidates?groupId=" + group["id"].(string) + "&month=2027-04"
	get := func() planBody { t.Helper(); return x.b.call("GET", candidates, nil, "", 200) }
	maintain := func(g planBody) string {
		return grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	}
	read := func(g planBody) {
		grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	}
	create := func(g, item planBody) planBody {
		t.Helper()
		return x.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": g["definitionId"], "from": start321, "elements": []planBody{item}}, f.NewID(), 200)
	}
	read(group)
	write := maintain(group)
	meal, extra := fixed321("KEEP", "100"), fixed321("ADD", "50")
	create(group, meal)
	cal := x.b.call("POST", path, planBody{"groupId": group["id"], "month": "2027-04", "payDate": "", "excludedElements": []any{meal["id"]}}, f.NewID(), 200)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: x.b.subject, ID: write, Revision: 1}, 200)
	if v := get()["items"].([]any); len(v) != 1 || v[0].(planBody)["editable"] != false {
		t.Fatal(v)
	}
	save := func(ids []any, status int) planBody {
		t.Helper()
		return x.b.call("POST", path, planBody{"groupId": group["id"], "month": "2027-04", "payDate": "", "expectedVersion": cal["revision"], "excludedElements": ids}, f.NewID(), status)
	}
	save([]any{}, 403)
	def := x.b.call("POST", payrollAPI+"/definitions", planBody{"from": "2026-11-01", "code": "NEW-321", "name": "另一计薪定义", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
	changed := x.b.call("POST", payrollAPI+"/groups", planBody{"id": group["id"], "expectedVersion": group["revision"], "from": "2026-11-01", "code": "PG-KEEP", "name": "保留原排除", "definitionId": def["id"], "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
	read(changed)
	maintain(changed)
	create(changed, extra)
	view := get()
	items := view["items"].([]any)
	if view["expectedVersion"] != cal["revision"] || !reflect.DeepEqual(view["excludedElements"], []any{meal["id"]}) || len(items) != 1 || items[0].(planBody)["id"] != extra["id"] || items[0].(planBody)["editable"] != true {
		t.Fatal(view)
	}
	count := func() int { return x.f.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE operation='calendar'") }
	before := count()
	save([]any{extra["id"]}, 403)
	if count() != before || get()["expectedVersion"] != cal["revision"] {
		t.Fatal("不可修改的日历排除被移除")
	}
	newCal := save([]any{meal["id"], extra["id"]}, 200)
	if len(newCal["excludedElements"].([]any)) != 2 || count() != before+1 {
		t.Fatal(newCal)
	}
	t.Log("原组、定义变化、保留排除后日历", group["revision"], changed["revision"], newCal["revision"])
}

// Both groups share the definition. The second joins after the first revision,
// so the calendar owner can read only the first half of the processing list.
func TestPayrollPayerAndCalendarPartialRead321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 主体和日历的部分规则读")
	x.permitPayroll()
	const first, change = "2026-11-01", "2026-11-16"
	left := x.payGroup("PART-L", "CALENDAR", 10)
	def := left["definitionId"]
	right := x.b.call("POST", payrollAPI+"/groups", planBody{"code": "PART-R", "name": "同定义下半月组", "from": change, "definitionId": def, "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
	m := newQueryManager(x.f, x.sample.bu)
	for _, g := range []struct {
		subject string
		groups  []planBody
	}{{x.b.subject, []planBody{left}}, {m.account, []planBody{left, right}}} {
		grantCalculationRole(m, g.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g.groups...)
		grantCalculationRole(m, g.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g.groups...)
	}
	path := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	prior := m.clerk.call("POST", path, planBody{"eligibilityOverride": true}, f.NewID(), 200)
	if prior["from"] != "1900-01-01" {
		t.Fatal(prior)
	}
	head := m.clerk.call("POST", path, planBody{"from": change, "eligibilityOverride": false, "expectedRevision": prior["revision"]}, f.NewID(), 200)
	context := path + "/maintenance-context?from=1900-01-01&action=save"
	v := x.b.call("GET", context, nil, "", 200)
	if v["allowed"] != false || v["expectedRevision"] != nil || v["target"].(planBody)["revision"] != prior["revision"] {
		t.Fatal(v)
	}
	correction := planBody{"from": "1900-01-01", "eligibilityOverride": false, "expectedRevision": head["revision"]}
	x.b.call("POST", path, correction, f.NewID(), 403)
	result := m.clerk.call("POST", path, correction, f.NewID(), 200)
	if result["sourceRevision"] != prior["revision"] || result["previousRevision"] != head["revision"] {
		t.Fatal(result)
	}
	history := x.b.call("GET", path+"/changes", nil, "", 200)["items"].([]any)
	if len(history) != 2 || history[0].(planBody)["sourceRevision"] != prior["revision"] || history[0].(planBody)["previousRevision"] != nil || history[1].(planBody)["revision"] != prior["revision"] {
		t.Fatal(history)
	}
	shared, only := fixed321("ALL", "100"), fixed321("EARLY", "50")
	shared["name"], only["name"] = "岗位津贴", "岗位津贴"
	v1 := m.clerk.call("POST", ruleAPI, planBody{"action": "create", "definitionId": def, "from": first, "elements": []planBody{shared, only}}, f.NewID(), 200)
	m.clerk.call("POST", ruleAPI, planBody{"action": "insert", "definitionId": def, "id": v1["id"], "expectedRevision": v1["revision"], "from": change, "elements": []planBody{shared}}, f.NewID(), 200)
	const cal = payrollAPI + "/member-calendars"
	route := cal + "/exclusion-candidates?groupId=" + left["id"].(string) + "&month=2026-11"
	choices := x.b.call("GET", route, nil, "", 200)["items"].([]any)
	if len(choices) != 2 {
		t.Fatal(choices)
	}
	want := map[string]string{shared["id"].(string): "ALL", only["id"].(string): "EARLY"}
	for _, choice := range choices {
		item := choice.(planBody)
		id := item["id"].(string)
		code, ok := want[id]
		if !ok || item["code"] != code || item["name"] != "岗位津贴" ||
			item["revision"] != v1["revision"] || item["from"] != first || item["until"] != change || item["editable"] != (item["id"] == only["id"]) {
			t.Fatal(choice)
		}
		delete(want, id)
	}
	save := func(id any, status int) planBody {
		t.Helper()
		return x.b.call("POST", cal, planBody{"groupId": left["id"], "month": "2026-11", "payDate": "", "excludedElements": []any{id}}, f.NewID(), status)
	}
	save(shared["id"], 403)
	if x.f.scalar("SELECT count(*) FROM payroll.calendar_revision") != 0 || x.f.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE operation='calendar'") != 0 {
		t.Fatal("缺下半月规则读不得新增日历或回执")
	}
	allowed := save(only["id"], 200)
	if !reflect.DeepEqual(allowed["excludedElements"], []any{only["id"]}) {
		t.Fatal(allowed)
	}
	t.Log("首次默认、不可见头、可见更正、同号受限、同名另号排除", prior["revision"], head["revision"], result["revision"], shared["id"], only["id"], allowed["revision"])
	// A deleted calendar is still the optimistic head and retains the original
	// exclusion. A lost response can be recovered even after re-creation.
	key := f.NewID()
	remove := planBody{"groupId": left["id"], "month": "2026-11", "payDate": allowed["payDate"], "expectedVersion": allowed["revision"], "delete": true}
	gone := x.b.call("POST", cal, remove, key, 200)
	after := x.b.call("GET", route, nil, "", 200)
	if gone["deleted"] != true || gone["revision"] == allowed["revision"] ||
		after["expectedVersion"] != gone["revision"] || !reflect.DeepEqual(after["excludedElements"], allowed["excludedElements"]) {
		t.Fatal(gone, after)
	}
	receipt := payrollAPI + "/setup-receipts/" + key
	original := x.b.call("GET", receipt, nil, "", 200)
	if original["operation"] != "calendar" || original["target"] != allowed["id"] || original["revision"] != gone["revision"] {
		t.Fatal(original)
	}
	rebuild := planBody{"groupId": left["id"], "month": "2026-11", "payDate": allowed["payDate"], "expectedVersion": allowed["revision"]}
	x.b.call("POST", cal, rebuild, f.NewID(), 409)
	rebuild["expectedVersion"] = after["expectedVersion"]
	rebuilt := x.b.call("POST", cal, rebuild, f.NewID(), 200)
	if rebuilt["deleted"] == true || rebuilt["id"] != allowed["id"] || rebuilt["revision"] == gone["revision"] ||
		!reflect.DeepEqual(rebuilt["excludedElements"], allowed["excludedElements"]) {
		t.Fatal(rebuilt)
	}
	if got := x.b.call("GET", receipt, nil, "", 200); !reflect.DeepEqual(got, original) ||
		x.f.scalar("SELECT count(*) FROM payroll.calendar_revision") != 3 ||
		x.f.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE operation='calendar'") != 3 {
		t.Fatal(got)
	}
	t.Log("按删除回执找回、沿用原排除重建", gone["revision"], rebuilt["revision"])
}
