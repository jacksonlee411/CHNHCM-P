//go:build integration && accesscapacity

package bootstrap_test

import (
	"context"
	"fmt"
	"maps"
	"math"
	"net/http/httptrace"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func cpu326() int64 {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		panic(err)
	}
	return (usage.Utime.Nano() + usage.Stime.Nano()) / 1000
}

// Freeze only the synthetic database created in this test. Every arm is
// opened on a separate physical copy. Keep old arms in the disposable
// container so no live database is dropped, and never flush shared caches.
func (x *payrollCase) snapshot326(name string, restore bool) {
	t, ctx := x.t, x.f.ctx
	cfg := x.f.admin.Config()
	if x.f.container == nil || cfg.ConnConfig.Database != "chnhcm" {
		t.Fatal("requires a fresh fixture")
	}
	for _, pool := range []*pgxpool.Pool{x.f.admin, x.f.runtime.Pool, x.f.runtime.Payroll.(*paydb.Store).Pool} {
		deadline := time.Now().Add(3 * time.Second)
		for pool.Stat().AcquiredConns() != 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if pool.Stat().AcquiredConns() != 0 {
			t.Fatal("measurement still in progress")
		}
		pool.Reset()
	}
	cfg.ConnConfig.Database = "postgres"
	ctl, e := pgxpool.NewWithConfig(ctx, cfg)
	must(t, e)
	defer ctl.Close()
	template := pgx.Identifier{"d326_" + name}.Sanitize()
	if !restore {
		_, e = ctl.Exec(ctx, "CREATE DATABASE "+template+" TEMPLATE chnhcm")
		must(t, e)
		return
	}
	_, e = ctl.Exec(ctx, "ALTER DATABASE chnhcm RENAME TO "+pgx.Identifier{"used_" + f.NewID()}.Sanitize())
	must(t, e)
	_, e = ctl.Exec(ctx, "CREATE DATABASE chnhcm TEMPLATE "+template)
	must(t, e)
}

// Position is the unfiltered person UUID order of the candidate query,
// independent of display names, hire sequence and authorization results.
func place326(staff []*payrollCase, variant string) ([]*payrollCase, int) {
	sorted := slices.Clone(staff)
	sort326(sorted)
	n := len(sorted)
	east, west := []*payrollCase{}, []*payrollCase{}
	for pos, y := range sorted {
		show := pos < 20
		switch variant {
		case "last":
			show = pos >= n-20
		case "sparse":
			show = pos == n-1
		case "first":
			show = pos == 0
		case "spaced":
			show = (pos+1)%(n/20) == 0
		case "pages":
			show = pos < 20 || pos == n-1
		}
		if show {
			east = append(east, y)
		} else {
			west = append(west, y)
		}
	}
	return append(east, west...), len(east)
}

// Each measured arm starts with an independent login, workspace and payer
// selection. No warm-up person query runs on the measurement copy.
func (m *queryManager) enter326(payer string) {
	m.clerk = m.login("query-clerk", m.password)
	m.clerk.client.Timeout = 120 * time.Second
	if m.clerk.call("GET", payrollAPI+"/workspace", nil, "", 200)["capabilities"].(planBody)["payroll.accumulator.read"].(planBody)["allowed"] != true {
		m.t.Fatal("工作区不可进入")
	}
	payers := m.clerk.call("GET", payrollAPI+"/choices?purpose=payer&businessAt="+may326+"&page=1", nil, "", 200)["items"].([]any)
	if len(payers) != 1 || payers[0].(planBody)["id"] != payer {
		m.t.Fatal("主体候选与授权不符")
	}
}

// Optional observer, separate from timed requests. Counters are cluster
// statistics for the isolated database, not statements attributed to a user.
type reads326 struct{ scan, index int64 }

