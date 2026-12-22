// Package domain evaluates resident wage withholding from resolved originals.
// Amounts are CNY cents. No operation here advances a confirmed ledger.
package domain

import (
	"math"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type Account struct {
	Person, Withholding, Year, IncomeClass, Currency string
}

type Totals struct {
	Income, Exempt, Expenses, Special, Additional, Other, Relief, Withheld int64
}

// Increase compares the eight confirmed fields of two consecutive
// versions. Check ordering before subtracting to preclude int64 wrap.
func (t Totals) Increase(prior Totals) (Totals, bool) {
	if prior.Income < 0 || prior.Exempt < 0 || prior.Expenses < 0 || prior.Special < 0 || prior.Additional < 0 || prior.Other < 0 || prior.Relief < 0 || prior.Withheld < 0 {
		return Totals{}, false
	}
	if t.Income < prior.Income || t.Exempt < prior.Exempt || t.Expenses < prior.Expenses || t.Special < prior.Special || t.Additional < prior.Additional || t.Other < prior.Other || t.Relief < prior.Relief || t.Withheld < prior.Withheld {
		return Totals{}, false
	}
	return Totals{
		Income: t.Income - prior.Income, Exempt: t.Exempt - prior.Exempt, Expenses: t.Expenses - prior.Expenses,
		Special: t.Special - prior.Special, Additional: t.Additional - prior.Additional, Other: t.Other - prior.Other,
		Relief: t.Relief - prior.Relief, Withheld: t.Withheld - prior.Withheld,
	}, true
}

type Ledger struct {
	Account
	Totals
	Version                          int64
	OpeningThrough, LastDate         string
	OpeningRevision, NoPriorEvidence string
	LastOrder                        int64
	Pending, NeedsReview             bool
}

type Policy struct {
	Revision       string
	Effective      f.Period
	MonthlyExpense int64
	Brackets       []Bracket
}

// Upper is inclusive. Only the last bracket has no upper limit (zero).
type Bracket struct {
	Upper, RateBPS, Quick int64
}

type IncomeLine struct {
	Source, Revision string
	Cents            int64
}

type Contribution struct {
	// Key identifies the contribution and month, independent of evidence revision.
	Key, Evidence, Revision, Status, PaidOn string
	Paid, Limit                             int64
}

type Proposal struct {
	// The signed wage plan already includes its month.
	WageMonth string `json:"-"`
	Account
	ID, Revision, IdentityRevision, Date string
	Order, ExpectedVersion               int64
	// Full employment periods in this withholding scope, from Jan 1 through Date.
	Employment []f.Period
	Lines      []IncomeLine
	// ContributionKeys come from the obligation register, independently
	// of the proof rows. A verified empty set is distinct from an absent set.
	ContributionVersion string
	ContributionKeys    []string
	Contributions       []Contribution
	// These increments are resolved by the owning deduction registers.
	Exempt, Additional, Other, Relief int64
}

type Projection struct {
	Totals
	Bracket
	Taxable, Theoretical, Difference, Tax, Gross, Deducted int64
}

func unavailable() error {
	return f.Fail(409, "M11_REGULAR_BASIS", "请核对扣缴范围、累计账及本次所得依据")
}

func add(sum *int64, amount int64) bool {
	if amount < 0 || *sum < 0 || amount > math.MaxInt64-*sum {
		return false
	}
	*sum += amount
	return true
}

func (t Totals) taxable() (int64, error) {
	if t.Income < 0 || t.Exempt > t.Income || t.Relief < 0 || t.Withheld < 0 {
		return 0, unavailable()
	}
	base := t.Income
	for _, v := range []int64{t.Exempt, t.Expenses, t.Special, t.Additional, t.Other} {
		if v < 0 {
			return 0, unavailable()
		}
		base = max(0, base-v)
	}
	return base, nil
}

// Compute the tax before credits. Splitting at 10,000 keeps the product in
// int64 even for MaxInt64 cents. Round once at the end to the nearest cent.
func (b Bracket) amount(base int64) int64 {
	return base/10000*b.RateBPS + (base%10000*b.RateBPS+5000)/10000 - b.Quick
}

func (p Policy) selectBracket(base int64) (Bracket, error) {
	if p.Revision == "" || p.MonthlyExpense <= 0 || len(p.Brackets) == 0 {
		return Bracket{}, unavailable()
	}
	var selected, previous Bracket
	for i, b := range p.Brackets {
		last := i == len(p.Brackets)-1
		if b.RateBPS <= previous.RateBPS || b.RateBPS > 10000 || b.Quick < 0 ||
			(last && b.Upper != 0) || (!last && b.Upper <= previous.Upper) ||
			b.amount(previous.Upper) != previous.amount(previous.Upper) {
			return Bracket{}, unavailable()
		}
		if selected.RateBPS == 0 && (last || base <= b.Upper) {
			selected = b
		}
		previous = b
	}
	return selected, nil
}

func employmentMonths(year, date string, periods []f.Period) (int64, error) {
	var months int64
	end, _ := time.Parse(time.DateOnly, date)
	for _, span := range periods {
		if !span.Valid() {
			return 0, unavailable()
		}
	}
	for month := time.Date(end.Year(), 1, 1, 0, 0, 0, 0, time.UTC); !month.After(end); month = month.AddDate(0, 1, 0) {
		first := month.Format(time.DateOnly)
		last := min(month.AddDate(0, 1, -1).Format(time.DateOnly), date)
		for _, span := range periods {
			if span.From <= last && (span.Until == "" || span.Until > first) {
				months++
				break
			}
		}
	}
	if months == 0 || year != date[:4] {
		return 0, unavailable()
	}
	return months, nil
}

func (l Ledger) accepts(p Proposal) bool {
	if l.Pending || l.NeedsReview || l.Version < 0 || l.Version != p.ExpectedVersion || l.Account != p.Account ||
		l.Person == "" || l.Withholding == "" || l.Currency != "CNY" || l.IncomeClass != "WAGES" ||
		p.ID == "" || p.Revision == "" || p.IdentityRevision == "" {
		return false
	}
	// All confirmations retain the same verified origin, including after
	// the first payment. Never infer a zero origin from an empty ledger.
	if l.OpeningThrough == "" {
		if l.NoPriorEvidence == "" || l.OpeningRevision != "" {
			return false
		}
	} else if l.OpeningRevision == "" || l.NoPriorEvidence != "" {
		return false
	}
	return l.AcceptsIncome(p.Date, p.Order)
}

// AcceptsIncome validates the year, the opening cutoff and actual order
// against the immediately preceding ledger, also when reading history.
func (l Ledger) AcceptsIncome(date string, order int64) bool {
	if !f.ValidDate(date) || date[:4] != l.Year || order <= 0 {
		return false
	}
	if m := l.OpeningThrough; m != "" && (!f.ValidDate(m+"-01") || m[:4] != l.Year || m >= date[:7]) {
		return false
	}
	if l.LastDate == "" {
		return l.LastOrder == 0 && (l.OpeningThrough != "" || l.Totals == (Totals{}))
	}
	return f.ValidDate(l.LastDate) && l.LastDate[:4] == l.Year && l.LastDate[:7] > l.OpeningThrough && l.LastOrder > 0 &&
		(date > l.LastDate || date == l.LastDate && order > l.LastOrder)
}

type Applied struct{ Key, Evidence string }

// Evaluate receives only incremental income and new eligible contributions.
// Already applied keys come from the locked ledger, including opening entries.
func Evaluate(l Ledger, p Proposal, policy Policy, applied []Applied) (Projection, error) {
	if p.WageMonth != "" {
		income, err := time.Parse("2006-01-02", p.Date)
		if err != nil || !f.ValidDate(p.WageMonth+"-01") || p.WageMonth > p.Date[:7] ||
			p.WageMonth[:4] != p.Year && (income.Month() != time.January || p.WageMonth != income.AddDate(0, -1, 0).Format("2006-01")) {
			return Projection{}, unavailable()
		}
	}
	if !l.accepts(p) || !policy.Effective.Valid() || !policy.Effective.Includes(p.Date) || len(p.Lines) == 0 {
		return Projection{}, unavailable()
	}
	if _, err := l.taxable(); err != nil {
		return Projection{}, err
	}
	var result Projection
	seen := make(map[string]bool)
	for _, line := range p.Lines {
		if line.Source == "" || line.Revision == "" || seen[line.Source] || !add(&result.Gross, line.Cents) {
			return Projection{}, unavailable()
		}
		seen[line.Source] = true
	}
	if p.Exempt > result.Gross {
		return Projection{}, unavailable()
	}
	if p.ContributionVersion == "" || p.ContributionKeys == nil || len(p.ContributionKeys) != len(p.Contributions) {
		return Projection{}, unavailable()
	}
	expected := make(map[string]bool)
	for _, k := range p.ContributionKeys {
		if k == "" || expected[k] {
			return Projection{}, unavailable()
		}
		expected[k] = true
	}
	keys := make(map[string]bool)
	proofs := make(map[string]bool)
	for _, a := range applied {
		keys[a.Key] = true
		proofs[a.Evidence] = true
	}
	for _, c := range p.Contributions {
		if !expected[c.Key] || c.Revision == "" || keys[c.Key] || c.Limit < 0 || c.Paid < 0 {
			return Projection{}, unavailable()
		}
		keys[c.Key] = true
		switch c.Status {
		case "paid":
			if c.Paid == 0 || c.Evidence == "" || proofs[c.Evidence] || !f.ValidDate(c.PaidOn) || c.PaidOn > p.Date || p.WageMonth != "" && c.PaidOn[:7] != p.WageMonth ||
				p.WageMonth == "" && c.PaidOn[:4] != p.Year ||
				c.PaidOn[:4] == p.Year && !add(&result.Deducted, min(c.Paid, c.Limit)) {
				return Projection{}, unavailable()
			}
			proofs[c.Evidence] = true
		case "unpaid":
			if c.Paid != 0 || c.PaidOn != "" {
				return Projection{}, unavailable()
			}
		default:
			return Projection{}, unavailable()
		}
	}
	months, err := employmentMonths(p.Year, p.Date, p.Employment)
	if err != nil || policy.MonthlyExpense <= 0 || policy.MonthlyExpense > math.MaxInt64/months {
		return Projection{}, unavailable()
	}
	result.Totals = l.Totals
	result.Expenses = months * policy.MonthlyExpense
	if result.Expenses < l.Expenses || !add(&result.Income, result.Gross) || !add(&result.Special, result.Deducted) ||
		!add(&result.Additional, p.Additional) || !add(&result.Exempt, p.Exempt) || !add(&result.Other, p.Other) || !add(&result.Relief, p.Relief) {
		return Projection{}, unavailable()
	}
	result.Taxable, err = result.Totals.taxable()
	if err != nil {
		return Projection{}, err
	}
	result.Bracket, err = policy.selectBracket(result.Taxable)
	if err != nil {
		return Projection{}, err
	}
	result.Theoretical = max(0, result.Bracket.amount(result.Taxable)-result.Relief)
	result.Difference = result.Theoretical - l.Withheld
	result.Tax = max(0, result.Difference)
	result.Withheld = max(l.Withheld, result.Theoretical)
	return result, nil
}

// Validate checks the entire schedule, including brackets not hit today.
func (p Policy) Validate() error {
	if !p.Effective.Valid() {
		return unavailable()
	}
	_, err := p.selectBracket(0)
	return err
}

// TransferHousingLimit is limited to the Shanghai full-month transfer
// example. Do not treat a new employer's basis as the tax ceiling.
// Excess payments require another taxable income path, not silent clipping.
func TransferHousingLimit(region, month, payday, paidOn string, average, employee, paid int64) (int64, error) {
	if region != "SH" || (month != "2025-07" && month != "2025-08") || !f.ValidDate(payday) || payday[:7] != month || payday != paidOn ||
		average <= 0 || average > 3692100 || paid <= 0 || employee != paid || average*12%100 != 0 {
		return 0, unavailable()
	}
	limit := average * 12 / 100
	// The source domain already proved equal positive obligations.
	// The individual limit applies separately to each side.
	if employee > limit {
		return 0, unavailable()
	}
	return limit, nil
}
