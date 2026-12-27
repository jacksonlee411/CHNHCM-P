//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type exitRoster327 struct {
	forecastRosterSource
	trace                      *departmentTrace327
	reads, batches, statements int
	extra                      bool
}

func (m *exitRoster327) StatutoryPeriods(ctx context.Context, person string, span f.Period) ([]st.StatutoryPeriod, error) {
	m.reads++
	before := *m.trace
	rows, e := m.forecastRosterSource.StatutoryPeriods(ctx, person, span)
	m.batches += m.trace.batches - before.batches
	m.statements += m.trace.calls - before.calls + m.trace.batchSQL - before.batchSQL
	if e == nil && len(rows) == 0 && m.extra {
		// Fault injection at the M04 boundary only. No payroll or tax data
		// is supplied and the real exit projection must not be probed.
		rows = []st.StatutoryPeriod{{Person: person, Assignment: f.NewID(), Period: f.Period{From: "2025-07-15", Until: "2025-07-16"}}}
	}
	return rows, e
}

type exitAdoption327 struct {
	tax.RegularService
	trace                            *departmentTrace327
	links, checks, calls, statements int
	change                           string
}

func (m *exitAdoption327) OriginalCommitment(ctx context.Context, id string) (tax.Commitment, error) {
	m.links++
	orig, e := m.RegularService.OriginalCommitment(ctx, id)
	if e == nil {
		switch m.change {
		case "unreleased":
			orig.Status = "pending"
		case "unrelated":
			orig.ReleaseResult = f.NewID()
		case "both":
			orig.Recognition = f.NewID()
		case "released":
			orig.Status = "released"
		case "wrong":
			orig.Result = f.NewID()
		}
	}
	return orig, e
}
func (m *exitAdoption327) CheckAdoption(ctx context.Context, id string) error {
	m.checks++
	before := *m.trace
	e := m.RegularService.CheckAdoption(ctx, id)
	m.calls += m.trace.calls - before.calls + m.trace.batches - before.batches
	m.statements += m.trace.calls - before.calls + m.trace.batchSQL - before.batchSQL
	return e
}
func checkExit327(t *testing.T, ctx context.Context, store *paydb.Store, user f.Credentials, post, period, head string, probe **evidenceProbe) {
	t.Helper()
	s := *store
	cfg := store.Pool.Config()
	cfg.MaxConns, cfg.MinConns = 1, 0
	tr := new(departmentTrace327)
	rounds := departmentProbe327(cfg.ConnConfig, tr)
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(t, e)
	defer pool.Close()
	s.Pool = pool
	must(t, pool.Ping(ctx))
	for _, stage := range []string{"cold", "repeat", "passive", "day", "wrong", "released"} {
		*tr = departmentTrace327{}
		rounds.Store(0)
		roster := &exitRoster327{forecastRosterSource: store.BalancePosts, trace: tr, extra: stage == "day"}
		s.BalancePosts = roster
		check := &exitAdoption327{trace: tr, change: stage}
		serviceCalls := 0
		*probe = nil
		s.RegularTax = func(ctx context.Context, g a.Guard) (tax.RegularService, error) {
			serviceCalls++
			svc, e := store.RegularTax(ctx, g)
			if e != nil {
				return nil, e
			}
			check.RegularService = svc
			return check, nil
		}
		v, err := s.SettlementView(ctx, user, post, period, stage != "cold" && stage != "repeat")
		calls, statements := tr.calls+tr.batches, tr.calls+tr.batchSQL
		payments := 0
		if *probe != nil {
			payments = (*probe).calls
		}
		t.Log("退出原件、驱动、语句、批、往返、名册次数/批/语句、税务服务/承诺/核证/驱动/语句、付款", stage, calls, statements, tr.batches, rounds.Load(), roster.reads, roster.batches, roster.statements, serviceCalls, check.links, check.checks, check.calls, check.statements, payments)
		if roster.reads != 1 || roster.batches > 1 || roster.statements > 4 || rounds.Load() == 0 {
			t.Fatal("名册读取超限", stage, err)
		}
		switch stage {
		case "day":
			if calls > 196 || statements > 199 || tr.batches > 1 {
				t.Fatal("非空名册查询超限")
			}
			must(t, err)
			if serviceCalls != 0 || check.links != 0 || check.checks != 0 || payments != 0 || v.NeedsReview || v.CanPublish || len(v.Results) == 0 || v.Results[0].ID != head {
				t.Fatal("另岗仍有一日，不应核当前采用", stage)
			}
		case "wrong", "released":
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Status != 409 || !reflect.DeepEqual(v, p.SettlementView{}) || serviceCalls != 1 || check.links != 1 || check.checks != 0 || payments != 0 {
				t.Fatal("原承诺关系错误", stage, err)
			}
		default:
			must(t, err)
			if calls > 608 || statements > 620 || tr.batches > 4 || check.calls > 407 || check.statements > 416 || rounds.Load() > 735 {
				t.Fatal("退出采用核证读取超限")
			}
			if serviceCalls != 1 || check.links != 1 || check.checks != 1 || payments != 1 || !v.NeedsReview || v.CanPublish || len(v.Results) == 0 || v.Results[0].ID != head {
				t.Fatal("历史查看或取件次数不符", stage)
			}
		}
	}
}

