package postgres

import (
	"context"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type principalDirectory func(context.Context, string, []string, f.Period) ([]a.Target, error)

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
	var owners []string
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
		owners, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		owners = slices.Compact(owners)
		if len(owners) == 0 {
			return []a.Target{}, nil
		}
	}
	// As in registration maintenance, resolve M02 before locking M11.
	// The single scope per principal keeps its own ID even after a rename.
	if s.StatutoryPrincipals == nil {
		return nil, pending()
	}
	principals, err := s.StatutoryPrincipals(ctx, "tax_principal", owners, period)
	if err != nil {
		return nil, err
	}
	names := make(map[string]a.Target, len(principals))
	for _, p := range principals {
		if p.Kind != "tax_principal" || !f.ValidID(p.ID) || names[p.ID].ID != "" || strings.TrimSpace(p.Code) == "" || strings.TrimSpace(p.Name) == "" {
			return nil, pending()
		}
		names[p.ID] = p
	}
	// Different management views may read the same principals. Only
	// maintenance and ledger writers need the exclusive tax/source lock.
	for _, id := range owners {
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "tax/source/"+s.Instance+"/"+id); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, `SELECT w.id::text,w.authority_id::text FROM tax.withholding_scope w JOIN tax.source_record r ON (r.instance_id,r.scope_id)=(w.instance_id,w.id)
 JOIN tax.withholding_registration t ON (t.instance_id,t.revision)=(r.instance_id,r.revision)
 WHERE w.instance_id=$1 AND ($2::uuid[] IS NULL OR w.id=ANY($2)) AND r.kind='registration' AND r.action<>'delete'
 AND r.period @> $3::date AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
 GROUP BY w.id,w.authority_id HAVING count(*)=1 ORDER BY w.id`, s.Instance, ids, period.From)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []a.Target{}
	for rows.Next() {
		var id, owner string
		if err := rows.Scan(&id, &owner); err != nil {
			return nil, err
		}
		if p, ok := names[owner]; ok {
			out = append(out, a.Target{ID: id, Kind: kind, Code: p.Code, Name: p.Name})
		}
	}
	return out, rows.Err()
}
