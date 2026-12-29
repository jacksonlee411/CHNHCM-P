//go:build integration

package bootstrap_test

import (
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"maps"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// No connection argument is accepted. Each measurement builds its own new
// testcontainer, application and synthetic staff through the ordinary ports.
type operation326 struct {
	kind       string
	statements int
	start      time.Time
}
type aggregate326 struct {
	calls, statements int
	total             time.Duration
}
type timing326 struct{}

func queryClass326(sql string) string {
	switch {
	case strings.Contains(sql, "payroll.membership_original_value"), strings.Contains(sql, "payroll.membership_share"):
		return "membership"
	case strings.Contains(sql, "payroll.group_original_value"):
		return "group"
	case strings.Contains(sql, "enterprise_id::text FROM organization.enterprise WHERE instance_id"):
		return "enterprise"
	case strings.HasPrefix(sql, "SELECT department_id::text, head_source_id::text") && strings.Contains(sql, "department_id BETWEEN $2 AND $2 ORDER BY hp.department_id FOR SHARE"):
		return "departmentHead"
	case strings.Contains(sql, "coalesce(d.q_parent::text"):
		return "department"
	case strings.Contains(sql, "staffing.job_published_head"):
		return "job"
	case strings.Contains(sql, "FOR SHARE OF h") && strings.Contains(sql, "staffing.employment_action"):
		return "identity"
	case strings.Contains(sql, "staffing.assignment_placement_details"):
		return "placement"
	case strings.Contains(sql, "pg_advisory_xact_lock"):
		return "advisory"
	case strings.Contains(sql, "clock_timestamp()"):
		if strings.Contains(sql, "access.session") {
			return "session"
		}
		return "clock"
	case strings.Contains(sql, "savepoint x03_candidate"):
		return "savepoint"
	default:
		return "other"
	}
}

type rosterProbe327 struct {
	a.Guard
	a.CandidateReader
	trace *trace326
}

// Candidate groups are ordered by group UUID. A group outside the
// current permission can precede the first usable group of this payer.
func (g rosterProbe327) ReadCandidate(ctx context.Context, fn func(context.Context, a.Guard) (bool, error)) error {
	g.trace.payers.Add(1)
	return g.CandidateReader.ReadCandidate(ctx, fn)
}

// Observe a rejection after the previous guards have finished and before
// the next read. Retained rows are observed at the actual handoff.
func observeRoster328(ctx context.Context, reader a.CandidateReader, count int, read func(context.Context, a.Guard, int) (bool, error), publish func(int) error, after func(bool) error) error {
	pending := false
	flush := func() error {
		if !pending {
			return nil
		}
		pending = false
		return after(false)
	}
	err := reader.(a.RosterCandidateReader).ReadRosterCandidates(ctx, count, func(c context.Context, g a.Guard, i int) (bool, error) {
		if e := flush(); e != nil {
			return false, e
		}
		ok, e := read(c, g, i)
		pending = !ok && e == nil
		return ok, e
	}, func(i int) error {
		if e := after(true); e != nil {
			return e
		}
		return publish(i)
	})
	if err != nil {
		return err
	}
	return flush()
}

func (g rosterProbe327) ReadRosterCandidates(ctx context.Context, count int, read func(context.Context, a.Guard, int) (bool, error), publish func(int) error) error {
	return observeRoster328(ctx, g.CandidateReader, count, func(inner context.Context, c a.Guard, i int) (bool, error) {
		ok, e := read(inner, c, i)
		if e == nil && ok && g.trace.beforeRelease != nil {
			e = g.trace.beforeRelease(inner)
		}
		return ok, e
	}, publish, func(keep bool) error {
		if g.trace.afterTrial != nil {
			if err := g.trace.afterTrial(ctx, keep); err != nil {
				return err
			}
		}
		g.trace.trials.Add(1)
		if keep {
			g.trace.retained.Add(1)
		}
		return nil
	})
}

type trace326 struct {
	joinedJobs                                                             atomic.Int64
	joinedShare                                                            atomic.Pointer[pgx.TraceQueryStartData]
	beforeRelease                                                          func(context.Context) error
	afterTrial                                                             func(context.Context, bool) error
	inside, jobPairs                                                       atomic.Int64
	directShares                                                           atomic.Int64
	share                                                                  atomic.Pointer[pgx.TraceQueryStartData]
	trials, retained, wire, paired, directory, individualDirectory, payers atomic.Int64
	mu                                                                     sync.Mutex
	timings                                                                map[string]aggregate326
	census, placement, identity                                            atomic.Pointer[pgx.TraceBatchQueryData]
	versions, bindings                                                     atomic.Pointer[pgx.TraceQueryStartData]

	sql, calls, positions, save, drop, release, restart, txStart, txTime atomic.Int64
}

func (t *trace326) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	t.membership327(q.SQL, q.Args)
	if strings.HasPrefix(q.SQL, "SELECT b.head,b.person_id,n.name,b.number,") {
		t.individualDirectory.Add(1)
	}
	if strings.HasPrefix(q.SQL, "WITH version_keys AS MATERIALIZED") && strings.Contains(q.SQL, "access.query_target") {
		q.Args = append([]any(nil), q.Args...)
		t.versions.Store(&q)
	}
	if strings.HasPrefix(q.SQL, "WITH bindings AS MATERIALIZED") && strings.Contains(q.SQL, "access.query_target") {
		q.Args = append([]any(nil), q.Args...)
		t.bindings.Store(&q)
	}
	n := 1
	if q.SQL == "rollback to savepoint x03_candidate; release savepoint x03_candidate" {
		n++
	}
	ctx = context.WithValue(ctx, timing326{}, operation326{queryClass326(q.SQL), n, time.Now()})
	t.calls.Add(1)
	t.sql.Add(int64(n))
	switch {
	case q.SQL == "begin":
		t.txStart.Store(time.Now().UnixNano())
	case q.SQL == "savepoint x03_candidate":
		t.save.Add(1)
	case q.SQL == "release savepoint x03_candidate":
		t.release.Add(1)
	case n == 2:
		t.drop.Add(1)
		t.release.Add(1)
	case q.SQL == "rollback to savepoint x03_candidate":
		t.drop.Add(1)
		t.restart.Add(1)
	case q.SQL == "commit":
		return context.WithValue(ctx, commit326{}, t.txStart.Load())
	}
	return ctx
}

