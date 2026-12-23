//go:build integration

package bootstrap_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	benefitdomain "chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// This case exercises the M10 transactions, installed schema and HTTP routes
// independently of the separate X03 provider candidate.
func TestPayrollCalculationPrograms129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("PG-129", "WEEKDAYS", 10)
	x.membership(x.group, "2026-11-01", "首次任用通知", "")
	cal := x.memberCalendar(x.group, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	store, ok := x.f.runtime.Payroll.(*payrollpg.Store)
	if !ok {
		t.Fatal("the payroll API must use the PostgreSQL store")
	}
	store.CalculationPolicy = func(_ context.Context, guard a.Guard, _, _, _ string, fact payrollpg.CalculationPolicyFact, _ *payrollpg.CalculationPolicyFact, _ []string) (a.Decision, error) {
		definition := fact.Program.Definition
		if fact.Definition != nil {
			definition = fact.Definition.ID
		}
		return a.Decision{Allowed: guard.Principal().ID == x.b.subject && definition == x.group["definitionId"]}, nil
	}
	store.InputPolicy = payrollpg.InputPolicy{
		Candidate: func(_ context.Context, guard a.Guard, _, _ string, fact payrollpg.InputPolicyFact) (a.Decision, error) {
			allowed := guard.Principal().ID == x.b.subject && fact.Input.Target.Assignment == x.id && len(fact.Scope) > 0
			return a.Decision{Allowed: allowed, ReadFields: []string{"inputTarget"}}, nil
		},
		Entry: func(_ context.Context, guard a.Guard, _, _, _ string) (a.Decision, error) {
			return a.Decision{Allowed: guard.Principal().ID == x.b.subject}, nil
		},
		Decide: func(_ context.Context, guard a.Guard, _, _, _ string, next payrollpg.InputPolicyFact, _ *payrollpg.InputPolicyFact, _ []string) (a.Decision, error) {
			allowed := guard.Principal().ID == x.b.subject && next.Input.Target.Assignment == x.id && len(next.Scope) > 0
			return a.Decision{Allowed: allowed, ReadFields: []string{"inputTarget", "inputOperation", "inputAmount", "inputRate", "inputUnit", "quantity"}}, nil
		},
	}
	base, dependent := foundation.NewID(), foundation.NewID()
	rule := planBody{
		"action": "create", "definitionId": x.group["definitionId"], "from": "2027-04-01",
		"elements": []planBody{
			{"id": base, "code": "FIXED-129", "name": "具名固定收入", "method": "FIXED", "proration": "NONE", "amount": "100"},
			{"id": dependent, "code": "RATIO-129", "name": "前序比例收入", "method": "PERCENTAGE", "proration": "NONE", "percent": "10",
				"bases": []planBody{{"elementId": base, "scope": "FULL_PERIOD"}}},
		},
		"roundingRules": []planBody{},
	}
	program := x.b.call("POST", payrollAPI+"/rules", rule, foundation.NewID(), 200)
	x.b.call("GET", payrollAPI+"/rules/"+program["id"].(string)+"/revisions/"+program["revision"].(string), nil, "", 200)
	assertTrial := func(wantGross, wantRule string) planBody {
		t.Helper()
		trial := x.run(period, foundation.NewID())
		if trial["gross"] != wantGross {
			t.Fatalf("gross %v, want %s", trial["gross"], wantGross)
		}
		for _, entry := range trial["lines"].([]any) {
			line := entry.(planBody)
			if line["resultItem"] == "RATIO-129" {
				if line["displayAmount"] != wantRule || line["originalLine"] == nil {
					t.Fatalf("wrong dependent original: %v", line)
				}
				return trial
			}
		}
		t.Fatal("missing the configured dependent earning")
		return nil
	}
	assertTrial("8110.00", "10.00")
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": base, "businessAt": "2027-04-20"}
	const inputs = payrollAPI + "/inputs"
	data := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": "30"}}
	added := x.b.call("POST", inputs, data, foundation.NewID(), 200)
	repeated := x.b.call("POST", inputs, data, foundation.NewID(), 200)
	if added["id"] != repeated["id"] || added["revision"] != repeated["revision"] {
		t.Fatal("a new request key replaced the original hand entry")
	}
	original := assertTrial("8143.00", "13.00")
	x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "value": planBody{"amount": "200"}}, foundation.NewID(), 200)
	updated := assertTrial("8253.00", "23.00")
	x.b.call("POST", inputs+"/"+added["id"].(string)+"/withdrawals", planBody{"expectedRevision": added["revision"]}, foundation.NewID(), 200)
	assertTrial("8220.00", "20.00")
	old := x.b.call("GET", payrollAPI+"/trials/"+original["id"].(string)+"/replay", nil, "", 200)
	if old["gross"] != "8143.00" {
		t.Fatal("replay must use the original rules and amount", old["gross"])
	}
	comp := x.b.call("GET", payrollAPI+"/trials/"+updated["id"].(string)+"/comparison?previousTrialId="+original["id"].(string), nil, "", 200)
	if comp["difference"] != "110.00" {
		t.Fatal("both authorized originals should have their exact gross difference", comp)
	}
	zero := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ZERO"}, foundation.NewID(), 200)
	withZero := assertTrial("8220.00", "20.00")
	if !slices.ContainsFunc(withZero["lines"].([]any), func(raw any) bool {
		line := raw.(planBody)
		return line["resultItem"] == "FIXED-129" && line["displayAmount"] == "0.00"
	}) {
		t.Fatal("显式算零应保留独立原行", zero)
	}
	stop := x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "STOP"}, foundation.NewID(), 200)
	// A stopped item has no original. A full-period dependency needs
	// that original, while a covered basis can total the empty segment.
	missingBasis := func() {
		t.Helper()
		before := costRows321(x)
		v := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
		if v["message"] != "待核实际工资基准，缺少前序项目原件" || before != costRows321(x) {
			t.Fatal("缺全期原件须明确待核且不新增", v, before, costRows321(x))
		}
	}
	changeBasis := func(scope string) {
		t.Helper()
		rule["action"], rule["id"] = "correct", program["id"]
		rule["expectedRevision"], rule["sourceRevision"] = program["revision"], program["revision"]
		rule["elements"].([]planBody)[1]["bases"] = []planBody{{"elementId": base, "scope": scope}}
		program = x.b.call("POST", payrollAPI+"/rules", rule, foundation.NewID(), 200)
	}
	missingBasis()
	changeBasis("COVERED")
	stopped := assertTrial("8000.00", "0.00")
	if slices.ContainsFunc(stopped["lines"].([]any), func(raw any) bool { return raw.(planBody)["resultItem"] == "FIXED-129" }) {
		t.Fatal("停止处理后项目应无行", stopped)
	}
	stopReplay := x.b.call("GET", payrollAPI+"/trials/"+stopped["id"].(string)+"/replay", nil, "", 200)
	if !slices.ContainsFunc(stopReplay["calculationDecisions"].([]any), func(raw any) bool {
		reason := raw.(planBody)
		return reason["outcome"] == "STOPPED" && reason["inputRevision"] == stop["revision"]
	}) {
		t.Fatal("停止导致无行仍应凭实际原号查回判断", stopReplay)
	}
	x.b.call("POST", inputs+"/"+stop["id"].(string)+"/withdrawals", planBody{"expectedRevision": stop["revision"]}, foundation.NewID(), 200)
	assertTrial("8220.00", "20.00")
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": x.group["id"], "month": "2027-04", "payDate": "", "expectedVersion": cal["revision"], "excludedElements": []string{base}}, foundation.NewID(), 200)
	changeBasis("FULL_PERIOD")
	missingBasis()
	changeBasis("COVERED")
	excluded := assertTrial("8000.00", "0.00")
	if !slices.ContainsFunc(excluded["calculationDecisions"].([]any), func(raw any) bool {
		reason := raw.(planBody)
		return reason["outcome"] == "CALENDAR_EXCLUDED" && reason["elementId"] == base
	}) {
		t.Fatal("日历排除应优先控制常规与手工项目并留原依据", excluded)
	}
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "delete", "id": program["id"], "expectedRevision": program["revision"],
		"definitionId": x.group["definitionId"], "from": "2027-04-01", "sourceRevision": program["revision"]}, foundation.NewID(), 409)
	t.Logf("固定规则 %v，附加原件 %v，撤行前试算 %v，覆盖后试算 %v，旧稿重演 %v，两版差 %v", program["revision"], added["revision"], original["id"], updated["id"], old["id"], comp["difference"])
}

func TestPayrollAdoptedAndStableRules129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 采用实际金额及稳定取整")
	const day, middle, month = "2027-04-01", "2027-04-16", "2027-04"
	award := x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	_, allowance := newAllowance226(x, "ACTUAL-129", "实际个人定额津贴", "1000", "MONTH", "ASSIGNMENT", "MEAL", day)
	period := x.period(month, "WEEKDAYS")
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	base, extra, percent, rounding, fractional, other := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	flat := planBody{"id": fractional, "code": "ROUND-129", "name": "同一金额取整", "method": "FIXED", "proration": "CALENDAR", "amount": "2.47", "roundingId": rounding}
	newElements := func(otherAmount string, onlyApril bool) []planBody {
		rounded := maps.Clone(flat)
		if onlyApril {
			rounded["months"] = []int{4}
		}
		return []planBody{
			{"id": base, "code": "BASIC", "name": "已核基本工资", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component},
			{"id": extra, "code": "ACTUAL-129", "name": "已采用个人定额津贴", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": allowance["componentId"]},
			{"id": percent, "code": "RATIO-ACTUAL-129", "name": "实际工资比例", "method": "PERCENTAGE", "proration": "NONE", "percent": "10",
				"bases": []planBody{{"elementId": base, "scope": "FULL_PERIOD"}, {"elementId": extra, "scope": "FULL_PERIOD"}}},
			rounded,
			{"id": other, "code": "UNRELATED-129", "name": "另一项独立定额", "method": "FIXED", "proration": "CALENDAR", "amount": otherAmount},
		}
	}
	change := func(prior planBody, from string, elements []planBody, status int) planBody {
		t.Helper()
		cmd := planBody{"action": "create", "definitionId": x.group["definitionId"], "from": from, "elements": elements,
			"roundingRules": []planBody{{"id": rounding, "name": "到分取整", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 2}}}
		if prior != nil {
			cmd["id"], cmd["expectedRevision"], cmd["action"] = prior["id"], prior["revision"], "insert"
			if prior["from"] == from {
				cmd["action"], cmd["sourceRevision"] = "correct", prior["revision"]
			}
		}
		return x.b.call("POST", payrollAPI+"/rules", cmd, foundation.NewID(), status)
	}
	lines := func(trial planBody, code string) []string {
		out := []string{}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if line["resultItem"] == code {
				out = append(out, line["displayAmount"].(string))
			}
		}
		return out
	}
	plain := x.run(period, foundation.NewID())
	initial := change(nil, day, newElements("1", false), 200)
	first := x.run(period, foundation.NewID())
	if first["gross"] != "9903.47" || !slices.Equal(lines(first, "BASIC"), []string{"8000.00"}) ||
		!slices.Equal(lines(first, "ACTUAL-129"), []string{"1000.00"}) || !slices.Equal(lines(first, "RATIO-ACTUAL-129"), []string{"900.00"}) {
		t.Fatal("8,000 和实际津贴 1,000 都须各采用一次，才可产生 900 元", first)
	}
	compare := x.b.call("GET", payrollAPI+"/trials/"+first["id"].(string)+"/comparison?previousTrialId="+plain["id"].(string), nil, "", 200)
	adoptions := map[string]bool{}
	for _, raw := range plain["lines"].([]any) {
		adoptions[raw.(planBody)["adoptionId"].(string)] = true
	}
	if len(adoptions) != 2 || adoptions[""] {
		t.Fatal("应有两份独立工资原采用", adoptions)
	}
	for _, raw := range compare["rows"].([]any) {
		row := raw.(planBody)
		left, ok := row["before"].(planBody)
		if !ok {
			continue
		}
		right, _ := row["current"].(planBody)
		id, _ := left["adoptionId"].(string)
		if !adoptions[id] || row["change"] != "PAIRED" || right["adoptionId"] != id || row["difference"] != "0.00" ||
			left["trialId"] != plain["id"] || right["trialId"] != first["id"] || left["displayAmount"] != right["displayAmount"] {
			t.Fatal("原额接管应按同一核定或津贴原件对应，不得误报增撤", row)
		}
		delete(adoptions, id)
	}
	if len(adoptions) != 0 {
		t.Fatal("未核到原采用", adoptions)
	}
	t.Logf("采用原额前后工资 %v / %v，基本工资与津贴各自差额 0.00", plain["id"], first["id"])
	second := change(initial, middle, newElements("2", false), 200)
	stable := x.run(period, foundation.NewID())
	splitComparison := x.b.call("GET", payrollAPI+"/trials/"+stable["id"].(string)+"/comparison?previousTrialId="+first["id"].(string), nil, "", 200)
	var unmatched int
	for _, raw := range splitComparison["rows"].([]any) {
		row := raw.(planBody)
		for _, side := range []string{"before", "current"} {
			line, _ := row[side].(planBody)
			if line["adoptionId"] == nil {
				continue
			}
			if row["change"] != "UNMATCHED" || row["difference"] != nil {
				t.Fatal("原采用未变，仅切分期间不应报增撤或猜配", row)
			}
			unmatched++
		}
	}
	if unmatched != 6 {
		t.Fatal("按原号保留两行原采用和切分后的四行", unmatched)
	}
	if got := lines(stable, "ROUND-129"); !slices.Equal(got, []string{"1.24", "1.23"}) {
		t.Fatal("无关改版切段仍只对同一实例取整一次", got)
	}
	third := change(second, middle, newElements("2", true), 200)
	independent := x.run(period, foundation.NewID())
	if got := lines(independent, "ROUND-129"); !slices.Equal(got, []string{"1.24", "1.24"}) {
		t.Fatal("真实生成条件改版应单独对两个半期取整", got)
	}
	x.award("CORRECT", day, "9000", award)
	corrected := x.run(period, foundation.NewID())
	if got := lines(corrected, "RATIO-ACTUAL-129"); !slices.Equal(got, []string{"500.00", "500.00"}) {
		t.Fatal("更正实际基本工资后，应按 10,000 元求金额", got)
	}
	for _, original := range []planBody{first, stable, independent, corrected} {
		replay := x.b.call("GET", payrollAPI+"/trials/"+original["id"].(string)+"/replay", nil, "", 200)
		if replay["gross"] != original["gross"] || !slices.Equal(lines(replay, "ROUND-129"), lines(original, "ROUND-129")) {
			t.Fatal("核定或规则后继不应改变旧原号", replay["gross"], original["gross"])
		}
	}
	const june, juneStart = "2027-06", "2027-06-01"
	calendar := x.memberCalendar(x.group, june, "", "", "")
	x.award("ADJUST", juneStart, "8000", nil)
	x.award("ADJUST", "2027-06-16", "9000", nil)
	calendarValues := newElements("2", true)
	calendarValues[2]["proration"] = "CALENDAR"
	calendarValues[2]["bases"] = []planBody{{"elementId": base, "scope": "FULL_PERIOD"}}
	fourth := change(third, juneStart, calendarValues, 200)
	actualPrices := x.run(calendar["periodId"].(string), foundation.NewID())
	if got := lines(actualPrices, "RATIO-ACTUAL-129"); !slices.Equal(got, []string{"400.00", "450.00"}) {
		t.Fatal("两份定薪各覆盖半期，10% 应分别是 400 和 450", got)
	}
	nonComparable := []planBody{
		{"id": base, "code": "ATTENDANCE-129", "name": "实际确认数量", "method": "PER_UNIT", "proration": "NONE", "rate": "25.5", "unit": "DAY", "quantityKind": "attendance"},
		{"id": percent, "code": "CAP-129", "name": "不同分母上限", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "maximum": "850",
			"bases": []planBody{{"elementId": base, "scope": "COVERED"}}},
	}
	change(fourth, "2027-07-01", nonComparable, 422)
	throughOther := maps.Clone(nonComparable[1])
	throughOther["id"], throughOther["code"], throughOther["bases"] = other, "TRANSITIVE-CAP-129", []planBody{{"elementId": percent, "scope": "COVERED"}}
	delete(nonComparable[1], "maximum")
	change(fourth, "2027-07-01", append(nonComparable, throughOther), 422)
	const julyStart = "2027-07-01"
	calendar = x.memberCalendar(x.group, "2027-07", "", "", "")
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, x.group)
	capID, nextRatio := foundation.NewID(), foundation.NewID()
	julyElements := func(value string) []planBody {
		return []planBody{
			{"id": base, "code": "FIXED-129", "name": "普通规则 100", "method": "FIXED", "proration": "CALENDAR", "amount": "100"},
			{"id": percent, "code": "PERCENT-ONCE-129", "name": "全部真实基准比例", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10",
				"bases": []planBody{{"elementId": base, "scope": "FULL_PERIOD"}}},
			{"id": nextRatio, "code": "PERCENT-CHAIN-129", "name": "同一基础的后序比例", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10",
				"bases": []planBody{{"elementId": percent, "scope": "FULL_PERIOD"}}},
			flat,
			{"id": capID, "code": "PRECISION-CAP-129", "name": "完整期上限 2.40", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "100", "maximum": "2.40",
				"bases": []planBody{{"elementId": fractional, "scope": "COVERED"}}},
			{"id": other, "code": "UNRELATED-129", "name": "另一项独立定额", "method": "FIXED", "proration": "CALENDAR", "amount": value},
		}
	}
	july := change(fourth, julyStart, julyElements("2"), 200)
	x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": "30"},
		"target": planBody{"assignmentId": x.id, "periodId": calendar["periodId"], "calendarId": calendar["id"], "elementId": base, "businessAt": "2027-07-20"}}, foundation.NewID(), 200)
	whole := x.run(calendar["periodId"].(string), foundation.NewID())
	if !slices.Equal(lines(whole, "PERCENT-ONCE-129"), []string{"13.00"}) || !slices.Equal(lines(whole, "PRECISION-CAP-129"), []string{"2.40"}) ||
		!slices.Equal(lines(whole, "PERCENT-CHAIN-129"), []string{"1.30"}) {
		t.Fatal("完整期应有 13 元和 1.30 元逐层比例以及 2.40 元上限金额")
	}
	stopChain := func(from, until string) planBody {
		t.Helper()
		return x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": until,
			"target": planBody{"assignmentId": x.id, "periodId": calendar["periodId"], "calendarId": calendar["id"], "elementId": nextRatio, "businessAt": from}}, foundation.NewID(), 200)
	}
	stop := stopChain(julyStart, "2027-07-16")
	half := x.run(calendar["periodId"].(string), foundation.NewID())
	if got := lines(half, "PERCENT-CHAIN-129"); !slices.Equal(got, []string{"0.80"}) {
		t.Fatal("末级前半期停止，20 日仍应保留所归的 0.30 元", got)
	}
	change(july, "2027-07-16", julyElements("3"), 200)
	halfSplit := x.run(calendar["periodId"].(string), foundation.NewID())
	if got := lines(halfSplit, "PERCENT-CHAIN-129"); !slices.Equal(got, []string{"0.80"}) {
		t.Fatal("无关规则生效不应改变末级停止后的金额", got)
	}
	x.b.call("POST", payrollAPI+"/inputs/"+stop["id"].(string)+"/withdrawals", planBody{"expectedRevision": stop["revision"]}, foundation.NewID(), 200)
	split := x.run(calendar["periodId"].(string), foundation.NewID())
	if got := lines(split, "PERCENT-ONCE-129"); !slices.Equal(got, []string{"5.00", "8.00"}) {
		t.Fatal("切期后比例基准仍计独立附加一次", got)
	}
	if got := lines(split, "PRECISION-CAP-129"); !slices.Equal(got, []string{"1.20", "1.20"}) {
		t.Fatal("用原精度证明共同分母，再把 2.40 上限归入两半", got)
	}
	if got := lines(split, "PERCENT-CHAIN-129"); !slices.Equal(got, []string{"0.50", "0.80"}) {
		t.Fatal("独立附加在链式基数跨段后仍只累计一次", got)
	}
	stopChain("2027-07-22", "2027-07-23")
	singleDay := x.run(calendar["periodId"].(string), foundation.NewID())
	if got := lines(singleDay, "PERCENT-CHAIN-129"); !slices.Equal(got, []string{"0.50", "0.48", "0.27"}) {
		t.Fatal("末级仅停 22 日时，20 日的派生金额只应进入它所在的片段", got)
	}
	if replay := x.b.call("GET", payrollAPI+"/trials/"+half["id"].(string)+"/replay", nil, "", 200); !slices.Equal(lines(replay, "PERCENT-CHAIN-129"), []string{"0.80"}) {
		t.Fatal("后续停止不改变首版原号的 0.80 元")
	}
	t.Logf("真实基本核定 %v，旧／无关／实际规则更正原号 %v / %v / %v，基本工资更正后 %v，独立两份定薪半期 %v",
		award["revision"], first["id"], stable["id"], independent["id"], corrected["id"], actualPrices["id"])
	t.Logf("附加一次与真实原精度上限两版 %v / %v", whole["id"], split["id"])
	t.Logf("末级停止前半期切分前后及另停一天原号 %v / %v / %v", half["id"], halfSplit["id"], singleDay["id"])
}

