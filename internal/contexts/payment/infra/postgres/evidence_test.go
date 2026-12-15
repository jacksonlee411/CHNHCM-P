package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	"context"
	"testing"
)

func paidAttempt() p.Attempt {
	return p.Attempt{ID: "REQ", Result: "R08", Status: "CREDITED", Channel: "LOCAL_TEST", Lines: []p.Line{
		{ID: "A", Payee: p.Payee{Assignment: "J1", Payer: "BA", Cents: 1004650}, Credited: 1004650},
		{ID: "B", Payee: p.Payee{Assignment: "J2", Payer: "BB", Cents: 800000}, Credited: 800000},
	}, History: []p.Observation{
		{Kind: "credit", Reference: "ref2", PaymentEvent: "C08", PaidOn: "2025-08-25", Line: "B", Cents: 800000},
		{Kind: "credit", Reference: "ref1", PaymentEvent: "C08", PaidOn: "2025-08-25", Line: "A", Cents: 1004650},
	}}
}

func TestFullLocalEvent(t *testing.T) {
	const day = "2025-08-25"
	got, ok := completeCredit(paidAttempt(), "C08", day)
	if !ok || len(got) != 2 || got[0].Reference != "ref1" || got[1].Reference != "ref2" || got[0].Cents+got[1].Cents != 1804650 {
		t.Fatal(got)
	}
	for name, mutate := range map[string]func(*p.Attempt){
		"partial":               func(v *p.Attempt) { v.Status = "PARTIAL" },
		"missing":               func(v *p.Attempt) { v.History = v.History[1:] },
		"legacy":                func(v *p.Attempt) { v.History[1].PaidOn = "" },
		"mismatched date":       func(v *p.Attempt) { v.History[1].PaidOn = "2025-08-26" },
		"another event":         func(v *p.Attempt) { v.History[0].PaymentEvent = "C07" },
		"wrong line":            func(v *p.Attempt) { v.History[0].Line = "C" },
		"duplicate line":        func(v *p.Attempt) { v.Lines[1] = v.Lines[0] },
		"duplicate observation": func(v *p.Attempt) { v.History = append(v.History, v.History[0]) },
		"duplicate reference":   func(v *p.Attempt) { v.History[1].Reference = "ref2" },
		"excess":                func(v *p.Attempt) { v.History[0].Cents++ },
		"less":                  func(v *p.Attempt) { v.Lines[1].Credited-- },
		"returned":              func(v *p.Attempt) { v.Lines[1].Returned++ },
		"unknown":               func(v *p.Attempt) { v.History = append(v.History, p.Observation{Kind: "unknown"}) },
		"reversal":              func(v *p.Attempt) { v.History = append(v.History, p.Observation{Kind: "reversal"}) },
	} {
		t.Run(name, func(t *testing.T) {
			v := paidAttempt()
			mutate(&v)
			if lines, ok := completeCredit(v, "C08", day); ok || lines != nil {
				t.Fatal(lines)
			}
		})
	}
}
func TestRequiresPaymentTransaction(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	s := Store{Instance: id}
	if _, err := s.PaymentEvidence(context.Background(), id, id, id); err == nil {
		t.Fatal("accepted without lock")
	}
}
