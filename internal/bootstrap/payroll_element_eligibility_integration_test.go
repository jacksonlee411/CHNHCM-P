//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Start each employee through the same hire and grade routes and use one employer, plan and calendar.
func hirePayrollEmployee(x *payrollCase, name, entry string) *payrollCase {
	x.t.Helper()
	sample := x.sample
	person := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": name, "primaryDocument": planBody{"kind": "passport", "number": "TEST-" + f.NewID()[:8]}}, "", 200)
	sample.person = person["id"].(string)
	sample.hire = x.b.call("POST", "/api/v1/hires", planBody{"person": sample.person, "employer": sample.entity, "department": sample.dep, "job": sample.job, "arrival": entry, "location": sample.locations[0], "notice": "321 合成任用通知"}, f.NewID(), 200)
	id := sample.hire["assignment"].(string)
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, id)
	root := "/api/v1/assignments/" + id
	x.b.call("POST", root+"/grade-records", planBody{"businessDate": entry, "expectedSourceVersion": x.b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"], "grade": x.grade, "notice": "同职级任用"}, f.NewID(), 200)
	next := *x
	next.id, next.sample, next.pay, next.term = id, sample, "/api/v1/compensation/assignments/"+id+"/base-pay", payrollAPI+"/assignments/"+id
	return &next
}

func TestPayrollElementEligibility228(t *testing.T) {
	alice := newPayrollNamed(t, "MONTH", "321 资格甲")
	bob, chen := hirePayrollEmployee(alice, "321 资格乙", "2026-11-01"), hirePayrollEmployee(alice, "321 资格丙", "2026-11-01")
	alice.mapping(1, "")
	april := alice.period("2027-04", "CALENDAR")
	group := alice.group
	may := alice.memberCalendar(group, "2027-05", "", "", "")["periodId"].(string)
	for _, employee := range []*payrollCase{alice, bob, chen} {
		employee.award("FIRST", "2027-04-01", "8000", nil)
	}
	bobPrior := bob.membership(group, "2026-11-01", "聘用通知", "")
	chen.membership(group, "2026-11-01", "聘用通知", "")
	transport := fixed210("T228", "固定交通津贴", "300", "MONTH")
	control := fixed210("D228", "固定值班津贴", "120", "MONTH")
	plan := alice.b.call("POST", plans210, newPlan210("E228", planBody{"mode": "ENTERPRISE"}, transport, control), f.NewID(), 200)
	var bobGrant planBody
	for _, component := range []planBody{transport, control} {
		alice.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE", "item": "ALLOWANCE", "from": "2027-04-01", "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, f.NewID(), 200)
		for _, employee := range []*payrollCase{alice, bob} {
			path := "/api/v1/compensation/assignments/" + employee.id + "/allowances"
			result := employee.b.call("POST", path, planBody{"planId": plan["objectId"], "componentId": component["id"], "planRevision": plan["revision"], "payAssignment": employee.id, "from": "2027-04-01", "mode": "FIXED", "amount": component["amount"]}, f.NewID(), 200)
			if employee == bob && component["id"] == transport["id"] {
				bobGrant = result
			}
		}
	}
	path := "/api/v1/compensation/assignments/" + chen.id + "/allowances"
	records := chen.b.call("GET", path+"?businessAt=2027-05-15", nil, "", 200)["records"].([]any)
	if len(records) != 0 {
		t.Fatal("丙应无个人分配", records)
	}

	decision := func(view planBody, component planBody) planBody {
		t.Helper()
		for _, raw := range view["eligibility"].([]any) {
			row := raw.(planBody)
			if row["componentId"] == component["id"] {
				return row
			}
		}
		t.Fatal("没有找到组成项", component["name"], view["eligibility"])
		return nil
	}
	run := func(employee *payrollCase, period, want, outcome string) planBody {
		t.Helper()
		result := employee.run(period, f.NewID())
		row := decision(result, transport)
		if result["gross"] != want || row["outcome"] != outcome || row["mappingRevision"] == nil || row["groupId"] != group["id"] || row["calendarRevision"] == nil {
			t.Fatal("资格或金额不符", result["gross"], row)
		}
		if (row["deliveryId"] != nil) != (outcome != "UNASSIGNED") || (row["adoptionId"] != nil) != (outcome != "UNASSIGNED") {
			t.Fatal("采用与个人分配不符", row)
		}
		for _, raw := range result["lines"].([]any) {
			if line := raw.(planBody); line["componentId"] == transport["id"] && outcome != "INCLUDED" {
				t.Fatal("未计入的项目生成金额行", line)
			}
		}
		t.Logf("人员 %s，期 %s，试算 %s，毛薪 %s，资格 %s，归组 %s，日历 %s，待遇 %v，下发 %v，采用 %v", employee.sample.person, period, result["id"], want, outcome, row["membershipRevision"], row["calendarRevision"], row["revision"], row["deliveryId"], row["adoptionId"])
		return result
	}
	a0 := run(alice, april, "8420.00", "INCLUDED")
	b0 := run(bob, april, "8420.00", "INCLUDED")
	setup := bob.b.call("GET", payrollAPI+"/setup?assignmentId="+bob.id, nil, "", 200)
	var choice string
	for _, r := range setup["eligibilityChoices"].([]any) {
		c := r.(planBody)
		if c["name"] == "常规（除固定交通津贴）" {
			choice = c["id"].(string)
		}
	}
	if choice == "" {
		t.Fatal("缺少具体津贴的实际资格选项", setup["eligibilityChoices"])
	}
	share := planBody{"groupId": group["id"], "percent": "100", "eligibility": choice}
	change := planBody{"expectedVersion": bobPrior["revision"], "from": "2027-05-01", "shares": []planBody{share}}
	key := f.NewID()
	selected := bob.b.call("POST", bob.term+"/membership", change, key, 200)
	if replay := bob.b.call("POST", bob.term+"/membership", change, key, 200); replay["revision"] != selected["revision"] {
		t.Fatal("归组重送改变原号")
	}
	bob.b.call("POST", bob.term+"/membership", change, f.NewID(), 409)
	// An up-to-date older window changes another field on the same share.
	preserved := bob.membership(group, "2027-05-01", "", selected["revision"].(string))
	if preserved["shares"].([]any)[0].(planBody)["eligibility"] != choice || preserved["basis"] != bobPrior["basis"] {
		t.Fatal("普通更正未保留原依据及原资格", preserved)
	}
	run(alice, may, "8420.00", "INCLUDED")
	b1 := run(bob, may, "8120.00", "EXCLUDED")
	run(chen, may, "8000.00", "UNASSIGNED")
	if line := decision(b1, control); line["outcome"] != "INCLUDED" || line["inherited"] != false {
		t.Fatal("相同结果项目下另一组成项应可计", line)
	}
	for _, original := range []planBody{a0, b0, b1} {
		current := alice.b.call("GET", payrollAPI+"/trials/"+original["id"].(string)+"/replay", nil, "", 200)
		if current["gross"] != original["gross"] || !reflect.DeepEqual(original["eligibility"], current["eligibility"]) {
			t.Fatal("重演未返回原采用", current["eligibility"], original["eligibility"])
		}
	}

	// Withdraw the excluded source without changing the other allowance or basic wage.
	bob.declare226(bob.sample.entity, "withholding")
	bob.declare226(bob.sample.entity, "contribution")
	bob.assess226("2027-05", "8120", "0")
	settlement := bob.term + "/settlement"
	candidate := bob.b.call("POST", settlement+"/prepare", planBody{"periodId": may}, f.NewID(), 200)
	candidateID := candidate["id"].(string)
	viewPath := settlement + "?periodId=" + may
	if row := settlementRow(bob.b, viewPath, "candidates", candidateID); row["canConfirm"] == true || row["needsRecalculation"] == true || row["canCancel"] != true {
		t.Fatal("原资格和分配完整，旧候选仅可取消", row)
	}
	bob.b.call("POST", "/api/v1/compensation/assignments/"+bob.id+"/allowances", planBody{"planId": plan["objectId"], "componentId": transport["id"], "planRevision": plan["revision"], "allowanceId": bobGrant["allowanceId"], "expectedVersion": bobGrant["revision"], "payAssignment": bob.id, "from": "2027-05-01", "mode": "FIXED", "withdraw": true}, f.NewID(), 200)
	if row := settlementRow(bob.b, viewPath, "candidates", candidateID); row["canConfirm"] == true || row["needsRecalculation"] != true {
		t.Fatal("被排除的本期分配已撤，原候选应提示重算", row)
	}
	bob.b.call("POST", settlement+"/confirm", planBody{"periodId": may, "candidateId": candidateID}, f.NewID(), 409)
	if previous := bob.b.call("GET", payrollAPI+"/trials/"+b0["id"].(string), nil, "", 200); previous["status"] != "READY" || previous["gross"] != "8420.00" {
		t.Fatal("五月生效的撤去影响了四月原试算", previous)
	}
	run(bob, may, "8120.00", "UNASSIGNED")
	reader := bob.f.login("reader", bob.f.readPassword)
	bob.f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", bob.f.instance, reader.subject, bob.sample.person)
	bob.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", bob.f.instance, reader.subject, bob.id)
	link := payrollAPI + "/trials/" + b1["id"].(string)
	view := reader.call("GET", link, nil, "", 200)
	if view["status"] != "STALE" || decision(view, transport)["revision"] != bobGrant["revision"] {
		t.Fatal("原分配没有按原号留下")
	}
	bob.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2 AND assignment_id=$3 AND action='history'", bob.f.instance, reader.subject, bob.id)
	view = reader.call("GET", link, nil, "", 200)
	body, err := json.Marshal(view)
	must(t, err)
	if view["gross"] != "8120.00" || view["eligibility"] != nil || strings.Contains(string(body), bobGrant["revision"].(string)) {
		t.Fatal("无待遇历史读权的原号投影不符", view)
	}
	reader.call("POST", bob.term+"/trials", planBody{"periodId": may}, f.NewID(), 403)

	// Explicit inheritance and dated group default are separate versioned operations.
	delete(change, "basis")
	change["expectedVersion"] = preserved["revision"]
	share["eligibility"] = "INHERIT"
	inherit := bob.b.call("POST", bob.term+"/membership", change, f.NewID(), 200)
	if inherit["shares"].([]any)[0].(planBody)["eligibility"] != nil {
		t.Fatal("明确恢复默认后仍保留覆盖", inherit)
	}
	g := planBody{"id": group["id"], "expectedVersion": group["revision"], "from": "2027-05-01", "code": group["code"], "name": group["name"], "employerId": group["employerId"], "basis": group["basis"], "payDay": group["payDay"], "eligibility": choice}
	gr := alice.b.call("POST", payrollAPI+"/groups", g, f.NewID(), 200)
	g = maps.Clone(g)
	delete(g, "eligibility")
	g["expectedVersion"] = gr["revision"]
	g["name"] = "同组五月"
	if fresh := alice.b.call("POST", payrollAPI+"/groups", g, f.NewID(), 200); fresh["eligibility"] != choice {
		t.Fatal("旧客户端清除了组默认")
	}
}

