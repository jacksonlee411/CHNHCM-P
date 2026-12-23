//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	bank "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// This probe is attached only to one receiving connection, never to an
// application pool. The planner sees the exact argument types and IDs.
type channelTrace327 struct {
	calls, locks, batches, writes int
	repeated                      bool
	reads                         map[string]pgx.TraceQueryStartData
	rows                          map[string]int64
}
type channelProbe327 struct{}

func (tr *channelTrace327) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "EXPLAIN ") || strings.HasPrefix(q.SQL, "SELECT count(*) FROM "+string('"')) {
		return ctx
	}
	tr.calls++
	var kind string
	switch {
	case strings.Contains(q.SQL, "FROM tax.promise c JOIN tax.regular_assessment t USING") && strings.Contains(q.SQL, "t.current_net"):
		kind = "promise"
	case strings.Contains(q.SQL, "SELECT assignment_id::text,payer_id::text,cents FROM tax.promise_payee"):
		kind = "promise_payee"
	case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM tax.income_evidence"):
		kind = "stored_income"
	case strings.HasPrefix(q.SQL, "SELECT ledger_id::text FROM tax.regular_assessment"):
		kind = "ledger_by_assessment"
	case strings.Contains(q.SQL, "FROM tax.ledger_entry e JOIN tax.promise c"):
		kind = "confirmed_entries"
	case strings.Contains(q.SQL, "FROM tax.promise c JOIN tax.regular_assessment a USING") && strings.Contains(q.SQL, "SELECT EXISTS"):
		kind = "pending"
	case strings.Contains(q.SQL, "JOIN LATERAL (SELECT member_id,planned_date FROM tax.regular_assessment"):
		kind = "commitment"
	case strings.Contains(q.SQL, "FROM tax.ledger l"):
		kind = "ledger"
	case strings.Contains(q.SQL, "FROM tax.opening o"):
		kind = "opening"
	case strings.Contains(q.SQL, "FROM tax.opening_month"):
		kind = "opening_month"
	case strings.Contains(q.SQL, "FROM tax.ledger_entry WHERE"):
		kind = "last_entry"
	case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM payment.local_credit\n"):
		kind = "reversal_source"
	case strings.HasPrefix(q.SQL, "SELECT event_id=$3 AND attempt_id=$4"):
		kind = "reversal_original"
	case strings.HasPrefix(q.SQL, "SELECT coalesce(sum(cents),0) FROM payment.local_reversal"):
		kind = "reversal_total"
	case strings.Contains(q.SQL, "FROM accepted c"):
		kind = "event"
	case strings.HasPrefix(q.SQL, "SELECT EXISTS (SELECT FROM payment.local_reversal x\n JOIN payment.attempt a"):
		kind = "period_reversal"
	case strings.Contains(q.SQL, "SELECT EXISTS(SELECT FROM payment.local_reversal x JOIN payment.attempt a"):
		kind = "reversal"
	case strings.Contains(q.SQL, "FROM tax.income_evidence WHERE") && !strings.Contains(q.SQL, "SELECT EXISTS"):
		kind = "income"
	case strings.Contains(q.SQL, "FROM payment.attempt a LEFT JOIN payment.attempt_line"):
		kind = "attempt_line"
	case strings.Contains(q.SQL, "FROM payment.observation o LEFT JOIN"):
		kind = "observation"
	case strings.Contains(q.SQL, "FROM payment.local_credit c JOIN payment.local_credit_line"):
		kind = "local_credit_line"
	case strings.Contains(q.SQL, "SELECT EXISTS (SELECT FROM payment.channel_reply"):
		kind = "channel_reply"
	case strings.HasPrefix(q.SQL, "SELECT ") && strings.Contains(q.SQL, "FROM tax."):
		kind = "missing"
	case len(q.Args) > 0:
		if v, ok := q.Args[0].(string); ok && strings.HasPrefix(v, "payment/reference/") {
			tr.locks++
		}
	}
	if kind != "" {
		q.Args = append([]any(nil), q.Args...)
		if _, ok := tr.reads[kind]; ok {
			tr.repeated = true
		}
		tr.reads[kind] = q
		return context.WithValue(ctx, channelProbe327{}, kind)
	}
	return ctx
}
func (tr *channelTrace327) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, r pgx.TraceQueryEndData) {
	if name, ok := ctx.Value(channelProbe327{}).(string); ok {
		tr.rows[name] += r.CommandTag.RowsAffected()
	}
}
func (tr *channelTrace327) TraceCopyFromStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceCopyFromStartData) context.Context {
	tr.batches++
	tr.calls++
	return ctx
}
func (tr *channelTrace327) TraceCopyFromEnd(_ context.Context, _ *pgx.Conn, r pgx.TraceCopyFromEndData) {
	tr.writes += int(r.CommandTag.RowsAffected())
}

