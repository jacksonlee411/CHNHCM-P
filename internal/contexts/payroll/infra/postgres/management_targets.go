package postgres

import (
	"context"
	"errors"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only business identities and designation labels enter the security administration directory.
func (s *Store) ManagementTargets(ctx context.Context, ids []string) ([]a.Target, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("payroll management directory requires transaction")
	}
	rows, e := tx.Query(ctx, `SELECT 'payroll_group',group_id::text,details->>'code',details->>'name' FROM (
 SELECT DISTINCT ON(group_id) group_id,details FROM payroll.group_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR group_id=ANY($2)) ORDER BY group_id,lower(period) DESC) g
 UNION ALL SELECT 'payroll_member',assignment_id::text,coalesce(details->>'recordNumber','0')||' 号任职',details->>'basis' FROM (
 SELECT DISTINCT ON(assignment_id) assignment_id,details FROM payroll.membership_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR assignment_id=ANY($2)) ORDER BY assignment_id,lower(period) DESC) m`, s.Instance, ids)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v a.Target, err error) {
		err = r.Scan(&v.Kind, &v.ID, &v.Code, &v.Name)
		return
	})
}
