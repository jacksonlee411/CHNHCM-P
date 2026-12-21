//go:build integration

package bootstrap_test

import (
	"maps"
	"strings"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// Each allowance is deliberately independent of both base-pay award streams.
// The two actual posts accrue for the entire month.
func TestPayrollPersonalAllowances225(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "许澄")
	side := x.secondPost("2027-04-01")
	x.award("FIRST", "2027-04-01", "8000", nil)
	side.award("FIRST", "2027-04-01", "2200", nil)
	x.mapping(1, "")
	april := x.period("2027-04", "CALENDAR")
	may := x.memberCalendar(x.group, "2027-05", "", "", "")["periodId"].(string)
	side.membership(x.group, "2027-04-01", "兼岗任用及发薪通知", "")
	transport := fixed210("PERSON", "按人交通津贴", "300", "MONTH")
	transport["entitlement"] = "PERSON"
	perPost := fixed210("POST", "按任职交通津贴", "300", "MONTH")
	perPost["entitlement"] = "ASSIGNMENT"
	follow := fixed210("FOLLOW", "岗位标准津贴", "300", "MONTH")
	meal := fixed210("MEAL", "出勤餐补", "25.50", "DAY")
	ops := fixed210("OPS", "运营岗位津贴", "200", "MONTH")
	all := []planBody{transport, perPost, follow, meal}
	plan := x.b.call("POST", plans210, newPlan210("PRO-225", planBody{"mode": "ENTERPRISE"}, all...), f.NewID(), 200)
	operations := x.b.call("POST", plans210, newPlan210("OPS-225", planBody{"mode": "ENTERPRISE"}, ops), f.NewID(), 200)
	retained := x.b.call("POST", plans210, newPlan210("RETAINED-225", planBody{"mode": "ENTERPRISE"},
		fixed210("OLD", "已退出的津贴", "99", "MONTH")), f.NewID(), 200)
	// A retained source can outlive its current projection, as in the historical bookmark fixture.
	x.f.exec("DELETE FROM compensation.plan_period WHERE instance_id=$1 AND plan_id=$2", x.f.instance, retained["objectId"])
	original := x.b.call("GET", resultPath210(plans210, retained)+"/history?sourceVersion="+retained["sourceVersion"].(string), nil, "", 200)
	if original["items"].([]any)[0].(planBody)["after"].(planBody)["revision"] != retained["revision"] {
		t.Fatal("无现行期间的计划没有保留原修订", original)
	}
	path := func(post *payrollCase) string { return "/api/v1/compensation/assignments/" + post.id + "/allowances" }
	decide := func(post *payrollCase, plan, component planBody, day, mode, pay string, prior planBody) planBody {
		t.Helper()
		view := x.b.call("GET", path(post)+"?businessAt="+day, nil, "", 200)
		var option planBody
		for _, raw := range view["choices"].([]any) {
			v := raw.(planBody)
			if v["planId"] == retained["objectId"] {
				t.Fatal("已退出的计划进入待遇候选", v)
			}
			if v["planId"] == plan["objectId"] && v["componentId"] == component["id"] {
				option = v
				break
			}
		}
		if option == nil || len(view["payers"].([]any)) != 2 {
			t.Fatal("待遇选项或双岗来源缺失", view)
		}
		cmd := planBody{"planId": plan["objectId"], "componentId": component["id"], "planRevision": option["planRevision"], "payAssignment": pay, "from": day, "mode": mode}
		if mode == "FIXED" {
			cmd["amount"] = component["amount"]
		}
		if prior != nil {
			cmd["allowanceId"], cmd["expectedVersion"] = prior["allowanceId"], prior["revision"]
		}
		key := f.NewID()
		saved := x.b.call("POST", path(post), cmd, key, 200)
		if v := x.b.call("POST", path(post), cmd, key, 200); v["revision"] != saved["revision"] {
			t.Fatal("重送产生新决定")
		}
		return saved
	}
	mapping := func(item planBody, target string) {
		x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": item["id"], "purpose": "RECURRING_ALLOWANCE", "item": target, "from": "1900-01-01", "frequency": item["frequency"], "factor": 1, "expectedRevision": ""}, f.NewID(), 200)
	}
	for _, item := range []planBody{transport, perPost, follow, ops} {
		mapping(item, "ALLOWANCE")
	}
	mapping(meal, "MEAL")
	person := decide(x, plan, transport, "2027-04-01", "FIXED", x.id, nil)
	mainPost := decide(x, plan, perPost, "2027-04-01", "FIXED", x.id, nil)
	sidePost := decide(side, plan, perPost, "2027-04-01", "FIXED", side.id, nil)
	floating := decide(x, plan, follow, "2027-04-01", "FOLLOW", x.id, nil)
	oper := decide(side, operations, ops, "2027-04-01", "FOLLOW", side.id, nil)
	if mainPost["allowanceId"] == sidePost["allowanceId"] {
		t.Fatal("不同任职共用了享受身份")
	}
	check := func(post *payrollCase, period, want string, expected map[string]string) planBody {
		t.Helper()
		v := post.run(period, f.NewID())
		actual := map[string]string{}
		for _, value := range v["lines"].([]any) {
			line := value.(planBody)
			if a, ok := line["allowance"].(planBody); ok {
				if a["sourceId"] != line["awardId"] || a["planSource"] == "" || a["scopeVersion"] == "" || a["entitlementMonth"] != v["month"] || line["adoptionId"] == "" {
					t.Fatal("待遇原件不完整", line)
				}
				actual[line["awardId"].(string)] = line["amount"].(string)
			}
		}
		if v["gross"] != want || !maps.Equal(expected, actual) {
			t.Fatal("多项同期采用", want, expected, v)
		}
		return v
	}
	id := func(m planBody) string { return m["allowanceId"].(string) }
	first := check(x, april, "8900.00", map[string]string{id(person): "300.00", id(mainPost): "300.00", id(floating): "300.00"})
	check(side, april, "2700.00", map[string]string{id(sidePost): "300.00", id(oper): "200.00"})
	check(x, may, "8900.00", map[string]string{id(person): "300.00", id(mainPost): "300.00", id(floating): "300.00"})
	transport["amount"] = "350"
	perPost["amount"] = "350"
	follow["amount"] = "350"
	x.b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, "2027-05-01", planBody{"components": all}), f.NewID(), 200)
	moved := decide(x, plan, transport, "2027-05-01", "FOLLOW", side.id, person)
	// Switch to an explicit 300 instead of using the 350 standard on the new payer.
	transport["amount"] = "300"
	final := decide(x, plan, transport, "2027-05-01", "FIXED", side.id, moved)
	if id(final) != id(person) {
		t.Fatal("跨月改派重建个人享受身份")
	}
	// Deliver version three first. Both callers are legitimate payers for this one stream.
	stream := id(person)
	events := map[float64]string{}
	state := x.b.call("GET", side.term, nil, "", 200)
	for _, raw := range state["sources"].([]any) {
		v := raw.(planBody)
		if v["sourceId"] == stream {
			events[v["version"].(float64)] = v["deliveryId"].(string)
		}
	}
	if events[2] == "" || events[3] == "" {
		t.Fatal("改派连续下发缺失", events)
	}
	send := func(n float64, want int) planBody {
		return x.b.call("POST", side.term+"/receive", planBody{"sourceId": stream, "deliveryId": events[n], "version": n}, "", want)
	}
	send(3, 200)
	if x.f.scalar("SELECT adopted FROM payroll.progress WHERE source_id=$1", stream) != 1 {
		t.Fatal("超前版提前采用")
	}
	x.f.exec("CREATE TRIGGER simulate_allowance_interrupt BEFORE UPDATE OF adopted ON payroll.progress FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()")
	send(2, 503)
	x.f.exec("DROP TRIGGER simulate_allowance_interrupt ON payroll.progress")
	if x.f.scalar("SELECT count(*) FROM payroll.adoption WHERE source_id=$1", stream) != 1 {
		t.Fatal("中断后留下半笔采用")
	}
	send(2, 200)
	send(3, 200)
	if x.f.scalar("SELECT count(*) FROM payroll.adoption WHERE source_id=$1", stream) != 3 {
		t.Fatal("补齐前驱或重复投递未恢复原采用")
	}
	check(x, may, "8650.00", map[string]string{id(mainPost): "300.00", id(floating): "350.00"})
	check(side, may, "3000.00", map[string]string{id(person): "300.00", id(sidePost): "300.00", id(oper): "200.00"})
	old := x.b.call("GET", payrollAPI+"/trials/"+first["id"].(string), nil, "", 200)
	if old["status"] != "READY" || old["gross"] != "8900.00" {
		t.Fatal("五月改派改变四月原件", old)
	}
	orig := x.b.call("GET", "/api/v1/compensation/allowances/"+id(person)+"/revisions/"+person["revision"].(string), nil, "", 200)
	if orig["payAssignment"] != x.id || orig["quote"].(planBody)["amount"] != "300.00" {
		t.Fatal(orig)
	}
	daily := decide(x, plan, meal, "2027-05-01", "FOLLOW", x.id, nil)
	if daily["quote"].(planBody)["amount"] != "25.50" || daily["scopeVersion"] == "" {
		t.Fatal("M09 餐补单价及资格原件", daily)
	}
	desk := x.b.call("GET", payrollAPI+"/workbench?period="+may+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if desk["canRun"] != false || !strings.Contains(desk["issue"].(string), "M07") {
		t.Fatal("缺少确认数量", desk)
	}
	before := x.f.scalar("SELECT count(*) FROM payroll.trial")
	x.b.call("POST", x.term+"/trials", planBody{"periodId": may}, f.NewID(), 409)
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != before {
		t.Fatal("缺数量仍产生试算")
	}
	// The April record belongs to the main post. Withdrawal in May must
	// retain the side post to which this personal allowance was reassigned.
	const stop = "2027-05-15"
	records := x.b.call("GET", path(x)+"?businessAt="+stop, nil, "", 200)["records"].([]any)
	var active planBody
	for _, raw := range records {
		r := raw.(planBody)
		if r["allowanceId"] == stream && r["effectiveOnDate"] == true {
			if active != nil {
				t.Fatal("同一待遇同日只能有一个有效修订")
			}
			active = r
		}
	}
	if active == nil || active["revision"] != final["revision"] || active["payAssignment"] != side.id {
		t.Fatal("按撤回生效日应取五月改派后的原件", active)
	}
	stopCommand := planBody{"planId": plan["objectId"], "componentId": transport["id"], "planRevision": active["quote"].(planBody)["planRevision"], "allowanceId": stream, "expectedVersion": active["editVersion"], "payAssignment": x.id, "from": stop, "mode": active["mode"], "withdraw": true}
	x.b.call("POST", path(x), stopCommand, f.NewID(), 422)
	stopCommand["payAssignment"] = active["payAssignment"]
	stopCommand["validThrough"] = "2027-05-16"
	x.b.call("POST", path(x), stopCommand, f.NewID(), 422)
	delete(stopCommand, "validThrough")
	stopped := x.b.call("POST", path(x), stopCommand, f.NewID(), 200)
	if stopped["payAssignment"] != side.id || stopped["withdraw"] != true || stopped["quote"].(planBody)["amount"] != "300.00" {
		t.Fatal("撤回原件须保留实际发薪的五月兼岗", stopped)
	}
	checkReadOnlyAllowancePost(t, x, side.id, "2027-05-12")
	t.Logf("四月原试算 %s，按人待遇 %s，五月改派 %s，按任职主兼岗 %s/%s，随标 %s，餐补单价 %s", first["id"], id(person), final["revision"], id(mainPost), id(sidePost), id(floating), id(daily))
}
