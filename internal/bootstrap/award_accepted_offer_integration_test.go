//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

const offerPayDay = "2027-02-15"
const offerArrival = "2027-02-01"

type offeredPay struct {
	*payrollCase
	person, offer, acceptance, quoteGrant string
	hire                                  planBody
}

func issuePayOffer(x *payrollCase, quote planBody) *offeredPay {
	x.t.Helper()
	person := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "报价联验人员", "primaryDocument": planBody{"kind": "passport", "number": foundation.NewID()}}, "", 200)["id"].(string)
	terms := planBody{"number": foundation.NewID(), "person": person, "employer": x.sample.entity, "department": x.sample.dep, "job": x.sample.job, "arrival": offerArrival, "reserveFrom": "2027-01-01"}
	if quote != nil {
		terms["quote"] = quote
	}
	issued := x.b.call("POST", "/api/v1/recruiting/offers", planBody{"operation": "issue", "businessDate": "2027-01-01", "basis": "原通知写有四千八元", "terms": terms}, foundation.NewID(), 200)
	hired := &offeredPay{payrollCase: x, person: person, offer: issued["id"].(string), quoteGrant: foundation.NewID()}
	hired.grantQuote()
	hired.acceptAndHire(issued["version"].(string), "2027-01-03")
	return hired
}

func (h *offeredPay) grantQuote() {
	h.sample.h.policy("INSERT INTO access.offer_grant(instance_id,principal_id,grant_id,action,person_id) VALUES($1,$2,$3,'read_quote',$4)", h.f.instance, h.b.subject, h.quoteGrant, h.person)
}

func (h *offeredPay) revokeQuote() {
	h.sample.h.policy("DELETE FROM access.offer_grant WHERE instance_id=$1 AND grant_id=$2", h.f.instance, h.quoteGrant)
}

func (h *offeredPay) acceptAndHire(version, day string) {
	h.t.Helper()
	path := "/api/v1/recruiting/offers/" + h.offer
	accepted := h.b.call("POST", path+"/changes", planBody{"operation": "accept", "businessDate": day, "basis": "本人确认原录用通知", "expected": version}, foundation.NewID(), 200)
	h.acceptance = accepted["version"].(string)
	preview := h.b.call("GET", path+"/hire-handoff?sourceVersion="+h.acceptance+"&grade="+h.grade, nil, "", 200)
	if preview["canHire"] != true || preview["binding"] == nil {
		h.t.Fatal("所选职级未得到可提交的入职安排", preview)
	}
	h.hire = h.b.call("POST", path+"/hire", preview["binding"], foundation.NewID(), 200)
	x := *h.payrollCase
	x.id = h.hire["assignment"].(string)
	x.pay = "/api/v1/compensation/assignments/" + x.id + "/base-pay"
	x.term = payrollAPI + "/assignments/" + x.id
	x.sample.person = h.person
	h.payrollCase = &x
	h.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", h.f.instance, h.b.subject, x.id)
}

func (h *offeredPay) first() planBody {
	h.t.Helper()
	v := h.b.call("GET", h.pay+"/context?action=FIRST&businessAt="+offerPayDay+"&planId="+h.plan, nil, "", 200)
	basis := v["selectedBasis"].(planBody)
	source := v["offer"].(planBody)["source"].(planBody)
	if source["offerId"] != h.offer || source["acceptedRevision"] != h.acceptance ||
		source["hireAction"] != h.hire["action"] || source["hireRevision"] != h.hire["revision"] {
		h.t.Fatal("定薪准备与入职原件的键不一致", source, h.hire)
	}
	return planBody{"action": "FIRST", "effectiveDate": offerPayDay, "expectedVersion": v["version"], "amount": "5000",
		"componentId": basis["componentId"], "planId": h.plan, "basisToken": basis["token"], "expectedOffer": source}
}

func (h *offeredPay) counts() [6]int {
	var result [6]int
	for i, table := range []string{"compensation.award_revision", "compensation.award_accepted_offer_source", "compensation.award_offer_confirmation", "compensation.award_receipt", "compensation.award_delivery", "payroll.adoption"} {
		result[i] = h.f.scalar("SELECT count(*) FROM "+table+" WHERE instance_id=$1", h.f.instance)
	}
	return result
}

