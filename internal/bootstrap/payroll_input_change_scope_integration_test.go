//go:build integration

package bootstrap_test

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollStopPayerChange321(t *testing.T) {
	testStopPayerChange321(t, false)
}

func TestPayrollStopPayerShorten321(t *testing.T) {
	testStopPayerChange321(t, true)
}

func testStopPayerChange321(t *testing.T, shorten bool) {
	x := newPayrollNamed(t, "MONTH", "321 停止后薪资组付款主体期中变更")
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	e := newEffectCase321(x, "2027-04")
	u, m, first, cal, earlier, start, aRead, empRead := e.unitPayroll321, e.clerk, e.g, e.cal, e.earlier, e.start, e.aRead, e.empRead
	fields := []string{"inputTarget", "inputOperation", "inputAmount"}
	item := fixed321("BOTH-321", "300")
	u.rule(nil, start321, 200, u.wage(), item)
	plain := u.trial("8300.00")
	data := u.entry(item, "2027-04-10", "STOP", nil)
	delete(data, "value")
	initial := foundation.NewID()
	stop := u.b.call("POST", inputs321, data, initial, 200)
	before := u.trial("8000.00")
	second, rev := e.change(first, middle321, earlier["employerId"].(string), "")
	r2 := x.memberCalendar(second, "2027-04", "2027-05-11", "第二版支付日", cal["revision"].(string))
	after := u.trial("8000.00")
	t.Log("换付款主体、归属修订、停止原号和修订、正常与停止前后", second["revision"], rev["revision"], stop["id"], stop["revision"], plain["id"], before["id"], after["id"])
	path := inputs321 + "/" + stop["id"].(string)
	check := func(withdraw, correct bool) {
		t.Helper()
		page := m.clerk.call("GET", inputs321+"?inputId="+stop["id"].(string), nil, "", 200)
		row := page["items"].([]any)[0].(planBody)
		actions, _ := row["actions"].([]any)
		if row["revision"] != stop["revision"] || slices.Contains(actions, "withdraw") != withdraw || slices.Contains(actions, "correct") != correct {
			t.Error("依实际影响的付款主体核动作", actions, withdraw, correct)
		}
	}
	action := "withdraw"
	endpoint := path + "/withdrawals"
	key := foundation.NewID()
	cmd := planBody{"expectedRevision": stop["revision"]}
	if shorten {
		action = "correct"
		endpoint = path + "/revisions"
		cmd["target"], cmd["directive"], cmd["stopUntil"] = stop["target"], "STOP", middle321
	}
	receipt := inputs321 + "/receipts/" + action + "/" + key
	right := a.PayrollInputWithdraw
	if shorten {
		right = a.PayrollInputCorrect
	}
	observed, reset := effectEvidence321(u, right, stop, cal, r2, first, second)
	preview := func(ok bool) {
		t.Helper()
		if !shorten {
			return
		}
		q := planBody{"periodId": u.periodID, "businessAt": "2027-04-10", "directive": "STOP", "inputId": stop["id"], "expectedRevision": stop["revision"], "draft": planBody{}, "stopUntil": middle321}
		choices := m.clerk.call("POST", inputs321+"/target-query", q, "", 200)["items"].([]any)
		seen := false
		for _, raw := range choices {
			option := raw.(planBody)
			if option["elementId"] != item["id"] {
				continue
			}
			seen = true
			t.Log("缩段预览", option["directives"], option["changedFields"])
			list, _ := option["directives"].([]any)
			if slices.Contains(list, "STOP") != ok || ok && !reflect.DeepEqual(option["changedFields"], []any{"inputTarget"}) {
				t.Error("缩段预览应与实际更正同权", ok, list, option["changedFields"])
			}
		}
		if ok && !seen {
			t.Error("齐权应能从原目标缩短停止")
		}
	}
	try := func(want int) planBody {
		t.Helper()
		code, out, err := m.clerk.response("POST", endpoint, cmd, key)
		must(t, err)
		t.Log("申请、动作、状态、修订、计数", key, action, code, out["revision"], u.counts())
		if code != want {
			t.Fatalf("%s 应返回 %d，实际 %d", action, want, code)
		}
		return out
	}
	deny := func() {
		t.Helper()
		check(false, false)
		preview(false)
		try(403)
		u.assertEffectCount321(1)
		m.clerk.call("GET", inputOriginal321(stop), nil, "", 200)
		m.clerk.call("GET", receipt, nil, "", 404)
		if u.counts() != [3]int{1, 1, 1} {
			t.Fatal("拒写应保留原计数")
		}
	}
	read := func() string {
		return grantCalculationRoleFrom(m, m.account, a.PayrollInputRead, fields, nil, &start, earlier)
	}
	grant := func() string {
		if shorten {
			return grantCalculationRoleFrom(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, &start, earlier)
		}
		return grantCalculationRoleFrom(m, m.account, a.PayrollInputWithdraw, nil, nil, &start, earlier)
	}
	deny()
	if v := u.b.call("POST", inputs321, data, initial, 200); v["revision"] != stop["revision"] || u.counts() != [3]int{1, 1, 1} {
		t.Fatal("重送首次甲单不受乙段影响")
	}
	bRead := read()
	deny()
	m.revoke(bRead)
	bAction := grant()
	deny()
	bRead = read()
	check(!shorten, shorten)
	preview(true)
	reset()
	saved := try(200)
	observed()
	u.checkEffect321(saved, r2, first, second)
	t.Log("日历受理、旧作用和回执修订", cal["revision"], r2["revision"], saved["revision"])
	post := func(code int) {
		t.Helper()
		reset()
		if got := try(code); code == 200 && got["revision"] != saved["revision"] {
			t.Fatal("同键应返回原版")
		}
		if code == 200 {
			observed()
		}
		u.assertEffectCount321(4)
		if u.counts() != [3]int{1, 2, 2} {
			t.Fatal("只应新增一个后继和成功回执")
		}
		if r := m.clerk.call("GET", receipt, nil, "", 200); r["revision"] != saved["revision"] {
			t.Fatal("已办回执指向确切后继")
		}
		m.clerk.call("GET", inputOriginal321(stop), nil, "", 200)
	}
	post(200)
	want := map[string]any{start321: "150.00", middle321: "150.00"}
	gross := "8300.00"
	if shorten {
		want[start321] = "90.00"
		gross = "8240.00"
	}
	restored := u.trial(gross)
	for _, v := range []planBody{after, restored} {
		amounts := map[string]any{}
		for _, raw := range v["lines"].([]any) {
			l := raw.(planBody)
			if l["componentId"] == item["id"] {
				amounts[l["from"].(string)] = l["displayAmount"]
			}
		}
		t.Log("原工资与两段实际金额", v["id"], amounts)
		if v["id"] == after["id"] && len(amounts) != 0 || v["id"] == restored["id"] && !reflect.DeepEqual(amounts, want) {
			t.Error("停止及恢复时两段实际金额", amounts, want)
		}
	}
	// The original command affected B even after historical changes put
	// the same date back under A. The successful request cannot be rebound.
	back, _ := e.change(second, middle321, first["employerId"].(string), "")
	r3 := x.memberCalendar(back, "2027-04", "2027-05-12", "第三版支付日", r2["revision"].(string))
	t.Log("第三版日历", r3["revision"])
	m.revoke(bAction)
	post(403)
	grant()
	post(200)
	m.revoke(bRead)
	post(403)
	bRead = read()
	post(200)
	// A new operation must not inherit an earlier command's B effect.
	if shorten {
		// With assignment read alone revoked, there is no basis for a fresh decision.
		m.revoke(empRead)
		verifyActions := func(want bool) {
			t.Helper()
			row := m.clerk.call("GET", inputs321+"?inputId="+stop["id"].(string), nil, "", 200)["items"].([]any)[0].(planBody)
			actions, _ := row["actions"].([]any)
			if row["revision"] != saved["revision"] || slices.Contains(actions, "correct") != want || slices.Contains(actions, "withdraw") != want {
				t.Fatal("单撤及恢复原岗读时办理动作", actions)
			}
		}
		verifyActions(false)
		laterCmd := maps.Clone(cmd)
		laterCmd["expectedRevision"], laterCmd["stopUntil"] = saved["revision"], "2027-04-15"
		m.clerk.call("POST", endpoint, laterCmd, foundation.NewID(), 403)
		m.clerk.call("POST", path+"/withdrawals", planBody{"expectedRevision": saved["revision"]}, foundation.NewID(), 403)
		m.clerk.call("GET", inputOriginal321(saved), nil, "", 200)
		post(200)
		m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
		verifyActions(true)
		m.revoke(bRead)
		post(403)
		v3 := maps.Clone(cmd)
		v3["expectedRevision"], v3["stopUntil"] = saved["revision"], "2027-04-15"
		later := foundation.NewID()
		one := m.clerk.call("POST", endpoint, v3, later, 200)
		two := m.clerk.call("POST", endpoint, v3, later, 200)
		if one["revision"] != two["revision"] || u.counts() != [3]int{1, 3, 3} {
			t.Fatal("仅甲新办及同键重送")
		}
		u.assertEffectCount321(6)
		changed := u.trial("8250.00")
		u.replay(changed)
		t.Log("新键改截止、修订及8250", later, one["revision"], changed["id"])
	}
	m.revoke(aRead)
	m.clerk.call("GET", inputOriginal321(stop), nil, "", 404)
	m.clerk.call("GET", receipt, nil, "", 404)
	grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	m.clerk.call("GET", inputOriginal321(stop), nil, "", 200)
	m.clerk.call("GET", receipt, nil, "", 200)
	for _, v := range []planBody{plain, before, after, restored} {
		u.replay(v)
	}
	t.Log("双侧授权、更正归属和恢复工资原号", saved["revision"], back["revision"], restored["id"])
}