// A private test database has a real sealed salary and adoption chain.
// Temporarily hide both M10 links without rewriting an original. Even a
// mistaken success must roll back the two transactional view definitions.
type rollbackExit327 struct {
	a.Guard
	a.CandidateReader
}
type exitLinkTrace327 struct {
	head   string
	checks int
}

func (tr *exitLinkTrace327) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.Contains(q.SQL, "LEFT JOIN payroll.regular_seal s") && strings.Contains(q.SQL, "LEFT JOIN payroll.regular_candidate c") && len(q.Args) > 1 && q.Args[1] == tr.head {
		tr.checks++
	}
	return ctx
}
func (*exitLinkTrace327) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type legacyTax327 struct {
	probe *exitLinkTrace327
	tax.Service
	person, month, revision string
	calls                   int
}

func (l *legacyTax327) Original(ctx context.Context, person, month, revision string) (*tax.Assessment, error) {
	// Candidate projection can legitimately try to find a legacy tax
	// revision first. Only the read after classifying this seal counts.
	if l.probe.checks > 0 {
		l.calls++
		l.person, l.month, l.revision = person, month, revision
	}
	return l.Service.Original(ctx, person, month, revision)
}

func (rollbackExit327) RecordSessionActivity(context.Context) error {
	return errors.New("缺件仍到达登录活动终检")
}
func checkMissingLinks327(t *testing.T, db *fixture, store *paydb.Store, user f.Credentials, post, period, head string) {
	t.Helper()
	s := *store
	tr := &exitLinkTrace327{head: head}
	cfg := db.admin.Config()
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.ConnConfig.Tracer = tr
	pool, err := pgxpool.NewWithConfig(db.ctx, cfg)
	must(t, err)
	defer pool.Close()
	s.Pool = pool
	witness := &legacyTax327{Service: store.Tax, probe: tr}
	s.Tax = witness
	original := s.Guard
	s.Guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		auth, e := original(ctx, tx, cred)
		if e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, "SELECT set_config('test327.exit_head',$1,true)", head); e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `ALTER TABLE payroll.regular_candidate RENAME TO test_exit_candidate;
 ALTER TABLE payroll.regular_seal RENAME TO test_exit_seal;
 CREATE VIEW payroll.regular_candidate AS SELECT c.* FROM payroll.test_exit_candidate c
 WHERE NOT EXISTS(SELECT FROM payroll.sealed_result r WHERE (r.instance_id,r.candidate_id)=(c.instance_id,c.candidate_id)
 AND r.id=current_setting('test327.exit_head')::uuid);
 CREATE VIEW payroll.regular_seal AS SELECT * FROM payroll.test_exit_seal WHERE result_id<>current_setting('test327.exit_head')::uuid`)
		return rollbackExit327{auth, auth.(a.CandidateReader)}, e
	}
	v, e := s.SettlementView(db.ctx, user, post, period, false)
	var f0 *f.Fault
	if !errors.As(e, &f0) || f0.Code != "STATUTORY_ORIGINAL" || !reflect.DeepEqual(v, p.SettlementView{}) {
		t.Fatal("常规封存关联双缺未按目标核税", e, tr.checks, witness.calls, f0)
	}
	if tr.checks != 1 || witness.calls != 1 || db.scalar(`SELECT count(*) FROM payroll.regular_candidate c JOIN payroll.sealed_result r ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id)
 JOIN payroll.pay_period p ON (p.instance_id,p.id)=(r.instance_id,r.period_id)
 WHERE r.id=$1 AND r.person_id=$2 AND c.tax_revision=$3 AND p.month=$4::date`, head, witness.person, witness.revision, witness.month+"-01") != 1 {
		t.Fatal("旧件取证键不符", tr.checks, witness.calls)
	}
	if db.scalar(`SELECT count(*) FROM payroll.regular_seal s JOIN payroll.sealed_result r ON (r.instance_id,r.id)=(s.instance_id,s.result_id)
 JOIN payroll.regular_candidate c ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id) WHERE s.result_id=$1`, head) != 1 {
		t.Fatal("故障注入未回退")
	}
	t.Log("常规封存关联双缺，原税旧式入口拒绝且无结果，回退后原关联各一")
}

