//go:build integration && accesscapacity

package bootstrap_test

import (
	"cmp"
	"context"
	"maps"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type segmentProfile331 struct {
	trace326
	lock    sync.Mutex
	counts  map[string]int
	timeout bool
}

func (tr *segmentProfile331) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.lock.Lock()
	tr.counts[q.SQL]++
	tr.lock.Unlock()
	return tr.trace326.TraceQueryStart(ctx, c, q)
}
func (tr *segmentProfile331) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err != nil && ctx.Err() == context.DeadlineExceeded {
		tr.lock.Lock()
		tr.timeout = true
		tr.lock.Unlock()
	}
	tr.trace326.TraceQueryEnd(ctx, c, d)
}
func (v *batch331) inspectSegment(t *testing.T, in, task planBody) planBody {
	x := v.primary
	ctx := x.f.ctx
	tr := &segmentProfile331{counts: map[string]int{}}
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.Pool
	cfg := original.Config()
	cfg.ConnConfig.Tracer = tr
	countExchanges327(cfg.ConnConfig, &tr.wire)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	store.Pool = pool
	defer func() { store.Pool = original }()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	cpu, start := cpu326(), time.Now()
	status, next, err := v.actor.response("POST", groupTasks331, v.advance(in, task), f.NewID())
	elapsed := time.Since(start)
	runtime.ReadMemStats(&b)
	if err != nil || status != 200 {
		t.Logf("331 aborted segment=%v elapsed=%s status=%d code=%v err=%v cpu_us=%d allocated=%d sql=%d calls=%d wire=%d saves=%d releases=%d rollback=%d tx_us=%d", task["processing"], elapsed, status, next["code"], err, cpu326()-cpu, b.TotalAlloc-a.TotalAlloc, tr.sql.Load(), tr.calls.Load(), tr.wire.Load(), tr.save.Load(), tr.release.Load(), tr.drop.Load(), tr.txTime.Load()/1000)
		tr.lock.Lock()
		t.Log("数据库操作超过请求时限", tr.timeout)
		tr.lock.Unlock()
		t.Log("失败后办理、试算、拟发、个税评估、采用及办理回执数", x.f.scalar("SELECT count(*) FROM payroll.group_attempt"), x.f.scalar("SELECT count(*) FROM payroll.trial"), x.f.scalar("SELECT count(*) FROM payroll.income_proposal"), x.f.scalar("SELECT count(*) FROM tax.regular_assessment"), x.f.scalar("SELECT count(*) FROM payroll.group_adoption"), x.f.scalar("SELECT count(*) FROM payroll.group_task_receipt WHERE action='advance'"))
		t.Fatal("未成功处理整段")
	}
	tr.reconcile(t, true)
	t.Logf("331 segment=%v calculated=%v issues=%v elapsed=%s cpu_us=%d allocated=%d heap=%d sql=%d calls=%d wire=%d saves=%d releases=%d rollback=%d tx_us=%d pool=%d wait=%s", task["processing"], next["calculated"], next["incomplete"], elapsed, cpu326()-cpu, b.TotalAlloc-a.TotalAlloc, b.HeapAlloc, tr.sql.Load(), tr.calls.Load(), tr.wire.Load(), tr.save.Load(), tr.release.Load(), tr.drop.Load(), tr.txTime.Load()/1000, pool.Stat().TotalConns(), pool.Stat().EmptyAcquireWaitTime())
	tr.lock.Lock()
	order := slices.SortedFunc(maps.Keys(tr.counts), func(a, b string) int { return cmp.Or(cmp.Compare(tr.counts[b], tr.counts[a]), cmp.Compare(a, b)) })
	for _, q := range order[:min(30, len(order))] {
		// Report only the statement family. This disposable database has no
		// production identities and parameters never leave the driver.
		if strings.Contains(q, "'") && strings.Count(q, "'") > 20 {
			continue
		}
		text := strings.Join(strings.Fields(q), " ")
		t.Logf("331 repeated n=%d sql=%.115s", tr.counts[q], text)
	}
	tr.lock.Unlock()
	delta := next["calculated"].(float64) - task["calculated"].(float64)
	if delta < 1 || delta > task["processing"].(float64) || next["incomplete"] != float64(0) || tr.save.Load() != tr.release.Load() {
		t.Fatal("办理数或保存点不符", next)
	}
	return next
}

func TestGroupSegment331(t *testing.T) {
	size := 2
	if raw := os.Getenv("CHNHCM_GROUP_SEGMENT_SAMPLE"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n != 1 && n != 20 && n != 50 {
			t.Fatal("待测段长须为一、二十或五十人")
		}
		size = n
	}
	start := time.Now()
	v := roster331(t, size)
	v.primary.f.runtime.StopDraftCleanupForCapacity()
	t.Log("任职名册就绪", size, time.Since(start))
	s := v.setup()
	for i, x := range v.staff {
		if i > 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		s.opening(x)
		if (i+1)%10 == 0 {
			t.Log("核定、参缴及税费就绪", i+1, time.Since(start))
		}
	}
	v.actor.client.Timeout = 22 * time.Second
	in := v.freeze()
	task := v.step(in, nil, "start")
	if task["processing"] != float64(size) {
		t.Fatalf("领取人数 %v 不等于本次段长 %d", task["processing"], size)
	}
	for i := 0; i < size && task["state"] == "RUNNING"; i++ {
		task = v.inspectSegment(t, in, task)
	}
	if task["state"] != "DONE" || task["calculated"] != float64(size) {
		t.Fatal("分段后未全部完成")
	}
	v.checkAmounts(t, v.actor, in, nil)
}
