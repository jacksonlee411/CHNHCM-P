//go:build integration

package bootstrap_test

import (
	"bytes"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func newAllowance226(x *payrollCase, code, name, amount, freq, entitlement, item, day string) (planBody, planBody) {
	x.t.Helper()
	component := fixed210(code, name, amount, freq)
	component["entitlement"] = entitlement
	plan := x.b.call("POST", plans210, newPlan210(code+"-226", planBody{"mode": "ENTERPRISE"}, component), f.NewID(), 200)
	path := "/api/v1/compensation/assignments/" + x.id + "/allowances"
	view := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
	var option planBody
	for _, raw := range view["choices"].([]any) {
		v := raw.(planBody)
		if v["componentId"] == component["id"] {
			option = v
			break
		}
	}
	if option == nil {
		x.t.Fatal("未找到餐补或津贴制度项")
	}
	cmd := planBody{"planId": plan["objectId"], "componentId": component["id"], "planRevision": option["planRevision"], "payAssignment": x.id, "from": day, "mode": "FIXED", "amount": amount}
	decision := x.b.call("POST", path, cmd, f.NewID(), 200)
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component["id"], "purpose": "RECURRING_ALLOWANCE", "item": item, "from": "1900-01-01", "frequency": freq, "factor": 1, "expectedRevision": ""}, f.NewID(), 200)
	return decision, cmd
}

func TestAttendanceMeal226(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "沈青")
	x.award("FIRST", "2027-06-01", "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-06", "CALENDAR")
	rate, _ := newAllowance226(x, "MEAL", "出勤餐补", "25.50", "DAY", "ASSIGNMENT", "MEAL", "2027-06-01")
	desk := payrollAPI + "/workbench?period=" + period + "&assignment=" + x.id
	row := func() planBody { return x.b.call("GET", desk, nil, "", 200)["terms"].([]any)[0].(planBody) }
	if r := row(); r["canRun"] != false || r["issue"] != "待补 M07 已确认出勤数量" {
		t.Fatal(r)
	}
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	path := "/api/v1/worktime/assignments/" + x.id + "/attendance?month=2027-06"
	confirm := func(days int, expected string) planBody {
		key := f.NewID()
		in := planBody{"days": days, "expectedRevision": expected}
		v := x.b.call("POST", path, in, key, 200)
		if again := x.b.call("POST", path, in, key, 200); again["revision"] != v["revision"] {
			t.Fatal("重复确认改变修订")
		}
		return v
	}
	zero := confirm(0, "")
	if r := x.run(period, f.NewID()); r["gross"] != "8000.00" {
		t.Fatal("确认零天", r)
	}
	confirmed := confirm(22, zero["revision"].(string))
	if r := row(); r["canRun"] != true {
		t.Fatal(r)
	}
	run := x.run(period, f.NewID())
	check := func(rec planBody, want string) string {
		t.Helper()
		for _, raw := range rec["lines"].([]any) {
			line := raw.(planBody)
			if line["frequency"] == "DAY" {
				if line["revision"] != rate["revision"] || line["time"].(planBody)["revision"] != confirmed["revision"] || line["exact"] != want {
					t.Fatal("两份采用或金额不符", line)
				}
				return line["time"].(planBody)["adoptionId"].(string)
			}
		}
		t.Fatal("缺餐补行")
		return ""
	}
	if run["gross"] != "8561.00" {
		t.Fatal(run)
	}
	adoption := check(run, "561")
	if check(x.run(period, f.NewID()), "561") != adoption {
		t.Fatal("重复采用")
	}
	lastAttendance := confirm(20, confirmed["revision"].(string))
	if r := x.run(period, f.NewID()); r["gross"] != "8510.00" {
		t.Fatal("更正后试算", r)
	}
	x.restart()
	old := x.b.call("GET", payrollAPI+"/trials/"+run["id"].(string), nil, "", 200)
	if old["status"] != "STALE" || check(old, "561") != adoption {
		t.Fatal("旧试算与原采用", old)
	}
	original := x.b.call("GET", path+"&revision="+confirmed["revision"].(string), nil, "", 200)["record"].(planBody)
	if original["days"] != 22.0 || original["unit"] != "DAY" || original["assignmentId"] != x.id {
		t.Fatal(original)
	}
	var n int
	must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT count(*) FROM payroll.time_adoption WHERE assignment_id=$1", x.id).Scan(&n))
	if n != 3 {
		t.Fatal("0、22、20 三次采用", n)
	}
	t.Log("沈青六月 实际缺数409、零天0、22天561.00、更正20天510.00，重启可查旧数量与采用", run["id"], adoption)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-06", "8510", "0")
	prefix := x.term + "/settlement/"
	prepared := x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 200)
	absence := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month=2027-06", planBody{"days": 1, "dates": []string{"2027-06-01"}}, f.NewID(), 200)
	before := x.f.scalar("SELECT count(*) FROM payroll.trial")
	if row()["canRun"] != false {
		t.Fatal("缺勤修订后工作台应提示重新确认出勤")
	}
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": prepared["id"]}, f.NewID(), 409)
	x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 409)
	if x.financialCounts() != [4]int{} || x.f.scalar("SELECT count(*) FROM payroll.trial") != before {
		t.Fatal("出勤待核时新增了工资记录")
	}
	x.b.call("POST", path, planBody{"expectedRevision": lastAttendance["revision"], "days": 1, "dates": []string{"2027-06-01"}}, f.NewID(), 422)
	corrected := confirm(20, lastAttendance["revision"].(string))
	if corrected["absenceCoverage"] != absence["revision"] || row()["canRun"] != true {
		t.Fatal("经办人重新核对缺勤后应可试算")
	}

}

