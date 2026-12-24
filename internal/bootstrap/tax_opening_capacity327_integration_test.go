//go:build integration && accesscapacity

package bootstrap_test

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Growth and commit boundaries are separate from the ordinary rollback
// tests. No connection argument, shared database or production data.
func TestOpeningScale327(t *testing.T) {
	runIncomeProbe327(t, fresh(t), false, false, "", false, nil, "", inspectOpeningScale327)
}

// Inspect the driver's actual prepared statement after the result has
// been consumed, before the application restores the planner setting.
type openingRestore327 struct {
	pgx.Tx
	inspect func()
}

func (p *openingRestore327) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if sql == "SET LOCAL enable_seqscan=on" && p.inspect != nil {
		p.inspect()
		p.inspect = nil
	}
	return p.Tx.Exec(ctx, sql, args...)
}

func inspectOpeningScale327(h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, origin tax.Source) {
	t := h.t
	config := h.runtime.Pool.Config().ConnConfig.Copy()
	plain, e := pgx.ConnectConfig(h.ctx, config)
	must(t, e)
	defer plain.Close(h.ctx)
	tr := &filingTrace327{}
	wire := new(atomic.Int64)
	countExchanges327(config, wire)
	config.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, config)
	must(t, e)
	defer conn.Close(h.ctx)
	read := func(tx pgx.Tx) {
		v, e := s.LedgerAt(dbtx.With(h.ctx, tx), origin.Ledger, 0)
		must(t, e)
		if v.Opening != origin.Revision || v.Withheld != 26100 {
			t.Fatal("期初版次或所得税额错误")
		}
	}
	n := 0
	for _, size := range []int{0, 12, 84, 500} {
		if n < size {
			must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
				ctx := dbtx.With(h.ctx, tx)
				for ; n < size; n++ {
					v := origin.SourceValue
					v.Person = f.NewID()
					if _, e := s.Maintain(ctx, permit, subject, f.NewID(), "opening", tax.SourceCommand{Action: "create", SourceValue: v}); e != nil {
						return e
					}
				}
				return nil
			}))
		}
		for _, analyzed := range []bool{false, true} {
			if analyzed {
				h.exec("ANALYZE tax.opening,tax.opening_month")
			}
			for repeat := range 11 {
				var start, end runtime.MemStats
				runtime.ReadMemStats(&start)
				cpu := cpu326()
				at := time.Now()
				must(t, pgx.BeginFunc(h.ctx, plain, func(tx pgx.Tx) error { read(tx); return nil }))
				elapsed := time.Since(at)
				used := cpu326() - cpu
				runtime.ReadMemStats(&end)
				t.Logf("opening n=%d analyzed=%t repeat=%d ms=%.3f cpu_us=%d alloc_B=%d heap_B=%d", n, analyzed, repeat, float64(elapsed.Microseconds())/1000, used, end.TotalAlloc-start.TotalAlloc, end.HeapAlloc)
			}
			for _, mode := range []string{"auto", "force_custom_plan", "force_generic_plan"} {
				must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
					ctx := h.ctx
					_, e := tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
					must(t, e)
					setting := func() bool {
						var on bool
						must(t, tx.QueryRow(ctx, "SELECT current_setting('enable_seqscan')::boolean").Scan(&on))
						return on
					}
					initial := setting()
					tr.openings = nil
					calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
					wire.Store(0)
					read(tx)
					t.Log("期初全链、其他人数、已更新统计、模式、调用、SQL、往返", n, analyzed, mode, tr.trace326.calls.Load()-calls, tr.sql.Load()-sql, wire.Load())
					if len(tr.openings) != 1 || initial != setting() {
						t.Fatal("期初读取次数或计划设置异常")
					}
					tr.openings = nil
					probe := &openingRestore327{Tx: tx, inspect: func() {
						if len(tr.openings) != 1 {
							t.Fatal("未见唯一的期初查询")
						}
						seen := taxPrepared327(t, ctx, tx, tr.openings[0])
						t.Log("期初计划", n, analyzed, mode, seen.total)
						if seen.total["opening"] != 3 || seen.total["opening_month"] != 6 || seen.total["source_record"] < 3 || seen.total["source_record"] > 6 {
							t.Error("期初访问超限", n, analyzed, mode, seen.total)
						}
					}}
					read(probe)
					if probe.inspect != nil {
						probe.inspect()
					}
					if initial != setting() {
						t.Fatal("计划检查未恢复")
					}
					// A caller that already disabled sequential scans must not have
					// that preference reset on return from LedgerAt.
					if _, e = tx.Exec(ctx, "SET LOCAL enable_seqscan=off"); e != nil {
						return e
					}
					read(tx)
					if setting() {
						t.Fatal("调用者原设置已改变")
					}
					return nil
				}))
			}
		}
	}
	// Start a fresh transaction each time so that an earlier read cannot
	// hide a missing lock when the caller already uses the index setting.
	keys := []string{
		"tax/source/" + h.instance + "/" + origin.Authority,
		"tax/deductions/" + h.instance + "/" + origin.Person,
		"tax/ledger/" + h.instance + "/" + origin.Ledger,
	}
	checkLocks := func(held bool) {
		for i, key := range keys {
			var available bool
			must(t, plain.QueryRow(h.ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", key).Scan(&available))
			if available == held {
				t.Fatal("期初取证事务锁与预期不符", i, held)
			}
		}
	}
	for _, mode := range []string{"on", "off"} {
		must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
			if _, e := tx.Exec(h.ctx, "SET LOCAL enable_seqscan="+mode); e != nil {
				return e
			}
			read(tx)
			checkLocks(true)
			return nil
		}))
		checkLocks(false)
	}
}
