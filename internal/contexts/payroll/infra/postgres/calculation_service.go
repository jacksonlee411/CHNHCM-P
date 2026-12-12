package postgres

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type CalculationPolicyFact struct {
	Program     p.CalculationProgram
	PayerOption *p.PayerCalculationOption
	Definition  *CalculationDefinitionTarget
	Scope       []InputPolicyScope
}

type CalculationDefinitionTarget struct {
	ID, BusinessAt, Until string
}

type CalculationPolicy func(context.Context, a.Guard, string, string, string, CalculationPolicyFact, *CalculationPolicyFact, []string) (a.Decision, error)

func (s *Store) allowCalculationProgram(ctx context.Context, u *unit, operation string, next p.CalculationProgram, previous *p.CalculationProgram, fields []string) error {
	if s.CalculationPolicy == nil {
		return forbidden()
	}
	fact, err := s.calculationPolicyFact(ctx, u, next)
	if err != nil {
		return err
	}
	var original *CalculationPolicyFact
	if previous != nil {
		v, err := s.calculationPolicyFact(ctx, u, *previous)
		if err != nil {
			return err
		}
		original = &v
	}
	return s.requireCalculationPolicy(ctx, u, operation, fact, original, fields)
}

func (s *Store) requireCalculationPolicy(ctx context.Context, u *unit, operation string, fact CalculationPolicyFact, original *CalculationPolicyFact, fields []string) error {
	if s.CalculationPolicy == nil {
		return forbidden()
	}
	decision, err := s.CalculationPolicy(ctx, u.guard, s.Instance, u.enterprise, operation, fact, original, fields)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return forbidden()
	}
	return nil
}

func (s *Store) calculationPolicyFact(ctx context.Context, u *unit, program p.CalculationProgram) (CalculationPolicyFact, error) {
	out := CalculationPolicyFact{Program: program}
	until, err := s.calculationRuleEnd(ctx, u, program)
	if err != nil {
		return out, err
	}
	out.Scope, err = s.calculationScopes(ctx, u, program.Definition, program.From, until)
	return out, err
}

func (s *Store) calculationScopes(ctx context.Context, u *unit, definition, from, until string) ([]InputPolicyScope, error) {
	rows, err := u.tx.Query(ctx, `SELECT g.employer_id::text,d.id::text,g.group_id::text,greatest(lower(g.period),$3::date)::text,
coalesce(upper(g.period * daterange($3::date,nullif($4,'')::date,'[)'))::text,'') FROM payroll.group_period g
JOIN payroll.pay_definition d ON (g.instance_id,g.definition_revision)=(d.instance_id,d.revision)
WHERE g.instance_id=$1 AND d.id=$2 AND g.period && daterange($3::date,nullif($4,'')::date,'[)')
ORDER BY g.group_id,lower(g.period)`, s.Instance, definition, from, until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCalculationScope)
}

func scanCalculationScope(row pgx.CollectableRow) (scope InputPolicyScope, err error) {
	err = row.Scan(&scope.Payer, &scope.Definition, &scope.Group, &scope.From, &scope.Until)
	return
}

func (s *Store) calculationRuleEnd(ctx context.Context, u *unit, program p.CalculationProgram) (until string, err error) {
	if program.ID == "" {
		return "", nil
	}
	err = u.tx.QueryRow(ctx, `SELECT coalesce(min(lower(period))::text,'') FROM payroll.calculation_program_period
WHERE instance_id=$1 AND program_id=$2 AND lower(period)>$3::date`, s.Instance, program.ID, program.From).Scan(&until)
	return
}

