//go:build integration

package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"maps"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type bonusWorkbook struct {
	x    *payrollCase
	path string
}

func (x *payrollCase) bonusWorkbook(policy planBody) bonusWorkbook {
	r := x.b.call("POST", bonusPath, planBody{"action": "CREATE", "policy": policy}, f.NewID(), 200)
	return bonusWorkbook{x, bonusPath + "/" + r["cycleId"].(string)}
}
func (w bonusWorkbook) sheet() planBody { return w.x.b.call("GET", w.path, nil, "", 200) }
func (w bonusWorkbook) call(in planBody, code int) planBody {
	w.x.t.Helper()
	return w.x.b.call("POST", w.path, in, f.NewID(), code)
}
func (w bonusWorkbook) freeze(line planBody, post string) {
	in := planBody{"action": "FREEZE", "lineId": line["id"], "personId": line["personId"], "assignmentId": post, "expectedRoster": 1, "coefficient": "1.2", "performanceRef": "合成绩效修订样本 v1"}
	in["preview"] = w.x.b.call("POST", w.path+"/preview", in, f.NewID(), 200)
	w.call(in, 200)
}
func (x *payrollCase) checkGrantRevisions(input planBody, side *payrollCase, manager *queryManager) {
	t := x.t
	policy := maps.Clone(input)
	policy["effectiveDate"], policy["name"] = "2027-09-01", "合成授予更正与追回"
	period := x.period("2027-09", "CALENDAR")
	side.membership(x.group, "2027-09-01", "兼岗发薪归属", "")
	w := x.bonusWorkbook(policy)
	line := w.sheet()["lines"].([]any)[0].(planBody)
	w.freeze(line, x.id)
	w.call(planBody{"action": "FUND", "amountCents": 2000000, "reference": "修订拨款"}, 200)
	cmd := planBody{"action": "RESERVE", "lineId": line["id"], "expectedRoster": 2, "amountCents": 1800000, "reason": "合成初次授予"}
	w.call(cmd, 200)
	cmd["action"], cmd["expectedAllocation"] = "GRANT", 1
	originalKey := f.NewID()
	first := x.b.call("POST", w.path, cmd, originalKey, 200)
	offices := newOffices327(x, period, "2027-09", x.id, side.id)
	initialDocuments := len(offices.book.Originals)
	statement := func(gross int64) {
		check := offices.statement(x.term+"/settlement/bonus-statement", planBody{"periodId": period}, gross)
		offices.issue(check, (len(offices.book.Originals)-initialDocuments)/2+1, 0, 0, 0)
	}
	var moveKey, unconsumedKey string
	var moveInput, unconsumedInput planBody
	var paymentAgainst string
	revision := 2
	revise := func(action, assignment string, cents, code int) planBody {
		t.Helper()
		in := planBody{"action": action, "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": revision, "amountCents": cents, "assignmentId": assignment, "reason": "合成授予修订"}
		key := f.NewID()
		if code == 200 && revision == 2 {
			unconsumedKey, unconsumedInput = key, maps.Clone(in)
		}
		// At revision 4 the officers have signed before the payment race.
		if code == 200 && revision > 2 && revision != 4 {
			before := x.f.scalar("SELECT count(*) FROM compensation.bonus_grant_revision")
			reject := f.NewID()
			x.b.call("POST", w.path, in, reject, 409)
			if x.f.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != before || x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt WHERE request_id=$1", reject) != 0 {
				t.Fatal("缺证新增授予事实")
			}
			if assignment == side.id && action == "CORRECT" {
				moveKey = key
				moveInput = maps.Clone(in)
			}
			check := offices.statement(w.path+"/statement", in, int64(cents))
			offices.issue(check, (len(offices.book.Originals)-initialDocuments)/2+1, 0, 0, 0)
		}
		var r planBody
		if paymentAgainst != "" {
			r = x.raceBonus327(period, w.path, paymentAgainst, in, key, true)
			paymentAgainst = ""
		} else {
			r = x.b.call("POST", w.path, in, key, code)
		}
		if code == 200 {
			revision++
			again := x.b.call("POST", w.path, in, key, 200)
			if again["grantId"] != first["grantId"] || again["revisionId"] != r["revisionId"] || r["revisionId"] == nil {
				t.Fatal("重试未返回原授予修订", again)
			}
		}
		return r
	}
	check := func(status string, available int) {
		t.Helper()
		sheet := w.sheet()
		l := sheet["lines"].([]any)[0].(planBody)
		if sheet["availableCents"] != float64(available) || l["impact"].(planBody)["status"] != status {
			t.Fatalf("预期%s和余额%d，实际 %+v %+v", status, available, sheet["availableCents"], l["impact"])
		}
	}
	var lastKey string
	from := x.term
	receipt := func(action string, in planBody, code int) planBody {
		t.Helper()
		key := f.NewID()
		lastKey = key
		target := from + "/settlement/" + action
		out := x.b.call("POST", target, in, key, code)
		path := payrollAPI + "/command-receipts/" + key
		if code == 200 {
			got := x.b.call("GET", path, nil, "", 200)
			if got["action"] != action || got["periodId"] != period || got["original"].(planBody)["id"] != out["id"] {
				t.Fatalf("申请号查回不符 %s %+v", action, got)
			}
			if x.b.call("POST", target, in, key, 200)["id"] != out["id"] {
				t.Fatal("失答重送改变原号")
			}
		} else {
			x.b.call("GET", path, nil, "", 404)
		}
		return out
	}
	prepare := func() planBody {
		return receipt("prepare", planBody{"periodId": period, "bonusOnly": true}, 200)
	}
	confirm := func(v planBody, code int) planBody {
		return receipt("confirm", planBody{"periodId": period, "candidateId": v["id"]}, code)
	}
	seal := func(gross int) planBody {
		t.Helper()
		if revision == 3 {
			statement(int64(gross * 100))
		}
		r := confirm(prepare(), 200)
		if r["grossCents"] != float64(gross*100) {
			t.Fatal("工资金额", r["grossCents"])
		}
		return r
	}
	payment := func(r planBody) string { return "/api/v1/payment/results/" + r["id"].(string) }
	x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 409)
	statement(1800000)
	cancelled := prepare()
	receipt("cancel", planBody{"periodId": period, "candidateId": cancelled["id"]}, 200)
	beforeCount := x.f.scalar("SELECT count(*) FROM payroll.bonus_statement")
	stale := prepare()
	if x.f.scalar("SELECT count(*) FROM payroll.bonus_statement") != beforeCount {
		t.Fatal("取消后重准备重复受理")
	}
	check("UNCONSUMED", 200000)
	reduced := revise("CORRECT", x.id, 1600000, 200)
	check("UNCONSUMED", 400000)
	// A different batch may recognize a current grant, but cannot acknowledge
	// the original reservation after its amount has changed.
	refuseGrant := func(in planBody) {
		t.Helper()
		key := f.NewID()
		x.b.call("POST", w.path, in, key, 409)
		x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+key, nil, "", 404)
		if x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt WHERE instance_id=$1 AND request_id=$2", x.f.instance, key) != 0 {
			t.Fatal("过时的授予申请产生了成功回执")
		}
	}
	refuseGrant(cmd)
	currentGrant := maps.Clone(cmd)
	currentGrant["expectedAllocation"] = revision
	if r := w.call(currentGrant, 200); r["grantId"] != first["grantId"] || r["revisionId"] != reduced["revisionId"] {
		t.Fatal("按当前分配版本跨批次查回的授予不符", r)
	}
	wrongRoster := maps.Clone(currentGrant)
	wrongRoster["expectedRoster"] = 1
	refuseGrant(wrongRoster)
	confirm(stale, 409)
	original := seal(16000)
	offices.historyPlan(1, original["id"].(string))
	cost := func(r planBody) string { return "/api/v1/cost/results/" + r["id"].(string) }
	x.b.call("POST", cost(original), planBody{"action": "open", "postingMonth": "2027-09"}, f.NewID(), 200)
	makeJournal := planBody{"action": "prepare", "postingMonth": "2027-09"}
	check("SEALED", 400000)
	paymentAgainst = payment(original)
	revise("CORRECT", x.id, 1800000, 200)
	check("SEALED", 200000)
	x.b.call("POST", payment(original), planBody{"action": "prepare"}, f.NewID(), 409)
	x.b.call("POST", cost(original), makeJournal, f.NewID(), 409)
	paid := seal(18000)
	journalKey := f.NewID()
	journal := x.b.call("POST", cost(paid), makeJournal, journalKey, 200)
	var postedCents float64
	for _, raw := range journal["entries"].([]any) {
		item := raw.(planBody)
		if item["assignmentId"] != x.id || item["payerId"] != x.sample.entity {
			t.Fatal("原凭证承担岗或主体不符")
		}
		postedCents += item["deltaCents"].(float64)
	}
	if postedCents != 1800000 {
		t.Fatal("单发成本应为18000元", postedCents)
	}
	postKey := f.NewID()
	post := planBody{"action": "post", "reference": "GL-327-" + f.NewID(), "journalId": journal["id"]}
	bank := func(in planBody, code int) planBody { return x.b.call("POST", payment(paid), in, f.NewID(), code) }
	reduction := planBody{"action": "CORRECT", "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": revision, "amountCents": 1600000, "assignmentId": x.id, "reason": "合成授予修订"}
	nextCheck := offices.statement(w.path+"/statement", reduction, 1600000)
	offices.issue(nextCheck, (len(offices.book.Originals)-initialDocuments)/2+1, 0, 0, 0)
	attempt := x.raceBonus327(period, w.path, payment(paid), reduction, f.NewID(), false)
	bankLine := attempt["lines"].([]any)[0].(planBody)
	bank(planBody{"action": "accepted", "requestId": attempt["id"], "reference": "合成受理223"}, 200)
	bank(planBody{"action": "unknown", "requestId": attempt["id"]}, 200)
	revise("CORRECT", x.id, 1600000, 409)
	w.waitForPayment327(line, period, revision)
	check("IN_FLIGHT", 200000)
	bank(planBody{"action": "query", "requestId": attempt["id"]}, 200)
	bank(planBody{"action": "credit", "requestId": attempt["id"], "lineId": bankLine["id"], "amount": "18000", "reference": "合成到账223"}, 200)
	if queried := bank(planBody{"action": "query", "requestId": attempt["id"]}, 200); queried["status"] != "CREDITED" {
		t.Fatal("原请求查证后的到账状态", queried)
	}
	check("PAID", 200000)
	revise("CORRECT", x.id, 1600000, 200)
	if existing := bank(planBody{"action": "prepare"}, 200); existing["id"] != attempt["id"] {
		t.Fatal("历史付款重试丢失原请求")
	}
	if x.b.call("POST", cost(paid), makeJournal, journalKey, 200)["id"] != journal["id"] || x.b.call("POST", cost(paid), makeJournal, f.NewID(), 200)["id"] != journal["id"] {
		t.Fatal("变化后重新制证")
	}
	for range 2 {
		r := x.b.call("POST", cost(paid), post, postKey, 200)
		if r["id"] != journal["id"] || r["receipt"] != post["reference"] {
			t.Fatal("原过账回执变化")
		}
	}
	corrected := seal(16000)
	if corrected["netDeltaCents"] != -200000.0 {
		t.Fatal("未产生-2,000元原序列差额", corrected["netDeltaCents"])
	}
	current := payment(corrected)
	desk := func() planBody { return x.b.call("GET", current, nil, "", 200) }
	owed := func(n int) {
		t.Helper()
		rows, _ := desk()["recoverable"].([]any)
		if n == 0 && len(rows) == 0 {
			return
		}
		if len(rows) != 1 || rows[0].(planBody)["cents"] != float64(n) || rows[0].(planBody)["lineId"] != bankLine["id"] {
			t.Fatalf("原到账行应追收%d，实际 %v", n, rows)
		}
	}
	recover := func(cash, ref string, code int) {
		x.b.call("POST", current, planBody{"action": "return", "requestId": attempt["id"], "lineId": bankLine["id"], "amount": cash, "reference": ref}, f.NewID(), code)
	}
	owed(200000)
	recover("2001", "超收", 409)
	recover("800", "合成退回A", 200)
	recover("800", "合成退回A", 200)
	owed(120000)
	x.contendRecovery327(manager, period, current, attempt["id"].(string), bankLine["id"].(string))
	owed(0)
	check("PAID", 400000)
	book := x.b.call("GET", payment(paid), nil, "", 200)["records"].([]any)[0].(planBody)["lines"].([]any)[0].(planBody)
	if book["creditedCents"] != 1800000.0 || book["returnedCents"] != 200000.0 {
		t.Fatal("原始到账和实际归还", book)
	}
	reassigned := revise("CORRECT", side.id, 1600000, 200)
	moved := confirm(prepare(), 200)
	if moved["netDeltaCents"] != 0.0 {
		t.Fatal("等额换岗重复应付", moved["netDeltaCents"])
	}
	x.b.call("POST", payment(moved), planBody{"action": "prepare"}, f.NewID(), 409)
	revise("WITHDRAW", side.id, 0, 200)
	from = side.term
	withdrawn := confirm(prepare(), 200)
	if withdrawn["netDeltaCents"] != -1600000.0 || x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption WHERE grant_id=$1", first["grantId"]) != 1 {
		t.Fatal("撤回或换岗后正式消费不唯一", withdrawn["netDeltaCents"])
	}
	current = payment(withdrawn)
	offices.historyPlan(5, withdrawn["id"].(string))
	owed(1600000)
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2 AND assignment_id=$3 AND action='history'", x.f.instance, x.b.subject, x.id)
	deskSide := x.b.call("GET", side.term+"/settlement?periodId="+period, nil, "", 200)
	if deskSide["canPay"] == true || deskSide["canPost"] == true {
		t.Fatal("失去旧岗历史后仍提示可办理")
	}
	for _, response := range []planBody{deskSide, x.b.call("GET", payrollAPI+"/command-receipts/"+lastKey, nil, "", 200), x.b.call("POST", side.term+"/settlement/confirm", planBody{"periodId": period, "candidateId": withdrawn["candidateId"]}, lastKey, 200)} {
		payload, er := json.Marshal(response)
		must(t, er)
		if bytes.Contains(payload, []byte(x.id)) {
			t.Fatal("兼岗响应残留已撤权旧岗")
		}
	}
	t.Log("撤旧岗历史权，兼岗详情及原号不再返回旧岗，付款与成本入口隐藏")
	x.b.call("GET", current, nil, "", 403)
	x.b.call("GET", cost(withdrawn), nil, "", 403)
	x.b.call("POST", cost(paid), post, postKey, 403)
	changed := maps.Clone(moveInput)
	changed["amountCents"] = 1599900
	receipts := x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt")
	x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+moveKey, nil, "", 404)
	for _, input := range []planBody{moveInput, changed, {"action": "FUND", "amountCents": 1000, "reference": "跨动作重送"}} {
		x.b.call("POST", w.path, input, moveKey, 404)
	}
	if x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt") != receipts {
		t.Fatal("失权重送产生新回执")
	}
	recover("16000", "原岗已撤历史权", 403)
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'history')", x.f.instance, x.b.subject, x.id)
	for _, action := range []string{"tax.assess", "contribution.assess", "payroll.seal"} {
		x.f.exec("CREATE TABLE public.suspended327 AS SELECT * FROM access.subject_grant WHERE principal_id=$1 AND action=$2", x.b.subject, action)
		if x.f.scalar("SELECT count(*) FROM public.suspended327") == 0 {
			t.Fatal("缺少应撤权项", action)
		}
		x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action=$2", x.b.subject, action)
		x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+moveKey, nil, "", 200)
		x.b.call("POST", w.path, moveInput, moveKey, 403)
		x.b.call("POST", w.path, changed, moveKey, 403)
		x.b.call("POST", w.path, unconsumedInput, unconsumedKey, 200)
		if x.f.scalar("SELECT count(*) FROM compensation.bonus_receipt") != receipts {
			t.Fatal("重送新增回执")
		}
		x.f.exec("INSERT INTO access.subject_grant SELECT * FROM public.suspended327")
		x.f.exec("DROP TABLE public.suspended327")
	}
	x.b.call("POST", w.path, changed, moveKey, 409)
	x.b.call("POST", w.path, moveInput, moveKey, 200)
	owed(1600000)
	recover("16000", "撤回后实退", 200)
	owed(0)
	if x.f.scalar("SELECT count(*) FROM payroll.bonus_statement WHERE instance_id=$1", x.f.instance) < 6 {
		t.Fatal("独立原件遗漏")
	}
	if replay := x.b.call("POST", w.path, cmd, originalKey, 200); !maps.Equal(replay, first) {
		t.Fatal("撤回后重送原申请应查回原授予回执", replay)
	}
	refuseGrant(cmd)
	currentGrant["expectedAllocation"] = revision
	refuseGrant(currentGrant)
	l := w.sheet()["lines"].([]any)[0].(planBody)
	changes := l["changes"].([]any)
	if len(changes) != 6 || l["state"] != "WITHDRAWN" || l["amountCents"] != 0.0 || l["allocationVersion"] != float64(revision) {
		t.Fatal("撤改历史不完整", l["state"], l["changes"])
	}
	initial := changes[0].(planBody)["grant"].(planBody)
	movedGrant := changes[4].(planBody)["grant"].(planBody)
	if initial["assignmentId"] != x.id || initial["recordNumber"] != 0.0 ||
		movedGrant["revisionId"] != reassigned["revisionId"] || movedGrant["assignmentId"] != side.id || movedGrant["recordNumber"] != 1.0 ||
		l["currentGrant"].(planBody)["recordNumber"] != 1.0 {
		t.Fatal("授予原版与历次修订的承接任职不符", initial, movedGrant)
	}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2 AND assignment_id=$3 AND action='history'", x.f.instance, x.b.subject, x.id)
	x.b.call("GET", "/api/v1/compensation/bonus-receipts/"+originalKey, nil, "", 404)
	if lines := w.sheet()["lines"].([]any); len(lines) != 1 || lines[0].(planBody)["changes"] != nil {
		t.Fatal("撤历史权后仍显示授予修订")
	}
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'history')", x.f.instance, x.b.subject, x.id)
	offices.verifyHistory()
	// Add a second withdrawn grant without ever paying or consuming it.
	extra, line2 := x.grants327(policy, 1)
	r := extra.call(planBody{"action": "WITHDRAW", "lineId": line2["id"], "expectedRoster": 2, "expectedAllocation": 2, "amountCents": 0, "assignmentId": x.id, "reason": "同月未消费撤回"}, 200)
	offices.trace.begin()
	detail := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+side.id, nil, "", 200)
	grants := 0
	for _, item := range detail["terms"].([]any) {
		sources, _ := item.(planBody)["sources"].([]any)
		for _, source := range sources {
			if g, ok := source.(planBody)["bonus"].(planBody); ok {
				grants++
				if g["assignmentId"] != side.id || g["grantId"] != first["grantId"] || g["withdrawn"] != true {
					t.Fatal("撤回授予的原号或承担岗不符", g)
				}
			}
		}
	}
	if grants != 1 {
		t.Fatal("已消费撤回应保留承担岗", grants)
	}
	if offices.trace.withdrawals.Load() != 1 || offices.trace.reads.Load() != 1 || offices.trace.rows.Load() != 2 || x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption WHERE grant_id=$1", r["grantId"]) != 0 {
		t.Fatal("同月已消费和未消费撤回应合并核对", offices.trace.withdrawals.Load(), offices.trace.reads.Load(), offices.trace.rows.Load())
	}
	offices.trace.begin()
	main := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)
	if len(main["terms"].([]any)) != 1 || offices.trace.withdrawals.Load() != 1 || offices.trace.rows.Load() != 2 {
		t.Fatal("主岗撤回消费范围", offices.trace.withdrawals.Load(), offices.trace.rows.Load())
	}
	for _, item := range main["terms"].([]any) {
		sources, _ := item.(planBody)["sources"].([]any)
		for _, source := range sources {
			if g := source.(planBody)["bonus"]; g != nil {
				t.Fatal("主岗不应采用未消费撤回或兼岗授予", g)
			}
		}
	}
	x.checkDelivery327(&offices.trace, f.Period{From: "2027-09-01", Until: "2027-10-01"}, false, x.id, side.id)
	x.requireCurrentPublication327(r["revisionId"])
	t.Log("原授予、工资及到账行", first["grantId"], paid["id"], bankLine["id"])
}

