//go:build integration

package bootstrap_test

import (
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func taxBackground327(h *fixture, s *taxdb.RegularStore, period f.Period, current string) {
	t := h.t
	t.Helper()
	authority, op := f.NewID(), f.NewID()
	use := tax.PrincipalUse{Period: period, EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID()}
	permit := func(_ context.Context, _ string, v tax.SourceCommand, _ *tax.Source) (tax.SourceAuthority, error) {
		a := tax.SourceAuthority{Authority: authority, Person: v.Person, AssignmentSource: f.NewID(), Purposes: []tax.PrincipalUse{use}}
		if v.Person != "" {
			a.Assignments = []tax.SourceSlice{{Assignment: v.Identity.Assignment, Source: a.AssignmentSource, Employer: authority, Period: period, EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration}}
		}
		return a, nil
	}
	must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
		ctx := dbtx.With(h.ctx, tx)
		add := func(kind string, v tax.SourceValue) (tax.Source, error) {
			v.Period, v.Authority = period, authority
			return s.Maintain(ctx, permit, op, f.NewID(), kind, tax.SourceCommand{Action: "create", SourceValue: v})
		}
		reg, e := add("registration", tax.SourceValue{PurposeVersion: use.PurposeVersion, Registration: &tax.Registration{Region: "SH", Number: "PLAN-OTHER-327"}})
		if e != nil {
			return e
		}
		if !f.ValidID(reg.Scope) || reg.Scope == current {
			return fmt.Errorf("对照主体范围错误")
		}
		for range 384 {
			_, e = add("identity", tax.SourceValue{Scope: reg.Scope, Person: f.NewID(), Identity: &tax.Identity{Assignment: f.NewID(), Registration: reg.Revision, Residence: "resident", Method: "monthly", Evidence: "SYNTHETIC-327"}})
			if e != nil {
				return e
			}
		}
		var employees, assignments int
		e = tx.QueryRow(ctx, `SELECT count(DISTINCT r.person_id),count(DISTINCT a.assignment_id) FROM tax.source_record r
    JOIN tax.tax_identity i USING(instance_id,revision)
    JOIN tax.source_assignment_use a USING(instance_id,revision)
   WHERE r.instance_id=$1 AND r.scope_id=$2 AND i.registration_revision=$3 AND a.employer_id=$4`, h.instance, reg.Scope, reg.Revision, authority).Scan(&employees, &assignments)
		if e != nil {
			return e
		}
		if employees != 384 || assignments != 384 {
			return fmt.Errorf("异主体人员、任职数 %d %d", employees, assignments)
		}
		return nil
	}))
}

func taxFootprint327(t *testing.T, ctx context.Context, tx pgx.Tx, label string) {
	t.Helper()
	rows, e := tx.Query(ctx, `SELECT s.relname,pg_relation_size(s.relid)/current_setting('block_size')::bigint,c.relpages,c.reltuples,
   s.n_dead_tup,coalesce(s.last_vacuum::text,''),coalesce(s.last_autovacuum::text,''),coalesce(s.last_analyze::text,''),coalesce(s.last_autoanalyze::text,'')
  FROM pg_stat_all_tables s JOIN pg_class c ON s.relid=c.oid WHERE schemaname='tax'
  AND s.relname IN ('source_record','tax_identity','withholding_registration','source_assignment_use','source_purpose_use','deduction','deduction_basis','deduction_use') ORDER BY 1`)
	must(t, e)
	stats, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]any, error) { return r.Values() })
	must(t, e)
	if len(stats) != 8 {
		t.Fatal("统计表缺失", len(stats))
	}
	for _, s := range stats {
		var live int
		must(t, tx.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{"tax", s[0].(string)}.Sanitize()).Scan(&live))
		t.Log("税务实表", label, "可见行", live, "表、页、统计页、估算、死行估计、手动自动清理和统计", s)
	}
}

type taxRead327 struct {
	total map[string]float64
	scans []planScan326
}

func taxPlan327(t *testing.T, rows pgx.Rows) taxRead327 {
	t.Helper()
	r := taxRead327{total: map[string]float64{}}
	inspectPlan326(t, rows, "source_record", nil, func(v planScan326) { r.scans = append(r.scans, v) }, r.total)
	return r
}