func TestPayrollTermCalendar321(t *testing.T) {
	const april = "2027-04-01"
	const start = "2027-04-21"
	const locationDate = "2027-04-22"
	const end = "2027-05-01"
	seed := newPayrollCase(t, "MONTH")
	main := hirePayrollEmployee(seed, "321 联验许澄", april)
	side := main.secondPost(start)
	baseAward := main.award("FIRST", april, "8000", nil)
	sideAward := side.award("FIRST", start, "2200", nil)
	main.mapping(1, "")
	main.permitPayroll()
	primary := main.payGroup("321-M", "CALENDAR", 10)
	natural := main.payGroup("321-C", "CALENDAR", 12)
	week := main.payGroup("321-W", "WEEKDAYS", 15)
	primaryCal := main.memberCalendar(primary, "2027-04", "", "", "")
	badCal := main.memberCalendar(natural, "2027-04", "", "", "")
	workCal := main.memberCalendar(week, "2027-04", "", "", "")
	period := primaryCal["periodId"].(string)
	mainMember := main.membership(primary, april, "同人主岗聘用", "")
	badMember := side.membership(natural, start, "兼岗聘用", "")
	root := "/api/v1/assignments/" + side.id
	state := func(day string) string {
		return side.b.call("GET", root+"?businessAt="+day, nil, "", 200)["sourceVersion"].(string)
	}
	b0 := side.b.call("POST", root+"/location-changes", planBody{"businessDate": locationDate, "expectedSourceVersion": state(locationDate), "location": seed.sample.locations[1]}, f.NewID(), 200)
	s0 := state(locationDate)
	side.b.call("POST", root+"/end", planBody{"date": end, "meaning": "first-inactive", "expectedSourceVersion": s0, "notice": "合成兼岗聘期届满"}, f.NewID(), 200)
	s1 := state(locationDate)
	total := func(want string) {
		t.Helper()
		list := main.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+main.id, nil, "", 200)
		if got := list["terms"].([]any)[0].(planBody)["combinedGross"]; got != want {
			t.Fatalf("两岗合计应为 %s，实得 %v", want, got)
		}
	}
	mainTrial := main.run(period, f.NewID())
	wrong := side.run(period, f.NewID())
	total("8733.33")
	b1 := side.b.call("POST", root+"/location-changes/"+b0["action"].(string)+"/correct", planBody{"businessDate": locationDate, "expectedRevision": b0["revision"], "expectedSourceVersion": s1, "location": seed.sample.locations[2]}, f.NewID(), 200)
	s2 := state(locationDate)
	if s0 == s1 || s1 == s2 || b0["action"] != b1["action"] || b0["revision"] == b1["revision"] {
		t.Fatal("任期发布或地点更正未保留原身份")
	}
	for _, point := range []struct {
		version  string
		location string
	}{{s1, seed.sample.locations[1]}, {s2, seed.sample.locations[2]}} {
		term := side.b.call("GET", root+"?businessAt="+locationDate+"&sourceVersion="+point.version, nil, "", 200)
		if term["state"].(planBody)["location"].(planBody)["id"] != point.location {
			t.Fatal("地点原版不符", term["state"])
		}
	}
	for _, point := range []struct {
		version string
		active  bool
	}{{s0, true}, {s1, false}, {s2, false}} {
		v := side.b.call("GET", root+"?businessAt="+end+"&sourceVersion="+point.version, nil, "", 200)
		if (v["state"] != nil) != point.active {
			t.Fatal("五月一日原任期覆盖错误", point, v["until"])
		}
	}
	member := side.membership(week, start, "", badMember["revision"].(string))
	correct := side.run(period, f.NewID())
	total("8800.00")
	moved := main.memberCalendar(week, "2027-04", "2027-05-16", "调支付日", workCal["revision"].(string))
	paid := side.run(period, f.NewID())
	total("8800.00")
	check := func(v, alloc, cal, award planBody, want string, days, den float64) {
		t.Helper()
		original := main.b.call("GET", payrollAPI+"/trials/"+v["id"].(string)+"/replay", nil, "", 200)
		var count float64
		for _, raw := range original["lines"].([]any) {
			line := raw.(planBody)
			m := line["member"].(planBody)
			calendar := m["calendar"].(planBody)
			if line["revision"] != award["revision"] || line["adoptionId"] == nil || m["membershipRevision"] != alloc["revision"] || calendar["revision"] != cal["revision"] || calendar["denominator"] != den {
				t.Fatal("原行依据不符", line)
			}
			count += line["covered"].(float64)
		}
		if count != days || original["gross"] != want {
			t.Fatal("期间或毛薪不符", count, original["gross"])
		}
		t.Logf("试算 %s，发薪日 %s，%.0f/%.0f，%s，归组 %s，核定 %s，原采用 %s", v["id"], cal["payDate"], count, den, want, alloc["revision"], award["revision"], original["lines"].([]any)[0].(planBody)["adoptionId"])
	}
	check(mainTrial, mainMember, primaryCal, baseAward, "8000.00", 30, 30)
	check(wrong, badMember, badCal, sideAward, "733.33", 10, 30)
	check(correct, member, workCal, sideAward, "800.00", 8, 22)
	check(paid, member, moved, sideAward, "800.00", 8, 22)
	if main.f.scalar("SELECT count(*) FROM payroll.payable") != 0 || main.f.scalar("SELECT count(*) FROM payroll.settlement_outbox") != 0 {
		t.Fatal("试算写入正式应付")
	}
	t.Logf("同库人员 %s 主岗 %s 兼岗 %s，S0/S1/S2 %s/%s/%s，地点原号 %s，R0/R1 %s/%s。主岗与错组 8733.33，与更正后兼岗 8800.00，差 66.67", main.sample.person, main.id, side.id, s0, s1, s2, b0["action"], b0["revision"], b1["revision"])
}

