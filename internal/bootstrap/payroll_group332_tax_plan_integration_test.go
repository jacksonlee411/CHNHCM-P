//go:build integration

package bootstrap_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type dependencyQuery332 struct {
	segment int
	stage   string
	q       pgx.TraceQueryStartData
}

// A replacement reads the claimed people first. Writing their results
// checks only the people actually completed, possibly a shorter list.
// Trace serial requests in the fixture. Never store parameter logs.
type dependencyTrace332 struct {
	social  bool
	mu      sync.Mutex
	stage   string
	segment int
	reads   []dependencyQuery332
}

func (r *dependencyTrace332) take(q pgx.TraceQueryStartData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case strings.HasPrefix(q.SQL, "begin"):
		r.segment++
		r.stage = "review"
	case strings.HasPrefix(q.SQL, checkPrevious332):
		r.stage = "claimed"
	case strings.Contains(q.SQL, "INSERT INTO payroll.group_attempt("):
		r.stage = "completed"
	case !r.social && strings.Contains(q.SQL, "WITH targets AS MATERIALIZED (") && strings.Contains(q.SQL, "FROM tax.promise "),
		r.social && strings.Contains(q.SQL, "WITH contributors AS MATERIALIZED (") && strings.Contains(q.SQL, "FROM contribution.proof "):
		q.Args = slices.Clone(q.Args)
		q.Args[1] = slices.Clone(q.Args[1].([]string))
		r.reads = append(r.reads, dependencyQuery332{r.segment, r.stage, q})
	}
}

// Re-plan the actual year and target vectors. Aggregate both reads in the
// same transaction against the larger width, without using the group size.
func (r *dependencyTrace332) verify(t *testing.T, s *sources331, pool *pgxpool.Pool, label string) {
	t.Helper()
	r.mu.Lock()
	reads := slices.Clone(r.reads)
	r.mu.Unlock()
	if len(reads) == 0 {
		t.Fatal("未取得核对核算依据变动的实际查询")
	}
	db := s.primary.f
	ctx := db.ctx
	tx, e := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	must(t, e)
	defer tx.Rollback(ctx)
	exec := func(q string) { _, e := tx.Exec(ctx, q); must(t, e) }
	exec("SET LOCAL enable_seqscan=off")
	exec("PREPARE check_inputs332 AS " + reads[0].q.SQL)
	defer tx.Exec(ctx, "DEALLOCATE check_inputs332")
	seen := map[string]bool{}
	for _, v := range reads {
		if v.q.SQL != reads[0].q.SQL || len(v.q.Args) != 4 || v.q.Args[0] != db.instance {
			t.Fatal("不是同一实例的核算依据变动查询")
		}
		n := len(v.q.Args[1].([]string))
		if n == 0 || n > len(s.staff) {
			t.Fatal("没有本次清点的人员")
		}
		seen[v.stage] = true
		if (label == "impact1" || label == "impactProgram") && v.stage != "review" && n != 1 {
			t.Fatal("补一人重复取账", v.stage, n)
		}
	}
	if label == "impact1" || label == "impactProgram" {
		if !seen["review"] || !seen["claimed"] || !seen["completed"] {
			t.Fatal("缺清点、领取或办完后的核算依据变动查询", seen)
		}
	}
	// Five people may not occur as a natural tail on an even-sized run.
	// Exercise this additional vector separately from actual segment totals.
	for _, v := range reads {
		if len(v.q.Args[1].([]string)) > 5 {
			v.segment = -1
			v.stage = "sample5"
			v.q.Args = slices.Clone(v.q.Args)
			v.q.Args[1] = v.q.Args[1].([]string)[:5]
			reads = append(reads, v)
			break
		}
	}
	tables := []string{"source_record", "ledger", "ledger_entry", "assessment", "regular_assessment", "promise", "promise_release", "cte.targets", "cte.accounts", "cte.sources", "cte.affected"}
	domain := "tax"
	if r.social {
		domain = "social"
		tables = []string{"enrollment", "agency_account", "proof", "policy", "source_record", "obligation", "cte.contributors", "cte.joined", "cte.accounts", "cte.applicable"}
	}
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		exec("SET LOCAL plan_cache_mode=" + mode)
		type key struct {
			segment int
			table   string
		}
		totals := map[key]float64{}
		widths := map[int]int{}
		for _, v := range reads {
			n := len(v.q.Args[1].([]string))
			widths[v.segment] = max(widths[v.segment], n)
			var plans []struct {
				Root readNode332 `json:"Plan"`
			}
			e := tx.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE check_inputs332($1,$2,$3,$4)", append([]any{pgx.QueryExecModeSimpleProtocol}, v.q.Args...)...).Scan(&plans)
			must(t, e)
			if len(plans) != 1 {
				t.Fatal("核算依据变动执行计划数", len(plans))
			}
			results := map[string]planRead332{}
			plans[0].Root.collect(results)
			for _, table := range tables {
				x, ok := results[table]
				if !ok {
					t.Error("缺核算依据变动执行节点", table)
				}
				if x.visits <= 0 && (table == "ledger" || table == "source_record" || table == "assessment" || table == "regular_assessment" || table == "enrollment" || table == "proof" || table == "policy" || table == "obligation") {
					t.Error("没有读取预期的核算依据", v.stage, table)
				}
			}
			for table, x := range results {
				totals[key{v.segment, table}] += x.visits
				t.Logf("%s %s n=%d segment=%d stage=%s targets=%d table=%s mode=%s visits=%.2f loops=%d searches=%d rows=%.2f estimated=%d removed=%.2f hit=%d read=%d", label, domain, len(s.staff), v.segment, v.stage, n, table, mode, x.visits, x.loops, x.searches, x.rows, x.estimated, x.removed, x.hits, x.reads)
			}

		}
		for k, visits := range totals {
			n := widths[k.segment]
			required := n
			if r.social {
				switch k.table {
				case "source_record":
					required = (len(rates331())*2 + 5) * n
				case "enrollment", "proof", "policy", "cte.joined", "cte.accounts", "cte.applicable":
					required = len(rates331()) * n
				}
			} else if k.table == "source_record" {
				required = 3*n + 2
			}
			limit := 32 * (required + 1)
			t.Logf("%s %s-total n=%d segment=%d targets=%d table=%s mode=%s visits=%.2f limit=%d", label, domain, len(s.staff), k.segment, n, k.table, mode, visits, limit)
			if visits > float64(limit) {
				t.Errorf("%s %s 第 %d 段 %d 人 %s 读取超限 %.2f > %d", label, domain, k.segment, n, k.table, visits, limit)
			}
		}
	}
}

