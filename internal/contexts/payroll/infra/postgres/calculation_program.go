package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func compileCalculationProgram(in p.CalculationProgramData) ([]d.CalculationRule, error) {
	rounding := make(map[string]*d.Rounding, len(in.Rounding))
	for _, rule := range in.Rounding {
		if !f.ValidID(rule.ID) || !textField(rule.Name, 100) || rounding[rule.ID] != nil ||
			rule.Places < 0 || rule.Places > 8 || rule.Stage != string(d.RoundFullValue) && rule.Stage != string(d.RoundCoveredValue) ||
			rule.Direction != string(d.HalfUp) && rule.Direction != string(d.TowardZero) && rule.Direction != string(d.AwayFromZero) {
			return nil, field("roundingRules", "请填写唯一的取整规则、适用环节、方向和精度")
		}
		rounding[rule.ID] = &d.Rounding{Stage: d.RoundingStage(rule.Stage), Direction: d.RoundingDirection(rule.Direction), Places: rule.Places}
	}
	codes := make(map[string]bool, len(in.Elements))
	sources := make(map[string]bool)
	compiled := make([]d.CalculationRule, 0, len(in.Elements))
	for _, element := range in.Elements {
		if !f.ValidID(element.ID) || !textField(element.Code, 40) || !textField(element.Name, 100) || codes[element.Code] ||
			element.Proration != "CALENDAR" && element.Proration != "NONE" {
			return nil, field("elements", "请填写唯一的工资项目编号、名称和期间分摊口径")
		}
		codes[element.Code] = true
		if element.Method == string(d.AdoptedAmount) {
			if !f.ValidID(element.SourceComponent) || sources[element.SourceComponent] {
				return nil, field("sourceComponentId", "请选择唯一的既有核定或个人待遇组成项")
			}
			sources[element.SourceComponent] = true
		} else if element.SourceComponent != "" {
			return nil, field("sourceComponentId", "来源组成项适用于采用已核金额的项目")
		}
		rule, err := compileCalculationElement(element, rounding[element.Rounding])
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, rule)
	}
	if err := d.ValidateProcessingOrder(compiled); err != nil {
		return nil, err
	}
	return compiled, validateCalculationCoverage(in, nil)
}

func validateCalculationCoverage(in p.CalculationProgramData, unprovenSources map[string]bool) error {
	fullRounding := make(map[string]bool)
	for _, rule := range in.Rounding {
		fullRounding[rule.ID] = rule.Stage == string(d.RoundFullValue)
	}
	proven := make(map[string]string, len(in.Elements))
	for _, item := range in.Elements {
		same := !slices.ContainsFunc(item.Bases, func(base p.CalculationReference) bool {
			return base.Scope == string(d.CoveredBasis) && proven[base.Element] != item.Proration
		})
		if !same && (item.Minimum != "" || item.Maximum != "" || fullRounding[item.Rounding]) {
			return field("bases", "完整期上下限或取整须引用可证明具有同一分母的已折算基准")
		}
		if same && item.QuantityKind == "" && !unprovenSources[item.ID] {
			proven[item.ID] = item.Proration
		}
	}
	return nil
}

func compileCalculationElement(in p.CalculationElement, rounding *d.Rounding) (out d.CalculationRule, err error) {
	if in.Rounding != "" && rounding == nil {
		return out, field("roundingId", "请选择处理列表中已有的取整规则")
	}
	measured := in.Method == string(d.ConfirmedUnitRate) || in.Method == string(d.BandedUnitRate)
	if measured && (in.Unit != "DAY" || in.Proration != "NONE" || in.QuantityKind != "attendance" && in.QuantityKind != "absence") || !measured && in.QuantityKind != "" {
		return out, field("quantityKind", "请选择与计价方式一致的确认天数")
	}
	out = d.CalculationRule{Element: in.ID, Unit: in.Unit, Method: d.CalculationMethod(in.Method), Months: in.Months, Rounding: rounding}
	for _, spec := range []struct {
		text string
		into **big.Rat
	}{
		{in.Amount, &out.Amount}, {in.Rate, &out.Rate}, {in.Percent, &out.Percent},
		{in.Minimum, &out.Minimum}, {in.Maximum, &out.Maximum},
	} {
		if *spec.into, err = optionalCalculationDecimal(spec.text); err != nil {
			return out, err
		}
	}
	for _, base := range in.Bases {
		out.Bases = append(out.Bases, d.BasisReference{Element: base.Element, Scope: d.BasisScope(base.Scope)})
	}
	for _, band := range in.Bands {
		from, err := d.ParseCalculationDecimal(band.From)
		if err != nil {
			return out, err
		}
		until, err := optionalCalculationDecimal(band.Until)
		if err != nil {
			return out, err
		}
		rate, err := d.ParseCalculationDecimal(band.Rate)
		if err != nil {
			return out, err
		}
		out.Bands = append(out.Bands, d.RateBand{From: from, Until: until, Rate: rate})
	}
	return out, nil
}