func TestEligibilityCoverageAndLegacySettlement228(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "资格前半月及旧候选")
	const month = "2027-05"
	period := x.period(month, "CALENDAR")
	x.award("FIRST", month+"-01", "8000", nil)
	x.mapping(1, "")
	component := fixed210("E228", "周转津贴", "310", "MONTH")
	plan := x.b.call("POST", plans210, newPlan210("MAY-228", planBody{"mode": "ENTERPRISE"}, component), f.NewID(), 200)
	mapping := planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE", "item": "ALLOWANCE", "from": month + "-16", "frequency": "MONTH", "factor": 1, "expectedRevision": ""}
	x.b.call("POST", payrollAPI+"/mappings", mapping, f.NewID(), 200)
	first := x.run(period, f.NewID())
	proof := first["eligibility"].([]any)[0].(planBody)
	if proof["from"] != month+"-16" || proof["outcome"] != "UNASSIGNED" {
		t.Fatal("初版应只保存下半月的无分配判定", proof)
	}

	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	root := x.term + "/settlement/"
	cmd := planBody{"periodId": period}
	candidate := x.b.call("POST", root+"prepare", cmd, f.NewID(), 200)
	legacy := x.importCandidate(candidate["id"].(string), func(trial *p.Trial) { trial.Eligibility = nil })
	seal := x.importPriorPublication(legacy.ID)
	if seal["candidateId"] != legacy.ID || seal["trials"].([]any)[0].(planBody)["eligibility"] != nil {
		t.Fatal("历史封存改变了原依据", seal)
	}
	before := x.financialCounts()
	x.b.call("POST", root+"prepare", cmd, f.NewID(), 409)
	if before != x.financialCounts() {
		t.Fatal("无变更时产生了正式记账")
	}
	mapping["from"] = month + "-01"
	x.b.call("POST", payrollAPI+"/mappings", mapping, f.NewID(), 200)
	ref := payrollAPI + "/trials/" + first["id"].(string)
	if v := x.b.call("GET", ref, nil, "", 200); v["status"] != "STALE" || v["gross"] != "8000.00" {
		t.Fatal("新覆盖了原未映射期间，原件应待重算且保留原额", v["status"], v["gross"])
	}
	x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
		"planId": plan["objectId"], "planRevision": plan["revision"], "componentId": component["id"], "payAssignment": x.id,
		"from": month + "-01", "validThrough": month + "-15", "mode": "FIXED", "amount": "310"}, f.NewID(), 200)
	if result := x.run(period, f.NewID()); result["gross"] != "8150.00" {
		t.Fatal("上半月 310×15/31 的新采用", result["gross"])
	}
	// A previously empty observation on a salary is material even if
	// explicitly confirming zero leaves the amount unchanged.
	x.assess226(month, "8150", "0")
	salary := x.b.call("POST", root+"prepare", cmd, f.NewID(), 200)
	zero := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month="+month, planBody{"days": 0, "dates": []string{}}, f.NewID(), 200)
	key := f.NewID()
	ledger, rows := x.financialCounts(), trialRows321(x)
	blocked := x.b.call("POST", root+"confirm", planBody{"periodId": period, "candidateId": salary["id"]}, key, 409)
	stale := settlementRow(x.b, root[:len(root)-1]+"?periodId="+period, "candidates", salary["id"].(string))
	if stale["needsRecalculation"] != true || stale["canConfirm"] == true || blocked["message"] != "请核对整期任职、计薪原件与本次发放范围" || ledger != x.financialCounts() || rows != trialRows321(x) ||
		x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", key) != 0 {
		t.Fatal("月薪新确认零仍须重核", blocked["message"])
	}
	t.Log("月薪原候选、首次确认零、确认键、拒绝与账数", salary["id"], zero["revision"], key, blocked["message"], ledger)
	checkUnusedLegacyAbsence228(t, x)
}

func checkUnusedLegacyAbsence228(t *testing.T, x *payrollCase) {
	t.Helper()
	// April precedes the salary award. The pre-129 writer stored the
	// observed head even for a post paid only a fixed monthly allowance.
	const month = "2027-04"
	period := x.period(month, "CALENDAR")
	newAllowance226(x, "OLD228", "月度通讯津贴", "300", "MONTH", "ASSIGNMENT", "MEAL", month+"-01")
	zero := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month="+month, planBody{"days": 0, "dates": []string{}}, f.NewID(), 200)
	x.assess226(month, "300", "0")
	root, cmd := x.term+"/settlement/", planBody{"periodId": period}
	prepared := x.b.call("POST", root+"prepare", cmd, f.NewID(), 200)
	legacy := x.importCandidate(prepared["id"].(string), func(trial *p.Trial) {
		if trial.Gross != "300.00" || trial.AbsenceRevision != "" || len(trial.Lines) != 1 || trial.Lines[0].Allowance == nil || trial.Lines[0].Time != nil {
			t.Fatal("只有固定津贴的候选不采用缺勤", trial.Gross, trial.AbsenceRevision)
		}
		trial.AbsenceRevision = zero["revision"].(string)
	})
	path := payrollAPI + "/trials/" + legacy.Trials[0].ID
	original := x.b.call("GET", path, nil, "", 200)
	if original["status"] != "READY" || original["absenceRevision"] != zero["revision"] {
		t.Fatal("旧候选保留原观察号", original["status"], original["absenceRevision"])
	}
	request := f.NewID()
	before := x.financialCounts()
	code, seal, err := x.b.response("POST", root+"confirm", planBody{"periodId": period, "candidateId": legacy.ID}, request)
	must(t, err)
	t.Log("纯固定津贴旧形状，缺勤、旧试算、候选、确认键、响应、原记账及确认后", zero["revision"], legacy.Trials[0].ID, legacy.ID, request, code, seal["message"], before, x.financialCounts())
	if code != 409 || before != x.financialCounts() || x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", request) != 0 {
		t.Fatal("旧候选不得借升级确认", code)
	}
	seal = x.importPriorAs(x.b, legacy.ID, request)
	if seal["candidateId"] != legacy.ID || seal["grossCents"] != float64(30000) || seal["trials"].([]any)[0].(planBody)["absenceRevision"] != zero["revision"] {
		t.Fatal("已封原件应按旧号重送且保留未用的观察号", code, seal["message"])
	}
	counts, writes := x.financialCounts(), trialRows321(x)
	retry := f.NewID()
	unchanged := x.b.call("POST", root+"prepare", cmd, retry, 409)
	read := x.b.call("GET", path, nil, "", 200)
	if unchanged["message"] != "来源、工资及税费均无变化" || counts != x.financialCounts() || writes != trialRows321(x) ||
		x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", retry) != 0 ||
		!reflect.DeepEqual(read["lines"], original["lines"]) || !reflect.DeepEqual(seal["trials"].([]any)[0].(planBody)["lines"], original["lines"]) ||
		read["absenceRevision"] != zero["revision"] || read["gross"] != "300.00" || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", zero["revision"]) != 0 {
		t.Fatal("无变化不得另办，也不得改写原件或补造采用", unchanged["message"], read["absenceRevision"])
	}
	t.Log("纯固定津贴旧候选已确认，无变更重办拒绝", seal["id"], retry, unchanged["message"], counts, writes, legacy.Trials[0].Lines[0].Adoption)
}

