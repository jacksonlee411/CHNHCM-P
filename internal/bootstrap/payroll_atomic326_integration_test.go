//go:build integration

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Only called in the disposable joint case. The exception code proves the
// intended insert was reached. Nothing outside that transaction is used
// to simulate a financial event or to clean up a partial result.
func (x *payrollCase) failInserts326(command func() error, tables ...pgx.Identifier) {
	t, db := x.t, x.f
	t.Helper()
	db.exec(`CREATE OR REPLACE FUNCTION public.fail_after_326() RETURNS trigger
 LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION USING ERRCODE='D0326',MESSAGE=TG_TABLE_SCHEMA||'.'||TG_TABLE_NAME; END $$`)
	initial := x.ledger("")
	for _, table := range tables {
		name := table.Sanitize()
		db.exec("CREATE TRIGGER fail_after_326 AFTER INSERT ON " + name + " FOR EACH ROW EXECUTE FUNCTION public.fail_after_326()")
		err := command()
		db.exec("DROP TRIGGER fail_after_326 ON " + name)
		var fault *pgconn.PgError
		if !errors.As(err, &fault) || fault.Code != "D0326" || fault.Message != table[0]+"."+table[1] {
			t.Fatalf("未命中 %s 写后故障: %v", name, err)
		}
		if !reflect.DeepEqual(initial, x.ledger("")) {
			t.Fatalf("%s 写后故障留下业务差异", name)
		}
		t.Logf("24 %s 写后故障，三域及支付、成本、回执、事件与原流水均无变化", name)
	}
	db.exec("DROP FUNCTION public.fail_after_326()")
}

// Stop the first writer at its own receipt. Observe a second real transaction
// queued behind it before releasing the first one. No sleep decides the order.
func (x *payrollCase) order326(m *queryManager, grant string, seal func() (p.Settlement, error), revokeFirst bool) (p.Settlement, error) {
	t, db := x.t, x.f
	t.Helper()
	table := "payroll.settlement_receipt"
	if revokeFirst {
		table = "access.management_receipt"
	}
	db.exec(`CREATE FUNCTION public.receipt326() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(3262401); RETURN NEW; END $$`)
	db.exec("CREATE TRIGGER wait326 AFTER INSERT ON " + table + " FOR EACH ROW EXECUTE FUNCTION public.receipt326()")
	held, err := db.admin.Begin(db.ctx)
	must(t, err)
	defer held.Rollback(db.ctx)
	_, err = held.Exec(db.ctx, "SELECT pg_advisory_xact_lock(3262401)")
	must(t, err)
	revoke := a.ManagementCommand{Operation: "grant.revoke", Instance: m.instance, Request: f.NewID(), Subject: m.account, ID: grant, Revision: 1}
	var result p.Settlement
	var sealErr, errorRevoke error
	var status int
	revokeDone, sealed := make(chan struct{}), make(chan struct{})
	withdraw := func() {
		defer close(revokeDone)
		status, _, errorRevoke = m.root.response("POST", "/api/v1/access/commands", revoke, "")
	}
	record := func() { defer close(sealed); result, sealErr = seal() }
	first, second := record, withdraw
	if revokeFirst {
		first, second = withdraw, record
	}
	wait := func(id uint32, stage string) {
		t.Helper()
		start := time.Now()
		// Let the writer itself return a business or transaction timeout.
		// A separate short polling limit made a slow first insert look like
		// a successful submission without contention.
		for time.Since(start) < 21*time.Second {
			if db.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int=any(pg_blocking_pids(pid))", id) > 0 {
				t.Log("16", stage, revokeFirst, time.Since(start))
				return
			}
			select {
			case <-sealed:
				t.Fatalf("%s 撤权在前=%t，工资先返回 %v", stage, revokeFirst, sealErr)
			case <-revokeDone:
				t.Fatalf("%s 撤权在前=%t，撤权先返回 %d %v", stage, revokeFirst, status, errorRevoke)
			case <-time.After(10 * time.Millisecond):
			}
		}
		t.Fatalf("%s 撤权在前=%t，未观察到阻塞", stage, revokeFirst)
	}
	// Join both writers even on an early failed observation before
	// the test framework starts tearing down its disposable database.
	var startedSecond bool
	defer func() {
		_ = held.Rollback(db.ctx)
		if startedSecond || !revokeFirst {
			<-sealed
		}
		if startedSecond || revokeFirst {
			<-revokeDone
		}
	}()
	go first()
	blocker := held.Conn().PgConn().PID()
	wait(blocker, "首笔回执")
	var pid uint32
	must(t, db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", blocker).Scan(&pid))
	startedSecond = true
	go second()
	wait(pid, "第二笔等待")
	must(t, held.Rollback(db.ctx))
	<-sealed
	<-revokeDone
	must(t, errorRevoke)
	if status != 200 {
		t.Fatal("撤权未成功", status)
	}
	db.exec("DROP TRIGGER wait326 ON " + table)
	db.exec("DROP FUNCTION public.receipt326()")
	t.Logf("16 observed writer order revokeFirst=%t", revokeFirst)
	return result, sealErr
}
