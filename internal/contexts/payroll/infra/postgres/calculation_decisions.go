package postgres

import (
	"context"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (c *configuredTrial) recordDecisions(window trialProgramWindow, element p.CalculationElement, actions d.InputApplication, applies bool) error {
	for _, member := range window.parts {
		element := window.elementLabel(member, element)
		adoptedAmountAffected := slices.ContainsFunc(c.adopted, func(line p.Line) bool {
			return usesAdoptedComponent(line, element, []memberWindow{member})
		})
		if slices.Contains(member.basis.Calendar.ExcludedElements, element.ID) {
			c.appendDecision(element, member, member.span, "CALENDAR_EXCLUDED", d.InputOccurrence{}, adoptedAmountAffected)
		} else {
			eligible, err := c.calculationEligibility(member, element, "")
			if err != nil {
				return err
			}
			for _, span := range member.span.Split(eligibilityCuts(eligible)) {
				switch {
				case !includesCalculationDay(eligible, span.From):
					c.appendDecision(element, member, span, "INELIGIBLE", d.InputOccurrence{}, adoptedAmountAffected)
				case !applies:
					c.appendDecision(element, member, span, "GENERATION_EXCLUDED", d.InputOccurrence{}, adoptedAmountAffected)
				}
			}
		}
		for _, stop := range actions.Stops {
			if member.span.Overlaps(stop.Window) {
				part := f.Period{From: max(member.span.From, stop.Window.From), Until: min(member.span.Until, stop.Window.Until)}
				c.appendDecision(element, member, part, "STOPPED", stop, false)
			}
		}
		for _, input := range actions.Applied {
			switch input.Directive {
			case d.OverrideInput:
				if member.span.Overlaps(input.Window) {
					part := f.Period{From: max(member.span.From, input.Window.From), Until: min(member.span.Until, input.Window.Until)}
					c.appendDecision(element, member, part, "OVERRIDDEN", input, false)
				}
			case d.ZeroInput:
				if member.span.Includes(input.BusinessAt) {
					c.appendDecision(element, member, dayPeriod(input.BusinessAt), "ZERO", input, false)
				}
			}
		}
	}
	return nil
}

func (c *configuredTrial) appendDecision(element p.CalculationElement, member memberWindow, period f.Period, outcome string, input d.InputOccurrence, adoptedAmountAffected bool) {
	group, cal := member.basis.Group, member.basis.Calendar
	c.trial.CalculationDecisions = append(c.trial.CalculationDecisions, p.CalculationDecision{
		Period: period, Outcome: outcome, ProgramRevision: member.calculationRevision, Element: element.ID,
		ResultItem: element.Code, ResultName: element.Name, Calendar: cal.ID, CalendarRevision: cal.Revision,
		Payer: group.Employer, Definition: group.Definition, Group: group.ID, GroupRevision: group.Revision,
		Input: input.ID, InputRevision: input.Revision, AdoptedAmountAffected: adoptedAmountAffected,
	})
}

func (s *Store) storeCalculationDecisions(ctx context.Context, u *unit, trial p.Trial) error {
	if len(trial.CalculationDecisions) == 0 {
		return nil
	}
	var batch pgx.Batch
	for i, decision := range trial.CalculationDecisions {
		batch.Queue(`INSERT INTO payroll.trial_calculation_decision
(instance_id,trial_id,position,period,program_revision,element_id,group_revision,calendar_revision,input_revision,outcome,adopted_amount_affected)
VALUES ($1,$2,$3,daterange($4::date,$5::date,'[)'),$6,$7,$8,$9,nullif($10,'')::uuid,$11,$12)`,
			s.Instance, trial.ID, i+1, decision.From, decision.Until, decision.ProgramRevision, decision.Element,
			decision.GroupRevision, decision.CalendarRevision, decision.InputRevision, decision.Outcome, decision.AdoptedAmountAffected)
	}
	return u.tx.SendBatch(ctx, &batch).Close()
}

func (s *Store) projectCalculationDecisions(ctx context.Context, u *unit, trial *p.Trial) error {
	visible := trial.CalculationDecisions[:0]
	for _, value := range trial.CalculationDecisions {
		span := InputPolicyScope{
			Period: value.Period, PayrollAttribution: a.PayrollAttribution{Payer: value.Payer, Definition: value.Definition, Group: value.Group},
		}
		allowed, err := s.readCalculationAttribution(ctx, u, value.ProgramRevision, span)
		if err != nil {
			return err
		}
		if !allowed {
			continue
		}
		if value.InputRevision != "" {
			allowed, err = s.readCalculationInput(ctx, u, value.Input, value.InputRevision)
			if err != nil {
				return err
			}
			if !allowed {
				continue
			}
		}
		value.AdoptedAmountAffected = false
		visible = append(visible, value)
	}
	trial.CalculationDecisions = visible
	return nil
}