func (x *payrollCase) checkDepartmentBonus(input planBody, side *payrollCase, qualificationDept string) {
	t := x.t
	side.award("FIRST", "2027-03-01", "180000", nil)
	policy := maps.Clone(input)
	policy["name"], policy["participation"], policy["departmentPools"], policy["personLimitCents"] = "双岗部门硬池", "ASSIGNMENT", true, 700000
	w := x.bonusWorkbook(policy)
	rows := w.sheet()["lines"].([]any)
	if len(rows) != 2 {
		t.Fatal("按任职应列两行", len(rows))
	}
	lines := map[string]planBody{}
	for _, r := range rows {
		l := r.(planBody)
		post := l["participantAssignment"].(string)
		w.freeze(l, post)
		b := l["basis"].(planBody)
		posts := b["posts"].([]any)
		if len(posts) != 1 {
			t.Fatal("按任职混入其他资格依据", posts)
		}
		dept := posts[0].(planBody)["departmentId"].(string)
		lines[dept] = l
	}
	if len(lines) != 2 {
		t.Fatal("两份冻结任职应分属两个部门")
	}
	seen := 0
	for _, pool := range w.sheet()["pools"].([]any) {
		entry := pool.(planBody)
		if entry["departmentId"] == qualificationDept {
			if entry["name"] != "资格日研发部" {
				t.Fatal("资金池误用名单日部门名称", entry["name"])
			}
			seen++
		}
	}
	if seen != 1 {
		t.Fatal("资格日部门池缺失", seen)
	}
	t.Log("年度奖金部门池按资格日取名，次日更名不改变原部门", qualificationDept)
	w.call(planBody{"action": "FUND", "amountCents": 1000000, "reference": "双岗总池"}, 200)
	type transfer struct {
		dept string
		code int
		err  error
	}
	start := make(chan struct{})
	done := make(chan transfer, 2)
	sessions := []*browser{x.b, x.f.login("admin", x.f.password)}
	i := 0
	for dept := range lines {
		b := sessions[i]
		i++
		go func() {
			<-start
			code, _, err := b.response("POST", w.path, planBody{"action": "TRANSFER", "departmentPool": dept, "amountCents": 600000, "reference": "分拨-" + dept}, f.NewID())
			done <- transfer{dept, code, err}
		}()
	}
	close(start)
	var winner, loser string
	for range 2 {
		r := <-done
		must(t, r.err)
		switch r.code {
		case 200:
			winner = r.dept
		case 409:
			loser = r.dept
		default:
			t.Fatalf("分拨返回%d", r.code)
		}
	}
	if winner == "" || loser == "" || w.sheet()["availableCents"] != 400000.0 {
		t.Fatal("并发硬池未保持总额")
	}
	allocate := func(dept string, n, code int) {
		w.call(planBody{"action": "RESERVE", "departmentPool": dept, "lineId": lines[dept]["id"], "expectedRoster": 2, "amountCents": n, "reason": "合成分配"}, code)
	}
	allocate(winner, 500000, 200)
	move := func(action, dept, ref string, n, code int) {
		w.call(planBody{"action": action, "departmentPool": dept, "amountCents": n, "reference": ref}, code)
	}
	move("RETURN", winner, "不可收回已占部分", 200000, 409)
	move("RETURN", winner, "收回余量", 100000, 200)
	move("TRANSFER", loser, "余额转付第二部门", 300000, 200)
	allocate(loser, 300000, 409)
	allocate(loser, 200000, 200)
	w.call(planBody{"action": "GRANT", "lineId": lines[winner]["id"], "expectedRoster": 2, "expectedAllocation": 1}, 200)
	w.call(planBody{"action": "CORRECT", "lineId": lines[winner]["id"], "assignmentId": lines[winner]["participantAssignment"], "expectedRoster": 2, "expectedAllocation": 2, "amountCents": 400000, "reason": "修订退回原池"}, 200)
	balances := w.sheet()
	if balances["availableCents"] != 200000.0 {
		t.Fatal("来源部门释放影响上层余额", balances["availableCents"])
	}
	for _, row := range balances["pools"].([]any) {
		if row.(planBody)["availableCents"] != 100000.0 {
			t.Fatal("部门池余额", row)
		}
	}
}