func (x *payrollCase) counters326() map[string]reads326 {
	rows, err := x.f.admin.Query(x.f.ctx, "SELECT schemaname||'.'||relname,coalesce(seq_tup_read,0),coalesce(idx_tup_fetch,0) FROM pg_stat_user_tables")
	must(x.t, err)
	defer rows.Close()
	all := map[string]reads326{}
	for rows.Next() {
		var name string
		var v reads326
		must(x.t, rows.Scan(&name, &v.scan, &v.index))
		all[name] = v
	}
	must(x.t, rows.Err())
	return all
}
func (x *payrollCase) observeWaits326() func() (int, int) {
	ctx, cancel := context.WithCancel(x.f.ctx)
	done := make(chan struct{})
	samples, waiting := 0, 0
	go func() {
		defer close(done)
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var hit bool
				err := x.f.admin.QueryRow(x.f.ctx, "SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname=current_database() AND usename='chnhcm_api' AND wait_event_type='Lock')").Scan(&hit)
				if err != nil {
					x.t.Error(err)
					return
				}
				samples++
				if hit {
					waiting++
				}
			}
		}
	}()
	return func() (int, int) { cancel(); <-done; return samples, waiting }
}
func TestAccessCapacity326(t *testing.T) {
	n, e := strconv.Atoi(os.Getenv("D326_CANDIDATES"))
	if e != nil || !slices.Contains([]int{20, 84, 1000, 2000, 10000}, n) {
		t.Fatal("set D326_CANDIDATES to 20, 84, 1000, 2000 or 10000")
	}
	mode, variant := os.Getenv("D326_DENIAL"), os.Getenv("D326_VARIANT")
	if mode != "employment" && mode != "balance" && mode != "both" {
		t.Fatal("set D326_DENIAL to employment, balance or both")
	}
	if variant != "" && variant != "base" && n == 20 {
		t.Fatal("variants require at least 84 candidates")
	}
	variants := strings.Split(variant, ",")
	for _, v := range variants {
		if !slices.Contains([]string{"", "base", "history", "tenure", "layers", "roles", "sparse", "pages", "posts", "first", "spaced", "last"}, v) || v == "spaced" && n != 1000 {
			t.Fatal("invalid distribution", v)
		}
	}
	start := time.Now()
	x := jointPayrollNamed(t, "合成人员0000")
	x.f.runtime.StopDraftCleanupForCapacity()
	east, west := x.group326("EAST"), x.group326("WEST")
	people := []*payrollCase{x}
	numbers := map[string]int{x.sample.person: 0}
	for i := 1; i < n; i++ {
		y := x.hire326(i)
		numbers[y.sample.person] = i
		people = append(people, y)
		if i%20 == 19 {
			t.Logf("prepared=%d elapsed=%s", i+1, time.Since(start))
		}
	}
	// Fix one population before creating either payroll state. Templates
	// are restricted to this testcontainer. No grant or result is cached.
	x.snapshot326("staff", false)
	for idx, variant := range variants {
		if idx != 0 {
			x.snapshot326("staff", true)
			*x.b = *x.f.login("admin", x.f.password)
		}
		if variant == "" {
			variant = "base"
		}
		staff, want := place326(people, variant)
		fixed := variant != "base"
		var revisions []string
		for pos, y := range staff {
			g, day := east, may326
			if pos >= want || variant == "pages" && pos == 20 {
				g = west
				if !fixed {
					day = "2025-06-01"
				}
			}
			revisions = append(revisions, y.membership(g, day, "合成归组", "")["revision"].(string))
		}
		prefix := "case" + strconv.Itoa(idx)
		m := staff[0].periodClerkFor(fmt.Sprintf("合成人员%04d", numbers[staff[0].sample.person]))
		names := map[string]string{}
		for pos, y := range staff[:want] {
			if pos > 0 && variant != "layers" {
				m.employment326(y)
			}
			m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','directory.read',ARRAY['name','number'],ARRAY[$4::uuid],NULL,NULL,NULL,NULL,false,NULL,NULL,NULL)", m.instance, m.account, f.NewID(), y.sample.person)
			var number string
			must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT number FROM personnel.person WHERE instance_id=$1 AND person_id=$2", m.instance, y.sample.person).Scan(&number))
			names[y.sample.person] = fmt.Sprintf("合成人员%04d %s · 主岗", numbers[y.sample.person], number)
		}
		read := m.payrollRole("查阅工资", "payroll.read")
		m.issue326(read, east)
		m.issue326(read, west)
		m.issue326(m.payrollRole("东组累计", "payroll.accumulator.read"), east)
		var team string
		if variant == "layers" {
			// The first employee has the clerk's original directed grant.
			// Everyone else in the visible group relies on the department.
			deps := x.departments326()
			team = deps[2]
			x.moveTo326(staff[:want], deps[1], "2025-03-01")
			role := m.role("employment", "assignment_population", m.instance)
			scope := &a.PayScope{Departments: []a.ScopeValue{{ID: deps[1], Children: true}}, PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}}
			m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)
		}
		common := maps.Clone(names)
		x.snapshot326(prefix+"A", false)
		switch variant {
		case "layers":
			x.moveTo326(staff[:want], team, "2025-04-01")
		case "pages":
			staff[20].membership(east, may326, "末位改入东组", revisions[20])
		case "history", "tenure":
			if variant == "tenure" {
				x.moveHistory326(staff)
			}
			for i, y := range staff {
				group := west
				if i < want {
					group = east
				}
				revision := y.membership(group, "2025-04-01", "四月原段", revisions[i])
				if variant == "tenure" && (i == 0 || i == len(staff)-1) {
					for month := 11; month >= 1; month-- {
						from := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -month, 0)
						revision = y.membership(group, from.Format(time.DateOnly), "历史分段", revision["revision"].(string))
					}
				}
			}
		case "posts":
			// Each admitted employee has one more active post on the final day.
			// Their second group is a distinct, fully authorized attribution.
			extra := x.group326("SUPPORT")
			m.issue326(read, extra)
			m.issue326(m.payrollRole("兼岗累计", "payroll.accumulator.read"), extra)
			const day = "2025-05-31"
			for _, y := range staff[:want] {
				path := "/api/v1/assignments/" + y.id
				state := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
				post := x.b.call("POST", path+"/additional-assignments", planBody{"expectedSourceVersion": state["sourceVersion"], "from": day, "parallel": false, "job": x.sample.job, "department": x.sample.dep, "notice": "合成跨组兼岗"}, f.NewID(), 200)
				side := *y
				side.id = post["assignment"].(string)
				side.term = payrollAPI + "/assignments/" + side.id
				side.membership(extra, day, "兼岗另组", "")
				m.employment326(&side)
				// The selector names the first assignment in stable key order.
				if side.id < y.id {
					names[y.sample.person] = strings.TrimSuffix(names[y.sample.person], "主岗") + "兼岗 1"
				}
			}
		case "roles":
			end := time.Now().Add(3 * time.Hour)
			for i := range 64 {
				cmd := firstRole(a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}, "worktime.attendance", "quantity", "")
				cmd.Version.Name = fmt.Sprintf("独立出勤职责%02d", i)
				role := m.cmd(m.root, cmd, 200)["target"].(string)
				grant := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}
				if i%2 == 1 {
					grant.Source = "proxy"
					grant.Until = &end
				}
				m.cmd(m.root, grant, 200)
			}
		case "base":
			for i, y := range staff[want:] {
				y.membership(west, may326, "西组开始日", revisions[i+want])
			}
		}
		x.snapshot326(prefix+"B", false)
		for _, denial := range []string{"employment", "balance"} {
			if mode != "both" && mode != denial {
				continue
			}
			arms := []string{prefix + "A", prefix + "B"}
			if denial == "balance" {
				terms, grants := []string{}, []string{}
				for _, y := range staff[want:] {
					terms = append(terms, y.id)
					grants = append(grants, f.NewID())
				}
				for i, arm := range arms {
					x.snapshot326(arm, true)
					// One list of original keys for both physical copies.
					m.exec("SELECT access.import_query_grant($1,$2,k,'migration','employment.read',ARRAY['arrangement','basis'],NULL,NULL,NULL,term,NULL,false,NULL,NULL,NULL) FROM unnest($3::uuid[],$4::uuid[]) AS assigned(k,term)", m.instance, m.account, grants, terms)
					arms[i] += "extra"
					x.snapshot326(arms[i], false)
				}
			}
			t.Run(variant+"/"+denial, func(t *testing.T) {
				// The server is shared only by these sequential subtests.
				parent := x.f.t
				x.f.t, x.t = t, t
				defer func() { x.f.t, x.t = parent, parent }()
				payer := x.sample.entity
				selection := func(index int) []*payrollCase {
					if variant == "pages" && index == 0 {
						return staff[:20]
					}
					return staff[:want]
				}
				// Freeze the denominator before prechecks. Each action reads
				// the first page and every expected next page in order.
				order := []int{0, 1, 1, 0}
				if n == 20 || variant == "sparse" || variant == "first" || variant == "last" || variant == "spaced" {
					order = order[:2]
				}
				flag := os.Getenv("D326_OBSERVE")
				groups := []bool{flag == "1"}
				if flag == "both" {
					groups = []bool{false, true}
				}
				size := func(index int) int {
					if index == 0 && !fixed {
						return want
					}
					return n
				}
				series := map[bool]*series326{}
				for _, observe := range groups {
					totals := new(series326)
					for _, index := range order {
						totals.planned += 11 * ((len(selection(index)) + 19) / 20)
					}
					series[observe] = totals
					defer func() {
						t.Logf("series variant=%s mode=%s observed=%t planned=%d attempted=%d correct=%d failed=%d verified=%d unsent=%d", variant, denial, observe, totals.planned, totals.sent, totals.correct, totals.sent-totals.correct, totals.verified, totals.planned-totals.sent)
					}()
				}
				// Capture checksums and inspect candidate counts on discarded
				// copies. The measurement copies only get the normal login,
				// workspace and payer requests before the first page.
				var original [2]map[string]string
				for i, arm := range arms {
					x.snapshot326(arm, true)
					m.enter326(payer)
					verifyArm326(t, m, n, size(i), want, i, variant)
					original[i] = x.ledger("")
					visible := selection(i)
					t.Log("precheck", arm, "visible", len(visible))
					func() {
						defer func() {
							if !maps.Equal(original[i], x.ledger("")) {
								t.Fatal("等价核对改写了工资事实")
							}
							t.Log("precheck", arm, "business_delta=0")
						}()
						m.comparePopulation326(x, payer, visible...)
					}()
					t.Log("equivalence", i, "complete")
				}
				for round, index := range order {
					for _, observe := range groups {
						x.snapshot326(arms[index], true)
						labels := names
						if index == 0 {
							labels = common
						}
						var observer *trace326
						stop := func() {}
						if observe {
							observer = new(trace326)
							stop = x.observe326(observer)
						}
						func() {
							defer stop()
							m.enter326(payer)
							visible := selection(index)
							x.measure326(t, m, denial, variant, round, size(index), visible, labels, observer, original[index], series[observe])
							series[observe].verified += 11 * ((len(visible) + 19) / 20)
							if observe && index == 1 && round == 1 {
								x.explainRoster326(t, m, observer, size(index))
							}
						}()
					}
				}
			})
		}
	}
}

