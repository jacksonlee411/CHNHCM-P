package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) calculationProgramHead(ctx context.Context, u *unit, definition string) (id, revision string, err error) {
	err = u.tx.QueryRow(ctx, `SELECT p.id::text,r.revision::text FROM payroll.calculation_program p
JOIN LATERAL (SELECT revision FROM payroll.calculation_program_revision
WHERE instance_id=p.instance_id AND program_id=p.id ORDER BY ordinal DESC LIMIT 1) r ON true
WHERE p.instance_id=$1 AND p.definition_id=$2`, s.Instance, definition).Scan(&id, &revision)
	return
}

func (s *Store) readCalculationProgramHead(ctx context.Context, u *unit, id, revision, alreadyRead string) error {
	if revision == "" || revision == alreadyRead {
		return nil
	}
	head, err := s.calculationProgramOriginal(ctx, u, id, revision)
	if err != nil {
		return err
	}
	return s.allowCalculationProgram(ctx, u, "read", head, nil, nil)
}

func (s *Store) CalculationDefinitionOptions(ctx context.Context, cred f.Credentials, day string) (p.CalculationDefinitionOptions, error) {
	out := p.CalculationDefinitionOptions{Items: []p.CalculationDefinitionOption{}}
	if day != "" && !f.ValidDate(day) {
		return out, field("businessAt", "请选择实际业务日")
	}
	err := s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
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
		for _, definition := range definitions {
			if err = s.calculationDefinitionOption(ctx, u, &definition, day); hidden(err) {
				continue
			}
			if err != nil {
				return err
			}
			out.Items = append(out.Items, definition)
		}
		return nil
	})
	return out, err
}

func (s *Store) calculationDefinitionOption(ctx context.Context, u *unit, option *p.CalculationDefinitionOption, day string) error {
	option.Actions = []string{}
	current, found, err := s.calculationProgramAt(ctx, u, option.Definition, day)
	if err != nil {
		return err
	}
	if found {
		err = s.allowCalculationProgram(ctx, u, "read", current, nil, nil)
	} else {
		err = s.allowCalculationDefinition(ctx, u, "read-definition", option.Definition, day, dayPeriod(day).Until)
	}
	if err != nil {
		return err
	}

	id, revision, err := s.calculationProgramHead(ctx, u, option.Definition)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	proposed := p.CalculationProgram{ID: id, CalculationProgramData: p.CalculationProgramData{Definition: option.Definition, From: day}}
	if found {
		err = s.allowCalculationProgram(ctx, u, "maintain", proposed, &current, nil)
	} else {
		until, endErr := s.calculationRuleEnd(ctx, u, proposed)
		if endErr != nil {
			return endErr
		}
		err = s.allowCalculationDefinition(ctx, u, "maintain-definition", option.Definition, day, until)
	}
	if hidden(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if err := s.readCalculationProgramHead(ctx, u, id, revision, current.Revision); hidden(err) {
		return nil
	} else if err != nil {
		return err
	}
	option.ProgramID, option.ExpectedRevision = id, revision
	switch {
	case id == "":
		option.DefaultDate = f.DefaultEffectiveDate
		option.Actions = append(option.Actions, "create")
	case found && current.From == day:
		option.Actions = append(option.Actions, "correct", "delete")
	default:
		option.Actions = append(option.Actions, "insert")
	}
	return nil
}

func (s *Store) allowCalculationDefinition(ctx context.Context, u *unit, operation, definition, day, until string) error {
	scopes, err := s.calculationScopes(ctx, u, definition, day, until)
	if err != nil {
		return err
	}
	fact := CalculationPolicyFact{Definition: &CalculationDefinitionTarget{ID: definition, BusinessAt: day}, Scope: scopes}
	return s.requireCalculationPolicy(ctx, u, operation, fact, nil, nil)
}
