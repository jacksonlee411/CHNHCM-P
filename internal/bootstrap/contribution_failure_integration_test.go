//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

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

// Assert that a late error reaches the transaction owner. Checking only the
// table counts cannot distinguish a read-only commit from a rollback.
func (c *contributionCase) rolledBack(want error, run func(context.Context) error) {
	t := c.t
	t.Helper()
	var xid string
	err := c.tx(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		must(t, e)
		must(t, tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&xid))
		return run(ctx)
	})
	if !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
	var status string
	must(t, c.h.f.admin.QueryRow(c.h.f.ctx, "SELECT pg_xact_status($1::text::xid8)", xid).Scan(&status))
	if status != "aborted" {
		t.Fatalf("unexpected failed transaction status: %s", status)
	}
}

func (c *contributionCase) verifyReadFailures(in p.DetermineRequest, person string) {
	t := c.t
	t.Helper()
	before := c.counts()
	var receipt p.Receipt
	var assessment p.ContributionView
	for _, read := range []bool{true, false} {
		live := &interrupt135{contributionGuard: c.g}
		c.run(func(ctx context.Context) error {
			if read {
				var err error
				receipt, err = c.s.CommandReceipt(ctx, live, in.RequestID)
				return err
			}
			var err error
			assessment, err = c.s.Determine(ctx, live, in)
			return err
		})
		if live.decisions == 0 {
			t.Fatal("missing authorization decisions")
		}
		for _, cut := range []struct{ at, after int }{{1, 0}, {2, 0}, {3, 0}, {0, live.decisions}} {
			for _, status := range []int{401, 403, 409, 0, 1, 2, 3, 4} {
				if status == 403 && cut.after == 0 {
					continue
				}
				guard := &interrupt135{contributionGuard: c.g, atCheck: cut.at, afterDecision: cut.after}
				var cause error
				err := c.tx(func(ctx context.Context) error {
					guard.fail = func() error {
						switch status {
						case 1:
							cause = f.Fail(403, "OTHER_REFUSAL", "source")
						case 2:
							cause = f.Fail(403, "AUTH_REQUEST_VALIDATION_FAILED", "source")
						case 3:
							cause = f.Fail(404, "OTHER_ABSENCE", "source")
						case 4:
							cause = f.Fail(409, "OTHER_CONFLICT", "source")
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
	c.rolledBack(expired, func(ctx context.Context) error {
		page, err := service.Choices(ctx, c.g, p.Browse{Purpose: "enrollment", Page: 1, Account: c.accounts["social"].ID, Person: person, BusinessAt: in.Month + "-01"})
		if !errors.Is(err, expired) || !reflect.ValueOf(page).IsZero() {
			t.Errorf("interrupted choices: %v", err)
		}
		return err
	})
	c.rolledBack(expired, func(ctx context.Context) error {
		view, err := service.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: in.Assignment, Month: in.Month})
		if !errors.Is(err, expired) || !reflect.ValueOf(view).IsZero() {
			t.Errorf("interrupted balance: %v", err)
		}
		return err
	})
	c.run(func(ctx context.Context) error {
		r, err := c.s.CommandReceipt(ctx, c.g, in.RequestID)
		if err != nil {
			return err
		}
		v, err := c.s.Determine(ctx, c.g, in)
		if err == nil && (r != receipt || !reflect.DeepEqual(v, assessment)) {
			t.Fatal("original receipt or projection changed after failed retries")
		}
		return err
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
	var original p.Source
	live := &interrupt135{contributionGuard: c.g}
	c.run(func(ctx context.Context) error {
		var err error
		original, err = c.s.Maintain(ctx, live, kind, cmd)
		return err
	})
	for _, read := range []bool{true, false} {
		decisions := live.decisions
		if read {
			probe := &interrupt135{contributionGuard: c.g}
			c.run(func(ctx context.Context) error { _, e := c.s.CommandReceipt(ctx, probe, cmd.RequestID); return e })
			decisions = probe.decisions
		}
		if decisions == 0 {
			c.t.Fatal("missing receipt check")
		}
		for _, cause := range []error{f.Fail(401, "AUTH_REQUIRED", "private"), f.Fail(403, "OTHER_REFUSAL", "private"), f.Fail(409, "OTHER_CONFLICT", "private"), &pgconn.PgError{Code: "40001"}} {
			guard := &interrupt135{contributionGuard: c.g, afterDecision: decisions, fail: func() error { return cause }}
			c.rolledBack(cause, func(ctx context.Context) error {
				var out any
				var err error
				if read {
					out, err = c.s.CommandReceipt(ctx, guard, cmd.RequestID)
				} else {
					out, err = c.s.Maintain(ctx, guard, kind, cmd)
				}
				var fault *f.Fault
				if !reflect.ValueOf(out).IsZero() || errors.As(err, &fault) && fault.Message == "private" {
					c.t.Error("unvalidated source replay", kind, read)
				}
				return err
			})
		}
	}
	c.run(func(ctx context.Context) error {
		receipt, e := c.s.CommandReceipt(ctx, c.g, cmd.RequestID)
		if e == nil && (receipt.Original.ID != original.ID || receipt.Original.Revision != original.Revision) {
			c.t.Fatal("receipt changed")
		}
		return e
	})
	c.run(func(ctx context.Context) error {
		got, err := c.s.Maintain(ctx, c.g, kind, cmd)
		if err == nil && !reflect.DeepEqual(original, got) {
			c.t.Fatal("source changed after failed replay", cmd.RequestID)
		}
		return err
	})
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

// M04 now reads dated placements as a result set. Count distinct
// assignments, not the preliminary keys or two segments of one post.
type placementRows135 struct {
	pgx.Rows
	tx       *scanTx135
	previous string
}

type placementBatch135 struct {
	pgx.BatchResults
	tx *scanTx135
}

func (b placementBatch135) Query() (pgx.Rows, error) {
	rows, err := b.BatchResults.Query()
	if err != nil {
		return rows, err
	}
	return &placementRows135{Rows: rows, tx: b.tx}, nil
}

func (tx *scanTx135) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults {
	for _, q := range b.QueuedQueries {
		if strings.Contains(q.SQL, "SELECT seg.assignment_id::text,seg.version::text") && strings.Contains(q.SQL, "staffing.assignment_placement_details") {
			scan := q.Fn
			q.Fn = func(rows pgx.BatchResults) error { return scan(placementBatch135{rows, tx}) }
		}
	}
	return tx.Tx.SendBatch(ctx, b)
}

func (r *placementRows135) Scan(dst ...any) error {
	if err := r.Rows.Scan(dst...); err != nil {
		return err
	}
	id := *dst[0].(*string)
	if id != r.previous {
		r.previous = id
		r.tx.nth--
		if r.tx.nth == 0 {
			return r.tx.failure
		}
	}
	return nil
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
	interrupted := errors.New("interrupted after scanning")
	late := func(n int, run func(context.Context) error) {
		c.rolledBack(interrupted, func(ctx context.Context) error {
			tx, err := dbtx.Require(ctx)
			must(t, err)
			return run(dbtx.With(ctx, &scanTx135{tx, n, interrupted}))
		})
	}
	late(2, func(ctx context.Context) error {
		who, err := c.s.People.StatutoryPerson(ctx, v.person)
		if !errors.Is(err, interrupted) || !reflect.ValueOf(who).IsZero() {
			t.Errorf("late identity failure: %v", err)
		}
		return err
	})
	late(2, func(ctx context.Context) error {
		posts, err := c.s.Posts.StatutoryPeriods(ctx, v.person, f.Period{From: "2025-07-01", Until: "2025-08-01"})
		if !errors.Is(err, interrupted) || posts != nil {
			t.Errorf("late post failure: %v", err)
		}
		return err
	})
	late(1, func(ctx context.Context) error {
		head, err := c.s.Current(ctx, v.person, month)
		if !errors.Is(err, interrupted) || head != nil {
			t.Errorf("late current failure: %v", err)
		}
		return err
	})
	late(1, func(ctx context.Context) error {
		original, err := c.s.Original(ctx, v.person, month, v.original[month].Obligation.Revision)
		if !errors.Is(err, interrupted) || original != nil {
			t.Errorf("late original failure: %v", err)
		}
		return err
	})
	late(1, func(ctx context.Context) error {
		id, record, err := c.s.SettlementEvent(ctx, result)
		if !errors.Is(err, interrupted) || id != "" || !reflect.ValueOf(record).IsZero() {
			t.Errorf("late settlement event failure: %v", err)
		}
		return err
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
