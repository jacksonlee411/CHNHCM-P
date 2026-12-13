//go:build integration

package bootstrap_test

import (
	"cmp"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

const (
	inputs321 = payrollAPI + "/inputs"
	start321  = "2027-04-01"
	middle321 = "2027-04-16"
	day321    = "2027-04-20"
)

type unitPayroll321 struct {
	*payrollCase
	clerk    *queryManager
	g, cal   planBody
	periodID string
}

func newUnitPayroll321(t *testing.T, label string) *unitPayroll321 {
	t.Helper()
	u, _ := newUnitPayrollFrom321(t, label, start321)
	return u
}

func newUnitPayrollFrom321(t *testing.T, label, first string) (*unitPayroll321, planBody) {
	t.Helper()
	return unitPayrollCase321(newPayrollNamed(t, "MONTH", label), start321, first)
}

func unitPayrollCase321(x *payrollCase, award, first string) (*unitPayroll321, planBody) {
	x.t.Helper()
	x.award("FIRST", award, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	g := x.payGroup("MEASURE-321", "CALENDAR", 10)
	member := x.membership(g, first, "主岗计薪", "")
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g)
	fields := []string{"inputOperation", "inputAmount", "inputRate", "quantity", "inputUnit"}
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, append(fields, "inputTarget"), nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, fields, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputWithdraw, nil, nil, g)
	return &unitPayroll321{payrollCase: x, clerk: m, g: g, cal: cal, periodID: cal["periodId"].(string)}, member
}

func (u *unitPayroll321) rule(previous planBody, from string, expected int, elements ...planBody) planBody {
	u.t.Helper()
	req := planBody{"action": "create", "definitionId": u.g["definitionId"], "from": from, "elements": elements}
	if previous != nil {
		req["id"], req["expectedRevision"] = previous["id"], previous["revision"]
		req["action"] = "insert"
		if previous["from"] == from {
			req["action"], req["sourceRevision"] = "correct", previous["revision"]
		}
	}
	return u.b.call("POST", ruleAPI, req, foundation.NewID(), expected)
}

func (u *unitPayroll321) wage() planBody {
	plan := u.b.call("GET", plans210+"/"+u.plan+"/on-date?businessAt="+day321, nil, "", 200)
	component := component210(plan["record"].(planBody), "BASIC")
	return planBody{"id": foundation.NewID(), "code": "BASIC-321", "name": "核定原额", "method": "ADOPTED_AMOUNT", "sourceComponentId": component["id"], "proration": "CALENDAR", "unit": "DAY"}
}

func (u *unitPayroll321) entry(item planBody, day, directive string, value planBody) planBody {
	target := planBody{"calendarId": u.cal["id"], "periodId": u.periodID, "assignmentId": u.id, "elementId": item["id"], "businessAt": day}
	return planBody{"entryKey": foundation.NewID(), "target": target, "directive": directive, "value": value}
}

func (u *unitPayroll321) trial(gross string) planBody {
	u.t.Helper()
	v := u.run(u.periodID, foundation.NewID())
	if v["gross"] != gross {
		u.t.Fatalf("试算 %v，应为 %s，原号 %v", v["gross"], gross, v["id"])
	}
	return v
}

func (u *unitPayroll321) replay(v planBody) {
	u.t.Helper()
	rows := trialRows321(u.payrollCase)
	got := u.b.call("GET", payrollAPI+"/trials/"+v["id"].(string)+"/replay", nil, "", 200)
	if got["gross"] != v["gross"] || !reflect.DeepEqual(got["lines"], v["lines"]) || trialRows321(u.payrollCase) != rows {
		u.t.Fatal("原号重演须保持旧行和金额且不新增", v["id"])
	}
}

func (u *unitPayroll321) pending() {
	u.t.Helper()
	u.pendingStatus321(422)
}

func (u *unitPayroll321) pendingStatus321(status int) {
	u.t.Helper()
	checkBasisDesk321(u.t, u.payrollCase, u.periodID, false)
	rows := trialRows321(u.payrollCase)
	u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), status)
	if trialRows321(u.payrollCase) != rows {
		u.t.Fatal("待核试算留下记录")
	}
}

func (u *unitPayroll321) counts() [3]int {
	return [3]int{u.f.scalar("SELECT count(*) FROM payroll.once_input"), u.f.scalar("SELECT count(*) FROM payroll.once_input_revision"), u.f.scalar("SELECT count(*) FROM payroll.once_input_receipt")}
}

func requireUnitProgram321(t *testing.T, input, rule planBody) {
	t.Helper()
	if input["unitProgramId"] != rule["id"] || input["unitProgramRevision"] != rule["revision"] {
		t.Fatalf("输入 %v 受理规则为 %v/%v，预期 %v/%v", input["id"], input["unitProgramId"], input["unitProgramRevision"], rule["id"], rule["revision"])
	}
}

func inputOriginal321(v planBody) string {
	return inputs321 + "/" + v["id"].(string) + "/revisions/" + v["revision"].(string)
}

func manual321(unit string) planBody { return planBody{"rate": "25.50", "units": "8", "unit": unit} }

func TestPayrollManualUnitTrial321(t *testing.T) {
	u := newUnitPayroll321(t, "321 量价受理版、计薪版与原采用")
	item := u.wage()
	v1 := u.rule(nil, start321, 200, item)
	exclude := func(elements []any, previous planBody) planBody {
		return u.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": u.g["id"], "month": "2027-04", "payDate": "", "expectedVersion": previous["revision"], "excludedElements": elements}, foundation.NewID(), 200)
	}
	// Before the first trial no historical result can keep this row visible.
	closed := exclude([]any{item["id"]}, u.cal)
	checkTrialDesk321(t, u.payrollCase, u.periodID, "工资期内没有有效工资输入")
	u.cal = exclude([]any{}, closed)
	t.Log("首算前日历全排除及恢复", u.id, u.periodID, closed["revision"], u.cal["revision"])
	license := func() planBody {
		return rulePreview(u.b, u.g["definitionId"].(string), start321, start321, "correct", v1["revision"].(string), 200)
	}
	initial := license()
	if initial["allowed"] != true || initial["expectedRevision"] != v1["revision"] {
		t.Fatal("原规则许可", initial)
	}
	invalid := maps.Clone(item)
	invalid["unit"] = " \t "
	counts, details := ruleCounts(u.payrollCase), u.f.scalar("SELECT count(*) FROM payroll.calculation_rule")
	u.rule(v1, start321, 422, invalid)
	if after := license(); after["allowed"] != true || after["expectedRevision"] != initial["expectedRevision"] {
		t.Fatal("草稿内容不影响维护许可和原并发头", after)
	}
	u.rule(v1, start321, 409, item)
	if ruleCounts(u.payrollCase) != counts || details != u.f.scalar("SELECT count(*) FROM payroll.calculation_rule") {
		t.Fatal("空白单位和原样还原不能写新规则")
	}
	request := foundation.NewID()
	data := u.entry(item, day321, "OVERRIDE", manual321("DAY"))
	saved := u.b.call("POST", inputs321, data, request, 200)
	requireUnitProgram321(t, saved, v1)
	item["unit"] = "HOUR"
	v2 := u.rule(v1, start321, 200, item)
	u.pending()
	item["unit"] = "DAY"
	v3 := u.rule(v2, start321, 200, item)
	for _, got := range []planBody{
		u.b.call("GET", inputOriginal321(saved), nil, "", 200),
		u.b.call("GET", inputs321+"/receipts/submit/"+request, nil, "", 200),
		u.b.call("POST", inputs321, data, request, 200),
	} {
		requireUnitProgram321(t, got, v1)
		if got["revision"] != saved["revision"] || got["value"].(planBody)["unit"] != "DAY" {
			t.Fatal("未试算的输入仍须按受理版查回")
		}
	}
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	before := u.trial("204.00")
	if !slices.ContainsFunc(before["lines"].([]any), func(raw any) bool {
		trace, _ := raw.(planBody)["calculation"].(planBody)
		return trace["programRevision"] == v3["revision"] && trace["inputRevision"] == saved["revision"]
	}) {
		t.Fatal("首次试算应采用 V3 和首版输入")
	}
	withdraw := func(input planBody) planBody {
		return u.b.call("POST", inputs321+"/"+input["id"].(string)+"/withdrawals", planBody{"expectedRevision": input["revision"]}, foundation.NewID(), 200)
	}
	withdrawn := withdraw(saved)
	requireUnitProgram321(t, withdrawn, v1)
	u.replay(before)
	u.trial("8000.00")
	second := u.b.call("POST", inputs321, u.entry(item, day321, "OVERRIDE", manual321("DAY")), foundation.NewID(), 200)
	requireUnitProgram321(t, second, v3)
	old := u.trial("204.00")
	delete(item, "unit")
	clear := u.rule(v3, start321, 200, item)
	u.pending()
	u.replay(old)
	available := u.b.call("POST", inputs321+"/target-query", planBody{"directive": "ADD", "businessAt": day321, "periodId": u.periodID}, "", 200)
	if available["total"] != float64(1) {
		t.Fatal("清空后仍可按金额办理", available)
	}
	option := available["items"].([]any)[0].(planBody)
	if option["units"] != nil || !reflect.DeepEqual(option["valueForms"], []any{"AMOUNT"}) {
		t.Fatal("清空后不得列量价", option)
	}
	// An excluded input cannot make an otherwise available trial pending.
	excluded := exclude([]any{item["id"]}, u.cal)
	checkTrialDesk321(t, u.payrollCase, u.periodID, "工资期内没有有效工资输入")
	control := u.rule(clear, start321, 200, item, fixed321("ACTIVE-321", "100"))
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	only := u.trial("100.00")
	u.rule(control, start321, 200, item)
	exclude([]any{}, excluded)
	u.replay(only)
	u.pending()
	rows := u.counts()
	u.b.call("POST", inputs321, u.entry(item, day321, "ADD", manual321("DAY")), foundation.NewID(), 422)
	if u.counts() != rows {
		t.Fatal("清空后旧量价不得通过")
	}
	requireUnitProgram321(t, withdraw(second), v3)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	after := u.trial("8000.00")
	u.replay(before)
	t.Log("受理 V1、V2、首算 V3、原输入、原请求、试算204、撤行沿V1、清空、旧算、恢复8000、排除后仅余100", v1["revision"], v2["revision"], v3["revision"], saved["revision"], request, before["id"], withdrawn["revision"], clear["revision"], old["id"], after["id"], only["id"])
}

func fixed321(code, amount string) planBody {
	return planBody{"id": foundation.NewID(), "code": code, "name": "普通固定额" + code, "method": "FIXED", "proration": "CALENDAR", "amount": amount, "unit": "DAY"}
}

