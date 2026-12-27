package dbtx

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// IndexedRead reduces the planner's preference for sequential scans only
// during read. Close rows inside read and return the read error. Do not
// perform writes or acquire business locks in the callback. As with any
// failed SQL command, abort the enclosing transaction on a restore error.
func IndexedRead(ctx context.Context, tx pgx.Tx, read func() error) error {
	var changed bool
	e := tx.QueryRow(ctx, `SELECT CASE WHEN current_setting('enable_seqscan')::boolean
 THEN set_config('enable_seqscan','off',true)='off' ELSE false END`, pgx.QueryExecModeExec).Scan(&changed)
	if e != nil {
		return e
	}
	e = read()
	if changed {
		if _, restore := tx.Exec(ctx, "SET LOCAL enable_seqscan=on"); restore != nil {
			return errors.Join(e, restore)
		}
	}
	return e
}
