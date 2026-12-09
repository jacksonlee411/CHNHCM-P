package postgres

import (
	"context"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// ManagementTargets returns identity labels, including the first future period.
// Rates use their original grade label, currency and frequency, never pay amounts.
func (s *Store) ManagementTargets(ctx context.Context, enterprise string, ids []string, day string) ([]access.Target, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT 'compplan', h.id::text, h.code, p.name FROM compensation.plan h
 JOIN LATERAL (SELECT r.name FROM compensation.plan_period r WHERE (r.instance_id,r.plan_id)=(h.instance_id,h.id)
 ORDER BY (r.start_date <= $4::date) DESC, abs(r.start_date-$4::date) LIMIT 1) p ON true
 WHERE h.instance_id=$1 AND h.enterprise_id=$2 AND ($3::uuid[] IS NULL OR h.id=ANY($3))
 UNION ALL
 SELECT 'graderate',h.id::text,p.grade_code,concat_ws(' · ',p.grade_name,h.currency,
 CASE h.frequency WHEN 'MONTH' THEN '月薪' WHEN 'YEAR' THEN '年薪' WHEN 'HOUR' THEN '时薪' WHEN 'ONCE' THEN '单次' END)
 FROM compensation.grade_rate h JOIN LATERAL (
 SELECT v.grade_code,v.grade_name FROM compensation.grade_rate_period r JOIN compensation.grade_rate_revision v
 USING(instance_id,rate_id,record_id,revision) WHERE (r.instance_id,r.rate_id)=(h.instance_id,h.id)
 ORDER BY (r.start_date <= $4::date) DESC, abs(r.start_date-$4::date) LIMIT 1) p ON true
 WHERE h.instance_id=$1 AND h.enterprise_id=$2 AND ($3::uuid[] IS NULL OR h.id=ANY($3))`, s.Instance, enterprise, ids, day)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.Target, error) {
		var t access.Target
		err := r.Scan(&t.Kind, &t.ID, &t.Code, &t.Name)
		return t, err
	})
}