func TestPayrollCoveredBasisKeepsInputDateAfterRounding129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 已折算基数与原输入日期")
	const start, middle = "2027-04-01", "2027-04-16"
	x.award("FIRST", start, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("129-COVERED", "CALENDAR", 10)
	x.membership(x.group, "2026-11-01", "正常发薪归属", "")
	calendar := x.memberCalendar(x.group, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)

	base, middleRatio, finalRatio, finalFull := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	roundedBase, rounded, finalRounded, finalFullRounded := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	steppedBase, stepped, continued, finalStepped := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	rounding, unrelated := foundation.NewID(), foundation.NewID()
	fixed := func(id, code, amount string) planBody {
		return planBody{"id": id, "code": code, "name": code, "method": "FIXED", "proration": "CALENDAR", "amount": amount}
	}
	ratio := func(id, code, proration, percent, source string) planBody {
		return planBody{"id": id, "code": code, "name": code, "method": "PERCENTAGE", "proration": proration, "percent": percent,
			"bases": []planBody{{"elementId": source, "scope": "COVERED"}}}
	}
	const finalRatioCode, finalRoundedCode, finalFullCode = "COVERED-C-129", "ROUNDED-C-129", "FULL-C-129"
	const finalFullRoundedCode, finalSteppedCode = "FULL-ROUNDED-C-129", "STEPPED-D-129"
	round := ratio(rounded, "ROUNDED-B-129", "CALENDAR", "10", roundedBase)
	round["roundingId"] = rounding
	step := ratio(stepped, "STEPPED-B-129", "CALENDAR", "100", steppedBase)
	step["roundingId"] = rounding
	full := ratio(finalFull, finalFullCode, "CALENDAR", "10", middleRatio)
	full["bases"] = []planBody{{"elementId": middleRatio, "scope": "FULL_PERIOD"}}
	fullRounded := ratio(finalFullRounded, finalFullRoundedCode, "CALENDAR", "100", rounded)
	fullRounded["bases"] = []planBody{{"elementId": rounded, "scope": "FULL_PERIOD"}}
	elements := []planBody{fixed(base, "COVERED-A-129", "100"),
		ratio(middleRatio, "COVERED-B-129", "NONE", "10", base), ratio(finalRatio, finalRatioCode, "CALENDAR", "10", middleRatio), full,
		fixed(roundedBase, "ROUNDED-A-129", "2"), round, ratio(finalRounded, finalRoundedCode, "CALENDAR", "100", rounded), fullRounded,
		fixed(steppedBase, "STEPPED-A-129", "1"), step, ratio(continued, "STEPPED-C-129", "CALENDAR", "100", stepped),
		ratio(finalStepped, finalSteppedCode, "CALENDAR", "100", continued),
		fixed(unrelated, "UNRELATED-129", "1")}
	program := planBody{"action": "create", "definitionId": x.group["definitionId"], "from": start, "elements": elements,
		"roundingRules": []planBody{{"id": rounding, "name": "覆盖后四舍五入到元", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 0}}}
	initial := x.b.call("POST", payrollAPI+"/rules", program, foundation.NewID(), 200)
	target := func(element, day string) planBody {
		return planBody{"assignmentId": x.id, "periodId": calendar["periodId"], "calendarId": calendar["id"], "elementId": element, "businessAt": day}
	}
	for element, amount := range map[string]string{base: "30", roundedBase: "5"} {
		x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": amount},
			"target": target(element, "2027-04-20")}, foundation.NewID(), 200)
	}
	for _, element := range []string{finalRatio, finalRounded, finalFull, finalFullRounded, finalStepped} {
		x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": middle,
			"target": target(element, start)}, foundation.NewID(), 200)
	}
	check := func(trial planBody) {
		t.Helper()
		amounts := map[string][]string{}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			code := line["resultItem"].(string)
			amounts[code] = append(amounts[code], line["displayAmount"].(string))
		}
		if !slices.Equal(amounts[finalRatioCode], []string{"0.80"}) || !slices.Equal(amounts[finalRoundedCode], []string{"1.00"}) ||
			!slices.Equal(amounts[finalFullCode], []string{"0.80"}) || !slices.Equal(amounts[finalFullRoundedCode], []string{"1.00"}) ||
			!slices.Equal(amounts[finalSteppedCode], []string{"0.00"}) {
			t.Fatal("后半月两类基准各取 8 元与整笔 1 元，前半月已入账的普通 1 元不跨段", amounts[finalRatioCode], amounts[finalRoundedCode],
				amounts[finalFullCode], amounts[finalFullRoundedCode], amounts[finalSteppedCode])
		}
	}
	before := x.run(calendar["periodId"].(string), foundation.NewID())
	check(before)
	program["action"], program["id"], program["expectedRevision"], program["from"] = "insert", initial["id"], initial["revision"], middle
	elements[len(elements)-1]["amount"] = "2"
	x.b.call("POST", payrollAPI+"/rules", program, foundation.NewID(), 200)
	after := x.run(calendar["periodId"].(string), foundation.NewID())
	check(after)
	check(x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string)+"/replay", nil, "", 200))
	t.Logf("已折算基数无关切分前后原号 %v / %v，两类引用的后半月金额均为 0.80 和 1.00，普通已入账原位保留为后半月零", before["id"], after["id"])
}

func TestPayrollConfiguredQuantityBasisKeepsConfirmedDay129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 前序真实出勤日")
	const day, middle, month = "2027-04-01", "2027-04-16", "2027-04"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("129-CONFIRMED", "CALENDAR", 10)
	x.membership(x.group, "2026-11-01", "实际发薪归属", "")
	calendar := x.memberCalendar(x.group, month, "", "", "")
	_, allowance := newAllowance226(x, "SOURCE-ZERO-129", "按日采用津贴", "25.50", "DAY", "ASSIGNMENT", "MEAL", day)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)
	rounded, rate, rounding, full, relay, last, unrelated := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(),
		foundation.NewID(), foundation.NewID(), foundation.NewID()
	adopted, adoptedLast, roundedLast := foundation.NewID(), foundation.NewID(), foundation.NewID()
	const fullCode, lastCode = "CONFIRMED-FULL-129", "CONFIRMED-COVERED-129"
	const adoptedCode, roundedLastCode = "CONFIRMED-ADOPTED-129", "CONFIRMED-ROUND-HALF-129"
	percentage := func(id, code, source, scope string) planBody {
		return planBody{"id": id, "code": code, "name": code, "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "100",
			"bases": []planBody{{"elementId": source, "scope": scope}}}
	}
	elements := []planBody{
		{"id": rounded, "code": "CONFIRMED-ROUNDED-129", "name": "实际量取整", "method": "PER_UNIT", "proration": "NONE",
			"rate": "0.5", "unit": "DAY", "quantityKind": "attendance", "roundingId": rounding},
		percentage(full, fullCode, rounded, "FULL_PERIOD"),
		percentage(roundedLast, roundedLastCode, rounded, "COVERED"),
		{"id": rate, "code": "CONFIRMED-DAY-129", "name": "实际量业务日", "method": "PER_UNIT", "proration": "NONE", "rate": "1", "unit": "DAY", "quantityKind": "attendance"},
		percentage(relay, "CONFIRMED-RELAY-129", rate, "COVERED"),
		percentage(last, lastCode, relay, "COVERED"),
		{"id": adopted, "code": "ADOPTED-RATE-129", "name": "已核日额津贴", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR",
			"unit": "DAY", "sourceComponentId": allowance["componentId"]},
		percentage(adoptedLast, adoptedCode, adopted, "COVERED"),
		{"id": unrelated, "code": "UNRELATED-129", "name": "不相关金额", "method": "FIXED", "proration": "CALENDAR", "amount": "1"},
	}
	program := planBody{"action": "create", "definitionId": x.group["definitionId"], "from": day, "elements": elements,
		"roundingRules": []planBody{{"id": rounding, "name": "覆盖后到元", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 0}}}
	initial := x.b.call("POST", payrollAPI+"/rules", program, foundation.NewID(), 200)
	attendance := "/api/v1/worktime/assignments/" + x.id + "/attendance?month=" + month
	confirmed := x.b.call("POST", attendance, planBody{"days": 1, "dates": []string{"2027-04-20"}}, foundation.NewID(), 200)
	for _, element := range []string{last, adoptedLast, roundedLast} {
		x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": middle,
			"target": planBody{"assignmentId": x.id, "periodId": calendar["periodId"], "calendarId": calendar["id"], "elementId": element, "businessAt": day}}, foundation.NewID(), 200)
	}
	check := func(trial planBody, fullAmounts []string, lastAmount, adoptedAmount string) {
		t.Helper()
		amounts := map[string][]string{}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			code := line["resultItem"].(string)
			amounts[code] = append(amounts[code], line["displayAmount"].(string))
		}
		if !slices.Equal(amounts[fullCode], fullAmounts) || !slices.Equal(amounts[lastCode], []string{lastAmount}) ||
			!slices.Equal(amounts[adoptedCode], []string{adoptedAmount}) || !slices.Equal(amounts[roundedLastCode], []string{lastAmount}) {
			t.Fatal("已确认天数、取整入账和业务日期均须用于后序基准", amounts[fullCode], amounts[lastCode], amounts[adoptedCode],
				amounts[roundedLastCode])
		}
	}
	period := calendar["periodId"].(string)
	before := x.run(period, foundation.NewID())
	check(before, []string{"1.00"}, "1.00", "25.50")
	checkBasisDesk321(t, x, period, true)
	undated := x.b.call("POST", attendance, planBody{"days": 1, "dates": []string{}, "expectedRevision": confirmed["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, false)
	adoptions := trialRows321(x)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	if trialRows321(x) != adoptions || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", undated["revision"]) != 0 {
		t.Fatal("非零整月确认缺日期时，后半月待核不得保存试算或新增采用")
	}
	zeroSource := x.b.call("POST", attendance, planBody{"days": 0, "expectedRevision": undated["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	zeroBefore := x.run(period, foundation.NewID())
	check(zeroBefore, []string{"0.00"}, "0.00", "0.00")
	confirmed = x.b.call("POST", attendance, planBody{"days": 1, "dates": []string{"2027-04-20"}, "expectedRevision": zeroSource["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, x, period, true)
	program["action"], program["id"], program["expectedRevision"], program["from"] = "insert", initial["id"], initial["revision"], middle
	elements[len(elements)-1]["amount"] = "2"
	x.b.call("POST", payrollAPI+"/rules", program, foundation.NewID(), 200)
	after := x.run(period, foundation.NewID())
	check(after, []string{"0.50", "0.50"}, "1.00", "25.50")
	x.b.call("POST", attendance, planBody{"days": 0, "expectedRevision": confirmed["revision"]}, foundation.NewID(), 200)
	zero := x.run(period, foundation.NewID())
	check(zero, []string{"0.00", "0.00"}, "0.00", "0.00")
	check(x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string)+"/replay", nil, "", 200), []string{"1.00"}, "1.00", "25.50")
	t.Logf("20 日真实出勤的切分前后原号 %v / %v，确认零的切分前后原号 %v / %v", before["id"], after["id"], zeroBefore["id"], zero["id"])
}

func grantCalculationRole(m *queryManager, subject, action string, read, write []string, groups ...planBody) string {
	m.t.Helper()
	return grantCalculationRoleFrom(m, subject, action, read, write, nil, groups...)
}

func grantCalculationRoleFrom(m *queryManager, subject, action string, read, write []string, from *time.Time, groups ...planBody) string {
	m.t.Helper()
	name := action + " " + foundation.NewID()
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{action}},
		NewScope:  &a.Definition{Kind: "scope", Name: "工资真实归属", TargetKind: "payroll_attribution", TargetID: m.instance},
		NewFields: &a.Definition{Kind: "fields", Name: "本项获权字段", Read: read, Write: write}}, 200)["target"].(string)
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: groups[0]["employerId"].(string)}, Definition: a.ScopeValue{ID: groups[0]["definitionId"].(string)}}
	for _, group := range groups {
		scope.Groups = append(scope.Groups, a.ScopeValue{ID: group["id"].(string)})
	}
	return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role, Source: "duty", From: from, Attribution: scope}, 200)["target"].(string)
}

func TestPayrollDerivedBasisKeepsSourcePermission129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 派生计薪基数的来源权限")
	const month, day = "2027-06", "2027-06-01"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("129-BASIS-SOURCE", "WEEKDAYS", 10)
	x.membership(x.group, "2026-11-01", "实际月度工资组", "")
	calendar := x.memberCalendar(x.group, month, "", "", "")
	period := calendar["periodId"].(string)
	m := x.newPeriodClerk()
	grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, x.group)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation"}, x.group)
	measured, derived := foundation.NewID(), foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": day, "elements": []planBody{
		{"id": measured, "code": "ATTENDED-129", "name": "已确认日额", "method": "PER_UNIT", "proration": "NONE", "unit": "DAY", "quantityKind": "attendance", "rate": "25.50"},
		{"id": derived, "code": "CAPPED-129", "name": "有上限的后序工资", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "maximum": "1",
			"bases": []planBody{{"elementId": measured, "scope": "FULL_PERIOD"}}},
	}}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": "2027-06-16",
		"target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": calendar["id"], "elementId": measured, "businessAt": day}}, foundation.NewID(), 200)
	path := "/api/v1/worktime/assignments/" + x.id + "/attendance?month=" + month
	days := calendar["days"].([]any)
	if len(days) != 22 {
		t.Fatal("独立合成日历应有 22 个工作日", len(days))
	}
	first := x.b.call("POST", path, planBody{"days": 22, "dates": days}, foundation.NewID(), 200)
	before := x.run(period, foundation.NewID())
	fewer := append(slices.Clone(days[:7]), days[11:]...)
	x.b.call("POST", path, planBody{"days": 18, "dates": fewer, "expectedRevision": first["revision"]}, foundation.NewID(), 200)
	after := x.run(period, foundation.NewID())
	for i, trial := range []planBody{before, after} {
		want := []string{"561", "459"}[i]
		verify := func(visible planBody, readSource bool) {
			t.Helper()
			if visible["gross"] != "8281.00" {
				t.Fatal("整月确认量变化，实际工资相同", visible["gross"])
			}
			for _, raw := range visible["lines"].([]any) {
				line := raw.(planBody)
				if line["resultItem"] != "CAPPED-129" || line["displayAmount"] != "0.50" {
					continue
				}
				if readSource && line["calculation"].(planBody)["fullBasis"] != want || !readSource && line["calculation"] != nil {
					t.Fatal("后序公式须按所用出勤原件读权裁剪", line)
				}
				return
			}
			t.Fatal("应继续提供获权后序工资原行")
		}
		original := payrollAPI + "/trials/" + trial["id"].(string)
		verify(x.b.call("GET", original+"/replay", nil, "", 200), true)
		verify(m.clerk.call("GET", original, nil, "", 200), false)
		verify(m.clerk.call("GET", original+"/replay", nil, "", 200), false)
	}
	if count := x.f.scalar("SELECT count(*) FROM payroll.trial_calculation_basis_line"); count < 2 {
		t.Fatal("应保存两份后序工资的不可变基数原行关系", count)
	}
	t.Logf("派生基数按工资原号 %v / %v 检验，来源 561 与459 的工资同为 8281.00", before["id"], after["id"])
}

func TestPayrollPayerDefaultDayScope129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	aGroup := x.payGroup("129-PAYER-A", "CALENDAR", 10)
	secondDefinition := x.b.call("POST", payrollAPI+"/definitions", planBody{"from": "2027-04-01", "code": "129-PAYER-DEF-B",
		"name": "同付款主体的另一常规工资定义", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, foundation.NewID(), 200)
	bGroup := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2027-04-16", "code": "129-PAYER-B", "name": "生效但暂未归组的全部范围",
		"employerId": x.sample.entity, "definitionId": secondDefinition["id"], "basis": "CALENDAR", "payDay": 15}, foundation.NewID(), 200)
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	var allowB bool
	store.CalculationPolicy = func(_ context.Context, _ a.Guard, _, _, operation string, fact payrollpg.CalculationPolicyFact, _ *payrollpg.CalculationPolicyFact, _ []string) (a.Decision, error) {
		if operation == "read" || operation == "maintain" {
			return a.Decision{Allowed: fact.PayerOption.Revision != ""}, nil
		}
		day := fact.PayerOption.From
		wantGroups := []string{aGroup["id"].(string)}
		definitions := map[string]string{aGroup["id"].(string): aGroup["definitionId"].(string)}
		if day == "2027-04-16" {
			wantGroups = append(wantGroups, bGroup["id"].(string))
			definitions[bGroup["id"].(string)] = bGroup["definitionId"].(string)
		}
		var got []string
		for _, scope := range fact.Scope {
			if scope.From != day || scope.Until == "" || scope.Payer != x.sample.entity || scope.Definition != definitions[scope.Group] {
				t.Fatal("默认读取只交业务日的真实完整三元组", scope)
			}
			got = append(got, scope.Group)
		}
		slices.Sort(wantGroups)
		if operation != "read-default" || fact.PayerOption.Revision != "" || !slices.Equal(got, wantGroups) {
			t.Fatalf("默认范围 %s 取到 %v，预期 %v", day, got, wantGroups)
		}
		return a.Decision{Allowed: len(got) == 1 || allowB}, nil
	}
	base := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	choices := payrollAPI + "/payers/eligibility-override/candidates"
	assertChoices := func(query string, count int) {
		t.Helper()
		result := x.b.call("GET", choices+"?"+query, nil, "", 200)
		items := result["items"].([]any)
		if result["total"] != float64(count) || result["page"] != float64(1) || len(items) != count {
			t.Fatal("付款主体选择先按当日实际全组裁定，再分页和计数", result)
		}
		if count == 1 {
			item := items[0].(planBody)
			if len(item) != 2 || item["payerId"] != x.sample.entity || item["name"] == "" {
				t.Fatal("主体现选只返回获权名称和身份", item)
			}
		}
	}
	assertChoices("businessAt=2027-04-15", 1)
	if before := x.b.call("GET", base+"?businessAt=2027-04-15", nil, "", 200); before["eligibilityOverride"] != false || before["revision"] != nil {
		t.Fatal("B 次日生效前，仅 A 生效范围可读真实默认关闭", before)
	}
	x.b.call("GET", base+"?businessAt=2027-04-16", nil, "", 404)
	x.b.call("GET", payrollAPI+"/payers/"+foundation.NewID()+"/eligibility-override?businessAt=2027-04-16", nil, "", 404)
	assertChoices("businessAt=2027-04-16&payerId="+x.sample.entity, 0)
	assertChoices("businessAt=2027-04-16&payerId="+foundation.NewID(), 0)
	allowB = true
	assertChoices("businessAt=2027-04-16&payerId="+x.sample.entity, 1)
	if after := x.b.call("GET", base+"?businessAt=2027-04-16", nil, "", 200); after["eligibilityOverride"] != false || after["revision"] != nil {
		t.Fatal("B 尚无成员仍应纳入规则读权确认", after)
	}
	saved := x.b.call("POST", base, planBody{"from": "2027-04-16", "eligibilityOverride": true}, foundation.NewID(), 200)
	allowB = false
	assertChoices("businessAt=2027-04-16&payerId="+x.sample.entity, 0)
	for _, path := range []string{base + "?businessAt=2027-04-16", base + "/revisions/" + saved["revision"].(string)} {
		if read := x.b.call("GET", path, nil, "", 200); read["eligibilityOverride"] != true || read["revision"] != saved["revision"] {
			t.Fatal("已设置的当前和原始开关继续按确切修订读取", read)
		}
	}
}

func TestPayrollPayerDefaultChoiceUsesLiveRuleRead129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	groupA := x.payGroup("129-LIVE-PAYER-A", "CALENDAR", 10)
	definitionB := x.b.call("POST", payrollAPI+"/definitions", planBody{"from": "2026-11-01", "code": "129-LIVE-PAYER-DEF-B",
		"name": "同付款主体的另一工资定义", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, foundation.NewID(), 200)
	groupB := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-16", "code": "129-LIVE-PAYER-B", "name": "暂无任职的有效工资组",
		"employerId": x.sample.entity, "definitionId": definitionB["id"], "basis": "CALENDAR", "payDay": 15}, foundation.NewID(), 200)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA)
	const flag = "/eligibility-override"
	choices := payrollAPI + "/payers" + flag + "/candidates"
	current := payrollAPI + "/payers/" + x.sample.entity + flag
	expectChoice := func(payer, day string, want bool) {
		t.Helper()
		response := m.clerk.call("GET", choices+"?payerId="+payer+"&businessAt="+day+"&pageSize=1", nil, "", 200)
		items := response["items"].([]any)
		count := 0
		if want {
			count = 1
		}
		if response["total"] != float64(count) || len(items) != count {
			t.Fatal("当日全部实际组决定纯规则读能否选择该付款主体", response)
		}
		if want {
			item := items[0].(planBody)
			if len(item) != 2 || item["payerId"] != x.sample.entity || item["name"] == "" {
				t.Fatal("获权选择只需实际主体身份和名称", item)
			}
		}
	}
	expectDefault := func(day string) {
		t.Helper()
		option := m.clerk.call("GET", current+"?businessAt="+day, nil, "", 200)
		if option["eligibilityOverride"] != false || option["revision"] != nil {
			t.Fatal("确无设置的获权当期应按真实默认关闭", option)
		}
	}
	expectChoice(x.sample.entity, "2026-11-15", true)
	expectDefault("2026-11-15")
	expectChoice(x.sample.entity, "2026-11-16", false)
	expectChoice(foundation.NewID(), "2026-11-16", false)
	m.clerk.call("GET", current+"?businessAt=2026-11-16", nil, "", 404)
	secondRead := grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupB)
	expectChoice(x.sample.entity, "2026-11-16", true)
	expectDefault("2026-11-16")
	m.revoke(secondRead)
	expectChoice(x.sample.entity, "2026-11-16", false)
	m.clerk.call("GET", current+"?businessAt=2026-11-16", nil, "", 404)
	expectDefault("2026-11-15")
	t.Logf("付款主体 %s 的当日全组分别来自定义 %v / %v，组 %v / %v", x.sample.entity,
		groupA["definitionId"], groupB["definitionId"], groupA["id"], groupB["id"])
}

