//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	workdb "chnhcm.local/chnhcm/internal/contexts/worktime/infra/postgres"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestWorktimeWithdrawalRetainsOriginalsAndIdempotentResult(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00128" })))
	store := &workdb.Store{Instance: foundation.NewID()}
	const month, operator = "2027-06", "合成假勤经办"
	subject, absenceRequest, withdrawalRequest := foundation.NewID(), foundation.NewID(), foundation.NewID()
	post := work.Assignment{ID: foundation.NewID(), Person: foundation.NewID(), Source: foundation.NewID(),
		Active: []foundation.Period{{From: "2027-06-01", Until: "2027-07-01"}}}
	within := func(run func(context.Context) error) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return run(dbtx.With(ctx, tx)) })
	}
	one, twentyTwo := 1, 22
	absenceInput := work.Confirmation{Days: &one, Dates: []string{"2027-06-12"}}
	var absence, attendance work.Publication
	must(t, within(func(tx context.Context) error {
		var err error
		absence, err = store.Confirm(tx, post, month, "absence", subject, operator, absenceRequest, absenceInput)
		if err != nil {
			return err
		}
		attendance, err = store.Confirm(tx, post, month, "attendance", subject, operator, foundation.NewID(), work.Confirmation{Days: &twentyTwo})
		return err
	}))
	var withdrawal work.Withdrawals = store
	withdraw := func(forMonth, kind, key, expected string) (out work.SourceRevision, err error) {
		err = within(func(tx context.Context) error {
			out, err = withdrawal.Withdraw(tx, post.ID, forMonth, kind, subject, operator, key, work.Withdrawal{Expected: expected})
			return err
		})
		return out, err
	}
	assertFault := func(err error, code string) {
		t.Helper()
		var fault *foundation.Fault
		if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != code {
			t.Fatalf("got %v, want 409 %s", err, code)
		}
	}
	_, err := withdraw(month, "attendance", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	_, err = withdraw("2027-07", "absence", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	_, err = withdraw(month, "absence", absenceRequest, absence.Revision)
	assertFault(err, "TIME_REQUEST")
	withdrawn, err := withdraw(month, "absence", withdrawalRequest, absence.Revision)
	must(t, err)
	if withdrawn.Status != work.SourceWithdrawn || withdrawn.Previous != absence.Revision || withdrawn.Revision == absence.Revision ||
		withdrawn.Version != absence.Version+1 || withdrawn.AssignmentSource != post.Source || withdrawn.Person != post.Person ||
		withdrawn.Days != nil || len(withdrawn.Dates) != 0 || len(withdrawn.Coverage) != 0 || withdrawn.AbsenceCoverage != "" {
		t.Fatal("撤回结果应持原任职和前版且没有可采用量", withdrawn)
	}
	_, err = withdraw(month, "absence", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	var zeroConfirmation work.Publication
	must(t, within(func(tx context.Context) error {
		current, err := store.CurrentRevision(tx, post.ID, month, "absence")
		must(t, err)
		if current.Revision != withdrawn.Revision || current.Status != work.SourceWithdrawn || current.Days != nil {
			t.Fatal("新观察应查到撤回后继", current)
		}
		_, err = store.Current(tx, post.ID, month, "absence")
		assertFault(err, "TIME_SOURCE_STATE")
		original, err := store.Confirm(tx, post, month, "absence", subject, operator, absenceRequest, absenceInput)
		must(t, err)
		if original.Revision != absence.Revision || original.Days != one || !slices.Equal(original.Dates, absenceInput.Dates) {
			t.Fatal("撤回后重送应定位原确认与实际日期", original)
		}
		priorAttendance, err := store.Original(tx, post.ID, attendance.Revision)
		must(t, err)
		if priorAttendance.AbsenceCoverage != absence.Revision || priorAttendance.Days != twentyTwo {
			t.Fatal("旧出勤仍应引用原缺勤确认", priorAttendance)
		}
		zero := 0
		zeroConfirmation, err = store.Confirm(tx, post, month, "absence", subject, operator, foundation.NewID(),
			work.Confirmation{Expected: withdrawn.Revision, Days: &zero})
		return err
	}))
	if zeroConfirmation.Days != 0 || zeroConfirmation.Previous != withdrawn.Revision {
		t.Fatal("重新确认零应保留撤回为前版", zeroConfirmation)
	}
	replay, err := withdraw(month, "absence", withdrawalRequest, absence.Revision)
	must(t, err)
	if replay.Revision != withdrawn.Revision || replay.RecordedAt != withdrawn.RecordedAt || replay.Status != work.SourceWithdrawn {
		t.Fatal("同号应查回旧撤回结果", replay)
	}
	_, err = withdraw(month, "absence", withdrawalRequest, zeroConfirmation.Revision)
	assertFault(err, "TIME_REQUEST")
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := withdraw(month, "absence", foundation.NewID(), zeroConfirmation.Revision)
			results <- err
		}()
	}
	accepted := 0
	for range 2 {
		if err := <-results; err == nil {
			accepted++
		} else {
			assertFault(err, "TIME_VERSION")
		}
	}
	if accepted != 1 {
		t.Fatalf("并发撤回应只有一次取得后继，实际 %d 次", accepted)
	}
	must(t, within(func(tx context.Context) error {
		old, err := store.OriginalRevision(tx, post.ID, month, "absence", zeroConfirmation.Revision)
		must(t, err)
		if old.Status != work.SourceConfirmed || old.Days == nil || *old.Days != 0 {
			t.Fatal("原确认零应可按确切原号读取", old)
		}
		return nil
	}))
	var count int
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM worktime.publication WHERE instance_id=$1", store.Instance).Scan(&count))
	if count != 5 {
		t.Fatal("重试、变版冲突和两次实际撤回应仅留下五份业务修订", count)
	}
}
