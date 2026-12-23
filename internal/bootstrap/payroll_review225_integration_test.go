//go:build integration

package bootstrap_test

import (
	"maps"
	"strings"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestReview225CalendarsAndEmployment(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.award("FIRST", "2027-03-01", "8000", nil)
	x.mapping(1, "")
	march := x.run(x.period("2027-03", "CALENDAR"), f.NewID())
	april := x.period("2027-04", "CALENDAR")
	first := x.run(april, f.NewID())
	original := func(trial planBody) planBody {
		return x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
	}
	cal := first["lines"].([]any)[0].(planBody)["member"].(planBody)["calendar"].(planBody)
	path := payrollAPI + "/member-calendars"
	unchanged := planBody{"groupId": x.group["id"], "month": "2027-04", "expectedVersion": cal["revision"], "payDate": cal["payDate"]}
	revisions := x.f.scalar("SELECT count(*) FROM payroll.calendar_revision")
	noChangeKey := f.NewID()
	noChange := x.b.call("POST", path, unchanged, noChangeKey, 200)
	replay := x.b.call("POST", path, unchanged, noChangeKey, 200)
	if noChange["unchanged"] != true || noChange["revision"] != cal["revision"] || replay["revision"] != cal["revision"] || original(first)["status"] != "READY" || x.f.scalar("SELECT count(*) FROM payroll.calendar_revision") != revisions {
		t.Fatal("原样保存改变了日历或试算")
	}
	rename := planBody{"id": x.group["id"], "expectedVersion": x.group["revision"], "from": "2027-04-15", "code": x.group["code"], "name": "新工资组名", "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 10}
	renamed := x.b.call("POST", payrollAPI+"/groups", rename, f.NewID(), 200)
	second := x.run(april, f.NewID())
	lines := second["lines"].([]any)
	if second["gross"] != "8000.00" || len(lines) != 2 || lines[1].(planBody)["member"].(planBody)["group"].(planBody)["revision"] != renamed["revision"] {
		t.Fatal("组名分段或整月金额有误", second)
	}
	changed := maps.Clone(unchanged)
	changed["payDate"] = "2027-05-09"
	changed["adjustment"] = "计划支付日调整"
	latest := x.b.call("POST", path, changed, f.NewID(), 200)
	current := x.run(april, f.NewID())
	june := x.memberCalendar(x.group, "2027-06", "", "", "")
	drop := planBody{"groupId": x.group["id"], "month": "2027-06", "payDate": june["payDate"], "expectedVersion": june["revision"], "delete": true}
	deleted := x.b.call("POST", path, drop, f.NewID(), 200)
	create := planBody{"groupId": x.group["id"], "month": "2027-06", "payDate": ""}
	x.b.call("POST", path, create, f.NewID(), 409)
	create["expectedVersion"] = deleted["revision"]
	restored := x.b.call("POST", path, create, f.NewID(), 200)
	if restored["id"] != june["id"] || restored["revision"] == june["revision"] || len(restored["days"].([]any)) != 30 {
		t.Fatal("日历重建未保留身份和日期")
	}
	root := "/api/v1/assignments/" + x.id
	x.b.call("POST", root+"/leave", planBody{"date": "2027-04-15", "meaning": "last-active", "notice": "聘期届满", "expectedSourceVersion": x.b.call("GET", root+"?businessAt=2027-04-15", nil, "", 200)["sourceVersion"]}, f.NewID(), 200)
	old := original(current)
	desk := x.b.call("GET", payrollAPI+"/workbench?period="+april+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if old["gross"] != "8000.00" || old["status"] != "STALE" || desk["latest"].(planBody)["status"] != "STALE" || original(march)["status"] != "READY" {
		t.Fatal("离职后原件或名单状态不符", old, desk)
	}
	if x.run(april, f.NewID())["gross"] != "4000.00" {
		t.Fatal("15/30 的重算金额有误")
	}
	// A change to the actual basis requires publication. The published month still has a single full denominator.
	rename["from"], rename["basis"], rename["expectedVersion"] = "2027-04-15", "WEEKDAYS", renamed["revision"]
	x.b.call("POST", payrollAPI+"/groups", rename, f.NewID(), 200)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": april}, f.NewID(), 409)
	changed["expectedVersion"] = latest["revision"]
	mixed := x.b.call("POST", path, changed, f.NewID(), 200)
	if mixed["basis"] != "MIXED" || mixed["denominator"] != float64(26) {
		t.Fatal("月中变更折算政策的完整日历", mixed)
	}
	if x.run(april, f.NewID())["gross"] != "4615.38" {
		t.Fatal("混合日历 15/26")
	}
}

func TestReview225AllowanceHandover(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	staff := staffing307{t, x.f, x.b}
	other := staff.create("grade", "P4", "")["id"].(string)
	staff.correct("job", staff.detail("job", x.sample.job, ""), planBody{"gradeIds": []string{x.grade, other}}, nil, 200)
	side := x.secondGradedPost("2027-04-01", other)
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	april := x.period("2027-04", "CALENDAR")
	may := x.period("2027-05", "CALENDAR")
	part := fixed210("TRANS", "交通津贴", "300", "MONTH")
	part["entitlement"] = "ASSIGNMENT"
	scope := planBody{"mode": "SELECTED", "choices": []planBody{{"dimension": "grade", "id": x.grade}}}
	plan := x.b.call("POST", plans210, newPlan210("HANDOVER", scope, part), f.NewID(), 200)
	path := "/api/v1/compensation/assignments/" + x.id + "/allowances"
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": part["id"], "purpose": "RECURRING_ALLOWANCE", "from": "1900-01-01", "item": "ALLOWANCE", "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, f.NewID(), 200)
	cmd := planBody{"planId": plan["objectId"], "componentId": part["id"], "planRevision": plan["revision"], "payAssignment": x.id, "mode": "FIXED", "from": "2027-04-01", "amount": "300"}
	old := x.b.call("POST", path, cmd, f.NewID(), 200)
	original := x.run(april, f.NewID())
	if original["gross"] != "8300.00" {
		t.Fatal(original)
	}
	part["entitlement"] = "PERSON"
	next := x.b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, "2027-05-01", planBody{"components": []planBody{part}}), f.NewID(), 200)
	replacement := maps.Clone(cmd)
	replacement["from"], replacement["planRevision"] = "2027-05-01", next["revision"]
	view := x.b.call("GET", path+"?businessAt=2027-05-01", nil, "", 200)
	found := false
	for _, raw := range view["choices"].([]any) {
		option := raw.(planBody)
		if option["componentId"] == part["id"] {
			found = true
			payers := option["payers"].([]any)
			if len(payers) != 1 || payers[0].(planBody)["id"] != x.id {
				t.Fatal("P4 意外入选", option)
			}
		}
	}
	if !found {
		t.Fatal("合格 P5 主岗缺少可办的待遇", view)
	}
	replacement["payAssignment"] = side.id
	rejected := x.b.call("POST", path, replacement, f.NewID(), 422)
	if !strings.Contains(rejected["message"].(string), "发薪任职") {
		t.Fatal(rejected)
	}
	replacement["payAssignment"] = x.id
	rejected = x.b.call("POST", path, replacement, f.NewID(), 422)
	if !strings.Contains(rejected["message"].(string), "重叠") || x.f.scalar("SELECT count(*) FROM compensation.allowance") != 1 {
		t.Fatal(rejected)
	}
	close := maps.Clone(cmd)
	close["validThrough"], close["allowanceId"], close["expectedVersion"] = "2027-04-30", old["allowanceId"], old["revision"]
	x.b.call("POST", path, close, f.NewID(), 200)
	key := f.NewID()
	saved := x.b.call("POST", path, replacement, key, 200)
	mayTrial := x.run(may, f.NewID())
	if x.b.call("POST", path, replacement, key, 200)["revision"] != saved["revision"] || mayTrial["gross"] != "8300.00" {
		t.Fatal("换口径或幂等重复计发")
	}
	if x.b.call("GET", payrollAPI+"/trials/"+original["id"].(string), nil, "", 200)["gross"] != "8300.00" {
		t.Fatal("历史试算变化")
	}
	// A pre-guard ledger could publish the old assignment decision without an end date
	// while the personal decision was already effective. Recreate both immutable facts.
	ctx := t.Context()
	tx, err := x.f.admin.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	var decision c.AllowanceDecision
	var event c.Delivery
	must(t, tx.QueryRow(ctx, "SELECT compensation.allowance_decision(r) FROM compensation.allowance_revision r WHERE instance_id=$1 AND id=$2", x.f.instance, old["revision"]).Scan(&decision))
	must(t, tx.QueryRow(ctx, "SELECT compensation.allowance_delivery_event(r) FROM compensation.allowance_outbox r WHERE instance_id=$1 AND source_id=$2 AND version=1", x.f.instance, decision.Source).Scan(&event))
	must(t, tx.QueryRow(ctx, "SELECT version+1,delivery_id::text FROM compensation.allowance_outbox WHERE instance_id=$1 AND source_id=$2 ORDER BY version DESC LIMIT 1", x.f.instance, decision.Source).Scan(&event.Version, &event.Previous))
	decision.Revision, event.ID = f.NewID(), f.NewID()
	decision.Quote.Revision = decision.Revision
	event.Original, event.Parts[0].Quote = decision.Quote, decision.Quote
	_, err = tx.Exec(ctx, "SELECT compensation.insert_allowance_decision($1,$2,$3,$4,$5,$6,$7)", x.f.instance, decision.Source, decision.Revision, decision.From, decision.Quote.Plan, decision.PayAssignment, decision)
	must(t, err)
	_, err = tx.Exec(ctx, "SELECT compensation.insert_allowance_delivery_event($1,$2,$3,$4,$5)", x.f.instance, decision.Source, event.Version, event.ID, event)
	must(t, err)
	must(t, tx.Commit(ctx))
	stale := x.b.call("GET", payrollAPI+"/trials/"+mayTrial["id"].(string), nil, "", 200)
	trials := x.f.scalar("SELECT count(*) FROM payroll.trial")
	rejected = x.b.call("POST", x.term+"/trials", planBody{"periodId": may}, f.NewID(), 409)
	if stale["status"] != "STALE" || stale["gross"] != "8300.00" || !strings.Contains(rejected["message"].(string), "重叠") || x.f.scalar("SELECT count(*) FROM payroll.trial") != trials {
		t.Fatal("旧库待遇重叠仍可用于试算", stale, rejected)
	}
	close["expectedVersion"] = decision.Revision
	x.b.call("POST", path, close, f.NewID(), 200)
	if x.run(may, f.NewID())["gross"] != "8300.00" {
		t.Fatal("补齐旧待遇的截止日后未恢复正常试算")
	}
	trace := &bonusTrace327{}
	x.restartTracing(trace)
	x.checkDelivery327(trace, f.Period{From: "2027-04-01", Until: "2027-05-01"}, false, x.id, side.id)
	x.checkDelivery327(trace, f.Period{From: "2027-05-01", Until: "2027-06-01"}, false, x.id, side.id)
	// Keep the first person's effective amounts unchanged while adding
	// unrelated base-pay and allowance histories to the same month.
	for i := range 3 {
		y := x.hireAt326(337+i, "2027-04-01", "")
		y.pay = "/api/v1/compensation/assignments/" + y.id + "/base-pay"
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, y.id)
		main := "/api/v1/assignments/" + y.id
		job := x.b.call("GET", main+"?businessAt=2027-04-01", nil, "", 200)
		if job["state"].(planBody)["grade"] == nil {
			x.b.call("POST", main+"/grade-records", planBody{"businessDate": "2027-04-01", "expectedSourceVersion": job["sourceVersion"], "grade": x.grade, "notice": "同月另一人"}, f.NewID(), 200)
		}
		orig := y.award("FIRST", "2027-04-01", "8000", nil)
		y.award("CORRECT", "2027-04-01", "8020", orig)
		body := maps.Clone(cmd)
		body["payAssignment"] = y.id
		endpoint := "/api/v1/compensation/assignments/" + y.id + "/allowances"
		item := x.b.call("POST", endpoint, body, f.NewID(), 200)
		body["validThrough"], body["allowanceId"], body["expectedVersion"] = "2027-04-30", item["allowanceId"], item["revision"]
		x.b.call("POST", endpoint, body, f.NewID(), 200)
		if i == 0 || i == 2 {
			x.checkDelivery327(trace, f.Period{From: "2027-04-01", Until: "2027-05-01"}, true, x.id, side.id)
		}
	}
}