func newOfferPayroll(t *testing.T) *payrollCase {
	t.Helper()
	x := newPayrollCase(t, "MONTH")
	b := x.b
	rules := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": rules["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "recruit", "from": "2026-11-01", "mode": "JobOnly"}}, foundation.NewID(), 200)
	x.sample.h.policy("DELETE FROM access.offer_grant WHERE instance_id=$1 AND principal_id=$2 AND action='read_quote'", x.f.instance, b.subject)
	return x
}

func TestAcceptedOfferInAwardAndPayroll(t *testing.T) {
	x := newOfferPayroll(t)
	b := x.b
	h := issuePayOffer(x, planBody{"amount": "4800.00", "currency": "CNY", "frequency": "MONTH"})
	command := h.first()
	start := h.counts()
	preview := b.call("POST", h.pay+"/offer-comparison", command, "", 200)
	if preview["amount"] != "5000.00" || preview["difference"] != "200.00" || preview["requiresConfirmation"] != true {
		t.Fatal(preview)
	}
	part := maps.Clone(command)
	part["amount"], part["fullTimeFactor"] = "6000", "0.8"
	equal := b.call("POST", h.pay+"/offer-comparison", part, "", 200)
	if equal["amount"] != "4800.00" || equal["difference"] != "0.00" || equal["requiresConfirmation"] != false {
		t.Fatal(equal)
	}
	key := foundation.NewID()
	if denied := b.call("POST", h.pay, command, key, 422); denied["field"] != "differenceReason" {
		t.Fatal(denied)
	}
	const reason = "联验C105：接受四千八，定薪增加二百"
	command["differenceReason"], command["reason"] = reason, "C105-核定原话"
	wrong := maps.Clone(command)
	badRef := maps.Clone(command["expectedOffer"].(planBody))
	badRef["hireRevision"] = x.sample.hire["revision"]
	if badRef["hireRevision"] == h.hire["revision"] || badRef["hireRevision"] == nil {
		t.Fatal("未取得不同入职的真实修订", badRef)
	}
	wrong["expectedOffer"] = badRef
	b.call("POST", h.pay, wrong, foundation.NewID(), 409)
	// Model a single unavailable handoff in the isolated database. Reading as
	// the product role must detect the missing side without changing either fact.
	for _, side := range []struct{ table, code string }{
		{"staffing.hired_offer", "HIRE_OFFER_SOURCE"},
		{"recruiting.hire_handoff", "OFFER_HANDOFF_SOURCE"},
	} {
		h.f.exec("ALTER TABLE " + side.table + " ENABLE ROW LEVEL SECURITY; CREATE POLICY hide_test_handoff ON " + side.table + " FOR SELECT USING (false)")
		denied := b.call("POST", h.pay, command, key, 409)
		h.f.exec("DROP POLICY hide_test_handoff ON " + side.table + "; ALTER TABLE " + side.table + " DISABLE ROW LEVEL SECURITY")
		if denied["code"] != side.code || h.counts() != start {
			t.Fatal("单侧交接缺失时未整笔拒绝", side.table, denied)
		}
	}
	h.f.exec("ALTER TABLE compensation.award_offer_confirmation ADD CONSTRAINT fail_confirmation CHECK(false) NOT VALID")
	b.call("POST", h.pay, command, key, 503)
	h.f.exec("ALTER TABLE compensation.award_offer_confirmation DROP CONSTRAINT fail_confirmation")
	if h.counts() != start {
		t.Fatal("预览或业务拒绝留下了核定或下发")
	}
	award := b.call("POST", h.pay, command, key, 200)["award"].(planBody)
	original := "/api/v1/compensation/awards/" + award["awardId"].(string) + "/revisions/" + award["revision"].(string)
	checkSource := func(a planBody) {
		t.Helper()
		offer := a["offer"].(planBody)
		conf := offer["confirmation"].(planBody)
		if !reflect.DeepEqual(offer["source"], command["expectedOffer"]) || !reflect.DeepEqual(offer["quote"], planBody{"amount": "4800.00", "currency": "CNY", "frequency": "MONTH"}) ||
			conf["revision"] != award["revision"] || conf["operator"] != award["operator"] || conf["operator"] == "" || conf["reason"] != reason || conf["difference"] != "200.00" {
			t.Fatal("核定采用或确认与原件不同", a)
		}
	}
	checkSource(award)
	h.permitPayroll()
	group := h.payGroup("OFFER-PAY", "WEEKDAYS", 10)
	h.membership(group, offerArrival, "录用任职计薪", "")
	period := h.memberCalendar(group, "2027-02", "", "", "")["periodId"].(string)
	h.mapping(1, "")
	h.recover()
	trial := h.run(period, foundation.NewID())
	line := trial["lines"].([]any)[0].(planBody)
	if trial["gross"] != "2500.00" || line["amount"] != "5000.00" || line["covered"] != float64(10) || trial["calendar"].(planBody)["denominator"] != float64(20) ||
		line["awardId"] != award["awardId"] || line["revision"] != award["revision"] || line["deliveryId"] == "" || line["adoptionId"] == "" {
		t.Fatal("工资没有采用这份核定", trial)
	}
	receipt := "/api/v1/compensation/award-receipts/" + key
	trialURL := payrollAPI + "/trials/" + trial["id"].(string)
	checkTrial := func() {
		t.Helper()
		value := b.call("GET", trialURL, nil, "", 200)
		row := value["lines"].([]any)[0].(planBody)
		if value["gross"] != "2500.00" || !reflect.DeepEqual(line, row) {
			t.Fatal("工资原行发生变化", value)
		}
		raw, err := json.Marshal(value)
		must(t, err)
		for _, protected := range []string{h.acceptance, reason, "C105-核定原话", "4800.00", "differenceReason"} {
			if strings.Contains(string(raw), protected) {
				t.Fatal("工资响应包含录用或核定文字", value)
			}
		}
	}
	checkTrial()
	const amendedReason = "C105-新业务原话"
	corrected := b.call("POST", h.pay, planBody{"action": "CORRECT", "effectiveDate": offerPayDay,
		"awardId": award["awardId"], "expectedRevision": award["revision"], "expectedVersion": award["revision"],
		"reason": amendedReason, "note": "C105-更正说明"}, foundation.NewID(), 200)["award"].(planBody)
	checkSource(corrected)
	readHistory := func() string {
		t.Helper()
		page := b.call("POST", "/api/v1/persons/"+h.person+"/changes", planBody{"mode": "unified", "assignmentId": h.id, "source": "pay"}, "", 200)
		raw, err := json.Marshal(page)
		must(t, err)
		return string(raw)
	}
	if history := readHistory(); !strings.Contains(history, "C105-核定原话") || !strings.Contains(history, amendedReason) {
		t.Fatal("有权人未读到更正前后的原因", history)
	}
	stable := h.counts()
	h.revokeQuote()
	checkTrial()
	if history := readHistory(); strings.Contains(history, "C105-") || strings.Contains(history, h.acceptance) {
		t.Fatal("联合历史泄露更正前后的文字", history)
	}
	checkRestricted := func(a planBody) {
		t.Helper()
		raw, err := json.Marshal(a)
		must(t, err)
		if a["amount"] != "5000.00" || a["revision"] != award["revision"] || a["offer"] != nil || a["reason"] != "" || strings.Contains(string(raw), reason) || strings.Contains(string(raw), h.acceptance) {
			t.Fatal("撤报价权后经原号读到了受限资料", a)
		}
	}
	for _, a := range []planBody{b.call("GET", original, nil, "", 200), b.call("GET", receipt, nil, "", 200)["award"].(planBody),
		b.call("POST", h.pay, command, key, 200)["award"].(planBody), b.call("POST", receipt+"/resolve", planBody{}, "", 200)["award"].(planBody)} {
		checkRestricted(a)
	}
	otherReason := maps.Clone(command)
	otherReason["differenceReason"] = "另一种原因"
	b.call("POST", h.pay, otherReason, key, 409)
	b.call("POST", h.pay, wrong, key, 409)
	if h.counts() != stable {
		t.Fatal("原号重送或内容冲突产生新事实")
	}
	h.grantQuote()
	checkSource(b.call("GET", original, nil, "", 200))
	t.Logf("录用 %s 接受 %s 入职 %v/%v 任职 %s 核定 %v/%v 回执 %s 下发 %v 工资采用 %v 试算 %v；5,000.00 × 10/20 = 2,500.00，报价撤权、原因前后值和原号重送已验", h.offer, h.acceptance, h.hire["action"], h.hire["revision"], h.id, award["awardId"], award["revision"], key, line["deliveryId"], line["adoptionId"], trial["id"])
	h.award("WITHDRAW", offerPayDay, "", corrected)
	draft := h.first()
	draft["differenceReason"] = reason
	unsavedKey := foundation.NewID()
	beforeCancel := h.counts()
	h.revokeQuote()
	b.call("POST", h.pay, draft, unsavedKey, 403)
	if h.counts() != beforeCancel {
		t.Fatal("首次保存前撤去报价权仍产生新事实")
	}
	h.grantQuote()
	cancelled := b.call("POST", "/api/v1/employment-actions/"+h.hire["action"].(string)+"/cancel", planBody{"revision": h.hire["revision"], "reason": "合成人取消未来入职"}, foundation.NewID(), 200)
	afterCancel := h.counts()
	denied := b.call("POST", h.pay, draft, unsavedKey, 422)
	if denied["field"] != "effectiveDate" {
		t.Fatal("已撤销的任职仍可办理首次定薪", denied)
	}
	afterRejection := h.counts()
	if afterRejection != afterCancel {
		t.Fatal("撤销后拒绝首次定薪产生了新事实", afterCancel, afterRejection)
	}
	b.call("GET", "/api/v1/compensation/award-receipts/"+unsavedKey, nil, "", 404)
	t.Logf("撤销办理 %v/%v，定薪新号 %s，422 %v/%v；核定、录用采用、确认、回执、下发、工资采用：拒绝前 %v，拒绝后 %v", cancelled["action"], cancelled["revision"], unsavedKey, denied["code"], denied["field"], afterCancel, afterRejection)
	checkSource(b.call("GET", original, nil, "", 200))
	checkTrial()
	h.revokeQuote()
	checkRestricted(b.call("GET", original, nil, "", 200))
	checkTrial()
	h.grantQuote()
	checkSource(b.call("GET", original, nil, "", 200))
	if h.counts() != afterCancel {
		t.Fatal("撤销后拒绝新办或读取原件产生新事实")
	}
	other := *h
	offerPath := "/api/v1/recruiting/offers/" + h.offer
	latest := b.call("GET", offerPath, nil, "", 200)
	const nextArrival = "2027-02-02"
	rescheduled := b.call("POST", offerPath+"/changes", planBody{"operation": "reschedule", "expected": latest["version"], "businessDate": "2027-01-04",
		"basis": "双方重新约定二月二日到岗", "dates": planBody{"arrival": nextArrival, "reserveFrom": "2027-01-01"}}, foundation.NewID(), 200)
	other.acceptAndHire(rescheduled["version"].(string), "2027-01-05")
	if other.id == h.id || other.hire["action"] == h.hire["action"] || other.acceptance == h.acceptance {
		t.Fatal("再次接受和入职未产生独立的原件")
	}
	prepared := other.first()
	if reflect.DeepEqual(prepared["expectedOffer"], draft["expectedOffer"]) {
		t.Fatal("新任职引用了原任职的录用")
	}
	equalPay := maps.Clone(prepared)
	equalPay["amount"], equalPay["fullTimeFactor"] = "6000", "0.8"
	paid := b.call("POST", other.pay, equalPay, foundation.NewID(), 200)["award"].(planBody)
	if paid["amount"] != "4800.00" || paid["offer"].(planBody)["confirmation"] != nil {
		t.Fatal("折算后等额误记了差异", paid)
	}
	other.membership(group, nextArrival, "再次入职按本岗计薪", "")
	other.recover()
	nextTrial := other.run(period, foundation.NewID())
	if nextTrial["gross"] != "2400.00" {
		t.Fatal("全职当量重复折算", nextTrial)
	}
	afterRehire := h.counts()
	checkSource(b.call("GET", original, nil, "", 200))
	checkTrial()
	reader := h.f.login("reader", h.f.readPassword)
	h.f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", h.f.instance, reader.subject, h.person)
	h.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", h.f.instance, reader.subject, other.id)
	h.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action='payroll.read'", reader.subject, other.id)
	newOriginal := "/api/v1/compensation/awards/" + paid["awardId"].(string) + "/revisions/" + paid["revision"].(string)
	if got := reader.call("GET", newOriginal, nil, "", 200); got["amount"] != "4800.00" {
		t.Fatal("仅获新任职权的读者未查到新核定", got)
	}
	reader.call("GET", payrollAPI+"/trials/"+nextTrial["id"].(string), nil, "", 200)
	reader.call("GET", original, nil, "", 404)
	reader.call("GET", trialURL, nil, "", 404)
	if h.counts() != afterRehire {
		t.Fatal("再入职后回查新旧原件产生新事实")
	}
	t.Logf("再次入职 %s、办理 %v/%v、接受 %s、核定 %v/%v、试算 %v；仅获新任职权的读者查回新原件，旧工资和旧核定均为 404", other.id, other.hire["action"], other.hire["revision"], other.acceptance, paid["awardId"], paid["revision"], nextTrial["id"])
}

