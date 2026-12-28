//go:build integration

package bootstrap_test

import (
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type assignmentProbe326 struct {
	st.PayAssignments
	target  string
	failure error
	visits  int
}

func (p *assignmentProbe326) PayAssignment(ctx context.Context, enterprise, subject, assignment, day, today string, write bool) (st.PayAssignment, error) {
	if assignment == p.target {
		p.visits++
		return st.PayAssignment{}, p.failure
	}
	return p.PayAssignments.PayAssignment(ctx, enterprise, subject, assignment, day, today, write)
}

// All earlier rows and the census are real. Only the last assignment port
// returns a controlled error. A full first page must not conceal it.
func (m *queryManager) checkLast326(x *payrollCase) {
	t := x.t
	store := x.f.runtime.Payroll.(*paydb.Store)
	orig := store.Assignments
	defer func() { store.Assignments = orig }()
	for _, tc := range []struct {
		err  error
		code int
	}{
		{st.PayAssignmentAbsent, 404},
		{f.Fail(404, "UNRELATED", "其他资料暂不可用"), 404},
		{f.Fail(409, "ASSIGNMENT_CHANGED", "缺少发布"), 409},
		{errors.New("synthetic storage failure"), 503},
	} {
		p := &assignmentProbe326{orig, x.id, tc.err, 0}
		store.Assignments = p
		status, body, err := m.clerk.response("GET", payrollAPI+"/choices?purpose=person&businessAt="+may326+"&payerId="+x.sample.entity+"&page=1", nil, "")
		must(t, err)
		if status == 503 && (body["code"] != "M02_DEPENDENCY_UNAVAILABLE" || body["message"] != "服务暂时不可用，请稍后重试") {
			t.Fatal("存储故障外显不符合公共合同", body)
		}
		if status != tc.code || p.visits != 1 || body["items"] != nil || body["hasMore"] != nil {
			t.Fatalf("末位 %T: status=%d calls=%d code=%v", tc.err, status, p.visits, body["code"])
		}
	}
	t.Log("07 末位四项异常各整页失败，未退成前 20 人")
}

func TestPayrollCandidateBoundary326(t *testing.T) {
	x := jointPayrollNamed(t, "合成双岗")
	east, west := x.group326("EAST"), x.group326("WEST")
	x.membership(east, may326, "主岗", "")
	const day = "2025-05-31"
	path := "/api/v1/assignments/" + x.id
	state := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)
	post := x.b.call("POST", path+"/additional-assignments", planBody{"expectedSourceVersion": state["sourceVersion"], "from": day, "parallel": false, "job": x.sample.job, "department": x.sample.dep, "notice": "合成跨组兼岗"}, f.NewID(), 200)
	side := *x
	side.id = post["assignment"].(string)
	side.term = payrollAPI + "/assignments/" + side.id
	side.membership(west, day, "月末一日无金额", "")
	m := x.newPeriodClerk()
	m.employment326(&side)
	read, acc := m.payrollRole("跨组工资", "payroll.read"), m.payrollRole("跨组累计", "payroll.accumulator.read")
	m.issue326(read, east)
	m.issue326(acc, east)
	m.expectMay326(x.sample.entity, 1, "")
	m.issue326(read, west)
	m.expectMay326(x.sample.entity, 1, "")
	grant := m.issue326(acc, west)
	store := x.f.runtime.Payroll.(*paydb.Store)
	directory := store.CandidateDirectory
	checkLocks := func(ctx context.Context, held bool) error {
		tx, e := x.f.admin.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		var configFree bool
		if e = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+m.instance).Scan(&configFree); e != nil {
			return e
		}
		personFree, jobFree, e := x.f.runtime.Hires.(*staffdb.Store).TryPayrollWriterLocks(ctx, tx, x.sample.person, x.sample.job)
		if e != nil {
			return e
		}
		if configFree == held || personFree == held || jobFree == held {
			return fmt.Errorf("writer probes while held=%t: grouping=%t person=%t job=%t", held, configFree, personFree, jobFree)
		}
		return nil
	}
	observed := make(chan error, 1)
	store.CandidateDirectory = func(ctx context.Context, c f.Credentials) (person.CandidateName, error) {
		e := checkLocks(ctx, true)
		observed <- e
		return directory(ctx, c)
	}
	m.expectMay326(x.sample.entity, 1, "", x)
	store.CandidateDirectory = directory
	select {
	case e := <-observed:
		must(t, e)
	default:
		t.Fatal("no real candidate was retained")
	}
	must(t, checkLocks(x.f.ctx, false))
	t.Log("08 名册、月中调动及兼岗、归组、职务的写入锁在展示姓名前均不可取，提交后可取")
	m.revoke(grant)
	m.expectMay326(x.sample.entity, 1, "")
	t.Log("06 兼岗一日，无金额，缺西组任一许可均无部分合计")
	// Exercise actual savepoint locks with an independent connection.
	origin, err := url.Parse(x.f.server.URL)
	must(t, err)
	ctx := x.f.ctx
	tx, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	cred := f.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value}
	g, err := x.f.runtime.Payroll.(*paydb.Store).Guard(ctx, tx, cred)
	must(t, err)
	ctx = dbtx.With(g.Bind(ctx), tx)
	reader := g.(a.CandidateReader)
	lock := func(tx pgx.Tx, id int64) {
		_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", id)
		must(t, err)
	}
	// The ordinary and delayed savepoint paths must independently
	// release only the discarded employee's locks.
	for i := range 2 {
		base := int64(32600 + i*10)
		lock(tx, base)
		visit := func(inner context.Context, child a.Guard, index int) (bool, error) {
			save, e := dbtx.Require(inner)
			must(t, e)
			if save == tx || child == g {
				t.Fatal("候选共用父事务或可变状态")
			}
			lock(save, base)
			lock(save, base+1+int64(index))
			return index != 1, nil
		}
		if i == 0 {
			for j := range 3 {
				must(t, reader.ReadCandidate(ctx, func(inner context.Context, child a.Guard) (bool, error) { return visit(inner, child, j) }))
			}
		} else {
			var published []int
			must(t, g.(a.RosterCandidateReader).ReadRosterCandidates(ctx, 3, visit, func(j int) error {
				published = append(published, j)
				return nil
			}))
			if len(published) != 2 || published[0] != 0 || published[1] != 2 {
				t.Fatal("保留人员不符", published)
			}
		}
		must(t, g.ValidateUse())
		for _, id := range []int64{base, base + 1, base + 2, base + 3} {
			var free bool
			must(t, x.f.admin.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1::bigint)", id).Scan(&free))
			if free != (id == base+2) {
				t.Fatal("保存点锁错误", id, free)
			}
		}
	}
	// The roster savepoint shadows an outer point of the same name.
	// Consecutive rejections must drop only the preceding person's locks.
	free := func(key int64) bool {
		var available bool
		must(t, x.f.admin.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1::bigint)", key).Scan(&available))
		return available
	}
	_, err = tx.Exec(ctx, "savepoint x03_candidate")
	must(t, err)
	lock(tx, 32640)
	must(t, g.(a.RosterCandidateReader).ReadRosterCandidates(ctx, 3, func(inner context.Context, child a.Guard, k int) (bool, error) {
		trial, e := dbtx.Require(inner)
		must(t, e)
		key := int64(32641 + k)
		if free(32640) || (k > 0 && !free(key-1)) {
			t.Fatal("候选锁未独立回退", k)
		}
		lock(trial, key)
		if free(key) {
			t.Fatal("候选锁未持有", k)
		}
		return false, nil
	}, func(int) error { return errors.New("排除者不应查姓名") }))
	if !free(32643) || free(32640) {
		t.Fatal("末人回退影响外层")
	}
	_, err = tx.Exec(ctx, "rollback to savepoint x03_candidate; release savepoint x03_candidate")
	must(t, err)
	if !free(32640) || free(32600) {
		t.Fatal("外层同名保存点被覆盖或误释放")
	}
	cause := errors.New("synthetic last read failure")
	err = reader.ReadCandidate(ctx, func(context.Context, a.Guard) (bool, error) { return false, cause })
	if !errors.Is(err, cause) || !errors.Is(g.ValidateUse(), cause) {
		t.Fatal("子项异常被吞没", err)
	}
	t.Log("17 普通及名册试读的父层、共同锁及前后两项保留，回退项锁释放。后续子项错误保留到父层")
}

