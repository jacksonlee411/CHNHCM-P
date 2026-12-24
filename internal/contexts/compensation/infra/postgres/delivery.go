package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func feedTx(ctx context.Context) (pgx.Tx, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("delivery feed requires a bound transaction")
	}
	return tx, nil
}

// Share the stable composition catalog, including items retained by prior plan
// revisions. Payroll configuration requires no access to any person's award.
func (s *Store) PayComponents(ctx context.Context, enterprise, id string) ([]c.PayComponent, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT plan_code,id,code,name,frequency,purpose FROM (
 SELECT DISTINCT ON (part.component_id::text,purpose) p.code plan_code,part.component_id::text id,part.code code,part.name name,CASE WHEN part.nature IN ('BONUS','PERFORMANCE') THEN 'ONCE' ELSE part.frequency END frequency,
 CASE WHEN part.nature='BASIC' THEN 'BASE_PAY' WHEN part.nature IN ('BONUS','PERFORMANCE') THEN 'ONE_TIME_BONUS' ELSE 'RECURRING_ALLOWANCE' END purpose
 FROM compensation.plan p JOIN compensation.plan_version v ON (v.instance_id,v.plan_id)=(p.instance_id,p.id)
 JOIN compensation.plan_component part ON (part.instance_id,part.plan_id,part.record_id,part.revision)=(v.instance_id,v.plan_id,v.record_id,v.revision)
 WHERE p.instance_id=$1 AND p.enterprise_id=$2 AND ($3='' OR part.component_id::text=$3) AND (part.nature IN ('BASIC','ALLOWANCE') OR (part.nature IN ('BONUS','PERFORMANCE') AND part.method='PERCENT' AND part.frequency='YEAR'))
 ORDER BY part.component_id::text,purpose,v.recorded_at DESC,v.id DESC) c ORDER BY plan_code,code,id,purpose`, s.Instance, enterprise, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[c.PayComponent])
}

// A component number is unique within a plan revision. A reference by
// number alone is safe only when every retained version agrees on its plan.
const componentOwnerSQL = `SELECT pc.component_id, min(pc.plan_id::text) AS owner
  FROM compensation.plan_component pc JOIN compensation.plan p
    ON (p.instance_id,p.id)=(pc.instance_id,pc.plan_id)
  WHERE pc.instance_id=$1 AND p.enterprise_id=$2 AND ($3::uuid IS NULL OR pc.component_id=$3)
  GROUP BY pc.component_id HAVING count(DISTINCT pc.plan_id)=1`

func (s *Store) ComponentPlan(ctx context.Context, enterprise, component string) (string, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return "", err
	}
	var plan string
	err = tx.QueryRow(ctx, "SELECT owner FROM ("+componentOwnerSQL+") eligible", s.Instance, enterprise, component).Scan(&plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return plan, err
}

func (s *Store) RuleSources(ctx context.Context, enterprise string, span foundation.Period) ([]c.PayComponent, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH unique_component AS (`+componentOwnerSQL+`),
    choices AS (
        SELECT DISTINCT ON (part.component_id,part.nature) p.code plan_code,part.component_id::text id,
             part.code,part.name,part.frequency,CASE part.nature WHEN 'BASIC' THEN 'BASE_PAY' ELSE 'RECURRING_ALLOWANCE' END purpose
        FROM compensation.plan p JOIN compensation.plan_period v ON (p.instance_id,p.id)=(v.instance_id,v.plan_id)
        JOIN compensation.plan_component part ON (part.instance_id,part.plan_id,part.record_id,part.revision)=(v.instance_id,v.plan_id,v.record_id,v.revision)
        JOIN unique_component u ON u.component_id=part.component_id AND u.owner=p.id::text
        WHERE p.instance_id=$1 AND p.enterprise_id=$2 AND v.active AND part.nature IN ('BASIC','ALLOWANCE')
          AND v.valid_period && daterange($4::date,nullif($5,'')::date,'[)')
        ORDER BY part.component_id,part.nature,v.start_date,v.revision)
    SELECT plan_code,id,code,name,frequency,purpose FROM choices ORDER BY plan_code,code,purpose,id`, s.Instance, enterprise, nil, span.From, span.Until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[c.PayComponent])
}