func TestPayrollOrdinaryUnitWindows321(t *testing.T) {
	u := newUnitPayroll321(t, "321 普通实例与手工单位的不同日期")
	base := u.wage()
	large, small := fixed321("MONTH-321", "100"), fixed321("CENTS-321", "2.47")
	large["proration"] = "NONE"
	percent := planBody{"id": foundation.NewID(), "code": "BASIS-321", "name": "基本工资一成", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "unit": "DAY", "bases": []planBody{{"elementId": base["id"], "scope": "FULL_PERIOD"}}}
	items := []planBody{base, large, small, percent}
	v1 := u.rule(nil, start321, 200, items...)
	before := u.trial("8902.47")
	original := u.b.call("POST", inputs321, u.entry(large, day321, "OVERRIDE", planBody{"amount": "80"}), foundation.NewID(), 200)
	requireUnitProgram321(t, original, nil)
	covered := u.trial("8882.47")
	for _, e := range items {
		e["unit"] = "HOUR"
	}
	v2 := u.rule(v1, middle321, 200, items...)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	still := u.trial("8882.47")
	u.b.call("POST", inputs321+"/"+original["id"].(string)+"/withdrawals", planBody{"expectedRevision": original["revision"]}, foundation.NewID(), 200)
	continuous := u.trial("8902.47")
	labels := map[any]string{v1["revision"]: "DAY", v2["revision"]: "HOUR"}
	for _, raw := range continuous["lines"].([]any) {
		row := raw.(planBody)
		if row["componentId"] == large["id"] {
			revision := row["calculation"].(planBody)["programRevision"]
			if labels[revision] == "" || row["displayAmount"] != "50.00" {
				t.Fatal("两版各自的普通金额", row)
			}
			delete(labels, revision)
		}
	}
	if len(labels) != 0 {
		t.Fatal("普通实例丢失日期来源")
	}
	refs := map[any]any{}
	for _, part := range []struct {
		day, unit, bad string
		version        planBody
	}{
		{"2027-04-10", "DAY", "HOUR", v1}, {day321, "HOUR", "DAY", v2},
	} {
		prev := u.counts()
		u.b.call("POST", inputs321, u.entry(large, part.day, "ADD", manual321(part.bad)), foundation.NewID(), 422)
		if u.counts() != prev {
			t.Fatal("前后错用单位不应记账")
		}
		input := u.b.call("POST", inputs321, u.entry(large, part.day, "ADD", manual321(part.unit)), foundation.NewID(), 200)
		requireUnitProgram321(t, input, part.version)
		refs[input["revision"]] = part.version["revision"]
	}
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	measured := u.trial("9310.47")
	for _, raw := range measured["lines"].([]any) {
		trace, _ := raw.(planBody)["calculation"].(planBody)
		if revision := trace["inputRevision"]; revision != nil {
			if refs[revision] != trace["programRevision"] {
				t.Fatal("手工行没有取业务日版本", trace)
			}
			delete(refs, revision)
		}
	}
	if len(refs) > 0 {
		t.Fatal("缺手工行", refs)
	}
	for _, v := range []planBody{before, covered, still, continuous, measured} {
		u.replay(v)
	}
	t.Log("16日仅单位变化，前后版、整月覆盖、8902.47、8882.47、换版后覆盖、撤行、附加两笔", v1["revision"], v2["revision"], original["revision"], before["id"], covered["id"], still["id"], continuous["id"], measured["id"])
}

func TestPayrollHalfPeriodOverride321(t *testing.T) {
	u := newUnitPayroll321(t, "321 实际普通覆盖在规则合并后守原段")
	item := fixed321("PART-321", "100")
	v1 := u.rule(nil, start321, 200, item)
	item["amount"], item["unit"] = "120", "HOUR"
	v2 := u.rule(v1, middle321, 200, item)
	override := func(day, amount string, status int) planBody {
		return u.b.call("POST", inputs321, u.entry(item, day, "OVERRIDE", planBody{"amount": amount}), foundation.NewID(), status)
	}
	first := override("2027-04-10", "60", 200)
	second := override(day321, "80", 200)
	only := u.b.call("POST", inputs321+"/target-query", planBody{
		"periodId": u.periodID, "businessAt": day321, "directive": "OVERRIDE",
	}, "", 200)["items"].([]any)[0].(planBody)
	if !reflect.DeepEqual(only["overrideTargets"], []any{second["overrideTarget"]}) || only["overrideOptions"] != nil ||
		!reflect.DeepEqual(only["directives"], []any{"OVERRIDE"}) || !reflect.DeepEqual(only["valueForms"], []any{"AMOUNT", "RATE_UNITS"}) ||
		!reflect.DeepEqual(only["units"], []any{"HOUR"}) {
		t.Fatal("真实单号沿用原行能力", only)
	}
	if first["overrideTarget"] == second["overrideTarget"] {
		t.Fatal("真实价格变化需要两个不同的普通实例")
	}
	prior := u.trial("8140.00")
	item["amount"] = "100"
	joined := u.rule(v2, middle321, 200, item)
	current := u.trial("8140.00")
	remove := func(input planBody) {
		u.b.call("POST", inputs321+"/"+input["id"].(string)+"/withdrawals", planBody{"expectedRevision": input["revision"]}, foundation.NewID(), 200)
	}
	remove(first)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	one := u.trial("8130.00")
	counts := u.counts()
	override("2027-04-10", "90", 409)
	if counts != u.counts() {
		t.Fatal("全月与原后半月重叠不得新增")
	}
	m := u.clerk
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, u.g)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputAmount"}, u.g)
	path := inputs321 + "/" + second["id"].(string) + "/revisions"
	draft := planBody{"amount": "70"}
	q := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "OVERRIDE", "inputId": second["id"], "expectedRevision": second["revision"]}
	proposal := planBody{"value": draft}
	q["draft"] = proposal
	query := func() planBody {
		t.Helper()
		result := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)
		if result["total"] != float64(1) {
			t.Fatal("更正实际候选", result)
		}
		return result["items"].([]any)[0].(planBody)
	}
	for _, explicit := range []bool{false, true} {
		if explicit {
			proposal["overrideTarget"] = second["overrideTarget"]
		}
		option := query()
		if !reflect.DeepEqual(option["changedFields"], []any{"inputAmount"}) || !slices.Contains(option["overrideTargets"].([]any), second["overrideTarget"]) {
			t.Fatal("只能变金额，不能默改目标", option)
		}
		ids := option["overrideTargets"].([]any)
		opts, _ := option["overrideOptions"].([]any)
		if len(ids) != 2 || len(opts) != 2 || !slices.Contains(ids, first["overrideTarget"]) {
			t.Fatal("整月和原后半月均须按号可辨认", option)
		}
		for i, id := range ids {
			from := start321
			if id == second["overrideTarget"] {
				from = middle321
			}
			want := planBody{"overrideTarget": id, "purpose": "ORDINARY", "from": from, "until": "2027-05-01"}
			if !reflect.DeepEqual(opts[i], want) {
				t.Fatal("更正按原段区分，不附首送能力", opts[i], want)
			}
		}
	}
	body := planBody{"target": second["target"], "directive": "OVERRIDE", "expectedRevision": second["revision"], "value": draft, "overrideTarget": second["overrideTarget"]}
	corrected := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	if corrected["id"] != second["id"] || corrected["overrideTarget"] != second["overrideTarget"] || u.f.scalar("SELECT count(*) FROM payroll.once_input_revision WHERE revision=$1 AND applies=daterange('2027-04-16','2027-05-01','[)')", corrected["revision"]) != 1 {
		t.Fatal("原位更正丢失原段", corrected)
	}
	same := u.trial("8120.00")
	body["expectedRevision"], q["expectedRevision"] = corrected["revision"], corrected["revision"]
	body["overrideTarget"], proposal["overrideTarget"] = first["overrideTarget"], first["overrideTarget"]
	if got := query(); got["changedFields"] != nil {
		t.Fatal("单改金额不能扩至整月", got)
	}
	counts = u.counts()
	m.clerk.call("POST", path, body, foundation.NewID(), 403)
	if counts != u.counts() {
		t.Fatal("无目标权扩段不得写")
	}
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, u.g)
	if got := query(); !reflect.DeepEqual(got["changedFields"], []any{"inputTarget"}) {
		t.Fatal("全段重核", got)
	}
	expanded := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	entire := u.trial("8070.00")
	remove(expanded)
	newOne := override("2027-04-10", "90", 200)
	last := u.trial("8090.00")
	for _, v := range []planBody{prior, current, one, same, entire, last} {
		u.replay(v)
	}
	t.Log("两段改为连续，原后半月、更正、整月、更办，8140、8130、8120、8070、8090", joined["revision"], second["revision"], corrected["revision"], expanded["revision"], newOne["revision"], current["id"], one["id"], same["id"], entire["id"], last["id"])
}

func TestPayrollManualUnitAccess321(t *testing.T) {
	u := newUnitPayroll321(t, "321 只获单位更正和撤读")
	m := u.clerk
	item := fixed321("ACCESS-321", "100")
	v1 := u.rule(nil, start321, 200, item)
	read := func(fields ...string) string {
		return grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, u.g)
	}
	read("inputOperation", "inputTarget")
	unitRead := read("inputUnit")
	values := read("inputRate", "quantity")
	rules := grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g)
	unitWrite := grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputUnit"}, u.g)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, u.g)
	create := func() planBody {
		return u.b.call("POST", inputs321, u.entry(item, day321, "ADD", manual321("DAY")), foundation.NewID(), 200)
	}
	current := func(input planBody, can bool) planBody {
		t.Helper()
		page := m.clerk.call("GET", inputs321+"?inputId="+input["id"].(string), nil, "", 200)
		row := page["items"].([]any)[0].(planBody)
		actions, _ := row["actions"].([]any)
		t.Log("量价输入号、修订、期望可改与实际动作", input["id"], input["revision"], can, actions)
		if !slices.Contains(actions, "withdraw") {
			t.Fatal("更正和撤行应分开判定", actions)
		}
		if slices.Contains(actions, "correct") != can {
			t.Error("列表更正动作不符", actions, can)
		}
		return row
	}
	preview := func(input, value planBody) planBody {
		t.Helper()
		q := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "ADD", "inputId": input["id"], "expectedRevision": input["revision"]}
		if value != nil {
			q["draft"] = planBody{"value": value}
		}
		result := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)
		if result["total"] != float64(1) {
			t.Fatal("实际任职和项目候选", result)
		}
		return result["items"].([]any)[0].(planBody)
	}
	change := func(input, value planBody, key string, status int) planBody {
		t.Helper()
		body := planBody{"expectedRevision": input["revision"], "directive": "ADD", "target": input["target"], "value": value}
		return m.clerk.call("POST", inputs321+"/"+input["id"].(string)+"/revisions", body, key, status)
	}
	one, two := create(), create()
	aligned := func(input planBody, value planBody) {
		t.Helper()
		before := u.counts()
		current(input, false)
		got := preview(input, value)
		if got["changedFields"] != nil || len(got["directives"].([]any)) != 0 {
			t.Fatal("原单位无需更正", got)
		}
		change(input, value, foundation.NewID(), 409)
		if u.counts() != before {
			t.Fatal("相同单位不得增加修订")
		}
	}
	aligned(one, manual321("DAY"))
	change(one, manual321("HOUR"), foundation.NewID(), 422)
	if u.counts() != [3]int{2, 2, 2} {
		t.Fatal("规则尚未变更，不得写入异单位", u.counts())
	}
	item["unit"] = "HOUR"
	v2 := u.rule(v1, start321, 200, item)
	u.pending()
	stop := u.entry(item, day321, "STOP", nil)
	delete(stop, "value")
	suppressed := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.trial("8000.00")
	u.b.call("POST", inputs321+"/"+suppressed["id"].(string)+"/withdrawals", planBody{"expectedRevision": suppressed["revision"]}, foundation.NewID(), 200)
	u.pending()
	requireUnitProgram321(t, current(one, true), v1)
	checkOffer := func(input, value planBody) {
		t.Helper()
		for _, draft := range []planBody{nil, value} {
			v := preview(input, draft)
			if !reflect.DeepEqual(v["units"], []any{"HOUR"}) || !reflect.DeepEqual(v["availableForms"], []any{"RATE_UNITS"}) {
				t.Fatal("更正只列本次单位", v)
			}
			if draft != nil && (!reflect.DeepEqual(v["changedFields"], []any{"inputUnit"}) || !reflect.DeepEqual(v["directives"], []any{"ADD"})) {
				t.Fatal("拟改字段只应有单位", v)
			}
		}
	}
	request := foundation.NewID()
	newValue := manual321("HOUR")
	checkOffer(one, newValue)
	updated := change(one, newValue, request, 200)
	requireUnitProgram321(t, updated, v2)
	aligned(updated, newValue)
	if updated["id"] != one["id"] || updated["previousRevision"] != one["revision"] || updated["value"].(planBody)["unit"] != "HOUR" {
		t.Fatal("单位更正补后继", updated)
	}
	receipt := inputs321 + "/receipts/correct/" + request
	requireUnitProgram321(t, m.clerk.call("GET", receipt, nil, "", 200), v2)
	old := m.clerk.call("GET", inputOriginal321(one), nil, "", 200)
	if old["value"].(planBody)["unit"] != "DAY" {
		t.Fatal("旧单位不变")
	}
	requireUnitProgram321(t, old, v1)
	m.revoke(unitWrite)
	current(two, false)
	counts := u.counts()
	if got := preview(two, newValue); got["changedFields"] != nil || len(got["directives"].([]any)) != 0 {
		t.Fatal("单撤单位更正后不可办", got)
	}
	change(two, newValue, foundation.NewID(), 403)
	m.revoke(values)
	m.revoke(unitRead)
	qRead := read("quantity")
	qWrite := grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"quantity"}, u.g)
	qOnly := planBody{"units": "9"}
	for _, input := range []planBody{two, updated} {
		got := current(input, input["id"] == updated["id"])
		if v := got["value"].(planBody); len(v) != 1 || v["units"] != "8" || got["unitProgramId"] != nil {
			t.Fatal("只读数量不应披露单位或受理规则", got)
		}
	}
	if got := preview(updated, qOnly); !reflect.DeepEqual(got["changedFields"], []any{"quantity"}) || got["units"] != nil {
		t.Fatal("原位数量可改而单位不披露", got)
	}
	for _, draft := range []planBody{nil, qOnly, {"units": "9", "unit": "HOUR"}} {
		option := preview(two, draft)
		if option["units"] != nil || option["availableForms"] != nil || option["changedFields"] != nil || len(option["directives"].([]any)) != 0 {
			t.Fatal("隐藏单位已失配，不应可办", option)
		}
	}
	change(two, qOnly, foundation.NewID(), 422)
	change(two, planBody{"units": "9", "unit": "HOUR"}, foundation.NewID(), 403)
	if u.counts() != counts {
		t.Fatal("失权或猜填不得新增修订")
	}
	more := change(updated, qOnly, foundation.NewID(), 200)
	restored := change(more, planBody{"units": "8"}, foundation.NewID(), 200)
	if !reflect.DeepEqual(more["value"], qOnly) || !reflect.DeepEqual(restored["value"], planBody{"units": "8"}) {
		t.Fatal("只回可见数量", more, restored)
	}
	t.Log("仅数量读改、恢复", more["revision"], restored["revision"])
	m.revoke(qWrite)
	m.revoke(qRead)
	read("inputUnit")
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputUnit"}, u.g)
	partial := planBody{"unit": "HOUR"}
	checkOffer(two, partial)
	if v := current(two, true)["value"].(planBody); len(v) != 1 || v["unit"] != "DAY" {
		t.Fatal("旧原件只显示单位", v)
	}
	next := change(two, partial, foundation.NewID(), 200)
	if !reflect.DeepEqual(next["value"], partial) {
		t.Fatal("更正后仍仅返回单位", next)
	}
	requireUnitProgram321(t, next, v2)
	aligned(next, partial)
	m.revoke(rules)
	hidden := m.clerk.call("GET", receipt, nil, "", 200)
	requireUnitProgram321(t, hidden, nil)
	if hidden["value"].(planBody)["unit"] != "HOUR" {
		t.Fatal("撤规则读应保留输入单位")
	}
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	result := u.trial("8508.00")
	t.Log("只更正单位、原输入、全读后继、部分读后继、请求和工资8508", one["revision"], updated["revision"], next["revision"], request, result["id"])
}

