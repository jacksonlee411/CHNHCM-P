//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type candidateSet327 struct{}
type candidateTrace327 struct {
	trace326
	lists, rows, rounds atomic.Int64
	statement           atomic.Pointer[pgx.TraceQueryStartData]
}

func (tr *candidateTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "SELECT payroll.candidate_original_result(c.instance_id,c.id),CASE") {
		tr.lists.Add(1)
		tr.statement.Store(&pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)})
		ctx = context.WithValue(ctx, candidateSet327{}, true)
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}
func (tr *candidateTrace327) TraceQueryEnd(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryEndData) {
	if ctx.Value(candidateSet327{}) == true {
		tr.rows.Add(q.CommandTag.RowsAffected())
	}
	tr.trace326.TraceQueryEnd(ctx, c, q)
}

type candidateRead327 struct {
	owner      cancelledPayroll327
	clerk      *browser
	url, stage string
	visible    int
	expected   planBody
}

func (r candidateRead327) read(passive, wait bool) {
	x := r.owner.x
	t := x.t
	t.Helper()
	before := sessionTimes326(r.clerk)
	path := r.url
	if passive {
		path += "&passive=true"
	}
	read := func() hiddenResult327 { return r.clerk.hiddenCall327("GET", path, nil, "") }
	var got hiddenResult327
	if wait {
		got = payrollWait327(t, x.f, read)
	} else {
		got = read()
	}
	must(t, got.err)
	active := before != sessionTimes326(r.clerk)
	t.Log("工资原件", r.stage, "被动", passive, "遇锁", wait, got.status, got.elapsed, "活动", active)
	if got.status != 200 || got.elapsed >= 10*time.Second || active == passive || !reflect.DeepEqual(got.body, r.expected) {
		t.Fatal("原工资、办理能力、权限、时限或会话错误", got.status, got.body["code"])
	}
}

type candidateCost327 struct {
	volume [3]int64
	skips  int64
}

// Instrument a private pool for the complete HTTP request. Keep the original
// wiring (including the batch and individual assignment ports) for both paths.
func (r candidateRead327) cost(table string, n int) [2]candidateCost327 {
	x := r.owner.x
	h, t := x.f, x.t
	t.Helper()
	store := h.runtime.Payroll.(*paydb.Store)
	if _, ok := store.Assignments.(st.IndividualPayReader); !ok {
		t.Fatal("缺按人取任职能力")
	}
	orig := store.Pool
	cfg := orig.Config()
	tr := &candidateTrace327{}
	cfg.ConnConfig.Tracer = tr
	cfg.MaxConns = 1
	countExchanges327(cfg.ConnConfig, &tr.rounds)
	pool, e := pgxpool.NewWithConfig(h.ctx, cfg)
	must(t, e)
	store.Pool = pool
	defer func() { store.Pool = orig; pool.Close() }()
	current := func() candidateCost327 {
		return candidateCost327{[3]int64{tr.calls.Load(), tr.sql.Load(), tr.rounds.Load()}, tr.drop.Load()}
	}
	measure := func(passive, cold bool) candidateCost327 {
		t.Helper()
		before := current()
		lists, rows := tr.lists.Load(), tr.rows.Load()
		r.read(passive, false)
		got := current()
		for i := range got.volume {
			got.volume[i] -= before.volume[i]
		}
		got.skips -= before.skips
		sets, items := tr.lists.Load()-lists, tr.rows.Load()-rows
		t.Log(r.stage, "旧件", n, "被动", passive, "首读", cold, "驱动、SQL、往返", got.volume, "集合、行、回退", sets, items, got.skips)
		if sets != 1 || items != int64(r.visible+n) {
			t.Fatal("完整工资候选集合读取次数或行数错误", sets, items, r.visible, n)
		}
		return got
	}
	measure(false, true)
	result := [2]candidateCost327{measure(false, false), measure(true, false)}
	q := tr.statement.Load()
	rows, e := pool.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	seen := map[string]float64{}
	planAccess326(t, rows, table, seen)
	if seen[table] < float64(r.visible+n) || seen[table] > float64(r.visible+3) {
		t.Fatal("候选原表扩读", seen)
	}
	t.Log("工资候选表含过滤行", table, seen)
	return result
}

func (s cancelledPayroll327) compare(clerk *browser, view, stage string, old []string, desk planBody) {
	t, h := s.x.t, s.x.f
	t.Helper()
	r := candidateRead327{s, clerk, view, stage, len(desk["candidates"].([]any)), desk}
	before := s.counts()
	actual := r.cost("settlement_candidate", 3)
	var costs [][2]candidateCost327
	for _, n := range []int{0, 1, 3} {
		func() {
			// The live table keeps all three cancelled originals throughout.
			// Only the roster input is varied, never a command or a source record.
			filter := ""
			if n < 3 {
				filter = " WHERE id NOT IN ('" + strings.Join(old[n:], "','") + "')"
			}
			h.exec("ALTER TABLE payroll.settlement_candidate RENAME TO held_candidate327; CREATE VIEW payroll.settlement_candidate AS SELECT * FROM payroll.held_candidate327" + filter + "; GRANT SELECT ON payroll.settlement_candidate TO chnhcm_app")
			defer h.exec("DROP VIEW payroll.settlement_candidate; ALTER TABLE payroll.held_candidate327 RENAME TO settlement_candidate")
			costs = append(costs, r.cost("held_candidate327", n))
			for _, passive := range []bool{false, true} {
				r.read(passive, false)
				r.read(passive, true)
				r.read(passive, false)
			}
		}()
		if s.counts() != before || h.scalar("SELECT count(*) FROM payroll.candidate_cancellation WHERE instance_id=$1 AND id=ANY($2::uuid[])", h.instance, old) != 3 {
			t.Fatal("历史对照改变办理事实")
		}
	}
	for i := range actual {
		base, one, all := costs[0][i], costs[1][i], costs[2][i]
		if actual[i] != all || one.skips != base.skips+1 || all.skips != base.skips+3 {
			t.Fatal("原表、隔离对照或无权件独立回退次数不符", actual[i], base, one, all)
		}
		for j, v := range base.volume {
			d1, d3 := one.volume[j]-v, all.volume[j]-v
			if d1 < 1 || d3 < d1 || d3 > 3*d1 {
				t.Fatal(fmt.Sprintf("第%d种读量超过三倍上限", j), base, one, all)
			}
		}
	}
}
