package postgres

import (
	"context"
	"errors"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.SeparateService = (*Store)(nil)

func (s *Store) SeparateCurrent(ctx context.Context, person, month string) (*p.Assessment, bool, error) {
	var priorOK bool
	v, uses, err := s.currentWithUses(ctx, person, month, &priorOK)
	if err != nil {
		return nil, false, err
	}
	return v, v == nil || priorOK && uses > 0 && len(v.AuthorityRevisions) == 2*uses, nil
}

func (s *Store) CheckSeparate(ctx context.Context, person, month string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if err := dbtx.Lock(ctx, "tax/deductions/"+s.Instance+"/"+person); err != nil {
		return false, err
	}
	var blocked bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.regular_assessment a JOIN tax.assessment x USING(instance_id,revision)
 WHERE x.instance_id=$1 AND x.person_id=$2 AND x.month=$3)
 OR EXISTS(SELECT FROM tax.ledger l JOIN tax.opening o ON (o.instance_id,o.ledger_id)=(l.instance_id,l.id)
 WHERE l.instance_id=$1 AND l.person_id=$2 AND l.income_year=extract(year FROM $3::date)
 AND NOT EXISTS(SELECT FROM tax.source_record r WHERE r.instance_id=o.instance_id AND r.previous=o.revision))`, s.Instance, person, month+"-01").Scan(&blocked)

	if err != nil {
		return false, err
	}
	return !blocked, nil
}

func (s *Store) SeparateOriginal(ctx context.Context, revision string) (out f.PairedOriginal, err error) {
	if revision == "" {
		return out, nil
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	v := &out.Seal
	var from, until, issued, expires time.Time
	err = tx.QueryRow(ctx, `SELECT original_id::text,source_version,pair_id::text,counterpart_id::text,statement_hash,appointment_id::text,issuer_id::text,
 trusted_from,trusted_until,issued_at,expires_at,public_key,signature FROM tax.bonus_source WHERE instance_id=$1 AND revision=$2`, s.Instance, revision).Scan(
		&v.Original, &v.Version, &out.Pair, &out.Other, &out.Statement, &v.Appointment, &v.Issuer, &from, &until, &issued, &expires, &v.PublicKey, &v.Signature)
	if errors.Is(err, pgx.ErrNoRows) {
		return f.PairedOriginal{}, nil
	}
	if err != nil {
		return f.PairedOriginal{}, err
	}
	v.ValidFrom, v.ValidUntil = from.UTC().Format(time.RFC3339), until.UTC().Format(time.RFC3339)
	v.IssuedAt, v.ExpiresAt = issued.UTC().Format(time.RFC3339), expires.UTC().Format(time.RFC3339)
	return out, nil
}

func (s *Store) AcceptSeparate(ctx context.Context, person, assignment, month, subject, operator string, refs []string, in p.SeparateDecision) (p.Assessment, error) {
	var empty p.Assessment
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	b := in.Source
	a := b.Seal
	if !f.ValidID(a.Original) || !f.ValidID(b.Pair) || !f.ValidID(b.Other) || len(a.Signature) != 64 || a.Issuer == subject {
		return empty, f.Fail(409, "STATUTORY_VERSION", "请核对原单发的税务责任原件")
	}
	out, err := s.Confirm(ctx, person, assignment, month, subject, operator, in.Request, refs, in.Confirmation)
	if err != nil {
		return empty, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.bonus_source(instance_id,revision,original_id,source_version,pair_id,counterpart_id,statement_hash,appointment_id,issuer_id,
 trusted_from,trusted_until,issued_at,expires_at,public_key,signature)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		s.Instance, out.Revision, a.Original, a.Version, b.Pair, b.Other, b.Statement, a.Appointment, a.Issuer, a.ValidFrom, a.ValidUntil, a.IssuedAt, a.ExpiresAt, a.PublicKey, a.Signature)
	if err != nil {
		return empty, err
	}
	return out, nil
}

func (s *Store) BeginSeparate(ctx context.Context, subject string) (string, error) {
	key := f.NewID()
	return key, dbtx.Lock(ctx, "tax/request/"+s.Instance+"/"+subject+"/"+key)
}

// An outbox notification identifies a source. It cannot replace the entry
// posted against that source in the same sealing transaction.
func (s *Store) SeparateAdopted(ctx context.Context, result, previous string, original p.Assessment) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.commitment WHERE instance_id=$1 AND result_id=$2
        AND entry_kind='adopted' AND previous_result IS NOT DISTINCT FROM nullif($3,'')::uuid
        AND person_id=$4 AND month=$5 AND authority_id=$6 AND source_revision=$7 AND amount_cents=$8
        AND $9=(SELECT 2*b.authority_use_count::bigint FROM tax.assessment b
                WHERE b.instance_id=$1 AND b.revision=$7 AND b.authority_use_count>0))`,
		s.Instance, result, previous, original.Person, original.Month+"-01", original.Authority, original.Revision, original.AmountCents, int64(len(original.AuthorityRevisions))).Scan(&ok)
	return ok, err
}

// LegacySeparate checks the immutable basis and both possible newer source
// markers together. A missing marker by itself never proves a legacy basis.
func (s *Store) LegacySeparate(ctx context.Context, person, month, revision string) (*p.Assessment, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if !f.ValidID(revision) {
		return nil, nil
	}
	var v p.Assessment
	var uses int
	err = scanOriginal(tx.QueryRow(ctx, `SELECT `+originalColumns+`, b.authority_use_count
 FROM tax.assessment b
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.month=$3 AND b.revision=$4
 AND NOT EXISTS (SELECT FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$4)
 AND NOT EXISTS (SELECT FROM tax.bonus_source WHERE instance_id=$1 AND revision=$4)`, s.Instance, person, month+"-01", revision), &v, &uses)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if uses <= 0 || len(v.AuthorityRevisions) != 2*uses {
		return nil, nil
	}
	return &v, nil
}
