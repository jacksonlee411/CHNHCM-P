package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A roster trial can reject a person from facts already locked by its
// parent. Open the physical savepoint before any new operation. Never
// expose the physical connection for comparing trial identities.
type rosterTx struct {
	point *candidateTx
	// Read only during this trial. New paths stay with the child guard.
	lockedPaths map[[2]string][]string
	sample      *rosterSession
	follow      func(*pgx.Batch, string, string, string)
	reserved    bool // an empty savepoint, without any reads by this guard
	started     bool
	closed      bool
	failure     error
}

func (r *rosterTx) start(ctx context.Context) error {
	r.sample = nil
	if r.closed {
		return pgx.ErrTxClosed
	}
	if r.failure != nil {
		return r.failure
	}
	if !r.started {
		if !r.reserved {
			_, r.failure = r.point.Tx.Exec(ctx, "savepoint x03_candidate")
		}
		r.started = r.failure == nil
	}
	return r.failure
}

func (r *rosterTx) IsSavepointOf(parent pgx.Tx) bool {
	return !r.closed && r.point.IsSavepointOf(parent)
}
func (r *rosterTx) OnRelease(fn func()) {
	if !r.closed {
		r.point.OnRelease(fn)
	}
}
func (r *rosterTx) Exec(ctx context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	if e := r.start(ctx); e != nil {
		return pgconn.CommandTag{}, e
	}
	return r.point.Exec(ctx, q, args...)
}
func (r *rosterTx) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if e := r.start(ctx); e != nil {
		return nil, e
	}
	return r.point.Query(ctx, q, args...)
}
func (r *rosterTx) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	if e := r.start(ctx); e != nil {
		return rosterFailure{e}
	}
	return r.point.QueryRow(ctx, q, args...)
}
func (r *rosterTx) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults {
	if e := r.start(ctx); e != nil {
		return rosterFailure{e}
	}
	return r.point.SendBatch(ctx, b)
}

// A caller may attach one read to the first authorized job lookup on this
// trial. Never carry the pending operation to another savepoint or person.
func (r *rosterTx) OnRosterJob(fn func(*pgx.Batch, string, string, string)) {
	if !r.closed && !r.started {
		r.follow = fn
	}
}

func (r *rosterTx) SendRosterBatch(ctx context.Context, b *pgx.Batch, assignment, day, until string) error {
	if err := r.start(ctx); err != nil {
		return err
	}
	if appendRead := r.follow; appendRead != nil {
		r.follow = nil
		appendRead(b, assignment, day, until)
	}
	return r.point.SendBatch(ctx, b).Close()
}

// No nested transactions, raw connections, copies or large objects are
// part of a roster trial. Refuse these paths even before the first query.
func (r *rosterTx) reject() error {
	if r.failure == nil {
		r.failure = errors.New("operation unavailable in a roster trial")
	}
	return r.failure
}
func (r *rosterTx) Conn() *pgx.Conn                       { r.reject(); return nil }
func (r *rosterTx) LargeObjects() pgx.LargeObjects        { r.reject(); return pgx.LargeObjects{} }
func (r *rosterTx) Begin(context.Context) (pgx.Tx, error) { return nil, r.reject() }
func (r *rosterTx) Commit(context.Context) error          { return pgx.ErrTxClosed }
func (r *rosterTx) Rollback(context.Context) error        { return pgx.ErrTxClosed }
func (r *rosterTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, r.reject()
}
func (r *rosterTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, r.reject()
}

type rosterFailure struct{ err error }

func (v rosterFailure) Scan(...any) error                { return v.err }
func (v rosterFailure) Close() error                     { return v.err }
func (v rosterFailure) Exec() (pgconn.CommandTag, error) { return pgconn.CommandTag{}, v.err }
func (v rosterFailure) Query() (pgx.Rows, error)         { return nil, v.err }
func (v rosterFailure) QueryRow() pgx.Row                { return v }

func sameGuardTx(a, b pgx.Tx) bool {
	if r, ok := a.(*rosterTx); ok {
		return !r.closed && r == b
	}
	if _, ok := b.(*rosterTx); ok {
		return false
	}
	return a.Conn() == b.Conn()
}

// A locked membership read and its session check can travel together.
// The server executes the check after the entire read, including waits.
// Only this child can consume the observation. A further database operation
// or timed decision requires another check at the original boundary.
type rosterSession struct{ started, at, until time.Time }

func (g *guard) QueueRosterValidation(b *pgx.Batch, tx pgx.Tx) bool {
	r, ok := g.tx.(*rosterTx)
	if !ok || r.closed || r.failure != nil {
		return false
	}
	r.sample = nil
	// On the parent, require the previous lock handoff and no child
	// operations. A new lock belongs to this trial until RELEASE.
	if tx != r && (r.started || !r.IsSavepointOf(tx)) {
		return false
	}
	if g.sessionLife == nil || g.sessionLife.locked || !g.boundary.IsZero() || len(g.queryChecks) > 0 {
		return false
	}
	started := time.Now()
	b.Queue(validateSessionSQL, g.p.InstanceID, g.p.SessionID).QueryRow(func(row pgx.Row) error {
		v := &rosterSession{started: started}
		e := row.Scan(&v.at, &v.until)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e == nil {
			r.sample = v
		}
		return e
	})
	return true
}

func (r *rosterTx) validate(ctx context.Context, parent, child *guard) error {
	sample := r.sample
	r.sample = nil
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A local monotonic duration bounds the age of the server observation.
	// The database alone decides expiry. If this batch may have crossed it,
	// perform the original check including synchronization with renewals.
	if sample == nil || r.closed || time.Since(sample.started) >= sample.until.Sub(sample.at) || !child.boundary.IsZero() || len(child.queryChecks) > 0 || len(child.dependents) > 0 {
		return parent.ValidateUse()
	}
	parent.sessionLife.until = sample.until
	return parent.validateUseAt(sample.at)
}