func (x *payrollCase) declare226(entity, role string) {
	path := "/api/v1/legal-entities/" + entity + "/purposes"
	current := x.b.call("GET", path, nil, "", 200)
	x.b.call("POST", path, planBody{"expectedVersion": current["version"], "row": planBody{"id": f.NewID(), "role": role, "kind": "declaration", "basis": "华东合成样本责任登记", "from": "2026-11-01"}}, f.NewID(), 200)
}
func (x *payrollCase) assess226(month, gross, personal string) {
	x.t.Helper()
	for _, kind := range []string{"tax", "contribution"} {
		path := "/api/v1/" + kind + "/assignments/" + x.id + "/assessment?month=" + month
		v := x.b.call("GET", path, nil, "", 200)
		in := planBody{"authorityId": x.sample.entity, "region": "上海合成样本", "basisKind": "SYNTHETIC", "evidence": "226-" + month + " 合成工资薪金核定", "amount": "0.00"}
		if rec, ok := v["record"].(planBody); ok {
			in["expectedRevision"] = rec["revision"]
			if kind == "contribution" {
				continue
			}
		}
		if kind == "tax" {
			in["gross"] = gross
		} else {
			in["amount"] = personal
			in["employerAmount"] = "0.00"
			if personal == "1000" {
				in["employerAmount"] = "200"
			}
		}
		x.historicalAssessment(path, in, f.NewID(), 200)
	}
}
func (x *payrollCase) financialCounts() [4]int {
	return [4]int{x.f.scalar("SELECT count(*) FROM payroll.sealed_result"), x.f.scalar("SELECT count(*) FROM tax.commitment"), x.f.scalar("SELECT count(*) FROM contribution.deduction"), x.f.scalar("SELECT count(*) FROM payroll.payable")}
}
func TestDualPayerSeal226(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "周澄")
	side := x.secondPost("2027-04-01")
	x.award("FIRST", "2027-04-01", "8000", nil)
	side.award("FIRST", "2027-04-01", "2000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	h := &legal206{x.t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	entity := h.create("CN-EAST-226", "CN", "legal_person")["id"].(string)
	x.declare226(entity, "payroll")
	g := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": "EAST-226", "name": "华东第二付款组", "employerId": entity, "basis": "CALENDAR", "payDay": 15}, f.NewID(), 200)
	side.membership(g, "2027-04-01", "兼岗付款安排", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "10000", "1000")
	prefix := x.term + "/settlement/"
	prepare := planBody{"periodId": period}
	publications := func() [3]int {
		return [3]int{x.f.scalar("SELECT count(*) FROM payroll.settlement_outbox"), x.f.scalar("SELECT count(*) FROM tax.settlement_outbox"), x.f.scalar("SELECT count(*) FROM contribution.settlement_outbox")}
	}
	reject := func(path string, body planBody, key string, status int) {
		t.Helper()
		before := x.financialCounts()
		events := publications()
		x.b.call("POST", prefix+path, body, key, status)
		if publications() != events {
			t.Fatal("拒绝后封存事务事件发生变化", events, publications())
		}
		if after := x.financialCounts(); after != before {
			t.Fatalf("拒绝后工资、税务承诺、实扣、应付 %v → %v", before, after)
		} else {
			t.Log(path, status, before, after)
		}
	}
	reject("prepare", prepare, f.NewID(), 409)
	x.memberCalendar(g, "2027-04", "", "", "")
	candidate := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	if candidate["grossCents"] != 1000000.0 || candidate["netCents"] != 900000.0 || len(candidate["trials"].([]any)) != 2 {
		t.Fatal("双岗封存候选不符", candidate)
	}
	cmd := planBody{"periodId": period, "candidateId": candidate["id"]}
	x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.seal'", x.b.subject)
	reject("confirm", cmd, f.NewID(), 403)
	x.f.exec("INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,'payroll.seal',read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.publish'", x.b.subject)
	// Abort inside the third participant, after the first two participants wrote.
	x.f.exec("CREATE FUNCTION public.stop226() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION '226 isolated rollback'; END $$; CREATE TRIGGER pause226 BEFORE INSERT ON contribution.deduction FOR EACH ROW EXECUTE FUNCTION public.stop226()")
	key := f.NewID()
	reject("confirm", cmd, key, 409)
	// Only the pre-upgrade fixture can reach these old statutory writes.
	rollback := func() {
		t.Helper()
		before, pubs := x.financialCounts(), publications()
		_, err := x.restoreOriginal(x.b.subject, period, candidate["id"].(string), key)
		var failure *pgconn.PgError
		if !errors.As(err, &failure) || failure.Message != "226 isolated rollback" || x.financialCounts() != before || publications() != pubs || x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", key) != 0 {
			t.Fatal("legacy rollback", err)
		}
	}
	rollback()
	x.f.exec("DROP TRIGGER pause226 ON contribution.deduction")
	// Fail the last publication after both statutory facts and events exist.
	x.f.exec("CREATE TRIGGER pause226 BEFORE INSERT ON payroll.settlement_outbox FOR EACH ROW EXECUTE FUNCTION public.stop226()")
	rollback()
	x.f.exec("DROP TRIGGER pause226 ON payroll.settlement_outbox")

	second := x.f.login("admin", x.f.password)
	type outcome struct {
		key    string
		status int
		v      planBody
		e      error
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	for i, b := range []*browser{x.b, second} {
		request := key
		if i == 1 {
			request = f.NewID()
		}
		go func() {
			<-start
			// Both imports contend for the same historical publication.
			_, e := x.restoreOriginal(b.subject, period, candidate["id"].(string), request)
			code := 409
			var v planBody
			var fault *f.Fault
			if e == nil || errors.As(e, &fault) && fault.Status == 409 {
				code, v, e = b.response("POST", prefix+"confirm", cmd, request)
			}
			results <- outcome{request, code, v, e}
		}()
	}
	close(start)
	var winner outcome
	denied := 0
	for range 2 {
		r := <-results
		must(t, r.e)
		switch r.status {
		case 200:
			winner = r
		case 409:
			denied++
		default:
			t.Fatal("争办返回", r.status, r.v)
		}
	}
	if denied != 1 || winner.v == nil || x.financialCounts() != [4]int{1, 1, 1, 2} {
		t.Fatal("争办未收敛", x.financialCounts())
	}
	balances := map[string]float64{}
	for _, v := range winner.v["net"].([]any) {
		n := v.(planBody)
		balances[n["payerId"].(string)] = n["cents"].(float64)
	}
	if balances[x.sample.entity] != 700000 || balances[entity] != 200000 {
		t.Fatal("主体及净薪不符", balances)
	}
	x.restart()
	replay := x.b.call("POST", prefix+"confirm", cmd, winner.key, 200)
	if replay["id"] != winner.v["id"] || x.financialCounts() != [4]int{1, 1, 1, 2} {
		t.Fatal("重启原号重试改变账本")
	}
	reject("confirm", planBody{"periodId": period, "candidateId": f.NewID()}, winner.key, 409)
	if publications() != [3]int{1, 1, 1} {
		t.Fatal("并发封存和原号重试必须各发布一次", publications())
	}
	resultID := replay["id"].(string)
	for i := 0; i < 2; i++ {
		x.b.call("GET", "/api/v1/payment/results/"+resultID, nil, "", 200)
		x.b.call("GET", "/api/v1/cost/results/"+resultID, nil, "", 200)
		x.restart()
	}
	if x.f.scalar("SELECT count(*) FROM payment.settlement_inbox i JOIN payroll.settlement_outbox e USING(instance_id,event_id,result_id)") != 1 {
		t.Fatal("资金重复采用或丢失工资事件原号")
	}
	for _, source := range []string{"payroll", "tax", "contribution"} {
		if x.f.scalar("SELECT count(*) FROM cost.settlement_inbox i JOIN "+source+".settlement_outbox e USING(instance_id,event_id,result_id) WHERE i.source=$1", source) != 1 {
			t.Fatal("成本重复采用或丢失来源事件", source)
		}
	}
	x.bank226(replay)
	costPath := "/api/v1/cost/results/" + replay["id"].(string)
	x.b.call("POST", costPath, planBody{"action": "open", "postingMonth": "2027-04"}, f.NewID(), 200)
	journal := x.b.call("POST", costPath, planBody{"action": "prepare", "postingMonth": "2027-04"}, f.NewID(), 200)
	employer := 0
	for _, raw := range journal["entries"].([]any) {
		line := raw.(planBody)
		if line["item"] == "EMPLOYER_CONTRIBUTION" {
			if line["deltaCents"] != 20000.0 || line["payerId"] != x.sample.entity || line["assignmentId"] != x.id {
				t.Fatal("单位缴费的金额、承担任职或付款主体不符", line)
			}
			employer++
		}
	}
	if employer != 1 {
		t.Fatal("单位承担应单列 200 元", journal)
	}

	t.Log("两主体各笔净薪、共同确认与重启原号", balances, replay["id"], x.financialCounts())
	// Correct the same April payroll with a person-level entitlement, then
	// reassign that same entitlement to the secondary calendar in May.
	benefit, cmd300 := newAllowance226(x, "TRANS", "按人交通津贴", "300", "MONTH", "PERSON", "ALLOWANCE", "2027-04-01")
	confirm300 := func(period, month, target string) planBody {
		x.assess226(month, "10300", "1000")
		cand := x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 200)
		res := x.importPriorPublication(cand["id"].(string))
		if res["grossCents"] != 1030000.0 {
			t.Fatal(res)
		}
		seen := 0
		for _, raw := range res["trials"].([]any) {
			tr := raw.(planBody)
			for _, r := range tr["lines"].([]any) {
				l := r.(planBody)
				if b, ok := l["allowance"].(planBody); ok && b["sourceId"] == benefit["allowanceId"] {
					if tr["assignmentId"] != target || l["exact"] != "300" {
						t.Fatal(l, tr["assignmentId"])
					}
					seen++
				}
			}
		}
		if seen != 1 || x.f.scalar("SELECT count(*) FROM payroll.formal_allowance WHERE source_id=$1 AND entitlement_month=$2", benefit["allowanceId"], month+"-01") != 1 {
			t.Fatal("个人月津贴重复采用", seen)
		}
		return res
	}
	april := confirm300(period, "2027-04", x.id)
	may := x.period("2027-05", "CALENDAR")
	x.memberCalendar(g, "2027-05", "", "", "")
	cmd300["payAssignment"], cmd300["from"], cmd300["expectedVersion"], cmd300["allowanceId"] = side.id, "2027-05-01", benefit["revision"], benefit["allowanceId"]
	x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", cmd300, f.NewID(), 200)
	next := confirm300(may, "2027-05", side.id)
	prior := x.b.call("GET", prefix[:len(prefix)-1]+"?periodId="+period, nil, "", 200)["results"].([]any)[0].(planBody)
	if prior["id"] != april["id"] || x.f.scalar("SELECT count(*) FROM payroll.formal_allowance WHERE source_id=$1", benefit["allowanceId"]) != 2 {
		t.Fatal("跨月原采用被改动")
	}
	t.Log("按人300四月主岗、五月兼岗，各一次正式采用", benefit["allowanceId"], april["id"], next["id"])

}

