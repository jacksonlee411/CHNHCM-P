package domain

import (
	"math"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func sh2025() Policy {
	return Policy{Revision: "SH-2025", Effective: f.Period{From: "2025-01-01", Until: "2026-01-01"}, MonthlyExpense: 500000,
		Brackets: []Bracket{{3600000, 300, 0}, {14400000, 1000, 252000}, {30000000, 2000, 1692000}, {42000000, 2500, 3192000}, {66000000, 3000, 5292000}, {96000000, 3500, 8592000}, {0, 4500, 18192000}}}
}
func june() Ledger {
	return Ledger{Account: Account{"P1", "T1", "2025", "WAGES", "CNY"}, Version: 1, OpeningThrough: "2025-06", OpeningRevision: "TAX06-1", Totals: Totals{Income: 4800000, Expenses: 3000000, Special: 930000, Withheld: 26100}}
}
func regular(l Ledger, month string) Proposal {
	return Proposal{Account: l.Account, ID: "R" + month, Revision: "v1", IdentityRevision: "person-v1", Date: month + "-25", Order: 1, ExpectedVersion: l.Version,
		Employment:          []f.Period{{From: "2024-01-01"}, {From: "2025-07-01"}},
		Lines:               []IncomeLine{{"J1", "1", 1200000}, {"J2", "1", 800000}},
		ContributionVersion: "M12-" + month,
		ContributionKeys:    []string{"pension" + month, "medical" + month, "unemployment" + month, "housing" + month},
		Contributions: []Contribution{
			{"pension" + month, "a" + month, "1", "paid", month + "-23", 80000, 80000},
			{"medical" + month, "b" + month, "1", "paid", month + "-23", 20000, 20000},
			{"unemployment" + month, "c" + month, "1", "paid", month + "-23", 5000, 5000},
			{"housing" + month, "d" + month, "1", "paid", month + "-23", 50000, 50000},
		}}
}
func extra(l Ledger) Proposal {
	p := regular(l, "2025-08")
	p.Date, p.ID = "2025-08-29", "R08A"
	p.Contributions = nil
	p.ContributionKeys = []string{}
	p.Lines = []IncomeLine{{"ADD08", "v1", 200000}}
	return p
}
func checkProjection(t *testing.T, l Ledger, p Proposal, base, due, withheld int64) Projection {
	t.Helper()
	got, err := Evaluate(l, p, sh2025(), nil)
	if err != nil || got.Taxable != base || got.Tax != due || got.Withheld != withheld {
		t.Fatalf("%s: %+v err %v", p.ID, got, err)
	}
	return got
}
func confirmedFixture(l Ledger, p Proposal, got Projection) Ledger {
	l.Totals, l.LastDate, l.LastOrder = got.Totals, p.Date, p.Order
	l.Version++
	return l
}
func august(t *testing.T) Ledger {
	l := june()
	for _, tc := range []struct {
		month          string
		base, withheld int64
	}{{"2025-07", 2215000, 66450}, {"2025-08", 3560000, 106800}} {
		p := regular(l, tc.month)
		v := checkProjection(t, l, p, tc.base, 40350, tc.withheld)
		if v.Gross != 2000000 || v.Deducted != 155000 {
			t.Fatal(v)
		}
		l = confirmedFixture(l, p, v)
	}
	return l
}

func TestRegularTwoJobsAndChangeOfWithholdingScope(t *testing.T) {
	l := august(t)
	before := l
	a := checkProjection(t, l, extra(l), 3760000, 17200, 124000)
	if l != before || a.Expenses != 4000000 || a.Special != 1240000 || a.Gross != 200000 {
		t.Fatal(a)
	}
	two := Ledger{NoPriorEvidence: "T2-start-v1", Account: Account{"P1", "T2", "2025", "WAGES", "CNY"}}
	p := regular(two, "2025-08")
	p.Employment = []f.Period{{From: "2025-08-01"}}
	first := checkProjection(t, two, p, 1345000, 40350, 40350)
	two = confirmedFixture(two, p, first)
	add := extra(two)
	add.Employment = p.Employment
	b := checkProjection(t, two, add, 1545000, 6000, 46350)
	if a.Tax-b.Tax != 11200 {
		t.Fatal(a, b)
	}
}

func TestRegularBoundariesAndNegativeDifference(t *testing.T) {
	l := august(t)
	p := extra(l)
	p.Lines[0].Cents = 40000
	a := checkProjection(t, l, p, 3600000, 1200, 108000)
	if a.RateBPS != 300 || a.Quick != 0 {
		t.Fatal(a)
	}
	p.Lines[0].Cents = 40100
	b := checkProjection(t, l, p, 3600100, 1210, 108010)
	if b.RateBPS != 1000 || b.Quick != 252000 {
		t.Fatal(b)
	}
	p.Lines[0].Cents = 200000
	p.Additional = 300000
	c := checkProjection(t, l, p, 3460000, 0, 106800)
	if c.Difference != -3000 || c.Theoretical != 103800 {
		t.Fatal(c)
	}
	policy := sh2025()
	for i, br := range policy.Brackets[:6] {
		for _, inc := range []int64{0, 1} {
			want := policy.Brackets[i+int(inc)]
			got, err := policy.selectBracket(br.Upper + inc)
			if err != nil || got != want {
				t.Fatal(i, inc, got, err)
			}
		}
	}
	if policy.Brackets[0].amount(50) != 2 || policy.Brackets[0].amount(49) != 1 {
		t.Fatal("cent rounding")
	}
}

func TestRegularContributionProofs(t *testing.T) {
	l := june()
	p := regular(l, "2025-07")
	for i := range p.Contributions {
		c := &p.Contributions[i]
		c.Status, c.PaidOn, c.Paid = "unpaid", "", 0
		if i == 0 {
			checkProjection(t, l, p, 2295000, 42750, 68850)
		}
	}
	checkProjection(t, l, p, 2370000, 45000, 71100)
	p = regular(l, "2025-07")
	p.Contributions[0].Paid++
	checkProjection(t, l, p, 2215000, 40350, 66450)
	if _, err := Evaluate(l, p, sh2025(), []Applied{{Key: p.Contributions[0].Key}}); err == nil {
		t.Fatal("duplicate contribution")
	}
}

func TestRegularRefusals(t *testing.T) {
	for label, mutate := range map[string]func(*Ledger, *Proposal, *Policy){
		"labour remuneration": func(l *Ledger, p *Proposal, _ *Policy) { l.IncomeClass, p.IncomeClass = "LABOUR", "LABOUR" },
		"unclassified":        func(l *Ledger, p *Proposal, _ *Policy) { l.IncomeClass, p.IncomeClass = "", "" },
		"missing source":      func(_ *Ledger, p *Proposal, _ *Policy) { p.Lines[0].Source = "" },
		"missing revision":    func(_ *Ledger, p *Proposal, _ *Policy) { p.Lines[0].Revision = "" },
		"unresolved":          func(l *Ledger, p *Proposal, b *Policy) { l.Pending = true },
		"changed":             func(l *Ledger, p *Proposal, b *Policy) { l.NeedsReview = true },
		"old version":         func(l *Ledger, p *Proposal, b *Policy) { l.Version++ },
		"cross account":       func(l *Ledger, p *Proposal, b *Policy) { p.Withholding = "T2" },
		"opening overlap":     func(l *Ledger, p *Proposal, b *Policy) { p.Date = "2025-06-29" },
		"same order":          func(l *Ledger, p *Proposal, b *Policy) { l.LastDate, l.LastOrder = p.Date, p.Order },
		"earlier date":        func(l *Ledger, p *Proposal, b *Policy) { l.LastDate, l.LastOrder = "2025-08-25", 1 },
		"year":                func(l *Ledger, p *Proposal, b *Policy) { p.Date = "2026-01-01" },
		"unknown":             func(l *Ledger, p *Proposal, b *Policy) { p.Contributions[0].Status = "unknown" },
		"future payment":      func(l *Ledger, p *Proposal, b *Policy) { p.Contributions[0].PaidOn = "2025-07-26" },
		"same evidence":       func(l *Ledger, p *Proposal, b *Policy) { p.Contributions[0].Evidence = p.Contributions[1].Evidence },
		"no employment":       func(l *Ledger, p *Proposal, b *Policy) { p.Employment = nil },
		"negative":            func(l *Ledger, p *Proposal, b *Policy) { p.Lines[0].Cents = -1 },
		"overflow":            func(l *Ledger, p *Proposal, b *Policy) { p.Lines[0].Cents = math.MaxInt64 },
		"duplicate source":    func(l *Ledger, p *Proposal, b *Policy) { p.Lines[0].Source = "J2" },
		"future policy":       func(l *Ledger, p *Proposal, b *Policy) { b.Effective.From = "2025-08-01" },
		"discontinuous":       func(l *Ledger, p *Proposal, b *Policy) { b.Brackets[4].Quick++ },
	} {
		t.Run(label, func(t *testing.T) {
			l := june()
			p := regular(l, "2025-07")
			b := sh2025()
			mutate(&l, &p, &b)
			if got, err := Evaluate(l, p, b, nil); err == nil || got != (Projection{}) {
				t.Fatal(got, err)
			}
		})
	}
}

func TestSameDayOrderAndPaidEvidence(t *testing.T) {
	l := august(t)
	p := extra(l)
	p.Date, p.Order = l.LastDate, l.LastOrder+1
	checkProjection(t, l, p, 3760000, 17200, 124000)
	p = regular(june(), "2025-07")
	if _, err := Evaluate(june(), p, sh2025(), []Applied{{Key: "another", Evidence: p.Contributions[0].Evidence}}); err == nil {
		t.Fatal("repeated evidence")
	}
}
func TestSecondPerson(t *testing.T) {
	l := june()
	l.Person = "P2"
	l.Special, l.Withheld = 688200, 33354
	for i, month := range []string{"2025-07", "2025-08"} {
		p := regular(l, month)
		p.Lines = p.Lines[:1]
		p.ContributionKeys = []string{"personal" + month}
		p.Contributions = []Contribution{{"personal" + month, "paid" + month, "1", "paid", month + "-23", 114700, 114700}}
		v := checkProjection(t, l, p, 1111800+585300*int64(i+1), 17559, 33354+17559*int64(i+1))
		l = confirmedFixture(l, p, v)
	}
}

func TestLedgerNeedsVerifiedOrigin(t *testing.T) {
	l := june()
	p := regular(l, "2025-07")
	l.OpeningThrough, l.Totals = "", Totals{}
	for _, ev := range []string{"TAX06-1", ""} {
		l.OpeningRevision = ev
		if _, err := Evaluate(l, p, sh2025(), nil); err == nil {
			t.Fatal("missing historical amounts")
		}
	}
	l = june()
	l.NoPriorEvidence = "T2-start-v1"
	if _, err := Evaluate(l, p, sh2025(), nil); err == nil {
		t.Fatal("conflicting origins")
	}
	l = august(t)
	l.OpeningRevision = ""
	if _, err := Evaluate(l, extra(l), sh2025(), nil); err == nil {
		t.Fatal("lost opening anchor")
	}
}

func TestContributionManifest(t *testing.T) {
	l := june()
	for _, n := range []int{0, 1, 3} {
		p := regular(l, "2025-07")
		p.Contributions = p.Contributions[n:]
		if n == 0 {
			p.ContributionKeys[0] = "unrelated"
		}
		if _, err := Evaluate(l, p, sh2025(), nil); err == nil {
			t.Fatal(n)
		}
	}
	p := regular(l, "2025-07")
	p.Contributions = nil
	if _, err := Evaluate(l, p, sh2025(), nil); err == nil {
		t.Fatal("missing all proofs")
	}
	l = august(t)
	p = extra(l)
	p.ContributionKeys = nil
	if _, err := Evaluate(l, p, sh2025(), nil); err == nil {
		t.Fatal("no proof of zero incremental amounts")
	}
}

func TestLedgerEntriesCheckOriginalPeriodAndAmounts(t *testing.T) {
	l := Ledger{Account: Account{Year: "2025"}, OpeningThrough: "2025-06"}
	for _, bad := range []string{"2025-06-30", "2025-01-01", "2024-12-31", "2026-01-01", "2025-02-29", ""} {
		if l.AcceptsIncome(bad, 1) {
			t.Fatal("income outside prefix", bad)
		}
	}
	if !l.AcceptsIncome("2025-07-25", 1) || l.AcceptsIncome("2025-07-25", 0) {
		t.Fatal("first sequence")
	}
	l.LastDate, l.LastOrder = "2025-07-25", 1
	if !l.AcceptsIncome("2025-07-25", 3) || l.AcceptsIncome("2025-07-25", 1) || !l.AcceptsIncome("2025-07-26", 1) {
		t.Fatal("date and order")
	}
	before := Totals{Income: 4800000, Expenses: 3000000, Special: 930000, Withheld: 26100}
	july := Totals{Income: 6800000, Expenses: 3500000, Special: 1085000, Withheld: 65250, Exempt: 10000, Other: 20000, Relief: 300}
	want := Totals{Income: 2000000, Expenses: 500000, Special: 155000, Withheld: 39150, Exempt: 10000, Other: 20000, Relief: 300}
	if delta, ok := july.Increase(before); !ok || delta != want {
		t.Fatal(delta, ok)
	}
	if _, ok := before.Increase(july); ok {
		t.Fatal("decreasing prefix")
	}
	aug := july
	aug.Income += 2000000
	if delta, ok := aug.Increase(july); !ok || delta != (Totals{Income: 2000000}) {
		t.Fatal(delta, ok)
	}
}
