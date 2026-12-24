//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Keep the original result unchanged while other people file. Only the
// M11 operations are real here. The payroll and contribution ports are
// the same controlled inputs as in TestRegularIncomeLedger.
type appliedTarget327 struct {
	result string
	plan   tax.Plan
	proof  []taxdb.ContributionProof
}
type appliedTrace327 struct {
	query pgx.TraceQueryStartData
	calls int
}

func (tr *appliedTrace327) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.calls++
	if strings.Contains(q.SQL, "FROM tax.promise") && strings.Contains(q.SQL, "FROM tax.assignment_use") {
		tr.query = pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)}
	}
	return ctx
}
func (*appliedTrace327) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
func TestAppliedOriginal327(t *testing.T) {
	h := fresh(t)
	var first appliedTarget327
	for n := 1; n <= 12; n++ {
		var target appliedTarget327
		runIncomeSample(t, h, false, false, "", false, &target, "")
		if n == 1 {
			first = target
		}
		if n != 1 && n != 12 {
			continue
		}
		if h.scalar("SELECT count(DISTINCT u.person_id) FROM tax.promise c JOIN tax.assessment u USING(instance_id,revision)") != n {
			t.Fatal("其他人员未产生原件", n)
		}
		first.measure(t, h, n)
	}
}

func (a appliedTarget327) measure(t *testing.T, h *fixture, n int) {
	tr := new(appliedTrace327)
	cfg := h.runtime.Pool.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(h.ctx, cfg)
	must(t, err)
	defer conn.Close(h.ctx)
	tx, err := conn.Begin(h.ctx)
	must(t, err)
	defer tx.Rollback(h.ctx)
	ctx := dbtx.With(h.ctx, tx)
	store := taxdb.Store{Instance: h.instance}
	check := func(target appliedTarget327) error {
		return store.CheckAppliedProofs(ctx, target.result, target.plan, target.proof)
	}
	tr.calls = 0
	must(t, check(a))
	if tr.calls != 2 || len(tr.query.Args) != 8 {
		t.Fatal("已采用税证查询数", tr.calls, len(tr.query.Args))
	}
	q := tr.query
	for _, kind := range []string{"result", "person", "month", "proposal", "revision", "previous", "contribution", "missing line"} {
		bad := a
		switch kind {
		case "result":
			bad.result = f.NewID()
		case "person":
			bad.plan.Person = f.NewID()
		case "month":
			bad.plan.Month = "2025-08"
		case "proposal":
			bad.plan.ID = f.NewID()
		case "revision":
			bad.plan.Revision = f.NewID()
		case "previous":
			bad.plan.Previous = f.NewID()
		case "contribution":
			bad.plan.ContributionRevision = f.NewID()
		case "missing line":
			bad.proof = bad.proof[1:]
		}
		var fault *f.Fault
		if e := check(bad); !errors.As(e, &fault) || fault.Status != 409 || fault.Code != "M11_PENDING" {
			t.Fatal(kind, e)
		}
	}
	t.Log("按原工资查所得凭据", n, "驱动及 SQL 各 2 次，无批次")
	// Exercise the exact EXISTS over projected intervals. The second
	// segment has a different source. Neither case rewrites a publication.
	for _, end := range []string{"2025-06-01", "2025-01-01"} {
		projected := fmt.Sprintf(`(SELECT x.instance_id,x.revision,x.assignment_id,x.employer_id,
   CASE WHEN z.early THEN x.source_id ELSE x.assignment_id END source_id,
   CASE WHEN z.early THEN daterange('2024-12-01','%s') ELSE daterange('2025-06-01','2025-08-01') END period
   FROM tax.assignment_use x CROSS JOIN (VALUES(true),(false)) z(early))`, end)
		rows, e := tx.Query(ctx, strings.Replace(q.SQL, "tax.assignment_use", projected, 1), q.Args...)
		must(t, e)
		count := 0
		for rows.Next() {
			count++
		}
		must(t, rows.Err())
		if (end == "2025-06-01" && count != 1) || (end == "2025-01-01" && count != 0) {
			t.Fatal("早段与当年相交", end, count)
		}
	}
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
		must(t, err)
		name := "evidence327_" + mode
		_, err = tx.Exec(ctx, "PREPARE "+name+" AS "+q.SQL)
		must(t, err)
		args := append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)
		for attempt := range 2 {
			rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE "+name+"($1,$2,$3,$4,$5,$6,$7,$8)", args...)
			must(t, e)
			checkEvidencePlan327(t, n, mode, attempt, rows)
		}
	}
}

type appliedNode327 struct {
	Kind       string  `json:"Node Type"`
	CTE        string  `json:"CTE Name"`
	Subplan    string  `json:"Subplan Name"`
	Table      string  `json:"Relation Name"`
	Rows       float64 `json:"Actual Rows"`
	Loops      int     `json:"Actual Loops"`
	Filter     float64 `json:"Rows Removed by Filter"`
	JoinFilter float64 `json:"Rows Removed by Join Filter"`
	Recheck    float64 `json:"Rows Removed by Index Recheck"`
	Hits       int     `json:"Shared Hit Blocks"`
	Reads      int     `json:"Shared Read Blocks"`
	Plans      []appliedNode327
}

func checkEvidencePlan327(t *testing.T, n int, mode string, attempt int, rows pgx.Rows) {
	type explain struct {
		Plan      appliedNode327
		Planning  float64 `json:"Planning Time"`
		Execution float64 `json:"Execution Time"`
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]explain])
	must(t, err)
	if len(v) != 1 || v[0].Plan.Rows != 1 {
		t.Fatal("原件计划未命中")
	}
	calls := map[string]int{}
	visits := map[string]float64{}
	var collect func(appliedNode327)
	collect = func(p appliedNode327) {
		if p.Subplan != "" && strings.HasPrefix(p.Subplan, "CTE ") {
			calls[p.Subplan] += p.Loops
			visits[p.Subplan] += p.Rows * float64(p.Loops)
		}
		key := p.Table
		if p.CTE != "" {
			key = "read " + p.CTE
		}
		if key != "" {
			calls[key] += p.Loops
			visits[key] += (p.Rows + p.Filter + p.Recheck) * float64(p.Loops)
			t.Log("个税原件", key, p.Kind, p.Rows, p.Filter, p.Recheck, p.Loops, p.Hits, p.Reads)
		}
		if p.JoinFilter != 0 {
			t.Log("联查过滤", p.Kind, p.JoinFilter, p.Loops)
		}
		for _, sub := range p.Plans {
			collect(sub)
		}
	}
	collect(v[0].Plan)
	t.Log("个税原件档、模式、次数、规划和执行毫秒、访问", n, mode, attempt, v[0].Planning, v[0].Execution, visits)
	if len(visits) != 13 {
		t.Error("未逐表计量", visits)
	}
	for key, k := range calls {
		maxRows := float64(1)
		if k != 1 || visits[key] < 1 || visits[key] > maxRows {
			t.Error("个税原件访问超限", key, k, visits[key], maxRows)
		}
	}
}
