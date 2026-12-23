package postgres

import (
	"context"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// An active replay is the only operation that writes a conditional session
// activity. The authenticated time is fixed by the original guard. Neither a
// later witness nor a subsequent read gets to move it forward.
type replayActivity struct {
	instance, session, id       string
	authenticated, lower, until time.Time
	observed                    time.Time
}

func replayUncertain() error {
	return f.Fail(503, "ACCESS_REPLAY_UNAVAILABLE", "暂时无法核实原申请及登录状态，请稍后查回原申请。")
}

func (g *guard) BindReplayDay(day string) error {
	if g.now.In(f.Shanghai).Format(time.DateOnly) != day {
		return denied()
	}
	g.rememberManagementDay()
	return nil
}

func (g *guard) replayLimit(ctx context.Context) (time.Time, error) {
	start := g.lastObserved
	end, ok := ctx.Deadline()
	if !ok || start.IsZero() {
		return time.Time{}, replayUncertain()
	}
	// Pair the earlier DB observation with the later, smaller remaining
	// duration. The effective window is left-closed, right-open.
	limit := start.Add(time.Until(end)).Truncate(time.Microsecond)
	if g.sessionLife.until.Before(limit) {
		limit = g.sessionLife.until
	}
	d := g.now.In(f.Shanghai)
	midnight := time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, d.Location())
	if midnight.Before(limit) {
		limit = midnight
	}
	if !limit.After(start) {
		return time.Time{}, denied()
	}
	last := limit.Sub(start).Microseconds()
	valid := func(us int64) bool {
		return g.projectionCopy().validateUseAt(start.Add(time.Duration(us)*time.Microsecond)) == nil
	}
	if last < 2 || valid(last-1) {
		return limit, nil
	}
	first := int64(1)
	for first < last {
		mid := first + (last-first)/2
		if valid(mid) {
			first = mid + 1
		} else {
			last = mid
		}
	}
	return start.Add(time.Duration(first) * time.Microsecond), nil
}

func (g *guard) RecordReplay(ctx context.Context) (access.ReplayActivity, error) {
	if g.sessionLife == nil || g.sessionLife.locked {
		return nil, replayUncertain()
	}
	if err := g.lockSessionDeadline(ctx); err != nil {
		return nil, err
	}
	if err := g.ValidateUse(); err != nil {
		return nil, err
	}
	limit, err := g.replayLimit(ctx)
	if err != nil {
		return nil, err
	}
	a := &replayActivity{instance: g.p.InstanceID, session: g.p.SessionID, id: f.NewID(), authenticated: g.now, lower: g.lastObserved, until: limit}
	// Use the exact same final observation for the in-memory guard and
	// any independent reader. Take it only after acquiring the row lock.
	err = g.tx.QueryRow(ctx, `WITH observation AS MATERIALIZED (SELECT clock_timestamp() AS observed)
 UPDATE access.session SET replay_activity=$3,replay_authenticated=$4,replay_observed=observation.observed,replay_until=$5
 FROM observation WHERE instance_id=$1 AND session_id=$2 AND revoked_at IS NULL AND replay_activity IS NULL
 AND observation.observed >= $6 AND observation.observed < $5
 RETURNING replay_observed`, a.instance, a.session, a.id, a.authenticated, a.until, g.lastObserved).Scan(&a.lower)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, replayUncertain()
	}
	if err != nil {
		return nil, err
	}
	if err = g.validateUseAt(a.lower); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *replayActivity) ObserveCommit(ctx context.Context) error {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return replayUncertain()
	}
	_, err := settleReplay(ctx, tx, a.instance, a.session, a)
	return err
}

// Keep the authorization projection under its original shared locks. Include
// the whole last round trip in the upper bound, even if the driver stalled
// after the database sampled its clock.
func (a *replayActivity) ConfirmReply(ctx context.Context, rights access.Guard) error {
	g, ok := rights.(*guard)
	if !ok || a.observed.IsZero() || g.p.SessionID != a.session || g.p.InstanceID != a.instance {
		return replayUncertain()
	}
	begin := time.Now()
	if err := g.ValidateUse(); err != nil {
		return err
	}
	if g.lastObserved.Before(a.observed) || g.tx.Conn().IsClosed() {
		return replayUncertain()
	}
	// IsClosed only sees driver state. Confirm the same connection
	// still has its transaction after receiving the last result.
	conn := g.tx.Conn().PgConn()
	if err := conn.Ping(ctx); err != nil || conn.TxStatus() != 'T' {
		return replayUncertain()
	}
	if err := g.validateUseAt(g.lastObserved.Add(time.Since(begin) + time.Microsecond)); err != nil {
		return err
	}
	end, ok := ctx.Deadline()
	if !ok || time.Until(end) <= 0 {
		return replayUncertain()
	}
	return ctx.Err()
}

func activityCovered(seen, idle, absolute, at time.Time) bool {
	want := at.Add(30 * time.Minute)
	if want.After(absolute) {
		want = absolute
	}
	return !seen.Before(at) && !idle.Before(want) && !idle.After(absolute)
}

