package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"slices"
	"time"
)

// Later independent ADDs in the same period do not invalidate a sealed
// installment. Check each source actually used, without requiring source
// browsing permissions or replaying a different installment as the original.
func (s *Store) checkEarnedSources(ctx context.Context, u *unit, t p.Trial) error {
	head, err := s.Feed.DeliveryHead(ctx, t.Assignment)
	if err != nil {
		return err
	}
	if head < t.Watermark {
		return notRegular()
	}
	for seq := head; seq > t.Watermark; seq-- {
		row, err := s.Feed.DeliveryAt(ctx, t.Assignment, seq)
		if err != nil {
			return err
		}
		if row.Period.Overlaps(monthPeriod(t.Month)) {
			return notRegular()
		}
	}
	for _, part := range t.Attributions {
		var valid bool
		err = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.membership_period m
 JOIN payroll.group_period g ON g.instance_id=m.instance_id AND g.group_id=$4 AND g.revision=$5
 JOIN payroll.member_calendar c ON c.instance_id=g.instance_id AND c.group_id=g.group_id AND c.period_id=$6 AND c.run_type='REGULAR'
 JOIN LATERAL (SELECT r.revision,r.deleted FROM payroll.calendar_revision r WHERE r.instance_id=c.instance_id AND r.calendar_id=c.id ORDER BY r.ordinal DESC LIMIT 1) cal ON NOT cal.deleted AND cal.revision=$7
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.purpose='REGULAR' AND m.revision=$3
 AND m.period @> daterange($8::date,$9::date,'[)') AND g.period @> daterange($8::date,$9::date,'[)'))`, s.Instance, t.Assignment, part.Membership, part.Group, part.GroupRevision, t.PeriodID, part.CalendarRevision, part.From, part.Until).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return notRegular()
		}
	}
	checkRule := func(rev string, span f.Period) error {
		var valid bool
		err := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.calculation_program_period WHERE instance_id=$1 AND revision=$2 AND period @> daterange($3::date,$4::date,'[)'))", s.Instance, rev, span.From, span.Until).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return notRegular()
		}
		return nil
	}
	for _, d := range t.CalculationDecisions {
		if err := checkRule(d.ProgramRevision, d.Period); err != nil {
			return err
		}
	}
	for _, line := range t.Lines {
		switch {
		case line.Benefit != nil:
			costs, err := s.benefitCosts(ctx, u, t.Assignment, t.Month)
			if err != nil {
				return err
			}
			expected := *line.Benefit
			expected.Adoption, expected.Receipt = "", ""
			if !slices.Contains(costs, expected) {
				return notRegular()
			}
		case line.Calculation != nil:
			c := line.Calculation
			if err := checkRule(c.ProgramRevision, line.Period); err != nil {
				return err
			}
			if c.InputRevision != "" {
				var valid bool
				err := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.once_input_current WHERE instance_id=$1 AND input_id=$2 AND revision=$3 AND NOT withdrawn)", s.Instance, c.Instance, c.InputRevision).Scan(&valid)
				if err != nil {
					return err
				}
				if !valid {
					return notRegular()
				}
			}
		default:
			mappings, err := s.mappings(ctx, u, line.Component)
			if err != nil {
				return err
			}
			original := mappingAt(mappings, line.From)
			if original == nil || original.Revision != line.Mapping.Revision || slices.ContainsFunc(mappings, func(m p.Mapping) bool { return line.From < m.From && m.From < line.Until }) {
				return notRegular()
			}
		}
	}
	return nil
}

// PaymentLink checks the entire original scope. No settlement data leaves
// payroll when the caller has only a tax role.
func (s *Store) PaymentLink(ctx context.Context, g access.Guard, id string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	ent, err := s.Enterprise.StaffingEnterprise(ctx, false)
	if err != nil {
		return false, err
	}
	d, err := g.Decide(ctx, access.Intent{Action: "payroll.read", Kind: "payroll-entry", EnterpriseID: ent.ID})
	if err != nil || !d.Allowed || !slices.Contains(d.ReadFields, "amount") {
		return false, err
	}
	u := &unit{guard: g, action: "settlement", tx: tx, subject: g.Principal().ID, enterprise: ent.ID, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}
	u.access.Read = true
	_, err = s.authorizedResult(ctx, u, id, "payment.reconcile")
	if hidden(err) {
		return false, nil
	}
	return err == nil, err
}
