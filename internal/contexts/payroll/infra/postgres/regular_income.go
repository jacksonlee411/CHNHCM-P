package postgres

import (
	"context"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// One issue has its own rounding groups. The restatement must carry sealed
// cents, even if recomputing all lines together would assign a different cent.
type incomeSource struct {
	Kind, ID, Revision, Assignment, Payer, Trial, Item string
	Number                                             int
	Period                                             f.Period
	Cents                                              int64
}

type issueBasis struct {
	Sources        []incomeSource
	Current        []p.Trial
	Gross, Benefit int64
}

func notRegular() error { return conflict("请核对整期任职、计薪原件与本次发放范围") }

func supportedDecisions(trial p.Trial) bool {
	for _, v := range trial.CalculationDecisions {
		if v.Outcome == "GENERATION_EXCLUDED" && (v.ResultItem == "" || !f.ValidID(v.Definition) || !f.ValidID(v.Calendar) || v.Until == "" || v.From[:min(len(v.From), 7)] != trial.Month) {
			return false
		}
		if v.AdoptedAmountAffected || v.Input != "" || v.InputRevision != "" || (v.Outcome != "INELIGIBLE" && v.Outcome != "GENERATION_EXCLUDED") || !v.Period.Valid() ||
			!f.ValidID(v.Element) || !f.ValidID(v.ProgramRevision) || !f.ValidID(v.CalendarRevision) || !f.ValidID(v.Group) {
			return false
		}
	}
	return true
}

func (s *Store) incomeOrigin(ctx context.Context, u *unit, t p.Trial, l p.Line) (incomeSource, error) {
	var v incomeSource
	if l.Member == nil || !f.ValidID(l.Member.Group.Employer) || !f.ValidID(l.Member.Calendar.Revision) || l.Currency != "CNY" || !l.Period.Valid() ||
		l.Bonus != nil || l.Time != nil || l.Allowance != nil || isAbsenceDeduction(l) {
		return v, notRegular()
	}
	v.Assignment, v.Payer, v.Trial, v.Period = t.Assignment, l.Member.Group.Employer, t.ID, l.Period
	if b := l.Benefit; b != nil {
		if b.Month != t.Month || b.Person != t.Person || b.Assignment != t.Assignment || b.Purpose != a.PersonalDeduction || b.Cents <= 0 ||
			!f.ValidID(b.Cost) || !f.ValidID(b.Enrollment) || !f.ValidID(b.EnrollmentRevision) || !f.ValidID(b.SourceRevision) || !f.ValidID(b.Adoption) || !f.ValidID(b.Receipt) ||
			l.Calculation != nil || l.Adoption != b.Adoption || includedInGross(l) {
			return v, notRegular()
		}
		v.Kind, v.ID, v.Revision, v.Item, v.Cents = "benefit", b.Cost, b.SourceRevision, benefitResultItem, b.Cents
		return v, nil
	}
	exact, ok := new(big.Rat).SetString(l.Exact)
	if !ok || exact.Sign() <= 0 || !includedInGross(l) {
		return v, notRegular()
	}
	if c := l.Calculation; c != nil {
		if c.OverriddenAllowance != "" || l.Adoption != "" || l.Award != "" || l.Delivery != "" || !f.ValidID(c.ProgramRevision) || !f.ValidID(c.Element) {
			return v, notRegular()
		}
		rules, err := s.originalCalculationRules(ctx, u, c.ProgramRevision)
		if err != nil {
			return v, err
		}
		r, ok := rules[c.Element]
		if !ok || r.Method != d.FixedAmount || r.item.SourceComponent != "" {
			return v, notRegular()
		}
		v.Kind, v.ID, v.Revision = "fixed", c.Element, c.ProgramRevision
		if c.InputRevision != "" {
			rec, err := s.onceInputRecord(ctx, u, c.Instance, c.InputRevision)
			if err != nil {
				return v, err
			}
			if rec.Withdrawn || rec.Directive != string(d.AddInput) || rec.OverrideTarget != "" || rec.Target.Assignment != t.Assignment || rec.Target.Period != t.PeriodID ||
				rec.Target.Calendar != l.Member.Calendar.ID || rec.Target.Element != c.Element || rec.Target.BusinessAt != l.From ||
				rec.Value == nil || rec.Value.Amount == "" || rec.Value.Rate != "" || rec.Value.Units != "" || rec.Value.Unit != "" {
				return v, notRegular()
			}
			if err = s.verifyOnceInputOriginal(ctx, u, l, r.Unit); err != nil {
				return v, err
			}
			v.Kind, v.ID, v.Revision = "add", rec.ID, rec.Revision
		}
	} else {
		if l.Frequency != "MONTH" || l.Mapping.Deleted || !f.ValidID(l.Mapping.Revision) || !f.ValidID(l.Delivery) || !f.ValidID(l.Adoption) ||
			!f.ValidID(l.Award) || !f.ValidID(l.Revision) {
			return v, notRegular()
		}
		v.Kind, v.ID, v.Revision = "salary", l.Award, l.Revision
	}
	return v, nil
}

func sameCarriedTrial(old, now p.Trial) bool {
	if !supportedDecisions(old) || len(old.Lines) != len(now.Lines) {
		return false
	}
	// An input may change the running totals and line positions. Everything
	// else, including zero-value decisions and the actual memberships, is fixed.
	if old.Assignment != now.Assignment || old.AssignmentSource != now.AssignmentSource || old.PeriodID != now.PeriodID ||
		old.Person != now.Person || old.Month != now.Month || old.Employer != now.Employer || old.CalendarID != now.CalendarID ||
		old.Rule != now.Rule || !reflect.DeepEqual(old.CalculationDecisions, now.CalculationDecisions) ||
		!reflect.DeepEqual(old.Attributions, now.Attributions) || !reflect.DeepEqual(old.Eligibility, now.Eligibility) {
		return false
	}
	for i, prev := range old.Lines {
		x := now.Lines[i]
		prev.OriginalLine, x.OriginalLine = 0, 0
		prev.DisplayAmount, x.DisplayAmount = "", ""
		if !reflect.DeepEqual(prev, x) {
			return false
		}
	}
	return true
}

func sumIssue(b *issueBasis, t p.Trial, rows []incomeSource) error {
	shares, err := allocateEarningCents(t, false)
	if err != nil {
		return err
	}
	for _, share := range shares {
		if !share.cents.IsInt64() || share.cents.Sign() < 0 || share.item == "" {
			return notRegular()
		}
		x := &rows[share.line]
		x.Cents, x.Item = share.cents.Int64(), share.item
		if x.Cents > math.MaxInt64-b.Gross {
			return notRegular()
		}
		b.Gross += x.Cents
	}
	for _, row := range rows {
		if row.Kind == "benefit" {
			if row.Cents > math.MaxInt64-b.Benefit {
				return notRegular()
			}
			b.Benefit += row.Cents
		} else if row.Item == "" {
			return notRegular()
		}
		b.Sources = append(b.Sources, row)
	}
	if len(t.Lines) > 0 {
		b.Current = append(b.Current, t)
	}
	return nil
}

func (s *Store) issue(ctx context.Context, u *unit, v, prior p.Settlement, additional []string) (issueBasis, error) {
	var out issueBasis
	first := prior.ID == ""
	if v.BonusOnly || prior.BonusOnly || v.Previous != prior.ID || first != (len(additional) == 0) || len(v.Trials) == 0 ||
		!first && (v.Period != prior.Period || v.Person != prior.Person || len(prior.Trials) != len(v.Trials)) {
		return out, notRegular()
	}
	wanted := map[string]bool{}
	for _, id := range additional {
		if wanted[id] || !f.ValidID(id) {
			return out, notRegular()
		}
		wanted[id] = true
	}
	seen := map[string]bool{}
	for i, t := range v.Trials {
		if t.Person != v.Person || t.Month != v.Month || t.PeriodID != v.Period || t.Status != "READY" || !supportedDecisions(t) || !f.ValidID(t.ID) ||
			!f.ValidID(t.Assignment) || seen[t.Assignment] || len(t.Attributions) == 0 {
			return out, notRegular()
		}
		seen[t.Assignment] = true
		origins, err := s.trialIncomeSources(ctx, u, t)
		if err != nil {
			return out, err
		}
		current, carry := t, t
		current.Lines, carry.Lines = nil, nil
		var rows, regular []incomeSource
		for j, l := range t.Lines {
			row := origins[j]
			row.Number = j + 1
			if row.Kind == "fixed" || row.Kind == "salary" {
				for _, old := range regular {
					if row.Period.Overlaps(old.Period) && (row.Kind != old.Kind || row.ID == old.ID && row.Payer == old.Payer) {
						return out, notRegular()
					}
				}
				regular = append(regular, row)
			} else {
				k := row.Kind + "/" + row.ID
				if seen[k] {
					return out, notRegular()
				}
				seen[k] = true
			}
			if !first && !(row.Kind == "add" && wanted[row.ID]) {
				carry.Lines = append(carry.Lines, l)
				continue
			}
			if row.Kind == "add" {
				if first {
					return out, notRegular()
				}
				delete(wanted, row.ID)
			}
			current.Lines = append(current.Lines, l)
			rows = append(rows, row)
		}
		if !first && !sameCarriedTrial(prior.Trials[i], carry) {
			return out, notRegular()
		}
		if err := sumIssue(&out, current, rows); err != nil {
			return out, err
		}
	}
	if len(wanted) != 0 || out.Gross <= out.Benefit {
		return out, notRegular()
	}
	slices.SortFunc(out.Sources, func(a, b incomeSource) int {
		if c := strings.Compare(a.Assignment, b.Assignment); c != 0 {
			return c
		}
		return a.Number - b.Number
	})
	return out, nil
}

// The preceding issue's cents are immutable. Only new earning lines and
// incremental charges participate in this issue's allocation.
func issueBalances(v *p.Settlement, b issueBasis, prior p.Settlement) error {
	if prior.GrossCents < 0 || prior.NetCents < 0 || prior.GrossCents > math.MaxInt64-b.Gross || v.Tax.Amount < prior.Tax.Amount || v.Contribution.Amount < prior.Contribution.Amount {
		return notRegular()
	}
	delta := p.Settlement{Trials: b.Current, Tax: v.Tax, Contribution: v.Contribution}
	delta.Tax.Amount -= prior.Tax.Amount
	delta.Contribution.Amount -= prior.Contribution.Amount
	if b.Benefit < 0 || b.Gross <= b.Benefit || delta.Tax.Amount >= b.Gross-b.Benefit || delta.Contribution.Amount >= b.Gross-b.Benefit-delta.Tax.Amount {
		return notRegular()
	}
	if err := completeBalances(&delta, &p.Settlement{}); err != nil {
		return err
	}
	if delta.GrossCents != b.Gross || delta.NetCents != b.Gross-b.Benefit-delta.Tax.Amount-delta.Contribution.Amount {
		return notRegular()
	}
	combine := func(old, add []p.ItemBalance) ([]p.ItemBalance, error) {
		totals := map[string]p.ItemBalance{}
		for _, group := range [][]p.ItemBalance{old, add} {
			for _, row := range group {
				k := itemKey(row)
				if row.Cents < 0 || row.Cents > math.MaxInt64-totals[k].Cents {
					return nil, notRegular()
				}
				row.Cents += totals[k].Cents
				totals[k] = row
			}
		}
		var all []p.ItemBalance
		for _, row := range totals {
			all = append(all, row)
		}
		return sortedBalances(all, old), nil
	}
	var err error
	if v.Earnings, err = combine(prior.Earnings, delta.Earnings); err != nil {
		return err
	}
	if v.Net, err = combine(prior.Net, delta.Net); err != nil {
		return err
	}
	v.GrossDelta, v.NetDelta = delta.GrossCents, delta.NetCents
	if prior.NetCents > math.MaxInt64-delta.NetCents {
		return notRegular()
	}
	v.GrossCents, v.NetCents = prior.GrossCents+v.GrossDelta, prior.NetCents+v.NetDelta
	for _, set := range []struct {
		lines []p.ItemBalance
		sum   int64
	}{{v.Earnings, v.GrossCents}, {v.Net, v.NetCents}} {
		left := set.sum
		for _, line := range set.lines {
			if line.Cents > left || line.Delta < 0 {
				return notRegular()
			}
			left -= line.Cents
		}
		if left != 0 {
			return notRegular()
		}
	}
	return nil
}

// Shared between selector eligibility and the authoritative issuance check.
func (s *Store) trialIncomeSources(ctx context.Context, u *unit, t p.Trial) ([]incomeSource, error) {
	if !supportedDecisions(t) || len(t.Attributions) == 0 {
		return nil, notRegular()
	}
	// A positive one-off amount may be due outside the element's automatic
	// months. A skipped unsupported rule is still an unsupported source.
	for _, decision := range t.CalculationDecisions {
		rules, err := s.originalCalculationRules(ctx, u, decision.ProgramRevision)
		if err != nil {
			return nil, err
		}
		rule, ok := rules[decision.Element]
		date, err := time.Parse("2006-01", t.Month)
		if err != nil || !ok || rule.Method != d.FixedAmount || rule.item.SourceComponent != "" || rule.item.Code != decision.ResultItem || (decision.Outcome == "GENERATION_EXCLUDED" && rule.AppliesIn(int(date.Month()))) {
			return nil, notRegular()
		}
	}
	if err := s.verifyBenefitOriginals(ctx, t); err != nil {
		return nil, err
	}
	if err := s.verifyConfiguredOriginal(ctx, u, t); err != nil {
		return nil, err
	}

	origins := make([]incomeSource, 0, len(t.Lines))
	for _, line := range t.Lines {
		row, err := s.incomeOrigin(ctx, u, t, line)
		if err != nil {
			return nil, err
		}
		origins = append(origins, row)
	}
	return origins, nil
}
