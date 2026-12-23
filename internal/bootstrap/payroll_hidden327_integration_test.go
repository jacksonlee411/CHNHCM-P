//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (x *payrollCase) observePersonLock327(holder, waiter uint32, id, expected string) {
	t, h := x.t, x.f
	t.Helper()
	raw, e := json.Marshal([]string{"staffing.hire.person", h.instance, id})
	must(t, e)
	hash := sha256.Sum256(raw)
	var mode string
	must(t, h.admin.QueryRow(h.ctx, `SELECT mode FROM pg_locks WHERE pid=$1 AND $2::int=ANY(pg_blocking_pids(pid)) AND locktype='advisory' AND NOT granted AND classid::bigint=$3 AND objid::bigint=$4`, waiter, holder, int64(binary.BigEndian.Uint32(hash[:4])), int64(binary.BigEndian.Uint32(hash[4:8]))).Scan(&mode))
	if mode != expected {
		t.Fatal("人员锁模式", mode, expected)
	}
	t.Log("任职人员锁、持锁者、后手和模式", id, holder, waiter, mode)
}

type peopleStage327 struct{}
type hiddenRoster327 struct {
	st.StatutorySources
	populationCandidates326
	st.StatutoryRoster
	st.InactiveAssignments
}

func (s hiddenRoster327) PayPopulation(ctx context.Context, ids []string, span f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	next, entries, err := s.StatutoryRoster.PayPopulation(ctx, ids, span, today)
	if err != nil {
		return next, entries, err
	}
	return context.WithValue(next, peopleStage327{}, true), entries, nil
}

type afterRoster327 struct {
	a.Guard
	a.CandidateReader
	completed []bool
	entered   chan []bool
	release   chan struct{}
}

func (g *afterRoster327) ReadCandidate(ctx context.Context, fn func(context.Context, a.Guard) (bool, error)) error {
	var kept bool
	err := g.CandidateReader.ReadCandidate(ctx, func(c context.Context, inner a.Guard) (bool, error) {
		ok, e := fn(c, inner)
		kept = ok
		return ok, e
	})
	// The earlier payer search can discard a group before retaining the
	// payer. Only callbacks on the returned roster context concern people.
	if err == nil && ctx.Value(peopleStage327{}) == true {
		g.completed = append(g.completed, kept)
	}
	return err
}
func (g *afterRoster327) RecordSessionActivity(ctx context.Context) error {
	g.entered <- g.completed
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-g.release:
	}
	return g.Guard.RecordSessionActivity(ctx)
}

type hiddenResult327 struct {
	status  int
	body    planBody
	err     error
	elapsed time.Duration
}

func (b *browser) hiddenCall327(method, url string, in planBody, key string) hiddenResult327 {
	start := time.Now()
	status, out, e := b.response(method, url, in, key)
	return hiddenResult327{status, out, e, time.Since(start)}
}

