package postgres

import (
	"bytes"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

func (s *Store) InstallBonusRegister(ctx context.Context, edition int64, appointments, originals, withdrawals int, issuers []string, prefix func(int64, int, int, int) []byte) error {
	if edition == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		ctx = dbtx.With(ctx, tx)
		if err := dbtx.Lock(ctx, "payroll/bonus-register/"+s.Instance); err != nil {
			return err
		}
		ok, e := s.ExternalIssuers(ctx, issuers)
		if e != nil {
			return e
		}
		if !ok {
			return noEvidence()
		}
		var prior int64
		var a, o, w int
		var digest []byte
		err := tx.QueryRow(ctx, "SELECT edition,appointments,originals,withdrawals,digest FROM payroll.bonus_register WHERE instance_id=$1 ORDER BY edition DESC LIMIT 1", s.Instance).Scan(&prior, &a, &o, &w, &digest)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			if edition < prior || !bytes.Equal(digest, prefix(prior, a, o, w)) {
				return noEvidence()
			}
			if edition == prior {
				if appointments != a || originals != o || withdrawals != w {
					return noEvidence()
				}
				return nil
			}
		}
		_, err = tx.Exec(ctx, "INSERT INTO payroll.bonus_register(instance_id,edition,appointments,originals,withdrawals,digest) VALUES($1,$2,$3,$4,$5,$6)", s.Instance, edition, appointments, originals, withdrawals, prefix(edition, appointments, originals, withdrawals))
		return err
	})
}

func (s *Store) currentRegister(ctx context.Context, u *unit) error {
	if s.BonusEdition == 0 {
		return noEvidence()
	}
	if _, err := u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "payroll/bonus-register/"+s.Instance); err != nil {
		return err
	}
	var active bool
	if err := u.tx.QueryRow(ctx, "SELECT $2=(SELECT max(edition) FROM payroll.bonus_register WHERE instance_id=$1)", s.Instance, s.BonusEdition).Scan(&active); err != nil {
		return err
	}
	if !active {
		return noEvidence()
	}
	return nil
}

func (s *Store) saveSegments(ctx context.Context, u *unit, pair string, facts p.BonusStatement) error {
	var rows [][]any
	for side, parts := range [][]p.BonusSegment{facts.PreviousSegments, facts.Segments} {
		for j, part := range parts {
			fees := part.ContributionUses
			if fees == nil {
				fees = []string{}
			}
			rows = append(rows, []any{s.Instance, pair, side == 0, j + 1, part.Assignment, part.Source, "[" + part.From + "," + part.Until + ")", part.BU, part.Location, part.TaxUses, fees, part.RecordNumber})
		}
	}
	batch := &pgx.Batch{}
	for _, r := range rows {
		batch.Queue("INSERT INTO payroll.bonus_statement_segment(instance_id,pair_id,previous_side,position,assignment_id,assignment_source,active,bu,location,tax_uses,contribution_uses,record_number) VALUES($1,$2,$3,$4,$5,$6,$7::text::daterange,$8,$9,$10,$11,$12)", r...)
	}
	return u.tx.SendBatch(ctx, batch).Close()
}