func TestPayrollPayerStoredRuleReadHidesUnauthorisedOriginal129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	group := x.payGroup("129-ORIGINAL-PAYER", "CALENDAR", 10)
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	read := grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	const onDate = "?businessAt=2027-04-16"
	const option = "/eligibility-override"
	base := payrollAPI + "/payers/" + x.sample.entity + option
	saved := x.b.call("POST", base, planBody{"from": "2027-04-01", "eligibilityOverride": true}, foundation.NewID(), 200)
	revision := saved["revision"].(string)
	current, original := base+onDate, base+"/revisions/"+revision
	verifyReadable := func() {
		t.Helper()
		for _, path := range []string{current, original} {
			record := m.clerk.call("GET", path, nil, "", 200)
			if record["revision"] != revision || record["eligibilityOverride"] != true {
				t.Fatal("具名规则读应按当前权读取实际已存原件", record)
			}
		}
	}
	verifyReadable()
	maintain := grantCalculationRole(m, m.account, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	form := planBody{"from": "2027-04-16", "expectedRevision": revision, "eligibilityOverride": false}
	m.revoke(maintain)
	m.clerk.call("POST", base, form, foundation.NewID(), 403)
	for _, table := range []string{"calculation_payer_period", "calculation_payer_option", "calculation_payer_receipt"} {
		count := x.f.scalar("SELECT count(*) FROM payroll."+table+" WHERE instance_id=$1 AND payer_id=$2", x.f.instance, x.sample.entity)
		if count != 1 {
			t.Fatal("撤维护后旧表单须留存原设置、原修订和原成功回执各一份", table, count)
		}
	}
	verifyReadable()
	m.revoke(read)
	unknownPayer := payrollAPI + "/payers/" + foundation.NewID() + option
	unknownRevision := foundation.NewID()
	absent := m.clerk.call("GET", unknownPayer+onDate, nil, "", 404)
	for _, path := range []string{current, original, base + "/revisions/" + unknownRevision, unknownPayer + "/revisions/" + revision} {
		hidden := m.clerk.call("GET", path, nil, "", 404)
		if hidden["code"] != absent["code"] || hidden["message"] != absent["message"] {
			t.Fatal("撤读后的已存件与未知主体或修订应使用相同响应", hidden, absent)
		}
	}
	t.Logf("规则 %v 的实际原修订 %s，撤维护后仍可读，撤读后与未知原件一致返回404", saved["payerId"], revision)
}

func TestPayrollPayerRestoredRuleUsesAllActiveGroups129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.permitPayroll()
	const initialDate, succeedingDate = "2026-11-01", "2026-11-16"
	groupA := x.payGroup("129-RESTORED-A", "CALENDAR", 10)
	groupB := x.b.call("POST", payrollAPI+"/groups", planBody{"from": succeedingDate, "code": "129-RESTORED-B", "name": "后半月生效的实际组",
		"employerId": x.sample.entity, "definitionId": groupA["definitionId"], "basis": "CALENDAR", "payDay": 15}, foundation.NewID(), 200)
	m := newQueryManager(x.f, x.sample.bu)
	for _, grant := range []struct {
		subject string
		groups  []planBody
	}{{x.b.subject, []planBody{groupA, groupB}}, {m.account, []planBody{groupA}}} {
		grantCalculationRole(m, grant.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, grant.groups...)
		grantCalculationRole(m, grant.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, grant.groups...)
	}
	base := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	initial := x.b.call("POST", base, planBody{"from": initialDate, "eligibilityOverride": true}, foundation.NewID(), 200)
	succeeding := x.b.call("POST", base, planBody{"from": succeedingDate, "expectedRevision": initial["revision"], "eligibilityOverride": false}, foundation.NewID(), 200)
	original := base + "/revisions/" + initial["revision"].(string)
	for _, path := range []string{base + "?businessAt=2026-11-15", original} {
		if record := m.clerk.call("GET", path, nil, "", 200); record["revision"] != initial["revision"] {
			t.Fatal("有效后继存在时，前版影响只获 A 授予的日期范围", record)
		}
	}
	withdrawn := x.b.call("POST", base, planBody{"from": succeedingDate, "expectedRevision": succeeding["revision"], "delete": true}, foundation.NewID(), 200)
	current := base + "?businessAt=2026-11-20"
	for _, path := range []string{current, original} {
		if record := x.b.call("GET", path, nil, "", 200); record["revision"] != initial["revision"] || record["eligibilityOverride"] != true {
			t.Fatal("删除后继后，当期应恢复实际覆盖 A 和 B 的前版", record)
		}
		m.clerk.call("GET", path, nil, "", 404)
	}
	change := planBody{"from": initialDate, "expectedRevision": withdrawn["revision"], "eligibilityOverride": false}
	m.clerk.call("POST", base, change, foundation.NewID(), 403)
	if x.f.scalar("SELECT count(*) FROM payroll.calculation_payer_option WHERE instance_id=$1 AND payer_id=$2", x.f.instance, x.sample.entity) != 3 ||
		x.f.scalar("SELECT count(*) FROM payroll.calculation_payer_receipt WHERE instance_id=$1 AND payer_id=$2", x.f.instance, x.sample.entity) != 3 {
		t.Fatal("仅获 A 维护权不得留下改动会覆盖 B 的修订或回执")
	}
	corrected := x.b.call("POST", base, change, foundation.NewID(), 200)
	if record := x.b.call("GET", current, nil, "", 200); record["revision"] != corrected["revision"] || record["eligibilityOverride"] != false {
		t.Fatal("完整 A/B 权限可办理同一份表单", record)
	}
	t.Logf("被恢复原规则 %v、被删除后继 %v／%v、完整范围更正 %v", initial["revision"], succeeding["revision"], withdrawn["revision"], corrected["revision"])
}

func TestPayrollInactiveRulesPreserveFormalCorrection129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	const day, month = "2027-04-01", "2027-04"
	award := x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	root := x.term + "/settlement/"
	prepare := func() planBody {
		return x.b.call("POST", root+"prepare", planBody{"periodId": period}, foundation.NewID(), 200)
	}
	// Both original publications predate the regular net-pay workflow.
	// The fixture checks rejection of a new seal before restoring each one.
	old := x.importPriorPublication(prepare()["id"].(string))
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	item := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": day, "elements": []planBody{{
		"id": item, "code": "MAY-ONLY-129", "name": "仅五月生成", "method": "FIXED", "proration": "NONE", "amount": "30", "months": []int{5},
	}}}, foundation.NewID(), 200)
	x.award("CORRECT", day, "8100", award)
	x.assess226(month, "8100", "0")
	corrected := x.importPriorPublication(prepare()["id"].(string))
	if corrected["previous"] != old["id"] || corrected["grossCents"] != float64(810000) {
		t.Fatal("月排除的非金额判据不阻塞既有 221 更正", old["id"], corrected)
	}
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)
	calendar, found := x.run(period, foundation.NewID())["lines"].([]any)[0].(planBody)["member"].(planBody)["calendar"].(planBody)["id"].(string)
	if calendar == "" || !found {
		t.Fatal("常规工资必须有实际成员日历")
	}
	x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": "30"},
		"target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": calendar, "elementId": item, "businessAt": "2027-04-20"}}, foundation.NewID(), 200)
	x.assess226(month, "8130", "0")
	open := prepare()
	rejected := x.b.call("POST", root+"confirm", planBody{"periodId": period, "candidateId": open["id"]}, foundation.NewID(), 409)
	if open["grossCents"] != float64(813000) || rejected["message"] != "本批新增计薪规则、一次输入及福利扣费仅作开放核对" ||
		x.f.scalar("SELECT count(*) FROM payroll.sealed_result") != 2 {
		t.Fatal("生效的一次金额应进入开放候选，保留原正式系列", open["grossCents"])
	}
}

func TestPayrollDailyAdoptionSkipsUnusedAttendance129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 测日额来源与当期范围")
	const day, month = "2027-06-01", "2027-06"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	group := x.payGroup("129-DAY-RULE", "WEEKDAYS", 10)
	x.membership(group, "2026-11-01", "日额待遇正常归属", "")
	calendar := x.memberCalendar(group, month, "", "", "")
	period := calendar["periodId"].(string)
	_, allowance := newAllowance226(x, "129-DAY-SOURCE", "每日餐补", "25.50", "DAY", "ASSIGNMENT", "MEAL", day)
	m := x.newPeriodClerk()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	element := foundation.NewID()
	dailyItem := planBody{"id": element, "code": "ADOPTED-MEAL-129", "name": "实际确认餐补", "method": "ADOPTED_AMOUNT",
		"proration": "CALENDAR", "unit": "DAY", "sourceComponentId": allowance["componentId"]}
	program := x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": group["definitionId"], "from": day,
		"elements": []planBody{dailyItem},
	}, foundation.NewID(), 200)
	assertDesk := func(canRun bool) {
		t.Helper()
		row := x.b.call("GET", payrollAPI+"/workbench?assignment="+x.id+"&period="+period, nil, "", 200)["terms"].([]any)[0].(planBody)
		if row["canRun"] != canRun {
			t.Fatal("工作台须使用同一批实际参与求值的日额", row["issue"], row["canRun"])
		}
	}
	updateCalendar := func(expected any, excluded []string) planBody {
		return x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": group["id"], "month": month,
			"payDate": "", "expectedVersion": expected, "excludedElements": excluded}, foundation.NewID(), 200)
	}
	assertDesk(false)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	calExcluded := updateCalendar(calendar["revision"], []string{element})
	assertDesk(true)
	if trial := x.run(period, foundation.NewID()); trial["gross"] != "8000.00" || trial["attendanceRevision"] != nil {
		t.Fatal("被排除的日额不取当前无出勤的槽量", trial["gross"], trial["attendanceRevision"])
	}
	calActive := updateCalendar(calExcluded["revision"], []string{})
	x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "OVERRIDE", "value": planBody{"amount": "300"},
		"target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": calendar["id"], "elementId": element, "businessAt": "2027-06-20"}}, foundation.NewID(), 200)
	assertDesk(true)
	if trial := x.run(period, foundation.NewID()); trial["gross"] != "8300.00" || trial["attendanceRevision"] != nil {
		t.Fatal("已合法覆盖的完整日额应一次计 300", trial["gross"], trial["attendanceRevision"])
	}
	if term := x.b.call("GET", x.term, nil, "", 200); slices.ContainsFunc(term["sources"].([]any), func(raw any) bool {
		return raw.(planBody)["frequency"] == "DAY"
	}) {
		t.Fatal("无工资期的来源不能披露可反推使用天数的单价")
	}
	excludedAgain := updateCalendar(calActive["revision"], []string{element})
	mappingPath := payrollAPI + "/mappings"
	component := allowance["componentId"].(string)
	mapping := x.b.call("GET", mappingPath+"?componentId="+component+"&purpose=RECURRING_ALLOWANCE", nil, "", 200)["records"].([]any)[0].(planBody)
	x.b.call("POST", mappingPath, planBody{"componentId": component, "purpose": "RECURRING_ALLOWANCE", "item": "MEAL", "from": mapping["from"],
		"frequency": "DAY", "factor": 1, "expectedRevision": mapping["revision"], "delete": true}, foundation.NewID(), 200)
	assertDesk(true)
	if trial := x.run(period, foundation.NewID()); trial["gross"] != "8000.00" {
		t.Fatal("已经整期排除的日额映射缺失不应阻塞基本工资", trial["gross"])
	}
	baseElement := foundation.NewID()
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	baseComponent := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	elements := excludedSalaryElements321(baseElement, baseComponent)
	elements = append([]planBody{dailyItem}, elements...)
	program = x.b.call("POST", payrollAPI+"/rules", planBody{"action": "correct", "sourceRevision": program["revision"], "id": program["id"], "expectedRevision": program["revision"], "definitionId": group["definitionId"], "from": day, "elements": elements}, foundation.NewID(), 200)
	bothExcluded := updateCalendar(excludedAgain["revision"], []string{element, baseElement})
	baseMapping := x.b.call("GET", mappingPath+"?componentId="+baseComponent+"&purpose=BASE_PAY", nil, "", 200)["records"].([]any)[0].(planBody)
	x.b.call("POST", mappingPath, planBody{"componentId": baseComponent, "purpose": "BASE_PAY", "item": "BASIC", "from": baseMapping["from"],
		"frequency": "MONTH", "factor": 1, "expectedRevision": baseMapping["revision"], "delete": true}, foundation.NewID(), 200)
	if trial := x.run(period, foundation.NewID()); trial["gross"] != "30.00" {
		t.Fatal("已排除的原基本工资缺映射时仍应可计独立定额", trial["gross"])
	}
	active := updateCalendar(bothExcluded["revision"], []string{element})
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	updateCalendar(active["revision"], []string{element, baseElement})
	checkExcludedSalary321(t, x, m, group, period, program, elements, 1, "636.36", "-363.64")
}

func excludedSalaryElements321(element, component string) []planBody {
	return []planBody{
		{"id": element, "code": "BASIC", "name": "实际基本工资", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component},
		{"id": foundation.NewID(), "code": "OTHER-EARNING-129", "name": "独立定额", "method": "FIXED", "proration": "NONE", "amount": "30"},
	}
}

func checkExcludedAnnualSalary321(t *testing.T, x *payrollCase) {
	t.Helper()
	const day, month = "2027-06-01", "2027-06"
	group := x.group
	m := x.newPeriodClerk()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	calendar := x.memberCalendar(group, month, "", "", "")
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	element := foundation.NewID()
	elements := excludedSalaryElements321(element, component)
	program := x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": group["definitionId"], "from": day, "elements": elements}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": group["id"], "month": month, "payDate": "", "expectedVersion": calendar["revision"], "excludedElements": []string{element}}, foundation.NewID(), 200)
	path := payrollAPI + "/mappings"
	mapping := x.b.call("GET", path+"?componentId="+component+"&purpose=BASE_PAY", nil, "", 200)["records"].([]any)[0].(planBody)
	x.b.call("POST", path, planBody{"componentId": component, "purpose": "BASE_PAY", "item": "BASIC", "from": mapping["from"], "frequency": "YEAR", "factor": 12, "expectedRevision": mapping["revision"], "delete": true}, foundation.NewID(), 200)
	checkExcludedSalary321(t, x, m, group, calendar["periodId"].(string), program, elements, 12, "722.22", "-277.78")
}

func checkExcludedSalary321(t *testing.T, x *payrollCase, m *queryManager, group planBody, period string, program planBody, elements []planBody, factor int, gross, deduction string) {
	t.Helper()
	const day, month = "2027-06-01", "2027-06"
	side := x.secondPost(day)
	side.membership(group, day, "仅有独立定额的兼岗", "")
	absence := "/api/v1/worktime/assignments/" + x.id + "/absence?month=" + month
	desk := func() planBody {
		t.Helper()
		return x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	}
	read := func(v planBody) planBody {
		t.Helper()
		return x.b.call("GET", payrollAPI+"/trials/"+v["id"].(string), nil, "", 200)
	}
	adoptions := func(v planBody) int {
		return x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", v["revision"])
	}
	both := planBody{"periodId": period, "assignments": []string{x.id, side.id}}
	const batches = payrollAPI + "/trial-batches"
	zero := x.b.call("POST", absence, planBody{"days": 0, "dates": []string{}}, foundation.NewID(), 200)
	key, batchKey := foundation.NewID(), foundation.NewID()
	first := x.run(period, key)
	original, repeated := read(first), x.run(period, key)
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	m.grant(m.role("basepay.history", "enterprise", m.enterprise), side.id, "duty", nil)
	m.groupDuty(m.payrollRole("本组工资核算无缺勤读", "payroll.read", "payroll.run"), nil, group)
	m.groupDuty(m.payrollRole("本组工资准备无缺勤读", "payroll.seal"), nil, group)
	m.clerk.call("GET", absence+"&revision="+zero["revision"].(string), nil, "", 403)
	limited := m.clerk.call("GET", payrollAPI+"/trials/"+first["id"].(string), nil, "", 200)
	if limited["absenceRevision"] != nil || limited["status"] != "READY" || limited["gross"] != "30.00" {
		t.Error("无缺勤读权只见获权工资结果", limited["status"], limited["gross"])
	}
	receipt := x.passiveTrial326(payrollAPI + "/trial-receipts/" + key)
	t.Log("排除基本工资且无映射，零缺勤、申请、原号、首算及查回、同键、回执", x.frequency, zero["revision"], key, first["id"], first["gross"], first["status"], original["status"], repeated["status"], receipt["status"])
	for _, v := range []planBody{first, original, repeated, receipt} {
		if v["id"] != first["id"] || v["status"] != "READY" || v["gross"] != "30.00" || v["absenceRevision"] != zero["revision"] {
			t.Errorf("明确零仍按原号保持可用，实际 %v %v %v", v["gross"], v["status"], v["absenceRevision"])
		}
	}
	batch := x.b.call("POST", batches, both, batchKey, 200)
	saved := trialRows321(x)
	ids := map[any]any{}
	for _, v := range batch["trials"].([]any) {
		row := v.(planBody)
		ids[row["assignmentId"]] = row["id"]
	}
	for _, reply := range []planBody{batch, x.b.call("GET", batches+"/"+batchKey, nil, "", 200), x.b.call("POST", batches, both, batchKey, 200)} {
		if len(reply["trials"].([]any)) != 2 {
			t.Fatal("主兼岗应各有一份原件")
		}
		for _, v := range reply["trials"].([]any) {
			row := v.(planBody)
			var want any
			if row["assignmentId"] == x.id {
				want = zero["revision"]
			}
			if row["id"] != ids[row["assignmentId"]] || row["status"] != "READY" || row["gross"] != "30.00" || row["absenceRevision"] != want {
				t.Errorf("双岗同批现态或缺勤原件错误 %v %v %v", row["id"], row["status"], row["absenceRevision"])
			}
		}
	}
	row := desk()
	t.Log("零缺勤批次、两岗原号、工作台合计和采用数", batchKey, ids[x.id], ids[side.id], row["combinedGross"], adoptions(zero))
	if row["canRun"] != true || row["combinedGross"] != "60.00" || adoptions(zero) != 0 || saved != trialRows321(x) {
		t.Error("零缺勤不生扣减，合计 60，同键无重复写入")
	}
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "60", "0")
	cmd := planBody{"periodId": period}
	prepareKey := foundation.NewID()
	candidate := x.b.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
	view := func() planBody {
		return settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", candidate["id"].(string))
	}
	state := view()
	// A current candidate containing configured earnings can be inspected.
	// Confirming it as a sealed result is outside this batch.
	snapshot := trialRows321(x)
	again := x.b.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
	t.Log("明确零准备、候选、合计分、待重算、可正式确认、重送", prepareKey, candidate["id"], state["grossCents"], state["needsRecalculation"] == true, state["canConfirm"] == true, again["id"])
	if state["grossCents"] != float64(6000) || state["needsRecalculation"] == true || adoptions(zero) != 0 {
		t.Error("无变更时原候选应保持 60 元且无需重算")
	}
	if state["canConfirm"] == true || state["state"] != "PENDING" {
		t.Error("本批新增计薪规则的候选仅供开放核对", state["state"], state["canConfirm"])
	}
	if again["id"] != candidate["id"] || snapshot != trialRows321(x) {
		t.Error("准备同键重送不得重建候选")
	}
	one := x.b.call("POST", absence, planBody{"expectedRevision": zero["revision"], "days": 1, "dates": []string{"2027-06-15"}}, foundation.NewID(), 200)
	if changed := read(first); changed["status"] != "STALE" || changed["gross"] != "30.00" || desk()["combinedGross"] != nil {
		t.Error("改为实际缺勤后应待重算并保留旧的 30 元")
	}
	if next := view(); next["needsRecalculation"] != true || next["grossCents"] != float64(6000) {
		t.Error("首次实际缺勤应重核零缺勤候选，保留旧额", next["needsRecalculation"])
	}
	elements[len(elements)-1]["amount"] = "1000"
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "correct", "sourceRevision": program["revision"], "id": program["id"], "expectedRevision": program["revision"], "definitionId": group["definitionId"], "from": day, "elements": elements}, foundation.NewID(), 200)
	checkExcludedDeduction321(t, x, m, period, both, one, factor, gross, deduction, desk)
	originalPath := payrollAPI + "/trials/" + first["id"].(string) + "/replay"
	replay := x.b.call("GET", originalPath, nil, "", 200)
	clipped := m.clerk.call("GET", originalPath, nil, "", 200)
	if clipped["gross"] != "30.00" || clipped["absenceRevision"] != nil {
		t.Error("旧定额可读，零缺勤修订应裁剪")
	}
	if replay["gross"] != "30.00" || replay["absenceRevision"] != zero["revision"] || adoptions(zero) != 0 {
		t.Error("重演应保留零缺勤和独立定额原额", replay["gross"], replay["absenceRevision"])
	}
}