func TestLocalPaymentAuthority327(t *testing.T) {
	h := fresh(t)
	x := &payrollCase{t: t, f: h}
	s := &bank.Store{Instance: h.instance}
	subject := f.NewID()
	apply := func(src p.Source, in p.Command) (out p.Attempt) {
		t.Helper()
		must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
			var e error
			out, e = s.Apply(dbtx.With(h.ctx, tx), subject, f.NewID(), src, in, func() error { return nil })
			return e
		}))
		return
	}
	period := f.NewID()
	var prior p.Source
	makeCredit := func(n int) (bank.LocalCredit, p.Source) {
		src := p.Source{Current: true, Person: f.NewID(), Period: period, Result: f.NewID(), Month: "2025-08"}
		if prior.Person != "" {
			src.Person = prior.Person
			src.Payees = append(src.Payees, prior.Payees...)
		}
		first := len(src.Payees)
		for i := range n {
			src.Payees = append(src.Payees, p.Payee{Assignment: f.NewID(), Payer: f.NewID(), Cents: int64(i+1) * 10000})
		}
		a := apply(src, p.Command{Action: "prepare"})
		if len(a.Lines) != n {
			t.Fatal("应付行数不符", n, len(a.Lines))
		}
		c := bank.LocalCredit{Person: src.Person, Period: src.Period, Result: src.Result, Request: a.ID, Event: f.NewID(), Revision: "1", PaidOn: "2025-08-25"}
		for i, l := range a.Lines {
			v := src.Payees[first+i]
			c.Lines = append(c.Lines, p.CreditLine{Line: l.ID, Assignment: v.Assignment, Payer: v.Payer, Cents: v.Cents, Reference: f.NewID()})
		}
		return c, src
	}
	save := func(c bank.LocalCredit) error {
		return pgx.BeginFunc(h.ctx, h.admin, func(tx pgx.Tx) error { return s.ImportLocalCredit(dbtx.With(h.ctx, tx), c) })
	}
	for _, name := range []string{"payment.local_credit", "payment.local_credit_line", "payment.local_reversal", "tax.income_evidence"} {
		var legal bool
		must(t, h.runtime.Pool.QueryRow(h.ctx, "SELECT has_table_privilege(current_user,$1,'INSERT,UPDATE,DELETE,TRUNCATE') OR has_any_column_privilege(current_user,$1,'INSERT,UPDATE')", name).Scan(&legal))
		if legal {
			t.Fatal("应用可写独立原件", name)
		}
	}
	c1, _ := makeCredit(1)
	c2, _ := makeCredit(1)
	c2.Lines[0].Reference = c1.Lines[0].Reference
	var won, lost error
	x.contend327("payment.local_credit", func() { won = save(c1) }, func() { lost = save(c2) }, "payment/reference/"+h.instance+"/"+c1.Lines[0].Reference)
	must(t, won)
	requirePaymentConflict(t, lost)
	if h.scalar("SELECT count(*) FROM payment.local_credit") != 1 || h.scalar("SELECT count(*) FROM payment.local_credit_line") != 1 {
		t.Fatal("同一回执重复占用")
	}
	late, src := makeCredit(1)
	apply(src, p.Command{Action: "credit", Request: late.Request, Line: late.Lines[0].Line, Amount: "100", Reference: late.Lines[0].Reference})
	requirePaymentConflict(t, save(late))
	c2.Lines[0].Reference = f.NewID()
	x.failInserts326(func() error { return save(c2) }, pgx.Identifier{"payment", "local_credit"}, pgx.Identifier{"payment", "local_credit_line"})
	tr := &channelTrace327{}
	cfg := h.admin.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(h.ctx, cfg)
	must(t, err)
	defer conn.Close(h.ctx)
	requests, lines := 0, 0
	for _, n := range []int{1, 2, 12} {
		c, src := makeCredit(n)
		for stage := range 3 {
			again := stage != 0
			observations := int64(0)
			if stage == 2 {
				for i, l := range c.Lines {
					apply(src, p.Command{Action: "credit", Request: c.Request, Line: l.Line, Reference: l.Reference, Amount: fmt.Sprint((i + 1) * 100)})
				}
				if got := apply(src, p.Command{Action: "query", Request: c.Request}); got.Status != "CREDITED" {
					t.Fatal("原请求未核实", n)
				}
				observations = int64(n + 1)
			}
			*tr = channelTrace327{reads: map[string]pgx.TraceQueryStartData{}, rows: map[string]int64{}}
			// Inspect the committed, pre-insert state from the same role before
			// the single writer commits. The replay consequently sees the full original.
			var a, b runtime.MemStats
			must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
				runtime.ReadMemStats(&a)
				if err := s.ImportLocalCredit(dbtx.With(h.ctx, tx), c); err != nil {
					return err
				}
				runtime.ReadMemStats(&b)
				tr.plans(h, "payment")
				return nil
			}))
			t.Log("原件接收 Go 进程分配字节（含探针）", b.TotalAlloc-a.TotalAlloc)
			t.Logf("本地回执 %d 行 重送 %t 驱动 %d 锁 %d 批写 %d 行 %d 读取 %v", n, again, tr.calls, tr.locks, tr.batches, tr.writes, tr.rows)
			if tr.repeated || tr.locks != n || tr.rows["attempt_line"] != int64(n) || tr.rows["observation"] != observations || tr.calls > n+9 {
				t.Fatal("付款读取超出上限")
			}
			if again {
				if tr.calls > n+6 || tr.rows["local_credit_line"] != int64(n) || tr.batches != 0 || len(tr.reads) != 3 {
					t.Fatal("回执重送未按原行核实")
				}
			} else if tr.rows["local_credit_line"] != 0 || tr.batches != 1 || tr.writes != n || len(tr.reads) != 4 {
				t.Fatal("新件未批写")
			}
		}
		// Roll back this branch after observing both the new reversal and
		// an identical repeat, so the next issue keeps its original balance.
		line := c.Lines[0]
		reversal := bank.LocalReversal{Result: c.Result, Revision: c.Revision, PaidOn: c.PaidOn, Person: c.Person, Period: c.Period, Request: c.Request, Event: c.Event, Line: line.Line, Reference: line.Reference, Reversal: f.NewID(), ReversedOn: "2025-08-26", Cents: 1}
		tx, err := conn.Begin(h.ctx)
		must(t, err)
		for _, again := range []bool{false, true} {
			*tr = channelTrace327{reads: map[string]pgx.TraceQueryStartData{}, rows: map[string]int64{}}
			must(t, s.ImportLocalReversal(dbtx.With(h.ctx, tx), reversal))
			limit := 7
			if again {
				limit = 5
			}
			if tr.repeated || tr.calls > limit || tr.rows["reversal_source"] != 1 || tr.rows["attempt_line"] != int64(n) || tr.rows["observation"] != int64(n+1) ||
				!again && (tr.rows["reversal_total"] != 1 || tr.rows["reversal_original"] != 0) ||
				again && (tr.rows["reversal_total"] != 0 || tr.rows["reversal_original"] != 1) {
				t.Fatal("渠道撤回核原行次数", tr.calls, tr.rows)
			}
			t.Log("撤回原件，不含外层事务", n, "行 重送", again, "驱动", tr.calls, "读取", tr.rows)
			if again {
				tr.plans(h, "payment", tx)
			} else {
				tr.plans(h, "payment")
			}
		}
		must(t, tx.Rollback(h.ctx))
		requests++
		lines += n
		*tr = channelTrace327{reads: map[string]pgx.TraceQueryStartData{}, rows: map[string]int64{}}
		must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
			got, e := s.Desk(dbtx.With(h.ctx, tx), src)
			if e == nil && len(got.Records) != 1 {
				t.Fatal("本次付款记录", len(got.Records))
			}
			return e
		}))
		t.Log("同人同月有到账原件", requests, "请求", lines, "行，驱动", tr.calls, "读取", tr.rows)
		if tr.repeated || tr.calls != 5 || len(tr.reads) != 3 || tr.rows["period_reversal"] != 1 || tr.rows["attempt_line"] != int64(lines) || tr.rows["observation"] != int64(lines+requests) {
			t.Fatal("全期实付记录不齐或重复读取")
		}
		tr.plans(h, "payment")
		prior = src
	}
}

