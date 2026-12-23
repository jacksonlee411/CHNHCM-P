//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Use the real enrollment and confirmation ports. Only the plan option and
// actor are fixtures. The dated assignment version comes from M04.
type payCost321 struct {
	x     *payrollCase
	store benefitdb.Store
	in    benefitdb.CostConfirmation
	basis d.AssignmentBasis
}

func newPayCost321(x *payrollCase, person, id, day string) *payCost321 {
	t := x.t
	t.Helper()
	post := x.b.call("GET", "/api/v1/assignments/"+id+"?businessAt="+day, nil, "", 200)
	option := f.NewID()
	x.f.exec("INSERT INTO benefits.plan_option(instance_id,id,name,period) VALUES($1,$2,$3,daterange($4::date,NULL,'[)'))", x.f.instance, option, "合成福利"+option[:8], min(day[:7]+"-01", "2027-04-01"))
	from := day[:7] + "-01"
	start, err := time.Parse(time.DateOnly, from)
	must(t, err)
	c := &payCost321{x: x, store: benefitdb.Store{Instance: x.f.instance}, basis: d.AssignmentBasis{ID: id, Person: person, Source: post["sourceVersion"].(string), Active: true, Effective: f.Period{From: from, Until: start.AddDate(0, 1, 0).Format(time.DateOnly)}}}
	must(t, pgx.BeginFunc(t.Context(), x.f.runtime.Pool, func(tx pgx.Tx) error {
		e, err := c.store.ChangeEnrollment(dbtx.With(t.Context(), tx), c.actor(), benefitdb.EnrollmentCommand{Person: person, Option: option, Effective: f.Period{From: from}})
		c.in = benefitdb.CostConfirmation{Person: person, Enrollment: e.ID, EnrollmentRevision: e.Revision, Assignment: id, Month: day[:7], BusinessAt: day}
		return err
	}))
	return c
}
func (c *payCost321) actor() benefitdb.CommandActor {
	return benefitdb.CommandActor{Subject: c.x.b.subject, Name: "合成经办", Request: f.NewID()}
}
func (c *payCost321) write(ctx context.Context, cents int64) (b.PersonalCost, error) {
	cmd := c.in
	cmd.Shares = d.CostShares{PersonalCents: cents, EmployerCents: 8000}
	return c.store.ConfirmCost(ctx, c.actor(), cmd, c.basis)
}
func (c *payCost321) confirm(cents int64) (v b.PersonalCost) {
	t := c.x.t
	t.Helper()
	must(t, pgx.BeginFunc(t.Context(), c.x.f.runtime.Pool, func(tx pgx.Tx) (err error) {
		v, err = c.write(dbtx.With(t.Context(), tx), cents)
		return
	}))
	c.in.Cost, c.in.Expected = v.ID, v.Revision
	t.Logf("费用 %s %s %s %s %s %d 分", v.Assignment, v.BusinessAt, v.ID, v.Revision, v.AssignmentSource, cents)
	return
}

func payCall321(b *browser, method, path string, body planBody) <-chan jointReply {
	ch := make(chan jointReply, 1)
	key := ""
	if method == "POST" {
		key = f.NewID()
	}
	go func() {
		status, data, err := b.response(method, path, body, key)
		ch <- jointReply{status, data, err}
	}()
	return ch
}
func payResponse321(t *testing.T, ch <-chan jointReply, want int) planBody {
	t.Helper()
	select {
	case r := <-ch:
		if r.err != nil || r.status != want {
			t.Fatalf("工资与来源交错期望 %d 实际 %d %v %v", want, r.status, r.err, r.body)
		}
		return r.body
	case <-time.After(12 * time.Second):
		t.Fatal("交错请求未返回")
	}
	return nil
}

// Observe the real wait graph, not the time spent in an HTTP request.
func payBlocked321(x *payrollCase, holder uint32) uint32 {
	t := x.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		var waiter uint32
		must(t, x.f.runtime.Pool.QueryRow(ctx, "SELECT coalesce(min(pid),0) FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid))", holder).Scan(&waiter))
		if waiter != 0 {
			t.Logf("PostgreSQL %d 等待 %d", waiter, holder)
			return waiter
		}
		select {
		case <-ctx.Done():
			t.Fatalf("未观察到等待 %d 的连接", holder)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

type firstRead321 struct {
	reads atomic.Int32
	st.PayAssignments
	once    sync.Once
	held    chan heldPost321
	release chan struct{}
}
type heldPost321 struct {
	person string
	pid    uint32
}

func (a *firstRead321) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, writing bool) (st.PayAssignment, error) {
	a.reads.Add(1)
	post, err := a.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, writing)
	if err == nil {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return post, e
		}
		a.once.Do(func() {
			a.held <- heldPost321{post.Person, tx.Conn().PgConn().PID()}
			select {
			case <-a.release:
			case <-ctx.Done():
				err = ctx.Err()
			}
		})
	}
	return post, err
}