func TestReview225Recommendation(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	const path = "/api/v1/compensation/plan-recommendations"
	x.award("FIRST", "2027-04-01", "8000", nil)
	addedRate := x.b.call("POST", rates210, planBody{"gradeId": x.grade, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "action": "CREATE", "effectiveDate": "2026-11-01", "changes": planBody{"form": "FIXED", "amount": "100000"}}, f.NewID(), 200)
	additional := x.b.call("POST", plans210, newPlan210("Z-PLAN", planBody{"mode": "ENTERPRISE"}, sourceRow210(x.grade, addedRate, "YEAR")), f.NewID(), 200)
	day := "2027-07-01"
	view := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
	rank := []planBody{}
	for _, item := range view["candidates"].([]any) {
		p := item.(planBody)
		n := 20
		if p["planId"] == additional["objectId"] {
			n = 10
		}
		rank = append(rank, planBody{"planId": p["planId"], "planRevision": p["planRevision"], "priority": n})
	}
	if len(rank) != 2 {
		t.Fatal(view)
	}
	cmd := planBody{"from": day, "entries": rank}
	key := f.NewID()
	original := x.b.call("POST", path, cmd, key, 200)
	if x.b.call("POST", path, cmd, key, 200)["revision"] != original["revision"] {
		t.Fatal("同次重送生成新版本")
	}
	x.b.call("POST", path, cmd, f.NewID(), 409)
	candidates := func(d string) []any {
		return x.b.call("GET", x.pay+"/context?businessAt="+d, nil, "", 200)["candidates"].([]any)
	}
	if candidates(day)[0].(planBody)["planId"] != additional["objectId"] || candidates("2027-06-30")[0].(planBody)["recommendationRank"] != nil {
		t.Fatal("推荐选版错误")
	}
	before := x.b.call("GET", x.pay+"/context?businessAt="+day, nil, "", 200)["current"].(planBody)
	bad := maps.Clone(cmd)
	bad["expectedVersion"] = original["revision"]
	bad["entries"] = []planBody{rank[0], rank[0]}
	x.b.call("POST", path, bad, f.NewID(), 422)
	reordered := []planBody{maps.Clone(rank[0]), maps.Clone(rank[1])}
	reordered[0]["priority"], reordered[1]["priority"] = rank[1]["priority"], rank[0]["priority"]
	next := x.b.call("POST", path, planBody{"from": day, "entries": reordered, "expectedVersion": original["revision"]}, f.NewID(), 200)
	if candidates(day)[0].(planBody)["planId"] != x.plan {
		t.Fatal("更正后 HR 候选未更新")
	}
	x.b.call("POST", path, planBody{"from": day, "entries": []any{}, "delete": true, "expectedVersion": next["revision"]}, f.NewID(), 200)
	after := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
	if len(after["history"].([]any)) != 3 || after["current"] != nil || candidates(day)[0].(planBody)["recommendationRank"] != nil || before["revision"] != x.b.call("GET", x.pay+"/context?businessAt="+day, nil, "", 200)["current"].(planBody)["revision"] {
		t.Fatal("删除或旧核定被改变", after)
	}
	if x.b.call("POST", path, cmd, key, 200)["revision"] != original["revision"] {
		t.Fatal("按原申请号查回了不同版本")
	}
	x.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'scope') WHERE principal_id=$1 AND action='compplan.history.read'", x.b.subject)
	x.b.call("POST", path, cmd, key, 403)
}