func TestPayrollAllowanceOutsideGrossCents321(t *testing.T) {
	u := newUnitPayroll321(t, "321 毛薪后月津贴改显示编号仍按原项分币")
	grant, cmd := newAllowance226(u.payrollCase, "SKILL", "技能津贴", "2.47", "MONTH", "ASSIGNMENT", "ALLOWANCE", start321)
	item := planBody{"id": foundation.NewID(), "code": "SKILL-321", "name": "技能津贴", "method": "ADOPTED_AMOUNT", "sourceComponentId": cmd["componentId"], "proration": "CALENDAR"}
	basic := u.wage()
	first := u.rule(nil, start321, 200, basic, item)
	regular := u.trial("8002.47")
	def := maps.Clone(regular["lines"].([]any)[0].(planBody)["member"].(planBody)["processing"].(planBody))
	def["from"], def["expectedVersion"], def["rule"] = start321, def["revision"], "BASIC-GROSS-ALLOWANCE/v1"
	u.b.call("POST", payrollAPI+"/definitions", def, foundation.NewID(), 200)
	whole := u.trial("8000.00")
	renamed := maps.Clone(item)
	renamed["code"] = "SKILL-NEW"
	next := u.rule(first, middle321, 200, basic, renamed)
	split := u.trial("8000.00")
	t.Log("月津贴、规则前后、汇总前、汇总后整月及切分", grant["allowanceId"], first["revision"], next["revision"], regular["id"], whole["id"], split["id"])
	amounts := map[string]any{}
	for _, raw := range split["lines"].([]any) {
		line := raw.(planBody)
		if line["allowance"] == nil {
			continue
		}
		if line["exact"] != "247/200" {
			t.Error("每半月精确金额", line["exact"])
		}
		amounts[line["from"].(string)] = line["displayAmount"]
	}
	t.Log("同一待遇前后两段", amounts)
	if !reflect.DeepEqual(amounts, map[string]any{start321: "1.24", middle321: "1.23"}) {
		t.Error("毛薪后同一待遇合计须守原月额")
	}
	for _, v := range []planBody{regular, whole, split} {
		u.replay(v)
	}
	comp := u.b.call("GET", payrollAPI+"/trials/"+split["id"].(string)+"/comparison?previousTrialId="+whole["id"].(string), nil, "", 200)
	if comp["difference"] != "0.00" {
		t.Error("先汇总毛薪的整单差额仍为零", comp["difference"])
	}
	show := func(side string) []string {
		var values []string
		for _, raw := range comp["rows"].([]any) {
			l, ok := raw.(planBody)[side].(planBody)
			if ok && (l["resultItem"] == item["code"] || l["resultItem"] == renamed["code"]) {
				if raw.(planBody)["difference"] != nil {
					t.Error("一对二的原行不可直接计算行差", raw.(planBody)["difference"])
				}
				values = append(values, l["displayAmount"].(string))
			}
		}
		slices.Sort(values)
		return values
	}
	if a, b := show("before"), show("current"); !slices.Equal(a, []string{"2.47"}) || !slices.Equal(b, []string{"1.23", "1.24"}) {
		t.Error("双版应保留两边原行金额", a, b)
	}
}