// A pipeline sends multiple statements in one driver call. Count it
// separately so fewer calls cannot be mistaken for fewer SQL statements.
func (t *trace326) TraceBatchStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	queries := data.Batch.QueuedQueries
	if len(queries) == 4 && queryClass326(queries[0].SQL) == "advisory" && queryClass326(queries[1].SQL) == "job" && queryClass326(queries[2].SQL) == "membership" && queryClass326(queries[3].SQL) == "session" {
		t.joinedJobs.Add(1)
		if t.joinedShare.Load() == nil {
			t.joinedShare.Store(&pgx.TraceQueryStartData{SQL: queries[2].SQL, Args: append([]any(nil), queries[2].Arguments...)})
		}
	}
	t.calls.Add(1)
	return context.WithValue(ctx, timing326{}, operation326{"batch", 0, time.Now()})
}
func (t *trace326) TraceBatchQuery(_ context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	t.membership327(data.SQL, data.Args)
	if strings.HasPrefix(data.SQL, "SELECT b.head,b.person_id,n.name,b.number,") {
		t.directory.Add(1)
	}
	if queryClass326(data.SQL) == "session" {
		if t.save.Load() > t.release.Load() {
			t.inside.Add(1)
		} else {
			t.paired.Add(1)
		}
	}
	if queryClass326(data.SQL) == "job" {
		t.jobPairs.Add(1)
	}
	if strings.Contains(data.SQL, "t.person_id=ANY($2::uuid[])") {
		data.Args = append([]any(nil), data.Args...)
		switch {
		case strings.HasPrefix(data.SQL, "SELECT t.person_id::text,t.id::text FROM staffing.assignment"):
			t.census.Store(&data)
		case queryClass326(data.SQL) == "identity":
			t.identity.Store(&data)
		case queryClass326(data.SQL) == "placement":
			t.placement.Store(&data)
		}
	}
	t.sql.Add(1)
	t.record(queryClass326(data.SQL), 0, 1, 0)
}
func (t *trace326) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchEndData) {
	if info, ok := ctx.Value(timing326{}).(operation326); ok {
		t.record(info.kind, 1, 0, time.Since(info.start))
	}
}

func (t *trace326) record(kind string, calls, statements int, elapsed time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.timings == nil {
		t.timings = map[string]aggregate326{}
	}
	a := t.timings[kind]
	a.calls += calls
	a.statements += statements
	a.total += elapsed
	t.timings[kind] = a
}

// Record the whole batch latency against its single call. Tracing
// individual batch statements does not provide separate durations.
func (t *trace326) reconcile(test *testing.T, log bool) {
	test.Helper()
	t.mu.Lock()
	defer t.mu.Unlock()
	var calls, statements int
	for k, v := range t.timings {
		calls += v.calls
		statements += v.statements
		if log {
			test.Logf("query_class=%s statements=%d calls=%d call_ms=%.3f", k, v.statements, v.calls, v.total.Seconds()*1000)
		}
	}
	if int64(calls) != t.calls.Load() || int64(statements) != t.sql.Load() {
		test.Fatalf("逐类调用 %d/%d，逐类语句 %d/%d", calls, t.calls.Load(), statements, t.sql.Load())
	}
}

// Run after the series on the discarded arm, using the real statement,
// parameters and application role. Never print parameter values.
func (x *payrollCase) explainRoster326(t *testing.T, m *queryManager, tr *trace326, count int) {
	q := tr.identity.Load()
	if q == nil || !strings.HasPrefix(q.SQL, "SELECT ") {
		t.Fatal("没有取得名册原查询")
	}
	tx, err := x.f.runtime.Pool.Begin(x.f.ctx)
	must(t, err)
	defer tx.Rollback(x.f.ctx)
	rows, err := tx.Query(x.f.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
	must(t, err)
	headVisits := visits326(t, rows, "assignment_head")
	// Count key probes even when they miss, and tuples on a set scan.
	// 64x tolerates changed join plans and secondary jobs, but rejects
	// the former 85 x 86 x 84 probes on the 84-person synthetic roster.
	t.Logf("roster heads=%.0f candidates=%d", headVisits, count)
	if headVisits == 0 || headVisits > float64(count)*64 {
		t.Errorf("名册当前版本读取异常，估计访问 %.0f 次，候选 %d 人", headVisits, count)
	}

	qv := tr.versions.Load()
	if qv == nil || len(qv.Args) != 2 || qv.Args[0] != m.instance || qv.Args[1] != m.account {
		t.Fatal("没有取得经办人授权版本锁查询")
	}
	// Force both planner modes on the same data without changing the service.
	// Simple protocol binds the two recorded parameters to EXECUTE itself.
	_, err = tx.Exec(x.f.ctx, "PREPARE versions326(uuid,uuid) AS "+qv.SQL)
	must(t, err)
	var grants int
	must(t, tx.QueryRow(x.f.ctx, "SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1 AND principal_id=$2", qv.Args...).Scan(&grants))
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, err = tx.Exec(x.f.ctx, "SET LOCAL plan_cache_mode="+mode)
		must(t, err)
		rows, err = tx.Query(x.f.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE versions326($1,$2)", pgx.QueryExecModeSimpleProtocol, qv.Args[0], qv.Args[1])
		must(t, err)
		n := visits326(t, rows, "query_target")
		t.Logf("targets mode=%s visits=%.0f grants=%d", mode, n, grants)
		// Include both bitmap index and heap visits. Allow a single scan
		// over other principals' grants in the synthetic database.
		if n == 0 || n > 16*float64(grants+count) {
			t.Errorf("定向授权对象访问异常 %.0f，授予 %d，候选 %d", n, grants, count)
		}
	}
	_, err = tx.Exec(x.f.ctx, "DEALLOCATE versions326")
	must(t, err)
}

// Replay the three statements with one of their original people on the
// discarded copy. Never constrain the optimizer or include this in latency.
func (x *payrollCase) explainAssignment327(t *testing.T, tr *trace326, count int) {
	t.Helper()
	ctx := x.f.ctx
	tx, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	for i, q := range []*pgx.TraceBatchQueryData{tr.census.Load(), tr.identity.Load(), tr.placement.Load()} {
		signature, params := "uuid,uuid[],date,text", "$1,ARRAY[$2]::uuid[],$3,$4"
		nargs := 4
		if i == 2 {
			signature += ",text"
			params += ",$5"
			nargs++
		}
		if q == nil || len(q.Args) != nargs {
			t.Fatalf("缺少第 %d 条任职原查询或参数", i+1)
		}
		people, ok := q.Args[1].([]string)
		if !ok || len(people) != count {
			t.Fatalf("任职批读人数 %d，应为 %d", len(people), count)
		}
		args := append([]any{pgx.QueryExecModeSimpleProtocol, q.Args[0], people[0]}, q.Args[2:]...)
		_, err = tx.Exec(ctx, "PREPARE staffing327("+signature+") AS "+q.SQL)
		must(t, err)
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			_, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
			must(t, err)
			rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE staffing327("+params+")", args...)
			must(t, e)
			counts := map[string]float64{}
			planAccess326(t, rows, "assignment", counts)
			n := counts["assignment"]
			t.Logf("assignment population=%d statement=%d mode=%s visited=%.0f", count, i+1, mode, n)
			// A small table may legitimately be scanned once. The base
			// capacity fixture has exactly one active post per employee.
			if n < 1 || count >= 500 && n > 4 {
				t.Errorf("按人核任职，人数 %d，第 %d 条 %s，读 %.0f 行", count, i+1, mode, n)
			}
		}
		_, err = tx.Exec(ctx, "DEALLOCATE staffing327")
		must(t, err)
	}
}

