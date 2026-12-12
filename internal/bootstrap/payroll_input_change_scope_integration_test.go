//go:build integration

package bootstrap_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollStopPayerChange321(t *testing.T) {
	testStopPayerChange321(t, false)
}

func TestPayrollStopPayerShorten321(t *testing.T) {
	testStopPayerChange321(t, true)
}

func testStopPayerChange321(t *testing.T, shortenOnly bool) {
	x := newPayrollNamed(t, "MONTH", "321 停止后薪资组付款主体期中变更")
	x.award("FIRST", start321, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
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
	cal := x.memberCalendar(first, "2027-04", "", "", "")
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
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
	grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, first)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, first)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, first)
	item := fixed321("BOTH-321", "300")
	u.rule(nil, start321, 200, u.wage(), item)
	plain := u.trial("8300.00")
	data := u.entry(item, "2027-04-10", "STOP", nil)
	delete(data, "value")
	stop := u.b.call("POST", inputs321, data, foundation.NewID(), 200)
	before := u.trial("8000.00")
	second := move(first, middle321, other)
	rev := x.b.call("POST", x.term+"/membership", planBody{"from": middle321, "expectedVersion": member["revision"], "correct": true, "shares": []planBody{{"groupId": second["id"], "percent": "100"}}}, foundation.NewID(), 200)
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
	check(false, false)
	counts := u.counts()
	cmd := planBody{"expectedRevision": stop["revision"]}
	key := foundation.NewID()
	if shortenOnly {
		cmd["target"], cmd["directive"], cmd["stopUntil"] = stop["target"], "STOP", middle321
		code, out, err := m.clerk.response("POST", path+"/revisions", cmd, key)
		must(t, err)
		t.Log("仅甲缩段申请、状态、修订、前后计数", key, code, out["revision"], counts, u.counts())
		if code == 200 {
			restored := u.run(u.periodID, foundation.NewID())
			t.Log("单侧缩段后试算、毛薪", restored["id"], restored["gross"])
		}
		if code != 403 || u.counts() != counts {
			t.Fatal("缺乙授权的缩段应拒绝且零增")
		}
		return
	}
	code, out, err := m.clerk.response("POST", path+"/withdrawals", cmd, key)
	must(t, err)
	t.Log("仅甲撤行申请、状态、修订、前后计数", key, code, out["revision"], counts, u.counts())
	if code != 403 || u.counts() != counts {
		t.Fatal("缺乙授权的撤行应拒绝且零增")
	}
	shorten := planBody{"target": stop["target"], "directive": "STOP", "stopUntil": middle321, "expectedRevision": stop["revision"]}
	m.clerk.call("POST", path+"/revisions", shorten, foundation.NewID(), 403)
	if u.counts() != counts {
		t.Fatal("缩短停止也会恢复乙的计薪")
	}
	grantCalculationRoleFrom(m, m.account, a.PayrollInputRead, fields, nil, &start, earlier)
	check(false, false)
	grantCalculationRoleFrom(m, m.account, a.PayrollInputWithdraw, nil, nil, &start, earlier)
	check(true, false)
	withdrawn := m.clerk.call("POST", path+"/withdrawals", cmd, key, 200)
	repeat := m.clerk.call("POST", path+"/withdrawals", cmd, key, 200)
	if withdrawn["revision"] != repeat["revision"] || u.counts() != [3]int{1, 2, 2} {
		t.Fatal("只应撤行一次")
	}
	m.clerk.call("GET", inputOriginal321(stop), nil, "", 200)
	restored := u.trial("8300.00")
	for _, v := range []planBody{after, restored} {
		amounts := map[string]any{}
		for _, raw := range v["lines"].([]any) {
			l := raw.(planBody)
			if l["componentId"] == item["id"] {
				amounts[l["from"].(string)] = l["displayAmount"]
			}
		}
		if v["id"] == after["id"] && len(amounts) != 0 || v["id"] == restored["id"] && !reflect.DeepEqual(amounts, map[string]any{start321: "150.00", middle321: "150.00"}) {
			t.Error("停止及撤止时两段实际金额", amounts)
		}
	}
	for _, v := range []planBody{plain, before, after, restored} {
		u.replay(v)
	}
	t.Log("双侧授权后撤止及恢复两段工资", withdrawn["revision"], restored["id"])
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
	show := func(side string) []string {
		var values []string
		for _, raw := range comp["rows"].([]any) {
			l, ok := raw.(planBody)[side].(planBody)
			if ok && (l["resultItem"] == item["code"] || l["resultItem"] == renamed["code"]) {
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