func (x *payrollCase) departments326() []string {
	b := x.b
	policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2024-01-01"}}, f.NewID(), 200)
	deps := []string{x.sample.dep}
	for _, code := range []string{"DISTRICT326", "TEAM326"} {
		row := departmentCreateBody(code, x.sample.bu)
		row["effectiveDate"], row["parentDepartmentId"] = "2024-01-01", deps[len(deps)-1]
		deps = append(deps, b.call("POST", "/api/v1/departments", row, f.NewID(), 201)["departmentId"].(string))
	}

	return deps
}
func (x *payrollCase) moveTo326(staff []*payrollCase, department, day string) {
	for _, y := range staff {
		path := "/api/v1/assignments/" + y.id
		head := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)["sourceVersion"]
		x.b.call("POST", path+"/transfers", planBody{"expectedSourceVersion": head, "businessDate": day, "department": department, "job": x.sample.job, "notice": "部门调动"}, f.NewID(), 200)
	}
}

// The first admitted and last excluded employees each move every month
// for a year before the selected month.
func (x *payrollCase) moveHistory326(staff []*payrollCase) {
	deps := x.departments326()
	for _, y := range []*payrollCase{staff[0], staff[len(staff)-1]} {
		for k := range 12 {
			day := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC).AddDate(0, k, 0).Format(time.DateOnly)
			x.moveTo326([]*payrollCase{y}, deps[1+k%2], day)
		}
	}
}

