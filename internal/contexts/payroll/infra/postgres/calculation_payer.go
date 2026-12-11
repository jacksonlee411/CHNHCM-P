package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const payerOptionColumns = `payer_id::text,lower(effective)::text,revision::text,
coalesce(predecessor::text,''),recorded_at,eligibility_override,deleted`

func scanPayerOption(row pgx.Row) (p.PayerCalculationOption, error) {
	var out p.PayerCalculationOption
	var at time.Time
	err := row.Scan(&out.Payer, &out.From, &out.Revision, &out.Predecessor, &at, &out.EligibilityOverride, &out.Deleted)
	if err == nil {
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	}
	return out, err
}

func (s *Store) payerOptionAt(ctx context.Context, u *unit, payer, day string) (p.PayerCalculationOption, error) {
	value, err := scanPayerOption(u.tx.QueryRow(ctx, `SELECT `+payerOptionColumns+`
FROM payroll.calculation_payer_period WHERE instance_id=$1 AND payer_id=$2 AND period @> $3::date`, s.Instance, payer, day))
	if errors.Is(err, pgx.ErrNoRows) {
		return p.PayerCalculationOption{Payer: payer, From: day}, nil
	}
	return value, err
}

func (s *Store) payerOptionOriginal(ctx context.Context, u *unit, payer, revision string) (p.PayerCalculationOption, error) {
	value, err := scanPayerOption(u.tx.QueryRow(ctx, `SELECT `+payerOptionColumns+`
FROM payroll.calculation_payer_option WHERE instance_id=$1 AND payer_id=$2 AND revision=$3`, s.Instance, payer, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		return value, missing()
	}
	return value, err
}

func (s *Store) payerOptionScope(ctx context.Context, u *unit, value p.PayerCalculationOption) (CalculationPolicyFact, error) {
	fact := CalculationPolicyFact{PayerOption: &value}
	var until string
	err := u.tx.QueryRow(ctx, `SELECT coalesce(min(lower(effective))::text,'') FROM payroll.calculation_payer_option
WHERE instance_id=$1 AND payer_id=$2 AND lower(effective)>$3::date`, s.Instance, value.Payer, value.From).Scan(&until)
	if err != nil {
		return fact, err
	}
	rows, err := u.tx.Query(ctx, `SELECT employer_id::text,definition_id::text,group_id::text,
lower(g.period * s.span)::text,coalesce(upper(g.period * s.span)::text,'')
FROM payroll.group_period g CROSS JOIN (SELECT daterange($3::date,nullif($4,'')::date,'[)') span) s
WHERE g.instance_id=$1 AND g.employer_id=$2 AND g.period && s.span ORDER BY g.group_id,lower(g.period)`, s.Instance, value.Payer, value.From, until)
	if err != nil {
		return fact, err
	}
	fact.Scope, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (span InputPolicyScope, err error) {
		err = row.Scan(&span.Payer, &span.Definition, &span.Group, &span.From, &span.Until)
		return
	})
	if len(fact.Scope) == 0 {
		fact.Scope = []InputPolicyScope{{PayrollAttribution: a.PayrollAttribution{Payer: value.Payer}, Period: f.Period{From: value.From, Until: until}}}
	}
	return fact, err
}

func (s *Store) readPayerOption(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	if value.Revision == "" {
		return s.readDefaultPayerOption(ctx, u, value)
	}
	fact, err := s.payerOptionScope(ctx, u, value)
	if err != nil {
		return err
	}
	return s.requireCalculationPolicy(ctx, u, "read", fact, nil, nil)
}

func (s *Store) readDefaultPayerOption(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	byDay := dayPeriod(value.From)
	rows, err := u.tx.Query(ctx, `SELECT definition_id::text,group_id::text,coalesce(bu::text,''),coalesce(location,'')
FROM payroll.group_period WHERE instance_id=$1 AND employer_id=$2 AND period @> $3::date ORDER BY group_id`,
		s.Instance, value.Payer, value.From)
	if err != nil {
		return err
	}
	fact := CalculationPolicyFact{PayerOption: &value}
	var definition, group string
	var lookup []a.PayerContext
	actual := a.PayerContext{Entity: value.Payer}
	_, err = pgx.ForEachRow(rows, []any{&definition, &group, &actual.BU, &actual.Location}, func() error {
		lookup = append(lookup, actual)
		fact.Scope = append(fact.Scope, InputPolicyScope{Period: byDay,
			PayrollAttribution: a.PayrollAttribution{Payer: value.Payer, Definition: definition, Group: group}})
		return nil
	})
	if err != nil {
		return err
	}
	if len(fact.Scope) == 0 || s.Payers == nil {
		return missing()
	}
	payers, err := s.Payers(ctx, lookup, value.From, true)
	if err != nil {
		return err
	}
	for _, same := range lookup {
		if actual := payers[same]; actual.ID != value.Payer || !f.ValidID(actual.Revision) {
			return missing()
		}
	}
	if err := s.requireCalculationPolicy(ctx, u, "read-default", fact, nil, nil); hidden(err) {
		return missing()
	} else {
		return err
	}
}

func (s *Store) checkCalculationPayer(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	checkDay := value.From
	if checkDay == f.DefaultEffectiveDate {
		checkDay = u.today
	}
	day, _ := time.Parse(time.DateOnly, checkDay)
	_, err := s.Purposes.CheckPurpose(ctx, u.cred, value.Payer, org.PurposeCheck{
		Role: "payroll", Period: f.Period{From: checkDay, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)},
	})
	return err
}

