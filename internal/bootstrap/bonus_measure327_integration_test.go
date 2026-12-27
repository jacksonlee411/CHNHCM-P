//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"github.com/jackc/pgx/v5"
	"maps"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

type bonusFinalKey327 struct{}
type bonusFinal327 struct {
	until   time.Time
	samples atomic.Int64
	seen    chan time.Time
}

// Identify the actual final read without relying on the number of unrelated
// pgx queries made on the way to it. Never capture parameters.
func (gate *bonusFinal327) mark(ctx context.Context, q string) context.Context {
	if gate == nil || !strings.HasPrefix(q, "SELECT clock_timestamp()") {
		return ctx
	}
	var stack [60]uintptr
	frames := runtime.CallersFrames(stack[:runtime.Callers(2, stack[:])])
	timed, callback := false, false
	for {
		frame, more := frames.Next()
		if strings.HasSuffix(frame.Function, ".ValidateUseWindow") {
			timed = true
		}
		if timed && strings.Contains(frame.Function, ".checkSeparate.func") {
			callback = true
		}
		// checkSeparate also invokes its callback once before the domain
		// writes. Only the final call from the owning transaction counts.
		// Payroll owns this callback in sessionFor. Compensation owns it
		// in withActivity when a prior grant is corrected.
		if strings.HasSuffix(frame.Function, ".checkSeparate") {
			return ctx
		}
		if callback && strings.HasSuffix(frame.File, "/postgres/store.go") && (strings.Contains(frame.Function, ".sessionFor.") || strings.Contains(frame.Function, ".withActivity.")) {
			gate.samples.Add(1)
			return context.WithValue(ctx, bonusFinalKey327{}, gate)
		}
		if !more {
			return ctx
		}
	}
}

type bonusTrace327 struct {
	head                                                                       [2]atomic.Pointer[pgx.TraceQueryStartData]
	headCalls                                                                  [2]atomic.Int64
	uses                                                                       [4]atomic.Pointer[pgx.TraceQueryStartData]
	useCalls                                                                   [4]atomic.Int64
	legacy                                                                     [3]atomic.Pointer[pgx.TraceQueryStartData]
	legacyCalls                                                                [3]atomic.Int64
	final                                                                      atomic.Pointer[bonusFinal327]
	touches                                                                    atomic.Int64
	taxHead                                                                    atomic.Int64
	whole, allowance, byAssignment, byRoster, withdrawals, allowPost, allowAll atomic.Int64
	baseQuery, allowanceQuery, grantQuery                                      atomic.Pointer[pgx.TraceQueryStartData]
	trace326
	chainQuery                                                                                         atomic.Pointer[pgx.TraceQueryStartData]
	chainReads, chainRows                                                                              atomic.Int64
	historyQuery                                                                                       atomic.Pointer[pgx.TraceQueryStartData]
	historyReads, historyRows, identities                                                              atomic.Int64
	predecessors                                                                                       atomic.Int64
	scopeQuery                                                                                         atomic.Pointer[pgx.TraceQueryStartData]
	feed                                                                                               atomic.Pointer[pgx.TraceQueryStartData]
	reads, sets, rows, tax, fee                                                                        atomic.Int64
	scopeWrites, scopeRows, scopeReads, scopeReceipts, monthly, periods, benefits, attendance, batches atomic.Int64
	posts, rosterRows                                                                                  atomic.Int64
}
type bonusFeed327 struct{}
type historyFeed327 struct{}
type chainFeed327 struct{}
type rosterFeed327 struct{}
type bonusStart327 struct {
	at         time.Time
	calls, sql int64
}

