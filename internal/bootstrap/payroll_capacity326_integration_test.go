//go:build integration && accesscapacity

package bootstrap_test

import (
	orgapp "chnhcm.local/chnhcm/internal/contexts/organization/application"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	"context"
	"encoding/json"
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
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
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
	x.copyFixture326(name, restore, "")
}
func (x *payrollCase) copyFixture326(name string, restore bool, dump string) {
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
	if dump == "" {
		_, e = ctl.Exec(ctx, "CREATE DATABASE chnhcm TEMPLATE "+template)
		must(t, e)
	} else {
		if dump != "full334" && dump != "gap334" && dump != "missingTrials334" {
			t.Fatal("unknown disposable database copy")
		}
		_, e = ctl.Exec(ctx, "CREATE DATABASE chnhcm TEMPLATE template0")
		must(t, e)
		code, _, err := x.f.container.Exec(ctx, []string{"pg_restore", "--exit-on-error", "-U", "postgres", "-d", "chnhcm", "/tmp/" + dump})
		must(t, err)
		if code != 0 {
			t.Fatal("恢复隔离副本失败", code)
		}
		x.f.analyzePayrollCopy328()
	}
	// Restoring a template can reuse the same immutable dictionary ID
	// for different contents. All pools are idle and draft cleanup has
	// stopped. Never carry material from the previous copy into this one.
	x.f.runtime.Organization.(orgapp.Service).Store.(*orgdb.Store).ResetIntegrationCaches()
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

// Keep the original 11-request series and extend only ordinary full
// thousand-person arms by a separate set of one hundred warm samples.
func samples327(observed bool, n int, variant string) int {
	if !observed && n == 1000 && variant == "base" && os.Getenv("D327_WARM") == "100" {
		return 111
	}
	return 11
}

// Use the fixture's expected order, people, field values and rights. Neither
// implementation supplies the expected answer for the other.
func expectedPage327(payer string, page int, visible []*payrollCase, names map[string]string) planBody {
	want := len(visible)
	offset := (page - 1) * 20
	expected := []any{}
	for _, y := range visible[offset:min(want, offset+20)] {
		id := y.sample.person
		expected = append(expected, planBody{"id": id, "personId": id, "kind": "person", "payerId": payer, "label": names[id], "capabilities": planBody{"opening": planBody{"allowed": false}}})
	}
	return planBody{"page": float64(page), "items": expected, "hasMore": offset+20 < want}
}

// Only the disposable correctness copy uses the single-person port. Count
// actual calls so an accidental switch back to roster reads cannot pass.
type referencePosts327 struct {
	oneByOne326
	calls int
}

func (r *referencePosts327) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	r.calls++
	return r.oneByOne326.StatutoryPeriods(ctx, person, period)
}

// Exercise the same service, transaction, session, grants and returned
// fields as the HTTP handler. The reference is not a user request. Its
// cancellation and the service's own timeout still apply.
func (m *queryManager) compareCapacity327(t *testing.T, payer string, count int, visible []*payrollCase, names map[string]string) bool {
	t.Helper()
	ref := *m.runtime.Payroll.(*paydb.Store)
	initial := ref.BalancePosts
	inactive, supportsInactive := initial.(st.InactiveAssignments)
	if _, ok := initial.(st.StatutoryRoster); !ok || !supportsInactive {
		t.Error("未接完整工资名册端口")
		return false
	}
	equal := true
	for page := 1; page <= (len(visible)+19)/20; page++ {
		want := expectedPage327(payer, page, visible, names)
		path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=" + strconv.Itoa(page)
		start := time.Now()
		status, body, err := m.clerk.response("GET", path, nil, "")
		ok := err == nil && status == 200 && reflect.DeepEqual(body, want)
		t.Logf("equivalence path=roster page=%d complete=%t elapsed=%s", page, ok, time.Since(start))
		if !ok {
			t.Errorf("整册查询与预期不符 page=%d http=%d error=%v", page, status, err)
			equal = false
		}

		posts := &referencePosts327{oneByOne326: oneByOne326{initial, initial, inactive}}
		ref.BalancePosts = posts
		cred := resultCredentials(t, m.clerk)
		cred.RequestID = f.NewID()
		ctx, cancel := context.WithTimeout(t.Context(), m.clerk.client.Timeout)
		start = time.Now()
		result, err := ref.RegularChoices(ctx, cred, p.RegularBrowse{Purpose: "person", Day: may326, Payer: payer, Page: page})
		cancel()
		var individual planBody
		if err == nil {
			var raw []byte
			if raw, err = json.Marshal(result); err == nil {
				err = json.Unmarshal(raw, &individual)
			}
		}
		ok = err == nil && posts.calls == count && reflect.DeepEqual(individual, want)
		t.Logf("equivalence path=individual page=%d complete=%t elapsed=%s calls=%d", page, ok, time.Since(start), posts.calls)
		if !ok {
			t.Errorf("逐人对照失败或与预期不符 page=%d calls=%d/%d error=%v", page, posts.calls, count, err)
			equal = false
		}
	}
	return equal
}