// One expired fixed term must not hide a different employee whose only
// payroll group began mid-month. No grants cover the old group.
func TestPayrollMidmonth326(t *testing.T) {
	x := jointPayrollNamed(t, "月中薪资组")
	first := x.group326("PREVIOUS")
	y := x.hireAt326(861, "2024-01-01", "2025-04-30")
	y.membership(first, "2025-04-01", "原任期内归组", "")
	const day = "2025-05-15"
	group := x.b.call("POST", payrollAPI+"/groups", planBody{"from": day, "code": "NEWMAY", "name": "五月新组", "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
	z := x.hireAt326(862, day, "")
	z.membership(group, day, "五月新入职", "")
	m := z.newPeriodClerk()
	m.issue326(m.payrollRole("五月工资", "payroll.read"), group)
	m.issue326(m.payrollRole("五月累计", "payroll.accumulator.read"), group)
	payers := m.clerk.call("GET", payrollAPI+"/choices?purpose=payer&businessAt="+may326, nil, "", 200)["items"].([]any)
	if len(payers) != 1 || payers[0].(planBody)["id"] != x.sample.entity {
		t.Fatal("月中新增组未纳入", payers)
	}
	m.expectMay326(x.sample.entity, 1, "", z)
	role := m.cmd(m.root, firstRole(a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}, "payroll.read payment.reconcile", "amount", ""), 200)["target"].(string)
	grant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Purpose: "payroll", Source: "duty"}, 200)["target"].(string)
	found := false
	for _, g := range viewMgmt(t, m.root, "grants?subject="+m.account+"&record="+grant).Grants {
		if g.ID == grant {
			found = len(g.Actions) == 1 && g.Actions[0] == "payroll.read" && len(g.ActionNames) == 1
		}
	}
	if !found {
		t.Fatal("多用途角色带出了未授予的职责")
	}
	m.expectMay326(x.sample.entity, 1, "", z)
	m.revoke(grant)
	onlyBank := m.cmd(m.root, firstRole(a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}, "payment.reconcile", "amount", ""), 200)["target"].(string)
	mixed := viewMgmt(t, m.root, "roles?object="+onlyBank).RoleRecords[0]
	mixed.EffectiveOn = time.Now().In(f.Shanghai).Format(time.DateOnly)
	mixed.RecordID = ""
	mixed.Actions = []string{"payment.reconcile", "payroll.read"}
	current := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Revision: mixed.Number, Version: &mixed}, 200)["target"].(string)
	version := viewMgmt(t, m.root, "roles?object="+current).RoleRecords[1]
	if version.EffectiveOn != mixed.EffectiveOn || version.DefinitionID != current || version.ID == current {
		t.Fatal("当日生效记录与角色不匹配")
	}
	amended := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: current, ConfigID: version.ID, Purpose: "payroll", Source: "duty"}, 200)["target"].(string)
	m.expectMay326(x.sample.entity, 1, "", z)
	mixed.EffectiveOn = time.Now().In(f.Shanghai).AddDate(0, 0, 1).Format(time.DateOnly)
	mixed.Actions = []string{"payment.reconcile"}
	futureChange := a.ManagementCommand{Operation: "role.add", Revision: mixed.Number + 1, Version: &mixed, Request: f.NewID(), Instance: m.instance}
	change := m.root.call("POST", "/api/v1/access/preview", futureChange, "", 200)
	if !strings.Contains(fmt.Sprint(change["changes"]), "不再生效") || !strings.Contains(fmt.Sprint(change["changes"]), "不含这项职责") {
		t.Fatal("预览未指出将移除的工资职责", change)
	}
	m.cmd(m.root, futureChange, 200)
	m.expectMay326(x.sample.entity, 1, "", z)
	record := version
	record.Actions = mixed.Actions
	m.cmd(m.root, a.ManagementCommand{Operation: "role.correct", Version: &record, Revision: mixed.Number + 2, ID: record.ID}, 200)
	found = false
	for _, g := range viewMgmt(t, m.root, "grants?subject="+m.account+"&record="+amended).Grants {
		if g.ID == amended {
			found = g.State == "disabled" && len(g.Actions) == 0 && !strings.Contains(g.Explanation, "生效中") && strings.Contains(strings.Join(g.Diagnosis, " "), "不含这项职责")
		}
	}
	if !found {
		t.Fatal("已移除的职责仍被当作可用授予")
	}
	m.expectMay326(x.sample.entity, 1, "", z)
	m.revoke(amended)
	t.Log("01 06 07 四月底自然期满，五月十五日新组、新聘，只有后一人")
}