func (s *Store) CalculationPrograms(ctx context.Context, cred f.Credentials, definition, day string) ([]p.CalculationProgram, error) {
	if !f.ValidID(definition) || day != "" && !f.ValidDate(day) {
		return nil, field("definitionId", "请选择实际工资定义及业务日")
	}
	out := []p.CalculationProgram{}
	err := s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		if day == "" {
			day = u.today
		}
		program, err := s.readCalculationDefinition(ctx, u, definition, day)
		if hidden(err) {
			return missing()
		}
		if err != nil {
			return err
		}
		if program.Revision != "" {
			program.Until, err = s.calculationRuleEnd(ctx, u, program)
			if err != nil {
				return err
			}
			if err := s.filterRulePredecessor(ctx, u, &program); err != nil {
				return err
			}
			out = append(out, program)
		}
		return nil
	})
	return out, err
}

func (s *Store) CalculationProgramRevision(ctx context.Context, cred f.Credentials, id, revision string) (out p.CalculationProgram, err error) {
	if !f.ValidID(id) || !f.ValidID(revision) {
		return out, missing()
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		var err error
		out, err = s.readRuleOriginal(ctx, u, id, revision)
		if err == nil {
			err = s.filterRulePredecessor(ctx, u, &out)
		}
		if hidden(err) {
			return missing()
		}
		return err
	})
	return
}

