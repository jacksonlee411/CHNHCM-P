package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type onceInputAttribution struct {
	f.Period
	a.PayrollAttribution
}

type onceInputRecord struct {
	p.OnceInput
	window              f.Period
	payerRule           string
	unitProgramRevision string
	scope               []onceInputAttribution
	overrideOptions     []string
	overrideLocations   map[string]overrideLocation
}

const onceInputColumns = `input_id::text,revision::text,coalesce(predecessor::text,''),withdrawn,assignment_id::text,
period_id::text,calendar_id::text,calendar_revision::text,element_id::text,business_at::text,lower(applies)::text,upper(applies)::text,
coalesce(stop_until::text,''),directive,coalesce(override_target,''),coalesce(trim_scale(amount)::text,''),
coalesce(trim_scale(rate)::text,''),coalesce(trim_scale(units)::text,''),coalesce(unit,''),operator_id::text,recorded_at,coalesce(unit_program_revision::text,'')`

func scanOnceInput(row pgx.Row) (out onceInputRecord, err error) {
	var value p.OnceInputValue
	var at time.Time
	target := &out.Target
	err = row.Scan(&out.ID, &out.Revision, &out.Predecessor, &out.Withdrawn, &target.Assignment, &target.Period, &target.Calendar,
		&out.CalendarRevision, &target.Element, &target.BusinessAt, &out.window.From, &out.window.Until,
		&out.StopUntil, &out.Directive, &out.OverrideTarget, &value.Amount, &value.Rate, &value.Units, &value.Unit, &out.Operator, &at, &out.unitProgramRevision)
	if err != nil {
		return out, err
	}
	if value != (p.OnceInputValue{}) {
		out.Value = &value
	}
	out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	return
}

func (s *Store) onceInputRecord(ctx context.Context, u *unit, id, revision string) (onceInputRecord, error) {
	var row pgx.Row
	if revision == "" {
		row = u.tx.QueryRow(ctx, `SELECT `+onceInputColumns+` FROM payroll.once_input_current WHERE instance_id=$1 AND input_id=$2`, s.Instance, id)
	} else {
		row = u.tx.QueryRow(ctx, `SELECT `+onceInputColumns+` FROM payroll.once_input_revision WHERE instance_id=$1 AND input_id=$2 AND revision=$3`, s.Instance, id, revision)
	}
	input, err := scanOnceInput(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return input, missing()
	}
	if err != nil {
		return input, err
	}
	input.scope, err = s.inputAttributions(ctx, u, input.Revision)
	return input, err
}

func (s *Store) inputAttributions(ctx context.Context, u *unit, revision string) ([]onceInputAttribution, error) {
	rows, err := u.tx.Query(ctx, `SELECT lower(period)::text,upper(period)::text,payer_id::text,definition_id::text,group_id::text
FROM payroll.once_input_attribution WHERE instance_id=$1 AND input_revision=$2 ORDER BY position`, s.Instance, revision)
	if err != nil {
		return nil, err
	}
	scope, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (fact onceInputAttribution, err error) {
		err = row.Scan(&fact.From, &fact.Until, &fact.Payer, &fact.Definition, &fact.Group)
		return
	})
	if err == nil && len(scope) == 0 {
		err = conflict("一次计薪输入缺少原计薪归属")
	}
	return scope, err
}

func (s *Store) currentOnceInputs(ctx context.Context, u *unit, assignment, period string) ([]onceInputRecord, error) {
	rows, err := u.tx.Query(ctx, `SELECT `+onceInputColumns+` FROM payroll.once_input_current
WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND NOT withdrawn ORDER BY business_at,input_id`, s.Instance, assignment, period)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (onceInputRecord, error) { return scanOnceInput(row) })
}

func (s *Store) appendOnceInput(ctx context.Context, u *unit, record *onceInputRecord) error {
	target := record.Target
	value := p.OnceInputValue{}
	if record.Value != nil {
		value = *record.Value
	}
	var at time.Time
	err := u.tx.QueryRow(ctx, `INSERT INTO payroll.once_input_revision
(instance_id,input_id,revision,predecessor,withdrawn,assignment_id,period_id,calendar_id,calendar_revision,element_id,
 business_at,applies,stop_until,directive,override_target,amount,rate,units,unit,operator_id,unit_program_revision)
VALUES ($1,$2,$3,nullif($4,'')::uuid,$5,$6,$7,$8,$9,$10,$11::date,daterange($12::date,$13::date,'[)'),
nullif($14,'')::date,$15,nullif($16,''),nullif($17,'')::numeric,nullif($18,'')::numeric,nullif($19,'')::numeric,nullif($20,''),$21,nullif($22,'')::uuid)
RETURNING recorded_at`, s.Instance, record.ID, record.Revision, record.Predecessor, record.Withdrawn, target.Assignment, target.Period,
		target.Calendar, record.CalendarRevision, target.Element, target.BusinessAt, record.window.From, record.window.Until, record.StopUntil,
		record.Directive, record.OverrideTarget, value.Amount, value.Rate, value.Units, value.Unit, u.subject, record.unitProgramRevision).Scan(&at)
	if err != nil {
		return err
	}
	record.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	record.Operator = u.subject
	var batch pgx.Batch
	for i, attribution := range record.scope {
		batch.Queue(`INSERT INTO payroll.once_input_attribution
(instance_id,input_revision,position,period,payer_id,definition_id,group_id)
VALUES ($1,$2,$3,daterange($4::date,$5::date,'[)'),$6,$7,$8)`, s.Instance, record.Revision, i+1,
			attribution.From, attribution.Until, attribution.Payer, attribution.Definition, attribution.Group)
	}
	return u.tx.SendBatch(ctx, &batch).Close()
}

func (s *Store) onceInputOverrideConflict(ctx context.Context, u *unit, record onceInputRecord) error {
	if record.Directive != string(d.OverrideInput) || record.Withdrawn {
		return nil
	}
	target := record.Target
	// Registered windows are an upper bound. A later revision can split
	// one recurring allowance without changing the allowance ID.
	rows, err := u.tx.Query(ctx, `SELECT business_at::text,lower(applies)::text,upper(applies)::text FROM payroll.once_input_current
WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND calendar_id=$4 AND element_id=$5
AND input_id<>$6 AND NOT withdrawn AND directive='OVERRIDE'
AND (override_target=$7 OR (split_part($7,'/',1)<>'award' AND split_part(override_target,'/',1)=split_part($7,'/',1)))
AND applies && daterange($8::date,$9::date,'[)')`,
		s.Instance, target.Assignment, target.Period, target.Calendar, target.Element, record.ID, record.OverrideTarget,
		record.window.From, record.window.Until)
	if err != nil {
		return err
	}
	type priorOverride struct {
		day  string
		span f.Period
	}
	overlapping, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v priorOverride, err error) {
		err = row.Scan(&v.day, &v.span.From, &v.span.Until)
		return
	})
	if err != nil || len(overlapping) == 0 {
		return err
	}
	if !strings.HasPrefix(record.OverrideTarget, "award/") {
		return conflict("同一普通计薪目标已有重叠覆盖")
	}
	sources, err := s.Feed.PeriodDeliveries(ctx, monthPeriod(target.BusinessAt[:7]), target.Assignment)
	if err != nil {
		return err
	}
	for _, old := range overlapping {
		window, found := currentAdoptedOverride(sources, record.OverrideTarget, old.day, old.span)
		if !found || record.window.Overlaps(window) {
			return conflict("同一普通计薪目标已有重叠覆盖")
		}
	}
	return nil
}
