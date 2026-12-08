package postgres

import (
	"context"
	"errors"

	r "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) handoffUnit(ctx context.Context, c f.Credentials, offer string, forUpdate bool) (*unit, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("offer handoff requires the staffing transaction")
	}
	guard, e := s.Guard(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if forUpdate {
		if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "recruiting.offer:"+s.Instance+offer); e != nil {
			return nil, e
		}
	}
	return &unit{Store: s, tx: tx, actor: guard.Principal().ID, session: guard.Principal().SessionID, cred: c}, nil
}
func (s *Store) OfferForHire(ctx context.Context, c f.Credentials, id, expected string, forUpdate bool) (v r.Offer, err error) {
	u, e := s.handoffUnit(ctx, c, id, forUpdate)
	if e != nil {
		return v, e
	}
	v, e = u.load(ctx, id, expected)
	if e != nil {
		return r.Offer{}, e
	}
	// The staffing handoff exposes only the arrangement and the adoption keys.
	v.Quote, v.Basis = nil, ""
	ok, e := u.visible(ctx, v, "read")
	if e != nil {
		return r.Offer{}, e
	}
	if !ok {
		return r.Offer{}, f.Fail(403, "OFFER_DENIED", "当前权限无法核对原录用")
	}
	var accepted *string
	e = u.tx.QueryRow(ctx, `SELECT h.version=$3,(SELECT x.accepted_version FROM recruiting.hire_handoff x LEFT JOIN recruiting.handoff_cancellation c USING(instance_id,offer_id,accepted_version) WHERE x.instance_id=h.instance_id AND x.offer_id=h.offer_id AND $3 IN (x.accepted_version,x.converted_version,c.cancelled_version))::text FROM recruiting.offer_head h WHERE h.instance_id=$1 AND h.offer_id=$2`, s.Instance, id, v.Version).Scan(&v.Current, &accepted)
	if e != nil {
		return r.Offer{}, e
	}
	if accepted != nil {
		v.AcceptedVersion = *accepted
	}
	return v, nil
}

// Follow the recorded conversion backwards. A later cancellation, acceptance or
// conversion of the same offer does not change this hire's source.
func (s *Store) AcceptedQuoteForHire(ctx context.Context, c f.Credentials, person, assignment, offerID, handoffVersion, hireAction, hireRevision string) (r.AcceptedOfferQuote, error) {
	var empty r.AcceptedOfferQuote
	u, err := s.handoffUnit(ctx, c, offerID, false)
	if err != nil {
		return empty, err
	}
	unavailable := f.Fail(409, "OFFER_HANDOFF_SOURCE", "无法核对所选任职的录用交接原件")
	for _, key := range []string{person, assignment, offerID, handoffVersion, hireAction, hireRevision} {
		if !f.ValidID(key) {
			return empty, unavailable
		}
	}
	var accepted string
	err = u.tx.QueryRow(ctx, `WITH RECURSIVE ancestry(version,previous,operation) AS (
		SELECT v.version,v.previous,v.operation FROM recruiting.hire_handoff h
		JOIN recruiting.offer o ON (o.instance_id,o.id)=(h.instance_id,h.offer_id)
		JOIN recruiting.offer_revision cv ON (cv.instance_id,cv.offer_id,cv.version)=(h.instance_id,h.offer_id,h.converted_version)
		JOIN recruiting.offer_revision v ON (v.instance_id,v.offer_id,v.version)=(h.instance_id,h.offer_id,h.accepted_version)
		WHERE h.instance_id=$1 AND h.offer_id=$2 AND h.accepted_version=$3 AND o.person_id=$4
		  AND h.assignment_id=$5 AND h.hire_action=$6 AND h.hire_revision=$7
		  AND cv.operation='convert' AND cv.status='converted' AND cv.previous=v.version AND v.status='accepted'
		UNION
		SELECT p.version,p.previous,p.operation FROM ancestry a JOIN recruiting.offer_revision p
		  ON p.instance_id=$1 AND p.offer_id=$2 AND p.version=a.previous
		WHERE a.operation IN ('reserve','release') AND p.status='accepted'
	) SELECT version FROM ancestry WHERE operation='accept'`, s.Instance, offerID, handoffVersion, person, assignment, hireAction, hireRevision).Scan(&accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, unavailable
	}
	if err != nil {
		return empty, err
	}
	original, err := u.load(ctx, offerID, accepted)
	if err != nil {
		return empty, err
	}
	for _, scope := range []string{"read", "read_quote"} {
		ok, err := u.visible(ctx, original, scope)
		if err != nil {
			return empty, err
		}
		if !ok {
			return empty, f.Fail(403, "OFFER_DENIED", "当前权限无法读取录用报价原件")
		}
	}
	return r.AcceptedOfferQuote{OfferID: offerID, AcceptedRevision: accepted, Quote: original.Quote}, nil
}
func (s *Store) CompleteHire(ctx context.Context, c f.Credentials, v r.Offer, result r.HireResult) (string, error) {
	u, e := s.handoffUnit(ctx, c, v.ID, true)
	if e != nil {
		return "", e
	}
	current, e := u.load(ctx, v.ID, "")
	if e != nil {
		return "", e
	}
	if current.Version != v.Version || current.Status != "accepted" {
		return "", f.Fail(409, "OFFER_CHANGED", "录用状态或预留已变化，请从原录用核对")
	}
	current.Segments = beforeDate(current.Segments, v.Arrival)
	saved, e := u.append(ctx, current, "convert", "converted", v.Arrival, "按已接受录用办理入职")
	if e != nil {
		return "", e
	}
	_, e = u.tx.Exec(ctx, `INSERT INTO recruiting.hire_handoff VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Instance, v.ID, v.Version, saved.Version, result.Action, result.Revision, result.Assignment)
	return saved.Version, e
}
func (s *Store) CancelHireConversion(ctx context.Context, c f.Credentials, ref r.HandoffRef, action, revision, day string) error {
	u, e := s.handoffUnit(ctx, c, ref.Offer, true)
	if e != nil {
		return e
	}
	v, e := u.load(ctx, ref.Offer, "")
	if e != nil {
		return e
	}
	var current bool
	if e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM recruiting.hire_handoff WHERE instance_id=$1 AND offer_id=$2 AND accepted_version=$3 AND converted_version=$4)`, s.Instance, ref.Offer, ref.Version, v.Version).Scan(&current); e != nil {
		return e
	}
	if !current || v.Status != "converted" {
		return f.Fail(409, "OFFER_CHANGED", "该入职所采用的录用转换已变化")
	}
	// Conversion already retained exactly the pre-arrival commitments.
	// Undoing the hire must preserve that history.
	saved, e := u.append(ctx, v, "cancel_conversion", "issued", day, "未来入职已撤销，原转换结束")
	if e != nil {
		return e
	}
	_, e = u.tx.Exec(ctx, `INSERT INTO recruiting.handoff_cancellation VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, ref.Offer, ref.Version, saved.Version, action, revision)
	return e
}