func TestAccessCapacity326(t *testing.T) {
	n, e := strconv.Atoi(os.Getenv("D326_CANDIDATES"))
	if e != nil || !slices.Contains([]int{20, 84, 100, 500, 1000, 2000, 5000, 10000}, n) {
		t.Fatal("set D326_CANDIDATES to 20, 84, 100, 500, 1000, 2000, 5000 or 10000")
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
		if !slices.Contains([]string{"", "base", "history", "tenure", "mixed", "layers", "roles", "sparse", "pages", "posts", "first", "spaced", "last"}, v) || v == "spaced" && n != 1000 {
			t.Fatal("invalid distribution", v)
		}
	}
	start := time.Now()
	x := jointPayrollNamed(t, "合成人员0000")
	x.f.runtime.StopDraftCleanupForCapacity()
	east, west := x.group326("EAST"), x.group326("WEST")
	// Only EAST grants balance access. For the same payer the directory
	// visits the groups in UUID order and stops at the first allowed one.
	payerTrials := int64(1)
	if west["id"].(string) < east["id"].(string) {
		payerTrials++
	}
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
	t.Log("名册、索引、表字节", n, x.f.scalar("SELECT pg_relation_size('staffing.assignment_by_person')"), x.f.scalar("SELECT pg_relation_size('staffing.assignment')"))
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
		var extraPosts []*payrollCase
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
		case "posts", "mixed":
			// Give the visible employees, or an equal number of
			// otherwise excluded employees, a second post on the final day.
			// Their second group is a distinct, fully authorized attribution.
			extra := x.group326("SUPPORT")
			m.issue326(read, extra)
			m.issue326(m.payrollRole("兼岗累计", "payroll.accumulator.read"), extra)
			const day = "2025-05-31"
			selected := staff[:want]
			if variant == "mixed" {
				selected = staff[want : want+want]
			}
			for _, y := range selected {
				path := "/api/v1/assignments/" + y.id
				state := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
				post := x.b.call("POST", path+"/additional-assignments", planBody{"expectedSourceVersion": state["sourceVersion"], "from": day, "parallel": false, "job": x.sample.job, "department": x.sample.dep, "notice": "合成跨组兼岗"}, f.NewID(), 200)
				side := *y
				side.id = post["assignment"].(string)
				side.term = payrollAPI + "/assignments/" + side.id
				side.membership(extra, day, "兼岗另组", "")
				if variant == "mixed" {
					extraPosts = append(extraPosts, &side)
					continue
				}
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
		if n > 20 && variant == "base" && os.Getenv("D327_ALL") == "1" {
			t.Run("full", func(t *testing.T) {
				parent := x.f.t
				x.f.t, x.t = t, t
				defer func() { x.f.t, x.t = parent, parent }()
				x.snapshot326(prefix+"B", true)
				x.fullSelection327(t, m, staff, numbers, west)
			})
		}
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
					if i == 1 {
						for _, post := range extraPosts {
							m.employment326(post)
						}
					}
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
						totals.planned += samples327(observe, size(index), variant) * ((len(selection(index)) + 19) / 20)
					}
					series[observe] = totals
					defer func() {
						t.Logf("series variant=%s mode=%s observed=%t planned=%d attempted=%d correct=%d failed=%d verified=%d unsent=%d unchecked=%d", variant, denial, observe, totals.planned, totals.sent, totals.correct, totals.sent-totals.correct, totals.verified, totals.planned-totals.sent, totals.correct-totals.verified)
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
					labels := names
					if i == 0 {
						labels = common
					}
					// An error on a discarded copy fails this test, but must not
					// suppress independent HTTP series on fresh physical copies.
					equal := m.compareCapacity327(t, payer, size(i), visible, labels)
					if !maps.Equal(original[i], x.ledger("")) {
						t.Error("等价核对改写了工资事实")
						equal = false
					} else {
						t.Log("precheck", arm, "business_delta=0")
					}
					t.Logf("equivalence arm=%d complete=%t", i, equal)
				}
				for round, index := range order {
					for _, observe := range groups {
						// A failed request on this copy must not suppress an
						// independent arm or diagnostic on a fresh physical copy.
						t.Run(fmt.Sprintf("round-%d/observe-%t", round+1, observe), func(t *testing.T) {
							parent := x.f.t
							x.f.t, x.t = t, t
							defer func() { x.f.t, x.t = parent, parent }()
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
							defer stop()
							m.enter326(payer)
							visible := selection(index)

							if observe && index == 1 && round == 1 {
								defer func() {
									x.explainRoster326(t, m, observer, size(index))
									if (variant == "sparse" || variant == "last") && denial == "balance" {
										x.sharePlan327(t, observer, size(index))
									}
									if variant == "base" {
										x.explainAssignment327(t, observer, size(index))
										x.sharePlan327(t, observer, size(index))
									}
								}()
							}
							x.measure326(t, m, denial, variant, round, size(index), visible, labels, observer, original[index], series[observe], payerTrials)
							series[observe].verified += samples327(observe, size(index), variant) * ((len(visible) + 19) / 20)
						})
					}
				}
			})
		}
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
	if variant == "history" || variant == "tenure" || variant == "posts" || variant == "mixed" || variant == "roles" {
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
		} else if variant == "posts" || variant == "mixed" {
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
func (x *payrollCase) measure326(t *testing.T, m *queryManager, mode, variant string, round, count int, visible []*payrollCase, names map[string]string, observer *trace326, before map[string]string, totals *series326, payerTrials int64) {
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
	samplesN := samples327(observer != nil, count, variant)
	times := make([][]float64, pages)
	t.Logf("start mode=%s variant=%s round=%d population=%d pages=%d observed=%t planned=%d", mode, variant, round+1, count, pages, observer != nil, samplesN*pages)
	groupStart := time.Now()
	for i := 0; i < samplesN; i++ {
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
				observer.directShares.Store(0)
				observer.paired.Store(0)
				observer.inside.Store(0)
				observer.jobPairs.Store(0)
				observer.joinedJobs.Store(0)
				observer.sql.Store(0)
				observer.calls.Store(0)
				observer.positions.Store(0)
				observer.trials.Store(0)
				observer.payers.Store(0)
				observer.retained.Store(0)
				observer.wire.Store(0)
				observer.save.Store(0)
				observer.drop.Store(0)
				observer.restart.Store(0)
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
				details = fmt.Sprintf("sql=%d tx_ms=%.3f saved=%d discarded=%d released=%d restarted=%d cpu_us=%d alloc_B=%d heap_B=%d calls=%d posts=%d", observer.sql.Load(), float64(observer.txTime.Load())/1e6, observer.save.Load(), observer.drop.Load(), observer.release.Load(), observer.restart.Load(), used, b.TotalAlloc-a.TotalAlloc, b.HeapAlloc, observer.calls.Load(), observer.positions.Load())
				details += fmt.Sprintf(" trials=%d retained=%d exchanges=%d", observer.trials.Load(), observer.retained.Load(), observer.wire.Load())
			}
			mu.Lock()
			w, firstByte := wrote, first
			mu.Unlock()
			if e != nil || status != 200 || ms >= 10000 || w.IsZero() || firstByte.IsZero() {
				t.Fatalf("failed round=%d sample=%d page=%d population=%d ms=%.3f http=%d code=%v error=%v page_unsent=%d %s", round+1, i, page, count, ms, status, body["code"], e, samplesN-1-i, details)
			}
			if !reflect.DeepEqual(body, expectedPage327(payer, page, visible, names)) {
				t.Fatalf("名单、次序、姓名或编号、办理资格或分页错误 page=%d sample=%d ms=%.3f %s", page, i, ms, details)
			}
			if observer != nil {
				observer.reconcile(t, i == 0)
				if variant == "base" || variant == "mixed" || variant == "posts" {
					// Rounds two and three include the second post.
					reads := want
					if mode == "balance" {
						reads = count
					}
					direct := reads
					if (variant == "mixed" || variant == "posts") && (round == 1 || round == 2) {
						direct = 0
						if variant == "posts" || mode == "balance" {
							reads += want
						}
					}
					observer.checkShares327(t, reads, direct)
				}
				if variant == "layers" {
					// UUID order starts with a retained employee. Everyone
					// else belongs to this department or one of its ancestors.
					depth := 2
					if round == 1 || round == 2 {
						depth = 3
					}
					observer.checkDepartments327(t, depth)
				}
				saved, discarded := observer.save.Load(), observer.drop.Load()
				started := saved + observer.restart.Load()
				if variant == "sparse" || variant == "last" {
					n := int64(count)
					jobs := int64(1)
					if mode == "balance" {
						jobs += int64(count - want)
					}
					// Each rejected physical trial before the first visible
					// person starts one fresh subtransaction at the same level.
					if observer.restart.Load() != jobs-1 {
						t.Fatalf("重启子事务 %d，预期 %d", observer.restart.Load(), jobs-1)
					}
					trips := 2 * n
					if observer.joinedJobs.Load() != jobs-1 || observer.jobPairs.Load() != jobs || observer.inside.Load() != jobs-1 || observer.paired.Load() != int64(want-1) || observer.calls.Load() > trips+125 || observer.wire.Load() > trips+170 {
						t.Fatalf("末尾获准人员取锁或复核错误，职务 %d/%d、试读内 %d、已移交 %d、驱动 %d、往返 %d", observer.jobPairs.Load(), jobs, observer.inside.Load(), observer.paired.Load(), observer.calls.Load(), observer.wire.Load())
					}
					details += fmt.Sprintf(" job_pairs=%d trial_pairs=%d parent_pairs=%d", observer.jobPairs.Load(), observer.inside.Load(), observer.paired.Load())
				}
				if variant == "roles" {
					// Adding attendance duties, including expiring delegations, must
					// not add a savepoint or clock lookup per payroll candidate.
					observer.mu.Lock()
					clocks := observer.timings["clock"].statements
					observer.mu.Unlock()
					// The first retained person hands off the job and EAST locks.
					// Only the first readable WEST assignment needs a new group
					// lookup. No inaccessible person precedes the visible group.
					people := int64(1)
					if mode == "balance" && count > want {
						people++
					}
					payers := observer.payers.Load()
					if payers != payerTrials || saved-payers != people || observer.restart.Load() != 0 || discarded != saved-2 || clocks > 40 {
						t.Fatalf("考勤职责对照，主体试读 %d/%d、人员保存点 %d/%d、重启 %d、回退 %d、取时 %d", payers, payerTrials, saved-payers, people, observer.restart.Load(), discarded, clocks)
					}
					details += fmt.Sprintf(" payer_points=%d person_points=%d clocks=%d", payers, saved-payers, clocks)
				}

				if observer.trials.Load() != int64(count) || observer.retained.Load() != int64(want) || observer.release.Load() != saved || saved < 1 || discarded < 0 || discarded > int64(count-want)+1 || started-discarded < 1 || started-discarded > int64(want)+1 {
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
	t.Logf("window actions=%d requests=%d elapsed_ms=%.3f rps=%.3f", samplesN, samplesN*pages, span.Seconds()*1000, float64(samplesN*pages)/span.Seconds())
	for page, samples := range times {
		if len(samples) > 10 {
			warm := slices.Clone(samples[10:])
			slices.Sort(warm)
			t.Logf("warm mode=%s round=%d count=%d repeat=%d p50=%.3f p95=%.3f max=%.3f", mode, round+1, count, len(warm), warm[49], warm[94], warm[99])
			samples = samples[:10]
		}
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
	for _, n := range []int{1000, 2000, 5000, 10000} {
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

// Use the same people and payroll facts as arm B. Both groups are visible
// via employer-wide employment access and one unrestricted directory grant.
// Keep this separate from the ten-repeat and P95 series for 20 visible staff.
func (x *payrollCase) fullSelection327(t *testing.T, m *queryManager, staff []*payrollCase, numbers map[string]int, west planBody) {
	payer := x.sample.entity
	m.root = m.login("query-security", m.password)
	m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','employment.read',ARRAY['arrangement','basis'],NULL,$4,NULL,NULL,NULL,false,NULL,NULL,NULL)", m.instance, m.account, f.NewID(), payer)
	m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','directory.read',ARRAY['name','number'],NULL,NULL,NULL,NULL,NULL,false,NULL,NULL,NULL)", m.instance, m.account, f.NewID())
	grant := m.issue326(m.payrollRole("西组累计", "payroll.accumulator.read"), west)
	m.enter326(payer)
	other := m.login("query-clerk", m.password)
	original := x.ledger("")
	rows, e := x.f.admin.Query(x.f.ctx, "SELECT person_id::text,number FROM personnel.person WHERE instance_id=$1", m.instance)
	must(t, e)
	labels := map[string]string{}
	for rows.Next() {
		var id, number string
		must(t, rows.Scan(&id, &number))
		labels[id] = fmt.Sprintf("合成人员%04d %s · 主岗", numbers[id], number)
	}
	rows.Close()
	must(t, rows.Err())
	action := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page="
	type result struct {
		page, status int
		body         planBody
		elapsed      time.Duration
		err          error
	}
	read := func(b *browser, page int, q string) result {
		at := time.Now()
		status, body, e := b.response("GET", action+strconv.Itoa(page)+q, nil, "")
		return result{page, status, body, time.Since(at), e}
	}
	checked := 0
	sent := 0
	total := 8
	warm := 0
	diagnostic := os.Getenv("D326_OBSERVE") != "" && os.Getenv("D326_OBSERVE") != "0"
	if diagnostic {
		total++
	}
	if len(staff) >= 100 && os.Getenv("D326_OBSERVE") != "1" {
		// Keep the ten original repetitions and make the extra hundred
		// full-access observations reproducible on the same binary.
		warm = samples327(false, len(staff), "base") - 1
		total += warm
	}
	defer func() {
		verified := checked
		if !maps.Equal(original, x.ledger("")) {
			t.Error("全员选择改变工资事实")
			verified = 0
		}
		t.Log("全员、预定、发出、完整核对、失败或未核完、未发", len(staff), total, sent, verified, sent-verified, total-sent)
		t.Logf("full n=%d failed=%d unchecked=%d", len(staff), sent-checked, checked-verified)
	}()
	check := func(name string, r result, visible []*payrollCase) {
		t.Helper()
		expected := []any{}
		offset := (r.page - 1) * 20
		for _, v := range visible[min(offset, len(visible)):min(offset+20, len(visible))] {
			id := v.sample.person
			expected = append(expected, planBody{"kind": "person", "id": id, "personId": id, "payerId": payer, "label": labels[id], "capabilities": planBody{"opening": planBody{"allowed": false}}})
		}
		t.Log("全员、操作、页码、状态、耗时", len(staff), name, r.page, r.status, r.elapsed)
		if r.err != nil || r.elapsed >= 10*time.Second || r.status != 200 || !reflect.DeepEqual(r.body, planBody{"page": float64(r.page), "items": expected, "hasMore": offset+20 < len(visible)}) {
			t.Errorf("全员选择不符 %s %d %v %v", name, r.status, r.body["code"], r.err)
			return
		}
		checked++
	}
	last := (len(staff) + 19) / 20
	sent++
	check("首查", read(m.clerk, 1, ""), staff)
	var extra []time.Duration
	for i := 0; i < warm; i++ {
		sent++
		r := read(m.clerk, 1, "")
		check("预热后", r, staff)
		if i >= 10 {
			extra = append(extra, r.elapsed)
		}
	}
	if len(extra) == 100 && checked == sent {
		slices.Sort(extra)
		t.Logf("full n=%d repeat=100 p50=%s p95=%s max=%s", len(staff), extra[49], extra[94], extra[99])
	}
	sent++
	check("末页", read(m.clerk, last, ""), staff)
	sent++
	check("末页后", read(m.clerk, last+1, ""), staff)
	final := staff[len(staff)-1]
	search := "&q=" + final.sample.person
	sent++
	check("筛选末人", read(m.clerk, 1, search), staff[len(staff)-1:])
	ch := make(chan result, 2)
	ready := make(chan struct{})
	for i, b := range []*browser{m.clerk, other} {
		go func() { <-ready; ch <- read(b, []int{1, last}[i], "") }()
	}
	sent += 2
	close(ready)
	a, b := <-ch, <-ch
	check("同时查询", a, staff)
	check("同时查询", b, staff)
	if diagnostic {
		func() {
			observer := new(trace326)
			defer x.observe326(observer)()
			pool := x.f.runtime.Payroll.(*paydb.Store).Pool
			start := pool.Stat()
			finish := x.observeWaits326()
			var a, b runtime.MemStats
			runtime.ReadMemStats(&a)
			cpu := cpu326()
			sent++
			r := read(m.clerk, 1, "")
			used := cpu326() - cpu
			runtime.ReadMemStats(&b)
			samples, waiting := finish()
			end := pool.Stat()
			check("诊断", r, staff)
			t.Logf("full n=%d sql=%d calls=%d trials=%d retained=%d saved=%d exchanges=%d tx_ms=%.3f cpu_us=%d alloc_B=%d heap_B=%d pool=%d waits=%d pool_us=%d observed=%d blocked=%d", len(staff), observer.sql.Load(), observer.calls.Load(), observer.trials.Load(), observer.retained.Load(), observer.save.Load(), observer.wire.Load(), float64(observer.txTime.Load())/1e6, used, b.TotalAlloc-a.TotalAlloc, b.HeapAlloc, end.TotalConns(), end.EmptyAcquireCount()-start.EmptyAcquireCount(), (end.AcquireDuration() - start.AcquireDuration()).Microseconds(), samples, waiting)
			if r.status == 200 && (observer.trials.Load() != int64(len(staff)) || observer.retained.Load() != int64(len(staff))) {
				t.Error("全员试读数不符")
			}
		}()
	}
	m.revoke(grant)
	sent++
	check("撤权", read(m.clerk, 1, search), nil)
	sent++
	check("撤权后首组", read(other, 1, ""), staff[:20])
}

// A logical pg_dump may omit optimizer statistics. Verify the new copy
// before its first application request. Template copies preserve stats.
func (db *fixture) analyzePayrollCopy328() {
	db.t.Helper()
	if db.container == nil || db.admin.Config().ConnConfig.Database != "chnhcm" {
		db.t.Fatal("仅限整组工资的临时还原库")
	}
	start := time.Now()
	db.exec("ANALYZE")
	for _, table := range []string{"grant_assignment", "grant_revision", "policy_version"} {
		if db.scalar("SELECT count(*) FROM pg_stats WHERE schemaname='access' AND tablename=$1", table) == 0 {
			db.t.Fatal("还原库未取得授权统计", table)
		}
	}
	db.t.Log("逻辑还原后更新统计并核三张授权表", time.Since(start))
}
