//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// X03 must resolve the actual M02 declarations before M11 and M12 have
// anything to offer. Never replace the runtime target resolver in this test.
func TestStatutoryPrincipal327(t *testing.T) {
	const day = "2025-07-01"
	const path = "/api/v1/access/scope-candidates"
	h := legalSetup206(t)
	m := newQueryManager(h.f, h.f.instance)
	type decl struct{ entity, path, role, id string }
	save := func(d decl, until string) {
		t.Helper()
		current := h.b.call("GET", d.path, nil, "", 200)
		r := planBody{"id": d.id, "role": d.role, "kind": "declaration", "basis": "合成主体用途", "from": day}
		if until != "" {
			r["until"] = until
		}
		h.b.call("POST", d.path, planBody{"expectedVersion": current["version"], "row": r}, f.NewID(), 200)
	}
	create := func(code string, roles ...string) decl {
		id := h.create(code, "CN", "legal_person")["id"].(string)
		d := decl{entity: id, path: legal206Path + "/" + id + "/purposes"}
		for _, role := range roles {
			d.role, d.id = role, f.NewID()
			save(d, "")
		}
		return d
	}
	employer := create("DIR327E", "employer")
	withholding := create("DIR327T", "withholding")
	sponsor := create("DIR327S", "contribution")
	both := create("DIR327B", "withholding", "contribution")
	empty := func() {
		t.Helper()
		if m.scalar("SELECT count(*) FROM tax.withholding_scope") != 0 || m.scalar("SELECT count(*) FROM contribution.agency_account") != 0 {
			t.Fatal("主体首授不应创建扣缴或参缴账户")
		}
	}
	empty()
	for _, tc := range []struct {
		kind, action, field string
		valid, other        decl
	}{
		{"tax_principal", "tax.setup.read", "taxSetup", withholding, sponsor},
		{"contribution_principal", "contribution.setup.read", "contributionSetup", sponsor, withholding},
	} {
		query := func(at string, want ...string) {
			t.Helper()
			q := a.ScopeSearch{Dimension: tc.kind, StatutoryAt: a.OptionalText(at), Search: "DIR327", Page: 1}
			m.clerk.call("POST", path, q, "", 403)
			v := m.root.call("POST", path, q, "", 200)
			var page a.ScopePage
			b, err := json.Marshal(v)
			must(t, err)
			must(t, json.Unmarshal(b, &page))
			var got []string
			for _, r := range page.Rows {
				if r.Name != "合成法律实体 "+r.Code {
					t.Fatal("主体名称不符", r)
				}
				got = append(got, r.ID)
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || page.Total != len(got) {
				t.Fatal(tc.kind, at, got, page.Total, want)
			}
		}
		query("2025-06-30")
		query(day, tc.valid.entity, both.entity)
		role := func(id string) a.ManagementCommand {
			return firstRole(a.Definition{TargetKind: tc.kind, TargetID: id, StatutoryAt: day}, tc.action, tc.field, "")
		}
		m.cmd(m.root, role(employer.entity), 403)
		m.cmd(m.root, role(tc.other.entity), 403)
		m.cmd(m.clerk, role(tc.valid.entity), 403)
		actual := m.cmd(m.root, role(tc.valid.entity), 200)["target"].(string)
		var scope, fields string
		for _, d := range viewMgmt(t, m.root, "roles?object="+actual).Versions {
			if d.ID == actual {
				scope, fields = d.Scope, d.Fields
			}
		}
		if scope == "" || fields == "" {
			t.Fatal("未返回首授所选职责范围")
		}
		reuse := func() a.ManagementCommand {
			return a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "引用现有主体" + tc.kind, Scope: scope, Fields: fields, EffectiveOn: "1900-01-01", Actions: []string{tc.action}}}
		}
		m.cmd(m.root, reuse(), 200)
		issue := a.ManagementCommand{Operation: "grant.issue", Request: f.NewID(), Subject: m.account, Role: actual, ConfigID: actual, Source: "duty"}
		m.cmd(m.clerk, issue, 403)
		grant := m.cmd(m.root, issue, 200)["target"].(string)
		if m.root.call("GET", "/api/v1/access/submissions/"+issue.Request, nil, "", 200)["target"] != grant {
			t.Fatal("原授权查回不符")
		}
		measure := func(issued int, want ...string) {
			t.Helper()
			measurePrincipal327(m, tc.action, day, issued, want)
		}
		measure(1, tc.valid.entity)
		duplicate := firstIssue(m.managementFixture, m.account, role(tc.valid.entity), nil)
		measure(2, tc.valid.entity)
		second := firstIssue(m.managementFixture, m.account, role(both.entity), nil)
		measure(3, tc.valid.entity, both.entity)
		if tc.kind == "tax_principal" {
			measureRoot327(m, tc.kind, day, 4)
			for _, letter := range "ABCDEFGH" {
				create("EXTRA327"+string(letter), "employer")
			}
			query(day, tc.valid.entity, both.entity)
			measureRoot327(m, tc.kind, day, 12)
			measure(3, tc.valid.entity, both.entity)
		}
		m.revoke(duplicate)
		m.revoke(second)
		m.revoke(grant)
		measure(0)
		checkPrincipalExpiry327(m, tc.action, tc.valid.entity, day, actual)
		if m.cmd(m.root, issue, 200)["target"] != grant || m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", grant) != 2 {
			t.Fatal("重送原授权不能恢复已撤销的权利")
		}
		// The candidate was valid when selected. Backdate the declaration
		// boundary before an independent repeat grant and role publication.
		d := tc.valid
		current := h.b.call("GET", d.path, nil, "", 200)
		edit := planBody{"id": d.id, "role": d.role, "kind": "declaration", "basis": "修订适用日起点", "from": "2025-07-02"}
		body := planBody{"expectedVersion": current["version"], "row": edit}
		h.b.call("POST", d.path, body, f.NewID(), 409)
		for _, r := range current["rows"].([]any) {
			original := r.(planBody)
			if original["id"] == d.id {
				edit["revision"] = original["revision"]
			}
		}
		h.b.call("POST", d.path, body, f.NewID(), 200)
		query(day, both.entity)
		query("2025-07-02", tc.valid.entity, both.entity)
		before := []int{m.scalar("SELECT count(*) FROM access.grant_revision"), m.scalar("SELECT count(*) FROM access.policy_version")}
		m.cmd(m.root, role(tc.valid.entity), 403)
		m.cmd(m.root, reuse(), 403)
		issue.Request = f.NewID()
		m.cmd(m.root, issue, 403)
		if before[0] != m.scalar("SELECT count(*) FROM access.grant_revision") || before[1] != m.scalar("SELECT count(*) FROM access.policy_version") {
			t.Fatal("主体用途变更后创建了新授权或职责")
		}
		empty()
		t.Log(tc.kind, "无账户两项候选，同主体双用途，非根拒绝，首授撤权重送，改期拒绝新发布、引用和授予", grant)
	}
}

