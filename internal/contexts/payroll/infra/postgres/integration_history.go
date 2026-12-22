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

// RestoreLegacyPublication is only linked into integration builds. Recreate
// an already acknowledged, pre-net-pay command in a disposable transaction,
// including its original receipt. No route or runtime selects this path.
func (s *Store) RestoreLegacyPublication(ctx context.Context, subject, assignment, key string, in p.SettlementCommand) (p.Settlement, error) {
	var zero p.Settlement
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	if !f.ValidID(subject) || !f.ValidID(assignment) || !f.ValidID(key) || !f.ValidID(in.Period) || !f.ValidID(in.Candidate) || in != (p.SettlementCommand{Period: in.Period, Candidate: in.Candidate}) {
		return zero, notRegular()
	}
	u := &unit{tx: tx, subject: subject}
	var v p.Settlement
	err = tx.QueryRow(ctx, `SELECT payroll.candidate_original_result(c.instance_id,c.id)
 FROM payroll.settlement_candidate c WHERE c.instance_id=$1 AND c.id=$2
 AND NOT EXISTS(SELECT FROM payroll.regular_candidate r WHERE r.instance_id=c.instance_id AND r.candidate_id=c.id)`, s.Instance, in.Candidate).Scan(&v)
	if err != nil {
		return zero, err
	}
	if v.BonusOnly || v.ID != in.Candidate || v.Period != in.Period || v.Candidate != v.ID {
		return zero, notRegular()
	}
	if err = dbtx.Lock(ctx, "payroll/settle/"+s.Instance+"/"+v.Person+"/"+v.Period); err != nil {
		return zero, err
	}
	return receipt(ctx, s, u, key, "confirm/"+assignment, in, func() (p.Settlement, error) {
		prior, err := s.settlementHead(ctx, u, v.Person, v.Period)
		if err != nil {
			return zero, err
		}
		if prior.ID != v.Previous {
			return zero, notRegular()
		}
		v.ID, v.State, v.Time = f.NewID(), "SEALED", time.Now().UTC().Format(time.RFC3339Nano)
		return v, s.seal(ctx, u, v)
	})
}
