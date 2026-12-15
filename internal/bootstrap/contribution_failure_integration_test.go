//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Count actual decisions so the expiry cut remains valid when the set of
// required source permissions changes.
type interrupt135 struct {
	*contributionGuard
	checks, decisions, atCheck, afterDecision int
	fail                                      func() error
}

func (g *interrupt135) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	g.decisions++
	return g.contributionGuard.Decide(ctx, in)
}

func (g *interrupt135) ValidateUse() error {
	g.checks++
	if g.atCheck > 0 && g.checks >= g.atCheck || g.afterDecision > 0 && g.decisions >= g.afterDecision {
		return g.fail()
	}
	return g.contributionGuard.ValidateUse()
}

func (c *contributionCase) verifyReadFailures(in p.DetermineRequest, person string) {
	t := c.t
	t.Helper()
	before := c.counts()
	for _, read := range []bool{true, false} {
		live := &interrupt135{contributionGuard: c.g}
		c.run(func(ctx context.Context) error {
			if read {
				_, err := c.s.CommandReceipt(ctx, live, in.RequestID)
				return err
			}
			_, err := c.s.Determine(ctx, live, in)
			return err
		})
		if live.decisions == 0 {
			t.Fatal("missing authorization decisions")
		}
		for _, cut := range []struct{ at, after int }{{1, 0}, {2, 0}, {3, 0}, {0, live.decisions}} {
			for _, status := range []int{401, 403, 409, 0} {
				if status == 403 && cut.after == 0 {
					continue
				}
				guard := &interrupt135{contributionGuard: c.g, atCheck: cut.at, afterDecision: cut.after}
				var cause error
				err := c.tx(func(ctx context.Context) error {
					guard.fail = func() error {
						switch status {
						case 401:
							cause = f.Fail(401, "AUTH_REQUIRED", "请重新登录")
						case 403:
							cause = f.Fail(403, "ACCESS_DENIED", "当前授权已失效")
						case 409:
							cause = fmt.Errorf("checking scope: %w", a.ErrReadScopeChanged)
						default:
							tx, e := dbtx.Require(ctx)
							must(t, e)
							_, cause = tx.Exec(ctx, "SELECT 1/0")
						}
						return cause
					}
					if read {
						receipt, e := c.s.CommandReceipt(ctx, guard, in.RequestID)
						if receipt != (p.Receipt{}) {
							t.Error("unvalidated receipt")
						}
						return e
					}
					result, e := c.s.Determine(ctx, guard, in)
					if !reflect.ValueOf(result).IsZero() {
						t.Error("unvalidated replay")
					}
					return e
				})
				var fault *f.Fault
				var pg *pgconn.PgError
				ok := cause != nil && errors.Is(err, cause)
				if status == 403 {
					ok = cause != nil && errors.As(err, &fault) && fault.Status == 404
				}
				if status == 0 {
					ok = ok && errors.As(err, &pg) && pg.Code == "22012"
				}
				if !ok {
					t.Errorf("receipt=%t check=%d after=%d cause=%d got %v", read, cut.at, cut.after, status, err)
				}
			}
		}
	}
	c.failedTransaction(person, in.Month)
	c.verifySerializationFailure(in, person)
	// Authentication failures from an adopted purpose must not turn into
	// pending balances or an empty set of available declarations.
	service := *c.s
	expired := f.Fail(401, "AUTH_REQUIRED", "请重新登录")
	service.Purpose = func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error) {
		return nil, fmt.Errorf("checking purpose: %w", expired)
	}
	c.run(func(ctx context.Context) error {
		page, err := service.Choices(ctx, c.g, p.Browse{Purpose: "enrollment", Page: 1, Account: c.accounts["social"].ID, Person: person, BusinessAt: in.Month + "-01"})
		if !errors.Is(err, expired) || !reflect.ValueOf(page).IsZero() {
			t.Errorf("interrupted choices: %v", err)
		}
		view, err := service.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: in.Assignment, Month: in.Month})
		if !errors.Is(err, expired) || !reflect.ValueOf(view).IsZero() {
			t.Errorf("interrupted balance: %v", err)
		}
		return nil
	})
	if before != c.counts() {
		t.Fatal("failed read or retry changed ledger")
	}
	t.Logf("receipt and replay interrupted request=%s counts=%v", in.RequestID, before)
}

// Two connections to the disposable fixture. The second commits a new row
// version without changing the identity or its retention deadline. Reading it
// FOR SHARE from the original snapshot must yield a real PostgreSQL 40001.
func (c *contributionCase) verifySerializationFailure(in p.DetermineRequest, person string) {
	t := c.t
	db := c.h.f
	for _, read := range []bool{true, false} {
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			must(t, e)
			_, e = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ")
			must(t, e)
			guard := &interrupt135{contributionGuard: c.g, atCheck: 2}
			guard.fail = func() error {
				db.exec("UPDATE personnel.person SET ordinary_until=ordinary_until WHERE instance_id=$1 AND person_id=$2", db.instance, person)
				who, err := c.s.People.StatutoryPerson(ctx, person)
				if !reflect.ValueOf(who).IsZero() {
					t.Error("identity returned from stale snapshot")
				}
				return err
			}
			if read {
				v, err := c.s.CommandReceipt(ctx, guard, in.RequestID)
				if v != (p.Receipt{}) {
					t.Error("receipt returned on serialization failure")
				}
				return err
			}
			v, err := c.s.Determine(ctx, guard, in)
			if !reflect.ValueOf(v).IsZero() {
				t.Error("replay returned on serialization failure")
			}
			return err
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "40001" {
			t.Fatalf("receipt=%t expected serialization failure, got %v", read, err)
		}
	}
}

