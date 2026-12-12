//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"sync/atomic"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollBatchReceiptsAndInputOriginalAccess129(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 批录与改派原件")
	const start, month = "2027-04-01", "2027-04"
	side := x.secondPost(start)
	x.award("FIRST", start, "8000", nil)
	side.award("FIRST", start, "3000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	groupA := x.payGroup("BATCH-A", "CALENDAR", 10)
	groupB := x.payGroup("BATCH-B", "CALENDAR", 15)
	x.membership(groupA, start, "主岗计薪", "")
	side.membership(groupB, start, "兼岗计薪", "")
	calA, calB := x.memberCalendar(groupA, month, "", "", ""), x.memberCalendar(groupB, month, "", "", "")
	period := calA["periodId"].(string)
	m := newQueryManager(x.f, x.sample.bu)
	jobRole := m.role("employment", "enterprise", m.enterprise)
	m.grant(jobRole, x.id, "duty", nil)
	m.grant(jobRole, side.id, "duty", nil)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, groupA, groupB)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, groupA, groupB)
	readFields, submitFields := []string{"inputTarget", "inputOperation", "inputAmount"}, []string{"inputOperation", "inputAmount"}
	readA := grantCalculationRole(m, m.account, a.PayrollInputRead, readFields, nil, groupA)
	readB := grantCalculationRole(m, m.account, a.PayrollInputRead, readFields, nil, groupB)
	submitA := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, submitFields, groupA)
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, submitFields, groupB)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, groupA)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, groupB)

	element := foundation.NewID()
	x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": groupA["definitionId"], "from": start,
		"elements": []planBody{{"id": element, "code": "BATCH-EARN", "name": "批录附加收入", "method": "FIXED", "proration": "NONE", "amount": "100", "months": []int{5}}},
	}, foundation.NewID(), 200)
	newEntry := func(assignment string, cal planBody, day, amount string) planBody {
		return planBody{"requestId": foundation.NewID(), "entryKey": foundation.NewID(), "directive": "ADD", "value": planBody{"amount": amount},
			"target": planBody{"assignmentId": assignment, "periodId": period, "calendarId": cal["id"], "elementId": element, "businessAt": day}}
	}
	first, second := newEntry(x.id, calA, "2027-04-10", "120"), newEntry(x.id, calA, "2027-04-10", "120")
	bad := newEntry(x.id, calA, "2027-04-10", "invalid")
	outsideBatch, insideBatch := newEntry(side.id, calB, "2027-04-20", "40"), newEntry(side.id, calB, "2027-04-20", "50")
	const inputs = payrollAPI + "/inputs"
	batchKey := foundation.NewID()
	batch := planBody{"entries": []planBody{first, second, bad, outsideBatch, insideBatch}}
	receiptPath := inputs + "/batch-receipts/" + batchKey

	// Interrupt dispatch at the B group after the first real transactions have committed.
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	decide := store.InputPolicy.Decide
	var interrupt atomic.Bool
	interrupt.Store(true)
	store.InputPolicy.Decide = func(ctx context.Context, guard a.Guard, instance, enterprise, action string, fact payrollpg.InputPolicyFact, original *payrollpg.InputPolicyFact, fields []string) (a.Decision, error) {
		if interrupt.Load() && action == "submit" && fact.Input.Target.Calendar == calB["id"] {
			return a.Decision{}, errors.New("simulated interruption of batch dispatch")
		}
		return decide(ctx, guard, instance, enterprise, action, fact, original, fields)
	}
	m.clerk.call("POST", inputs+"/batches", batch, batchKey, 503)
	interrupt.Store(false)
	checkReceipt := func(receipt planBody, states ...string) []any {
		t.Helper()
		items := receipt["items"].([]any)
		if len(items) != len(states) {
			t.Fatal("批回执应保留各行原顺序", items)
		}
		for i, state := range states {
			if items[i].(planBody)["state"] != state {
				t.Fatal("批录状态不符", i, items[i], state)
			}
		}
		return items
	}
	items := checkReceipt(m.clerk.call("GET", receiptPath, nil, "", 200), "ACCEPTED", "ACCEPTED", "FAILED", "UNKNOWN", "UNKNOWN")
	one, two := items[0].(planBody)["input"].(planBody), items[1].(planBody)["input"].(planBody)
	if one["id"] == two["id"] || one["revision"] == two["revision"] {
		t.Fatal("两个独立的 120 元原单各有一份业务身份及修订")
	}
	before := x.run(period, foundation.NewID())
	if before["gross"] != "8240.00" {
		t.Fatal("同额异单应计两笔 120 元", before["gross"])
	}
	single := func(entry planBody) planBody {
		out := maps.Clone(entry)
		delete(out, "requestId")
		return out
	}
	repeat := single(first)
	repeat["value"] = planBody{"amount": "120.00"}
	if same := m.clerk.call("POST", inputs, repeat, foundation.NewID(), 200); same["id"] != one["id"] || same["revision"] != one["revision"] {
		t.Fatal("新申请号重送同一原单仍返回已有输入及修订", same)
	}
	repeat["value"] = planBody{"amount": "121"}
	m.clerk.call("POST", inputs, repeat, foundation.NewID(), 409)

	m.revoke(submitA)
	completed := m.clerk.call("POST", inputs, single(outsideBatch), outsideBatch["requestId"].(string), 200)
	items = checkReceipt(m.clerk.call("GET", receiptPath, nil, "", 200), "ACCEPTED", "ACCEPTED", "FAILED", "ACCEPTED", "UNKNOWN")
	if original := items[3].(planBody)["input"].(planBody); original["revision"] != completed["revision"] {
		t.Fatal("原批应按同一请求和内容查回另行完成的确切原件", original)
	}
	resumed := m.clerk.call("POST", inputs+"/batches", batch, batchKey, 200)
	checkReceipt(resumed, "ACCEPTED", "ACCEPTED", "FAILED", "ACCEPTED", "ACCEPTED")
	if next := m.clerk.call("POST", inputs+"/batches", batch, batchKey, 200); !reflect.DeepEqual(next, resumed) {
		t.Fatal("重复续接应返回同一批次及确切结果", next)
	}
	if count := x.f.scalar("SELECT count(*) FROM payroll.once_input_revision"); count != 4 {
		t.Fatal("续接只应录入原批尚无终态且仍获权的行", count)
	}
	if trial := x.run(period, foundation.NewID()); trial["gross"] != "8240.00" {
		t.Fatal("已完成的两张 120 元原单各计一次", trial["gross"])
	}
	if trial := side.run(period, foundation.NewID()); trial["gross"] != "3090.00" {
		t.Fatal("续接的 40、50 元各计一次", trial["gross"])
	}
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, submitFields, groupA)
	fix := maps.Clone(bad)
	fix["requestId"] = foundation.NewID()
	fix["value"] = planBody{"amount": "30"}
	checkReceipt(m.clerk.call("POST", inputs+"/batches", planBody{"entries": []planBody{fix}}, foundation.NewID(), 200), "ACCEPTED")
	checkReceipt(m.clerk.call("GET", receiptPath, nil, "", 200), "ACCEPTED", "ACCEPTED", "FAILED", "ACCEPTED", "ACCEPTED")
	if replay := x.b.call("GET", payrollAPI+"/trials/"+before["id"].(string)+"/replay", nil, "", 200); replay["gross"] != "8240.00" {
		t.Fatal("批录恢复和重办失败行后保留早期原试算", replay["gross"])
	}

	id := one["id"].(string)
	changed := single(first)
	delete(changed, "entryKey")
	changed["target"], changed["expectedRevision"] = outsideBatch["target"], one["revision"]
	correctKey := foundation.NewID()
	currentPath := inputs + "?inputId=" + id
	current := func(revision any) planBody {
		t.Helper()
		got := m.clerk.call("GET", currentPath, nil, "", 200)
		if got["total"] != float64(1) || len(got["items"].([]any)) != 1 {
			t.Fatal("应按稳定号取当前一条", got)
		}
		item := got["items"].([]any)[0].(planBody)
		if item["id"] != id || item["revision"] != revision {
			t.Fatal("按号读取的当前版本不符", item)
		}
		return item
	}
	current(one["revision"])
	previewMove := func(want bool) {
		t.Helper()
		q := planBody{"periodId": period, "businessAt": "2027-04-20", "directive": "ADD", "inputId": id, "expectedRevision": one["revision"], "draft": planBody{"value": planBody{"amount": "120.00"}}}
		res := m.clerk.call("POST", inputs+"/target-query", q, "", 200)
		for _, raw := range res["items"].([]any) {
			opt := raw.(planBody)
			if opt["assignmentId"] != side.id {
				continue
			}
			if !want {
				if opt["changedFields"] != nil || opt["valueForms"] != nil {
					t.Fatal("缺目标组更正权时不能借用首送许可", opt)
				}
			} else {
				if !reflect.DeepEqual(opt["changedFields"], []any{"inputTarget"}) {
					t.Fatal("保留金额仅改目标", opt)
				}
			}
			return
		}
		t.Fatal("未找到可查看的目标任职")
	}
	previewMove(false)
	baseline := x.f.scalar("SELECT count(*) FROM payroll.once_input_revision")
	m.clerk.call("POST", inputs+"/"+id+"/revisions", changed, foundation.NewID(), 403)
	if x.f.scalar("SELECT count(*) FROM payroll.once_input_revision") != baseline {
		t.Fatal("缺新组授权的改派产生了新修订")
	}
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, groupB)
	m.revoke(readB)
	narrowB := grantCalculationRole(m, m.account, a.PayrollInputRead, []string{"inputTarget", "inputOperation"}, nil, groupB)
	previewMove(true)
	moved := m.clerk.call("POST", inputs+"/"+id+"/revisions", changed, correctKey, 200)
	if moved["previousRevision"] != one["revision"] || moved["operator"] != m.account || moved["value"] != nil {
		t.Fatal("新组仅可读目标和动作时，保留前版原号及经办人，隐藏金额", moved)
	}
	if got := current(moved["revision"]); got["target"].(planBody)["assignmentId"] != side.id || got["previousRevision"] != one["revision"] || !reflect.DeepEqual(got["actions"], []any{"withdraw"}) {
		t.Fatal("按原号定位新任职，金额不可读时无可更正项，仍可撤行", got)
	}
	if got := m.clerk.call("GET", currentPath+"&assignmentId="+x.id, nil, "", 200); got["total"] != float64(0) {
		t.Fatal("原筛选与新目标不相符", got)
	}
	m.revoke(narrowB)
	readB = grantCalculationRole(m, m.account, a.PayrollInputRead, readFields, nil, groupB)
	m.revoke(readA)
	if got := current(moved["revision"]); got["previousRevision"] != nil {
		t.Fatal("已撤销的前版不可见", got)
	}
	oldPath := inputs + "/" + id + "/revisions/" + one["revision"].(string)
	m.clerk.call("GET", oldPath, nil, "", 404)
	for _, path := range []string{inputs + "/" + id + "/revisions/" + moved["revision"].(string), inputs + "/receipts/correct/" + correctKey} {
		view := m.clerk.call("GET", path, nil, "", 200)
		if view["revision"] != moved["revision"] || view["previousRevision"] != nil || view["value"].(planBody)["amount"] != "120" {
			t.Fatal("目标单侧现权应保留本版和金额，前版按原范围独立授权", view)
		}
	}
	withdrawn := m.clerk.call("POST", inputs+"/"+id+"/withdrawals", planBody{"expectedRevision": moved["revision"]}, foundation.NewID(), 200)
	stored := m.clerk.call("GET", inputs+"/"+id+"/revisions/"+withdrawn["revision"].(string), nil, "", 200)
	if stored["operator"] != m.account || stored["previousRevision"] != moved["revision"] || stored["withdrawn"] != true || stored["recordedAt"] == nil {
		t.Fatal("获权的撤行原件应保留前版、办理人和记录时刻", stored)
	}
	grantCalculationRole(m, m.account, a.PayrollInputRead, readFields, nil, groupA)
	if view := m.clerk.call("GET", inputs+"/receipts/correct/"+correctKey, nil, "", 200); view["previousRevision"] != one["revision"] {
		t.Fatal("重新获权后仍从原回执读回确切前版", view)
	}
	current(withdrawn["revision"])
	m.revoke(readB)
	m.clerk.call("GET", oldPath, nil, "", 200)
	for _, path := range []string{currentPath, inputs + "?inputId=" + foundation.NewID()} {
		if got := m.clerk.call("GET", path, nil, "", 200); got["total"] != float64(0) || len(got["items"].([]any)) != 0 {
			t.Fatal("新组撤读后按号查当前版应与未知号同为空页", got)
		}
	}
	t.Logf("批次 %s，同额输入 %v / %v，独立续接 %v，改派及撤行原件 %v / %v，240 元原试算 %v",
		batchKey, one["id"], two["id"], completed["revision"], moved["revision"], withdrawn["revision"], before["id"])
}