func checkExcludedDeduction321(t *testing.T, x *payrollCase, m *queryManager, period string, both, one planBody, factor int, gross, deduction string, desk func() planBody) {
	t.Helper()
	const batches = payrollAPI + "/trial-batches"
	cmd := planBody{"periodId": period}
	total := "1636.36"
	if factor == 12 {
		total = "1722.22"
	}
	x.assess226("2027-06", total, "0")
	count := func() int {
		return x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", one["revision"])
	}
	reject := func(path string, body planBody) string {
		t.Helper()
		baseline, key := trialRows321(x), foundation.NewID()
		status, result, err := x.b.response("POST", path, body, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("缺勤所在段无映射", path, one["revision"], key, status, result["message"], result["gross"], baseline, trialRows321(x))
		if status != 422 || result["code"] != "M10_INPUT" || result["message"] != "缺少生效日适用的工资项目映射" || result["message"] != desk()["issue"] || baseline != trialRows321(x) || count() != 0 {
			t.Errorf("缺映射不应静默跳过扣减或写入工资、采用，状态 %d", status)
		}
		return key
	}
	row := desk()
	if row["canRun"] != false || row["issue"] == nil || row["combinedGross"] != nil {
		t.Error("缺少扣减日映射应标待补", row["canRun"], row["issue"])
	}
	singleKey := reject(x.term+"/trials", cmd)
	batchKey := reject(batches, both)
	prepareKey := reject(x.term+"/settlement/prepare", cmd)
	x.b.call("GET", payrollAPI+"/trial-receipts/"+singleKey, nil, "", 404)
	x.b.call("GET", batches+"/"+batchKey, nil, "", 404)
	if x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", prepareKey) != 0 {
		t.Fatal("拒绝的准备不能留下成功回执")
	}
	before := trialRows321(x)
	const pending = "计薪依据待核"
	for _, filter := range []string{"", "&assignment=" + x.id} {
		rows := m.clerk.call("GET", payrollAPI+"/workbench?period="+period+filter, nil, "", 200)["terms"].([]any)
		i := slices.IndexFunc(rows, func(v any) bool { return v.(planBody)["assignmentId"] == x.id })
		if i < 0 {
			t.Fatal("应能查看主岗工作台")
		}
		r := rows[i].(planBody)
		if r["canRun"] != false || r["issue"] != pending || r["blocker"] != nil || r["sources"] != nil || r["combinedGross"] != nil {
			t.Fatal("缺勤无读权时列表和详情只能提示待核", r["issue"], r["canRun"], r["blocker"] != nil, r["sources"] != nil)
		}
	}
	for _, op := range []struct {
		path string
		body planBody
	}{{x.term + "/trials", cmd}, {batches, both}, {x.term + "/settlement/prepare", cmd}} {
		key := foundation.NewID()
		hidden := m.clerk.call("POST", op.path, op.body, key, 422)
		if len(hidden) != 2 || hidden["code"] != "M10_INPUT" || hidden["message"] != pending || before != trialRows321(x) || count() != 0 {
			t.Fatal("无缺勤原件读权不可带出扣减依据", op.path, hidden["code"], hidden["message"])
		}
		t.Log("工资可见，缺勤拒读后的扣减待核", op.path, key, hidden["code"], hidden["message"])
	}
	// June 15 is a paid day. A mapping starting on June 16 cannot cover it.
	x.mapOn("2027-06-16", "BASIC", factor, "")
	reject(x.term+"/trials", cmd)
	x.mapping(factor, "")
	if row := desk(); row["canRun"] != true || row["issue"] != nil {
		t.Fatal("补回实际缺勤段映射后应可办", row["issue"])
	}
	single := x.run(period, singleKey)
	check := func(v planBody) {
		t.Helper()
		if v["status"] != "READY" || v["gross"] != gross || v["absenceRevision"] != one["revision"] || len(v["lines"].([]any)) != 2 {
			t.Fatal("普通工资被排除，保留独立定额和一次扣减", v["status"], v["gross"], v["absenceRevision"])
		}
		if !slices.ContainsFunc(v["lines"].([]any), func(raw any) bool {
			l := raw.(planBody)
			return l["resultItem"] == "ABSENCE" && l["displayAmount"] == deduction && l["time"].(planBody)["revision"] == one["revision"]
		}) {
			t.Fatal("未按实际缺勤日和该段映射扣减", deduction)
		}
	}
	check(single)
	path := payrollAPI + "/trials/" + single["id"].(string)
	check(x.b.call("GET", path, nil, "", 200))
	for _, suffix := range []string{"", "/replay"} {
		v := m.clerk.call("GET", path+suffix, nil, "", 200)
		lines := v["lines"].([]any)
		idx := slices.IndexFunc(lines, func(raw any) bool { return raw.(planBody)["resultItem"] == "ABSENCE" })
		if idx < 0 || v["absenceRevision"] != nil || v["gross"] != gross || lines[idx].(planBody)["displayAmount"] != deduction || lines[idx].(planBody)["originalLine"] != float64(idx+1) {
			t.Fatal("工资读保留扣减和原行，隐藏缺勤", idx, v["gross"])
		}
		checkHiddenDeductionBasis321(t, lines[idx].(planBody))
	}
	batch := x.b.call("POST", batches, both, batchKey, 200)
	prepared := x.b.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
	saved := trialRows321(x)
	for _, result := range []planBody{batch, prepared, x.b.call("GET", batches+"/"+batchKey, nil, "", 200)} {
		if len(result["trials"].([]any)) != 2 {
			t.Fatal("必须保留主兼两岗")
		}
		for _, v := range result["trials"].([]any) {
			item := v.(planBody)
			if item["assignmentId"] == x.id {
				check(item)
			} else if item["gross"] != "1000.00" || item["absenceRevision"] != nil {
				t.Fatal("兼岗独立定额未取缺勤", item["gross"])
			}
		}
	}
	if x.run(period, singleKey)["id"] != single["id"] || count() != 1 || desk()["combinedGross"] != total || saved != trialRows321(x) {
		t.Fatal("重试、查回、准备应有唯一采用，工作台合计须一致", count(), desk()["combinedGross"])
	}
	t.Log("补映射后原号，单、批、准备、原缺勤、主岗、扣减、合计及采用", single["id"], batchKey, prepared["id"], one["revision"], gross, deduction, total, count())
}

func checkOnlyAbsencePost321(t *testing.T) {
	const day, month = "2027-06-01", "2027-06"
	x := newPayrollNamed(t, "MONTH", "321 兼岗独立扣减")
	side := x.secondPost(day)
	june := side.award("FIRST", day, "8000", nil)
	mapping := x.mapping(1, "")
	x.permitPayroll()
	mainGroup, sideGroup := x.payGroup("129-MAIN", "WEEKDAYS", 10), x.payGroup("129-SIDE", "WEEKDAYS", 15)
	x.membership(mainGroup, "2026-11-01", "主岗独立定额", "")
	sideMembership := side.membership(sideGroup, day, "兼岗基本工资", "")
	mainCal, sideCal := x.memberCalendar(mainGroup, month, "", "", ""), x.memberCalendar(sideGroup, month, "", "", "")
	period := mainCal["periodId"].(string)
	m := x.newPeriodClerk()
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	m.grant(m.role("basepay", "enterprise", m.enterprise), side.id, "duty", nil)
	run := m.payrollRole("分岗核算", "payroll.read", "payroll.run")
	m.groupDuty(run, nil, mainGroup)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, mainGroup, sideGroup)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, mainGroup, sideGroup)
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+day, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	base, mainFixed, sideFixed := foundation.NewID(), foundation.NewID(), foundation.NewID()
	elements := excludedSalaryElements321(base, component)
	elements[1]["id"], elements[1]["amount"] = mainFixed, "8000"
	elements = append(elements, planBody{"id": sideFixed, "code": "SIDE-129", "name": "兼岗定额", "method": "FIXED", "proration": "NONE", "amount": "1000"})
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": mainGroup["definitionId"], "from": day, "elements": elements}, foundation.NewID(), 200)
	exclude := func(group, cal planBody, ids ...string) planBody {
		return x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": group["id"], "month": month, "payDate": "", "expectedVersion": cal["revision"], "excludedElements": ids}, foundation.NewID(), 200)
	}
	mainCal = exclude(mainGroup, mainCal, base, sideFixed)
	sideCal = exclude(sideGroup, sideCal, base, mainFixed, sideFixed)
	if side.recover()["adopted"] != float64(1) {
		t.Fatal("须先采用六月工资")
	}
	removeMapping := func() {
		x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component, "purpose": "BASE_PAY", "item": "BASIC", "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "expectedRevision": mapping["revision"], "delete": true}, foundation.NewID(), 200)
	}
	removeMapping()
	cmd := planBody{"periodId": period}
	both := planBody{"periodId": period, "assignments": []string{x.id, side.id}}
	const batches = payrollAPI + "/trial-batches"
	prepare := x.term + "/settlement/prepare"
	desk := func(user *browser, id string, detail bool) planBody {
		t.Helper()
		path := payrollAPI + "/workbench?period=" + period
		if detail {
			path += "&assignment=" + id
		}
		rows := user.call("GET", path, nil, "", 200)["terms"].([]any)
		for _, raw := range rows {
			if row := raw.(planBody); row["assignmentId"] == id {
				return row
			}
		}
		t.Fatalf("缺少获权任职 %s", id)
		return nil
	}
	assertMain := func(user *browser, total any, pair bool) {
		t.Helper()
		for _, detail := range []bool{false, true} {
			row := desk(user, x.id, detail)
			ids, _ := row["runMembers"].([]any)
			allow := detail && pair
			if row["combinedGross"] != total || row["canRun"] != true || allow && (len(ids) != 2 || !slices.Contains(ids, any(x.id)) || !slices.Contains(ids, any(side.id))) || !allow && len(ids) != 0 {
				t.Errorf("主岗详情=%v 合计=%v 可办=%v 联办=%v，预期合计=%v 联办=%v", detail, row["combinedGross"], row["canRun"], ids, total, pair)
			}
		}
	}
	absence := "/api/v1/worktime/assignments/" + side.id + "/absence?month=" + month
	revision := ""
	confirm := func(dates ...string) string {
		body := planBody{"days": len(dates), "dates": append([]string{}, dates...)}
		if revision != "" {
			body["expectedRevision"] = revision
		}
		revision = x.b.call("POST", absence, body, foundation.NewID(), 200)["revision"].(string)
		return revision
	}
	key := foundation.NewID()
	main := x.run(period, key)
	if main["gross"] != "8000.00" {
		t.Fatal("主岗只计定额", main["gross"])
	}
	assertMain(x.b, "8000.00", false)
	zero := confirm()
	assertMain(x.b, "8000.00", false)
	weekend := confirm("2027-06-19")
	assertMain(x.b, "8000.00", false)
	if x.f.scalar("SELECT count(*) FROM payroll.time_adoption") != 0 {
		t.Fatal("明确零或日历外不得产生扣减采用")
	}
	actual := confirm("2027-06-15", "2027-06-19")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "7636.36", "0")
	t.Log("主岗申请、原号、兼岗核定、明确零、周六、应扣日与周六", key, main["id"], june["revision"], zero, weekend, actual)
	assertMain(x.b, nil, false)
	assertMain(m.clerk, nil, false)
	if view := m.clerk.call("GET", payrollAPI+"/workbench?period="+period, nil, "", 200); view["total"] != float64(1) || len(view["terms"].([]any)) != 1 {
		t.Error("失权兼岗不得进入列表和计数")
	}
	m.clerk.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+side.id, nil, "", 404)
	const missing = "缺少生效日适用的工资项目映射"
	for _, detail := range []bool{false, true} {
		if row := desk(x.b, side.id, detail); row["canRun"] != false || row["issue"] != missing || row["combinedGross"] != nil || row["runMembers"] != nil {
			t.Error("仅扣减的兼岗须保留缺映射提示", detail, row["canRun"], row["issue"])
		}
	}
	reject := func(user *browser, path string, body planBody, id string, want int, message string) {
		t.Helper()
		before := trialRows321(x)
		status, v, err := user.response("POST", path, body, id)
		if err != nil {
			t.Fatal(err)
		}
		after := trialRows321(x)
		t.Log("拒办核对", path, id, status, v["code"], v["message"], before, after)
		if status != want || message != "" && v["message"] != message || len(v) != 2 || after != before || x.financialCounts() != [4]int{} {
			t.Error("拒办应同因且无结果、采用及应付", status, want, message)
		}
		if path == prepare && x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", id) != 0 {
			t.Error("拒绝准备不留回执")
		}
	}
	// Exercise both person paths before the secondary post has any trial.
	batchKey, prepareKey := foundation.NewID(), foundation.NewID()
	reject(m.clerk, batches, both, foundation.NewID(), 403, "")
	reject(m.clerk, prepare, cmd, foundation.NewID(), 403, "")
	reject(x.b, batches, both, batchKey, 422, missing)
	reject(x.b, prepare, cmd, prepareKey, 422, missing)
	x.b.call("GET", batches+"/"+batchKey, nil, "", 404)
	reject(x.b, side.term+"/trials", cmd, foundation.NewID(), 422, missing)
	if v := m.clerk.call("POST", x.term+"/trials", cmd, foundation.NewID(), 200); v["gross"] != "8000.00" {
		t.Fatal("兼岗待核不阻断主岗单算")
	}
	mapping = x.mapping(1, "")
	assertMain(x.b, nil, true)
	reject(x.b, prepare, cmd, prepareKey, 409, "扣款超过承担任职本期应计金额")
	checkDeduction := func(v planBody, want string) {
		t.Helper()
		lines, _ := v["lines"].([]any)
		n := 1
		if want == "636.36" {
			n = 2
		}
		if v["gross"] != want || v["absenceRevision"] != actual || v["status"] != "READY" || len(lines) != n || !slices.ContainsFunc(lines, func(raw any) bool {
			line := raw.(planBody)
			return line["resultItem"] == "ABSENCE" && line["displayAmount"] == "-363.64" && line["time"].(planBody)["revision"] == actual
		}) {
			t.Fatal("实际应扣一次，六月工资不随七月变化", v["gross"], v["status"], v["absenceRevision"], len(lines))
		}
	}
	sideTrial := func(v planBody) planBody {
		t.Helper()
		rows := v["trials"].([]any)
		if len(rows) != 2 {
			t.Fatal("须保留两岗", len(rows))
		}
		for _, raw := range rows {
			if row := raw.(planBody); row["assignmentId"] == side.id {
				return row
			}
		}
		t.Fatal("联算未包含兼岗")
		return nil
	}
	checkPair := func(id string) {
		t.Helper()
		status, v, err := x.b.response("POST", batches, both, id)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("仅扣减的兼岗联算", id, status, v["message"])
		if status != 200 {
			t.Error("只有实际扣减的兼岗必须参与整人试算", status)
			return
		}
		original := sideTrial(v)
		checkDeduction(original, "-363.64")
		saved := trialRows321(x)
		for _, reply := range []planBody{x.b.call("GET", batches+"/"+id, nil, "", 200), x.b.call("POST", batches, both, id, 200)} {
			other := sideTrial(reply)
			checkDeduction(other, "-363.64")
			if other["id"] != original["id"] || saved != trialRows321(x) {
				t.Fatal("联算同键须取原号且不重复采用")
			}
		}
		t.Log("兼岗原号、带符号应计和工作台合计", original["id"], original["gross"], desk(x.b, x.id, true)["combinedGross"])
		assertMain(x.b, "7636.36", true)
		assertMain(m.clerk, nil, false)
	}
	checkPair(batchKey)
	singleKey := foundation.NewID()
	single := side.run(period, singleKey)
	checkDeduction(single, "-363.64")
	t.Log("兼岗单算、原号及应计", singleKey, single["id"], single["gross"])
	checkPair(foundation.NewID())
	reject(x.b, prepare, cmd, prepareKey, 409, "扣款超过承担任职本期应计金额")
	if side.run(period, singleKey)["id"] != single["id"] || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", actual) != 1 {
		t.Error("单算、联算共用一次实际缺勤采用")
	}
	m.clerk.call("GET", payrollAPI+"/trials/"+single["id"].(string), nil, "", 404)
	limitedKey := foundation.NewID()
	sideGrant := m.groupDuty(run, nil, sideGroup)
	if status, v, err := m.clerk.response("POST", batches, both, limitedKey); err != nil || status != 200 {
		t.Error("两组获权应可联算", status, err)
	} else {
		sideRow := sideTrial(v)
		if sideRow["gross"] != "-363.64" || sideRow["absenceRevision"] != nil {
			t.Fatal("无缺勤读不影响工资行金额")
		}
		checkHiddenDeductionBasis321(t, sideRow["lines"].([]any)[0].(planBody))
		m.revoke(sideGrant)
		m.clerk.call("GET", batches+"/"+limitedKey, nil, "", 404)
		reject(m.clerk, batches, both, limitedKey, 403, "")
		t.Log("无缺勤读的原批、工资原号、兼岗撤权后原批不可读且同键拒绝", limitedKey, sideRow["id"])
		assertMain(m.clerk, nil, false)
		m.groupDuty(run, nil, sideGroup)
	}
	// Keep a real, later M09 head. The ordinary salary remains excluded.
	exclude(sideGroup, sideCal, base, mainFixed)
	july := side.award("ADJUST", "2027-07-01", "9000", nil)
	if side.recover()["adopted"] != float64(2) {
		t.Fatal("七月起的调薪必须已采用")
	}
	removeMapping()
	x.assess226(month, "8636.36", "0")
	m.groupDuty(m.payrollRole("两岗工资准备", "payroll.seal"), nil, mainGroup, sideGroup)
	m.clerk.call("GET", absence+"&revision="+actual, nil, "", 403)
	const pending = "计薪依据待核"
	limited := func() {
		t.Helper()
		for _, detail := range []bool{false, true} {
			row := desk(m.clerk, side.id, detail)
			t.Log("七月已采用，限当前读查看六月", july["revision"], detail, row["issue"], row["canRun"])
			if row["canRun"] != false || row["issue"] != pending || row["sources"] != nil || row["blocker"] != nil || row["latest"] != nil || row["trials"] != nil || row["combinedGross"] != nil || row["runMembers"] != nil {
				t.Error("旧核定仍影响扣减，限当前读只能显示待核")
			}
		}
		assertMain(m.clerk, nil, false)
		m.clerk.call("GET", payrollAPI+"/trials/"+single["id"].(string), nil, "", 404)
		reject(m.clerk, prepare, cmd, foundation.NewID(), 403, "")
	}
	limited()
	for _, op := range []struct {
		path string
		body planBody
	}{{side.term + "/trials", cmd}, {batches, both}} {
		reject(m.clerk, op.path, op.body, foundation.NewID(), 422, pending)
		reject(x.b, op.path, op.body, foundation.NewID(), 422, missing)
	}
	reject(x.b, prepare, cmd, prepareKey, 422, missing)
	// Reading an absence does not confer access to an older salary.
	sourceRole := m.cmd(m.root, a.ManagementCommand{
		Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "兼岗缺勤读", EffectiveOn: "1900-01-01", Actions: []string{a.AbsenceRead}},
		NewScope:  &a.Definition{Kind: "scope", Name: "兼岗缺勤范围", TargetKind: a.PayrollSourceScope, TargetID: side.id},
		NewFields: &a.Definition{Kind: "fields", Name: "缺勤量", Read: []string{"quantity"}},
	}, 200)["target"].(string)
	sourceGrant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: sourceRole, ConfigID: sourceRole, Source: "duty"}, 200)["target"].(string)
	m.clerk.call("GET", absence+"&revision="+actual, nil, "", 200)
	limited()
	reject(m.clerk, side.term+"/trials", cmd, foundation.NewID(), 422, pending)
	reject(m.clerk, batches, both, foundation.NewID(), 422, pending)
	t.Log("有兼岗缺勤读、无核定历史，缺映射也只回通用待核", sourceGrant, actual)
	// Without the independent deduction a current-only operator can still run
	// the unrelated fixed earning, even without the salary mapping.
	revisionBeforeChange := actual
	noDay := confirm()
	if row := desk(m.clerk, side.id, true); row["canRun"] != true || row["issue"] != nil || row["sources"] != nil {
		t.Error("无扣减时定额应可办", row["issue"])
	}
	fixed := m.clerk.call("POST", side.term+"/trials", cmd, foundation.NewID(), 200)
	if fixed["gross"] != "1000.00" || fixed["absenceRevision"] != noDay {
		t.Fatal("有缺勤读、无核定历史，明确零仍可核定额", fixed["gross"], fixed["absenceRevision"])
	}
	actual = confirm("2027-06-15")
	mapping = x.mapping(1, "")
	for _, canRead := range []bool{true, false} {
		httpStatus := 200
		if !canRead {
			m.revoke(sourceGrant)
			httpStatus = 403
		}
		m.clerk.call("GET", absence+"&revision="+actual, nil, "", httpStatus)
		t.Log("补映射，缺核定历史，兼岗缺勤原件读取", actual, httpStatus)
		limited()
		reject(m.clerk, side.term+"/trials", cmd, foundation.NewID(), 404, "")
		reject(m.clerk, batches, both, foundation.NewID(), 404, "")
	}
	if v := m.clerk.call("GET", payrollAPI+"/trials/"+fixed["id"].(string), nil, "", 200); v["gross"] != "1000.00" || v["absenceRevision"] != nil {
		t.Fatal("收回缺勤读后原定额可见，缺勤修订须隐藏")
	}
	full := side.run(period, foundation.NewID())
	checkDeduction(full, "636.36")
	m.clerk.call("GET", payrollAPI+"/trials/"+full["id"].(string), nil, "", 404)
	prepared := x.b.call("POST", prepare, cmd, prepareKey, 200)
	checkDeduction(sideTrial(prepared), "636.36")
	assertMain(x.b, "8636.36", true)
	if prepared["grossCents"] != float64(863636) || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", actual) != 1 {
		t.Error("新缺勤一份采用，准备两岗应计 8636.36", prepared["grossCents"])
	}
	history := m.grant(m.role("basepay.history", "enterprise", m.enterprise), side.id, "duty", nil)
	if row := desk(m.clerk, side.id, true); row["canRun"] != true || row["issue"] != nil {
		t.Error("有核定历史读且映射完整，应可办理", row["issue"])
	}
	clipped := m.clerk.call("POST", side.term+"/trials", cmd, foundation.NewID(), 200)
	if clipped["gross"] != "636.36" || clipped["absenceRevision"] != nil {
		t.Fatal("核定历史权不扩张缺勤读权", clipped["gross"])
	}
	for _, raw := range clipped["lines"].([]any) {
		if line := raw.(planBody); line["resultItem"] == "ABSENCE" {
			checkHiddenDeductionBasis321(t, line)
		}
	}
	m.revoke(history)
	limited()
	old := x.b.call("GET", payrollAPI+"/trials/"+single["id"].(string)+"/replay", nil, "", 200)
	if old["gross"] != "-363.64" || old["absenceRevision"] != revisionBeforeChange || x.financialCounts() != [4]int{} {
		t.Fatal("旧扣减可重演且不产生正式结果")
	}
	t.Log("六月零缺勤、定额原号、实际缺勤、全权试算、准备、历史读试算、旧号重演", noDay, fixed["id"], actual, full["id"], prepared["id"], clipped["id"], old["gross"])

	// June 15 still needs a deduction. From June 16 the other calendar
	// includes ordinary pay as well, using the same historical salary.
	exclude(mainGroup, mainCal, sideFixed)
	// Correct an existing assignment period. A prospective transfer is
	// only permitted at the start of a payroll month.
	split := x.b.call("POST", side.term+"/membership", planBody{"from": "2027-06-16", "correct": true, "expectedVersion": sideMembership["revision"], "shares": []planBody{{"groupId": mainGroup["id"], "percent": "100"}}}, foundation.NewID(), 200)
	removeMapping()
	sourceGrant = m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: sourceRole, ConfigID: sourceRole, Source: "duty"}, 200)["target"].(string)
	m.clerk.call("GET", absence+"&revision="+actual, nil, "", 200)
	t.Log("六月兼岗分段、缺勤读、六月及七月核定", split["revision"], sourceGrant, june["revision"], july["revision"])
	limited()
	verifyMapping := func(user *browser, message string) {
		t.Helper()
		reject(user, side.term+"/trials", cmd, foundation.NewID(), 422, message)
		reject(user, batches, both, foundation.NewID(), 422, message)
	}
	verifyMapping(m.clerk, pending)
	const dated = "2027-06-16 · " + missing
	verifyMapping(x.b, dated)
	history = m.grant(m.role("basepay.history", "enterprise", m.enterprise), side.id, "duty", nil)
	verifyMapping(m.clerk, dated)
	m.revoke(history)
	m.revoke(sourceGrant)
	verifyMapping(m.clerk, pending)
}