type effectCase321 struct {
	*unitPayroll321
	member, earlier planBody
	move            func(planBody, string, string) planBody
	start           time.Time
	aRead, empRead  string
}

func newEffectCase321(x *payrollCase, month string) *effectCase321 {
	t := x.t
	t.Helper()
	h := &legal206{t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	other := h.create("PAYEE-321", "CN", "legal_person")["id"].(string)
	x.declare226(other, "payroll")
	first := x.payGroup("PAYER-321", "CALENDAR", 10)
	move := func(group planBody, day, payer string) planBody {
		t.Helper()
		return x.b.call("POST", payrollAPI+"/groups", planBody{"id": first["id"], "expectedVersion": group["revision"], "from": day, "code": first["code"], "name": first["name"], "employerId": payer, "definitionId": first["definitionId"], "basis": "CALENDAR", "payDay": 10}, foundation.NewID(), 200)
	}
	const prior = "2026-11-02"
	earlier := move(first, prior, other)
	first = move(earlier, "2026-11-03", first["employerId"].(string))
	member := x.membership(first, start321, "整月同一薪资组", "")
	cal := x.memberCalendar(first, month, "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	empRead := m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	u := &unitPayroll321{x, m, first, cal, cal["periodId"].(string)}
	start, err := time.ParseInLocation(time.DateOnly, prior, foundation.Shanghai)
	must(t, err)
	fields := []string{"inputTarget", "inputOperation", "inputAmount"}
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, first)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, first)
	grantCalculationRoleFrom(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, &start, earlier)
	grantCalculationRoleFrom(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, &start, earlier)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, fields, nil, first)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, fields[1:], first)
	aRead := grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, first)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, first)

	return &effectCase321{u, member, earlier, move, start, aRead, empRead}
}
func (e *effectCase321) change(previous planBody, at, payer, eligibility string) (planBody, planBody) {
	e.t.Helper()
	group := e.move(previous, at, payer)
	share := planBody{"groupId": group["id"], "percent": "100"}
	if eligibility != "" {
		share["eligibility"] = eligibility
	}
	e.member = e.b.call("POST", e.term+"/membership", planBody{"from": at, "expectedVersion": e.member["revision"], "correct": true, "shares": []planBody{share}}, foundation.NewID(), 200)
	return group, e.member
}
func (e *effectCase321) withB() (string, string) {
	m := e.clerk
	return grantCalculationRoleFrom(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, &e.start, e.earlier),
		grantCalculationRoleFrom(m, m.account, a.PayrollInputWithdraw, nil, nil, &e.start, e.earlier)
}