type payPosition321 struct{ person, id, position string }

func reversedPositions321(x *payrollCase) (payPosition321, payPosition321) {
	type M = planBody
	b := x.b
	const day = "2027-04-01"
	for _, purpose := range []string{"hire", "transfer", "recruit"} {
		rules := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
		row := M{"id": f.NewID(), "purpose": purpose, "category": "Employee", "mode": "PositionCounted", "from": day}
		for _, v := range rules["rows"].([]any) {
			if v.(M)["purpose"] == purpose {
				row["id"], row["revision"] = v.(M)["id"], v.(M)["revision"]
			}
		}
		b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": rules["version"], "row": row}, f.NewID(), 200)
	}
	var prior []payPosition321
	for i := 0; i < 20; i++ {
		code := fmt.Sprintf("PC321%02d", i)
		pos := b.call("POST", "/api/v1/positions", M{"code": code, "name": "原岗" + code, "effectiveDate": day, "operationType": "CREATE", "operationReason": "NEW_POSITION", "departmentId": x.sample.dep, "jobId": x.sample.job, "locationId": x.sample.locations[0]}, f.NewID(), 201)["objectId"].(string)
		b.call("POST", "/api/v1/staffing-quotas", M{"positionId": pos, "effectiveDate": day, "quota": 1, "reason": "各核一编"}, f.NewID(), 200)
		person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "原任" + code, "primaryDocument": M{"kind": "passport", "number": "G51-" + code}}, "", 200)["id"].(string)
		h := b.call("POST", "/api/v1/hires", M{"person": person, "employer": x.sample.entity, "position": pos, "arrival": day, "notice": "原任通知" + code}, f.NewID(), 200)
		now := payPosition321{person, h["assignment"].(string), pos}
		for _, v := range prior {
			if v.person < now.person && v.id > now.id {
				return v, now
			}
			if v.person > now.person && v.id < now.id {
				return now, v
			}
		}
		prior = append(prior, now)
	}
	x.t.Fatal("没有反序人员与任职")
	return payPosition321{}, payPosition321{}
}

// Pause a rejected first request inside the bound transaction, after
// the real M04 identity query but before returning to the caller.
type holdMismatch321 struct {
	st.PayPersonMatcher
	observed chan uint32
	proceed  chan struct{}
}