func visits326(t *testing.T, rows pgx.Rows, table string) float64 {
	v, _, _ := planAccess326(t, rows, table)
	return v
}

func planAccess326(t *testing.T, rows pgx.Rows, table string, readings ...map[string]float64) (visits, tuples float64, loops int) {
	t.Helper()
	return measurePlan326(t, rows, table, nil, readings...)
}
func measurePlan326(t *testing.T, rows pgx.Rows, table string, probe func(string, int, float64), readings ...map[string]float64) (visits, tuples float64, loops int) {
	t.Helper()
	return inspectPlan326(t, rows, table, probe, nil, readings...)
}

type planScan326 struct {
	Table, Alias, Kind string
	Loops              int
	Visited            int
}

func inspectPlan326(t *testing.T, rows pgx.Rows, table string, probe func(string, int, float64), scan func(planScan326), readings ...map[string]float64) (visits, tuples float64, loops int) {
	t.Helper()
	type node struct {
		Kind         string  `json:"Node Type"`
		Alias        string  `json:"Alias"`
		CTE          string  `json:"CTE Name"`
		Index        string  `json:"Index Name"`
		Searches     *int    `json:"Index Searches"`
		Condition    string  `json:"Index Cond"`
		Estimated    int     `json:"Plan Rows"`
		Filtered     float64 `json:"Rows Removed by Filter"`
		JoinFiltered float64 `json:"Rows Removed by Join Filter"`
		Rechecked    float64 `json:"Rows Removed by Index Recheck"`
		Table        string  `json:"Relation Name"`
		Loops        int     `json:"Actual Loops"`
		Rows         float64 `json:"Actual Rows"`
		Hits         int     `json:"Shared Hit Blocks"`
		Reads        int     `json:"Shared Read Blocks"`
		Children     []node  `json:"Plans"`
	}
	type statement struct {
		Root node    `json:"Plan"`
		MS   float64 `json:"Execution Time"`
	}
	explain, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]statement])
	must(t, err)
	if len(explain) != 1 {
		t.Fatal("计划数", table, len(explain))
	}
	t.Logf("plan elapsed_ms=%.3f", explain[0].MS)
	var walk func(node)
	walk = func(v node) {
		t.Logf("plan %s table=%s rows=%.2f loops=%d hit=%d read=%d estimated=%d", v.Kind, v.Table, v.Rows, v.Loops, v.Hits, v.Reads, v.Estimated)
		if len(readings) > 0 && v.Index != "" {
			t.Log("索引", v.Index)
			if scan != nil {
				t.Log("访问节点、估计行及索引条件", v.Alias, v.Kind, v.Estimated, v.Condition)
			}
			if v.Searches != nil {
				t.Log("索引、别名、节点执行轮数、索引检索次数", v.Index, v.Alias, v.Loops, *v.Searches)
			}
		}
		if len(readings) > 0 && v.JoinFiltered+v.Rechecked+v.Filtered > 0 {
			t.Logf("plan %s table=%s filter=%.2f recheck=%.2f join_filter=%.2f loops=%d", v.Kind, v.Table, v.Filtered, v.Rechecked, v.JoinFiltered, v.Loops)
		}
		if probe != nil && v.Kind == "LockRows" {
			probe("node:LockRows", v.Loops, v.Rows)
		}
		if probe != nil && v.CTE != "" {
			t.Log("中间结果", v.CTE, v.Rows, v.Loops)
			probe("cte:"+v.CTE, v.Loops, v.Rows)
		}
		if probe != nil && v.Table != "" {
			probe(v.Table, v.Loops, v.Rows)
		}
		if v.Table != "" && len(readings) == 1 {
			before := readings[0][v.Table]
			// PG18 prints per-loop averages with two decimals. Recover
			// each integer before adding output, filter and recheck counts.
			for _, avg := range []float64{v.Rows, v.Filtered, v.Rechecked} {
				n := float64(v.Loops)
				lo, hi := math.Ceil((avg-0.005)*n-1e-9), math.Floor((avg+0.005)*n+1e-9)
				if lo != hi {
					t.Fatalf("执行计划节点 %s 均值 %.4f 循环 %d 无法唯一还原访问行数", v.Table, avg, v.Loops)
				}
				readings[0][v.Table] += hi
			}
			if scan != nil && v.Loops > 0 {
				scan(planScan326{v.Table, v.Alias, v.Kind, v.Loops, int(readings[0][v.Table] - before)})
			}
		}
		if v.Table == table || table == "query_target" && v.Index == "query_target_pkey" {
			visits += float64(v.Loops) * max(1.0, v.Rows+v.Filtered)
			tuples += float64(v.Loops) * (v.Rows + v.Filtered)
			loops += v.Loops
		}
		for _, c := range v.Children {
			walk(c)
		}
	}
	walk(explain[0].Root)
	return
}

type commit326 struct{}

func (t *trace326) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if info, ok := ctx.Value(timing326{}).(operation326); ok {
		t.record(info.kind, 1, info.statements, time.Since(info.start))
	}
	if start, ok := ctx.Value(commit326{}).(int64); ok {
		t.txTime.Store(time.Now().UnixNano() - start)
	}
}

type observedPosts326 struct {
	st.PayAssignments
	trace *trace326
}

// Preserve the production reader when tracing the individual reference path.
func (o observedPosts326) IndividualPayReads(ctx context.Context, period f.Period, today, person string) context.Context {
	return o.PayAssignments.(st.IndividualPayReader).IndividualPayReads(ctx, period, today, person)
}

func (o observedPosts326) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, writing bool) (st.PayAssignment, error) {
	o.trace.positions.Add(1)
	return o.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, writing)
}
func (x *payrollCase) observe326(t *trace326) func() {
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.Pool
	config := original.Config()
	config.ConnConfig.Tracer = t
	countExchanges327(config.ConnConfig, &t.wire)
	pool, err := pgxpool.NewWithConfig(x.f.ctx, config)
	must(x.t, err)
	posts := store.Assignments
	store.Assignments = observedPosts326{posts, t}
	store.Pool = pool
	origGuard := store.Guard
	store.Guard = func(ctx context.Context, tx pgx.Tx, c f.Credentials) (a.Guard, error) {
		g, e := origGuard(ctx, tx, c)
		if e != nil {
			return nil, e
		}
		return rosterProbe327{g, g.(a.CandidateReader), t}, nil
	}
	return func() { store.Guard = origGuard; store.Assignments = posts; store.Pool = original; pool.Close() }
}

