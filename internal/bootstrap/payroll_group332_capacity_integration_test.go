//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Both recalculation and sealing start from the same unsealed, complete
// payroll. Every copy used in a timed run is a private test database.
func fixture332(t *testing.T, n int) *sources331 {
	v := roster331(t, n)
	v.primary.f.runtime.StopDraftCleanupForCapacity()
	s := v.setup()
	for i, x := range v.staff {
		if i%50 == 0 {
			s.login332()
		}
		if i%100 != 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		s.opening(x)
	}
	return s
}
func (s *sources331) login332() {
	x := s.primary
	*x.b = *x.f.login("admin", x.f.password)
	*s.actor = *x.f.login("statutory331", s.loginPassword)
	// The server's own deadlines are unchanged. Measure its reply even
	// when the browser would have needed a receipt lookup.
	s.actor.client.Timeout = 22 * time.Second
}
func (s *sources331) computed332(t *testing.T) (planBody, map[string]string) {
	s.login332()
	in := s.freeze()
	s.runArm(t, in, &runMeasures331{})
	before := s.checkAmounts(t, s.actor, in, nil)
	if len(before) != len(s.staff) {
		t.Fatal("基准人数不符")
	}
	return in, before
}
func groupScales327() []int { return []int{100, 500, 1000, 2000, 5000, 10000} }

func capacity332(t *testing.T, setting string) int {
	t.Helper()
	value := os.Getenv(setting)
	if value == "" {
		t.Skip("仅在隔离容量验证时执行")
	}
	n, e := strconv.Atoi(value)
	if e != nil || !slices.Contains(groupScales327(), n) {
		t.Fatal("请指定 327 计划的一个人数档")
	}
	return n
}

type commands332 struct{ sent, checked, failed int }

func (r *commands332) call(t *testing.T, actor *browser, method, path string, in planBody) planBody {
	t.Helper()
	key := ""
	var body any
	if method == "POST" {
		key = f.NewID()
		body = in
	}
	r.sent++
	code, v, e := actor.response(method, path, body, key)
	if e != nil || code != 200 {
		r.failed++
		t.Fatal("容量请求未成功", method, path, code, v["code"], e)
	}
	return v
}

func (s *sources331) series332(t *testing.T, label string, budget time.Duration, run func(*commands332), verify func()) {
	t.Helper()
	x, n := s.primary, len(s.staff)
	name := "measure" + label
	x.snapshot326(name, false)
	var actual []time.Duration
	var measured, warm, diagnostic seriesCounts327
	defer func() {
		measured.report(t, label, n, "normal", 4)
		warm.report(t, label, n, "warm", 1)
		diagnostic.report(t, label, n, "diagnostic", 1)
		if len(actual) != 4 {
			return
		}
		normal := slices.Sorted(slices.Values(actual[1:]))
		t.Logf("%s n=%d first=%s P50=%s P95=%s max=%s budget=%s", label, n, actual[0], normal[1], normal[2], slices.Max(actual), budget)
		if normal[2] > budget {
			t.Error("常规运行 P95 超过预算", label)
		}
	}()
	for arm := 0; arm < 5; arm++ {
		if arm != 0 {
			x.snapshot326(name, true)
		}
		s.login332()
		measure := func(counts *seriesCounts327, runArm func(*commands332)) time.Duration {
			track := new(commands332)
			defer counts.finish(track)
			var a, b runtime.MemStats
			runtime.ReadMemStats(&a)
			cpu, start := cpu326(), time.Now()
			runArm(track)
			duration := time.Since(start)
			used := cpu326() - cpu
			runtime.ReadMemStats(&b)
			t.Logf("%s n=%d arm=%d warm=%t time=%s cpu_us=%d allocated=%d heap=%d", label, n, arm, arm == 1, duration, used, b.TotalAlloc-a.TotalAlloc, b.HeapAlloc)
			verify()
			if track.sent != track.checked {
				t.Fatal("仍有未核的响应")
			}
			counts.verified += track.checked
			return duration
		}
		if arm == 1 {
			measure(&warm, run)
		} else {
			actual = append(actual, measure(&measured, run))
		}
	}
	x.snapshot326(name, true)
	s.login332()
	r := new(commands332)
	defer diagnostic.finish(r)
	s.diagnose332(t, label, run, r)
	verify()
	if r.sent != r.checked {
		t.Fatal("诊断仍有未核的响应")
	}
	diagnostic.verified += r.checked
}
func (s *sources331) observe332(t *testing.T, label string, run func(*commands332)) {
	s.diagnose332(t, label, run, new(commands332))
}