func TestPayrollSharesAndStopPeriods129(t *testing.T) {
	t.Run("DeductionOnly", checkOnlyAbsencePost321)
	x := newPayrollNamed(t, "MONTH", "321 归属份额与分段停止")
	const day = "2027-04-01"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	groupA, groupB := x.payGroup("129-SHARE-A", "CALENDAR", 10), x.payGroup("129-SHARE-B", "CALENDAR", 15)
	shares := func(from, previous, eligibility string) planBody {
		return x.b.call("POST", x.term+"/membership", planBody{"from": from, "expectedVersion": previous, "basis": "实际发薪份额",
			"shares": []planBody{{"groupId": groupA["id"], "percent": "60", "eligibility": eligibility}, {"groupId": groupB["id"], "percent": "40"}}}, foundation.NewID(), 200)
	}
	member := shares("2026-11-01", "", "")
	calendar := x.memberCalendar(groupA, "2027-04", "", "", "")
	x.memberCalendar(groupB, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	for _, subject := range []string{x.b.subject, m.account} {
		grantCalculationRole(m, subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA, groupB)
		grantCalculationRole(m, subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, groupA, groupB)
	}
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, groupA, groupB)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, groupA, groupB)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, groupA, groupB)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	m.grant(m.role("basepay", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, groupA, groupB)
	base, percent := foundation.NewID(), foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": groupA["definitionId"], "from": day, "elements": []planBody{
		{"id": base, "code": "SHARE-BASE-129", "name": "普通份额基数", "method": "FIXED", "proration": "NONE", "amount": "100"},
		{"id": percent, "code": "SHARE-RATIO-129", "name": "归组后比例", "method": "PERCENTAGE", "proration": "NONE", "percent": "10",
			"bases": []planBody{{"elementId": base, "scope": "FULL_PERIOD"}}},
	}}, foundation.NewID(), 200)
	const inputPath = payrollAPI + "/inputs"
	input := func(cal planBody, at, directive string) planBody {
		cmd := planBody{"entryKey": foundation.NewID(), "directive": directive, "target": planBody{"assignmentId": x.id,
			"periodId": cal["periodId"], "calendarId": cal["id"], "elementId": base, "businessAt": at}}
		if directive == "ADD" {
			cmd["value"] = planBody{"amount": "30"}
		}
		return x.b.call("POST", inputPath, cmd, foundation.NewID(), 200)
	}
	input(calendar, "2027-04-10", "ADD")
	trial := x.run(calendar["periodId"].(string), foundation.NewID())
	ratios := map[string]string{}
	for _, raw := range trial["lines"].([]any) {
		line := raw.(planBody)
		if line["resultItem"] == "SHARE-RATIO-129" {
			ratios[line["member"].(planBody)["group"].(planBody)["id"].(string)] = line["displayAmount"].(string)
		}
	}
	if ratios[groupA["id"].(string)] != "9.00" || ratios[groupB["id"].(string)] != "4.00" || trial["gross"] != "8143.00" {
		t.Fatal("归组 A 的手工 30 只计一次，后续 10% 为 A 9、B 4", ratios, trial["gross"])
	}
	member = x.b.call("POST", x.term+"/membership", planBody{"from": "2027-04-16", "expectedVersion": member["revision"], "correct": true,
		"shares": []planBody{{"groupId": groupA["id"], "percent": "40"}, {"groupId": groupB["id"], "percent": "60"}}}, foundation.NewID(), 200)
	swapped := x.run(calendar["periodId"].(string), foundation.NewID())
	type part struct{ from, until, amount string }
	amounts := map[string][]part{}
	for _, raw := range swapped["lines"].([]any) {
		line := raw.(planBody)
		if line["resultItem"] == "SHARE-RATIO-129" {
			group := line["member"].(planBody)["group"].(planBody)["id"].(string)
			amounts[group] = append(amounts[group], part{line["from"].(string), line["until"].(string), line["displayAmount"].(string)})
		}
	}
	// Only A on April 10 receives the 30 addition. The ordinary shares are
	// A 30 + 20 and B 20 + 30. Never redistribute the addition across dates.
	want := func(early, late string) []part {
		return []part{{day, "2027-04-16", early}, {"2027-04-16", "2027-05-01", late}}
	}
	if len(amounts) != 2 || !slices.Equal(amounts[groupA["id"].(string)], want("6.00", "2.00")) || !slices.Equal(amounts[groupB["id"].(string)], want("2.00", "3.00")) || swapped["gross"] != "8143.00" {
		t.Fatal("10 日附加 30 只进入甲组前段，甲 6+2、乙 2+3", amounts, swapped["gross"])
	}
	t.Log("归组交换、两段比例行、毛薪", swapped["id"], amounts, swapped["gross"])
	shares("2027-05-01", member["revision"].(string), "BASE_ONLY")
	middle := x.memberCalendar(groupA, "2027-05", "", "", "")
	x.memberCalendar(groupB, "2027-05", "", "", "")
	period := middle["periodId"].(string)
	sett := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	x.b.call("POST", sett, planBody{"from": "2027-05-16", "eligibilityOverride": true}, foundation.NewID(), 200)
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	var checked []foundation.Period
	store.InputPolicy.PreviewSubmit = func(_ context.Context, _ a.Guard, _, _ string, rec payrollpg.InputPolicyFact, fields []string) (a.Decision, error) {
		if rec.Input.Directive != "STOP" || !slices.Equal(fields, []string{"inputOperation"}) {
			t.Fatal("每一确切停止范围应单独送同一合法字段组合", rec.Input.Directive, fields)
		}
		checked = append(checked, rec.Span)
		return a.Decision{Allowed: true}, nil
	}
	selection := planBody{"periodId": period, "businessAt": "2027-05-20", "directive": "STOP"}
	targetPath := inputPath + "/target-query"
	neutral := x.b.call("POST", targetPath, selection, "", 200)
	if neutral["total"] == float64(0) || len(checked) != 0 {
		t.Fatal("未选截止前只应有获权中性目标")
	}
	for _, raw := range neutral["items"].([]any) {
		if len(raw.(planBody)["directives"].([]any)) != 0 {
			t.Fatal("中性目标不可直接送交停止")
		}
	}
	selection["stopUntil"] = ""
	x.b.call("POST", targetPath, selection, "", 200)
	if len(checked) == 0 || !slices.Contains(checked, foundation.Period{From: "2027-05-01", Until: "2027-06-01"}) {
		t.Fatal("明确无截止才可核真实整期范围", checked)
	}
	checked = nil
	selection["stopUntil"] = "2027-05-22"
	x.b.call("POST", targetPath, selection, "", 200)
	if len(checked) == 0 || !slices.Contains(checked, foundation.Period{From: "2027-05-20", Until: "2027-05-22"}) {
		t.Fatal("指定日期重取半开停止范围", checked)
	}
	store.InputPolicy.PreviewSubmit = nil
	add := input(middle, "2027-05-20", "ADD")
	withAdd := x.run(period, foundation.NewID())
	stop := input(middle, "2027-05-20", "STOP")
	stopKey := foundation.NewID()
	stopped := x.run(period, stopKey)
	if withAdd["gross"] != "8074.00" || stopped["gross"] != "8044.00" {
		t.Fatal("下半月已获准的一次停止应挡下同日 30 元并保留另一组", withAdd["gross"], stopped["gross"])
	}
	path := payrollAPI + "/trials/" + stopped["id"].(string)
	current := m.clerk.call("GET", path, nil, "", 200)
	if !slices.ContainsFunc(current["calculationDecisions"].([]any), func(raw any) bool {
		decision := raw.(planBody)
		return decision["inputRevision"] == stop["revision"] && decision["outcome"] == "STOPPED" && decision["from"] == "2027-05-16"
	}) {
		t.Fatal("停止的真实适用段应从开启资格覆盖日生效", current["calculationDecisions"])
	}
	x.b.call("POST", inputPath+"/"+stop["id"].(string)+"/withdrawals", planBody{"expectedRevision": stop["revision"]}, foundation.NewID(), 200)
	checkStop := func(status int) {
		t.Helper()
		for _, endpoint := range []string{path, path + "/replay"} {
			v := m.clerk.call("GET", endpoint, nil, "", status)
			if status == 404 {
				if v["id"] != nil || v["gross"] != nil || v["calculationDecisions"] != nil || v["lines"] != nil {
					t.Fatal("已撤停止依据仍对无历史权用户可见")
				}
			} else if v["gross"] != "8044.00" || !slices.ContainsFunc(v["calculationDecisions"].([]any), func(raw any) bool {
				item := raw.(planBody)
				return item["inputRevision"] == stop["revision"] && item["outcome"] == "STOPPED" && item["from"] == "2027-05-16"
			}) {
				t.Fatal("恢复历史权后没有按原版列出无金额行的停止判定")
			}
		}
	}
	beforeHistory := trialRows321(x)
	checkStop(404)
	history := m.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	checkStop(200)
	m.revoke(history)
	checkStop(404)
	m.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	checkStop(200)
	receiptURL := payrollAPI + "/trial-receipts/" + stopKey
	denied := func(b *browser) {
		t.Helper()
		v := b.call("GET", receiptURL, nil, "", 404)
		if v["id"] != nil || v["lines"] != nil || v["gross"] != nil || v["calculationDecisions"] != nil {
			t.Fatal("他人或失权原经办仍有原试算内容")
		}
	}
	denied(m.clerk)
	x.setHistory228(false)
	denied(x.b)
	x.setHistory228(true)
	receipt := x.b.call("GET", receiptURL, nil, "", 200)
	if receipt["id"] != stopped["id"] || receipt["gross"] != "8044.00" {
		t.Fatal("按原申请号未取回原停止结果")
	}
	for _, raw := range receipt["lines"].([]any) {
		calc, _ := raw.(planBody)["calculation"].(planBody)
		if calc["inputRevision"] == stop["revision"] {
			t.Fatal("停止原件产生了金额行")
		}
	}
	if old := x.b.call("GET", path+"/replay", nil, "", 200); old["gross"] != "8044.00" {
		t.Fatal("有历史权仍可重演已撤停止原件", old["gross"])
	}
	if trialRows321(x) != beforeHistory {
		t.Fatal("查回或重演增加了试算原件")
	}
	t.Log("原经办撤历史和他人查申请号均404，恢复历史按原号取8044，停止无金额行，查回和重演无新增")
	if latest := x.run(period, foundation.NewID()); latest["gross"] != "8074.00" {
		t.Fatal("撤去停止后重新采用该笔附加", latest["gross"])
	}
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputAmount"}, groupA)
	zero := input(middle, "2027-05-21", "ZERO")
	list := m.clerk.call("GET", inputPath+"?periodId="+period, nil, "", 200)
	for _, raw := range list["items"].([]any) {
		row := raw.(planBody)
		if row["id"] == zero["id"] && row["actions"] != nil {
			t.Fatal("只获金额更正的账号在算零原件没有可执行更正", row)
		}
		if row["id"] == add["id"] && !slices.Contains(row["actions"].([]any), any("correct")) {
			t.Fatal("同一获权金额行应可更正", row)
		}
	}
	withoutOther := x.memberCalendar(groupA, "2027-06", "", "", "")
	dayQuery := planBody{"periodId": withoutOther["periodId"], "businessAt": "2027-06-20", "directive": "STOP"}
	choices := x.b.call("POST", targetPath, dayQuery, "", 200)
	if choices["total"] == float64(0) || slices.ContainsFunc(choices["items"].([]any), func(raw any) bool {
		return raw.(planBody)["calendarId"] != withoutOther["id"]
	}) {
		t.Fatal("其他组尚未发布本月日历时，仍可选已发布的实际 A 日历", choices)
	}
	x.b.call("POST", inputPath, planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": "2027-06-21",
		"target": planBody{"assignmentId": x.id, "periodId": withoutOther["periodId"], "calendarId": withoutOther["id"], "elementId": base, "businessAt": "2027-06-20"}}, foundation.NewID(), 200)
	t.Logf("60/40 原号 %v，期中交换份额 %v，附加 %v，停止原号 %v，以 %v 保留两版",
		trial["id"], swapped["id"], add["revision"], stopped["id"], stop["revision"])
}

