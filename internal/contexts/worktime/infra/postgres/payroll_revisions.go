package postgres

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
)

func (s *Store) WorkingTimeRevisions(ctx context.Context, ids []string, span f.Period) (map[string][]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT assignment_id::text, revision::text FROM worktime.publication
 WHERE instance_id=$1 AND assignment_id=ANY($2::uuid[]) AND month>=$3::date AND month<$4::date`, s.Instance, ids, span.From, span.Until)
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