// A source participates in multiple steps. Enforce each step independently,
// including a tail check returning no rows. Only a single sequential pass
// over a physically small relation is admissible in a given step.
func (r taxRead327) check(t *testing.T, ctx context.Context, tx pgx.Tx, table string, limits map[string]int) {
	t.Helper()
	points := map[string]int{}
	passes := map[string]int{}
	indexLoops := map[string]int{}
	nodes := map[string]int{}
	var n, pages int
	for _, scan := range r.scans {
		if scan.Table != table {
			continue
		}
		key := ""
		if _, ok := limits[key]; !ok {
			key = scan.Alias
		}
		limit, ok := limits[key]
		if !ok {
			t.Fatal("未登记的访问阶段", scan)
		}
		nodes[key]++
		if scan.Kind != "Seq Scan" {
			indexLoops[key] += scan.Loops
			points[key] += scan.Visited
			continue
		}
		passes[key] += scan.Loops
		must(t, tx.QueryRow(ctx, "SELECT pg_relation_size($1::regclass)/current_setting('block_size')::bigint,count(*) FROM "+pgx.Identifier{"tax", table}.Sanitize(), "tax."+table).Scan(&pages, &n))
		t.Log("小表阶段、原点查限、可见行、物理页", scan, limit, n, pages)
		if pages > 4 || n > 32 || scan.Visited > n {
			t.Error("顺序读取超出小表范围", scan, n, pages)
		}
	}
	for key, limit := range limits {
		// Count executor loops. A single array lookup can perform multiple
		// underlying index searches, reported separately by the plan.
		maxLoops := max(1, limit)
		switch key {
		case "n":
			maxLoops = 2 // two distinct business numbers
			if _, direct := limits["adopted"]; direct {
				maxLoops = 3
			}
		case "successor":
			maxLoops = 2
		}
		if nodes[key] != 1 || passes[key] > 1 || passes[key] != 0 && indexLoops[key] != 0 ||
			passes[key] == 0 && (indexLoops[key] < 1 || indexLoops[key] > maxLoops || points[key] != limit) {
			t.Error("取证阶段扩读或缺项", table, key, limit, points[key], passes[key], r.scans)
		}
	}
}

func taxPrepared327(t *testing.T, ctx context.Context, tx pgx.Tx, q pgx.TraceQueryStartData) taxRead327 {
	t.Helper()
	var name string
	var generic, custom int
	must(t, tx.QueryRow(ctx, "SELECT name,generic_plans,custom_plans FROM pg_prepared_statements WHERE statement=$1", q.SQL).Scan(&name, &generic, &custom))
	if name == "" || generic+custom == 0 {
		t.Fatal("未找到驱动预备语句")
	}
	args := []any{pgx.QueryExecModeSimpleProtocol}
	params := []string{}
	for i, a := range q.Args {
		params = append(params, fmt.Sprintf("$%d", i+1))
		switch v := a.(type) {
		case []string:
			if v == nil {
				// A nil UUID filter requests the full managed directory.
				args = append(args, nil)
			} else {
				// Keep the all-person marker ("") distinct from an empty array.
				quoted := make([]string, len(v))
				for j, value := range v {
					quoted[j] = fmt.Sprintf("%q", value)
				}
				args = append(args, "{"+strings.Join(quoted, ",")+"}")
			}
		case bool, string, int64, int32, int:
			args = append(args, v)
		default:
			t.Fatalf("不适用的确版参数 %T", v)
		}
	}
	rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE "+pgx.Identifier{name}.Sanitize()+"("+strings.Join(params, ",")+")", args...)
	must(t, e)
	seen := taxPlan327(t, rows)
	var g, c int
	must(t, tx.QueryRow(ctx, "SELECT generic_plans,custom_plans FROM pg_prepared_statements WHERE name=$1", name).Scan(&g, &c))
	if g+c != generic+custom+1 {
		t.Fatal("预备执行数不符")
	}
	t.Log("原预备语句通用及定制次数、本次解释增量、访问量", generic, custom, g-generic, c-custom, seen.total)
	return seen
}

// The first declaration and identity were never used by payroll. R07
// and R08 have separate adoptions on the same two revision chains.
func TestRegularFilingPrefix327(t *testing.T) {
	runIncomeSample(t, fresh(t), false, false, "", false, nil, "filing-prefix")
}

func (d *deductionSeries327) correctFiling(i int, reg, identity tax.Source) (tax.Source, tax.Source) {
	h := d.h
	must(h.t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
		ctx := dbtx.With(h.ctx, tx)
		correct := func(kind string, old tax.Source, v tax.SourceValue) tax.Source {
			next, e := d.s.Maintain(ctx, d.permit, d.operator, f.NewID(), kind, tax.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: v})
			must(h.t, e)
			if next.Previous != old.Revision || next.ID != old.ID || next.Scope != reg.Scope {
				h.t.Fatal("前版或原登记号归属不符")
			}
			return next
		}
		rv, r := reg.SourceValue, *reg.Registration
		r.Number = fmt.Sprintf("PREFIX-327-%d", i+2)
		rv.Registration = &r
		reg = correct("registration", reg, rv)
		iv, id := identity.SourceValue, *identity.Identity
		id.Registration = reg.Revision
		iv.Identity = &id
		identity = correct("identity", identity, iv)
		return nil
	}))
	return reg, identity
}