func TestPayrollLiveInputAccess129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 二批一次输入")
	const day, month = "2027-04-01", "2027-04"
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	mainGroup := x.payGroup("129-B", "CALENDAR", 10)
	sideGroup := x.payGroup("129-A", "CALENDAR", 11)
	mainCalendar := x.memberCalendar(mainGroup, month, "", "", "")
	sideCalendar := x.memberCalendar(sideGroup, month, "", "", "")
	period := mainCalendar["periodId"].(string)
	x.membership(mainGroup, "2026-11-01", "主岗任用", "")
	sideMember := side.b.call("POST", side.term+"/membership", planBody{"from": day, "basis": "兼岗任用", "shares": []planBody{{"groupId": sideGroup["id"], "percent": "100", "eligibility": "BASE_ONLY"}}}, foundation.NewID(), 200)
	grant, allowance := newAllowance226(side, "EXCLUDED-129", "仅常规资格采用的津贴", "180", "MONTH", "ASSIGNMENT", "MEAL", day)
	m := newQueryManager(x.f, x.sample.bu)
	jobRole := m.role("employment", "enterprise", m.enterprise)
	m.grant(jobRole, x.id, "duty", nil)
	m.grant(jobRole, side.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, mainGroup, sideGroup)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, mainGroup, sideGroup)
	readFields := []string{"inputTarget", "inputOperation", "inputAmount"}
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, readFields, nil, sideGroup)
	readGrant := grantCalculationRole(m, m.account, a.PayrollInputRead, readFields, nil, sideGroup)
	element := foundation.NewID()
	manual := planBody{"id": element, "code": "MANUAL-129", "name": "一次收入", "method": "FIXED", "proration": "NONE", "amount": "100", "months": []int{5}}
	program := x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": mainGroup["definitionId"], "from": day,
		"elements": []planBody{manual},
	}, foundation.NewID(), 200)
	const inputs = payrollAPI + "/inputs"
	checkChoices := func(canSubmit bool) {
		t.Helper()
		entries := m.clerk.call("GET", inputs+"/access", nil, "", 200)
		if entries["read"] != true || entries["submit"] != canSubmit || len(entries["periods"].([]any)) != 1 {
			t.Fatal("首次输入前，读权独立打开已发布工资期", entries)
		}
		choices := m.clerk.call("POST", inputs+"/target-query", planBody{"periodId": period, "businessAt": "2027-04-20", "directive": "ADD"}, "", 200)
		items := choices["items"].([]any)
		if choices["total"] != float64(1) || len(items) != 1 {
			t.Fatal("只可选实际已授的 A 组兼岗", choices)
		}
		choice := items[0].(planBody)
		if choice["assignmentId"] != side.id || choice["calendarId"] != sideCalendar["id"] || choice["calendarRevision"] != sideCalendar["revision"] {
			t.Fatal("首次输入候选按具体任职、日历及确切修订", choice)
		}
		directives := choice["directives"].([]any)
		if !canSubmit && (len(directives) != 0 || choice["valueForms"] != nil) {
			t.Fatal("只读候选不得开放送交形状", choice)
		}
		if canSubmit && (!slices.Equal(directives, []any{"ADD"}) || !slices.Equal(choice["valueForms"].([]any), []any{"AMOUNT"})) {
			t.Fatal("独立的真实送交权只开放实际获权的完整金额形状", choice)
		}
	}
	checkChoices(false)
	submitGrant := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, sideGroup)
	checkChoices(true)
	m.clerk.call("GET", payrollAPI+"/workbench?period="+period, nil, "", 403)
	target := planBody{"assignmentId": side.id, "periodId": period, "calendarId": sideCalendar["id"], "elementId": element, "businessAt": "2027-04-20"}
	other := maps.Clone(target)
	other["assignmentId"], other["calendarId"] = x.id, mainCalendar["id"]
	newEntry := func(target planBody) planBody {
		return planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": "30"}}
	}
	m.clerk.call("POST", inputs, newEntry(other), foundation.NewID(), 403)
	if count := x.f.scalar("SELECT count(*) FROM payroll.once_input_revision"); count != 0 {
		t.Fatal("另一组直交产生了输入修订", count)
	}
	request := foundation.NewID()
	form := newEntry(target)
	x.declare226(x.sample.entity, "withholding")
	original := inputHandover327(m, x.sample.entity, sideGroup, form, request, submitGrant)
	submitGrant = grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, sideGroup)
	id, revision := original["id"].(string), original["revision"].(string)
	m.revoke(submitGrant)
	checkChoices(false)
	m.clerk.call("POST", inputs, form, request, 403)
	m.clerk.call("POST", inputs, newEntry(target), foundation.NewID(), 403)
	if receipt := m.clerk.call("GET", inputs+"/receipts/submit/"+request, nil, "", 200); receipt["revision"] != revision {
		t.Fatal("只撤送交权须保持现权查回已有原件", receipt)
	}
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != 1 || x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt") != 1 {
		t.Fatal("只撤送交后，同号及新申请均不得新增修订和回执")
	}
	side.b.call("POST", side.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	sett := payrollAPI + "/payers/" + x.sample.entity + "/eligibility-override"
	conf := x.b.call("POST", sett, planBody{"from": day, "eligibilityOverride": true}, foundation.NewID(), 200)
	x.b.call("GET", sett+"/revisions/"+conf["revision"].(string), nil, "", 200)
	mainDesk := payrollAPI + "/workbench?period=" + period + "&assignment=" + x.id
	readMain := func() planBody { return x.b.call("GET", mainDesk, nil, "", 200)["terms"].([]any)[0].(planBody) }
	if got := readMain()["runMembers"].([]any); len(got) != 2 || !slices.Contains(got, any(side.id)) {
		t.Fatal("合法附加应使仅有被排除津贴的兼岗进入当期范围", got)
	}
	batchKey := foundation.NewID()
	both := planBody{"assignments": []string{x.id, side.id}, "periodId": period}
	batch := x.b.call("POST", payrollAPI+"/trial-batches", both, batchKey, 200)
	originals := map[string]string{}
	for _, raw := range batch["trials"].([]any) {
		trial := raw.(planBody)
		originals[trial["assignmentId"].(string)] = trial["id"].(string)
	}
	if len(originals) != 2 || originals[x.id] == "" || originals[side.id] == "" || originals[x.id] == originals[side.id] {
		t.Fatal("双岗应分别获得工资原号", originals)
	}
	if got := readMain()["combinedGross"]; got != "8030.00" {
		t.Fatal("主兼岗应合计 8030.00", got)
	}
	// A fixed addition with no salary, day rate or quantity rule never
	// observes absence as a wage input, even if a clerk later confirms zero.
	zero := side.b.call("POST", "/api/v1/worktime/assignments/"+side.id+"/absence?month="+month, planBody{"days": 0, "dates": []string{}}, foundation.NewID(), 200)
	adoptions := func() int {
		return x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", zero["revision"])
	}
	fixed := x.b.call("GET", payrollAPI+"/trials/"+originals[side.id], nil, "", 200)
	combined := readMain()["combinedGross"]
	t.Log("仅固定附加，零缺勤、主兼原号、原号状态、兼岗、合计、采用数", zero["revision"], originals[x.id], fixed["id"], fixed["status"], fixed["gross"], combined, adoptions())
	if fixed["status"] != "READY" || fixed["gross"] != "30.00" || combined != "8030.00" || adoptions() != 0 {
		t.Fatal("未使用的缺勤不应让固定附加或整人合计失效")
	}
	receipt := x.passiveTrial326(payrollAPI + "/trial-batches/" + batchKey)
	for _, raw := range receipt["trials"].([]any) {
		trial := raw.(planBody)
		if trial["status"] != "READY" || trial["id"] != originals[trial["assignmentId"].(string)] {
			t.Fatal("原双岗回执受无关缺勤影响", trial["id"], trial["status"])
		}
	}
	baseRead := m.role("basepay", "enterprise", m.enterprise)
	m.grant(baseRead, x.id, "duty", nil)
	m.grant(baseRead, side.id, "duty", nil)
	wageRead := grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, mainGroup, sideGroup)
	readCurrentOnly := func(want string) {
		t.Helper()
		row := m.clerk.call("GET", mainDesk, nil, "", 200)["terms"].([]any)[0].(planBody)
		if row["combinedGross"] != want || row["history"] != false {
			t.Fatal("有当期双岗工资读权时，合计不应要求历史权", row)
		}
	}
	readCurrentOnly("8030.00")
	// A column enabled by one row must not supply a sibling's history.
	primaryHistory := m.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	writes := trialRows321(x)
	checkDesk := func(url string, count int) {
		t.Helper()
		desk := m.clerk.call("GET", url, nil, "", 200)
		rows := desk["terms"].([]any)
		if len(rows) != count || (count == 2 && desk["showHistory"] != true) {
			t.Fatal("双岗历史列未按已授权范围显示", desk)
		}
		for _, item := range rows {
			row := item.(planBody)
			primary := row["assignmentId"] == x.id
			if !primary && row["assignmentId"] != side.id {
				t.Fatal("混合页出现其他任职", row["assignmentId"])
			}
			if primary {
				latest, _ := row["latest"].(planBody)
				if latest["id"] != originals[x.id] || latest["gross"] != "8000.00" {
					t.Fatal("主岗最近工资必须是本批自己的原号", latest)
				}
			}
			if row["combinedGross"] != "8030.00" || row["history"] != primary || (row["latest"] != nil) != primary || (row["trials"] != nil) != (primary && count == 1) {
				t.Fatal("同页历史权必须逐岗判断", row)
			}
		}
	}
	checkDesk(payrollAPI+"/workbench?period="+period, 2)
	checkDesk(mainDesk, 1)
	checkDesk(payrollAPI+"/workbench?period="+period+"&assignment="+side.id, 1)
	readSide := payrollAPI + "/trials/" + originals[side.id]
	m.clerk.call("GET", readSide, nil, "", 200)
	m.revoke(wageRead)
	onlyMain := grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, mainGroup)
	lone := m.clerk.call("GET", payrollAPI+"/workbench?period="+period, nil, "", 200)
	if lone["total"] != float64(1) || lone["terms"].([]any)[0].(planBody)["assignmentId"] != x.id {
		t.Fatal("撤兼岗金额读后只可见主岗", lone)
	}
	allowed := m.clerk.call("GET", mainDesk, nil, "", 200)["terms"].([]any)[0].(planBody)
	if allowed["combinedGross"] != nil || allowed["runMembers"] != nil || allowed["latest"].(planBody)["id"] != originals[x.id] {
		t.Fatal("实际计薪的另一岗失权时不得返回整人合计或部分和", allowed)
	}
	m.clerk.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+side.id, nil, "", 404)
	m.clerk.call("GET", readSide, nil, "", 404)
	m.revoke(onlyMain)
	wageRead = grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, mainGroup, sideGroup)
	checkDesk(payrollAPI+"/workbench?period="+period, 2)
	m.clerk.call("GET", readSide, nil, "", 200)
	t.Log("同页主岗有历史，兼岗仅当期，单撤兼岗金额再恢复", originals[x.id], originals[side.id])
	m.revoke(primaryHistory)
	if trialRows321(x) != writes {
		t.Fatal("混合历史权工作台读取不得写入")
	}
	x.declare226(x.sample.entity, "contribution")
	checkBoth := func() {
		t.Helper()
		x.assess226(month, "8030", "0")
		key := foundation.NewID()
		current := x.b.call("POST", payrollAPI+"/trial-batches", both, key, 200)
		prepared := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, foundation.NewID(), 200)
		for _, result := range []planBody{current, prepared} {
			gross := map[string]any{}
			for _, raw := range result["trials"].([]any) {
				v := raw.(planBody)
				gross[v["assignmentId"].(string)] = v["gross"]
				if v["assignmentId"] == side.id && v["absenceRevision"] != nil {
					t.Fatal("兼岗批算及候选不取未用缺勤", v["id"])
				}
			}
			if len(gross) != 2 || gross[x.id] != "8000.00" || gross[side.id] != "30.00" || prepared["grossCents"] != float64(803000) || adoptions() != 0 {
				t.Fatal("双岗批算及候选", gross, prepared["grossCents"], adoptions())
			}
		}
		t.Log("固定附加原批、复算批、候选、合计分", batchKey, key, prepared["id"], prepared["grossCents"])
	}
	checkBoth()
	old := side.run(period, foundation.NewID())
	if old["gross"] != "30.00" || old["absenceRevision"] != nil || adoptions() != 0 {
		t.Fatal("兼岗只计合法输入，不应带出无关缺勤", old)
	}
	correctGrant := grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputAmount"}, sideGroup)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, sideGroup)
	correct := planBody{"expectedRevision": revision, "target": target, "directive": "ADD", "value": planBody{"amount": "40"}}
	key := foundation.NewID()
	updated := m.clerk.call("POST", inputs+"/"+id+"/revisions", correct, key, 200)
	newTrial := side.run(period, foundation.NewID())
	comparison := x.b.call("GET", payrollAPI+"/trials/"+newTrial["id"].(string)+"/comparison?previousTrialId="+old["id"].(string), nil, "", 200)
	if !slices.ContainsFunc(comparison["rows"].([]any), func(raw any) bool {
		row := raw.(planBody)
		before, beforeOK := row["before"].(planBody)
		after, afterOK := row["current"].(planBody)
		return beforeOK && afterOK && before["inputId"] == id && after["inputId"] == id &&
			before["inputRevision"] == revision && after["inputRevision"] == updated["revision"] && row["difference"] == "10.00"
	}) {
		t.Fatal("两版获权对账应带确切的同份输入与不同修订", comparison)
	}
	m.revoke(correctGrant)
	m.clerk.call("POST", inputs+"/"+id+"/revisions", correct, key, 403)
	m.clerk.call("GET", inputs+"/receipts/correct/"+key, nil, "", 200)
	m.clerk.call("POST", inputs+"/"+id+"/withdrawals", planBody{"expectedRevision": updated["revision"]}, foundation.NewID(), 200)
	if got := readMain()["combinedGross"]; got != "8000.00" {
		t.Fatal("撤去最后有效输入后当期合计应为主岗 8000.00", got)
	}
	readCurrentOnly("8000.00")
	sideDesk := payrollAPI + "/workbench?period=" + period + "&assignment=" + side.id
	checkCurrentOnly := func() {
		t.Helper()
		row := m.clerk.call("GET", sideDesk, nil, "", 200)["terms"].([]any)[0].(planBody)
		if row["assignmentId"] != side.id || row["issue"] != "工资期内没有有效工资输入" || row["history"] != false ||
			row["canRun"] != false || row["runAllowed"] != false || row["runMembers"] != nil || row["combinedGross"] != nil ||
			row["latest"] != nil || row["trials"] != nil || row["eligibility"] != nil || row["sources"] != nil {
			t.Fatal("仅当期可读的兼岗应保留无输入提示，不得带旧原件、金额或同人办理", row)
		}
	}
	checkCurrentOnly()
	m.clerk.call("GET", payrollAPI+"/trials/"+old["id"].(string), nil, "", 404)
	if gross := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)["gross"]; gross != "30.00" {
		t.Fatal("兼岗原试算应仍可重演", gross)
	}
	x.assess226(month, "8000", "0")
	candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, foundation.NewID(), 200)
	if trials := candidate["trials"].([]any); len(trials) != 1 || trials[0].(planBody)["assignmentId"] != x.id {
		t.Fatal("封存候选只取实际有效的主岗", trials)
	}
	m.revoke(readGrant)
	m.clerk.call("POST", inputs, newEntry(target), foundation.NewID(), 403)
	m.clerk.call("GET", inputs+"/receipts/submit/"+request, nil, "", 404)
	if count := x.f.scalar("SELECT count(*) FROM payroll.once_input_revision"); count != 3 {
		t.Fatal("撤权后的写入或重送留下了修订", count)
	}
	side.b.call("POST", side.term+"/membership", planBody{"from": day, "expectedVersion": sideMember["revision"],
		"shares": []planBody{{"groupId": sideGroup["id"], "percent": "100", "eligibility": "REGULAR"}}}, foundation.NewID(), 200)
	adopted := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "correct", "sourceRevision": program["revision"], "id": program["id"], "expectedRevision": program["revision"], "definitionId": mainGroup["definitionId"], "from": day,
		"elements": []planBody{manual, {"id": adopted, "code": "CLOSED-CALENDAR-129", "name": "兼岗已分配月津贴", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": allowance["componentId"]}},
	}, foundation.NewID(), 200)
	x.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": sideGroup["id"], "month": month, "payDate": "",
		"expectedVersion": sideCalendar["revision"], "excludedElements": []string{adopted}}, foundation.NewID(), 200)
	x.run(period, foundation.NewID())
	if row := readMain(); row["combinedGross"] != "8000.00" || row["runMembers"] != nil || row["canRun"] != true {
		t.Fatal("已分配但被日历排除的月津贴不应让兼岗继续进入当期或阻断 8,000 合计", row)
	}
	x.b.call("POST", side.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 422)
	checkCurrentOnly()
	withdraw := maps.Clone(allowance)
	withdraw["from"], withdraw["allowanceId"], withdraw["expectedVersion"], withdraw["withdraw"] = "2027-05-01", grant["allowanceId"], grant["revision"], true
	delete(withdraw, "amount")
	x.b.call("POST", "/api/v1/compensation/assignments/"+side.id+"/allowances", withdraw, foundation.NewID(), 200)
	checkCurrentOnly()
	m.revoke(wageRead)
	grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, mainGroup)
	m.clerk.call("GET", sideDesk, nil, "", 404)
	m.clerk.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+foundation.NewID(), nil, "", 404)
	visible := m.clerk.call("GET", payrollAPI+"/workbench?period="+period, nil, "", 200)
	if rows := visible["terms"].([]any); visible["total"] != float64(1) || len(rows) != 1 || rows[0].(planBody)["assignmentId"] != x.id {
		t.Fatal("仅可读主岗时，列表及总数不得暴露已排除兼岗", visible)
	}
	t.Logf("真实授予录入 %s/%s，更正版 %v，兼岗原试算 %v，主体开关 %v，撤行后主岗候选 %v", id, revision, updated["revision"], old["id"], conf["revision"], candidate["id"])

	// The old zero now has a different coverage from the live assignment.
	// The 20th is still payable, and the allowance remains calendar-excluded.
	root := "/api/v1/assignments/" + side.id
	version := x.b.call("GET", root+"?businessAt=2027-04-20", nil, "", 200)["sourceVersion"]
	x.b.call("POST", root+"/end", planBody{"date": "2027-04-26", "meaning": "first-inactive", "notice": "合成聘期届满", "expectedSourceVersion": version}, foundation.NewID(), 200)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, sideGroup)
	again := x.b.call("POST", inputs, newEntry(target), foundation.NewID(), 200)
	row := x.b.call("GET", sideDesk, nil, "", 200)["terms"].([]any)[0].(planBody)
	if row["canRun"] != true || row["issue"] != nil {
		t.Fatal("无关缺勤的任期变化不得阻断兼岗固定附加", row["issue"])
	}
	short := side.run(period, foundation.NewID())
	if short["gross"] != "30.00" || short["absenceRevision"] != nil || adoptions() != 0 || readMain()["combinedGross"] != "8030.00" {
		t.Fatal("缩短任期后在岗日的固定附加应可计且无缺勤采用", short["gross"], short["absenceRevision"], adoptions())
	}
	t.Log("缩短任期后固定附加、试算、合计、未用缺勤采用数", again["revision"], short["id"], readMain()["combinedGross"], adoptions())
	checkBoth()
}

func checkHiddenDeductionBasis321(t *testing.T, line planBody) {
	t.Helper()
	for _, name := range []string{"time", "amount", "covered", "exact", "mapping", "appliedSteps", "adoptionId", "deliveryId", "revision", "awardId"} {
		if _, ok := line[name]; ok {
			t.Fatalf("响应不应带受限源字段 %s", name)
		}
	}
	if calendar := line["member"].(planBody)["calendar"].(planBody); calendar["denominator"] != nil || calendar["days"] != nil {
		t.Fatal("源裁剪不应留下计量日信息", calendar)
	}
}

func TestPayrollWageReadProjection129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 工资读者的无薪缺勤")
	const day, month = "2027-04-01", "2027-04"
	side := x.secondPost(day)
	x.award("FIRST", day, "3000", nil)
	side.award("FIRST", day, "2000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	otherGroup := x.payGroup("P129-OTHER", "CALENDAR", 15)
	side.memberCalendar(otherGroup, month, "", "", "")
	side.membership(otherGroup, day, "独立兼岗归属", "")
	path := "/api/v1/worktime/assignments/" + x.id + "/absence?month=" + month
	source := x.b.call("POST", path, planBody{"days": 1, "dates": []string{"2027-04-09"}}, foundation.NewID(), 200)
	first, second := x.run(period, foundation.NewID()), side.run(period, foundation.NewID())
	mainID, otherID := first["id"].(string), second["id"].(string)
	m := x.newPeriodClerk()
	grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, x.group)
	trials := payrollAPI + "/trials/"
	full := x.b.call("GET", trials+mainID, nil, "", 200)
	if full["absenceRevision"] != source["revision"] {
		t.Fatal("获权源读须能返回同一份确切缺勤修订", full["absenceRevision"])
	}
	fullLines := full["lines"].([]any)
	index := slices.IndexFunc(fullLines, func(raw any) bool { return raw.(planBody)["resultItem"] == "ABSENCE" })
	if index < 0 {
		t.Fatal("完整投影也应有无薪缺勤原行")
	}
	fullLine := fullLines[index].(planBody)
	calendar := fullLine["member"].(planBody)["calendar"].(planBody)
	if calendar["denominator"] != float64(30) || len(calendar["days"].([]any)) != 30 || fullLine["time"].(planBody)["days"] != float64(1) {
		t.Fatal("获权账号应读取实际日历及原确认量", fullLine)
	}
	verify := func(trial planBody) {
		t.Helper()
		if trial["id"] != mainID || trial["gross"] != "2900.00" || trial["absenceRevision"] != nil {
			t.Fatal("工资原件可读但缺勤引用必须裁剪", trial)
		}
		facts := trial["lines"].([]any)
		idx := slices.IndexFunc(facts, func(raw any) bool { return raw.(planBody)["resultItem"] == "ABSENCE" })
		if idx < 0 {
			t.Fatal("源裁剪后应保留工资的无薪缺勤原行", facts)
		}
		line := facts[idx].(planBody)
		if line["resultItemName"] != "无薪缺勤" || line["displayAmount"] != "-100.00" || line["originalLine"] != float64(idx+1) {
			t.Fatal("原行使用工资项目及带符号金额", line)
		}
		checkHiddenDeductionBasis321(t, line)
	}
	verify(m.clerk.call("GET", trials+mainID, nil, "", 200))
	verify(m.clerk.call("GET", trials+mainID+"/replay", nil, "", 200))
	for _, around := range [][2]string{{mainID, otherID}, {otherID, mainID}} {
		comparison := m.clerk.call("GET", trials+around[0]+"/comparison?previousTrialId="+around[1], nil, "", 200)
		verify(comparison)
		for _, name := range []string{"previousTrialId", "currentTrialId", "difference", "rows"} {
			if _, ok := comparison[name]; ok {
				t.Fatalf("单侧结果披露了另一版 %s", name)
			}
		}
	}
	t.Logf("无薪缺勤源 %v，工资原号 %s，应计 2900.00，获权工资扣减 −100.00，另一岗存在性不随双版返回", source["revision"], mainID)
}