type principalTrace327 struct {
	trace326
	rounds         atomic.Int64
	names          []pgx.TraceQueryStartData
	locks          []string
	clock, session int
}

func (tr *principalTrace327) TraceQueryStart(ctx context.Context, conn *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch {
	case strings.HasPrefix(q.SQL, "SELECT h.legal_entity_id::text,h.code,d.name"):
		q.Args = slices.Clone(q.Args)
		tr.names = append(tr.names, q)
	case strings.HasPrefix(q.SQL, "SELECT legal_entity_id FROM organization.legal_entity") && strings.HasSuffix(q.SQL, "FOR SHARE"):
		tr.locks = append(tr.locks, q.Args[1].(string))
	case strings.Contains(q.SQL, "clock_timestamp()"):
		tr.clock++
		if strings.Contains(q.SQL, "FROM access.session") {
			tr.session++
		}
	}
	return tr.trace326.TraceQueryStart(ctx, conn, q)
}

func measurePrincipal327(m *queryManager, action, day string, issued int, ids []string) {
	t := m.t
	t.Helper()
	origin, err := url.Parse(m.server.URL)
	must(t, err)
	cred := a.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value}
	store := m.runtime.Payroll.(*paydb.Store)
	cfg := m.runtime.Pool.Config().ConnConfig.Copy()
	tr := &principalTrace327{}
	countExchanges327(cfg, &tr.rounds)
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(m.ctx, cfg)
	must(t, err)
	defer conn.Close(m.ctx)
	slices.Sort(ids)
	before := sessionTimes326(m.clerk)
	for pass := 0; pass < 2; pass++ {
		err = pgx.BeginFunc(m.ctx, conn, func(tx pgx.Tx) error {
			guard, e := m.runtime.Management.(*accessdb.Store).StatutoryGuard(m.ctx, tx, cred, []string{action})
			if e != nil {
				return e
			}
			ctx := dbtx.With(guard.Bind(m.ctx), tx)
			var op *taxdb.Operator
			if action == "tax.setup.read" {
				svc, e := store.RegularTax(ctx, guard)
				if e != nil {
					return e
				}
				op = svc.(*taxdb.Operator)
			}
			tr.names = nil
			tr.locks = nil
			tr.clock, tr.session = 0, 0
			tr.rounds.Store(0)
			calls, statements := tr.calls.Load(), tr.sql.Load()
			var got []string
			if op != nil {
				result, err := op.Choices(ctx, tax.Browse{Purpose: "principal", Page: 1, BusinessAt: day})
				if issued == 0 {
					if !matchesTaxDenial327(err) {
						t.Fatalf("无权取名 %v", err)
					}
				} else if err != nil {
					return err
				}
				for _, v := range result.Items {
					if v.Label != "合成法律实体 "+v.Code || v.ID != v.Authority || !f.ValidID(v.SourceVersion) || v.Capabilities["create"].Allowed {
						t.Fatal("扣缴配置主体或权限不符", v)
					}
					got = append(got, v.ID)
				}
			} else {
				svc := store.Contributions.(*contribdb.Store).WithGuard(guard)
				result, err := svc.Choices(ctx, guard, c.Browse{Purpose: "principal", Page: 1, BusinessAt: day})
				if err != nil {
					return err
				}
				for _, v := range result.Items {
					if v.ID != v.Authority || !f.ValidID(v.SourceVersion) || v.Capabilities["create"].Allowed {
						t.Fatal("参缴主体用途或权限不符", v)
					}
					got = append(got, v.ID)
				}
			}
			slices.Sort(got)
			calls, statements, rounds := tr.calls.Load()-calls, tr.sql.Load()-statements, tr.rounds.Load()
			t.Log("候选动作、冷热、份数、主体数、驱动、语句、往返、时钟、会话、锁、取名", action, pass, issued, len(ids), calls, statements, rounds, tr.clock, tr.session, len(tr.locks), len(tr.names))
			limit, extra, clocks := 4+int64(14*len(ids)), int64(9), 2+2*len(ids)
			if op == nil {
				extra, clocks = 10, 2+4*len(ids)
				if issued == 0 {
					limit, extra = 3, 2
				}
			} else if issued == 0 {
				limit, extra, clocks = 1, 0, 0
			}
			if pass == 1 {
				extra = 0
			}
			if calls != statements || calls > limit || rounds > limit+extra || tr.session > clocks || tr.clock > clocks {
				t.Error("授权或目录往返随重复授权增加", issued, calls, statements, rounds, tr.session, tr.clock)
			}
			if !slices.Equal(got, ids) {
				t.Fatal("未按授权去重", got, ids)
			}
			locks := slices.Clone(ids)
			names := 0
			if op != nil && len(ids) > 0 {
				locks = append(locks, ids...)
				names = 1
			}
			if !slices.Equal(tr.locks, locks) || len(tr.names) != names {
				t.Fatal("跨主体加锁或重复取名", tr.locks, len(tr.names))
			}
			if names != 0 {
				q := tr.names[0]
				if !slices.Equal(q.Args[1].([]string), ids) {
					t.Fatal("越权取名")
				}
				rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
				if e != nil {
					return e
				}
				for _, plan := range []taxRead327{taxPlan327(t, rows), taxPrepared327(t, ctx, tx, q)} {
					t.Log("按编号取名", issued, plan.total, plan.scans)
					for _, table := range []string{"legal_entity", "legal_entity_read", "legal_purpose_source", "legal_purpose_member"} {
						if plan.total[table] != float64(len(ids)) {
							t.Error("读取与目标不符", table, len(ids), plan.total[table])
						}
					}
				}
			}
			return guard.ValidateUse()
		})
		must(t, err)
	}
	if before != sessionTimes326(m.clerk) {
		t.Fatal("被动查询改变会话")
	}
}

