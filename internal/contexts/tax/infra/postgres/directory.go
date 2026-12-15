package postgres

import (
	"context"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// StatutoryTargets is only for the authorized X03 management directory.
// The registration number and all personal evidence stay within tax.
func (s *Store) StatutoryTargets(ctx context.Context, kind string, ids []string, period f.Period) ([]a.Target, error) {
	day, err := time.Parse(time.DateOnly, period.From)
	if err != nil || kind != "tax_withholding" || !period.Valid() || (day.AddDate(0, 0, 1).Format(time.DateOnly) != period.Until && !(period.From == "9999-12-31" && period.Until == "")) {
		return nil, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if ids != nil {
		if len(ids) == 0 {
			return []a.Target{}, nil
		}
		for _, id := range ids {
			if !f.ValidID(id) {
				return nil, pending()
			}
		}
		rows, err := tx.Query(ctx, `SELECT authority_id::text FROM tax.withholding_scope WHERE instance_id=$1 AND id=ANY($2::uuid[]) ORDER BY authority_id`, s.Instance, ids)
		if err != nil {
			return nil, err
		}
		owners, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, id := range slices.Compact(owners) {
			if err = dbtx.Lock(ctx, "tax/source/"+s.Instance+"/"+id); err != nil {
				return nil, err
			}
		}
	}
	rows, err := tx.Query(ctx, `SELECT w.id::text FROM tax.withholding_scope w JOIN tax.source_record r ON (r.instance_id,r.scope_id)=(w.instance_id,w.id)
 JOIN tax.withholding_registration t ON (t.instance_id,t.revision)=(r.instance_id,r.revision)
 WHERE w.instance_id=$1 AND ($2::uuid[] IS NULL OR w.id=ANY($2)) AND r.kind='registration' AND r.action<>'delete'
 AND r.period @> $3::date AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
 GROUP BY w.id HAVING count(*)=1 ORDER BY w.id`, s.Instance, ids, period.From)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (a.Target, error) {
		var id string
		err := row.Scan(&id)
		return a.Target{ID: id, Kind: kind, Code: id, Name: "扣缴范围 " + id}, err
	})
}
