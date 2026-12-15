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
		return u.b.call("POST", path, planBody{"groupId": u.g["id"], "month": "2027-04", "payDate": prev["payDate"], "expectedVersion": prev["revision"], "excludedElements": ids}, key, status)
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
	cleared := save(adjusted, []any{}, f.NewID(), 200)
	if len(get()["excludedElements"].([]any)) != 0 || cleared["payDate"] != "2027-05-11" {
		t.Fatal(cleared)
	}
	t.Log("两段规则、原日历、排除、调日、清空", first["revision"], second["revision"], u.cal["revision"], saved["revision"], adjusted["revision"], cleared["revision"])
}