func (s *Store) PayerCalculationOption(ctx context.Context, cred f.Credentials, payer, day string) (out p.PayerCalculationOption, err error) {
	if !f.ValidID(payer) || day != "" && !f.ValidDate(day) {
		return out, invalid("请选择实际薪资责任主体和有效日期")
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		if day == "" {
			day = u.today
		}
		value, err := s.payerOptionAt(ctx, u, payer, day)
		if err != nil {
			return err
		}
		out = value
		return s.readPayerOption(ctx, u, value)
	})
	return
}

func (s *Store) PayerCalculationRevision(ctx context.Context, cred f.Credentials, payer, revision string) (out p.PayerCalculationOption, err error) {
	if !f.ValidID(payer) || !f.ValidID(revision) {
		return out, missing()
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		value, err := s.payerOptionOriginal(ctx, u, payer, revision)
		if err != nil {
			return err
		}
		out = value
		return s.readPayerOption(ctx, u, out)
	})
	return
}

func (s *Store) SavePayerCalculationOption(ctx context.Context, cred f.Credentials, payer, key string, in p.PayerCalculationCommand) (out p.PayerCalculationOption, err error) {
	if in.From == "" && in.Expected == "" && !in.Delete {
		in.From = f.DefaultEffectiveDate
	}
	if !f.ValidID(payer) || !f.ValidID(key) || !f.ValidDate(in.From) || in.Expected != "" && !f.ValidID(in.Expected) || in.Delete == (in.EligibilityOverride != nil) {
		return out, invalid("请选择责任主体、日期及本次资格覆盖设置")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(body)
	err = s.within(ctx, cred, "calculation-rules-write", func(ctx context.Context, u *unit) error {
		var savedPayer, revision string
		var savedDigest []byte
		err := u.tx.QueryRow(ctx, `SELECT payer_id::text,revision::text,digest FROM payroll.calculation_payer_receipt
WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&savedPayer, &revision, &savedDigest)
		if err == nil {
			if payer != savedPayer || !bytes.Equal(savedDigest, digest[:]) {
				return conflict("该主体规则申请号已用于其他办理")
			}
			out, err = s.payerOptionOriginal(ctx, u, payer, revision)
			if err != nil {
				return err
			}
			return s.readPayerOption(ctx, u, out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = s.preparePayerOption(ctx, u, payer, in)
		if err != nil {
			return err
		}
		var at time.Time
		err = u.tx.QueryRow(ctx, `INSERT INTO payroll.calculation_payer_option
(instance_id,payer_id,revision,predecessor,effective,eligibility_override,deleted,operator_id)
VALUES ($1,$2,$3,nullif($4,'')::uuid,daterange($5::date,NULL,'[)'),$6,$7,$8) RETURNING recorded_at`,
			s.Instance, payer, out.Revision, out.Predecessor, out.From, out.EligibilityOverride, out.Deleted, u.subject).Scan(&at)
		if err != nil {
			return err
		}
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.calculation_payer_receipt
(instance_id,subject_id,request_id,digest,payer_id,revision) VALUES ($1,$2,$3,$4,$5,$6)`, s.Instance, u.subject, key, digest[:], payer, out.Revision)
		return err
	})
	return
}

func (s *Store) preparePayerOption(ctx context.Context, u *unit, payer string, in p.PayerCalculationCommand) (out p.PayerCalculationOption, err error) {
	out = p.PayerCalculationOption{Payer: payer, From: in.From, Revision: f.NewID(), Deleted: in.Delete}
	if in.EligibilityOverride != nil {
		out.EligibilityOverride = *in.EligibilityOverride
	}
	prior, err := s.payerOptionAt(ctx, u, payer, in.From)
	if err != nil {
		return out, err
	}
	var original *CalculationPolicyFact
	if prior.Revision != "" {
		fact, err := s.payerOptionScope(ctx, u, prior)
		if err != nil {
			return out, err
		}
		original = &fact
	}
	fact, err := s.payerOptionScope(ctx, u, out)
	if err != nil {
		return out, err
	}
	var fields []string
	if prior.Revision == "" || prior.From != out.From || out.Deleted {
		fields = append(fields, "ruleEffectiveDate")
	}
	if !out.Deleted && (prior.Revision == "" || prior.EligibilityOverride != out.EligibilityOverride) {
		fields = append(fields, "ruleEligibilityOverride")
	}
	if err = s.requireCalculationPolicy(ctx, u, "maintain", fact, original, fields); err != nil {
		return out, err
	}
	if err = u.tx.QueryRow(ctx, `SELECT coalesce((SELECT revision::text FROM payroll.calculation_payer_option
WHERE instance_id=$1 AND payer_id=$2 ORDER BY ordinal DESC LIMIT 1),'')`, s.Instance, payer).Scan(&out.Predecessor); err != nil {
		return out, err
	}
	if out.Predecessor != in.Expected {
		return out, conflict("主体资格覆盖已变化，请重新读取")
	}
	if in.Delete && (prior.Revision == "" || prior.From != in.From) {
		return out, field("from", "请选择要删除的确切生效记录")
	}
	if len(fields) == 0 {
		return out, conflict("主体资格覆盖没有可更正的变化")
	}
	if !in.Delete && fact.Scope[0].Group == "" {
		err = s.checkCalculationPayer(ctx, u, out)
	}
	return out, err
}
