package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type CalculationPolicyFact struct {
	Program     p.CalculationProgram
	PayerOption *p.PayerCalculationOption
	Definition  *CalculationDefinitionTarget
	Scope       []InputPolicyScope
}

type CalculationDefinitionTarget struct {
	ID, BusinessAt string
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
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (scope InputPolicyScope, err error) {
		err = row.Scan(&scope.Payer, &scope.Definition, &scope.Group, &scope.From, &scope.Until)
		return
	})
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
		program, found, err := s.calculationProgramAt(ctx, u, definition, day)
		if err != nil || !found {
			return err
		}
		if err = s.allowCalculationProgram(ctx, u, "read", program, nil, nil); err != nil {
			return err
		}
		out = append(out, program)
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
		out, err = s.calculationProgramOriginal(ctx, u, id, revision)
		if err != nil {
			return err
		}
		return s.allowCalculationProgram(ctx, u, "read", out, nil, nil)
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

func (s *Store) SaveCalculationProgram(ctx context.Context, cred f.Credentials, key string, in p.CalculationProgramCommand) (out p.CalculationProgram, err error) {
	if in.ID == "" && in.From == "" {
		in.From = f.DefaultEffectiveDate
	}
	if !f.ValidID(key) || !f.ValidID(in.Definition) || !f.ValidDate(in.From) || in.ID != "" && (!f.ValidID(in.ID) || !f.ValidID(in.Expected)) {
		return out, invalid("请选择实际工资定义、生效日及相应版本")
	}
	if !in.Delete {
		if _, err = compileCalculationProgram(in.CalculationProgramData); err != nil {
			return out, err
		}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(raw)
	err = s.within(ctx, cred, "calculation-rules-write", func(ctx context.Context, u *unit) error {
		if err := dbtx.Lock(ctx, "payroll/calculation-receipt/"+s.Instance+"/"+u.subject+"/"+key); err != nil {
			return err
		}
		var id, revision string
		var previous []byte
		err := u.tx.QueryRow(ctx, `SELECT program_id::text,revision::text,digest FROM payroll.calculation_program_receipt
WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&id, &revision, &previous)
		if err == nil {
			if !bytes.Equal(previous, digest[:]) {
				return conflict("该规则申请号已用于其他办理")
			}
			out, err = s.calculationProgramOriginal(ctx, u, id, revision)
			if err != nil {
				return err
			}
			return s.allowCalculationProgram(ctx, u, "read", out, nil, nil)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = s.prepareCalculationProgram(ctx, u, in)
		if err != nil {
			return err
		}
		if err = s.storeCalculationProgram(ctx, u, &out); err != nil {
			return err
		}
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.calculation_program_receipt
(instance_id,subject_id,request_id,digest,program_id,revision) VALUES ($1,$2,$3,$4,$5,$6)`, s.Instance, u.subject, key, digest[:], out.ID, out.Revision)
		return err
	})
	return
}

func (s *Store) prepareCalculationProgram(ctx context.Context, u *unit, in p.CalculationProgramCommand) (out p.CalculationProgram, err error) {
	if _, err = s.resolveDefinition(ctx, u, in.Definition, in.From); err != nil {
		return out, err
	}
	out = p.CalculationProgram{Revision: f.NewID(), Deleted: in.Delete, CalculationProgramData: in.CalculationProgramData}
	var original *p.CalculationProgram
	exists, predecessor, err := s.calculationProgramHead(ctx, u, in.Definition)
	out.Predecessor = predecessor
	if errors.Is(err, pgx.ErrNoRows) {
		if in.ID != "" || in.Expected != "" || in.Delete {
			return out, missing()
		}
		out.ID = f.NewID()
	} else {
		if err != nil {
			return out, err
		}
		out.ID = exists
		prior, active, err := s.calculationProgramAt(ctx, u, in.Definition, in.From)
		if err != nil {
			return out, err
		}
		if active {
			if err = s.allowCalculationProgram(ctx, u, "read", prior, nil, nil); err != nil {
				return out, err
			}
			original = &prior
		}
		if err = s.readCalculationProgramHead(ctx, u, exists, predecessor, prior.Revision); err != nil {
			return out, err
		}
	}
	if in.Delete {
		out.Elements, out.Rounding = nil, nil
	}
	fields := calculationChanges(original, out)
	if err = s.allowCalculationProgram(ctx, u, "maintain", out, original, fields); err != nil {
		return out, err
	}
	if exists != "" && (exists != in.ID || predecessor != in.Expected) {
		return out, conflict("工资处理列表已变化，请重新读取")
	}
	if in.Delete && (original == nil || original.From != in.From) {
		return out, field("from", "请选择要删除的确切生效记录")
	}
	if err = s.validateCalculationSources(ctx, u, out.CalculationProgramData); err != nil {
		return out, err
	}
	if original != nil {
		replacement := out
		if in.Delete {
			var priorStart string
			err = u.tx.QueryRow(ctx, `SELECT coalesce(max(lower(period))::text,'') FROM payroll.calculation_program_period
WHERE instance_id=$1 AND program_id=$2 AND lower(period)<$3::date`, s.Instance, out.ID, out.From).Scan(&priorStart)
			if err != nil {
				return out, err
			}
			if priorStart != "" {
				restored, _, err := s.calculationProgramAt(ctx, u, in.Definition, priorStart)
				if err != nil {
					return out, err
				}
				replacement.Elements = restored.Elements
			}
		}
		err = s.checkRetainedRuleReferences(ctx, u, *original, replacement)
	}
	return out, err
}

func (s *Store) validateCalculationSources(ctx context.Context, u *unit, data p.CalculationProgramData) error {
	daily := make(map[string]bool)
	for _, item := range data.Elements {
		if item.SourceComponent == "" {
			continue
		}
		components, err := s.Feed.PayComponents(ctx, u.enterprise, item.SourceComponent)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(components, func(component c.PayComponent) bool {
			return component.ID == item.SourceComponent && (component.Purpose == c.BasePayPurpose || component.Purpose == "RECURRING_ALLOWANCE")
		})
		if index < 0 {
			return field("sourceComponentId", "请选择实际已登记的工资或个人待遇组成项")
		}
		daily[item.ID] = components[index].Frequency == "DAY"
	}
	return validateCalculationCoverage(data, daily)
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
       AND NOT i.withdrawn AND i.element_id::text=ANY($5) AND NOT isempty(i.applies * g.period * effective.span))))`, s.Instance, next.Definition, next.From, until, removed).Scan(&referenced)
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
	if !reflect.DeepEqual(previous.Elements, current.Elements) {
		fields = append(fields, "ruleOrder", "ruleCalculation")
	}
	if !reflect.DeepEqual(previous.Rounding, current.Rounding) {
		fields = append(fields, "ruleRounding")
	}
	return fields
}