func (m *holdMismatch321) SamePayPerson(ctx context.Context, ids []string) (bool, error) {
	same, err := m.PayPersonMatcher.SamePayPerson(ctx, ids)
	if err != nil || same {
		return same, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	m.observed <- tx.Conn().PgConn().PID()
	select {
	case <-m.proceed:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func TestPayrollCostExchangeOrder321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 互换时发现个人扣费")
	x.permitPayroll()
	group := x.payGroup("321-COST", "CALENDAR", 10)
	period := x.memberCalendar(group, "2027-06", "", "", "")["periodId"].(string)
	low, high := reversedPositions321(x)
	t.Log("人员正序、任职反序", low, high, "工资期", period)
	for _, v := range []payPosition321{low, high} {
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','use'])", x.f.instance, x.b.subject, v.id)
		newPayCost321(x, v.person, v.id, "2027-06-12").confirm(12000)
	}
	path := func(v payPosition321) string { return "/api/v1/assignments/" + v.id }
	view := func(v payPosition321, day string) planBody {
		return x.b.call("GET", path(v)+"?businessAt="+day, nil, "", 200)
	}
	exchange := func(day string) planBody {
		return planBody{"expectedSourceVersion": view(low, day)["sourceVersion"], "peerSourceVersion": view(high, day)["sourceVersion"], "peerAssignment": high.id, "businessDate": day, "operation": "Add", "notice": "原任按日对调" + day}
	}
	places := func(day, a, z string) {
		t.Helper()
		if view(low, day)["state"].(planBody)["position"] != a || view(high, day)["state"].(planBody)["position"] != z {
			t.Fatal("互换后两边职位不符", day)
		}
	}
	peer := x.f.login("admin", x.f.password)
	swap := func(in planBody) <-chan jointReply {
		return payCall321(peer, "POST", path(low)+"/position-exchanges", in)
	}
	work := func() <-chan jointReply { return payCall321(x.b, "GET", payrollAPI+"/workbench?period="+period, nil) }
	check := func(ch <-chan jointReply) {
		t.Helper()
		desk := payResponse321(t, ch, 200)
		var ids []string
		for _, raw := range desk["terms"].([]any) {
			row := raw.(planBody)
			if row["canRun"] != false || row["issue"] == nil || row["combinedGross"] != nil || row["runMembers"] != nil {
				t.Fatal("未归组两岗应待核", row)
			}
			ids = append(ids, row["assignmentId"].(string))
		}
		slices.Sort(ids)
		if !slices.Equal(ids, []string{high.id, low.id}) {
			t.Fatal("未按两人的费用归属发现任职", ids)
		}
	}
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	gate := &firstRead321{PayAssignments: store.Assignments, held: make(chan heldPost321, 1), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(gate.release) })
	defer release()
	store.Assignments = gate
	first := exchange("2027-05-01")
	probe := &holdMismatch321{store.PayPeople, make(chan uint32, 1), make(chan struct{})}
	store.PayPeople = probe
	releaseMismatch := sync.OnceFunc(func() { close(probe.proceed) })
	defer releaseMismatch()
	wrongActor := x.f.login("admin", x.f.password)
	mixed := func() <-chan jointReply {
		return payCall321(wrongActor, "POST", payrollAPI+"/trial-batches", planBody{"assignments": []string{low.id, high.id}, "periodId": period})
	}
	counts := func() [7]int {
		rows := costRows321(x)
		return [7]int{rows[0], rows[1], rows[2], rows[3], rows[4], x.f.scalar("SELECT count(*) FROM payroll.adoption"), x.f.scalar("SELECT count(*) FROM payroll.inbox")}
	}
	before := counts()
	bad := mixed()
	var pid uint32
	select {
	case pid = <-probe.observed:
	case r := <-bad:
		t.Fatal("未进入同人判定", r)
	case <-time.After(5 * time.Second):
		t.Fatal("同人判定未返回")
	}
	if gate.reads.Load() != 0 {
		t.Fatal("混人在判定前读取人员")
	}
	wages := work()
	var held heldPost321
	select {
	case held = <-gate.held:
	case r := <-wages:
		t.Fatal("工作台未进入实际任期", r)
	case <-time.After(5 * time.Second):
		t.Fatal("未观察到首人")
	}
	if held.person != low.person {
		t.Fatal("工作台没有先读低号人", held.person)
	}
	change := swap(first)
	payBlocked321(x, held.pid)
	release()
	check(wages)
	payResponse321(t, change, 200)
	// Both people were exchanged while the wrong wage transaction
	// was still open. Neither person lock could belong to it.
	reads := gate.reads.Load()
	releaseMismatch()
	payResponse321(t, bad, 403)
	if gate.reads.Load() != reads || counts() != before {
		t.Fatal("错集追加人员锁或写入")
	}
	t.Log("混人先到", pid, "互换结束后释放错单，403，人员读口 0，写入前后", before, counts())
	places("2027-04-30", low.position, high.position)
	places("2027-05-01", high.position, low.position)
	// Hold the second person's shared M04 read while a real exchange
	// acquires the first. Confirm both edges before releasing this read.
	second := exchange("2027-05-20")
	secondRead := &firstRead321{PayAssignments: gate.PayAssignments, held: make(chan heldPost321, 1), release: make(chan struct{})}
	unhold := sync.OnceFunc(func() { close(secondRead.release) })
	defer unhold()
	store.Assignments = secondRead
	detail := payCall321(x.f.login("admin", x.f.password), "GET", payrollAPI+"/workbench?period="+period+"&assignment="+high.id, nil)
	select {
	case held = <-secondRead.held:
	case r := <-detail:
		t.Fatal("高号任职未取得真实读取", r)
	case <-time.After(5 * time.Second):
		t.Fatal("未进入高号人员读取")
	}
	if held.person != high.person {
		t.Fatal("指定人查询不应先读其他人员", held)
	}
	change = swap(second)
	exchangePID := payBlocked321(x, held.pid)
	reads = secondRead.reads.Load()
	termBlock, err := x.f.runtime.Pool.Begin(t.Context())
	must(t, err)
	defer termBlock.Rollback(t.Context())
	must(t, dbtx.Lock(dbtx.With(t.Context(), termBlock), "base-pay/term/"+x.f.instance+"/"+low.id))
	payResponse321(t, mixed(), 403)
	if secondRead.reads.Load() != reads || counts() != before {
		t.Fatal("互换先到，混人追加任期或写入")
	}
	if len(probe.observed) != 1 {
		t.Fatal("错单未调用同人判定")
	}
	must(t, termBlock.Commit(t.Context()))
	t.Log("互换先持低号人员锁", exchangePID, "错单先结束 403，判定连接", <-probe.observed, "人员读口 0，写入", counts())
	store.PayPeople = probe.PayPersonMatcher
	wages = work()
	payBlocked321(x, exchangePID)
	unhold()
	rows := payResponse321(t, detail, 200)["terms"].([]any)
	if len(rows) != 1 || rows[0].(planBody)["assignmentId"] != high.id {
		t.Fatal("限人读取串岗", rows)
	}
	payResponse321(t, change, 200)
	check(wages)
	places("2027-05-19", high.position, low.position)
	places("2027-05-20", low.position, high.position)
	check(work())
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != 0 || x.f.scalar("SELECT count(*) FROM staffing.transfer_exchange") != 2 {
		t.Fatal("工资有部分采用或互换组数不符")
	}
	// Compare from the high person towards the low person. The output keeps
	// URL order but the first M04 call must still read the low person.
	trial := func(v payPosition321) string {
		y := *x
		y.id, y.term = v.id, payrollAPI+"/assignments/"+v.id
		y.membership(group, "2027-06-01", "互换后在岗", "")
		return y.run(period, f.NewID())["id"].(string)
	}
	lowTrial, highTrial := trial(low), trial(high)
	url := payrollAPI + "/trials/" + highTrial + "/comparison?previousTrialId=" + lowTrial
	third := exchange("2027-05-29")
	pair := &firstRead321{PayAssignments: gate.PayAssignments, held: make(chan heldPost321, 1), release: make(chan struct{})}
	resume := sync.OnceFunc(func() { close(pair.release) })
	defer resume()
	store.Assignments = pair
	compare := payCall321(x.b, "GET", url, nil)
	select {
	case held = <-pair.held:
	case r := <-compare:
		t.Fatal("未进入原归属准入", r)
	case <-time.After(5 * time.Second):
		t.Fatal("比较没有取得第一人锁")
	}
	if held.person != low.person {
		t.Fatal("比较按请求而非人员序取锁", held.person)
	}
	change = swap(third)
	payBlocked321(x, held.pid)
	resume()
	both := payResponse321(t, compare, 200)
	if both["previousTrialId"] != lowTrial || both["currentTrialId"] != highTrial {
		t.Fatal("比较输出方向变化", both)
	}
	payResponse321(t, change, 200)
	places("2027-05-29", high.position, low.position)
	x.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action='payroll.read'", x.b.subject, low.id)
	one := x.b.call("GET", url, nil, "", 200)
	if one["id"] != lowTrial || one["rows"] != nil || one["currentTrialId"] != nil {
		t.Fatal("单侧应只剩仍可读原号", one)
	}
	t.Log("反向比较与单侧撤权", highTrial, lowTrial)
}

func payrollCostReader321(x *payrollCase, id string) {
	m := newQueryManager(x.f, x.sample.bu)
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "321 福利原件读取" + id[:6], EffectiveOn: "1900-01-01", Actions: []string{a.DeductionRead}}, NewScope: &a.Definition{Kind: "scope", Name: "福利源范围" + id[:6], TargetKind: a.PayrollSourceScope, TargetID: id}, NewFields: &a.Definition{Kind: "fields", Name: "个人扣费" + id[:6], Read: []string{"deductionAmount"}}}, 200)["target"].(string)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: x.b.subject, Source: "duty"}, 200)
}

