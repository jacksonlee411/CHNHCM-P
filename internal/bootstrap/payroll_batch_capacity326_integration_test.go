//go:build integration && accesscapacity

package bootstrap_test

import (
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// The current batch command computes two appointments for one employee.
// Do not extrapolate this measurement to a pay-group run.
func TestPayrollBatchCapacity326(t *testing.T) {
	const day = "2026-11-01"
	x := newPayrollNamed(t, "MONTH", "合成双岗试算")
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	side.award("FIRST", day, "2200", nil)
	x.mapping(1, "")
	period := x.period("2026-11", "CALENDAR")
	side.membership(x.group, day, "兼岗同组", "")
	m := x.newPeriodClerk()
	for _, purpose := range []string{"employment", "basepay.history"} {
		m.grant(m.role(purpose, "enterprise", m.enterprise), side.id, "duty", nil)
	}
	reader := m.payrollRole("联算查阅", "payroll.read")
	writer := m.payrollRole("联算办理", "payroll.run")
	m.groupDuty(reader, nil, x.group)
	run := m.groupDuty(writer, nil, x.group)
	ids := []string{x.id, side.id}
	slices.Sort(ids)
	input := planBody{"periodId": period, "assignments": ids}
	const route = payrollAPI + "/trial-batches"
	counts := func() [2]int {
		return [2]int{x.f.scalar("SELECT count(*) FROM payroll.trial"), x.f.scalar("SELECT count(*) FROM payroll.trial_batch")}
	}
	before := counts()
	firstKey := f.NewID()
	want := map[string]string{x.id: "8000.00", side.id: "2200.00"}
	var original []string
	for _, op := range []string{"submit", "repeat", "read"} {
		var ms []float64
		var total float64
		groupStart := time.Now()
		for i := 0; i <= 10; i++ {
			if i > 0 {
				time.Sleep(100 * time.Millisecond)
			}
			method, path, key, body := "POST", route, firstKey, any(input)
			if op == "submit" && i > 0 {
				key = f.NewID()
			}
			if op == "read" {
				method, path, key, body = "GET", route+"/"+firstKey, "", nil
			}
			var a, b runtime.MemStats
			runtime.ReadMemStats(&a)
			startCPU := cpu326()
			start := time.Now()
			var timing responseTiming
			code, out, err := m.clerk.responseTimed(method, path, body, key, &timing)
			cpu := cpu326() - startCPU
			runtime.ReadMemStats(&b)
			if err != nil || code != 200 {
				t.Fatalf("operation=%s index=%d http=%d code=%v elapsed=%s unsent=%d err=%v", op, i, code, out["code"], time.Since(start), 10-i, err)
			}
			elapsed := float64(timing.body.Sub(start).Microseconds()) / 1000
			rows := out["trials"].([]any)
			if len(rows) != 2 || out["submissionId"] != firstKey && op != "submit" || op == "submit" && out["submissionId"] != key {
				t.Fatal("试算回执错误", op)
			}
			var versions []string
			for j, row := range rows {
				v := row.(planBody)
				if v["assignmentId"] != ids[j] || v["gross"] != want[ids[j]] {
					t.Fatal("联算任职或应发额错误", op)
				}
				versions = append(versions, v["id"].(string))
			}
			if op == "submit" && i == 0 {
				original = versions
			}
			if op != "submit" && !slices.Equal(original, versions) {
				t.Fatal("重送或查回产生新版本")
			}
			if op == "submit" {
				before[0] += 2
				before[1]++
			}
			if counts() != before {
				t.Fatal("试算原件或批回执增量错误", op)
			}
			t.Logf("operation=%s sample=%d ms=%.3f cpu_us=%d alloc_B=%d", op, i, elapsed, cpu, b.TotalAlloc-a.TotalAlloc)
			if i > 0 {
				ms = append(ms, elapsed)
				total += elapsed
			}
		}
		span := time.Since(groupStart)
		slices.Sort(ms)
		q := func(v float64) float64 { return ms[int(math.Ceil(v*float64(len(ms))))-1] }
		t.Logf("operation=%s ok=11 p50=%.3f p95=%.3f p99=%.3f service_rps=%.3f elapsed_ms=%.3f rps=%.3f", op, q(.50), q(.95), q(.99), 10000/total, span.Seconds()*1000, 11/span.Seconds())
	}
	m.revoke(run)
	m.clerk.call("POST", route, input, firstKey, 403)
	m.clerk.call("GET", route+"/"+firstKey, nil, "", 200)
	var cut time.Time
	ctx := x.f.ctx
	must(t, x.f.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&cut))
	grant := m.groupDuty(writer, &cut, x.group)
	holder, e := x.f.runtime.Pool.Begin(ctx)
	must(t, e)
	defer holder.Rollback(ctx)
	must(t, dbtx.Lock(dbtx.With(ctx, holder), "base-pay/term/"+x.f.instance+"/"+ids[0]))
	key := f.NewID()
	done := make(chan jointReply, 1)
	start := time.Now()
	go func() {
		status, body, err := m.clerk.response("POST", route, input, key)
		done <- jointReply{status, body, err}
	}()
	payBlocked321(x, holder.Conn().PgConn().PID())
	waitForStoredGrantExpiry(t, x.f, holder, grant)
	must(t, holder.Commit(ctx))
	payResponse321(t, done, 403)
	t.Log("expired after lock wait", time.Since(start))
	m.clerk.call("GET", route+"/"+key, nil, "", 404)
	if counts() != before {
		t.Fatal("拒绝或到期仍有写入")
	}
	m.groupDuty(writer, nil, x.group)
	m.clerk.call("POST", route, input, key, 200)
	before[0] += 2
	before[1]++
	if counts() != before {
		t.Fatal("重新获得授权后新增不符")
	}
}
