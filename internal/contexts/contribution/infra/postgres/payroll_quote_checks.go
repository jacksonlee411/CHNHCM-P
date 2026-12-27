package postgres

import (
	"context"
	"errors"

	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only pipeline independent checks on an already locked payroll quote.
// Each item still executes its own statement, including its live predicates.
func (s *Store) checkQuoteLines(ctx context.Context, authority string, lines []p.ObligationLine,
	query string, args func(p.ObligationLine) []any, mismatch func() error) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	q := s.quoteSetup(ctx, tx)
	if q == nil || q.authority != authority || len(lines) != len(d.Kinds()) {
		for _, l := range lines {
			var ok bool
			if err = tx.QueryRow(ctx, query, args(l)...).Scan(&ok); err != nil {
				return dependencyFailure(err)
			}
			if !ok {
				return mismatch()
			}
		}
		return nil
	}
	batch := new(pgx.Batch)
	for _, l := range lines {
		batch.Queue(query, args(l)...)
	}
	results := tx.SendBatch(ctx, batch)
	for range lines {
		var ok bool
		if err = results.QueryRow().Scan(&ok); err != nil {
			if closeErr := results.Close(); closeErr != nil && !errors.Is(err, closeErr) {
				err = errors.Join(err, closeErr)
			}
			return dependencyFailure(err)
		}
		if !ok {
			// Later statements were already sent. A failed transaction must
			// never be classified as missing evidence for just one person.
			if err = results.Close(); err != nil {
				return dependencyFailure(err)
			}
			return mismatch()
		}
	}
	return dependencyFailure(results.Close())
}