func (x *payrollCase) bank226(result planBody) {
	x.t.Helper()
	path := "/api/v1/payment/results/" + result["id"].(string)
	var creditKey string
	call := func(in planBody) planBody {
		key := f.NewID()
		out := x.b.call("POST", path, in, key, 200)
		line, _ := in["lineId"].(string)
		if line != "" {
			creditKey = key
		}
		x.readBankCommand(result["id"].(string), key, out["id"].(string), line)
		return out
	}
	attempt := call(planBody{"action": "prepare"})
	id := attempt["id"]
	bank := func(action, reference string, line planBody) planBody {
		in := planBody{"action": action, "requestId": id}
		if reference != "" {
			in["reference"] = reference
		}
		if line != nil {
			in["lineId"] = line["id"]
			in["amount"] = "2000.00"
		}
		return call(in)
	}
	accepted := bank("accepted", "CN-SIM-ACK-226", nil)
	if accepted["status"] != "ACCEPTED" || accepted["channel"] != "LOCAL_TEST" {
		x.t.Fatal(accepted)
	}
	bank("unknown", "", nil)
	if retry := call(planBody{"action": "prepare"}); retry["id"] != id {
		x.t.Fatal("未知状态重发了请求")
	}
	lines := attempt["lines"].([]any)
	var side planBody
	for _, l := range lines {
		v := l.(planBody)
		if v["cents"] == 200000.0 {
			side = v
		}
	}
	if side == nil {
		x.t.Fatal("缺兼岗应付行")
	}
	preserved := bank("credit", "CN-SIM-LINE-226", side)
	if preserved["status"] != "UNKNOWN" {
		x.t.Fatal("未知状态未先查证", preserved)
	}
	x.restart()
	x.readBankCommand(result["id"].(string), creditKey, id.(string), side["id"].(string))
	for _, change := range []planBody{{"amount": "1999.99"}, {"reference": "CN-SIM-LINE-226 "}, {"action": "query"}} {
		retry := planBody{"action": "credit", "requestId": id, "lineId": side["id"], "reference": "CN-SIM-LINE-226", "amount": "2000.00"}
		for k, v := range change {
			retry[k] = v
		}
		before := paymentFacts(x.f)
		if got := x.b.call("POST", path, retry, creditKey, 409); got["code"] != "COMMAND_REUSE" {
			x.t.Fatal("变更同号", got)
		}
		x.readBankCommand(result["id"].(string), creditKey, id.(string), side["id"].(string))
		assertPaymentUnchanged(x.t, x.f, before)
	}
	after := bank("query", "", nil)
	if after["status"] != "PARTIAL" {
		x.t.Fatal(after)
	}
	for _, l := range after["lines"].([]any) {
		v := l.(planBody)
		if v["id"] == side["id"] && v["creditedCents"] != 200000.0 || v["id"] != side["id"] && v["creditedCents"] != 0.0 {
			x.t.Fatal(v)
		}
	}
	bank("credit", "CN-SIM-LINE-226", side)
	bank("query", "", nil)
	if n := x.f.scalar("SELECT count(*) FROM payment.observation WHERE kind='credit'"); n != 1 {
		x.t.Fatal("重复银行核销", n)
	}
	x.t.Log("本地银行测试渠道 原请求、受理、未知后查原号、仅兼岗到账", id, after["status"])
}
func TestContinuousSettlement226(t *testing.T) {
	for _, firstConfirmed := range []bool{true, false} {
		name := "pending"
		if firstConfirmed {
			name = "confirmed"
		}
		t.Run(name, func(t *testing.T) {
			x := newPayrollNamed(t, "MONTH", "林禾")
			x.award("FIRST", "2027-04-01", "3000", nil)
			x.mapping(1, "")
			period := x.period("2027-04", "CALENDAR")
			allowance, originalCmd := newAllowance226(x, "ALLOW", "岗位津贴", "7600", "MONTH", "ASSIGNMENT", "ALLOWANCE", "2027-04-01")
			x.declare226(x.sample.entity, "withholding")
			x.declare226(x.sample.entity, "contribution")
			work := "/api/v1/worktime/assignments/" + x.id + "/"
			suffix := "?month=2027-04"
			var absence, monthly planBody
			days := []string{"2027-04-01", "2027-04-02", "2027-04-03", "2027-04-04", "2027-04-05", "2027-04-06"}
			postTime := func(count int) {
				in := planBody{"days": count, "dates": days[:count]}
				if absence != nil {
					in["expectedRevision"] = absence["revision"]
				}
				absence = x.b.call("POST", work+"absence"+suffix, in, f.NewID(), 200)
				m := planBody{"days": 20}
				if monthly != nil {
					m["expectedRevision"] = monthly["revision"]
				}
				monthly = x.b.call("POST", work+"attendance"+suffix, m, f.NewID(), 200)
				if monthly["absenceCoverage"] != absence["revision"] {
					t.Fatal("月结缺少同源覆盖", monthly)
				}
			}
			prefix := x.term + "/settlement"
			prepare := func(gross string) planBody {
				x.assess226("2027-04", gross, "0.00")
				return x.b.call("POST", prefix+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
			}
			confirm := func(v planBody) planBody {
				return x.importPriorPublication(v["id"].(string))
			}
			publish := func(v planBody) planBody {
				return x.b.call("POST", payrollAPI+"/results/"+v["id"].(string)+"/publish", planBody{}, f.NewID(), 200)
			}
			costs := func(v, in planBody, status int) planBody {
				return x.b.call("POST", "/api/v1/cost/results/"+v["id"].(string), in, f.NewID(), status)
			}
			postTime(6)
			original := confirm(prepare("10000"))
			if original["grossCents"] != 1000000.0 {
				t.Fatal(original)
			}
			slip := publish(original)
			if firstConfirmed {
				// One numbered M08 source series continues through the slip, bank
				// acceptance, line credit, later revised result and GL reference.
				path := "/api/v1/payment/results/" + original["id"].(string)
				bank := x.b.call("POST", path, planBody{"action": "prepare"}, f.NewID(), 200)
				line := bank["lines"].([]any)[0].(planBody)
				if line["cents"] != 1000000.0 || slip["resultId"] != original["id"] || slip["channel"] != "INTERNAL" {
					t.Fatal(line, slip)
				}
				ack := x.b.call("POST", path, planBody{"action": "accepted", "requestId": bank["id"], "reference": "SH-226-A"}, f.NewID(), 200)
				credited := x.b.call("POST", path, planBody{"action": "credit", "requestId": bank["id"], "lineId": line["id"], "amount": "10000", "reference": "SH-226-C"}, f.NewID(), 200)
				if ack["status"] != "ACCEPTED" || credited["status"] != "CREDITED" || credited["lines"].([]any)[0].(planBody)["creditedCents"] != 1000000.0 {
					t.Fatal(ack, credited)
				}
				t.Log("同一业务原缺勤、封存、工资单、银行原请求、受理、到账行", absence["revision"], original["id"], slip["id"], bank["id"], ack["status"], line["id"], credited["status"])
			}
			postTime(1)
			view := x.b.call("GET", prefix+"?periodId="+period, nil, "", 200)
			if view["needsReview"] != true {
				t.Fatal("M08修订未触发影响提示")
			}
			first := prepare("10500")
			if first["grossDeltaCents"] != 50000.0 {
				t.Fatal(first)
			}
			if firstConfirmed {
				first = confirm(first)
				if first["previous"] != original["id"] {
					t.Fatal(first)
				}
			}
			postTime(3)
			final := confirm(prepare("10300"))
			want := 30000.0
			prev := original["id"]
			if firstConfirmed {
				want = -20000
				prev = first["id"]
			}
			if final["grossDeltaCents"] != want || final["netCents"] != 1030000.0 || final["previous"] != prev {
				t.Fatal("连续确认", final)
			}
			if !firstConfirmed {
				before := x.financialCounts()
				x.b.call("POST", prefix+"/confirm", planBody{"periodId": period, "candidateId": first["id"]}, f.NewID(), 409)
				if x.financialCounts() != before {
					t.Fatal("过期待办改变正式账")
				}
				return
			}
			bankPath := "/api/v1/payment/results/" + final["id"].(string)
			x.b.call("POST", "/api/v1/payment/results/"+first["id"].(string), planBody{"action": "prepare"}, f.NewID(), 409)
			paymentKey := f.NewID()
			supplement := x.b.call("POST", bankPath, planBody{"action": "prepare"}, paymentKey, 200)
			lines := supplement["lines"].([]any)
			if len(lines) != 1 || lines[0].(planBody)["cents"] != 30000.0 {
				t.Fatal("两次确认间未付，应补300元", lines)
			}
			if retry := x.b.call("POST", bankPath, planBody{"action": "prepare"}, paymentKey, 200); retry["id"] != supplement["id"] {
				t.Fatal("重复生成补款")
			}
			cashed := x.b.call("POST", bankPath, planBody{"action": "credit", "requestId": supplement["id"], "lineId": lines[0].(planBody)["id"], "reference": "SH-226-300", "amount": "300.00"}, f.NewID(), 200)
			if cashed["status"] != "CREDITED" || x.f.scalar("SELECT sum(cents) FROM payment.observation WHERE kind='credit'") != 1030000 {
				t.Fatal("补款后累计到账应为10300元", cashed)
			}
			slip2 := publish(final)
			if slip2["replaces"] != slip["id"] {
				t.Fatal(slip2)
			}
			costURL := "/api/v1/cost/results/" + final["id"].(string)
			openApril := planBody{"action": "open", "postingMonth": "2027-04"}
			reader := x.f.login("reader", x.f.readPassword)
			reader.call("POST", costURL, openApril, f.NewID(), 403)
			costs(final, openApril, 200)
			prepareCost := planBody{"action": "prepare", "postingMonth": "2027-04"}
			costKey := f.NewID()
			oldJournal := x.b.call("POST", costURL, prepareCost, costKey, 200)
			costs(final, planBody{"action": "post", "journalId": oldJournal["id"], "reference": "TGL-APR-226"}, 200)
			costs(final, planBody{"action": "close", "postingMonth": "2027-04"}, 200)
			if again := x.b.call("POST", costURL, prepareCost, costKey, 200); !reflect.DeepEqual(again, oldJournal) {
				t.Fatalf("过账后重送原建凭证命令应返回当时的分录且无过账回执: %v", again)
			}
			if again := x.b.call("POST", bankPath, planBody{"action": "prepare"}, paymentKey, 200); !reflect.DeepEqual(again, supplement) {
				t.Fatalf("到账后重送原请求应返回原行累计及原观察成员: %v", again)
			}
			payCount, costCount := x.f.scalar("SELECT count(*) FROM payment.command_receipt"), x.f.scalar("SELECT count(*) FROM cost.command_receipt")
			x.b.call("POST", bankPath, planBody{"action": "query", "requestId": supplement["id"]}, paymentKey, 409)
			x.b.call("POST", costURL, planBody{"action": "open", "postingMonth": "2027-05"}, costKey, 409)
			if payCount != x.f.scalar("SELECT count(*) FROM payment.command_receipt") || costCount != x.f.scalar("SELECT count(*) FROM cost.command_receipt") {
				t.Fatal("异内容重送改动了命令原件")
			}
			x.award("ADJUST", "2027-04-16", "3400", nil)
			originalCmd["amount"] = "7400"
			originalCmd["expectedVersion"] = allowance["revision"]
			originalCmd["allowanceId"] = allowance["allowanceId"]
			x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", originalCmd, f.NewID(), 200)
			candidate := prepare("10300")
			before := x.financialCounts()
			equal := confirm(candidate)
			if equal["netDeltaCents"] != 0.0 || equal["netCents"] != 1030000.0 || before[3] != x.financialCounts()[3] {
				t.Fatal("同额新增应付", equal)
			}
			if replaced := publish(equal); replaced["replaces"] != slip2["id"] || replaced["resultId"] != equal["id"] {
				t.Fatal(replaced)
			}
			attempts := x.f.scalar("SELECT count(*) FROM payment.attempt")
			x.b.call("POST", "/api/v1/payment/results/"+equal["id"].(string), planBody{"action": "prepare"}, f.NewID(), 409)
			if attempts != x.f.scalar("SELECT count(*) FROM payment.attempt") {
				t.Fatal("同净薪重复付款")
			}
			costs(equal, planBody{"action": "prepare", "postingMonth": "2027-04"}, 409)
			costs(equal, planBody{"action": "open", "postingMonth": "2027-05"}, 200)
			journal := costs(equal, planBody{"action": "prepare", "postingMonth": "2027-05"}, 200)
			posted := costs(equal, planBody{"action": "post", "journalId": journal["id"], "reference": "TGL-MAY-226"}, 200)
			deltas := map[string]float64{}
			for _, entry := range posted["entries"].([]any) {
				v := entry.(planBody)
				deltas[v["item"].(string)] = v["deltaCents"].(float64)
				if v["previousLine"] == nil || v["previousJournal"] != oldJournal["id"] {
					t.Fatal("缺原凭证行", v)
				}
			}
			if len(deltas) != 2 || deltas["BASIC"] != 20000 || deltas["ALLOWANCE"] != -20000 || posted["receipt"] != "TGL-MAY-226" {
				t.Fatal(posted)
			}
			for _, kind := range []string{"payment", "cost"} {
				old := x.b.call("GET", "/api/v1/"+kind+"/results/"+original["id"].(string), nil, "", 200)
				for _, raw := range old["records"].([]any) {
					if raw.(planBody)["resultId"] != original["id"] {
						t.Fatal("原结果越界返回其他工资记录", kind, raw)
					}
				}
			}
			for _, kind := range []string{"tax", "contribution"} {
				basis := original[kind].(planBody)
				raw := x.b.call("GET", "/api/v1/"+kind+"/assignments/"+x.id+"/assessment?month=2027-04&revision="+basis["revision"].(string), nil, "", 200)["record"].(planBody)
				if raw["revision"] != basis["revision"] || raw["evidence"] != basis["evidence"] {
					t.Fatal("旧税费来源", kind, raw)
				}
			}

			x.restart()
			view = x.b.call("GET", prefix+"?periodId="+period, nil, "", 200)
			results := view["results"].([]any)
			if len(results) != 4 || results[3].(planBody)["grossCents"] != 1000000.0 {
				t.Fatal("重启后原封存丢失")
			}
			originalTrial := original["trials"].([]any)[0].(planBody)
			replayed := x.b.call("GET", payrollAPI+"/trials/"+originalTrial["id"].(string)+"/replay", nil, "", 200)
			if replayed["gross"] != "10000.00" {
				t.Fatal("重演缺勤更正前的原封存", replayed)
			}
			x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payment.reconcile','cost.post')", x.b.subject)
			for _, item := range []struct {
				url, key string
				body     planBody
			}{{bankPath, paymentKey, planBody{"action": "prepare"}}, {costURL, costKey, prepareCost}} {
				x.b.call("GET", item.url, nil, "", 403)
				x.b.call("POST", item.url, item.body, item.key, 403)
			}
			t.Log("原封存、两次差额、替代工资单和开放期过账", original["id"], first["grossDeltaCents"], final["grossDeltaCents"], slip2["id"], posted["receipt"], deltas)
		})
	}
}

func TestPayrollProcessing226(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "邵宁")
	day := "2027-04-01"
	v := x.b.call("GET", x.pay+"/context?businessAt="+day+"&planId="+x.plan, nil, "", 200)
	basis := v["selectedBasis"].(planBody)
	cmd := planBody{"action": "FIRST", "effectiveDate": day, "expectedVersion": v["version"], "planId": x.plan, "componentId": basis["componentId"], "basisToken": basis["token"], "amount": "8000.25", "fullTimeFactor": "0.58"}
	award := x.b.call("POST", x.pay, cmd, f.NewID(), 200)["award"].(planBody)
	if award["amount"] != "4640.15" || award["fullTimeAmount"] != "8000.25" || award["fullTimeFactor"] != "0.58" {
		t.Fatal(award)
	}
	april := x.period("2027-04", "CALENDAR")
	x.mapping(1, "")
	partTime := x.run(april, f.NewID())
	if partTime["gross"] != "4640.15" || len(partTime["lines"].([]any)[0].(planBody)["appliedSteps"].([]any)) != 1 {
		t.Fatal(partTime)
	}
	x.award("ADJUST", "2027-05-01", "10000", nil)
	may := x.period("2027-05", "CALENDAR")
	newAllowance226(x, "TECH", "岗位技能津贴", "200", "MONTH", "ASSIGNMENT", "ALLOWANCE", "2027-05-01")
	old := x.run(may, f.NewID())
	if old["gross"] != "10200.00" {
		t.Fatal(old)
	}
	def := old["lines"].([]any)[0].(planBody)["member"].(planBody)["processing"].(planBody)
	def["from"], def["expectedVersion"], def["rule"] = "2027-05-01", def["revision"], "BASIC-GROSS-ALLOWANCE/v1"
	changed := x.b.call("POST", payrollAPI+"/definitions", def, f.NewID(), 200)
	revised := x.run(may, f.NewID())
	if revised["gross"] != "10000.00" || revised["rule"] != changed["rule"] {
		t.Fatal(revised)
	}
	x.restart()
	replay := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	if replay["id"] != old["id"] || replay["gross"] != "10200.00" || replay["status"] != "STALE" || replay["rule"] == changed["rule"] {
		t.Fatal(replay)
	}
	t.Log("原授予全职折算一次、改序后毛薪及原版重演", award["revision"], partTime["gross"], revised["gross"], replay["gross"], old["id"])
}

