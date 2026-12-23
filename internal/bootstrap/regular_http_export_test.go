//go:build integration

package bootstrap

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
)

// Expose the same handlers in isolation for transaction failure injection.
func RegularTestMux(runtime *Runtime) http.Handler {
	mux := http.NewServeMux()
	api := &API{Runtime: runtime}
	api.statutorySourceRoutes(mux)
	api.statutoryLedgerRoutes(mux)
	api.regularPayrollRoutes(mux)
	return mux
}

// Put the regular payroll and statutory read transactions on the same
// measured pool without modifying the live handlers.
func RegularMeasuredMux(rt *Runtime, pool *pgxpool.Pool) http.Handler {
	reg := rt.regular
	payroll := *reg.payroll
	payroll.Pool = pool
	reg.payroll = &payroll
	return RegularTestMux(&Runtime{regular: reg, Pool: pool, Instance: rt.Instance})
}

// Exercise the catalogue navigation checks without replacing the catalogue's
// own visibility requirement.
func RegularEntryForTest(ctx context.Context, rt *Runtime, cred f.Credentials, domain string) (map[string]bool, error) {
	if domain != "payroll" {
		return rt.statutoryWorkspace(ctx, cred, domain)
	}
	caps, e := rt.regular.payroll.RegularWorkspaceEntry(ctx, cred)
	if e != nil {
		return nil, e
	}
	v := map[string]bool{}
	for k, c := range caps {
		v[k] = c.Allowed
	}
	return v, nil
}

// Decorate a private copy of the two session factories. No test modifies
// the ordinary mux, account policy or retained Runtime.
func RegularGuardTestMux(rt *Runtime, decorate func(a.Guard) a.Guard) http.Handler {
	return regularGuardMux(rt, func(g a.Guard, _ pgx.Tx) a.Guard { return decorate(g) })
}

type abortWorkspaceCommit struct {
	a.Guard
	tx     pgx.Tx
	checks int
	seen   *int
}

func (g abortWorkspaceCommit) ValidateUse() error {
	if err := g.Guard.ValidateUse(); err != nil {
		return err
	}
	*g.seen++
	if *g.seen < g.checks {
		return nil
	}
	// End a successfully checked read with an aborted transaction.
	_, _ = g.tx.Exec(context.Background(), "SELECT 1/0")
	return nil
}
func AbortWorkspaceMux(rt *Runtime, checks int, seen *int) http.Handler {
	return regularGuardMux(rt, func(g a.Guard, tx pgx.Tx) a.Guard { return abortWorkspaceCommit{g, tx, checks, seen} })
}
func regularGuardMux(rt *Runtime, decorate func(a.Guard, pgx.Tx) a.Guard) http.Handler {
	reg := rt.regular
	original := reg.guard
	reg.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials, actions []string) (a.Guard, error) {
		g, err := original(ctx, tx, cred, actions)
		if err != nil {
			return nil, err
		}
		return decorate(g, tx), nil
	}
	payroll := *reg.payroll
	regular := payroll.Guard
	payroll.Guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		g, err := regular(ctx, tx, cred)
		if err != nil {
			return nil, err
		}
		// Retain the real workspace precheck while injecting a fault only
		// at the final validation or commit.
		return struct {
			a.Guard
			a.CandidateReader
		}{decorate(g, tx), g.(a.CandidateReader)}, nil
	}
	reg.payroll = &payroll
	return RegularTestMux(&Runtime{regular: reg, Pool: rt.Pool, Instance: rt.Instance})
}

func GuardFailureMux(rt *Runtime, cause error) http.Handler {
	reg := rt.regular
	guard := reg.guard
	reg.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials, actions []string) (a.Guard, error) {
		if _, err := guard(ctx, tx, cred, actions); err != nil {
			return nil, err
		}
		return nil, cause
	}
	return RegularTestMux(&Runtime{regular: reg, Pool: rt.Pool, Instance: rt.Instance})
}

// HistoricalAssessmentFixture reproduces the pre-cutover confirmation
// under its original session and idempotency checks. No live route mounts it.
func HistoricalAssessmentFixture(rt *Runtime, w http.ResponseWriter, r *http.Request, kind string) {
	api := &API{Runtime: rt}
	v, e := api.withPost(r, kind+".assess", "amount", false, func(ctx context.Context, u assignmentSession) (any, error) {
		key := r.Header.Get("Idempotency-Key")
		if kind == "tax" {
			var in tax.Confirmation
			if _, e := decode(r, &in); e != nil {
				return nil, e
			}
			refs, e := api.authorityRefs(ctx, r, u, in.Authority, "withholding")
			if e != nil {
				return nil, e
			}
			return api.Runtime.settlement.tax.Confirm(ctx, u.post.Person, u.post.Assignment, u.month, u.subject, u.operator, key, refs, in)
		}
		var in c.Confirmation
		if _, e := decode(r, &in); e != nil {
			return nil, e
		}
		refs, e := api.authorityRefs(ctx, r, u, in.Authority, "contribution")
		if e != nil {
			return nil, e
		}
		return api.Runtime.settlement.contribution.Confirm(ctx, u.post.Person, u.post.Assignment, u.month, u.subject, u.operator, key, refs, in)
	})
	respond(w, 200, v, e)
}
