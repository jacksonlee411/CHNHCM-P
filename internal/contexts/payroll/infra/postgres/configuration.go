package postgres

import (
	"context"
	"errors"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) ensureScheme(ctx context.Context, u *unit) error {
	_, e := u.tx.Exec(ctx, `INSERT INTO payroll.basic_scheme(instance_id,calendar_id,calendar_name,item_code,currency,rule_version,places)
 VALUES($1,$2,$3,'BASIC','CNY',$4,2) ON CONFLICT(instance_id) DO NOTHING`, s.Instance, f.NewID(), d.Calendar, d.Rule)
	return e
}
func (s *Store) Calendar(ctx context.Context, cred f.Credentials, in p.CalendarCommand) (out p.Calendar, err error) {
	err = s.within(ctx, cred, "configure", func(ctx context.Context, u *unit) error {
		days, e := d.MonthDays(in.Month, in.Basis)
		if e != nil {
			return e
		}
		if e = s.ensureScheme(ctx, u); e != nil {
			return e
		}
		out = p.Calendar{ID: f.NewID(), Month: in.Month, Basis: in.Basis, Denominator: len(days)}
		var existing, basis string
		e = u.tx.QueryRow(ctx, "SELECT id::text,basis FROM payroll.calendar_period WHERE instance_id=$1 AND month=$2", s.Instance, in.Month+"-01").Scan(&existing, &basis)
		if e == nil {
			if basis != in.Basis {
				return conflict("该工资期已按另一日历依据建立")
			}
			out.ID = existing
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		_, e = u.tx.Exec(ctx, "INSERT INTO payroll.calendar_period VALUES($1,$2,$3,$4,$5::text[]::date[])", s.Instance, out.ID, in.Month+"-01", in.Basis, days)
		return e
	})
	return
}

func (s *Store) mappings(ctx context.Context, u *unit, component string) ([]p.Mapping, error) {
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT ON(effective_date) revision::text,effective_date::text,frequency,factor FROM payroll.mapping
 WHERE instance_id=$1 AND component_id=$2 AND purpose='BASE_PAY' ORDER BY effective_date,ordinal DESC`, s.Instance, component)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[p.Mapping])
}
func mappingAt(ms []p.Mapping, day string) *p.Mapping {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].From <= day {
			return &ms[i]
		}
	}
	return nil
}
func mappingIssue(q *c.Quote, m *p.Mapping) string {
	if m == nil {
		return "缺少生效日适用的工资项目映射"
	}
	return d.MappingIssue(q.Currency, q.Unit, q.Frequency, m.Frequency, m.Factor)
}
func (s *Store) Map(ctx context.Context, cred f.Credentials, id string, in p.MappingCommand) (out p.Mapping, err error) {
	err = s.within(ctx, cred, "configure", func(ctx context.Context, u *unit) error {
		if _, _, e := s.term(ctx, u, id, true); e != nil {
			return e
		}
		if !f.ValidDate(in.From) || in.Factor < 1 || in.Factor > 366 || (in.Frequency != "YEAR" && in.Frequency != "MONTH") {
			return invalid("请核对映射生效日、来源频率及期数")
		}
		event, e := s.Feed.DeliveryAt(ctx, id, in.Version)
		if e != nil {
			return e
		}
		q := event.Effective
		if q == nil {
			q = &event.Original
		}
		ms, e := s.mappings(ctx, u, q.Component)
		if e != nil {
			return e
		}
		current := mappingAt(ms, in.From)
		if current != nil && current.From == in.From && current.Frequency == in.Frequency && current.Factor == in.Factor {
			out = *current
			return nil
		}
		if current == nil && in.Expected != "" || current != nil && current.Revision != in.Expected {
			return conflict("工资项目映射已变化，请重新核对")
		}
		if e = s.ensureScheme(ctx, u); e != nil {
			return e
		}
		if e = s.ensureScheme(ctx, u); e != nil {
			return e
		}
		out = p.Mapping{Revision: f.NewID(), From: in.From, Frequency: in.Frequency, Factor: in.Factor}
		_, e = u.tx.Exec(ctx, "INSERT INTO payroll.mapping(instance_id,component_id,purpose,effective_date,revision,frequency,factor,item) VALUES($1,$2,'BASE_PAY',$3,$4,$5,$6,'BASIC')", s.Instance, q.Component, in.From, out.Revision, in.Frequency, in.Factor)
		if e != nil {
			return e
		}
		var until string
		for _, m := range ms {
			if m.From > in.From {
				until = m.From
				break
			}
		}
		_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND status='READY' AND EXISTS
   (SELECT FROM jsonb_array_elements(result->'lines') AS l WHERE l->>'componentId'=$2 AND daterange((l->>'from')::date,(l->>'until')::date,'[)') && daterange($3::date,nullif($4,'')::date,'[)'))`, s.Instance, q.Component, in.From, until)
		return e
	})
	return
}