func (x *payrollCase) passiveTrial326(path string) planBody {
	x.t.Helper()
	return x.b.passiveReceipt326(path)
}

func (b *browser) passiveReceipt326(path string, headers ...map[string]string) planBody {
	b.f.t.Helper()
	before := sessionTimes326(b)
	out := b.call("GET", path, nil, "", 200, headers...)
	if sessionTimes326(b) != before {
		b.f.t.Error("原号 GET 改变了会话活动或空闲截止", path)
	}
	b.call("HEAD", path, nil, "", 200, headers...)
	if sessionTimes326(b) != before {
		b.f.t.Error("原号 HEAD 改变了会话活动或空闲截止", path)
	}
	return out
}

func sessionTimes326(b *browser) string {
	var s string
	must(b.f.t, b.f.admin.QueryRow(b.f.ctx, `SELECT string_agg(last_seen_at::text||'/'||idle_expires_at::text,',' ORDER BY last_seen_at,idle_expires_at) FROM access.session WHERE principal_id=$1`, b.subject).Scan(&s))
	return s
}

// Observe which transaction first uses an old job. After its independent
// exclusion the next current-result read crosses the actual proxy expiry.
type payrollHistoryProbe326 struct {
	st.PayAssignments
	current, former        string
	parent, child, crossed bool
	until                  time.Time
}