func TestExcludedAllowanceInLaterMonth228(t *testing.T) {
	checkAllowanceInLaterMonth228(t, true)
}

func TestIncludedAllowanceInLaterMonth228(t *testing.T) {
	checkAllowanceInLaterMonth228(t, false)
}

// Compare the wage result with its own unrestricted original. A source
// restriction must not drop the earning, its amount or the line position.
func checkAllowanceLine228(t *testing.T, path string, original, got planBody, amount string, restricted bool) {
	t.Helper()
	if got["id"] != original["id"] || got["gross"] != original["gross"] {
		t.Fatalf("%s 工资原号或总额不同 %v %v", path, got["id"], got["gross"])
	}
	rows := got["lines"].([]any)
	if len(rows) != len(original["lines"].([]any)) {
		t.Fatalf("%s 工资行数变化", path)
	}
	var seen int
	for i, raw := range original["lines"].([]any) {
		old, line := raw.(planBody), rows[i].(planBody)
		if line["originalLine"] != float64(i+1) || line["displayAmount"] != old["displayAmount"] ||
			line["resultItem"] != old["resultItem"] || line["resultItemName"] != old["resultItemName"] {
			t.Fatalf("%s 工资行、项目或显示金额不同 %v %d", path, got["id"], i+1)
		}
		basis, ok := old["allowance"].(planBody)
		if !ok {
			continue
		}
		seen++
		if amount == "" || line["displayAmount"] != amount || old["revision"] == "" || old["adoptionId"] == "" {
			t.Fatal("需核实发津贴和实际采用", old)
		}
		if !restricted {
			for _, k := range []string{"awardId", "revision", "deliveryId", "adoptionId", "allowance"} {
				if old[k] == nil || !reflect.DeepEqual(line[k], old[k]) {
					t.Fatalf("%s 获权分配未保留 %s", path, k)
				}
			}
			continue
		}
		checkRestrictedWageLine228(t, path, got["id"], line)
		body, err := json.Marshal(got)
		must(t, err)
		for _, field := range []any{old["awardId"], old["revision"], old["deliveryId"], old["adoptionId"], basis["sourceId"], basis["planRevision"]} {
			if id, ok := field.(string); ok && id != "" && strings.Contains(string(body), id) {
				t.Errorf("%s 工资 %v 仍含旧待遇标识 %s", path, got["id"], id)
			}
		}
	}
	if amount != "" && seen != 1 || amount == "" && seen != 0 {
		t.Fatalf("%s 津贴应计额 %q 与行数 %d 不符", path, amount, seen)
	}
}

func checkRestrictedWageLine228(t *testing.T, path string, id any, line planBody) {
	t.Helper()
	var leaked []string
	for _, k := range []string{"awardId", "revision", "deliveryId", "adoptionId", "allowance", "version", "componentId",
		"amount", "unit", "frequency", "mapping", "covered", "exact", "appliedSteps", "calculation", "time"} {
		if _, ok := line[k]; ok {
			leaked = append(leaked, k)
		}
	}
	if len(leaked) > 0 {
		t.Errorf("%s 工资 %v 原行 %v 金额 %v 仍带旧决定或派生依据 %v", path, id, line["originalLine"], line["displayAmount"], leaked)
	}
}

func (x *payrollCase) setHistory228(enabled bool) {
	x.t.Helper()
	if enabled {
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'history')", x.f.instance, x.b.subject, x.id)
	} else {
		x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='history'", x.b.subject, x.id)
	}
}

