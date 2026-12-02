//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

func TestCompensationAnnualBasePayThroughHTTP(t *testing.T) {
	const entry, december, january = "2026-11-01", "2026-12-01", "2027-01-01"
	x := setupDatedAssignment(t, entry, "基本年薪核定")
	b, f := x.h.b, x.h.f
	staff := staffing307{t, f, b}
	grade := staff.create("grade", "P5", "")["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), planBody{"gradeIds": []string{grade}}, nil, 200)
	id := x.hire["assignment"].(string)
	root := "/api/v1/assignments/" + id
	path := "/api/v1/compensation/assignments/" + id + "/base-pay"
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", f.instance, b.subject, id)
	newPlan := func(frequency, code string, amounts planBody) (planBody, planBody) {
		rate := b.call("POST", rates210, planBody{"gradeId": grade, "currency": "CNY", "frequency": frequency, "unit": "PER_" + frequency, "action": "CREATE", "effectiveDate": entry, "changes": amounts}, foundation.NewID(), 200)
		basic := sourceRow210(grade, rate, frequency)
		rows := []planBody{basic}
		if frequency == "YEAR" {
			rows = append(rows, target210(basic["id"].(string), "12.50", frequency))
		}
		plan := newPlan210(code, planBody{"mode": "ENTERPRISE"}, rows...)
		plan["effectiveDate"] = entry
		return rate, b.call("POST", plans210, plan, foundation.NewID(), 200)
	}
	yearRate, annual := newPlan("YEAR", "MGT-Y", planBody{"form": "FIXED", "amount": "168000"})
	_, monthly := newPlan("MONTH", "PRO-M", planBody{"form": "RANGE", "minimum": "11000", "maximum": "16000", "guidance": "15000"})
	ctx := func(day string, plan planBody) planBody {
		return b.call("GET", path+"/context?businessAt="+day+"&planId="+plan["objectId"].(string), nil, "", 200)
	}
	if ctx(december, annual)["candidateCount"] != float64(0) {
		t.Fatal("任职未指定个人实际职级")
	}
	b.call("POST", root+"/grade-records", planBody{"businessDate": entry, "expectedSourceVersion": b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"], "grade": grade, "notice": "P5 任用依据"}, foundation.NewID(), 200)
	decRate := b.call("POST", resultPath210(rates210, yearRate), command210("ADD", yearRate, december, planBody{"amount": "180000"}), foundation.NewID(), 200)
	draft := func(action, day string, plan planBody) planBody {
		v := ctx(day, plan)
		basis := v["selectedBasis"].(planBody)
		return planBody{"action": action, "effectiveDate": day, "expectedVersion": v["version"], "planId": basis["planId"], "componentId": basis["componentId"], "basisToken": basis["token"], "reason": "个人约定"}
	}
	save := func(cmd planBody) (string, planBody) {
		k := foundation.NewID()
		res := b.call("POST", path, cmd, k, 200)
		return k, res["award"].(planBody)
	}
	checkAmount := func(award planBody, amount, frequency string) {
		t.Helper()
		if award["amount"] != amount || award["currency"] != "CNY" || award["frequency"] != frequency || award["unit"] != "PER_"+frequency {
			t.Fatalf("工资口径 %v，预期 %s/%s", award, amount, frequency)
		}
	}
	receipt := func(key string) planBody {
		return b.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 200)["award"].(planBody)
	}
	atDecisionDay := func(day string) planBody { return b.call("GET", path+"/context?businessAt="+day, nil, "", 200) }
	timeline := func(id any) planBody { return b.call("GET", path+"?selectedAwardId="+id.(string), nil, "", 200) }
	checkTarget := func(basis planBody, amount string) {
		t.Helper()
		targets, ok := basis["targets"].([]any)
		if !ok || len(targets) != 1 || targets[0].(planBody)["amount"] != amount || targets[0].(planBody)["percentage"] != "12.50" {
			t.Fatalf("制度目标 %v，预期 %s", basis, amount)
		}
	}
	// Each amount source needs only its own grade-rate fields.
	for _, tc := range []struct{ fields, plan string }{{"amount", "MGT-Y"}, {"minimum,maximum", "PRO-M"}} {
		f.exec("UPDATE access.subject_grant SET read_fields=string_to_array($2,',') WHERE principal_id=$1 AND action='graderate.read'", b.subject, tc.fields)
		v := ctx(december, annual)
		list := v["candidates"].([]any)
		if len(list) != 1 || list[0].(planBody)["planCode"] != tc.plan {
			t.Fatalf("字段 %s 候选 %v", tc.fields, list)
		}
	}
	f.exec("UPDATE access.subject_grant SET read_fields=ARRAY['gradeId','currency','frequency','unit','precision','form','amount','minimum','guidance','maximum','effectiveDate','reason','status','operator'] WHERE principal_id=$1 AND action='graderate.read'", b.subject)
	v := ctx(december, annual)
	if v["candidateCount"] != float64(2) {
		t.Fatal(v)
	}
	wrong := draft("FIRST", december, annual)
	wrong["amount"] = "15000"
	b.call("POST", path, wrong, foundation.NewID(), 422)
	if n := f.scalar("SELECT count(*) FROM compensation.award_revision WHERE assignment_id=$1", id); n != 0 {
		t.Fatal(n)
	}
	oldKey, old := save(draft("FIRST", december, annual))
	checkAmount(old, "180000.00", "YEAR")
	checkTarget(old["basis"].(planBody), "22500.00")
	if atDecisionDay("2026-11-30")["current"] != nil {
		t.Fatal("首笔生效前出现工资")
	}
	janRate := b.call("POST", resultPath210(rates210, yearRate), command210("ADD", decRate, january, planBody{"amount": "192000"}), foundation.NewID(), 200)
	for _, day := range []string{january, "2027-01-14"} {
		v := atDecisionDay(day)
		checkAmount(v["current"].(planBody), "180000.00", "YEAR")
		checkTarget(v["policy"].(planBody), "24000.00")
	}
	segments := timeline(old["awardId"])["policyPeriods"].([]any)
	if len(segments) != 2 || segments[0].(planBody)["endInclusive"] != "2026-12-31" || segments[1].(planBody)["from"] != january {
		t.Fatal(segments)
	}
	checkTarget(segments[0].(planBody)["basis"].(planBody), "22500.00")
	checkTarget(segments[1].(planBody)["basis"].(planBody), "24000.00")
	// Two sessions submit the same legal new decision against the same old timeline.
	raise := draft("ADJUST", "2027-01-15", annual)
	type reply struct {
		status int
		body   planBody
		key    string
		err    error
	}
	start := make(chan struct{})
	results := make(chan reply, 2)
	for _, actor := range []*browser{b, f.login("admin", f.password)} {
		go func(actor *browser) {
			<-start
			key := foundation.NewID()
			code, value, err := actor.response("POST", path, raise, key)
			results <- reply{code, value, key, err}
		}(actor)
	}
	close(start)
	var raised planBody
	counts := map[int]int{}
	for range 2 {
		r := <-results
		must(t, r.err)
		counts[r.status]++
		if r.status == 200 {
			raised = r.body["award"].(planBody)
			checkAmount(receipt(r.key), "192000.00", "YEAR")
			if b.call("POST", path, raise, r.key, 200)["award"].(planBody)["revision"] != raised["revision"] {
				t.Fatal("重送未返回原修订")
			}
		}
	}
	if counts[200] != 1 || counts[409] != 1 || f.scalar("SELECT count(*) FROM compensation.award_outbox WHERE assignment_id=$1", id) != 2 {
		t.Fatal("同版竞争产生重复决定", counts)
	}
	checkAmount(raised, "192000.00", "YEAR")
	checkTarget(receipt(oldKey)["basis"].(planBody), "22500.00")
	from := b.call("GET", path+"/context?businessAt="+january+"&comparisonMonths=12&planId="+monthly["objectId"].(string), nil, "", 200)
	if from["monthlyEquivalent"] != "15000.00" || from["selectedBasis"].(planBody)["guidance"] != "15000.00" {
		t.Fatal(from)
	}
	m := draft("ADJUST", january, monthly)
	m["amount"] = "13200"
	_, month := save(m)
	checkAmount(month, "13200.00", "MONTH")
	checkAmount(receipt(oldKey), "180000.00", "YEAR")
	// Repricing the original needs an explicit selection, even with the same plan.
	stale := draft("ADJUST", "2026-12-05", annual)
	correction := command210("CORRECT", decRate, "", planBody{"amount": "186000"})
	correction["expectedVersion"] = janRate["sourceVersion"]
	b.call("POST", resultPath210(rates210, yearRate), correction, foundation.NewID(), 200)
	b.call("POST", path, stale, foundation.NewID(), 409)
	_, refreshed := save(draft("ADJUST", "2026-12-05", annual))
	checkAmount(refreshed, "186000.00", "YEAR")
	correct := planBody{"action": "CORRECT", "effectiveDate": december, "expectedVersion": ctx(december, annual)["version"], "awardId": old["awardId"], "expectedRevision": old["revision"], "reason": "更正业务原因", "note": "补录说明"}
	_, reasonOnly := save(correct)
	checkAmount(reasonOnly, "180000.00", "YEAR")
	reselect := draft("CORRECT", december, annual)
	reselect["awardId"] = old["awardId"]
	reselect["expectedRevision"] = reasonOnly["revision"]
	reselect["note"] = "按原决定选用更正标准"
	_, updated := save(reselect)
	checkAmount(updated, "186000.00", "YEAR")
	if updated["awardId"] != old["awardId"] || updated["revision"] == old["revision"] {
		t.Fatal(updated)
	}
	checkAmount(receipt(oldKey), "180000.00", "YEAR")
	checkAmount(atDecisionDay("2027-01-15")["current"].(planBody), "192000.00", "YEAR")
	// Insert a monthly predecessor and a successor, then withdraw only the erroneous annual award.
	pre := draft("ADJUST", "2026-12-14", monthly)
	pre["amount"] = "12000"
	save(pre)
	mistKey, mist := save(draft("ADJUST", "2026-12-15", annual))
	prepared := b.call("GET", path+"/context?businessAt=2026-12-15&action=WITHDRAW&selectedAwardId="+mist["awardId"].(string)+"&expectedRevision="+mist["revision"].(string), nil, "", 200)
	if prepared["candidateCount"] != float64(0) || len(prepared["candidates"].([]any)) != 0 || prepared["selectedBasis"] != nil {
		t.Fatal("撤去原笔不应返回重新采用的薪酬计划")
	}
	restore := prepared["target"].(planBody)["restoration"].(planBody)
	checkAmount(restore, "12000.00", "MONTH")
	if restore["nextEffectiveDate"] != january {
		t.Fatal(restore)
	}
	checkAmount(atDecisionDay("2026-12-15")["current"].(planBody), "186000.00", "YEAR")
	mixedReceipt, _ := save(planBody{"action": "WITHDRAW", "effectiveDate": "2026-12-15", "expectedVersion": ctx("2026-12-15", annual)["version"], "awardId": mist["awardId"], "expectedRevision": mist["revision"], "note": "撤去误建"})
	comparison := receipt(mixedReceipt)["comparison"].(planBody)
	if comparison["before"] != "186,000.00 元/年" || comparison["after"] != "12,000.00 元/月" {
		t.Fatal(comparison)
	}
	checkAmount(atDecisionDay("2026-12-31")["current"].(planBody), "12000.00", "MONTH")
	checkAmount(atDecisionDay(january)["current"].(planBody), "13200.00", "MONTH")
	checkAmount(receipt(mistKey), "186000.00", "YEAR")
	// Both annual plans use the same P5 rate. The decision still records the chosen plan.
	other := newPlan210("MGT-Y2", planBody{"mode": "ENTERPRISE"}, sourceRow210(grade, yearRate, "YEAR"))
	other["effectiveDate"] = entry
	secondPlan := b.call("POST", plans210, other, foundation.NewID(), 200)
	if ctx("2027-02-01", secondPlan)["candidateCount"] != float64(3) {
		t.Fatal("未返回同日两份年薪计划及月薪计划")
	}
	_, elected := save(draft("ADJUST", "2027-02-01", secondPlan))
	if elected["basis"].(planBody)["planId"] != secondPlan["objectId"] {
		t.Fatal("没有采用明确选择的年薪计划")
	}
	f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'percentage') WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	if timeline(old["awardId"])["policyPeriods"].([]any)[0].(planBody)["basis"].(planBody)["targets"] != nil || receipt(oldKey)["basis"].(planBody)["targets"] != nil {
		t.Fatal("目标参考未按现权裁剪")
	}
	f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'effectiveDate') WHERE principal_id=$1 AND action='graderate.read'", b.subject)
	limited := timeline(old["awardId"])["policyPeriods"].([]any)
	if len(limited) == 0 || limited[0].(planBody)["basis"].(planBody)["planName"] == nil || limited[0].(planBody)["basis"].(planBody)["rateId"] != nil || limited[0].(planBody)["basis"].(planBody)["fixed"] != nil {
		t.Fatal("薪标日期受限时只列可见计划", limited)
	}
	f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('compplan.read','graderate.read')", b.subject)
	v = timeline(old["awardId"])
	checkAmount(v["current"].(planBody), "186000.00", "YEAR")
	if len(v["policyPeriods"].([]any)) != 0 || receipt(oldKey)["basis"] != nil {
		t.Fatal("来源必须按现权裁剪")
	}
	// Use the previous client's wire format on all six routes, including the recovery fence.
	key := foundation.NewID()
	routes := []struct{ method, path string }{{"GET", path}, {"GET", path + "/context"}, {"POST", path}, {"GET", "/api/v1/compensation/awards/" + old["awardId"].(string) + "/revisions/" + old["revision"].(string)}, {"GET", "/api/v1/compensation/award-receipts/" + oldKey}, {"POST", "/api/v1/compensation/award-receipts/" + key + "/resolve"}}
	for _, r := range routes {
		req, e := http.NewRequest(r.method, f.server.URL+r.path, strings.NewReader("{}"))
		must(t, e)
		req.Header.Set("Origin", f.server.URL)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", b.csrf)
		req.Header.Set("Idempotency-Key", key)
		res, e := b.client.Do(req)
		must(t, e)
		var fault planBody
		e = json.NewDecoder(res.Body).Decode(&fault)
		res.Body.Close()
		must(t, e)
		if res.StatusCode != 400 || fault["code"] != "M09_AWARD_FORMAT" || fault["amount"] != nil {
			t.Fatalf("旧请求 %v %v", r, fault)
		}
	}
	if f.scalar("SELECT count(*) FROM compensation.award_recovery WHERE submission_id=$1", key) != 0 || f.scalar("SELECT count(*) FROM compensation.award_receipt WHERE submission_id=$1", key) != 0 {
		t.Fatal("旧请求产生办理或恢复记录")
	}
}
