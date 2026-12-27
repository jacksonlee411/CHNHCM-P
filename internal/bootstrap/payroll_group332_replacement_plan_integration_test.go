//go:build integration

package bootstrap_test

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const checkPrevious332 = "SELECT c.person_id::text,c.input_stamp,d.attempt IS NOT DISTINCT FROM c.previous_attempt"

// Review may span a group, but a later claim may check just one person.
// Keep every call and its original transaction for the serial fixtures.
type previousTrace332 struct {
	mu      sync.Mutex
	segment int
	reads   []dependencyQuery332
}

func (r *previousTrace332) take(q pgx.TraceQueryStartData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var stage string
	switch {
	case strings.HasPrefix(q.SQL, "begin"):
		r.segment++
		return
	case strings.HasPrefix(q.SQL, checkPrevious332):
		stage = "replacement"
	case strings.HasPrefix(q.SQL, "SELECT d.person_id::text,t.id::text") && strings.Contains(q.SQL, "status='CANCELLED'"):
		stage = "canceled"
	default:
		return
	}
	q.Args = slices.Clone(q.Args)
	q.Args[len(q.Args)-1] = slices.Clone(q.Args[len(q.Args)-1].([]string))
	r.reads = append(r.reads, dependencyQuery332{r.segment, stage, q})
}

func (r *previousTrace332) verify(t *testing.T, s *sources331, pool *pgxpool.Pool, label string) {
	t.Helper()
	r.mu.Lock()
	reads := slices.Clone(r.reads)
	r.mu.Unlock()
	db := s.primary.f
	ctx := db.ctx
	tx, e := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	must(t, e)
	defer tx.Rollback(ctx)
	exec := func(q string) { _, e := tx.Exec(ctx, q); must(t, e) }
	exec("SET LOCAL enable_seqscan=off")
	bodies := map[string]string{}
	calls := map[string]string{"replacement": "($1,$2,$3,$4)", "canceled": "($1,$2,$3)"}
	tables := map[string][]string{"replacement": {"group_change", "group_adoption"}, "canceled": {"group_adoption", "group_attempt", "income_trial", "trial"}}
	claims := map[int][]string{}
	both := false
	for _, v := range reads {
		args := v.q.Args
		if len(args) != strings.Count(calls[v.stage], "$") || args[0] != db.instance {
			t.Fatal("原办理核对参数不符", v.stage)
		}
		ids := slices.Compact(slices.Sorted(slices.Values(args[len(args)-1].([]string))))
		if len(ids) == 0 || len(ids) > len(s.staff) {
			t.Fatal("原办理核对人数不符", v.stage, len(ids))
		}
		if v.stage == "replacement" {
			claims[v.segment] = ids
			if len(ids) > 20 || ((label == "impact1" || label == "impactProgram") && len(ids) != 1) {
				t.Fatal("领取段人数不符", len(ids))
			}
		} else if wanted, ok := claims[v.segment]; ok {
			if !slices.Equal(wanted, ids) {
				t.Fatal("领用原办理和核取消的人员不同")
			}
			both = true
		}
		if _, ok := bodies[v.stage]; !ok {
			bodies[v.stage] = v.q.SQL
			exec("PREPARE previous332_" + v.stage + " AS " + v.q.SQL)
			defer tx.Exec(ctx, "DEALLOCATE previous332_"+v.stage)
		}
		if bodies[v.stage] != v.q.SQL {
			t.Fatal("原办理查询不一致", v.stage)
		}
	}
	if strings.HasPrefix(label, "impact") && (bodies["canceled"] == "" || (label != "impact0" && !both)) {
		t.Fatal("未捕获清点或领取时的完整原办理核对", label)
	}
	type key struct {
		segment int
		table   string
	}
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		exec("SET LOCAL plan_cache_mode=" + mode)
		totals := map[key]float64{}
		widths := map[key]int{}
		for _, v := range reads {
			var plans []struct {
				Root readNode332 `json:"Plan"`
			}
			args := v.q.Args
			n := len(slices.Compact(slices.Sorted(slices.Values(args[len(args)-1].([]string)))))
			e = tx.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE previous332_"+v.stage+calls[v.stage], append([]any{pgx.QueryExecModeSimpleProtocol}, args...)...).Scan(&plans)
			must(t, e)
			if len(plans) != 1 {
				t.Fatal("原办理执行计划数", len(plans))
			}
			m := map[string]planRead332{}
			plans[0].Root.collect(m)
			for _, table := range tables[v.stage] {
				if _, ok := m[table]; !ok {
					t.Error("未核到原办理表", table)
				}
			}
			for _, table := range slices.Sorted(maps.Keys(m)) {
				x := m[table]
				k := key{v.segment, table}
				totals[k] += x.visits
				widths[k] += n
				limit := 32 * (n + 1)
				t.Logf("%s plan n=%d segment=%d provider=%s table=%s mode=%s visits=%.2f rows=%.2f filtered=%.2f loops=%d searches=%d hit=%d read=%d limit=%d", label, n, v.segment, v.stage, table, mode, x.visits, x.rows, x.removed, x.loops, x.searches, x.hits, x.reads, limit)
				if x.visits > float64(limit) {
					t.Error("原办理单次访问超限", v.stage, table, x.visits, limit)
				}
			}
		}
		for k, visits := range totals {
			limit := 32 * (widths[k] + 1)
			t.Logf("%s plan n=%d segment=%d provider=previous table=%s mode=%s visits=%.2f limit=%d", label, widths[k], k.segment, k.table, mode, visits, limit)
			if visits > float64(limit) {
				t.Error("原办理同段累计访问超限", k, visits, limit)
			}
		}
	}
}