func TestPayAwardOfferMeasuresAndLegacy(t *testing.T) {
	x := newOfferPayroll(t)
	for _, tc := range []struct {
		name, amount, currency, frequency, gap string
		confirm                                bool
	}{
		{"接受版缺报价", "", "", "", "", false},
		{"低于录用一厘", "4800.0010", "CNY", "MONTH", "-0.001", true},
		{"折算后等额", "4800.000", "CNY", "MONTH", "0.00", false},
		{"币种不同", "4800", "USD", "MONTH", "", true},
		{"频率不同", "4800", "CNY", "YEAR", "", true},
	} {
		var quote planBody
		if tc.amount != "" {
			quote = planBody{"amount": tc.amount, "frequency": tc.frequency, "currency": tc.currency}
		}
		h := issuePayOffer(x, quote)
		cmd := h.first()
		cmd["amount"], cmd["fullTimeFactor"] = "6000", "0.8"
		pre := x.b.call("POST", h.pay+"/offer-comparison", cmd, "", 200)
		if pre["amount"] != "4800.00" || pre["requiresConfirmation"] != tc.confirm ||
			tc.gap == "" && pre["difference"] != nil || tc.gap != "" && pre["difference"] != tc.gap {
			t.Fatal(tc.name, pre)
		}
		if tc.confirm {
			cmd["differenceReason"] = "按双方约定核对原币种和频率"
		}
		key := foundation.NewID()
		var recovery map[string]string
		before := h.counts()
		if tc.currency == "USD" {
			path := "/api/v1/compensation/award-receipts/" + key
			pending := x.b.call("POST", path+"/resolve", planBody{"assignmentId": h.id, "command": cmd}, "", 200)
			if pending["outcome"] != "not_applied" {
				t.Fatal(pending)
			}
			recovery = map[string]string{"X-Award-Confirmation": pending["confirmation"].(string)}
			h.revokeQuote()
			x.b.call("POST", h.pay, cmd, key, 403, recovery)
			x.b.call("GET", path, nil, "", 404)
			if h.counts() != before {
				t.Fatal("持恢复确认码在报价失权后产生了业务记录")
			}
			h.grantQuote()
		}
		saved := x.b.call("POST", h.pay, cmd, key, 200, recovery)["award"].(planBody)
		if recovery != nil {
			after := h.counts()
			for i := range 5 {
				if after[i]-before[i] != 1 {
					t.Fatal("复授后同号办理的核定、录用采用、确认、回执或下发笔数不符", before, after)
				}
			}
			replay := x.b.call("POST", h.pay, cmd, key, 200, recovery)["award"].(planBody)
			if replay["revision"] != saved["revision"] || h.counts() != after {
				t.Fatal("复授后重送未返回同一修订或产生新记录", replay)
			}
		}
		original := "/api/v1/compensation/awards/" + saved["awardId"].(string) + "/revisions/" + saved["revision"].(string)
		offer := saved["offer"].(planBody)
		if saved["amount"] != "4800.00" || offer["source"].(planBody)["acceptedRevision"] != h.acceptance || (offer["confirmation"] != nil) != tc.confirm ||
			(tc.amount == "" && offer["quote"] != nil) || (tc.amount != "" && !reflect.DeepEqual(offer["quote"], quote)) {
			t.Fatal(tc.name, offer)
		}
		if tc.confirm {
			conf := offer["confirmation"].(planBody)
			if conf["revision"] != saved["revision"] || conf["reason"] != cmd["differenceReason"] ||
				tc.gap == "" && conf["difference"] != nil || tc.gap != "" && conf["difference"] != tc.gap {
				t.Fatal(tc.name, conf)
			}
		}
		h.revokeQuote()
		restricted := x.b.call("GET", original, nil, "", 200)
		if restricted["amount"] != "4800.00" || restricted["offer"] != nil || restricted["offerSourceIssue"] != nil {
			t.Fatal(tc.name, "撤权后仍可区分报价情形", restricted)
		}
		if tc.amount == "" {
			side := h.secondPost(offerArrival)
			context := x.b.call("GET", side.pay+"/context?action=FIRST&businessAt="+offerPayDay+"&planId="+side.plan, nil, "", 200)
			if context["offer"] != nil {
				t.Fatal("同人直接建立的兼岗被配上了主岗录用", context)
			}
			basis := context["selectedBasis"].(planBody)
			direct := planBody{"action": "FIRST", "effectiveDate": offerPayDay, "expectedVersion": context["version"],
				"planId": side.plan, "componentId": basis["componentId"], "basisToken": basis["token"], "amount": "5000", "expectedOffer": offer["source"]}
			baseline := h.counts()
			x.b.call("POST", side.pay, direct, foundation.NewID(), 409)
			if h.counts() != baseline {
				t.Fatal("兼岗使用主岗来源留下了核定或下发")
			}
			delete(direct, "expectedOffer")
			if award := x.b.call("POST", side.pay, direct, foundation.NewID(), 200)["award"].(planBody); award["offer"] != nil || award["amount"] != "5000.00" {
				t.Fatal("直接建立的兼岗未按原核定办理", award)
			}
		}
		if tc.gap == "-0.001" {
			h.grantQuote()
			change := maps.Clone(cmd)
			change["action"], change["amount"], change["note"] = "CORRECT", "5000", "核对个人工资原定金额"
			change["awardId"], change["expectedRevision"], change["expectedVersion"] = saved["awardId"], saved["revision"], saved["revision"]
			delete(change, "fullTimeFactor")
			delete(change, "differenceReason")
			if err := x.b.call("POST", h.pay, change, foundation.NewID(), 422); err["field"] != "differenceReason" {
				t.Fatal("更正实际金额时未重核差异", err)
			}
			change["differenceReason"] = "本次复核增加个人工资"
			next := x.b.call("POST", h.pay, change, foundation.NewID(), 200)["award"].(planBody)
			conf := next["offer"].(planBody)["confirmation"].(planBody)
			if conf["revision"] != next["revision"] || conf["reason"] != change["differenceReason"] || conf["difference"] != "199.999" ||
				!reflect.DeepEqual(x.b.call("GET", original, nil, "", 200)["offer"], offer) {
				t.Fatal("更正覆盖了旧确认或未记录新确认", next)
			}
		}
		t.Logf("%s：接受 %s 核定 %v；实际 %v，可比差额 %v", tc.name, h.acceptance, saved["revision"], saved["amount"], pre["difference"])
	}
}