// Exercise the plan guard during ordinary integration, with no opt-in
// capacity flags or wall-time assertion. Check the normal HTTP result too.
func TestPayrollRosterPlan326(t *testing.T) {
	root := jointPayrollNamed(t, "合成人员0000")
	// Candidate order is the person UUID, independent of hire order.
	// Keep the first authorized person first in both population sizes.
	people := []*payrollCase{root}
	names := map[string]string{root.sample.person: "合成人员0000"}
	for i := 1; i < 84; i++ {
		person := root.hire326(i)
		people = append(people, person)
		names[person.sample.person] = fmt.Sprintf("合成人员%04d", i)
	}
	sort326(people)
	x := people[0]
	group := x.group326("ROSTER")
	rev := x.membership(group, may326, "五月", "")["revision"]
	m := x.periodClerkFor(names[x.sample.person])
	second := x.group326("SECOND")
	read := m.payrollRole("工资查阅", "payroll.read")
	m.issue326(read, group)
	m.issue326(read, second)
	var terms, keys []string
	m.issue326(m.payrollRole("累计查阅", "payroll.accumulator.read"), group)
	payer := x.sample.entity
	next := 1
	for _, size := range []int{20, 84} {
		var others, grants []string
		for ; next < size; next++ {
			y := people[next]
			y.membership(second, may326, "五月", "")
			terms = append(terms, y.id)
			keys = append(keys, f.NewID())
			others = append(others, y.sample.person)
			grants = append(grants, f.NewID())
		}
		// Directory grants cannot supply missing assignment permissions.
		m.exec("SELECT access.import_query_grant($1,$2,k,'migration','directory.read',ARRAY['name','number'],ARRAY[person],NULL,NULL,NULL,NULL,false,NULL,NULL,NULL) FROM unnest($3::uuid[],$4::uuid[]) AS assigned(k,person)", m.instance, m.account, grants, others)
		func() {
			observer := new(trace326)
			defer x.observe326(observer)()
			found := m.expectMay326(payer, 1, "", x)
			// The first member has no directory grant. Rights given for
			// other people must never enable a lookup of this employee.
			if found[0].(planBody)["label"] != "任职 "+x.id || observer.directory.Load()+observer.individualDirectory.Load() != 0 {
				t.Fatal("没有姓名及编号许可时不应查目录或返回人员姓名")
			}
			observer.reconcile(t, true)
			assertRosterTrials327(t, observer, size, 1)
			observer.checkShares327(t, 1, 1)
			x.sharePlan327(t, observer, size)
			x.explainRoster326(t, m, observer, size)
			checkGrantRead327(t, x.f, observer, m.account, size-1)
			x.explainAssignment327(t, observer, size)
		}()
	}

	// Keep the same 84 people. Only the employees with assignment access
	// can be checked for pay group membership, and granting the second
	// group's accumulator access must expose exactly those people.
	role := m.payrollRole("第二组累计查阅", "payroll.accumulator.read")
	previous := 0
	for _, n := range []int{20, 84} {
		m.exec("SELECT access.import_query_grant($1,$2,k,'migration','employment.read',ARRAY['arrangement','basis'],NULL,NULL,NULL,term,NULL,false,NULL,NULL,NULL) FROM unnest($3::uuid[],$4::uuid[]) AS assigned(k,term)", m.instance, m.account, keys[previous:n-1], terms[previous:n-1])
		previous = n - 1
		func() {
			observer := new(trace326)
			defer x.observe326(observer)()
			found := m.expectMay326(payer, 1, "", x)
			// The first member has no directory grant. Rights given for
			// other people must never enable a lookup of this employee.
			if found[0].(planBody)["label"] != "任职 "+x.id || observer.directory.Load()+observer.individualDirectory.Load() != 0 {
				t.Fatal("没有姓名及编号许可时不应查目录或返回人员姓名")
			}
			observer.reconcile(t, true)
			assertRosterTrials327(t, observer, len(people), 2)
			observer.checkShares327(t, n, n)
			observer.mu.Lock()
			shares := observer.timings["membership"].statements
			observer.mu.Unlock()
			paired := int(observer.paired.Load())
			t.Log("任职获权人数、分摊读取、同批复核会话", n, shares, paired)
			if shares != n || paired < n-2 || paired > n || observer.directory.Load()+observer.individualDirectory.Load() != 0 {
				t.Fatal("任职获权人数与分摊、会话同批核对或目录读取不符")
			}
		}()
		grant := m.issue326(role, second)
		func() {
			observer := new(trace326)
			defer x.observe326(observer)()
			found := m.expectMay326(payer, 1, "", people[:n]...)
			for i, row := range found {
				label := row.(planBody)["label"].(string)
				if i == 0 && label != "任职 "+x.id || i > 0 && !strings.HasPrefix(label, names[people[i].sample.person]+" ") {
					t.Fatal("授权与目录显示不符", i)
				}
			}
			observer.reconcile(t, false)
			t.Log("名单、姓名工号获权、同批取时与读取、单独读取", n, n-1, observer.directory.Load(), observer.individualDirectory.Load())
			if observer.trials.Load() != int64(len(people)) || observer.retained.Load() != int64(n) || observer.directory.Load() != int64(n-1) || observer.individualDirectory.Load() != 0 {
				t.Fatal("可见范围、候选试读或目录批次与获权不符")
			}
		}()
		m.revoke(grant)
		m.expectMay326(payer, 1, "", x)
	}

	// Valid storage, invalid business facts. Append revisions on the
	// isolated copy, leaving all locks and completeness constraints
	// in force. Neither reader may turn 409 into a storage error,
	// drop the person or leak a partial response.
	for _, tc := range []struct {
		count   any
		message string
	}{
		{0, may326 + " 起本任职分配未达 100%"},
		{-1, may326 + " 起本任职分配未达 100%"},
		{nil, may326 + " 起本任职分配未达 100%"},
		{1, "归组比例无效"},
	} {
		revision := f.NewID()
		x.f.exec(`WITH added AS (
 INSERT INTO payroll.membership_revision(instance_id,assignment_id,purpose,person_id,assignment_source,effective_date,revision)
 SELECT instance_id,assignment_id,purpose,person_id,assignment_source,effective_date,$3 FROM payroll.membership_revision
 WHERE instance_id=$1 AND revision=$2 RETURNING instance_id,revision,assignment_id,assignment_source,effective_date
 ), original AS (
 INSERT INTO payroll.membership_original(instance_id,revision,assignment_id,assignment_source,"from",shares_count)
 SELECT instance_id,revision,assignment_id,assignment_source,effective_date,$4 FROM added
 RETURNING instance_id,revision,shares_count)
 INSERT INTO payroll.membership_share(instance_id,revision,position1,member_count,group_id,employer_id,percent,legal_count)
 SELECT instance_id,revision,1,shares_count,$5,$6,NULL,0 FROM original WHERE shares_count=1`, m.instance, rev, revision, tc.count, group["id"], payer)
		before := x.ledger("")
		store := x.f.runtime.Payroll.(*paydb.Store)
		orig := store.BalancePosts
		func() {
			defer func() { store.BalancePosts = orig }()
			for i := 0; i < 2; i++ {
				if i == 1 {
					store.BalancePosts = oneByOne326{orig, orig, orig.(st.InactiveAssignments)}
				}
				reply := m.clerk.call("GET", payrollAPI+"/choices?purpose=person&businessAt="+may326+"&payerId="+payer, nil, "", 409)
				if !maps.Equal(reply, planBody{"code": "M10_CONFLICT", "message": tc.message}) {
					t.Fatalf("异常归组 %v 读取 %d 返回 %v", tc.count, i, reply)
				}
			}
		}()
		if !maps.Equal(before, x.ledger("")) {
			t.Fatal("异常查询改写工资资料")
		}
	}
}