func TestPayrollPaidAllowanceReadsRequireFullPeriod129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 工资读者的个人津贴原段")
	const firstDay = "2027-03-01"
	x.award("FIRST", firstDay, "8000", nil)
	x.mapping(1, "")
	march := x.period("2027-03", "CALENDAR")
	april := x.memberCalendar(x.group, "2027-04", "", "", "")["periodId"].(string)
	grant, command := newAllowance226(x, "ORIGINAL-129", "整月交通津贴", "300", "MONTH", "ASSIGNMENT", "ALLOWANCE", firstDay)
	marchTrial, aprilTrial := x.run(march, foundation.NewID()), x.run(april, foundation.NewID())
	marchRef := payrollAPI + "/trials/" + marchTrial["id"].(string)
	aprilRef := payrollAPI + "/trials/" + aprilTrial["id"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	m.grant(m.role("basepay", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, m.account, "payroll.read", []string{"amount"}, nil, x.group)
	for _, path := range []string{marchRef, aprilRef} {
		if view := m.clerk.call("GET", path, nil, "", 200); view["gross"] != "8300.00" {
			t.Fatal("两期原待遇有效时，金额读者均可读", view["gross"])
		}
	}

	command["from"], command["allowanceId"], command["expectedVersion"], command["withdraw"] =
		"2027-04-16", grant["allowanceId"], grant["revision"], true
	delete(command, "amount")
	withdrawal := x.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", command, foundation.NewID(), 200)
	for _, suffix := range []string{"", "/replay"} {
		if view := m.clerk.call("GET", marchRef+suffix, nil, "", 200); view["gross"] != "8300.00" {
			t.Fatal("次月撤发时仍可读取三月同额原号", view["gross"])
		}
		m.clerk.call("GET", aprilRef+suffix, nil, "", 404)
		if view := x.b.call("GET", aprilRef+suffix, nil, "", 200); view["gross"] != "8300.00" {
			t.Fatal("有历史权仍可读取和重演四月整月原号", view["gross"])
		}
	}
	checkActive := func(period string, expected planBody) {
		t.Helper()
		before := trialRows321(x)
		for _, suffix := range []string{"", "&assignment=" + x.id} {
			desk := m.clerk.call("GET", payrollAPI+"/workbench?period="+period+suffix, nil, "", 200)
			row := desk["terms"].([]any)[0].(planBody)
			if row["history"] != false || row["trials"] != nil || row["latest"] != nil || row["combinedGross"] != expected["gross"] {
				t.Fatal("只用仍覆盖原应计段的实际当期工资合计", row, expected["gross"])
			}
		}
		if trialRows321(x) != before {
			t.Fatal("受限读取不得写入")
		}
	}
	checkActive(march, marchTrial)
	checkActive(april, nil)
	current := x.run(april, foundation.NewID())
	checkActive(april, current)
	if current["gross"] != "8150.00" {
		t.Fatal("撤发后四月新试算只能计半月津贴 150 元", current["gross"])
	}
	t.Logf("津贴原修订 %v，撤发修订 %v，三月、四月及新四月原号 %v / %v / %v",
		grant["revision"], withdrawal["revision"], marchTrial["id"], aprilTrial["id"], current["id"])
	before := trialRows321(x)
	checkAllowanceLine228(t, "半月新工资", current, m.clerk.call("GET", payrollAPI+"/trials/"+current["id"].(string), nil, "", 200), "150.00", true)
	for _, url := range []string{marchRef + "/comparison?previousTrialId=" + aprilTrial["id"].(string), aprilRef + "/comparison?previousTrialId=" + marchTrial["id"].(string)} {
		visible := m.clerk.call("GET", url, nil, "", 200)
		if visible["rows"] != nil || visible["difference"] != nil || visible["previousTrialId"] != nil || visible["currentTrialId"] != nil {
			t.Fatal("单侧工资不应包含双版信息", visible["id"])
		}
		checkAllowanceLine228(t, "仅三月获权", marchTrial, visible, "300.00", true)
	}
	if trialRows321(x) != before {
		t.Fatal("部分获权的双版读取不应写入")
	}
	checkAllowanceBatch129(t, x, marchTrial, firstDay)
	checkAllowanceBasis129(t, x, m, march, firstDay, command["componentId"])
}

func checkAllowanceBatch129(t *testing.T, x *payrollCase, original planBody, day string) {
	t.Helper()
	period := original["periodId"].(string)
	side := x.secondPost(day)
	side.award("FIRST", day, "2000", nil)
	side.membership(x.group, day, "兼岗聘用", "")
	key := foundation.NewID()
	path := payrollAPI + "/trial-batches"
	command := planBody{"periodId": period, "assignments": []string{x.id, side.id}}
	main := func(batch planBody) planBody {
		t.Helper()
		trials := batch["trials"].([]any)
		if batch["submissionId"] != key || len(trials) != 2 {
			t.Fatal("两岗批回执应保留同一次申请", batch["submissionId"])
		}
		var found planBody
		for _, raw := range trials {
			row := raw.(planBody)
			if row["assignmentId"] == x.id {
				found = row
			} else if row["assignmentId"] != side.id || row["gross"] != "2000.00" || row["lines"].([]any)[0].(planBody)["revision"] == nil {
				t.Fatal("同批兼岗仍有权核当前基本工资", row["id"])
			}
		}
		if found == nil || found["gross"] != "8300.00" {
			t.Fatal("主岗仍计全月津贴", found["gross"])
		}
		return found
	}
	first := main(x.b.call("POST", path, command, key, 200))
	base := payrollAPI + "/trials/" + first["id"].(string)
	comparison := base + "/comparison?previousTrialId=" + original["id"].(string)
	checkPair := func(restricted bool) {
		t.Helper()
		value := x.b.call("GET", comparison, nil, "", 200)
		seen := 0
		for _, raw := range value["rows"].([]any) {
			row := raw.(planBody)
			old, _ := row["before"].(planBody)
			if old["displayAmount"] != "300.00" {
				continue
			}
			seen++
			now, _ := row["current"].(planBody)
			if row["change"] != "PAIRED" || row["difference"] != "0.00" || now["displayAmount"] != "300.00" ||
				old["trialId"] != original["id"] || now["trialId"] != first["id"] {
				t.Fatal("按原工资行配对，先算差额再按权限显示", row)
			}
			for _, pair := range [][2]planBody{{old, original}, {now, first}} {
				line, trial := pair[0], pair[1]
				pos := int(line["originalLine"].(float64)) - 1
				expected := trial["lines"].([]any)[pos].(planBody)
				if expected["allowance"] == nil || line["resultItem"] != expected["resultItem"] ||
					restricted && line["adoptionId"] != nil || !restricted && line["adoptionId"] != expected["adoptionId"] {
					t.Errorf("差异采用号未随来源读权变化，受限 %t，工资 %v 原行 %d 采用 %v", restricted, trial["id"], pos+1, line["adoptionId"])
				}
			}
		}
		if seen != 1 {
			t.Fatal("双版应保留一对津贴原行")
		}
	}
	before := trialRows321(x)
	checkPair(false)
	x.setHistory228(false)
	checkPair(true)
	checkAllowanceLine228(t, "批回执", first, main(x.b.call("GET", path+"/"+key, nil, "", 200)), "300.00", true)
	checkAllowanceLine228(t, "重送批算", first, main(x.b.call("POST", path, command, key, 200)), "300.00", true)
	checkAllowanceLine228(t, "重送单算", original, x.run(period, original["submissionId"].(string)), "300.00", true)
	for _, suffix := range []string{"?actions=true", "?actions=true&passive=true", "/replay"} {
		checkAllowanceLine228(t, suffix, first, x.b.call("GET", base+suffix, nil, "", 200), "300.00", true)
	}
	x.setHistory228(true)
	checkPair(false)
	checkAllowanceLine228(t, "恢复历史后批回执", first, main(x.b.call("GET", path+"/"+key, nil, "", 200)), "300.00", false)
	// Keep the primary wage readable but remove the other contributing post.
	var kind string
	var scope *string
	must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT scope_kind,scope_id::text FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.read'", x.b.subject).Scan(&kind, &scope))
	x.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action='payroll.read'", x.b.subject, x.id)
	x.b.call("GET", base, nil, "", 200)
	x.b.call("GET", path+"/"+key, nil, "", 404)
	x.b.call("POST", path, command, key, 403)
	x.f.exec("UPDATE access.subject_grant SET scope_kind=$2,scope_id=$3 WHERE principal_id=$1 AND action='payroll.read'", x.b.subject, kind, scope)
	checkAllowanceLine228(t, "恢复两岗金额后批回执", first, main(x.b.call("GET", path+"/"+key, nil, "", 200)), "300.00", false)
	if trialRows321(x) != before {
		t.Fatal("读取与重送不应增加试算、回执和采用")
	}
	t.Log("两岗批请求、原单算、批内工资、两侧差额 0.00、读与重送前后", key, original["id"], first["id"], before, trialRows321(x))
	for _, raw := range first["lines"].([]any) {
		line := raw.(planBody)
		if line["allowance"] != nil {
			t.Log("批内津贴原行、采用、实发", line["originalLine"], line["adoptionId"], line["displayAmount"])
		}
	}
}

func checkAllowanceBasis129(t *testing.T, x *payrollCase, m *queryManager, period, day string, component any) {
	t.Helper()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	item := foundation.NewID()
	cmd := planBody{"action": "create", "definitionId": x.group["definitionId"], "from": day, "elements": []planBody{
		{"id": item, "code": "TRAVEL-129", "name": "原额交通津贴", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component},
		{"id": foundation.NewID(), "code": "RELATED-129", "name": "交通津贴的百分之十", "method": "PERCENTAGE", "proration": "NONE", "percent": "10",
			"bases": []planBody{{"elementId": item, "scope": "FULL_PERIOD"}}},
		{"id": foundation.NewID(), "code": "OTHER-129", "name": "独立定额", "method": "FIXED", "proration": "NONE", "amount": "5"},
	}}
	program := x.b.call("POST", payrollAPI+"/rules", cmd, foundation.NewID(), 200)
	original := x.run(period, foundation.NewID())
	check := func(path string, trial planBody, restricted bool) {
		t.Helper()
		want := map[string]string{"BASIC": "8000.00", "TRAVEL-129": "300.00", "RELATED-129": "30.00", "OTHER-129": "5.00"}
		if trial["gross"] != "8335.00" {
			t.Fatal("交通津贴应只计一次，后序金额 30 与独立定额 5 均应保留", trial["gross"])
		}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			code := line["resultItem"].(string)
			if line["displayAmount"] != want[code] || line["originalLine"] == nil || line["resultItemName"] == "" {
				t.Fatal("规则行与实际金额不同", line)
			}
			delete(want, code)
			if code == "BASIC" {
				continue
			}
			if restricted && code != "OTHER-129" {
				checkRestrictedWageLine228(t, path, trial["id"], line)
			} else if line["calculation"] == nil || code == "TRAVEL-129" && line["allowance"] == nil {
				t.Fatalf("%s 获权规则依据丢失 %s", path, code)
			}
		}
		if len(want) > 0 {
			t.Fatal("缺工资行", want)
		}
	}
	check("原规则", original, false)
	x.setHistory228(false)
	current := x.run(period, foundation.NewID())
	check("无历史权新试算", current, true)
	before := trialRows321(x)
	x.setHistory228(true)
	stored := x.b.call("GET", payrollAPI+"/trials/"+current["id"].(string), nil, "", 200)
	check("恢复后新试算原件", stored, false)
	checkAllowanceLine228(t, "当次无历史权", stored, current, "300.00", true)
	x.setHistory228(false)
	for _, trial := range []planBody{original, stored} {
		ref := payrollAPI + "/trials/" + trial["id"].(string)
		for _, endpoint := range []string{ref, ref + "/replay", payrollAPI + "/trial-receipts/" + trial["submissionId"].(string)} {
			v := x.b.call("GET", endpoint, nil, "", 200)
			checkAllowanceLine228(t, endpoint, trial, v, "300.00", true)
			check(endpoint, v, true)
		}
	}
	if trialRows321(x) != before {
		t.Fatal("读取原额与引用不得产生试算或采用")
	}
	ref := payrollAPI + "/trials/" + current["id"].(string)
	cancelled := x.b.call("POST", ref+"/cancel", planBody{}, foundation.NewID(), 200)
	if cancelled["status"] != "CANCELLED" {
		t.Fatal("未取消指定原工资", cancelled["id"])
	}
	check("取消返回", cancelled, true)
	x.setHistory228(true)
	restored := x.b.call("GET", ref+"/replay", nil, "", 200)
	check("恢复后重演", restored, false)
	checkAllowanceLine228(t, "取消后重演", stored, restored, "300.00", false)
	t.Log("规则原版、原工资、单撤历史后新工资与采用来源恢复、两请求、读取前后", program["revision"], original["id"], current["id"], current["gross"], original["submissionId"], current["submissionId"], before, trialRows321(x))
	for _, raw := range stored["lines"].([]any) {
		line := raw.(planBody)
		t.Log("原额及后序对照，原行、项目、实发、采用", line["originalLine"], line["resultItem"], line["displayAmount"], line["adoptionId"])
	}
}

type benefitHeadFixture struct {
	b.PersonalCosts
	withdrawn *b.PersonalCost
}

func (fixture benefitHeadFixture) CurrentPersonalCosts(ctx context.Context, assignment, month string) ([]b.PersonalCost, error) {
	actual, err := fixture.PersonalCosts.CurrentPersonalCosts(ctx, assignment, month)
	if err == nil && fixture.withdrawn != nil && assignment == fixture.withdrawn.Assignment && month == fixture.withdrawn.Month {
		return []b.PersonalCost{*fixture.withdrawn}, nil
	}
	return actual, err
}

func TestPayrollBenefitDeductionAdoption129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 个人福利扣费采用")
	const day, month = "2027-04-01", "2027-04"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	groupA := x.payGroup("129-M13-A", "CALENDAR", 10)
	groupB := x.payGroup("129-M13-B", "CALENDAR", 11)
	period := x.memberCalendar(groupA, month, "", "", "")["periodId"].(string)
	x.memberCalendar(groupB, month, "", "", "")
	member := x.membership(groupA, "2026-11-01", "实际发薪归属 A", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	m := newQueryManager(x.f, x.sample.bu)
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "129 福利原件读取", EffectiveOn: "1900-01-01", Actions: []string{a.DeductionRead}},
		NewScope:  &a.Definition{Kind: "scope", Name: "福利源范围", TargetKind: a.PayrollSourceScope, TargetID: x.id},
		NewFields: &a.Definition{Kind: "fields", Name: "个人扣费", Read: []string{"deductionAmount"}},
	}, 200)["target"].(string)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: x.b.subject, Source: "duty"}, 200)
	post := x.b.call("GET", "/api/v1/assignments/"+x.id+"?businessAt=2027-04-20", nil, "", 200)
	ctx := t.Context()
	pool := x.f.runtime.Pool
	source := &benefitdb.Store{Instance: x.f.runtime.Instance}
	option := foundation.NewID()
	_, err := pool.Exec(ctx, "INSERT INTO benefits.plan_option(instance_id,id,name,period) VALUES($1,$2,'合成个人福利',daterange('2027-04-01',NULL,'[)'))",
		x.f.runtime.Instance, option)
	must(t, err)
	withinSource := func(action func(context.Context) error) {
		t.Helper()
		must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return action(dbtx.With(ctx, tx)) }))
	}
	actor := func() benefitdb.CommandActor {
		return benefitdb.CommandActor{Subject: x.b.subject, Name: "合成福利经办", Request: foundation.NewID()}
	}
	var enrollment b.Enrollment
	withinSource(func(ctx context.Context) error {
		var err error
		enrollment, err = source.ChangeEnrollment(ctx, actor(), benefitdb.EnrollmentCommand{
			Person: x.sample.person, Option: option, Effective: foundation.Period{From: day},
		})
		return err
	})
	basis := benefitdomain.AssignmentBasis{ID: x.id, Person: x.sample.person, Source: post["sourceVersion"].(string), Active: true,
		Effective: foundation.Period{From: day, Until: "2027-05-01"}}
	command := benefitdb.CostConfirmation{
		Person: x.sample.person, Enrollment: enrollment.ID, EnrollmentRevision: enrollment.Revision,
		Assignment: x.id, Month: month, BusinessAt: "2027-04-20",
		Shares: benefitdomain.CostShares{PersonalCents: 12000, EmployerCents: 8000},
	}
	confirmSource := func(in benefitdb.CostConfirmation) (cost b.PersonalCost) {
		t.Helper()
		withinSource(func(ctx context.Context) error {
			var err error
			cost, err = source.ConfirmCost(ctx, actor(), in, basis)
			return err
		})
		return
	}
	firstCost := confirmSource(command)
	benefit := func(trial planBody, group planBody, amount string) planBody {
		t.Helper()
		if trial["gross"] != "8000.00" {
			t.Fatal("个人扣费不得改变应计毛薪", trial["gross"])
		}
		lines := trial["lines"].([]any)
		idx := slices.IndexFunc(lines, func(raw any) bool { return raw.(planBody)["resultItem"] == "BENEFIT_DEDUCTION" })
		if idx < 0 {
			t.Fatal("缺少个人扣费原行", lines)
		}
		line := lines[idx].(planBody)
		member := line["member"].(planBody)
		if line["displayAmount"] != amount || member["group"].(planBody)["id"] != group["id"] {
			t.Fatal("费用原行未用确切业务日的实际归属", line)
		}
		return line["benefit"].(planBody)
	}
	prepare := func(net int) planBody {
		t.Helper()
		candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, foundation.NewID(), 200)
		if candidate["netCents"] != float64(net) {
			t.Fatalf("净额 %v 预期 %d", candidate["netCents"], net)
		}
		return candidate
	}
	first := x.run(period, foundation.NewID())
	a0 := benefit(first, groupA, "-120.00")
	r := benefit(x.run(period, foundation.NewID()), groupA, "-120.00")
	if a0["adoptionId"] != r["adoptionId"] || x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_receipt") != 1 {
		t.Fatal("同一源版及归属重送应复用接收、采用")
	}
	open120 := prepare(788000)
	closed := x.b.call("POST", x.term+"/settlement/confirm", planBody{"periodId": period, "candidateId": open120["id"]}, foundation.NewID(), 409)
	if closed["message"] != "本批新增计薪规则、一次输入及福利扣费仅作开放核对" || x.f.scalar("SELECT count(*) FROM payroll.sealed_result") != 0 {
		t.Fatal("开放福利差额不得进入正式封存", closed)
	}
	moved := x.b.call("POST", x.term+"/membership", planBody{"from": "2027-04-16", "expectedVersion": member["revision"],
		"correct": true, "shares": []planBody{{"groupId": groupB["id"], "percent": "100"}}}, foundation.NewID(), 200)
	b0 := benefit(x.run(period, foundation.NewID()), groupB, "-120.00")
	if a0["sourceReceiptId"] != b0["sourceReceiptId"] || a0["adoptionId"] == b0["adoptionId"] {
		t.Fatal("追溯归组应沿同一源接收，保留两份真实归属采用")
	}
	command.Cost, command.Expected, command.Shares.PersonalCents = firstCost.ID, firstCost.Revision, 14000
	correctedCost := confirmSource(command)
	b1 := benefit(x.run(period, foundation.NewID()), groupB, "-140.00")
	open140 := prepare(786000)
	trialPath := payrollAPI + "/trials/" + first["id"].(string) + "/replay"
	if old := benefit(x.b.call("GET", trialPath, nil, "", 200), groupA, "-120.00"); old["adoptionId"] != a0["adoptionId"] {
		t.Fatal("旧原号重演丢失原归属或采用", old)
	}
	ambiguous := x.b.call("POST", x.term+"/membership", planBody{"from": "2027-04-16", "expectedVersion": moved["revision"],
		"shares": []planBody{{"groupId": groupA["id"], "percent": "60"}, {"groupId": groupB["id"], "percent": "40"}}}, foundation.NewID(), 200)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	back := x.membership(groupA, "2027-04-16", "恢复费用业务日的唯一归属", ambiguous["revision"].(string))
	x.b.call("POST", x.term+"/membership", planBody{"from": "2027-04-21", "expectedVersion": back["revision"],
		"correct": true, "shares": []planBody{{"groupId": groupB["id"], "percent": "100"}}}, foundation.NewID(), 200)
	benefit(x.run(period, foundation.NewID()), groupA, "-140.00")
	// The consumer accepts a withdrawn head. The source write stays under E's gate.
	withdrawn := correctedCost
	withdrawn.Status, withdrawn.Revision, withdrawn.Previous, withdrawn.PersonalCents = b.CostWithdrawn, foundation.NewID(), correctedCost.Revision, nil
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	store.Benefits = benefitHeadFixture{PersonalCosts: store.Benefits, withdrawn: &withdrawn}
	without := x.run(period, foundation.NewID())
	if slices.ContainsFunc(without["lines"].([]any), func(raw any) bool { return raw.(planBody)["resultItem"] == "BENEFIT_DEDUCTION" }) {
		t.Fatal("撤回后当期不再计个人扣费", without)
	}
	t.Logf("福利源 %s，120 旧采用 %v，追溯 B 采用 %v，140 新采用 %v，开放候选 %v / %v，净差 20.00 元", firstCost.ID, a0["adoptionId"], b0["adoptionId"], b1["adoptionId"], open120["id"], open140["id"])
}

func TestPayrollWorktimeObservation129(t *testing.T) {
	testPayrollWorktimeObservation129(t, "2027-06", []string{}, "8561.00", "")
}

func TestPayrollPositiveAbsenceObservation129(t *testing.T) {
	testPayrollWorktimeObservation129(t, "2027-03", []string{"2027-03-01"}, "8213.17", "-347.83")
}

