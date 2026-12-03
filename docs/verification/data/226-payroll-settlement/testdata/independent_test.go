//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestIndependent226MealAfterAbsence(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "餐补复评")
	const day = "2027-04-01"
	const month = "2027-04"
	x.award("FIRST", day, "3000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	newAllowance226(x, "MEAL", "出勤餐补", "25.50", "DAY", "ASSIGNMENT", "MEAL", day)
	work := "/api/v1/worktime/assignments/" + x.id
	att := work + "/attendance?month=" + month
	abs := work + "/absence?month=" + month
	confirmation := planBody{"days": 1, "dates": []string{day}}
	attendance := x.b.call("POST", att, confirmation, f.NewID(), 200)
	old := x.run(period, f.NewID())
	if old["gross"] != "3025.50" {
		t.Fatal("原出勤试算", old["gross"])
	}
	code, absence, err := x.b.response("POST", abs, confirmation, f.NewID())
	must(t, err)
	if code == 409 || code == 422 {
		message, _ := absence["message"].(string)
		if !strings.Contains(message, "出勤") || x.f.scalar("SELECT count(*) FROM worktime.publication WHERE assignment_id=$1 AND kind='absence'", x.id) != 0 {
			t.Fatal("拒绝原因或缺勤账数不符", code, message)
		}
		t.Log("缺勤确认识别了出勤冲突", code, absence["message"])
		return
	}
	if code != 200 {
		t.Fatalf("缺勤业务返回 %d %v", code, absence["message"])
	}
	trialCount := func() int { return x.f.scalar("SELECT count(*) FROM payroll.trial WHERE assignment_id=$1", x.id) }
	before := trialCount()
	code, trial, err := x.b.response("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID())
	must(t, err)
	row := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	t.Logf("同日 %s，出勤 %v，缺勤 %v，工作台 canRun=%v，试算 HTTP %d，工资 %v，试算数 %d/%d",
		day, attendance["revision"], absence["revision"], row["canRun"], code, trial["gross"], before, trialCount())
	if code == 200 {
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if basis, ok := line["time"].(planBody); ok {
				t.Logf("采用 %v，数量 %v，工资行 %v", basis["kind"], line["covered"], line["exact"])
			}
		}
	}
	if row["canRun"] != false || (code != 409 && code != 422) || trialCount() != before {
		t.Error("未解决的同日出勤与无薪缺勤进入了新的试算")
	}
	if code == 200 && trial["gross"] == "2925.50" {
		x.declare226(x.sample.entity, "withholding")
		x.declare226(x.sample.entity, "contribution")
		x.assess226(month, "2925.50", "0")
		prefix := x.term + "/settlement/"
		status, candidate, err := x.b.response("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID())
		must(t, err)
		if status == 200 {
			status, sealed, err := x.b.response("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID())
			must(t, err)
			t.Logf("采用矛盾记录的正式确认 HTTP %d，工资原号 %v，毛薪分 %v，工资/税/缴费/应付 %v", status, sealed["id"], sealed["grossCents"], x.financialCounts())
		}
	}
	fixed := x.b.call("POST", att, planBody{"expectedRevision": attendance["revision"], "days": 0}, f.NewID(), 200)
	current := x.run(period, f.NewID())
	prior := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string), nil, "", 200)
	t.Logf("更正月结后覆盖新缺勤=%t，最新工资 %v，原试算 %v", fixed["absenceCoverage"] == absence["revision"], current["gross"], prior["gross"])
	if fixed["absenceCoverage"] != absence["revision"] || current["gross"] != "2900.00" || prior["gross"] != "3025.50" {
		t.Error("更正对照或原件不符")
	}
}

