//go:build integration

package bootstrap_test

import (
	"context"
	"strings"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observe the same caller and SQL as the original two-month exit check.
// The replay uses its own connection so it cannot affect the wire budget.
type sourceProbe334 struct {
	*departmentTrace327
	first pgx.TraceQueryStartData
}

func (p *sourceProbe334) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if p.first.SQL == "" && strings.Contains(q.SQL, "FROM payroll.regular_candidate ") && strings.Contains(q.SQL, "FROM payroll.group_seal_member ") {
		q.Args = append([]any(nil), q.Args...)
		p.first = q
	}
	return p.departmentTrace327.TraceQueryStart(ctx, c, q)
}

func (p *sourceProbe334) check(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	q := p.first
	if len(q.Args) != 3 {
		t.Fatal("个人原件未随候选核对整组来源")
	}
	ctx := t.Context()
	c, e := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	must(t, e)
	defer c.Close(context.Background())
	tx, e := c.Begin(ctx)
	must(t, e)
	defer tx.Rollback(context.Background())
	run := func(sql string, args ...any) { _, e := tx.Exec(ctx, sql, args...); must(t, e) }
	run("CREATE TEMP TABLE candidates334(LIKE payroll.regular_candidate INCLUDING INDEXES)")
	run("CREATE TEMP TABLE members334(LIKE payroll.group_seal_member INCLUDING INDEXES)")
	sql := strings.NewReplacer("payroll.regular_candidate", "pg_temp.candidates334", "payroll.group_seal_member", "pg_temp.members334").Replace(q.SQL)
	run("PREPARE marker334(uuid,uuid,uuid) AS " + sql)
	instance, candidate, shared := q.Args[0], q.Args[1], q.Args[2]
	other, lone, foreign, missing := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	original := [6]string{f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()}
	for _, n := range []int{100, 500, 1000, 2000} {
		for _, months := range []int{1, 12} {
			k := n * months
			run("TRUNCATE candidates334,members334")
			run(`INSERT INTO candidates334 SELECT $1,gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid() FROM generate_series(1,$2::int)`, instance, k)
			run("INSERT INTO candidates334 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)", instance, candidate, original[0], original[1], original[2], original[3], original[4], original[5])
			for _, key := range []any{instance, other} {
				run(`INSERT INTO members334 SELECT $1,gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid() FROM generate_series(1,$2::int)`, key, k)
			}
			for _, link := range [][2]any{{instance, shared}, {instance, shared}, {instance, lone}, {other, foreign}} {
				run("INSERT INTO members334 SELECT $1,gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),$2", link[0], link[1])
			}
			run("ANALYZE candidates334")
			run("ANALYZE members334")
			limits := map[string]int{"candidates334": 64, "members334": 64}
			if k == 100 {
				// Only these very short relations may fit in four pages. Allow one
				// pass over each, never one scan per existing salary or linked group.
				for tab, count := range map[string]int{"candidates334": 101, "members334": 204} {
					var pages int
					must(t, tx.QueryRow(ctx, "SELECT pg_relation_size($1::text::regclass)/current_setting('block_size')::int", tab).Scan(&pages))
					t.Log("百人单期、表、页数", tab, pages)
					if pages < 1 || pages > 4 {
						t.Fatal("短表已超出单次扫描适用范围")
					}
					limits[tab] = count
				}
			}
			for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
				run("SET LOCAL plan_cache_mode=" + mode)
				for i, id := range []any{shared, lone, foreign, missing} {
					const exec = "EXECUTE marker334($1,$2,$3)"
					args := []any{pgx.QueryExecModeSimpleProtocol, instance, candidate, id}
					var got [6]string
					var linked bool
					must(t, tx.QueryRow(ctx, exec, args...).Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5], &linked))
					if got != original || linked != (i < 2) {
						t.Fatal("原件字段或整组关联不符", mode, n, months, i)
					}
					rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+exec, args...)
					must(t, e)
					t.Log("个人封存来源、人数、期数、计划、样本", n, months, mode, i)
					checkSourcePlan334(t, rows, limits)
				}
			}
		}
	}
	run("DEALLOCATE marker334")
}

type sourceNode334 struct {
	Kind      string  `json:"Node Type"`
	Table     string  `json:"Relation Name"`
	Index     string  `json:"Index Name"`
	Estimated int     `json:"Plan Rows"`
	Loops     int     `json:"Actual Loops"`
	Rows      float64 `json:"Actual Rows"`
	Filter    float64 `json:"Rows Removed by Filter"`
	Recheck   float64 `json:"Rows Removed by Index Recheck"`
	Hits      int     `json:"Local Hit Blocks"`
	Reads     int     `json:"Local Read Blocks"`
	Searches  int     `json:"Index Searches"`
	Plans     []sourceNode334
}

func checkSourcePlan334(t *testing.T, rows pgx.Rows, limits map[string]int) {
	t.Helper()
	type result struct{ Plan sourceNode334 }
	tree, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]result])
	must(t, e)
	if len(tree) != 1 || tree[0].Plan.Rows != 1 {
		t.Fatal("查候选应只返回一件")
	}
	visits, loops, searches := map[string]int{}, map[string]int{}, map[string]int{}
	var scan func(sourceNode334)
	scan = func(node sourceNode334) {
		// Buffer totals are inclusive of children. Log each node separately.
		t.Log("节点、表、估计、返回、过滤、复查、循环、临时命中、读页、索引、探查", node.Kind, node.Table, node.Estimated, node.Rows, node.Filter, node.Recheck, node.Loops, node.Hits, node.Reads, node.Index, node.Searches)
		if node.Table != "" {
			loops[node.Table] += node.Loops
			visits[node.Table] += int(node.Rows+node.Filter+node.Recheck) * node.Loops
		}
		if node.Index != "" {
			tab := strings.SplitN(node.Index, "_", 2)[0]
			if limits[tab] == 0 {
				t.Fatal("未核索引", node.Index)
			}
			searches[tab] += max(node.Loops, node.Searches)
		}
		for _, child := range node.Plans {
			scan(child)
		}
	}
	scan(tree[0].Plan)
	for tab, limit := range limits {
		cost := max(1, visits[tab], searches[tab])
		t.Logf("link334 tab=%s visits=%d loops=%d probes=%d limit=%d", tab, cost, loops[tab], searches[tab], limit)
		if cost > limit || loops[tab] != 1 || searches[tab] > 1 {
			t.Fatal("个人整组来源关联访问超限", tab)
		}
	}
}