type seriesCounts327 struct{ started, sent, verified, failed int }

func (v *seriesCounts327) finish(r *commands332) {
	if r.sent > 0 {
		v.started++
	}
	v.sent += r.sent
	v.failed += r.failed
}
func (v *seriesCounts327) report(t *testing.T, label string, n int, kind string, planned int) {
	t.Logf("%s n=%d phase=%s planned=%d runs=%d unsent=%d requests=%d verified=%d failed=%d unchecked=%d", label, n, kind, planned, v.started, planned-v.started, v.sent, v.verified, v.failed, v.sent-v.verified-v.failed)
}

func (s *sources331) diagnose332(t *testing.T, label string, run func(*commands332), r *commands332) {
	x := s.primary
	tr := newChangesProfile332()
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.Pool
	cfg := original.Config()
	cfg.ConnConfig.Tracer = tr
	countExchanges327(cfg.ConnConfig, &tr.wire)
	pool, e := pgxpool.NewWithConfig(x.f.ctx, cfg)
	must(t, e)
	defer pool.Close()
	store.Pool = pool
	defer func() { store.Pool = original }()
	finish := func() {}
	if label == "seal334" {
		tr.sealStartDay = x.f.scalar(policyDay327)
		finish = sync.OnceFunc(s.lockProfile327(t, 250*time.Millisecond))
		defer finish()
	}
	wait := sync.OnceValues(x.observeWaits326())
	defer wait()
	start := time.Now()
	run(r)
	elapsed := time.Since(start)
	finish()
	if label == "seal334" && tr.wire.Load() > int64(452*len(s.staff)+500) {
		t.Error("封存往返超限", tr.wire.Load())
	}
	samples, waiting := wait()
	tr.reconcile(t, false)
	s.plans332(t, original, tr, label)
	t.Logf("%s diag n=%d elapsed=%s requests=%d checked=%d sql=%d calls=%d wire=%d saves=%d releases=%d rollback=%d tx_us=%d pool=%d wait=%s lock_samples=%d waiting=%d", label, len(s.staff), elapsed, r.sent, r.checked, tr.sql.Load(), tr.calls.Load(), tr.wire.Load(), tr.save.Load(), tr.release.Load(), tr.drop.Load(), tr.txTime.Load()/1000, pool.Stat().TotalConns(), pool.Stat().EmptyAcquireWaitTime(), samples, waiting)
}