func optionalCalculationDecimal(text string) (*big.Rat, error) {
	if text == "" {
		return nil, nil
	}
	return d.ParseCalculationDecimal(text)
}

const calculationProgramIdentity = `p.id::text, p.definition_id::text, r.revision::text,
    coalesce(r.predecessor::text, ''), lower(r.effective)::text, r.deleted, r.recorded_at`

func scanCalculationProgram(row pgx.Row) (out p.CalculationProgram, err error) {
	var recorded time.Time
	err = row.Scan(&out.ID, &out.Definition, &out.Revision, &out.Predecessor, &out.From, &out.Deleted, &recorded)
	if err == nil {
		out.RecordedAt = recorded.UTC().Format(time.RFC3339Nano)
	}
	return
}

func (s *Store) calculationProgramAt(ctx context.Context, u *unit, definition, day string) (p.CalculationProgram, bool, error) {
	program, err := scanCalculationProgram(u.tx.QueryRow(ctx, `SELECT `+calculationProgramIdentity+`
FROM payroll.calculation_program p JOIN payroll.calculation_program_period r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND p.definition_id=$2 AND r.period @> $3::date`, s.Instance, definition, day))
	if errors.Is(err, pgx.ErrNoRows) {
		return p.CalculationProgram{}, false, nil
	}
	if err != nil {
		return p.CalculationProgram{}, false, err
	}
	if err = s.loadCalculationProgram(ctx, u, &program); err != nil {
		return p.CalculationProgram{}, false, err
	}
	return program, true, nil
}

func (s *Store) loadCalculationProgram(ctx context.Context, u *unit, program *p.CalculationProgram) error {
	rows, err := u.tx.Query(ctx, `SELECT id::text, name, stage, direction, places
FROM payroll.calculation_rounding WHERE instance_id=$1 AND program_revision=$2 ORDER BY name,id`, s.Instance, program.Revision)
	if err != nil {
		return err
	}
	program.Rounding, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (item p.CalculationRounding, err error) {
		err = row.Scan(&item.ID, &item.Name, &item.Stage, &item.Direction, &item.Places)
		return
	})
	if err != nil {
		return err
	}
	rows, err = u.tx.Query(ctx, `SELECT e.element_id::text, e.code, e.name, e.method, coalesce(e.source_component_id::text,''), e.unit, coalesce(e.quantity_kind,''), e.proration,
coalesce(trim_scale(e.amount)::text,''),coalesce(trim_scale(e.rate)::text,''),coalesce(trim_scale(e.percent)::text,''),coalesce(trim_scale(e.minimum)::text,''),coalesce(trim_scale(e.maximum)::text,''),
coalesce(e.rounding_id::text,''), ARRAY(SELECT m.month::int FROM payroll.calculation_month m
WHERE (m.instance_id,m.program_revision,m.element_id)=(e.instance_id,e.program_revision,e.element_id) ORDER BY m.month)
FROM payroll.calculation_rule e WHERE e.instance_id=$1 AND e.program_revision=$2 ORDER BY e.position`, s.Instance, program.Revision)
	if err != nil {
		return err
	}
	program.Elements, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (item p.CalculationElement, err error) {
		err = row.Scan(&item.ID, &item.Code, &item.Name, &item.Method, &item.SourceComponent, &item.Unit, &item.QuantityKind, &item.Proration,
			&item.Amount, &item.Rate, &item.Percent, &item.Minimum, &item.Maximum, &item.Rounding, &item.Months)
		return
	})
	if err != nil {
		return err
	}
	byID := make(map[string]*p.CalculationElement, len(program.Elements))
	for i := range program.Elements {
		byID[program.Elements[i].ID] = &program.Elements[i]
	}
	rows, err = u.tx.Query(ctx, `SELECT element_id::text,basis_element::text,scope FROM payroll.calculation_basis_reference
WHERE instance_id=$1 AND program_revision=$2 ORDER BY element_id,basis_element,scope`, s.Instance, program.Revision)
	if err != nil {
		return err
	}
	var element string
	var base p.CalculationReference
	_, err = pgx.ForEachRow(rows, []any{&element, &base.Element, &base.Scope}, func() error {
		item := byID[element]
		if item == nil {
			return conflict("工资项目的基准原件不完整")
		}
		item.Bases = append(item.Bases, base)
		return nil
	})
	if err != nil {
		return err
	}
	rows, err = u.tx.Query(ctx, `SELECT element_id::text,trim_scale(lower_unit)::text,coalesce(trim_scale(upper_unit)::text,''),trim_scale(rate)::text
FROM payroll.calculation_band WHERE instance_id=$1 AND program_revision=$2 ORDER BY element_id,lower_unit`, s.Instance, program.Revision)
	if err != nil {
		return err
	}
	var band p.CalculationBand
	_, err = pgx.ForEachRow(rows, []any{&element, &band.From, &band.Until, &band.Rate}, func() error {
		item := byID[element]
		if item == nil {
			return conflict("工资项目的分档原件不完整")
		}
		item.Bands = append(item.Bands, band)
		return nil
	})
	return err
}

