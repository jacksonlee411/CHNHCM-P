//go:build integration

package bootstrap_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	bank "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type bankOffice327 struct {
	directory      []byte
	receipt, proof bootstrap.ChannelStatement327
	keys           map[string]ed25519.PrivateKey
}

func localOffices327(t *testing.T, instance, promise, revision string, credit bank.LocalCredit, income tax.IndependentIncome) *bankOffice327 {
	t.Helper()
	ref := tax.LocalPromiseRef{ID: promise, Revision: revision, Person: credit.Person, Result: credit.Result, Period: credit.Period, Authority: income.Authority}
	x := &bankOffice327{keys: map[string]ed25519.PrivateKey{}}
	next := func() bootstrap.ChannelOffice327 {
		pub, private, e := ed25519.GenerateKey(rand.Reader)
		must(t, e)
		id := f.NewID()
		x.keys[id] = private
		return bootstrap.ChannelOffice327{Issuer: id, Key: pub}
	}
	offices := bootstrap.ChannelDirectory327{Instance: instance, Bank: next(), Withholding: next()}
	x.directory, _ = json.Marshal(offices)
	credit.Event = offices.Bank.Issuer + "/" + credit.Event
	income.Event = offices.Withholding.Issuer + "/" + income.Event
	income.PaymentEvent = credit.Event
	x.receipt = bootstrap.ChannelStatement327{Format: "LOCAL_TEST-1", Instance: instance, Issuer: offices.Bank.Issuer, Kind: "credit", Promise: ref, Credit: &credit}
	x.proof = bootstrap.ChannelStatement327{Format: "LOCAL_TEST-1", Instance: instance, Issuer: offices.Withholding.Issuer, Kind: "income", Promise: ref, Income: &income}
	return x
}

func (x *bankOffice327) sign(doc bootstrap.ChannelStatement327) []byte {
	raw, _ := json.Marshal(doc)
	body, _ := json.Marshal(bootstrap.SignedChannel327{Statement: doc, Signature: ed25519.Sign(x.keys[doc.Issuer], raw)})
	return body
}

func (x *bankOffice327) send(h *fixture, doc bootstrap.ChannelStatement327, ok bool) {
	h.t.Helper()
	err := bootstrap.ReceiveLocalStatement(h.ctx, h.admin, h.instance, x.directory, x.sign(doc))
	if (err == nil) != ok {
		h.t.Fatal("本地出具原件受理错误", doc.Kind, ok, err)
	}
}

// A different, validly registered pair cannot replay another pair's
// archived payment, recognition or reversal under either spelling.
func (x *bankOffice327) rejectOther327(h *fixture, doc bootstrap.ChannelStatement327) {
	h.t.Helper()
	ref := doc.Promise
	other := localOffices327(h.t, h.instance, ref.ID, ref.Revision, *x.receipt.Credit, *x.proof.Income)
	counts := func() (n [4]int) {
		for i, name := range []string{"payment.local_credit", "payment.local_credit_line", "payment.local_reversal", "tax.income_evidence"} {
			n[i] = h.scalar("SELECT count(*) FROM " + name)
		}
		return
	}
	before := counts()
	doc.Issuer = other.receipt.Issuer
	if doc.Income != nil {
		doc.Issuer = other.proof.Issuer
	}
	other.send(h, doc, false)
	replace := func(event string) string { return other.receipt.Issuer + event[len(x.receipt.Issuer):] }
	switch doc.Kind {
	case "credit":
		c := *doc.Credit
		c.Event = replace(c.Event)
		doc.Credit = &c
	case "income":
		i := *doc.Income
		i.Event = doc.Issuer + i.Event[len(x.proof.Issuer):]
		doc.Income = &i
		other.send(h, doc, false)
		i.PaymentEvent = replace(i.PaymentEvent)
	case "reversal":
		r := *doc.Reversal
		r.Event = replace(r.Event)
		doc.Reversal = &r
	}
	_, err := bootstrap.VerifyLocalStatement327(h.instance, other.directory, other.sign(doc))
	must(h.t, err)
	other.send(h, doc, false)
	if counts() != before {
		h.t.Fatal("另一机构换签导致原件变化", doc.Kind)
	}
	h.t.Log("另一对机构原号换签和更换事件归属均拒绝", doc.Kind)
}

