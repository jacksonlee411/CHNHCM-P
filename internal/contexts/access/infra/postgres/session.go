package postgres

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// A released savepoint and its caller can have different pgx.Tx handles.
// The marker and pre-touch limits follow the physical transaction, including
// rollback to a savepoint. Neither survives transaction end. Limits only narrow
// a freshly read deadline, never authorize access or replace a session row.
type sessionClock struct {
	at, start time.Time
	snapshot  bool
	marker    string
	limits    map[string]int64
}

func sampleSession(ctx context.Context, tx pgx.Tx) (c sessionClock, err error) {
	var raw string
	err = tx.QueryRow(ctx, `SELECT transaction_timestamp(),
 current_setting('transaction_isolation') IN ('repeatable read','serializable'),
 coalesce(nullif(current_setting('chnhcm.guard_id',true),''),set_config('chnhcm.guard_id',gen_random_uuid()::text,true)),
 coalesce(current_setting('chnhcm.activity_limits',true),''),clock_timestamp()`).Scan(&c.start, &c.snapshot, &c.marker, &raw, &c.at)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &c.limits)
	}
	return
}

type sessionKey struct{ instance, subject, id string }

func (k sessionKey) digest() string {
	return hex.EncodeToString(digest(k.instance + "/" + k.subject + "/" + k.id))
}
func (g *guard) sessionKey() sessionKey { return sessionKey{g.p.InstanceID, g.p.ID, g.p.SessionID} }
func (c sessionClock) capped(k sessionKey) bool {
	if len(c.limits) == 0 {
		return false
	}
	until, ok := c.limits[k.digest()]
	return ok && c.at.UnixMicro() >= until
}

// An old idle deadline can be ambiguous only inside an existing snapshot.
// A deadline already past when that transaction began is a real expiration.
func (c sessionClock) idleError(idle time.Time) error {
	if c.snapshot && idle.After(c.start) {
		return access.ErrSessionSnapshotStale
	}
	return denied()
}

func (s *Store) readLiveSession(ctx context.Context, tx pgx.Tx, cred access.Credentials) (r generated.ReadSessionRow, c sessionClock, csrf string, err error) {
	q := generated.New(tx)
	p := generated.ReadSessionParams{InstanceID: s.Instance, TokenDigest: digest(cred.Token)}
	var first sessionKey
	for attempt := 0; ; attempt++ {
		r, err = q.ReadSession(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			err = denied()
		}
		if err != nil {
			return
		}
		c, err = sampleSession(ctx, tx)
		if err != nil {
			return
		}
		key := sessionKey{s.Instance, r.PrincipalID, r.SessionID}
		if attempt != 0 && key != first || c.capped(key) {
			err = denied()
			return
		}
		if r.State == "active" && !r.RevokedAt.Valid && c.at.Before(r.AbsoluteExpiresAt.Time) && !c.at.Before(r.IdleExpiresAt.Time) {
			if attempt == 0 && !c.snapshot {
				// Another request may have committed a renewal between read and clock.
				first = key
				continue
			}
			err = c.idleError(r.IdleExpiresAt.Time)
			return
		}
		csrf, err = validateSession(r, cred, c.at)
		return
	}
}

func (g *guard) checkBinding(ctx context.Context, tx pgx.Tx) error {
	if g.tx.Conn() != tx.Conn() {
		return denied()
	}
	if g.tx == tx {
		return nil
	}
	var marker string
	if err := tx.QueryRow(ctx, "SELECT coalesce(current_setting('chnhcm.guard_id',true),'')").Scan(&marker); err != nil {
		return err
	}
	if marker == "" || marker != g.marker {
		return denied()
	}
	return nil
}