func TestIndependent226CorrectionBeforePayment(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "连续付款复评")
	const day = "2027-04-01"
	const month = "2027-04"
	award := x.award("FIRST", day, "10000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	prefix := x.term + "/settlement/"
	seal := func(amount string) planBody {
		t.Helper()
		x.assess226(month, amount, "0")
		candidate := x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 200)
		return x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
	}
	original := seal("10000")
	firstPath := "/api/v1/payment/results/" + original["id"].(string)
	payment := x.b.call("POST", firstPath, planBody{"action": "prepare"}, f.NewID(), 200)
	bank := func(action string, fields planBody) planBody {
		t.Helper()
		fields["action"], fields["requestId"] = action, payment["id"]
		return x.b.call("POST", firstPath, fields, f.NewID(), 200)
	}
	bank("unknown", planBody{})
	bank("accepted", planBody{"reference": "REVIEW-226-ACK"})
	status := bank("query", planBody{})
	history := status["history"].([]any)
	hasAcceptance := false
	for _, raw := range history {
		observation := raw.(planBody)
		if observation["kind"] == "accepted" && observation["reference"] == "REVIEW-226-ACK" {
			hasAcceptance = true
		}
	}
	if !hasAcceptance || status["lines"].([]any)[0].(planBody)["creditedCents"] != 0.0 {
		t.Fatal("查询原号未能核实受理原件与零到账")
	}
	t.Logf("未知后取得仅受理回执，再按原号查询，状态 %v，最后一条观察 %v", status["status"], history[len(history)-1].(planBody)["kind"])
	if status["status"] != "ACCEPTED" {
		t.Error("已按原号查到银行受理回执，付款状态仍未显示已受理")
	}
	line := payment["lines"].([]any)[0].(planBody)
	bank("credit", planBody{"lineId": line["id"], "amount": "10000.00", "reference": "REVIEW-226-CREDIT"})
	credited := bank("query", planBody{})
	if credited["status"] != "CREDITED" {
		t.Fatal("首笔实际未到账", credited["status"])
	}
	award = x.award("CORRECT", day, "10500", award)
	middle := seal("10500")
	x.award("CORRECT", day, "10300", award)
	final := seal("10300")
	for _, entry := range []planBody{middle, final} {
		code, rec, err := x.b.response("POST", "/api/v1/payment/results/"+entry["id"].(string), planBody{"action": "prepare"}, f.NewID())
		must(t, err)
		t.Logf("工资 %v，净薪分 %v，变动分 %v，付款 HTTP %d %v", entry["id"], entry["netCents"], entry["netDeltaCents"], code, rec["message"])
		if entry["id"] == final["id"] {
			if code != 200 {
				t.Error("最新确认净薪 10300，实际到账 10000，应能建立 300 元补款")
			} else if rows := rec["lines"].([]any); len(rows) != 1 || rows[0].(planBody)["cents"] != 30000.0 {
				t.Error("补款应为一行 300 元")
			}
		}
	}
	payable := x.f.scalar("SELECT sum(delta_cents) FROM payroll.payable")
	cash := x.f.scalar("SELECT sum(cents) FROM payment.observation WHERE kind='credit'")
	t.Logf("应付合计分 %d，到账合计分 %d，银行请求数 %d", payable, cash, x.f.scalar("SELECT count(*) FROM payment.attempt"))
	if payable != 1030000 || cash != 1000000 {
		t.Error("工资应付或原付款的到账额不符")
	}
}

