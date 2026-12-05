package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Store) ManagementTargets(ctx context.Context, ids []string) ([]access.Target, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("management directory requires a transaction")
	}
	day := time.Now().In(time.FixedZone("CST", 8*60*60)).Format(time.DateOnly)
	rows, e := tx.Query(ctx, `SELECT 'position',p.id::text,p.code,v.data_name
 FROM staffing.position p JOIN staffing.position_read r ON (p.instance_id,p.id,p.source_id)=(r.instance_id,r.object_id,r.source_id)
 JOIN staffing.position_revision v ON (v.instance_id,v.object_id,v.record_id,v.revision)=(r.instance_id,r.object_id,r.record_id,r.revision)
 WHERE p.instance_id=$1 AND ($2::uuid[] IS NULL OR p.id=ANY($2)) AND r.valid_period @> $3::date`, s.Instance, ids, day)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.Target, error) {
		var t access.Target
		err := r.Scan(&t.Kind, &t.ID, &t.Code, &t.Name)
		return t, err
	})
}

func (s *Store) PayGrades(ctx context.Context, day string, protect bool) ([]access.ScopeValue, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("grade directory requires a transaction")
	}
	query := `SELECT h.id::text,h.code,r.fact->'data'->>'name' FROM staffing.grade h JOIN staffing.grade_read r
 ON (r.instance_id,r.object_id,r.source_id)=(h.instance_id,h.id,h.source_id)
 WHERE h.instance_id=$1 AND r.valid_period @> $2::date AND r.fact->>'type'<>'DEACTIVATE' ORDER BY h.id`
	if protect {
		query += " FOR SHARE OF h"
	}
	rows, e := tx.Query(ctx, query, s.Instance, day)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.ScopeValue, error) {
		var v access.ScopeValue
		e := r.Scan(&v.ID, &v.Code, &v.Name)
		return v, e
	})
}