// On a failed term lookup, within returns the earlier use failure before
// the subordinate 404. The transaction never reaches final ValidateUse.
func TestPayrollRecoverExpiry326(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "授权先后核对")
	x.period("2026-11", "CALENDAR")
	m := x.newPeriodClerk()
	m.groupDuty(m.payrollRole("分组查阅", "payroll.read"), nil, x.group)
	writer := m.payrollRole("分组核算", "payroll.run")
	var end time.Time
	ctx := x.f.ctx
	must(t, x.f.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&end))
	grant := m.groupDuty(writer, &end, x.group)
	before := x.ledger("")
	// A group duty alone cannot see the unscoped term.
	m.clerk.call("POST", x.term+"/recover", planBody{}, "", 404)
	locked, e := x.f.runtime.Pool.Begin(ctx)
	must(t, e)
	defer locked.Rollback(ctx)
	_, e = locked.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+m.instance)
	must(t, e)
	done := make(chan jointReply, 1)
	go func() {
		status, body, err := m.clerk.response("POST", x.term+"/recover", planBody{}, "")
		done <- jointReply{status, body, err}
	}()
	payBlocked321(x, locked.Conn().PgConn().PID())
	waitForStoredGrantExpiry(t, x.f, locked, grant)
	must(t, locked.Commit(ctx))
	reply := <-done
	must(t, reply.err)
	if reply.status != 403 || reply.body["code"] != "ACCESS_DENIED" || len(reply.body) != 2 || !maps.Equal(x.ledger(""), before) {
		t.Fatal("应先报核算权已到期，不返回任职资料也不写工资", reply.status, reply.body["code"])
	}
}

// An expired temporary duty is not a successful passive read. Use the
// actual payroll configuration lock and the stored grant's database clock.
func (x *payrollCase) checkProposalDeadline327(m *managementFixture, enterprise, original string) {
	t, db := x.t, x.f
	t.Helper()
	pass := f.NewID()
	account := m.create("read-grant327", x.sample.bu, pass)
	clerk := m.login("read-grant327", pass)
	r := &queryManager{managementFixture: m, account: account, clerk: clerk, enterprise: enterprise, owner: x.sample.bu}
	for _, action := range []string{"employment", "basepay.history"} {
		r.grant(r.role(action, "enterprise", enterprise), x.id, "duty", nil)
	}
	role := r.payrollRole("临时拟发查阅", "payroll.read")
	grant := r.groupDuty(role, nil, x.group)
	clerk.call("GET", original, nil, "", 200)
	r.revoke(grant)
	for _, suffix := range []string{"", "&passive=true"} {
		func() {
			ctx := db.ctx
			var end time.Time
			must(t, db.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&end))
			short := r.groupDuty(role, &end, x.group)
			before := sessionTimes326(clerk)
			blocker, e := db.runtime.Pool.Begin(ctx)
			must(t, e)
			defer blocker.Rollback(ctx)
			_, e = blocker.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+db.instance)
			must(t, e)
			done := make(chan jointReply, 1)
			go func() {
				code, body, err := clerk.response("GET", original+suffix, nil, "")
				done <- jointReply{code, body, err}
			}()
			payBlocked321(x, blocker.Conn().PgConn().PID())
			waitForStoredGrantExpiry(t, db, blocker, short)
			must(t, blocker.Commit(ctx))
			v := <-done
			must(t, v.err)
			if v.status != 403 || v.body["code"] != "ACCESS_DENIED" || len(v.body) != 2 || before != sessionTimes326(clerk) {
				t.Fatal("拟发查阅等锁越过截止仍有内容或活动", v.status, v.body["code"])
			}
			t.Log("拟发查阅等待真实业务锁越过截止，无内容和续期", suffix, v.status)
		}()
	}
}

func assertRosterTrials327(t *testing.T, tr *trace326, n int, maxPersonal int64) {
	t.Helper()
	tr.mu.Lock()
	sessions := tr.timings["session"].statements
	tr.mu.Unlock()
	t.Log("人数、完成试读、保留人数、会话、保存点、释放、回退、驱动、SQL、协议往返", n, tr.trials.Load(), tr.retained.Load(), sessions, tr.save.Load(), tr.release.Load(), tr.drop.Load(), tr.calls.Load(), tr.sql.Load(), tr.wire.Load())
	payers := tr.payers.Load()
	personal := tr.save.Load() + tr.restart.Load() - payers
	t.Log("主体保存点、人员保存点", payers, personal)
	if tr.trials.Load() != int64(n) || tr.retained.Load() != 1 || sessions < n+1 || payers < 1 || payers > 2 || personal < 1 || personal > maxPersonal || tr.save.Load() != tr.release.Load() || tr.drop.Load() != tr.save.Load()+tr.restart.Load()-2 {
		t.Fatal("同职务单人可见时的保存点或候选数量不符")
	}
}

// Observe both single reads and the ones sent together with the session
// check. The unfiltered census is counted separately from the share query.
func (tr *trace326) membership327(query string, args []any) {
	if queryClass326(query) != "membership" || strings.Contains(query, "payroll.membership_period") {
		return
	}
	tr.directShares.Add(1)
	if tr.share.Load() == nil {
		tr.share.Store(&pgx.TraceQueryStartData{SQL: query, Args: append([]any(nil), args...)})
	}
}
func (tr *trace326) checkShares327(t *testing.T, expected, direct int) {
	t.Helper()
	tr.mu.Lock()
	n := tr.timings["membership"].statements
	tr.mu.Unlock()
	if got := tr.directShares.Load(); n != expected || got != int64(direct) {
		t.Errorf("分摊共读 %d 条，按版 %d 条，预期 %d、%d", n, got, expected, direct)
	}
}