// Capture the resolved targets at the X03 boundary, leaving every decision
// to the production guard in its real transaction.
type effectGuard321 struct {
	a.Guard
	observe func(a.Intent)
}

func (g effectGuard321) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	g.observe(in)
	return g.Guard.Decide(ctx, in)
}

func effectEvidence321(u *unitPayroll321, action string, stop, accepted, at, first, second planBody) (func(), func()) {
	u.t.Helper()
	s := u.f.runtime.Payroll.(*payrollpg.Store)
	real := s.InputPolicy.Decide
	u.t.Cleanup(func() { s.InputPolicy.Decide = real })
	var seen atomic.Uint32
	observe := func(in a.Intent) {
		fact := in.PayrollInput
		if in.Action != action || fact == nil || fact.InputID != stop["id"] || fact.Revision != stop["revision"] || fact.Original == nil {
			return
		}
		prev := fact.Original
		if prev.CalendarID != at["id"] || prev.PeriodID != at["periodId"] || prev.AssignmentID != u.id || prev.ElementID != stop["target"].(planBody)["elementId"] || prev.Operation != "stop" || prev.Dates != (foundation.Period{From: start321, Until: "2027-05-01"}) {
			return
		}
		if action == a.PayrollInputWithdraw && len(in.Fields) != 0 || action == a.PayrollInputCorrect && !slices.Equal(in.Fields, []string{"inputTarget"}) {
			return
		}
		if prev.CalendarRevision == accepted["revision"] && len(prev.Spans) == 1 {
			seg := prev.Spans[0]
			if seg.Group.Payer == first["employerId"] && seg.Group.Group == first["id"] && seg.Group.Definition == first["definitionId"] && seg.CalendarRevision == prev.CalendarRevision && seg.CalendarID == prev.CalendarID && seg.AssignmentID == u.id && seg.PeriodID == prev.PeriodID && seg.Dates == prev.Dates {
				seen.Or(1)
			}
			return
		}
		if prev.CalendarRevision != at["revision"] || len(prev.Spans) != 2 {
			return
		}
		for i, group := range []planBody{first, second} {
			seg := prev.Spans[i]
			if seg.Group.Payer != group["employerId"] || seg.Group.Group != group["id"] || seg.Group.Definition != group["definitionId"] || seg.CalendarRevision != prev.CalendarRevision || seg.CalendarID != prev.CalendarID || seg.AssignmentID != u.id || seg.PeriodID != prev.PeriodID || seg.Dates.From != []string{start321, middle321}[i] || seg.Dates.Until != []string{middle321, "2027-05-01"}[i] {
				return
			}
		}
		seen.Or(2)
	}
	s.InputPolicy.Decide = func(ctx context.Context, guard a.Guard, instance, enterprise, operation string, fact payrollpg.InputPolicyFact, original *payrollpg.InputPolicyFact, fields []string) (a.Decision, error) {
		return real(ctx, effectGuard321{guard, observe}, instance, enterprise, operation, fact, original, fields)
	}
	return func() {
		u.t.Helper()
		if v := seen.Swap(0); v != 3 {
			u.t.Fatal("办理或重送须向 X03 分别传受理时甲段、办理时甲乙两段及各自日历修订", v)
		}
	}, func() { seen.Store(0) }
}

