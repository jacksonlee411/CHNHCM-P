package postgres

import (
	"context"
	"errors"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const definitionFields = "id::text,revision::text,code,name,lower(valid_period)::text,frequency,currency,run_type,rule_version,deleted"

func scanDefinition(row pgx.Row) (v p.Definition, e error) {
	e = row.Scan(&v.ID, &v.Revision, &v.Code, &v.Name, &v.From, &v.Frequency, &v.Currency, &v.RunType, &v.Rule, &v.Delete)
	return
}
func (s *Store) definitions(ctx context.Context, u *unit) ([]p.Definition, error) {
	rows, e := u.tx.Query(ctx, "SELECT "+definitionFields+" FROM payroll.pay_definition WHERE instance_id=$1 ORDER BY ordinal DESC", s.Instance)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.Definition, error) { return scanDefinition(r) })
}
func (s *Store) insertDefinition(ctx context.Context, u *unit, v p.Definition) error {
	_, e := u.tx.Exec(ctx, `INSERT INTO payroll.pay_definition(instance_id,id,revision,valid_period,name,frequency,currency,run_type,rule_version,code,deleted)
 VALUES($1,$2,$3,daterange($4::date,NULL,'[)'),$5,$6,$7,$8,$9,$10,$11)`, s.Instance, v.ID, v.Revision, v.From, v.Name, v.Frequency, v.Currency, v.RunType, v.Rule, v.Code, v.Delete)
	return e
}
func (s *Store) resolveDefinition(ctx context.Context, u *unit, id, day string) (p.Definition, error) {
	if u.segment != nil && day == endOfMonth(u.segment.month) {
		if v, ok := u.segment.definitions[id]; ok {
			return v, nil
		}
	}
	if id != "" && !f.ValidID(id) {
		return p.Definition{}, field("definitionId", "请选择工资定义")
	}
	v, e := scanDefinition(u.tx.QueryRow(ctx, "SELECT "+definitionFields+" FROM payroll.definition_period WHERE instance_id=$1 AND period @> $2::date AND (id=nullif($3,'')::uuid OR $3='' AND code='REGULAR-CNY')", s.Instance, day, id))
	if !errors.Is(e, pgx.ErrNoRows) {
		return v, e
	}
	if id != "" {
		return v, field("definitionId", "所选日期没有有效工资定义")
	}
	var exists bool
	if e = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.pay_definition WHERE instance_id=$1 AND code='REGULAR-CNY')", s.Instance).Scan(&exists); e != nil {
		return v, e
	}
	if exists || day < f.DefaultEffectiveDate {
		return v, field("definitionId", "请选择当日有效的常规月薪定义")
	}
	v = p.Definition{ID: f.NewID(), Revision: f.NewID(), Code: "REGULAR-CNY", Name: "境内常规月薪", From: f.DefaultEffectiveDate, Frequency: "MONTH", Currency: "CNY", RunType: "REGULAR", Rule: d.Rule}
	return v, s.insertDefinition(ctx, u, v)
}
func (s *Store) SaveDefinition(ctx context.Context, cred f.Credentials, key string, in p.Definition) (p.Definition, error) {
	return setupWrite(ctx, s, cred, key, "definition", "", in, func(ctx context.Context, u *unit, revision string) (p.Definition, string, error) {
		if !f.ValidDate(in.From) {
			return in, "", field("from", "请选择有效日期")
		}
		if !textField(in.Code, 40) || !textField(in.Name, 100) {
			return in, "", field("name", "请填写工资定义编号与名称")
		}
		if in.Frequency != "MONTH" || in.Currency != "CNY" || in.RunType != "REGULAR" {
			return in, "", field("frequency", "请选择人民币常规月薪")
		}
		if in.ID == "" {
			if in.Expected != "" || in.Delete {
				return in, "", conflict("新工资定义没有前版")
			}
			var exists bool
			if e := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.pay_definition WHERE instance_id=$1 AND code=$2)", s.Instance, in.Code).Scan(&exists); e != nil {
				return in, "", e
			}
			if exists {
				return in, "", field("code", "定义编号已使用")
			}
			in.ID = f.NewID()
		} else {
			if !f.ValidID(in.ID) {
				return in, "", missing()
			}
			prior, e := scanDefinition(u.tx.QueryRow(ctx, "SELECT "+definitionFields+" FROM payroll.pay_definition WHERE instance_id=$1 AND id=$2 ORDER BY ordinal DESC LIMIT 1", s.Instance, in.ID))
			if errors.Is(e, pgx.ErrNoRows) {
				return in, "", missing()
			}
			if e != nil {
				return in, "", e
			}
			if prior.Revision != in.Expected || prior.Code != in.Code {
				return in, "", conflict("工资定义版本已变化")
			}
			if in.Delete {
				original, e := s.resolveDefinition(ctx, u, in.ID, in.From)
				if e != nil {
					return in, "", e
				}
				if original.From != in.From {
					return in, "", field("from", "请选择实际生效记录")
				}
				var used bool
				if e = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.group_period WHERE instance_id=$1 AND definition_revision=$2)", s.Instance, original.Revision).Scan(&used); e != nil {
					return in, "", e
				}
				if used {
					return in, "", conflict("在用薪资组仍采用这条定义")
				}
				in = original
				in.Delete = true
				in.Expected = prior.Revision
			}
		}
		in.Revision = revision
		if in.Rule == "" {
			in.Rule = d.Rule
		}
		if in.Rule != d.Rule && in.Rule != d.GrossBeforeAllowance {
			return in, "", field("rule", "请选择可用的工资处理步骤")
		}
		return in, in.ID, s.insertDefinition(ctx, u, in)
	})
}
