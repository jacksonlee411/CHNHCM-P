package postgres

import (
	"bytes"
	"context"
	"errors"
	"time"

	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

const preferenceColumns = "effective_date::text,revision::text,entries,deleted,operator_name,recorded_at"

func readPreference(row pgx.Row) (v cfg.Recommendation, err error) {
	var at time.Time
	err = row.Scan(&v.From, &v.Revision, &v.Entries, &v.Deleted, &v.Operator, &at)
	v.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	return
}
func preferenceTx(ctx context.Context) (pgx.Tx, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("recommendation requires a transaction")
	}
	return tx, nil
}
func (s *Store) RecommendationAt(ctx context.Context, enterprise, day string) (cfg.Recommendation, error) {
	tx, e := preferenceTx(ctx)
	if e != nil {
		return cfg.Recommendation{}, e
	}
	v, e := readPreference(tx.QueryRow(ctx, "SELECT "+preferenceColumns+" FROM configuration.plan_recommendation_period WHERE instance_id=$1 AND enterprise_id=$2 AND period @> $3::date", s.Instance, enterprise, day))
	if errors.Is(e, pgx.ErrNoRows) {
		return cfg.Recommendation{}, nil
	}
	return v, e
}
func (s *Store) RecommendationHistory(ctx context.Context, enterprise string) ([]cfg.Recommendation, error) {
	tx, e := preferenceTx(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, "SELECT "+preferenceColumns+" FROM configuration.plan_recommendation_revision WHERE instance_id=$1 AND enterprise_id=$2 ORDER BY ordinal DESC", s.Instance, enterprise)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (cfg.Recommendation, error) { return readPreference(row) })
}
func (s *Store) RecommendationReceipt(ctx context.Context, enterprise, subject, key string, digest []byte) (cfg.Recommendation, error) {
	tx, e := preferenceTx(ctx)
	if e != nil {
		return cfg.Recommendation{}, e
	}
	var saved []byte
	e = tx.QueryRow(ctx, "SELECT digest FROM configuration.plan_recommendation_revision WHERE instance_id=$1 AND enterprise_id=$2 AND subject_id=$3 AND request_id=$4", s.Instance, enterprise, subject, key).Scan(&saved)
	if errors.Is(e, pgx.ErrNoRows) {
		return cfg.Recommendation{}, nil
	}
	if e != nil {
		return cfg.Recommendation{}, e
	}
	if !bytes.Equal(saved, digest) {
		return cfg.Recommendation{}, f.Fail(409, "X02_REQUEST_CONFLICT", "同一申请号的推荐顺序办理内容已变化")
	}
	return readPreference(tx.QueryRow(ctx, "SELECT "+preferenceColumns+" FROM configuration.plan_recommendation_revision WHERE instance_id=$1 AND enterprise_id=$2 AND subject_id=$3 AND request_id=$4", s.Instance, enterprise, subject, key))
}
func (s *Store) AppendRecommendation(ctx context.Context, enterprise, subject, key string, digest []byte, v cfg.Recommendation) (cfg.Recommendation, error) {
	tx, e := preferenceTx(ctx)
	if e != nil {
		return cfg.Recommendation{}, e
	}
	return readPreference(tx.QueryRow(ctx, `INSERT INTO configuration.plan_recommendation_revision(instance_id,enterprise_id,revision,effective_date,entries,deleted,subject_id,request_id,digest,operator_name)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+preferenceColumns, s.Instance, enterprise, f.NewID(), v.From, v.Entries, v.Deleted, subject, key, digest, v.Operator))
}