func (tr *bonusTrace327) begin() bonusStart327 {
	tr.touches.Store(0)
	tr.feed.Store(nil)
	tr.baseQuery.Store(nil)
	tr.grantQuery.Store(nil)
	tr.allowanceQuery.Store(nil)
	tr.allowPost.Store(0)
	tr.allowAll.Store(0)
	tr.whole.Store(0)
	tr.byAssignment.Store(0)
	tr.byRoster.Store(0)
	tr.allowance.Store(0)
	tr.withdrawals.Store(0)
	tr.scopeQuery.Store(nil)
	tr.historyQuery.Store(nil)
	tr.chainQuery.Store(nil)
	tr.chainReads.Store(0)
	tr.chainRows.Store(0)
	tr.historyReads.Store(0)
	tr.historyRows.Store(0)
	tr.identities.Store(0)
	tr.predecessors.Store(0)
	tr.reads.Store(0)
	tr.taxHead.Store(0)
	tr.rows.Store(0)
	tr.tax.Store(0)
	tr.fee.Store(0)
	tr.sets.Store(0)
	for _, counter := range []*atomic.Int64{&tr.scopeWrites, &tr.scopeRows, &tr.scopeReads, &tr.scopeReceipts, &tr.monthly, &tr.periods, &tr.benefits, &tr.attendance, &tr.batches, &tr.posts, &tr.rosterRows} {
		counter.Store(0)
	}
	return bonusStart327{time.Now(), tr.calls.Load(), tr.sql.Load()}
}

