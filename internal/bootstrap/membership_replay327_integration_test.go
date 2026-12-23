//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
	before, after    chan chan struct{}
	updates          int
	stamp            time.Time
	commit, rollback bool
}
type membershipEnd327 struct{}

func (p *membershipProbe327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	v := p.active.Load()
	if v == nil {
		return ctx
	}
	switch {
	case strings.Contains(q.SQL, "UPDATE access.session SET last_seen_at="):
		v.updates++
		for _, arg := range q.Args {
			if t, ok := arg.(pgtype.Timestamptz); ok {
				v.stamp = t.Time
			}
		}
	case q.SQL == "commit" || q.SQL == "rollback":
		if q.SQL == "commit" && v.before != nil {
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
	if v, ok := ctx.Value(membershipEnd327{}).(*membershipAttempt327); ok && q.Err == nil {
		v.commit = q.CommandTag.String() == "COMMIT"
		v.rollback = q.CommandTag.String() == "ROLLBACK"
		if v.commit && v.after != nil {
			v.pause(ctx, v.after)
		}
	}
}

type memberClock327 struct{ seen, idle, absolute time.Time }

func TestMembershipReplay327(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	h := x.f
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.permitPayroll()
	group := x.payGroup("REPLAY", "CALENDAR", 10)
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
		t.Fatal("原件仍为现行归属时重送失败", code)
	}
	original(row)
	check(beforeHead, prior, 1, lower, now())
	t.Log("现行归属原申请号重送", code, "认证", beforeHead.stamp, "活动次数", beforeHead.updates)
	later := body("80")
	later["expectedVersion"], later["correct"] = revision, true
	successor := n1.call("POST", path, later, f.NewID(), 200)
	if successor["revision"] == revision {
		t.Fatal("后继归组未落账")
	}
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
		r := <-ch
		received := now()
		must(t, r.err)
		if r.status != 200 {
			t.Fatal(mode, "未收到原答", r.status)
		}
		original(r.body)
		check(attempt, prior, 1, lower, entered)
		if mode == "timely" && !received.Before(cut) || mode == "lateCommit" && start.Before(cut) || mode == "lateReceive" && (!end.Before(cut) || received.Before(cut)) {
			t.Fatal("未证实指定时段", mode, start, end, cut, received)
		}
		t.Log("归组重送", mode, "认证", attempt.stamp, "终检后入等", entered, "提交前后", start, end, "截止", cut, "收答后", received, "原空闲截止", prior[1].idle, "实存空闲截止", times(nextID).idle, "绝对截止", prior[1].absolute)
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
	for _, mode := range []string{"timely", "lateCommit", "lateReceive"} {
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