// Ordinary activity and the original request use the same row lock. A witness
// must observe the committed row *before* sampling the upper bound. A pre-commit
// clock, an xid timestamp and a successful socket write do not bound a commit.
func settleReplay(ctx context.Context, tx pgx.Tx, instance, session string, witness *replayActivity) (time.Time, error) {
	var idle, absolute, seen time.Time
	var slot *string
	var authenticated, lower, until *time.Time
	var own bool
	err := tx.QueryRow(ctx, `SELECT idle_expires_at,absolute_expires_at,last_seen_at,replay_activity::text,
 replay_authenticated,replay_observed,replay_until,coalesce(xmin=pg_current_xact_id_if_assigned()::xid,false)
 FROM access.session WHERE instance_id=$1 AND session_id=$2 AND revoked_at IS NULL FOR UPDATE`, instance, session).
		Scan(&idle, &absolute, &seen, &slot, &authenticated, &lower, &until, &own)
	if errors.Is(err, pgx.ErrNoRows) {
		err = denied()
	}
	if err != nil {
		return time.Time{}, err
	}
	if slot == nil && witness == nil {
		return idle, nil
	}
	var at time.Time
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&at); err != nil {
		return time.Time{}, err
	}
	if witness != nil {
		// A competing activity may already have witnessed and consumed our
		// slot. We have the original successful COMMIT in this request only.
		if at.Before(witness.lower) || !at.Before(witness.until) {
			return time.Time{}, replayUncertain()
		}
		witness.observed = at
		if slot == nil || *slot != witness.id {
			if !activityCovered(seen, idle, absolute, witness.authenticated) {
				return time.Time{}, replayUncertain()
			}
			return idle, nil
		}
	}
	if own || slot == nil || authenticated == nil || lower == nil || until == nil ||
		!f.ValidID(*slot) || authenticated.After(*lower) || !lower.Before(*until) || until.After(idle) || idle.After(absolute) || at.Before(*lower) {
		return time.Time{}, replayUncertain()
	}
	if witness != nil && (!authenticated.Equal(witness.authenticated) || !lower.Equal(witness.lower) || !until.Equal(witness.until)) {
		return time.Time{}, replayUncertain()
	}
	if at.Before(*until) {
		if err = generated.New(tx).TouchSession(ctx, generated.TouchSessionParams{InstanceID: instance, SessionID: session, AccessedAt: stamp(*authenticated)}); err != nil {
			return time.Time{}, err
		}
		var actual, latest time.Time
		if err = tx.QueryRow(ctx, `SELECT idle_expires_at,last_seen_at FROM access.session WHERE instance_id=$1 AND session_id=$2`, instance, session).Scan(&actual, &latest); err != nil {
			return time.Time{}, err
		}
		if !activityCovered(latest, actual, absolute, *authenticated) || actual.Before(idle) || latest.Before(seen) {
			return time.Time{}, replayUncertain()
		}
		idle = actual
	}
	cmd, err := tx.Exec(ctx, `UPDATE access.session SET replay_activity=NULL,replay_authenticated=NULL,replay_observed=NULL,replay_until=NULL
 WHERE instance_id=$1 AND session_id=$2 AND replay_activity=$3`, instance, session, *slot)
	if err != nil {
		return time.Time{}, err
	}
	if cmd.RowsAffected() != 1 {
		return time.Time{}, replayUncertain()
	}
	return idle, nil
}

func refreshExpiredSession(ctx context.Context, tx pgx.Tx, instance string, row *generated.ReadSessionRow, at time.Time) (time.Time, error) {
	if row.RevokedAt.Valid || at.Before(row.IdleExpiresAt.Time) || !at.Before(row.AbsoluteExpiresAt.Time) {
		return at, nil
	}
	now, deadline, err := syncExpiredSession(ctx, tx, instance, row.SessionID, at)
	if err == nil {
		row.IdleExpiresAt = stamp(deadline)
	}
	return now, err
}

// Expiry is the only read branch that may have to synchronize with an
// already-proved extension. Do not retain a session row lock ahead of
// authorization, manager or employment locks.
func syncExpiredSession(ctx context.Context, tx pgx.Tx, instance, session string, first time.Time) (now, until time.Time, err error) {
	sub, err := tx.Begin(ctx)
	if err != nil {
		return now, until, err
	}
	err = sub.QueryRow(ctx, `SELECT least(idle_expires_at,absolute_expires_at) FROM access.session
 WHERE instance_id=$1 AND session_id=$2 AND revoked_at IS NULL FOR SHARE NOWAIT`, instance, session).Scan(&until)
	if err == nil {
		err = sub.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	}
	if rb := sub.Rollback(ctx); rb != nil {
		return now, until, rb
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return now, until, denied()
	}
	if err != nil {
		return now, until, replayUncertain()
	}
	return synchronizedDeadline(first, now, until)
}

func synchronizedDeadline(first, now, until time.Time) (time.Time, time.Time, error) {
	if now.Before(first) {
		return time.Time{}, time.Time{}, replayUncertain()
	}
	return now, until, nil
}