func matchesTaxDenial327(e error) bool {
	var v *f.Fault
	return errors.As(e, &v) && v.Status == 403 && v.Code == "M11_ACCESS"
}

func checkPrincipalExpiry327(m *queryManager, action, owner, day, role string) {
	t, ctx := m.t, m.ctx
	t.Helper()
	domain, _, _ := strings.Cut(action, ".")
	path := "/api/v1/" + domain + "/choices?purpose=principal&page=1&businessAt=" + day
	var until time.Time
	must(t, m.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '4 seconds'").Scan(&until))
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: m.account, Source: "duty", Until: &until}, 200)
	before := sessionTimes326(m.clerk)
	tx, e := m.admin.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, "SELECT legal_entity_id FROM organization.legal_entity WHERE instance_id=$1 AND legal_entity_id=$2 FOR UPDATE", m.instance, owner)
	must(t, e)
	// The M02 read lock has a two-second timeout. Enter its wait just
	// before the cutoff and verify an actual waiter on the same entity.
	_, e = tx.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", until.Add(-time.Second))
	must(t, e)
	done := make(chan struct{})
	var status int
	var result planBody
	var failure error
	go func() {
		defer close(done)
		status, result, failure = m.clerk.response("GET", path, nil, "")
	}()
	waitForBlockedTransaction(t, m.fixture, tx.Conn().PgConn().PID())
	_, e = tx.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", until)
	must(t, e)
	must(t, tx.Rollback(ctx))
	<-done
	must(t, failure)
	if status != 403 || result["code"] != "ACCESS_DENIED" || result["items"] != nil || before != sessionTimes326(m.clerk) {
		t.Fatal("等主体锁过期仍返回目录或记录活动", status, result["code"])
	}
	t.Log(action, "等主体锁跨期未交付，未记活")
}