func (x *payrollCase) sharePlan327(t *testing.T, tr *trace326, count int) {
	t.Helper()
	q := tr.share.Load()
	joined := tr.joinedShare.Load()
	if joined != nil {
		t.Log("核同批发送的分摊查询", tr.joinedJobs.Load())
		q = joined
	}
	if q == nil || len(q.Args) != 4 {
		t.Fatal("未取得分摊查询")
	}
	ctx := x.f.ctx
	tx, e := x.f.runtime.Pool.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, "PREPARE share327 AS "+q.SQL)
	must(t, e)
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, e = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
		must(t, e)
		args := append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)
		rows, err := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE share327($1,$2,$3,$4)", args...)
		must(t, err)
		v := map[string]float64{}
		planAccess326(t, rows, "membership_original", v)
		a, b, h := v["membership_original"], v["membership_share"], v["membership_revision"]
		t.Logf("share population=%d mode=%s original=%.0f detail=%.0f revisions=%.0f", count, mode, a, b, h)
		// Exactly one share in the capacity fixture. Tiny tables may use
		// a sequential scan, but history must never be queried a second time.
		// In the joined cases every member has a single original and line.
		// Even on a small table, a second full pass is out of bounds.
		repeated := joined != nil && (a > float64(count) || b > float64(count))
		if h != 0 || a < 1 || b < 1 || repeated || count >= 500 && (a > 4 || b > 4) {
			t.Errorf("分摊访问越界 %d %s，原件 %.0f，明细 %.0f，修订 %.0f", count, mode, a, b, h)
		}
	}
	_, e = tx.Exec(ctx, "DEALLOCATE share327")
	must(t, e)
}

// The first trial reads shares but cannot keep its locks. Only the first
// successful trial can enable a combined session and share read. A real
// mid-month correction must resume checking both parts of the month.
func TestPayrollRosterHandoff327(t *testing.T) {
	root := jointPayrollNamed(t, "合成人员0000")
	people := []*payrollCase{root, root.hire326(1), root.hire326(2)}
	names := map[string]string{}
	for i, y := range people {
		names[y.sample.person] = fmt.Sprintf("合成人员%04d", i)
	}
	sort326(people)
	first, second, last := people[0], people[1], people[2]
	a, b := root.group326("FIRST"), root.group326("FOLLOW")
	first.membership(a, may326, "五月", "")
	second.membership(b, may326, "五月", "")
	rev := last.membership(b, may326, "五月", "")["revision"]
	m := first.periodClerkFor(names[first.sample.person])
	m.employment326(second)
	m.employment326(last)
	read := m.payrollRole("工资查阅", "payroll.read")
	m.issue326(read, a)
	m.issue326(read, b)
	role := m.payrollRole("累计查阅", "payroll.accumulator.read")
	m.issue326(role, b)
	check := func(direct int, paired int64, want ...*payrollCase) {
		t.Helper()
		before := root.ledger("")
		tr := new(trace326)
		held := false
		tr.afterTrial = func(ctx context.Context, keep bool) error {
			held = held || keep
			tx, err := root.f.admin.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback(ctx)
			_, free, err := root.f.runtime.Hires.(*staffdb.Store).TryPayrollWriterLocks(ctx, tx, f.NewID(), root.sample.job)
			if err == nil && held == free {
				return fmt.Errorf("职务写锁可取得 %t，已有通过人员 %t", free, held)
			}
			return err
		}
		func() {
			defer root.observe326(tr)()
			got := m.expectMay326(root.sample.entity, 1, "", want...)
			for i, item := range got {
				if item.(planBody)["label"] != "任职 "+want[i].id {
					t.Fatal("没有目录权时泄露姓名或编号")
				}
			}
		}()
		tr.reconcile(t, false)
		tr.checkShares327(t, 3, direct)
		t.Log("职务同批、保存点内同批、父事务同批", tr.jobPairs.Load(), tr.inside.Load(), tr.paired.Load())
		expected := int64(0)
		if direct > 0 {
			expected = 1
		}
		if tr.jobPairs.Load() != 3-paired || tr.inside.Load() != expected || tr.joinedJobs.Load() != expected {
			t.Fatal("职务锁读取或本人保存点复核次数错误")
		}
		t.Log("按修订号、试读、保留、同批复核会话、人员保存点、回退", direct, tr.trials.Load(), tr.retained.Load(), tr.paired.Load(), tr.save.Load()-tr.payers.Load(), tr.drop.Load())
		if tr.trials.Load() != 3 || tr.retained.Load() != int64(len(want)) || tr.paired.Load() != paired || tr.directory.Load()+tr.individualDirectory.Load() != 0 || tr.save.Load() != tr.release.Load() || !maps.Equal(before, root.ledger("")) {
			t.Fatal("试读、会话复核、保存点或查询前后账目不符")
		}
	}
	check(3, 1, second, last)
	root.expireRoster327(m)
	m.clerk = m.login("query-clerk", m.password)
	last.b.call("POST", last.term+"/membership", planBody{"from": "2025-05-16", "correct": true, "expectedVersion": rev, "shares": []planBody{{"groupId": a["id"], "percent": "100"}}}, f.NewID(), 200)
	check(0, 1, second)
	m.issue326(role, a)
	check(0, 2, people...)
}

// In UUID order the first employee cannot read the group's balance.
// The next two share the same team, then a manager in its parent and
// an excluded employee above both. No surname grant has been issued.
func TestPayrollDepartmentRoster327(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员0000")
	staff := []*payrollCase{x}
	names := map[string]string{x.sample.person: "合成人员0000"}
	for i := 1; i < 5; i++ {
		y := x.hire326(i)
		staff = append(staff, y)
		names[y.sample.person] = fmt.Sprintf("合成人员%04d", i)
	}
	sort326(staff)
	east, west := x.group326("IN"), x.group326("OUT")
	for i, y := range staff {
		group := east
		if i == 0 {
			group = west
		}
		y.membership(group, may326, "五月", "")
	}
	deps := x.departments326()
	x.moveTo326(staff[:3], deps[2], "2025-03-01")
	x.moveTo326(staff[3:4], deps[1], "2025-03-01")
	m := staff[1].periodClerkFor(names[staff[1].sample.person])
	read := m.payrollRole("工资查阅", "payroll.read")
	m.issue326(read, east)
	m.issue326(read, west)
	m.issue326(m.payrollRole("累计查阅", "payroll.accumulator.read"), east)
	role := m.role("employment", "assignment_population", m.instance)
	scope := &a.PayScope{Departments: []a.ScopeValue{{ID: deps[1], Children: true}}, PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}}
	key := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)["target"].(string)
	probe := func(ctx context.Context, want int) error {
		var free int
		e := x.f.admin.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM organization.department WHERE instance_id=$1 AND department_id=ANY($2::uuid[]) FOR UPDATE SKIP LOCKED) d", m.instance, deps).Scan(&free)
		if e != nil {
			return e
		}
		if free != want {
			return fmt.Errorf("可锁部门 %d，预期 %d", free, want)
		}
		return nil
	}
	before := x.ledger("")
	observer := new(trace326)
	func() {
		store := x.f.runtime.Payroll.(*paydb.Store)
		access := store.PayAccess.(*accessdb.Store)
		lookup, directory := access.DepartmentLineage, store.CandidateDirectory
		defer func() { access.DepartmentLineage, store.CandidateDirectory = lookup, directory }()
		// Immediately before rereading the rejected employee's team, no
		// department row from the first trial can still be locked.
		calls := 0
		access.DepartmentLineage = func(ctx context.Context, id, day string) ([]string, error) {
			calls++
			if calls == 2 {
				if e := probe(ctx, 3); e != nil {
					return nil, e
				}
			}
			return lookup(ctx, id, day)
		}
		store.CandidateDirectory = func(ctx context.Context, c f.Credentials) (person.CandidateName, error) {
			if e := probe(ctx, 0); e != nil {
				return nil, e
			}
			return directory(ctx, c)
		}
		defer x.observe326(observer)()
		rows := m.expectMay326(x.sample.entity, 1, "", staff[1:4]...)
		for i, r := range rows {
			if r.(planBody)["label"] != "任职 "+staff[i+1].id {
				t.Fatal("无权者查得姓名或编号")
			}
		}
	}()
	must(t, probe(x.f.ctx, 3))
	observer.reconcile(t, false)
	observer.checkDepartments327(t, 6)
	if observer.trials.Load() != 5 || observer.retained.Load() != 3 || !maps.Equal(before, x.ledger("")) {
		t.Fatal("名单、保留次数或工资事实不符")
	}
	m.revoke(key)
	m.expectMay326(x.sample.entity, 1, "", staff[1])
}
func (tr *trace326) checkDepartments327(t *testing.T, expected int) {
	t.Helper()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	heads, segments := tr.timings["departmentHead"].statements, tr.timings["department"].statements
	if heads != expected || segments != expected {
		t.Fatalf("实查部门头 %d、日段 %d，应各为 %d", heads, segments, expected)
	}
}

