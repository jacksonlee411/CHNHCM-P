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
	u.clerk.revoke(read)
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
	m.revoke(write)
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
