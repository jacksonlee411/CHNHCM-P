//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The client loses just the initial reply. No handler, authorization,
// transaction or receipt is substituted.
type lostMembership327 struct{}

var lostReply327 = errors.New("归组响应未送达")

func (lostMembership327) RoundTrip(r *http.Request) (*http.Response, error) {
	res, e := http.DefaultTransport.RoundTrip(r)
	if e != nil || res.StatusCode != 200 {
		return res, e
	}
	defer res.Body.Close()
	if _, e = io.Copy(io.Discard, res.Body); e != nil {
		return nil, e
	}
	return nil, lostReply327
}

type membershipProbe327 struct {
	active atomic.Pointer[membershipAttempt327]
}
type membershipAttempt327 struct {
	before, after, merging, proved, lastRead chan chan struct{}
	plans                                    []pgx.TraceQueryStartData
	drop                                     string
	attempts                                 []time.Time
	lookups                                  int
	reader                                   uint32
	calls, readerCalls                       int
	owner                                    uint32
	commits                                  int
	recorded                                 int
	updates                                  int
	stamp                                    time.Time
	commit, rollback                         bool
}
type membershipEnd327 struct{}
type membershipLast327 struct{}

func (p *membershipProbe327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	v := p.active.Load()
	if v == nil {
		return ctx
	}
	if q.SQL == "begin" && v.owner == 0 {
		v.owner = c.PgConn().PID()
	}
	if v.owner != 0 && c.PgConn().PID() != v.owner {
		if q.SQL == "rollback" {
			return ctx
		}
		v.reader = c.PgConn().PID()
		v.readerCalls++
		if (v.lastRead != nil || v.drop == "reader") && v.commits == 2 && strings.Contains(q.SQL, "SELECT clock_timestamp(),least(idle_expires_at") {
			return context.WithValue(ctx, membershipLast327{}, v)
		}
		return ctx
	}
	v.calls++
	switch {
	case strings.Contains(q.SQL, "FROM payroll.setup_receipt a"), strings.Contains(q.SQL, "FROM payroll.membership_share s"), strings.Contains(q.SQL, "FROM payroll.share_payer_use WHERE"), strings.Contains(q.SQL, "FROM payroll.share_use_binding WHERE"):
		q.Args = append([]any(nil), q.Args...)
		v.plans = append(v.plans, q)
		v.lookups++
	case strings.Contains(q.SQL, "UPDATE access.session SET replay_activity=$3"):
		v.recorded++
	case strings.Contains(q.SQL, "UPDATE access.session SET last_seen_at="):
		v.updates++
		for _, arg := range q.Args {
			if t, ok := arg.(pgtype.Timestamptz); ok {
				v.stamp = t.Time
				v.attempts = append(v.attempts, t.Time)
			}
		}
	case q.SQL == "commit" || q.SQL == "rollback":
		if q.SQL == "commit" && v.commits == 1 && v.merging != nil {
			v.pause(ctx, v.merging)
		}
		if q.SQL == "commit" && v.commits == 1 && v.drop == "merge" {
			_ = c.PgConn().Conn().Close()
		}
		if q.SQL == "commit" && v.commits == 0 && v.before != nil {
			v.pause(ctx, v.before)
		}
		return context.WithValue(ctx, membershipEnd327{}, v)
	}
	return ctx
}
func (v *membershipAttempt327) pause(ctx context.Context, at chan chan struct{}) {
	release := make(chan struct{})
	select {
	case at <- release:
	case <-ctx.Done():
		return
	}
	select {
	case <-release:
	case <-ctx.Done():
	}
}
func (*membershipProbe327) TraceQueryEnd(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryEndData) {
	if v, ok := ctx.Value(membershipLast327{}).(*membershipAttempt327); ok && q.Err == nil {
		if v.drop == "reader" {
			// Cut only this test connection at the transport boundary.
			// The driver's IsClosed state has not been updated.
			_ = c.PgConn().Conn().Close()
		} else {
			v.pause(ctx, v.lastRead)
		}
	}
	if v, ok := ctx.Value(membershipEnd327{}).(*membershipAttempt327); ok && q.Err == nil {
		if v.commits == 0 {
			v.commit = q.CommandTag.String() == "COMMIT"
			v.rollback = q.CommandTag.String() == "ROLLBACK"
		}
		if q.CommandTag.String() == "COMMIT" {
			v.commits++
			if v.drop == "owner" && v.commits == 1 {
				_ = c.Close(ctx)
			}
			if v.commits == 1 && v.after != nil {
				v.pause(ctx, v.after)
			}
			if v.commits == 2 && v.proved != nil {
				v.pause(ctx, v.proved)
			}
		}
	}
}

