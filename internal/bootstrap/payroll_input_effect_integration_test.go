//go:build integration

package bootstrap_test

import (
	"maps"
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (e *effectCase321) canWithdraw(v planBody, want bool) {
	e.t.Helper()
	rows := e.clerk.clerk.call("GET", inputs321+"?inputId="+v["id"].(string), nil, "", 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(planBody)["revision"] != v["revision"] {
		e.t.Fatal("原件必须保持可读")
	}
	actions, _ := rows[0].(planBody)["actions"].([]any)
	if slices.Contains(actions, "withdraw") != want {
		e.t.Fatal("撤行权限与旧作用不符", actions, v["id"], want)
	}
}
func (e *effectCase321) withdraw(v planBody, key string, status int) planBody {
	e.t.Helper()
	before, rows := e.counts(), e.f.scalar("SELECT count(*) FROM payroll.once_input_attribution")
	saved := e.clerk.clerk.call("POST", inputs321+"/"+v["id"].(string)+"/withdrawals", planBody{"expectedRevision": v["revision"]}, key, status)
	if status != 200 {
		if e.counts() != before {
			e.t.Fatal("拒绝撤行不应写入")
		}
		e.assertEffectCount321(rows)
	}
	return saved
}
func (e *effectCase321) checkSegments(saved, cal planBody, expected ...[3]string) {
	e.t.Helper()
	rows, err := e.f.admin.Query(e.t.Context(), `SELECT prior_effect_calendar_revision::text,payer_id::text,lower(period)::text,upper(period)::text,definition_id::text,group_id::text
FROM payroll.once_input_attribution WHERE instance_id=$1 AND input_revision=$2 AND prior_effect_calendar_revision IS NOT NULL ORDER BY position`, e.f.instance, saved["revision"])
	must(e.t, err)
	defer rows.Close()
	var actual [][3]string
	for rows.Next() {
		var rev, definition, group string
		var segment [3]string
		must(e.t, rows.Scan(&rev, &segment[0], &segment[1], &segment[2], &definition, &group))
		if rev != cal["revision"] || definition != e.g["definitionId"] || group != e.g["id"] {
			e.t.Fatal("当次旧作用日历或组、定义不符", rev, group, definition)
		}
		actual = append(actual, segment)
	}
	must(e.t, rows.Err())
	e.t.Log("撤行后继、日历修订与实际旧作用", saved["revision"], cal["revision"], actual)
	if !slices.Equal(actual, expected) {
		e.t.Fatal("当次实际段不符", actual, expected)
	}
}
func TestPayrollWithdrawNewQuote321(t *testing.T)  { checkOldQuote321(t, true) }
func TestPayrollWithdrawLabelOnly321(t *testing.T) { checkOldQuote321(t, false) }
func checkOldQuote321(t *testing.T, reprice bool) {
	x, component, _, grant := mixedDecisions321(t)
	const from, day, cut, end = "2027-06-01", "2027-06-10", "2027-06-16", "2027-07-01"
	e := newEffectCase321(x, "2027-06")
	first, second := e.g["employerId"].(string), e.earlier["employerId"].(string)
	id := grant["allowanceId"].(string)
	item := planBody{"id": foundation.NewID(), "code": "CHANGE-QUOTE", "name": "基本和个人待遇", "method": "ADOPTED_AMOUNT", "proration": "CALENDAR", "sourceComponentId": component["id"]}
	program := e.rule(nil, from, 200, item)
	data := e.entry(item, day, "OVERRIDE", planBody{"amount": "300"})
	data["overrideTarget"] = "award/" + id
	old := e.b.call("POST", inputs321, data, foundation.NewID(), 200)
	before := e.trial("8300.00")
	want, restored := "8300.00", "8100.00"
	if reprice {
		later := e.b.call("POST", "/api/v1/compensation/assignments/"+x.id+"/allowances", planBody{
			"allowanceId": id, "expectedVersion": grant["revision"], "payAssignment": x.id, "planId": x.plan, "componentId": component["id"],
			"planRevision": grant["quote"].(planBody)["planRevision"], "from": cut, "mode": "FIXED", "amount": "200",
		}, foundation.NewID(), 200)
		t.Log("待遇原号及两次报价", id, grant["revision"], later["revision"])
		want, restored = "8400.00", "8150.00"
	} else {
		label := maps.Clone(item)
		label["code"] = "OTHER-NAME"
		e.rule(program, cut, 200, label)
	}
	b, _ := e.change(e.g, cut, second, "")
	after := e.trial(want)
	kept := 0
	for _, raw := range after["lines"].([]any) {
		line := raw.(planBody)
		if line["awardId"] == id {
			kept++
			if line["from"] != cut || line["until"] != end || line["displayAmount"] != "100.00" || line["adoptionId"] == nil {
				t.Fatal("保留后半月原额", line)
			}
			t.Log("保留的后段原采用", line["adoptionId"], line["revision"])
		}
	}
	if reprice && kept != 1 || !reprice && kept != 0 {
		t.Fatal("同号报价仅实际改额保留后半月", kept)
	}
	key := foundation.NewID()
	e.canWithdraw(old, reprice)
	segments := [][3]string{{first, from, cut}}
	var read string
	if !reprice {
		e.withdraw(old, key, 403)
		read, _ = e.withB()
		e.canWithdraw(old, true)
		segments = append(segments, [3]string{second, cut, end})
	}
	saved := e.withdraw(old, key, 200)
	e.checkSegments(saved, e.cal, segments...)
	back := e.trial(restored)
	e.change(b, cut, first, "")
	if !reprice {
		e.clerk.revoke(read)
		e.withdraw(old, key, 403)
		grantCalculationRoleFrom(e.clerk, e.clerk.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, &e.start, e.earlier)
	}
	if next := e.withdraw(old, key, 200); next["revision"] != saved["revision"] || e.counts() != [3]int{1, 2, 2} {
		t.Fatal("成功重送必须保持原修订")
	}
	e.assertEffectCount321(2 + len(segments))
	for _, v := range []planBody{before, after, back} {
		e.replay(v)
	}
	t.Log("覆盖原号、修订、撤行键和三次工资", old["id"], old["revision"], key, before["id"], after["id"], back["id"])
}

func TestPayrollWithdrawEligibility321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 支付主体开关、日历排除与整期停止")
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	e := newEffectCase321(x, "2027-04")
	first, second := e.g["employerId"].(string), e.earlier["employerId"].(string)
	extra := fixed321("ELIG-321", "100")
	extra["months"] = []int{5}
	hold := fixed321("HOLD-321", "90")
	hold["months"] = []int{5}
	e.rule(nil, start321, 200, e.wage(), extra, hold)
	issue := func(item planBody, kind string) planBody {
		t.Helper()
		in := e.entry(item, day321, kind, nil)
		delete(in, "value")
		if kind == "ADD" {
			in["value"] = planBody{"amount": "120"}
		}
		return e.b.call("POST", inputs321, in, foundation.NewID(), 200)
	}
	// Separate originals let each test of an empty effect succeed independently.
	excluded, closed, extraPay, zero, stop := issue(extra, "ZERO"), issue(extra, "ZERO"), issue(extra, "ADD"), issue(extra, "ZERO"), issue(hold, "STOP")
	e.change(e.g, middle321, second, "BASE_ONLY")
	disabled := e.trial("8000.00")
	e.canWithdraw(closed, true)
	offKey := foundation.NewID()
	off := e.withdraw(closed, offKey, 200)
	e.checkSegments(off, e.cal)
	enabled := x.b.call("POST", payrollAPI+"/payers/"+second+"/eligibility-override", planBody{"from": day321, "eligibilityOverride": true}, foundation.NewID(), 200)
	on := e.trial("8120.00")
	for _, v := range []planBody{extraPay, zero, stop} {
		e.canWithdraw(v, false)
	}
	key, zeroKey, stopKey := foundation.NewID(), foundation.NewID(), foundation.NewID()
	e.withdraw(extraPay, key, 403)
	e.withdraw(zero, zeroKey, 403)
	e.withdraw(stop, stopKey, 403)
	if e.withdraw(closed, offKey, 200)["revision"] != off["revision"] {
		t.Fatal("已办旧键不能按后来的开关扩大")
	}
	calendar := func(pre planBody, items []string) planBody {
		return e.b.call("POST", payrollAPI+"/member-calendars", planBody{"groupId": e.g["id"], "month": "2027-04", "payDate": "", "expectedVersion": pre["revision"], "excludedElements": items}, foundation.NewID(), 200)
	}
	omit := calendar(e.cal, []string{extra["id"].(string)})
	denied := e.trial("8000.00")
	e.canWithdraw(extraPay, true)
	e.canWithdraw(excluded, true)
	noKey := foundation.NewID()
	no := e.withdraw(excluded, noKey, 200)
	e.checkSegments(no, omit)
	current := calendar(omit, []string{})
	if e.withdraw(excluded, noKey, 200)["revision"] != no["revision"] {
		t.Fatal("成功撤行不追溯恢复的资格")
	}
	e.canWithdraw(extraPay, false)
	e.withB()
	pay := e.withdraw(extraPay, key, 200)
	one := [3]string{second, day321, "2027-04-21"}
	e.checkSegments(pay, current, one)
	without := e.trial("8000.00")
	e.checkSegments(e.withdraw(zero, zeroKey, 200), current, one)
	e.checkSegments(e.withdraw(stop, stopKey, 200), current, [3]string{first, start321, middle321}, [3]string{second, day321, "2027-05-01"})
	if e.counts() != [3]int{5, 10, 10} {
		t.Fatal("每件仅一后继")
	}
	e.assertEffectCount321(14)
	for _, v := range []planBody{disabled, on, denied, without} {
		e.replay(v)
	}
	t.Log("附加、明确零、整期停止、主体开关和四次工资", extraPay["id"], zero["id"], stop["id"], enabled["revision"], disabled["id"], on["id"], denied["id"], without["id"])
}

func TestPayrollOrdinaryToAdopted321(t *testing.T)    { checkReplacedInstance321(t, false, true) }
func TestPayrollAdoptedToOrdinary321(t *testing.T)    { checkReplacedInstance321(t, true, false) }
func TestPayrollOrdinaryChangedPayer321(t *testing.T) { checkReplacedInstance321(t, false, false) }

// The element ID alone does not establish that a particular accepted
// replacement can still suppress a regular amount.
func checkReplacedInstance321(t *testing.T, beforeAdopted, afterAdopted bool) {
	x := newPayrollNamed(t, "MONTH", "321 同项目下原目标已不匹配")
	award := x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	e := newEffectCase321(x, "2027-04")
	fixed, adopted := fixed321("FIXED-321", "100"), e.wage()
	adopted["id"] = fixed["id"]
	original, next := fixed, fixed
	initialGross, restoredGross := "8300.00", "8100.00"
	if beforeAdopted {
		original = adopted
		initialGross = "300.00"
	}
	if afterAdopted {
		next = adopted
		restoredGross = "8000.00"
	}
	program := e.rule(nil, start321, 200, original)
	data := e.entry(original, "2027-04-10", "OVERRIDE", planBody{"amount": "300"})
	request := foundation.NewID()
	saved := x.b.call("POST", inputs321, data, request, 200)
	target := program["id"].(string) + "/" + fixed["id"].(string) + "/" + start321
	if beforeAdopted {
		target = "award/" + award["awardId"].(string)
	}
	if saved["overrideTarget"] != target {
		t.Fatal("旧覆盖原号", saved["overrideTarget"], target)
	}
	before := e.trial(initialGross)
	current := program
	if beforeAdopted != afterAdopted {
		current = e.rule(program, start321, 200, next)
	}
	group, rev := e.change(e.g, middle321, e.earlier["employerId"].(string), "")
	t.Log("首次目标、原件、修订、首次请求、规则前后及试算", target, saved["id"], saved["revision"], request, program["revision"], current["revision"], before["id"], before["gross"])
	rows := trialRows321(x)
	result := x.b.call("POST", x.term+"/trials", planBody{"periodId": e.periodID}, foundation.NewID(), 409)
	if trialRows321(x) != rows {
		t.Fatal("无法继续原覆盖时试算应待核，零新增")
	}
	t.Log("付款主体及归属修订、试算待核", group["revision"], rev["revision"], result["code"])
	m := e.clerk
	item := m.clerk.call("GET", inputs321+"?inputId="+saved["id"].(string), nil, "", 200)["items"].([]any)[0].(planBody)
	actions, _ := item["actions"].([]any)
	if !slices.Contains(actions, "withdraw") {
		t.Error("已无匹配旧覆盖，甲仍应能从原件撤行", actions)
	}
	key := foundation.NewID()
	code, withdrawn, err := m.clerk.response("POST", inputs321+"/"+saved["id"].(string)+"/withdrawals", planBody{"expectedRevision": saved["revision"]}, key)
	must(t, err)
	t.Log("仅甲撤行键、状态和计数", key, code, e.counts(), x.f.scalar("SELECT count(*) FROM payroll.once_input_attribution"))
	if code != 200 {
		t.Error("旧覆盖已不再适用，不应向新目标索取权限", code)
		if code != 403 {
			return
		}
		read, _ := e.withB()
		withdrawn = e.withdraw(saved, key, 200)
		m.revoke(read)
	}
	extra := x.f.scalar("SELECT count(*) FROM payroll.once_input_attribution WHERE input_revision=$1 AND prior_effect_calendar_revision IS NOT NULL", withdrawn["revision"])
	t.Log("撤行修订及额外旧作用行数", withdrawn["revision"], extra)
	if extra != 0 {
		t.Error("不能把无法匹配的目标记作旧作用", extra)
	}
	after := e.trial(restoredGross)
	e.replay(before)
	e.replay(after)
	t.Log("撤行后重算", after["id"], after["gross"])
	for _, v := range []planBody{m.clerk.call("GET", inputOriginal321(saved), nil, "", 200), x.b.call("POST", inputs321, data, request, 200)} {
		if v["overrideTarget"] != target || v["revision"] != saved["revision"] {
			t.Fatal("不得重绑旧目标")
		}
	}
	if again := e.withdraw(saved, key, 200); again["revision"] != withdrawn["revision"] || e.counts() != [3]int{1, 2, 2} {
		t.Fatal("重送不得扩大范围")
	}
	e.assertEffectCount321(2)
}

func TestPayrollPendingAllocation321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 归属待核期间的一次输入")
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	e := newEffectCase321(x, "2027-04")
	item := fixed321("REVIEW-321", "300")
	e.rule(nil, start321, 200, e.wage(), item)
	const day, back = "2027-04-10", "2027-04-23"
	data := e.entry(item, day, "STOP", nil)
	delete(data, "value")
	stop := x.b.call("POST", inputs321, data, foundation.NewID(), 200)
	before := e.trial("8000.00")
	first, second := e.g["employerId"].(string), e.earlier["employerId"].(string)
	group, member := e.change(e.g, middle321, second, "")
	// A group change and the corresponding payroll assignment are two
	// distinct decisions. During the interval only the original is certain.
	restored := e.move(group, back, first)
	m := e.clerk
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, e.g)
	c := m.clerk
	path := inputs321 + "/" + stop["id"].(string)
	key, edit := foundation.NewID(), foundation.NewID()
	t.Log("原件、修订、停止工资、组和归属、待核组、撤行与更正键", stop["id"], stop["revision"], before["id"], group["revision"], member["revision"], restored["revision"], key, edit)
	original := func() {
		t.Helper()
		if v := c.call("GET", inputOriginal321(stop), nil, "", 200); v["revision"] != stop["revision"] || v["directive"] != "STOP" {
			t.Fatal("保留受理原件", v)
		}
	}
	original()
	row := c.call("GET", inputs321+"?inputId="+stop["id"].(string), nil, "", 200)["items"].([]any)[0].(planBody)
	if actions, _ := row["actions"].([]any); row["revision"] != stop["revision"] || len(actions) != 0 {
		t.Fatal("归属待核时只读原件", actions)
	}
	pending := func(label string, reply planBody) {
		t.Helper()
		t.Log(label, reply["code"], reply["message"])
		if len(reply) != 2 || reply["code"] != "M10_CONFLICT" || reply["message"] != "计薪归属待核，请核对后重试" {
			t.Error("归属尚未确定，只提示待核", label, reply)
		}
	}
	q := planBody{"periodId": e.periodID, "businessAt": day, "directive": "STOP", "inputId": stop["id"], "expectedRevision": stop["revision"]}
	pending("无稿预览", c.call("POST", inputs321+"/target-query", q, "", 409))
	q["draft"], q["stopUntil"] = planBody{}, middle321
	pending("缩段预览", c.call("POST", inputs321+"/target-query", q, "", 409))
	body := planBody{"expectedRevision": stop["revision"], "target": stop["target"], "directive": "STOP", "stopUntil": middle321}
	pending("缩段保存", c.call("POST", path+"/revisions", body, edit, 409))
	pending("撤行", e.withdraw(stop, key, 409))
	fresh := maps.Clone(data)
	fresh["entryKey"] = foundation.NewID()
	pending("另办整期停止", c.call("POST", inputs321, fresh, foundation.NewID(), 409))
	unchanged := func() {
		t.Helper()
		if got := e.counts(); got != [3]int{1, 1, 1} {
			t.Fatal("待核或缺权不得落单", got)
		}
		e.assertEffectCount321(1)
		original()
	}
	unchanged()
	fixed := x.b.call("POST", x.term+"/membership", planBody{
		"from": back, "expectedVersion": member["revision"], "correct": true,
		"shares": []planBody{{"groupId": restored["id"], "percent": "100"}},
	}, foundation.NewID(), 200)
	e.canWithdraw(stop, false)
	e.withdraw(stop, key, 403)
	c.call("POST", path+"/revisions", body, edit, 403)
	unchanged()
	e.withB()
	e.canWithdraw(stop, true)
	saved := e.withdraw(stop, key, 200)
	e.checkSegments(saved, e.cal, [3]string{first, start321, middle321}, [3]string{second, middle321, back}, [3]string{first, back, "2027-05-01"})
	if again := e.withdraw(stop, key, 200); again["revision"] != saved["revision"] || e.counts() != [3]int{1, 2, 2} {
		t.Fatal("获权后首次成功，重送仍为原版")
	}
	e.assertEffectCount321(5)
	after := e.trial("8300.00")
	e.replay(before)
	e.replay(after)
	original()
	t.Log("补齐归属、撤行修订、重算和计数", fixed["revision"], saved["revision"], after["id"], e.counts())
}
