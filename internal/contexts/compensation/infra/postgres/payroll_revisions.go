package postgres

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
)

func (s *Store) CompensationRevisions(ctx context.Context, ids []string, span f.Period) (map[string][]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT assignment_id::text, delivery_id::text FROM compensation.award_delivery
 WHERE instance_id=$1 AND assignment_id=ANY($2::uuid[])
 UNION ALL SELECT pay_assignment::text, id::text FROM compensation.allowance_revision
 WHERE instance_id=$1 AND pay_assignment=ANY($2::uuid[]) AND from_date<$4::date
 UNION ALL SELECT g.assignment_id::text, r.id::text FROM compensation.bonus_grant g
 JOIN compensation.bonus_grant_revision r ON (r.instance_id,r.grant_id)=(g.instance_id,g.id)
 WHERE g.instance_id=$1 AND g.assignment_id=ANY($2::uuid[])
 AND g.effective_date>=$3::date AND g.effective_date<$4::date`, s.Instance, ids, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make(map[string][]string, len(ids))
	for rows.Next() {
		var id, revision string
		if e = rows.Scan(&id, &revision); e != nil {
			return nil, e
		}
		out[id] = append(out[id], revision)
	}
	return out, rows.Err()
}

// BasePayThrough returns the most recent dispatched base-pay event that
// intersects the pay window per assignment. Only the consumer knows which
// delivery it actually adopted or how compensation affects a payroll item.
func (s *Store) BasePayThrough(ctx context.Context, ids []string, span f.Period) (map[string]int64, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT d.assignment_id::text,max(d.version)
 FROM compensation.award_delivery d JOIN compensation.delivery_outbox o USING(instance_id,delivery_id)
 WHERE d.instance_id=$1 AND d.assignment_id=ANY($2::uuid[]) AND d.purpose='BASE_PAY'
 AND d.period_from IS NOT NULL AND d.period_from<$4::date AND (d.period_until IS NULL OR d.period_until>$3::date)
 GROUP BY d.assignment_id`, s.Instance, ids, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var last int64
		if e = rows.Scan(&id, &last); e != nil {
			return nil, e
		}
		out[id] = last
	}
	return out, rows.Err()
}
