package postgres

import (
	"context"
	"errors"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) calculationProgramHead(ctx context.Context, u *unit, definition string) (id, revision string, err error) {
	err = u.tx.QueryRow(ctx, `SELECT p.id::text,r.revision::text FROM payroll.calculation_program p
JOIN LATERAL (SELECT revision FROM payroll.calculation_program_revision
WHERE instance_id=p.instance_id AND program_id=p.id ORDER BY ordinal DESC LIMIT 1) r ON true
WHERE p.instance_id=$1 AND p.definition_id=$2`, s.Instance, definition).Scan(&id, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return
}

func (s *Store) CalculationDefinitionOptions(ctx context.Context, cred f.Credentials, query p.CalculationDefinitionQuery) (out p.CalculationDefinitionOptions, err error) {
	day := query.BusinessAt
	if day != "" && !f.ValidDate(day) {
		return out, field("businessAt", "请选择实际业务日")
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		if day == "" {
			day = u.today
		}
		rows, err := u.tx.Query(ctx, `SELECT d.id::text,d.code,d.name FROM payroll.definition_period d
WHERE d.instance_id=$1 AND d.period @> $2::date AND EXISTS (
	SELECT FROM payroll.group_period g WHERE (g.instance_id,g.definition_id)=(d.instance_id,d.id) AND g.period @> $2::date
) ORDER BY d.code,d.id`, s.Instance, day)
		if err != nil {
			return err
		}
		definitions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v p.CalculationDefinitionOption, err error) {
			err = row.Scan(&v.Definition, &v.Code, &v.Name)
			return
		})
		if err != nil {
			return err
		}
		items := make([]p.CalculationDefinitionOption, 0, len(definitions))
		search := strings.ToLower(strings.TrimSpace(query.Search))
		for _, def := range definitions {
			err := s.allowCalculationDefinition(ctx, u, "read-definition", def.Definition, day, dayPeriod(day).Until)
			if hidden(err) {
				continue
			}
			if err != nil {
				return err
			}
			if strings.Contains(strings.ToLower(def.Name), search) || strings.Contains(strings.ToLower(def.Code), search) {
				items = append(items, def)
			}
		}
		out.Total = len(items)
		out.Items, out.Page = inputPage(items, query.Page, query.Size)
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) readCalculationDefinition(ctx context.Context, u *unit, definition, day string) (p.CalculationProgram, error) {
	current, found, err := s.calculationProgramAt(ctx, u, definition, day)
	if err != nil {
		return current, err
	}
	if found {
		err = s.allowCalculationProgram(ctx, u, "read", current, nil, nil)
	} else {
		var present bool
		if err = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.definition_period WHERE instance_id=$1 AND id=$2 AND period @> $3::date)`, s.Instance, definition, day).Scan(&present); err != nil {
			return current, err
		}
		if !present {
			return current, missing()
		}
		err = s.allowCalculationDefinition(ctx, u, "read-definition", definition, day, dayPeriod(day).Until)
	}
	return current, err
}

func (s *Store) allowCalculationDefinition(ctx context.Context, u *unit, operation, definition, day, until string) error {
	scopes, err := s.calculationScopes(ctx, u, definition, day, until)
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return forbidden()
	}
	fact := CalculationPolicyFact{Definition: &CalculationDefinitionTarget{ID: definition, BusinessAt: day, Until: until}, Scope: scopes}
	return s.requireCalculationPolicy(ctx, u, operation, fact, nil, nil)
}

func validateRuleAction(action, source string) error {
	switch action {
	case "create", "insert":
		if source != "" {
			return field("sourceRevision", "新增记录不能指定待更正或删除的原修订")
		}
	case "correct", "delete":
		if !f.ValidID(source) {
			return field("sourceRevision", "请选择本次办理的确切记录")
		}
	default:
		return field("action", "请选择实际办理动作")
	}
	return nil
}

func (s *Store) PreviewCalculationRuleAction(ctx context.Context, cred f.Credentials, in p.CalculationRuleActionQuery) (out p.CalculationRuleActionPreview, err error) {
	if !f.ValidID(in.Definition) || !f.ValidDate(in.BusinessAt) || !(in.Action == "create" && in.From == "") && !f.ValidDate(in.From) {
		return out, invalid("请填写所选工资定义、查询业务日和拟生效日")
	}
	if err = validateRuleAction(in.Action, in.SourceRevision); err != nil {
		return out, err
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		_, err := s.readCalculationDefinition(ctx, u, in.Definition, in.BusinessAt)
		if hidden(err) {
			return missing()
		}
		if err != nil {
			return err
		}
		if in.From == "" {
			out.DefaultDate = f.DefaultEffectiveDate
			return nil
		}
		cmd := p.CalculationProgramCommand{Action: in.Action, SourceRevision: in.SourceRevision, CalculationProgramData: p.CalculationProgramData{Definition: in.Definition, From: in.From}}
		target, err := s.ruleActionTarget(ctx, u, cmd)
		if hidden(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if target.checkAction(cmd) != nil {
			return nil
		}
		if _, err = s.resolveDefinition(ctx, u, in.Definition, in.From); err != nil {
			return err
		}
		if in.Action != "delete" {
			until, err := s.calculationRuleEnd(ctx, u, p.CalculationProgram{ID: target.id, CalculationProgramData: cmd.CalculationProgramData})
			if err != nil {
				return err
			}
			rows, err := s.Feed.RuleSources(ctx, u.enterprise, f.Period{From: in.From, Until: until})
			if err != nil {
				return err
			}
			choices := make([]p.RuleSourceComponent, 0, len(rows))
			for _, row := range rows {
				choices = append(choices, p.RuleSourceComponent{ID: row.ID, Code: row.Code, Name: row.Name, PlanCode: row.PlanCode, Purpose: row.Purpose})
			}
			out.SourceComponents = &choices
		}
		out.Allowed = true
		out.ProgramID, out.ExpectedRevision = target.id, target.head
		return nil
	})
	return committedResult(out, err)
}