// Everyone can read assignments. Only the last person has a pay group
// whose accumulator is visible. Grow the rejected prefix on the same roster.
func TestPayrollRosterLeading327(t *testing.T) {
	root := jointPayrollNamed(t, "合成人员0000")
	people := []*payrollCase{root}
	names := map[string]string{root.sample.person: "合成人员0000"}
	for i := 1; i < 84; i++ {
		x := root.hire326(i)
		people = append(people, x)
		names[x.sample.person] = fmt.Sprintf("合成人员%04d", i)
	}
	sort326(people)
	first, last := people[0], people[len(people)-1]
	a, b := first.group326("HIDDEN"), first.group326("VISIBLE")
	first.membership(a, may326, "五月", "")
	last.membership(b, may326, "五月", "")
	m := first.periodClerkFor(names[first.sample.person])
	m.employment326(last)
	read := m.payrollRole("工资查阅", "payroll.read")
	m.issue326(read, a)
	m.issue326(read, b)
	m.issue326(m.payrollRole("累计查阅", "payroll.accumulator.read"), b)
	next := 1
	for _, n := range []int{20, 84} {
		for ; next < n-1; next++ {
			people[next].membership(a, may326, "五月", "")
			m.employment326(people[next])
		}
		before := root.ledger("")
		tr := new(trace326)
		func() {
			defer root.observe326(tr)()
			m.expectMay326(root.sample.entity, 1, "", last)
		}()
		tr.reconcile(t, false)
		assertRosterTrials327(t, tr, n, int64(n))
		tr.checkShares327(t, n, n)
		if tr.joinedJobs.Load() != int64(n-1) || tr.jobPairs.Load() != int64(n) || tr.restart.Load() != int64(n-1) || tr.wire.Load() > int64(2*n+170) || !maps.Equal(before, root.ledger("")) {
			t.Fatal("可见人员靠后时的读取、回退或往返不符", n, tr.joinedJobs.Load(), tr.wire.Load())
		}
		root.sharePlan327(t, tr, n)
	}
}