// Seed only the historical originals under test. Reads, including hidden
// selections and revocations, always use the current application handler.
func (x *payrollCase) historicalAssessment(path string, in planBody, key string, want int) planBody {
	x.t.Helper()
	data, err := json.Marshal(in)
	must(x.t, err)
	origin, err := url.Parse(x.f.server.URL)
	must(x.t, err)
	req := httptest.NewRequest("POST", path, bytes.NewReader(data))
	parts := strings.Split(req.URL.Path, "/")
	if len(parts) != 7 || parts[6] != "assessment" || (parts[3] != "tax" && parts[3] != "contribution") {
		x.t.Fatal(path)
	}
	req.SetPathValue("assignmentId", parts[5])
	for _, cookie := range x.b.client.Jar.Cookies(origin) {
		req.AddCookie(cookie)
	}
	req.Header.Set("X-CHNHCM-Request-ID", f.NewID())
	req.Header.Set("X-CSRF-Token", x.b.csrf)
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	bootstrap.HistoricalAssessmentFixture(x.f.runtime, w, req, parts[3])
	if w.Code != want {
		x.t.Fatalf("historical assessment fixture status %d want %d %s", w.Code, want, w.Body.String())
	}
	var v planBody
	must(x.t, json.Unmarshal(w.Body.Bytes(), &v))
	return v
}
