//go:build integration

package bootstrap_test

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only the M02 catalog is simulated. The candidate assignment, membership,
// usage query, locks and competing transactions run in the real database.
type closingDirectory319 struct {
	serviceDirectory319
	atCoverage chan uint32
	release    chan struct{}
}

func (d closingDirectory319) HRManagementCoverage(ctx context.Context, target org.HRManagementTarget, span f.Period) ([]org.HRManagementSegment, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if d.atCoverage != nil {
		select {
		case d.atCoverage <- tx.Conn().PgConn().PID():
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		select {
		case <-d.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var closed bool
	if err = tx.QueryRow(ctx, "SELECT closed FROM public.hr319_fixture_area WHERE id=$1", target.AreaID).Scan(&closed); err != nil {
		return nil, err
	}
	if closed {
		return nil, f.Fail(409, "DIRECTORY", "该目录已结束")
	}
	return d.serviceDirectory319.HRManagementCoverage(ctx, target, span)
}

func TestHRServiceAssignmentAndDirectoryLockBothOrders(t *testing.T) {
	type M = map[string]any
	x := setupDatedAssignment(t, "2026-12-01", "目录并发合成人员")
	db, b := x.h.f, x.h.b
	st := db.runtime.Hires.(*staffdb.Store)
	st.Clock = func() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, f.Shanghai) }
	origGuard := st.Guard
	st.Guard = func(ctx context.Context, tx pgx.Tx, creds access.Credentials) (access.Guard, error) {
		guard, err := origGuard(ctx, tx, creds)
		return serviceGuard319{guard, func(access.Intent) bool { return true }}, err
	}
	area := newServiceArea319("HQ", "总部")
	dir := closingDirectory319{serviceDirectory319: serviceDirectory319{area}}
	st.HRServiceDirectory = dir
	db.exec("CREATE TABLE public.hr319_fixture_area(id uuid PRIMARY KEY,closed boolean NOT NULL)")
	db.exec("GRANT SELECT ON public.hr319_fixture_area TO " + pgx.Identifier{db.runtime.Pool.Config().ConnConfig.User}.Sanitize())
	db.exec("INSERT INTO public.hr319_fixture_area VALUES($1,false)", area.Area.ID)
	path := "/api/v1/employments/" + x.hire["employment"].(string) + "/hr-service"
	initial := b.call("GET", path, nil, "", 200)
	cmd := M{"operation": "assign", "from": "2027-01-01", "areaId": area.Area.ID, "areaRevision": area.Area.Revision, "areaSource": area.Area.SourceVersion, "objectVersion": initial["objectVersion"], "employmentVersion": initial["employmentVersion"], "termVersion": ""}
	post := func() <-chan int {
		done := make(chan int, 1)
		go func() { code, _, _ := b.response("POST", path, cmd, f.NewID()); done <- code }()
		return done
	}
	// The catalog writer holds its area lock before checking the M04 usage.
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	bound := dbtx.With(db.ctx, tx)
	must(t, dir.LockHRManagementAreas(bound, []string{area.Area.ID}))
	removed := []f.Period{{From: "2027-01-01"}}
	used, e := st.HRManagementUsed(bound, area.Target, removed)
	must(t, e)
	if used {
		t.Fatal("目录使用出现不存在的指派")
	}
	done := post()
	waitForBlockedTransaction(t, db, tx.Conn().PgConn().PID())
	_, e = tx.Exec(db.ctx, "UPDATE public.hr319_fixture_area SET closed=true WHERE id=$1", area.Area.ID)
	must(t, e)
	must(t, tx.Commit(db.ctx))
	if code := <-done; code != 409 || db.scalar("SELECT count(*) FROM staffing.hr_service_revision") != 0 {
		t.Fatalf("目录先停用后仍留有指派：%d", code)
	}
	// Reverse the order. The directory guard must observe the future assignment
	// after it obtains the lock, without requiring a write to the employment.
	db.exec("UPDATE public.hr319_fixture_area SET closed=false WHERE id=$1", area.Area.ID)
	dir.atCoverage, dir.release = make(chan uint32, 1), make(chan struct{})
	st.HRServiceDirectory = dir
	done = post()
	var holder uint32
	select {
	case holder = <-dir.atCoverage:
	case <-time.After(4 * time.Second):
		t.Fatal("指派未进入已锁定的目录覆盖检查")
	}
	retire, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer retire.Rollback(db.ctx)
	check := dbtx.With(db.ctx, retire)
	checked := make(chan error, 1)
	go func() { checked <- dir.LockHRManagementAreas(check, []string{area.Area.ID}) }()
	waitForBlockedTransaction(t, db, holder)
	close(dir.release)
	if code := <-done; code != 200 {
		t.Fatalf("先指派失败：%d", code)
	}
	must(t, <-checked)
	used, e = st.HRManagementUsed(check, area.Target, removed)
	must(t, e)
	if !used || db.scalar("SELECT count(*) FROM staffing.hr_service_revision") != 1 {
		t.Fatal("后检查的目录事务未见已排指派")
	}
	must(t, retire.Rollback(db.ctx))
}
