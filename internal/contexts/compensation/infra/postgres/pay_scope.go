package postgres

import (
	"context"
	"errors"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// A stable plan may be needed to dispose of an original award after retirement.
// Only its identifying fields enter the management directory.
func (s *Store) PayPlans(ctx context.Context, day string, protect bool) ([]access.ScopeValue, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("plan directory requires a transaction")
	}
	query := `SELECT h.id::text,h.code,r.name,coalesce(r.measure,'') FROM compensation.plan h
 CROSS JOIN LATERAL (SELECT p.name, (SELECT string_agg(DISTINCT CASE c.frequency WHEN 'MONTH' THEN '月薪' WHEN 'YEAR' THEN '年薪' END, '、')
 FROM compensation.plan_component c WHERE (c.instance_id,c.plan_id,c.record_id,c.revision)=(p.instance_id,p.plan_id,p.record_id,p.revision) AND c.nature='BASIC') AS measure FROM compensation.plan_period p
 WHERE p.instance_id=h.instance_id AND p.plan_id=h.id AND EXISTS(SELECT FROM compensation.plan_component c WHERE (c.instance_id,c.plan_id,c.record_id,c.revision)=(p.instance_id,p.plan_id,p.record_id,p.revision) AND c.nature='BASIC')
 ORDER BY (p.start_date <= $2::date) DESC,abs(p.start_date-$2::date) LIMIT 1) r
 WHERE h.instance_id=$1 ORDER BY h.id`
	if protect {
		query += " FOR SHARE OF h"
	}
	rows, e := tx.Query(ctx, query, s.Instance, day)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.ScopeValue, error) {
		var v access.ScopeValue
		e := r.Scan(&v.ID, &v.Code, &v.Name, &v.Measure)
		return v, e
	})
}
