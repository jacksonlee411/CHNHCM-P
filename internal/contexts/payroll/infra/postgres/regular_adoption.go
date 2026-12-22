package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"slices"
)

// A ledger or payment consumer can already hold a downstream lock. Do not
// wait behind an earlier payroll writer in that case. Acquire the same keys
// as configuration and term writers before observing any mutable source.
func (s *Store) protectEarnings(ctx context.Context, u *unit, trials []p.Trial) error {
	ids := make([]string, 0, len(trials))
	for _, trial := range trials {
		ids = append(ids, trial.Assignment)
	}
	slices.Sort(ids)
	keys := []string{"payroll/config/" + s.Instance}
	for _, id := range slices.Compact(ids) {
		keys = append(keys, "base-pay/term/"+s.Instance+"/"+id)
	}
	for _, key := range keys {
		var acquired bool
		if err := u.tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock_shared(hashtextextended($1,0))", key).Scan(&acquired); err != nil {
			return err
		}
		if !acquired {
			return localDecision{f.Fail(409, "M10_INCOME_BUSY", "工资依据正在变更，请稍后重试")}
		}
	}
	// The original was loaded before acquiring the term locks. Cancellation
	// might have committed in between, so re-read every mutable trial status.
	for i := range trials {
		if err := u.tx.QueryRow(ctx, "SELECT status FROM payroll.trial WHERE instance_id=$1 AND id=$2", s.Instance, trials[i].ID).Scan(&trials[i].Status); err != nil {
			return err
		}
	}
	return nil
}

// Later independent ADDs in the same period do not invalidate a sealed
// installment. Check each source actually used, without requiring source
// browsing permissions or replaying a different installment as the original.
func (s *Store) checkEarnedSources(ctx context.Context, u *unit, t p.Trial) error {
	var invalid error
	absence, err := s.worktimeHead(ctx, u, t.Assignment, t.Month, "absence")
	if err != nil {
		return err
	}
	if absence.Revision != t.AbsenceRevision {
		depends, e := s.trialUsesAbsence(ctx, &t)
		if e != nil {
			return e
		}
		if depends {
			invalid = incomeSourceChanged()
		}
	}
	span := monthPeriod(t.Month)
	var changed bool
	err = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.once_input_current i
 WHERE i.instance_id=$1 AND i.assignment_id=$2 AND NOT i.withdrawn AND i.applies && daterange($3::date,$4::date,'[)')
 AND (i.directive<>'ADD' OR i.period_id<>$5 OR i.amount IS NULL OR i.amount<=0 OR i.rate IS NOT NULL OR i.units IS NOT NULL))`, s.Instance, t.Assignment, span.From, span.Until, t.PeriodID).Scan(&changed)
	if err != nil {
		return err
	}
	if changed {
		invalid = incomeSourceChanged()
	}
	costs, err := s.benefitCosts(ctx, u, t.Assignment, t.Month)
	if err != nil {
		return err
	}
	for _, cost := range costs {
		if !slices.ContainsFunc(t.Lines, func(l p.Line) bool { return l.Benefit != nil && l.Benefit.Cost == cost.Cost }) {
			invalid = incomeSourceChanged()
		}
	}
	var programs []string
	for _, l := range t.Lines {
		if l.Calculation != nil {
			programs = append(programs, l.Calculation.ProgramRevision)
		}
	}
	for _, d := range t.CalculationDecisions {
		programs = append(programs, d.ProgramRevision)
	}
	head, err := s.Feed.DeliveryHead(ctx, t.Assignment)
	if err != nil {
		return err
	}
	if head < t.Watermark {
		return f.Fail(409, "M10_INCOME_SOURCE", "无法核对工资采用依据")
	}
	for seq := head; seq > t.Watermark; seq-- {
		row, err := s.Feed.DeliveryAt(ctx, t.Assignment, seq)
		if err != nil {
			return err
		}
		if !row.Period.Valid() {
			return f.Fail(409, "M10_INCOME_SOURCE", "无法核对工资采用依据")
		}
		if row.Period.Overlaps(monthPeriod(t.Month)) {
			invalid = incomeSourceChanged()
		}
	}
	for _, part := range t.Attributions {
		var valid bool
		err = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.membership_period m
 JOIN payroll.group_period g ON g.instance_id=m.instance_id AND g.group_id=$4 AND g.revision=$5
 JOIN payroll.member_calendar c ON c.instance_id=g.instance_id AND c.group_id=g.group_id AND c.period_id=$6 AND c.run_type='REGULAR'
 JOIN LATERAL (SELECT r.revision,r.deleted FROM payroll.calendar_revision r WHERE r.instance_id=c.instance_id AND r.calendar_id=c.id ORDER BY r.ordinal DESC LIMIT 1) cal ON NOT cal.deleted AND cal.revision=$7
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.purpose='REGULAR' AND m.revision=$3
 AND m.period @> daterange($8::date,$9::date,'[)') AND g.period @> daterange($8::date,$9::date,'[)')
 AND EXISTS(SELECT FROM payroll.definition_period d WHERE d.instance_id=g.instance_id AND d.id=g.definition_id AND d.revision=$10
 AND d.period @> daterange($8::date,$9::date,'[)'))
 AND NOT EXISTS(SELECT FROM payroll.calculation_program p JOIN payroll.calculation_program_period r ON (r.instance_id,r.program_id)=(p.instance_id,p.id)
 WHERE p.instance_id=g.instance_id AND p.definition_id=g.definition_id AND r.period && daterange($8::date,$9::date,'[)')
 AND NOT r.revision=ANY(coalesce($11::uuid[],'{}'))))`, s.Instance, t.Assignment, part.Membership, part.Group, part.GroupRevision, t.PeriodID, part.CalendarRevision, part.From, part.Until, part.DefinitionRevision, programs).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			invalid = incomeSourceChanged()
		}
	}
	checkRule := func(rev string, span f.Period) error {
		var valid bool
		err := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.calculation_program_period WHERE instance_id=$1 AND revision=$2 AND period @> daterange($3::date,$4::date,'[)'))", s.Instance, rev, span.From, span.Until).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			invalid = incomeSourceChanged()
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
				invalid = incomeSourceChanged()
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
					invalid = incomeSourceChanged()
				}
			}
		default:
			mappings, err := s.mappings(ctx, u, line.Component)
			if err != nil {
				return err
			}
			original := mappingAt(mappings, line.From)
			if original == nil || original.Revision != line.Mapping.Revision || slices.ContainsFunc(mappings, func(m p.Mapping) bool { return line.From < m.From && m.From < line.Until }) {
				invalid = incomeSourceChanged()
			}
		}
	}
	return invalid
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
	var today string
	if err = tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); err != nil {
		return false, err
	}
	u := &unit{guard: g, action: "settlement", tx: tx, subject: g.Principal().ID, enterprise: ent.ID, today: today}
	u.access.Read = true
	_, err = s.authorizedResult(ctx, u, id, "payment.reconcile")
	if IsResultHidden(err) {
		return false, nil
	}
	return err == nil, err
}

func incomeSourceChanged() error {
	return localDecision{f.Fail(409, "M10_INCOME_CHANGED", "工资采用依据已变化")}
}

// IsIncomeBusy is issued by protectEarnings on a failed try-lock.
func IsIncomeBusy(err error) bool { return localCode(err) == "M10_INCOME_BUSY" }

// IsIncomeSourceChanged applies only to the result of CheckIncomeAdoption.
func IsIncomeSourceChanged(err error) bool {
	return localCode(err) == "M10_INCOME_CHANGED"
}
