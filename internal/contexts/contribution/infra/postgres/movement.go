package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.Collections = (*Store)(nil)

// Only a previously authorized event in the caller's transaction may
// contribute an outside receipt or hold. The same event line cannot be
// spent against a different person, month, or kind.
func (s *Store) RecordMovement(ctx context.Context, in p.Movement) (p.Allocation, error) {
	var zero p.Allocation
	if !ids(in.Person, in.Obligation, in.Revision, in.Event, in.Line) || in.Kind != "other" && in.Kind != "reservation" ||
		(in.Original == "" && in.Cents <= 0) || (in.Original != "" && (!ids(in.Original) || in.Cents >= 0)) {
		return zero, invalid()
	}
	period, e := monthPeriod(in.Month)
	if e != nil {
		return zero, e
	}
	if _, e = s.enterprise(ctx, s.guard); e != nil {
		return zero, e
	}
	tx, _ := dbtx.Require(ctx)
	var account, source string
	e = tx.QueryRow(ctx, `SELECT a.account_id::text,l.enrollment_version::text FROM contribution.obligation_account a
 JOIN contribution.obligation_line l ON a.instance_id=l.instance_id AND l.obligation_id=a.id
 WHERE a.instance_id=$1 AND a.id=$2 AND l.revision=$3 AND a.person_id=$4 AND a.month=$5`,
		s.Instance, in.Obligation, in.Revision, in.Person, period.From).Scan(&account, &source)
	if errors.Is(e, pgx.ErrNoRows) {
		return zero, missing()
	}
	if e != nil {
		return zero, e
	}
	fact := scope{account, in.Person, in.Obligation, in.Revision, source, period}
	if _, e = s.check(ctx, s.guard, fact, "enroll"); e != nil {
		return zero, e
	}
	if e = dbtx.Lock(ctx, "contribution/movement/"+s.Instance+"/"+in.Event+"/"+in.Line); e != nil {
		return zero, e
	}
	var old p.Allocation
	var kind string
	e = tx.QueryRow(ctx, `SELECT source_kind,id::text,obligation_id::text,revision::text,coalesce(original_id::text,''),cents
 FROM contribution.collection WHERE instance_id=$1 AND source_kind IN ('other','reservation') AND movement_id=$2 AND source_line=$3`, s.Instance, in.Event, in.Line).
		Scan(&kind, &old.ID, &old.Obligation, &old.Revision, &old.Original, &old.Cents)
	if e == nil {
		if kind != in.Kind || old.Obligation != in.Obligation || old.Revision != in.Revision || old.Original != in.Original || old.Cents != in.Cents {
			return zero, conflict()
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return zero, e
	}
	head, e := s.Current(ctx, in.Person, in.Month)
	if e != nil {
		return zero, e
	}
	if head == nil {
		return zero, conflict()
	}
	if in.Original != "" {
		// The release addresses the original version even after a reassessment.
		var reversible bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.collection c WHERE c.instance_id=$1 AND c.id=$2
 AND c.obligation_id=$3 AND c.revision=$4 AND c.source_kind=$5 AND c.cents>0 AND -c.cents=$6 AND c.original_id IS NULL
 AND NOT EXISTS(SELECT FROM contribution.collection r WHERE r.instance_id=c.instance_id AND r.original_id=c.id))`,
			s.Instance, in.Original, in.Obligation, in.Revision, in.Kind, in.Cents).Scan(&reversible)
		if e != nil {
			return zero, e
		}
		if !reversible {
			return zero, conflict()
		}
	} else {
		q, e := s.refresh(ctx, *head)
		if e != nil {
			return zero, e
		}
		var available bool
		for _, l := range q.Lines {
			if l.ID == in.Obligation && l.Revision == in.Revision && l.AvailableCents >= in.Cents {
				frozen, err := s.heldForReview(ctx, l.ID)
				if err != nil {
					return zero, err
				}
				available = !frozen
			}
		}
		if !available {
			return zero, conflict()
		}
	}
	out := p.Allocation{ID: f.NewID(), Obligation: in.Obligation, Revision: in.Revision, Original: in.Original, Cents: in.Cents}
	_, e = tx.Exec(ctx, `INSERT INTO contribution.collection VALUES ($1,$2,$3,$4,$5,$6,$7,nullif($8,'')::uuid,$9)`,
		s.Instance, out.ID, in.Obligation, in.Revision, in.Kind, in.Event, in.Line, in.Original, in.Cents)
	if e != nil {
		return zero, e
	}
	return out, nil
}

func (s *Store) heldForReview(ctx context.Context, id string) (bool, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return false, e
	}
	var pending bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.collection c
 JOIN contribution.reservation_review v ON v.instance_id=c.instance_id AND v.reservation_id=c.id
 WHERE c.instance_id=$1 AND c.obligation_id=$2 AND NOT EXISTS(SELECT FROM contribution.collection n
 WHERE n.instance_id=c.instance_id AND n.original_id=c.id))`, s.Instance, id).Scan(&pending)
	return pending, dependencyFailure(e)
}
