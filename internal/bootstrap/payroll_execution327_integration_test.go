//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
)

// A fresh integration database is used for this test. Keep the original
// physical rows, constraints and linked allocations untouched. Simulate an
// unreadable link one at a time in the application's SELECT path.
func (x *payrollCase) checkBlockedExecution327(state, result, candidate, month, earlier string) {
	t, h := x.t, x.f
	t.Helper()
	if !f.ValidID(result) || !f.ValidID(candidate) {
		t.Fatal("缺封存号")
	}
	parts := []string{"封存", "准备", "两件", "缺承诺"}
	if earlier != "" {
		if !f.ValidID(earlier) || h.scalar("SELECT count(*) FROM tax.promise c JOIN tax.ledger_entry e ON e.commitment_id=c.id WHERE c.id=$1 AND c.result_id<>$2", earlier, result) != 1 {
			t.Fatal("缺早月真实已确认承诺")
		}
		parts = []string{"串承诺"}
	}
	for _, part := range parts {
		t.Run(state+part, func(t *testing.T) {
			hide := func(table, col, key string) {
				t.Helper()
				sql := "ALTER TABLE payroll." + table + " RENAME TO hold327_" + table + "; CREATE VIEW payroll." + table + " AS SELECT * FROM payroll.hold327_" + table + " WHERE " + col + "<>'" + key + "'::uuid; GRANT SELECT ON payroll." + table + " TO chnhcm_app"
				h.exec(sql)
				t.Cleanup(func() {
					h.exec("DROP VIEW payroll." + table + "; ALTER TABLE payroll.hold327_" + table + " RENAME TO " + table)
				})
				if h.scalar("SELECT count(*) FROM payroll."+table+" WHERE "+col+"=$1", key) != 0 || h.scalar("SELECT count(*) FROM payroll.hold327_"+table+" WHERE "+col+"=$1", key) != 1 {
					t.Fatal("故障未生效")
				}
			}
			code := "M10_CONFLICT"
			if part == "缺承诺" || part == "串承诺" {
				wrong, found := earlier, 1
				if wrong == "" {
					code = "M11_PENDING"
					wrong, found = f.NewID(), 0
				}
				h.exec("ALTER TABLE payroll.regular_seal RENAME TO hold327_regular_seal; CREATE VIEW payroll.regular_seal AS SELECT instance_id,result_id,proposal_id,CASE WHEN result_id='" + result + "'::uuid THEN '" + wrong + "'::uuid ELSE commitment_id END AS commitment_id,recorded_at FROM payroll.hold327_regular_seal; GRANT SELECT ON payroll.regular_seal TO chnhcm_app")
				t.Cleanup(func() {
					h.exec("DROP VIEW payroll.regular_seal; ALTER TABLE payroll.hold327_regular_seal RENAME TO regular_seal")
				})
				if h.scalar("SELECT count(*) FROM payroll.regular_seal WHERE result_id=$1 AND commitment_id=$2", result, wrong) != 1 || h.scalar("SELECT count(*) FROM tax.promise WHERE id=$1", wrong) != found {
					t.Fatal("未遮挡原承诺")
				}
			} else {
				if part != "准备" {
					hide("regular_seal", "result_id", result)
				}
				if part != "封存" {
					hide("regular_candidate", "candidate_id", candidate)
				}
			}
			for _, item := range []struct {
				path string
				in   planBody
			}{
				{payrollAPI + "/results/" + result + "/publish", planBody{}},
				{"/api/v1/payment/results/" + result, planBody{"action": "prepare"}},
				{"/api/v1/cost/results/" + result, planBody{"action": "prepare", "postingMonth": month}},
			} {
				before := executionRows327(h)
				activity := sessionTimes326(x.b)
				status, v, e := x.b.response("POST", item.path, item.in, f.NewID())
				must(t, e)
				t.Log(state, part, item.path, status, v["code"], "执行记录净增", executionRows327(h)-before)
				if status != 409 || v["code"] != code || sessionTimes326(x.b) != activity || executionRows327(h) != before || v["id"] != nil {
					t.Error("原件不全仍执行、计活或未命中预期核证", code)
				}
			}
		})
		if t.Failed() {
			t.FailNow()
		}
	}
}
func executionRows327(h *fixture) int {
	return h.scalar(`SELECT (SELECT count(*) FROM payroll.payslip)+(SELECT count(*) FROM payroll.settlement_receipt)
 +(SELECT count(*) FROM payment.attempt)+(SELECT count(*) FROM payment.command_receipt)+(SELECT count(*) FROM payment.observation)
 +(SELECT count(*) FROM cost.journal)+(SELECT count(*) FROM cost.posting_receipt)+(SELECT count(*) FROM cost.command_receipt)
 +(SELECT count(*) FROM payment.settlement_inbox)+(SELECT count(*) FROM payment.settlement_payee)
 +(SELECT count(*) FROM cost.settlement_inbox)+(SELECT count(*) FROM cost.settlement_amount)
 +(SELECT count(*) FROM payroll.settlement_outbox)`)
}