func verifyArm326(t *testing.T, m *queryManager, n, count, want, index int, variant string) {
	t.Helper()
	if got := m.scalar("SELECT count(DISTINCT person_id) FROM payroll.membership_period WHERE instance_id=$1 AND purpose='REGULAR' AND period && daterange('2025-05-01','2025-06-01','[)')", m.instance); got != count {
		t.Fatalf("expected %d candidates got %d", count, got)
	}
	if variant == "layers" {
		if got := m.scalar("SELECT count(*) FROM staffing.employment_action WHERE instance_id=$1 AND kind='Transfer'", m.instance); got != want*(index+1) {
			t.Fatal("部门调动数量", got)
		}
		if got := m.scalar("SELECT count(*) FROM access.query_permission WHERE instance_id=$1 AND principal_id=$2 AND action='employment.read' AND assignment_id IS NOT NULL", m.instance, m.account); got != 1 && got != 1+n-want {
			t.Fatal("定向任职授权数", got)
		}
	}
	if variant == "history" || variant == "tenure" || variant == "posts" || variant == "roles" {
		extra := index == 1
		if variant == "history" || variant == "tenure" {
			if variant == "tenure" {
				moves := m.scalar("SELECT count(*) FROM staffing.employment_action WHERE instance_id=$1 AND kind='Transfer'", m.instance)
				old := m.scalar("SELECT count(*) FROM payroll.membership_period WHERE instance_id=$1 AND purpose='REGULAR' AND lower(period)<'2025-04-01'", m.instance)
				if extra && (moves != 24 || old != 22) || !extra && (moves != 0 || old != 0) {
					t.Fatal("历史调动和早期归组分段", moves, old)
				}
			}
			if got := m.scalar("SELECT count(*) FROM payroll.membership_period WHERE instance_id=$1 AND purpose='REGULAR' AND period @> '2025-04-01'::date", m.instance); extra && got != n || !extra && got != 0 {
				t.Fatal("earlier assignments", got)
			}
		} else if variant == "posts" {
			expected := count
			if extra {
				expected += want
			}
			if got := m.scalar("SELECT count(DISTINCT assignment_id) FROM payroll.membership_period WHERE instance_id=$1 AND purpose='REGULAR' AND period @> '2025-05-31'::date", m.instance); got != expected {
				t.Fatal("主兼岗归组数量", got, expected)
			}
		} else {
			if got := m.scalar("select count(*) from access.bound_permission where instance_id=$1 and principal_id=$2 and action='worktime.attendance'", m.instance, m.account); extra && got != 64 || !extra && got != 0 {
				t.Fatal("unrelated duties", got)
			}
		}
	}
}

