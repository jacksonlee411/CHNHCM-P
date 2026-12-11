//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefits "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestBenefitCostSourceRevisionAndEmptyReadLock(t *testing.T) {
	ctx := t.Context()
	files := hireMigrationSet(t, func(version string) bool { return version <= "00128" })
	if _, err := files.ReadFile("00127_payroll_input_access.sql"); err != nil {
		t.Fatalf("00128 requires the actual 00127 migration: %v", err)
	}
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, files))
	instance, person, option := foundation.NewID(), foundation.NewID(), foundation.NewID()
	assignment, source, subject := foundation.NewID(), foundation.NewID(), foundation.NewID()
	store := &benefits.Store{Instance: instance}
	_, err := pool.Exec(ctx, `INSERT INTO benefits.plan_option(instance_id,id,name,period)
		VALUES($1,$2,'合成个人福利',daterange('2027-01-01',NULL,'[)'))`, instance, option)
	must(t, err)
	within := func(run func(context.Context) error) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return run(dbtx.With(ctx, tx)) })
	}
	newActor := func() benefits.CommandActor {
		return benefits.CommandActor{Subject: subject, Name: "合成经办", Request: foundation.NewID()}
	}

	// Even an empty observation excludes a first writer until the reader is done.
	reader, err := pool.Begin(ctx)
	must(t, err)
	defer reader.Rollback(ctx)
	current, err := store.CurrentPersonalCosts(dbtx.With(ctx, reader), assignment, "2027-06")
	must(t, err)
	if len(current) != 0 {
		t.Fatalf("new slot has %d current costs", len(current))
	}
	lockKey := "benefits/" + instance + "/" + assignment + "/2027-06"
	must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var acquired bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, lockKey).Scan(&acquired); err != nil {
			return err
		}
		if acquired {
			t.Error("the empty current read did not pin the assignment month")
		}
		return nil
	}))
	must(t, reader.Commit(ctx))

	var enrollment public.Enrollment
	must(t, within(func(tx context.Context) error {
		var err error
		enrollment, err = store.ChangeEnrollment(tx, newActor(), benefits.EnrollmentCommand{
			Person: person, Option: option, Effective: foundation.Period{From: "2027-06-01"},
		})
		return err
	}))
	basis := domain.AssignmentBasis{
		ID: assignment, Person: person, Source: source, Active: true,
		Effective: foundation.Period{From: "2027-06-01", Until: "2027-07-01"},
	}
	firstCommand := benefits.CostConfirmation{
		Person: person, Enrollment: enrollment.ID, EnrollmentRevision: enrollment.Revision,
		Assignment: assignment, Month: "2027-06", BusinessAt: "2027-06-12",
		Shares: domain.CostShares{PersonalCents: 12000, EmployerCents: 8000},
	}
	actor := newActor()
	var first, corrected public.PersonalCost
	must(t, within(func(tx context.Context) error {
		var err error
		first, err = store.ConfirmCost(tx, actor, firstCommand, basis)
		return err
	}))
	correction := firstCommand
	correction.Cost, correction.Expected = first.ID, first.Revision
	correction.Shares.PersonalCents = 14000
	must(t, within(func(tx context.Context) error {
		var err error
		corrected, err = store.ConfirmCost(tx, newActor(), correction, basis)
		return err
	}))
	must(t, within(func(tx context.Context) error {
		inactive := basis
		inactive.Active = false
		replay, err := store.ConfirmCost(tx, actor, firstCommand, inactive)
		if err != nil {
			return err
		}
		original, err := store.OriginalPersonalCost(tx, assignment, "2027-06", first.ID, first.Revision)
		if err != nil {
			return err
		}
		live, err := store.CurrentPersonalCosts(tx, assignment, "2027-06")
		if err != nil {
			return err
		}
		if len(live) != 1 || live[0].Revision != corrected.Revision || corrected.ID != first.ID || corrected.Previous != first.Revision ||
			corrected.PersonalCents == nil || *corrected.PersonalCents != 14000 || original.PersonalCents == nil || *original.PersonalCents != 12000 ||
			replay.Revision != original.Revision || replay.PersonalCents == nil || *replay.PersonalCents != 12000 {
			t.Fatalf("current, original and replay did not identify distinct revisions: %+v %+v %+v", live, original, replay)
		}
		return nil
	}))
	assertBenefitFailure(t, within(func(tx context.Context) error {
		_, err := store.ConfirmCost(tx, newActor(), firstCommand, basis)
		return err
	}), "BENEFIT_COST_CHANGED")
	assertBenefitFailure(t, within(func(tx context.Context) error {
		_, err := store.ChangeEnrollment(tx, newActor(), benefits.EnrollmentCommand{
			Person: person, Option: option, Enrollment: enrollment.ID, Expected: enrollment.Revision, Delete: true,
		})
		return err
	}), "BENEFIT_ENROLLMENT_COST_HISTORY")
	assertBenefitFailure(t, within(func(tx context.Context) error {
		_, err := store.OriginalPersonalCost(tx, foundation.NewID(), "2027-06", first.ID, first.Revision)
		return err
	}), "BENEFIT_COST_ORIGINAL")
}

func assertBenefitFailure(t *testing.T, err error, code string) {
	t.Helper()
	var fault *foundation.Fault
	if !errors.As(err, &fault) || fault.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}
