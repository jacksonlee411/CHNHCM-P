package dbtx

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

// Require prevents a participating domain from opening a second transaction.
func Require(ctx context.Context) (pgx.Tx, error) {
	tx, ok := From(ctx)
	if !ok {
		return nil, errors.New("a caller-owned transaction is required")
	}
	return tx, nil
}

func Lock(ctx context.Context, key string) error {
	tx, err := Require(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key)
	return err
}
