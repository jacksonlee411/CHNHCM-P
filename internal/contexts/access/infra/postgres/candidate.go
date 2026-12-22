package postgres

import (
	"context"
	"errors"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only ReadCandidate may finish this savepoint. The embedded transaction
// cannot be committed by a business reader. Reusing the name shadows any
// outer savepoint and RELEASE restores its predecessor.
type candidateTx struct {
	pgx.Tx
	retained []func()
}

// OnRelease transfers locked read facts only after PostgreSQL has
// transferred the corresponding locks to the enclosing transaction.
func (c *candidateTx) OnRelease(fn func()) { c.retained = append(c.retained, fn) }

func (c *candidateTx) IsSavepointOf(parent pgx.Tx) bool { return c.Tx == parent }
func (c *candidateTx) Commit(context.Context) error     { return pgx.ErrTxClosed }
func (c *candidateTx) Rollback(context.Context) error   { return pgx.ErrTxClosed }
func (c *candidateTx) finish(ctx context.Context, keep bool) error {
	if !keep {
		// Both statements have no parameters. PostgreSQL executes them
		// in order in one message and stops at the first error. Either
		// error invalidates the parent and aborts the entire request.
		_, e := c.Exec(ctx, "rollback to savepoint x03_candidate; release savepoint x03_candidate")
		return e
	}
	_, e := c.Exec(ctx, "release savepoint x03_candidate")
	return e
}

// Candidate locks acquired before BEGIN (including the census) outlive an
// excluded candidate. Only immutable, already locked facts may be shared.
func (g *guard) ReadCandidate(ctx context.Context, read func(context.Context, access.Guard) (bool, error)) (err error) {
	tx, ok := dbtx.From(ctx)
	if !ok || tx != g.tx || ctx.Value(guardContextKey{}) != g || g.sessionLife == nil || g.sessionLife.locked {
		return denied()
	}
	if err = g.CheckCandidates(ctx); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "savepoint x03_candidate"); err != nil {
		g.useFailure = err
		return err
	}
	save := &candidateTx{Tx: tx}
	finished := false
	defer func() {
		if !finished {
			if e := save.finish(ctx, false); e != nil {
				err = errors.Join(err, e)
			}
		}
		if err != nil {
			g.useFailure = err
		}
	}()
	life := *g.sessionLife
	child := &guard{store: g.store, tx: save, requestContext: ctx, p: g.p, now: g.now,
		lastObserved: g.lastObserved, policyVersion: g.policyVersion, sessionLife: &life,
		queryLoaded: true, query: g.query, employmentByPost: g.employmentByPost, windows: g.windows, special: g.special,
		hireTargets: g.hireTargets, sourceEnterprise: g.sourceEnterprise, departmentCalendar: g.departmentCalendar}
	child.selectAt(g.now)
	keep, err := read(dbtx.With(child.Bind(ctx), save), child)
	if err != nil {
		return err
	}
	if life.locked {
		return errors.New("candidate read attempted to renew session")
	}
	// One time after all waits, for both the retained result and the
	// candidate being discarded. An interrupted grant is never an exclusion.
	if err = g.ValidateUse(); err != nil {
		return err
	}
	life.until = g.sessionLife.until
	if err = child.validateUseAt(g.lastObserved); err != nil {
		return err
	}
	finished = true
	if !keep {
		return save.finish(ctx, false)
	}
	if err = save.finish(ctx, true); err != nil {
		return err
	}
	for _, fn := range save.retained {
		fn()
	}
	// This is the identifier in the immutable initialization declaration,
	// never a decision or a caller-supplied employer. Keep it only after
	// the reader and its lock have survived the final validation.
	if g.sourceEnterprise == "" {
		g.sourceEnterprise = child.sourceEnterprise
	}
	child.tx = tx
	// A subsequent renewal by another live request must also be observed
	// by children that were retained, without touching a discarded child.
	g.dependents = append(g.dependents, child)
	return nil
}