func (c *contributionCase) verifySourceRetry(kind string, cmd p.SourceCommand) {
	live := &interrupt135{contributionGuard: c.g}
	c.run(func(ctx context.Context) error {
		_, err := c.s.Maintain(ctx, live, kind, cmd)
		return err
	})
	expired := f.Fail(401, "AUTH_REQUIRED", "请重新登录")
	guard := &interrupt135{contributionGuard: c.g, afterDecision: live.decisions, fail: func() error { return expired }}
	err := c.tx(func(ctx context.Context) error {
		got, err := c.s.Maintain(ctx, guard, kind, cmd)
		if !reflect.ValueOf(got).IsZero() {
			c.t.Error("unvalidated source replay")
		}
		return err
	})
	if !errors.Is(err, expired) {
		c.t.Errorf("source replay %s last decision: %v", cmd.RequestID, err)
	}
}

func (c *contributionCase) failedTransaction(person, month string) {
	t := c.t
	err := c.tx(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		must(t, e)
		_, cause := tx.Exec(ctx, "SELECT 1/0")
		failed := func(name string, v any, err error) {
			t.Helper()
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "25P02" || !reflect.ValueOf(v).IsZero() {
				t.Errorf("%s in aborted transaction zero=%v err=%v", name, reflect.ValueOf(v).IsZero(), err)
			}
		}
		who, e := c.s.People.StatutoryPerson(ctx, person)
		failed("person", who, e)
		span := f.Period{From: "2025-07-01", Until: "2025-08-01"}
		posts, e := c.s.Posts.StatutoryPeriods(ctx, person, span)
		failed("posts", posts, e)
		people, e := c.s.Posts.(*staff.Store).StatutoryCandidates(ctx, c.entity, span)
		failed("candidates", people, e)
		original, e := c.s.Original(ctx, person, month, f.NewID())
		failed("original", original, e)
		head, e := c.s.Current(ctx, person, month)
		failed("current", head, e)
		return cause
	})
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "22012" {
		t.Fatal(err)
	}
}

// Keep the actual query and all scanned fields. Inject a late reader failure
// after the nth successful row, including the second post of the same person.
type scanTx135 struct {
	pgx.Tx
	nth     int
	failure error
}
type scanRow135 struct {
	pgx.Row
	tx *scanTx135
}

func (tx *scanTx135) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return scanRow135{tx.Tx.QueryRow(ctx, sql, args...), tx}
}
func (r scanRow135) Scan(dst ...any) error {
	if e := r.Row.Scan(dst...); e != nil {
		return e
	}
	r.tx.nth--
	if r.tx.nth == 0 {
		return r.tx.failure
	}
	return nil
}

func (c *contributionCase) verifyLateReads(v *contributor, month, result string) {
	t := c.t
	t.Helper()
	before := c.counts()
	c.run(func(ctx context.Context) error {
		tx, err := dbtx.Require(ctx)
		must(t, err)
		interrupted := errors.New("interrupted after scanning")
		at := func(n int) context.Context {
			return dbtx.With(ctx, &scanTx135{tx, n, interrupted})
		}
		who, err := c.s.People.StatutoryPerson(at(2), v.person)
		if !errors.Is(err, interrupted) || !reflect.ValueOf(who).IsZero() {
			t.Errorf("late identity failure: %v", err)
		}
		posts, err := c.s.Posts.StatutoryPeriods(at(2), v.person, f.Period{From: "2025-07-01", Until: "2025-08-01"})
		if !errors.Is(err, interrupted) || posts != nil {
			t.Errorf("late post failure: %v", err)
		}
		head, err := c.s.Current(at(1), v.person, month)
		if !errors.Is(err, interrupted) || head != nil {
			t.Errorf("late current failure: %v", err)
		}
		original, err := c.s.Original(at(1), v.person, month, v.original[month].Obligation.Revision)
		if !errors.Is(err, interrupted) || original != nil {
			t.Errorf("late original failure: %v", err)
		}
		id, record, err := c.s.SettlementEvent(at(1), result)
		if !errors.Is(err, interrupted) || id != "" || !reflect.ValueOf(record).IsZero() {
			t.Errorf("late settlement event failure: %v", err)
		}
		return nil
	})
	// No regular assessment for June. PostgreSQL must reject the insert after
	// the service has already constructed the proposed revision and amounts.
	err := c.tx(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		must(t, e)
		_, e = tx.Exec(ctx, "SET TRANSACTION READ ONLY")
		must(t, e)
		proposal := p.Confirmation{Authority: c.entity, Region: "SH", Evidence: "合成", BasisKind: "SYNTHETIC", Amount: "12.00", EmployerAmount: "20.00"}
		out, e := c.s.Confirm(ctx, v.person, v.main, "2025-06", c.g.user.ID, c.g.user.Login, f.NewID(), []string{f.NewID(), f.NewID()}, proposal)
		if !reflect.ValueOf(out).IsZero() {
			t.Error("failed insert returned a proposed revision")
		}
		return e
	})
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "25006" || before != c.counts() {
		t.Fatal("expected read-only rollback", err)
	}
}