func TestPayrollManualUnitBatch321(t *testing.T) {
	u := newUnitPayroll321(t, "321 批录的原规则号对随三项现权")
	side := u.secondPost(start321)
	other := u.payGroup("SIDE-UNIT", "CALENDAR", 15)
	side.membership(other, start321, "兼岗计薪", "")
	otherCal := u.memberCalendar(other, "2027-04", "", "", "")
	m := u.clerk
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	grantCalculationRole(m, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	grantCalculationRole(m, u.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, other)
	item := fixed321("PARALLEL-321", "100")
	v1 := u.rule(nil, start321, 200, item)
	read := func(fields ...string) string {
		return grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, u.g)
	}
	read("inputOperation", "inputRate", "quantity")
	targetRead, unitRead := read("inputTarget"), read("inputUnit")
	sideRead := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputOperation", "inputTarget", "inputRate", "quantity", "inputUnit"}, nil, other)
	grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g)
	otherRule := func() string {
		return grantCalculationRole(m, m.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	}
	ruleRead := otherRule()
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputRate", "quantity", "inputUnit"}, u.g, other)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"quantity"}, u.g)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, u.g)
	entry := u.entry(item, day321, "ADD", manual321("DAY"))
	request, batchKey := foundation.NewID(), foundation.NewID()
	entry["requestId"] = request
	sibling := u.entry(item, day321, "ADD", manual321("DAY"))
	sibling["requestId"] = foundation.NewID()
	st := sibling["target"].(planBody)
	st["assignmentId"], st["calendarId"] = side.id, otherCal["id"]
	entries := planBody{"entries": []planBody{entry, sibling}}
	batch := m.clerk.call("POST", inputs321+"/batches", entries, batchKey, 200)
	row := func(batch planBody, n int) planBody {
		t.Helper()
		child := batch["items"].([]any)[n].(planBody)
		if child["state"] != "ACCEPTED" {
			t.Fatal("批录未受理", n, child)
		}
		return child["input"].(planBody)
	}
	one, second := row(batch, 0), row(batch, 1)
	requireUnitProgram321(t, one, v1)
	requireUnitProgram321(t, second, v1)
	batchPath := inputs321 + "/batch-receipts/" + batchKey
	rulePath := ruleAPI + "/" + v1["id"].(string) + "/revisions/" + v1["revision"].(string)
	item["unit"] = "HOUR"
	v2 := u.rule(v1, start321, 200, item)
	item["unit"] = "DAY"
	v3 := u.rule(v2, start321, 200, item)
	assert := func(target, unit, rule bool) {
		t.Helper()
		var want planBody
		if target && unit && rule {
			want = v1
		}
		if rule {
			if original := m.clerk.call("GET", rulePath, nil, "", 200); original["revision"] != v1["revision"] {
				t.Fatal("原规则读到当前版")
			}
		} else {
			m.clerk.call("GET", rulePath, nil, "", 404)
		}
		got := m.clerk.call("GET", batchPath, nil, "", 200)
		var sideWant planBody
		if rule {
			sideWant = v1
		}
		requireUnitProgram321(t, row(got, 1), sideWant)
		list := m.clerk.call("GET", inputs321+"?inputId="+one["id"].(string), nil, "", 200)
		for _, x := range []planBody{
			row(got, 0),
			list["items"].([]any)[0].(planBody),
			m.clerk.call("GET", inputOriginal321(one), nil, "", 200),
			m.clerk.call("GET", inputs321+"/receipts/submit/"+request, nil, "", 200),
		} {
			requireUnitProgram321(t, x, want)
			val := x["value"].(planBody)
			if x["revision"] != one["revision"] || (x["target"] != nil) != target || (val["unit"] != nil) != unit || val["units"] != "8" || val["rate"] != "25.5" {
				t.Fatal("单撤某一字段后仍保留可读值", target, unit, rule, x)
			}
		}
	}
	assert(true, true, true)
	m.revoke(ruleRead)
	assert(true, true, false)
	otherRule()
	assert(true, true, true)
	m.revoke(targetRead)
	assert(false, true, true)
	read("inputTarget")
	assert(true, true, true)
	m.revoke(unitRead)
	assert(true, false, true)
	read("inputUnit")
	assert(true, true, true)
	m.revoke(sideRead)
	clipped := m.clerk.call("GET", batchPath, nil, "", 200)
	if len(clipped["items"].([]any)) != 1 {
		t.Fatal("兼岗输入撤读后只保留主岗")
	}
	requireUnitProgram321(t, row(clipped, 0), v1)
	next := manual321("DAY")
	next["units"] = "9"
	path := inputs321 + "/" + one["id"].(string)
	key := foundation.NewID()
	changed := m.clerk.call("POST", path+"/revisions", planBody{"expectedRevision": one["revision"], "target": one["target"], "directive": "ADD", "value": next}, key, 200)
	requireUnitProgram321(t, changed, v3)
	requireUnitProgram321(t, m.clerk.call("GET", inputs321+"/receipts/correct/"+key, nil, "", 200), v3)
	withdrawKey := foundation.NewID()
	withdrawn := m.clerk.call("POST", path+"/withdrawals", planBody{"expectedRevision": changed["revision"]}, withdrawKey, 200)
	requireUnitProgram321(t, withdrawn, v3)
	requireUnitProgram321(t, m.clerk.call("GET", inputs321+"/receipts/withdraw/"+withdrawKey, nil, "", 200), v3)
	requireUnitProgram321(t, row(m.clerk.call("GET", batchPath, nil, "", 200), 0), v1)
	t.Log("未试算，V1、V2、V3、批号、首笔请求、两件、改数量、撤行", v1["revision"], v2["revision"], v3["revision"], batchKey, request, one["revision"], second["revision"], changed["revision"], withdrawn["revision"])
}

func TestPayrollJoinedOverrideIncompleteMonth321(t *testing.T) {
	u, member := newUnitPayrollFrom321(t, "321 只核覆盖的原半月", middle321)
	item := fixed321("HALF-321", "100")
	v1 := u.rule(nil, start321, 200, item)
	item["amount"], item["unit"] = "120", "HOUR"
	v2 := u.rule(v1, middle321, 200, item)
	entry := u.entry(item, day321, "OVERRIDE", planBody{"amount": "80"})
	key := foundation.NewID()
	old := u.b.call("POST", inputs321, entry, key, 200)
	item["amount"] = "100"
	joined := u.rule(v2, middle321, 200, item)
	base := v1["id"].(string) + "/" + item["id"].(string) + "/"
	month, half := base+start321, base+middle321
	if old["overrideTarget"] != half {
		t.Fatal("原单应为后半月", old)
	}

	m := u.clerk
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, u.g)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputAmount"}, u.g)
	path := inputs321 + "/" + old["id"].(string) + "/revisions"
	draft := planBody{"amount": "70"}
	body := planBody{"target": old["target"], "directive": "OVERRIDE", "expectedRevision": old["revision"], "value": draft, "overrideTarget": month}
	counts, rows := u.counts(), trialRows321(u.payrollCase)
	u.b.call("POST", inputs321, u.entry(item, day321, "OVERRIDE", draft), foundation.NewID(), 409)
	m.clerk.call("POST", path, body, foundation.NewID(), 409)
	u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), 409)
	if u.counts() != counts || trialRows321(u.payrollCase) != rows {
		t.Fatal("月初缺归组，整期覆盖、扩段及整期试算应拒绝且不写")
	}
	q := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "OVERRIDE", "inputId": old["id"], "expectedRevision": old["revision"]}
	for _, trial := range []planBody{nil, {"value": draft}, {"value": draft, "overrideTarget": half}} {
		if trial != nil {
			q["draft"] = trial
		}
		result := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)
		if result["total"] != float64(1) {
			t.Errorf("月初缺归组，仍应能原位更正后半月，候选 %v", result)
			continue
		}
		option := result["items"].([]any)[0].(planBody)
		if !reflect.DeepEqual(option["overrideTargets"], []any{half}) || trial != nil && !reflect.DeepEqual(option["changedFields"], []any{"inputAmount"}) {
			t.Error("只列原段，只能改额", option)
		}
	}
	delete(body, "overrideTarget")
	corrected := m.clerk.call("POST", path, body, foundation.NewID(), 200)
	if corrected["overrideTarget"] != half || corrected["previousRevision"] != old["revision"] || u.f.scalar("SELECT count(*) FROM payroll.once_input_revision WHERE revision=$1 AND applies=daterange('2027-04-16','2027-05-01','[)')", corrected["revision"]) != 1 {
		t.Fatal("不能改变覆盖原段", corrected)
	}
	checkAcceptedEffect321(u.payrollCase, u.cal, u.g, old, corrected, "2027-05-01")
	for _, uri := range []string{inputOriginal321(old), inputs321 + "/receipts/submit/" + key} {
		original := u.b.call("GET", uri, nil, "", 200)
		if original["revision"] != old["revision"] || original["overrideTarget"] != half || original["value"].(planBody)["amount"] != "80" {
			t.Fatal("原件及原请求须留后半月80", original)
		}
	}
	u.membership(u.g, start321, "补齐月初归组", member["revision"].(string))
	current := u.trial("8120.00")
	u.replay(current)
	t.Log("月初缺归组，原段80改70，补归组后8120，规则、原件、原请求、后继和工资", joined["revision"], old["revision"], key, corrected["revision"], current["id"])
}

