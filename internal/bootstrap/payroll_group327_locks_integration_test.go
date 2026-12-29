//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// Sample only our disposable database. A transaction can have thousands
// of locks. Group by backend before looking for blockers.
type held327 struct {
	pid                           int
	started                       time.Time
	age                           time.Duration
	first, last, waiting, blocked time.Time
	byType                        map[string]int
	edges                         map[int]bool
	held, waits                   int
}

func (s *sources331) lockProfile327(t *testing.T, interval time.Duration) func() {
	db := s.primary.f
	var shared, lockTable, bytes, deadlocks int64
	const info = `SELECT sum(allocated_size)::bigint, coalesce(sum(allocated_size) FILTER(WHERE name ILIKE '%lock%'),0)::bigint,
 pg_database_size(current_database()), (SELECT deadlocks FROM pg_stat_database WHERE datname=current_database()) FROM pg_shmem_allocations`
	must(t, db.admin.QueryRow(db.ctx, info).Scan(&shared, &lockTable, &bytes, &deadlocks))
	const q = `WITH locks AS MATERIALIZED (
 SELECT pid,locktype,count(*) FILTER(WHERE granted) held,count(*) FILTER(WHERE NOT granted) waits
 FROM pg_locks GROUP BY pid,locktype
 ) SELECT pid,xact_start,(extract(epoch FROM clock_timestamp()-xact_start)*1000000)::bigint,locktype,held,waits,
 CASE WHEN waits>0 THEN pg_blocking_pids(pid) END
 FROM locks JOIN pg_stat_activity USING(pid)
 WHERE datname=current_database() AND usename='chnhcm_api' AND xact_start IS NOT NULL`
	done, stop := make(chan struct{}), make(chan struct{})
	seen := map[string]*held327{}
	peaks := map[string]int{}
	var samples, peak, waiting, api, goPeak int
	var failed error
	scan := func() error {
		rows, e := db.admin.Query(db.ctx, q)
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
			var us int64
			var kind string
			var blockers []int32
			if e := rows.Scan(&pid, &start, &us, &kind, &count, &waits, &blockers); e != nil {
				return e
			}
			key := fmt.Sprintf("%d/%d", pid, start.UnixMicro())
			v := seen[key]
			if v == nil {
				v = &held327{pid: pid, started: start, byType: map[string]int{}, edges: map[int]bool{}}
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
		t.Logf("locks327 n=%d samples=%d peak=%d kinds=%v waiting=%d deadlocks=%d api_tx=%d goroutines=%d shared_bytes=%d lock_named_bytes=%d db_bytes=%d after_bytes=%d remaining=%d", len(s.staff), samples, peak, peaks, waiting, cycles-deadlocks, api, goPeak, shared, lockTable, bytes, after, remaining)
		for _, v := range seen {
			t.Logf("tx327 pid=%d start=%s observed_age=%s peak=%d kinds=%v hold_lower=%s blocked_span=%s wait_samples=%d blockers=%v", v.pid, v.started.Format(time.RFC3339Nano), v.age, v.held, v.byType, v.last.Sub(v.first), v.blocked.Sub(v.waiting), v.waits, v.edges)
		}
		if cycles != deadlocks || remaining != 0 || peaks["advisory"] == 0 || samples < 2 {
			t.Error("死锁、遗留锁或未观测到封存持锁")
		}
	}
}
