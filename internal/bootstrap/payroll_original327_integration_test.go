//go:build integration

package bootstrap_test

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"

	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type originalCalls327 struct {
	trace326
	rounds, activity atomic.Int64
	sample           *pgx.TraceQueryStartData
	marker           string
}

func (m *originalCalls327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.Contains(q.SQL, "UPDATE access.session SET last_seen_at=") {
		m.activity.Add(1)
	}
	if m.sample == nil && strings.Contains(q.SQL, m.marker) && strings.HasPrefix(strings.TrimSpace(q.SQL), "SELECT") {
		q.Args = append([]any(nil), q.Args...)
		m.sample = &q
	}
	return m.trace326.TraceQueryStart(ctx, c, q)
}

// Each read has its own transaction, with the same actual clerk and
// immutable reference as the HTTP test. Ignore connections and EXPLAIN.
func measureOriginal327(b *browser, path, sep string) {
	db := b.f
	t, ctx := db.t, db.ctx
	t.Helper()
	m := &originalCalls327{}
	var label string
	for k, v := range map[string]string{
		"/balance-definitions/":      "FROM payroll.balance_definition d WHERE d.instance_id",
		"/opening-balances/":         "FROM payroll.balance_batch b WHERE b.instance_id",
		"/contribution/policies/":    "FROM contribution.source_record r WHERE",
		"/tax/registrations/":        "FROM tax.source_record r JOIN tax.withholding_scope",
		"/tax/recognitions/":         "FROM tax.ledger_entry WHERE instance_id",
		"/tax/assignments/":          "FROM tax.regular_assessment a JOIN tax.assessment b",
		"/contribution/assignments/": "FROM contribution.obligation b WHERE",
	} {
		if strings.Contains(path, k) {
			label, m.marker = k, v
			break
		}
	}
	if label == "" {
		t.Fatal("未分类的原件读取", path)
	}
	cfg := db.runtime.Pool.Config()
	cfg.MinConns, cfg.MaxConns = 0, 1
	cfg.ConnConfig.Tracer = m
	countExchanges327(cfg.ConnConfig, &m.rounds)
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(t, e)
	defer pool.Close()
	must(t, pool.Ping(ctx))
	mux := bootstrap.RegularMeasuredMux(db.runtime, pool)
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	// Both passive paths use a pre-established connection. Bound each
	// separately, including the second check, without timing the host.
	type budget struct{ calls, sql int64 }
	limit := map[string]budget{
		"/balance-definitions/":      {19, 19},
		"/opening-balances/":         {60, 66},
		"/contribution/policies/":    {24, 24},
		"/tax/registrations/":        {20, 20},
		"/tax/recognitions/":         {421, 430},
		"/tax/assignments/":          {19, 19},
		"/contribution/assignments/": {87, 87},
	}[label]
	var warmCalls, warmSQL int64
	for i, method := range []string{"GET", "GET", "HEAD"} {
		mode := "true"
		if i == 0 {
			mode = "false"
		}
		req := httptest.NewRequest(method, path+sep+"passive="+mode, nil)
		for _, cookie := range b.client.Jar.Cookies(origin) {
			req.AddCookie(cookie)
		}
		req.Header.Set("X-CHNHCM-Request-ID", f.NewID())
		rec := httptest.NewRecorder()
		calls, sql, save := m.calls.Load(), m.sql.Load(), m.save.Load()
		m.rounds.Store(0)
		m.activity.Store(0)
		m.txTime.Store(0)
		m.sample = nil
		mux.ServeHTTP(rec, req)
		calls, sql, save = m.calls.Load()-calls, m.sql.Load()-sql, m.save.Load()-save
		t.Log("原件查回计量、被动、驱动、语句、往返、保存点、记活、事务微秒", label, method, mode, calls, sql, m.rounds.Load(), save, m.activity.Load(), m.txTime.Load()/1000)
		if rec.Code != 200 || calls < 1 || m.rounds.Load() < 1 || i == 0 && m.activity.Load() != 1 || i != 0 && m.activity.Load() != 0 {
			t.Errorf("%s %s 被动 %s 原件或记活异常 %d", label, method, mode, rec.Code)
		}
		if i > 0 && (calls > limit.calls || sql > limit.sql || save != 0 || m.rounds.Load() > limit.sql+1) {
			t.Error("被动确版读取超过预算", label, method, calls, sql, save, m.rounds.Load())
		}
		if i == 1 {
			warmCalls, warmSQL = calls, sql
		}
		if i == 2 && (calls != warmCalls || sql != warmSQL) {
			t.Error("被动两种读取开销不一致", label)
		}
	}
	if m.sample == nil {
		t.Error("未记录确版查询", label)
		return
	}
	q := *m.sample
	rows, e := pool.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	plan := taxPlan327(t, rows)
	t.Log("原件查回计划", label, plan.total, plan.scans)
	if len(plan.scans) == 0 {
		t.Error("无原件表访问", label)
	}
	for _, scan := range plan.scans {
		if scan.Loops > 1 || scan.Visited > 8 {
			t.Error("单笔确版定位重复或扩读", label, scan)
		}
	}
}
