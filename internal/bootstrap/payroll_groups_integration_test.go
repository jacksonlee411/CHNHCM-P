//go:build integration

package bootstrap_test

import (
	"maps"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func (x *payrollCase) permitPayroll() {
	path := "/api/v1/legal-entities/" + x.sample.entity + "/purposes"
	current := x.b.call("GET", path, nil, "", 200)
	x.b.call("POST", path, planBody{"expectedVersion": current["version"], "row": planBody{"id": f.NewID(), "role": "payroll", "kind": "declaration", "basis": "甲公司薪资责任", "from": "2026-11-01"}}, f.NewID(), 200)
}
func (x *payrollCase) payGroup(code, basis string, day int) planBody {
	return x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": code, "name": code + " 工资组", "employerId": x.sample.entity, "basis": basis, "payDay": day}, f.NewID(), 200)
}
func (x *payrollCase) memberCalendar(group planBody, month, payDate, adjustment, expected string) planBody {
	return x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": group["id"], "month": month, "payDate": payDate, "adjustment": adjustment, "expectedVersion": expected}, f.NewID(), 200)
}
func (x *payrollCase) membership(group planBody, from, basis, expected string) planBody {
	return x.b.call("POST", x.term+"/membership", planBody{"from": from, "basis": basis, "expectedVersion": expected, "shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, f.NewID(), 200)
}
func (x *payrollCase) secondPost(day string) *payrollCase { return x.secondGradedPost(day, x.grade) }
func (x *payrollCase) secondGradedPost(day, grade string) *payrollCase {
	b := x.b
	pol := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": pol["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": "2026-11-01"}}, f.NewID(), 200)
	return x.additionalGradedPost(day, grade)
}

func (x *payrollCase) additionalGradedPost(day, grade string) *payrollCase {
	b := x.b
	root := "/api/v1/assignments/" + x.id
	first := b.call("GET", root+"?businessAt="+day, nil, "", 200)
	id := b.call("POST", root+"/additional-assignments", planBody{"expectedSourceVersion": first["sourceVersion"], "from": day, "parallel": false, "job": x.sample.job, "department": x.sample.dep, "notice": "JS-47"}, f.NewID(), 200)["assignment"].(string)
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, b.subject, id)
	root = "/api/v1/assignments/" + id
	term := b.call("GET", root+"?businessAt="+day, nil, "", 200)
	current, _ := term["state"].(planBody)["grade"].(planBody)
	if current == nil {
		b.call("POST", root+"/grade-records", planBody{"businessDate": day, "expectedSourceVersion": term["sourceVersion"], "grade": grade, "notice": "兼岗任用职级"}, f.NewID(), 200)
	} else if current["id"] != grade {
		x.t.Fatal("兼岗已有职级与本案任用职级不同", current["id"], grade)
	}
	next := *x
	next.id, next.term, next.pay = id, payrollAPI+"/assignments/"+id, "/api/v1/compensation/assignments/"+id+"/base-pay"
	return &next
}

func TestPayrollTwoCalendarTrial225(t *testing.T) {
	main := newPayrollNamed(t, "MONTH", "许澄")
	side := main.secondPost("2027-04-21")
	main.award("FIRST", "2027-04-01", "8000", nil)
	side.award("FIRST", "2027-04-21", "2200", nil)
	main.mapping(1, "")
	// The employer is valid for hiring but does not yet have payroll responsibility.
	main.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": "TEST", "name": "待核主体", "employerId": main.sample.entity, "basis": "CALENDAR", "payDay": 10}, f.NewID(), 409)
	if main.f.scalar("SELECT count(*) FROM payroll.pay_group") != 0 {
		t.Fatal("用途拒绝后留下工资组")
	}
	main.permitPayroll()
	defPath := payrollAPI + "/definitions"
	def := planBody{"code": "REGULAR-CNY", "name": "境内常规月薪", "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}
	initial := main.b.call("POST", defPath, def, f.NewID(), 200)
	correct := maps.Clone(def)
	correct["id"], correct["expectedVersion"], correct["name"] = initial["id"], initial["revision"], "境内常规月薪（人民币）"
	definition := main.b.call("POST", defPath, correct, f.NewID(), 200)
	main.b.call("POST", defPath, correct, f.NewID(), 409)
	natural := main.payGroup("PG-A-N", "CALENDAR", 10)
	work := main.payGroup("PG-A-W", "WEEKDAYS", 15)
	other := main.payGroup("PG-A-N2", "CALENDAR", 12)
	if natural["definitionRevision"] != work["definitionRevision"] || natural["definitionRevision"] != definition["revision"] {
		t.Fatal("两组应共用常规月薪定义")
	}
	april := main.memberCalendar(natural, "2027-04", "", "", "")
	weekend := main.memberCalendar(work, "2027-04", "", "", "")
	different := main.memberCalendar(other, "2027-04", "", "", "")
	period := april["periodId"].(string)
	if period != weekend["periodId"] || period != different["periodId"] || april["id"] == weekend["id"] || april["id"] == period {
		t.Fatal("月份与组日历身份错误")
	}
	main.membership(natural, "2027-04-01", "主岗聘用通知", "")
	main.recover()
	side.recover()
	desk := payrollAPI + "/workbench?period=" + period
	list := main.b.call("GET", desk, nil, "", 200)
	if len(list["calendars"].([]any)) != 1 || list["total"] != 2.0 {
		t.Fatal("应有一个四月、两份实际任职", list)
	}
	side.b.call("POST", side.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	before := main.ledger("")
	m := main.run(period, f.NewID())
	if after := main.ledger(m["id"].(string)); !maps.Equal(before, after) {
		t.Fatal("主岗试算改变业务账")
	}
	check := func(v planBody, amount, payDate string, n, den float64) {
		t.Helper()
		lines := v["lines"].([]any)
		if len(lines) != 1 {
			t.Fatal("应当只有一段", lines)
		}
		l := lines[0].(planBody)
		cal := l["member"].(planBody)["calendar"].(planBody)
		if v["gross"] != amount || l["covered"] != n || cal["payDate"] != payDate || cal["denominator"] != den || v["periodId"] != period {
			t.Fatal(v)
		}
	}
	check(m, "8000.00", "2027-05-10", 30, 30)
	membership := side.membership(work, "2027-04-21", "聘用通知 JS-47", "")
	originalKey := f.NewID()
	first := side.run(period, originalKey)
	check(first, "800.00", "2027-05-15", 8, 22)
	total := func(want string) {
		t.Helper()
		list := main.b.call("GET", desk+"&assignment="+main.id, nil, "", 200)
		if row := list["terms"].([]any)[0].(planBody); row["combinedGross"] != want {
			sideDesk := main.b.call("GET", desk+"&assignment="+side.id, nil, "", 200)
			t.Fatalf("两岗合计 %v，预期 %s；主岗工作台 %v；兼岗工作台 %v", row["combinedGross"], want, list, sideDesk)
		}
	}
	total("8800.00")
	wrong := side.membership(other, "2027-04-21", "自然日聘用安排", membership["revision"].(string))
	naturalResult := side.run(period, f.NewID())
	check(naturalResult, "733.33", "2027-05-12", 10, 30)
	total("8733.33")
	side.membership(work, "2027-04-21", "核对 JS-47 更正工资组", wrong["revision"].(string))
	newer := main.memberCalendar(work, "2027-04", "2027-05-14", "休息日提前至前一工作日", weekend["revision"].(string))
	before = main.ledger("")
	revised := side.run(period, f.NewID())
	check(revised, "800.00", "2027-05-14", 8, 22)
	total("8800.00")
	if newer["id"] != weekend["id"] || newer["revision"] == weekend["revision"] {
		t.Fatal("支付日调整应在原日历上追加修订")
	}
	if !maps.Equal(before, main.ledger(revised["id"].(string))) {
		t.Fatal("试算前后税费、应付、资金或其他业务账有增量")
	}
	side.restart()
	original := side.b.call("GET", payrollAPI+"/trial-receipts/"+originalKey, nil, "", 200)
	check(original, "800.00", "2027-05-15", 8, 22)
	if original["id"] != first["id"] || original["status"] != "STALE" {
		t.Fatal("原号未保留当时的候选")
	}
	check(side.run(period, originalKey), "800.00", "2027-05-15", 8, 22)
	side.b.call("POST", main.term+"/trials", planBody{"periodId": period}, originalKey, 409)
	t.Logf("许澄四月 %s，三组预期均命中；主岗 %s，兼岗 15 日 %s、12 日 %s、14 日 %s；%d 张业务表与 Outbox 对账一致", period, m["id"], first["id"], naturalResult["id"], revised["id"], len(before))
	main.b = side.b
	t.Run("primary_assignment_access", func(t *testing.T) { main.checkMemberAccess(t, side, period, m, first) })

}

func TestPayrollAllocationCompetition225(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.permitPayroll()
	first := x.payGroup("PG-A", "CALENDAR", 10)
	second := x.payGroup("PG-B", "WEEKDAYS", 15)
	x.mapping(1, "")
	cal := x.memberCalendar(first, "2027-04", "", "", "")
	x.memberCalendar(second, "2027-04", "", "", "")
	cmd := func(group planBody, percent, head string) planBody {
		return planBody{"expectedVersion": head, "from": "2027-04-01", "basis": "聘用通知", "shares": []planBody{{"groupId": group["id"], "percent": percent}}}
	}
	path := x.term + "/membership"
	actors := []*browser{x.b, x.f.login("admin", x.f.password)}
	// Hold the same customer configuration lock used by writers until both
	// requests really reach PostgreSQL. Either payload may win the race.
	lock, e := x.f.admin.Begin(x.f.ctx)
	must(t, e)
	defer lock.Rollback(x.f.ctx)
	_, e = lock.Exec(x.f.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+x.f.instance)
	must(t, e)
	type response struct {
		status int
		body   planBody
		err    error
		index  int
	}
	results := make(chan response, 2)
	keys := []string{f.NewID(), f.NewID()}
	commands := []planBody{cmd(first, "60", ""), cmd(second, "60", "")}
	for i, b := range actors {
		go func() {
			status, body, e := b.response("POST", path, commands[i], keys[i])
			results <- response{status, body, e, i}
		}()
	}
	deadline := time.Now().Add(8 * time.Second)
	for x.f.scalar("SELECT count(DISTINCT pid) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") < 2 {
		if time.Now().After(deadline) {
			t.Fatal("两个分配会话未同时抵达写锁")
		}
		time.Sleep(20 * time.Millisecond)
	}
	must(t, lock.Commit(x.f.ctx))
	one, two := <-results, <-results
	must(t, one.err)
	must(t, two.err)
	if one.status != 200 {
		one, two = two, one
	}
	if one.status != 200 || two.status != 409 || x.f.scalar("SELECT count(*) FROM payroll.membership_revision") != 1 {
		t.Fatal(one, two)
	}
	same := x.b.call("POST", path, commands[one.index], keys[one.index], 200)
	if same["revision"] != one.body["revision"] {
		t.Fatal("相同申请重送产生另一份归属")
	}
	x.b.call("POST", path, commands[two.index], keys[one.index], 409)
	period := cal["periodId"].(string)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != 0 || x.f.scalar("SELECT count(*) FROM payroll.adoption") != 0 {
		t.Fatal("不足额仍产生试算或采用")
	}
	head := same["revision"].(string)
	in := cmd(first, "100", head)
	// In a valid command the last receipt insert fails. The revision, affected
	// candidates, and receipt must all roll back together.
	x.f.exec("CREATE TRIGGER test_setup_interrupt BEFORE INSERT ON payroll.setup_receipt FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()")
	key := f.NewID()
	x.b.call("POST", path, in, key, 503)
	if x.f.scalar("SELECT count(*) FROM payroll.membership_revision") != 1 || x.f.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE operation='membership'") != 1 {
		t.Fatal("中断后留下部分写入")
	}
	x.f.exec("DROP TRIGGER test_setup_interrupt ON payroll.setup_receipt")
	saved := x.b.call("POST", path, in, key, 200)
	if saved["revision"] == head || x.run(period, f.NewID())["gross"] != "8000.00" {
		t.Fatal("中断后未恢复")
	}
	x.b.call("POST", path, cmd(second, "100", head), f.NewID(), 409)
	t.Log("两个 PostgreSQL 会话各提交 60%，一笔成功一笔 409；不足额试算零采用；成功响应丢失、异内容重送、旧版及回执注入中断均通过")
}

func (x *payrollCase) checkMemberAccess(t *testing.T, side *payrollCase, period string, mainTrial, sideTrial planBody) {
	fx := x.f
	reader := fx.login("reader", fx.readPassword)
	fx.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", fx.instance, reader.subject, x.sample.person)
	for _, id := range []string{x.id, side.id} {
		fx.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", fx.instance, reader.subject, id)
	}
	fx.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action='payroll.read'", reader.subject, x.id)
	path := payrollAPI + "/workbench?period=" + period
	view := reader.call("GET", path, nil, "", 200)
	if view["total"] != 1.0 || view["run"] != false {
		t.Fatal("主岗只读名单", view)
	}
	row := view["terms"].([]any)[0].(planBody)
	if row["assignmentId"] != x.id || row["combinedGross"] != nil || row["runMembers"] != nil || row["latest"].(planBody)["gross"] != "8000.00" {
		t.Fatal("主岗读权投影", row)
	}
	reader.call("GET", payrollAPI+"/trials/"+mainTrial["id"].(string), nil, "", 200)
	reader.call("GET", payrollAPI+"/trials/"+sideTrial["id"].(string), nil, "", 404)
	reader.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 403)
	batch := planBody{"assignments": []string{x.id, side.id}, "periodId": period}
	accepted := f.NewID()
	first := x.b.call("POST", payrollAPI+"/trial-batches", batch, accepted, 200)
	second := x.b.call("POST", payrollAPI+"/trial-batches", batch, accepted, 200)
	if len(first["trials"].([]any)) != 2 || first["trials"].([]any)[0].(planBody)["id"] != second["trials"].([]any)[0].(planBody)["id"] {
		t.Fatal("双岗未按原号恢复")
	}
	// The preparer's cached member list is still the same. A distinct policy
	// transaction narrows the real salary and processing scope before the POST.
	fx.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run')", x.b.subject, x.id)
	x.run(period, f.NewID())
	before := fx.scalar("SELECT count(*) FROM payroll.trial")
	x.b.call("POST", payrollAPI+"/trial-batches", batch, f.NewID(), 403)
	x.b.call("POST", payrollAPI+"/trial-batches", batch, accepted, 403)
	if fx.scalar("SELECT count(*) FROM payroll.trial") != before || fx.scalar("SELECT count(*) FROM payroll.trial_batch") != 1 {
		t.Fatal("撤权后留下了部分试算或回执")
	}
	x.b.call("GET", payrollAPI+"/trials/"+sideTrial["id"].(string), nil, "", 404)
	x.b.call("GET", payrollAPI+"/trial-receipts/"+sideTrial["submissionId"].(string), nil, "", 404)
}

func TestPayrollSharedMapping225(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "林禾")
	x.award("FIRST", "2026-11-30", "8000", nil)
	x.award("ADJUST", "2027-01-01", "9000", nil)
	april := x.period("2027-04", "CALENDAR")
	march := x.period("2027-03", "CALENDAR")
	path := payrollAPI + "/workbench?period=" + april + "&assignment=" + x.id
	row := func() planBody { return x.b.call("GET", path, nil, "", 200)["terms"].([]any)[0].(planBody) }
	blocked := row()
	if blocked["blocker"].(planBody)["from"] != "2026-11-30" {
		t.Fatal(blocked)
	}
	fromApril := x.mapOn("2027-04-01", "BASIC", 1, "")
	blocked = row()
	if blocked["canRun"] != false || blocked["sources"].([]any)[0].(planBody)["mapping"] == nil || blocked["blocker"].(planBody)["from"] != "2026-11-30" {
		t.Fatal("只补四月误清历史缺口", blocked)
	}
	component := blocked["blocker"].(planBody)["componentId"].(string)
	q := payrollAPI + "/mappings?componentId=" + component + "&purpose=BASE_PAY&businessAt=2026-11-30&businessAt=2027-01-01&businessAt=2027-04-01"
	coverage := x.b.call("GET", q, nil, "", 200)["coverage"].([]any)
	if coverage[0].(planBody)["mapping"] != nil || coverage[1].(planBody)["mapping"] != nil || coverage[2].(planBody)["mapping"] == nil {
		t.Fatal(coverage)
	}
	x.mapOn("2026-11-30", "BASIC", 1, "")
	old := x.run(march, f.NewID())
	prior := x.run(april, f.NewID())
	newer := x.mapOn("2027-04-01", "REG-BASE", 1, fromApril["revision"].(string))
	if v := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string), nil, "", 200); v["status"] != "READY" || v["lines"].([]any)[0].(planBody)["mapping"].(planBody)["item"] != "BASIC" {
		t.Fatal(v)
	}
	if v := x.b.call("GET", payrollAPI+"/trials/"+prior["id"].(string), nil, "", 200); v["status"] != "STALE" {
		t.Fatal(v)
	}
	last := x.run(april, f.NewID())["lines"].([]any)[0].(planBody)["mapping"].(planBody)
	if last["item"] != "REG-BASE" || last["revision"] != newer["revision"] {
		t.Fatal(last)
	}
	x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run')", x.b.subject)
	x.b.call("GET", path, nil, "", 403)
	x.b.call("GET", q, nil, "", 200)
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component, "purpose": "BASE_PAY", "item": "REG-BASE", "frequency": "MONTH", "factor": 1, "from": "2027-05-01", "expectedRevision": newer["revision"]}, f.NewID(), 200)
}