// RecurringPayFrequencies covers all eligible uses in the actual rule period.
// The display catalog keeps one registered version per purpose and is not a
// substitute for the effective plan timeline.
func (s *Store) RecurringPayFrequencies(ctx context.Context, enterprise, component string, span foundation.Period) ([]string, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	// Fixed awards retain their quote after a catalog change. Only the
	// effective base-pay timeline and the latest allowance publication count.
	if err = s.readAllowancePublication(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH latest AS (
		SELECT DISTINCT ON(source_id) instance_id,source_id,version
		FROM compensation.allowance_outbox WHERE instance_id=$1 ORDER BY source_id,version DESC
	), scope AS (
		SELECT id FROM compensation.plan WHERE instance_id=$1 AND enterprise_id=$2
	)
	SELECT part.frequency
		FROM scope p JOIN compensation.plan_period v ON v.instance_id=$1 AND v.plan_id=p.id
		JOIN compensation.plan_component part ON (part.instance_id,part.plan_id,part.record_id,part.revision)=(v.instance_id,v.plan_id,v.record_id,v.revision)
		WHERE v.active AND part.component_id=$3 AND part.nature IN ('BASIC','ALLOWANCE')
		AND v.valid_period && daterange($4::date,nullif($5,'')::date,'[)')
	UNION
	SELECT d.effective_frequency
		FROM compensation.award_period a JOIN compensation.award_delivery d USING(instance_id,assignment_id,award_id,revision)
		JOIN scope p ON d.effective_plan_id=p.id
		WHERE a.instance_id=$1 AND d.purpose='BASE_PAY' AND d.effective_component_id=$3
		AND a.valid_period && daterange($4::date,nullif($5,'')::date,'[)')
	UNION
	SELECT a.quote_frequency
		FROM latest JOIN compensation.allowance_event_part a USING(instance_id,source_id,version)
		JOIN scope p ON p.id=a.quote_plan_id WHERE a.quote_component_id=$3
		AND daterange(a.part_from,a.part_until,'[)') && daterange($4::date,nullif($5,'')::date,'[)')
	ORDER BY 1`, s.Instance, enterprise, component, span.From, span.Until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) AllowanceComponentPeriods(ctx context.Context, enterprise, component string, span foundation.Period) ([]c.AllowanceComponentPeriod, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT v.start_date::text,coalesce(v.until_date::text,''),part.component_id::text,p.code,part.code,part.name
		FROM compensation.plan p JOIN compensation.plan_period v ON (v.instance_id,v.plan_id)=(p.instance_id,p.id)
		JOIN compensation.plan_component part ON (part.instance_id,part.plan_id,part.record_id,part.revision)=(v.instance_id,v.plan_id,v.record_id,v.revision)
		WHERE p.instance_id=$1 AND p.enterprise_id=$2 AND v.active AND part.nature='ALLOWANCE'
		AND v.valid_period && daterange(nullif($3,'')::date,nullif($4,'')::date,'[)')
		AND ($5='' OR part.component_id=nullif($5,'')::uuid)
		ORDER BY part.component_id,v.start_date`, s.Instance, enterprise, span.From, span.Until, component)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (part c.AllowanceComponentPeriod, err error) {
		err = row.Scan(&part.From, &part.Until, &part.ID, &part.PlanCode, &part.Code, &part.Name)
		return
	})
}
func (s *Store) DeliveryHead(ctx context.Context, assignment string) (n int64, err error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(max(version),0) FROM compensation.award_delivery WHERE instance_id=$1 AND assignment_id=$2 AND purpose='BASE_PAY'`, s.Instance, assignment).Scan(&n)
	return
}
func (s *Store) DeliveryAt(ctx context.Context, assignment string, version int64) (out c.Delivery, err error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT compensation.award_delivery_event(d) FROM compensation.delivery_outbox o JOIN compensation.award_delivery d USING(instance_id,delivery_id)
 WHERE d.instance_id=$1 AND d.assignment_id=$2 AND d.purpose='BASE_PAY' AND d.version=$3`, s.Instance, assignment, version).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		err = unavailable()
	}
	return
}

