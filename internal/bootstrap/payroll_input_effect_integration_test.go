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
