//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// This connection runs only the comparison. Do not count the authentication,
// transaction boundaries, or EXPLAIN in either path.
type evidenceCalls327 struct {
	identity                                int
	calls, sql, batches, heads, prior, days int
	rows                                    int64
	queries                                 []pgx.TraceQueryStartData
}
type evidenceTrace327 struct{ active *evidenceCalls327 }

func (tr *evidenceTrace327) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if m := tr.active; m != nil {
		m.calls++
		m.sql++
		switch {
		case strings.Contains(q.SQL, "FROM contribution.obligation b WHERE instance_id=$1 AND person_id=$2 AND month=$3 ORDER BY ordinal DESC LIMIT 1"):
			m.heads++
		case strings.Contains(q.SQL, "FROM contribution.regular_adoption a JOIN contribution.deduction c USING(instance_id,result_id)"):
			m.prior++
		case strings.HasPrefix(q.SQL, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text"):
			m.days++
		case strings.HasPrefix(q.SQL, "SELECT person_id FROM staffing.assignment WHERE instance_id=$1 AND id=$2"):
			m.identity++
		}
		m.capture(q.SQL, q.Args)
	}
	return ctx
}
func (tr *evidenceTrace327) TraceQueryEnd(_ context.Context, _ *pgx.Conn, r pgx.TraceQueryEndData) {
	if m := tr.active; m != nil {
		m.rows += r.CommandTag.RowsAffected()
	}
}
func (tr *evidenceTrace327) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	if m := tr.active; m != nil {
		m.calls++
		m.batches++
	}
	return ctx
}
func (tr *evidenceTrace327) TraceBatchQuery(_ context.Context, _ *pgx.Conn, q pgx.TraceBatchQueryData) {
	if m := tr.active; m != nil {
		m.sql++
		m.capture(q.SQL, q.Args)
		m.rows += q.CommandTag.RowsAffected()
	}
}
func (tr *evidenceTrace327) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}
func (m *evidenceCalls327) evidenceVisits(t *testing.T, ctx context.Context, tx pgx.Tx) map[string]float64 {
	t.Helper()
	readings := map[string]float64{}
	for _, q := range m.queries {
		rows, err := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, err)
		planAccess326(t, rows, "source_record", readings)
	}
	return readings
}

