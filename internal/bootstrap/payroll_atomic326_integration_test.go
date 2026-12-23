//go:build integration

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"errors"
	"reflect"
	"slices"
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

// Called only with the fixture's disposable PostgreSQL. Each writer has its
// own transaction. Observe a chain of two real waits before releasing either.
func (x *payrollCase) contend327(target string, first, second func(), lockKey ...string) {
	t, db := x.t, x.f
	t.Helper()
	if target != "payroll.settlement_receipt" && target != "contribution.command_receipt" && target != "compensation.bonus_receipt" && target != "payment.command_receipt" && target != "payment.local_credit" && target != "tax.command_receipt" && target != "tax.opening" && target != "payment.local_reversal" && target != "staffing.assignment" {
		t.Fatal("unexpected barrier")
	}
	db.exec("CREATE FUNCTION public.hold327() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(3270123); RETURN NEW; END $$")
	defer db.exec("DROP FUNCTION public.hold327()")
	db.exec("CREATE TRIGGER receipt327 AFTER INSERT ON " + target + " FOR EACH ROW EXECUTE FUNCTION public.hold327()")
	defer db.exec("DROP TRIGGER receipt327 ON " + target)
	holder, err := db.admin.Begin(db.ctx)
	must(t, err)
	var a, b chan struct{}
	defer func() {
		_ = holder.Rollback(db.ctx)
		if a != nil {
			<-a
		}
		if b != nil {
			<-b
		}
	}()
	_, err = holder.Exec(db.ctx, "SELECT pg_advisory_xact_lock(3270123)")
	must(t, err)
	start := func(fn func()) chan struct{} {
		done := make(chan struct{})
		go func() { defer close(done); fn() }()
		return done
	}
	observe := func(pid uint32, where string) uint32 {
		t.Helper()
		limit := time.Now().Add(21 * time.Second)
		for time.Now().Before(limit) {
			var next uint32
			err := db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid))", pid).Scan(&next)
			if err == nil {
				return next
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatal(err)
			}
			select {
			case <-a:
				t.Fatal(where, "first transaction already returned")
			case <-b:
				t.Fatal(where, "second transaction already returned")
			case <-time.After(10 * time.Millisecond):
			}
		}
		t.Fatal(where, "no blocking observed")
		return 0
	}
	a = start(first)
	one := observe(holder.Conn().PgConn().PID(), "receipt")
	b = start(second)
	two := observe(one, "contender")
	if target == "staffing.assignment" {
		if len(lockKey) != 1 {
			t.Fatal("缺少任职对应人")
		}
		x.observePersonLock327(one, two, lockKey[0], "ShareLock")
	} else if len(lockKey) > 0 {
		if db.scalar("SELECT count(*) FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted AND classid::bigint=(hashtextextended($2,0)>>32 & 4294967295) AND objid::bigint=(hashtextextended($2,0) & 4294967295)", two, lockKey[0]) != 1 {
			t.Fatal("后手未在预期业务锁排队", one, two, lockKey)
		}
		t.Logf("首笔回执 %s 在事务 %d，后手事务 %d 等待 %s", target, one, two, lockKey[0])
	}
	must(t, holder.Rollback(db.ctx))
	<-a
	<-b
	t.Log("D327 waited", target)
}

