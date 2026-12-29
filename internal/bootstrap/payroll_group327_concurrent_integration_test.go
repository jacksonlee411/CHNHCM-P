//go:build integration && accesscapacity

package bootstrap_test

import (
	"maps"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Two disjoint groups, one employer, payroll clerk, tax registration and
// contribution authority. Each group has one additional appointment.
func concurrentGroups327(t *testing.T, n int) [2]*sources331 {
	v := roster331(t, n)
	x := v.primary
	a, b := x.group, x.group326("G2")
	x.memberCalendar(b, "2025-07", "2025-07-25", "同日发薪", "")
	x.group = b
	v.extend(2 * n)
	x.group = a
	y := v.staff[n]
	y.group = b
	if n != 100 {
		y.award("FIRST", "2025-01-01", "12000", nil)
		side := y.additionalGradedPost("2025-07-01", x.grade)
		side.award("FIRST", "2025-07-01", "8000", nil)
		side.membership(b, "2025-07-01", "兼岗归组", "")
		v.extra = append(v.extra, side)
	}
	x.f.runtime.StopDraftCleanupForCapacity()
	s := v.setup()
	s.addSeal()
	for _, action := range []string{"payroll.read", "payroll.run", "payroll.seal"} {
		s.manager.issue326(s.manager.payrollRole("乙组"+action, action), b)
	}
	for i, member := range v.staff {
		if i%50 == 0 {
			s.login332()
		}
		if i%n != 0 {
			member.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(member)
		s.opening(member)
	}
	s.login332()
	right := *s
	right.batch331 = &batch331{actor: x.f.login("statutory331", s.loginPassword), primary: y, period: v.period,
		staff: v.staff[n:], side: v.extra[1], extra: v.extra[1:], path: roster328 + "?periodId=" + v.period + "&payerId=" + x.sample.entity + "&groupId=" + b["id"].(string)}
	v.staff, v.extra = v.staff[:n], v.extra[:1]
	return [2]*sources331{s, &right}
}

type sealResponse327 struct {
	status   int
	body     planBody
	err      error
	duration time.Duration
}

func sendSeal327(b *browser, cmd planBody, key string) <-chan sealResponse327 {
	out := make(chan sealResponse327, 1)
	b.client.Timeout = 26 * time.Minute
	go func() {
		start := time.Now()
		status, body, err := b.response("POST", groupSeal334, cmd, key)
		out <- sealResponse327{status, body, err, time.Since(start)}
	}()
	return out
}

// Return a backend only when it belongs to an API transaction blocked
// by this fixture's gate. The fault runs have exactly one such transaction.
func waitSeal327(t *testing.T, db *fixture, gate pgx.Tx, count int) int {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		var ids []int32
		must(t, db.admin.QueryRow(db.ctx, `WITH RECURSIVE w(pid) AS (
  VALUES ($1::integer) UNION SELECT a.pid FROM pg_stat_activity a JOIN w ON w.pid=ANY(pg_blocking_pids(a.pid))
  WHERE a.datname=current_database() AND a.usename='chnhcm_api' AND a.xact_start IS NOT NULL
 ) SELECT array_agg(pid) FROM w WHERE pid<>$1`, int(gate.Conn().PgConn().PID())).Scan(&ids))
		if len(ids) == count {
			return int(ids[0])
		}
		if time.Now().After(deadline) {
			t.Fatal("未观测到全部封存申请等待", count, len(ids))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *sources331) interrupt327(t *testing.T, cmd planBody, key string) {
	db := s.primary.f
	// Block the final member insert, after individual entries were posted.
	db.exec(`CREATE FUNCTION payroll.pause327() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN PERFORM pg_advisory_xact_lock(327,334); RETURN NEW; END $$;
 CREATE TRIGGER pause327 BEFORE INSERT ON payroll.group_seal_member FOR EACH STATEMENT EXECUTE FUNCTION payroll.pause327()`)
	for _, fault := range []string{"pg_cancel_backend", "pg_terminate_backend"} {
		gate, e := db.admin.Begin(db.ctx)
		must(t, e)
		defer gate.Rollback(db.ctx)
		_, e = gate.Exec(db.ctx, "SELECT pg_advisory_xact_lock(327,334)")
		must(t, e)
		done := sendSeal327(s.actor, cmd, key)
		pid := waitSeal327(t, db, gate, 1)
		var signaled bool
		must(t, db.admin.QueryRow(db.ctx, "SELECT "+fault+"($1)", pid).Scan(&signaled))
		if !signaled {
			t.Fatal("未中止本次封存")
		}
		r := <-done
		must(t, gate.Commit(db.ctx))
		must(t, r.err)
		t.Logf("interrupted327 %s pid=%d status=%d code=%v elapsed=%s", fault, pid, r.status, r.body["code"], r.duration)
		if r.status != 503 {
			t.Fatal("未报告封存失败", r.status)
		}
		for _, table := range []string{"payroll.group_seal", "payroll.group_seal_member", "payroll.settlement_candidate", "payroll.sealed_result", "payroll.payable", "payroll.settlement_outbox", "tax.promise", "tax.commitment", "tax.settlement_outbox", "contribution.deduction", "contribution.collection", "contribution.settlement_outbox"} {
			if db.scalar("SELECT count(*) FROM "+table) != 0 {
				t.Fatal("中止后有部分入账", table)
			}
		}
		lookup := maps.Clone(cmd)
		lookup["receiptOnly"] = true
		s.actor.call("POST", groupSeal334, lookup, key, 404)
	}
	db.exec("DROP TRIGGER pause327 ON payroll.group_seal_member; DROP FUNCTION payroll.pause327()")
}

func TestGroupConcurrent327(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("CHNHCM_TWO_GROUPS"))
	if !slices.Contains([]int{6, 20, 100}, n) {
		t.Fatal("每组应为 6、20 或 100 人")
	}
	groups := concurrentGroups327(t, n)
	a, b := groups[0], groups[1]
	db := a.primary.f
	if db.scalar("SELECT current_setting('max_locks_per_transaction')::int") != 384 || db.scalar("SELECT current_setting('max_connections')::int") != 100 {
		t.Fatal("锁或连接设置不符")
	}
	var commands [2]planBody
	var expected [2]map[string]string
	keys := [2]string{f.NewID(), f.NewID()}
	for i, s := range groups {
		in := s.freeze()
		s.finish331(in, s.step(in, nil, "start"))
		expected[i] = s.checkAmounts(t, s.actor, in, nil)
		commands[i] = s.reviewSeal(t, in, true)
	}
	if n == 6 {
		a.interrupt327(t, commands[0], keys[0])
	}
	replay, compete := db.login("statutory331", a.loginPassword), db.login("statutory331", a.loginPassword)
	gate, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer gate.Rollback(db.ctx)
	for _, s := range groups {
		must(t, dbtx.Lock(dbtx.With(db.ctx, gate), "payroll/group-run/"+db.instance+"/"+s.primary.sample.entity+"/"+s.primary.group["id"].(string)+"/"+s.period))
	}
	stop := sync.OnceFunc(a.lockProfile327(t, 25*time.Millisecond))
	defer stop()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpu, start := cpu326(), time.Now()
	first := sendSeal327(a.actor, commands[0], keys[0])
	second := sendSeal327(b.actor, commands[1], keys[1])
	waitSeal327(t, db, gate, 2)
	same := sendSeal327(replay, commands[0], keys[0])
	different := sendSeal327(compete, commands[0], f.NewID())
	waitSeal327(t, db, gate, 4)
	blocked := time.Since(start)
	must(t, gate.Commit(db.ctx))
	l, r, sameID, newID := <-first, <-second, <-same, <-different
	elapsed, used := time.Since(start), cpu326()-cpu
	runtime.ReadMemStats(&after)
	stop()
	stat := a.pool.Stat()
	t.Logf("two327 n=%d gate=%s elapsed=%s cpu_us=%d allocated=%d heap=%d pool=%d pool_wait=%s", n, blocked, elapsed, used, after.TotalAlloc-before.TotalAlloc, after.HeapAlloc, stat.TotalConns(), stat.EmptyAcquireWaitTime())
	for i, v := range []sealResponse327{l, r, sameID, newID} {
		t.Logf("two327 arm=%d status=%d code=%v elapsed=%s", i, v.status, v.body["code"], v.duration)
		must(t, v.err)
	}
	if l.status != 200 || r.status != 200 || sameID.status != 200 || newID.status != 409 || !maps.Equal(l.body, sameID.body) {
		t.Fatal("并发办理或原号重送不符")
	}
	for i, result := range []sealResponse327{l, r} {
		s := groups[i]
		id := result.body["sealId"].(string)
		if result.body["revision"] != commands[i]["revision"] || result.body["people"] != float64(n) {
			t.Fatal("原件名单不符")
		}
		s.checkCollections334(t, id)
		for person, attempt := range expected[i] {
			if db.scalar(`SELECT count(*) FROM payroll.group_seal_member m JOIN payroll.sealed_result r
 ON (r.instance_id,r.id,r.person_id)=(m.instance_id,m.result_id,m.person_id)
 JOIN payroll.candidate_original c ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id)
 WHERE m.seal_id=$1 AND m.person_id=$2 AND m.attempt=$3 AND c.gross_cents=2000000 AND c.net_cents=1804650 AND c.tax_amount_cents=40350 AND c.contribution_amount_cents=155000`, id, person, attempt) != 1 {
				t.Fatal("并发入账金额或原件不符")
			}
		}
	}
	if db.scalar("SELECT count(*) FROM payroll.group_seal") != 2 {
		t.Fatal("整组正式件数不符")
	}
	for _, table := range []string{"payroll.group_seal_member", "payroll.sealed_result", "payroll.regular_seal", "payroll.balance_batch", "payroll.settlement_outbox", "tax.promise", "tax.commitment", "tax.settlement_outbox", "contribution.deduction", "contribution.regular_adoption", "contribution.settlement_outbox"} {
		if db.scalar("SELECT count(*) FROM "+table) != 2*n {
			t.Fatal("并发办理重复或部分入账", table)
		}
	}
	t.Logf("two327 planned=4 sent=4 verified=4 success=3 conflict=1 sealed=%d", 2*n)
}
