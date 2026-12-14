//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefits "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observe the actual blocker on a third connection. Never use the waiting
// connection from the main goroutine before its command has returned.
func waitCostLock(t *testing.T, pool *pgxpool.Pool, holder, waiter pgx.Tx, work func(context.Context) error, release func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	blocker, waiting := holder.Conn().PgConn().PID(), waiter.Conn().PgConn().PID()
	done := make(chan struct{})
	var err error
	go func() {
		defer close(done)
		err = work(dbtx.With(ctx, waiter))
	}()
	defer func() { cancel(); <-done }()
	for {
		var blocked bool
		must(t, pool.QueryRow(ctx, "SELECT $1::int=ANY(pg_blocking_pids($2::int))", blocker, waiting).Scan(&blocked))
		if blocked {
			t.Logf("backend %d waiting for %d", waiting, blocker)
			break
		}
		select {
		case <-done:
			t.Fatalf("command finished without waiting for backend %d: %v", blocker, err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	release()
	<-done
	must(t, err)
}

func TestBenefitPositiveCostAssignments(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00128" })))
	// Keep the 00128 baseline, then run current commands on the upgraded schema.
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	t.Logf("PostgreSQL port %d", pool.Config().ConnConfig.Port)
	type pair = public.PersonalCostAssignment
	const month = "2027-06"
	store := &benefits.Store{Instance: foundation.NewID()}
	other := &benefits.Store{Instance: foundation.NewID()}
	people := []string{foundation.NewID(), foundation.NewID()}
	posts := []string{foundation.NewID(), foundation.NewID(), foundation.NewID()}
	slices.Sort(people)
	slices.Sort(posts)
	// Person and assignment order deliberately disagree.
	a := pair{Person: people[0], Assignment: posts[1]}
	b := pair{Person: people[0], Assignment: posts[2]}
	c := pair{Person: people[1], Assignment: posts[0]}
	subject := foundation.NewID()
	actor := func() benefits.CommandActor {
		return benefits.CommandActor{Subject: subject, Name: "合成费用经办", Request: foundation.NewID()}
	}
	begin := func() pgx.Tx {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		must(t, err)
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		return tx
	}
	in := func(tx pgx.Tx) context.Context { return dbtx.With(ctx, tx) }
	// Exercise both real transaction orders, observing the blocked backend.
	for _, resolveFirst := range []bool{true, false} {
		owner, plan := foundation.NewID(), foundation.NewID()
		_, err := pool.Exec(ctx, `INSERT INTO benefits.plan_option(instance_id,id,name,period)
			VALUES($1,$2,'合成申请恢复',daterange('2027-01-01',NULL,'[)'))`, store.Instance, plan)
		must(t, err)
		who := actor()
		apply := func(c context.Context) error {
			_, err := store.ChangeEnrollment(c, who, benefits.EnrollmentCommand{Person: owner, Option: plan, Effective: foundation.Period{From: "2027-01-01"}})
			return err
		}
		resolve := func(c context.Context) error {
			closed, err := store.ResolveMissing(c, who, "enroll", benefits.RequestTarget{ID: owner})
			if err == nil && closed != resolveFirst {
				return fmt.Errorf("unexpected request resolution: %t", closed)
			}
			return err
		}
		holder, waiter := begin(), begin()
		first, second := apply, resolve
		if resolveFirst {
			first, second = resolve, func(c context.Context) error {
				var fault *foundation.Fault
				if e := apply(c); !errors.As(e, &fault) || fault.Code != "BENEFIT_REQUEST_CLOSED" {
					return fmt.Errorf("late write: %v", e)
				}
				return nil
			}
		}
		must(t, first(in(holder)))
		waitCostLock(t, pool, holder, waiter, second, func() { must(t, holder.Commit(ctx)) })
		must(t, waiter.Commit(ctx))
		var saved, closed int
		must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM benefits.command_receipt WHERE instance_id=$1 AND request_id=$2),
			(SELECT count(*) FROM benefits.closed_request WHERE instance_id=$1 AND request_id=$2)`, store.Instance, who.Request).Scan(&saved, &closed))
		if saved+closed != 1 || (closed == 1) != resolveFirst {
			t.Fatalf("successes %d, negative decisions %d", saved, closed)
		}
	}
	// Use actual enrollment and cost commands with synthetic M04 inputs.
	type sample struct {
		*benefits.Store
		cmd   benefits.CostConfirmation
		basis domain.AssignmentBasis
	}
	enroll := func(s *benefits.Store, post pair, period string, cents int64) sample {
		tx := begin()
		option := foundation.NewID()
		_, err := tx.Exec(ctx, `INSERT INTO benefits.plan_option(instance_id,id,name,period)
			VALUES($1,$2,$3,daterange('2027-01-01',NULL,'[)'))`, s.Instance, option, "合成福利"+option[:8])
		must(t, err)
		effective := foundation.Period{From: "2027-01-01"}
		e, err := s.ChangeEnrollment(in(tx), actor(), benefits.EnrollmentCommand{
			Person: post.Person, Option: option, Effective: effective,
		})
		must(t, err)
		must(t, tx.Commit(ctx))
		return sample{s, benefits.CostConfirmation{
			Person: post.Person, Enrollment: e.ID, EnrollmentRevision: e.Revision, Assignment: post.Assignment,
			Month: period, BusinessAt: period + "-12", Shares: domain.CostShares{PersonalCents: cents, EmployerCents: 8000},
		}, domain.AssignmentBasis{ID: post.Assignment, Person: post.Person, Source: foundation.NewID(), Active: true, Effective: effective}}
	}
	correct := func(s sample, previous public.PersonalCost, cents int64) sample {
		s.cmd.Cost, s.cmd.Expected, s.cmd.Shares.PersonalCents = previous.ID, previous.Revision, cents
		return s
	}
	confirm := func(tx pgx.Tx, s sample) public.PersonalCost {
		t.Helper()
		v, err := s.ConfirmCost(in(tx), actor(), s.cmd, s.basis)
		must(t, err)
		return v
	}
	check := func(got []pair, err error, want ...pair) {
		t.Helper()
		must(t, err)
		if !slices.Equal(got, want) {
			t.Fatalf("assignments %+v, want %+v", got, want)
		}
	}
	scope := func(tx pgx.Tx, s *benefits.Store, period, person string, want ...pair) {
		t.Helper()
		for _, read := range []func(context.Context, string, string) ([]pair, error){
			s.DiscoverPersonalCostAssignments, s.PositivePersonalCostAssignments,
		} {
			got, err := read(in(tx), period, person)
			check(got, err, want...)
		}
	}
	amount := func(tx pgx.Tx, expected public.PersonalCost, cents int64) {
		t.Helper()
		live, err := store.CurrentPersonalCosts(in(tx), expected.Assignment, month)
		must(t, err)
		if len(live) != 1 || live[0].ID != expected.ID || live[0].Revision != expected.Revision ||
			live[0].PersonalCents == nil || *live[0].PersonalCents != cents {
			t.Fatalf("expected %s at %d cents, got %+v", expected.Revision, cents, live)
		}
	}
	original := func(tx pgx.Tx, v public.PersonalCost, cents int64) {
		t.Helper()
		saved, err := store.OriginalPersonalCost(in(tx), v.Assignment, month, v.ID, v.Revision)
		must(t, err)
		if saved.Revision != v.Revision || saved.PersonalCents == nil || *saved.PersonalCents != cents {
			t.Fatalf("wrong original %+v", saved)
		}
	}
	for _, read := range []func(context.Context, string, string) ([]pair, error){
		store.DiscoverPersonalCostAssignments, store.PositivePersonalCostAssignments,
	} {
		if _, err := read(ctx, month, ""); err == nil {
			t.Fatal("accepted enumeration without caller transaction")
		}
		tx := begin()
		_, err := read(in(tx), "2027-13", "")
		assertBenefitFailure(t, err, "BENEFIT_COST_SCOPE")
		_, err = read(in(tx), month, " ")
		assertBenefitFailure(t, err, "BENEFIT_COST_SCOPE")
		must(t, tx.Rollback(ctx))
	}

	// The reader holds the month even when its chosen person has no costs.
	// Other months and tenants can still confirm on the same assignment.
	main := enroll(store, a, month, 12000)
	second := enroll(store, b, month, 5000)
	peer := enroll(store, c, month, 9000)
	july := enroll(store, a, "2027-07", 13000)
	foreign := enroll(other, a, month, 15000)
	writeBehind := func(reader pgx.Tx, s sample, beforeCommit func(), commit bool) public.PersonalCost {
		t.Helper()
		writer := begin()
		var saved public.PersonalCost
		waitCostLock(t, pool, reader, writer, func(tx context.Context) error {
			var err error
			saved, err = s.ConfirmCost(tx, actor(), s.cmd, s.basis)
			return err
		}, func() {
			beforeCommit()
			must(t, reader.Commit(ctx))
		})
		if commit {
			must(t, writer.Commit(ctx))
		} else {
			must(t, writer.Rollback(ctx))
		}
		return saved
	}
	readBehind := func(writer pgx.Tx, person string, commit bool, before, after []pair) pgx.Tx {
		t.Helper()
		reader := begin()
		// Discover must be able to finish before releasing the writer.
		instant, stop := context.WithTimeout(in(reader), 3*time.Second)
		got, err := store.DiscoverPersonalCostAssignments(instant, month, person)
		stop()
		check(got, err, before...)
		waitCostLock(t, pool, writer, reader, func(tx context.Context) error {
			var err error
			got, err = store.PositivePersonalCostAssignments(tx, month, person)
			return err
		}, func() {
			if commit {
				must(t, writer.Commit(ctx))
			} else {
				must(t, writer.Rollback(ctx))
			}
		})
		check(got, nil, after...)
		return reader
	}
	t.Log("empty full scope, distinct month and instance, rollback of first cost")
	reader := begin()
	scope(reader, store, month, "")
	writer := begin()
	confirm(writer, july)
	confirm(writer, foreign)
	must(t, writer.Commit(ctx))
	writeBehind(reader, main, func() { scope(reader, store, month, "") }, false)
	reader = begin()
	scope(reader, store, month, a.Person)
	writeBehind(reader, peer, func() { scope(reader, store, month, "") }, false)

	t.Log("writer first, discover empty, protected read after rollback and commit")
	writer = begin()
	confirm(writer, main)
	reader = readBehind(writer, a.Person, false, nil, nil)
	must(t, reader.Commit(ctx))
	writer = begin()
	first := confirm(writer, main)
	reader = readBehind(writer, "", true, nil, []pair{a})
	amount(reader, first, 12000)
	must(t, reader.Commit(ctx))

	t.Log("B holds the month, exact A returns, current A must wait without holding its slot")
	correction := correct(main, first, 14000)
	writer = begin()
	confirm(writer, second)
	reader = begin()
	instant, stop := context.WithTimeout(in(reader), 3*time.Second)
	saved, err := store.OriginalPersonalCost(instant, a.Assignment, month, first.ID, first.Revision)
	stop()
	must(t, err)
	if saved.Revision != first.Revision || saved.PersonalCents == nil || *saved.PersonalCents != 12000 {
		t.Fatal("exact cost lost while another assignment was being confirmed")
	}
	var live []public.PersonalCost
	waitCostLock(t, pool, writer, reader, func(tx context.Context) error {
		var err error
		live, err = store.CurrentPersonalCosts(tx, a.Assignment, month)
		return err
	}, func() {
		// Taking A here would deadlock if the current reader had locked A first.
		confirm(writer, correction)
		must(t, writer.Rollback(ctx))
	})
	if len(live) != 1 || live[0].Revision != first.Revision || live[0].PersonalCents == nil || *live[0].PersonalCents != 12000 {
		t.Fatal("current cost read observed a rolled-back correction")
	}
	scope(reader, store, month, "", a)
	must(t, reader.Commit(ctx))

	t.Log("current cost first, then enumerate while correction waits")
	reader = begin()
	amount(reader, first, 12000)
	writeBehind(reader, correction, func() {
		scope(reader, store, month, "", a)
		amount(reader, first, 12000)
	}, false)
	t.Log("enumeration first, same assignment and new amount")
	reader = begin()
	scope(reader, store, month, a.Person, a)
	next := writeBehind(reader, correction, func() { amount(reader, first, 12000) }, true)
	reader = begin()
	amount(reader, next, 14000)
	original(reader, first, 12000)
	must(t, reader.Commit(ctx))
	writer = begin()
	reset := confirm(writer, correct(main, next, 12000))
	must(t, writer.Commit(ctx))
	t.Log("correction first, same set, new revision after commit")
	writer = begin()
	current := confirm(writer, correct(main, reset, 14000))
	reader = readBehind(writer, a.Person, true, []pair{a}, []pair{a})
	if current.Revision == reset.Revision || current.Previous != reset.Revision {
		t.Fatal("correction did not append to the exact source")
	}
	amount(reader, current, 14000)
	original(reader, reset, 12000)
	t.Logf("assignment %s cost %s: 120.00 %s -> 140.00 %s", a.Assignment, current.ID, reset.Revision, current.Revision)
	must(t, reader.Commit(ctx))

	t.Log("new assignment waits behind a person read; other person enters after a full read")
	reader = begin()
	scope(reader, store, month, a.Person, a)
	writeBehind(reader, second, func() { scope(reader, store, month, "", a) }, true)
	reader = begin()
	scope(reader, store, month, "", a, b)
	writeBehind(reader, peer, func() { scope(reader, store, month, "", a, b) }, true)
	reader = begin()
	scope(reader, store, month, "", a, b, c)
	scope(reader, store, month, a.Person, a, b)
	scope(reader, store, month, c.Person, c)
	scope(reader, store, "2027-07", "", a)
	scope(reader, other, month, "", a)
	must(t, reader.Commit(ctx))

	t.Log("two independent costs on a single assignment, employer-only and last positive correction")
	extra := enroll(store, a, month, 18000)
	writer = begin()
	independent := confirm(writer, extra)
	must(t, writer.Commit(ctx))
	reader = begin()
	scope(reader, store, month, "", a, b, c)
	both, err := store.CurrentPersonalCosts(in(reader), a.Assignment, month)
	must(t, err)
	if len(both) != 2 || both[0].ID == both[1].ID ||
		!slices.ContainsFunc(both, func(v public.PersonalCost) bool { return v.Revision == current.Revision }) ||
		!slices.ContainsFunc(both, func(v public.PersonalCost) bool { return v.Revision == independent.Revision }) {
		t.Fatalf("lost independent costs: %+v", both)
	}
	writeBehind(reader, correct(extra, independent, 0), func() { scope(reader, store, month, "", a, b, c) }, true)
	writer = begin()
	zero := confirm(writer, correct(main, current, 0))
	reader = readBehind(writer, "", true, []pair{a, b, c}, []pair{b, c})
	original(reader, current, 14000)
	original(reader, independent, 18000)
	original(reader, zero, 0)
	must(t, reader.Commit(ctx))
	writer = begin()
	positive := confirm(writer, correct(main, zero, 12000))
	must(t, writer.Commit(ctx))

	t.Log("withdrawal supersedes last positive, confirmation restores it")
	writer = begin()
	who := actor()
	request := benefits.CostWithdrawal{
		Person: a.Person, Enrollment: positive.Enrollment, Assignment: a.Assignment,
		Month: month, Cost: positive.ID, Expected: positive.Revision,
	}
	access := syntheticWithdrawalAccess(positive)
	withdrawalResult, err := store.WithdrawCost(in(writer), who, request, access)
	must(t, err)
	withdrawal := withdrawalResult.Revision
	reader = readBehind(writer, a.Person, true, []pair{a, b}, []pair{b})
	original(reader, positive, 12000)
	withdrawn, err := store.OriginalPersonalCost(in(reader), a.Assignment, month, positive.ID, withdrawal)
	must(t, err)
	if withdrawn.Status != public.CostWithdrawn || withdrawn.PersonalCents != nil || withdrawn.Previous != positive.Revision {
		t.Fatal("withdrawal changed original or supplied a quantity")
	}
	restored := writeBehind(reader, correct(main, withdrawn, 12000), func() { scope(reader, store, month, "", b, c) }, true)
	reader = begin()
	scope(reader, store, month, "", a, b, c)
	original(reader, first, 12000)
	original(reader, restored, 12000)
	if restored.Previous != withdrawal || restored.ID != positive.ID {
		t.Fatal("reconfirmation did not restore the original cost")
	}
	must(t, reader.Commit(ctx))
	writer = begin()
	replay, err := store.WithdrawCost(in(writer), who, request, access)
	must(t, err)
	if replay != withdrawalResult || replay != withdrawn {
		t.Fatal("late replay did not return the exact withdrawal")
	}
	must(t, writer.Commit(ctx))
	reader = begin()
	scope(reader, store, month, "", a, b, c)
	after, err := store.CurrentPersonalCosts(in(reader), a.Assignment, month)
	must(t, err)
	if len(after) != 2 || !slices.ContainsFunc(after, func(v public.PersonalCost) bool {
		return v.ID == restored.ID && v.Revision == restored.Revision && v.PersonalCents != nil && *v.PersonalCents == 12000
	}) {
		t.Fatal("late replay changed the current costs", after)
	}
	t.Logf("zero %s, positive %s, withdrawal %s, reconfirmation %s", zero.Revision, positive.Revision, withdrawal, restored.Revision)
	must(t, reader.Commit(ctx))
}