// Once-input submission asks the full guard for its actions before taking
// the receipt lock. An equivalent tax grant must not interrupt that use.
func inputHandover327(m *queryManager, owner string, group, body planBody, request, submit string) planBody {
	t, ctx := m.t, m.ctx
	t.Helper()
	const path = payrollAPI + "/inputs"
	wait := func(until time.Time, want int) planBody {
		t.Helper()
		blocker, err := m.admin.Begin(ctx)
		must(t, err)
		defer blocker.Rollback(ctx)
		must(t, dbtx.Lock(dbtx.With(ctx, blocker), "payroll/once-receipt/"+m.instance+"/"+m.account+"/submit/"+request))
		done := make(chan struct{})
		var status int
		var result planBody
		var failure error
		go func() {
			defer close(done)
			status, result, failure = m.clerk.response("POST", path, body, request)
		}()
		waitForBlockedTransaction(t, m.fixture, blocker.Conn().PgConn().PID())
		var reached time.Time
		must(t, blocker.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&reached))
		_, err = blocker.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", until)
		must(t, err)
		must(t, blocker.Rollback(ctx))
		<-done
		must(t, failure)
		if !reached.Before(until) {
			t.Fatal("未在首份授权截止前阻塞于原号锁", want)
		}
		t.Log("一次输入阻塞于原号锁时距授权截止、返回", until.Sub(reached), status)
		if status != want {
			t.Fatal("一次输入等锁后判权", status, want, result["code"])
		}
		return result
	}
	deadline := func() time.Time {
		var until time.Time
		must(t, m.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&until))
		return until
	}
	m.revoke(submit)
	action := firstRole(a.Definition{TargetKind: "payroll_attribution", TargetID: m.instance}, a.PayrollInputSubmit, "", "inputOperation inputAmount")
	role := m.cmd(m.root, action, 200)["target"].(string)
	until := deadline()
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Until: &until,
		Attribution: &a.PayrollScope{Payer: a.ScopeValue{ID: owner}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}}, 200)
	before := sessionTimes326(m.clerk)
	wait(until, 403)
	if m.scalar("SELECT count(*) FROM payroll.once_input_receipt WHERE request_id=$1", request) != 0 || m.scalar("SELECT count(*) FROM payroll.once_input_revision") != 0 || before != sessionTimes326(m.clerk) {
		t.Fatal("送交权中断仍有新增")
	}
	grant := grantCalculationRole(m, m.account, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, group)
	defer m.revoke(grant)
	authority := func() string {
		d := a.Definition{TargetKind: "tax_principal", TargetID: owner, StatutoryAt: "2027-04-20"}
		return m.cmd(m.root, firstRole(d, "tax.setup.read", "taxSetup", ""), 200)["target"].(string)
	}
	first, next := authority(), authority()
	until = deadline()
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: first, ConfigID: first, Source: "duty", Until: &until}, 200)
	successor := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: next, ConfigID: next, Source: "duty", From: &until}, 200)["target"].(string)
	defer m.revoke(successor)
	out := wait(until, 200)
	again := m.clerk.call("POST", path, body, request, 200)
	if again["revision"] != out["revision"] || m.scalar("SELECT count(*) FROM payroll.once_input_receipt WHERE request_id=$1", request) != 1 || m.scalar("SELECT count(*) FROM payroll.once_input_revision") != 1 {
		t.Fatal("等价税权接替后一次输入重复")
	}
	t.Log("送交截止无新增，复权同号等税权同刻接替成功，重送一笔")
	return out
}

