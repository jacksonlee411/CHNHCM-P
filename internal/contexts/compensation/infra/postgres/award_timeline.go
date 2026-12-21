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

type awardNode struct {
	c.AwardDate
	until string
}

func (n awardNode) visible(term st.PayAssignment) bool {
	return !term.Cancelled && (term.Until == "" || n.Day < term.Until) && (n.until == "" || n.until > term.From)
}

func (s *Store) awardNodes(ctx context.Context, u *unit, id string) ([]awardNode, error) {
	rows, e := u.tx.Query(ctx, `SELECT award_id::text, start_date::text, coalesce(until_date::text,'')
 FROM compensation.award_period WHERE instance_id=$1 AND assignment_id=$2 ORDER BY start_date`, s.Instance, id)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (n awardNode, err error) {
		err = row.Scan(&n.ID, &n.Day, &n.until)
		return
	})
}

func (s *Store) AwardSelection(ctx context.Context, cred foundation.Credentials, id, legacyDay string) (out c.AwardSelection, err error) {
	if !foundation.ValidID(id) {
		return out, unavailable()
	}
	if legacyDay != "" && !foundation.ValidDate(legacyDay) {
		return out, foundation.Fail(400, "M09_INVALID_INPUT", "请选择有效的核定日期")
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		term, rights, _, e := s.basePayTerm(ctx, u, id, u.today, false)
		if e != nil {
			return e
		}
		nodes, e := s.awardNodes(ctx, u, id)
		if e != nil {
			return e
		}
		out = c.AwardSelection{Dates: []c.AwardDate{}}
		for _, n := range nodes {
			if n.visible(term) {
				out.Dates = append(out.Dates, n.AwardDate)
				if n.Day == legacyDay && rights.CanRead("history") {
					var unique bool
					e = u.tx.QueryRow(ctx, `SELECT coalesce(bool_and(award_id=$4::uuid),false)
                      FROM compensation.award_revision WHERE instance_id=$1 AND assignment_id=$2 AND effective_date=$3::date`,
						s.Instance, id, legacyDay, n.ID).Scan(&unique)
					if e != nil {
						return e
					}
					if unique {
						out.ResolvedAwardID = n.ID
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return c.AwardSelection{}, err
	}
	return
}

func (s *Store) AwardTimeline(ctx context.Context, cred foundation.Credentials, id, selected string) (out c.PayTimeline, err error) {
	if !foundation.ValidID(id) || selected != "" && !foundation.ValidID(selected) {
		return out, unavailable()
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		out = c.PayTimeline{Assignment: id, Dates: []c.AwardDate{}, PolicyPeriods: []c.PayPolicyPeriod{}, Actions: []string{}}
		term, rights, salaryDuty, e := s.basePayTerm(ctx, u, id, u.today, false)
		if e != nil {
			return e
		}
		out.CanReadAllowances = salaryDuty
		if out.Version, e = s.payHead(ctx, u, id); e != nil {
			return e
		}
		nodes, e := s.awardNodes(ctx, u, id)
		if e != nil {
			return e
		}
		out.Actions = awardActions(rights, len(nodes), !term.Cancelled)
		var chosen *awardNode
		for i := range nodes {
			n := &nodes[i]
			if !n.visible(term) {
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
		if rights.CanRead("history") {
			out.Actions = append(out.Actions, originalActions(rights, award.adoption.Basis.PlanID)...)
		}
		current, e := s.awardDetails(ctx, u, award, false, salaryDuty)
		if e != nil {
			return e
		}
		out.Current = &current
		period := foundation.Period{From: max(chosen.Day, term.From), Until: chosen.until}
		cutPeriod(&period, term.Until)
		out.From, out.EndInclusive = period.From, endInclusive(period.Until)
		out.Future = period.From > u.today
		visibility, e := u.awardVisibility(ctx, &award.adoption, false)
		if e != nil || !has(visibility.plans, "effectiveDate") {
			return e
		}
		out.PolicyPeriods, e = s.awardPolicyPeriods(ctx, u, term, period, award.adoption.Basis.PlanID, visibility)
		return e
	})
	if err != nil {
		return c.PayTimeline{}, err
	}
	return
}

// Establish business eligibility before consulting the one applicable
// form permission. An expired first-award duty cannot affect an adjustment.
func awardActions(rights access.BasePayRights, count int, active bool) []string {
	actions := []string{}
	if !active {
		return actions
	}
	if count == 0 {
		if rights.MayWrite("first", true, awardWriteFields("first", c.ConfirmAward{})...) {
			actions = append(actions, "FIRST")
		}
	} else if rights.MayWrite("adjust", true, awardWriteFields("adjust", c.ConfirmAward{})...) {
		actions = append(actions, "ADJUST")
	}
	return actions
}

// The caller has already checked history on the selected original.
func originalActions(rights access.BasePayRights, originalPlan string) []string {
	var actions []string
	if rights.Write("correct", originalPlan, false) {
		actions = append(actions, "CORRECT")
	}
	if rights.Write("withdraw", originalPlan, false, "note") {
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
		term, _, _, e := s.basePayTerm(ctx, u, assignment.Assignment, day, false)
		if e != nil {
			return nil, e
		}
		next := policyWindow{Period: foundation.Period{From: day, Until: period.Until}, showRate: has(v.plans, "rates")}
		cutPeriod(&next.Period, term.NextChange)
		source, e := s.awardBasisAt(ctx, u, term, day, plan, false, &next, nil)
		if e != nil {
			return nil, e
		}
		if next.restricted {
			// Boundaries of an unreadable prerequisite cannot identify intervals on this award.
			return []c.PayPolicyPeriod{}, nil
		}
		part := c.PayPolicyPeriod{From: day, EndInclusive: endInclusive(next.Until), RateUnavailable: source != nil && next.rateUnavailable}
		if source != nil {
			visible, err := u.awardVisibility(ctx, source, false)
			if err != nil {
				return nil, err
			}
			if !has(visible.plans, "effectiveDate") {
				return []c.PayPolicyPeriod{}, nil
			}
			part.Basis = visible.project(source)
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