// The sorted middle person is always visible, so both directions of the
// attempted exclusion are verified without depending on random UUID order.
func TestPayrollHidden327(t *testing.T) {
	root := jointPayrollNamed(t, "五月合成职员")
	people := []*payrollCase{root, root.hire326(1), root.hire326(2)}
	sort326(people)
	x := people[1]
	h := x.f
	store := h.runtime.Payroll.(*paydb.Store)
	guard := store.Guard
	roster := store.BalancePosts
	store.BalancePosts = hiddenRoster327{roster, roster, roster.(st.StatutoryRoster), roster.(st.InactiveAssignments)}
	defer func() { store.Guard = guard; store.BalancePosts = roster }()
	employer := func(code string) string {
		id := x.sample.h.create(code, "CN", "legal_person")["id"].(string)
		x.b.call("POST", "/api/v1/legal-entities/"+id+"/purposes", planBody{"expectedVersion": "", "row": planBody{"id": f.NewID(), "role": "employer", "kind": "declaration", "basis": "独立劳动关系", "from": "2024-01-01"}}, f.NewID(), 200)
		return id
	}
	first, second := employer("PARA327"), employer("PARB327")
	east, west := x.group326("MAIN327"), x.group326("SIDE327")
	x.membership(east, may326, "甲五月主岗", "")
	m := x.newPeriodClerk()
	payer := x.sample.entity
	read, acc := m.payrollRole("两组读取", "payroll.read"), m.payrollRole("按组累计", "payroll.accumulator.read")
	m.issue326(read, east)
	m.issue326(read, west)
	m.issue326(acc, east)
	m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','employment.read',ARRAY['arrangement','basis'],NULL,$4,NULL,NULL,NULL,false,NULL,NULL,NULL)", m.instance, m.account, f.NewID(), second)
	url := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=1"
	visible := m.expectMay326(payer, 1, "", x)
	readPage := func() hiddenResult327 { return m.clerk.hiddenCall327("GET", url, nil, "") }
	check := func(label, before string, r hiddenResult327, status int) {
		t.Helper()
		must(t, r.err)
		active := sessionTimes326(m.clerk) != before
		t.Log("仅甲有权", label, r.status, r.body["code"], r.elapsed, "活动更新", active)
		if r.status != status || r.elapsed >= 10*time.Second || active != (status == 200) {
			t.Fatal("时限、现权或状态", status, r.status, r.elapsed, r.body["code"])
		}
		if status == 200 {
			if len(r.body) != 3 || r.body["page"] != 1.0 || r.body["hasMore"] != false || !reflect.DeepEqual(visible, r.body["items"]) {
				t.Fatal("可见字段或页界变动", r.body)
			}
		} else if r.body["code"] != "M10_CONFLICT" || r.body["message"] != "2025-05-31 起缺少任职计薪归属" {
			t.Fatal("缺归属首错不符", r.body["code"], r.body["message"])
		} else if r.body["items"] != nil || r.body["hasMore"] != nil {
			t.Fatal("拒绝仍有可见项")
		}
	}
	once := func(label string, status int) {
		t.Helper()
		before := sessionTimes326(m.clerk)
		check(label, before, readPage(), status)
	}
	once("无干扰", 200)
	const day = "2025-05-31"
	for i, y := range []*payrollCase{people[0], people[2]} {
		t.Log("乙、甲实际顺序", i, y.sample.person, x.sample.person)
		old := y.membership(west, "2025-06-01", "起初只在六月", "")
		once("乙六月", 200)
		y.membership(west, may326, "乙提前到五月", old["revision"].(string))
		once("乙缺任职权", 200)
		main := "/api/v1/assignments/" + y.id
		step := func(org string, writeFirst bool) *payrollCase {
			t.Helper()
			v := x.b.call("GET", main+"?businessAt="+day, nil, "", 200)
			command := planBody{"from": day, "parallel": true, "employer": org, "job": x.sample.job, "department": x.sample.dep, "notice": "五月末独立聘任", "expectedSourceVersion": v["sourceVersion"]}
			key := f.NewID()
			posted := make(chan hiddenResult327, 1)
			write := func() { posted <- x.b.hiddenCall327("POST", main+"/additional-assignments", command, key) }
			before := sessionTimes326(m.clerk)
			if writeFirst {
				var r hiddenResult327
				x.contend327("staffing.assignment", write, func() { r = readPage() }, y.sample.person)
				check("写先，已能读新任职且未归组", before, r, 409)
			} else {
				// The first visible name may occur before the last excluded
				// candidate. Wait until *all* candidate subtransactions have ended.
				entered, release := make(chan []bool, 1), make(chan struct{})
				pid := make(chan uint32, 1)
				store.Guard = func(ctx context.Context, tx pgx.Tx, c f.Credentials) (a.Guard, error) {
					g, e := guard(ctx, tx, c)
					if e != nil || g.Principal().ID != m.account {
						return g, e
					}
					pid <- tx.Conn().PgConn().PID()
					return &afterRoster327{Guard: g, CandidateReader: g.(a.CandidateReader), entered: entered, release: release}, nil
				}
				replies := make(chan hiddenResult327, 1)
				go func() { replies <- readPage() }()
				func() {
					defer close(release)
					select {
					case done := <-entered:
						expected := []bool{false, true}
						if i == 1 {
							expected = append(expected, false)
						}
						if !reflect.DeepEqual(done, expected) {
							t.Fatal("子事务顺序或排除错误", done)
						}
						t.Log("所有候选子事务已结束，保留顺序", done)
					case r := <-replies:
						t.Fatal("未经过全部候选", r.status, r.err)
					case <-time.After(8 * time.Second):
						t.Fatal("选人活动超时")
					}
					holder := <-pid
					go write()
					deadline := time.Now().Add(4 * time.Second)
					for time.Now().Before(deadline) {
						var other uint32
						must(t, h.admin.QueryRow(h.ctx, "SELECT coalesce((SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid)) LIMIT 1),0)::bigint", holder).Scan(&other))
						if other != 0 {
							x.observePersonLock327(holder, other, y.sample.person, "ExclusiveLock")
							return
						}
						if len(posted) > 0 {
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					t.Fatal("乙名册锁未留至父事务结束")
				}()
				r := <-replies
				store.Guard = guard
				check("读先，乙拒绝后新增等待", before, r, 200)
			}
			w := <-posted
			must(t, w.err)
			t.Log("新增独立任职耗时", w.elapsed)
			if w.status != 200 || w.elapsed >= 10*time.Second || w.body["recordNumber"] == 0.0 || !f.ValidID(fmt.Sprint(w.body["employment"])) {
				t.Fatal("未新增独立关系", w.status, w.body["code"])
			}
			side := *y
			side.id = w.body["assignment"].(string)
			side.term = payrollAPI + "/assignments/" + side.id
			return &side
		}
		a := step(first, false)
		once("乙任职初拒", 200)
		m.employment326(y)
		m.employment326(a)
		once("新任职可读，归属未备", 409)
		a.membership(west, day, "独立关系一，月末无金额", "")
		once("仅乙缺累计权", 200)
		b := step(second, true)
		once("写后未归组", 409)
		b.membership(west, day, "独立关系二，月末无金额", "")
		once("恢复归属，乙仅缺累计", 200)
	}
	m.issue326(acc, west)
	m.expectMay326(payer, 1, "", people...)
	m.comparePopulation326(x, payer, people...)
}
