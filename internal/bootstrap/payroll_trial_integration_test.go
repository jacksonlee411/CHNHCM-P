//go:build integration

package bootstrap_test

import (
	"maps"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"chnhcm.local/chnhcm/internal/bootstrap"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

const payrollAPI = "/api/v1/payroll"

type payrollCase struct {
	t                              *testing.T
	f                              *fixture
	b                              *browser
	id, pay, term, plan, frequency string
	sample                         assignmentFixture
	grade                          string
	group                          planBody
}

func newPayrollCase(t *testing.T, frequency string) *payrollCase {
	return newPayrollNamed(t, frequency, "基本工资试算")
}
func newPayrollNamed(t *testing.T, frequency, name string) *payrollCase {
	return newPayrollPlan(t, frequency, name, "100000", false)
}
func newPayrollPlan(t *testing.T, frequency, name, annualAmount string, withBonus bool) *payrollCase {
	const entry = "2026-11-01"
	return payrollForAssignment(t, setupDatedAssignment(t, entry, name), frequency, annualAmount, withBonus)
}
func payrollForAssignment(t *testing.T, x assignmentFixture, frequency, annualAmount string, withBonus bool) *payrollCase {
	return payrollForBand(t, x, frequency, annualAmount, withBonus, "15000")
}
func payrollForBand(t *testing.T, x assignmentFixture, frequency, annualAmount string, withBonus bool, maximum string) *payrollCase {
	entry := x.init.FirstHireRule.From
	b, f := x.h.b, x.h.f
	staff := staffing307{t, f, b}
	grade := staff.create("grade", "P5", "")["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), planBody{"gradeIds": []string{grade}}, nil, 200)
	id := x.hire["assignment"].(string)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", f.instance, b.subject, id)
	root := "/api/v1/assignments/" + id
	b.call("POST", root+"/grade-records", planBody{"businessDate": entry, "expectedSourceVersion": b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"], "grade": grade, "notice": "P5 任用依据"}, foundation.NewID(), 200)
	values := planBody{"form": "RANGE", "minimum": "2000", "maximum": maximum, "guidance": "10000"}
	if frequency == "YEAR" {
		values = planBody{"form": "FIXED", "amount": annualAmount}
	}
	rate := b.call("POST", rates210, planBody{"gradeId": grade, "currency": "CNY", "frequency": frequency, "unit": "PER_" + frequency, "action": "CREATE", "effectiveDate": entry, "changes": values}, foundation.NewID(), 200)
	base := sourceRow210(grade, rate, frequency)
	rows := []planBody{base}
	if withBonus {
		rows = append(rows, target210(base["id"].(string), "12.5", "YEAR"))
	}
	plan := newPlan210("BASIC-223", planBody{"mode": "ENTERPRISE"}, rows...)
	plan["effectiveDate"] = entry
	saved := b.call("POST", plans210, plan, foundation.NewID(), 200)
	return &payrollCase{t, f, b, id, "/api/v1/compensation/assignments/" + id + "/base-pay", payrollAPI + "/assignments/" + id, saved["objectId"].(string), frequency, x, grade, nil}
}
func (x *payrollCase) award(action, day, amount string, prior planBody) planBody {
	v := x.b.call("GET", x.pay+"/context?businessAt="+day+"&planId="+x.plan, nil, "", 200)
	cmd := planBody{"action": action, "effectiveDate": day, "expectedVersion": v["version"]}
	if action != "WITHDRAW" {
		basis := v["selectedBasis"].(planBody)
		cmd["planId"], cmd["componentId"], cmd["basisToken"], cmd["reason"] = x.plan, basis["componentId"], basis["token"], "个人工资决定"
		if x.frequency == "MONTH" {
			cmd["amount"] = amount
		}
	}
	if prior != nil {
		cmd["awardId"], cmd["expectedRevision"], cmd["note"] = prior["awardId"], prior["revision"], "与原决定核对"
	}
	return x.b.call("POST", x.pay, cmd, foundation.NewID(), 200)["award"].(planBody)
}
func (x *payrollCase) source(a planBody) planBody {
	sources := x.b.call("GET", x.term, nil, "", 200)["sources"].([]any)
	for _, v := range sources {
		source := v.(planBody)
		if source["revision"] == a["revision"] {
			return source
		}
	}
	x.t.Fatal("未找到对应的核定")
	return nil
}
func (x *payrollCase) period(month, basis string) string {
	if x.group == nil {
		x.permitPayroll()
		x.group = x.payGroup("PG-BASE", basis, 10)
		x.membership(x.group, "2026-11-01", "首次任用通知", "")
	}
	cal := x.memberCalendar(x.group, month, "", "", "")
	return cal["periodId"].(string)
}
func (x *payrollCase) mapping(factor int, expected string) planBody {
	return x.mapOn("1900-01-01", "BASIC", factor, expected)
}
func (x *payrollCase) mapOn(day, item string, factor int, expected string) planBody {
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt=2027-04-01", nil, "", 200)
	id := component210(plan["record"].(planBody), "BASIC")["id"]
	return x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": id, "purpose": "BASE_PAY", "from": day, "frequency": x.frequency, "factor": factor, "item": item, "expectedRevision": expected}, foundation.NewID(), 200)
}
func (x *payrollCase) recover() planBody {
	return x.b.call("POST", x.term+"/recover", planBody{}, "", 200)
}
func (x *payrollCase) run(period, key string) planBody {
	return x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, key, 200)
}
func (x *payrollCase) restart() { x.restartTracing(nil) }
func (x *payrollCase) restartTracing(tracer pgx.QueryTracer) {
	f := x.f
	dsn := f.runtime.Pool.Config().ConnConfig.ConnString()
	f.server.Close()
	f.runtime.Close()
	r, e := bootstrap.OpenForDiagnostics(f.ctx, dsn, f.instance, tracer)
	must(x.t, e)
	x.t.Cleanup(r.Close)
	server := httptest.NewUnstartedServer(nil)
	api := &bootstrap.API{Runtime: r, InsecureLocal: true, Origin: "http://" + server.Listener.Addr().String()}
	server.Config.Handler = api.Handler()
	server.Start()
	x.t.Cleanup(server.Close)
	f.runtime, f.server = r, server
	x.b = f.login("admin", f.password)
}

// Compare every earlier trial and each business table, including source Outboxes.
// Only the named trial and its own immutable detail rows may be new.
func (x *payrollCase) ledger(excludeTrial string) map[string]string {
	f := x.f
	rows, err := f.admin.Query(f.ctx, `SELECT schemaname,tablename FROM pg_tables
	WHERE schemaname NOT IN ('pg_catalog','information_schema','public','access') ORDER BY 1,2`)
	must(x.t, err)
	names, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pgx.Identifier, error) {
		var schema, name string
		err := r.Scan(&schema, &name)
		return pgx.Identifier{schema, name}, err
	})
	must(x.t, err)
	result := map[string]string{}
	for _, id := range names {
		var digest string
		name := id.Sanitize()
		query := "SELECT md5(coalesce(string_agg(row_to_json(t)::text,',' ORDER BY row_to_json(t)::text),'')) FROM " + name + " t"
		var args []any
		if id[0] == "payroll" && excludeTrial != "" {
			switch id[1] {
			case "trial":
				query += " WHERE (instance_id,id)<>($1::uuid,$2::uuid)"
				args = []any{f.instance, excludeTrial}
			case "trial_original", "trial_earning_line", "trial_applied_step", "trial_line_payer_use", "trial_line_use_binding", "trial_attribution_segment", "trial_allowance_window", "trial_allowance_watermark", "trial_element_eligibility":
				query += " WHERE (instance_id,trial_id)<>($1::uuid,$2::uuid)"
				args = []any{f.instance, excludeTrial}
			}
		}
		must(x.t, f.admin.QueryRow(f.ctx, query, args...).Scan(&digest))
		result[name] = digest
	}
	return result
}
func TestPayrollTrialQuotesAndRecovery(t *testing.T) {
	for _, tc := range []struct {
		freq, day, amount, month, basis, gross string
		covered, denominator, factor           int
	}{
		{"MONTH", "2027-02-15", "5000", "2027-02", "WEEKDAYS", "2500.00", 10, 20, 1},
		{"YEAR", "2027-04-11", "100000", "2027-04", "CALENDAR", "5555.56", 20, 30, 12},
	} {
		t.Run(tc.freq, func(t *testing.T) {
			x := newPayrollCase(t, tc.freq)
			a := x.award("FIRST", tc.day, tc.amount, nil)
			key := foundation.NewID()
			sent := x.source(a)
			// A previously issued receipt remains readable under current access.
			x.f.exec("INSERT INTO compensation.delivery_receipt(instance_id,subject_id,request_id,delivery_id) VALUES($1,$2,$3,$4)", x.f.instance, x.b.subject, key, sent["deliveryId"])
			period := x.period(tc.month, tc.basis)
			state := x.recover()
			source := func(v planBody) planBody { return v["sources"].([]any)[0].(planBody) }
			if state["received"] != float64(1) || state["adopted"] != float64(0) || !strings.Contains(source(state)["issue"].(string), "缺少") {
				t.Fatal(state)
			}
			x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
			if tc.freq == "YEAR" {
				wrong := x.mapping(1, "")
				if !strings.Contains(source(x.recover())["issue"].(string), "频率") {
					t.Fatal("缺失因子冲突")
				}
				x.mapping(12, wrong["revision"].(string))
			} else {
				x.mapping(1, "")
			}
			if tc.freq == "MONTH" {
				x.f.exec("CREATE TRIGGER simulate_interrupted_adoption BEFORE UPDATE OF adopted ON payroll.progress FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()")
				x.b.call("POST", x.term+"/recover", planBody{}, "", 503)
				if x.f.scalar("SELECT count(*) FROM payroll.adoption") != 0 || x.f.scalar("SELECT count(*) FROM payroll.input") != 0 || x.f.scalar("SELECT received-adopted FROM payroll.progress") != 1 {
					t.Fatal("采用事务中断后留下部分写入")
				}
				x.f.exec("DROP TRIGGER simulate_interrupted_adoption ON payroll.progress")
			}
			adopted := source(x.recover())["adoptionId"]
			if adopted == nil {
				t.Fatal("未采用")
			}
			ledgers := x.ledger("")
			trialKey := foundation.NewID()
			trial := x.run(period, trialKey)
			line := trial["lines"].([]any)[0].(planBody)
			if trial["gross"] != tc.gross || line["covered"] != float64(tc.covered) || trial["calendar"].(planBody)["denominator"] != float64(tc.denominator) || line["mapping"].(planBody)["factor"] != float64(tc.factor) || line["revision"] != a["revision"] || line["adoptionId"] != adopted {
				t.Fatal(trial)
			}
			x.restart()
			restore := x.b.call("GET", payrollAPI+"/trial-receipts/"+trialKey, nil, "", 200)
			if restore["id"] != trial["id"] || x.run(period, trialKey)["id"] != trial["id"] || source(x.recover())["adoptionId"] != adopted || x.f.scalar("SELECT count(*) FROM payroll.input") != 1 {
				t.Fatal("重启或重送改变记录")
			}
			receipt := "/api/v1/compensation/delivery-receipts/" + key
			if x.b.passiveReceipt326(receipt)["deliveryId"] != sent["deliveryId"] {
				t.Fatal("原件恢复失败")
			}
			path := payrollAPI + "/trials/" + trial["id"].(string)
			if tc.freq == "MONTH" {
				x.cancelBeforeReplay(trial["id"].(string), period, trialKey)
			}
			if x.b.call("POST", path+"/cancel", planBody{}, "", 200)["status"] != "CANCELLED" || x.b.call("GET", path, nil, "", 200)["gross"] != tc.gross {
				t.Fatal("取消丢失试算原件")
			}
			if after := x.ledger(trial["id"].(string)); !maps.Equal(ledgers, after) {
				for k, v := range after {
					if ledgers[k] != v {
						t.Errorf("试算或取消改写了业务账 %s", k)
					}
				}
				t.FailNow()
			}
			t.Logf("试算及取消前后 %d 张业务表及 Outbox 摘要一致", len(ledgers))
			if len(x.b.call("GET", payrollAPI+"/workbench", nil, "", 200)["terms"].([]any)) != 1 {
				t.Fatal("没有获权任职选项")
			}
			if tc.freq == "MONTH" {
				prior := line["mapping"].(planBody)["revision"]
				replacement := x.mapOn("2027-02-22", "BASIC", 1, prior.(string))
				segments := x.run(period, foundation.NewID())
				lines := segments["lines"].([]any)
				if segments["gross"] != tc.gross || len(lines) != 2 || lines[0].(planBody)["covered"] != float64(5) || lines[1].(planBody)["covered"] != float64(5) || lines[1].(planBody)["mapping"].(planBody)["revision"] != replacement["revision"] {
					t.Fatal("按日映射未在期中边界分段", segments)
				}
			} else if tc.freq == "YEAR" {
				checkAnnualAbsence321(t, x, period)
				checkExcludedAnnualSalary321(t, x)
			}
			reader := x.f.login("reader", x.f.readPassword)
			reader.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 403)
			reader.call("POST", path+"/cancel", planBody{}, "", 403)
			x.f.exec("UPDATE access.subject_grant SET read_fields=ARRAY[]::text[] WHERE principal_id=$1 AND action='payroll.read'", x.b.subject)
			if x.b.call("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "", 200)["read"] != false {
				t.Fatal("撤权后工作台权限仍可读")
			}
			for _, q := range []string{x.term, path, payrollAPI + "/trial-receipts/" + trialKey} {
				if v := x.b.call("GET", q, nil, "", 403); v["gross"] != nil || v["lines"] != nil {
					t.Fatal("受限金额")
				}
			}
			x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='read'", x.b.subject, x.id)
			x.b.call("GET", receipt, nil, "", 404)
			t.Logf("原报价 %s %s，%d/%d，期数 %d，毛薪 %s；缺项、重启、原号、取消、只读与撤权通过", tc.amount, tc.freq, tc.covered, tc.denominator, tc.factor, tc.gross)
		})
	}
}
func checkAnnualAbsence321(t *testing.T, x *payrollCase, period string) {
	t.Helper()
	desk := func() planBody {
		return x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	}
	original := x.run(period, foundation.NewID())
	if original["gross"] != "5555.56" || original["absenceRevision"] != nil || desk()["combinedGross"] != "5555.56" {
		t.Fatal("年薪 100000 分 12 期，四月原计 20/30", original["gross"])
	}
	path := payrollAPI + "/trials/" + original["id"].(string)
	absence := x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month=2027-04", planBody{"days": 1, "dates": []string{"2027-04-20"}}, foundation.NewID(), 200)
	changed := x.b.call("GET", path, nil, "", 200)
	row := desk()
	t.Log("初次确认缺勤影响年薪，原试算、原额、缺勤、原号状态、工作台合计", original["id"], changed["gross"], absence["revision"], changed["status"], row["combinedGross"])
	if changed["status"] != "STALE" || row["latest"].(planBody)["status"] != "STALE" || row["combinedGross"] != nil || row["canRun"] != true {
		t.Error("此前未确认的无薪缺勤影响年薪原件和当期合计")
	}
	newTrial := x.run(period, foundation.NewID())
	replay := x.b.call("GET", path+"/replay", nil, "", 200)
	if newTrial["gross"] != "5277.78" || newTrial["absenceRevision"] != absence["revision"] || desk()["combinedGross"] != "5277.78" ||
		replay["gross"] != "5555.56" || replay["absenceRevision"] != nil || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", absence["revision"]) != 1 {
		t.Fatal("缺勤后应计 19/30，重演按 20/30，确切缺勤只采用一次", newTrial["gross"], replay["gross"])
	}
	t.Log("年薪重算、重演", newTrial["id"], newTrial["gross"], replay["gross"])
}

