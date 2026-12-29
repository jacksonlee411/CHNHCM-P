//go:build integration && accesscapacity

package bootstrap_test

import (
	"errors"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Sample only our disposable database. A transaction can have thousands
// of locks. Group by backend before looking for blockers.
type held327 struct {
	pid                           int
	started                       time.Time
	age, longest                  time.Duration
	waitDetails                   map[string]time.Duration
	first, last, waiting, blocked time.Time
	byType                        map[string]int
	edges                         map[int]bool
	held, waits                   int
}

func lockMemory327(t *testing.T, db *fixture) (bytes, deadlocks int64) {
	var shared, lockTable, unnamed, free int64
	const info = `SELECT sum(allocated_size)::bigint, coalesce(sum(allocated_size) FILTER(WHERE name IN ('Fast-Path Lock Array','Fast Path Strong Relation Lock Data','LOCK hash','PROCLOCK hash')),0)::bigint,
 coalesce(sum(allocated_size) FILTER(WHERE name='<anonymous>'),0)::bigint,coalesce(sum(allocated_size) FILTER(WHERE name IS NULL),0)::bigint,
 pg_database_size(current_database()), (SELECT deadlocks FROM pg_stat_database WHERE datname=current_database()) FROM pg_shmem_allocations`
	must(t, db.admin.QueryRow(db.ctx, info).Scan(&shared, &lockTable, &unnamed, &free, &bytes, &deadlocks))
	t.Logf("memory327 shared_bytes=%d lock_named_bytes=%d unnamed=%d free=%d", shared, lockTable, unnamed, free)
	return
}

func (s *sources331) lockProfile327(t *testing.T, interval time.Duration, keys ...string) func() {
	db := s.primary.f
	bytes, deadlocks := lockMemory327(t, db)
	keys = append([]string{"tax/source/" + db.instance + "/" + s.primary.sample.entity}, keys...)
	const q = `WITH locks AS MATERIALIZED (
 SELECT pid,locktype,count(*) FILTER(WHERE granted) held,count(*) FILTER(WHERE NOT granted) waits,
 coalesce(max((extract(epoch FROM clock_timestamp()-waitstart)*1000000)::bigint) FILTER(WHERE NOT granted),0) longest,
 max((classid::bigint<<32 | objid::bigint)) FILTER(WHERE NOT granted AND locktype='advisory' AND objsubid=1) wait_key
 FROM pg_locks GROUP BY pid,locktype
 ) SELECT pid,xact_start,(extract(epoch FROM clock_timestamp()-xact_start)*1000000)::bigint,locktype,held,waits,longest,
 coalesce((SELECT i FROM unnest($1::text[]) WITH ORDINALITY k(name,i) WHERE hashtextextended(name,0)=wait_key LIMIT 1),0),
 CASE WHEN waits>0 THEN pg_blocking_pids(pid) END
 FROM locks JOIN pg_stat_activity USING(pid)
 WHERE datname=current_database() AND usename='chnhcm_api' AND xact_start IS NOT NULL`
	done, stop := make(chan struct{}), make(chan struct{})
	seen := map[string]*held327{}
	peaks := map[string]int{}
	var samples, peak, waiting, api, goPeak int
	var failed error
	scan := func() error {
		rows, e := db.admin.Query(db.ctx, q, keys)
		if e != nil {
			return e
		}
		defer rows.Close()
		now := time.Now()
		active := map[*held327]int{}
		kinds := map[string]int{}
		var total, w int
		for rows.Next() {
			var pid, count, waits int
			var start time.Time
			var us, longest int64
			var waitingFor int
			var kind string
			var blockers []int32
			if e := rows.Scan(&pid, &start, &us, &kind, &count, &waits, &longest, &waitingFor, &blockers); e != nil {
				return e
			}
			key := fmt.Sprintf("%d/%d", pid, start.UnixMicro())
			v := seen[key]
			if v == nil {
				v = &held327{pid: pid, started: start, byType: map[string]int{}, edges: map[int]bool{}, waitDetails: map[string]time.Duration{}}
				seen[key] = v
			}
			v.age = max(v.age, time.Duration(us)*time.Microsecond)
			v.byType[kind] = max(v.byType[kind], count)
			if kind == "advisory" && count > 0 {
				if v.first.IsZero() {
					v.first = now
				}
				v.last = now
			}
			if waits > 0 {
				if v.waiting.IsZero() {
					v.waiting = now
				}
				v.blocked = now
				v.waits++
				cause := []string{"other", "tax_source", "group_a", "group_b", "same_request"}[waitingFor]
				detail := fmt.Sprintf("%s/%s/%v", kind, cause, blockers)
				v.waitDetails[detail] = max(v.waitDetails[detail], time.Duration(longest)*time.Microsecond)
				v.longest = max(v.longest, time.Duration(longest)*time.Microsecond)
				for _, b := range blockers {
					v.edges[int(b)] = true
				}
			}
			active[v] += count
			kinds[kind] += count
			total += count
			w += waits
		}
		if e := rows.Err(); e != nil {
			return e
		}
		for k, n := range kinds {
			peaks[k] = max(peaks[k], n)
		}
		for v, n := range active {
			v.held = max(v.held, n)
		}
		peak, waiting, api, goPeak = max(peak, total), max(waiting, w), max(api, len(active)), max(goPeak, runtime.NumGoroutine())
		samples++
		return nil
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if failed = scan(); failed != nil {
					return
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		if failed != nil {
			t.Error(failed)
		}
		var after, cycles int64
		must(t, db.admin.QueryRow(db.ctx, `SELECT pg_database_size(current_database()),deadlocks FROM pg_stat_database WHERE datname=current_database()`).Scan(&after, &cycles))
		remaining := db.scalar(`SELECT count(*) FROM pg_locks l JOIN pg_stat_activity a USING(pid) WHERE a.datname=current_database() AND a.usename='chnhcm_api' AND (l.locktype='advisory' OR NOT l.granted)`)
		t.Logf("locks327 n=%d samples=%d peak=%d kinds=%v waiting=%d deadlocks=%d api_tx=%d goroutines=%d db_bytes=%d after_bytes=%d remaining=%d", len(s.staff), samples, peak, peaks, waiting, cycles-deadlocks, api, goPeak, bytes, after, remaining)
		for _, v := range seen {
			t.Logf("tx327 pid=%d start=%s observed_age=%s peak=%d kinds=%v hold_lower=%s blocked_span=%s wait_samples=%d blockers=%v longest=%s wait_lower=%v", v.pid, v.started.Format(time.RFC3339Nano), v.age, v.held, v.byType, v.last.Sub(v.first), v.blocked.Sub(v.waiting), v.waits, v.edges, v.longest, v.waitDetails)
		}
		if cycles != deadlocks || remaining != 0 || peaks["advisory"] == 0 || samples < 2 {
			t.Error("死锁、遗留锁或未观测到封存持锁")
		}
	}
}

// Resource probe only. This fresh cluster contains no payroll and has
// no other test clients. Measure distinct transaction locks in blocks;
// never interpret the result as a personnel or group capacity.
func TestGroupLockCapacity327(t *testing.T) {
	db := fresh(t)
	if db.container == nil || db.scalar("SELECT current_setting('max_locks_per_transaction')::int") != 384 || db.scalar("SELECT current_setting('max_connections')::int") != 100 {
		t.Fatal("需要专用的隔离容量库")
	}
	lockMemory327(t, db)
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	passed := 0
	for end := 1000; end <= 56000; end += 1000 {
		_, e = tx.Exec(db.ctx, "SELECT pg_advisory_xact_lock(327,i) FROM generate_series($1::int,$2::int) i", passed+1, end)
		if e != nil {
			var pg *pgconn.PgError
			if !errors.As(e, &pg) || pg.Code != "53200" {
				t.Fatal(e)
			}
			t.Logf("capacity327 reached=%d incomplete=%d sqlstate=%s detail=%s", passed, end, pg.Code, pg.Message)
			break
		}
		passed = end
	}
	must(t, tx.Rollback(db.ctx))
	if db.scalar("SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND classid=327 AND objsubid=2") != 0 {
		t.Fatal("资源探查后仍有锁未释放")
	}
	t.Logf("capacity327 checked=%d remaining=0", passed)
	if passed < 23000 {
		t.Fatal("无法复现原单组咨询锁用量")
	}
}
