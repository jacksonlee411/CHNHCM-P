//go:build integration

package bootstrap_test

import (
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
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

type trace326 struct {
	mu       sync.Mutex
	timings  map[string]aggregate326
	identity atomic.Pointer[pgx.TraceBatchQueryData]
	versions atomic.Pointer[pgx.TraceQueryStartData]

	sql, calls, positions, save, drop, release, txStart, txTime atomic.Int64
}

func (t *trace326) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "WITH version_keys AS MATERIALIZED") && strings.Contains(q.SQL, "access.query_target") {
		q.Args = append([]any(nil), q.Args...)
		t.versions.Store(&q)
	}
	n := 1
	if q.SQL == "rollback to savepoint x03_candidate; release savepoint x03_candidate" {
		n++
	}
	ctx = context.WithValue(ctx, timing326{}, operation326{queryClass326(q.SQL), n, time.Now()})
	t.calls.Add(1)
	t.sql.Add(1)
	switch {
	case q.SQL == "begin":
		t.txStart.Store(time.Now().UnixNano())
	case q.SQL == "savepoint x03_candidate":
		t.save.Add(1)
	case q.SQL == "release savepoint x03_candidate":
		t.release.Add(1)
	case q.SQL == "rollback to savepoint x03_candidate; release savepoint x03_candidate":
		t.sql.Add(1)
		t.drop.Add(1)
		t.release.Add(1)
	case q.SQL == "rollback to savepoint x03_candidate":
		t.drop.Add(1)
	case q.SQL == "commit":
		return context.WithValue(ctx, commit326{}, t.txStart.Load())
	}
	return ctx
}

// A pipeline sends multiple statements in one driver call. Count it
// separately so fewer calls cannot be mistaken for fewer SQL statements.
func (t *trace326) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	t.calls.Add(1)
	return context.WithValue(ctx, timing326{}, operation326{"batch", 0, time.Now()})
}
func (t *trace326) TraceBatchQuery(_ context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	if strings.Contains(data.SQL, "FOR SHARE OF h") && strings.Contains(data.SQL, "staffing.employment_action") {
		t.identity.Store(&data)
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
		t.Logf("plan %s table=%s rows=%.2f loops=%d hit=%d read=%d", v.Kind, v.Table, v.Rows, v.Loops, v.Hits, v.Reads)
		if len(readings) > 0 && v.Index != "" {
			t.Log("索引", v.Index)
			if scan != nil {
				t.Log("访问节点、估计行及索引条件", v.Alias, v.Kind, v.Estimated, v.Condition)
				if v.Searches != nil {
					t.Log("索引、别名、节点执行轮数、索引检索次数", v.Index, v.Alias, v.Loops, *v.Searches)
				}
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

func (o observedPosts326) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, writing bool) (st.PayAssignment, error) {
	o.trace.positions.Add(1)
	return o.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, writing)
}
func (x *payrollCase) observe326(t *trace326) func() {
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.Pool
	config := original.Config()
	config.ConnConfig.Tracer = t
	pool, err := pgxpool.NewWithConfig(x.f.ctx, config)
	must(x.t, err)
	posts := store.Assignments
	store.Assignments = observedPosts326{posts, t}
	store.Pool = pool
	return func() { store.Assignments = posts; store.Pool = original; pool.Close() }
}

// Exercise the plan guard during ordinary integration, with no opt-in
// capacity flags or wall-time assertion. Check the normal HTTP result too.
func TestPayrollRosterPlan326(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员0000")
	group := x.group326("ROSTER")
	rev := x.membership(group, may326, "五月", "")["revision"]
	var others, grants []string
	for i := 1; i < 84; i++ {
		y := x.hire326(i)
		y.membership(group, may326, "五月", "")
		others = append(others, y.sample.person)
		grants = append(grants, f.NewID())
	}
	m := x.periodClerkFor("合成人员0000")
	// Directory grants cannot supply missing assignment permissions.
	m.exec("SELECT access.import_query_grant($1,$2,k,'migration','directory.read',ARRAY['name','number'],ARRAY[person],NULL,NULL,NULL,NULL,false,NULL,NULL,NULL) FROM unnest($3::uuid[],$4::uuid[]) AS assigned(k,person)", m.instance, m.account, grants, others)
	m.issue326(m.payrollRole("工资查阅", "payroll.read"), group)
	m.issue326(m.payrollRole("累计查阅", "payroll.accumulator.read"), group)
	payer := x.sample.entity
	func() {
		observer := new(trace326)
		defer x.observe326(observer)()
		m.expectMay326(payer, 1, "", x)
		observer.reconcile(t, true)
		x.explainRoster326(t, m, observer, 84)
	}()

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