func (d *deductionSeries327) checkPrefix(origin tax.Source, expected []string) {
	h, t := d.h, d.h.t
	if len(expected) != 4 {
		t.Fatal("应有两次独立采用")
	}
	var actual []string
	must(t, h.runtime.Pool.QueryRow(h.ctx, `SELECT array_agg(x.rev ORDER BY e.sequence,x.pos)
    FROM tax.ledger_entry e JOIN tax.promise p ON (p.instance_id,p.id)=(e.instance_id,e.commitment_id)
    JOIN tax.regular_assessment a ON (a.instance_id,a.revision)=(p.instance_id,p.revision)
    CROSS JOIN LATERAL (VALUES(1,a.registration_revision::text),(2,a.identity_revision::text)) x(pos,rev)
    WHERE e.instance_id=$1 AND a.ledger_id=$2`, h.instance, origin.Ledger).Scan(&actual))
	if !slices.Equal(actual, expected) {
		t.Fatal("两笔原采用非第2、3版", actual, expected)
	}
	slices.Sort(expected)
	for step := range 2 {
		if step == 1 {
			taxBackground327(h, d.s, origin.Period, origin.Scope)
			h.exec("ANALYZE tax.source_record,tax.tax_identity,tax.withholding_registration,tax.source_assignment_use,tax.source_purpose_use")
		}
		func() {
			cfg := h.runtime.Pool.Config().ConnConfig.Copy()
			tr := &filingTrace327{}
			rounds := new(atomic.Int64)
			countExchanges327(cfg, rounds)
			cfg.Tracer = tr
			conn, e := pgx.ConnectConfig(h.ctx, cfg)
			must(t, e)
			defer conn.Close(h.ctx)
			tx, e := conn.Begin(h.ctx)
			must(t, e)
			defer tx.Rollback(h.ctx)
			ctx := dbtx.With(h.ctx, tx)
			for range 6 {
				tr.calls = nil
				original, e := d.s.LedgerAt(ctx, origin.Ledger, 3)
				must(t, e)
				if original.Status != "confirmed" || len(original.Entries) != 2 || original.Withheld != 100800 || len(tr.calls) != 1 {
					t.Fatal("更号后原账", original.Status, original.Withheld, len(tr.calls))
				}
				ids, ok := tr.calls[0].Args[1].([]string)
				if !ok || !slices.Equal(ids, expected) {
					t.Fatal("定位修订不符", ids)
				}
			}
			taxFootprint327(t, ctx, tx, "两笔分别采用第二三版")
			tr.measure(t, ctx, tx, rounds, tr.calls[0], 6, 3, 2, 4)
		}()
	}
}

type openingTrace327 struct {
	trace326
	rounds atomic.Int64
	reads  []pgx.TraceQueryStartData
}

func (tr *openingTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "SELECT NOT coalesce(bool_or(") && strings.Contains(q.SQL, "tax.opening_month") ||
		strings.HasPrefix(q.SQL, "SELECT u.deduction_revision::text,") && strings.Contains(q.SQL, openingUseWhere327) {
		q.Args = append([]any(nil), q.Args...)
		tr.reads = append(tr.reads, q)
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

func (d *deductionSeries327) tracedOpening(fn func(context.Context) error) error {
	h := d.h
	cfg := h.runtime.Pool.Config().ConnConfig.Copy()
	tr := &openingTrace327{}
	countExchanges327(cfg, &tr.rounds)
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(h.ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(h.ctx)
	return pgx.BeginFunc(h.ctx, conn, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
}

func (d *deductionSeries327) openingPlan(ctx context.Context, opening tax.Source, positive int) {
	t := d.h.t
	t.Helper()
	tx, err := dbtx.Require(ctx)
	must(t, err)
	tr := tx.Conn().Config().Tracer.(*openingTrace327)
	tr.reads = nil
	v, err := d.s.LedgerAt(ctx, opening.Ledger, 1)
	must(t, err)
	months := len(opening.Opening.Months)
	if v.Opening != opening.Revision || v.Status != "confirmed" || len(tr.reads) != 1+positive {
		t.Fatal("期初查证次数或确版不符", months, positive, len(tr.reads), v.Status)
	}
	for i, q := range tr.reads {
		if q.Args[1] != opening.Revision {
			t.Fatal("期初使用其他版")
		}
		before, sql := tr.calls.Load(), tr.sql.Load()
		tr.rounds.Store(0)
		rows, e := tx.Query(ctx, q.SQL, q.Args...)
		must(t, e)
		n := 0
		for rows.Next() {
			n++
		}
		must(t, rows.Err())
		calls, statements, rounds := tr.calls.Load()-before, tr.sql.Load()-sql, tr.rounds.Load()
		if n != 1 || calls != 1 || statements != 1 || rounds != 1 {
			t.Fatal("期初行、驱动、语句、往返", n, calls, statements, rounds)
		}
		rows, e = tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		for _, read := range []taxRead327{taxPlan327(t, rows), taxPrepared327(t, ctx, tx, q)} {
			t.Log("期初月份、实扣笔数、查询序号、驱动、语句、往返及读取", months, positive, i+1, calls, statements, rounds, read.total, read.scans)
			if i == 0 {
				if read.total["opening_month"] != float64(months) || read.total["deduction_use"] != float64(positive) {
					t.Error("期初核原额或孤行扩读", months, positive, read.total)
				}
			} else {
				if read.total["opening_month"] != 0 {
					t.Error("期初明细重复查原月额")
				}
				for _, table := range []string{"deduction_use", "deduction", "source_record"} {
					if read.total[table] != 1 {
						t.Error("期初正额取件扩读", table, read.total[table])
					}
				}
			}
		}
	}
}
