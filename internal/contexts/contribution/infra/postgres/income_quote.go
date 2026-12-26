package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var _ p.IncomeEvidence = (*Store)(nil)

func policyDay(ctx context.Context) (string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return "", e
	}
	var day string
	e = tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&day)
	return day, e
}

// Current holds the person/month lock and quote protects the source
// publications. Time can still pass while the immutable predecessor is
// verified. Check retention again before releasing the tax evidence.
func (s *Store) IncomeQuote(ctx context.Context, in p.QuoteRequest, previous string, check func(p.QuoteResult, int64) error) (p.QuoteResult, []p.Allocation, error) {
	var zero p.QuoteResult
	if in.Purpose != "tax" || in.Expected == "" || check == nil {
		return zero, nil, invalid()
	}
	start, e := policyDay(ctx)
	if e != nil {
		return zero, nil, adoptionFailure(e)
	}
	in.Purpose = "payroll"
	var version string
	current, e := s.incomeProjection(ctx, in, previous, start, &version)
	if e != nil {
		return zero, nil, adoptionFailure(e)
	}
	var prior p.AllocationResult
	if previous != "" {
		prior, e = s.Adoption(ctx, previous)
		if e != nil {
			return zero, nil, e
		}
		if prior.Result != previous || prior.Quote.Obligation.Person != in.Person || prior.Quote.Obligation.Month != in.Month {
			return zero, nil, verificationFailure{}
		}
	}
	// A consumer cannot change the values from which taxEvidence projects.
	wages := wageBalances(current)
	if e = check(wages, prior.MonthCents); e != nil {
		return zero, nil, e
	}
	if version == "" {
		return zero, nil, verificationFailure{}
	}
	if e = s.retained(ctx, in.Person, version); e != nil {
		return zero, nil, adoptionFailure(e)
	}
	end, e := policyDay(ctx)
	if e != nil {
		return zero, nil, adoptionFailure(e)
	}
	if start != end {
		return zero, nil, conflict()
	}
	projected, e := taxEvidence(current)
	if e != nil {
		return zero, nil, adoptionFailure(e)
	}
	return projected, prior.Lines, nil
}

func wageBalances(q p.QuoteResult) p.QuoteResult {
	out := p.QuoteResult{Obligation: p.Obligation{AmountCents: q.Obligation.AmountCents}, Lines: make([]p.ObligationLine, len(q.Lines))}
	for i, l := range q.Lines {
		out.Lines[i] = p.ObligationLine{
			EmployeeCents: l.EmployeeCents, PayrollCents: l.PayrollCents, CollectedCents: l.CollectedCents,
			ReservedCents: l.ReservedCents, AvailableCents: l.AvailableCents, ExcessCents: l.ExcessCents,
			Proof: p.Proof{Status: l.Proof.Status},
		}
	}
	return out
}