func (g *guard) lockSession(ctx context.Context) (time.Time, error) {
	k := g.sessionKey()
	var until time.Time
	err := g.tx.QueryRow(ctx, `SELECT least(idle_expires_at,absolute_expires_at)
 FROM access.session WHERE instance_id=$1 AND principal_id=$2 AND session_id=$3
 AND revoked_at IS NULL FOR UPDATE`, k.instance, k.subject, k.id).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, denied()
	}
	if err != nil {
		return time.Time{}, err
	}
	c, err := sampleSession(ctx, g.tx)
	if err != nil {
		return time.Time{}, err
	}
	if c.marker != g.marker || !c.at.Before(until) || c.capped(k) {
		return time.Time{}, denied()
	}
	if c.limits == nil {
		c.limits = make(map[string]int64)
	}
	d := k.digest()
	if prev, ok := c.limits[d]; ok && prev <= until.UnixMicro() {
		return time.UnixMicro(prev), nil
	}
	c.limits[d] = until.UnixMicro()
	raw, err := json.Marshal(c.limits)
	if err != nil {
		return time.Time{}, err
	}
	_, err = g.tx.Exec(ctx, "SELECT set_config('chnhcm.activity_limits',$1,true)", string(raw))
	return until, err
}

func (g *guard) touch(ctx context.Context) error {
	return generated.New(g.tx).TouchSession(ctx, generated.TouchSessionParams{
		InstanceID: g.p.InstanceID, SessionID: g.p.SessionID, AccessedAt: stamp(g.now),
	})
}

func (g *guard) RecordSessionActivity(ctx context.Context) error {
	if _, err := g.lockSession(ctx); err != nil {
		return err
	}
	if err := g.touch(ctx); err != nil {
		return err
	}
	return g.validateSessions(ctx)
}

type sessionEnd struct {
	key            sessionKey
	idle, absolute time.Time
}

func (g *guard) collectSessions(keys map[sessionKey]bool) {
	keys[g.sessionKey()] = true
	for _, child := range g.dependents {
		child.collectSessions(keys)
	}
}

// Fetch the distinct identities in one statement through the live outer
// transaction, even if the deciding child savepoint has been released.
func (g *guard) validateSessions(ctx context.Context) error {
	keys := make(map[sessionKey]bool)
	g.collectSessions(keys)
	var instances, subjects, ids []string
	for k := range keys {
		instances = append(instances, k.instance)
		subjects = append(subjects, k.subject)
		ids = append(ids, k.id)
	}
	checked := make(map[sessionKey]time.Time)
	for {
		rows, err := g.tx.Query(ctx, `SELECT s.instance_id::text,s.principal_id::text,s.session_id::text,s.idle_expires_at,s.absolute_expires_at
 FROM unnest($1::text[],$2::text[],$3::text[]) AS k(i,p,sid)
 JOIN access.session s ON s.instance_id=k.i::uuid AND s.principal_id=k.p::uuid AND s.session_id=k.sid::uuid
 WHERE s.revoked_at IS NULL`, instances, subjects, ids)
		if err != nil {
			return err
		}
		ends, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v sessionEnd, err error) {
			err = r.Scan(&v.key.instance, &v.key.subject, &v.key.id, &v.idle, &v.absolute)
			return
		})
		if err != nil {
			return err
		}
		if len(ends) != len(keys) {
			return denied()
		}
		clock, err := sampleSession(ctx, g.tx)
		if err != nil {
			return err
		}
		if clock.marker != g.marker {
			return denied()
		}
		retry, stale := false, false
		for _, end := range ends {
			if !keys[end.key] || !clock.at.Before(end.absolute) || clock.capped(end.key) {
				return denied()
			}
			if clock.at.Before(end.idle) {
				continue
			}
			if clock.snapshot {
				if !end.idle.After(clock.start) {
					return denied()
				}
				stale = true
				continue
			}
			// Re-read only for a newly crossed limit. A later statement may
			// encounter the next identity crossing its own independent deadline.
			if old, ok := checked[end.key]; ok && !end.idle.After(old) {
				return denied()
			}
			checked[end.key] = end.idle
			retry = true
		}
		if retry {
			continue
		}
		if err := g.validateUseAt(clock.at); err != nil {
			return err
		}
		if stale {
			return access.ErrSessionSnapshotStale
		}
		return nil
	}
}