func (x *bankOffice327) before(h *fixture) {
	h.t.Helper()
	n := func() int {
		return h.scalar("SELECT (SELECT count(*) FROM payment.local_credit)+(SELECT count(*) FROM payment.local_credit_line)+(SELECT count(*) FROM tax.income_evidence)+(SELECT count(*) FROM payment.local_reversal)")
	}
	start := n()
	invalid := x.receipt
	invalid.Instance = f.NewID()
	x.send(h, invalid, false)
	invalid = x.receipt
	invalid.Issuer = x.proof.Issuer
	x.send(h, invalid, false)
	invalid = x.receipt
	invalid.Promise.Revision = f.NewID()
	x.send(h, invalid, false)
	invalid = x.receipt
	invalid.Promise.Authority = f.NewID()
	x.send(h, invalid, false)
	for _, bad := range []func(*bank.LocalCredit){
		func(v *bank.LocalCredit) { v.Lines = v.Lines[1:] },
		func(v *bank.LocalCredit) { v.Lines[0].Cents++ },
		func(v *bank.LocalCredit) { v.Lines[0].Reference = "A\nB" },
		func(v *bank.LocalCredit) { v.Lines[0].Reference = "A\rB" },
		func(v *bank.LocalCredit) { v.Lines[0].Line = f.NewID() },
		func(v *bank.LocalCredit) { v.PaidOn = "2026-01-01" },
		func(v *bank.LocalCredit) {
			if len(v.Lines) > 1 {
				v.Lines[1].Reference = v.Lines[0].Reference
			} else {
				v.Lines[0].Reference = ""
			}
		},
	} {
		value := *x.receipt.Credit
		value.Lines = slices.Clone(value.Lines)
		bad(&value)
		doc := x.receipt
		doc.Credit = &value
		x.send(h, doc, false)
	}
	x.send(h, x.proof, false)
	if n() != start {
		h.t.Fatal("无效原件产生新记录")
	}
	x.send(h, x.receipt, true)
	x.rejectOther327(h, x.receipt)
	x.send(h, x.receipt, true)
	value := *x.receipt.Credit
	value.Lines = slices.Clone(value.Lines)
	value.Lines[0].Reference = f.NewID()
	invalid = x.receipt
	invalid.Credit = &value
	x.send(h, invalid, false)
	if n() != start+len(value.Lines)+1 {
		h.t.Fatal("回执重送后重复登记")
	}
}
func (x *bankOffice327) after(h *fixture) {
	h.t.Helper()
	invalid := x.proof
	v := *invalid.Income
	invalid.Income = &v
	prev := h.scalar("SELECT count(*) FROM tax.income_evidence")
	for _, field := range []*string{&v.Event, &v.Line, &v.Revision, &v.PaymentEvent} {
		v = *x.proof.Income
		*field = " \t "
		x.send(h, invalid, false)
	}
	v = *x.proof.Income
	v.Tax++
	x.send(h, invalid, false)
	v = *x.proof.Income
	v.PaymentEvent = f.NewID()
	x.send(h, invalid, false)
	v.PaymentEvent = x.receipt.Issuer + "/" + f.NewID()
	x.send(h, invalid, false)
	if h.scalar("SELECT count(*) FROM tax.income_evidence") != prev {
		h.t.Fatal("无效扣缴件占用依据")
	}
	x.send(h, x.proof, true)
	x.rejectOther327(h, x.proof)
	x.send(h, x.proof, true)
	v = *x.proof.Income
	v.Revision = "2"
	x.send(h, invalid, false)
	h.t.Log("本地渠道独立原件", x.receipt.Credit.Event, len(x.receipt.Credit.Lines), "行", x.proof.Income.Event, "已按承诺原号核实", x.proof.Promise.ID)
}
func (x *bankOffice327) reverse(h *fixture, r bank.LocalReversal) {
	h.t.Helper()
	doc := x.receipt
	doc.Kind, doc.Credit, doc.Reversal = "reversal", nil, &r
	x.rejectOther327(h, doc)
	before := r
	r.Revision = "other"
	x.send(h, doc, false)
	r = before
	r.PaidOn = "2020-01-01"
	x.send(h, doc, false)
	r = before
	x.send(h, doc, true)
	x.send(h, doc, true)
	r.Cents++
	x.send(h, doc, false)
	x.send(h, x.receipt, true)
	x.send(h, x.proof, true)
}