func checkAllowanceInLaterMonth228(t *testing.T, excluded bool) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "前期个人津贴原候选")
	const day = "2027-04-01"
	period := x.period("2027-04", "CALENDAR")
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	grant, command := newAllowance226(x, "T-228", "次月撤去的津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", day)
	gross, amount, outcome := "8300", "8300.00", "INCLUDED"
	if excluded {
		gross, amount, outcome = "8000", "8000.00", "EXCLUDED"
		setup := x.b.call("GET", payrollAPI+"/setup?assignmentId="+x.id, nil, "", 200)
		original := setup["memberships"].([]any)[0].(planBody)
		x.b.call("POST", x.term+"/membership", planBody{"from": day, "expectedVersion": original["revision"],
			"shares": []planBody{{"groupId": x.group["id"], "percent": "100", "eligibility": "EXCEPT:" + command["componentId"].(string)}}}, f.NewID(), 200)
	}
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", gross, "0")
	path := x.term + "/settlement"
	prepare := planBody{"periodId": period}
	prepareKey := f.NewID()
	candidate := x.b.call("POST", path+"/prepare", prepare, prepareKey, 200)
	first := candidate["trials"].([]any)[0].(planBody)
	proof := first["eligibility"].([]any)[0].(planBody)
	if proof["outcome"] != outcome || proof["revision"] != grant["revision"] || first["gross"] != amount {
		t.Fatal("四月候选应保留原资格和金额", proof, first["gross"])
	}
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	m.grant(m.role("basepay", "enterprise", m.enterprise), x.id, "duty", nil)
	access := m.groupDuty(m.payrollRole("四月当期工资", "payroll.read", "payroll.run"), nil, x.group)
	paid := "300.00"
	if excluded {
		paid = ""
	}
	current := func(when string, restricted bool) {
		t.Helper()
		before := trialRows321(x)
		result := m.clerk.call("GET", payrollAPI+"/trials/"+first["id"].(string), nil, "", 200)
		checkAllowanceLine228(t, when, first, result, paid, restricted)
		if result["gross"] != amount || result["eligibility"] != nil || result["allowanceVersions"] != nil {
			t.Fatal("无历史权时只能取当期工资和获权行", when, result)
		}
		for _, suffix := range []string{"", "&assignment=" + x.id} {
			row := m.clerk.call("GET", payrollAPI+"/workbench?period="+period+suffix, nil, "", 200)["terms"].([]any)[0].(planBody)
			if row["assignmentId"] != x.id || row["history"] != false || row["canRun"] != true || row["combinedGross"] != amount ||
				row["latest"] != nil || row["trials"] != nil || row["eligibility"] != nil {
				t.Errorf("%s %s 当期工资号 %v 金额 %s 与工作台不符，能否算 %v，合计 %v，最近工资 %v", when, outcome, first["id"], amount, row["canRun"], row["combinedGross"], row["latest"])
			}
			if excluded {
				body, err := json.Marshal(row)
				must(t, err)
				if strings.Contains(string(body), grant["revision"].(string)) {
					t.Fatal("无历史权不能返回被排除津贴的修订", when, row)
				}
			}
		}
		if trialRows321(x) != before {
			t.Fatal("按号和工作台读取不得写入", when)
		}
	}
	current("五月撤发前", false)
	history := x.setHistory228
	history(false)
	latest := x.b.call("GET", x.term, nil, "", 200)
	if latest["history"] != false || !slices.ContainsFunc(latest["sources"].([]any), func(raw any) bool {
		source := raw.(planBody)
		return source["sourceId"] == grant["allowanceId"] && source["revision"] == grant["revision"] && source["amount"] == grant["quote"].(planBody)["amount"]
	}) {
		t.Fatal("无历史权仍能核当前有效月额分配", grant["revision"])
	}
	history(true)
	command["from"], command["allowanceId"], command["expectedVersion"], command["withdraw"] = "2027-05-01", grant["allowanceId"], grant["revision"], true
	delete(command, "amount")
	x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", command, f.NewID(), 200)
	current("五月撤发后", true)
	ref := payrollAPI + "/trials/" + first["id"].(string)
	desk := payrollAPI + "/workbench?period=" + period + "&assignment=" + x.id
	other := x.payGroup("OTHER-228", "CALENDAR", 11)
	m.groupDuty(m.payrollRole("仅另一组", "payroll.read"), nil, other)
	m.revoke(access)
	before := trialRows321(x)
	m.clerk.call("GET", desk, nil, "", 404)
	m.clerk.call("GET", ref, nil, "", 404)
	m.clerk.call("GET", ref+"/comparison?previousTrialId="+f.NewID(), nil, "", 404)
	allowed := x.b.call("GET", desk, nil, "", 200)["terms"].([]any)[0].(planBody)
	if allowed["history"] != true || allowed["latest"].(planBody)["id"] != first["id"] || !slices.ContainsFunc(allowed["eligibility"].([]any), func(raw any) bool {
		line := raw.(planBody)
		return line["outcome"] == outcome && line["revision"] == grant["revision"]
	}) {
		t.Fatal("历史获权者应仍能核四月分配依据", allowed)
	}
	if old := x.b.call("GET", ref+"/replay", nil, "", 200); old["gross"] != amount || !reflect.DeepEqual(old["eligibility"], first["eligibility"]) || trialRows321(x) != before {
		t.Fatal("四月原号及原采用应可重演且不新增", old["id"])
	}
	m.groupDuty(m.payrollRole("恢复四月金额读", "payroll.read"), nil, x.group)
	if restored := m.clerk.call("GET", ref, nil, "", 200); restored["gross"] != amount || restored["eligibility"] != nil {
		t.Fatal("恢复原组金额后只应回获权工资", restored["id"])
	}
	// The principal has assignment-wide payroll access, including the
	// unfiltered term endpoint. Only the M09 history grant changes here.
	withHistory := x.b.call("GET", x.term, nil, "", 200)
	var protected []string
	for _, raw := range withHistory["sources"].([]any) {
		source := raw.(planBody)
		if source["sourceId"] == grant["allowanceId"] && source["revision"] == grant["revision"] {
			for _, field := range []string{"sourceId", "revision", "adoptionId", "deliveryId", "awardId"} {
				if value, ok := source[field].(string); ok && value != "" {
					protected = append(protected, value)
				}
			}
		}
	}
	if len(protected) == 0 {
		t.Fatal("有历史权应能查四月原待遇", grant["revision"])
	}
	history(false)
	receipt := payrollAPI + "/trial-receipts/" + first["submissionId"].(string)
	m.clerk.call("GET", receipt, nil, "", 404)
	for _, endpoint := range []string{ref, ref + "/replay", receipt, ref + "/comparison?previousTrialId=" + f.NewID()} {
		checkAllowanceLine228(t, endpoint, first, x.b.call("GET", endpoint, nil, "", 200), paid, true)
	}
	x.b.call("GET", path+"?periodId="+period, nil, "", 403)
	deniedKey := f.NewID()
	countReceipt := func(key string) int {
		return x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", x.f.instance, x.b.subject, key)
	}
	if countReceipt(prepareKey) != 1 || countReceipt(deniedKey) != 0 {
		t.Fatal("应仅有原准备请求")
	}
	x.b.call("POST", path+"/prepare", prepare, prepareKey, 403)
	x.b.call("POST", path+"/prepare", prepare, deniedKey, 403)
	for _, suffix := range []string{"?period=" + period, ""} {
		state := x.b.call("GET", x.term+suffix, nil, "", 200)
		if state["history"] != false || len(state["trials"].([]any)) != 0 {
			t.Fatal("撤历史权后仍披露试算历史", suffix, state)
		}
		data, err := json.Marshal(state)
		must(t, err)
		if slices.ContainsFunc(protected, func(value string) bool { return strings.Contains(string(data), value) }) {
			t.Errorf("撤历史权后任职来源 %q 仍带四月津贴修订、下发或采用标识，原分配 %v", suffix, grant["revision"])
		}
		for _, raw := range state["sources"].([]any) {
			source := raw.(planBody)
			if source["purpose"] == "RECURRING_ALLOWANCE" {
				t.Errorf("任职来源 %q 仍有旧决定 %v 金额 %v 采用 %v", suffix, source["revision"], source["amount"], source["adoptionId"])
			}
		}
	}
	history(true)
	checkAllowanceLine228(t, "恢复本人回执", first, x.b.call("GET", receipt, nil, "", 200), paid, false)
	retried := x.b.call("POST", path+"/prepare", prepare, prepareKey, 200)
	if retried["id"] != candidate["id"] || countReceipt(prepareKey) != 1 || countReceipt(deniedKey) != 0 {
		t.Fatal("旧键应取回同一候选，新键无回执", retried["id"])
	}
	checkAllowanceLine228(t, "恢复准备回执", first, retried["trials"].([]any)[0].(planBody), paid, false)
	t.Log("准备请求原键和新键分别拒绝，恢复原键回原件，两回执数", prepareKey, deniedKey, countReceipt(prepareKey), countReceipt(deniedKey))
	if restored := x.b.call("GET", x.term, nil, "", 200); !reflect.DeepEqual(restored["sources"], withHistory["sources"]) {
		t.Fatal("恢复历史后须仍能从任职打开原来源")
	}
	if again := x.b.call("GET", ref, nil, "", 200); !reflect.DeepEqual(again["eligibility"], first["eligibility"]) || trialRows321(x) != before {
		t.Fatal("恢复历史应可回原分配，查询不得新增")
	}
	id := candidate["id"].(string)
	t.Log("四月任职、资格结果、原分配、工资原号、金额和封存候选", x.id, outcome, grant["revision"], first["id"], amount, id)
	t.Log("本人请求、下发、采用、准备请求，受限时结算读及准备重送 403，查读前后", first["submissionId"], proof["deliveryId"], proof["adoptionId"], prepareKey, before, trialRows321(x))
	for _, raw := range first["lines"].([]any) {
		line := raw.(planBody)
		t.Log("原行、项目、显示金额、原采用", line["originalLine"], line["resultItem"], line["displayAmount"], line["adoptionId"])
	}
	if row := settlementRow(x.b, path+"?periodId="+period, "candidates", id); row["canConfirm"] == true || row["needsRecalculation"] == true || row["canCancel"] != true {
		t.Fatal("次月重新下发不应阻断本月工资依据", row)
	}
	sealed := x.importPriorPublication(id)
	frozen := sealed["trials"].([]any)[0].(planBody)
	if frozen["id"] != first["id"] || !reflect.DeepEqual(frozen["eligibility"], first["eligibility"]) || !reflect.DeepEqual(frozen["lines"], first["lines"]) || !reflect.DeepEqual(frozen["allowanceVersions"], first["allowanceVersions"]) {
		t.Fatal("确认应沿用原试算、应得行、资格与原采用", frozen)
	}
	x.b.call("POST", path+"/prepare", prepare, f.NewID(), 409)
	t.Log("确认封存原号", sealed["id"])
}