func testPayrollWorktimeObservation129(t *testing.T, month string, absenceDates []string, oldGross, deduction string) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", "321 假勤撤回和工资原号")
	from := month + "-01"
	x.award("FIRST", from, "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "WEEKDAYS")
	newAllowance226(x, "DAY-129", "出勤餐补", "25.50", "DAY", "ASSIGNMENT", "MEAL", from)

	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "只读本岗缺勤原件", EffectiveOn: "1900-01-01", Actions: []string{a.AbsenceRead}},
		NewScope:  &a.Definition{Kind: "scope", Name: "本岗缺勤范围", TargetKind: a.PayrollSourceScope, TargetID: x.id},
		NewFields: &a.Definition{Kind: "fields", Name: "本岗缺勤天数", Read: []string{"quantity"}}},
		200)["target"].(string)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}, 200)

	worktime := "/api/v1/worktime/assignments/" + x.id
	monthQuery := "?month=" + month
	absencePath, attendancePath := worktime+"/absence", worktime+"/attendance"+monthQuery
	absence := x.b.call("POST", absencePath+monthQuery, planBody{"days": len(absenceDates), "dates": absenceDates}, foundation.NewID(), 200)
	first := x.b.call("POST", attendancePath, planBody{"days": 22}, foundation.NewID(), 200)
	old := x.run(period, foundation.NewID())
	if old["gross"] != oldGross || old["absenceRevision"] != absence["revision"] {
		t.Fatal("22 天出勤及已确认缺勤须分别采用，保留工资和来源原号", old["gross"], old["absenceRevision"])
	}
	adoptionsFor := func(trial planBody, meal string, days int, withheld string) (attendanceID, absenceID string) {
		t.Helper()
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			kind, amount, quantity, target := "attendance", meal, days, &attendanceID
			switch {
			case line["resultItem"] == "ABSENCE":
				kind, amount, quantity, target = "absence", withheld, len(absenceDates), &absenceID
				if amount == "" || line["member"].(planBody)["calendar"].(planBody)["denominator"] != float64(23) {
					t.Fatal("只允许已确认的一天缺勤按 23 天日历扣减", line)
				}
			case line["allowance"] == nil:
				continue
			}
			basis, _ := line["time"].(planBody)
			id, _ := basis["adoptionId"].(string)
			if *target != "" || line["displayAmount"] != amount || basis["kind"] != kind || basis["days"] != float64(quantity) ||
				basis["revision"] != trial[kind+"Revision"] || !foundation.ValidID(id) ||
				x.f.scalar(`SELECT count(*) FROM payroll.time_adoption
					WHERE instance_id=$1 AND id=$2 AND source_revision=$3 AND kind=$4 AND assignment_id=$5`,
					x.f.instance, id, basis["revision"], kind, x.id) != 1 {
				t.Fatal("金额行须唯一并能按采用号定位对应的假勤原修订", kind, line)
			}
			*target = id
		}
		if attendanceID == "" || withheld != "" && absenceID == "" {
			t.Fatal("缺少应计的餐补或缺勤扣减", trial["lines"])
		}
		return attendanceID, absenceID
	}
	firstAdoption, absenceAdoption := adoptionsFor(old, "561.00", 22, deduction)

	previous := absence["revision"].(string)
	withdrawn := seedWithdrawnAbsence128(x.f, previous)
	for _, suffix := range []string{"", "&revision=" + withdrawn} {
		view := m.clerk.call("GET", absencePath+monthQuery+suffix, nil, "", 200)
		record := view["record"].(planBody)
		if record["revision"] != withdrawn || record["previous"] != previous || record["status"] != "withdrawn" ||
			record["days"] != nil || record["dates"] != nil || view["canConfirm"] != false {
			t.Fatal("按当前及原号读取应返回无数量的同一撤回后继，只读者不可确认", view)
		}
	}
	original := m.clerk.call("GET", absencePath+monthQuery+"&revision="+previous, nil, "", 200)["record"].(planBody)
	if original["status"] != "confirmed" || original["revision"] != previous || original["days"] != float64(len(absenceDates)) {
		t.Fatal("原确认天数应保留，显式零也可查回", original)
	}

	count := x.f.scalar("SELECT count(*) FROM payroll.trial")
	adoptions := x.f.scalar("SELECT count(*) FROM payroll.time_adoption")
	request := foundation.NewID()
	blocked := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, request, 409)
	if blocked["message"] != "缺勤确认已变化，请核对并重新确认出勤月结" ||
		x.f.scalar("SELECT count(*) FROM payroll.trial") != count || x.f.scalar("SELECT count(*) FROM payroll.time_adoption") != adoptions {
		t.Fatal("缺勤撤回后应待出勤重核，拒绝不留新试算或采用", blocked)
	}
	desk := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)
	if row := desk["terms"].([]any)[0].(planBody); row["canRun"] != false || row["issue"] != blocked["message"] {
		t.Fatal("工作台与运行应观察到同一撤回后继", row)
	}
	reconciled := x.b.call("POST", attendancePath, planBody{"days": 23, "expectedRevision": first["revision"]}, foundation.NewID(), 200)
	if reconciled["previous"] != first["revision"] || reconciled["absenceCoverage"] != withdrawn {
		t.Fatal("重新确认出勤应关联此前出勤及撤回后的缺勤修订", reconciled)
	}
	latest := x.run(period, request)
	if latest["gross"] != "8586.50" || latest["absenceRevision"] != withdrawn || latest["attendanceRevision"] != reconciled["revision"] {
		t.Fatal("重核后应使用 23 天和撤回后继", latest)
	}
	latestAdoption, _ := adoptionsFor(latest, "586.50", 23, "")
	if latestAdoption == firstAdoption || x.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", withdrawn) != 0 {
		t.Fatal("出勤新修订须另行采用，撤回的缺勤不得作为数量采用")
	}
	oldCopy := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	if oldCopy["gross"] != oldGross || oldCopy["attendanceRevision"] != first["revision"] || oldCopy["absenceRevision"] != absence["revision"] {
		t.Fatal("旧工资及原有两份确认仍可按原号重演", oldCopy)
	}
	if mealID, absenceID := adoptionsFor(oldCopy, "561.00", 22, deduction); mealID != firstAdoption || absenceID != absenceAdoption {
		t.Fatal("旧餐补与缺勤扣减须分别保留首次采用号")
	}
	if absenceAdoption != "" {
		t.Logf("缺勤扣减 %s，23 天分母，重演保留缺勤采用 %s", deduction, absenceAdoption)
	}
	newCopy := x.b.call("GET", payrollAPI+"/trials/"+latest["id"].(string)+"/replay", nil, "", 200)
	mealID, _ := adoptionsFor(newCopy, "586.50", 23, "")
	if newCopy["gross"] != "8586.50" || newCopy["absenceRevision"] != withdrawn ||
		newCopy["attendanceRevision"] != reconciled["revision"] || mealID != latestAdoption {
		t.Fatal("重确认后的工资原号须保留撤回后继、出勤修订及新采用", newCopy)
	}
	t.Logf("原缺勤确认与预置撤回后继 %v / %v，出勤确认与再确认 %v / %v，工资原号 %v / %v，出勤采用 %s / %s，餐补 561.00 → 586.50",
		absence["revision"], withdrawn, first["revision"], reconciled["revision"], old["id"], latest["id"], firstAdoption, latestAdoption)
}

func TestPayrollTrialUpgrade129(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(v string) bool { return v <= "00126" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	instance, person, period := foundation.NewID(), foundation.NewID(), foundation.NewID()
	_, err := pool.Exec(ctx, `INSERT INTO payroll.pay_period(instance_id,id,month) VALUES ($1,$2,'2027-04-01')`, instance, period)
	must(t, err)
	legacy := []p.Trial{}
	for _, in := range []struct {
		amount, gross     string
		covered, fullDays int
	}{{"8000", "8000.00", 22, 22}, {"2200", "800.00", 8, 22}} {
		post, cal, owner := foundation.NewID(), foundation.NewID(), foundation.NewID()
		trial := p.Trial{
			TrialRef: p.TrialRef{ID: foundation.NewID(), Status: "READY", Month: "2027-04"},
			PeriodID: period, CalendarID: cal, Item: "BASIC", Submission: foundation.NewID(), Assignment: post, Person: person,
			Employer: owner, Calendar: p.Calendar{ID: cal, Month: "2027-04", Basis: "WEEKDAYS", Denominator: in.fullDays},
			CalendarName: "旧工作日工资", Gross: in.gross,
			Lines: []p.Line{{Period: foundation.Period{From: "2027-04-01", Until: "2027-05-01"},
				Award: foundation.NewID(), Revision: foundation.NewID(), Delivery: foundation.NewID(), Adoption: foundation.NewID(),
				Version: 1, Component: foundation.NewID(), Currency: "CNY", Unit: "PER_MONTH", Frequency: "MONTH",
				Amount: in.amount, DisplayAmount: in.gross, Applied: []string{"原按实际工作日折算"}, Covered: in.covered, Exact: in.gross,
				Mapping: p.Mapping{Revision: foundation.NewID(), From: "1900-01-01", Item: "BASIC", Frequency: "MONTH", Factor: 1}}},
		}
		must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `WITH head AS (
 INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,status)
 VALUES($1,$2,$3,$4,$5,$6,'READY') RETURNING instance_id,id
) SELECT payroll.trial_original_store(instance_id,id,payroll.trial_allowance_inputs($7::jsonb)) FROM head`,
				instance, trial.ID, foundation.NewID(), trial.Submission, trial.Assignment, trial.PeriodID, trial)
			return err
		}))
		legacy = append(legacy, trial)
	}
	read := func() []string {
		t.Helper()
		out := make([]string, len(legacy))
		for i, trial := range legacy {
			must(t, pool.QueryRow(ctx, `SELECT payroll.trial_original_result($1,$2)::text`, instance, trial.ID).Scan(&out[i]))
		}
		return out
	}
	before := read()
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00128" })))
	if !slices.Equal(read(), before) {
		t.Fatal("到已交付 00128 后旧工资原件变化")
	}
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		if !slices.Equal(read(), before) {
			t.Fatal("新的规则、福利和日历扩展改变了既有试算原稿")
		}
	}
	t.Logf("00126 旧主岗 %s、兼岗 %s，既有采用 %s / %s，原工资 JSON 升级前后相同", legacy[0].ID, legacy[1].ID, legacy[0].Lines[0].Adoption, legacy[1].Lines[0].Adoption)
}

func TestPayrollZeroAbsenceCoverage129(t *testing.T) {
	main := newPayrollNamed(t, "MONTH", "321 常规月薪缺勤待核")
	x := main.secondPost("2027-04-01")
	main.award("FIRST", "2027-04-01", "2200", nil)
	x.award("FIRST", "2027-04-01", "8000", nil)
	main.mapping(1, "")
	main.permitPayroll()
	main.group = main.payGroup("PG-BASE", "CALENDAR", 10)
	primary := main.membership(main.group, "2026-11-01", "首次任用通知", "")
	period := main.period("2027-04", "CALENDAR")
	x.membership(main.group, "2027-04-01", "兼岗聘用", "")
	absence := "/api/v1/worktime/assignments/" + x.id + "/absence?month=2027-04"
	zero := x.b.call("POST", absence, planBody{"days": 0, "dates": []string{}}, foundation.NewID(), 200)
	full := x.run(period, foundation.NewID())
	root := "/api/v1/assignments/" + x.id
	x.b.call("POST", root+"/end", planBody{"date": "2027-04-16", "meaning": "first-inactive", "notice": "合成聘期届满", "expectedSourceVersion": x.b.call("GET", root+"?businessAt=2027-04-15", nil, "", 200)["sourceVersion"]}, foundation.NewID(), 200)
	check := func(ready bool) {
		t.Helper()
		for _, query := range []string{"", "&assignment=" + x.id, "&assignment=" + main.id} {
			rows := x.b.call("GET", payrollAPI+"/workbench?period="+period+query, nil, "", 200)["terms"].([]any)
			if len(rows) == 0 {
				t.Fatal("缺少待核或正常任职")
			}
			for _, raw := range rows {
				row := raw.(planBody)
				canRun := row["assignmentId"] == main.id || ready
				if row["canRun"] != canRun || (row["issue"] == nil) != canRun {
					t.Fatal("零缺勤也须按实际任期核对", row)
				}
				if query != "" && (row["runMembers"] != nil) != ready {
					t.Fatal("只有两岗均可办理时才能联算", row)
				}
			}
		}
	}
	check(false)
	x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, foundation.NewID(), 409)
	current := x.b.call("POST", absence, planBody{"expectedRevision": zero["revision"], "days": 0, "dates": []string{}}, foundation.NewID(), 200)
	check(true)
	half := x.run(period, foundation.NewID())
	if full["gross"] != "8000.00" || half["gross"] != "4000.00" || half["absenceRevision"] != current["revision"] || full["absenceRevision"] != zero["revision"] {
		t.Fatal("缩短任期后须采用新缺勤原件", half)
	}
	t.Logf("零缺勤 %v→%v，月薪 %v→%v", zero["revision"], current["revision"], full["id"], half["id"])
	checkStoppedMapping321(t, main, primary)
}

func checkStoppedMapping321(t *testing.T, x *payrollCase, primary planBody) {
	t.Helper()
	const start = "2027-06-01"
	side := x.additionalGradedPost(start, x.grade)
	side.award("FIRST", start, "8000", nil)
	secondary := side.membership(x.group, start, "六月兼岗", "")
	second := x.payGroup("PG-SHARE", "CALENDAR", 15)
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt="+start, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")["id"].(string)
	m := x.newPeriodClerk()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group, second)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group, second)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group, second)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group, second)
	element := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": start, "elements": excludedSalaryElements321(element, component)[:1]}, foundation.NewID(), 200)
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	checkStoppedMonth321(t, x, side, component, element, "2027-06", nil)

	// Put the later restart first in both original allocations. The other
	// calendar already needs the same mapping five days earlier.
	for i, post := range []*payrollCase{x, side} {
		previous := []planBody{primary, secondary}[i]
		shares := []planBody{{"groupId": x.group["id"], "percent": "60"}, {"groupId": second["id"], "percent": "40"}}
		next := x.b.call("POST", post.term+"/membership", planBody{"from": "2027-09-01", "expectedVersion": previous["revision"], "basis": "九月两组计薪", "shares": shares}, foundation.NewID(), 200)
		t.Log("双日历归属", post.id, next["revision"])
	}
	x.mapOn("2027-09-01", "BASIC", 1, "")
	checkStoppedMonth321(t, x, side, component, element, "2027-09", second)
}

func checkStoppedMonth321(t *testing.T, x, side *payrollCase, component, element, month string, second planBody) {
	t.Helper()
	start, cut := month+"-01", month+"-16"
	cal := x.memberCalendar(x.group, month, "", "", "")
	period := cal["periodId"].(string)
	type stopWindow struct {
		calendar planBody
		until    string
	}
	stops := []stopWindow{{cal, cut}}
	mainGross, sideGross, total, cents := "1100.00", "4000.00", "5100", 510000
	if second != nil {
		other := x.memberCalendar(second, month, "", "", "")
		stops = []stopWindow{{cal, month + "-21"}, {other, cut}}
		// 60% × 10/30 + 40% × 15/30 = 40% of each original salary.
		mainGross, sideGross, total, cents = "880.00", "3200.00", "4080", 408000
	}
	cmd := planBody{"periodId": period}
	both := planBody{"periodId": period, "assignments": []string{x.id, side.id}}
	const batches = payrollAPI + "/trial-batches"
	prepare := x.term + "/settlement/prepare"
	original := map[string]planBody{}
	for _, post := range []*payrollCase{x, side} {
		zero := x.b.call("POST", "/api/v1/worktime/assignments/"+post.id+"/absence?month="+month, planBody{"days": 0, "dates": []string{}}, foundation.NewID(), 200)
		original[post.id] = post.run(period, foundation.NewID())
		t.Log(month, "任职、零缺勤、原工资、原额", post.id, zero["revision"], original[post.id]["id"], original[post.id]["gross"])
		for _, window := range stops {
			target := planBody{"assignmentId": post.id, "periodId": period, "calendarId": window.calendar["id"], "elementId": element, "businessAt": start}
			stop := x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": window.until, "target": target}, foundation.NewID(), 200)
			t.Log(month, "停止", window.calendar["id"], window.until, stop["revision"])
		}
	}
	x.assess226(month, total, "0")
	path := payrollAPI + "/mappings"
	mapping := x.b.call("GET", path+"?componentId="+component+"&purpose=BASE_PAY", nil, "", 200)["records"].([]any)[0].(planBody)
	x.b.call("POST", path, planBody{"componentId": component, "purpose": "BASE_PAY", "item": "BASIC", "from": mapping["from"], "frequency": "MONTH", "factor": 1, "expectedRevision": mapping["revision"], "delete": true}, foundation.NewID(), 200)
	issue := cut + " · 缺少生效日适用的工资项目映射"
	for _, query := range []string{"", "&assignment=" + x.id, "&assignment=" + side.id} {
		rows := x.b.call("GET", payrollAPI+"/workbench?period="+period+query, nil, "", 200)["terms"].([]any)
		if len(rows) == 0 {
			t.Fatal("停止后仍有普通应计段")
		}
		for _, raw := range rows {
			row := raw.(planBody)
			t.Log(month, "工作台", query, row["assignmentId"], row["issue"])
			if row["canRun"] != false || row["issue"] != issue || row["combinedGross"] != nil || row["runMembers"] != nil {
				t.Error("只须补停止结束后的映射", row["issue"])
			}
		}
	}
	reject := func(url string, body planBody) string {
		t.Helper()
		key, before := foundation.NewID(), trialRows321(x)
		v := x.b.call("POST", url, body, key, 422)
		after := trialRows321(x)
		t.Log(month, "拒办", url, key, v["message"], before, after)
		if v["code"] != "M10_INPUT" || v["message"] != issue || before != after || x.financialCounts() != [4]int{} {
			t.Error("拒办须提示实际首个普通应计日且不落库", v["message"])
		}
		return key
	}
	singleKey := reject(side.term+"/trials", cmd)
	batchKey := reject(batches, both)
	prepareKey := reject(prepare, cmd)
	x.b.call("GET", payrollAPI+"/trial-receipts/"+singleKey, nil, "", 404)
	x.b.call("GET", batches+"/"+batchKey, nil, "", 404)
	if x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", prepareKey) != 0 {
		t.Error("不可留成功准备回执")
	}
	repaired := x.mapOn(cut, "BASIC", 1, "")
	single := side.run(period, singleKey)
	batch := x.b.call("POST", batches, both, batchKey, 200)
	prepared := x.b.call("POST", prepare, cmd, prepareKey, 200)
	saved := trialRows321(x)
	if single["gross"] != sideGross || prepared["grossCents"] != float64(cents) {
		t.Fatal("只补16日起，按各份额实际恢复日计薪", total, single["gross"], prepared["grossCents"])
	}
	for _, reply := range []planBody{batch, prepared, x.b.call("POST", batches, both, batchKey, 200)} {
		rows := reply["trials"].([]any)
		if len(rows) != 2 {
			t.Fatal("两岗均有后段应计")
		}
		for _, raw := range rows {
			row := raw.(planBody)
			id := row["assignmentId"].(string)
			want := map[string]string{x.id: mainGross, side.id: sideGross}[id]
			if row["gross"] != want || row["status"] != "READY" || row["absenceRevision"] != original[id]["absenceRevision"] {
				t.Error("只计普通项恢复段，保留零缺勤", row["gross"], row["status"])
			}
		}
	}
	for id, prior := range original {
		replay := x.b.call("GET", payrollAPI+"/trials/"+prior["id"].(string)+"/replay", nil, "", 200)
		if replay["gross"] != prior["gross"] || replay["absenceRevision"] != prior["absenceRevision"] {
			t.Error("旧工资按原件重演", id, replay["gross"])
		}
	}
	if side.run(period, singleKey)["id"] != single["id"] || x.b.call("POST", prepare, cmd, prepareKey, 200)["id"] != prepared["id"] || saved != trialRows321(x) {
		t.Error("原申请重办只写一次")
	}
	t.Log(month, "补映射、单、批、准备及合计分", repaired["revision"], single["id"], batchKey, prepared["id"], prepared["grossCents"])
	if second != nil {
		// Both shares pay 20% of the original salary, over different days.
		for _, raw := range batch["trials"].([]any) {
			row := raw.(planBody)
			want := map[string]string{x.id: "440.00", side.id: "1600.00"}[row["assignmentId"].(string)]
			lines := row["lines"].([]any)
			if len(lines) != 2 {
				t.Fatal("两份额应分别恢复", len(lines))
			}
			for _, window := range stops {
				if !slices.ContainsFunc(lines, func(raw any) bool {
					line := raw.(planBody)
					calendar := line["member"].(planBody)["calendar"].(planBody)
					return calendar["id"] == window.calendar["id"] && line["from"] == window.until &&
						line["until"] == "2027-10-01" && line["displayAmount"] == want
				}) {
					t.Error("须按本日历的实际恢复日和份额计薪", row["id"], window.until, want)
				}
			}
			t.Log(month, "两份额工资、各行金额、合计", row["id"], want, row["gross"])
		}
		return
	}
	// Only the ordinary earning was stopped. June 15 would still need its own mapping.
	actual := x.b.call("POST", "/api/v1/worktime/assignments/"+side.id+"/absence?month="+month, planBody{"expectedRevision": original[side.id]["absenceRevision"], "days": 1, "dates": []string{"2027-06-15"}}, foundation.NewID(), 200)
	pending := trialRows321(x)
	denial := x.b.call("POST", side.term+"/trials", cmd, foundation.NewID(), 422)
	if denial["message"] != "缺少生效日适用的工资项目映射" || pending != trialRows321(x) {
		t.Error("前段独立扣减仍须按15日取映射", denial["message"])
	}
	// Two disjoint ordinary windows on the primary post. A later problem
	// on June 21 must not overwrite the earlier June 16 diagnosis.
	later := x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": foundation.NewID(), "directive": "STOP", "stopUntil": "2027-06-21", "target": planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": element, "businessAt": "2027-06-20"}}, foundation.NewID(), 200)
	x.b.call("POST", path, planBody{"componentId": component, "purpose": "BASE_PAY", "item": "BASIC", "from": cut, "frequency": "MONTH", "factor": 1, "expectedRevision": repaired["revision"], "delete": true}, foundation.NewID(), 200)
	row := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	t.Log("前段缺勤、拒因、主岗二次停止、首个待补日", actual["revision"], denial["message"], later["revision"], row["issue"])
	if row["issue"] != issue {
		t.Error("后续可计段不能覆盖首个缺口", row["issue"])
	}
	reject(x.term+"/trials", cmd)
}
