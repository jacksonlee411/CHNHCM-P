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
	singleKey := foundation.NewID()
	if same := m.clerk.call("POST", inputs, repeat, singleKey, 200); same["id"] != one["id"] || same["revision"] != one["revision"] {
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
	// A new batch reusing a prior receipt needs submission rights for its original group.
	known, changedKey := maps.Clone(first), maps.Clone(first)
	known["requestId"], changedKey["requestId"] = singleKey, foundation.NewID()
	authorized := newEntry(side.id, calB, "2027-04-20", "60")
	reuse := planBody{"entries": []planBody{known, changedKey, first, authorized}}
	reuseKey := foundation.NewID()
	reusePath := inputs + "/batch-receipts/" + reuseKey
	postBatch := func(body planBody, key string) planBody {
		t.Helper()
		return m.clerk.call("POST", inputs+"/batches", body, key, 200)
	}
	counts := func() [4]int {
		return [4]int{x.f.scalar("SELECT count(*) FROM payroll.once_input"), x.f.scalar("SELECT count(*) FROM payroll.once_input_revision"),
			x.f.scalar("SELECT count(*) FROM payroll.once_input_attribution"), x.f.scalar("SELECT count(*) FROM payroll.once_input_receipt")}
	}
	batchCounts := func() [3]int {
		return [3]int{x.f.scalar("SELECT count(*) FROM payroll.once_input_batch"), x.f.scalar("SELECT count(*) FROM payroll.once_input_batch_item"), x.f.scalar("SELECT count(*) FROM payroll.once_input_batch_outcome")}
	}
	initial, trials, manifests := counts(), trialRows321(x), batchCounts()
	m.clerk.call("POST", inputs, single(known), singleKey, 403)
	if saved := m.clerk.call("GET", inputs+"/receipts/submit/"+singleKey, nil, "", 200); saved["revision"] != one["revision"] || initial != counts() {
		t.Fatal("仅撤送交仍能按原号读甲原件，不能单办")
	}
	// Stop at a B row before the dispatcher reaches the already completed
	// A request. The batch receipt must already reflect the decision for A.
	stopKey := foundation.NewID()
	stop := planBody{"entries": []planBody{authorized, known}}
	interrupt.Store(true)
	m.clerk.call("POST", inputs+"/batches", stop, stopKey, 503)
	interrupt.Store(false)
	stopped := m.clerk.call("GET", inputs+"/batch-receipts/"+stopKey, nil, "", 200)["items"].([]any)
	if len(stopped) != 2 {
		t.Fatal("中断时两行均有状态", stopped)
	}
	t.Log("新批中断，乙待办、甲先前单笔成功，批号、行键、原修订和本批状态", stopKey, singleKey, one["revision"], stopped[0].(planBody)["state"], stopped[1].(planBody)["state"], counts())
	if stopped[0].(planBody)["state"] != "UNKNOWN" || stopped[1].(planBody)["state"] != "FAILED" ||
		stopped[1].(planBody)["code"] != "M10_FORBIDDEN" || stopped[1].(planBody)["input"] != nil || initial != counts() {
		t.Error("登记时已办的原组失权行不应出现在新批成功项中")
	}
	// Start two manifests in opposite row order with the same B request.
	otherKey := foundation.NewID()
	other := make(chan jointReply, 1)
	go func() {
		code, data, err := m.clerk.response("POST", inputs+"/batches", stop, otherKey)
		other <- jointReply{code, data, err}
	}()
	response := postBatch(reuse, reuseKey)
	parallel := payResponse321(t, other, 200)["items"].([]any)
	results := response["items"].([]any)
	if len(results) != 4 || len(parallel) != 2 {
		t.Fatal("不同新批保留各自行序", results, parallel)
	}
	if parallel[0].(planBody)["state"] != "ACCEPTED" || !reflect.DeepEqual(parallel[0], results[3]) || !reflect.DeepEqual(parallel[1], results[0]) {
		t.Error("两个新批反序办理应有同一乙成功原件和同一甲拒绝结果")
	}
	recorded := batchCounts()
	if recorded[0] != manifests[0]+3 || recorded[1] != manifests[1]+8 {
		t.Fatal("中断一批、并发两批只登记三份清单八行", manifests, recorded)
	}
	t.Log("反序批、办理前后批头明细和结果", otherKey, manifests, recorded)
	t.Log("新批，甲原请求、同原单异键、另一批先办和乙新行", reuseKey, results[0].(planBody)["state"], results[1].(planBody)["state"], results[2].(planBody)["state"], results[3].(planBody)["state"], initial, counts())
	for i, entry := range []planBody{known, changedKey, first} {
		res := results[i].(planBody)
		if res["requestId"] != entry["requestId"] || res["state"] != "FAILED" || res["code"] != "M10_FORBIDDEN" || res["input"] != nil {
			t.Errorf("甲第 %d 项应按原件送交权拒绝，实际 %v %v", i+1, res["state"], res["code"])
		}
	}
	saved := counts()
	for i, v := range saved {
		if v != initial[i]+1 {
			t.Fatal("仅乙组有一笔成功增量", initial, saved)
		}
	}
	if results[3].(planBody)["state"] != "ACCEPTED" || trials != trialRows321(x) || !reflect.DeepEqual(response, m.clerk.call("GET", reusePath, nil, "", 200)) {
		t.Fatal("获权的乙行应独立完成，回执重开应相同")
	}
	grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, submitFields, groupA)
	checkReceipt(postBatch(stop, stopKey), "ACCEPTED", "FAILED")
	if !reflect.DeepEqual(response, postBatch(reuse, reuseKey)) || saved != counts() {
		t.Fatal("恢复送交后不得重写原批已确定的失败行")
	}
	retryKey := foundation.NewID()
	retry := planBody{"entries": []planBody{known}}
	done := checkReceipt(postBatch(retry, retryKey), "ACCEPTED")[0].(planBody)["input"].(planBody)
	if done["revision"] != one["revision"] || saved != counts() || trials != trialRows321(x) {
		t.Fatal("复权另批应复用甲原号且无业务增量")
	}
	t.Log("甲复权新批、原修订、乙独立新修订", retryKey, done["revision"], results[3].(planBody)["input"].(planBody)["revision"], saved)
	diff := maps.Clone(known)
	diff["value"] = planBody{"amount": "121"}
	diffKey := foundation.NewID()
	rejected := checkReceipt(postBatch(planBody{"entries": []planBody{diff}}, diffKey), "FAILED")[0].(planBody)
	if rejected["code"] != "M10_CONFLICT" || rejected["input"] != nil || counts() != saved || trialRows321(x) != trials {
		t.Fatal("同键异值不能挂接旧成功或新增业务记录", rejected)
	}
	t.Log("同键异值批", diffKey, rejected["code"])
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
	// The current successor is B. The original submission was for A.
	hiddenKey := foundation.NewID()
	writes := counts()
	refused := checkReceipt(postBatch(retry, hiddenKey), "FAILED")[0].(planBody)
	m.clerk.call("GET", inputs+"/receipts/submit/"+singleKey, nil, "", 404)
	checkReceipt(m.clerk.call("GET", inputs+"/batch-receipts/"+retryKey, nil, "", 200))
	if refused["input"] != nil || counts() != writes {
		t.Fatal("撤甲读不能按改派后的乙组送交或返回原甲原件")
	}
	t.Log("甲原件移乙后撤甲读，另批按甲拒绝", hiddenKey, refused["code"], writes)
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