// Start with a received allocation instead of seeding a payroll adoption.
func recurringAllocation228(x *payrollCase, start string) (planBody, planBody) {
	x.t.Helper()
	component := fixed210("MID228", "逐人交通津贴", "300", "MONTH")
	component["entitlement"] = "ASSIGNMENT"
	plan := x.b.call("POST", plans210, newPlan210("MID-228", planBody{"mode": "ENTERPRISE"}, component), f.NewID(), 200)
	command := planBody{"planId": plan["objectId"], "planRevision": plan["revision"], "componentId": component["id"], "payAssignment": x.id, "from": start, "mode": "FIXED", "amount": "300"}
	return component, x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", command, f.NewID(), 200)
}

func recurringMapping228(x *payrollCase, component planBody, day string) planBody {
	x.t.Helper()
	return x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE", "item": "ALLOWANCE", "from": day, "expectedRevision": "", "frequency": "MONTH", "factor": 1}, f.NewID(), 200)
}

func TestMappingFromFirstEligibleDay228(t *testing.T) {
	const april, mid = "2027-04-01", "2027-04-16"
	x := newPayrollNamed(t, "MONTH", "半月资格与有效映射")
	x.award("FIRST", april, "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	group := x.group
	for _, change := range []struct{ date, eligibility string }{{april, "BASE_ONLY"}, {mid, "REGULAR"}} {
		group = x.b.call("POST", payrollAPI+"/groups", planBody{"id": group["id"], "expectedVersion": group["revision"], "from": change.date, "code": group["code"], "name": group["name"], "employerId": group["employerId"], "basis": group["basis"], "payDay": group["payDay"], "eligibility": change.eligibility}, f.NewID(), 200)
	}
	component, grant := recurringAllocation228(x, april)
	row := func() planBody {
		return x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	}
	if v := row(); v["canRun"] != false || !strings.Contains(v["issue"].(string), mid) {
		t.Fatal("只有后半月需要津贴映射", v["issue"], v["canRun"])
	}
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	mapping := recurringMapping228(x, component, mid)
	if v := row(); v["canRun"] != true {
		t.Fatal("计薪段映射齐备后应可办理", v["issue"])
	}
	result := x.run(period, f.NewID())
	decisions := result["eligibility"].([]any)
	if len(decisions) != 2 || result["gross"] != "8150.00" {
		t.Fatal("基本工资与 300 × 15/30", result["gross"], decisions)
	}
	excluded, included := decisions[0].(planBody), decisions[1].(planBody)
	if excluded["from"] != april || excluded["until"] != mid || excluded["outcome"] != "EXCLUDED" || excluded["mappingRevision"] != nil ||
		included["from"] != mid || included["outcome"] != "INCLUDED" || included["mappingRevision"] != mapping["revision"] ||
		excluded["revision"] != grant["revision"] || included["revision"] != grant["revision"] {
		t.Fatal("两个期间应分别保存原资格、适用映射与同一分配", decisions)
	}
}

func TestExcludedOriginalBeforeAdoption228(t *testing.T) {
	const march, april = "2027-03-01", "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "前期补映射后原候选")
	x.award("FIRST", april, "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	component, grant := recurringAllocation228(x, march)
	recurringMapping228(x, component, april)
	setup := x.b.call("GET", payrollAPI+"/setup?assignmentId="+x.id, nil, "", 200)
	member := setup["memberships"].([]any)[0].(planBody)
	x.b.call("POST", x.term+"/membership", planBody{"from": april, "expectedVersion": member["revision"], "shares": []planBody{{"groupId": x.group["id"], "percent": "100", "eligibility": "EXCEPT:" + component["id"].(string)}}}, f.NewID(), 200)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8000", "0")
	path := x.term + "/settlement"
	cmd := planBody{"periodId": period}
	candidate := x.b.call("POST", path+"/prepare", cmd, f.NewID(), 200)
	original := candidate["trials"].([]any)[0].(planBody)
	decision := original["eligibility"].([]any)[0].(planBody)
	if decision["revision"] != grant["revision"] || decision["outcome"] != "EXCLUDED" || decision["received"] != true || decision["adoptionId"] != nil {
		t.Fatal("原候选仅已收件", decision)
	}
	recurringMapping228(x, component, march)
	x.recover()
	if n := x.f.scalar("SELECT count(*) FROM payroll.adoption WHERE instance_id=$1 AND source_id=$2 AND version=1", x.f.instance, decision["sourceId"]); n != 1 {
		t.Fatal("补齐三月映射后同一原下发应有一次采用", n)
	}
	id := candidate["id"].(string)
	if view := settlementRow(x.b, path+"?periodId="+period, "candidates", id); view["canConfirm"] == true || view["needsRecalculation"] == true || view["canCancel"] != true {
		t.Fatal("当期排除依据未变，旧件不应要求重算", view)
	}
	seal := x.importPriorPublication(id)
	frozen := seal["trials"].([]any)[0].(planBody)
	if frozen["id"] != original["id"] || frozen["gross"] != "8000.00" || !reflect.DeepEqual(frozen["eligibility"], original["eligibility"]) {
		t.Fatal("确认应保留未采用时的四月原件", frozen)
	}
	x.b.call("POST", path+"/prepare", cmd, f.NewID(), 409)
}

func TestPriorGrantKeepsOriginalAllowanceLines228(t *testing.T) {
	const april = "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "两项津贴原行与前期补登")
	period := x.period("2027-04", "CALENDAR")
	x.award("FIRST", april, "8000", nil)
	x.mapping(1, "")
	transport, transportCmd := newAllowance226(x, "R4-T", "交通津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", april)
	duty, dutyCmd := newAllowance226(x, "R4-D", "值班津贴", "120", "MONTH", "ASSIGNMENT", "ALLOWANCE", april)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8420", "0")
	path := x.term + "/settlement"
	cmd := planBody{"periodId": period}
	candidate := x.b.call("POST", path+"/prepare", cmd, f.NewID(), 200)
	// Earlier writers ordered different allowances by the part's position
	// within its own delivery. Import the other possible original ordering.
	legacy := x.importCandidate(candidate["id"].(string), func(trial *p.Trial) {
		if len(trial.Lines) != 3 || trial.Lines[1].Allowance == nil || trial.Lines[2].Allowance == nil {
			t.Fatal("缺两份津贴原行", trial.Lines)
		}
		trial.Lines[1], trial.Lines[2] = trial.Lines[2], trial.Lines[1]
	})
	trialID := legacy.Trials[0].ID
	original := x.b.call("GET", payrollAPI+"/trials/"+trialID, nil, "", 200)
	grant, change := transport, transportCmd
	if legacy.Trials[0].Lines[2].Allowance.Source == duty["allowanceId"] {
		grant, change = duty, dutyCmd
	}
	change["from"], change["allowanceId"], change["expectedVersion"] = "2027-03-01", grant["allowanceId"], grant["revision"]
	x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", change, f.NewID(), 200)
	if fresh := x.run(period, f.NewID()); fresh["gross"] != "8420.00" {
		t.Fatal("补三月分配后四月原额", fresh["gross"])
	}
	if view := settlementRow(x.b, path+"?periodId="+period, "candidates", legacy.ID); view["canConfirm"] == true || view["needsRecalculation"] == true || view["canCancel"] != true {
		t.Fatal("原行未变且旧候选只可取消", view)
	}
	seal := x.importPriorPublication(legacy.ID)
	sealed := seal["trials"].([]any)[0].(planBody)
	if sealed["id"] != trialID || sealed["gross"] != "8420.00" || !reflect.DeepEqual(sealed["lines"], original["lines"]) || !reflect.DeepEqual(sealed["eligibility"], original["eligibility"]) {
		t.Fatal("须保留原号、原行顺序、原资格与各自采用", sealed["id"], sealed["lines"])
	}
	x.b.call("POST", path+"/prepare", cmd, f.NewID(), 409)
}

func TestUnrelatedPlanKeepsOriginalEligibility228(t *testing.T) {
	const april = "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "四月原资格与五月同名项目")
	period := x.period("2027-04", "CALENDAR")
	x.award("FIRST", april, "8000", nil)
	x.mapping(1, "")
	grant, _ := newAllowance226(x, "APR-228", "交通津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", april)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8300", "0")
	path := x.term + "/settlement"
	cmd := planBody{"periodId": period}
	candidate := x.b.call("POST", path+"/prepare", cmd, f.NewID(), 200)
	before := candidate["trials"].([]any)[0].(planBody)
	original := before["eligibility"].([]any)[0].(planBody)
	if original["outcome"] != "INCLUDED" || original["sourceId"] != grant["allowanceId"] || original["name"] != "交通津贴" {
		t.Fatal("当时的原来源与显示名", original)
	}
	other := fixed210("MAY-228", "交通津贴", "900", "MONTH")
	plan := newPlan210("MAY-228", planBody{"mode": "ENTERPRISE"}, other)
	plan["effectiveDate"] = "2027-05-01"
	x.b.call("POST", plans210, plan, f.NewID(), 200)
	recurringMapping228(x, other, f.DefaultEffectiveDate)
	stored := x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string), nil, "", 200)
	if stored["status"] != "READY" || !reflect.DeepEqual(stored["eligibility"], before["eligibility"]) {
		t.Fatal("五月才有的项目采用默认映射日期，四月原件仍应就绪", stored["status"])
	}
	fresh := x.run(period, f.NewID())
	now := fresh["eligibility"].([]any)[0].(planBody)
	if now["componentId"] != original["componentId"] || !reflect.DeepEqual(now, original) || fresh["gross"] != "8300.00" {
		t.Fatal("五月才生效的同名项目须保留四月资格、采用和名称", now, fresh["gross"])
	}
	id := candidate["id"].(string)
	if row := settlementRow(x.b, path+"?periodId="+period, "candidates", id); row["canConfirm"] == true || row["needsRecalculation"] == true || row["canCancel"] != true {
		t.Fatal("四月原候选不可新确认，来源未变", row)
	}
	seal := x.importPriorPublication(id)
	frozen := seal["trials"].([]any)[0].(planBody)
	if frozen["id"] != before["id"] || !reflect.DeepEqual(frozen["eligibility"], before["eligibility"]) || !reflect.DeepEqual(frozen["lines"], before["lines"]) {
		t.Fatal("封存保留当时的显示名、资格、原采用和工资行", frozen["eligibility"])
	}
	x.b.call("POST", path+"/prepare", cmd, f.NewID(), 409)
}