func (x *payrollCase) reassignExit327(previous planBody, month, period string) {
	x.t.Helper()
	group := x.group326("EXIT327")
	x.membership(group, month+"-01", "当月改由新组计薪", previous["revision"].(string))
	if x.memberCalendar(group, month, "", "", "")["periodId"] != period {
		x.t.Fatal("改组后工资期不一致")
	}
}

// A post survives in a different group. The clerk holds only the
// original payroll attribution, including both original payers.
func checkExitHistory327(t *testing.T, ctx context.Context, store *paydb.Store, user f.Credentials, post, period, head string, offset bool) {
	t.Helper()
	cases := []string{"original"}
	if offset {
		cases = append(cases, "wrong", "unrelated", "unreleased", "both")
	}
	for _, stage := range cases {
		s := *store
		tr := new(departmentTrace327)
		roster := &exitRoster327{forecastRosterSource: store.BalancePosts, trace: tr}
		s.BalancePosts = roster
		check := &exitAdoption327{trace: tr, change: stage}
		s.RegularTax = func(ctx context.Context, g a.Guard) (tax.RegularService, error) {
			svc, err := store.RegularTax(ctx, g)
			if err != nil {
				return nil, err
			}
			check.RegularService = svc
			return check, nil
		}
		if stage == "original" && offset {
			cfg := store.Pool.Config()
			cfg.MaxConns, cfg.MinConns = 1, 0
			q := new(exitPlans327)
			cfg.ConnConfig.Tracer = q
			pool, e := pgxpool.NewWithConfig(ctx, cfg)
			must(t, e)
			defer pool.Close()
			s.Pool = pool
			defer q.check(t, ctx, store.Pool)
		}
		v, err := s.SettlementView(ctx, user, post, period, true)
		t.Log("改组后持原读权、冲销、名册、承诺、核证、异常", offset, roster.reads, check.links, check.checks, stage, err)
		if check.checks != 0 || offset && (check.links != 1 || roster.reads != 0) || !offset && (check.links != 0 || roster.reads != 1) {
			t.Fatal("改组后不应进一步核采用", stage)
		}
		if stage == "original" {
			must(t, err)
			if v.CanSeal || v.CanPublish || v.NeedsReview || len(v.Results) == 0 || v.Results[0].ID != head || v.Results[0].CanPublish {
				t.Fatal("原组读取不应取得新组办理权或待复核提示")
			}
		} else {
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(v, p.SettlementView{}) {
				t.Fatal("冲销与已释放承诺不符仍有结果", stage)
			}
		}
	}
}

type exitEvidence327 struct {
	pay.EvidenceReader
	order   [][2]string
	taken   map[string]int
	next    string
	failure error
}

func (p *exitEvidence327) PaymentEvidence(ctx context.Context, person, period, result string) (pay.Evidence, error) {
	p.taken[result]++
	p.order = append(p.order, [2]string{period, result})
	v, err := p.EvidenceReader.PaymentEvidence(ctx, person, period, result)
	if err == nil && result == p.next && p.failure != nil {
		return pay.Evidence{}, p.failure
	}
	return v, err
}

