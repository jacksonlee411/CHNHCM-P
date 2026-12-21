package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type raiseAllocation struct {
	c.RaiseAllocation
	costs map[string]int64
	token string
}

func (s *Store) raiseAllocation(ctx context.Context, u *unit, line string) (a raiseAllocation, e error) {
	e = u.tx.QueryRow(ctx, `SELECT version,state,
 (SELECT coalesce(jsonb_agg(jsonb_build_object('reason',p.reason,'reference',p.reference,'monthlyCents',p.monthly_cents) ORDER BY p.ordinal),'[]')
 FROM compensation.raise_increment p WHERE (p.instance_id,p.line_id,p.version)=(a.instance_id,a.line_id,a.version)),
 (SELECT coalesce(jsonb_object_agg(c.reference,c.cents),'{}') FROM compensation.raise_pool_charge c
 WHERE (c.instance_id,c.line_id,c.version)=(a.instance_id,a.line_id,a.version)),basis_token,coalesce(award_id::text,''),coalesce(revision::text,''),coalesce(submission_id::text,'')
 FROM compensation.raise_allocation a WHERE instance_id=$1 AND line_id=$2 ORDER BY version DESC LIMIT 1`, s.Instance, line).Scan(&a.Version, &a.State, &a.Parts, &a.costs, &a.token, &a.Award, &a.Revision, &a.Submission)
	if errors.Is(e, pgx.ErrNoRows) {
		a.State = "DRAFT"
		return a, nil
	}
	return
}
func (s *Store) raiseUsed(ctx context.Context, u *unit, ref string) (reserved, committed int64, e error) {
	e = u.tx.QueryRow(ctx, "SELECT coalesce(sum(reserved_delta),0)::bigint,coalesce(sum(committed_delta),0)::bigint FROM compensation.raise_budget_entry WHERE instance_id=$1 AND reference=$2", s.Instance, ref).Scan(&reserved, &committed)
	return
}
func (s *Store) checkRaiseBasis(ctx context.Context, u *unit, cycle c.RaiseCycle, line c.RaiseLine, monthly int64) (*awardAdoption, error) {
	current, e := s.freezeRaise(ctx, u, line.Assignment, cycle.Effective)
	if e != nil {
		return nil, e
	}
	if current.Basis.Issue != "" || current.Person != line.Person || current.Basis != line.Basis {
		return nil, f.Fail(409, "RAISE_BASIS_CHANGED", "任职、生效日或原基薪已变化，请核对该行")
	}
	term, _, e := s.awardTerm(ctx, u, line.Assignment, cycle.Effective, true)
	if e != nil {
		return nil, e
	}
	a, e := s.resolveAward(ctx, u, term, cycle.Effective, line.Basis.Plan, true)
	if e != nil {
		return nil, e
	}
	if a == nil || a.Currency != "CNY" || a.Frequency != "MONTH" {
		return nil, d.Invalid("planId", "生效日无适用人民币月薪带")
	}
	v, e := u.awardVisibility(ctx, a, false)
	if e != nil {
		return nil, e
	}
	if !v.canChoose("MONTH") {
		return nil, denied()
	}
	value := raiseMoney(monthly)
	_, e = d.AwardAmount(&value, d.Amounts{Form: "RANGE", Minimum: a.Basis.Minimum, Maximum: a.Basis.Maximum})
	return a, e
}
func raiseMoney(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }
func (s *Store) confirmRaiseAward(ctx context.Context, u *unit, cycle c.RaiseCycle, line c.RaiseLine, allocation *raiseAllocation, basis *awardAdoption, monthly int64) error {
	head, e := s.payHead(ctx, u, line.Assignment)
	if e != nil {
		return e
	}
	reasons := make([]string, 0, len(allocation.Parts))
	for _, part := range allocation.Parts {
		reasons = append(reasons, part.Reason+" +"+raiseMoney(part.Increment))
	}
	reason := strings.Join(reasons, "、")
	amount := raiseMoney(monthly)
	in := c.ConfirmAward{Action: "ADJUST", EffectiveDate: cycle.Effective, ExpectedVersion: head, Plan: basis.Basis.PlanID, Component: basis.Basis.ComponentID, BasisToken: basis.Basis.Token, Amount: &amount, Reason: &reason}
	digest, e := normalizedAward(line.Assignment, &in)
	if e != nil {
		return e
	}
	var receipt c.AwardReceipt
	e = s.writeAward(ctx, u, line.Assignment, f.NewID(), digest, in, &receipt, nil)
	if e == nil {
		allocation.Award, allocation.Revision, allocation.Submission = receipt.Award.ID, receipt.Award.Revision, receipt.Submission
	}
	return e
}

