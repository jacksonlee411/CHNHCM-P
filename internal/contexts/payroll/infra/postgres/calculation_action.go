package postgres

import (
	"context"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The head orders registrations. Only the effective timeline identifies the
// selected row and the record that would resume after a deletion.
type ruleActionTarget struct {
	id, head          string
	current, restored *p.CalculationProgram
}

func (t ruleActionTarget) checkAction(in p.CalculationProgramCommand) error {
	if (t.id == "") != (in.Action == "create") {
		return conflict("该工资定义的处理列表已变化，请重新读取")
	}
	switch in.Action {
	case "insert":
		if t.current != nil && t.current.From == in.From {
			return conflict("该生效日已有记录，请选择其他日期")
		}
	case "correct", "delete":
		if t.current == nil || t.current.From != in.From || t.current.Revision != in.SourceRevision {
			return conflict("所选记录与生效日或原修订不符，请重新读取")
		}
	}
	return nil
}

func (s *Store) ruleActionTarget(ctx context.Context, u *unit, in p.CalculationProgramCommand) (t ruleActionTarget, err error) {
	t.id, t.head, err = s.calculationProgramHead(ctx, u, in.Definition)
	if err != nil {
		return t, err
	}
	if t.id == "" {
		return t, s.allowCalculationDefinition(ctx, u, "maintain-definition", in.Definition, in.From, "")
	}
	if in.ID != "" && in.ID != t.id {
		return t, missing()
	}
	prior, active, err := s.calculationProgramAt(ctx, u, in.Definition, in.From)
	if err != nil {
		return t, err
	}
	if active {
		if err = s.allowCalculationProgram(ctx, u, "read", prior, nil, nil); err != nil {
			return t, err
		}
		t.current = &prior
	}
	for _, revision := range []string{t.head, in.SourceRevision} {
		if revision == "" || revision == prior.Revision {
			continue
		}
		if _, err = s.readRuleOriginal(ctx, u, t.id, revision); err != nil {
			return t, err
		}
	}
	proposed := p.CalculationProgram{ID: t.id, Deleted: in.Action == "delete", CalculationProgramData: in.CalculationProgramData}
	if proposed.Deleted {
		proposed.Elements, proposed.Rounding = nil, nil
	}
	if !proposed.Deleted {
		// The create preview guard checks both read and maintenance over
		// every affected span. Program maintenance alone only checks writes.
		until, err := s.calculationRuleEnd(ctx, u, proposed)
		if err != nil {
			return t, err
		}
		if err = s.allowCalculationDefinition(ctx, u, "maintain-definition", in.Definition, in.From, until); err != nil {
			return t, err
		}
	}
	if !active {
		// There is already a stable program (future row or deletion head).
		// With no row covering this gap, verify each actual group on its
		// first affected day before checking the write across the whole gap.
		fact, err := s.calculationPolicyFact(ctx, u, proposed)
		if err != nil {
			return t, err
		}
		days := map[string]bool{}
		for _, span := range fact.Scope {
			if days[span.From] {
				continue
			}
			days[span.From] = true
			if err = s.allowCalculationDefinition(ctx, u, "read-definition", in.Definition, span.From, dayPeriod(span.From).Until); err != nil {
				return t, err
			}
		}
	}
	if err = s.allowCalculationProgram(ctx, u, "maintain", proposed, t.current, calculationChanges(t.current, proposed)); err != nil {
		return t, err
	}
	if proposed.Deleted && active && prior.From == in.From {
		var start string
		err = u.tx.QueryRow(ctx, `SELECT coalesce(max(lower(period))::text,'') FROM payroll.calculation_program_period
WHERE instance_id=$1 AND program_id=$2 AND lower(period)<$3::date`, s.Instance, t.id, in.From).Scan(&start)
		if err != nil {
			return t, err
		}
		if start != "" {
			resume, ok, err := s.calculationProgramAt(ctx, u, in.Definition, start)
			if err != nil {
				return t, err
			}
			if !ok {
				return t, missing()
			}
			if err = s.allowCalculationProgram(ctx, u, "read", resume, nil, nil); err != nil {
				return t, err
			}
			if err = s.allowCalculationProgram(ctx, u, "maintain", proposed, &resume, []string{"ruleEffectiveDate"}); err != nil {
				return t, err
			}
			t.restored = &resume
		}
	}
	return t, nil
}

func (s *Store) prepareCalculationProgram(ctx context.Context, u *unit, in p.CalculationProgramCommand) (out p.CalculationProgram, err error) {
	if !f.ValidDate(in.From) {
		return out, field("from", "请填写实际生效日")
	}
	if err = validateRuleAction(in.Action, in.SourceRevision); err != nil {
		return out, err
	}
	if in.LegacyDelete != nil || !f.ValidID(in.Definition) || in.Action == "create" && (in.ID != "" || in.Expected != "") ||
		in.Action != "create" && (!f.ValidID(in.ID) || !f.ValidID(in.Expected)) {
		return out, invalid("请选择实际工资定义、办理动作和相应版本")
	}
	target, err := s.ruleActionTarget(ctx, u, in)
	if err != nil {
		return out, err
	}
	if err = target.checkAction(in); err != nil {
		return out, err
	}
	if target.head != in.Expected {
		return out, conflict("工资处理列表已变化，请重新读取")
	}
	if _, err = s.resolveDefinition(ctx, u, in.Definition, in.From); err != nil {
		return out, err
	}
	out = p.CalculationProgram{ID: target.id, Revision: f.NewID(), Predecessor: target.head, Deleted: in.Action == "delete", CalculationProgramData: in.CalculationProgramData}
	if out.ID == "" {
		out.ID = f.NewID()
		if err = s.allowCalculationProgram(ctx, u, "maintain", out, nil, calculationChanges(nil, out)); err != nil {
			return out, err
		}
	}
	if out.Deleted {
		out.SourceRevision, out.Operator = target.current.Revision, u.subject
		out.Elements, out.Rounding = nil, nil
	} else {
		for _, item := range out.Elements {
			if item.Unit != "" && strings.TrimSpace(item.Unit) == "" {
				return out, field("unit", "请填写可辨认的计量单位，或清空可选单位")
			}
		}
		if _, err = compileCalculationProgram(out.CalculationProgramData); err != nil {
			return out, err
		}
	}
	out.Until, err = s.calculationRuleEnd(ctx, u, out)
	if err != nil {
		return out, err
	}
	prior := target.current
	effective := out.CalculationProgramData
	if target.restored != nil {
		prior = target.restored
		effective = target.restored.CalculationProgramData
		effective.From = out.From
	}
	if err = s.validateCalculationSources(ctx, u, effective, out.Until, prior); err != nil {
		return out, err
	}
	if in.Action == "correct" && len(calculationChanges(target.current, out)) == 0 {
		return out, conflict("工资处理列表没有变化，请修改后再保存")
	}
	if target.current != nil {
		replacement := out
		if target.restored != nil {
			replacement.Elements = target.restored.Elements
		}
		err = s.checkRetainedRuleReferences(ctx, u, *target.current, replacement)
	}
	return
}
