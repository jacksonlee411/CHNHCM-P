//go:build integration

package bootstrap_test

import (
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollOnceInputAdoption129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 手工一次输入的采用原件")
	const day = "2027-04-01"
	const inputs = payrollAPI + "/inputs"
	const trials = payrollAPI + "/trials/"
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("129-ONCE", "CALENDAR", 10)
	x.membership(x.group, "2026-11-01", "实际月度工资组", "")
	calendar := x.memberCalendar(x.group, "2027-04", "", "", "")
	period := calendar["periodId"].(string)
	m := x.newPeriodClerk()
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	read := grantCalculationRole(m, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollInputCorrect, nil, []string{"inputAmount"}, x.group)
	element := f.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": day,
		"elements": []planBody{{"id": element, "code": "ONCE-129", "name": "手工一次收入", "method": "FIXED", "proration": "NONE", "amount": "100", "months": []int{5}}},
	}, f.NewID(), 200)
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": calendar["id"], "elementId": element, "businessAt": "2027-04-20"}
	submit := func(amount string) planBody {
		return x.b.call("POST", inputs, planBody{"entryKey": f.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": amount}}, f.NewID(), 200)
	}
	first, other := submit("120"), submit("180")
	request := f.NewID()
	before := x.run(period, request)
	corrected := x.b.call("POST", inputs+"/"+first["id"].(string)+"/revisions", planBody{
		"expectedRevision": first["revision"], "target": target, "directive": "ADD", "value": planBody{"amount": "130"},
	}, f.NewID(), 200)
	after := x.run(period, f.NewID())
	if before["gross"] != "8300.00" || after["gross"] != "8310.00" {
		t.Fatalf("手工两次原单应分别计入，合计 %v → %v", before["gross"], after["gross"])
	}
	oldID, newID := before["id"].(string), after["id"].(string)
	comparison := trials + newID + "/comparison?previousTrialId=" + oldID
	type source struct{ id, revision, adoption string }
	sources := map[string]source{}
	for amount, input := range map[string]planBody{"120.00": first, "130.00": corrected, "180.00": other} {
		sources[amount] = source{input["id"].(string), input["revision"].(string), ""}
	}
	check := func(line planBody, amount string, visible, compared bool) {
		t.Helper()
		if line["resultItem"] != "ONCE-129" || line["displayAmount"] != amount {
			t.Fatalf("手工原行应为 %s，得到 %v", amount, line)
		}
		if !visible {
			for _, key := range []string{"adoptionId", "inputId", "inputRevision", "calculation"} {
				if _, ok := line[key]; ok {
					t.Fatalf("撤去输入读权后仍有 %s", key)
				}
			}
			return
		}
		src := sources[amount]
		id, revision := line["inputId"], line["inputRevision"]
		if !compared {
			trace := line["calculation"].(planBody)
			id, revision = trace["instanceId"], trace["inputRevision"]
		}
		adoption, _ := line["adoptionId"].(string)
		if id != src.id || revision != src.revision || !f.ValidID(adoption) || adoption == src.id || adoption == src.revision {
			t.Fatalf("%s 未按确切输入及修订返回独立采用号，得到 %v", amount, line)
		}
		if src.adoption != "" && src.adoption != adoption {
			t.Fatalf("%s 的原采用号 %s 变为 %s", amount, src.adoption, adoption)
		}
		src.adoption = adoption
		sources[amount] = src
	}
	positions := map[[2]string]float64{}
	checkTrial := func(trial planBody, firstAmount string, visible bool) {
		t.Helper()
		want := map[string]bool{firstAmount: true, "180.00": true}
		for i, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if line["resultItem"] != "ONCE-129" {
				continue
			}
			amount := line["displayAmount"].(string)
			if !want[amount] {
				t.Fatalf("额外手工原行 %v", line)
			}
			position := float64(i + 1)
			key := [2]string{trial["id"].(string), amount}
			if old := positions[key]; line["originalLine"] != position || (old != 0 && old != position) {
				t.Fatalf("原工资行序号不符 %v，位置 %v", key, position)
			}
			positions[key] = position
			delete(want, amount)
			check(line, amount, visible, false)
		}
		if len(want) != 0 {
			t.Fatal("缺手工原行", want)
		}
	}
	checkTrial(before, "120.00", true)
	checkTrial(after, "130.00", true)
	old, next, same := sources["120.00"], sources["130.00"], sources["180.00"]
	if old.id != next.id || old.revision == next.revision || old.adoption == next.adoption || old.adoption == same.adoption || next.adoption == same.adoption {
		t.Fatal("更正应换采用号，独立同项不得共用", sources)
	}
	checkTrial(x.b.call("GET", payrollAPI+"/trial-receipts/"+request, nil, "", 200), "120.00", true)
	for _, visible := range []bool{true, false} {
		if !visible {
			m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: x.b.subject, ID: read, Revision: 1}, 200)
		}
		for _, suffix := range []string{"", "/replay"} {
			checkTrial(x.b.call("GET", trials+oldID+suffix, nil, "", 200), "120.00", visible)
			checkTrial(x.b.call("GET", trials+newID+suffix, nil, "", 200), "130.00", visible)
		}
		comp := x.b.call("GET", comparison, nil, "", 200)
		want := map[string][2]string{"120.00": {"130.00", "10.00"}, "180.00": {"180.00", "0.00"}}
		for _, raw := range comp["rows"].([]any) {
			row := raw.(planBody)
			left, _ := row["before"].(planBody)
			if left["resultItem"] != "ONCE-129" {
				continue
			}
			right := row["current"].(planBody)
			amount := left["displayAmount"].(string)
			pair, ok := want[amount]
			if !ok || row["change"] != "PAIRED" || row["difference"] != pair[1] || left["trialId"] != oldID || right["trialId"] != newID {
				t.Fatal("差异未按原件对应", row)
			}
			if left["originalLine"] != positions[[2]string{oldID, amount}] || right["originalLine"] != positions[[2]string{newID, pair[0]}] {
				t.Fatal("两侧序号须各自定位原工资行", row)
			}
			delete(want, amount)
			check(left, amount, visible, true)
			check(right, pair[0], visible, true)
		}
		if len(want) != 0 || comp["difference"] != "10.00" {
			t.Fatal("工资差异或原行有误", comp)
		}
	}
	t.Logf("工资 %s → %s，输入/修订/采用 120=%v，130=%v，180=%v", oldID, newID, old, next, same)
}