func TestPayrollJoinedOverrideChangedScope321(t *testing.T) {
	u, member := newUnitPayrollFrom321(t, "321 同号不得原位扩段", start321)
	item := fixed321("FIRST-321", "100")
	v1 := u.rule(nil, start321, 200, item)
	item["amount"], item["unit"] = "120", "HOUR"
	v2 := u.rule(v1, middle321, 200, item)
	const day = "2027-04-10"
	key := foundation.NewID()
	old := u.b.call("POST", inputs321, u.entry(item, day, "OVERRIDE", planBody{"amount": "60"}), key, 200)
	item["amount"] = "100"
	joined := u.rule(v2, middle321, 200, item)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputCorrect, nil, []string{"inputTarget", "inputAmount"}, u.g)
	path := inputs321 + "/" + old["id"].(string)
	n := u.counts()
	draft := planBody{"amount": "70"}
	q := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "OVERRIDE", "inputId": old["id"], "expectedRevision": old["revision"], "draft": planBody{"value": draft}}
	result := u.b.call("POST", inputs321+"/target-query", q, "", 200)
	if result["total"] != float64(0) {
		t.Errorf("同号拟日超出原段，不能列为可改候选 %v", result)
	}
	moved := u.entry(item, day321, "OVERRIDE", draft)
	body := planBody{"target": moved["target"], "directive": "OVERRIDE", "expectedRevision": old["revision"], "value": draft}
	u.b.call("POST", path+"/revisions", body, foundation.NewID(), 409)
	body["overrideTarget"] = old["overrideTarget"]
	u.b.call("POST", path+"/revisions", body, foundation.NewID(), 409)
	if n != u.counts() {
		t.Fatal("同号扩段不得写入")
	}
	other := u.payGroup("BRIEF-321", "CALENDAR", 12)
	u.memberCalendar(other, "2027-04", "", "", "")
	correct := func(date string, group, previous planBody) planBody {
		return u.b.call("POST", u.term+"/membership", planBody{"from": date, "correct": true, "expectedVersion": previous["revision"], "shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, foundation.NewID(), 200)
	}
	switched := correct("2027-04-03", other, member)
	back := correct("2027-04-08", u.g, switched)
	q["businessAt"], body["target"] = day, old["target"]
	if got := u.b.call("POST", inputs321+"/target-query", q, "", 200); got["total"] != float64(0) {
		t.Errorf("原日期未变、归属已变，不能以同号扩大期间 %v", got)
	}
	u.b.call("POST", path+"/revisions", body, foundation.NewID(), 409)
	delete(body, "overrideTarget")
	u.b.call("POST", path+"/revisions", body, foundation.NewID(), 409)
	if n != u.counts() {
		t.Fatal("同号扩段和改归属不得原位写入")
	}
	removed := u.b.call("POST", path+"/withdrawals", planBody{"expectedRevision": old["revision"]}, foundation.NewID(), 200)
	opened := u.b.call("POST", inputs321, moved, foundation.NewID(), 200)
	if old["overrideTarget"] != opened["overrideTarget"] || old["id"] == opened["id"] || u.f.scalar("SELECT count(*) FROM payroll.once_input_revision WHERE revision=$1 AND applies=daterange('2027-04-01','2027-05-01','[)')", opened["revision"]) != 1 {
		t.Fatal("同一目标应撤旧后按新作用段另办", opened)
	}
	for _, uri := range []string{inputOriginal321(old), inputs321 + "/receipts/submit/" + key} {
		original := u.b.call("GET", uri, nil, "", 200)
		if original["revision"] != old["revision"] || original["value"].(planBody)["amount"] != "60" {
			t.Fatal("旧件未留60", original)
		}
	}
	t.Log("同号拟日移出原段及原日归属已变，规则、改归属、改回、原60、撤旧、另办70", joined["revision"], switched["revision"], back["revision"], old["revision"], removed["revision"], opened["revision"])
}

func undatedElements321(rate string) (planBody, planBody, planBody) {
	unit := planBody{"id": foundation.NewID(), "code": "UNIT-321", "name": "每出勤日", "method": "PER_UNIT", "proration": "NONE", "unit": "DAY", "rate": rate, "quantityKind": "attendance"}
	relay := func(code string, prior planBody) planBody {
		return planBody{"id": foundation.NewID(), "code": code, "name": code, "method": "PERCENTAGE", "percent": "100", "proration": "CALENDAR", "bases": []planBody{{"elementId": prior["id"], "scope": "COVERED"}}}
	}
	all := relay("RELAY-321", unit)
	last := relay("END-321", all)
	return unit, all, last
}

func (u *unitPayroll321) stopFirst321(last planBody, first string) {
	u.t.Helper()
	stop := u.entry(last, first, "STOP", nil)
	delete(stop, "value")
	stop["stopUntil"] = middle321
	u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
}

func TestPayrollZeroUndatedRelay321(t *testing.T) {
	u := newUnitPayroll321(t, "321 正数量无日期经零额前序取覆盖量")
	unit, all, last := undatedElements321("0")
	v1 := u.rule(nil, start321, 200, unit, all, last)
	u.stopFirst321(last, start321)
	path := u.attendance321()
	confirmed := u.b.call("POST", path, planBody{"days": 1, "dates": []string{}}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	zero := u.trial("8000.00")
	confirmRelay321(t, zero, last, "0.00")
	unit["rate"] = "1"
	v2 := u.rule(v1, start321, 200, unit, all, last)
	checkBasisDesk321(t, u.payrollCase, u.periodID, false)
	rows := trialRows321(u.payrollCase)
	u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), 409)
	if rows != trialRows321(u.payrollCase) {
		t.Fatal("正额缺日拒绝不增")
	}
	u.replay(zero)
	t.Log("1天无日期，零额可计，正额待核，确认、规则两版及零额工资", confirmed["revision"], v1["revision"], v2["revision"], zero["id"])

	// The first successful trial already adopted the original confirmation.
	// Use a fresh, unadopted head to catch writes by a preview or a refusal.
	fresh := func(original planBody, dates ...string) planBody {
		return u.b.call("POST", path, planBody{"days": 1, "dates": append([]string{}, dates...), "expectedRevision": original["revision"]}, foundation.NewID(), 200)
	}
	day := fresh(confirmed, day321)
	undated := fresh(day)
	adoptions := func() int {
		return u.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", undated["revision"])
	}
	other := fixed321("PAIR-321", "0")
	all["bases"] = []planBody{{"elementId": unit["id"], "scope": "COVERED"}, {"elementId": other["id"], "scope": "COVERED"}}
	v3 := u.rule(v2, start321, 200, unit, other, all, last)
	rows = trialRows321(u.payrollCase)
	checkBasisDesk321(t, u.payrollCase, u.periodID, false)
	u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), 409)
	if trialRows321(u.payrollCase) != rows || adoptions() != 0 {
		t.Fatal("正额未经日期确认不得新增工时采用或工资")
	}

	unit["rate"] = "0"
	v4 := u.rule(v3, start321, 200, unit, other, all, last)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	if adoptions() != 0 {
		t.Fatal("工作台不得采用时间确认")
	}
	twoZero := u.trial("8000.00")
	if adoptions() != 1 {
		t.Fatal("成功试算只采用一次")
	}
	proved := map[any]bool{unit["id"]: true, other["id"]: true, all["id"]: true, last["id"]: true}
	for _, row := range twoZero["lines"].([]any) {
		v := row.(planBody)
		if proved[v["componentId"]] && v["displayAmount"] == "0.00" {
			delete(proved, v["componentId"])
		}
	}
	if len(proved) != 0 {
		t.Fatal("两份零额前序及两份派生值均须有原行", proved)
	}
	unit["rate"] = "1"
	v5 := u.rule(v4, start321, 200, unit, other, all, last)
	checkBasisDesk321(t, u.payrollCase, u.periodID, false)
	dated := fresh(undated, day321)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	active := u.trial("8003.00")
	u.replay(twoZero)
	u.replay(active)
	t.Log("双基数无日期、正价、零价、零额工资、恢复正价、补20日和8003", undated["revision"], v3["revision"], v4["revision"], twoZero["id"], v5["revision"], dated["revision"], active["id"])
}

func TestPayrollUndatedTenure321(t *testing.T) {
	const hired = "2027-04-10"
	side := newPayrollNamed(t, "MONTH", "321 月中起任的出勤原量").secondPost(hired)
	u, _ := unitPayrollCase321(side, hired, hired)
	unit, all, last := undatedElements321("0")
	other := fixed321("PAIR-321", "0")
	all["bases"] = append(all["bases"].([]planBody), planBody{"elementId": other["id"], "scope": "COVERED"})
	version := u.rule(nil, start321, 200, unit, other, all, last)
	u.stopFirst321(last, hired)
	confirmation := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{}}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.timeCount321(confirmation, 0)
	zero := u.trial("5600.00") // 8,000 × 21/30, two zero bases and two zero results.
	u.timeCount321(confirmation, 1)
	confirmRelay321(t, zero, last, "0.00")
	unit["rate"] = "1"
	next := u.rule(version, start321, 200, unit, other, all, last)
	u.pendingStatus321(409)
	u.replay(zero)
	t.Log("4月10日起任，整任期无日期，零额、改正价待核。任职、确认、规则、5600、正价版", u.id, confirmation["revision"], version["revision"], zero["id"], next["revision"])
}

