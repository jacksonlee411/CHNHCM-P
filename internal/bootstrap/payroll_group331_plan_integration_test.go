//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Capture only real read statements. Do not replay any payroll command,
// locking statement, prepared inputs from another instance or parameter log.
type taskReads331 struct {
	trace326
	lock    sync.Mutex
	queries map[string]pgx.TraceQueryStartData
}

func (tr *taskReads331) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.read(q)
	return tr.trace326.TraceQueryStart(ctx, c, q)
}
func (tr *taskReads331) TraceBatchQuery(ctx context.Context, c *pgx.Conn, q pgx.TraceBatchQueryData) {
	tr.read(pgx.TraceQueryStartData{SQL: q.SQL, Args: q.Args})
	tr.trace326.TraceBatchQuery(ctx, c, q)
}
func (tr *taskReads331) read(q pgx.TraceQueryStartData) {
	kind := ""
	switch {
	case strings.Contains(q.SQL, "x.waiting,x.processing,x.incomplete,x.calculated"):
		kind = "head"
	case strings.Contains(q.SQL, "coalesce(selected_proposal::text"):
		kind = "claimed"
	case strings.Contains(q.SQL, "revision::text,payroll.membership_original_value") && strings.Contains(q.SQL, "FROM parts WHERE NOT isempty"):
		kind = "inputs"
	case strings.Contains(q.SQL, "FROM payroll.definition_period") && strings.Contains(q.SQL, "id=ANY($3::uuid[])"):
		kind = "definitions"
	case strings.Contains(q.SQL, "FROM tax.ledger l JOIN tax.withholding_scope w") && strings.Contains(q.SQL, "l.person_id=requested.person_id"):
		kind = "ledgers"
	case strings.Contains(q.SQL, "FROM payroll.group_task_item i") && strings.Contains(q.SQL, "FROM payroll.group_adoption d") && strings.Contains(q.SQL, "FROM payroll.group_attempt a"):
		kind = "outcomes"
	case strings.Contains(q.SQL, "q.id=ANY($3::uuid[]) AND q.previous_result IS NULL"):
		kind = "pagePlans"
	case strings.Contains(q.SQL, "FROM tax.regular_assessment a JOIN tax.assessment b") && strings.Contains(q.SQL, "a.revision=ANY($2::uuid[])"):
		kind = "pageAssessments"
	case strings.Contains(q.SQL, "FROM payroll.income_proposal p WHERE") && strings.Contains(q.SQL, "person_id=ANY($3::uuid[])"):
		kind = "choices"
	}
	if kind == "" {
		return
	}
	tr.lock.Lock()
	defer tr.lock.Unlock()
	q.Args = slices.Clone(q.Args)
	tr.queries[kind] = q
}
func (v *batch331) traceReads() func() {
	x := v.primary
	t, ctx := x.t, x.f.ctx
	tr := &taskReads331{queries: map[string]pgx.TraceQueryStartData{}}
	s := x.f.runtime.Payroll.(*paydb.Store)
	prev := s.Pool
	cfg := prev.Config()
	cfg.ConnConfig.Tracer = tr
	countExchanges327(cfg.ConnConfig, &tr.wire)
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(t, e)
	s.Pool = pool
	closed := false
	t.Cleanup(func() {
		if !closed {
			s.Pool = prev
			pool.Close()
		}
	})
	return func() {
		s.Pool = prev
		pool.Close()
		closed = true
		tr.reconcile(t, false)
		tr.lock.Lock()
		defer tr.lock.Unlock()
		tx, e := prev.Begin(ctx)
		must(t, e)
		defer tx.Rollback(ctx)
		people := len(v.staff)
		width := func(key string, pos int) int {
			args := tr.queries[key].Args
			if len(args) <= pos {
				t.Fatal("未捕获实际读取", key)
			}
			ids, ok := args[pos].([]string)
			if !ok || len(ids) == 0 {
				t.Fatal("实际读取缺目标", key)
			}
			return len(ids)
		}
		segment := width("ledgers", 1)
		posts := width("inputs", 1)
		choices := min(20, people)
		ledgerTables := []string{"ledger", "withholding_scope", "opening", "source_record"}
		type check struct {
			key         string
			args, count int
			tables      []string
		}
		checks := []check{
			{"head", 2, people, []string{"group_task", "group_task_item"}},
			{"claimed", 4, people, []string{"group_task_item"}},
			{"inputs", 4, posts, []string{"membership_revision"}},
			{"definitions", 3, width("definitions", 2), []string{"pay_definition"}},
			{"ledgers", 3, segment, ledgerTables},
			{"pagePlans", 3, choices + min(choices, len(v.extra)), []string{"income_proposal", "income_trial", "trial", "income_member"}},
			{"pageAssessments", 2, choices, []string{"regular_assessment", "assessment"}},
			{"outcomes", 4, choices, []string{"group_task_item", "group_adoption", "group_attempt"}},
			{"choices", 3, choices, []string{"income_proposal", "group_attempt"}},
		}
		// Also replay subsets of the same real inputs, using the budget for
		// the actual number requested, including a one-person correction.
		for _, n := range []int{1, 5} {
			if segment > n {
				checks = append(checks, check{"ledgers", 3, n, ledgerTables})
			}
		}
		for _, c := range checks {
			q, found := tr.queries[c.key]
			if !found || len(q.Args) != c.args || q.Args[0] != x.f.instance {
				t.Fatal("未捕获本次正式查询", c.key)
			}
			var restore bool
			if c.key == "ledgers" {
				q.Args = slices.Clone(q.Args)
				q.Args[1] = q.Args[1].([]string)[:c.count]
			}
			if c.key == "ledgers" || c.key == "pagePlans" {
				must(t, tx.QueryRow(ctx, "SELECT current_setting('enable_seqscan')::boolean").Scan(&restore))
				_, e = tx.Exec(ctx, "SET LOCAL enable_seqscan=off")
				must(t, e)
			}
			args := make([]string, c.args)
			for i := range args {
				args[i] = fmt.Sprintf("$%d", i+1)
			}
			scope := c.key
			if c.key == "ledgers" && c.count != segment {
				scope = fmt.Sprintf("ledgers%d", c.count)
			}
			name := "task331_" + scope
			_, e = tx.Exec(ctx, "PREPARE "+name+" AS "+q.SQL)
			must(t, e)
			for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
				_, e = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
				must(t, e)
				for _, table := range c.tables {
					rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE "+name+"("+strings.Join(args, ",")+")", append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)...)
					must(t, e)
					visits, tuples, loops := measurePlan326(t, rows, table, nil)
					limit := 32 * (c.count + 1)
					t.Logf("331 plan n=%d segment=%d scope=%s table=%s mode=%s visits=%.2f rows=%.2f loops=%d limit=%d", people, segment, scope, table, mode, visits, tuples, loops, limit)
					if visits > float64(limit) {
						t.Errorf("工作量超限 %s.%s %.2f > %d", scope, table, visits, limit)
					}
					if c.key != "claimed" && c.key != "choices" && visits <= 0 {
						t.Errorf("未读预期表 %s.%s", c.key, table)
					}
				}
			}
			_, e = tx.Exec(ctx, "DEALLOCATE "+name)
			must(t, e)
			if restore {
				_, e = tx.Exec(ctx, "SET LOCAL enable_seqscan=on")
				must(t, e)
			}
		}
	}
}