// Hold the real person-month tax lock before either request. Both requests run
// through the public handlers with different identities and request IDs.
func (x *payrollCase) order327(clerk *browser, taxPath string, evaluation any, command p.SettlementCommand, posts []string, manager *queryManager, secondGroup planBody) {
	t, h := x.t, x.f
	// Keep an unrelated employee in this period so a full roster read or
	// an unnecessarily broad assignment lock cannot look like a point read.
	y := x.hireAt326(327, "2025-01-01", "")
	y.pay = "/api/v1/compensation/assignments/" + y.id + "/base-pay"
	h.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", h.instance, x.b.subject, y.id)
	root := "/api/v1/assignments/" + y.id
	term := x.b.call("GET", root+"?businessAt=2025-01-01", nil, "", 200)
	if term["state"].(planBody)["grade"] == nil {
		x.b.call("POST", root+"/grade-records", planBody{"businessDate": "2025-01-01", "expectedSourceVersion": term["sourceVersion"], "grade": x.grade, "notice": "无关任职"}, f.NewID(), 200)
	}
	y.award("FIRST", "2025-01-01", "8000", nil)
	tr := &bonusTrace327{}
	x.restartTracing(tr)
	path := "/api/v1/payroll/assignments/" + x.id + "/settlement/prepare"
	begin := tr.begin()
	initialKey := f.NewID()
	initial := x.b.call("POST", path, command, initialKey, 200)
	calls, statements := tr.calls.Load()-begin.calls, tr.sql.Load()-begin.sql+tr.sets.Load()
	t.Logf("%d 岗常规准备 驱动 %d SQL %d 批次 %d 成员待遇 %d 共 %d 行 各岗待遇 %d 考勤 %d 福利 %d 耗时 %v", len(posts), calls, statements, tr.batches.Load(), tr.periods.Load(), tr.rosterRows.Load(), tr.posts.Load(), tr.attendance.Load(), tr.benefits.Load(), time.Since(begin.at))
	maxCalls, maxSQL := int64(655), int64(676)
	if len(posts) == 2 {
		maxCalls, maxSQL = 860, 881
	}
	if calls <= 0 || calls > maxCalls || statements <= 0 || statements > maxSQL || tr.batches.Load() > 7 || tr.attendance.Load() > int64(len(posts)*2) || tr.benefits.Load() > int64(3+len(posts)*2) || tr.posts.Load() > int64(len(posts)) {
		t.Fatal("准备超过本档原有调用、批次或来源读取上限")
	}
	if tr.periods.Load() != 1 || tr.rosterRows.Load() != int64(len(posts)) || tr.whole.Load() != 0 || tr.byRoster.Load() != 0 || tr.reads.Load() != 1 || tr.allowance.Load() != 1 || len(initial["trials"].([]any)) != len(posts) {
		t.Fatal("准备重复读取成员集或涉及无关任职")
	}
	x.checkDelivery327(tr, f.Period{From: "2025-07-01", Until: "2025-08-01"}, true, posts...)
	type outcome struct {
		status int
		body   map[string]any
		err    error
	}
	hold, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer hold.Rollback(h.ctx)
	must(t, dbtx.Lock(dbtx.With(h.ctx, hold), "tax/"+h.instance+"/"+x.sample.person+"/2025-07"))
	blocker := hold.Conn().PgConn().PID()
	posted := func(b *browser, path string, payload any, key string) <-chan outcome {
		done := make(chan outcome, 1)
		go func() { s, v, err := b.response("POST", path, payload, key); done <- outcome{s, v, err} }()
		return done
	}
	observe := func(pid, other uint32, done <-chan outcome) uint32 {
		t.Helper()
		end := time.Now().Add(8 * time.Second)
		for time.Now().Before(end) {
			select {
			case result := <-done:
				t.Fatalf("请求提前完成 %d %v %v", result.status, result.body["code"], result.err)
			default:
			}
			var who uint32
			e := h.admin.QueryRow(h.ctx, "SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND pid<>$2 AND $1::int=ANY(pg_blocking_pids(pid))", pid, other).Scan(&who)
			if e == nil {
				return who
			}
			if !errors.Is(e, pgx.ErrNoRows) {
				t.Fatal(e)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("请求未进入预期锁队列", pid)
		return 0
	}
	terms := func(pid uint32, mode string) {
		t.Helper()
		if h.scalar("SELECT count(*) FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND granted AND classid::bigint=(hashtextextended($2,0)>>32 & 4294967295) AND objid::bigint=(hashtextextended($2,0) & 4294967295)", pid, "base-pay/term/"+h.instance+"/"+y.id) != 0 {
			t.Fatal("持无关任职锁")
		}
		for _, post := range posts {
			var locked bool
			must(t, h.admin.QueryRow(h.ctx, "SELECT EXISTS (SELECT FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND granted AND mode=$2 AND classid::bigint=(hashtextextended($3,0)>>32 & 4294967295) AND objid::bigint=(hashtextextended($3,0) & 4294967295))", pid, mode, "base-pay/term/"+h.instance+"/"+post).Scan(&locked))
			if !locked {
				t.Fatal("待锁期间缺少任职锁", mode, pid, post)
			}
		}
	}

	prepareKey, evaluateKey := f.NewID(), f.NewID()
	prepare := posted(x.b, path, command, prepareKey)
	pid := observe(blocker, 0, prepare)
	terms(pid, "ExclusiveLock")
	evaluate := posted(clerk, taxPath, evaluation, evaluateKey)
	var b outcome
	select {
	case b = <-evaluate:
		must(t, b.err)
	case <-time.After(8 * time.Second):
		t.Fatal("评估未在任职忙时及时返回")
	}
	if b.status != 409 || b.body["code"] != "M10_INCOME_BUSY" || h.scalar("SELECT count(*) FROM tax.command_receipt WHERE request_id=$1", evaluateKey) != 0 ||
		h.scalar("SELECT count(*) FROM tax.assessment WHERE request_id=$1", evaluateKey) != 0 {
		t.Fatal("评估遇忙须零写", b.status, b.body["code"])
	}
	t.Logf("准备 %d 持 %d 个任职排他锁等税，评估 %d %v，未留回执", pid, len(posts), b.status, b.body["code"])
	must(t, hold.Rollback(h.ctx))
	a := <-prepare
	must(t, a.err)
	if a.status != 200 {
		t.Fatal("准备未完成", a.status, a.body["code"])
	}
	// The refused request can succeed with the same key. Hold its tax
	// lock again, and verify that the next preparation waits upstream.
	second, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer second.Rollback(h.ctx)
	must(t, dbtx.Lock(dbtx.With(h.ctx, second), "tax/"+h.instance+"/"+x.sample.person+"/2025-07"))
	evaluate = posted(clerk, taxPath, evaluation, evaluateKey)
	taxPID := observe(second.Conn().PgConn().PID(), 0, evaluate)
	terms(taxPID, "ShareLock")
	next := f.NewID()
	prepare = posted(x.b, path, command, next)
	payPID := observe(taxPID, 0, prepare)
	if h.scalar("SELECT count(*) FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted AND mode='ExclusiveLock' AND classid::bigint=(hashtextextended($2,0)>>32 & 4294967295) AND objid::bigint=(hashtextextended($2,0) & 4294967295)", payPID, "base-pay/term/"+h.instance+"/"+slices.Min(posts)) != 1 {
		t.Fatal("准备未等候任职排他锁")
	}
	must(t, second.Rollback(h.ctx))
	a, b = <-prepare, <-evaluate
	must(t, a.err)
	must(t, b.err)
	t.Logf("评估 %d 持任职共享锁先行，准备 %d 等候，释放后评估 %d %v 准备 %d %v", taxPID, payPID, b.status, b.body["code"], a.status, a.body["code"])
	if a.status != 200 || b.status != 200 || h.scalar("SELECT count(*) FROM tax.command_receipt WHERE request_id=$1", evaluateKey) != 1 ||
		h.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id IN ($1,$2)", prepareKey, next) != 2 {
		t.Fatal("准备或评估未办结")
	}

	if len(posts) == 2 {
		// The other period's writer owns A. A retry must not hold B
		// when it starts waiting for A. The earlier month and its
		// original request, grants and candidate are all real.
		other, e := h.admin.Begin(h.ctx)
		must(t, e)
		defer other.Rollback(h.ctx)
		period := f.NewID()
		must(t, dbtx.Lock(dbtx.With(h.ctx, other), "payroll/settle/"+h.instance+"/"+x.sample.person+"/"+period))
		prefix := "base-pay/term/" + h.instance + "/"
		must(t, dbtx.Lock(dbtx.With(h.ctx, other), prefix+slices.Min(posts)))
		resend := posted(x.b, path, command, initialKey)
		waiter := observe(other.Conn().PgConn().PID(), 0, resend)
		var nextFree bool
		must(t, other.QueryRow(h.ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", prefix+slices.Max(posts)).Scan(&nextFree))
		must(t, other.Rollback(h.ctx))
		retry := <-resend
		must(t, retry.err)
		if !nextFree || retry.status != 200 || retry.body["id"] != initial["id"] {
			t.Fatal("重送倒序取锁或未取原件", nextFree, retry.status)
		}
		changed := command
		changed.Member = f.NewID()
		x.b.call("POST", path, changed, initialKey, 409)
		t.Log("异期锁屏障，重送等待首岗，后岗仍可取，放行查回原件，异载拒绝", waiter, initialKey)
	}

	// Both requests passed admission. Expire only the preparer's seal
	// authority while it waits for the evaluating session's term lock.
	// The final case queues a real trial cancellation ahead of preparation.
	mgr := *manager
	mgr.account = x.b.subject
	groups := []planBody{x.group}
	if secondGroup != nil {
		groups = append(groups, secondGroup)
	}
	role := mgr.payrollRole("工资准备时限授权", "payroll.seal")
	h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.seal'", x.b.subject)
	canceler := h.login("admin", h.password)
	firstPost := slices.Min(posts)
	var trial string
	for _, row := range initial["trials"].([]any) {
		v := row.(planBody)
		if v["assignmentId"] == firstPost {
			trial = v["id"].(string)
		}
	}
	if trial == "" {
		t.Fatal("无原试算")
	}
	for _, sourceChange := range []bool{false, true} {
		fence, e := h.admin.Begin(h.ctx)
		must(t, e)
		defer fence.Rollback(h.ctx)
		must(t, dbtx.Lock(dbtx.With(h.ctx, fence), "tax/"+h.instance+"/"+x.sample.person+"/2025-07"))
		key, assessmentKey := f.NewID(), f.NewID()
		before := h.scalar("SELECT count(*) FROM payroll.settlement_candidate")
		var proxy string
		var deadline time.Time
		if !sourceChange {
			must(t, fence.QueryRow(h.ctx, "SELECT clock_timestamp()+interval '6 seconds'").Scan(&deadline))
			proxy = mgr.groupDuty(role, &deadline, groups...)
		}
		eval := posted(clerk, taxPath, evaluation, assessmentKey)
		parent := observe(fence.Conn().PgConn().PID(), 0, eval)
		terms(parent, "ShareLock")
		predecessor := parent
		var cancel <-chan outcome
		if sourceChange {
			cancel = posted(canceler, payrollAPI+"/trials/"+trial+"/cancel", planBody{}, "")
			predecessor = observe(parent, 0, cancel)
		}
		pending := posted(x.b, path, command, key)
		waiting := observe(predecessor, 0, pending)
		if h.scalar("SELECT count(*) FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted AND mode='ExclusiveLock' AND classid::bigint=(hashtextextended($2,0)>>32 & 4294967295) AND objid::bigint=(hashtextextended($2,0) & 4294967295)", waiting, "base-pay/term/"+h.instance+"/"+firstPost) != 1 {
			t.Fatal("准备未等在指定任职")
		}
		if !sourceChange {
			var observed time.Time
			must(t, fence.QueryRow(h.ctx, "SELECT clock_timestamp()").Scan(&observed))
			if !observed.Before(deadline) {
				t.Fatal("授权在等锁前已到期")
			}
			waitForStoredGrantExpiry(t, h, fence, proxy)
		}
		must(t, fence.Rollback(h.ctx))
		got, computed := <-pending, <-eval
		must(t, got.err)
		must(t, computed.err)
		want := 403
		if sourceChange {
			cancelled := <-cancel
			must(t, cancelled.err)
			want = 409
			if cancelled.status != 200 || h.scalar("SELECT count(*) FROM payroll.trial WHERE id=$1 AND status='CANCELLED'", trial) != 1 {
				t.Fatal("取消未成功", cancelled.status, cancelled.body["code"])
			}
		}
		t.Log("评估先行", parent, "前序", predecessor, "准备等待", waiting, "原试算已取消", sourceChange, "评估", computed.status, "准备", got.status, got.body["code"])
		if got.status != want || computed.status != 200 || h.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", key) != 0 || h.scalar("SELECT count(*) FROM payroll.settlement_candidate") != before {
			t.Fatal("等待后越权、未识别源变或新增记录")
		}
		x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 404)
		if !sourceChange {
			x.b.call("POST", path, command, initialKey, 403)
			mgr.groupDuty(role, nil, groups...)
			x.b.call("POST", path, command, initialKey, 200)
			x.b.call("POST", path, command, key, 200)
			x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 200)
		}
	}
}
