//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Keep real parameters in memory only. Replay the same statement as the
// application role, on this test's disposable database, after timing.
type groupTrace328 struct {
	trace326
	capture sync.Mutex
	queries map[string]pgx.TraceQueryStartData
}

func (tr *groupTrace328) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.collect(q)
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

func (tr *groupTrace328) TraceBatchQuery(ctx context.Context, c *pgx.Conn, data pgx.TraceBatchQueryData) {
	tr.collect(pgx.TraceQueryStartData{SQL: data.SQL, Args: data.Args})
	tr.trace326.TraceBatchQuery(ctx, c, data)
}
func (tr *groupTrace328) collect(q pgx.TraceQueryStartData) {
	kind := ""
	switch {
	case strings.HasPrefix(q.SQL, "WITH roster_current AS") && len(q.Args) == 3:
		kind = "choice"
	case strings.HasPrefix(q.SQL, "WITH roster_current AS") && len(q.Args) == 5:
		kind = "membership"
	case strings.Contains(q.SQL, "FROM payroll.group_roster_member"):
		kind = "members"
	case strings.Contains(q.SQL, "FROM payroll.group_roster_segment"):
		kind = "segments"
	case strings.Contains(q.SQL, "FROM payroll.group_run g JOIN payroll.group_roster"):
		kind = "versions"
	}
	if kind != "" {
		tr.capture.Lock()
		if tr.queries == nil {
			tr.queries = map[string]pgx.TraceQueryStartData{}
		}
		q.Args = slices.Clone(q.Args)
		tr.queries[kind] = q
		tr.capture.Unlock()
	}
}

func (x *payrollCase) plan328(path string, people, assignments, all int, history bool, choice ...*browser) {
	t, ctx := x.t, x.f.ctx
	t.Helper()
	tr := new(groupTrace328)
	store := x.f.runtime.Payroll.(*paydb.Store)
	prev := store.Pool
	cfg := prev.Config()
	cfg.ConnConfig.Tracer = tr
	countExchanges327(cfg.ConnConfig, &tr.wire)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	store.Pool = pool
	defer func() { store.Pool = prev }()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	start := time.Now()
	brow := x.b
	if len(choice) != 0 {
		brow = choice[0]
	}
	frame := brow.call("GET", path, nil, "", 200)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&b)
	if len(choice) != 0 {
		if len(frame["groups"].([]any)) != 1 {
			t.Fatal("薪资组可见性不符")
		}
	} else if frame["visible"] != float64(people) || frame["assignments"] != float64(assignments) {
		t.Fatal("观测请求与人工名册不符")
	}
	tr.reconcile(t, true)
	t.Logf("328 diagnostic n=%d history=%v statements=%d calls=%d wire=%d saves=%d releases=%d rollback=%d tx_us=%d elapsed_us=%d allocated=%d heap=%d pool=%d wait=%v", people, history, tr.sql.Load(), tr.calls.Load(), tr.wire.Load(), tr.save.Load(), tr.release.Load(), tr.drop.Load(), tr.txTime.Load()/1000, elapsed.Microseconds(), b.TotalAlloc-a.TotalAlloc, b.HeapAlloc, pool.Stat().TotalConns(), pool.Stat().EmptyAcquireWaitTime())
	if tr.individualDirectory.Load() != 0 || tr.sql.Load() == 0 || tr.wire.Load() == 0 || tr.save.Load() != tr.release.Load() {
		t.Fatal("逐人查目录、观测缺失或保存点未闭合")
	}
	tx, e := prev.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	type assertion struct {
		key    string
		tables []string
		args   int
	}
	checks := []assertion{{"versions", []string{"group_run", "group_roster"}, 4}}
	if len(choice) != 0 {
		checks = []assertion{{"choice", []string{"membership_revision", "membership_original", "membership_share"}, 3}}
	} else if history {
		checks = append(checks, assertion{"members", []string{"group_roster_member"}, 2}, assertion{"segments", []string{"group_roster_segment"}, 2})
	} else {
		checks = append(checks, assertion{"membership", []string{"membership_revision", "membership_original", "membership_share"}, 5})
	}
	if len(choice) == 0 {
		for i, q := range []*pgx.TraceBatchQueryData{tr.census.Load(), tr.identity.Load(), tr.placement.Load()} {
			if q == nil {
				t.Fatalf("未采集到第 %d 条任职查询", i+1)
			}
			key := fmt.Sprintf("staffing%d", i+1)
			tr.queries[key] = pgx.TraceQueryStartData{SQL: q.SQL, Args: q.Args}
			tables := []string{"assignment"}
			if i == 1 {
				tables = append(tables, "assignment_head")
			}
			checks = append(checks, assertion{key, tables, len(q.Args)})
		}
	}
	for _, check := range checks {
		q, ok := tr.queries[check.key]
		if !ok || len(q.Args) != check.args || q.Args[0] != x.f.instance {
			t.Fatal("未捕获正式语句", check.key)
		}
		args := make([]string, len(q.Args))
		for i := range args {
			args[i] = fmt.Sprintf("$%d", i+1)
		}
		name := "roster328_" + check.key
		_, err = tx.Exec(ctx, "PREPARE "+name+" AS "+q.SQL)
		must(t, err)
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			_, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
			must(t, err)
			for _, table := range check.tables {
				rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE "+name+"("+strings.Join(args, ",")+")", append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)...)
				must(t, e)
				intermediate := map[string]float64{}
				visits, tuples, loops := measurePlan326(t, rows, table, func(name string, n int, perLoop float64) {
					if strings.HasPrefix(name, "cte:") {
						intermediate[name] += float64(n) * max(1.0, perLoop)
					}
				})
				cap := 16 * (all + 1)
				if check.key == "versions" {
					cap = 16 * (1 + x.f.scalar("SELECT count(*) FROM payroll.group_roster"))
				}
				t.Logf("328 plan n=%d scope=%s table=%s mode=%s visits=%.2f rows=%.2f loops=%d limit=%d", people, check.key, table, mode, visits, tuples, loops, cap)
				if check.key == "membership" || check.key == "choice" {
					for name, v := range intermediate {
						if v > float64(cap) {
							t.Errorf("人员名册访问异常，中间结果 %s，访问 %.2f，上限 %d", name, v, cap)
						}
					}
				}
				if visits > float64(cap) || check.key != "versions" && visits+0.01*float64(loops) < float64(people) {
					t.Errorf("人员名册访问异常，表 %s，访问 %.2f，上限 %d", table, visits, cap)
				}
			}
		}
		_, err = tx.Exec(ctx, "DEALLOCATE "+name)
		must(t, err)
	}
}
