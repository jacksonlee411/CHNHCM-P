//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"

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
	change := planBody{"expectedVersion": bobPrior["revision"], "from": "2027-05-01", "basis": "本期交通资格", "shares": []planBody{share}}
	key := f.NewID()
	selected := bob.b.call("POST", bob.term+"/membership", change, key, 200)
	if replay := bob.b.call("POST", bob.term+"/membership", change, key, 200); replay["revision"] != selected["revision"] {
		t.Fatal("归组重送改变原号")
	}
	bob.b.call("POST", bob.term+"/membership", change, f.NewID(), 409)
	// An up-to-date older window changes another field on the same share.
	preserved := bob.membership(group, "2027-05-01", "", selected["revision"].(string))
	if preserved["shares"].([]any)[0].(planBody)["eligibility"] != choice || preserved["basis"] != change["basis"] {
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
	bob.b.call("POST", "/api/v1/compensation/assignments/"+bob.id+"/allowances", planBody{"planId": plan["objectId"], "componentId": transport["id"], "planRevision": plan["revision"], "allowanceId": bobGrant["allowanceId"], "expectedVersion": bobGrant["revision"], "payAssignment": bob.id, "from": "2027-05-01", "mode": "FIXED", "withdraw": true}, f.NewID(), 200)
	reader := bob.f.login("reader", bob.f.readPassword)
	bob.f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", bob.f.instance, reader.subject, bob.sample.person)
	bob.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", bob.f.instance, reader.subject, bob.id)
	link := payrollAPI + "/trials/" + b1["id"].(string)
	view := reader.call("GET", link, nil, "", 200)
	if decision(view, transport)["revision"] != bobGrant["revision"] {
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
	mainTrial := main.run(period, f.NewID())
	wrong := side.run(period, f.NewID())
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
	moved := main.memberCalendar(week, "2027-04", "2027-05-16", "调支付日", workCal["revision"].(string))
	paid := side.run(period, f.NewID())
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
	if main.f.scalar("SELECT count(*) FROM payroll.settlement_outbox") != 0 {
		t.Fatal("试算写入正式应付")
	}
	t.Logf("同库人员 %s 主岗 %s 兼岗 %s，S0/S1/S2 %s/%s/%s，地点原号 %s，R0/R1 %s/%s。主岗与错组 8733.33，与更正后兼岗 8800.00，差 66.67", main.sample.person, main.id, side.id, s0, s1, s2, b0["action"], b0["revision"], b1["revision"])
}