func (tr *channelTrace327) plans(h *fixture, schema string, current ...pgx.Tx) {
	t := h.t
	t.Helper()
	cumulative := map[string]float64{}
	// Read-only probes use the pre-insert snapshot. Visit the write-back
	// last so a populated table is never compared to its earlier empty size.
	names := make([]string, 0, len(tr.reads))
	for name := range tr.reads {
		if name != "stored_income" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	if _, ok := tr.reads["stored_income"]; ok {
		names = append(names, "stored_income")
	}
	for _, name := range names {
		q := tr.reads[name]
		if name == "missing" {
			t.Error("税账查询未归类")
		}
		explain := "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) " + q.SQL
		var rows pgx.Rows
		var e error
		if name == "stored_income" || schema == "payment" && len(current) > 0 {
			rows, e = current[0].Query(h.ctx, explain, q.Args...)
		} else {
			rows, e = h.admin.Query(h.ctx, explain, q.Args...)
		}
		must(t, e)
		perTable := map[string]float64{}
		planAccess326(t, rows, name, perTable)
		for table, visits := range perTable {
			domain := schema
			if name == "event" || name == "reversal" || name == "observation" || name == "attempt_line" {
				domain = "payment"
			}
			all := pgx.Identifier{domain, table}.Sanitize()
			var total int
			if name == "stored_income" || schema == "payment" && len(current) > 0 {
				must(t, current[0].QueryRow(h.ctx, "SELECT count(*) FROM "+all).Scan(&total))
			} else {
				total = h.scalar("SELECT count(*) FROM " + all)
			}
			cumulative[all] += visits
			t.Log("查询", name, "表", table, "含过滤行", visits, "全表", total)
			if cumulative[all] > float64(2*total) {
				t.Error("本次原件相关查询访问过多", all, cumulative[all], total)
			}
		}
	}
	t.Log("本次取证累计访问", cumulative)
}

// M11 uses the same commitment and transfer lookup for bank originals
// and withholding confirmations. No fabricated original or promise is inserted.
func measurePromise327(h *fixture, req tax.CommitRequest, commit tax.Commitment, day, authority string) {
	t := h.t
	t.Helper()
	tr := &channelTrace327{reads: map[string]pgx.TraceQueryStartData{}, rows: map[string]int64{}}
	cfg := h.admin.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(h.ctx, cfg)
	must(t, err)
	defer conn.Close(h.ctx)
	taxes := &taxdb.RegularStore{Store: &taxdb.Store{Instance: h.instance}, Payments: &bank.Store{Instance: h.instance}}
	ref := taxdb.LocalPromiseRef{ID: commit.ID, Revision: req.ID, Result: req.Result, Person: req.Person, Period: req.Period, Authority: authority}
	var lines []p.CreditLine
	for _, v := range req.Transfers {
		lines = append(lines, p.CreditLine{Assignment: v.Assignment, Payer: v.Payer, Cents: v.Cents, Line: f.NewID(), Reference: f.NewID()})
	}
	must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error { return taxes.CheckLocalPayment(dbtx.With(h.ctx, tx), ref, day, lines) }))
	n := len(lines)
	t.Log("常规承诺", n, "行，驱动", tr.calls, "取件", tr.rows)
	if tr.repeated || tr.calls > 15 || tr.rows["promise"] != 1 || tr.rows["promise_payee"] != int64(n) {
		t.Fatal("重复读取承诺或转账行")
	}
	tr.plans(h, "tax")
}