// The current source timeline resolves corrections, inserted awards and withdrawals.
func (s *Store) PeriodDeliveries(ctx context.Context, span foundation.Period, selection c.DeliverySelection) ([]c.PeriodDelivery, error) {
	if !selection.Valid() {
		return nil, unavailable()
	}
	assignment := selection.Assignment
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	if err = s.readAllowancePublication(ctx, tx); err != nil {
		return nil, err
	}
	// Start a roster or assignment at its overlapping periods, not at all
	// past revisions of each award. The unique published revision supplies
	// exactly one original per selected period. A person starts at its owner.
	key := assignment
	const baseColumns = `SELECT p.start_date::text,coalesce(p.until_date::text,''),compensation.award_delivery_event(d)
 FROM compensation.award_period p `
	baseSQL := baseColumns + `CROSS JOIN LATERAL (
  SELECT d FROM compensation.award_delivery d
  WHERE (d.instance_id,d.assignment_id,d.award_id,d.revision)=(p.instance_id,p.assignment_id,p.award_id,p.revision)
   AND d.purpose='BASE_PAY' LIMIT 1
 ) published
 WHERE p.instance_id=$1 AND p.valid_period && daterange($2,$3,'[)') AND ($4='' OR p.assignment_id=nullif($4,'')::uuid)`
	if selection.Person != "" {
		key = selection.Person
		baseSQL = baseColumns + `JOIN compensation.award_delivery d USING(instance_id,assignment_id,award_id,revision)
 WHERE p.instance_id=$1 AND d.purpose='BASE_PAY' AND p.valid_period && daterange($2,$3,'[)') AND d.person_id=$4`
	}
	rows, err := tx.Query(ctx, baseSQL+` ORDER BY p.assignment_id,p.start_date`, s.Instance, span.From, span.Until, key)
	if err != nil {
		return nil, err
	}
	base, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v c.PeriodDelivery, err error) {
		err = row.Scan(&v.Period.From, &v.Period.Until, &v.Delivery)
		return
	})
	if err != nil {
		return nil, err
	}
	latest := `WITH latest AS (
 SELECT DISTINCT ON(source_id) e,source_id,version FROM compensation.allowance_outbox e WHERE instance_id=$1 ORDER BY source_id,version DESC
)`
	filter := ""
	parts := `AND ($4='' OR p.assignment_id=nullif($4,'')::uuid)`
	if selection.Person != "" {
		// Find all sources ever owned by this person. Resolve each real
		// latest event before checking its owner, then keep all its parts.
		latest = `WITH latest AS (
 SELECT last_event.e,owned.source_id,(last_event.e).version FROM (
  SELECT DISTINCT source_id FROM compensation.allowance_outbox WHERE instance_id=$1 AND person_id=$4
 ) owned CROSS JOIN LATERAL (
  SELECT e FROM compensation.allowance_outbox e WHERE e.instance_id=$1 AND e.source_id=owned.source_id ORDER BY version DESC LIMIT 1
 ) last_event
)`
		filter = `WHERE (e).person_id=$4`
		parts = `AND p.source_id=ANY(ARRAY(SELECT source_id FROM latest))`
	}
	// Extract overlapping parts once. A nested loop driven by the latest
	// events can repeatedly walk all rows of a small instance. Restrict
	// person reads to their source keys, then match the exact latest version.
	rows, err = tx.Query(ctx, latest+`, parts AS MATERIALIZED (
 SELECT p AS part,p.source_id,p.version FROM compensation.allowance_event_part p
 WHERE p.instance_id=$1 AND daterange(p.part_from,p.part_until,'[)') && daterange($2::date,$3::date,'[)') `+parts+`
)
SELECT compensation.allowance_delivery_header(e),compensation.allowance_part_original(part)
FROM latest JOIN parts USING(source_id,version)
`+filter+` ORDER BY (part).assignment_id,(part).part_from,(part).source_id,(part).part_ordinal`, s.Instance, span.From, span.Until, key)
	if err != nil {
		return nil, err
	}
	allowances, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v c.PeriodDelivery, e error) {
		var part c.AllowancePart
		if e = r.Scan(&v.Delivery, &part); e != nil {
			return
		}
		v.Period, v.Issue = part.Period, part.Issue
		v.Delivery.Assignment, v.Delivery.TermSource, v.Delivery.Effective = part.Assignment, part.TermSource, &part.Quote
		return
	})
	if err != nil {
		return nil, err
	}
	all := append(base, allowances...)
	var grants []c.BonusGrant
	if selection.Person != "" {
		grants, err = s.PersonBonuses(ctx, selection.Person, span)
	} else {
		grants, err = s.BonusGrants(ctx, assignment, span)
	}
	if err != nil {
		return nil, err
	}
	for _, g := range grants {
		all = append(all, s.bonusDelivery(g))
	}
	return all, nil
}