type memberClock327 struct{ seen, idle, absolute time.Time }

func TestMembershipReplay327(t *testing.T) {
	hire := prepareHireAssignment(t, "归组原件核验", bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2026-11-01"}, legalSetup206(t), true)
	x := payrollForAssignment(t, hire, "MONTH", "100000", false)
	h := x.f
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.permitPayroll()
	group := x.payGroup("REPLAY", "CALENDAR", 10)
	other := x.payGroup("OTHER", "CALENDAR", 11)
	probe := &membershipProbe327{}
	x.restartTracing(probe)
	m := x.newPeriodClerk()
	var post string
	for _, g := range viewMgmt(t, m.root, "grants?subject="+m.account).Grants {
		if g.Purpose == "employment" {
			post = g.ID
		}
	}
	if post == "" {
		t.Fatal("未找到原任职许可")
	}
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "本企业计薪归属", EffectiveOn: "1900-01-01", Actions: []string{"payroll.assign"}}, NewScope: &a.Definition{Kind: "scope", Name: "企业归组", TargetKind: "enterprise", TargetID: m.enterprise}, NewFields: &a.Definition{Kind: "fields", Name: "核算金额", Read: []string{"amount"}}}, 200)["target"].(string)
	assign := func(end *time.Time) string {
		grant := a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: m.account, Source: "duty"}
		if end != nil {
			grant.Source = "proxy"
			grant.Until = end
		}
		return m.cmd(m.root, grant, 200)["target"].(string)
	}
	duty := assign(nil)
	n1 := m.clerk
	id := func(exclude string) string {
		var s string
		must(t, h.admin.QueryRow(h.ctx, "SELECT session_id::text FROM access.session WHERE principal_id=$1 AND session_id::text<>$2 ORDER BY last_seen_at DESC LIMIT 1", m.account, exclude).Scan(&s))
		return s
	}
	now := func() time.Time {
		var at time.Time
		must(t, h.admin.QueryRow(h.ctx, "SELECT clock_timestamp()").Scan(&at))
		return at
	}
	until := func(day time.Time) {
		_, e := h.admin.Exec(h.ctx, "SELECT pg_sleep_until($1::timestamptz)", day)
		must(t, e)
		if now().Before(day) {
			t.Fatal("未等至数据库截止")
		}
	}
	times := func(which string) (v memberClock327) {
		must(t, h.admin.QueryRow(h.ctx, "SELECT last_seen_at,idle_expires_at,absolute_expires_at FROM access.session WHERE principal_id=$1 AND session_id::text=$2", m.account, which).Scan(&v.seen, &v.idle, &v.absolute))
		return
	}
	firstID := id("")
	n2 := h.login("query-clerk", m.password)
	nextID := id(firstID)
	key, path := f.NewID(), x.term+"/membership"
	receipt := payrollAPI + "/setup-receipts/" + key
	body := func(percent string) planBody {
		return planBody{"from": "2027-04-01", "basis": "首次计薪归属", "shares": []planBody{{"groupId": group["id"], "percent": percent}}}
	}
	cmd := body("100")
	cmd["shares"].([]planBody)[0]["eligibility"] = "BASE_ONLY"
	snapshot := func() [2]memberClock327 { return [2]memberClock327{times(firstID), times(nextID)} }
	check := func(v *membershipAttempt327, prior [2]memberClock327, index int, lower, upper time.Time) {
		t.Helper()
		if !v.commit || v.rollback || v.updates != 1 || v.stamp.Before(lower.Add(-time.Microsecond)) || v.stamp.After(upper.Add(time.Microsecond)) {
			t.Fatal("本次活动次数、落账或认证时刻不符", v.commit, v.rollback, v.updates, v.stamp, lower, upper)
		}
		stamp := v.stamp.UTC().Truncate(time.Microsecond)
		w := &prior[index]
		if stamp.After(w.seen) {
			w.seen = stamp
		}
		idle := stamp.Add(30 * time.Minute)
		if idle.After(w.absolute) {
			idle = w.absolute
		}
		if idle.After(w.idle) {
			w.idle = idle
		}
		got := snapshot()
		for i, c := range prior {
			if !c.seen.Equal(got[i].seen) || !c.idle.Equal(got[i].idle) || !c.absolute.Equal(got[i].absolute) {
				t.Fatal("会话活动与认证钟不符", i, c, got[i])
			}
		}
	}
	prior, lower := snapshot(), now()
	v := &membershipAttempt327{}
	probe.active.Store(v)
	n1.client.Transport = lostMembership327{}
	_, _, e := n1.response("POST", path, cmd, key)
	n1.client.Transport = nil
	probe.active.Store(nil)
	if !errors.Is(e, lostReply327) {
		t.Fatal("未截获首笔归组成功应答", e)
	}
	check(v, prior, 0, lower, now())
	var revision string
	must(t, h.admin.QueryRow(h.ctx, "SELECT revision::text FROM payroll.setup_receipt WHERE subject_id=$1 AND request_id=$2 AND operation='membership'", m.account, key).Scan(&revision))
	private := func(out planBody) bool {
		for _, field := range []string{"basis", "shares", "assignmentId", "assignmentSource", "from", "recordNumber"} {
			if _, exists := out[field]; exists {
				return true
			}
		}
		return false
	}
	passive := func(b *browser, ok bool) {
		t.Helper()
		before := snapshot()
		attempt := &membershipAttempt327{}
		probe.active.Store(attempt)
		code, out, err := b.response("GET", receipt, nil, "")
		probe.active.Store(nil)
		must(t, err)
		if private(out) || ok && (len(out) != 5 || out["operator"] == nil || out["recordedAt"] == nil || code != 200 || out["revision"] != revision || out["operation"] != "membership" || out["target"] != x.id) || !ok && ((code != 403 && code != 404) || out["revision"] != nil || out["target"] != nil) || attempt.updates != 0 || !reflect.DeepEqual(before, snapshot()) {
			t.Fatal("被动查回内容或活动不符", ok, code, out["operation"], out["target"], out["revision"], attempt.updates)
		}
	}
	passive(n1, true)
	passive(n2, true)
	passive(x.b, false)
	original := func(row planBody) {
		t.Helper()
		shares, ok := row["shares"].([]any)
		if !ok || len(shares) != 1 {
			t.Fatal("原答份额数不符")
		}
		share, ok := shares[0].(planBody)
		if !ok || share["groupId"] != group["id"] || share["groupRevision"] != group["revision"] || row["from"] != cmd["from"] || row["revision"] != revision || row["assignmentId"] != x.id || row["basis"] != cmd["basis"] || share["percent"] != "100" {
			t.Fatal("原号未得原归属", row["revision"], row["assignmentId"], row["shares"])
		}
	}
	prior, lower = snapshot(), now()
	beforeHead := &membershipAttempt327{}
	probe.active.Store(beforeHead)
	code, row, err := n2.response("POST", path, cmd, key)
	probe.active.Store(nil)
	must(t, err)
	if code != 200 {
		t.Fatal("原件仍为现行归属时重送失败", code, row["code"], beforeHead.recorded, beforeHead.commits)
	}
	original(row)
	check(beforeHead, prior, 1, lower, now())
	t.Log("现行归属原申请号重送", code, "认证", beforeHead.stamp, "活动次数", beforeHead.updates)
	verifyPlan := func(v *membershipAttempt327, n int) {
		t.Helper()
		if v.lookups != 4 || v.reader == 0 || v.reader == v.owner || v.readerCalls == 0 {
			t.Fatal("取证路径不符", v.lookups, v.readerCalls)
		}
		payers, bindings := 1, 0
		if n == 2 {
			payers, bindings = 4, 4
		}
		want := map[string]int{"setup_receipt": 1, "membership_revision": 1, "membership_original": 1, "membership_share": n, "group_revision": n, "group_original": n, "share_payer_use": payers, "share_use_binding": bindings}
		seen, returned := map[string]float64{}, map[string]float64{}
		for i, stmt := range v.plans {
			if strings.Contains(stmt.SQL, "setup_result(") {
				t.Fatal("不应逐份额嵌套取原件")
			}
			rows, e := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+stmt.SQL, stmt.Args...)
			must(t, e)
			type result struct{ Plan appliedNode327 }
			tree, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]result])
			must(t, e)
			if len(tree) != 1 || tree[0].Plan.Rows != float64([]int{1, n, payers, bindings}[i]) {
				t.Fatal("归组明细未按实件返回", i, tree[0].Plan.Rows)
			}
			var walk func(appliedNode327)
			walk = func(node appliedNode327) {
				if node.Table != "" {
					seen[node.Table] += (node.Rows + node.Filter + node.JoinFilter + node.Recheck) * float64(node.Loops)
					returned[node.Table] += node.Rows * float64(node.Loops)
					t.Log("归组原件表、访问、返回、筛除、循环、命中、读块", node.Table, node.Kind, node.Rows, node.Filter+node.JoinFilter+node.Recheck, node.Loops, node.Hits, node.Reads)
				}
				for _, child := range node.Plans {
					walk(child)
				}
			}
			walk(tree[0].Plan)
		}
		for name, count := range want {
			if _, ok := seen[name]; !ok || seen[name] > float64(2*count+2) || returned[name] > float64(count) {
				t.Fatal("按原修订核证放大", name, count, seen[name], returned[name])
			}
		}
		t.Log("原号份额、核证、主连接及并行保护连接调用", n, v.lookups, v.calls, v.readerCalls, seen)
	}
	verifyPlan(beforeHead, 1)
	// Real purpose history. Two references per share from the second segment.
	purposes := "/api/v1/legal-entities/" + x.sample.entity + "/purposes"
	addPurpose := func(kind, target string) {
		current := x.b.call("GET", purposes, nil, "", 200)
		data := planBody{"id": f.NewID(), "role": "payroll", "kind": kind, "from": "2027-05-01", "basis": "五月起核对付款适用范围"}
		change := planBody{"row": data, "expectedVersion": current["version"]}
		if kind == "declaration" {
			data["requireBU"], data["requireLocation"] = true, true
			for _, a := range current["rows"].([]any) {
				row := a.(planBody)
				if row["role"] == "payroll" && row["kind"] == kind {
					change["insertAfter"] = row["id"]
				}
			}
		} else {
			data["target"] = target
		}
		x.b.call("POST", purposes, change, f.NewID(), 200)
	}
	addPurpose("bu", x.sample.bu)
	addPurpose("location", x.sample.locations[0])
	addPurpose("declaration", "")
	later := body("80")
	later["shares"] = []planBody{{"groupId": group["id"], "percent": "80", "eligibility": "INHERIT"}, {"groupId": other["id"], "percent": "20"}}
	later["expectedVersion"], later["correct"] = revision, true
	nextKey := f.NewID()
	blocked := snapshot()
	missingBinding := n1.call("POST", path, later, nextKey, 409)
	if missingBinding["code"] != "M02_PURPOSE_UNAVAILABLE" || !reflect.DeepEqual(blocked, snapshot()) || h.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE request_id=$1", nextKey) != 0 {
		t.Fatal("未获付款绑定读取权却产生归组或活动")
	}
	// Match the other isolated access fixtures in newPeriodClerk. Do not
	// give this assignment clerk either role administration or payroll read.
	h.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
 SELECT instance_id,gen_random_uuid(),$2,scope_kind,scope_id,action,read_fields,write_fields
 FROM access.subject_grant WHERE principal_id=$1 AND action IN ('bu.read','location.read')`, x.b.subject, m.account)
	h.exec("UPDATE access.policy_guard SET policy_no=policy_no+1")
	if n := h.scalar("SELECT count(distinct action) FROM access.subject_grant WHERE principal_id=$1 AND action in ('bu.read','location.read') AND 'name'=ANY(read_fields)", m.account); n != 2 {
		t.Fatal("缺适用范围名称读权", n)
	}
	successor := n1.call("POST", path, later, nextKey, 200)
	if successor["revision"] == revision {
		t.Fatal("后继归组未落账")
	}
	two := &membershipAttempt327{}
	probe.active.Store(two)
	again := n2.call("POST", path, later, nextKey, 200)
	probe.active.Store(nil)
	if !reflect.DeepEqual(successor, again) {
		t.Fatal("两份额继承归组失真")
	}
	verifyPlan(two, 2)
	verifyPlan(beforeHead, 1)
	// Damage only the disposable instance after both changes were made
	// through the real command. Restore the exact original after each probe.
	swap := func(table, column string, bad any, input planBody, request string, rev any) {
		position := "1"
		if bad == "EXCEPT:unknown" {
			position = "2"
		}
		t.Helper()
		query := "UPDATE payroll." + table + " SET " + column + "=$1 WHERE revision=$2 AND position1=" + position
		edit := func(value any) {
			tx, e := h.admin.Begin(h.ctx)
			must(t, e)
			defer tx.Rollback(h.ctx)
			_, e = tx.Exec(h.ctx, "ALTER TABLE payroll."+table+" DISABLE TRIGGER immutable_fact")
			must(t, e)
			res, e := tx.Exec(h.ctx, query, value, rev)
			must(t, e)
			if res.RowsAffected() != 1 {
				t.Fatal("错件布置未命中", column)
			}
			_, e = tx.Exec(h.ctx, "ALTER TABLE payroll."+table+" ENABLE TRIGGER immutable_fact")
			must(t, e)
			must(t, tx.Commit(h.ctx))
		}
		var prior *string
		must(t, h.admin.QueryRow(h.ctx, "SELECT "+column+"::text FROM payroll."+table+" WHERE revision=$1 AND position1="+position, rev).Scan(&prior))
		before := snapshot()
		edit(bad)
		defer edit(prior)
		trace := &membershipAttempt327{}
		probe.active.Store(trace)
		status, out, e := n2.response("POST", path, input, request)
		probe.active.Store(nil)
		must(t, e)
		if status != 503 || private(out) || out["revision"] != nil || !reflect.DeepEqual(snapshot(), before) || trace.recorded != 0 || trace.updates != 0 {
			t.Fatal("错件交答或记活动", column, status)
		}
		t.Log("错件未交答、未记活动", column, status)
	}
	swap("membership_share", "group_revision", other["revision"], cmd, key, revision)
	swap("membership_share", "employer_id", f.NewID(), cmd, key, revision)
	swap("membership_share", "eligibility", "REGULAR", cmd, key, revision)
	swap("membership_share", "eligibility", "REGULAR", later, nextKey, successor["revision"])
	swap("membership_share", "eligibility", "EXCEPT:unknown", later, nextKey, successor["revision"])
	swap("share_payer_use", "until", "2027-03-31", cmd, key, revision)
	x.measureMembershipReplay327(n2, cmd, key, revision)
	func() {
		// Retain the writer's place, leave no spare connection for the reader.
		pool := h.runtime.Pool
		for i := int32(1); i < pool.Stat().MaxConns(); i++ {
			conn, e := pool.Acquire(h.ctx)
			must(t, e)
			defer conn.Release()
		}
		before := snapshot()
		start := time.Now()
		out := n2.call("POST", path, cmd, key, 503)
		if private(out) || out["revision"] != nil || !reflect.DeepEqual(before, snapshot()) || time.Since(start) > 3*time.Second {
			t.Fatal("无交答保护连接时未及时拒绝")
		}
		t.Log("池中仅余一连接，拒绝续期与交答", time.Since(start))
	}()
	n2.call("POST", path, later, key, 409)
	n2.call("POST", path, cmd, f.NewID(), 409)
	type response struct {
		status int
		body   planBody
		err    error
	}
	send := func(trace *membershipAttempt327) <-chan response {
		ch := make(chan response, 1)
		probe.active.Store(trace)
		go func() {
			code, body, err := n2.response("POST", path, cmd, key)
			probe.active.Store(nil)
			ch <- response{code, body, err}
		}()
		return ch
	}
	timed := func(mode string, cut time.Time) {
		t.Helper()
		prior, lower := snapshot(), now()
		attempt := &membershipAttempt327{before: make(chan chan struct{}), after: make(chan chan struct{})}
		if mode == "lateRead" {
			attempt.lastRead = make(chan chan struct{})
		}
		if mode == "lateDelivery" {
			attempt.proved = make(chan chan struct{})
		}
		ch := send(attempt)
		var entered time.Time
		observe := func(gate chan chan struct{}, delay bool) time.Time {
			select {
			case result := <-ch:
				t.Fatal("未获归组提交屏障", mode, result.status, result.err)
			case <-time.After(8 * time.Second):
				t.Fatal("归组提交观测超时", mode)
			case release := <-gate:
				defer close(release)
				if gate == attempt.before {
					entered = now()
					if !entered.Before(cut) {
						t.Fatal("终检时已过截止，无法观测限内终检", mode, entered, cut)
					}
				}
				if delay {
					until(cut)
				}
				measured := now()
				if mode == "lateReceive" && gate == attempt.after {
					until(cut)
				}
				return measured
			}
			return time.Time{}
		}
		start := observe(attempt.before, mode == "lateCommit")
		end := observe(attempt.after, false)
		if mode == "lateRead" {
			observe(attempt.lastRead, true)
		}
		if mode == "lateDelivery" {
			observe(attempt.proved, true)
		}
		r := <-ch
		received := now()
		must(t, r.err)
		if attempt.recorded != 1 || !attempt.commit {
			t.Fatal(mode, "取答事务未实交", attempt.recorded, r.status)
		}
		switch mode {
		case "lateCommit", "lateReceive":
			if r.status != 503 || private(r.body) || r.body["revision"] != nil || attempt.updates != 0 || attempt.commits != 1 || !reflect.DeepEqual(prior, snapshot()) {
				t.Fatal(mode, "未证及时却交答或延期", r.status, attempt.updates, attempt.commits)
			}
		case "lateDelivery", "lateRead":
			if r.status != 403 || private(r.body) || r.body["revision"] != nil || attempt.commits != 2 {
				t.Fatal("交付前失权没有扣答", r.status, attempt.commits)
			}
			check(attempt, prior, 1, lower, entered)
		default:
			if r.status != 200 || attempt.commits != 2 {
				t.Fatal(mode, "未收到原答", r.status, attempt.commits)
			}
			original(r.body)
			check(attempt, prior, 1, lower, entered)
		}
		t.Log("按原号取答的条件活动、实交、归并、HTTP", mode, attempt.recorded, attempt.commits, attempt.updates, r.status)
		if mode == "timely" && !received.Before(cut) || mode == "lateCommit" && start.Before(cut) || mode == "lateReceive" && (!end.Before(cut) || received.Before(cut)) {
			t.Fatal("未证实指定时段", mode, start, end, cut, received)
		}
		t.Log("归组重送", mode, "认证", attempt.stamp, "终检后入等", entered, "提交前后", start, end, "截止", cut, "收答后", received, "原空闲截止", prior[1].idle, "实存空闲截止", times(nextID).idle, "绝对截止", prior[1].absolute)
	}

	// A dead connection after the first COMMIT leaves only a pending
	// event. The next independently authenticated request sees it under
	// lock and uses exactly its original time.
	for _, drop := range []string{"owner", "merge", "reader"} {
		before := snapshot()
		initial := now()
		v := &membershipAttempt327{drop: drop}
		r := <-send(v)
		must(t, r.err)
		if r.status != 503 || private(r.body) || r.body["revision"] != nil || !v.commit {
			t.Fatal("断连仍交答或未按期提交", drop, r.status)
		}
		if drop != "reader" {
			if !reflect.DeepEqual(before, snapshot()) || drop == "owner" && v.updates != 0 || drop == "merge" && v.updates != 1 {
				t.Fatal("待证即延期")
			}
			var pending time.Time
			must(t, h.admin.QueryRow(h.ctx, "SELECT replay_authenticated FROM access.session WHERE session_id=$1", nextID).Scan(&pending))
			passive(n2, true)
			recovering := &membershipAttempt327{}
			retry := <-send(recovering)
			must(t, retry.err)
			if retry.status != 200 || len(recovering.attempts) != 2 || !recovering.attempts[0].Equal(pending) || !times(nextID).seen.Equal(recovering.attempts[1]) {
				t.Fatal("他窗未按原认证时刻独立归并", retry.status, recovering.updates)
			}
			original(retry.body)
		} else {
			check(v, before, 1, initial, now())
		}
		if h.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND replay_activity IS NOT NULL", nextID) != 0 {
			t.Fatal("重复归并")
		}
		t.Log("断连，活动及交答分别核实", drop, r.status, v.updates)
	}

	m.revoke(post)
	employment := m.role("employment", "enterprise", m.enterprise)
	issue := func(from, cut *time.Time) string {
		source := "duty"
		if cut != nil {
			source = "proxy"
		}
		rows := m.root.call("GET", "/api/v1/access/query-targets?subject="+m.account+"&role="+employment.ID, nil, "", 200)
		for _, entry := range rows["rows"].([]any) {
			d := entry.(planBody)
			if d["id"] == x.id {
				return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: employment.ID, Scope: employment.Scope, Fields: employment.Fields, QueryTarget: x.id, TargetVersion: d["version"].(string), Source: source, From: from, Until: cut}, 200)["target"].(string)
			}
		}
		t.Fatal("缺少可授权任职")
		return ""
	}
	deadline := func() time.Time { return now().Add(4 * time.Second) }
	for _, mode := range []string{"timely", "lateCommit", "lateReceive", "lateDelivery", "lateRead"} {
		cut := deadline()
		issue(nil, &cut)
		passive(n1, true)
		timed(mode, cut)
		if mode == "timely" {
			passive(n2, true)
			until(cut)
		}
		passive(n1, false)
		passive(n2, false)
	}
	hold := func(what string, cut, resume time.Time, want int) {
		t.Helper()
		tx, err := h.admin.Begin(h.ctx)
		must(t, err)
		defer tx.Rollback(h.ctx)
		tag, err := tx.Exec(h.ctx, "SELECT 1 FROM access.session WHERE principal_id=$1 AND session_id::text=$2 FOR UPDATE", m.account, nextID)
		must(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatal("未锁住第二次登录")
		}
		prior, lower := snapshot(), now()
		attempt := &membershipAttempt327{}
		ch := send(attempt)
		pid := tx.Conn().PgConn().PID()
		waitForBlockedTransaction(t, h, pid)
		if h.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int=any(pg_blocking_pids(pid)) AND query LIKE '%FROM access.session%FOR UPDATE%'", pid) != 1 {
			t.Fatal("实际等待点不是本次登录终检")
		}
		entered := now()
		if !entered.Before(cut) {
			t.Fatal("未在限内入等", what)
		}
		until(resume)
		must(t, tx.Commit(h.ctx))
		result := <-ch
		must(t, result.err)
		if result.status != want || attempt.updates > 1 || attempt.updates == 1 && (attempt.stamp.Before(lower.Add(-time.Microsecond)) || attempt.stamp.After(entered.Add(time.Microsecond))) {
			t.Fatal("等待后状态或认证钟不符", what, result.status, attempt.updates, attempt.stamp, lower, entered)
		}
		if want == 200 {

			check(attempt, prior, 1, lower, entered)
			original(result.body)
		} else if private(result.body) || result.body["revision"] != nil || attempt.commit || !attempt.rollback || !reflect.DeepEqual(prior, snapshot()) {
			t.Fatal("等待后失效仍得原答或留下活动", what, result.status, attempt.updates, attempt.commit, attempt.rollback)
		}
		t.Log("归组等待", what, lower, entered, cut, resume, now(), result.status, "认证", attempt.stamp, "活动更新", attempt.updates, "提交", attempt.commit, "回滚", attempt.rollback)
	}
	cut := deadline()
	issue(nil, &cut)
	hold("已用任职权截止", cut, cut, 403)
	passive(n1, false)
	passive(n2, false)
	for _, gap := range []time.Duration{time.Second, 0} {
		cut = deadline()
		from := cut.Add(gap)
		issue(nil, &cut)
		post = issue(&from, nil)
		want := 403
		if gap == 0 {
			want = 200
		}
		hold("任职接替间隔"+gap.String(), cut, from, want)
		passive(n1, true)
		passive(n2, true)
		if gap != 0 {
			m.revoke(post)
		}
	}
	m.revoke(duty)
	cut = deadline()
	assign(&cut)
	hold("归组权截止", cut, cut, 403)
	passive(n1, false)
	passive(n2, false)
	assign(nil)
	passive(n1, true)
	passive(n2, true)
	// The witness has already proved a timely first commit and is holding
	// the updated login row. No other window may decide expiry or renew it
	// by relying on a still-uncommitted extension.
	for _, drop := range []string{"", "merge"} {
		cutoff := deadline()
		h.exec("UPDATE access.session SET idle_expires_at=$2 WHERE session_id=$1", nextID, cutoff)
		prior, lower := snapshot(), now()
		attempt := &membershipAttempt327{merging: make(chan chan struct{}), drop: drop}
		ch := send(attempt)
		var held time.Time
		func() {
			var release chan struct{}
			select {
			case release = <-attempt.merging:
			case r := <-ch:
				t.Fatal("归并前已返回", r.status, r.err)
			case <-time.After(8 * time.Second):
				t.Fatal("归并屏障未取得")
			}
			defer close(release)
			// The other requests use the same login but do not belong to the
			// active replay trace. Restore it before releasing the paused COMMIT.
			probe.active.Store(nil)
			defer probe.active.Store(attempt)
			held = now()
			if !held.Before(cutoff) || attempt.updates != 1 || attempt.commits != 1 {
				t.Fatal("未捕获及时证明与实交之间的窗口")
			}
			until(cutoff)
			for _, uri := range []string{receipt, "/api/v1/session"} {
				status, out, e := n2.response("GET", uri, nil, "")
				must(t, e)
				if status != 503 || private(out) || out["revision"] != nil || out["target"] != nil || out["principal"] != nil || !reflect.DeepEqual(snapshot(), prior) {
					t.Fatal("归并持锁时其他窗口读到了未决活动", status, out["code"])
				}
			}
		}()
		r := <-ch
		must(t, r.err)
		t.Log("归并待提交", drop, held, "原空闲截止", cutoff, "两读均503，放行后", now(), r.status)
		if drop == "" {
			if r.status != 200 || attempt.commits != 2 {
				t.Fatal("及时证明后提交却不可用", r.status, r.body["code"])
			}
			original(r.body)
			check(attempt, prior, 1, lower, held)
			passive(n2, true)
			n2.call("GET", "/api/v1/session", nil, "", 200)
		} else {
			if r.status != 503 || private(r.body) || r.body["revision"] != nil || attempt.commits != 1 {
				t.Fatal("归并回退后交答", r.status)
			}
			for _, uri := range []string{receipt, "/api/v1/session"} {
				status, out, e := n2.response("GET", uri, nil, "")
				must(t, e)
				if status != 401 || private(out) || out["revision"] != nil || out["target"] != nil || out["principal"] != nil || !reflect.DeepEqual(snapshot(), prior) {
					t.Fatal("归并回退后过期登录恢复", status, out["code"])
				}
			}
			prev := nextID
			n2 = h.login("query-clerk", m.password)
			nextID = id(firstID)
			if nextID == prev {
				t.Fatal("重新登录仍取到原会话")
			}
			passive(n2, true)
		}
	}
	// Shorten the second login only in this disposable instance. The
	// production handler and its database clock remain unchanged.
	for _, absolute := range []bool{false, true} {
		cut = deadline()
		which := "空闲"
		if absolute {
			which = "绝对及空闲同刻"
			// First demonstrate a successful capped renewal. Idle cannot be
			// later than the absolute deadline in the actual session schema.
			capAt := now().Add(time.Minute)
			_, err := h.admin.Exec(h.ctx, "UPDATE access.session SET idle_expires_at=$3::timestamptz-interval '30 seconds',absolute_expires_at=$3 WHERE principal_id=$1 AND session_id::text=$2", m.account, nextID, capAt)
			must(t, err)
			timed("timely", capAt)
			if !times(nextID).idle.Equal(capAt) {
				t.Fatal("主动重送未受绝对截止约束")
			}
			cut = deadline()
		}
		var actual time.Time
		must(t, h.admin.QueryRow(h.ctx, "UPDATE access.session SET idle_expires_at=$3,absolute_expires_at=CASE WHEN $4 THEN $3 ELSE absolute_expires_at END WHERE principal_id=$1 AND session_id::text=$2 RETURNING least(idle_expires_at,absolute_expires_at)", m.account, nextID, cut, absolute).Scan(&actual))
		hold("第二次登录"+which, actual, actual, 401)
		passive(n1, true)
		if !absolute {
			prev := nextID
			n2 = h.login("query-clerk", m.password)
			nextID = id(firstID)
			if nextID == prev {
				t.Fatal("未取得独立新登录")
			}
			passive(n2, true)
		}
	}
	if h.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE subject_id=$1 AND request_id=$2 AND revision=$3", m.account, key, revision) != 1 || h.scalar("SELECT count(*) FROM payroll.membership_revision WHERE assignment_id=$1", x.id) != 2 || h.scalar("SELECT count(*) FROM payroll.setup_receipt WHERE subject_id=$1 AND operation='membership'", m.account) != 2 {
		t.Fatal("原归组或后继次数不符")
	}
}

// Use the real store with its original ports. Count socket exchanges on
// a separate pool so test setup and observation reads cannot enter totals.
func (x *payrollCase) measureMembershipReplay327(b *browser, cmd planBody, key, revision string) {
	t, h := x.t, x.f
	cred := resultCredentials(t, b)
	cred.Write = true
	input, e := json.Marshal(cmd)
	must(t, e)
	var in p.MembershipInput
	must(t, json.Unmarshal(input, &in))
	store := *h.runtime.Payroll.(*paydb.Store)
	cfg := store.Pool.Config()
	cfg.MaxConns, cfg.MinConns = 4, 0
	tr := &trace326{}
	rounds := departmentProbe327(cfg.ConnConfig, nil)
	cfg.ConnConfig.Tracer = tr
	pool, e := pgxpool.NewWithConfig(h.ctx, cfg)
	must(t, e)
	defer pool.Close()
	store.Pool = pool
	func() {
		for i := 0; i < 4; i++ {
			c, e := pool.Acquire(h.ctx)
			must(t, e)
			defer c.Release()
			must(t, c.Ping(h.ctx))
		}
	}()
	for _, n := range []int64{1, 1, 2} {
		rounds.Store(0)
		calls, sql := tr.calls.Load(), tr.sql.Load()
		start := make(chan struct{})
		done := make(chan error, n)
		var received atomic.Int64
		for i := int64(0); i < n; i++ {
			go func() {
				<-start
				auth := cred
				auth.RequestID = f.NewID()
				done <- store.AssignGroup(h.ctx, auth, x.id, key, in, func(answer p.Membership) bool {
					if answer.Revision == revision && answer.Assignment == x.id && answer.Basis == in.Basis && len(answer.Shares) == 1 {
						received.Add(1)
					}
					return true
				})
			}()
		}
		at := time.Now()
		close(start)
		for i := int64(0); i < n; i++ {
			must(t, <-done)
		}
		if received.Load() != n {
			t.Fatal("并发原号错答")
		}
		// PgConn.Ping performs one simple-query exchange per successful
		// handoff below the pgx QueryTracer layer.
		calls, sql = tr.calls.Load()-calls+n, tr.sql.Load()-sql+n
		t.Log("同登录重送并发数、驱动、语句、实际往返、时长", n, calls, sql, rounds.Load(), time.Since(at))
		if calls > 84*n || sql > 96*n || rounds.Load() < calls || rounds.Load() > 155*n {
			t.Fatal("同号重送访问放大")
		}
	}
}