func (s *Store) calculationProgramOriginal(ctx context.Context, u *unit, id, revision string) (p.CalculationProgram, error) {
	out, err := scanCalculationProgram(u.tx.QueryRow(ctx, `SELECT `+calculationProgramIdentity+`
FROM payroll.calculation_program p JOIN payroll.calculation_program_revision r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND p.id=$2 AND r.revision=$3`, s.Instance, id, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, missing()
	}
	if err != nil {
		return out, err
	}
	err = s.loadCalculationProgram(ctx, u, &out)
	return out, err
}

func (s *Store) validateCalculationSources(ctx context.Context, u *unit, data p.CalculationProgramData, until string, prior *p.CalculationProgram) error {
	var selectable map[string]bool
	unproven := make(map[string]bool)
	for _, item := range data.Elements {
		if item.SourceComponent == "" {
			continue
		}
		span := f.Period{From: data.From, Until: until}
		retained := prior != nil && slices.ContainsFunc(prior.Elements, func(old p.CalculationElement) bool {
			return item.ID == old.ID && item.SourceComponent == old.SourceComponent
		})
		if !retained {
			if selectable == nil {
				rows, err := s.Feed.RuleSources(ctx, u.enterprise, span)
				if err != nil {
					return err
				}
				selectable = make(map[string]bool, len(rows))
				for _, row := range rows {
					selectable[row.ID] = true
				}
			}
			if !selectable[item.SourceComponent] {
				return field("sourceComponentId", "请选择本次生效期间可用的工资或个人待遇组成项")
			}
		}
		frequencies, err := s.Feed.RecurringPayFrequencies(ctx, u.enterprise, item.SourceComponent, span)
		if err != nil {
			return err
		}
		unproven[item.ID] = len(frequencies) == 0 || slices.Contains(frequencies, "DAY")
	}
	return validateCalculationCoverage(data, unproven)
}

func (s *Store) checkRetainedRuleReferences(ctx context.Context, u *unit, prior, next p.CalculationProgram) error {
	var removed []string
	for _, item := range prior.Elements {
		if !slices.ContainsFunc(next.Elements, func(v p.CalculationElement) bool { return v.ID == item.ID }) {
			removed = append(removed, item.ID)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	until, err := s.calculationRuleEnd(ctx, u, next)
	if err != nil {
		return err
	}
	// A stop can cover the whole month even if the employee only belongs
	// to this calendar for part of it. Keep each current share separate.
	var referenced bool
	err = u.tx.QueryRow(ctx, `SELECT EXISTS (
SELECT FROM payroll.group_period g JOIN payroll.member_calendar c ON (c.instance_id,c.group_id)=(g.instance_id,g.group_id)
JOIN payroll.pay_period p ON (p.instance_id,p.id)=(c.instance_id,c.period_id)
JOIN LATERAL (SELECT revision,deleted FROM payroll.calendar_revision r WHERE (r.instance_id,r.calendar_id)=(c.instance_id,c.id)
  ORDER BY r.ordinal DESC LIMIT 1) head ON NOT head.deleted
CROSS JOIN (SELECT daterange($3::date,nullif($4,'')::date,'[)') span) effective
WHERE g.instance_id=$1 AND g.definition_id=$2 AND NOT isempty(g.period * effective.span * daterange(p.month,(p.month+interval '1 month')::date,'[)'))
AND (EXISTS (SELECT FROM payroll.calculation_calendar_exclusion e WHERE (e.instance_id,e.calendar_revision)=(c.instance_id,head.revision)
       AND e.element_id::text=ANY($5)) OR EXISTS (SELECT FROM payroll.once_input_current i WHERE (i.instance_id,i.calendar_id)=(c.instance_id,c.id)
       AND NOT i.withdrawn AND i.element_id::text=ANY($5) AND NOT isempty(i.applies * g.period * effective.span)
       AND (i.directive<>'STOP' OR EXISTS (
         SELECT FROM payroll.membership_period m JOIN payroll.membership_share s
          ON (s.instance_id,s.revision,s.group_id)=(m.instance_id,m.revision,g.group_id)
         WHERE (m.instance_id,m.assignment_id)=(i.instance_id,i.assignment_id) AND m.purpose='REGULAR'
           AND NOT isempty(m.period * i.applies * g.period * effective.span)
       )))))`, s.Instance, next.Definition, next.From, until, removed).Scan(&referenced)
	if err != nil {
		return err
	}
	if referenced {
		return conflict("待移除项目仍有当前日历排除或一次输入引用")
	}
	return nil
}

func calculationChanges(previous *p.CalculationProgram, current p.CalculationProgram) []string {
	if previous == nil {
		return []string{"ruleEffectiveDate", "ruleOrder", "ruleCalculation", "ruleRounding"}
	}
	var fields []string
	if previous.From != current.From || current.Deleted {
		fields = append(fields, "ruleEffectiveDate")
	}
	old, next := comparableRule(previous.CalculationProgramData), comparableRule(current.CalculationProgramData)
	if !reflect.DeepEqual(old.Elements, next.Elements) {
		fields = append(fields, "ruleOrder", "ruleCalculation")
	}
	if !slices.Equal(old.Rounding, next.Rounding) {
		fields = append(fields, "ruleRounding")
	}
	return fields
}

// The database retains processing and band order, but not the order in
// which months, basis references or named rounding rules were selected.
// Work on copies. The original command still supplies the receipt digest.
func comparableRule(in p.CalculationProgramData) p.CalculationProgramData {
	in.Rounding = slices.Clone(in.Rounding)
	slices.SortFunc(in.Rounding, func(a, b p.CalculationRounding) int { return cmp.Compare(a.ID, b.ID) })
	in.Elements = append([]p.CalculationElement(nil), in.Elements...)
	for i := range in.Elements {
		e := &in.Elements[i]
		e.Months = append([]int(nil), e.Months...)
		slices.Sort(e.Months)
		e.Bases = append([]p.CalculationReference(nil), e.Bases...)
		slices.SortFunc(e.Bases, func(a, b p.CalculationReference) int {
			return cmp.Or(cmp.Compare(a.Element, b.Element), cmp.Compare(a.Scope, b.Scope))
		})
		e.Bands = append([]p.CalculationBand(nil), e.Bands...)
		for j := range e.Bands {
			b := &e.Bands[j]
			compareDecimals(&b.From, &b.Until, &b.Rate)
		}
		compareDecimals(&e.Amount, &e.Rate, &e.Percent, &e.Minimum, &e.Maximum)
	}
	return in
}

func compareDecimals(fields ...*string) {
	for _, field := range fields {
		if *field != "" {
			if n, err := d.ParseCalculationDecimal(*field); err == nil {
				*field = n.RatString()
			}
		}
	}
}
