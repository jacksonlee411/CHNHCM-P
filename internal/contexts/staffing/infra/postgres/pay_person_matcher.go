package postgres

import (
	"context"

	"chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var _ public.PayPersonMatcher = (*Store)(nil)

func (s *Store) SamePayPerson(ctx context.Context, assignments []string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if len(assignments) == 0 {
		return false, nil
	}
	for _, id := range assignments {
		if !foundation.ValidID(id) {
			return false, nil
		}
	}

	// ANY matches each immutable (instance_id, id) at most once. Comparing
	// with the original length rejects both duplicate and missing IDs.
	var same bool
	err = tx.QueryRow(ctx, `SELECT count(*) = cardinality($2::uuid[]) AND count(DISTINCT person_id) = 1
		FROM staffing.assignment WHERE instance_id = $1 AND id = ANY($2::uuid[])`,
		s.Instance, assignments).Scan(&same)
	if err != nil {
		return false, err
	}
	return same, nil
}