func (tr *bonusTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	for i, prefix := range []string{"SELECT EXISTS (SELECT FROM payroll.settlement_candidate c\n WHERE c.instance_id=$1 AND c.person_id=$2 AND c.period_id=$3", "SELECT coalesce(b.prior_tax_original::text"} {
		if strings.HasPrefix(q.SQL, prefix) {
			tr.head[i].Store(&pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)})
			tr.headCalls[i].Add(1)
		}
	}
	if strings.Contains(q.SQL, "b.authority_use_count") {
		n := -1
		switch {
		case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM tax.commitment "):
			n = 0
		case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM contribution.deduction "):
			n = 1
		case strings.HasSuffix(q.SQL, "ORDER BY ordinal DESC LIMIT 1") && strings.Contains(q.SQL, " FROM tax.assessment b "):
			n = 2
		case strings.HasSuffix(q.SQL, "ORDER BY ordinal DESC LIMIT 1") && strings.Contains(q.SQL, " FROM contribution.obligation b "):
			n = 3
		}
		if n >= 0 {
			tr.uses[n].Store(&pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)})
			tr.useCalls[n].Add(1)
		}
	}
	k := -1
	switch {
	case strings.HasPrefix(q.SQL, "SELECT\n EXISTS(SELECT FROM payroll.bonus_review_scope"):
		k = 0
	case strings.Contains(q.SQL, "b.authority_use_count") && strings.Contains(q.SQL, "tax.bonus_source"):
		k = 1
	case strings.Contains(q.SQL, "b.authority_use_count") && strings.Contains(q.SQL, "contribution.bonus_source"):
		k = 2
	}
	if k >= 0 {
		copyQ := pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)}
		tr.legacy[k].Store(&copyQ)
		tr.legacyCalls[k].Add(1)
	}
	ctx = tr.final.Load().mark(ctx, q.SQL)
	if strings.Contains(q.SQL, "UPDATE access.session SET last_seen_at=") {
		tr.touches.Add(1)
	}
	if tr.observeSQL(q.SQL, q.Args) {
		ctx = context.WithValue(ctx, rosterFeed327{}, true)
	}
	switch {
	case strings.HasPrefix(q.SQL, "WITH RECURSIVE chain AS (") && strings.Contains(q.SQL, "t.assignment_source::text FROM chain c"):
		q.Args = append([]any(nil), q.Args...)
		tr.chainQuery.Store(&q)
		tr.chainReads.Add(1)
		ctx = context.WithValue(ctx, chainFeed327{}, true)
	case strings.HasPrefix(q.SQL, "SELECT person_id FROM staffing.assignment WHERE instance_id=$1 AND id=$2"):
		tr.identities.Add(1)
	case strings.HasPrefix(q.SQL, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND person_id=$2 AND period_id=$3 AND id<>$4"):
		q.Args = append([]any(nil), q.Args...)
		tr.historyQuery.Store(&q)
		tr.historyReads.Add(1)
		ctx = context.WithValue(ctx, historyFeed327{}, true)
	case strings.HasPrefix(q.SQL, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND id=$2 AND person_id=$3 AND period_id=$4"):
		tr.predecessors.Add(1)
	case strings.Contains(q.SQL, "FROM payroll.bonus_review_scope o LEFT JOIN payroll.sealed_result r") && !strings.HasPrefix(q.SQL, "EXPLAIN"):
		q.Args = append([]any(nil), q.Args...)
		tr.scopeQuery.Store(&q)
	case strings.HasPrefix(q.SQL, "SELECT grant_id::text FROM payroll.bonus_consumption WHERE instance_id=$1 AND grant_id=ANY("):
		tr.withdrawals.Add(1)
	case strings.HasPrefix(q.SQL, "SELECT p.start_date::text,coalesce(p.until_date") && strings.Contains(q.SQL, "FROM compensation.award_period p "):
		q.Args = append([]any(nil), q.Args...)
		tr.baseQuery.Store(&q)
	case strings.HasPrefix(q.SQL, "WITH latest AS (") && strings.Contains(q.SQL, "(e).person_id=$4"):
		q.Args = append([]any(nil), q.Args...)
		tr.allowanceQuery.Store(&q)
		tr.allowance.Add(1)
	case strings.HasPrefix(q.SQL, "WITH latest AS (") && strings.Contains(q.SQL, "compensation.allowance_delivery_header(e)"):
		q.Args = append([]any(nil), q.Args...)
		tr.allowanceQuery.Store(&q)
		if q.Args[3] == "" {
			tr.allowAll.Add(1)
		} else {
			tr.allowPost.Add(1)
		}
	case strings.HasPrefix(q.SQL, "SELECT coalesce(r.fact,compensation.bonus_original_grant(g)) FROM"):
		q.Args = append([]any(nil), q.Args...)
		tr.grantQuery.Store(&q)
		if q.Args[1] == "" {
			tr.byRoster.Add(1)
		} else {
			tr.byAssignment.Add(1)
		}
	case strings.HasPrefix(q.SQL, "SELECT coalesce(r.fact,compensation.bonus_original_grant(g)),o.grant_id"):
		tr.reads.Add(1)
		q.Args = append([]any(nil), q.Args...)
		tr.feed.Store(&q)
		tr.grantQuery.Store(&q)
		ctx = context.WithValue(ctx, bonusFeed327{}, true)
	case strings.Contains(q.SQL, " FROM tax.assessment b WHERE instance_id=$1 AND person_id=$2 AND month=$3 AND NOT EXISTS"):
		tr.taxHead.Add(1)
	case strings.Contains(q.SQL, "FROM tax.bonus_source "):
		tr.tax.Add(1)
	case strings.Contains(q.SQL, "FROM contribution.bonus_source "):
		tr.fee.Add(1)
	case strings.HasPrefix(q.SQL, "SET LOCAL "):
		tr.sets.Add(int64(strings.Count(strings.TrimRight(q.SQL, "; "), ";")))
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}
func (tr *bonusTrace327) TraceQueryEnd(ctx context.Context, c *pgx.Conn, r pgx.TraceQueryEndData) {
	if gate, ok := ctx.Value(bonusFinalKey327{}).(*bonusFinal327); ok && r.Err == nil {
		select {
		case gate.seen <- time.Now():
		default:
		}
		time.Sleep(time.Until(gate.until.Add(20 * time.Millisecond)))
	}
	if ctx.Value(chainFeed327{}) != nil {
		tr.chainRows.Add(r.CommandTag.RowsAffected())
	}
	if ctx.Value(historyFeed327{}) != nil {
		tr.historyRows.Add(r.CommandTag.RowsAffected())
	}
	if ctx.Value(rosterFeed327{}) != nil {
		tr.rosterRows.Add(r.CommandTag.RowsAffected())
	}
	if ctx.Value(bonusFeed327{}) != nil {
		tr.rows.Add(r.CommandTag.RowsAffected())
	}
	tr.trace326.TraceQueryEnd(ctx, c, r)
}

func (tr *bonusTrace327) check(x *payrollCase, start bonusStart327, n int, prior bool) {
	t, h := x.t, x.f
	t.Helper()
	q := tr.feed.Load()
	t.Logf("核对清单 行数=%d 有原工资=%v 驱动=%d SQL=%d 取授予=%d 返回=%d 查签发件=%d/%d 含探针耗时=%v", n, prior, tr.calls.Load()-start.calls, tr.sql.Load()-start.sql+tr.sets.Load(), tr.reads.Load(), tr.rows.Load(), tr.tax.Load(), tr.fee.Load(), time.Since(start.at))
	if q == nil {
		t.Fatal("缺少人月授予查询")
	}
	n = h.scalar("SELECT count(*) FROM compensation.bonus_grant WHERE instance_id=$1 AND person_id=$2 AND effective_date>=$3 AND effective_date<$4", q.Args...)
	if tr.reads.Load() != 1 || tr.rows.Load() != int64(n) || tr.tax.Load() > 2 || tr.fee.Load() > 2 {
		t.Fatal("超出人月授予或原件查询上限")
	}
	for _, name := range []string{"bonus_grant", "bonus_grant_revision"} {
		limit := h.scalar("SELECT count(*) FROM compensation." + name)
		rows, e := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		_, visits, loops := planAccess326(t, rows, name)
		t.Log("授予访问", name, visits, "节点循环", loops, "表行", limit)
		if loops > max(1, n) {
			t.Fatal("授予探测超过人月授予笔数", name, loops, n)
		}
		if visits > float64(2*limit) {
			t.Fatal("授予访问超过本表两倍", name, visits, limit)
		}
	}
}

// Add a real second person's grant in the same month. Only the isolated
// account's base-pay scope is provisioned through the access test helper.
func (x *payrollCase) otherBonus327(policy planBody) *payrollCase {
	y := x.hireAt326(327, "2026-11-01", "")
	y.pay = "/api/v1/compensation/assignments/" + y.id + "/base-pay"
	y.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", y.f.instance, y.b.subject, y.id)
	root := "/api/v1/assignments/" + y.id
	term := y.b.call("GET", root+"?businessAt=2026-11-01", nil, "", 200)
	if term["state"].(planBody)["grade"] == nil {
		y.b.call("POST", root+"/grade-records", planBody{"businessDate": "2026-11-01", "expectedSourceVersion": term["sourceVersion"], "grade": y.grade, "notice": "第二位员工任用"}, f.NewID(), 200)
	}
	y.award("FIRST", "2026-11-01", "", nil)
	p := maps.Clone(policy)
	p["name"] = "同月其他人员专项"
	w := y.bonusWorkbook(p)
	for _, raw := range w.sheet()["lines"].([]any) {
		line := raw.(planBody)
		if line["personId"] != y.sample.person {
			continue
		}
		w.freeze(line, y.id)
		w.call(planBody{"action": "FUND", "amountCents": 100000, "reference": "同月无关人员"}, 200)
		in := planBody{"action": "RESERVE", "lineId": line["id"], "expectedRoster": 2, "amountCents": 100000, "reason": "其他人员"}
		w.call(in, 200)
		in["action"], in["expectedAllocation"] = "GRANT", 1
		w.call(in, 200)
		return y
	}
	x.t.Fatal("缺失同月无关授予")
	return nil
}

type copyReview327 struct{}

func (tr *bonusTrace327) TraceCopyFromStart(ctx context.Context, c *pgx.Conn, q pgx.TraceCopyFromStartData) context.Context {
	tr.calls.Add(1)
	tr.sql.Add(1)
	if len(q.TableName) == 2 && q.TableName[0] == "payroll" && q.TableName[1] == "bonus_review_scope" {
		tr.scopeWrites.Add(1)
		return context.WithValue(ctx, copyReview327{}, true)
	}
	return ctx
}
func (tr *bonusTrace327) TraceCopyFromEnd(ctx context.Context, c *pgx.Conn, q pgx.TraceCopyFromEndData) {
	if ctx.Value(copyReview327{}) != nil {
		tr.scopeRows.Add(q.CommandTag.RowsAffected())
	}
}
func (tr *bonusTrace327) TraceBatchStart(ctx context.Context, c *pgx.Conn, q pgx.TraceBatchStartData) context.Context {
	tr.batches.Add(1)
	return tr.trace326.TraceBatchStart(ctx, c, q)
}
func (tr *bonusTrace327) TraceBatchQuery(ctx context.Context, c *pgx.Conn, q pgx.TraceBatchQueryData) {
	if tr.observeSQL(q.SQL, q.Args) {
		tr.rosterRows.Add(q.CommandTag.RowsAffected())
	}
	tr.trace326.TraceBatchQuery(ctx, c, q)
}
func (tr *bonusTrace327) observeSQL(sql string, args []any) bool {
	if strings.Contains(sql, "FROM payroll.bonus_review_scope o LEFT JOIN payroll.sealed_result r") {
		tr.scopeReads.Add(1)
	}
	if strings.Contains(sql, "INSERT INTO payroll.settlement_receipt") && strings.Contains(sql, "FROM payroll.bonus_review_scope") {
		tr.scopeReceipts.Add(1)
	}
	if strings.Contains(sql, "FROM payroll.membership_period") && strings.Contains(sql, "lower(period * daterange") {
		tr.monthly.Add(1)
	}
	if strings.Contains(sql, "FROM compensation.award_period p ") {
		if len(args) == 4 && args[3] == "" {
			tr.whole.Add(1)
			return false
		}
		if strings.Contains(sql, "d.person_id=$4") {
			tr.periods.Add(1)
			return true
		}
		tr.posts.Add(1)
	}
	if strings.Contains(sql, "benefits.") {
		tr.benefits.Add(1)
	}
	if strings.Contains(sql, "worktime.") {
		tr.attendance.Add(1)
	}
	return false
}
func (d *bonusOffices327) checkScope(count int, action string, body planBody, key string) planBody {
	t := d.x.t
	t.Helper()
	tr := &d.trace
	start := tr.begin()
	before := tr.headCalls[0].Load() + tr.headCalls[1].Load()
	result := d.x.b.call("POST", d.x.term+"/settlement/"+action, body, key, 200)
	n := tr.scopeRows.Load()
	heads := tr.headCalls[0].Load() + tr.headCalls[1].Load() - before
	t.Log("受理原件核对", action, heads, "回执范围读取", tr.scopeReads.Load())
	if heads != 1 {
		t.Fatal("一次准备或确认只应核一次受理原件")
	}
	t.Logf("%d 笔仅组权 %s 驱动 %d SQL %d 读取分配 %d 原范围批写 %d 行 %d 回执计数 %d", count, action, tr.calls.Load()-start.calls, tr.sql.Load()-start.sql+tr.sets.Load(), tr.monthly.Load(), tr.scopeWrites.Load(), n, tr.scopeReceipts.Load())
	limit := int64(3)
	if action == "confirm" {
		limit = 2
	}
	if tr.monthly.Load() < 1 || tr.monthly.Load() > limit {
		t.Fatalf("月中分组分配读取次数 %d 超出范围 1~%d", tr.monthly.Load(), limit)
	}
	if tr.scopeWrites.Load() != 1 || n != 2 || tr.scopeReceipts.Load() != 1 || tr.scopeReads.Load() != 0 {
		t.Fatal("原范围写入次数或行数不符")
	}
	start = tr.begin()
	d.x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 200)
	t.Logf("%d 笔 %s 查回 驱动 %d SQL %d 原范围查询 %d", count, action, tr.calls.Load()-start.calls, tr.sql.Load()-start.sql+tr.sets.Load(), tr.scopeReads.Load())
	if tr.scopeReads.Load() != 1 || tr.scopeWrites.Load() != 0 {
		t.Fatal("查回重复取原范围或重写")
	}
	d.scopePlan(action)
	return result
}

func (d *bonusOffices327) scopePlan(action string) {
	t, h := d.x.t, d.x.f
	t.Helper()
	q := d.trace.scopeQuery.Load()
	if q == nil || len(q.Args) != 3 || q.Args[1] != action {
		t.Fatal("没有捕获原范围查询", action)
	}
	n := h.scalar("SELECT count(*) FROM payroll.bonus_review_scope WHERE instance_id=$1 AND source_kind=$2 AND source_id=$3", q.Args...)
	total := h.scalar("SELECT count(*) FROM payroll.bonus_review_scope")
	rows, err := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
	must(t, err)
	_, visits, loops := planAccess326(t, rows, "bonus_review_scope")
	t.Log("原范围", action, "访问", visits, "循环", loops, "所需", n, "全表", total)
	if n < 1 || action != "prepare" && n >= total || loops != 1 || visits < float64(n) || visits > float64(total) {
		t.Fatal("原范围明细访问异常")
	}
}

func (d *bonusOffices327) historyPlan(n int, id string) {
	t, h, tr := d.x.t, d.x.f, &d.trace
	t.Helper()
	for _, area := range []string{"payment", "cost"} {
		start := tr.begin()
		d.x.b.call("GET", "/api/v1/"+area+"/results/"+id, nil, "", 200)
		t.Logf("历次封存 %d 版 %s 驱动 %d SQL %d 历史查询 %d 行 %d 任职查人 %d", n, area, tr.calls.Load()-start.calls, tr.sql.Load()-start.sql+tr.sets.Load(), tr.historyReads.Load(), tr.historyRows.Load(), tr.identities.Load())
		q := tr.historyQuery.Load()
		if q == nil || tr.historyReads.Load() != 1 || tr.historyRows.Load() != int64(max(0, n-2)) || tr.identities.Load() < 1 || tr.identities.Load() > int64(min(n+1, 4)) {
			t.Fatal("履约历史读取超限")
		}
		total := h.scalar("SELECT count(*) FROM payroll.sealed_result")
		rows, err := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
		must(t, err)
		_, visits, loops := planAccess326(t, rows, "sealed_result")
		t.Log("历次封存含过滤", n, area, visits, "循环", loops, "表行", total)
		if loops != 1 || visits > float64(2*total) {
			t.Fatal("履约封存计划超限", visits, loops, total)
		}
	}
}

// Only the legacy compatibility cases have a published regular predecessor
// followed by a separate result. Reopen the real statement after sealing.
func (d *bonusOffices327) carriedPlan(period string, posts int, gross int64) {
	t, h, tr := d.x.t, d.x.f, &d.trace
	t.Helper()
	d.statement(d.x.term+"/settlement/bonus-statement", planBody{"periodId": period}, gross)
	q := tr.chainQuery.Load()
	t.Log("保留常规原岗", posts, "读取", tr.chainReads.Load(), "行", tr.chainRows.Load())
	if q == nil || tr.chainReads.Load() != 1 || tr.chainRows.Load() != int64(posts) {
		t.Fatal("没有一次返回全部常规原岗")
	}
	rows, err := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
	must(t, err)
	_, visits, loops := planAccess326(t, rows, "sealed_result")
	total := h.scalar("SELECT count(*) FROM payroll.sealed_result")
	t.Log("保留常规追溯", posts, "封存访问", visits, "循环", loops, "表行", total)
	if loops < 1 || visits > float64(2*total) {
		t.Fatal("单发追溯超出范围")
	}
}
