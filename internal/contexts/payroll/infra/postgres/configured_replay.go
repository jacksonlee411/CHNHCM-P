package postgres

import (
	"context"
	"math/big"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type configuredOriginalRule struct {
	d.CalculationRule
	item p.CalculationElement
}

func (s *Store) authorizeCurrentCalculation(ctx context.Context, definition string, original f.Period, revision, input, inputRevision string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var current bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payroll.calculation_program p
JOIN payroll.calculation_program_period r ON (r.instance_id,r.program_id)=(p.instance_id,p.id)
WHERE p.instance_id=$1 AND p.definition_id=$2 AND r.revision=$3 AND r.period @> daterange($4::date,$5::date,'[)'))
AND ($6='' OR EXISTS (SELECT 1 FROM payroll.once_input_current i WHERE i.instance_id=$1 AND NOT i.withdrawn
AND i.revision=nullif($6,'')::uuid AND i.input_id=nullif($7,'')::uuid))`, s.Instance, definition,
		revision, original.From, original.Until, inputRevision, input).Scan(&current)
	if err != nil {
		return err
	}
	if !current {
		return missing()
	}
	return nil
}

func inputInstance(original *p.CalculationOriginal) string {
	if original.InputRevision != "" {
		return original.Instance
	}
	return ""
}

func (s *Store) originalCalculationRules(ctx context.Context, u *unit, revision string) (map[string]configuredOriginalRule, error) {
	program, err := scanCalculationProgram(u.tx.QueryRow(ctx, `SELECT `+calculationProgramIdentity+`
FROM payroll.calculation_program p JOIN payroll.calculation_program_revision r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND r.revision=$2`, s.Instance, revision))
	if err != nil {
		return nil, err
	}
	if err = s.loadCalculationProgram(ctx, u, &program); err != nil {
		return nil, err
	}
	rules, err := compileCalculationProgram(program.CalculationProgramData)
	if err != nil {
		return nil, err
	}
	result := make(map[string]configuredOriginalRule, len(rules))
	for i, rule := range rules {
		result[rule.Element] = configuredOriginalRule{CalculationRule: rule, item: program.Elements[i]}
	}
	return result, nil
}

func (s *Store) verifyConfiguredOriginal(ctx context.Context, u *unit, trial p.Trial) error {
	type originalGroup struct {
		policy *d.Rounding
		lines  []p.Line
		values []*big.Rat
	}
	programs := map[string]map[string]configuredOriginalRule{}
	groups := map[[3]string]*originalGroup{}
	for _, line := range trial.Lines {
		trace := line.Calculation
		if trace == nil {
			continue
		}
		rules, found := programs[trace.ProgramRevision]
		if !found {
			var err error
			rules, err = s.originalCalculationRules(ctx, u, trace.ProgramRevision)
			if err != nil {
				return err
			}
			programs[trace.ProgramRevision] = rules
		}
		rule, found := rules[trace.Element]
		if !found || rule.item.Code != line.ResultItem || line.Member == nil {
			return conflict("工资原行与处理列表的原件不符")
		}
		if trace.InputRevision != "" {
			if err := s.verifyOnceInputOriginal(ctx, u, line, rule.item.Unit); err != nil {
				return err
			}
			continue
		}
		if rule.Method == d.AdoptedAmount {
			if line.Adoption == "" || line.Component != rule.item.SourceComponent || trace.Instance != adoptedInstance(line.Award) {
				return conflict("工资行缺少已核来源的原采用")
			}
			continue
		}
		basis, err := originalCalculationBasis(*trace)
		if err != nil {
			return err
		}
		// A full-period reference may carry an exact dated allocation in
		// PartBasis. Verify the original full value still permits that
		// allocation. Older traces without a part use the original coverage.
		replay := rule.CalculationRule
		if rule.item.Proration == "NONE" && basis.PartAmount != nil && needsUnroundedBasis(replay) {
			for _, ref := range rule.Bases {
				if ref.Scope == d.FullPeriodBasis {
					replay, _ = replay.UnchangedPercentage(basis.FullAmount)
					break
				}
			}
		}
		value, err := replay.Evaluate(basis)
		if err != nil || !matchesOriginalAmount(value, trace.Unrounded) {
			return conflict("工资规则的原中间量与重演不符")
		}
		key := [3]string{trace.Element, trace.Instance, line.Member.Calendar.ID}
		if groups[key] == nil {
			groups[key] = &originalGroup{policy: rule.Rounding}
		}
		groups[key].values = append(groups[key].values, value)
		groups[key].lines = append(groups[key].lines, line)
	}
	for _, group := range groups {
		values, err := d.RoundCalculationSlices(group.policy, group.values)
		if err != nil {
			return err
		}
		for i, value := range values {
			line := group.lines[i]
			share, ok := new(big.Rat).SetString(line.Member.Percent)
			if !ok {
				return conflict("原采用分配比例不可读")
			}
			value.Mul(value, share).Quo(value, big.NewRat(100, 1))
			if !matchesOriginalAmount(value, line.Exact) {
				return conflict("原计薪规则金额与重演不符")
			}
		}
	}
	for _, reason := range trial.CalculationDecisions {
		if reason.InputRevision == "" {
			continue
		}
		input, err := s.onceInputRecord(ctx, u, reason.Input, reason.InputRevision)
		if err != nil {
			return err
		}
		directive := map[string]string{"STOPPED": "STOP", "OVERRIDDEN": "OVERRIDE", "ZERO": "ZERO"}[reason.Outcome]
		if input.Withdrawn || input.Directive != directive || input.Target.Assignment != trial.Assignment || input.Target.Period != trial.PeriodID ||
			input.Target.Calendar != reason.Calendar || input.Target.Element != reason.Element || !input.window.Overlaps(reason.Period) {
			return conflict("计薪判断与当次输入原件不符")
		}
	}
	return nil
}

func (s *Store) verifyOnceInputOriginal(ctx context.Context, u *unit, line p.Line, unit string) error {
	original, err := s.onceInputRecord(ctx, u, line.Calculation.Instance, line.Calculation.InputRevision)
	if err != nil {
		return err
	}
	if original.Withdrawn || original.Target.Calendar != line.Member.Calendar.ID || original.Target.Element != line.Calculation.Element || original.Target.BusinessAt != line.From {
		return conflict("原计薪输入与试算原行不符")
	}
	var input d.InputValue
	if original.Value != nil {
		input = d.InputValue(*original.Value)
	}
	amount, err := d.InputDirective(original.Directive).Value(input, unit)
	if err != nil || !matchesOriginalAmount(amount, line.Exact) || !matchesOriginalAmount(amount, line.Calculation.Unrounded) {
		return conflict("原计薪输入金额与重演不符")
	}
	return nil
}

func originalCalculationBasis(trace p.CalculationOriginal) (basis d.CalculationBasis, err error) {
	for _, value := range []struct {
		text string
		into **big.Rat
	}{
		{trace.FullQuantity, &basis.FullQuantity}, {trace.Quantity, &basis.Quantity},
		{trace.FullBasis, &basis.FullAmount}, {trace.PartBasis, &basis.PartAmount}, {trace.Coverage, &basis.Coverage},
	} {
		if value.text == "" {
			continue
		}
		parsed, ok := new(big.Rat).SetString(value.text)
		if !ok {
			return basis, conflict("工资原计算依据不可读")
		}
		*value.into = parsed
	}
	return basis, nil
}

func matchesOriginalAmount(amount *big.Rat, reference string) bool {
	original, ok := new(big.Rat).SetString(reference)
	return ok && amount != nil && amount.Cmp(original) == 0
}