func (x *payrollCase) raceBonus327(period, workbook, payment string, change planBody, grantKey string, changeFirst bool) planBody {
	h, t := x.f, x.t
	bank := h.login("admin", h.password)
	payKey := f.NewID()
	var g, p int
	var grant, attempt planBody
	var ge, pe error
	correct := func() { g, grant, ge = x.b.response("POST", workbook, change, grantKey) }
	pay := func() { p, attempt, pe = bank.response("POST", payment, planBody{"action": "prepare"}, payKey) }
	count := func() int { return h.scalar("SELECT count(*) FROM payment.attempt") }
	revisions := func() int { return h.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") }
	before, old := count(), revisions()
	if changeFirst {
		x.contend327("compensation.bonus_receipt", correct, pay, "payroll/settle/"+h.instance+"/"+x.sample.person+"/"+period)
	} else {
		x.contend327("payment.command_receipt", pay, correct, "compensation/bonus-period/"+h.instance+"/2027-09")
	}
	must(t, ge)
	must(t, pe)
	ng, np := h.scalar("SELECT count(*) FROM compensation.bonus_receipt WHERE request_id=$1", grantKey), h.scalar("SELECT count(*) FROM payment.command_receipt WHERE request_id=$1", payKey)
	t.Logf("更正先行 %v，更正 %d 付款 %d，成功回执 %d/%d，修订增 %d 请求增 %d", changeFirst, g, p, ng, np, revisions()-old, count()-before)
	if changeFirst {
		if g != 200 || p != 409 || attempt["code"] != "M10_CONFLICT" || ng != 1 || np != 0 || revisions() != old+1 || count() != before {
			t.Fatal("已更正工资仍生成新付款或更正未完成", grant["code"], attempt["code"])
		}
		return grant
	}
	if p != 200 || g != 409 || grant["code"] != "BONUS_PAYMENT_PENDING" || np != 1 || ng != 0 || revisions() != old || count() != before+1 {
		t.Fatal("付款在途仍能更正或付款未完成", grant["code"], attempt["code"])
	}
	if bank.call("POST", payment, planBody{"action": "prepare"}, payKey, 200)["id"] != attempt["id"] || count() != before+1 {
		t.Fatal("原付款指令重复")
	}
	return attempt
}

func (x *payrollCase) contendRecovery327(manager *queryManager, period, path, attempt, line string) {
	t, h := x.t, x.f
	t.Helper()
	var secondClerk *queryManager
	if manager == nil {
		secondClerk = newQueryManager(h, x.sample.bu)
	} else {
		// A long workflow has already initialized management. Give the
		// recovery officer a distinct login without bootstrapping it twice.
		m := manager.managementFixture
		m.root = h.login("query-security", m.password)
		const login = "recovery-327"
		subject := m.create(login, manager.owner, m.password)
		secondClerk = &queryManager{m, subject, manager.enterprise, manager.owner, h.login(login, m.password)}
	}
	clerk := x.allowPeriodClerk(secondClerk, "", "payment.reconcile", "payroll.read", "legalpurpose.read")
	if clerk.account == x.b.subject {
		t.Fatal("经办必须独立")
	}
	v := clerk.clerk.call("GET", path, nil, "", 200)
	rows, _ := v["recoverable"].([]any)
	if len(rows) != 1 || rows[0].(planBody)["cents"] != 120000.0 || rows[0].(planBody)["lineId"] != line {
		t.Fatal("第二名经办未取得同一笔余额")
	}
	body := func(ref string) planBody {
		return planBody{"action": "return", "requestId": attempt, "lineId": line, "amount": "1200", "reference": ref}
	}
	first, second := body("合成退回B"), body("合成退回C")
	a, b := f.NewID(), f.NewID()
	var one, two int
	var rejected planBody
	var ae, be error
	x.contend327("payment.command_receipt", func() { one, _, ae = x.b.response("POST", path, first, a) }, func() { two, rejected, be = clerk.clerk.response("POST", path, second, b) }, "payroll/settle/"+h.instance+"/"+x.sample.person+"/"+period)
	must(t, ae)
	must(t, be)
	check := func() {
		paid := h.scalar("SELECT count(*) FROM payment.payroll_recovery WHERE attempt_id=$1 AND line_id=$2 AND cents=120000 AND reference=$3", attempt, line, first["reference"])
		total := h.scalar("SELECT sum(cents) FROM payment.payroll_recovery WHERE attempt_id=$1 AND line_id=$2", attempt, line)
		yes := h.scalar("SELECT count(*) FROM payment.command_receipt WHERE request_id=$1", a)
		no := h.scalar("SELECT count(*) FROM payment.command_receipt WHERE request_id=$1", b)
		t.Log("两人各报1200元，响应", one, two, rejected["code"], "退回行", paid, "累计分", total, "成功回执", yes, no)
		if one != 200 || two != 409 || rejected["code"] != "M14_PAYMENT" || yes != 1 || no != 0 || paid != 1 || total != 200000 {
			t.Fatal("原到账争用未按剩余应追收处理")
		}
	}
	check()
	x.b.call("POST", path, first, a, 200)
	check()
}
