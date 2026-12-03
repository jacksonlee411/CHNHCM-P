package postgres

import (
	"context"
	"math/big"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Each grant has one immutable M10 adoption. Different candidates may reference it.
func (s *Store) bonusLines(ctx context.Context, u *unit, grants []c.BonusGrant, members []memberWindow) (out []p.Line, e error) {
	for _, g := range grants {
		records, err := s.mappingRecords(ctx, u, g.Component, "ONE_TIME_BONUS", false)
		if err != nil {
			return nil, err
		}
		mapping := mappingAt(records, g.Effective)
		if mapping == nil {
			return nil, conflict("奖金授予日缺少一次性工资项目对应")
		}
		basis := p.BonusBasis{Assignment: g.Assignment, ID: g.ID, Cycle: g.Cycle, Line: g.Line, RosterVersion: g.RosterVersion, Name: g.Name, Cents: g.Cents}
		amount := big.NewRat(g.Cents, 100)
		day, _ := time.Parse(time.DateOnly, g.Effective)
		period := f.Period{From: g.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		_, e = u.tx.Exec(ctx, "INSERT INTO payroll.bonus_adoption VALUES($1,$2,$3,$4) ON CONFLICT(instance_id,grant_id) DO NOTHING", s.Instance, g.ID, f.NewID(), g)
		if e != nil {
			return nil, e
		}
		var adoption string
		if e = u.tx.QueryRow(ctx, "SELECT id::text FROM payroll.bonus_adoption WHERE instance_id=$1 AND grant_id=$2 AND fact=$3", s.Instance, g.ID, g).Scan(&adoption); e != nil {
			return nil, e
		}
		shares := new(big.Rat)
		for _, m := range members {
			if !m.span.Includes(g.Effective) {
				continue
			}
			share, ok := new(big.Rat).SetString(m.basis.Percent)
			if !ok {
				return nil, conflict("奖金发薪归属比例无效")
			}
			shares.Add(shares, share)
			exact := new(big.Rat).Mul(amount, share)
			exact.Quo(exact, big.NewRat(100, 1))
			out = append(out, p.Line{Bonus: &basis, Member: &m.basis, Period: period, Award: g.ID, Revision: g.ID, Delivery: g.ID, Adoption: adoption, Version: 1, Component: g.Component, Currency: "CNY", Unit: "PER_AWARD", Frequency: "ONCE", Amount: amount.FloatString(2), DisplayAmount: exact.FloatString(2), Applied: []string{"已按原授予折算服务期并封顶"}, ResultItem: "BONUS", Mapping: *mapping, Covered: 1, Exact: exact.RatString()})
		}
		if shares.Cmp(big.NewRat(100, 1)) != 0 {
			return nil, conflict("奖金授予日缺少完整的发薪归属与成员日历")
		}
	}
	return out, nil
}
func (s *Store) consumeBonuses(ctx context.Context, u *unit, result p.Settlement) error {
	seen := map[string]bool{}
	for _, trial := range result.Trials {
		for _, line := range trial.Lines {
			g := line.Bonus
			if g == nil || seen[g.ID] {
				continue
			}
			seen[g.ID] = true
			tag, e := u.tx.Exec(ctx, "INSERT INTO payroll.bonus_consumption VALUES($1,$2,'ONE_TIME_BONUS',$3) ON CONFLICT DO NOTHING", s.Instance, g.ID, result.ID)
			if e != nil {
				return e
			}
			if tag.RowsAffected() == 1 {
				continue
			}
			// A successor of the same settlement may retain a previously paid grant.
			var carried bool
			if result.Previous != "" {
				e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.bonus_consumption c JOIN payroll.sealed_result r ON (r.instance_id,r.id)=(c.instance_id,c.original_result) WHERE c.instance_id=$1 AND c.grant_id=$2 AND r.person_id=$3 AND r.period_id=$4)`, s.Instance, g.ID, result.Person, result.Period).Scan(&carried)
				if e != nil {
					return e
				}
			}
			if !carried {
				return conflict("该笔一次性奖金已有正式工资消费")
			}
		}
	}
	return nil
}
func bonusIDs(lines []p.Line) map[string]bool {
	ids := map[string]bool{}
	for _, l := range lines {
		if l.Bonus != nil {
			ids[l.Bonus.ID] = true
		}
	}
	return ids
}

// A separate candidate retains the previously sealed lines and values only new
// grants. Unrelated regular earnings and attendance can be prepared independently.
func (s *Store) separateBonusTrial(ctx context.Context, u *unit, id, person, period, month string, prior p.Settlement, grants []c.BonusGrant, persist bool) (out p.Trial, added bool, err error) {
	for _, t := range prior.Trials {
		if t.Assignment == id {
			out = t
			out.Lines = slices.Clone(t.Lines)
			break
		}
	}
	out.Person, out.Assignment, out.PeriodID = person, id, period
	out.TrialRef = p.TrialRef{ID: f.NewID(), Status: "READY", Month: month}
	out.Submission = f.NewID()
	seen := bonusIDs(out.Lines)
	for _, grant := range grants {
		if grant.Assignment != id || seen[grant.ID] {
			continue
		}
		term, rights, e := s.term(ctx, u, id, true)
		if e != nil {
			return out, false, e
		}
		day, _ := time.Parse(time.DateOnly, grant.Effective)
		span := f.Period{From: grant.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		active, e := s.activeWindows(ctx, u, id, span)
		if e != nil {
			return out, false, e
		}
		if len(active) == 0 {
			return out, false, conflict("授予日没有有效发薪任职")
		}
		members, e := s.memberWindows(ctx, u, id, period, span)
		if e != nil {
			return out, false, e
		}
		for j := range members {
			m := &members[j]
			m.basis.Legal, e = s.payerForAssignment(ctx, u, term, m.basis.Group.Employer, m.span)
			if e != nil {
				return out, false, e
			}
			def, e := s.resolveDefinition(ctx, u, m.basis.Group.Definition, endOfMonth(month))
			if e != nil {
				return out, false, e
			}
			m.basis.Processing = &def
		}
		lines, e := s.bonusLines(ctx, u, []c.BonusGrant{grant}, members)
		if e != nil {
			return out, false, e
		}
		out.Lines = append(out.Lines, lines...)
		if e = s.authorizeResult(ctx, rights.CanRead("history"), out); e != nil {
			return out, false, e
		}
		out.AssignmentSource = term.Source
		added = true
	}
	if len(out.Lines) == 0 {
		return out, false, nil
	}
	if out.Lines[0].Member == nil || out.Lines[0].Member.Processing == nil {
		return out, false, conflict("原正式工资缺少可追溯的发薪归属")
	}
	err = s.finishTrial(ctx, u, &out, persist)
	return out, added, err
}