func (x *payrollCase) incomeEvidence327(cred f.Credentials, q c.QuoteRequest, previous, otherMonth string) {
	t, db := x.t, x.f
	t.Helper()
	tr := new(evidenceTrace327)
	cfg := db.runtime.Pool.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(db.ctx, cfg)
	must(t, e)
	defer conn.Close(db.ctx)
	payroll := db.runtime.Payroll.(*paydb.Store)
	social := payroll.Contributions.(*contribdb.Store)
	run := func(check func(context.Context, *contribdb.Store, pgx.Tx) error) error {
		tx, err := conn.Begin(db.ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(db.ctx)
		g, err := payroll.Guard(db.ctx, tx, cred)
		if err != nil {
			return err
		}
		ctx := dbtx.With(g.Bind(db.ctx), tx)
		if err = check(ctx, social.WithGuard(g), tx); err != nil {
			return err
		}
		return g.ValidateUse()
	}
	var old, now evidenceCalls327
	var expected c.QuoteResult
	var prior c.AllocationResult
	var before, after map[string]float64
	var copies int
	for _, merged := range []bool{false, true} {
		must(t, run(func(ctx context.Context, s *contribdb.Store, tx pgx.Tx) error {
			pass := &old
			if merged {
				pass = &now
			}
			start := time.Now()
			tr.active = pass
			defer func() { tr.active = nil }()
			if merged {
				tax, lines, err := s.IncomeQuote(ctx, q, previous, func(w c.QuoteResult, carried int64) error {
					copies++
					if e := payroll.CheckIncomeCollection(w, carried); e != nil {
						return e
					}
					if w.Obligation.Person != "" || carried != prior.MonthCents || len(w.Lines) != 5 {
						t.Fatal("工资余额投影")
					}
					for i, l := range w.Lines {
						if l.ID != "" || l.Account != "" || l.EmployerCents != 0 || l.Proof.ID != "" || l.Proof.Revision != "" {
							t.Fatal("余额带出其他依据")
						}
						w.Lines[i].EmployeeCents = -1
						w.Lines[i].Proof.Status = "unknown"
					}
					return nil
				})
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(tax, expected) || !reflect.DeepEqual(lines, prior.Lines) {
					t.Fatal("税证或前件被修改")
				}
			} else {
				for _, purpose := range []string{"payroll", "tax"} {
					req := q
					req.Purpose = purpose
					quote, err := s.Quote(ctx, req)
					if err != nil {
						return err
					}
					if previous != "" {
						prior, err = s.Adoption(ctx, previous)
						if err != nil {
							return err
						}
					}
					if purpose == "payroll" {
						if err = payroll.CheckIncomeCollection(quote, prior.MonthCents); err != nil {
							return err
						}
					} else {
						expected = quote
					}
				}
			}
			tr.active = nil
			t.Log("所得逐次核对", q.Month, previous != "", merged, pass.calls, pass.sql, pass.batches, pass.rows, pass.heads, pass.prior, pass.days, time.Since(start))
			reads := pass.evidenceVisits(t, ctx, tx)
			if merged {
				after = reads
			} else {
				before = reads
			}
			return nil
		}))
	}
	p := 0
	if previous != "" {
		p = 1
	}
	if copies != 1 || old.heads != 2 || old.prior != 2*p || now.heads != 1 || now.prior != p || now.days != 2 ||
		now.calls >= old.calls || now.sql >= old.sql || 2*now.calls > old.calls+8 || 2*now.sql > old.sql+8 || now.batches > old.batches {
		t.Fatal("所得原件重复核对或新增调用超限", copies, old.calls, now.calls, old.sql, now.sql)
	}
	t.Log("所得原件分表访问", before, after)
	for _, table := range []string{"source_record", "obligation", "regular_adoption", "deduction", "adoption_line", "collection"} {
		if after[table] > before[table] || after[table] == 0 && (p == 1 || table == "source_record" || table == "obligation") {
			t.Fatal("所得原件表访问异常", table, before[table], after[table])
		}
	}
	failure := errors.New("工资余额先报错")
	must(t, run(func(ctx context.Context, s *contribdb.Store, tx pgx.Tx) error {
		out, lines, err := s.IncomeQuote(ctx, q, previous, func(c.QuoteResult, int64) error { return failure })
		if !errors.Is(err, failure) || lines != nil || !reflect.DeepEqual(out, c.QuoteResult{}) {
			t.Fatal("未保留工资首错或交付部分税证", err)
		}
		return nil
	}))
	must(t, run(func(ctx context.Context, s *contribdb.Store, tx pgx.Tx) error {
		clock := &midnight327{Tx: tx}
		out, lines, e := s.IncomeQuote(dbtx.With(ctx, clock), q, previous, payroll.CheckIncomeCollection)
		var fault *f.Fault
		if clock.reads != 2 || !errors.As(e, &fault) || fault.Status != 409 || lines != nil || !reflect.DeepEqual(out, c.QuoteResult{}) {
			t.Fatal("跨政策日交付所得税证", clock.reads, e)
		}
		t.Log("模拟北京时间越日", fault.Status)
		return nil
	}))
	if previous == "" {
		return
	}
	if !f.ValidID(otherMonth) {
		t.Fatal("缺少异月原封存")
	}
	must(t, run(func(ctx context.Context, s *contribdb.Store, tx pgx.Tx) error {
		wrong, e := s.Adoption(ctx, otherMonth)
		if e != nil {
			return e
		}
		if wrong.Quote.Obligation.Person != q.Person || wrong.Quote.Obligation.Month == q.Month {
			t.Fatal("无效异月样本")
		}
		out, lines, e := s.IncomeQuote(ctx, q, otherMonth, func(c.QuoteResult, int64) error { t.Fatal("异月前件进入工资"); return nil })
		if e == nil || lines != nil || !reflect.DeepEqual(out, c.QuoteResult{}) {
			t.Fatal("接受异月前件")
		}
		return nil
	}))
	// This is a disposable synthetic person. Restore its original retention
	// setting before the normal payroll transaction continues.
	var original *time.Time
	must(t, db.admin.QueryRow(db.ctx, "SELECT ordinary_until FROM personnel.person WHERE instance_id=$1 AND person_id=$2", db.instance, q.Person).Scan(&original))
	lock, err := db.admin.Begin(db.ctx)
	must(t, err)
	defer lock.Rollback(db.ctx)
	_, err = lock.Exec(db.ctx, "LOCK TABLE contribution.regular_adoption IN ACCESS EXCLUSIVE MODE")
	must(t, err)
	db.exec("UPDATE personnel.person SET ordinary_until=clock_timestamp()+interval '5 seconds' WHERE instance_id=$1 AND person_id=$2", db.instance, q.Person)
	defer db.exec("UPDATE personnel.person SET ordinary_until=$3 WHERE instance_id=$1 AND person_id=$2", db.instance, q.Person, original)
	pid := int32(conn.PgConn().PID())
	checked := false
	done := make(chan error, 1)
	go func() {
		done <- run(func(ctx context.Context, s *contribdb.Store, tx pgx.Tx) error {
			out, lines, e := s.IncomeQuote(ctx, q, previous, func(w c.QuoteResult, n int64) error { checked = true; return payroll.CheckIncomeCollection(w, n) })
			if lines != nil || !reflect.DeepEqual(out, c.QuoteResult{}) {
				return errors.New("保留期届满仍交付税证")
			}
			return e
		})
	}()
	waiting := false
	for db.scalar("SELECT count(*) FROM personnel.person WHERE instance_id=$1 AND person_id=$2 AND ordinary_until>clock_timestamp()", db.instance, q.Person) > 0 {
		if !waiting {
			waiting = db.scalar("SELECT count(*) FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND query LIKE '%FROM contribution.regular_adoption a JOIN contribution.deduction c%'", pid) == 1
		}
		time.Sleep(35 * time.Millisecond)
	}
	must(t, lock.Rollback(db.ctx))
	err = <-done
	var fault *f.Fault
	if !waiting || !checked || !errors.As(err, &fault) || fault.Status != 404 {
		t.Fatal("取前件跨普通保留期", waiting, checked, err)
	}
	t.Log("前件等待跨普通保留期", fault.Status)
}

func (m *evidenceCalls327) capture(sql string, args []any) {
	if !strings.HasPrefix(strings.TrimSpace(sql), "SELECT") && !strings.HasPrefix(strings.TrimSpace(sql), "WITH") {
		return
	}
	for _, table := range []string{"source_record", "obligation", "regular_adoption", "deduction", "adoption_line", "collection"} {
		if strings.Contains(sql, "contribution."+table) {
			m.queries = append(m.queries, pgx.TraceQueryStartData{SQL: sql, Args: append([]any(nil), args...)})
			return
		}
	}
}

// Advance only the final policy-day read on an otherwise real transaction.
type midnight327 struct {
	pgx.Tx
	reads int
}

func (m *midnight327) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if sql == "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text" {
		m.reads++
		if m.reads == 2 {
			sql = "SELECT ((clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date + 1)::text"
		}
	}
	return m.Tx.QueryRow(ctx, sql, args...)
}