func costRows321(x *payrollCase) [5]int {
	return [5]int{x.f.scalar("SELECT count(*) FROM payroll.trial"), x.f.scalar("SELECT count(*) FROM payroll.trial_batch"), x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_receipt"), x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_adoption"), x.f.scalar("SELECT count(*) FROM payroll.settlement_candidate")}
}

type payDiscover321 struct {
	b.PersonalCostAssignments
	called, locked chan string
}

func (d *payDiscover321) DiscoverPersonalCostAssignments(ctx context.Context, month, person string) ([]b.PersonalCostAssignment, error) {
	v, e := d.PersonalCostAssignments.DiscoverPersonalCostAssignments(ctx, month, person)
	d.called <- person
	return v, e
}

func (d *payDiscover321) PositivePersonalCostAssignments(ctx context.Context, month, person string) ([]b.PersonalCostAssignment, error) {
	v, e := d.PersonalCostAssignments.PositivePersonalCostAssignments(ctx, month, person)
	d.locked <- person
	return v, e
}

func TestPayrollUnassignedCost321(t *testing.T) {
	const day, month = "2027-04-01", "2027-04"
	x := newPayrollNamed(t, "MONTH", "321 仅有福利扣费的兼岗")
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	other := x.payGroup("321-OTHER", "CALENDAR", 12)
	x.memberCalendar(other, month, "", "", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	payrollCostReader321(x, side.id)
	cost := newPayCost321(x, x.sample.person, side.id, "2027-04-20")
	first := cost.confirm(12000)
	single := x.run(period, f.NewID())
	if single["gross"] != "8000.00" {
		t.Fatal("主岗", single["gross"])
	}
	desk := payrollAPI + "/workbench?period=" + period
	batch := planBody{"assignments": []string{side.id, x.id}, "periodId": period}
	prepare := func() {
		t.Helper()
		before := costRows321(x)
		r := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 409)
		if before != costRows321(x) {
			t.Fatal("准备拒绝留下了部分写入", before, costRows321(x))
		}
		t.Log("准备拒绝", r["message"], before)
	}
	blocked := func() {
		t.Helper()
		for _, suffix := range []string{"", "&assignment=" + x.id, "&assignment=" + side.id} {
			v := x.b.call("GET", desk+suffix, nil, "", 200)
			rows := v["terms"].([]any)
			if suffix == "" && len(rows) != 2 || suffix != "" && len(rows) != 1 {
				t.Fatal("应同时发现工资与未归组扣费", suffix, len(rows))
			}
			for _, raw := range rows {
				r := raw.(planBody)
				if r["combinedGross"] != nil || r["runMembers"] != nil {
					t.Fatal("存在未归组扣费时误显示整人应计或联算", r)
				}
				if r["assignmentId"] == side.id {
					if r["issue"] == nil || r["canRun"] != false {
						t.Fatal("扣费岗应待核", r)
					}
				} else if r["assignmentId"] != x.id || r["canRun"] != true || r["latest"].(planBody)["id"] != single["id"] {
					t.Fatal("主岗仍可单算", r)
				}
			}
		}
		before := costRows321(x)
		x.b.call("POST", side.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
		x.b.call("POST", payrollAPI+"/trial-batches", batch, f.NewID(), 409)
		prepare()
		if before != costRows321(x) {
			t.Fatal("未归组兼岗留下了部分采用", before, costRows321(x))
		}
	}
	blocked()
	split := side.membership(other, "2027-04-16", "后半月归组", "")
	blocked()
	side.membership(x.group, day, "补齐前半月", split["revision"].(string))
	check := func(trial planBody, want map[string]string) {
		t.Helper()
		if trial["gross"] != "0.00" {
			t.Fatal("仅个人扣费的岗位应计错误", trial["gross"])
		}
		got := map[string]string{}
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if line["resultItem"] != "BENEFIT_DEDUCTION" {
				continue
			}
			source := line["benefit"].(planBody)
			if line["member"].(planBody)["group"].(planBody)["id"] != other["id"] || source["assignmentId"] != side.id {
				t.Fatal("应按扣费业务日归入后段", line)
			}
			revision := source["sourceRevision"].(string)
			if got[revision] != "" {
				t.Fatal("重复扣费", revision)
			}
			got[revision] = line["displayAmount"].(string)
		}
		if !maps.Equal(got, want) {
			t.Fatal(got, want)
		}
	}
	old := side.run(period, f.NewID())
	check(old, map[string]string{first.Revision: "-120.00"})
	before := costRows321(x)
	key := f.NewID()
	x.b.call("POST", payrollAPI+"/trial-batches", batch, key, 200)
	x.b.call("POST", payrollAPI+"/trial-batches", batch, key, 200)
	if now := costRows321(x); now[0] != before[0]+2 || now[1] != before[1]+1 {
		t.Fatal("联算重送", before, now)
	}
	for _, id := range []string{x.id, side.id} {
		row := x.b.call("GET", desk+"&assignment="+id, nil, "", 200)["terms"].([]any)[0].(planBody)
		members, _ := row["runMembers"].([]any)
		if row["combinedGross"] != "8000.00" || len(members) != 2 || !slices.Contains(members, any(x.id)) || !slices.Contains(members, any(side.id)) {
			t.Fatal("扣费不得冲减应计", row)
		}
	}
	r := x.f.login("reader", x.f.readPassword)
	x.f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", x.f.instance, r.subject, x.sample.person)
	for _, id := range []string{x.id, side.id} {
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", x.f.instance, r.subject, id)
	}
	sidePath := payrollAPI + "/trials/" + old["id"].(string)
	masked := r.call("GET", sidePath, nil, "", 200)
	lines := masked["lines"].([]any)
	if len(lines) != 1 || lines[0].(planBody)["benefit"] != nil || lines[0].(planBody)["displayAmount"] != "-120.00" || lines[0].(planBody)["adoptionId"] != nil {
		t.Fatal("仅工资读不应给出费用来源", masked)
	}
	x.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action='payroll.read'", r.subject, x.id)
	for _, suffix := range []string{"", "&assignment=" + x.id} {
		filtered := r.call("GET", desk+suffix, nil, "", 200)["terms"].([]any)
		if len(filtered) != 1 || filtered[0].(planBody)["assignmentId"] != x.id || filtered[0].(planBody)["combinedGross"] != nil || filtered[0].(planBody)["runMembers"] != nil {
			t.Fatal("限主岗不能披露整人合计或另一岗", filtered)
		}
	}
	r.call("GET", sidePath, nil, "", 404)
	r.call("GET", desk+"&assignment="+side.id, nil, "", 404)
	r.call("GET", desk+"&assignment="+f.NewID(), nil, "", 404)
	t.Log("工资只读保留扣减行 -120.00 并隐藏费用源，限主岗后无合计及联算，兼岗原号和详情、未知岗均 404", x.id, side.id)

	prepare()
	next := cost.confirm(14000)
	check(side.run(period, f.NewID()), map[string]string{next.Revision: "-140.00"})
	extra := newPayCost321(x, x.sample.person, side.id, "2027-04-21")
	second := extra.confirm(2100)
	check(side.run(period, f.NewID()), map[string]string{next.Revision: "-140.00", second.Revision: "-21.00"})
	cost.confirm(0)
	check(side.run(period, f.NewID()), map[string]string{second.Revision: "-21.00"})
	extra.confirm(0)
	x.b.call("POST", side.term+"/trials", planBody{"periodId": period}, f.NewID(), 422)
	oldRead := x.b.call("GET", payrollAPI+"/trials/"+old["id"].(string)+"/replay", nil, "", 200)
	check(oldRead, map[string]string{first.Revision: "-120.00"})
	// A real new positive post remains uncommitted during both denied
	// requests. Only the allowed detail should reach the discovery port.
	before = costRows321(x)
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	probe := &payDiscover321{store.BenefitAssignments, make(chan string, 10), make(chan string, 10)}
	store.BenefitAssignments = probe
	writer, err := x.f.runtime.Pool.Begin(t.Context())
	must(t, err)
	defer writer.Rollback(t.Context())
	change, err := cost.write(dbtx.With(t.Context(), writer), 12000)
	must(t, err)
	for _, id := range []string{f.NewID(), side.id} {
		ch := payCall321(r, "GET", desk+"&assignment="+id, nil)
		select {
		case got := <-ch:
			if got.err != nil || got.status != 404 || len(probe.called)+len(probe.locked) != 0 {
				t.Fatal("未授权详情", id, got.status, got.err, len(probe.called))
			}
		case who := <-probe.called:
			must(t, writer.Commit(t.Context()))
			got := <-ch
			t.Fatal("未授权详情进入按人费用发现", id, who, got.status, got.err)
		case <-time.After(5 * time.Second):
			t.Fatal("未授权的详情不应等待费用")
		}
	}
	ch := payCall321(r, "GET", desk+"&assignment="+x.id, nil)
	payBlocked321(x, writer.Conn().PgConn().PID())
	must(t, writer.Commit(t.Context()))
	payResponse321(t, ch, 409)
	if len(probe.called) != 1 || len(probe.locked) != 1 {
		t.Fatal("集合变化前后两次观察", len(probe.called), len(probe.locked))
	}
	filtered := r.call("GET", desk+"&assignment="+x.id, nil, "", 200)["terms"].([]any)
	if len(filtered) != 1 || filtered[0].(planBody)["assignmentId"] != x.id || filtered[0].(planBody)["combinedGross"] != nil || filtered[0].(planBody)["runMembers"] != nil || len(probe.called) != 2 || len(probe.locked) != 2 || <-probe.locked != x.sample.person || <-probe.locked != x.sample.person || <-probe.called != x.sample.person || <-probe.called != x.sample.person || costRows321(x) != before {
		t.Fatal("获权指定岗或调用数、写入不符", filtered, len(probe.called), before, costRows321(x))
	}
	store.BenefitAssignments = probe.PersonalCostAssignments
	t.Log("正额岗变化", change.Revision, "未知、限权 404 初筛与重读各 0/0，主岗 409 重读 200 各 1/1，无合计或联算，写前后", before, costRows321(x))
	x.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run')", x.b.subject, x.id)
	prior := costRows321(x)
	for _, k := range []string{key, f.NewID()} {
		x.b.call("POST", payrollAPI+"/trial-batches", batch, k, 403)
	}
	if costRows321(x) != prior {
		t.Fatal("撤权后重送新增", prior, costRows321(x))
	}

	t.Log("兼岗补齐归组前后 主岗原号、兼岗原号、联算键、计数", single["id"], old["id"], key, costRows321(x))
}