// One EXPLAIN per call, using the actual parameter vector. PG18 reports
// rows and removals as per-loop averages. Include empty probes and bitmap
// child searches. Keep CTE rescans and join discards visible independently.
type readNode332 struct {
	Index      string        `json:"Index Name"`
	Kind       string        `json:"Node Type"`
	Table      string        `json:"Relation Name"`
	CTE        string        `json:"CTE Name"`
	Estimated  int           `json:"Plan Rows"`
	Rows       float64       `json:"Actual Rows"`
	Removed    float64       `json:"Rows Removed by Filter"`
	Rechecked  float64       `json:"Rows Removed by Index Recheck"`
	Rejected   float64       `json:"Rows Removed by Join Filter"`
	Loops      int           `json:"Actual Loops"`
	Searches   int           `json:"Index Searches"`
	Hits       int           `json:"Shared Hit Blocks"`
	Reads      int           `json:"Shared Read Blocks"`
	LocalHits  int           `json:"Local Hit Blocks"`
	LocalReads int           `json:"Local Read Blocks"`
	Children   []readNode332 `json:"Plans"`
}
type planRead332 struct {
	visits, rows, removed                   float64
	estimated, loops, hits, reads, searches int
}

func (node readNode332) collect(out map[string]planRead332) int {
	searches := node.Searches
	for _, c := range node.Children {
		searches += c.collect(out)
	}
	loops := float64(node.Loops)
	if node.Rejected > 0 {
		v := out["join"]
		v.visits += node.Rejected * loops
		out["join"] = v
	}
	key := node.Table
	if node.CTE != "" {
		key = "cte." + node.CTE
	}
	if key == "" {
		if strings.HasPrefix(node.Kind, "Bitmap") {
			return searches
		}
		return 0
	}
	v := out[key]
	rows := node.Rows * loops
	removed := (node.Removed + node.Rechecked) * loops
	v.visits += max(loops, rows+removed, float64(searches))
	v.loops += node.Loops
	v.estimated += node.Estimated * node.Loops
	v.rows += rows
	v.removed += removed
	v.reads += node.Reads + node.LocalReads
	v.hits += node.Hits + node.LocalHits
	v.searches += searches
	out[key] = v
	return 0
}
