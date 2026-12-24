//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

const bonusPath = "/api/v1/compensation/bonus-cycles"

func TestAnnualBonusToPayable(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "合成年度奖员工", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	x.mapping(12, "")
	period := x.period("2027-08", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-08", "15000", "0")
	prepare := func(single bool) planBody {
		return x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": single}, f.NewID(), 200)
	}
	// The original regular pay predates the net-pay workflow. Reject a
	// fresh publication first, then restore and replay that original.
	legacy := prepare(false)
	initial := x.importPriorPublication(prepare(false)["id"].(string))
	if initial["grossCents"] != 1500000.0 {
		t.Fatal("原工资", initial)
	}
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt=2027-04-01", nil, "", 200)
	component := component210(plan["record"].(planBody), "BONUS")["id"]
	grantMap := planBody{"componentId": component, "purpose": "ONE_TIME_BONUS", "from": "2026-11-01", "frequency": "ONCE", "factor": 1, "item": "BONUS", "expectedRevision": ""}
	bonusMapping := x.b.call("POST", payrollAPI+"/mappings", grantMap, f.NewID(), 200)
	policy := planBody{"name": "合成年度奖", "planId": x.plan, "componentId": component, "periodFrom": "2026-08-01", "periodThrough": "2027-07-31", "censusDate": "2027-04-02", "qualificationDate": "2027-04-01", "targetDate": "2027-04-01", "effectiveDate": "2027-08-01", "openDate": "1900-01-01", "closeDate": "9999-12-31", "capCents": 2000000, "synthetic": true}
	create := planBody{"action": "CREATE", "policy": policy}
	key := f.NewID()
	receipt := x.b.call("POST", bonusPath, create, key, 200)
	id := receipt["cycleId"].(string)
	if x.b.call("POST", bonusPath, create, key, 200)["cycleId"] != id {
		t.Fatal("同号重复建册")
	}
	path := bonusPath + "/" + id
	sheet := func() planBody { return x.b.call("GET", path, nil, "", 200) }
	lines := sheet()["lines"].([]any)
	if len(lines) != 1 {
		t.Fatalf("按人建册 %d", len(lines))
	}
	l := lines[0].(planBody)
	if l["closeIssue"] != "待补已确认绩效" || l["basis"].(planBody)["issue"] != "待补已确认绩效" {
		t.Fatal("缺绩效", l)
	}
	closeCommand := planBody{"action": "CLOSE"}
	blockedKey := f.NewID()
	x.b.call("POST", path, closeCommand, blockedKey, 409)
	x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+blockedKey, nil, "", 404)
	// A second qualifying post requires an explicit salary assignment. Reopening
	// the original roster still returns the first post until the successor is adopted.
	side := x.secondPost("2027-03-01")
	in := planBody{"action": "FREEZE", "personId": x.sample.person, "expectedRoster": 1, "lineId": l["id"], "coefficient": "1.2", "performanceRef": "M17 合成样本 v1"}
	preview := func() planBody { return x.b.call("POST", path+"/preview", in, f.NewID(), 200) }
	both := preview()
	if len(both["posts"].([]any)) != 2 || both["issue"] != "请选择唯一发薪任职" {
		t.Fatal("双岗", both)
	}
	if len(sheet()["lines"].([]any)[0].(planBody)["basis"].(planBody)["posts"].([]any)) != 1 {
		t.Fatal("冻结原件发生变化")
	}
	in["assignmentId"] = x.id
	b := preview()
	if b["base"] != "180000.00" && b["base"] != "180000" || b["serviceMonths"] != 9.0 || b["uncappedCents"] != 2025000.0 || b["suggestedCents"] != 2000000.0 {
		t.Fatalf("年度奖金独立预期不符 %+v", b)
	}
	in["preview"] = b
	// A real retroactive transfer invalidates the preview but preserves the frozen source.
	root := "/api/v1/assignments/" + x.id
	transferDay := "2027-04-01"
	dept := departmentCreateBody("BONUS-RD", x.sample.bu)
	dept["effectiveDate"] = "2026-11-01"
	dept["name"] = "资格日研发部"
	dept["parentDepartmentId"] = x.sample.dep
	deptOriginal := x.b.call("POST", "/api/v1/departments", dept, f.NewID(), 201)
	nextDept := deptOriginal["departmentId"]
	policies := x.b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	x.b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": transferDay}}, f.NewID(), 200)
	current := x.b.call("GET", root+"?businessAt="+transferDay, nil, "", 200)
	x.b.call("POST", root+"/transfers", planBody{"expectedSourceVersion": current["sourceVersion"], "businessDate": transferDay, "department": nextDept, "job": x.sample.job, "notice": "年度奖冻结后收到的调令"}, f.NewID(), 200)
	x.b.call("POST", path, in, f.NewID(), 409)
	original := sheet()["lines"].([]any)[0].(planBody)["basis"].(planBody)
	if !reflect.DeepEqual(original, l["basis"]) {
		t.Fatal("调动改写冻结原件")
	}
	in["preview"] = preview()
	x.b.call("POST", path, in, f.NewID(), 200)
	op := func(action string, amount int, ref string) planBody {
		return planBody{"action": action, "lineId": l["id"], "expectedRoster": 2, "expectedAllocation": 0, "amountCents": amount, "reference": ref}
	}
	fund := func(n int, ref string) { x.b.call("POST", path, op("FUND", n, ref), f.NewID(), 200) }
	reader := x.f.login("reader", x.f.readPassword)
	reader.call("POST", path, op("FUND", 1900000, "合成拨付 A"), f.NewID(), 403)
	fund(1900000, "合成拨付 A")
	reserve := op("RESERVE", 2000000, "")
	denied := x.b.call("POST", path, reserve, f.NewID(), 409)
	if !strings.Contains(fmt.Sprint(denied), "1000.00") || sheet()["availableCents"] != 1900000.0 {
		t.Fatal("缺口与余额", denied)
	}
	fund(100000, "合成拨付 B")
	x.b.call("POST", path, reserve, f.NewID(), 200)
	g := op("GRANT", 0, "")
	g["expectedAllocation"] = 1
	gkey := f.NewID()
	first := x.b.call("POST", path, g, gkey, 200)
	replay := x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+gkey, nil, "", 200)
	repeat := x.b.call("POST", path, maps.Clone(g), f.NewID(), 200)
	if first["grantId"] != replay["grantId"] || first["grantId"] != repeat["grantId"] || sheet()["availableCents"] != 0.0 {
		t.Fatal("个人授予或余额", first, replay, repeat)
	}
	closeKey := f.NewID()
	closed := x.b.call("POST", path, closeCommand, closeKey, 200)
	if again := x.b.call("POST", path, closeCommand, closeKey, 200); !maps.Equal(again, closed) {
		t.Fatal("关闭重送丢失原回执", again)
	}
	x.b.call("POST", path, closeCommand, f.NewID(), 409)
	x.b.call("POST", path, op("FUND", 100, "关闭后拨款"), f.NewID(), 409)
	if sheet()["cycle"].(planBody)["closedAt"] == nil || x.f.scalar("SELECT count(*) FROM compensation.bonus_cycle_closure WHERE cycle_id=$1", id) != 1 {
		t.Fatal("周期关闭状态未持久或重复")
	}
	oldMember := initial["trials"].([]any)[0].(planBody)["lines"].([]any)[0].(planBody)["member"].(planBody)
	bonusGroup := x.payGroup("PG-AUG-BONUS", "CALENDAR", 10)
	x.memberCalendar(bonusGroup, "2027-08", "", "", "")
	transfer := x.membership(bonusGroup, "2027-08-01", "八月奖金归组", oldMember["membershipRevision"].(string))
	x.membership(x.group, "2027-09-01", "九月恢复原组", transfer["revision"].(string))
	offices := newOffices327(x, period, "2027-08", x.id)
	check := offices.statement(x.term+"/settlement/bonus-statement", planBody{"periodId": period}, 3500000)
	offices.issue(check, 1, 0, 0, 0)
	m := x.newPeriodClerk("payroll.seal", "bonus.read", "bonus.performance", "tax.assess", "contribution.assess")
	role := m.payrollRole("八月奖金核算员", "payroll.read", "payroll.run")
	scope := &a.PayrollScope{
		Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: x.group["definitionId"].(string)},
		Groups: []a.ScopeValue{{ID: x.group["id"].(string)}, {ID: bonusGroup["id"].(string)}},
	}
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role, ConfigID: role, Attribution: scope}, 200)
	desk := m.clerk.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if desk["canRun"] != true || desk["issue"] != nil {
		t.Fatal("一次性奖金与基本工资映射齐全，应可从工作台试算", desk)
	}
	trial := m.clerk.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 200)
	if trial["gross"] != "35000.00" {
		t.Fatal("月工资和一次性奖金应各计一次", trial)
	}
	sources := m.clerk.call("GET", x.term+"?period="+period, nil, "", 200)["sources"].([]any)
	var grant planBody
	for _, raw := range sources {
		s := raw.(planBody)
		if s["purpose"] == "ONE_TIME_BONUS" {
			grant = s["bonus"].(planBody)
			if grant["revisionId"] != nil || s["revision"] != first["grantId"] {
				t.Fatal("首次授予以原授予号标识第一版", s)
			}
		}
	}
	if grant["grantId"] != first["grantId"] || grant["lineId"] != l["id"] || grant["cycleId"] != id || grant["amountCents"] != 2000000.0 {
		t.Fatal("工作台应打开本人的本次奖金原件", grant)
	}
	single := m.clerk.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
	singleTrial := single["trials"].([]any)[0].(planBody)
	x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month=2027-08", planBody{"days": 0, "dates": []string{}}, f.NewID(), 200)
	for _, pair := range []struct {
		v    planBody
		want string
	}{{singleTrial, "READY"}, {trial, "STALE"}} {
		read := x.b.call("GET", payrollAPI+"/trials/"+pair.v["id"].(string), nil, "", 200)
		if read["status"] != pair.want || read["gross"] != "35000.00" {
			t.Fatal("单发奖金沿用已封存常规工资，普通试算须重核缺勤", pair.want, read["status"], read["gross"])
		}
	}
	t.Logf("新增零缺勤后，单发 %v 仍可用，普通工资 %v 待重算", singleTrial["id"], trial["id"])
	// An open batch-two candidate must never consume a signed separate
	// assessment, even when both gross amounts would be identical.
	counts := func() [4]int {
		return [4]int{x.f.scalar("SELECT count(*) FROM payroll.trial"), x.f.scalar("SELECT count(*) FROM payroll.settlement_candidate"),
			x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt"), x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption")}
	}
	before := counts()
	denial := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": false}, f.NewID(), 409)
	if denial["code"] != "M10_CONFLICT" || denial["message"] != "原单发税费依据缺失或已变更，请核对责任原件" || counts() != before {
		t.Fatal("单发凭证不得用于普通开放候选", denial, before, counts())
	}
	func() {
		defer offices.maskPair327()()
		activity := sessionTimes326(x.b)
		denied := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": false}, f.NewID(), 409)
		if denied["code"] != denial["code"] || denied["message"] != denial["message"] || counts() != before || activity != sessionTimes326(x.b) {
			t.Fatal("两标识缺失时普通开放准备借用专用件或计活", denied["code"])
		}
		t.Log("同额35000元，缺两标识仍拒绝普通开放准备")
	}()
	second := prepare(true)
	groups := map[any]bool{}
	for _, seg := range single["trials"].([]any)[0].(planBody)["attributions"].([]any) {
		groups[seg.(planBody)["groupId"]] = true
	}
	if !groups[x.group["id"]] || !groups[bonusGroup["id"]] {
		t.Fatal("单发原件必须同时覆盖原工资及新增奖金归属")
	}
	if single["grossCents"] != 3500000.0 || second["grossCents"] != 3500000.0 || single["id"] == second["id"] {
		t.Fatal("两笔独立单发候选", single, second)
	}
	type sealResponse struct {
		status int
		body   planBody
		err    error
	}
	start := make(chan struct{})
	done := make(chan sealResponse, 3)
	for i, session := range []*browser{x.b, x.f.login("admin", x.f.password), x.f.login("admin", x.f.password)} {
		candidate := []planBody{single, second, legacy}[i]
		go func() {
			<-start
			status, body, err := session.response("POST", x.term+"/settlement/confirm", planBody{"candidateId": candidate["id"], "periodId": period}, f.NewID())
			done <- sealResponse{status, body, err}
		}()
	}
	close(start)
	success, conflict := 0, 0
	for range 3 {
		response := <-done
		must(t, response.err)
		switch response.status {
		case 200:
			success++
			if (response.body["candidateId"] != single["id"] && response.body["candidateId"] != second["id"]) || response.body["netDeltaCents"] != 2000000.0 {
				t.Fatal("应付奖金差额", response.body)
			}
		case 409:
			conflict++
		default:
			t.Fatal("跨批次封存返回", response.status, response.body)
		}
	}
	if success != 1 || conflict != 2 || x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption") != 1 || x.f.scalar("SELECT count(*) FROM compensation.bonus_grant") != 1 || x.f.scalar("SELECT count(*) FROM payroll.payable WHERE delta_cents=2000000") != 1 {
		t.Fatal("跨批次封存须仅一张奖金应付")
	}
	t.Log("单发凭证拒作普通依据，四表零新增。两笔单发与原普通候选并发，单发一胜、冲突两笔")
	x.restart()
	if x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+gkey, nil, "", 200)["grantId"] != first["grantId"] {
		t.Fatal("重启丢失原号")
	}
	x.checkGrantRevisions(policy, side, m)
	x.b.call("POST", "/api/v1/departments/"+nextDept.(string)+"/records", planBody{
		"expectedSourceVersion": deptOriginal["sourceVersion"], "anchorRecordId": deptOriginal["targetRecordId"],
		"effectiveDate": "2027-04-02", "operationType": "CHANGE", "operationReason": "NAME_ADJUSTMENT",
		"changes": planBody{"name": "名单取数日新名"}}, f.NewID(), 201)
	x.checkDepartmentBonus(policy, side, nextDept.(string))
	x.checkConcurrentBonus(policy)
	// A new October award withdrawn before formal consumption must remain in
	// source history without making the regular 15,000 wage depend on its mapping.
	october := maps.Clone(policy)
	october["effectiveDate"], october["name"] = "2027-10-01", "十月撤回样本"
	octPeriod := x.period("2027-10", "CALENDAR")
	book := x.bonusWorkbook(october)
	var own planBody
	for _, raw := range book.sheet()["lines"].([]any) {
		row := raw.(planBody)
		if row["personId"] == x.sample.person {
			own = row
			break
		}
	}
	if own == nil {
		t.Fatal("缺少本人奖金名单")
	}
	book.freeze(own, x.id)
	book.call(planBody{"action": "FUND", "amountCents": 1800000, "reference": "合成拨付"}, 200)
	book.call(planBody{"action": "RESERVE", "lineId": own["id"], "expectedRoster": 2, "amountCents": 1800000, "reason": "合成分配"}, 200)
	issued := book.call(planBody{"action": "GRANT", "lineId": own["id"], "expectedRoster": 2, "expectedAllocation": 1}, 200)
	withdrawal := book.call(planBody{"action": "WITHDRAW", "lineId": own["id"], "expectedRoster": 2, "expectedAllocation": 2, "reason": "封存前撤回"}, 200)
	if x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption WHERE grant_id=$1", issued["grantId"]) != 0 {
		t.Fatal("未参与封存的奖金已有消费")
	}
	grantMap["delete"], grantMap["expectedRevision"] = true, bonusMapping["revision"]
	x.b.call("POST", payrollAPI+"/mappings", grantMap, f.NewID(), 200)
	desk = x.b.call("GET", payrollAPI+"/workbench?period="+octPeriod+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if desk["canRun"] != true || desk["issue"] != nil || x.run(octPeriod, f.NewID())["gross"] != "15000.00" {
		t.Fatal("撤回奖金影响了正常试算", desk["issue"])
	}
	var history []any
	for _, raw := range x.b.call("GET", x.term, nil, "", 200)["sources"].([]any) {
		source := raw.(planBody)
		if source["awardId"] == issued["grantId"] {
			if source["issue"] != nil {
				t.Fatal("当前项目对应不能阻断历史奖金来源", source)
			}
			history = append(history, source["revision"])
		}
	}
	if !reflect.DeepEqual(history, []any{withdrawal["revisionId"], issued["grantId"]}) {
		t.Fatal("工资来源未按原授予及撤回修订查回", history)
	}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2 AND assignment_id=$3 AND action='history'", x.f.instance, x.b.subject, x.id)
	x.b.call("GET", path+"/lines/"+l["id"].(string)+"/history", nil, "", 404)
	if len(sheet()["lines"].([]any)) != 1 {
		t.Fatal("只撤历史读权应保留当前名单")
	}
	x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='bonus.read'", x.b.subject)
	x.b.call("GET", path, nil, "", 403)
	x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+gkey, nil, "", 403)
}

