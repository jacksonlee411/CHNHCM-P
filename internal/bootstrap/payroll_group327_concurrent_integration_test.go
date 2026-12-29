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
		if n == 6 && i == 0 {
			commands[i], expected[i] = s.correctInFlight327(t, in, commands[i], expected[i])
		}
	}
	if n == 6 {
		a.interrupt327(t, commands[0], keys[0])
	}
	replay, compete := db.login("statutory331", a.loginPassword), db.login("statutory331", a.loginPassword)
	gate, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer gate.Rollback(db.ctx)
	var lockKeys []string
	for _, s := range groups {
		k := "payroll/group-run/" + db.instance + "/" + s.primary.sample.entity + "/" + s.primary.group["id"].(string) + "/" + s.period
		must(t, dbtx.Lock(dbtx.With(db.ctx, gate), k))
		lockKeys = append(lockKeys, k)
	}
	lockKeys = append(lockKeys, "payroll/group-seal/"+db.instance+"/"+a.actor.subject+"/"+keys[0])
	sent, completed, verified, failed, conflicts := 0, 0, 0, 0, 0
	defer func() {
		t.Logf("two327 planned=4 sent=%d completed=%d verified=%d conflicts=%d failed=%d unchecked=%d unsent=%d", sent, completed, verified, conflicts, failed, sent-verified-failed, 4-sent)
	}()
	stop := sync.OnceFunc(a.lockProfile327(t, 25*time.Millisecond, lockKeys...))
	defer stop()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	waitBefore := a.pool.Stat().EmptyAcquireWaitTime()
	cpu, start := cpu326(), time.Now()
	first := sendSeal327(a.actor, commands[0], keys[0])
	second := sendSeal327(b.actor, commands[1], keys[1])
	sent += 2
	waitSeal327(t, db, gate, 2)
	same := sendSeal327(replay, commands[0], keys[0])
	different := sendSeal327(compete, commands[0], f.NewID())
	sent += 2
	waitSeal327(t, db, gate, 4)
	blocked := time.Since(start)
	must(t, gate.Commit(db.ctx))
	l, r, sameID, newID := <-first, <-second, <-same, <-different
	elapsed, used := time.Since(start), cpu326()-cpu
	runtime.ReadMemStats(&after)
	stop()
	stat := a.pool.Stat()
	t.Logf("two327 n=%d gate=%s elapsed=%s cpu_us=%d allocated=%d heap=%d pool=%d pool_wait=%s", n, blocked, elapsed, used, after.TotalAlloc-before.TotalAlloc, after.HeapAlloc, stat.TotalConns(), stat.EmptyAcquireWaitTime()-waitBefore)
	for i, v := range []sealResponse327{l, r, sameID, newID} {
		t.Logf("two327 arm=%d status=%d code=%v elapsed=%s", i, v.status, v.body["code"], v.duration)
		completed++
		if v.err != nil || i < 3 && v.status != 200 || i == 3 && v.status != 409 {
			failed++
		} else if v.status == 409 {
			conflicts++
		}
	}
	if failed > 0 || !maps.Equal(l.body, sameID.body) {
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
	verified = completed
	t.Logf("two327 sealed=%d", 2*n)
}
