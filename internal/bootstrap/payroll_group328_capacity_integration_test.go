//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// Full HTTP workflows on a separately created database. Setup time is
// logged separately. Use the ordinary CI test for the non-time-based caps.
func TestGroupRosterCapacity328(t *testing.T) {
	limit := 2000
	if os.Getenv("CHNHCM_GROUP_ROSTER_CAPACITY") != "" {
		limit = capacity332(t, "CHNHCM_GROUP_ROSTER_CAPACITY")
	}
	start := time.Now()
	x := jointPayrollNamed(t, "合成人员0001")
	x.f.runtime.StopDraftCleanupForCapacity()
	g := x.group326("G1")
	period := x.memberCalendar(g, "2025-07", "2025-07-25", "当月发薪", "")["periodId"].(string)
	path := roster328 + "?periodId=" + period + "&payerId=" + x.sample.entity + "&groupId=" + g["id"].(string)
	const first = "2025-01-01"
	x.membership(g, first, "主岗", "")
	side := x.additionalGradedPost(first, x.grade)
	side.membership(g, first, "兼岗", "")
	staff := []*payrollCase{x}
	extra := map[string]*payrollCase{x.sample.person: side}
	admin := x.b
	// The ordinary fixture aborts at ten seconds. Let the client observe
	// a late response, keeping the independent read and write limits below.
	admin.client.Timeout = 22 * time.Second
	m := x.periodClerkFor("合成人员0001")
	read := m.payrollRole("组内查阅", "payroll.read")
	m.issue326(read, g)
	m.employment326(side)
	makeClerk := func(name string, group bool) *queryManager {
		id := m.create(name, x.sample.bu, m.password)
		q := &queryManager{m.managementFixture, id, m.enterprise, m.owner, x.f.login(name, m.password)}
		if group {
			q.issue326(read, g)
		}
		return q
	}
	empty := makeClerk("no-post", true)
	denied := makeClerk("no-pay", false)
	for _, n := range groupScales327() {
		if n > limit {
			return
		}
		for len(staff) < n {
			i := len(staff) + 1
			if i%100 == 0 {
				*admin = *x.f.login("admin", x.f.password)
				admin.client.Timeout = 22 * time.Second
				t.Log("造数", i, "耗时", time.Since(start))
			}
			y := x.hire326(i)
			y.membership(g, first, "主岗", "")
			if i%100 == 1 {
				// One additional job per complete block of a hundred.
				a := y.additionalGradedPost(first, x.grade)
				a.membership(g, first, "兼岗", "")
				extra[y.sample.person] = a
			}
			if i <= 20 {
				m.employment326(y)
			}
			staff = append(staff, y)
		}
		*m.root = *x.f.login("query-security", m.password)
		*m.clerk = *x.f.login("query-clerk", m.password)
		*empty.clerk = *x.f.login("no-post", m.password)
		*denied.clerk = *x.f.login("no-pay", m.password)
		sorted := slices.Clone(staff)
		sort326(sorted)
		last := makeClerk(fmt.Sprintf("last%d", n), true)
		last.employment326(sorted[n-1])
		lastJobs := 1
		if side := extra[sorted[n-1].sample.person]; side != nil {
			last.employment326(side)
			lastJobs++
		}
		for _, clerk := range []*browser{m.clerk, empty.clerk, last.clerk, denied.clerk} {
			clerk.client.Timeout = 22 * time.Second
		}
		x.f.exec("ANALYZE")
		const planned = 12 + 4*5 + 1 + 12 + 5 + 1 + 2
		freezeKey := f.NewID()
		sent, verified, failed := 0, 0, 0
		sample := func(title string, b *browser, method, url string, body planBody, want int, check func(planBody) bool, limit time.Duration, count int) (last planBody) {

			times := []time.Duration{}
			cpu := cpu326()
			for i := 0; i < count; i++ {
				key := ""
				if method == "POST" {
					key = freezeKey
				}
				sent++
				before := time.Now()
				status, r, e := b.response(method, url, body, key)
				d := time.Since(before)
				ok := e == nil && status == want && check(r)
				if ok {
					verified++
					last = r
				}
				if !ok || d > limit {
					failed++
					t.Errorf("n=%d %s sample=%d status=%d code=%v time=%s correct=%t", n, title, i, status, r["code"], d, ok)
				}
				if ok {
					times = append(times, d)
				}
			}
			if len(times) > 0 {
				cold := times[0]
				warm := times
				if len(times) > 2 {
					warm = slices.Clone(times[2:])
				}
				slices.Sort(warm)
				t.Logf("328 wall n=%d entry=%s sent=%d verified=%d initial=%s repeat=%d P50=%s P95=%s maximum=%s cpu_us=%d", n, title, count, len(times), cold, len(warm), warm[(len(warm)-1)/2], warm[(len(warm)*95-1)/100], slices.Max(times), cpu326()-cpu)
			}
			return last
		}
		matches := func(count, posts int, full bool) func(planBody) bool {
			return func(r planBody) bool {
				rows, ok := r["members"].([]any)
				if ok && !full && count == 20 {
					want := map[string]bool{}
					for _, y := range staff[:20] {
						want[y.sample.person] = true
					}
					for _, row := range rows {
						delete(want, row.(planBody)["personId"].(string))
					}
					if len(want) != 0 {
						return false
					}
				}
				return ok && len(rows) == min(count, 20) && r["visible"] == float64(count) && r["assignments"] == float64(posts) && (full || r["current"] == nil && r["preview"] == nil && r["versions"] == nil && r["changes"] == nil)
			}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		stop := x.observeWaits326()
		const maxRead = 10 * time.Second
		preview := sample("preview", admin, "GET", path, nil, 200, matches(n, n+n/100, true), maxRead, 12)
		sample("first20", m.clerk, "GET", path, nil, 200, matches(20, 21, false), maxRead, 5)
		sample("last", last.clerk, "GET", path, nil, 200, func(r planBody) bool {
			return matches(1, lastJobs, false)(r) && r["members"].([]any)[0].(planBody)["personId"] == sorted[n-1].sample.person
		}, maxRead, 5)
		sample("noPost", empty.clerk, "GET", path, nil, 200, matches(0, 0, false), maxRead, 5)
		sample("denied", denied.clerk, "GET", path, nil, 403, func(r planBody) bool { return r["members"] == nil }, maxRead, 5)
		body := planBody{"periodId": period, "groupId": g["id"], "payerId": x.sample.entity, "action": "freeze", "preview": preview["preview"]}
		if preview["current"] != nil {
			body["expectedVersion"] = preview["current"]
		}
		if preview != nil {
			frozen := sample("freeze", admin, "POST", roster328, maps.Clone(body), 200, func(r planBody) bool { return r["revision"] != nil && !r["cancelled"].(bool) }, 15*time.Second, 1)
			if frozen != nil {
				original := path + "&revision=" + frozen["revision"].(string)
				sample("original", admin, "GET", original, nil, 200, matches(n, n+n/100, true), maxRead, 12)
				sample("original20", m.clerk, "GET", original, nil, 200, matches(20, 21, false), maxRead, 5)
				sample("replay", admin, "POST", roster328, maps.Clone(body), 200, func(r planBody) bool { return reflect.DeepEqual(r, frozen) }, 15*time.Second, 1)
				// Release the two sessions together. One can see the whole
				// original and the other can only see twenty current people.
				type check struct {
					label  string
					client *browser
					path   string
					valid  func(planBody) bool
				}
				type result struct {
					label   string
					correct bool
					d       time.Duration
				}
				gate := make(chan struct{})
				out := make(chan result, 2)
				for _, c := range []check{{"original", admin, original, matches(n, n+n/100, true)}, {"first20", m.clerk, path, matches(20, 21, false)}} {
					sent++
					go func() {
						<-gate
						now := time.Now()
						status, r, e := c.client.response("GET", c.path, nil, "")
						out <- result{c.label, status == 200 && e == nil && c.valid(r), time.Since(now)}
					}()
				}
				close(gate)
				for range 2 {
					r := <-out
					if r.correct {
						verified++
					}
					t.Logf("328 parallel n=%d entry=%s correct=%t wall=%v", n, r.label, r.correct, r.d)
					if !r.correct || r.d > maxRead {
						failed++
						t.Errorf("并发读取错误或超过时限 %v", r)
					}
				}
			}
		}
		if sent != planned {
			t.Errorf("实发 %d，预定 %d", sent, planned)
		}
		samples, waiting := stop()
		runtime.ReadMemStats(&after)
		t.Logf("328 memory n=%d allocated=%d heap=%d", n, after.TotalAlloc-before.TotalAlloc, after.HeapAlloc)
		t.Logf("328 totals n=%d planned=%d sent=%d verified=%d failure=%d unsent=%d samples=%d wait=%d", n, planned, sent, verified, failed, planned-sent, samples, waiting)
		x.plan328(path, n, n+n/100, n+n/100, false)
	}
}
