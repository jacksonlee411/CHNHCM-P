//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefits "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Isolated source tests grant only this synthetic cost. HTTP reads below use
// the real guard. TestBenefitManagementHTTP321 covers the signed-in withdrawal route.
func syntheticWithdrawalAccess(cost public.PersonalCost) benefits.CostWithdrawalAccess {
	return func(ctx context.Context, actual public.PersonalCost, replay bool) error {
		if _, err := dbtx.Require(ctx); err != nil {
			return err
		}
		if actual.ID != cost.ID || actual.Person != cost.Person || actual.Enrollment != cost.Enrollment ||
			actual.Assignment != cost.Assignment || actual.Month != cost.Month ||
			(replay && (actual.Status != public.CostWithdrawn || actual.Previous != cost.Revision)) {
			return errors.New("unexpected withdrawal target")
		}
		return nil
	}
}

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
	// Keep the 00128 baseline, then run current commands on the upgraded schema.
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))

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

	request := benefits.CostWithdrawal{
		Person: person, Enrollment: enrollment.ID, Assignment: assignment,
		Month: "2027-06", Cost: first.ID, Expected: corrected.Revision,
	}
	who := newActor()
	check := syntheticWithdrawalAccess(corrected)
	if _, err := store.WithdrawCost(ctx, who, request, check); err == nil {
		t.Fatal("withdrawal outside a transaction")
	}
	withdraw := func(a benefits.CommandActor, in benefits.CostWithdrawal) (out public.PersonalCost, err error) {
		t.Helper()
		err = within(func(tx context.Context) error {
			var e error
			out, e = store.WithdrawCost(tx, a, in, check)
			return e
		})
		return
	}
	for _, mutate := range []func(*benefits.CostWithdrawal){
		func(r *benefits.CostWithdrawal) { r.Person = foundation.NewID() },
		func(r *benefits.CostWithdrawal) { r.Assignment = foundation.NewID() },
		func(r *benefits.CostWithdrawal) { r.Month = "2027-07" },
		func(r *benefits.CostWithdrawal) { r.Enrollment = foundation.NewID() },
		func(r *benefits.CostWithdrawal) { r.Cost = foundation.NewID() },
	} {
		wrong := request
		mutate(&wrong)
		_, err := withdraw(who, wrong)
		assertBenefitFailure(t, err, "BENEFIT_COST_ORIGINAL")
	}
	stale := request
	stale.Expected = first.Revision
	_, err = withdraw(who, stale)
	assertBenefitFailure(t, err, "BENEFIT_COST_CHANGED")
	abort := errors.New("abort before commit")
	if err := within(func(tx context.Context) error {
		if _, err := store.WithdrawCost(tx, who, request, check); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	ledger := func(versions, receipts int) {
		t.Helper()
		var v, r int
		must(t, pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM benefits.cost_revision WHERE instance_id=$1),
			(SELECT count(*) FROM benefits.command_receipt WHERE instance_id=$1 AND operation='withdraw_cost')`,
			instance).Scan(&v, &r))
		if v != versions || r != receipts {
			t.Fatalf("cost revisions %d, withdrawal receipts %d, want %d and %d", v, r, versions, receipts)
		}
	}
	ledger(2, 0)
	denied := foundation.Fail(403, "BENEFIT_SOURCE_FORBIDDEN", "无权办理")
	refuse := func(in benefits.CostWithdrawal, want public.PersonalCost, isReplay bool) {
		t.Helper()
		err := within(func(tx context.Context) error {
			out, err := store.WithdrawCost(tx, who, in, func(_ context.Context, actual public.PersonalCost, replay bool) error {
				if replay != isReplay || actual.Revision != want.Revision || actual.Month != want.Month || actual.Assignment != want.Assignment {
					t.Fatal("authorization did not receive the actual original", actual, replay)
				}
				return denied
			})
			if out != (public.PersonalCost{}) {
				t.Fatal("denied withdrawal exposed its original", out)
			}
			return err
		})
		assertBenefitFailure(t, err, "BENEFIT_SOURCE_FORBIDDEN")
	}
	refuse(request, corrected, false)
	ledger(2, 0)
	w, err := withdraw(who, request)
	must(t, err)
	if w.Person != person || w.Enrollment != enrollment.ID || w.EnrollmentSource != enrollment.Revision ||
		w.Assignment != assignment || w.AssignmentSource != source || w.BusinessAt != firstCommand.BusinessAt ||
		w.Month != request.Month || w.ID != first.ID || w.Previous != corrected.Revision || w.Status != public.CostWithdrawn ||
		w.PersonalCents != nil || w.Revision == corrected.Revision {
		t.Fatal("withdrawal must retain the confirmed basis without an amount", w)
	}
	replay, err := withdraw(who, request)
	must(t, err)
	if replay != w {
		t.Fatal("replay lost the exact withdrawal", replay)
	}
	_, err = withdraw(who, stale)
	assertBenefitFailure(t, err, "BENEFIT_COMMAND_REUSE")
	anotherMonth, anotherEnrollment, anotherAssignment := request, request, request
	anotherMonth.Month = "2027-07"
	anotherEnrollment.Enrollment = foundation.NewID()
	anotherAssignment.Assignment = foundation.NewID()
	for _, changed := range []benefits.CostWithdrawal{anotherMonth, anotherEnrollment, anotherAssignment} {
		_, err = withdraw(who, changed)
		assertBenefitFailure(t, err, "BENEFIT_COMMAND_REUSE")
		refuse(changed, w, true)
	}
	refuse(request, w, true)
	other := who
	other.Subject = foundation.NewID()
	_, err = withdraw(other, request)
	assertBenefitFailure(t, err, "BENEFIT_COST_CHANGED")
	repeat := request
	repeat.Expected = w.Revision
	_, err = withdraw(newActor(), repeat)
	assertBenefitFailure(t, err, "BENEFIT_COST_CHANGED")
	ledger(3, 1)
}

func TestBenefitPersonalCostHTTPKeepsExactAmountAndRevokesReads(t *testing.T) {
	const entry, day, month = "2027-05-01", "2027-06-12", "2027-06"
	x := setupDatedAssignment(t, entry, "合成沈青福利费用原件")
	f, operator := x.h.f, x.h.b
	assignment := x.hire["assignment"].(string)
	source := operator.call("GET", "/api/v1/assignments/"+assignment+"?businessAt="+day, nil, "", 200)["sourceVersion"].(string)
	path := "/api/v1/benefits/assignments/" + assignment + "/personal-costs"
	current := path + "?month=" + month
	store := &benefits.Store{Instance: f.instance}
	option := foundation.NewID()
	f.exec(`INSERT INTO benefits.plan_option(instance_id,id,name,period)
		VALUES($1,$2,'合成补充福利',daterange('2027-01-01',NULL,'[)'))`, f.instance, option)
	within := func(run func(context.Context) error) error {
		return pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error { return run(dbtx.With(f.ctx, tx)) })
	}
	actor := func() benefits.CommandActor {
		return benefits.CommandActor{Subject: operator.subject, Name: "合成福利经办", Request: foundation.NewID()}
	}
	var enrollment public.Enrollment
	must(t, within(func(ctx context.Context) error {
		var err error
		enrollment, err = store.ChangeEnrollment(ctx, actor(), benefits.EnrollmentCommand{
			Person: x.person, Option: option, Effective: foundation.Period{From: entry},
		})
		return err
	}))
	manager := newQueryManager(f, x.bu)
	manager.grant(manager.role("employment", "enterprise", manager.enterprise), assignment, "duty", nil)
	checkEntry := func(want bool) {
		t.Helper()
		access := manager.clerk.call("GET", "/api/v1/worktime/assignments/"+assignment+"/access?month="+month, nil, "", 200)
		if access["deductionRead"] != want {
			t.Fatal("个人费用入口应按实际任职及所属月独立核权", access)
		}
	}
	checkEntry(false)
	manager.clerk.call("GET", current, nil, "", 403)
	role := manager.cmd(manager.root, access.ManagementCommand{
		Operation: "role.add",
		Version:   &access.Definition{Kind: "role", Name: "按岗查个人福利费用", EffectiveOn: "1900-01-01", Actions: []string{access.DeductionRead}},
		NewScope:  &access.Definition{Kind: "scope", Name: "费用原任职", TargetKind: access.PayrollSourceScope, TargetID: assignment},
		NewFields: &access.Definition{Kind: "fields", Name: "只读个人份额", Read: []string{"deductionAmount"}},
	}, 200)["target"].(string)
	grant := manager.cmd(manager.root, access.ManagementCommand{
		Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty",
	}, 200)["target"].(string)
	checkEntry(true)
	if empty := manager.clerk.call("GET", current, nil, "", 200); len(empty["records"].([]any)) != 0 {
		t.Fatal("获权尚无费用的任职应为空态", empty)
	}
	command := benefits.CostConfirmation{
		Person: x.person, Enrollment: enrollment.ID, EnrollmentRevision: enrollment.Revision,
		Assignment: assignment, Month: month, BusinessAt: day, Shares: domain.CostShares{EmployerCents: 8000},
	}
	basis := domain.AssignmentBasis{ID: assignment, Person: x.person, Source: source, Active: true, Effective: foundation.Period{From: entry}}
	confirm := func(in benefits.CostConfirmation) (out public.PersonalCost) {
		t.Helper()
		must(t, within(func(ctx context.Context) error {
			var err error
			out, err = store.ConfirmCost(ctx, actor(), in, basis)
			return err
		}))
		return out
	}
	originalPath := func(cost public.PersonalCost, selectedMonth string) string {
		return path + "/" + cost.ID + "/revisions/" + cost.Revision + "?month=" + selectedMonth
	}
	assertAmount := func(v planBody, revision string, cents float64) {
		t.Helper()
		if v["revision"] != revision || v["personalCents"] != cents || v["currency"] != "CNY" || v["status"] != "confirmed" {
			t.Fatal("获权个人金额或原修订不符", v)
		}
		for _, field := range []string{"personId", "optionId", "enrollmentId", "enrollmentSource", "assignmentSource", "employerCents", "recordedAt"} {
			if _, exposed := v[field]; exposed {
				t.Fatalf("个人费用读取泄露 %s: %v", field, v)
			}
		}
	}
	unitOnly := confirm(command)
	assertAmount(manager.clerk.call("GET", originalPath(unitOnly, month), nil, "", 200), unitOnly.Revision, 0)
	command.Cost, command.Expected, command.Shares.PersonalCents = unitOnly.ID, unitOnly.Revision, 12000
	first := confirm(command)
	command.Expected, command.Shares.PersonalCents = first.Revision, 14000
	corrected := confirm(command)
	for _, url := range []string{current, originalPath(first, month)} {
		manager.clerk.call("GET", url+"&month=2027-07", nil, "", 400)
		got := manager.clerk.call("GET", url+"&revision="+corrected.Revision, nil, "", 422)
		if got["code"] != "SOURCE_REVISION" || got["revision"] != nil || got["records"] != nil || got["personalCents"] != nil {
			t.Fatal("查询修订不得覆盖路径修订或泄露费用", got)
		}
	}
	manager.clerk.call("GET", originalPath(first, ""), nil, "", 422)
	list := manager.clerk.call("GET", current, nil, "", 200)["records"].([]any)
	if len(list) != 1 {
		t.Fatal("按同一费用键应只见已确认末版", list)
	}
	latest := list[0].(planBody)
	assertAmount(latest, corrected.Revision, 14000)
	original := manager.clerk.call("GET", originalPath(first, month), nil, "", 200)
	assertAmount(original, first.Revision, 12000)
	if latest["previous"] != first.Revision || original["previous"] != unitOnly.Revision {
		t.Fatal("当前与历史应分别定位到各自的获权前版", latest, original)
	}
	manager.clerk.call("GET", originalPath(first, "2027-05"), nil, "", 404)
	var withdrawn public.PersonalCost
	must(t, within(func(ctx context.Context) error {
		var err error
		withdrawn, err = store.WithdrawCost(ctx, actor(), benefits.CostWithdrawal{
			Person: x.person, Enrollment: enrollment.ID, Assignment: assignment,
			Month: month, Cost: corrected.ID, Expected: corrected.Revision,
		}, syntheticWithdrawalAccess(corrected))
		return err
	}))
	list = manager.clerk.call("GET", current, nil, "", 200)["records"].([]any)
	if len(list) != 1 {
		t.Fatal("撤回后应保留无金额的当前修订", list)
	}
	for _, view := range []planBody{list[0].(planBody), manager.clerk.call("GET", originalPath(withdrawn, month), nil, "", 200)} {
		if view["id"] != first.ID || view["revision"] != withdrawn.Revision || view["previous"] != corrected.Revision || view["status"] != "withdrawn" {
			t.Fatal("撤回须沿同一费用保留确切前版", view)
		}
		for _, field := range []string{"personalCents", "currency", "employerCents", "recordedAt"} {
			if _, exposed := view[field]; exposed {
				t.Fatalf("撤回原件不应返回 %s: %v", field, view)
			}
		}
	}
	assertAmount(manager.clerk.call("GET", originalPath(first, month), nil, "", 200), first.Revision, 12000)
	assertAmount(manager.clerk.call("GET", originalPath(corrected, month), nil, "", 200), corrected.Revision, 14000)
	checkEntry(true)
	manager.revoke(grant)
	checkEntry(false)
	manager.clerk.call("GET", current, nil, "", 403)
	manager.clerk.call("GET", originalPath(first, month), nil, "", 403)
	manager.clerk.call("GET", originalPath(withdrawn, month), nil, "", 403)
	if f.scalar("SELECT count(*) FROM benefits.cost_revision") != 4 {
		t.Fatal("读和撤权不产生福利原修订")
	}
}

func assertBenefitFailure(t *testing.T, err error, code string) {
	t.Helper()
	var fault *foundation.Fault
	if !errors.As(err, &fault) || fault.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}
