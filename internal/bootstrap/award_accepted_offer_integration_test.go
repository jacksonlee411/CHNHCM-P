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
	hired.acceptAndHire(issued["version"].(string))
	return hired
}

func (h *offeredPay) grantQuote() {
	h.sample.h.policy("INSERT INTO access.offer_grant(instance_id,principal_id,grant_id,action,person_id) VALUES($1,$2,$3,'read_quote',$4)", h.f.instance, h.b.subject, h.quoteGrant, h.person)
}

func (h *offeredPay) revokeQuote() {
	h.sample.h.policy("DELETE FROM access.offer_grant WHERE instance_id=$1 AND grant_id=$2", h.f.instance, h.quoteGrant)
}

func (h *offeredPay) acceptAndHire(version string) {
	h.t.Helper()
	path := "/api/v1/recruiting/offers/" + h.offer
	accepted := h.b.call("POST", path+"/changes", planBody{"operation": "accept", "businessDate": "2027-01-03", "basis": "本人确认原录用通知", "expected": version}, foundation.NewID(), 200)
	h.acceptance = accepted["version"].(string)
	binding := h.b.call("GET", path+"/hire-handoff?sourceVersion="+h.acceptance, nil, "", 200)["binding"]
	h.hire = h.b.call("POST", path+"/hire", binding, foundation.NewID(), 200)
	x := *h.payrollCase
	x.id = h.hire["assignment"].(string)
	x.pay = "/api/v1/compensation/assignments/" + x.id + "/base-pay"
	x.term = payrollAPI + "/assignments/" + x.id
	x.sample.person = h.person
	h.payrollCase = &x
	root := "/api/v1/assignments/" + x.id
	view := h.b.call("GET", root+"?businessAt="+offerArrival, nil, "", 200)
	h.b.call("POST", root+"/grade-records", planBody{"businessDate": offerArrival, "expectedSourceVersion": view["sourceVersion"], "grade": x.grade, "notice": "录用联验任职职级"}, foundation.NewID(), 200)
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

func TestAcceptedOfferInAwardAndPayroll(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	b := x.b
	rules := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": rules["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "recruit", "from": "2026-11-01", "mode": "JobOnly"}}, foundation.NewID(), 200)
	x.sample.h.policy("DELETE FROM access.offer_grant WHERE instance_id=$1 AND principal_id=$2 AND action='read_quote'", x.f.instance, b.subject)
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
	badRef["hireRevision"] = foundation.NewID()
	wrong["expectedOffer"] = badRef
	b.call("POST", h.pay, wrong, foundation.NewID(), 409)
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
	for _, a := range []planBody{b.call("GET", original, nil, "", 200), b.call("GET", receipt, nil, "", 200)["award"].(planBody),
		b.call("POST", h.pay, command, key, 200)["award"].(planBody), b.call("POST", receipt+"/resolve", planBody{}, "", 200)["award"].(planBody)} {
		raw, err := json.Marshal(a)
		must(t, err)
		if a["amount"] != "5000.00" || a["revision"] != award["revision"] || a["offer"] != nil || a["reason"] != "" || strings.Contains(string(raw), reason) || strings.Contains(string(raw), h.acceptance) {
			t.Fatal("撤报价权后经原号读到了受限资料", a)
		}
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
	b.call("POST", "/api/v1/employment-actions/"+h.hire["action"].(string)+"/cancel", planBody{"revision": h.hire["revision"], "reason": "合成人取消未来入职"}, foundation.NewID(), 200)
	afterCancel := h.counts()
	if denied := b.call("POST", h.pay, draft, unsavedKey, 422); denied["field"] != "effectiveDate" {
		t.Fatal("已撤销的任职仍可办理首次定薪", denied)
	}
	checkSource(b.call("GET", original, nil, "", 200))
	checkTrial()
	if h.counts() != afterCancel {
		t.Fatal("撤销后拒绝新办或读取原件产生新事实")
	}
	other := *h
	latest := b.call("GET", "/api/v1/recruiting/offers/"+h.offer, nil, "", 200)
	other.acceptAndHire(latest["version"].(string))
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
	other.membership(group, offerArrival, "再次入职按本岗计薪", "")
	other.recover()
	if got := other.run(period, foundation.NewID()); got["gross"] != "2400.00" {
		t.Fatal("全职当量重复折算", got)
	}
	checkSource(b.call("GET", original, nil, "", 200))
	checkTrial()
	legacy := issuePayOffer(x, nil)
	legacyAward := b.call("POST", legacy.pay, legacy.first(), foundation.NewID(), 200)["award"].(planBody)
	savedOffer := legacyAward["offer"].(planBody)
	if savedOffer["source"].(planBody)["acceptedRevision"] != legacy.acceptance || savedOffer["quote"] != nil || savedOffer["confirmation"] != nil {
		t.Fatal("旧录用被补造了报价或差异", legacyAward)
	}
	t.Logf("录用 %s 接受 %s 任职 %s 核定 %s/%s 下发 %s 工资采用 %s 试算 %s", h.offer, h.acceptance, h.id, award["awardId"], award["revision"], line["deliveryId"], line["adoptionId"], trial["id"])
}