func TestPayrollUndatedFullRounded321(t *testing.T) {
	u := newUnitPayroll321(t, "321 无日期、附加取整转全期基数")
	unit, all, last := undatedElements321("0.50")
	last["bases"] = []planBody{{"elementId": all["id"], "scope": "FULL_PERIOD"}}
	rounding := foundation.NewID()
	all["roundingId"] = rounding
	rule := u.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": u.g["definitionId"], "from": start321,
		"elements": []planBody{unit, all, last}, "roundingRules": []planBody{{"id": rounding, "name": "覆盖后四舍五入到元", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 0}}}, foundation.NewID(), 200)
	u.stopFirst321(last, start321)
	add := u.b.call("POST", inputs321, u.entry(unit, day321, "ADD", planBody{"amount": "0.40"}), foundation.NewID(), 200)
	undated := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{}}, foundation.NewID(), 200)
	u.pendingStatus321(409)
	u.timeCount321(undated, 0)
	dated := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{day321}, "expectedRevision": undated["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.timeCount321(dated, 0)
	// On the 20th the ordinary 0.50 already rounds up to 1. The 0.40
	// addition contributes no further yuan, so the last item takes 1 × 15/30.
	rounded := u.trial("8002.40")
	u.timeCount321(dated, 1)
	confirmRelay321(t, rounded, all, "1.00")
	confirmRelay321(t, rounded, last, "0.50")
	delete(all, "roundingId")
	next := u.rule(rule, start321, 200, unit, all, last)
	restored := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{}, "expectedRevision": dated["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.timeCount321(restored, 0)
	plain := u.trial("8002.45") // 0.50 + 0.40 + 0.90 + (0.50 × 15/30 + 0.40)
	u.timeCount321(restored, 1)
	confirmRelay321(t, plain, last, "0.65")
	u.replay(rounded)
	u.replay(plain)
	t.Log("后半月全期基数。取整版、附加、缺日、补20日、8002.40、不取整、缺日、8002.45", rule["revision"], add["revision"], undated["revision"], dated["revision"], rounded["id"], next["revision"], restored["revision"], plain["id"])
}

func (u *unitPayroll321) attendance321() string {
	return "/api/v1/worktime/assignments/" + u.id + "/attendance?month=2027-04"
}

func (u *unitPayroll321) timeCount321(head planBody, expected int) {
	u.t.Helper()
	if n := u.f.scalar("SELECT count(*) FROM payroll.time_adoption WHERE source_revision=$1", head["revision"]); n != expected {
		u.t.Fatal("时间确认采用数", head["revision"], n, expected)
	}
}

func confirmRelay321(t *testing.T, trial, item planBody, amount string) {
	t.Helper()
	for _, v := range trial["lines"].([]any) {
		row := v.(planBody)
		if row["componentId"] == item["id"] && row["displayAmount"] == amount {
			return
		}
	}
	t.Fatal("未见派生实付行", trial["id"], item["code"], amount)
}

func TestPayrollUndatedAwardShares321(t *testing.T) {
	u, member := newUnitPayrollFrom321(t, "321 两份归组下的核定原额与无日期出勤", start321)
	other := u.payGroup("PAIR-321", "CALENDAR", 15)
	secondCalendar := u.memberCalendar(other, "2027-04", "", "", "")
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, other)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, other)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, other)
	split := u.b.call("POST", u.term+"/membership", planBody{"from": start321, "expectedVersion": member["revision"],
		"shares": []planBody{{"groupId": u.g["id"], "percent": "60"}, {"groupId": other["id"], "percent": "40"}}}, foundation.NewID(), 200)
	wage := u.wage()
	unit, pct, _ := undatedElements321("0")
	pct["percent"], pct["maximum"] = "10", "700"
	pct["bases"] = []planBody{{"elementId": wage["id"], "scope": "COVERED"}, {"elementId": unit["id"], "scope": "FULL_PERIOD"}}
	rule := u.rule(nil, start321, 200, wage, unit, pct)
	u.stopFirst321(pct, start321)
	confirmed := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{}}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.timeCount321(confirmed, 0)
	// 700 × 15/30 × 60% + 700 × 40% on top of the same 8,000.
	pair := u.trial("8490.00")
	u.timeCount321(confirmed, 1)
	checkShare := func(trial, calendar planBody, from, amount string) {
		t.Helper()
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if line["componentId"] == pct["id"] && line["from"] == from && line["until"] == "2027-05-01" &&
				line["member"].(planBody)["calendar"].(planBody)["id"] == calendar["id"] && line["displayAmount"] == amount {
				return
			}
		}
		t.Fatal("未见对应日历及期间的份额", trial["id"], calendar["id"], from, amount)
	}
	checkShare(pair, u.cal, middle321, "210.00")
	checkShare(pair, secondCalendar, start321, "280.00")
	single := u.membership(u.g, start321, "整份归组", split["revision"].(string))
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	whole := u.trial("8350.00")
	checkShare(whole, u.cal, middle321, "350.00")
	u.replay(pair)
	u.replay(whole)
	t.Log("已核月额加零单价出勤，规则、确认、六四归组、8490、整份归组、8350", rule["revision"], confirmed["revision"], split["revision"], pair["id"], single["revision"], whole["id"])
}

func TestPayrollPaidDatedRelay321(t *testing.T) {
	u := newUnitPayroll321(t, "321 附加取整后为零与有值的后序基数")
	unit, rounded, paid := undatedElements321("0")
	rounding := foundation.NewID()
	rounded["roundingId"] = rounding
	cap := planBody{"id": foundation.NewID(), "code": "CAP-321", "name": "后半月限额", "method": "PERCENTAGE", "percent": "100", "maximum": "700", "proration": "CALENDAR",
		"bases": []planBody{{"elementId": paid["id"], "scope": "FULL_PERIOD"}}}
	rule := u.b.call("POST", ruleAPI, planBody{"action": "create", "definitionId": u.g["definitionId"], "from": start321,
		"elements": []planBody{unit, rounded, paid, cap}, "roundingRules": []planBody{{"id": rounding, "name": "到元取整", "stage": "COVERED_VALUE", "direction": "HALF_UP", "places": 0}}}, foundation.NewID(), 200)
	u.stopFirst321(cap, start321)
	undated := u.b.call("POST", u.attendance321(), planBody{"days": 1, "dates": []string{}}, foundation.NewID(), 200)
	entry := u.entry(unit, day321, "ADD", planBody{"amount": "0.10"})
	add := u.b.call("POST", inputs321, entry, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	u.timeCount321(undated, 0)
	zero := u.trial("8000.10")
	u.timeCount321(undated, 1)
	for _, item := range []planBody{rounded, paid, cap} {
		confirmRelay321(t, zero, item, "0.00")
	}
	// The first two relays now carry a yuan on the 20th. It cannot
	// establish a full-period amount for a capped half-month calculation.
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputCorrect, nil, []string{"inputAmount"}, u.g)
	changed := u.b.call("POST", inputs321+"/"+add["id"].(string)+"/revisions", planBody{
		"target": entry["target"], "expectedRevision": add["revision"], "directive": "ADD", "value": planBody{"amount": "1.10"}}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, false)
	rows := trialRows321(u.payrollCase)
	blocked := u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), 422)
	if blocked["code"] != "M10_RULE_VALUE" || blocked["message"] != "待核可用于完整期计算的基准及覆盖" || rows != trialRows321(u.payrollCase) {
		t.Fatal("分段附加不能还原全期上限，拒算零增", blocked)
	}
	u.replay(zero)
	t.Log("取整后实付零与实付一元，规则、确认、附加0.10、8000.10、改1.10", rule["revision"], undated["revision"], add["revision"], zero["id"], changed["revision"])
}

func TestPayrollFullBasisRetainsDay321(t *testing.T) {
	checkFullBasisRetainsDay321(t, "NONE")
}

func TestPayrollCalendarBasisRetainsDay321(t *testing.T) {
	checkFullBasisRetainsDay321(t, "CALENDAR")
}

func checkFullBasisRetainsDay321(t *testing.T, proration string) {
	u, member := newUnitPayrollFrom321(t, "321 全期比例中间项保留一次收入的日期 "+proration, start321)
	base := fixed321("ONEDAY-A", "100")
	ratio := func(code, proration, scope string, source planBody) planBody {
		return planBody{"id": foundation.NewID(), "code": code, "name": code, "method": "PERCENTAGE", "percent": "10",
			"proration": proration, "bases": []planBody{{"elementId": source["id"], "scope": scope}}}
	}
	unrelated := fixed321("ONEDAY-X", "10")
	items := []planBody{base, unrelated}
	var stopFirst []planBody
	rounding := foundation.NewID()
	for _, prefix := range []string{"ONEDAY", "LARGE", "ROUND", "PART"} {
		scope := "FULL_PERIOD"
		if prefix == "PART" {
			scope = "COVERED"
		}
		b := ratio(prefix+"-B", proration, scope, base)
		switch prefix {
		case "LARGE":
			b["maximum"] = "1000"
		case "PART":
			// A covered reference with a full-period cap must share
			// its predecessor's calendar denominator.
			if proration == "CALENDAR" {
				b["maximum"] = "1000"
			}
		case "ROUND":
			b["roundingId"] = rounding
		}
		c := ratio(prefix+"-C", "CALENDAR", "COVERED", b)
		d := ratio(prefix+"-D", "CALENDAR", "FULL_PERIOD", b)
		items = append(items, b, c, d)
		stopFirst = append(stopFirst, c, d)
	}
	req := planBody{"action": "create", "from": start321, "definitionId": u.g["definitionId"], "elements": items,
		"roundingRules": []planBody{{"id": rounding, "name": "完整期取整到分", "stage": "FULL_VALUE", "direction": "HALF_UP", "places": 2}}}
	rule := u.b.call("POST", ruleAPI, req, foundation.NewID(), 200)
	for _, element := range stopFirst {
		stop := u.entry(element, start321, "STOP", nil)
		delete(stop, "value")
		stop["stopUntil"] = middle321
		u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	}
	check := func(basePay, ordinary, want string) planBody {
		t.Helper()
		tx := u.run(u.periodID, foundation.NewID())
		t.Log("中间项折算、当版原号", proration, tx["id"])
		checkBasisDesk321(t, u.payrollCase, u.periodID, true)
		totals := map[string]*big.Rat{}
		for _, raw := range tx["lines"].([]any) {
			line := raw.(planBody)
			if line["member"].(planBody)["calendar"].(planBody)["id"] != u.cal["id"] {
				continue
			}
			code := line["resultItem"].(string)
			if totals[code] == nil {
				totals[code] = new(big.Rat)
			}
			amount, ok := new(big.Rat).SetString(line["displayAmount"].(string))
			if !ok {
				t.Fatal(line)
			}
			totals[code].Add(totals[code], amount)
		}
		for code, expected := range map[string]string{
			"ONEDAY-A": basePay, "ONEDAY-B": ordinary, "ONEDAY-C": want, "ONEDAY-D": want,
			"LARGE-B": ordinary, "LARGE-C": want, "LARGE-D": want,
			"ROUND-B": ordinary, "ROUND-C": want, "ROUND-D": want,
			"PART-B": ordinary, "PART-C": want, "PART-D": want,
		} {
			if totals[code] == nil || totals[code].FloatString(2) != expected {
				t.Errorf("原号 %v，%s 合计 %v 应为 %s", tx["id"], code, totals[code], expected)
			}
		}
		return tx
	}
	add := func(day string) planBody {
		return u.b.call("POST", inputs321, u.entry(base, day, "ADD", planBody{"amount": "30"}), foundation.NewID(), 200)
	}
	late := add(day321)
	first := check("130.00", "13.00", "0.80")
	u.b.call("POST", inputs321+"/"+late["id"].(string)+"/withdrawals", planBody{"expectedRevision": late["revision"]}, foundation.NewID(), 200)
	early := add("2027-04-10")
	second := check("130.00", "13.00", "0.50")
	unrelated["amount"] = "20"
	req["action"], req["from"], req["id"], req["expectedRevision"] = "insert", middle321, rule["id"], rule["revision"]
	u.b.call("POST", ruleAPI, req, foundation.NewID(), 200)
	split := check("130.00", "13.00", "0.50")
	u.b.call("POST", inputs321+"/"+early["id"].(string)+"/withdrawals", planBody{"expectedRevision": early["revision"]}, foundation.NewID(), 200)
	last := add(day321)
	after := check("130.00", "13.00", "0.80")
	// The once-only input is already paid in full in the selected
	// calendar. Its 30 at 60% contributes 50 before that share.
	other := u.payGroup("PAIR-DAY", "CALENDAR", 15)
	u.memberCalendar(other, "2027-04", "", "", "")
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, other)
	shares := u.b.call("POST", u.term+"/membership", planBody{"from": start321, "expectedVersion": member["revision"],
		"shares": []planBody{{"groupId": u.g["id"], "percent": "60"}, {"groupId": other["id"], "percent": "40"}}}, foundation.NewID(), 200)
	pair := check("90.00", "9.00", "0.60")
	u.replay(pair)
	t.Log("六四归组及实付三十元的工资原号", shares["revision"], pair["id"])
	u.replay(first)
	u.replay(second)
	u.replay(split)
	u.replay(after)
	t.Log("20、10、20 日附加修订和切分前后四个工资原号", late["revision"], early["revision"], last["revision"], first["id"], second["id"], split["id"], after["id"])
}