func (x *payrollCase) checkExitMonths327(store *paydb.Store, user f.Credentials, period, augustPeriod, july, august string) {
	t, db, ctx := x.t, x.f, x.f.ctx
	t.Helper()
	if july == "" || august == "" || july == august {
		t.Fatal("缺同账两月工资")
	}
	s := *store
	cfg := store.Pool.Config()
	cfg.MaxConns, cfg.MinConns = 1, 0
	tr := new(departmentTrace327)
	rounds := departmentProbe327(cfg.ConnConfig, tr)
	source := &sourceProbe334{departmentTrace327: tr}
	cfg.ConnConfig.Tracer = source
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	s.Pool = pool
	must(t, pool.Ping(ctx))
	before := paymentFacts(db)
	late := errors.New("对应原付款不可用")
	order := [][2]string{{period, july}, {augustPeriod, august}}
	if period > augustPeriod {
		order[0], order[1] = order[1], order[0]
	}
	if period == augustPeriod {
		t.Fatal("两期工资号相同")
	}
	for _, stage := range []string{"cold", "warm", "other", "late", "final"} {
		if stage == "other" {
			x.hire326(327)
		}
		check := &exitAdoption327{trace: tr}
		roster := &exitRoster327{forecastRosterSource: store.BalancePosts, trace: tr}
		s.BalancePosts = roster
		proof := &exitEvidence327{taken: map[string]int{}, next: august}
		expected := order
		if stage == "late" || stage == "final" {
			if stage == "final" {
				proof.next = order[1][1]
			}
			if proof.next == order[0][1] {
				expected = order[:1]
			}
			proof.failure = late
		}
		s.RegularTax = func(ctx context.Context, g a.Guard) (tax.RegularService, error) {
			svc, err := store.RegularTax(ctx, g)
			if err != nil {
				return nil, err
			}
			op := svc.(*taxdb.Operator)
			proof.EvidenceReader = op.Payments
			op.Payments = proof
			check.RegularService = svc
			return check, nil
		}
		*tr = departmentTrace327{}
		rounds.Store(0)
		v, e := s.SettlementView(ctx, user, x.id, period, stage != "cold")
		t.Log("同账两件、驱动、SQL、批、往返、名册/批/语句、承诺、核证/驱动/语句、七月、八月", stage, tr.calls+tr.batches, tr.calls+tr.batchSQL, tr.batches, rounds.Load(), roster.reads, roster.batches, roster.statements, check.links, check.checks, check.calls, check.statements, proof.taken[july], proof.taken[august], e)
		if roster.reads != 1 || roster.batches > 1 || roster.statements > 4 || check.links != 1 || check.checks != 1 || !reflect.DeepEqual(proof.order, expected) {
			t.Fatal("未按工资期锁序核至首个错误", proof.order, expected)
		}
		if tr.calls+tr.batches > 810 || tr.calls+tr.batchSQL > 831 || tr.batches > 7 || rounds.Load() == 0 || rounds.Load() > 940 || check.calls > 673 || check.statements > 691 {
			t.Fatal("退出后两月读取超限", stage)
		}
		if proof.failure != nil {
			var failure *f.Fault
			if !errors.As(e, &failure) || failure.Status != 503 || !errors.Is(e, late) || !reflect.DeepEqual(v, p.SettlementView{}) {
				t.Fatal("同账付款核证失败仍返回七月工资")
			}
		} else {
			must(t, e)
			if !v.NeedsReview || v.CanPublish || len(v.Results) == 0 || v.Results[0].ID != july {
				t.Fatal("两月退出后未显示原工资复核")
			}
		}
		assertPaymentUnchanged(t, db, before)
	}
	source.check(t, store.Pool)
}