// Hold the job row, then queue a real correction followed by a roster read.
// The writer holds the advisory lock before waiting on the row. The reader
// must take its snapshot of the job after that writer commits.
func TestPayrollRosterJob327(t *testing.T) {
	root := jointPayrollNamed(t, "合成人员0000")
	staff := staffing307{t, root.f, root.b}
	alternate := *root
	alternate.sample.job = staff.create("job", "J327", staff.create("jobfamily", "F327", "")["id"].(string))["id"].(string)
	people := []*payrollCase{root, alternate.hire326(1)}
	names := map[string]string{root.sample.person: "合成人员0000", people[1].sample.person: "合成人员0001"}
	sort326(people)
	first, x := people[0], people[1]
	other, group := x.group326("FIRST327"), x.group326("JOB327")
	first.membership(other, may326, "五月", "")
	revision := x.membership(group, may326, "五月", "")["revision"].(string)
	m := first.periodClerkFor(names[first.sample.person])
	m.employment326(x)
	read := m.payrollRole("查工资", "payroll.read")
	m.issue326(read, other)
	m.issue326(read, group)
	m.issue326(m.payrollRole("查累计", "payroll.accumulator.read"), group)
	job := "/api/v1/jobs/" + x.sample.job
	detail := x.b.call("GET", job, nil, "", 200)
	old := detail["selectedRecord"].(planBody)
	store := x.f.runtime.Payroll.(*paydb.Store)
	evidence := postEvidence326{store.Assignments, make(chan st.PayAssignment, 64)}
	store.Assignments = struct {
		postEvidence326
		st.IndividualPayReader
	}{evidence, evidence.PayAssignments.(st.IndividualPayReader)}
	defer func() { store.Assignments = evidence.PayAssignments }()
	tr := new(trace326)
	stop := x.observe326(tr)
	defer stop()
	ctx := x.f.ctx
	hold, err := x.f.admin.Begin(ctx)
	must(t, err)
	defer hold.Rollback(ctx)
	var locked string
	must(t, hold.QueryRow(ctx, "SELECT source_id FROM staffing.job WHERE instance_id=$1 AND id=$2 FOR NO KEY UPDATE", m.instance, x.sample.job).Scan(&locked))
	if locked != detail["headSourceVersion"] {
		t.Fatal("更正前的职务版本不符")
	}
	writer, reader := make(chan jointReply, 1), make(chan jointReply, 1)
	go func() {
		status, body, e := x.b.response("POST", job+"/records/"+old["recordId"].(string)+"/correct", planBody{
			"expectedSourceVersion": locked, "expectedRecordRevision": old["revision"], "changes": planBody{"name": "薪资核算专员"},
		}, f.NewID())
		writer <- jointReply{status, body, e}
	}()
	pid := hold.Conn().PgConn().PID()
	waitForBlockedTransaction(t, x.f, pid)
	var owner uint32
	must(t, x.f.admin.QueryRow(ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", pid).Scan(&owner))
	go func() {
		status, body, e := m.clerk.response("GET", payrollAPI+"/choices?purpose=person&businessAt="+may326+"&payerId="+x.sample.entity+"&page=1", nil, "")
		reader <- jointReply{status, body, e}
	}()
	waitForBlockedTransaction(t, x.f, owner)
	if x.f.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND wait_event='advisory' AND query LIKE '%pg_advisory_xact_lock_shared%'", owner) != 1 {
		t.Fatal("未等到职务共享锁")
	}
	must(t, hold.Commit(ctx))
	for _, resp := range []jointReply{<-writer, <-reader} {
		must(t, resp.err)
		if resp.status != 200 {
			t.Fatal("职务更正或累计选人失败", resp.status, resp.body["code"])
		}
	}
	current := x.b.call("GET", job, nil, "", 200)
	if len(evidence.read) != 2 || tr.joinedJobs.Load() != 1 {
		t.Fatal("第二人的职务与分摊未同批读取", len(evidence.read), tr.joinedJobs.Load())
	}
	for len(evidence.read) > 0 {
		post := <-evidence.read
		if post.Assignment == first.id {
			continue
		}
		if post.Assignment != x.id || post.JobSource == locked || post.JobSource != current["headSourceVersion"] || post.JobRevision == old["revision"] || post.JobRevision != current["selectedRecord"].(planBody)["revision"] {
			t.Fatal("等锁后未读到已提交的职务更正")
		}
	}
	t.Log("确认职务更正等待行锁、工资名册等待更正，取锁后查得新版本和新修订")
	m.expectMay326(x.sample.entity, 1, "", x)
	staff.add("job", current, "ADD", "2025-05-16", map[string]any{"name": "薪资管理专员"}, 200)
	for len(evidence.read) > 0 {
		<-evidence.read
	}
	m.expectMay326(x.sample.entity, 1, "", x)
	if len(evidence.read) != 3 {
		t.Fatal("月中职务变化未复核", len(evidence.read))
	}
	<-evidence.read
	early, late := <-evidence.read, <-evidence.read
	if early.Assignment != x.id || late.Assignment != x.id || early.NextChange != "2025-05-16" || early.JobRevision == late.JobRevision {
		t.Fatal("未按月中职务生效日期核对两段")
	}

	// Change only projections in this disposable database. A missing
	// publication on day one or an inactive second record takes priority
	// over the bad share, even if the share was read with the first job.
	path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + x.sample.entity
	shares := "CREATE OR REPLACE VIEW payroll.membership_share AS SELECT instance_id,revision,position1,member_count,group_id,employer_id,CASE WHEN revision='" + revision + "'::uuid THEN NULL ELSE percent END AS percent,legal_count FROM payroll.saved_share327"
	x.f.exec("ALTER TABLE payroll.membership_share RENAME TO saved_share327; " + shares + "; GRANT SELECT ON payroll.membership_share TO chnhcm_app")
	check := func(code int, days int) {
		t.Helper()
		before := tr.joinedJobs.Load()
		for len(evidence.read) > 0 {
			<-evidence.read
		}
		actual := m.clerk.call("GET", path, nil, "", code)
		if tr.joinedJobs.Load() != before+1 || actual["items"] != nil || code == 409 && actual["message"] != "归组比例无效" || len(evidence.read) != days+1 {
			t.Fatal("第二人未按日核对或首错不符", actual["code"], len(evidence.read))
		}
		original := store.BalancePosts
		defer func() { store.BalancePosts = original }()
		store.BalancePosts = oneByOne326{original, original, original.(st.InactiveAssignments)}
		if separate := m.clerk.call("GET", path, nil, "", code); !maps.Equal(actual, separate) || tr.joinedJobs.Load() != before+1 {
			t.Fatal("单独发送与合并发送的首错不符")
		}
	}
	check(409, 2)
	x.f.exec("ALTER VIEW staffing.job_published_head RENAME TO saved_job327; CREATE VIEW staffing.job_published_head AS SELECT * FROM staffing.saved_job327 WHERE id<>'" + x.sample.job + "'::uuid; GRANT SELECT ON staffing.job_published_head TO chnhcm_app")
	check(404, 0)
	x.f.exec(`CREATE OR REPLACE VIEW staffing.job_published_head AS SELECT instance_id,enterprise_id,id,code,source_id,source_no,first_date,
 CASE WHEN id='` + x.sample.job + `'::uuid THEN jsonb_set(publication,'{records,-1,type}','"DEACTIVATE"') ELSE publication END AS publication FROM staffing.saved_job327`)
	check(404, 1)
	// A structural share error arises during row decoding, before
	// allocation. Its result must wait for the same second-day check.
	x.f.exec("CREATE OR REPLACE VIEW payroll.membership_share AS SELECT instance_id,revision,position1,member_count,group_id,employer_id,percent,legal_count FROM payroll.saved_share327 WHERE revision<>'" + revision + "'::uuid")
	check(404, 1)
	x.f.exec("DROP VIEW payroll.membership_share; ALTER TABLE payroll.saved_share327 RENAME TO membership_share")
	check(404, 1)
}

// The first trial was rejected. The next is allowed but still owns its
// locks and has just read its own membership and the session. Force one
// additional wait before X03 validates the result.
func (x *payrollCase) expireRoster327(m *queryManager) {
	t, ctx := x.t, x.f.ctx
	hold, e := x.f.admin.Begin(ctx)
	must(t, e)
	defer hold.Rollback(ctx)
	_, e = hold.Exec(ctx, "SELECT pg_advisory_xact_lock(32759::bigint)")
	must(t, e)
	tr := new(trace326)
	tr.beforeRelease = func(c context.Context) error {
		if tr.trials.Load() != 1 {
			return nil
		}
		tx, err := dbtx.Require(c)
		if err != nil {
			return err
		}
		_, err = tx.Exec(c, "SELECT pg_advisory_xact_lock_shared(32759::bigint)")
		return err
	}
	defer x.observe326(tr)()
	var deadline time.Time
	must(t, x.f.admin.QueryRow(ctx, "UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '4 seconds' WHERE instance_id=$1 AND principal_id=$2 RETURNING idle_expires_at", m.instance, m.account).Scan(&deadline))
	before := sessionTimes326(m.clerk)
	done := make(chan jointReply, 1)
	go func() {
		status, body, e := m.clerk.response("GET", payrollAPI+"/choices?purpose=person&businessAt="+may326+"&payerId="+x.sample.entity+"&page=1", nil, "")
		done <- jointReply{status, body, e}
	}()
	waitForBlockedTransaction(t, x.f, hold.Conn().PgConn().PID())
	var live bool
	must(t, hold.QueryRow(ctx, "SELECT clock_timestamp()<$1::timestamptz", deadline).Scan(&live))
	if !live || tr.joinedJobs.Load() != 1 || tr.inside.Load() != 1 || tr.paired.Load() != 0 {
		t.Fatal("须在本人试读取样后、会话到期前等待")
	}
	_, e = hold.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", deadline)
	must(t, e)
	must(t, hold.Commit(ctx))
	result := <-done
	must(t, result.err)
	if result.status != 401 || result.body["code"] != "AUTH_REQUIRED" || len(result.body) != 2 || sessionTimes326(m.clerk) != before || tr.retained.Load() != 0 {
		t.Fatal("会话过期后必须整页退回、不得续期", result.status, result.body["code"], tr.retained.Load())
	}
	t.Log("分摊与会话同批取样后再等至会话过期，整页退回且未续期")
}