func TestPlanNatureChangesUnassignedPeriod228(t *testing.T) {
	const start, change, end = "2027-04-01", "2027-04-16", "2027-05-01"
	x := newPayrollNamed(t, "MONTH", "四月中旬调整未分配项目性质")
	period := x.period("2027-04", "CALENDAR")
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	item := fixed210("TRAVEL-228", "交通津贴", "300", "MONTH")
	other := fixed210("DUTY-228", "值班津贴", "120", "MONTH")
	item["entitlement"], other["entitlement"] = "ASSIGNMENT", "ASSIGNMENT"
	plan := x.b.call("POST", plans210, newPlan210("NATURE-228", planBody{"mode": "ENTERPRISE"}, item, other), f.NewID(), 200)
	recurring := recurringMapping228(x, item, start)
	recurringMapping228(x, other, start)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8000", "0")
	path := x.term + "/settlement"
	candidate := x.b.call("POST", path+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
	before := candidate["trials"].([]any)[0].(planBody)
	item["nature"], item["entitlement"] = "BASIC", ""
	x.b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, change, planBody{"components": []planBody{item, other}}), f.NewID(), 200)
	original := x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string), nil, "", 200)
	if original["status"] != "STALE" || !reflect.DeepEqual(original["eligibility"], before["eligibility"]) || !reflect.DeepEqual(original["lines"], before["lines"]) {
		t.Fatal("原号须保留调整前的两项全月依据并标待重算", original["status"], original["eligibility"])
	}
	id := candidate["id"].(string)
	if row := settlementRow(x.b, path+"?periodId="+period, "candidates", id); row["canConfirm"] == true || row["needsRecalculation"] != true {
		t.Fatal("当天起实际资格期间改变，原候选须待重算", row["canConfirm"], row["needsRecalculation"])
	}
	x.b.call("POST", path+"/confirm", planBody{"periodId": period, "candidateId": id}, f.NewID(), 409)
	fresh := x.run(period, f.NewID())
	rows := fresh["eligibility"].([]any)
	expected := map[any]string{item["id"]: change, other["id"]: end}
	for _, raw := range rows {
		r := raw.(planBody)
		if r["outcome"] != "UNASSIGNED" || r["from"] != start || r["until"] != expected[r["componentId"]] {
			t.Fatal("按各自计划生效段核未分配", r)
		}
		delete(expected, r["componentId"])
	}
	if len(expected) != 0 || fresh["gross"] != "8000.00" || !reflect.DeepEqual(fresh["lines"], before["lines"]) {
		t.Fatal("未分配项目没有新增工资行", fresh["gross"], rows)
	}
	setup := x.b.call("GET", payrollAPI+"/setup", nil, "", 200)
	found := false
	for _, raw := range setup["eligibilityChoices"].([]any) {
		r := raw.(planBody)
		if r["id"] == "EXCEPT:"+item["id"].(string) {
			found = true
			if r["from"] != start || r["until"] != change {
				t.Fatal("办理选项也须遵守同一段日期", r)
			}
		}
	}
	if !found {
		t.Fatal("核不到上半月仍可选择的津贴")
	}
	// This stable component now also serves as base pay. Configuring that
	// purpose cannot replace a mapping adopted for its earlier allowance.
	next := x.b.call("POST", path+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
	nextTrial := next["trials"].([]any)[0].(planBody)
	base := x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": item["id"], "purpose": "BASE_PAY",
		"from": f.DefaultEffectiveDate, "item": "BASIC", "factor": 1, "frequency": "MONTH", "expectedRevision": ""}, f.NewID(), 200)
	for purpose, revision := range map[string]any{"BASE_PAY": base["revision"], "RECURRING_ALLOWANCE": recurring["revision"]} {
		setup := x.b.call("GET", payrollAPI+"/mappings?componentId="+item["id"].(string)+"&purpose="+purpose+"&businessAt="+start, nil, "", 200)
		for _, field := range []string{"records", "history", "changes"} {
			rows := setup[field].([]any)
			if len(rows) != 1 || rows[0].(planBody)["revision"] != revision {
				t.Fatal("按组成项和用途查到所属记录及日志", purpose, field, rows)
			}
		}
	}
	stored := x.b.call("GET", payrollAPI+"/trials/"+nextTrial["id"].(string), nil, "", 200)
	if stored["status"] != "READY" || !reflect.DeepEqual(stored["eligibility"], nextTrial["eligibility"]) {
		t.Fatal("另一用途映射不影响已采用的津贴依据", stored["status"])
	}
	if row := settlementRow(x.b, path+"?periodId="+period, "candidates", next["id"].(string)); row["canConfirm"] == true || row["needsRecalculation"] == true || row["canCancel"] != true {
		t.Fatal("仅配置另一用途不应要求重算或开放旧件确认", row["needsRecalculation"])
	}
	seal := x.importPriorPublication(next["id"].(string))
	sealed := seal["trials"].([]any)[0].(planBody)
	if sealed["id"] != nextTrial["id"] || !reflect.DeepEqual(sealed["eligibility"], nextTrial["eligibility"]) || !reflect.DeepEqual(sealed["lines"], nextTrial["lines"]) {
		t.Fatal("用原号封存月内两段依据及原工资行", sealed["id"])
	}
}

