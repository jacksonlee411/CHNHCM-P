package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

const raiseRelationsFile = "00090_raise_cycle_relations.sql"

// A supported old ledger can contain an original ID with a missing target.
// Keep the delivered SQL intact and count every affected source row in its transaction.
func raiseRelationsMigration(files fs.FS) *goose.Migration {
	up := func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `LOCK TABLE compensation.raise_cycle, compensation.raise_line,
			compensation.raise_receipt, compensation.raise_allocation IN ACCESS EXCLUSIVE MODE;
			LOCK TABLE compensation.award_revision IN SHARE ROW EXCLUSIVE MODE;
			SAVEPOINT raise_originals`); err != nil {
			return err
		}
		err := runMigrationUp(ctx, tx, files, raiseRelationsFile)
		var constraint *pgconn.PgError
		if !errors.As(err, &constraint) || constraint.Code != "23503" || constraint.SchemaName != "compensation" ||
			(constraint.TableName != "raise_line" && constraint.TableName != "raise_receipt") {
			return err
		}
		if _, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT raise_originals"); rollbackErr != nil {
			return errors.Join(err, rollbackErr)
		}
		// The original SQL already validated input types before installing these FKs.
		var defects sql.NullString
		countErr := tx.QueryRowContext(ctx, `WITH missing(field) AS (
			SELECT 'compensation.raise_line.basis' FROM compensation.raise_line l
			WHERE l.basis ?& ARRAY['baseAwardId','baseRevision'] AND NOT EXISTS (
				SELECT FROM compensation.award_revision a WHERE (a.instance_id,a.assignment_id,a.award_id,a.revision)=
					(l.instance_id,l.assignment_id,(l.basis->>'baseAwardId')::uuid,(l.basis->>'baseRevision')::uuid))
			UNION ALL
			SELECT 'compensation.raise_receipt.fact' FROM compensation.raise_receipt r
			WHERE NOT EXISTS (SELECT FROM compensation.raise_cycle c WHERE (c.instance_id,c.id)=(r.instance_id,(r.fact->>'cycleId')::uuid))
			OR (r.fact ?& ARRAY['lineId','version'] AND NOT EXISTS (
				SELECT FROM compensation.raise_allocation a WHERE (a.instance_id,a.line_id,a.version)=
					(r.instance_id,(r.fact->>'lineId')::uuid,(r.fact->>'version')::integer)))
			OR (r.fact ?& ARRAY['awardId','revision'] AND NOT EXISTS (
				SELECT FROM compensation.award_revision a WHERE (a.instance_id,a.award_id,a.revision)=
					(r.instance_id,(r.fact->>'awardId')::uuid,(r.fact->>'revision')::uuid)))
		) SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field)
		  FROM (SELECT field,count(*) n FROM missing GROUP BY field) counts`).Scan(&defects)
		if countErr != nil || !defects.Valid {
			return errors.Join(err, countErr)
		}
		return fmt.Errorf("unmatched raise references (rows): %s", defects.String)
	}
	return goose.NewGoMigration(90, &goose.GoFunc{RunTx: up}, &goose.GoFunc{RunTx: func(context.Context, *sql.Tx) error {
		return errors.New("raise history requires forward migration")
	}})
}