func (s *sources331) adjust332(t *testing.T, k int) map[string]bool {
	n, x := len(s.staff), s.primary
	changed := map[string]bool{}
	if k == n {
		var rev string
		must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT revision::text FROM payroll.mapping
 WHERE instance_id=$1 AND purpose='BASE_PAY' AND effective_date='1900-01-01' ORDER BY ordinal DESC LIMIT 1`, x.f.instance).Scan(&rev))
		if next := x.mapping(1, rev); next["revision"] == rev {
			t.Fatal("全组同额改版未产生新原件")
		}
		for _, p := range s.staff {
			changed[p.sample.person] = true
		}
	} else {
		for i, member := range s.staff {
			if k == 1 && i == 22 || k == n*4/10 && i%100 >= 20 && i%100 < 60 {
				if len(changed)%50 == 0 {
					*x.b = *x.f.login("admin", x.f.password)
				}
				member.award("ADJUST", "2025-07-01", "20100", nil)
				changed[member.sample.person] = true
			}
		}
	}
	if len(changed) != k {
		t.Fatal("独立预期人数有误")
	}
	return changed
}
func (s *sources331) verify332(t *testing.T, in planBody, before map[string]string, changed map[string]bool) {
	n, k := len(s.staff), len(changed)
	seen := map[string]bool{}
	for page := 1; page <= (n+19)/20; page++ {
		all := s.actor.call("GET", s.path+"&page="+strconv.Itoa(page), nil, "", 200)
		for _, raw := range all["members"].([]any) {
			m := raw.(planBody)
			id := m["personId"].(string)
			o := m["outcome"].(planBody)
			actual, _ := o["attempt"].(string)
			if !f.ValidID(actual) || before[id] == "" || seen[id] || changed[id] != (before[id] != actual) || o["state"] != "CALCULATED" {
				t.Fatal("重算范围不符或原号被误替换")
			}
			seen[id] = true
			amount := o["amounts"].(planBody)
			d := 0
			if changed[id] && k != n {
				d = 1
			}
			for key, want := range map[string]int{"grossCents": 2000000 + d*10000, "personalCents": 155000, "taxCents": 40350 + d*300, "netCents": 1804650 + d*9700} {
				if amount[key] != float64(want) {
					t.Fatal("重算金额错误", key)
				}
			}
		}
	}
	if len(seen) != n {
		t.Fatal("核算结果缺人")
	}
	db := s.primary.f
	for table, want := range map[string]int{"payroll.group_attempt": n + k, "payroll.group_change": k, "payroll.income_proposal": n + k, "tax.regular_assessment": n + k, "payroll.group_adoption": n, "payroll.sealed_result": 0, "payroll.trial": n + n/100 + k + k/n*(n/100)} {
		if db.scalar("SELECT count(*) FROM "+table) != want {
			t.Fatal("件数错误", table, want)
		}
	}
	s.impact(in, 0)
}

func TestGroupCapacity332(t *testing.T) {
	n := capacity332(t, "CHNHCM_GROUP_IMPACT_CAPACITY")
	s := fixture332(t, n)
	in, before := s.computed332(t)
	x := s.primary
	x.snapshot326("computed332", false)
	for i, k := range []int{0, 1, n * 4 / 10, n} {
		if i > 0 {
			x.snapshot326("computed332", true)
			s.login332()
		}
		changed := s.adjust332(t, k)
		s.series332(t, fmt.Sprintf("impact%d", k), time.Duration(10+3*k)*time.Second, func(r *commands332) {
			review := r.call(t, s.actor, "GET", s.path+"&checkChanges=true", nil)
			impact := review["impact"].(planBody)
			if impact["count"] != float64(k) {
				t.Fatal("影响人数不符", k, impact["count"])
			}
			r.checked++
			if k == 0 {
				return
			}
			cmd := s.advance(in, review["task"].(planBody))
			cmd["proof"] = impact["proof"]
			cmd["action"] = "changes"
			task := r.call(t, s.actor, "POST", groupTasks331, cmd)
			if task["processing"] != float64(min(k, 20)) || task["calculated"] != float64(n-k) {
				t.Fatal("领取人数不符")
			}
			r.checked++
			for i := 0; i < k && task["state"] == "RUNNING"; i++ {
				next := r.call(t, s.actor, "POST", groupTasks331, s.advance(in, task))
				delta := next["calculated"].(float64) - task["calculated"].(float64)
				if delta < 1 || delta > task["processing"].(float64) || next["taskId"] != task["taskId"] || next["step"] == task["step"] {
					t.Fatal("没有按人推进")
				}
				task = next
				r.checked++
			}
			if task["state"] != "DONE" || task["calculated"] != float64(n) || task["incomplete"] != float64(0) {
				t.Fatal("未完成重算")
			}
		}, func() { s.verify332(t, in, before, changed) })
	}
}