func (s *Store) bonusDelivery(g c.BonusGrant) c.PeriodDelivery {
	day, _ := time.Parse(time.DateOnly, g.Effective)
	period := foundation.Period{From: g.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
	quote := c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: g.ID, Revision: cmp.Or(g.Revision, g.ID)}, PayMeasure: c.PayMeasure{Currency: "CNY", Frequency: "ONCE", Unit: "PER_AWARD"}, Amount: fmt.Sprintf("%d.%02d", g.Cents/100, g.Cents%100), Component: g.Component, ComponentName: g.Name}
	action := "GRANT"
	if g.Withdrawn {
		action = "WITHDRAW"
	} else if g.Version > 1 {
		action = "CORRECT"
	}
	event := c.Delivery{Period: period, ID: g.ID, Source: g.ID, Instance: s.Instance, Assignment: g.Assignment, Person: g.Person, Purpose: "ONE_TIME_BONUS", Version: int64(max(1, g.Version)), Action: action, Original: quote, Effective: &quote}
	return c.PeriodDelivery{Period: period, Delivery: event, Bonus: &g}
}

// Every published revision belongs to its original pay assignment. For a current-only
// read, select the latest revision before filtering out moved or withdrawn grants.
func (s *Store) AssignmentBonusDeliveries(ctx context.Context, assignment string, history bool) ([]c.PeriodDelivery, error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH assigned AS (
 SELECT g.id,1 AS version,compensation.bonus_original_grant(g) AS fact,g.withdrawn,g.effective_date FROM compensation.bonus_grant g
 JOIN compensation.bonus_outbox o ON (o.instance_id,o.grant_id)=(g.instance_id,g.id)
 WHERE g.instance_id=$1 AND g.assignment_id=$2::text::uuid
 UNION ALL
 SELECT r.grant_id,r.version,compensation.bonus_revised_grant(r),r.withdrawn,r.effective_date FROM compensation.bonus_grant_revision r
 JOIN compensation.bonus_revision_outbox o ON (o.instance_id,o.revision_id)=(r.instance_id,r.id)
 WHERE r.instance_id=$1 AND r.assignment_id=$2::text::uuid)
 SELECT a.fact FROM assigned a WHERE $3 OR (NOT coalesce(a.withdrawn,false) AND NOT EXISTS (
  SELECT FROM compensation.bonus_grant_revision newer
  JOIN compensation.bonus_revision_outbox o ON (o.instance_id,o.revision_id)=(newer.instance_id,newer.id)
  WHERE newer.instance_id=$1 AND newer.grant_id=a.id AND newer.version>a.version))
 ORDER BY a.effective_date DESC,a.id,a.version DESC`, s.Instance, assignment, history)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c.PeriodDelivery, error) {
		var g c.BonusGrant
		err := row.Scan(&g)
		return s.bonusDelivery(g), err
	})
}
func deliveryQuote(r awardRow) c.Quote {
	b := r.adoption.Basis
	steps := []string{}
	if r.adoption.FullTimeFactor != "" {
		steps = append(steps, "全职基本月薪 "+r.adoption.FullTimeAmount+" × 全职当量 "+r.adoption.FullTimeFactor+"，四舍五入到分")
	}
	return c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: r.ID, Revision: r.Revision}, PayMeasure: r.adoption.measure(), Amount: r.Amount,
		Plan: b.PlanID, PlanRevision: b.PlanRevision, RateRevision: b.RateRevision, Component: b.ComponentID, ComponentName: b.ComponentName, Applied: steps}
}
func receiptOf(d c.Delivery, key string) c.DeliveryReceipt {
	return c.DeliveryReceipt{AwardRevisionRef: d.Original.AwardRevisionRef, ID: d.ID, Version: d.Version, Purpose: d.Purpose, Submission: key, From: d.From, Until: d.Until}
}

// The caller holds the award timeline lock. Capture the actual replacement after the source change.
func (s *Store) createDelivery(ctx context.Context, u *unit, r awardRow) error {
	t := r.adoption.Term
	head, e := s.DeliveryHead(ctx, r.Assignment)
	if e != nil {
		return e
	}
	d := c.Delivery{ID: foundation.NewID(), Instance: s.Instance, Person: t.Person, Assignment: r.Assignment, Employer: t.Employer, TermSource: t.Source,
		Version: head + 1, Purpose: c.BasePayPurpose, Action: r.Action, Reason: r.Reason, DecidedAt: r.Day, RecordedAt: r.RecordedAt, Original: deliveryQuote(r)}
	if r.Note != "" {
		d.Reason = r.Note
	}
	d.From = r.Day
	if head > 0 {
		pred, e := s.DeliveryAt(ctx, r.Assignment, head)
		if e != nil {
			return e
		}
		d.Previous = pred.ID
	}
	if e = u.tx.QueryRow(ctx, `SELECT coalesce(min(start_date)::text,'') FROM compensation.award_period WHERE instance_id=$1 AND assignment_id=$2 AND start_date>$3`, s.Instance, r.Assignment, r.Day).Scan(&d.Until); e != nil {
		return e
	}
	if r.Action == "WITHDRAW" {
		prior, e := s.previousAward(ctx, u, r.Assignment, r.Day)
		if e != nil {
			return e
		}
		if prior != nil {
			q := deliveryQuote(*prior)
			d.Effective = &q
		}
	} else {
		d.Effective = &d.Original
	}
	_, e = u.tx.Exec(ctx, `SELECT compensation.insert_award_delivery_event($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.Instance, r.Assignment, d.Purpose, d.Version, d.ID, r.ID, r.Revision, optional(d.Previous), d)
	if e != nil {
		return e
	}
	_, e = u.tx.Exec(ctx, "INSERT INTO compensation.delivery_outbox(instance_id,delivery_id) VALUES($1,$2)", s.Instance, d.ID)
	return e
}
func (s *Store) readDeliveryReceipt(ctx context.Context, u *unit, key string) (out c.DeliveryReceipt, err error) {
	var d c.Delivery
	err = u.tx.QueryRow(ctx, `SELECT compensation.award_delivery_event(d) FROM compensation.delivery_receipt r JOIN compensation.award_delivery d USING(instance_id,delivery_id)
 WHERE r.instance_id=$1 AND r.subject_id=$2 AND r.request_id=$3`, s.Instance, u.guard.Principal().ID, key).Scan(&d)
	if err != nil {
		return
	}
	if _, err = s.readOriginal(ctx, u, d.Original.ID, d.Original.Revision, true); err != nil {
		return
	}
	return receiptOf(d, key), nil
}
func (s *Store) DeliveryReceipt(ctx context.Context, cred foundation.Credentials, key string) (out c.DeliveryReceipt, err error) {
	if !foundation.ValidID(key) {
		return out, unavailable()
	}
	err = s.readSalaryWithActivity(ctx, cred, false, func(ctx context.Context, u *unit) error {
		var e error
		out, e = s.readDeliveryReceipt(ctx, u, key)
		if errors.Is(e, pgx.ErrNoRows) {
			return unavailable()
		}
		return e
	})
	if err != nil {
		return c.DeliveryReceipt{}, err
	}
	return
}

// Restore the current effective periods of pre-existing awards. Recheck each
// assignment under its normal writer lock so concurrent starts are idempotent.
func (s *Store) ResumeBasePay(ctx context.Context) error {
	const missing = `NOT EXISTS (SELECT FROM compensation.award_delivery d WHERE
 (d.instance_id,d.award_id,d.revision)=(p.instance_id,p.award_id,p.revision))`
	rows, err := s.Pool.Query(ctx, "SELECT DISTINCT p.assignment_id::text FROM compensation.award_period p WHERE p.instance_id=$1 AND "+missing+" ORDER BY 1", s.Instance)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			ctx := dbtx.With(ctx, tx)
			u := &unit{tx: tx}
			if err := u.lock(ctx, "base-pay/term/"+s.Instance+"/"+id); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, awardSelect+`JOIN compensation.award_period p USING(instance_id,award_id,revision)
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND `+missing+" ORDER BY p.start_date", s.Instance, id)
			if err != nil {
				return err
			}
			originals, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (awardRow, error) { return scanAward(row) })
			if err != nil {
				return err
			}
			for _, r := range originals {
				if err := s.createDelivery(ctx, u, r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