func TestInvalidLocalStatement327(t *testing.T) {
	instance := f.NewID()
	credit := bank.LocalCredit{Person: f.NewID(), Period: f.NewID(), Result: f.NewID(), Event: "payment"}
	x := localOffices327(t, instance, f.NewID(), f.NewID(), credit, tax.IndependentIncome{Person: credit.Person, Authority: f.NewID(), Result: credit.Result, Event: "receipt", Line: "1", Revision: "1", PaymentEvent: "payment", PaidOn: "2025-07-31", Gross: 800000, Personal: 155000, Net: 645000})
	for _, id := range []string{"", " ", "x/", "a/b", " x", "x\n"} {
		bad := x.proof
		v := *bad.Income
		v.Event = bad.Issuer + "/" + id
		bad.Income = &v
		if _, err := bootstrap.VerifyLocalStatement327(instance, x.directory, x.sign(bad)); err == nil {
			t.Fatal("非规范事件号仍有效")
		}
	}
	raw := x.sign(x.proof)
	_, err := bootstrap.VerifyLocalStatement327(instance, x.directory, raw)
	must(t, err)
	for _, input := range [][]byte{
		bytes.Replace(raw, []byte("\"Tax\":0,"), nil, 1),
		bytes.Replace(raw, []byte("\"Tax\":0,"), []byte("\"Tax\":1,"), 1),
		bytes.Replace(raw, []byte("\"Tax\":0,"), []byte("\"Tax\":0,\"Tax\":0,"), 1),
	} {
		_, err := bootstrap.VerifyLocalStatement327(instance, x.directory, input)
		if bytes.Equal(input, raw) || err == nil {
			t.Fatal("原件缺值、改签或字段重复仍可办")
		}
	}
}

// A real payment request alone cannot qualify as regular income. Keep
// this check at the receiving boundary so even valid issuers are tested.
func (x *payrollCase) rejectNonRegular327(period, day string, attempt planBody, gross, withheld, personal int64) {
	h := x.f
	t := h.t
	t.Helper()
	line := attempt["lines"].([]any)[0].(planBody)
	credit := bank.LocalCredit{Person: x.sample.person, Period: period, Result: attempt["resultId"].(string), Request: attempt["id"].(string), Event: f.NewID(), Revision: "1", PaidOn: day}
	credit.Lines = []pay.CreditLine{{Line: line["id"].(string), Assignment: line["assignmentId"].(string), Payer: line["payerId"].(string), Cents: int64(line["cents"].(float64)), Reference: f.NewID()}}
	proof := tax.IndependentIncome{Person: credit.Person, Result: credit.Result, Authority: x.sample.entity, Event: f.NewID(), Line: f.NewID(), Revision: "1", PaymentEvent: credit.Event, PaidOn: day, Gross: gross, Tax: withheld, Personal: personal, Net: gross - withheld - personal}
	if credit.Lines[0].Cents != proof.Net || h.scalar("SELECT count(*) FROM tax.promise WHERE result_id=$1", credit.Result) != 0 {
		t.Fatal("应为无常规承诺的原行")
	}
	office := localOffices327(t, h.instance, f.NewID(), f.NewID(), credit, proof)
	counts := func() (n [4]int) {
		for i, name := range []string{"payment.local_credit", "payment.local_credit_line", "payment.local_reversal", "tax.income_evidence"} {
			n[i] = h.scalar("SELECT count(*) FROM " + name)
		}
		return
	}
	before := counts()
	for _, doc := range []bootstrap.ChannelStatement327{office.receipt, office.proof} {
		_, err := bootstrap.VerifyLocalStatement327(h.instance, office.directory, office.sign(doc))
		must(t, err)
		office.send(h, doc, false)
	}
	if counts() != before {
		t.Fatal("非本批原件占用常规渠道")
	}
	t.Log("非本批原件验签后拒绝，四表零新增", credit.Result, credit.Request)
}

func TestLocalChannelLegacy327(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "旧工资无常规承诺", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	x.mapping(12, "")
	period := x.period("2027-08", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-08", "15000", "0")
	v := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
	result := x.importPriorPublication(v["id"].(string))
	sent := x.b.call("POST", "/api/v1/payment/results/"+result["id"].(string), planBody{"action": "prepare"}, f.NewID(), 200)
	x.rejectNonRegular327(period, "2027-08-25", sent, 1500000, 0, 0)
}
