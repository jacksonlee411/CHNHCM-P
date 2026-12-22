package domain

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func TestDecemberWageJanuaryIncome(t *testing.T) {
	l := Ledger{Account: Account{"P1", "T1", "2025", "WAGES", "CNY"}, Version: 1, NoPriorEvidence: "JAN-OPEN"}
	wage := func(month string) Proposal {
		v := regular(l, "2025-01")
		v.WageMonth = month
		v.ID, v.Date, v.Order = "WAGE-"+month, "2025-01-25", 1
		v.Employment = []f.Period{{From: "2025-01-01", Until: "2025-01-26"}}
		key := "personal/" + month
		v.ContributionKeys = []string{key}
		v.Contributions = []Contribution{{Key: key, Evidence: "PAY-" + month, Revision: "proof-" + month, Status: "paid", PaidOn: month + "-23", Paid: 155000, Limit: 155000}}
		return v
	}
	dec := wage("2024-12")
	jan := wage("2025-01")
	check := func(l Ledger, v Proposal, special, tax, net int64) Projection {
		t.Helper()
		got, e := Evaluate(l, v, sh2025(), nil)
		if e != nil || got.Special != special || got.Tax != tax || got.Gross-155000-got.Tax != net || got.Expenses != 500000 {
			t.Fatal(v.ID, got, e)
		}
		t.Log("wage", v.ID, "proof", v.Contributions[0], "special", got.Special, "tax", got.Tax, "net", net)
		return got
	}
	check(l, jan, 155000, 40350, 1804650)
	first := check(l, dec, 0, 45000, 1800000)
	if first.Deducted != 0 || first.Taxable != 1500000 {
		t.Fatal(first)
	}
	next := confirmedFixture(l, dec, first)
	jan.Date, jan.ExpectedVersion = "2025-01-29", next.Version
	jan.Employment[0].Until = "2025-01-30"
	second := check(next, jan, 155000, 55350, 1789650)
	if second.Withheld != 100350 || second.Taxable != 3345000 {
		t.Fatal(second)
	}
	unpaid := wage("2024-12")
	proof := &unpaid.Contributions[0]
	proof.Status, proof.Paid, proof.PaidOn = "unpaid", 0, ""
	check(l, unpaid, 0, 45000, 1800000)
	for _, prior := range []Applied{{Key: dec.Contributions[0].Key, Evidence: "another-event"}, {Key: "other/2024-12", Evidence: dec.Contributions[0].Evidence}} {
		if got, e := Evaluate(l, dec, sh2025(), []Applied{prior}); e == nil || got != (Projection{}) {
			t.Fatal("duplicate", prior, got, e)
		}
	}
	for _, month := range []string{"2024-11", "2023-12", "2025-02"} {
		if got, e := Evaluate(l, wage(month), sh2025(), nil); e == nil || got != (Projection{}) {
			t.Fatal("unsupported period", month, got, e)
		}
	}
	for _, mutation := range []func(*Proposal){
		func(v *Proposal) { v.Contributions[0].PaidOn = "2024-11-23" },
		func(v *Proposal) { v.Contributions[0].Status = "unknown" },
		func(v *Proposal) { v.Contributions[0].Evidence = "" },
		func(v *Proposal) { v.Contributions[0].PaidOn = "2025-01-27" },
		func(v *Proposal) { v.Date = "2025-02-01" },
		func(v *Proposal) { v.Contributions = nil },
	} {
		v := wage("2024-12")
		mutation(&v)
		if got, e := Evaluate(l, v, sh2025(), nil); e == nil || got != (Projection{}) {
			t.Fatal("invalid proof", v, got, e)
		}
	}
}
