//go:build integration && accesscapacity

package bootstrap_test

import (
	"cmp"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type runMeasures331 struct {
	submit, complete               []time.Duration
	segment                        []time.Duration
	started, sent, checked, failed int
}

func timing331(t *testing.T, n int, entry string, all []time.Duration, initial int) {
	if len(all) == 0 {
		return
	}
	ordered := slices.Clone(all)
	if len(all) > initial {
		ordered = ordered[initial:]
	}
	slices.Sort(ordered)
	percentile := func(p int) time.Duration { return ordered[(len(ordered)*p+99)/100-1] }
	t.Logf("331 wall n=%d entry=%s count=%d first=%s repeat=%d P50=%s P95=%s maximum=%s", n, entry, len(all), all[0], len(ordered), percentile(50), percentile(95), slices.Max(all))
	switch entry {
	case "submit":
		if slices.Max(all) > 10*time.Second || percentile(95) > 3*time.Second {
			t.Error("任务受理超过原预算")
		}
	case "complete":
		if percentile(95) > time.Duration(3*n)*time.Second {
			t.Error("整组完成超过原预算")
		}
	}
}

func (s *sources331) runArm(t *testing.T, input planBody, m *runMeasures331) {
	n := len(s.staff)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	startCPU := cpu326()
	taskID := ""
	calculated := 0
	command := input
	var step planBody
	start := time.Now()
	for i := 0; i <= n; i++ {
		expected := 0
		if step != nil {
			expected = int(step["processing"].(float64))
		}
		if i == 0 {
			m.started++
		}
		m.sent++
		at := time.Now()
		status, out, err := s.actor.response("POST", groupTasks331, command, f.NewID())
		elapsed := time.Since(at)
		if err != nil || status != 200 {
			m.failed++
			t.Fatalf("331 n=%d 第 %d 步 %v status=%d code=%v err=%v", n, i, elapsed, status, out["code"], err)
		}
		if i == 0 {
			taskID = out["taskId"].(string)
			m.submit = append(m.submit, elapsed)
		} else {
			m.segment = append(m.segment, elapsed)
		}
		progress := int(out["calculated"].(float64)) - calculated
		if progress < min(1, expected) || progress > expected {
			m.failed++
			t.Fatalf("未按已领取的人数向前办理，领取 %d 已算增加 %d", expected, progress)
		}
		calculated += progress
		left := n - calculated
		processing := int(out["processing"].(float64))
		if !f.ValidID(taskID) || out["taskId"] != taskID || out["calculated"] != float64(calculated) || out["incomplete"] != float64(0) || out["waiting"] != float64(left-processing) || processing < 0 || processing > left || left > 0 && (processing == 0 || out["state"] != "RUNNING") || left == 0 && out["state"] != "DONE" {
			m.failed++
			t.Fatalf("331 %d 人第 %d 步状态或人数不符，已算 %v 待补 %v", n, i, out["calculated"], out["incomplete"])
		}
		m.checked++
		if left == 0 {
			duration := time.Since(start)
			runtime.ReadMemStats(&after)
			t.Logf("331 run n=%d arm=%d steps=%d submit=%s total=%s cpu_us=%d allocated=%d heap=%d", n, m.started, i, m.submit[len(m.submit)-1], duration, cpu326()-startCPU, after.TotalAlloc-before.TotalAlloc, after.HeapAlloc)
			s.checkAmounts(t, s.actor, input, nil)
			m.complete = append(m.complete, duration)
			return
		}
		if i%10 == 0 {
			t.Log("331", n, "受理或续算", i, "已算", calculated, "最后请求", elapsed)
		}
		step = out
		command = s.advance(input, out)
	}
	t.Fatal("未完成或未向前推进")
}

// Every measured run starts from its own copy of the same frozen roster.
// All registry, payroll, contribution and withholding inputs remain real.
// No pre-filled income proposal, assessment or payroll result is copied.
func (s *sources331) measureRuns(t *testing.T, repeats int) {
	x, n := s.primary, len(s.staff)
	*x.b = *x.f.login("admin", x.f.password)
	*s.actor = *x.f.login("statutory331", s.loginPassword)
	s.actor.client.Timeout = 22 * time.Second
	in := s.freeze()
	restore := func(tag string) {
		x.snapshot326(tag, true)
		*s.actor = *x.f.login("statutory331", s.loginPassword)
		s.actor.client.Timeout = 22 * time.Second
	}
	tag := "payroll331_" + strconv.Itoa(n)
	x.snapshot326(tag, false)
	// Use separate restored copies for first use, a warm-up, and the measured runs.
	var r, warm runMeasures331
	firstSegments := 1
	defer func() {
		t.Logf("331 tasks n=%d planned_runs=%d verified_runs=%d unsent_runs=%d requests=%d checked=%d failed=%d", n, repeats+1, len(r.complete), repeats+1-r.started, r.sent, r.checked, r.failed)
		t.Logf("331 runs n=%d started=%d unchecked=%d warm_started=%d warm_verified=%d warm_sent=%d warm_checked=%d warm_failed=%d", n, r.started, r.started-len(r.complete)-r.failed, warm.started, len(warm.complete), warm.sent, warm.checked, warm.failed)
		timing331(t, n, "submit", r.submit, 1)
		timing331(t, n, "advance", r.segment, firstSegments)
		timing331(t, n, "complete", r.complete, 1)
	}()
	for arm := 0; arm <= repeats+1; arm++ {
		if arm > 0 {
			restore(tag)
		}
		if arm == 1 {
			t.Log("331 预热开始", n)
			s.runArm(t, in, &warm)
			t.Log("331 预热结束", n)
			continue
		}
		s.runArm(t, in, &r)
		if arm == 0 {
			firstSegments = len(r.segment)
		}
	}
	restore(tag)
	wait := sync.OnceValues(x.observeWaits326())
	defer wait()
	task := s.step(in, nil, "start")
	s.inspectSegment(t, in, task)
	samples, waiting := wait()
	t.Logf("331 diagnostic n=%d wait=%d samples=%d", n, waiting, samples)
	restore(tag)
	// A second diagnostic on a fresh copy captures actual query plans on
	// this tier. No plan instrumentation is active for ordinary timings.
	inspect := s.traceReads()
	s.actor.call("GET", s.path+"&evaluations=true", nil, "", 200)
	claim := s.actor.call("POST", groupTasks331, in, f.NewID(), 200)
	advanced := s.actor.call("POST", groupTasks331, s.advance(in, claim), f.NewID(), 200)
	if advanced["calculated"].(float64) < 1 {
		t.Fatal("诊断没有已算原件")
	}
	s.actor.call("GET", s.path+"&revision="+in["revision"].(string), nil, "", 200)
	inspect()
	restore(tag)
	if t.Failed() {
		t.FailNow()
	}
}

func TestGroupPayrollCapacity331(t *testing.T) {
	limit, e := strconv.Atoi(cmp.Or(os.Getenv("CHNHCM_GROUP_RUN_CAPACITY"), "100"))
	if e != nil || !slices.Contains(groupScales327(), limit) {
		t.Fatal("请指定 327 计划的一个人数档")
	}
	repeats, e := strconv.Atoi(cmp.Or(os.Getenv("CHNHCM_GROUP_RUN_REPEATS"), "3"))
	if e != nil || repeats < 1 {
		t.Fatal("至少复测一次")
	}
	start := time.Now()
	b := roster331(t, 100)
	b.primary.f.runtime.StopDraftCleanupForCapacity()
	s := b.setup()
	offset := 0
	for _, n := range groupScales327() {
		if n > limit {
			return
		}
		if offset > 0 {
			*s.primary.b = *s.primary.f.login("admin", s.primary.f.password)
			s.extend(n)
			s.grantStaff(offset)
		}
		for i := offset; i < n; i++ {
			x := s.staff[i]
			if i%50 == 0 {
				*s.actor = *x.f.login("statutory331", s.loginPassword)
				*x.b = *x.f.login("admin", x.f.password)
			}
			if i%100 != 0 {
				x.award("FIRST", "2025-01-01", "20000", nil)
			}
			s.enroll(x)
			s.opening(x)
			if (i+1)%10 == 0 {
				t.Log(fmt.Sprintf("331 准备资料 %d / %d 已用 %v", i+1, n, time.Since(start)))
			}
		}
		// Exercise the small-table plans chosen after statistics are current.
		// Fixture preparation is outside both the clocks and plan tracing.
		for _, table := range []string{"ledger", "opening", "withholding_scope", "source_record", "ledger_entry"} {
			s.primary.f.exec("ANALYZE tax." + table)
		}
		s.measureRuns(t, repeats)
		offset = n
	}
}

// Exercise both independent missing items on separate physical copies.
// The third copy is complete. A dropped response and re-login in each arm
// must leave already committed trials and evaluations untouched.
func TestGroupGap331(t *testing.T) {
	n := 100
	if os.Getenv("CHNHCM_GROUP_GAP_SMALL") == "1" {
		n = 3
	}
	start := time.Now()
	b := roster331(t, n)
	x := b.primary
	x.f.runtime.StopDraftCleanupForCapacity()
	s := b.setup()
	last := s.staff[n-1]
	for i, w := range s.staff {
		if i > 0 && i < n-1 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		if i < n-1 {
			s.enroll(w)
		}
		s.opening(w)
		if (i+1)%10 == 0 {
			t.Log("331 已备共同资料", i+1, time.Since(start))
		}
	}
	*x.b = *x.f.login("admin", x.f.password)
	*b.actor = *x.f.login("statutory331", s.loginPassword)
	in := s.freeze()
	x.snapshot326("gap331", false)
	for i, issue := range []string{"核对本期工资核定、来源和试算", "请从参缴业务核对本期义务和缴付", ""} {
		if i > 0 {
			x.snapshot326("gap331", true)
		}
		*x.b = *x.f.login("admin", x.f.password)
		*b.actor = *x.f.login("statutory331", s.loginPassword)
		s.actor.client.Timeout = 22 * time.Second
		if i != 0 {
			last.award("FIRST", "2025-01-01", "20000", nil)
		}
		if i != 1 {
			s.enroll(last)
		}
		missing := map[string]string{}
		if issue != "" {
			missing[last.sample.person] = issue
		}
		task := s.step(in, nil, "start")
		key := f.NewID()
		first := s.advance(in, task)
		_ = s.actor.call("POST", groupTasks331, first, key, 200)
		*b.actor = *x.f.login("statutory331", s.loginPassword)
		task = s.actor.call("POST", groupTasks331, first, key, 200)
		if task["state"] == "RUNNING" {
			old := s.advance(in, task)
			task = s.step(in, task, "pause")
			if task["processing"] != float64(0) || task["state"] != "PAUSED" {
				t.Fatal("已提交一段后暂停未归还待处理人员")
			}
			task = s.step(in, task, "resume")
			s.actor.call("POST", groupTasks331, old, f.NewID(), 409)
			if i == 0 {
				x.snapshot326("cancel331", false)
				x.b.call("POST", roster328, planBody{"action": "cancel", "periodId": s.period, "groupId": in["groupId"], "payerId": in["payerId"], "expectedVersion": in["revision"]}, f.NewID(), 200)
				before := x.f.scalar("SELECT count(*) FROM payroll.group_attempt")
				s.actor.call("POST", groupTasks331, s.advance(in, task), f.NewID(), 409)
				if before != x.f.scalar("SELECT count(*) FROM payroll.group_attempt") {
					t.Fatal("取消后迟交写入结果")
				}
				x.snapshot326("cancel331", true)
			}
		} else if n == 100 {
			t.Fatal("百人未分段，未覆盖中断样本")
		}
		for j := 0; j < n && task["state"] == "RUNNING"; j++ {
			task = s.actor.call("POST", groupTasks331, s.advance(in, task), f.NewID(), 200)
		}
		got := s.checkAmounts(t, s.actor, in, missing)
		count := n - len(missing)
		if x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n ||
			x.f.scalar("SELECT count(*) FROM payroll.trial") != count+1 ||
			x.f.scalar("SELECT count(*) FROM payroll.income_proposal") != count ||
			x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != count {
			t.Fatal("重送、恢复或待补写入了额外记录")
		}
		t.Logf("331 gap=%d verified=%d calculated=%d pending=%d elapsed=%s", i, len(got), count, len(missing), time.Since(start))
	}
}
