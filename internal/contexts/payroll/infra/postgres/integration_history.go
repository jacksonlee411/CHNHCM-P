//go:build integration

package postgres

import (
	"context"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// ImportHistoryFixture restores an already published synthetic two-post
// original into an empty disposable profile. Never part of the application.
func (s *Store) ImportHistoryFixture(ctx context.Context, id, assignment string) (p.Settlement, error) {
	var v p.Settlement
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	e = tx.QueryRow(ctx, `SELECT payroll.candidate_original_result(c.instance_id,c.id)
 FROM payroll.settlement_candidate c WHERE c.instance_id=$1 AND c.id=$2
 AND NOT EXISTS(SELECT FROM payroll.regular_candidate r WHERE r.instance_id=c.instance_id AND r.candidate_id=c.id)
 AND NOT EXISTS(SELECT FROM payroll.sealed_result b WHERE b.instance_id=c.instance_id AND b.person_id=c.person_id AND b.period_id=c.period_id)`, s.Instance, id).Scan(&v)
	if e != nil {
		return v, e
	}
	if v.ID != id || v.BonusOnly || v.Previous != "" || v.Month != "2027-04" || v.GrossCents != 1600000 || v.NetCents != 1600000 || v.Tax.Assignment != assignment || len(v.Net) != 2 || v.Net[0].Cents != 800000 || v.Net[1].Cents != 800000 {
		return p.Settlement{}, notRegular()
	}
	v.ID, v.State, v.Time = f.NewID(), "SEALED", time.Now().UTC().Format(time.RFC3339Nano)
	return v, s.seal(ctx, &unit{tx: tx}, v)
}
