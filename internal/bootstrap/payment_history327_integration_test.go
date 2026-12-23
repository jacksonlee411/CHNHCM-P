//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type paymentProbe327 struct {
	pgx.Tx
	calls        []pgx.TraceQueryStartData
	failReversal bool
	replace      func(string) string
}

func (p *paymentProbe327) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	p.calls = append(p.calls, pgx.TraceQueryStartData{SQL: q, Args: args})
	if p.replace != nil {
		q = p.replace(q)
	}
	return p.Tx.Query(ctx, q, args...)
}
func (p *paymentProbe327) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	p.calls = append(p.calls, pgx.TraceQueryStartData{SQL: q, Args: args})
	if p.failReversal && strings.Contains(q, "payment.local_reversal") {
		return errorPaymentRow327{}
	}
	return p.Tx.QueryRow(ctx, q, args...)
}

type errorPaymentRow327 struct{}

func (errorPaymentRow327) Scan(...any) error { return fmt.Errorf("injected reversal read") }

// Exercise the same Store and application role as the payment desk. An empty
// recovery table is still probed. Never log SQL parameters or sample IDs.
func (p *paymentProbe327) verify(t *testing.T, ctx context.Context, n int, scope string) {
	t.Helper()
	t.Logf("requests=%d %s_calls=%d", n, scope, len(p.calls))
	want := 3
	if n == 0 {
		want = 2
	}
	if len(p.calls) != want {
		t.Errorf("付款读取次数 %d，预期 %d", len(p.calls), want)
		return
	}
	for _, table := range []string{"attempt", "attempt_line", "observation", "payroll_recovery"} {
		var total int
		must(t, p.Tx.QueryRow(ctx, "SELECT count(*) FROM payment."+table).Scan(&total))
		var visits float64
		for _, q := range p.calls {
			if !strings.Contains(q.SQL, "payment."+table) {
				continue
			}
			rows, err := p.Tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
			must(t, err)
			visits += visits326(t, rows, table)
		}
		t.Logf("requests=%d table=%s visits=%.0f total=%d", n, table, visits, total)
		if n > 0 && visits < 1 || visits > 2*float64(max(1, total)) {
			t.Fatalf("%s 访问量 %.0f，表内 %d 行", table, visits, total)
		}
	}
}
func TestPaymentHistory327(t *testing.T) {
	h := fresh(t)
	s := &paydb.Store{Instance: h.instance}
	user := f.NewID()
	must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
		ctx := dbtx.With(h.ctx, tx)
		apply := func(src pay.Source, cmd pay.Command) pay.Attempt {
			t.Helper()
			a, err := s.Apply(ctx, user, f.NewID(), src, cmd, func() error { return nil })
			must(t, err)
			return a
		}
		newSource := func() pay.Source {
			return pay.Source{Person: f.NewID(), Period: f.NewID(), Result: f.NewID(), Current: true, Payees: []pay.Payee{{Assignment: f.NewID(), Payer: f.NewID(), Cents: 10000}}}
		}
		payOne := func(src pay.Source, amount string) pay.Attempt {
			t.Helper()
			a := apply(src, pay.Command{Action: "prepare"})
			if len(a.Lines) != 1 {
				t.Fatal("非预期的增付行数")
			}
			return apply(src, pay.Command{Action: "credit", Request: a.ID, Line: a.Lines[0].ID, Reference: f.NewID(), Amount: amount})
		}
		status := func(src pay.Source, results []string, want string) {
			t.Helper()
			got, err := s.SettlementPaymentStatus(ctx, src.Person, src.Period, results, true)
			must(t, err)
			if got != want {
				t.Errorf("付款状态 %s，预期 %s", got, want)
			}
		}
		src := newSource()
		probe := func(v pay.Source, ids []string, expected string) {
			p := &paymentProbe327{Tx: tx}
			st, err := s.SettlementPaymentStatus(dbtx.With(h.ctx, p), v.Person, v.Period, ids, false)
			must(t, err)
			if st != expected {
				t.Fatal("付款状态不符", st)
			}
			p.verify(t, ctx, len(ids), "status")
		}
		probe(src, nil, "SEALED")
		emptyProbe := &paymentProbe327{Tx: tx}
		_, err := s.Desk(dbtx.With(h.ctx, emptyProbe), src)
		must(t, err)
		emptyProbe.verify(t, ctx, 0, "desk")
		prior := newSource()
		prior.Person, prior.Period = src.Person, src.Period
		open := apply(prior, pay.Command{Action: "prepare"})
		status(src, []string{src.Result}, "IN_FLIGHT")
		apply(prior, pay.Command{Action: "unknown", Request: open.ID})
		apply(prior, pay.Command{Action: "credit", Request: open.ID, Line: open.Lines[0].ID, Reference: f.NewID(), Amount: "100"})
		status(src, []string{src.Result}, "IN_FLIGHT")
		got := apply(prior, pay.Command{Action: "query", Request: open.ID})
		if got.Status != "CREDITED" {
			t.Fatal("原付款查询未结清")
		}
		status(src, []string{src.Result}, "SEALED")
		status(src, []string{prior.Result, src.Result}, "PAID")
		for _, byPerson := range []bool{false, true} {
			other := newSource()
			if byPerson {
				other.Period = src.Period
			} else {
				other.Person = src.Person
			}
			apply(other, pay.Command{Action: "prepare"})
		}
		status(src, []string{prior.Result, src.Result}, "PAID")
		old := newSource()
		key := f.NewID()
		replay := func() pay.Attempt {
			a, err := s.Apply(ctx, user, key, old, pay.Command{Action: "prepare"}, func() error { return nil })
			must(t, err)
			return a
		}
		initial := replay()
		original := apply(old, pay.Command{Action: "credit", Request: initial.ID, Line: initial.Lines[0].ID, Reference: f.NewID(), Amount: "100"})
		old.Current = false
		next := old
		next.Current = true
		next.Result = f.NewID()
		next.Payees = slices.Clone(old.Payees)
		next.Payees[0].Cents += 2000
		pending := apply(next, pay.Command{Action: "prepare"})
		for i := 0; i < 2; i++ {
			if i == 1 {
				apply(next, pay.Command{Action: "unknown", Request: pending.ID})
			}
			if !reflect.DeepEqual(replay(), initial) || !reflect.DeepEqual(apply(old, pay.Command{Action: "prepare"}), original) {
				t.Fatal("后继在途影响原请求查回")
			}
			future := next
			future.Result = f.NewID()
			future.Payees = slices.Clone(next.Payees)
			future.Payees[0].Cents += 1000
			_, err := s.Apply(ctx, user, f.NewID(), future, pay.Command{Action: "prepare"}, func() error { return nil })
			requirePaymentConflict(t, err)
			var count int
			must(t, tx.QueryRow(ctx, "SELECT count(*) FROM payment.attempt WHERE instance_id=$1 AND person_id=$2", h.instance, old.Person).Scan(&count))
			if count != 2 {
				t.Fatal("在途重复发出付款")
			}
		}
		// Every request in this transaction has the same recorded_at. Actual
		// credit observations must determine which original can be collected.
		for _, same := range []bool{true, false} {
			v := newSource()
			first := payOne(v, "100")
			v.Result = f.NewID()
			if same {
				v.Payees[0].Cents += 2000
			} else {
				v.Payees = append(v.Payees, pay.Payee{Assignment: f.NewID(), Payer: v.Payees[0].Payer, Cents: 2000})
			}
			second := payOne(v, "20")
			v.Result = f.NewID()
			v.Payees[0].Cents -= 1000
			d, err := s.Desk(ctx, v)
			must(t, err)
			want := first
			if same {
				want = second
			}
			if len(d.Recoverable) != 1 || d.Recoverable[0].Request != want.ID || d.Recoverable[0].Cents != 1000 {
				t.Fatal("同刻指令追错原行", same)
			}
			cmd := pay.Command{Action: "return", Request: want.ID, Line: want.Lines[0].ID, Amount: "4", Reference: f.NewID()}
			apply(v, cmd)
			apply(v, cmd)
			d, err = s.Desk(ctx, v)
			must(t, err)
			if len(d.Returns) != 1 || len(d.Recoverable) != 1 || d.Recoverable[0].Cents != 600 {
				t.Fatal("实退或重送改变原行余额")
			}
		}
		v := newSource()
		var ids []string
		for n := 1; n <= 12; n++ {
			v.Result = f.NewID()
			v.Payees[0].Cents = int64(n * 10000)
			a := payOne(v, "100")
			ids = append(ids, v.Result)
			if n == 1 {
				for range 35 {
					a = apply(v, pay.Command{Action: "query", Request: a.ID})
				}
			}
			if n != 1 && n != 12 {
				continue
			}
			status(v, ids, "PAID")
			probe(v, ids, "PAID")
			p := &paymentProbe327{Tx: tx}
			_, err = s.Desk(dbtx.With(h.ctx, p), v)
			must(t, err)
			var b, e runtime.MemStats
			runtime.ReadMemStats(&b)
			start := time.Now()
			d, err := s.Desk(ctx, v)
			elapsed := time.Since(start)
			runtime.ReadMemStats(&e)
			must(t, err)
			if !reflect.DeepEqual(d.Records, []pay.Attempt{a}) || len(d.Recoverable) != 0 {
				t.Fatalf("第%d笔原件对照失败", n)
			}
			t.Logf("requests=%d elapsed=%v process_allocated=%d", n, elapsed, e.TotalAlloc-b.TotalAlloc)
			p.verify(t, ctx, n, "desk")
			probes := []*paymentProbe327{
				{Tx: tx, failReversal: true},
				{Tx: tx, replace: func(q string) string { return strings.Replace(q, "a.line_count", "a.line_count+1", 1) }},
				{Tx: tx, replace: func(q string) string { return strings.Replace(q, "coalesce(l.payer_id::text,'')", "''::text", 1) }},
			}
			if n > 1 {
				probes = append(probes, &paymentProbe327{Tx: tx, replace: func(q string) string { return strings.Replace(q, ",o.ordinal,", ",1::bigint AS ordinal,", 1) }})
			}
			for i, broken := range probes {
				bad, e := s.Desk(dbtx.With(h.ctx, broken), v)
				if e == nil || !reflect.DeepEqual(bad, pay.Desk{}) {
					t.Fatalf("坏件 %d 泄漏临时结果", i)
				}
			}
			if n == 12 && h.scalar("SELECT count(*) FROM payment.attempt WHERE instance_id=$1", h.instance) != 0 {
				return fmt.Errorf("付款提前提交")
			}
		}
		return nil
	}))
}
