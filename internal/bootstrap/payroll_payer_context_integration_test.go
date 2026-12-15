//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollPayerContext321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 主体资格追溯办理")
	x.permitPayroll()
	g := x.payGroup("FLAG-321", "CALENDAR", 10)
	m := newQueryManager(x.f, x.sample.bu)
	payer := x.sample.entity
	path := payrollAPI + "/payers/" + payer + "/eligibility-override"
	read := grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	const apr, may, initial = "2027-04-01", "2027-05-01", "1900-01-01"
	preview := func(from, action string, want int) planBody {
		t.Helper()
		return m.clerk.call("GET", path+"/maintenance-context?from="+from+"&action="+action, nil, "", want)
	}
	defaults := func(v planBody, allowed bool, head any) {
		t.Helper()
		target := v["target"].(planBody)
		if len(target) != 3 || target["payerId"] != payer || target["eligibilityOverride"] != false || v["allowed"] != allowed || v["expectedRevision"] != head {
			t.Fatal("空段和实际登记须区分", v)
		}
	}
	defaults(preview(apr, "save", 200), false, nil)
	preview(initial, "save", 404)
	maintain := grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	first := preview(initial, "save", 200)
	defaults(first, true, nil)
	if first["defaultEffectiveDate"] != initial || len(first["allowedValues"].([]any)) != 2 {
		t.Fatal(first)
	}
	preview(apr, "other", 422)
	write := func(day string, value bool, prev planBody) planBody {
		t.Helper()
		req := planBody{"from": day, "eligibilityOverride": value}
		if prev != nil {
			req["expectedRevision"] = prev["revision"]
		}
		return m.clerk.call("POST", path, req, f.NewID(), 200)
	}
	counts := func(want int) {
		t.Helper()
		for _, table := range []string{"calculation_payer_option", "calculation_payer_receipt"} {
			if got := x.f.scalar("SELECT count(*) FROM payroll."+table+" WHERE instance_id=$1 AND payer_id=$2", x.f.instance, payer); got != want {
				t.Fatal(table, got, want)
			}
		}
	}
	counts(0)
	future := write(may, false, nil)
	if future["action"] != "create" || future["operator"] != m.account || future["recordedAt"] == nil || future["eligibilityOverride"] != false {
		t.Fatal(future)
	}
	defaults(preview(apr, "save", 200), true, future["revision"])
	preview(initial, "save", 404)
	m.clerk.call("POST", path, planBody{"from": initial, "expectedRevision": future["revision"], "eligibilityOverride": true}, f.NewID(), 403)
	counts(1)
	original := write(apr, true, future)
	head := write(may, true, original)
	now := preview(apr, "save", 200)
	if now["target"].(planBody)["revision"] != original["revision"] || now["expectedRevision"] != head["revision"] || !reflect.DeepEqual(now["allowedValues"], []any{false}) {
		t.Fatal(now)
	}
	key := f.NewID()
	req := planBody{"from": apr, "delete": true, "expectedRevision": head["revision"]}
	receipt := path + "/receipts/" + key
	m.clerk.call("GET", receipt, nil, "", 404)
	deleted := m.clerk.call("POST", path, req, key, 200)
	if deleted["sourceRevision"] != original["revision"] || deleted["previousRevision"] != head["revision"] || deleted["action"] != "delete" {
		t.Fatal(deleted)
	}
	m.clerk.call("POST", path, planBody{"from": apr, "expectedRevision": head["revision"], "eligibilityOverride": false}, f.NewID(), 409)
	m.clerk.call("POST", path, planBody{"from": may, "delete": true, "expectedRevision": head["revision"]}, key, 409)
	x.b.call("GET", receipt, nil, "", 404)
	m.clerk.call("GET", payrollAPI+"/payers/"+f.NewID()+"/eligibility-override/receipts/"+key, nil, "", 404)
	counts(4)
	defaults(preview(apr, "save", 200), true, deleted["revision"])
	preview(initial, "save", 404)
	rebuilt := write(apr, true, deleted)
	if rebuilt["action"] != "insert" || rebuilt["sourceRevision"] != nil {
		t.Fatal(rebuilt)
	}
	newer := write(may, false, rebuilt)
	corrected := write(apr, false, newer)
	if corrected["action"] != "correct" || corrected["sourceRevision"] != rebuilt["revision"] || corrected["previousRevision"] != newer["revision"] {
		t.Fatal(corrected)
	}
	restored := write(apr, true, corrected)
	d := m.clerk.call("POST", path, planBody{"from": may, "delete": true, "expectedRevision": restored["revision"]}, f.NewID(), 200)
	view := preview(may, "save", 200)
	target := view["target"].(planBody)
	if d["sourceRevision"] != newer["revision"] || target["from"] != apr || target["eligibilityOverride"] != true || target["revision"] != restored["revision"] || view["expectedRevision"] != d["revision"] {
		t.Fatal(view, d)
	}
	if v := preview(may, "delete", 200); v["allowed"] != false || v["expectedRevision"] != nil || v["allowedValues"] != nil {
		t.Fatal(v)
	}
	changes := x.b.call("GET", path+"/changes", nil, "", 200)["items"].([]any)
	if len(changes) != 9 || !reflect.DeepEqual(changes[5], deleted) {
		t.Fatal(changes)
	}
	for _, v := range []any{
		m.clerk.call("GET", receipt, nil, "", 200)["result"],
		x.b.call("GET", path+"/revisions/"+deleted["revision"].(string), nil, "", 200),
		m.clerk.call("POST", path, req, key, 200),
	} {
		if !reflect.DeepEqual(v, deleted) {
			t.Fatal(v, deleted)
		}
	}
	oldForm := planBody{"from": may, "expectedRevision": d["revision"], "eligibilityOverride": false}
	m.revoke(maintain)
	if v := preview(may, "save", 200); v["allowed"] != false || v["expectedRevision"] != nil {
		t.Fatal(v)
	}
	m.clerk.call("POST", path, oldForm, f.NewID(), 403)
	m.clerk.call("GET", receipt, nil, "", 200)
	grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	m.revoke(read)
	preview(may, "save", 404)
	m.clerk.call("GET", receipt, nil, "", 404)
	m.clerk.call("POST", path, oldForm, f.NewID(), 403)
	if got := m.clerk.call("GET", path+"/changes", nil, "", 200)["items"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	counts(9)
	t.Logf("四月 %v 五月 %v 删除 %v 重建 %v 恢复 %v", original["revision"], head["revision"], deleted["revision"], rebuilt["revision"], d["revision"])
}
