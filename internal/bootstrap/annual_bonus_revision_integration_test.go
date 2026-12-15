//go:build integration

package bootstrap_test

import (
	"fmt"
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
func (x *payrollCase) checkGrantRevisions(input planBody, side *payrollCase) {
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
	revision := 2
	revise := func(action, assignment string, cents, code int) planBody {
		t.Helper()
		in := planBody{"action": action, "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": revision, "amountCents": cents, "assignmentId": assignment, "reason": "合成授予修订"}
		key := f.NewID()
		r := x.b.call("POST", w.path, in, key, code)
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
	prepare := func() planBody {
		return x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
	}
	confirm := func(v planBody, code int) planBody {
		return x.b.call("POST", x.term+"/settlement/confirm", planBody{"periodId": period, "candidateId": v["id"]}, f.NewID(), code)
	}
	seal := func(gross int) planBody {
		t.Helper()
		x.assess226("2027-09", fmt.Sprint(gross), "0")
		r := confirm(prepare(), 200)
		if r["grossCents"] != float64(gross*100) {
			t.Fatal("工资金额", r["grossCents"])
		}
		return r
	}
	payment := func(r planBody) string { return "/api/v1/payment/results/" + r["id"].(string) }
	x.assess226("2027-09", "18000", "0")
	stale := prepare()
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
	check("SEALED", 400000)
	revise("CORRECT", x.id, 1800000, 200)
	check("SEALED", 200000)
	x.b.call("POST", payment(original), planBody{"action": "prepare"}, f.NewID(), 409)
	paid := seal(18000)
	paidID := paid["id"].(string)
	receipts := map[string]string{}
	bank := func(in planBody, code int) planBody {
		t.Helper()
		key := f.NewID()
		reply := x.b.call("POST", payment(paid), in, key, code)
		if code == 200 {
			line, _ := in["lineId"].(string)
			receipts[key] = line
			x.readBankCommand(paidID, key, reply["id"].(string), line)
			x.b.call("GET", payment(original)+"/command-receipts/"+key, nil, "", 404)
		}
		return reply
	}
	attempt := bank(planBody{"action": "prepare"}, 200)
	bankLine := attempt["lines"].([]any)[0].(planBody)
	x.checkPaymentRejections(paidID, attempt["id"].(string), bankLine["id"].(string), "18000.01")
	bank(planBody{"action": "accepted", "requestId": attempt["id"], "reference": "合成受理223"}, 200)
	bank(planBody{"action": "unknown", "requestId": attempt["id"]}, 200)
	revise("CORRECT", x.id, 1600000, 409)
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
		key := f.NewID()
		x.b.call("POST", current, planBody{"action": "return", "requestId": attempt["id"], "lineId": bankLine["id"], "amount": cash, "reference": ref}, key, code)
		before := paymentFacts(x.f)
		for _, path := range []string{current, payment(paid)} {
			x.b.call("GET", path+"/command-receipts/"+key, nil, "", 404)
		}
		assertPaymentUnchanged(t, x.f, before)
	}
	owed(200000)
	recover("2001", "超收", 409)
	recover("800", "合成退回A", 200)
	recover("800", "合成退回A", 200)
	owed(120000)
	recover("1200", "合成退回B", 200)
	owed(0)
	for key, line := range receipts {
		x.readBankCommand(paidID, key, attempt["id"].(string), line)
		x.b.call("GET", current+"/command-receipts/"+key, nil, "", 404)
	}
	bank(planBody{"action": "query", "requestId": attempt["id"]}, 200)
	check("PAID", 400000)
	book := x.b.call("GET", payment(paid), nil, "", 200)["records"].([]any)[0].(planBody)["lines"].([]any)[0].(planBody)
	if book["creditedCents"] != 1800000.0 || book["returnedCents"] != 200000.0 {
		t.Fatal("原始到账和实际归还", book)
	}
	reassigned := revise("CORRECT", side.id, 1600000, 200)
	// Both source assessments keep their own bearing assignment even when a bonus moves.
	for _, kind := range []string{"tax", "contribution"} {
		path := "/api/v1/" + kind + "/assignments/" + side.id + "/assessment?month=2027-09"
		r := x.b.call("GET", path, nil, "", 200)
		in := planBody{"authorityId": x.sample.entity, "region": "上海合成样本", "basisKind": "SYNTHETIC", "evidence": "更换承担岗后的合成核定", "amount": "0", "expectedRevision": r["record"].(planBody)["revision"]}
		if kind == "tax" {
			in["gross"] = "16000"
		} else {
			in["employerAmount"] = "0"
		}
		x.b.call("POST", path, in, f.NewID(), 200)
	}
	moved := confirm(prepare(), 200)
	if moved["netDeltaCents"] != 0.0 {
		t.Fatal("等额换岗重复应付", moved["netDeltaCents"])
	}
	x.b.call("POST", payment(moved), planBody{"action": "prepare"}, f.NewID(), 409)
	revise("WITHDRAW", side.id, 0, 200)
	side.assess226("2027-09", "0", "0")
	withdrawn := confirm(prepare(), 200)
	if withdrawn["netDeltaCents"] != -1600000.0 || x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption WHERE grant_id=$1", first["grantId"]) != 1 {
		t.Fatal("撤回或换岗后正式消费不唯一", withdrawn["netDeltaCents"])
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
	t.Log("原授予、工资及到账行", first["grantId"], paid["id"], bankLine["id"])
}

func (x *payrollCase) checkDepartmentBonus(input planBody, side *payrollCase) {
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
