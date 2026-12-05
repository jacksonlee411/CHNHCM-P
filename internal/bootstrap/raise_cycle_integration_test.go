//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

const raisePath = "/api/v1/compensation/raise-cycles"

func springRaise(assignment, measure, reference string) planBody {
	return planBody{
		"policy":      planBody{"name": "春季调薪", "effectiveDate": "2027-04-01", "fiscalFrom": "2027-01-01", "fiscalThrough": "2027-12-31", "openDate": "1900-01-01", "closeDate": "9999-12-31"},
		"pools":       []planBody{{"reference": reference, "measure": measure, "fundedCents": 500000}},
		"assignments": []string{assignment},
	}
}
func raiseParts(reference string) []planBody {
	return []planBody{{"reason": "绩效加薪", "monthlyCents": 30000, "reference": reference}, {"reason": "普调", "monthlyCents": 20000, "reference": reference}}
}
func TestSpringRaiseWorksheet(t *testing.T) {
	x := newPayrollPlan(t, "MONTH", "沈妍", "", false)
	base := x.award("FIRST", "2026-11-01", "10000", nil)
	side := x.secondPost("2027-03-01")
	key := f.NewID()
	create := springRaise(x.id, "FISCAL", "FY27-春调")
	rec := x.b.call("POST", raisePath, create, key, 200)
	if retry := x.b.call("POST", raisePath, create, key, 200); !reflect.DeepEqual(rec, retry) {
		t.Fatal("同号建册", retry, rec)
	}
	changed := springRaise(x.id, "FISCAL", "另一次拨付")
	if conflict := x.b.call("POST", raisePath, changed, key, 409); conflict["code"] != "COMMAND_REUSE" {
		t.Fatal("原号异内容", conflict)
	}
	path := raisePath + "/" + rec["cycleId"].(string)
	sheet := x.b.call("GET", path, nil, "", 200)
	lines := sheet["lines"].([]any)
	if len(lines) != 1 {
		t.Fatal("冻结范围", lines)
	}
	l := lines[0].(planBody)
	b := l["basis"].(planBody)
	if l["assignmentId"] == side.id || l["assignmentId"] != x.id || b["baseRevision"] != base["revision"] || b["monthlyCents"] != 1000000.0 {
		t.Fatal("参调任职与原基薪", l)
	}
	draft := planBody{"lineId": l["id"], "parts": raiseParts("FY27-春调")}
	for range 2 {
		preview := x.b.call("POST", path+"/preview", draft, "", 200)
		if preview["newMonthlyCents"] != 1050000.0 || preview["fiscalCents"] != 450000.0 || preview["annualCents"] != 600000.0 {
			t.Fatal("九个财月与十二个等额月", preview)
		}
	}
	if after := x.b.call("GET", path, nil, "", 200); !reflect.DeepEqual(after, sheet) {
		t.Fatal("重开后预算或冻结版本变化", after)
	}
	if x.f.scalar("SELECT count(*) FROM compensation.raise_receipt") != 1 || x.f.scalar("SELECT count(*) FROM compensation.award_revision") != 1 {
		t.Fatal("试算新增办理结果")
	}
	x.award("ADJUST", "2027-02-01", "10100", nil)
	after := x.b.call("GET", path, nil, "", 200)
	if !reflect.DeepEqual(sheet, after) {
		t.Fatal("后补工资覆盖已冻结依据", after)
	}
	x.b.call("POST", raisePath, springRaise(x.id, "ANNUAL", "FY27-春调"), f.NewID(), 409)
	if x.f.scalar("SELECT count(*) FROM compensation.raise_cycle") != 1 {
		t.Fatal("拨付原号重复使用")
	}
	x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='raise.read'", x.b.subject)
	x.b.call("GET", path, nil, "", 403)
	x.b.call("GET", "/api/v1/compensation/raise-receipts/"+key, nil, "", 403)
	x.b.call("POST", path+"/preview", draft, "", 403)
}