// correct counts individual responses. verified counts only complete
// series that have also passed the business table comparison.
type series326 struct{ planned, sent, correct, verified int }

// PostgreSQL and process counters are only active in the observation
// series. Time the response through the last byte; decode and verify after
// that point. HTTP response timing is taken from the same monotonic clock.
func (x *payrollCase) measure326(t *testing.T, m *queryManager, mode, variant string, round, count int, visible []*payrollCase, names map[string]string, observer *trace326, before map[string]string, totals *series326) {
	want := len(visible)
	payer := x.sample.entity
	pages := (want + 19) / 20
	var finish func() (int, int)
	var start map[string]reads326
	if observer != nil {
		time.Sleep(1200 * time.Millisecond)
		start = x.counters326()
		finish = x.observeWaits326()
	}
	finalized := false
	verify := func() {
		finalized = true
		if finish != nil {
			checks, waits := finish()
			time.Sleep(1200 * time.Millisecond)
			var scans, fetches int64
			for name, v := range x.counters326() {
				read, idx := v.scan-start[name].scan, v.index-start[name].index
				if read < 0 || idx < 0 {
					t.Fatal("测量期间表统计重置", name)
				}
				scans += read
				fetches += idx
				if read+idx >= 1000 {
					t.Logf("relation=%s scan=%d fetched=%d", name, read, idx)
				}
			}
			t.Logf("observations=%d lock_samples=%d seq_rows=%d index_fetches=%d", checks, waits, scans, fetches)
		}
		if !maps.Equal(before, x.ledger("")) {
			t.Fatal("授权查询改变工资事实")
		} else {
			t.Log("business_delta=0")
		}
	}
	defer func() {
		if !finalized {
			verify()
		}
	}()
	times := make([][]float64, pages)
	t.Logf("start mode=%s variant=%s round=%d population=%d pages=%d observed=%t planned=%d", mode, variant, round+1, count, pages, observer != nil, 11*pages)
	groupStart := time.Now()
	for i := 0; i < 11; i++ {
		if i > 0 {
			time.Sleep(100 * time.Millisecond)
		}
		for page := 1; page <= pages; page++ {
			path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=" + strconv.Itoa(page)
			var a, b runtime.MemStats
			var cpu int64
			if observer != nil {
				runtime.ReadMemStats(&a)
				cpu = cpu326()
				observer.mu.Lock()
				clear(observer.timings)
				observer.mu.Unlock()
				observer.sql.Store(0)
				observer.calls.Store(0)
				observer.positions.Store(0)
				observer.save.Store(0)
				observer.drop.Store(0)
				observer.release.Store(0)
				observer.txTime.Store(0)
			}
			var wrote, first time.Time
			var mu sync.Mutex
			timing := responseTiming{wire: &httptrace.ClientTrace{
				WroteRequest:         func(httptrace.WroteRequestInfo) { mu.Lock(); wrote = time.Now(); mu.Unlock() },
				GotFirstResponseByte: func() { mu.Lock(); first = time.Now(); mu.Unlock() },
			}}
			totals.sent++
			begin := time.Now()
			status, body, e := m.clerk.responseTimed("GET", path, nil, "", &timing)
			end := timing.body
			if end.IsZero() {
				end = time.Now()
			}
			ms := float64(end.Sub(begin).Microseconds()) / 1000
			details := ""
			if observer != nil {
				used := cpu326() - cpu
				runtime.ReadMemStats(&b)
				details = fmt.Sprintf("sql=%d tx_ms=%.3f saved=%d discarded=%d released=%d cpu_us=%d alloc_B=%d heap_B=%d calls=%d posts=%d", observer.sql.Load(), float64(observer.txTime.Load())/1e6, observer.save.Load(), observer.drop.Load(), observer.release.Load(), used, b.TotalAlloc-a.TotalAlloc, b.HeapAlloc, observer.calls.Load(), observer.positions.Load())
			}
			mu.Lock()
			w, firstByte := wrote, first
			mu.Unlock()
			if e != nil || status != 200 || w.IsZero() || firstByte.IsZero() {
				t.Fatalf("failed round=%d sample=%d page=%d population=%d ms=%.3f http=%d code=%v error=%v page_unsent=%d %s", round+1, i, page, count, ms, status, body["code"], e, 10-i, details)
			}
			offset := (page - 1) * 20
			expected := []any{}
			for _, y := range visible[offset:min(want, offset+20)] {
				id := y.sample.person
				expected = append(expected, planBody{"id": id, "personId": id, "kind": "person", "payerId": payer, "label": names[id], "capabilities": planBody{"opening": planBody{"allowed": false}}})
			}
			if !reflect.DeepEqual(body, planBody{"page": float64(page), "items": expected, "hasMore": offset+20 < want}) {
				t.Fatalf("名单、次序、姓名或编号、办理资格或分页错误 page=%d sample=%d ms=%.3f %s", page, i, ms, details)
			}
			if observer != nil {
				observer.reconcile(t, i == 0)
				if variant == "layers" {
					observer.mu.Lock()
					visited := observer.timings["department"].statements
					observer.mu.Unlock()
					depth := 2
					if round == 1 || round == 2 {
						depth = 3
					}
					// Each retained or rolled-back candidate has its own
					// subtransaction. Root-only staff need one head.
					if expected := count + (depth-1)*want; visited != expected {
						t.Fatalf("实查部门版本 %d，应为 %d", visited, expected)
					}
				}
				extra := observer.save.Load() - int64(count)
				if observer.release.Load() != observer.save.Load() || (extra != 1 && extra != 2) || observer.drop.Load() != int64(count-want)+extra-1 {
					t.Fatalf("候选数与保存点不一致 page=%d sample=%d ms=%.3f %s", page, i, ms, details)
				}
			}
			totals.correct++
			t.Logf("sample=%d page=%d candidates=%d ms=%.3f first_us=%d wire_us=%d checked_us=%d %s", i, page, count, ms, firstByte.Sub(begin).Microseconds(), end.Sub(w).Microseconds(), time.Since(begin).Microseconds(), details)
			if i > 0 {
				times[page-1] = append(times[page-1], ms)
			}
		}
	}
	span := time.Since(groupStart)
	verify()
	t.Logf("window actions=11 requests=%d elapsed_ms=%.3f rps=%.3f", 11*pages, span.Seconds()*1000, float64(11*pages)/span.Seconds())
	for page, samples := range times {
		slices.Sort(samples)
		q := func(v float64) float64 { return samples[int(math.Ceil(float64(len(samples))*v))-1] }
		t.Logf("verified mode=%s variant=%s round=%d candidates=%d page=%d observed=%t planned=11 ok=11 repeat=10 p50=%.3f p95=%.3f p99=%.3f", mode, variant, round+1, count, page+1, observer != nil, q(.5), q(.95), q(.99))
	}
}