func (p *payrollHistoryProbe326) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	if id == p.current && p.child && !p.crossed && !p.until.IsZero() {
		select {
		case <-ctx.Done():
			return st.PayAssignment{}, ctx.Err()
		case <-time.After(time.Until(p.until) + 20*time.Millisecond):
			p.crossed = true
		}
	}
	v, err := p.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	if id == p.former && err == nil {
		tx, _ := dbtx.From(ctx)
		if _, ok := tx.(interface{ IsSavepointOf(pgx.Tx) bool }); ok {
			p.child = true
		} else {
			p.parent = true
		}
	}
	return v, err
}

func TestPayrollCancelledHistory326(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "合成已撤准备")
	const day = "2027-04-01"
	x.award("FIRST", day, "8000", nil)
	side := x.secondPost(day)
	approved := side.award("FIRST", day, "4000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	side.membership(x.group, day, "本期同组兼岗", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "12000", "0")
	base := x.term + "/settlement"
	view := base + "?periodId=" + period
	cmd := planBody{"periodId": period}
	previous := x.b.call("POST", base+"/prepare", cmd, f.NewID(), 200)
	if len(previous["trials"].([]any)) != 2 {
		t.Fatal("首笔必须联算两岗")
	}
	x.b.call("POST", base+"/cancel", planBody{"periodId": period, "candidateId": previous["id"]}, f.NewID(), 200)
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.Assignments
	defer func() { store.Assignments = original }()
	checkDesk := func(label string) {
		t.Helper()
		unavailable := errors.New("synthetic staffing outage")
		for _, cause := range []error{st.PayAssignmentDenied, st.PayAssignmentAbsent, st.PayAssignmentUnpublished, errors.Join(st.PayAssignmentDenied, unavailable), errors.Join(unavailable, st.PayAssignmentDenied)} {
			controlled := &assignmentProbe326{original, side.id, cause, 0}
			store.Assignments = controlled
			status, body, err := x.b.response("GET", payrollAPI+"/workbench?period="+period, nil, "")
			store.Assignments = original
			must(t, err)
			if controlled.visits == 0 {
				t.Fatal("未查到受控任职", label)
			}
			if cause == st.PayAssignmentDenied {
				if status != 200 || body["total"] != 1.0 || strings.Contains(fmt.Sprint(body), side.id) {
					t.Fatal("明确拒读仍显示或阻断主岗", label, status, body["total"], body["code"])
				}
			} else if status != 503 || body["terms"] != nil || body["total"] != nil {
				t.Fatal("复合异常被当成可跳过的任职", label, status, body["code"])
			}
		}
	}
	checkDesk("兼岗仍参与联算")
	probe := &payrollHistoryProbe326{PayAssignments: original, current: x.id, former: side.id}
	store.Assignments = probe
	settlementRow(x.b, view, "candidates", previous["id"].(string))
	if !probe.parent {
		t.Fatal("仍参与当期的兼岗没有进入完整人员范围")
	}
	store.Assignments = original
	side.award("WITHDRAW", day, "", approved)
	checkDesk("兼岗仅留原件")
	x.assess226("2027-04", "8000", "0")
	ready := x.b.call("POST", base+"/prepare", cmd, f.NewID(), 200)
	if len(ready["trials"].([]any)) != 1 {
		t.Fatal("撤销兼岗工资后应仅余一岗")
	}
	sealed := x.importPriorPublication(ready["id"].(string))
	m := x.newPeriodClerk()
	m.groupDuty(m.payrollRole("按组查工资", "payroll.read"), nil, x.group)
	employment := m.role("employment", "enterprise", m.enterprise)
	until := time.Now().UTC().Truncate(time.Second).Add(7 * time.Second)
	m.grant(employment, side.id, "proxy", &until)
	probe = &payrollHistoryProbe326{PayAssignments: original, current: x.id, former: side.id, until: until}
	store.Assignments = probe
	response := m.clerk.call("GET", view, nil, "", 200)
	if probe.parent || !probe.child || !probe.crossed {
		t.Fatal("兼岗仅在取消准备中使用，回退后才能跨过代理到期", probe.parent, probe.child, probe.crossed)
	}
	for _, v := range response["candidates"].([]any) {
		if v.(planBody)["id"] == previous["id"] {
			t.Fatal("无权的已撤准备仍显示")
		}
	}
	results := response["results"].([]any)
	if len(results) != 1 || results[0].(planBody)["id"] != sealed["id"] {
		t.Fatal("本次独立结果被旧任职影响")
	}
}

