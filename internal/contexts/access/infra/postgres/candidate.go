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
	return g.readCandidate(ctx, read, nil, nil)
}

// The only state carried across rejected trials is an empty SQL savepoint.
// Readers, locks, session observations and permits are never shared this way.
type rosterSequence struct {
	reserved bool
	more     bool
}

func (g *guard) ReadRosterCandidates(ctx context.Context, count int, read func(context.Context, access.Guard, int) (bool, error), publish func(int) error) (err error) {
	var seq rosterSequence
	// Once a person is retained, the parent has the locks to serve
	// further candidates. Do not preallocate points for those reads.
	leading := true
	defer func() {
		if err != nil {
			g.useFailure = err
		}
	}()
	for i := 0; i < count; i++ {
		var keep bool
		seq.more = leading && i+1 < count
		err = g.readCandidate(ctx, func(inner context.Context, child access.Guard) (bool, error) {
			if e := ctx.Err(); e != nil {
				return false, e
			}
			ok, e := read(inner, child, i)
			keep = ok
			return ok, e
		}, &seq, nil)
		if err != nil {
			return err
		}
		if keep {
			leading = false
			if err = publish(i); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

type groupCandidate struct {
	child *guard
	keep  bool
}

// Each person has an independent guard. Only trials without new database
// operations can defer validation. No new lock or retained fact is available
// to a subsequent trial. Observe the database after the last trial, including
// any wait. Validate discarded trials too, before returning any decisions.
func (g *guard) ReadGroupCandidates(ctx context.Context, count int, read func(context.Context, access.Guard, int) (bool, error)) error {
	var pending []groupCandidate
	for i := 0; i < count; i++ {
		if err := ctx.Err(); err != nil {
			g.useFailure = err
			return err
		}
		if err := g.readCandidate(ctx, func(inner context.Context, c access.Guard) (bool, error) {
			return read(inner, c, i)
		}, nil, &pending); err != nil {
			return err
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if err := g.ValidateUse(); err != nil {
		return err
	}
	for _, v := range pending {
		v.child.sessionLife.until = g.sessionLife.until
		if err := v.child.validateUseAt(g.lastObserved); err != nil {
			g.useFailure = err
			return err
		}
		if v.keep {
			v.child.tx = g.tx
			g.dependents = append(g.dependents, v.child)
		}
	}
	return nil
}

func (g *guard) readCandidate(ctx context.Context, read func(context.Context, access.Guard) (bool, error), sequence *rosterSequence, pending *[]groupCandidate) (err error) {
	tx, ok := dbtx.From(ctx)
	if !ok || tx != g.tx || ctx.Value(guardContextKey{}) != g || g.sessionLife == nil || g.sessionLife.locked {
		return denied()
	}
	if err = g.CheckCandidates(ctx); err != nil {
		return err
	}
	save := &candidateTx{Tx: tx}
	var trial pgx.Tx = save
	delayed := &rosterTx{point: save, lockedPaths: g.departmentPaths}
	roster := sequence != nil || pending != nil
	if sequence != nil {
		delayed.reserved, sequence.reserved = sequence.reserved, false
	}
	if roster {
		trial = delayed
	} else if _, err = tx.Exec(ctx, "savepoint x03_candidate"); err != nil {
		g.useFailure = err
		return err
	}
	finish := func(keep bool) error {
		delayed.closed = true
		if roster && !delayed.started && !delayed.reserved {
			return delayed.failure
		}
		return save.finish(ctx, keep)
	}
	finished := false
	defer func() {
		if !finished {
			if e := finish(false); e != nil {
				err = errors.Join(err, e)
			}
		}
		if err != nil {
			g.useFailure = err
		}
	}()
	life := *g.sessionLife
	child := &guard{store: g.store, tx: trial, requestContext: ctx, p: g.p, now: g.now,
		lastObserved: g.lastObserved, policyVersion: g.policyVersion, sessionLife: &life,
		queryLoaded: true, query: g.query, employmentByPost: g.employmentByPost, salaryByPost: g.salaryByPost, windows: g.windows, special: g.special,
		hireTargets: g.hireTargets, sourceEnterprise: g.sourceEnterprise, departmentCalendar: g.departmentCalendar}
	// Only payroll decisions use ordinary grants in this roster. Employment
	// and directory rules have their own projections. The parent has already
	// checked every source and still validates all its original dependencies.
	if roster {
		if g.rosterWindows == nil {
			g.rosterWindows = make([]timedGrant, 0)
			for _, w := range g.windows {
				if purposeFor(w.permission.Action) == "payroll" {
					g.rosterWindows = append(g.rosterWindows, w)
				}
			}
		}
		child.windows = g.rosterWindows
	}
	child.selectAt(g.now)
	keep, err := read(dbtx.With(child.Bind(ctx), trial), child)
	if err == nil && delayed.failure != nil {
		err = delayed.failure
	}
	if err != nil {
		return err
	}
	if life.locked {
		return errors.New("candidate read attempted to renew session")
	}
	if pending != nil && roster && !delayed.started && delayed.sample == nil && len(save.retained) == 0 && len(child.departmentPaths) == 0 && child.sourceEnterprise == g.sourceEnterprise && len(child.dependents) == 0 {
		finished = true
		if err = finish(keep); err != nil {
			return err
		}
		*pending = append(*pending, groupCandidate{child, keep})
		return nil
	}
	// One time after all waits, for both the retained result and the
	// candidate being discarded. An interrupted grant is never an exclusion.
	if roster {
		err = delayed.validate(ctx, g, child)
	} else {
		err = g.ValidateUse()
	}
	if err != nil {
		return err
	}
	life.until = g.sessionLife.until
	if err = child.validateUseAt(g.lastObserved); err != nil {
		return err
	}
	finished = true
	if !keep {
		if sequence != nil && sequence.more && delayed.started {
			// ROLLBACK TO drops the trial's new locks and starts an
			// empty subtransaction at the same level. The point still
			// shadows any outer one of this name. No cursor crosses a trial.
			delayed.closed = true
			_, err = tx.Exec(ctx, "rollback to savepoint x03_candidate")
			sequence.reserved = err == nil
			return err
		}
		return finish(false)
	}
	if err = finish(true); err != nil {
		return err
	}
	for _, fn := range save.retained {
		fn()
	}
	if roster && len(child.departmentPaths) != 0 {
		// Only RELEASE has transferred these head locks. The whole
		// path has been checked by M02, including each ancestor.
		if g.departmentPaths == nil {
			g.departmentPaths = make(map[[2]string][]string)
		}
		for key, path := range child.departmentPaths {
			for i, id := range path {
				g.departmentPaths[[2]string{key[0], id}] = path[i:]
			}
		}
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

// The standard eager savepoint also covers payroll and source writes.
// The group roster's deferred, payroll-only read guard is inapplicable.
func (g *guard) RunPayrollItem(ctx context.Context, calculate func(context.Context, access.Guard) (bool, error)) error {
	return g.readCandidate(ctx, calculate, nil, nil)
}
