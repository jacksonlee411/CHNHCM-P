package postgres

import (
	"context"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// All fulfillment writers take the payroll person-period lock first. Only a
// pending, unused result can be offset. Never replace a published instruction.
func (s *Store) ReverseResult(ctx context.Context, cred f.Credentials, result, key string, in p.ReverseCommand) (out p.Settlement, err error) {
	if !f.ValidID(in.Assignment) || !f.ValidID(in.Period) {
		return out, missing()
	}
	err = s.within(ctx, cred, "settlement", func(ctx context.Context, u *unit) error {
		original, e := s.authorizedResult(ctx, u, result, "payroll.reverse")
		if e != nil {
			return e
		}
		if original.Period != in.Period || !slices.ContainsFunc(original.Trials, func(t p.Trial) bool { return t.Assignment == in.Assignment }) {
			return missing()
		}
		out, e = receipt(ctx, s, u, key, "reverse/"+result, in, func() (p.Settlement, error) {
			return s.reverseOriginal(ctx, u, original)
		})
		if e != nil {
			return e
		}
		if out.Previous != result {
			return notRegular()
		}
		return s.projectSettlement(ctx, u, &out)
	})
	return committedResult(out, err)
}

func (s *Store) reverseOriginal(ctx context.Context, u *unit, v p.Settlement) (p.Settlement, error) {
	var out p.Settlement
	if s.CostOccupied == nil || s.RegularTax == nil || s.RegularContributions == nil || v.BonusOnly || v.GrossDelta <= 0 || v.NetDelta <= 0 {
		return out, notRegular()
	}
	head, err := s.settlementHead(ctx, u, v.Person, v.Period)
	if err != nil {
		return out, err
	}
	if head.ID != v.ID {
		return out, notRegular()
	}
	var eligible bool
	err = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.regular_seal WHERE instance_id=$1 AND result_id=$2)
 AND NOT EXISTS(SELECT FROM payroll.payslip WHERE instance_id=$1 AND result_id=$2)`, s.Instance, v.ID).Scan(&eligible)
	if err != nil {
		return out, err
	}
	if !eligible {
		return out, notRegular()
	}
	occupied, err := s.CostOccupied(ctx, v)
	if err != nil {
		return out, err
	}
	if occupied {
		return out, notRegular()
	}
	var before p.Settlement
	if v.Previous != "" {
		before, err = s.previousSettlement(ctx, u, v)
		if err != nil {
			return out, err
		}
	}
	if before.GrossCents != v.GrossCents-v.GrossDelta || before.NetCents != v.NetCents-v.NetDelta {
		return out, notRegular()
	}
	// Keep the adopted revisions on the offset and the actual predecessor
	// on the chain, even when the resulting month balance is zero.
	out = v
	out.Candidate, out.Previous, out.Operator, out.Time = f.NewID(), v.ID, u.operator, time.Now().UTC().Format(time.RFC3339Nano)
	out.GrossDelta, out.NetDelta = -v.GrossDelta, -v.NetDelta
	out.GrossCents, out.NetCents = before.GrossCents, before.NetCents
	out.Tax.Amount, out.Contribution.Amount, out.Contribution.Employer = before.Tax.Amount, before.Contribution.Amount, before.Contribution.Employer
	if before.GrossCents > 0 {
		out.Trials = before.Trials
	}
	negate := func(rows []p.ItemBalance) []p.ItemBalance {
		lines := slices.Clone(rows)
		for i, line := range lines {
			lines[i].Cents -= line.Delta
			lines[i].Delta = -line.Delta
		}
		return lines
	}
	out.Net, out.Earnings = negate(v.Net), negate(v.Earnings)
	out.ID, out.State = out.Candidate, "PENDING"
	if _, err = u.tx.Exec(ctx, insertCandidate, s.Instance, out.ID, v.Period, v.Person, out); err != nil {
		return out, err
	}
	out.ID, out.State = f.NewID(), "SEALED"
	if _, err = u.tx.Exec(ctx, insertSeal, s.Instance, out.ID, v.Period, v.Person, out.Candidate, v.ID, out); err != nil {
		return out, err
	}
	taxes, err := s.RegularTax(ctx, u.guard)
	if err != nil {
		return out, err
	}
	if err = taxes.Reverse(ctx, v.ID, out.ID); err != nil {
		return out, err
	}
	social := s.RegularContributions(u.guard)
	prior, err := social.Adoption(ctx, v.ID)
	if err != nil {
		return out, err
	}
	if prior.MonthCents != v.Contribution.Amount || prior.MonthCents-prior.DeltaCents != out.Contribution.Amount {
		return out, notRegular()
	}
	offset, err := social.Reverse(ctx, c.ReverseRequest{Person: v.Person, Month: v.Month, Original: v.ID, Result: out.ID, Revision: v.Contribution.Revision, Lines: prior.Lines, DeltaCents: -prior.DeltaCents})
	if err != nil {
		return out, err
	}
	if offset.Result != out.ID || offset.Previous != v.ID || offset.MonthCents != out.Contribution.Amount || offset.DeltaCents != -prior.DeltaCents {
		return out, notRegular()
	}
	if err = s.applyCosts(ctx, u, v, out.ID, true); err != nil {
		return out, err
	}
	if _, err = u.tx.Exec(ctx, `INSERT INTO payroll.regular_reversal(instance_id,original_id,successor_id,subject_id) VALUES($1,$2,$3,$4)`, s.Instance, v.ID, out.ID, u.subject); err != nil {
		return out, err
	}
	if err = s.reverseBalances(ctx, u, v, out.ID); err != nil {
		return out, err
	}
	return out, s.publishSettlement(ctx, u, out)
}