// The tax source is locked only after the payroll desk has already
// used the original group. A later grant cannot heal a gap in that use.
func (x *payrollCase) checkExitExpiry327(m *queryManager, clerk *browser, role, period, head string) {
	t, db := x.t, x.f
	t.Helper()
	ctx := db.ctx
	path := x.term + "/settlement?periodId=" + period + "&passive=true"
	for _, gap := range []time.Duration{0, time.Second} {
		func() {
			var until time.Time
			must(t, db.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '6 seconds'").Scan(&until))
			from := until.Add(gap)
			short := m.groupDuty(role, &until, x.group)
			scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: x.group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: x.group["id"].(string)}}}
			next := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope, From: &from}, 200)["target"].(string)
			defer m.revoke(next)
			before := sessionTimes326(clerk)
			blocker, e := db.admin.Begin(ctx)
			must(t, e)
			defer blocker.Rollback(ctx)
			_, e = blocker.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "tax/source/"+db.instance+"/"+x.sample.entity)
			must(t, e)
			done := make(chan jointReply, 1)
			go func() {
				status, body, e := clerk.response("GET", path, nil, "")
				done <- jointReply{status, body, e}
			}()
			payBlocked321(x, blocker.Conn().PgConn().PID())
			var live bool
			must(t, blocker.QueryRow(ctx, "SELECT clock_timestamp() < valid_until FROM access.grant_assignment WHERE instance_id=$1 AND grant_id=$2", db.instance, short).Scan(&live))
			if !live {
				t.Fatal("入等前原组权已到期")
			}
			waitForStoredGrantExpiry(t, db, blocker, short)
			_, e = blocker.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", from)
			must(t, e)
			must(t, blocker.Commit(ctx))
			v := <-done
			must(t, v.err)
			t.Log("退出月，等原税锁，组查阅中断、HTTP、错误码", gap, v.status, v.body["code"])
			if sessionTimes326(clerk) != before {
				t.Fatal("被动重读延长登录活动")
			}
			if gap == 0 {
				rows, _ := v.body["results"].([]any)
				if v.status != 200 || v.body["needsReview"] != true || len(rows) == 0 || rows[0].(planBody)["id"] != head {
					t.Fatal("连续接替丢失原件")
				}
			} else if v.status != 403 || len(v.body) != 2 || v.body["results"] != nil || v.body["needsReview"] != nil {
				t.Fatal("已用原组权中断仍交付内容")
			}
		}()
	}
}

// Record only the three keyed reads while looking at a real reversal.
// Explain with the same application account, never the fixture owner.
type exitPlans327 struct {
	reads map[string]pgx.TraceQueryStartData
}

func (q *exitPlans327) TraceQueryStart(ctx context.Context, _ *pgx.Conn, v pgx.TraceQueryStartData) context.Context {
	var key string
	switch {
	case strings.Contains(v.SQL, "LEFT JOIN payroll.regular_seal s") && strings.Contains(v.SQL, "LEFT JOIN payroll.regular_candidate c"):
		key = "冲销头件"
	case strings.HasPrefix(v.SQL, "SELECT s.commitment_id::text,c.tax_member::text,"):
		key = "原工资"
	case strings.Contains(v.SQL, "JOIN LATERAL (SELECT member_id,planned_date FROM tax.regular_assessment") && strings.Contains(v.SQL, "LEFT JOIN tax.promise_release"):
		key = "原税承诺"
	default:
		return ctx
	}
	if q.reads == nil {
		q.reads = make(map[string]pgx.TraceQueryStartData)
	}
	v.Args = append([]any(nil), v.Args...)
	q.reads[key] = v
	return ctx
}
func (*exitPlans327) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
func (q *exitPlans327) check(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, name := range []string{"冲销头件", "原工资", "原税承诺"} {
		stmt, ok := q.reads[name]
		if !ok {
			t.Fatal("原承诺关联未命中", name)
		}
		rows, e := pool.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+stmt.SQL, stmt.Args...)
		must(t, e)
		type result struct{ Plan appliedNode327 }
		tree, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]result])
		must(t, e)
		if len(tree) != 1 || tree[0].Plan.Rows != 1 {
			t.Fatal("原承诺应仅命中一件", name)
		}
		seen := map[string]float64{}
		var scan func(appliedNode327)
		scan = func(n appliedNode327) {
			if n.Table != "" {
				skipped := n.Filter + n.Recheck + n.JoinFilter
				seen[n.Table] += (n.Rows + skipped) * float64(n.Loops)
				t.Log("退出核证计划、表、访问、返回、筛除、循环、命中、读块", name, n.Table, n.Kind, n.Rows, skipped, n.Loops, n.Hits, n.Reads)
				if n.Loops > 1 || seen[n.Table] > 4 {
					t.Fatal("定向原件读取放大", name, n.Table, seen[n.Table])
				}
			}
			for _, child := range n.Plans {
				scan(child)
			}
		}
		scan(tree[0].Plan)
		want := []string{"sealed_result", "regular_candidate", "regular_seal", "income_proposal"}
		switch name {
		case "冲销头件":
			want = append(want, "regular_reversal")
		case "原税承诺":
			want = []string{"promise", "regular_assessment", "ledger_entry", "promise_release"}
		}
		for _, relation := range want {
			if _, ok := seen[relation]; !ok {
				t.Fatal("未核关联原件", name, relation, seen)
			}
		}
	}
}