func TestOnlyExcludedPost228(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "同人三岗资格")
	const day = "2027-04-01"
	const prior = "2027-03-01"
	paid := x.secondPost(day)
	excluded := x.additionalGradedPost(prior, x.grade)
	x.award("FIRST", day, "8000", nil)
	paid.award("FIRST", day, "2000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	paid.membership(x.group, day, "兼岗聘用", "")
	previous := excluded.membership(x.group, prior, "兼岗聘用", "")
	_, assigned := newAllowance226(excluded, "SC-228", "当班补贴", "25", "DAY", "ASSIGNMENT", "MEAL", prior)
	duplicate := fixed210("T228", "当班补贴", "10", "MONTH")
	x.b.call("POST", plans210, newPlan210("OTHER-228", planBody{"mode": "ENTERPRISE"}, duplicate), f.NewID(), 200)
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": duplicate["id"], "purpose": "RECURRING_ALLOWANCE", "item": "ALLOWANCE", "from": prior, "frequency": "MONTH", "factor": 1, "expectedRevision": ""}, f.NewID(), 200)
	choice := "EXCEPT:" + assigned["componentId"].(string)
	excluded.b.call("POST", excluded.term+"/membership", planBody{"from": day, "expectedVersion": previous["revision"], "shares": []planBody{{"groupId": x.group["id"], "percent": "100", "eligibility": choice}}}, f.NewID(), 200)
	setup := x.b.call("GET", payrollAPI+"/setup?assignmentId="+excluded.id, nil, "", 200)
	var label string
	for _, raw := range setup["eligibilityChoices"].([]any) {
		v := raw.(planBody)
		if v["id"] == choice {
			label = v["name"].(string)
		}
	}
	if !strings.Contains(label, "SC-228-226/SC-228") {
		t.Fatal("同名选项缺计划和项目编号", label)
	}
	detail := func(id string) planBody {
		t.Helper()
		return x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+id, nil, "", 200)["terms"].([]any)[0].(planBody)
	}
	before := trialRows321(x)
	t.Log("工资期、主岗、可计兼岗、全排除兼岗、已分配日额项目", period, x.id, paid.id, excluded.id, assigned["componentId"])
	if v := detail(excluded.id); v["canRun"] != false || v["issue"] != "工资期内没有有效工资输入" || !slices.ContainsFunc(v["eligibility"].([]any), func(raw any) bool {
		return raw.(planBody)["componentId"] == assigned["componentId"] && raw.(planBody)["outcome"] == "EXCLUDED"
	}) {
		t.Fatal("全排除的兼岗应显示资格依据且不催取出勤", v)
	}
	x.b.call("POST", excluded.term+"/trials", planBody{"periodId": period}, f.NewID(), 422)
	members := detail(x.id)["runMembers"].([]any)
	if len(members) != 2 || slices.Contains(members, any(excluded.id)) {
		t.Fatal("同人可办岗", members)
	}
	if trialRows321(x) != before {
		t.Fatal("查排除岗和拒算不得增加工资或采用")
	}
	x.b.call("POST", payrollAPI+"/trial-batches", planBody{"periodId": period, "assignments": members}, f.NewID(), 200)
	after := trialRows321(x)
	if detail(x.id)["combinedGross"] != "10000.00" {
		t.Fatal("两份有工资输入的任职未合计")
	}
	checkExcluded := func(row planBody) {
		t.Helper()
		if row["assignmentId"] != excluded.id || row["canRun"] != false || row["runAllowed"] != false ||
			row["issue"] != "工资期内没有有效工资输入" || row["runMembers"] != nil || row["combinedGross"] != nil ||
			row["sources"] != nil || row["latest"] != nil || row["trials"] != nil {
			t.Fatal("排除岗只解释资格，不带同人办理、工资或出勤", row)
		}
	}
	checkExcluded(detail(excluded.id))
	list := x.b.call("GET", payrollAPI+"/workbench?period="+period, nil, "", 200)
	rows := list["terms"].([]any)
	index := slices.IndexFunc(rows, func(raw any) bool { return raw.(planBody)["assignmentId"] == excluded.id })
	if list["total"] != float64(3) || len(rows) != 3 || index < 0 {
		t.Fatal("同人两岗有工资，第三岗应保留排除说明", list)
	}
	checkExcluded(rows[index].(planBody))
	if trialRows321(x) != after {
		t.Fatal("查两岗合计和排除岗不得增加工资或采用")
	}
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "10000", "0")
	candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
	if len(candidate["trials"].([]any)) != 2 {
		t.Fatal("同人候选应仅含两份可计工资", candidate["trials"])
	}
	seen := map[string]bool{}
	for _, raw := range candidate["trials"].([]any) {
		trial := raw.(planBody)
		id := trial["assignmentId"].(string)
		if seen[id] || !slices.Contains(members, any(id)) {
			t.Fatal("封存应只取实际计薪岗各一次", id)
		}
		seen[id] = true
		t.Log("两岗合计 10000.00，封存候选、任职、原试算及毛薪", candidate["id"], id, trial["id"], trial["gross"])
	}
	// A later first allowance cannot hide missing attribution on earlier active days.
	gap := x.additionalGradedPost("2027-03-15", x.grade)
	if gap.id == paid.id || gap.id == excluded.id || paid.id == excluded.id {
		t.Fatal("三个兼岗应有各自的任职原号", paid.id, excluded.id, gap.id)
	}
	const mid = "2027-04-16"
	_, late := newAllowance226(gap, "LATE228", "后半月津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", mid)
	gap.b.call("POST", gap.term+"/membership", planBody{"from": mid, "basis": "后半月通知",
		"shares": []planBody{{"groupId": x.group["id"], "percent": "100", "eligibility": "EXCEPT:" + late["componentId"].(string)}}}, f.NewID(), 200)
	if row := detail(gap.id); row["canRun"] != false || !strings.Contains(row["issue"].(string), "归属") {
		t.Fatal("首笔待遇前的在岗日归属仍待补", row)
	}
	t.Log("缺上半月归属的兼岗", gap.id)
	x.b.call("POST", payrollAPI+"/trial-batches", planBody{"periodId": period, "assignments": members}, f.NewID(), 409)
	x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 409)
}
