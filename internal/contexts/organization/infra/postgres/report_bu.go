package postgres

import (
	"context"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func (s *Store) ReportBUCode(ctx context.Context, id string) (string, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	var code string
	err = tx.QueryRow(ctx, `SELECT code FROM organization.business_unit WHERE instance_id=$1 AND bu_id=$2`, s.Instance, id).Scan(&code)
	return code, err
}
