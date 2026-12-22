package postgres

import (
	"context"
	"errors"
	"slices"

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
func (s *Store) Calendar(ctx context.Context, cred f.Credentials, in p.CalendarCommand) (out p.PayPeriod, err error) {
	err = s.within(ctx, cred, "configure", func(ctx context.Context, u *unit) error {
		var e error
		out, e = s.payPeriod(ctx, u, in.Month)
		return e
	})
	return committedResult(out, err)
}
func (s *Store) periodMonth(ctx context.Context, u *unit, id string) (string, error) {
	var month string
	err := u.tx.QueryRow(ctx, "SELECT to_char(month,'YYYY-MM') FROM payroll.pay_period WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&month)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", missing()
	}
	return month, err
}

func (s *Store) payPeriod(ctx context.Context, u *unit, month string) (out p.PayPeriod, err error) {
	if _, err = d.MonthDays(month, "CALENDAR"); err != nil {
		return
	}
	out.Month = month
	err = u.tx.QueryRow(ctx, "SELECT id::text FROM payroll.pay_period WHERE instance_id=$1 AND month=$2", s.Instance, month+"-01").Scan(&out.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		out.ID = f.NewID()
		_, err = u.tx.Exec(ctx, "INSERT INTO payroll.pay_period(instance_id,id,month) VALUES($1,$2,$3)", s.Instance, out.ID, month+"-01")
	}
	return
}
func (s *Store) mappingRecords(ctx context.Context, u *unit, component, purpose string, history bool) ([]p.Mapping, error) {
	selection := "DISTINCT ON(m.effective_date)"
	if history {
		selection = ""
	}
	rows, err := u.tx.Query(ctx, `SELECT `+selection+` m.item,z.revision IS NOT NULL,m.revision::text,m.effective_date::text,m.frequency,m.factor
 FROM payroll.mapping m LEFT JOIN payroll.mapping_deletion z USING(instance_id,revision)
 WHERE m.instance_id=$1 AND m.component_id=$2 AND m.purpose=$3 ORDER BY m.effective_date,m.ordinal DESC`, s.Instance, component, purpose)
	if err != nil {
		return nil, err
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[p.Mapping])
	if !history {
		result = slices.DeleteFunc(result, func(v p.Mapping) bool { return v.Deleted })
	}
	return result, err
}
func (s *Store) mappings(ctx context.Context, u *unit, component string) ([]p.Mapping, error) {
	return s.mappingRecords(ctx, u, component, c.BasePayPurpose, false)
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
func (s *Store) MappingSetup(ctx context.Context, cred f.Credentials, id, purpose string, days []string) (out p.MappingSetup, err error) {
	out = p.MappingSetup{DefaultDate: f.DefaultEffectiveDate, Components: []p.MapComponent{}, Records: []p.Mapping{}, History: []p.Mapping{}, Coverage: []p.MappingWindow{}, Changes: []p.SetupChange{}}
	err = s.within(ctx, cred, "mapping-read", func(ctx context.Context, u *unit) error {
		comps, e := s.Feed.PayComponents(ctx, u.enterprise, "")
		if e != nil {
			return e
		}
		for _, v := range comps {
			out.Components = append(out.Components, p.MapComponent(v))
		}
		if id == "" {
			return nil
		}
		if !slices.ContainsFunc(comps, func(v c.PayComponent) bool { return v.ID == id && v.Purpose == purpose }) {
			return missing()
		}
		if out.Records, e = s.mappingRecords(ctx, u, id, purpose, false); e != nil {
			return e
		}
		if out.History, e = s.mappingRecords(ctx, u, id, purpose, true); e != nil {
			return e
		}
		for _, day := range days {
			if !f.ValidDate(day) {
				return field("businessAt", "请核对预查日期")
			}
			out.Coverage = append(out.Coverage, p.MappingWindow{Day: day, Mapping: mappingAt(out.Records, day)})
		}
		rows, e := u.tx.Query(ctx, setupHistory+` AND operation='mapping' AND target=$2 AND revision IN
			(SELECT m.revision FROM payroll.mapping m WHERE m.instance_id=$1 AND m.component_id=$2 AND m.purpose=$3)
			ORDER BY recorded_at DESC`, s.Instance, id, purpose)
		if e != nil {
			return e
		}
		out.Changes, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.SetupChange, error) { return scanChange(r) })
		return e
	})
	return committedResult(out, err)
}
func (s *Store) Map(ctx context.Context, cred f.Credentials, key string, in p.MappingCommand) (p.Mapping, error) {
	return setupWrite(ctx, s, cred, key, "mapping", "", in, func(ctx context.Context, u *unit, rev string) (out p.Mapping, target string, err error) {
		if !f.ValidID(in.Component) {
			return out, "", field("componentId", "请选择稳定组成项")
		}
		comps, e := s.Feed.PayComponents(ctx, u.enterprise, in.Component)
		if e != nil {
			return out, "", e
		}
		if !slices.ContainsFunc(comps, func(v c.PayComponent) bool { return v.Purpose == in.Purpose }) {
			return out, "", field("purpose", "请选择该组成项的工资用途")
		}
		if !f.ValidDate(in.From) {
			return out, "", field("from", "请核对映射生效日期")
		}
		if in.Purpose == "ONE_TIME_BONUS" {
			if in.Factor != 1 || in.Frequency != "ONCE" || in.Item != "BONUS" {
				return out, "", field("item", "一次性奖金只采用最终授予额")
			}
		} else if in.Factor < 1 || in.Factor > 366 || !slices.Contains([]string{"YEAR", "MONTH", "DAY"}, in.Frequency) {
			return out, "", field("factor", "请核对来源频率及折算期数")
		}
		if in.Purpose == c.BasePayPurpose && in.Frequency == "DAY" {
			return out, "", field("frequency", "基本工资仅支持月薪或年薪")
		}
		if in.Purpose == c.BasePayPurpose && in.Item != "BASIC" && in.Item != "REG-BASE" || in.Purpose == "RECURRING_ALLOWANCE" && in.Item != "ALLOWANCE" && in.Item != "MEAL" {
			return out, "", field("item", "请选择适用的目标工资项目")
		}
		ms, e := s.mappingRecords(ctx, u, in.Component, in.Purpose, false)
		if e != nil {
			return out, "", e
		}
		current := mappingAt(ms, in.From)
		if current == nil && in.Expected != "" || current != nil && current.Revision != in.Expected {
			return out, "", conflict("工资项目对应已变化，请重新核对")
		}
		if in.Delete && (current == nil || current.From != in.From) {
			return out, "", field("from", "请选择要删除的生效记录")
		}
		if e = s.ensureScheme(ctx, u); e != nil {
			return out, "", e
		}
		out = p.Mapping{Item: in.Item, Revision: rev, From: in.From, Frequency: in.Frequency, Factor: in.Factor, Deleted: in.Delete}
		if in.Delete {
			out.Item, out.Factor, out.Frequency = current.Item, current.Factor, current.Frequency
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.mapping(instance_id,component_id,purpose,effective_date,revision,frequency,factor,item) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, in.Component, in.Purpose, in.From, rev, out.Frequency, out.Factor, out.Item)
		if e != nil {
			return out, "", e
		}
		if in.Delete {
			if _, e = u.tx.Exec(ctx, "INSERT INTO payroll.mapping_deletion(instance_id,revision,removed_revision) VALUES($1,$2,$3)", s.Instance, rev, current.Revision); e != nil {
				return out, "", e
			}
		}
		var until string
		for _, m := range ms {
			if m.From > in.From {
				until = m.From
				break
			}
		}
		// A first mapping may cover a previously unassigned item. Only the
		// plan dates offering this purpose can add evidence to a regular share.
		offered := []f.Period{}
		if in.Purpose == c.AllowancePurpose && current == nil && !in.Delete {
			periods, err := s.Feed.AllowanceComponentPeriods(ctx, u.enterprise, in.Component, f.Period{From: in.From, Until: until})
			if err != nil {
				return out, "", err
			}
			for _, period := range periods {
				offered = append(offered, period.Period)
			}
		}
		_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND status='READY'
 AND ($5='ONE_TIME_BONUS' OR NOT EXISTS (SELECT FROM payroll.trial_attribution_segment a
    WHERE (a.instance_id,a.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND a.bonus_grant_id IS NOT NULL))
 AND (EXISTS
 (SELECT FROM payroll.trial_earning_line l WHERE (l.instance_id,l.trial_id)=(payroll.trial.instance_id,payroll.trial.id)
    AND CASE WHEN l.bonus_present THEN 'ONE_TIME_BONUS' WHEN l.allowance_present THEN 'RECURRING_ALLOWANCE' ELSE 'BASE_PAY' END=$5
    AND l.component_id=$2::uuid AND daterange(l."from",l.until,'[)') && daterange($3::date,nullif($4,'')::date,'[)'))
 OR ($5='RECURRING_ALLOWANCE' AND EXISTS (SELECT FROM payroll.trial_element_eligibility d
    WHERE (d.instance_id,d.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND d.component_id=$2::uuid
      AND d.period && daterange($3::date,nullif($4,'')::date,'[)')))
 OR EXISTS (SELECT FROM payroll.trial_attribution_segment a JOIN payroll.trial_original o USING(instance_id,trial_id)
    JOIN jsonb_to_recordset($6::jsonb) AS plan("from" date,until date) ON daterange(a."from",a.until,'[)') &&
      (daterange(plan."from",plan.until,'[)') * daterange($3::date,nullif($4,'')::date,'[)'))
    WHERE (a.instance_id,a.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND o.eligibility_count IS NOT NULL
      AND a.bonus_grant_id IS NULL))`,
			s.Instance, in.Component, in.From, until, in.Purpose, offered)
		return out, in.Component, e
	})
}