func (u *unitPayroll321) assertEffectCount321(expected int) {
	u.t.Helper()
	if n := u.f.scalar("SELECT count(*) FROM payroll.once_input_attribution"); n != expected {
		u.t.Fatalf("原归属及办理作用段合计 %d，预期 %d", n, expected)
	}
}

func (u *unitPayroll321) checkEffect321(saved, r2, first, second planBody) {
	u.t.Helper()
	const sql = `SELECT count(*) FROM payroll.once_input_attribution
WHERE instance_id=$1 AND input_revision=$2 AND prior_effect_calendar_revision=$3
 AND definition_id=$4 AND group_id=$5 AND payer_id=$6
 AND period=daterange($7::date,$8::date,'[)')`
	for i, group := range []planBody{first, second} {
		n := u.f.scalar(sql, u.f.instance, saved["revision"], r2["revision"], group["definitionId"], group["id"], group["employerId"], []string{start321, middle321}[i], []string{middle321, "2027-05-01"}[i])
		if n != 1 {
			u.t.Fatal("后继应记录办理时的两段真实主体及日历版本", i, n)
		}
	}
	u.assertEffectCount321(4)
}

func TestPayrollWithdrawAfterCalendarRemoval321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 删除并重建日历后办理原件")
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	u := newEffectCase321(x, "2027-04")
	m, emp := u.clerk, u.empRead
	item := fixed321("OLD-321", "300")
	u.rule(nil, start321, 200, u.wage(), item)
	issue := func() planBody {
		return u.b.call("POST", inputs321, u.entry(item, day321, "ADD", planBody{"amount": "10"}), foundation.NewID(), 200)
	}
	first, other := issue(), issue()
	m.revoke(emp)
	check := func(v planBody, want bool) {
		t.Helper()
		rows := m.clerk.call("GET", inputs321+"?inputId="+v["id"].(string), nil, "", 200)["items"].([]any)
		actions, _ := rows[0].(planBody)["actions"].([]any)
		if len(rows) != 1 || rows[0].(planBody)["revision"] != v["revision"] || slices.Contains(actions, "withdraw") != want {
			t.Fatal("日历、任职读及原件撤行", rows)
		}
	}
	check(first, false)
	gone := u.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": u.g["id"], "month": "2027-04", "expectedVersion": u.cal["revision"], "payDate": u.cal["payDate"], "delete": true}, foundation.NewID(), 200)
	check(first, true)
	key := foundation.NewID()
	withdraw := func(v planBody, k string, want int) planBody {
		t.Helper()
		return m.clerk.call("POST", inputs321+"/"+v["id"].(string)+"/withdrawals", planBody{"expectedRevision": v["revision"]}, k, want)
	}
	out := withdraw(first, key, 200)
	u.assertEffectCount321(3)
	rebuilt := u.memberCalendar(u.g, "2027-04", "", "", gone["revision"].(string))
	if rebuilt["id"] != gone["id"] || rebuilt["id"] != u.cal["id"] {
		t.Fatal("须为同一日历")
	}
	check(other, false)
	again := foundation.NewID()
	withdraw(other, again, 403)
	if withdraw(first, key, 200)["revision"] != out["revision"] || u.counts() != [3]int{2, 3, 3} {
		t.Fatal("日历重建不得影响已受理的范围")
	}
	u.assertEffectCount321(3)
	m.grant(m.role("employment", "enterprise", m.enterprise), u.id, "duty", nil)
	check(other, true)
	done := withdraw(other, again, 200)
	u.assertEffectCount321(5)
	t.Log("同号日历删除及重建、两原件及后继", gone["id"], gone["revision"], rebuilt["revision"], first["id"], out["revision"], other["id"], done["revision"])
}