func (s *Store) recordRaiseAllocation(ctx context.Context, u *unit, line string, prior, next raiseAllocation, pools []c.RaisePool) error {
	_, e := u.tx.Exec(ctx, `INSERT INTO compensation.raise_allocation(instance_id,line_id,version,state,basis_token,award_id,revision,submission_id,operator_id,increment_count,pool_count)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, s.Instance, line, next.Version, next.State, next.token, optional(next.Award), optional(next.Revision), optional(next.Submission), u.guard.Principal().ID, len(next.Parts), len(next.costs))
	if e != nil {
		return e
	}
	for i, part := range next.Parts {
		if _, e := u.tx.Exec(ctx, `INSERT INTO compensation.raise_increment(instance_id,line_id,version,ordinal,reason,reference,monthly_cents)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Instance, line, next.Version, i+1, part.Reason, part.Reference, part.Increment); e != nil {
			return e
		}
	}
	for _, p := range pools {
		if cents, ok := next.costs[p.Reference]; ok {
			if _, e := u.tx.Exec(ctx, `INSERT INTO compensation.raise_pool_charge(instance_id,line_id,version,reference,cents)
 VALUES($1,$2,$3,$4,$5)`, s.Instance, line, next.Version, p.Reference, cents); e != nil {
				return e
			}
		}
		var reserved, committed int64
		if prior.State == "RESERVED" {
			reserved -= prior.costs[p.Reference]
		}
		switch next.State {
		case "RESERVED":
			reserved += next.costs[p.Reference]
		case "CONFIRMED":
			committed = next.costs[p.Reference]
		}
		if reserved != 0 || committed != 0 {
			_, e = u.tx.Exec(ctx, "INSERT INTO compensation.raise_budget_entry VALUES($1,$2,$3,$4,$5,$6)", s.Instance, line, next.Version, p.Reference, reserved, committed)
			if e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Store) ApplyRaise(ctx context.Context, cred f.Credentials, id, key string, in c.RaiseAction) (out c.RaiseReceipt, err error) {
	duty := "allocate"
	switch in.Action {
	case "RESERVE", "RELEASE":
	case "CONFIRM":
		duty = "confirm"
	default:
		return out, d.Invalid("action", "请选择预占、释放或确认调薪")
	}
	if in.Expected < 0 || (in.Action != "RESERVE" && len(in.Parts) != 0) {
		return out, d.Invalid("parts", "请核对分配版本及已保存的预占")
	}
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read"); e != nil {
			return e
		}
		cycle, e := s.raiseCycle(ctx, u, id)
		if e != nil {
			return e
		}
		// All pools belong to this cycle. Serialize the decision before reading
		// any line version or pool balance, including multi-pool reservations.
		if e = u.lock(ctx, "raise/cycle/"+s.Instance+"/"+id); e != nil {
			return e
		}
		line, e := s.readRaiseLine(ctx, u, cred, cycle, in.Line)
		if e != nil {
			return e
		}
		out, e = s.saveRaiseReceipt(ctx, u, key, id, in, func() (r c.RaiseReceipt, e error) {
			if e = u.requireRaise(ctx, duty); e != nil {
				return
			}
			if u.today < cycle.Open || u.today > cycle.Close {
				return r, f.Fail(409, "RAISE_PERIOD", "当前不在分配开放期间")
			}
			prior, e := s.raiseAllocation(ctx, u, line.ID)
			if e != nil {
				return r, e
			}
			r = c.RaiseReceipt{Cycle: id, Line: line.ID, Version: prior.Version, Award: prior.Award, Revision: prior.Revision}
			if prior.State == "CONFIRMED" && in.Action == "CONFIRM" && (in.Expected == prior.Version-1 || in.Expected == prior.Version) {
				_, rights, e := s.awardTerm(ctx, u, line.Assignment, cycle.Effective, true)
				if e != nil {
					return r, e
				}
				if !rights.Write("adjust", line.Basis.Plan, true, awardWriteFields("adjust", c.ConfirmAward{})...) {
					return r, denied()
				}
				_, e = s.readOriginal(ctx, u, prior.Award, prior.Revision, true)
				return r, e
			}
			if prior.Version != in.Expected || prior.State == "CONFIRMED" {
				return r, d.Conflict()
			}
			if in.Action != "RESERVE" && prior.State != "RESERVED" {
				return r, d.Invalid("state", "请先保存本行预占")
			}
			pools, e := s.raisePools(ctx, u, id)
			if e != nil {
				return r, e
			}
			next := prior
			next.Version++
			switch in.Action {
			case "RELEASE":
				next.State = "RELEASED"
			case "RESERVE", "CONFIRM":
				if in.Action == "RESERVE" {
					next.Parts = slices.Clone(in.Parts)
				}
				impact, costs, e := raiseImpact(cycle, line, pools, next.Parts)
				if e != nil {
					return r, e
				}
				basis, e := s.checkRaiseBasis(ctx, u, cycle, line, impact.Monthly)
				if e != nil {
					return r, e
				}
				if in.Action == "CONFIRM" && basis.Basis.Token != prior.token {
					return r, f.Fail(409, "RAISE_BAND_CHANGED", "薪带或任职依据已变化，请重新核对预占")
				}
				next.costs, next.token = costs, basis.Basis.Token
				for _, p := range pools {
					if cost, ok := costs[p.Reference]; ok {
						reserved, committed, e := s.raiseUsed(ctx, u, p.Reference)
						if e != nil {
							return r, e
						}
						available := p.Funded - reserved - committed
						if prior.State == "RESERVED" {
							available += prior.costs[p.Reference]
						}
						if cost > available {
							canSee, e := u.raiseAllowed(ctx, "budget")
							if e != nil {
								return r, e
							}
							if !canSee {
								return r, f.Fail(409, "RAISE_BUDGET", "所选预算池额度不足")
							}
							return r, f.Fail(409, "RAISE_BUDGET", fmt.Sprintf("拨付 %s 预算缺 %s 元", p.Reference, raiseMoney(cost-available)))
						}
					}
				}
				next.State = "RESERVED"
				if in.Action == "CONFIRM" {
					if e = s.confirmRaiseAward(ctx, u, cycle, line, &next, basis, impact.Monthly); e != nil {
						return r, e
					}
					next.State = "CONFIRMED"
				}
			}
			if e = s.recordRaiseAllocation(ctx, u, line.ID, prior, next, pools); e != nil {
				return r, e
			}
			r.Version, r.Award, r.Revision = next.Version, next.Award, next.Revision
			return r, nil
		})
		if e == nil && out.Award != "" {
			_, e = s.readOriginal(ctx, u, out.Award, out.Revision, true)
		}
		return e
	})
	if err != nil {
		return c.RaiseReceipt{}, err
	}
	return
}