func TestIndependent226StatutoryAuthority(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "税费责任复评")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "10000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	legal := &legal206{x.t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	first := x.sample.entity
	next := legal.create("CN-REV-226", "CN", "legal_person")["id"].(string)
	for _, org := range []string{first, next} {
		x.declare226(org, "withholding")
		x.declare226(org, "contribution")
	}
	assess := func(kind, authority string) {
		t.Helper()
		path := "/api/v1/" + kind + "/assignments/" + x.id + "/assessment?month=" + month
		current := x.b.call("GET", path, nil, "", 200)
		in := planBody{
			"authorityId": authority, "region": "境内合成地区", "basisKind": "SYNTHETIC",
			"evidence": "复核该期责任主体", "amount": "100.00",
		}
		if current["record"] != nil {
			in["expectedRevision"] = current["record"].(planBody)["revision"]
		}
		if kind == "tax" {
			in["gross"] = "10000.00"
		} else {
			in["amount"], in["employerAmount"] = "1000.00", "200.00"
		}
		x.b.call("POST", path, in, f.NewID(), 200)
	}
	prefix := x.term + "/settlement"
	seal := func() planBody {
		t.Helper()
		candidate := x.b.call("POST", prefix+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
		return x.b.call("POST", prefix+"/confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
	}
	assess("tax", first)
	assess("contribution", first)
	old := seal()
	assess("tax", next)
	assess("contribution", next)
	view := x.b.call("GET", prefix+"?periodId="+period, nil, "", 200)
	t.Logf("更正权威税费原件后，原封存 %v，needsReview=%v", old["id"], view["needsReview"])
	current := seal()
	if current["previous"] != old["id"] || current["netCents"] != 890000.0 || current["netDeltaCents"] != 0.0 {
		t.Fatal("未形成预定的同额换主体后继确认")
	}
	for _, kind := range []string{"tax", "contribution"} {
		if old[kind].(planBody)["authorityId"] != first || current[kind].(planBody)["authorityId"] != next {
			t.Fatal("对应原件的所属主体错误", kind)
		}
	}
	t.Logf("税费从甲更正到乙，后继封存 %v，净薪 %v 分，变动 %v 分", current["id"], current["netCents"], current["netDeltaCents"])
	if view["needsReview"] != true {
		t.Error("正式工资没有提示核对已改变的税务及参缴确认")
	}
	for _, ledger := range []struct {
		name, sql string
		want      int
	}{
		{"税务承诺", "SELECT coalesce(sum(delta_cents),0) FROM tax.commitment WHERE authority_id=$1", 10000},
		{"参缴实扣", "SELECT coalesce(sum(delta_cents),0) FROM contribution.deduction WHERE authority_id=$1", 100000},
	} {
		oldTotal, newTotal := x.f.scalar(ledger.sql, first), x.f.scalar(ledger.sql, next)
		t.Logf("%s按主体汇总的变动分，甲 %d，乙 %d", ledger.name, oldTotal, newTotal)
		if oldTotal != 0 || newTotal != ledger.want {
			t.Errorf("%s已获准更正，甲应冲回到 0，乙应承接 %d 分", ledger.name, ledger.want)
		}
	}
	t.Logf("账数 %v，三域自有 Outbox 表数 %d", x.financialCounts(), x.f.scalar("SELECT count(*) FROM pg_tables WHERE schemaname IN ('payroll','tax','contribution') AND tablename LIKE '%outbox%'"))
}

func TestIndependent226MidmonthMeal(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "餐补分段复评")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "3000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	rate, cmd := newAllowance226(x, "MEAL", "出勤餐补", "25.50", "DAY", "ASSIGNMENT", "MEAL", month+"-01")
	work := "/api/v1/worktime/assignments/" + x.id + "/attendance?month=" + month
	aggregate := x.b.call("POST", work, planBody{"days": 3}, f.NewID(), 200)
	old := x.run(period, f.NewID())
	if old["gross"] != "3076.50" {
		t.Fatal("原价试算", old["gross"])
	}
	cmd["allowanceId"], cmd["expectedVersion"] = rate["allowanceId"], rate["revision"]
	cmd["amount"], cmd["from"] = "30.00", month+"-16"
	newRate := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", cmd, f.NewID(), 200)
	before := x.f.scalar("SELECT count(*) FROM payroll.trial WHERE assignment_id=$1", x.id)
	res := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
	if message, _ := res["message"].(string); !strings.Contains(message, "实际日期") {
		t.Fatal("拒绝原因与出勤日期无关", message)
	}
	if before != x.f.scalar("SELECT count(*) FROM payroll.trial WHERE assignment_id=$1", x.id) {
		t.Fatal("缺少每日归属却保存了试算")
	}
	dates := []string{month + "-15", month + "-16", month + "-23"}
	confirmed := x.b.call("POST", work, planBody{"days": 3, "dates": dates, "expectedRevision": aggregate["revision"]}, f.NewID(), 200)
	trial := x.run(period, f.NewID())
	daily := make(map[string]any)
	for _, raw := range trial["lines"].([]any) {
		line := raw.(planBody)
		if line["frequency"] == "DAY" {
			if line["time"].(planBody)["revision"] != confirmed["revision"] {
				t.Fatal("数量原件错误")
			}
			daily[line["revision"].(string)] = line["displayAmount"]
		}
	}
	historical := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	t.Logf("中途变价后整月数量被拒 %v；补充日期得 %v 与 %v；新毛薪 %v，原号重演 %v", res["message"], daily[rate["revision"].(string)], daily[newRate["revision"].(string)], trial["gross"], historical["gross"])
	if daily[rate["revision"].(string)] != "25.50" || daily[newRate["revision"].(string)] != "60.00" || trial["gross"] != "3085.50" || historical["gross"] != "3076.50" {
		t.Error("4月15日按25.50元，16日和23日各按30元")
	}
}