func measureReceipt327(h *fixture, req tax.CommitRequest, commit tax.Commitment, in taxdb.IndependentIncome) {
	t := h.t
	t.Helper()
	tr := &channelTrace327{}
	cfg := h.admin.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(h.ctx, cfg)
	must(t, err)
	defer conn.Close(h.ctx)
	taxes := &taxdb.RegularStore{Store: &taxdb.Store{Instance: h.instance}, Payments: &bank.Store{Instance: h.instance}}
	ref := taxdb.LocalPromiseRef{ID: commit.ID, Revision: req.ID, Result: req.Result, Person: req.Person, Period: req.Period, Authority: in.Authority}
	n := len(req.Transfers)
	for _, again := range []bool{false, true} {
		*tr = channelTrace327{reads: map[string]pgx.TraceQueryStartData{}, rows: map[string]int64{}}
		must(t, pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error {
			if e := taxes.AcceptLocalIncome(dbtx.With(h.ctx, tx), ref, in); e != nil {
				return e
			}
			tr.plans(h, "tax", tx)
			return nil
		}))
		t.Log("扣缴实付件", n, "行 重送", again, "驱动", tr.calls, "读取", tr.rows)
		if tr.repeated || tr.rows["promise"] != 1 || tr.rows["promise_payee"] != int64(n) {
			t.Fatal("扣缴原件的承诺重复或遗漏")
		}
		if again {
			if tr.calls > 17 || tr.rows["attempt_line"] != 0 || tr.rows["stored_income"] != 0 || tr.rows["income"] != 1 {
				t.Fatal("扣缴原件重送重取实付")
			}
		} else if tr.calls > 24 || tr.rows["stored_income"] != 1 || tr.rows["attempt_line"] != int64(n) || tr.rows["observation"] != int64(n) || tr.rows["event"] != int64(n) || tr.rows["income"] != 0 || tr.rows["reversal"] != 1 {
			t.Fatal("实际付款明细未一次核齐")
		}
	}
}
