package domain

import "testing"

func TestVerifyPaymentAndIndependentWithholdingRecord(t *testing.T) {
	plan := Promise{"P1", "T1", "R08", "AUG", "2025-08-25", 2000000, 155000, 40350, 1804650, []Transfer{{"J1", "U1", 1004650}, {"J2", "U1", 800000}}}
	record := WithholdingRecord{"P1", "T1", "R08", "RET", "L1", "1", "EV", "2025-08-25", 2000000, 155000, 40350, 1804650}
	payment := func() Payment {
		return Payment{"P1", "AUG", "R08", "PAY", "EV", "1", "2025-08-25", true, []ClearedLine{
			{Transfer{"J2", "U1", 800000}, "B", "REF2"}, {Transfer{"J1", "U1", 1004650}, "A", "REF1"},
		}}
	}
	for _, mutate := range []func(*Payment){
		func(v *Payment) { v.Request = "" },
		func(v *Payment) { v.PaidOn = "2025-08-26" },
		func(v *Payment) { v.Lines[1].Assignment = "J3" },
		func(v *Payment) { v.Lines[0].Line = "" },
		func(v *Payment) { v.Lines[0].Cents++; v.Lines[1].Cents-- },
	} {
		pay := payment()
		if err := plan.CheckPayment(pay); err != nil {
			t.Fatal(err)
		}
		mutate(&pay)
		if plan.CheckPayment(pay) == nil {
			t.Fatal("unregistered transfer accepted")
		}
	}
	if err := plan.CheckRecognition(payment(), record); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Payment, *WithholdingRecord){
		"unconfirmed":       func(p *Payment, r *WithholdingRecord) { p.Complete = false },
		"tax date":          func(p *Payment, r *WithholdingRecord) { r.PaidOn = "2025-08-24" },
		"same wrong day":    func(p *Payment, r *WithholdingRecord) { r.PaidOn = "2025-08-24"; p.PaidOn = r.PaidOn },
		"wrong person":      func(p *Payment, r *WithholdingRecord) { r.Person = "P2" },
		"wrong withholding": func(p *Payment, r *WithholdingRecord) { r.Authority = "T2" },
		"different event":   func(p *Payment, r *WithholdingRecord) { r.PaymentEvent = "OTHER" },
		"wrong period":      func(p *Payment, r *WithholdingRecord) { p.Period = "JUL" },
		"same total":        func(p *Payment, r *WithholdingRecord) { p.Lines[0].Cents++; p.Lines[1].Cents-- },
		"wrong payer":       func(p *Payment, r *WithholdingRecord) { p.Lines[1].Payer = "U2" },
		"wrong job":         func(p *Payment, r *WithholdingRecord) { p.Lines[0].Assignment = "J1" },
		"duplicate line":    func(p *Payment, r *WithholdingRecord) { p.Lines[0].Line = "A" },
		"duplicate receipt": func(p *Payment, r *WithholdingRecord) { p.Lines[1].Reference = "REF2" },
		"missing":           func(p *Payment, r *WithholdingRecord) { p.Lines = p.Lines[:1] },
		"tax reallocated":   func(p *Payment, r *WithholdingRecord) { r.Personal--; r.Tax++ },
	} {
		t.Run(name, func(t *testing.T) {
			p, r := payment(), record
			change(&p, &r)
			if plan.CheckRecognition(p, r) == nil {
				t.Fatal("unproven recognition")
			}
		})
	}
}