func TestPayrollCorrectionTargetForms321(t *testing.T) {
	u := newUnitPayroll321(t, "321 更正候选按拟目标读字段")
	side := u.secondPost(start321)
	other := u.payGroup("SIDE-OFFER", "CALENDAR", 15)
	side.membership(other, start321, "兼岗计薪", "")
	cal := u.memberCalendar(other, "2027-04", "", "", "")
	m := u.clerk
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	grantCalculationRole(m, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, other)
	grantCalculationRole(m, u.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, other)
	item := fixed321("SAME-U", "100")
	otherUnit := fixed321("DIFF-U", "200")
	otherUnit["unit"] = "HOUR"
	u.rule(nil, start321, 200, item, otherUnit)
	fields := []string{"inputTarget", "inputOperation", "inputAmount", "inputRate", "quantity", "inputUnit"}
	grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, u.g)
	read := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget"}, nil, other)
	measured := u.b.call("POST", inputs321, u.entry(item, day321, "ADD", manual321("DAY")), foundation.NewID(), 200)
	amount := u.b.call("POST", inputs321, u.entry(item, day321, "ADD", planBody{"amount": "30"}), foundation.NewID(), 200)
	check := func(input planBody, forms any, showUnit bool) {
		t.Helper()
		query := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "ADD", "inputId": input["id"], "expectedRevision": input["revision"]}
		before := u.counts()
		for _, withDraft := range []bool{false, true} {
			if withDraft {
				query["draft"] = planBody{"value": input["value"]}
			}
			result := m.clerk.call("POST", inputs321+"/target-query", query, "", 200)
			seen := map[any]bool{}
			for _, raw := range result["items"].([]any) {
				option := raw.(planBody)
				if option["calendarId"] != cal["id"] {
					continue
				}
				id := option["elementId"]
				seen[id] = true
				if option["changedFields"] != nil || option["valueForms"] != nil || !reflect.DeepEqual(option["directives"], []any{}) {
					t.Fatal("未授权更正不应给办理许可", option)
				}
				var units any
				if showUnit {
					units = []any{"DAY"}
					if id == otherUnit["id"] {
						units = []any{"HOUR"}
					}
				}
				if !reflect.DeepEqual(option["availableForms"], forms) || !reflect.DeepEqual(option["units"], units) {
					t.Errorf("兼岗拟目标应独立核读，带稿 %t，项目 %v，实际 %v %v，预期 %v %v", withDraft, id, option["availableForms"], option["units"], forms, units)
				}
			}
			if !seen[item["id"]] || !seen[otherUnit["id"]] || before != u.counts() {
				t.Fatal("两个拟目标可定位，预览不落单", seen, before, u.counts())
			}
		}
	}
	reject := func(input planBody) {
		t.Helper()
		target := planBody{"calendarId": cal["id"], "periodId": u.periodID, "assignmentId": side.id, "elementId": item["id"], "businessAt": day321}
		cmd := planBody{"target": target, "expectedRevision": input["revision"], "directive": "ADD", "value": input["value"]}
		before := u.counts()
		m.clerk.call("POST", inputs321+"/"+input["id"].(string)+"/revisions", cmd, foundation.NewID(), 403)
		if u.counts() != before {
			t.Fatal("跨任职更正拒写不应新增", before, u.counts())
		}
	}
	for _, tc := range []struct {
		extra []string
		forms any
		unit  bool
	}{
		{nil, nil, false},
		{[]string{"inputAmount"}, []any{"AMOUNT"}, false},
		{fields[3:], []any{"RATE_UNITS"}, true},
		{fields, []any{"AMOUNT", "RATE_UNITS"}, true},
		{[]string{"inputAmount", "quantity", "inputUnit"}, []any{"AMOUNT"}, false},
		{[]string{"inputRate", "inputUnit"}, nil, false},
		{[]string{"inputRate", "quantity"}, nil, false},
		{nil, nil, false},
	} {
		extra := ""
		if tc.extra != nil {
			extra = grantCalculationRole(m, m.account, a.PayrollInputRead, tc.extra, nil, other)
		}
		for _, input := range []planBody{measured, amount} {
			check(input, tc.forms, tc.unit)
			if tc.extra == nil || len(tc.extra) == len(fields) {
				reject(input)
			}
		}
		if extra != "" {
			m.revoke(extra)
		}
	}
	m.revoke(read)
	query := planBody{"periodId": u.periodID, "businessAt": day321, "directive": "ADD", "inputId": amount["id"], "expectedRevision": amount["revision"]}
	result := m.clerk.call("POST", inputs321+"/target-query", query, "", 200)
	for _, raw := range result["items"].([]any) {
		if raw.(planBody)["calendarId"] == cal["id"] {
			t.Fatal("撤定位不应再列兼岗", raw)
		}
	}
	t.Log("兼岗定位读、原输入两修订、兼岗日历及三表", read, measured["revision"], amount["revision"], cal["id"], u.counts())
}

func TestPayrollStopBoundaryCorrection321(t *testing.T) {
	u := newUnitPayroll321(t, "321 同一实际停止段的截止更正")
	item := fixed321("BOUNDARY", "100")
	u.rule(nil, start321, 200, item)
	m := u.clerk
	read := func() string {
		return grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation"}, nil, u.g)
	}
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, u.g)
	access := func(visible bool) {
		t.Helper()
		want := []any{}
		if visible {
			want = append(want, planBody{"id": u.periodID, "month": "2027-04"})
		}
		got := m.clerk.call("GET", inputs321+"/access", nil, "", 200)
		t.Log("尚无输入时，入口读、送交及工资期", got)
		if got["read"] != visible || got["submit"] != visible || !reflect.DeepEqual(got["periods"], want) || u.counts() != [3]int{} {
			t.Errorf("输入入口应只给获读期，无读时返回空数组，实际 %v，期望 %v", got, want)
		}
	}
	firstRead := read()
	access(true)
	m.revoke(firstRead)
	access(false)
	m.clerk.call("POST", inputs321+"/target-query", planBody{"periodId": u.periodID, "businessAt": start321, "directive": "STOP", "stopUntil": ""}, "", 403)
	read()
	access(true)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputOperation"}, u.g)
	issue := func() string {
		return grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, u.g)
	}
	right := issue()
	row := u.entry(item, start321, "STOP", nil)
	delete(row, "value")
	original := u.b.call("POST", inputs321, row, foundation.NewID(), 200)
	path := inputs321 + "/" + original["id"].(string) + "/revisions"
	const until = "2027-05-01"
	change := func(prior planBody, cut string, status int) planBody {
		t.Helper()
		before := u.counts()
		q := planBody{"inputId": original["id"], "expectedRevision": prior["revision"], "periodId": u.periodID, "businessAt": start321, "directive": "STOP"}
		for _, neutral := range []planBody{{"stopUntil": cut}, {"draft": planBody{}}} {
			query := maps.Clone(q)
			maps.Copy(query, neutral)
			pending := m.clerk.call("POST", inputs321+"/target-query", query, "", 200)["items"].([]any)[0].(planBody)
			if pending["changedFields"] != nil || !reflect.DeepEqual(pending["directives"], []any{}) || pending["valueForms"] != nil {
				t.Fatal("无稿或未选择截止不得视为主动清空", pending)
			}
		}
		q["stopUntil"], q["draft"] = cut, planBody{}
		result := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)
		option := result["items"].([]any)[0].(planBody)
		var fields any
		actions := []any{}
		if status == 200 {
			fields = []any{"inputTarget"}
			actions = []any{"STOP"}
		}
		if !reflect.DeepEqual(option["directives"], actions) || !reflect.DeepEqual(option["changedFields"], fields) || option["valueForms"] != nil || u.counts() != before {
			t.Errorf("截止 %q 仅按目标字段预览，期望 %v %v，结果 %v", cut, actions, fields, option)
		}
		command := planBody{"expectedRevision": prior["revision"], "directive": "STOP", "target": row["target"]}
		if cut != "" {
			command["stopUntil"] = cut
		}
		request := foundation.NewID()
		actual, next, err := m.clerk.response("POST", path, command, request)
		must(t, err)
		t.Log("截止、原修订、请求、实际状态、后继、三表", cut, prior["revision"], request, actual, next["revision"], before, u.counts())
		if actual != status {
			t.Fatalf("截止 %q 实送应为 %d，实际 %d %v", cut, status, actual, next)
		}
		want := before
		if status == 200 {
			want[1]++
			want[2]++
			var savedUntil any
			if cut != "" {
				savedUntil = cut
			}
			for _, got := range []planBody{next, m.clerk.call("POST", path, command, request, 200), m.clerk.call("GET", inputs321+"/receipts/correct/"+request, nil, "", 200)} {
				if got["id"] != original["id"] || got["previousRevision"] != prior["revision"] || got["revision"] != next["revision"] || got["stopUntil"] != savedUntil {
					t.Fatal("更正、原键重送和回执须按原截止", got)
				}
			}
		}
		if u.counts() != want {
			t.Fatal("截止更正计数", want, u.counts())
		}
		return next
	}
	before := u.trial("8000.00")
	explicit := change(original, until, 200)
	withDate := u.trial("8000.00")
	change(explicit, until, 409)
	m.revoke(right)
	change(explicit, "", 403)
	issue()
	cleared := change(explicit, "", 200)
	after := u.trial("8000.00")
	for _, input := range []planBody{original, explicit, cleared} {
		got := m.clerk.call("GET", inputOriginal321(input), nil, "", 200)
		if got["revision"] != input["revision"] || got["stopUntil"] != input["stopUntil"] {
			t.Fatal("截止日期须守各自原件", got)
		}
	}
	u.replay(before)
	u.replay(withDate)
	u.replay(after)
	t.Log("整期停止输入、首版及两后继、工资三原号", original["id"], original["revision"], explicit["revision"], cleared["revision"], before["id"], withDate["id"], after["id"])
}