// Measure M02 separately after the root's actual scope-candidates request.
// No guard or viewer work is included in the one-statement directory budget.
func measureRoot327(m *queryManager, kind, day string, size int) {
	t := m.t
	t.Helper()
	if n := m.scalar("SELECT count(*) FROM organization.legal_entity WHERE instance_id=$1", m.instance); n != size {
		t.Fatal("主体背景不符", n, size)
	}
	cfg := m.runtime.Pool.Config().ConnConfig.Copy()
	tr := &principalTrace327{}
	countExchanges327(cfg, &tr.rounds)
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(m.ctx, cfg)
	must(t, e)
	defer conn.Close(m.ctx)
	must(t, pgx.BeginFunc(m.ctx, conn, func(tx pgx.Tx) error {
		ctx := dbtx.With(m.ctx, tx)
		directory := m.runtime.Management.(*accessdb.Store).StatutoryTargets
		// EXPLAIN rounds "Rows Removed by Filter" per loop. On the
		// dual-role entity this overcounts by one. Count the physical
		// fetches on this connection, outside the measured call.
		members := func() int {
			var n int
			must(t, tx.QueryRow(ctx, "SELECT seq_tup_read+idx_tup_fetch FROM pg_stat_xact_user_tables WHERE schemaname='organization' AND relname='legal_purpose_member'").Scan(&n))
			return n
		}
		for pass := 0; pass < 2; pass++ {
			before := members()
			tr.names = nil
			tr.rounds.Store(0)
			calls, statements := tr.calls.Load(), tr.sql.Load()
			rows, e := directory(ctx, kind, nil, f.Period{From: day, Until: "2025-07-02"})
			if e != nil {
				return e
			}
			calls, statements, rounds := tr.calls.Load()-calls, tr.sql.Load()-statements, tr.rounds.Load()
			read := members() - before
			t.Log("管理全目录规模、冷热、驱动、语句、往返、返回、用途实读", size, pass, calls, statements, rounds, len(rows), read)
			if read != size+1 {
				t.Error("应只读取现版用途，双用途主体有两行", read, size+1)
			}
			if len(rows) != 2 || len(tr.names) != 1 || len(tr.locks) != 0 || calls != 1 || statements != 1 || rounds != int64(2-pass) {
				t.Fatal("全目录越界或重复读取")
			}
		}
		q := tr.names[0]
		if q.Args[1].([]string) != nil {
			t.Fatal("管理全目录未按原合同取件")
		}
		rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		if e != nil {
			return e
		}
		for _, p := range []taxRead327{taxPlan327(t, rows), taxPrepared327(t, ctx, tx, q)} {
			t.Log("管理全目录规模、计划、按节点还原含取整", size, p.total, p.scans)
			for table, want := range map[string]int{"legal_entity": size, "legal_entity_read": 2, "legal_purpose_source": size} {
				if p.total[table] != float64(want) {
					t.Error("管理全目录读取不符", table, p.total[table], want)
				}
			}
			if !slices.ContainsFunc(p.scans, func(scan planScan326) bool {
				return scan.Table == "legal_purpose_member" && scan.Kind == "Index Scan" && scan.Loops == size
			}) {
				t.Error("未按主体读取当前用途", p.scans)
			}
		}
		return nil
	}))
}