func TestPayrollFullPeriodAwardOriginals319(t *testing.T) {
	// Baseline before the service handoff. The plan has no service condition.
	x := newPayrollCase(t, "MONTH")
	x.mapping(1, "")
	february := x.period("2027-02", "WEEKDAYS")
	march := x.period("2027-03", "WEEKDAYS")
	run := func(action, day, amount, period string, days int) planBody {
		t.Helper()
		award := x.award(action, day, amount, nil)
		event := x.source(award)
		claim := planBody{"deliveryId": event["deliveryId"], "version": event["version"]}
		x.b.call("POST", x.term+"/receive", claim, "", 200)
		adoption := x.source(award)["adoptionId"]
		x.b.call("POST", x.term+"/receive", claim, "", 200)
		if adoption == nil || x.source(award)["adoptionId"] != adoption {
			t.Fatal("重复接收未返回原采用")
		}
		trial := x.run(period, foundation.NewID())
		lines := trial["lines"].([]any)
		if len(lines) != 1 || trial["gross"] != amount || trial["calendar"].(planBody)["denominator"] != float64(days) {
			t.Fatalf("完整期预期 %s 元、%d 天，实际 %+v", amount, days, trial)
		}
		line := lines[0].(planBody)
		if line["covered"] != float64(days) || line["awardId"] != award["awardId"] || line["revision"] != award["revision"] ||
			line["deliveryId"] != event["deliveryId"] || line["adoptionId"] != adoption {
			t.Fatal("工资原行未采用对应的个人核定及下发", line)
		}
		original := x.b.call("GET", "/api/v1/compensation/awards/"+line["awardId"].(string)+"/revisions/"+line["revision"].(string), nil, "", 200)
		if original["assignmentId"] != x.id || original["amount"] != amount {
			t.Fatal("核定原件与当期工资行不符", original)
		}
		var stored int
		must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT count(*) FROM payroll.trial_earning_line
 WHERE instance_id=$1 AND trial_id=$2 AND position1=1 AND award_id=$3 AND revision=$4 AND delivery_id=$5 AND adoption_id=$6`,
			x.f.instance, trial["id"], award["awardId"], award["revision"], event["deliveryId"], adoption).Scan(&stored))
		if stored != 1 {
			t.Fatal("未按试算号和原行号读到同一份工资采用")
		}
		t.Logf("%s 元 %d/%d 天，核定 %s，修订 %s，下发 %s，采用 %s，工资原行 %s/1", amount, days, days,
			award["awardId"], award["revision"], event["deliveryId"], adoption, trial["id"])
		return trial
	}
	first := run("FIRST", "2027-02-01", "5000.00", february, 20)
	next := run("ADJUST", "2027-03-01", "5500.00", march, 23)
	x.restart()
	original := x.b.call("GET", payrollAPI+"/trials/"+first["id"].(string), nil, "", 200)
	if original["gross"] != "5000.00" || !reflect.DeepEqual(original["lines"], first["lines"]) ||
		x.f.scalar("SELECT count(*) FROM payroll.adoption") != 2 {
		t.Fatal("另行核给及重启后旧工资原行或采用发生变化")
	}
	reader := x.f.login("reader", x.f.readPassword)
	reader.call("GET", x.pay, nil, "", 404)
	for _, trial := range []planBody{first, next} {
		line := trial["lines"].([]any)[0].(planBody)
		reader.call("GET", "/api/v1/compensation/awards/"+line["awardId"].(string)+"/revisions/"+line["revision"].(string), nil, "", 404)
		status, data, err := reader.response("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "")
		must(t, err)
		if status != 403 && status != 404 || data["gross"] != nil || data["lines"] != nil {
			t.Fatalf("无个人金额权限仍可读工资原件，HTTP %d", status)
		}
	}
}

func TestPayrollTrialOrderedCorrections(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	original := x.award("FIRST", "2027-01-01", "10000", nil)
	first := x.source(original)
	x.mapping(1, "")
	x.recover()
	april := x.award("ADJUST", "2027-04-01", "12000", nil)
	feb := x.award("ADJUST", "2027-02-01", "11000", nil)
	src := func(a planBody) planBody {
		v := x.source(a)
		return planBody{"version": v["version"], "deliveryId": v["deliveryId"]}
	}
	receive := func(a planBody) planBody { return x.b.call("POST", x.term+"/receive", src(a), "", 200) }
	state := receive(feb)
	if state["received"] != float64(3) || state["adopted"] != float64(1) || !strings.Contains(state["sources"].([]any)[0].(planBody)["issue"].(string), "第 2 版") {
		t.Fatal(state)
	}
	if receive(april)["adopted"] != float64(3) {
		t.Fatal("缺口未推进")
	}
	// An identical event races through two separately authenticated DB-backed HTTP requests.

	claim := planBody{"version": 1, "deliveryId": first["deliveryId"]}
	other := x.f.login("admin", x.f.password)
	blocker, err := x.f.admin.Begin(x.f.ctx)
	must(t, err)
	defer blocker.Rollback(x.f.ctx)
	_, err = blocker.Exec(x.f.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+x.f.instance+"/"+x.id)
	must(t, err)
	start := make(chan struct{})
	done := make(chan int, 2)
	for _, actor := range []*browser{x.b, other} {
		go func() { <-start; status, _, _ := actor.response("POST", x.term+"/receive", claim, ""); done <- status }()
	}
	close(start)
	deadline := time.Now().Add(8 * time.Second)
	for x.f.scalar("SELECT count(DISTINCT pid) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") < 2 {
		if time.Now().After(deadline) {
			t.Fatal("未观察到两个同时等待的 PostgreSQL 会话")
		}
		time.Sleep(20 * time.Millisecond)
	}
	must(t, blocker.Commit(x.f.ctx))
	if <-done != 200 || <-done != 200 || x.f.scalar("SELECT count(*) FROM payroll.adoption") != 3 {
		t.Fatal("并发重送重复采用")
	}
	x.b.call("POST", x.term+"/receive", planBody{"version": 2, "deliveryId": first["deliveryId"]}, "", 409)

	if x.f.scalar("SELECT count(*) FROM payroll.delivery_conflict") != 1 {
		t.Fatal("缺少冲突依据")
	}
	periods := map[string]string{}
	trials := map[string]string{}
	for _, month := range []string{"2027-02", "2027-03", "2027-04"} {
		periods[month] = x.period(month, "CALENDAR")
		r := x.run(periods[month], foundation.NewID())
		trials[month] = r["id"].(string)
		want := "11000.00"
		if month == "2027-04" {
			want = "12000.00"
		}
		if r["gross"] != want {
			t.Fatal(r)
		}
	}
	withdraw := x.award("WITHDRAW", "2027-02-01", "", feb)
	if receive(withdraw)["adopted"] != float64(4) {
		t.Fatal("撤去处理失败")
	}
	for month, period := range periods {
		r := x.run(period, foundation.NewID())
		want, status := "10000.00", "STALE"
		if month == "2027-04" {
			want, status = "12000.00", "READY"
		}
		if r["gross"] != want || x.b.call("GET", payrollAPI+"/trials/"+trials[month], nil, "", 200)["status"] != status {
			t.Fatal(month, r)
		}
	}
	correction := x.award("CORRECT", "2027-04-01", "12500", april)
	receive(correction)
	if x.run(periods["2027-04"], foundation.NewID())["gross"] != "12500.00" {
		t.Fatal("更正未生效")
	}
	// A separately received copy carries the same identity and a different amount.
	// Use a pending Inbox row to model the transport discrepancy with the real M09 source.
	fork := x.award("ADJUST", "2027-06-01", "13000", nil)
	forkRef := src(fork)
	x.f.exec(`WITH source AS (
            SELECT instance_id,assignment_id,version,delivery_id,jsonb_set(compensation.award_delivery_event(d),'{original,amount}','"13001.00"'::jsonb) AS content
            FROM compensation.award_delivery d WHERE instance_id=$1 AND delivery_id=$2
        ), head AS (
            INSERT INTO payroll.inbox(instance_id,source_id,version,delivery_id)
            SELECT instance_id,assignment_id,version,delivery_id FROM source RETURNING instance_id,delivery_id
        ) SELECT payroll.received_delivery_store(s.instance_id,s.delivery_id,s.content)
        FROM source s JOIN head USING(instance_id,delivery_id)`, x.f.instance, forkRef["deliveryId"])
	x.b.call("POST", x.term+"/receive", forkRef, "", 409)
	if x.f.scalar("SELECT adopted FROM payroll.progress") != 5 || x.f.scalar("SELECT count(*) FROM payroll.delivery_conflict") != 2 {
		t.Fatal("同身份异额的输入未被隔离")
	}
	t.Log("1→3→2 补齐、双会话重送、冲突拒绝、二三月恢复 10000、四月独立 12000 和同笔更正通过")
}

func TestPayrollFromSavedAward(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	a := x.award("FIRST", "2027-02-15", "5000", nil)
	// Model the pre-integration ledger in this disposable database.
	x.f.exec("TRUNCATE compensation.award_delivery CASCADE")
	x.restart()
	period := x.period("2027-02", "WEEKDAYS")
	earlier := x.period("2027-01", "WEEKDAYS")
	desk := payrollAPI + "/workbench?period=" + period
	if list := x.b.call("GET", payrollAPI+"/workbench?period="+earlier, nil, "", 200); list["total"] != float64(0) {
		t.Fatal("本期不应包含下月才生效的核定", list)
	}
	readRow := func(path string) planBody {
		t.Helper()
		list := x.b.call("GET", path, nil, "", 200)
		if list["total"] != float64(1) {
			t.Fatal("工资期名单条数错误", list)
		}
		return list["terms"].([]any)[0].(planBody)
	}
	row := readRow(desk + "&page=2")
	if row["assignmentId"] != x.id || row["recordNumber"] != float64(0) || row["primary"] != true || row["canRun"] != false || row["latest"] != nil || row["sources"] != nil || !strings.Contains(row["issue"].(string), "映射") {
		t.Fatal("缺映射任职须可见且按行补正", row)
	}
	if list := x.b.call("GET", desk+"&primary=secondary", nil, "", 200); list["total"] != float64(0) {
		t.Fatal("主岗误入兼岗结果")
	}
	x.b.call("GET", desk+"&pageSize=3", nil, "", 422)
	detail := readRow(desk + "&assignment=" + x.id)
	if src := detail["sources"].([]any)[0].(planBody); src["from"] != "2027-02-15" || src["until"] != "2027-03-01" || src["revision"] != a["revision"] {
		t.Fatal("本期来源边界错误", src)
	}
	problem := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	if !strings.Contains(problem["message"].(string), "映射") {
		t.Fatal(problem)
	}
	x.mapping(1, "")
	if readRow(desk)["canRun"] != true {
		t.Fatal("补齐映射后应可直接执行试算")
	}
	request := foundation.NewID()
	result := x.run(period, request)
	if result["gross"] != "2500.00" || result["lines"].([]any)[0].(planBody)["revision"] != a["revision"] {
		t.Fatal(result)
	}
	row = readRow(desk + "&assignment=" + x.id)
	latest := row["latest"].(planBody)
	if latest["id"] != result["id"] || latest["gross"] != "2500.00" || latest["status"] != "READY" || len(row["trials"].([]any)) != 1 {
		t.Fatal("试算列表与原件不一致", row)
	}
	if _, e := time.Parse(time.RFC3339Nano, latest["recordedAt"].(string)); e != nil {
		t.Fatal(e)
	}
	x.restart()
	if x.f.scalar("SELECT count(*) FROM compensation.award_delivery") != 1 || x.f.scalar("SELECT count(*) FROM compensation.delivery_receipt") != 0 || x.f.scalar("SELECT count(*) FROM payroll.input") != 1 {
		t.Fatal("重复输入或额外回执")
	}
	access := payrollAPI + "/access?assignmentId=" + x.id
	lastSeen := func() time.Time {
		var seen time.Time
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT max(last_seen_at) FROM access.session WHERE instance_id=$1 AND principal_id=$2", x.f.instance, x.b.subject).Scan(&seen))
		return seen
	}
	before := lastSeen()
	readRow(desk + "&passive=true")
	rights := x.b.call("GET", access, nil, "", 200)
	if rights["read"] != true || rights["history"] != true || !before.Equal(lastSeen()) {
		t.Fatal("页面权限检查不应延长会话", rights)
	}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='history'", x.b.subject, x.id)
	row = readRow(desk + "&assignment=" + x.id)
	if row["history"] != false || row["trials"] != nil || row["latest"] != nil {
		t.Fatal("撤去历史权后披露旧试算", row)
	}
	writes := trialRows321(x)
	ref := payrollAPI + "/trials/" + result["id"].(string)
	for _, active := range []planBody{readRow(desk), row} {
		if active["history"] != false || active["trials"] != nil || active["latest"] != nil || active["combinedGross"] != "2500.00" || active["canRun"] != true {
			t.Fatal("当期金额和试算权不依赖历史导航", active)
		}
	}
	receipt := payrollAPI + "/trial-receipts/" + request
	awardRef := "/api/v1/compensation/awards/" + a["awardId"].(string) + "/revisions/" + a["revision"].(string)
	x.b.call("GET", awardRef, nil, "", 404)
	for _, path := range []string{ref, ref + "/replay", receipt} {
		if active := x.b.call("GET", path, nil, "", 200); active["gross"] != "2500.00" || active["id"] != result["id"] || active["eligibility"] != nil {
			t.Fatal("仅撤历史后可按现权读当期工资", active)
		}
	}
	rights = x.b.call("GET", access, nil, "", 200)
	if rights["read"] != true || rights["history"] == true {
		t.Fatal("撤去历史读取权后仍可查看历史", rights)
	}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='read'", x.b.subject, x.id)
	if x.b.call("GET", access, nil, "", 200)["read"] != false {
		t.Fatal("失去本任职工资权限后仍可读")
	}
	x.b.call("GET", desk+"&assignment="+x.id, nil, "", 404)
	x.b.call("GET", ref, nil, "", 404)
	x.b.call("GET", receipt, nil, "", 404)
	if hidden := x.b.call("GET", desk, nil, "", 200); hidden["total"] != float64(0) {
		t.Fatal("失去任职读权后列表总数仍含原岗", hidden)
	}
	restore := func(action string) {
		t.Helper()
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,$4)", x.f.instance, x.b.subject, x.id, action)
	}
	restore("read")
	x.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'amount') WHERE principal_id=$1 AND action='payroll.read'", x.b.subject)
	for _, path := range []string{desk, desk + "&assignment=" + x.id, ref, receipt} {
		x.b.call("GET", path, nil, "", 403)
	}
	x.f.exec("UPDATE access.subject_grant SET read_fields=array_append(read_fields,'amount') WHERE principal_id=$1 AND action='payroll.read'", x.b.subject)
	if back := readRow(desk); back["combinedGross"] != "2500.00" || back["latest"] != nil {
		t.Fatal("恢复金额权不同时恢复历史", back)
	}
	restore("history")
	x.b.call("GET", awardRef, nil, "", 200)
	if again := readRow(desk + "&assignment=" + x.id); again["latest"].(planBody)["id"] != result["id"] || len(again["trials"].([]any)) != 1 || trialRows321(x) != writes {
		t.Fatal("重新获权后须返回原工资且读取零增", again)
	}
	corrected := x.award("CORRECT", "2027-02-15", "5200", a)
	after := trialRows321(x)
	for _, path := range []string{ref, receipt} {
		if stale := x.b.call("GET", path, nil, "", 200); stale["gross"] != "2500.00" || stale["status"] != "STALE" {
			t.Fatal("更正后历史应可核原额和状态", stale["id"])
		}
	}
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='history'", x.b.subject, x.id)
	for _, path := range []string{ref, receipt, awardRef} {
		x.b.call("GET", path, nil, "", 404)
	}
	changed := readRow(desk + "&assignment=" + x.id)
	sources := changed["sources"].([]any)
	if changed["latest"] != nil || changed["trials"] != nil || changed["combinedGross"] != nil || len(sources) != 1 || sources[0].(planBody)["revision"] != corrected["revision"] || trialRows321(x) != after {
		t.Fatal("只保留更正后的当前输入，不得汇总旧工资", changed)
	}
	t.Log("历史读、当期读分别撤回并恢复，任职、期、工资、金额、请求、两次核定、查询前后", x.id, period, result["id"], result["gross"], request, a["revision"], corrected["revision"], writes, after)
}

// Hold only the original row. The real cancel takes the assignment lock,
// then waits to update the row. The replay must wait behind the cancel.
func (x *payrollCase) cancelBeforeReplay(id, period, key string) {
	t, db := x.t, x.f
	t.Helper()
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	_, e = tx.Exec(db.ctx, "SELECT id FROM payroll.trial WHERE instance_id=$1 AND id=$2 FOR UPDATE", db.instance, id)
	must(t, e)
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	cred := foundation.Credentials{Token: x.b.client.Jar.Cookies(origin)[0].Value, CSRF: x.b.csrf, Write: true}
	store := db.runtime.Payroll.(*paydb.Store)
	type reply struct {
		trial pay.Trial
		err   error
	}
	cancel, replay := make(chan reply, 1), make(chan reply, 1)
	go func() { v, err := store.ReadTrial(db.ctx, cred, id, pay.CancelTrial); cancel <- reply{v, err} }()
	blocker := tx.Conn().PgConn().PID()
	waitForBlockedTransaction(t, db, blocker)
	var owner uint32
	must(t, db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", blocker).Scan(&owner))
	go func() { v, err := store.Run(db.ctx, cred, x.id, period, key); replay <- reply{v, err} }()
	waitForBlockedTransaction(t, db, owner)
	if db.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND wait_event='advisory'", owner) != 1 {
		t.Fatal("replay did not wait for assignment lock")
	}
	must(t, tx.Rollback(db.ctx))
	for _, result := range []reply{<-cancel, <-replay} {
		must(t, result.err)
		if result.trial.ID != id || result.trial.Status != "CANCELLED" {
			t.Fatal("cancel or replay", result.trial.ID, result.trial.Status)
		}
	}
	t.Log("cancel before replay", id, key)
}
