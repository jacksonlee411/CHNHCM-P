package postgres

import (
	"context"
	"reflect"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// cutPeriod intersects an interval with the next known change after its start.
func cutPeriod(p *foundation.Period, day string) {
	if day > p.From && (p.Until == "" || day < p.Until) {
		p.Until = day
	}
}

func endInclusive(until string) string {
	if until == "" {
		return ""
	}
	day, _ := time.Parse(time.DateOnly, until)
	return day.AddDate(0, 0, -1).Format(time.DateOnly)
}

func (s *Store) AwardTimeline(ctx context.Context, cred foundation.Credentials, id, selected string) (out c.PayTimeline, err error) {
	if !foundation.ValidID(id) || selected != "" && !foundation.ValidID(selected) {
		return out, unavailable()
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		out = c.PayTimeline{Assignment: id, Dates: []c.AwardDate{}, PolicyPeriods: []c.PayPolicyPeriod{}, Actions: []string{}}
		term, rights, e := s.awardTerm(ctx, u, id, u.today, false)
		if e != nil {
			return e
		}
		if out.Version, e = s.payHead(ctx, u, id); e != nil {
			return e
		}
		rows, e := u.tx.Query(ctx, `SELECT award_id::text, start_date::text, coalesce(until_date::text,'')
 FROM compensation.award_period WHERE instance_id=$1 AND assignment_id=$2 ORDER BY start_date`, s.Instance, id)
		if e != nil {
			return e
		}
		type node struct {
			c.AwardDate
			until string
		}
		nodes, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (n node, err error) {
			err = row.Scan(&n.ID, &n.Day, &n.until)
			return
		})
		if e != nil {
			return e
		}
		out.Actions = awardActions(rights, len(nodes), !term.Cancelled, "")
		var chosen *node
		for i := range nodes {
			n := &nodes[i]
			if term.Cancelled || term.Until != "" && n.Day >= term.Until || n.until != "" && n.until <= term.From {
				continue
			}
			out.Dates = append(out.Dates, n.AwardDate)
			if n.ID == selected || selected == "" && (chosen == nil || n.Day <= u.today) {
				chosen = n
			}
		}
		if chosen == nil {
			if selected != "" {
				return unavailable()
			}
			out.Message = "尚未定薪"
			if term.Cancelled {
				out.Message = "该任职已撤销"
			}
			return nil
		}
		award, e := scanAward(u.tx.QueryRow(ctx, awardSelect+`JOIN compensation.award_period p USING (instance_id,award_id,revision)
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.award_id=$3`, s.Instance, id, chosen.ID))
		if e != nil {
			return e
		}
		out.Actions = awardActions(rights, len(nodes), !term.Cancelled, award.adoption.Basis.PlanID)
		current, e := s.awardDetails(ctx, u, award, false)
		if e != nil {
			return e
		}
		out.Current = &current
		period := foundation.Period{From: max(chosen.Day, term.From), Until: chosen.until}
		cutPeriod(&period, term.Until)
		out.From, out.EndInclusive = period.From, endInclusive(period.Until)
		out.Future = period.From > u.today
		visibility, e := u.awardVisibility(ctx, false)
		if e != nil || !has(visibility.plans, "effectiveDate") {
			return e
		}
		out.PolicyPeriods, e = s.awardPolicyPeriods(ctx, u, term, period, award.adoption.Basis.PlanID, visibility)
		return e
	})
	return
}

func awardActions(rights access.BasePayRights, count int, active bool, originalPlan string) []string {
	actions := []string{}
	if rights.MayWrite("first", true, awardWriteFields("first", c.ConfirmAward{})...) && count == 0 && active {
		actions = append(actions, "FIRST")
	}
	if rights.MayWrite("adjust", true, awardWriteFields("adjust", c.ConfirmAward{})...) && count > 0 && active {
		actions = append(actions, "ADJUST")
	}
	if rights.Allows("history", "") && rights.Write("correct", originalPlan, false, "note") {
		actions = append(actions, "CORRECT")
	}
	if rights.Allows("history", "") && rights.Write("withdraw", originalPlan, false, "note") {
		actions = append(actions, "WITHDRAW")
	}
	return actions
}

type policyWindow struct {
	foundation.Period
	showRate        bool
	rateUnavailable bool
	restricted      bool
}

func (s *Store) awardPolicyPeriods(ctx context.Context, u *unit, assignment st.PayAssignment, period foundation.Period, plan string, v awardVisibility) ([]c.PayPolicyPeriod, error) {
	segments := []c.PayPolicyPeriod{}
	for day := period.From; day != ""; {
		term, e := s.Assignments.PayAssignment(ctx, u.enterprise.ID, u.guard.Principal().ID, assignment.Assignment, day, u.today, false)
		if e != nil {
			return nil, e
		}
		next := policyWindow{Period: foundation.Period{From: day, Until: period.Until}, showRate: has(v.plans, "rates") && has(v.rates, "effectiveDate")}
		cutPeriod(&next.Period, term.NextChange)
		source, e := s.awardBasisAt(ctx, u, term, day, plan, false, &next)
		if e != nil {
			return nil, e
		}
		if next.restricted {
			// Boundaries of an unreadable prerequisite cannot identify intervals on this award.
			return []c.PayPolicyPeriod{}, nil
		}
		part := c.PayPolicyPeriod{From: day, EndInclusive: endInclusive(next.Until), RateUnavailable: source != nil && next.rateUnavailable}
		if source != nil {
			part.Basis = v.project(source)
		}
		if n := len(segments); n > 0 && segments[n-1].RateUnavailable == part.RateUnavailable && reflect.DeepEqual(segments[n-1].Basis, part.Basis) {
			segments[n-1].EndInclusive = part.EndInclusive
		} else {
			segments = append(segments, part)
		}
		if next.Until == period.Until {
			break
		}
		day = next.Until
	}
	return segments, nil
}