func TestPayrollInputDirectiveActions321(t *testing.T) {
	u := newUnitPayroll321(t, "321 算零与停止的行操作")
	item := fixed321("CORRECTION", "100")
	u.rule(nil, start321, 200, item)
	m := u.clerk
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, u.g)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, u.g)
	right := func(fields ...string) string {
		return grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, fields, u.g)
	}
	operation := right("inputOperation")
	entry := func(day, how, until string) planBody {
		row := u.entry(item, day, how, nil)
		delete(row, "value")
		if until != "" {
			row["stopUntil"] = until
		}
		return u.b.call("POST", inputs321, row, foundation.NewID(), 200)
	}
	const next = "2027-04-21"
	zero := entry(start321, "ZERO", "")
	stop := entry(day321, "STOP", next)
	actions := func(input planBody, want bool) {
		t.Helper()
		page := m.clerk.call("GET", inputs321+"?inputId="+input["id"].(string), nil, "", 200)
		row := page["items"].([]any)[0].(planBody)
		got, _ := row["actions"].([]any)
		t.Log("原号、指令、应可更正、实际动作", input["id"], row["directive"], want, got)
		if row["revision"] != input["revision"] || !slices.Contains(got, "withdraw") || slices.Contains(got, "correct") != want {
			t.Error("列表动作不符")
		}
	}
	save := func(input planBody, how, until string, code int) planBody {
		t.Helper()
		data := planBody{"target": input["target"], "directive": how, "expectedRevision": input["revision"]}
		if until != "" {
			data["stopUntil"] = until
		}
		if how == "ADD" {
			data["value"] = planBody{"amount": "50"}
		}
		draft := planBody{}
		if data["value"] != nil {
			draft["value"] = data["value"]
		}
		q := planBody{"periodId": u.periodID, "businessAt": input["target"].(planBody)["businessAt"], "directive": how, "inputId": input["id"], "expectedRevision": input["revision"], "draft": draft}
		if how == "STOP" {
			q["stopUntil"] = until
		}
		option := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)["items"].([]any)[0].(planBody)
		want := []any{}
		var fields any
		if code == 200 {
			want = []any{how}
			fields = []any{"inputTarget", "inputOperation"}
			if how == "ADD" {
				fields = []any{"inputOperation", "inputAmount"}
			}
		}
		if !reflect.DeepEqual(option["directives"], want) || !reflect.DeepEqual(option["changedFields"], fields) {
			t.Error("带稿预览须与实送同权", how, option)
		}
		return m.clerk.call("POST", inputs321+"/"+input["id"].(string)+"/revisions", data, foundation.NewID(), code)
	}
	actions(zero, false)
	actions(stop, false)
	save(zero, "STOP", "", 403)
	save(zero, "STOP", "2027-04-02", 403)
	save(stop, "ZERO", "", 403)
	save(zero, "ADD", "", 403)
	split := right("inputAmount")
	actions(zero, false)
	save(zero, "ADD", "", 403)
	m.revoke(split)
	m.revoke(operation)
	amount := right("inputOperation", "inputAmount")
	actions(zero, true)
	actions(stop, false)
	if u.counts() != [3]int{2, 2, 2} {
		t.Fatal("拒绝和列表不可增加原件", u.counts())
	}
	added := save(zero, "ADD", "", 200)
	m.revoke(amount)
	locate := right("inputOperation", "inputTarget")
	actions(stop, true)
	reset := save(stop, "ZERO", "", 200)
	if added["value"].(planBody)["amount"] != "50" || reset["stopUntil"] != nil || u.counts() != [3]int{2, 4, 4} {
		t.Fatal("按同一授予更正和清除截止", added, reset)
	}
	t.Log("算零改附加和停止改算零", added["revision"], reset["revision"], u.counts())
	m.revoke(locate)
	right("inputOperation", "inputRate", "quantity", "inputUnit")
	actions(reset, false)
	grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputRate", "quantity", "inputUnit"}, nil, u.g)
	actions(reset, true)
	data := planBody{"target": stop["target"], "expectedRevision": reset["revision"], "directive": "ADD", "value": manual321("DAY")}
	path := inputs321 + "/" + stop["id"].(string)
	measured := m.clerk.call("POST", path+"/revisions", data, foundation.NewID(), 200)
	removed := m.clerk.call("POST", path+"/withdrawals", planBody{"expectedRevision": measured["revision"]}, foundation.NewID(), 200)
	old := m.clerk.call("GET", inputOriginal321(stop), nil, "", 200)
	if old["stopUntil"] != next || removed["withdrawn"] != true || u.counts() != [3]int{2, 6, 6} {
		t.Fatal("补量价读、更正、撤行应保留原截止", old, removed, u.counts())
	}
	t.Log("按原位更正量价、撤回、原截止", measured["revision"], removed["revision"], old["stopUntil"])
}

func TestPayrollStopRuleReference321(t *testing.T) {
	const hired = "2027-04-10"
	main := newPayrollNamed(t, "MONTH", "321 兼岗停止只影响同组实际在任段")
	side := main.secondPost(hired)
	side.award("FIRST", hired, "2000", nil)
	u, _ := unitPayrollCase321(main, start321, start321)
	side.membership(u.g, hired, "兼岗十日起任", "")
	m := u.clerk
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	x, y := fixed321("KEEP-321", "0"), fixed321("SIDE-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	y["name"] = "十日起项目"
	second := u.rule(first, hired, 200, x, y)
	stop := u.entry(y, day321, "STOP", nil)
	delete(stop, "value")
	stop["target"].(planBody)["assignmentId"] = side.id
	original := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	other := func() planBody {
		t.Helper()
		trial := side.run(u.periodID, foundation.NewID())
		if trial["gross"] != "1400.00" {
			t.Fatal("兼岗应为 2000 × 21/30，停止项目不加钱", trial["id"], trial["gross"])
		}
		return trial
	}
	before, sideBefore := u.trial("8300.00"), other()
	change := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "from": start321, "expectedRevision": second["revision"], "sourceRevision": first["revision"], "elements": []planBody{x}}
	status, early, err := u.b.response("POST", ruleAPI, change, foundation.NewID())
	must(t, err)
	t.Log("1、10 日规则、兼岗停止及修订、主兼试算、移除前九天返回", first["revision"], second["revision"], original["id"], original["revision"], before["id"], sideBefore["id"], status)
	if status != 200 {
		t.Fatal("兼岗尚未起任，前九天允许移除", early)
	}
	counts, inputs := ruleCounts(main), u.counts()
	change["from"], change["expectedRevision"], change["sourceRevision"] = hired, early["revision"], second["revision"]
	u.b.call("POST", ruleAPI, change, foundation.NewID(), 409)
	if ruleCounts(main) != counts || u.counts() != inputs || counts != [3]int{1, 3, 3} {
		t.Fatal("实际停止段不得移除，拒绝后不留修订或回执", ruleCounts(main), u.counts())
	}
	got := u.b.call("GET", inputOriginal321(original), nil, "", 200)
	if got["directive"] != "STOP" || got["revision"] != original["revision"] || got["stopUntil"] != nil {
		t.Fatal("保留无截止停止原件", got)
	}
	after, sideAfter := u.trial("8210.00"), other() // 8,000 + 300 × 21/30.
	for _, trial := range []planBody{before, sideBefore, after, sideAfter} {
		u.replay(trial)
	}
	t.Log("前段更正、后段拒绝后规则计数、主兼试算", early["revision"], counts, after["id"], sideAfter["id"])
}

func TestPayrollStopRuleGroupGap321(t *testing.T) {
	const cut = "2027-04-10"
	u, member := newUnitPayrollFrom321(t, "321 无截止停止中间改归另一组", start321)
	b := u.payGroup("TEMP-321", "CALENDAR", 12)
	u.memberCalendar(b, "2027-04", "", "", "")
	m := u.clerk
	grantCalculationRole(m, u.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g, b)
	grantCalculationRole(m, u.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, u.g, b)
	owner := m.create("rule-only-321", m.owner, m.password)
	grantCalculationRole(m, owner, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g, b)
	grantCalculationRole(m, owner, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, u.g, b)
	rules := u.f.login("rule-only-321", m.password)
	x, y := fixed321("KEEP-321", "0"), fixed321("SWITCH-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	second := u.rule(first, cut, 200, x, y)
	last := u.rule(second, middle321, 200, x, y)
	stop := u.entry(y, day321, "STOP", nil)
	delete(stop, "value")
	original := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	all := u.trial("8000.00")
	change := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "expectedRevision": last["revision"], "elements": []planBody{x}}
	remove := func(source planBody, want int) planBody {
		t.Helper()
		change["from"], change["sourceRevision"] = source["from"], source["revision"]
		counts := ruleCounts(u.payrollCase)
		got := rules.call("POST", ruleAPI, change, foundation.NewID(), want)
		if want == 409 && ruleCounts(u.payrollCase) != counts {
			t.Fatal("拒绝移除不得留下修订和回执")
		}
		if want == 200 {
			change["expectedRevision"] = got["revision"]
		}
		return got
	}
	remove(second, 409)
	move := func(from string, g, prior planBody) planBody {
		return u.b.call("POST", u.term+"/membership", planBody{"from": from, "correct": true, "expectedVersion": prior["revision"], "shares": []planBody{{"groupId": g["id"], "percent": "100"}}}, foundation.NewID(), 200)
	}
	away := move(cut, b, member)
	back := move(middle321, u.g, away)
	moved := u.trial("8060.00") // Only the other calendar pays 300 × 6/30.
	remove(first, 409)
	remove(last, 409)
	changed := remove(second, 200)
	after := u.trial("8000.00")
	removed := u.b.call("POST", inputs321+"/"+original["id"].(string)+"/withdrawals", planBody{"expectedRevision": original["revision"]}, foundation.NewID(), 200)
	resumed := u.trial("8240.00")
	early := remove(first, 200)
	for _, trial := range []planBody{all, moved, after, resumed} {
		u.replay(trial)
	}
	t.Log("全期停止原件、转出与转回、移除空档、撤行、移除前段", original["revision"], away["revision"], back["revision"], changed["revision"], removed["revision"], early["revision"])
	t.Log("停止、转组、中段移除、撤回的试算", all["id"], moved["id"], after["id"], resumed["id"])
}

// April 2027 has eleven weekdays on either side of the 16th. Supply the
// confirmed dates independently of the payroll calendar under test.
func aprilAttendance321(t *testing.T, label string) (*unitPayroll321, []string) {
	t.Helper()
	x := newPayrollNamed(t, "MONTH", label)
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	group := x.payGroup("MEAL-321", "WEEKDAYS", 10)
	x.membership(group, start321, "主岗计薪", "")
	cal := x.memberCalendar(group, "2027-04", "", "", "")
	days := []string{
		"2027-04-01", "2027-04-02", "2027-04-05", "2027-04-06", "2027-04-07", "2027-04-08",
		"2027-04-09", "2027-04-12", "2027-04-13", "2027-04-14", "2027-04-15",
		"2027-04-16", "2027-04-19", "2027-04-20", "2027-04-21", "2027-04-22", "2027-04-23",
		"2027-04-26", "2027-04-27", "2027-04-28", "2027-04-29", "2027-04-30",
	}
	actual := cal["days"].([]any)
	if len(actual) != len(days) {
		t.Fatal("四月应有 22 个工作日", actual)
	}
	for i, d := range days {
		if actual[i] != d {
			t.Fatal("四月工作日", d, actual[i])
		}
	}
	m := x.newPeriodClerk()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, group)
	t.Log("任职、薪资组、日历、所属期", x.id, group["id"], cal["id"], cal["periodId"])
	return &unitPayroll321{payrollCase: x, clerk: m, g: group, cal: cal, periodID: cal["periodId"].(string)}, days
}

// Compare each element's basis references without regard to order (230).
// Keep both originals intact and preserve the order of elements and bands.
func comparableRuleElements321(t *testing.T, elements []any) []any {
	t.Helper()
	copyRow := func(raw any) planBody {
		row := maps.Clone(raw.(planBody))
		if rate, ok := row["rate"].(string); ok {
			// Numeric columns may omit trailing zeros.
			value, valid := new(big.Rat).SetString(rate)
			if !valid {
				t.Fatal("无效单价", rate)
			}
			row["rate"] = value.RatString()
		}
		return row
	}
	out := slices.Clone(elements)
	for i, raw := range out {
		element := copyRow(raw)
		if bands, ok := element["bands"].([]any); ok {
			rows := slices.Clone(bands)
			for j, band := range rows {
				rows[j] = copyRow(band)
			}
			element["bands"] = rows
		}
		if bases, ok := element["bases"].([]any); ok {
			refs := slices.Clone(bases)
			slices.SortFunc(refs, func(left, right any) int {
				l, r := left.(planBody), right.(planBody)
				return cmp.Or(cmp.Compare(l["elementId"].(string), r["elementId"].(string)),
					cmp.Compare(l["scope"].(string), r["scope"].(string)))
			})
			element["bases"] = refs
		}
		out[i] = element
	}
	return out
}

func (u *unitPayroll321) checkRuleVersions321(versions ...planBody) {
	u.t.Helper()
	for _, v := range versions {
		got := u.b.call("GET", ruleAPI+"/"+v["id"].(string)+"/revisions/"+v["revision"].(string), nil, "", 200)
		actual := comparableRuleElements321(u.t, got["elements"].([]any))
		want := comparableRuleElements321(u.t, v["elements"].([]any))
		if got["revision"] != v["revision"] || len(actual) == 0 || !reflect.DeepEqual(actual, want) {
			u.t.Fatal("按原修订回读完整计薪规则", got)
		}
	}
}

