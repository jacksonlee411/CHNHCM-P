//go:build integration

package bootstrap_test

import (
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The first group owns active days before the first payable day. Every entry
// must use that calendar and the same confirmed zero-day absence revision.
func TestPayrollCalendarAcrossEntries036(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	early, late := x.payGroup("EARLY", "CALENDAR", 10), x.payGroup("LATE", "CALENDAR", 10)
	next := x.membership(late, "2027-04-15", "四月后段", "")
	x.membership(early, "2027-04-01", "四月前段", next["revision"].(string))
	first := x.memberCalendar(early, "2027-04", "", "", "")
	period := x.memberCalendar(late, "2027-04", "", "", "")["periodId"].(string)
	x.award("FIRST", "2027-04-21", "8000", nil)
	x.mapping(1, "")
	absence := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month=2027-04", planBody{"days": 0, "dates": []string{}}, f.NewID(), 200)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "2666.67", "0")
	settlement := x.term + "/settlement"
	candidate := x.b.call("POST", settlement+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
	sealed := x.b.call("POST", settlement+"/confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
	trial := x.run(period, f.NewID())
	if trial["absenceRevision"] != absence["revision"] || trial["gross"] != "2666.67" {
		t.Fatal("缺勤采用或原金额不符", trial)
	}
	assertStatus := func(status string, canRun, review bool) {
		t.Helper()
		original := x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
		desk := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
		history := x.b.call("GET", x.term, nil, "", 200)["trials"].([]any)[0].(planBody)
		for _, r := range []planBody{original, desk["latest"].(planBody), history} {
			if r["id"] != trial["id"] || r["status"] != status {
				t.Fatalf("原号、最近或跨期历史状态不同 %v", r)
			}
		}
		view := x.b.call("GET", settlement+"?periodId="+period, nil, "", 200)
		if desk["canRun"] != canRun || view["needsReview"] != review || sealed["grossCents"] != 266667.0 || original["gross"] != trial["gross"] {
			t.Fatal("工作台、封存或原金额不符", desk["canRun"], view["needsReview"])
		}
	}
	assertStatus("READY", true, false)
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": early["id"], "month": "2027-04", "expectedVersion": first["revision"], "payDate": first["payDate"], "delete": true}, f.NewID(), 200)
	assertStatus("STALE", false, true)
	before := x.f.scalar("SELECT count(*) FROM payroll.trial")
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	x.b.call("POST", settlement+"/prepare", planBody{"periodId": period}, f.NewID(), 409)
	if before != x.f.scalar("SELECT count(*) FROM payroll.trial") {
		t.Fatal("缺少必需日历时产生了新试算")
	}
	// Earlier binaries could leave READY in storage. The read itself must check the calendar.
	x.f.exec("UPDATE payroll.trial SET status='READY' WHERE id=$1", trial["id"])
	assertStatus("STALE", false, true)
}

func TestPayrollPayerPurposeAtGrantStart036(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	group := x.payGroup("PAY", "CALENDAR", 10)
	m := x.newPeriodClerk()
	role := m.payrollRole("按计薪归属查询", "payroll.read")
	path := "/api/v1/legal-entities/" + x.sample.entity + "/purposes"
	view := x.b.call("GET", path, nil, "", 200)
	for _, v := range view["rows"].([]any) {
		r := v.(planBody)
		if r["role"] == "payroll" && r["kind"] == "declaration" {
			r["until"] = "2027-05-01"
			x.b.call("POST", path, planBody{"expectedVersion": view["version"], "row": r}, f.NewID(), 200)
			break
		}
	}
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
	for _, tc := range []struct {
		day           string
		choices, save int
	}{{"2027-04-30", 1, 200}, {"2027-05-01", 0, 400}} {
		from, err := time.ParseInLocation(time.DateOnly, tc.day, f.Shanghai)
		must(t, err)
		res := m.root.call("POST", "/api/v1/access/scope-candidates", a.ScopeSearch{Subject: m.account, Role: role, ConfigID: role, Dimension: "payers", Page: 1, From: &from, PayrollDraft: scope}, "", 200)
		if res["total"] != float64(tc.choices) {
			t.Fatal("薪资用途起授日", tc.day, res)
		}
		before := x.f.scalar("SELECT count(*) FROM access.grant_assignment")
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role, ConfigID: role, From: &from, Attribution: scope}, tc.save)
		if x.f.scalar("SELECT count(*) FROM access.grant_assignment") != before+tc.choices {
			t.Fatal("发放结果与候选或授予数不符", tc.day)
		}
	}
}