type postEvidence326 struct {
	st.PayAssignments
	read chan st.PayAssignment
}

func (e postEvidence326) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	v, err := e.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	if err == nil && v.Active {
		e.read <- v
	}
	return v, err
}

// Each writer starts inside the real list read, after its staffing and
// attribution checks. The blocker must be that read's own backend. After
// commit, a new request must use the replacement facts, including an
// assignment that ends before May while the old membership still exists.
func TestPayrollStaffingOrders326(t *testing.T) {
	x := jointPayrollNamed(t, "合成任职变动")
	group := x.group326("STAFF326")
	x.membership(group, may326, "主岗五月开始", "")
	m := x.newPeriodClerk()
	m.issue326(m.payrollRole("按组查阅", "payroll.read"), group)
	m.issue326(m.payrollRole("按组累计查阅", "payroll.accumulator.read"), group)
	store := x.f.runtime.Payroll.(*paydb.Store)
	directory := store.CandidateDirectory
	original := store.Assignments
	evidence := postEvidence326{original, make(chan st.PayAssignment, 64)}
	store.Assignments = evidence
	defer func() { store.CandidateDirectory = directory; store.Assignments = original }()
	pop := func() map[string]st.PayAssignment {
		posts := map[string]st.PayAssignment{}
		for len(evidence.read) > 0 {
			p := <-evidence.read
			posts[p.Assignment] = p
		}
		return posts
	}
	type response struct {
		status int
		body   planBody
		err    error
	}
	compete := func(action, path string, command planBody, status int) (map[string]st.PayAssignment, map[string]st.PayAssignment) {
		pop()
		t.Helper()
		done := make(chan response, 1)
		wait := make(chan bool, 1)
		store.CandidateDirectory = func(ctx context.Context, c f.Credentials) (person.CandidateName, error) {
			tx, err := dbtx.Require(ctx)
			if err != nil {
				return nil, err
			}
			pid := tx.Conn().PgConn().PID()
			go func() {
				status, body, err := x.b.response("POST", path, command, f.NewID())
				done <- response{status, body, err}
			}()
			var blocked bool
			until := time.Now().Add(4 * time.Second)
			for time.Now().Before(until) {
				if err = x.f.admin.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid)))", pid).Scan(&blocked); err != nil {
					return nil, err
				}
				if blocked || len(done) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			wait <- blocked
			return directory(ctx, c)
		}
		m.expectMay326(x.sample.entity, 1, "", x)
		store.CandidateDirectory = directory
		select {
		case blocked := <-wait:
			result := <-done
			if result.err != nil || result.status != status || !blocked {
				t.Fatalf("%s 未按选人、变更顺序提交，等待 %t，HTTP %d，%v，%v", action, blocked, result.status, result.err, result.body["code"])
			}
		default:
			t.Fatal("没有等待业务变更", action)
		}
		prior := pop()
		m.expectMay326(x.sample.entity, 1, "", x)
		current := pop()
		m.comparePopulation326(x, x.sample.entity, x)
		if !reflect.DeepEqual(current, pop()) {
			t.Fatal("批量名册与逐人核对的任职原件不同", action)
		}
		t.Log(action, "选人提交后办理返回", status, "后续名册与逐人核对一致")
		return prior, current
	}
	job := "/api/v1/jobs/" + x.sample.job
	detail := x.b.call("GET", job, nil, "", 200)
	r := detail["selectedRecord"].(planBody)
	oldJob, newJob := compete("职务更正", job+"/records/"+r["recordId"].(string)+"/correct", planBody{
		"expectedSourceVersion": detail["headSourceVersion"], "expectedRecordRevision": r["revision"], "changes": planBody{"name": "薪资核算专员"},
	}, 200)
	current := x.b.call("GET", job, nil, "", 200)
	if oldJob[x.id].JobSource != detail["headSourceVersion"] || newJob[x.id].JobSource != current["headSourceVersion"] || oldJob[x.id].JobRevision == newJob[x.id].JobRevision || newJob[x.id].JobRevision != current["selectedRecord"].(planBody)["revision"] {
		t.Fatal("职务原件未随更正重新核验")
	}
	policies := x.b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	x.b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2024-01-01"}}, f.NewID(), 200)
	create := departmentCreateBody("EAST326", x.sample.bu)
	create["effectiveDate"] = "2024-01-01"
	dep := x.b.call("POST", "/api/v1/departments", create, f.NewID(), 201)["departmentId"].(string)
	main := "/api/v1/assignments/" + x.id
	head := func(day string) any {
		return x.b.call("GET", main+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	const moved = "2025-05-15"
	before := head(moved)
	oldTerm, newTerm := compete("任职调动", main+"/transfers", planBody{"expectedSourceVersion": before, "businessDate": moved, "department": dep, "job": x.sample.job, "notice": "月中调动"}, 200)
	const day = "2025-05-31"
	after := head(day)
	if before == after || oldTerm[x.id].CurrentDepartment != x.sample.dep || newTerm[x.id].CurrentDepartment != dep || oldTerm[x.id].Source != before || newTerm[x.id].Source != after {
		t.Fatal("调动未发布")
	}
	other := x.b.call("POST", main+"/additional-assignments", planBody{"expectedSourceVersion": after, "from": "2025-04-30", "parallel": false, "job": x.sample.job, "department": x.sample.dep, "notice": "合成兼岗"}, f.NewID(), 200)
	side := *x
	side.id = other["assignment"].(string)
	side.term = payrollAPI + "/assignments/" + side.id
	side.membership(group, may326, "五月已入组", "")
	m.expectMay326(x.sample.entity, 1, "")
	grant := m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	prior, refused := compete("撤销已生效兼岗", "/api/v1/employment-actions/"+other["action"].(string)+"/cancel", planBody{"revision": other["revision"], "reason": "原聘任撤回"}, 409)
	if prior[side.id].Source == "" || prior[side.id].Source != refused[side.id].Source {
		t.Fatal("拒绝后兼岗发生变化")
	}
	active, ended := compete("兼岗四月底结束", "/api/v1/assignments/"+side.id+"/end", planBody{"date": may326, "meaning": "first-inactive", "notice": "合成兼岗结束", "expectedSourceVersion": refused[side.id].Source}, 200)
	if active[side.id].Source == "" || ended[side.id].Source != "" || ended[x.id].Source == "" {
		t.Fatal("结束后的工资月仍采用原兼岗")
	}
	m.revoke(grant)
	m.comparePopulation326(x, x.sample.entity, x)
}
