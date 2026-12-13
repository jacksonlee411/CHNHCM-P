package postgres

import (
	"context"
	"errors"
	"slices"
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
	overriddenAllowance string
	unitProgramRevision string
	availableUnit       string
	scope               []onceInputAttribution
	priorEffect         onceInputEffect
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
FROM payroll.once_input_attribution WHERE instance_id=$1 AND input_revision=$2 AND prior_effect_calendar_revision IS NULL ORDER BY position`, s.Instance, revision)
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
	queue := func(scope []onceInputAttribution, revision string) {
		for _, attribution := range scope {
			batch.Queue(`INSERT INTO payroll.once_input_attribution
(instance_id,input_revision,position,period,payer_id,definition_id,group_id,prior_effect_calendar_revision)
VALUES ($1,$2,$3,daterange($4::date,$5::date,'[)'),$6,$7,$8,nullif($9,'')::uuid)`, s.Instance, record.Revision, batch.Len()+1,
				attribution.From, attribution.Until, attribution.Payer, attribution.Definition, attribution.Group, revision)
		}
	}
	queue(record.scope, "")
	queue(record.priorEffect.scope, record.priorEffect.calendarRevision)
	return u.tx.SendBatch(ctx, &batch).Close()
}

func (s *Store) onceInputOverrideConflict(ctx context.Context, u *unit, record onceInputRecord) error {
	if record.Directive != string(d.OverrideInput) || record.Withdrawn {
		return nil
	}
	// An award is resolved for the current quote and rule instance.
	// The member may have left this calendar and returned in that span.
	// A retained ordinary override can cover just a subrange, so its
	// overlap check still uses the accepted window.
	target := record.Target
	rows, err := u.tx.Query(ctx, `SELECT business_at::text FROM payroll.once_input_current
WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND calendar_id=$4 AND element_id=$5
AND input_id<>$6 AND NOT withdrawn AND directive='OVERRIDE'
AND (override_target=$7 OR (split_part($7,'/',1)<>'award' AND split_part(override_target,'/',1)=split_part($7,'/',1)))
AND applies && daterange($8::date,$9::date,'[)')`,
		s.Instance, target.Assignment, target.Period, target.Calendar, target.Element, record.ID, record.OverrideTarget,
		record.window.From, record.window.Until)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			return err
		}
		if !strings.HasPrefix(record.OverrideTarget, "award/") || slices.ContainsFunc(record.scope, func(part onceInputAttribution) bool { return part.Includes(day) }) {
			return conflict("同一普通计薪目标已有重叠覆盖")
		}
	}
	return rows.Err()
}

// The successor owns this evidence. Only a replay of its successful
// command needs it. Ordinary revision reads deliberately omit it.
type onceInputEffect struct {
	calendarRevision string
	scope            []onceInputAttribution
}

func (effect *onceInputEffect) add(prior onceInputRecord, revision, group string, part onceInputAttribution) error {
	n := len(effect.scope)
	if revision == "" || group != part.Group || !part.Valid() || part.Until == "" || part.From < prior.window.From || part.Until > prior.window.Until ||
		n > 0 && (effect.calendarRevision != revision || effect.scope[n-1].Until > part.From) {
		return conflict("无法核对一次输入办理时的实际计薪归属")
	}
	effect.calendarRevision = revision
	effect.scope = append(effect.scope, part)
	return nil
}

func (s *Store) recordedInputEffect(ctx context.Context, u *unit, prior, next onceInputRecord) (out onceInputEffect, err error) {
	// Use a left join so a mismatched calendar cannot silently remove a
	// recorded segment from the authority check.
	rows, err := u.tx.Query(ctx, `SELECT a.position,a.prior_effect_calendar_revision::text,coalesce(c.group_id::text,''),
 lower(a.period)::text,upper(a.period)::text,a.payer_id::text,a.definition_id::text,a.group_id::text
 FROM payroll.once_input_attribution a
 LEFT JOIN payroll.calendar_revision r ON (a.instance_id,a.prior_effect_calendar_revision)=(r.instance_id,r.revision) AND NOT r.deleted
 LEFT JOIN payroll.member_calendar c ON (r.instance_id,r.calendar_id)=(c.instance_id,c.id) AND c.id=$3 AND c.period_id=$4
 WHERE a.instance_id=$1 AND a.input_revision=$2 AND a.prior_effect_calendar_revision IS NOT NULL
 ORDER BY a.position`, s.Instance, next.Revision, prior.Target.Calendar, prior.Target.Period)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var position int
		var revision, group string
		var seg onceInputAttribution
		if err = rows.Scan(&position, &revision, &group, &seg.From, &seg.Until, &seg.Payer, &seg.Definition, &seg.Group); err != nil {
			return out, err
		}
		if position != len(next.scope)+len(out.scope)+1 {
			return out, conflict("一次输入办理时的计薪归属顺序不完整")
		}
		if err = out.add(prior, revision, group, seg); err != nil {
			return out, err
		}
	}
	return out, rows.Err()
}