// Pause after the real protected (possibly empty) read. In the second
// direction the writer owns the month before the first discovery.
type payCostGate321 struct {
	b.PersonalCostAssignments
	once    sync.Once
	locked  chan uint32
	release chan struct{}
}

func (g *payCostGate321) PositivePersonalCostAssignments(ctx context.Context, month, person string) ([]b.PersonalCostAssignment, error) {
	rows, err := g.PersonalCostAssignments.PositivePersonalCostAssignments(ctx, month, person)
	if err != nil {
		return nil, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	g.once.Do(func() {
		g.locked <- tx.Conn().PgConn().PID()
		select {
		case <-g.release:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return rows, err
}
func TestPayrollCostEmptyLock321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 无归组兼岗首笔费用")
	side := x.secondPost("2027-04-01")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	april := x.period("2027-04", "CALENDAR")
	may := x.period("2027-05", "CALENDAR")
	x.run(april, f.NewID())
	x.run(may, f.NewID())
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	gate := &payCostGate321{PersonalCostAssignments: store.BenefitAssignments, locked: make(chan uint32, 1), release: make(chan struct{})}
	store.BenefitAssignments = gate
	release := sync.OnceFunc(func() { close(gate.release) })
	defer release()
	apr := newPayCost321(x, x.sample.person, side.id, "2027-04-20")
	next := newPayCost321(x, x.sample.person, side.id, "2027-05-20")
	work := func(period string) <-chan jointReply {
		return payCall321(x.b, "GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil)
	}
	check := func(ch <-chan jointReply, want any) {
		t.Helper()
		rows := payResponse321(t, ch, 200)["terms"].([]any)
		if len(rows) != 1 || rows[0].(planBody)["combinedGross"] != want {
			t.Fatal("整人结果不符", want, rows)
		}
	}
	prior := costRows321(x)
	wages := work(april)
	var owner uint32
	select {
	case owner = <-gate.locked:
	case r := <-wages:
		t.Fatal("没有保护费用空集", r)
	case <-time.After(5 * time.Second):
		t.Fatal("未进入空集")
	}
	ctx := t.Context()
	writer, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer writer.Rollback(ctx)
	done := make(chan error, 1)
	writerPID := writer.Conn().PgConn().PID()
	go func() { _, err := apr.write(dbtx.With(ctx, writer), 12000); done <- err }()
	if w := payBlocked321(x, owner); w != writerPID {
		t.Fatal("等待者并非来源写连接", w)
	}
	release()
	check(wages, "8000.00")
	must(t, <-done)
	must(t, writer.Commit(ctx))
	check(work(april), nil)
	tx, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	v, err := next.write(dbtx.With(ctx, tx), 12000)
	must(t, err)
	wages = work(may)
	payBlocked321(x, tx.Conn().PgConn().PID())
	must(t, tx.Commit(ctx))
	payResponse321(t, wages, 409)
	check(work(may), nil)
	// A read by known assignment already protects the month. Enumerating
	// it in the same transaction must not deadlock behind the next writer.
	known, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer known.Rollback(ctx)
	bound := dbtx.With(ctx, known)
	_, err = store.Benefits.CurrentPersonalCosts(bound, x.id, "2027-05")
	must(t, err)
	w, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer w.Rollback(ctx)
	next.in.Cost, next.in.Expected = v.ID, v.Revision
	go func() { _, err := next.write(dbtx.With(ctx, w), 14000); done <- err }()
	payBlocked321(x, known.Conn().PgConn().PID())
	rows, err := store.BenefitAssignments.PositivePersonalCostAssignments(bound, "2027-05", x.sample.person)
	must(t, err)
	if len(rows) != 1 || rows[0].Assignment != side.id {
		t.Fatal("按岗后枚举遗漏同人兼岗", rows)
	}
	must(t, known.Commit(ctx))
	must(t, <-done)
	must(t, w.Commit(ctx))
	if now := costRows321(x); now != prior {
		t.Fatal("查询改变试算或费用采用", prior, now)
	}
	t.Log("空集两向与已知岗重读", april, may, v.ID, v.Revision, prior)
}

func TestPayrollCostComparison321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 跨月确认后比较原件")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	april := x.period("2027-04", "CALENDAR")
	may := x.period("2027-05", "CALENDAR")
	cost := newPayCost321(x, x.sample.person, x.id, "2027-04-20")
	cost.confirm(12000)
	newPayCost321(x, x.sample.person, x.id, "2027-05-20").confirm(13000)
	first := x.run(april, f.NewID())["id"].(string)
	second := x.run(may, f.NewID())["id"].(string)
	r := x.f.login("reader", x.f.readPassword)
	x.f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", x.f.instance, r.subject, x.sample.person)
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'read')", x.f.instance, r.subject, x.id)
	url := func(id, prev string) string {
		return payrollAPI + "/trials/" + id + "/comparison?previousTrialId=" + prev
	}
	read := func(br *browser, id, prev string) planBody { return br.call("GET", url(id, prev), nil, "", 200) }
	both := func(br *browser) {
		for _, pair := range [][2]string{{first, second}, {second, first}} {
			v := read(br, pair[0], pair[1])
			if v["previousTrialId"] != pair[1] || v["currentTrialId"] != pair[0] {
				t.Fatal("两个月的原采用均应可读", v)
			}
		}
	}
	both(r)
	checkComparisonFailure(t, x, r, first, second)
	cost.confirm(14000)
	for _, pair := range [][2]string{{first, second}, {second, first}} {
		v := read(r, pair[0], pair[1])
		if v["id"] != second || v["rows"] != nil || v["currentTrialId"] != nil {
			t.Fatal("无历史权时仅保留五月", v)
		}
	}
	r.call("GET", payrollAPI+"/trials/"+first, nil, "", 404)
	checkComparisonFailure(t, x, r, first, second)
	both(x.b)
	t.Log("仅四月费用更正后五月仍可读", first, second)
}

func TestPayrollCostHistoryOnly321(t *testing.T) {
	const apr = "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "321 仅甲组历史可读")
	side := x.secondPost(apr)
	x.award("FIRST", apr, "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	old := x.run(period, f.NewID())
	prior := old["attributions"].([]any)[0].(planBody)["membershipRevision"].(string)
	next := x.payGroup("HISTORY-B", "CALENDAR", 10)
	x.memberCalendar(next, "2027-04", "", "", "")
	x.membership(next, apr, "原日转入乙组", prior)
	newer := x.run(period, f.NewID())
	empty := x.period("2027-05", "CALENDAR")
	trace := &bonusTrace327{}
	x.restartTracing(trace)
	m := x.newPeriodClerk()
	m.groupDuty(m.payrollRole("只读甲组原件", "payroll.read"), nil, x.group)
	path := payrollAPI + "/workbench?period=" + period + "&assignment=" + x.id
	m.clerk.call("GET", payrollAPI+"/trials/"+newer["id"].(string), nil, "", 404)
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	probe := &payDiscover321{store.BenefitAssignments, make(chan string, 10), make(chan string, 10)}
	store.BenefitAssignments = probe
	cost := newPayCost321(x, x.sample.person, side.id, "2027-04-20")
	before := costRows321(x)
	tx, err := x.f.runtime.Pool.Begin(t.Context())
	must(t, err)
	defer tx.Rollback(t.Context())
	changed, err := cost.write(dbtx.With(t.Context(), tx), 12000)
	must(t, err)
	// Commit the other post's first cost while M04 is resolving this
	// assignment. The old original can already be stale after reassignment.
	gate := &firstRead321{PayAssignments: store.Assignments, held: make(chan heldPost321, 1), release: make(chan struct{})}
	open := sync.OnceFunc(func() { close(gate.release) })
	defer open()
	store.Assignments = gate
	trace.begin()
	ch := payCall321(m.clerk, "GET", path, nil)
	select {
	case <-gate.held:
	case <-time.After(5 * time.Second):
		t.Fatal("未读取原岗")
	}
	must(t, tx.Commit(t.Context()))
	open()
	desk := payResponse321(t, ch, 200)
	rows := desk["terms"].([]any)
	if len(rows) != 1 || len(probe.called)+len(probe.locked) != 0 {
		t.Fatal("只有甲原件读权，不能发现全人费用", len(rows), len(probe.called))
	}
	row := rows[0].(planBody)
	history := row["trials"].([]any)
	if row["latest"].(planBody)["id"] != old["id"] || len(history) != 1 || history[0].(planBody)["id"] != old["id"] || row["canRun"] != false || row["runAllowed"] != false || row["combinedGross"] != nil || row["runMembers"] != nil || row["sources"] != nil {
		t.Fatal("旧甲原号及可办范围", row)
	}
	read := m.clerk.call("GET", payrollAPI+"/trials/"+old["id"].(string), nil, "", 200)
	if read["gross"] != "8000.00" || costRows321(x) != before {
		t.Fatal("获权旧原行和写入不符")
	}
	desk = m.clerk.call("GET", x.term+"/settlement?periodId="+period, nil, "", 200)
	for _, k := range []string{"canSeal", "canCheckBonus", "canPrepareBonus", "canPublish"} {
		if desk[k] == true {
			t.Fatal("仅有历史权不得新办", k)
		}
	}
	m.clerk.call("GET", x.term+"/settlement?periodId="+empty, nil, "", 404)
	if trace.periods.Load()+trace.whole.Load()+trace.reads.Load()+trace.allowance.Load()+trace.byRoster.Load() != 0 || len(probe.called)+len(probe.locked) != 0 {
		t.Fatal("历史书签读取了当期全人待遇")
	}
	t.Log("旧甲原号、不可读新乙、另一岗正额、按人发现 0、计数", old["id"], newer["id"], changed.Revision, before)
}
