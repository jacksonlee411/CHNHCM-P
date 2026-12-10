package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Some earlier actual assignments precede an M01 directory entry. Preserve their stable person ID.
func (s *Store) ReportPersonIdentity(ctx context.Context, instance, person string) (name, number string, err error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", "", err
	}
	err = tx.QueryRow(ctx, `SELECT n.name,p.number FROM personnel.person p JOIN personnel.identity_payload n
		ON (n.instance_id,n.person_id,n.version)=(p.instance_id,p.person_id,p.head)
		WHERE p.instance_id=$1 AND p.person_id=$2`, instance, person).Scan(&name, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return
}