// Check only the shared lock budget on a disposable cluster. This is
// deliberately separate from the HTTP test. Even a successful reservation
// says nothing about latency, correctness or the rest of the transaction.
func TestAccessLockBudget326(t *testing.T) {
	fx := fresh(t)
	if fx.container == nil {
		t.Fatal("需要隔离数据库")
	}
	db := fx.runtime.Pool
	ctx := fx.ctx
	var connections, locks int
	must(t, db.QueryRow(ctx, "SELECT current_setting('max_connections')::int,current_setting('max_locks_per_transaction')::int").Scan(&connections, &locks))
	t.Logf("connections=%d locks_per_transaction=%d", connections, locks)
	for _, n := range []int{1000, 2000, 10000} {
		tx, err := db.Begin(ctx)
		must(t, err)
		served, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(k) FROM generate_series(1::bigint,$1::bigint) AS k", n)
		must(t, tx.Rollback(ctx))
		if err != nil {
			if e, ok := err.(interface{ SQLState() string }); ok && e.SQLState() == "53200" {
				t.Logf("requested=%d lock_budget_insufficient sqlstate=53200", n)
				must(t, db.Ping(ctx))
				return
			}
			t.Fatal(err)
		}
		if served.RowsAffected() != int64(n) {
			t.Fatal("锁数量", served.RowsAffected())
		}
		t.Logf("reserved=%d rollback=ok", n)
	}
}