type executionTrace327 struct {
	trace326
	active  atomic.Bool
	queries [2]atomic.Pointer[pgx.TraceQueryStartData]
	reads   [2]atomic.Int64
}

func (tr *executionTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if tr.active.Load() {
		idx := -1
		switch {
		case strings.Contains(q.SQL, "LEFT JOIN payroll.regular_seal s") && strings.Contains(q.SQL, "LEFT JOIN payroll.regular_candidate c"):
			idx = 0
		case strings.Contains(q.SQL, "JOIN LATERAL (SELECT member_id,planned_date FROM tax.regular_assessment") && strings.Contains(q.SQL, "LEFT JOIN tax.promise_release"):
			idx = 1
		}
		if idx >= 0 {
			q.Args = append([]any(nil), q.Args...)
			tr.queries[idx].Store(&q)
			tr.reads[idx].Add(1)
		}
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

func (tr *executionTrace327) check(x *payrollCase, posts int, result, promise string) {
	tr.active.Store(false)
	t, h := x.t, x.f
	t.Helper()
	t.Log("付款新办岗数、关联及承诺读取", posts, tr.reads[0].Load(), tr.reads[1].Load())
	cfg := h.runtime.Pool.Config().ConnConfig
	rounds := departmentProbe327(cfg, nil)
	probe := &trace326{}
	cfg.Tracer = probe
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	for i, required := range [][]string{
		{"sealed_result", "regular_candidate", "regular_seal", "income_proposal", "regular_reversal"},
		{"promise", "regular_assessment", "ledger_entry", "promise_release"},
	} {
		q := tr.queries[i].Load()
		if q == nil || q.Args[1] != []string{result, promise}[i] || tr.reads[i].Load() > []int64{1, 2}[i] {
			t.Fatal("新付款原件查询缺失、错件或放大", i)
		}
		rows, e := conn.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		seen := map[string]float64{}
		_, _, loops := measurePlan326(t, rows, required[0], nil, seen)
		t.Log("执行原件", posts, i, seen)
		if loops != 1 || seen[required[0]] != 1 {
			t.Fatal("主原件定位超限", required[0], loops, seen)
		}
		for _, tab := range required {
			if n, ok := seen[tab]; !ok || n > 1 {
				t.Fatal("关联未取或超限", tab, seen)
			}
		}
	}
	for pass := 0; pass < 2; pass++ {
		rounds.Store(0)
		calls, sql := probe.calls.Load(), probe.sql.Load()
		for i := range tr.queries {
			q := tr.queries[i].Load()
			rows, e := conn.Query(h.ctx, q.SQL, q.Args...)
			must(t, e)
			if !rows.Next() || rows.Next() {
				t.Fatal("执行原件应唯一", i)
			}
			must(t, rows.Err())
		}
		calls, sql = probe.calls.Load()-calls, probe.sql.Load()-sql
		t.Log("执行关联及原承诺，岗、轮、驱动、SQL、往返", posts, pass, calls, sql, rounds.Load())
		if calls != 2 || sql != 2 || pass == 1 && rounds.Load() != 2 {
			t.Fatal("执行原件调用超限")
		}
	}
}

func TestRegularExecutionChange327(t *testing.T) {
	for _, v := range []struct {
		name   string
		sample regularJointSample
	}{
		{"政策", jointTaxCorrection327}, {"身份", jointIdentityCorrection327}, {"撤回", jointWithdrawal327},
	} {
		t.Run(v.name, func(t *testing.T) { runRegularPayrollJoint(t, v.sample) })
	}
}
func (x *payrollCase) changedExecution327(result, month string) {
	t, h := x.t, x.f
	t.Helper()
	for _, item := range []struct {
		path string
		in   planBody
	}{
		{payrollAPI + "/results/" + result + "/publish", planBody{}},
		{"/api/v1/payment/results/" + result, planBody{"action": "prepare"}},
		{"/api/v1/cost/results/" + result, planBody{"action": "prepare", "postingMonth": month}},
	} {
		before, seen := executionRows327(h), sessionTimes326(x.b)
		status, row, err := x.b.response("POST", item.path, item.in, f.NewID())
		must(t, err)
		t.Log("失效后新办", item.path, status, row["code"], "执行记录净增", executionRows327(h)-before)
		if status != 409 || row["code"] != "M11_ADOPTION_CHANGED" || row["id"] != nil || executionRows327(h) != before || sessionTimes326(x.b) != seen {
			t.Error("失效后新办未按原承诺拒绝", row["code"])
		}
	}
}