func (s *Store) storeCalculationProgram(ctx context.Context, u *unit, program *p.CalculationProgram) error {
	if program.Predecessor == "" {
		if _, err := u.tx.Exec(ctx, `INSERT INTO payroll.calculation_program (instance_id,id,definition_id) VALUES ($1,$2,$3)`,
			s.Instance, program.ID, program.Definition); err != nil {
			return err
		}
	}
	var at time.Time
	if err := u.tx.QueryRow(ctx, `INSERT INTO payroll.calculation_program_revision
(instance_id,program_id,revision,predecessor,effective,deleted,operator_id)
VALUES ($1,$2,$3,nullif($4,'')::uuid,daterange($5::date,NULL,'[)'),$6,$7) RETURNING recorded_at`,
		s.Instance, program.ID, program.Revision, program.Predecessor, program.From, program.Deleted, u.subject).Scan(&at); err != nil {
		return err
	}
	program.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	var batch pgx.Batch
	for _, rule := range program.Rounding {
		batch.Queue(`INSERT INTO payroll.calculation_rounding (instance_id,program_revision,id,name,stage,direction,places)
VALUES ($1,$2,$3,$4,$5,$6,$7)`, s.Instance, program.Revision, rule.ID, rule.Name, rule.Stage, rule.Direction, rule.Places)
	}
	for i, item := range program.Elements {
		batch.Queue(`INSERT INTO payroll.calculation_rule
(instance_id,program_revision,element_id,position,code,name,method,unit,quantity_kind,proration,amount,rate,percent,minimum,maximum,rounding_id,source_component_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,''),$10,nullif($11,'')::numeric,nullif($12,'')::numeric,
nullif($13,'')::numeric,nullif($14,'')::numeric,nullif($15,'')::numeric,nullif($16,'')::uuid,nullif($17,'')::uuid)`,
			s.Instance, program.Revision, item.ID, i+1, item.Code, item.Name, item.Method, item.Unit, item.QuantityKind,
			item.Proration, item.Amount, item.Rate, item.Percent, item.Minimum, item.Maximum, item.Rounding, item.SourceComponent)
	}
	for _, item := range program.Elements {
		for _, base := range item.Bases {
			batch.Queue(`INSERT INTO payroll.calculation_basis_reference
(instance_id,program_revision,element_id,basis_element,scope) VALUES ($1,$2,$3,$4,$5)`,
				s.Instance, program.Revision, item.ID, base.Element, base.Scope)
		}
		for _, band := range item.Bands {
			batch.Queue(`INSERT INTO payroll.calculation_band
(instance_id,program_revision,element_id,lower_unit,upper_unit,rate) VALUES ($1,$2,$3,$4::numeric,nullif($5,'')::numeric,$6::numeric)`,
				s.Instance, program.Revision, item.ID, band.From, band.Until, band.Rate)
		}
		for _, month := range item.Months {
			batch.Queue(`INSERT INTO payroll.calculation_month (instance_id,program_revision,element_id,month) VALUES ($1,$2,$3,$4)`,
				s.Instance, program.Revision, item.ID, month)
		}
	}
	return u.tx.SendBatch(ctx, &batch).Close()
}