// Two independent employees draw from the same hard pool in separate sessions.
func (x *payrollCase) checkConcurrentBonus(policy planBody) {
	t := x.t
	day := "2026-11-01"
	person := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": "合成奖金第二人", "primaryDocument": planBody{"kind": "passport", "number": "TEST-BONUS-222"}}, "", 200)["id"].(string)
	hire := x.b.call("POST", "/api/v1/hires", planBody{"person": person, "employer": x.sample.entity, "department": x.sample.dep, "job": x.sample.job, "arrival": day, "location": x.sample.locations[0], "notice": "年度奖合成样本"}, f.NewID(), 200)
	other := *x
	other.id = hire["assignment"].(string)
	other.pay = "/api/v1/compensation/assignments/" + other.id + "/base-pay"
	root := "/api/v1/assignments/" + other.id
	x.f.exec("INSERT INTO access.fixture_base_pay_grant SELECT $1,$2,$3,unnest(ARRAY['read','history','first','use'])", x.f.instance, x.b.subject, other.id)
	x.b.call("POST", root+"/grade-records", planBody{"businessDate": day, "expectedSourceVersion": x.b.call("GET", root+"?businessAt="+day, nil, "", 200)["sourceVersion"], "grade": x.grade, "notice": "授予来源职级"}, f.NewID(), 200)
	other.award("FIRST", day, "", nil)
	policy = maps.Clone(policy)
	policy["name"] = "合成并发硬池"
	cycle := x.b.call("POST", bonusPath, planBody{"action": "CREATE", "policy": policy}, f.NewID(), 200)
	path := bonusPath + "/" + cycle["cycleId"].(string)
	sheet := func() planBody { return x.b.call("GET", path, nil, "", 200) }
	lines := sheet()["lines"].([]any)
	if len(lines) != 2 {
		t.Fatal("双人预占前的名单", len(lines))
	}
	x.b.call("POST", path, planBody{"action": "FUND", "amountCents": 1000000, "reference": "并发拨付"}, f.NewID(), 200)
	for _, l := range lines {
		line := l.(planBody)
		post := x.id
		if line["personId"] == person {
			post = other.id
		}
		freeze := planBody{"action": "FREEZE", "personId": line["personId"], "assignmentId": post, "expectedRoster": 1, "coefficient": "1", "performanceRef": "M17 合成样本 v2"}
		freeze["preview"] = x.b.call("POST", path+"/preview", freeze, f.NewID(), 200)
		x.b.call("POST", path, freeze, f.NewID(), 200)
	}
	type result struct {
		line any
		code int
		err  error
	}
	start := make(chan struct{})
	responses := make(chan result, 2)
	for i, b := range []*browser{x.b, x.f.login("admin", x.f.password)} {
		line := lines[i].(planBody)["id"]
		go func() {
			<-start
			code, _, err := b.response("POST", path, planBody{"action": "RESERVE", "lineId": line, "expectedRoster": 2, "amountCents": 600000, "reason": "合成分配决定"}, f.NewID())
			responses <- result{line, code, err}
		}()
	}
	close(start)
	var winner any
	var refused int
	for range 2 {
		r := <-responses
		must(t, r.err)
		switch r.code {
		case 200:
			winner = r.line
		case 409:
			refused++
		default:
			t.Fatalf("并发预占返回 %d", r.code)
		}
	}
	if winner == nil || refused != 1 || sheet()["availableCents"] != 400000.0 {
		t.Fatal("硬池竞争结果错误")
	}
	var outstandingPost string
	for _, row := range sheet()["lines"].([]any) {
		l := row.(planBody)
		if l["id"] == winner {
			outstandingPost = l["basis"].(planBody)["assignmentId"].(string)
			if l["closeIssue"] != "预占尚未转授或释放" {
				t.Fatal("未定位预占行", l)
			}
			continue
		}
		x.b.call("POST", path, planBody{"action": "RESERVE", "lineId": l["id"], "expectedRoster": 2, "amountCents": 100000, "reason": "合成备选分配"}, f.NewID(), 200)
		exit := planBody{"action": "EXIT", "lineId": l["id"], "expectedRoster": 2, "expectedAllocation": 1}
		x.b.call("POST", path, exit, f.NewID(), 422)
		if sheet()["availableCents"] != 300000.0 {
			t.Fatal("缺少退出依据时应保留原预占")
		}
		exit["reason"] = "本周期无分配"
		x.b.call("POST", path, exit, f.NewID(), 200)
		x.b.call("POST", path, planBody{"action": "RESERVE", "lineId": l["id"], "expectedRoster": 2, "expectedAllocation": 2, "amountCents": 100, "reason": "已退出后继续"}, f.NewID(), 409)
	}
	closeCommand := planBody{"action": "CLOSE"}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2 AND assignment_id=$3 AND action='read'", x.f.instance, x.b.subject, outstandingPost)
	visible := sheet()["lines"].([]any)
	if len(visible) != 1 || visible[0].(planBody)["state"] != "EXITED" {
		t.Fatal("收回待办行的读取授权后应只看到已退出行", visible)
	}
	refusal := x.b.call("POST", path, closeCommand, f.NewID(), 409)
	if strings.Contains(fmt.Sprint(refusal), winner.(string)) || strings.Contains(fmt.Sprint(refusal), outstandingPost) {
		t.Fatal("关闭提示披露未授权行", refusal)
	}
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'read')", x.f.instance, x.b.subject, outstandingPost)
	cmd := planBody{"action": "GRANT", "lineId": winner, "expectedRoster": 2, "expectedAllocation": 1}
	key, closeKey := f.NewID(), f.NewID()
	second := x.f.login("admin", x.f.password)
	start = make(chan struct{})
	responses = make(chan result, 2)
	for i, b := range []*browser{x.b, second} {
		in, request := cmd, key
		if i == 1 {
			in, request = closeCommand, closeKey
		}
		go func() {
			<-start
			code, _, err := b.response("POST", path, in, request)
			responses <- result{line: in["action"], code: code, err: err}
		}()
	}
	close(start)
	for range 2 {
		r := <-responses
		must(t, r.err)
		if r.line == "CLOSE" && r.code == 409 {
			second.call("GET", "/api/v1/compensation/bonus-receipts/"+closeKey, nil, "", 404)
			second.call("POST", path, closeCommand, closeKey, 200)
		} else if r.code != 200 {
			t.Fatal("并发关闭与授予结果异常", r.line, r.code)
		}
	}
	closed := sheet()
	if closed["cycle"].(planBody)["closedAt"] == nil || closed["availableCents"] != 400000.0 ||
		x.f.scalar("SELECT count(*) FROM compensation.bonus_grant g JOIN compensation.bonus_line l ON l.id=g.line_id WHERE l.cycle_id=$1", cycle["cycleId"]) != 1 {
		t.Fatal("关闭后的核定或额度不符", closed)
	}
	for _, row := range closed["lines"].([]any) {
		l := row.(planBody)
		if l["closeIssue"] != nil || (l["id"] != winner && (l["state"] != "EXITED" || l["reason"] != "本周期无分配")) {
			t.Fatal("关闭后的行依据不符", l)
		}
	}
	if replay := x.b.call("POST", path, cmd, key, 200); replay["grantId"] == nil {
		t.Fatal("关闭后仍须按原号取得授予回执")
	}
	rejected := f.NewID()
	x.b.call("POST", path, cmd, rejected, 409)
	x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+rejected, nil, "", 404)
}