func TestPayrollRuleElementComparison321(t *testing.T) {
	ref := func(id, scope string) planBody { return planBody{"elementId": id, "scope": scope} }
	rule := func() []any {
		return []any{
			planBody{"id": "A", "rate": "25.50"},
			planBody{"id": "B", "bands": []any{planBody{"from": "0", "rate": "1.20"}, planBody{"from": "10", "rate": "2"}}},
			planBody{"id": "C", "bases": []any{ref("B", "FULL_PERIOD"), ref("A", "COVERED")}},
		}
	}
	input := rule()
	want := comparableRuleElements321(t, input)
	if !reflect.DeepEqual(input, rule()) {
		t.Fatal("比较改写了原规则")
	}
	check := func(name string, equal bool, edit func([]any)) {
		t.Helper()
		got, before := rule(), rule()
		edit(got)
		edit(before)
		if reflect.DeepEqual(comparableRuleElements321(t, got), want) != equal {
			t.Error(name)
		}
		if !reflect.DeepEqual(got, before) {
			t.Fatal(name, "比较改写了回读结果")
		}
	}
	check("引用换序", true, func(v []any) { slices.Reverse(v[2].(planBody)["bases"].([]any)) })
	check("同序单价尾零", true, func(v []any) {
		v[0].(planBody)["rate"] = "25.5"
		v[1].(planBody)["bands"].([]any)[0].(planBody)["rate"] = "1.2"
	})
	for name, bases := range map[string][]any{
		"缺项":   {ref("B", "FULL_PERIOD")},
		"重复":   {ref("B", "FULL_PERIOD"), ref("B", "FULL_PERIOD")},
		"多项":   {ref("B", "FULL_PERIOD"), ref("A", "COVERED"), ref("A", "COVERED")},
		"换项目":  {ref("B", "FULL_PERIOD"), ref("D", "COVERED")},
		"改范围":  {ref("B", "FULL_PERIOD"), ref("A", "FULL_PERIOD")},
		"互换范围": {ref("B", "COVERED"), ref("A", "FULL_PERIOD")},
	} {
		check(name, false, func(v []any) { v[2].(planBody)["bases"] = slices.Clone(bases) })
	}
	check("项目换序", false, func(v []any) { v[0], v[1] = v[1], v[0] })
	check("分档换序", false, func(v []any) { slices.Reverse(v[1].(planBody)["bands"].([]any)) })
	check("单价变化", false, func(v []any) { v[0].(planBody)["rate"] = "25.51" })
}

type mealPart321 struct {
	from, quantity, amount string
	program                planBody
}

func (u *unitPayroll321) checkMeal321(trial, source planBody, want ...mealPart321) {
	u.t.Helper()
	if trial["attendanceRevision"] != source["revision"] {
		u.t.Fatal("须采用本次确认的出勤", trial["attendanceRevision"], source["revision"])
	}
	parts := make(map[string]planBody)
	for _, raw := range trial["lines"].([]any) {
		line := raw.(planBody)
		if line["resultItem"] != "MEAL-321" {
			continue
		}
		day := line["from"].(string)
		if parts[day] != nil {
			u.t.Fatal("餐补行重复", day)
		}
		parts[day] = line
	}
	if len(parts) != len(want) {
		u.t.Fatal("餐补行数", parts)
	}
	var adoption string
	for _, part := range want {
		line := parts[part.from]
		calc, _ := line["calculation"].(planBody)
		basis, _ := line["time"].(planBody)
		id, _ := basis["adoptionId"].(string)
		if line["displayAmount"] != part.amount || calc["quantity"] != part.quantity ||
			calc["programRevision"] != part.program["revision"] || basis["revision"] != source["revision"] ||
			basis["days"] != source["days"] || calc["fullQuantity"] != strconv.Itoa(int(source["days"].(float64))) || basis["kind"] != "attendance" || !foundation.ValidID(id) ||
			(adoption != "" && id != adoption) || line["originalLine"] == nil {
			u.t.Fatal("餐补原行应保留当段规则、数量、金额和整月确认采用", part.from, line)
		}
		adoption = id
		u.t.Log("工资、原行、毛薪、起日、规则、出勤、采用、当段天数、金额", trial["id"], line["originalLine"], trial["gross"],
			part.from, calc["programRevision"], basis["revision"], adoption, calc["quantity"], line["displayAmount"])
	}
	u.timeCount321(source, 1)
}

func TestPayrollAprilPriceChange321(t *testing.T) {
	u, days := aprilAttendance321(t, "四月餐补调价")
	item := planBody{"id": foundation.NewID(), "code": "MEAL-321", "name": "出勤餐补", "method": "PER_UNIT",
		"proration": "NONE", "unit": "DAY", "quantityKind": "attendance", "rate": "25.50"}
	first := u.rule(nil, start321, 200, item)
	path := u.attendance321()
	total := u.b.call("POST", path, planBody{"days": 22}, foundation.NewID(), 200)
	old := u.trial("8561.00")
	u.checkMeal321(old, total, mealPart321{start321, "22", "561.00", first})

	item["rate"] = "27.00"
	next := u.rule(first, middle321, 200, item)
	const issue = "期间内待遇或计薪归属分段，请在出勤月结补齐实际日期"
	checkTrialDesk321(t, u.payrollCase, u.periodID, issue)
	rows := trialRows321(u.payrollCase)
	key := foundation.NewID()
	blocked := u.b.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, key, 409)
	if after := trialRows321(u.payrollCase); after != rows || blocked["message"] != issue || blocked["code"] != "M10_CONFLICT" {
		t.Fatal("调价后不能拆分无日期的整月数量，拒绝不新增", blocked)
	}
	m := u.clerk
	m.groupDuty(m.payrollRole("本组核算无出勤读", "payroll.read", "payroll.run"), nil, u.g)
	m.clerk.call("GET", path+"&revision="+total["revision"].(string), nil, "", 403)
	redacted := m.clerk.call("POST", u.term+"/trials", planBody{"periodId": u.periodID}, foundation.NewID(), 409)
	if after := trialRows321(u.payrollCase); after != rows || redacted["message"] != "计薪依据待核" {
		t.Fatal("无出勤现权仅给通用提示，拒绝不新增", redacted)
	}
	t.Log("缺实际日期，拒绝请求、前后行数、有权与无权提示", key, rows, blocked["message"], redacted["message"])
	dated := u.b.call("POST", path, planBody{"days": 22, "dates": days, "expectedRevision": total["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	repriced := u.run(u.periodID, key)
	if repriced["gross"] != "8577.50" {
		t.Fatal("基本工资加 25.50 × 11 和 27.00 × 11", repriced["gross"])
	}
	u.checkMeal321(repriced, dated, mealPart321{start321, "11", "280.50", first}, mealPart321{middle321, "11", "297.00", next})
	zero := u.b.call("POST", path, planBody{"days": 0, "expectedRevision": dated["revision"]}, foundation.NewID(), 200)
	checkBasisDesk321(t, u.payrollCase, u.periodID, true)
	none := u.trial("8000.00")
	u.checkMeal321(none, zero, mealPart321{start321, "0", "0.00", first}, mealPart321{middle321, "0", "0.00", next})
	u.checkRuleVersions321(first, next)
	for _, v := range []planBody{old, repriced, none} {
		u.replay(v)
	}
}

func TestPayrollAprilBands321(t *testing.T) {
	u, days := aprilAttendance321(t, "四月餐补整月择档")
	item := planBody{"id": foundation.NewID(), "code": "MEAL-321", "name": "分档餐补", "method": "BANDED",
		"proration": "NONE", "unit": "DAY", "quantityKind": "attendance", "bands": []planBody{
			{"from": "0", "until": "10", "rate": "25.50"}, {"from": "10", "rate": "27.00"}}}
	other := fixed321("OTHER-321", "11")
	other["months"] = []int{5}
	first := u.rule(nil, start321, 200, item, other)
	path := u.attendance321()
	actual := append(slices.Clone(days[:5]), days[11:16]...)
	nine := u.b.call("POST", path, planBody{"days": 9, "dates": actual[:9]}, foundation.NewID(), 200)
	low := u.trial("8229.50")
	u.checkMeal321(low, nine, mealPart321{start321, "9", "229.50", first})
	ten := u.b.call("POST", path, planBody{"days": 10, "dates": actual, "expectedRevision": nine["revision"]}, foundation.NewID(), 200)
	high := u.trial("8270.00")
	u.checkMeal321(high, ten, mealPart321{start321, "10", "270.00", first})

	other["amount"] = "12"
	next := u.rule(first, middle321, 200, item, other)
	split := u.trial("8270.00")
	u.checkMeal321(split, ten, mealPart321{start321, "5", "135.00", first}, mealPart321{middle321, "5", "135.00", next})
	u.checkRuleVersions321(first, next)
	for _, v := range []planBody{low, high, split} {
		u.replay(v)
	}
}

func TestPayrollAprilCappedBasis321(t *testing.T) {
	u := newUnitPayroll321(t, "四月计薪次序和原比例")
	base, extra := u.wage(), fixed321("EXTRA-321", "1000")
	// Submit BASIC first but make its ID sort after EXTRA on every database read.
	base["id"] = "c2000000-0000-4000-8000-000000000001"
	extra["id"] = "79000000-0000-4000-8000-000000000002"
	ref := func(item planBody) planBody { return planBody{"elementId": item["id"], "scope": "FULL_PERIOD"} }
	ratio := planBody{"id": foundation.NewID(), "code": "PCT-321", "name": "基薪比例", "method": "PERCENTAGE",
		"proration": "CALENDAR", "percent": "10", "bases": []planBody{ref(base)}}
	check := func(program planBody, gross, amount, from string) planBody {
		t.Helper()
		v := u.trial(gross)
		count := 0
		for _, raw := range v["lines"].([]any) {
			line := raw.(planBody)
			if line["resultItem"] != "PCT-321" {
				continue
			}
			count++
			if line["from"] != from || line["displayAmount"] != amount || line["calculation"].(planBody)["programRevision"] != program["revision"] {
				t.Fatal("按本版比例基准、上限及覆盖顺序计算", line)
			}
			t.Log("工资、原行、毛薪、起日、规则、比例金额", v["id"], line["originalLine"], v["gross"], from, program["revision"], amount)
		}
		if count != 1 {
			t.Fatal("应有一行比例工资", count)
		}
		return v
	}
	one := u.rule(nil, start321, 200, base, extra, ratio)
	first := check(one, "9800.00", "800.00", start321)
	ratio["bases"] = []planBody{ref(base), ref(extra)}
	two := u.rule(one, start321, 200, base, extra, ratio)
	both := check(two, "9900.00", "900.00", start321)
	ratio["maximum"] = "850"
	three := u.rule(two, start321, 200, base, extra, ratio)
	u.stopFirst321(ratio, start321)
	half := check(three, "9425.00", "425.00", middle321)

	rows := ruleCounts(u.payrollCase)
	invalid := maps.Clone(ratio)
	invalid["bases"] = []planBody{ref(ratio)}
	u.rule(three, start321, 422, base, extra, invalid)
	other := maps.Clone(ratio)
	other["id"], other["code"], other["bases"] = foundation.NewID(), "LOOP-321", []planBody{ref(ratio)}
	invalid["bases"] = []planBody{ref(other)}
	u.rule(three, start321, 422, base, extra, invalid, other)
	if ruleCounts(u.payrollCase) != rows {
		t.Fatal("直接和间接循环必须拒绝，规则及成功回执零增")
	}
	t.Log("循环拒绝前后规则、修订、回执", rows)
	u.checkRuleVersions321(one, two, three)
	for _, v := range []planBody{first, both, half} {
		u.replay(v)
	}
}
