//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// M11 isolation only. Reuse the same synthetic assignment and M10 plan
// inputs as TestRegularIncomeLedger. No bonus or formal menu evidence.
func TestRegularDeductions327(t *testing.T) {
	// Building the 00163 index on populated rows updates the optimizer's
	// table estimate. Retain the strict unrefreshed check in a new database.
	for _, name := range []string{"adoption-fresh", "adoption"} {
		t.Run(name, func(t *testing.T) {
			runIncomeSample(t, fresh(t), false, false, "", false, nil, name)
		})
	}
}

type deductionSeries327 struct {
	h                *fixture
	s                *taxdb.RegularStore
	channel          *paydb.Store
	operator         string
	permit           taxdb.SourceAccess
	second           tax.Source
	freshUntilAppend bool
}

func (d *deductionSeries327) declare(source func(string, tax.SourceValue) tax.Source, person, scope string) {
	h := d.h
	for i, item := range []string{"elderCare", "childEducation"} {
		proof := "DEDUCTION-" + strconv.Itoa(i)
		who := "BEN-" + strconv.Itoa(i)
		h.exec(`INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
    VALUES($1,$2,'1',$3,'additional',$4,$5,'[2025-08-01,2026-01-01)',10000,100000,0,true,'2025-08-01 10:00:00+08')`, h.instance, proof, person, item, who)
		d.second = source("deduction", tax.SourceValue{Person: person, Scope: scope, Deduction: &tax.Deduction{Category: "additional", Item: item, Beneficiary: who, Proof: proof, Revision: "1", Share: 10000, Amount: taxValue(int64(100000))}})
	}
}

func (d *deductionSeries327) round(i int, plan tax.Plan, input tax.EvaluateRequest) string {
	h, s := d.h, d.s
	t := h.t
	t.Helper()
	app := func(fn func(context.Context) error) error {
		return pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
	}
	admin := func(fn func(context.Context) error) error {
		return pgx.BeginFunc(h.ctx, h.admin, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
	}
	key, result := f.NewID(), f.NewID()
	var ref tax.AssessmentRef
	assess := func(ctx context.Context) error {
		var err error
		ref, err = s.Assess(ctx, d.operator, "test", key, input)
		return err
	}
	gross := []int64{2000000, 2000000, 200000}[i]
	withheld := []int64{40350, 34350, 6000}[i]
	total := []int64{66450, 100800, 106800}[i]
	net := gross - plan.Personal - withheld
	if i == 2 {
		d.changeBeforePrefix("评估", assess)
		d.changeThen(func(ctx context.Context) {
			if e := assess(ctx); !tax.IsAdoptionChanged(e) {
				t.Fatal("更换受益人后新增评估", e)
			}
		}, "beneficiary")
		d.changeThen(func(ctx context.Context) {
			tx, e := dbtx.Require(ctx)
			must(t, e)
			d.usedProof(tx, assess, false)
			d.usedProof(tx, assess, true)
		}, "proof")
		func() {
			tx, e := h.runtime.Pool.Begin(h.ctx)
			must(t, e)
			defer tx.Rollback(h.ctx)
			d.usedProof(tx, assess, true)
		}()
		d.cost(assess)
		if !d.freshUntilAppend {
			taxBackground327(h, d.s, d.second.Period, d.second.Scope)
			h.exec("ANALYZE tax.source_record")
			d.cost(assess)
		}
	}
	var used []pgx.TraceQueryStartData
	if i == 1 && d.freshUntilAppend {
		must(t, app(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			trace := &monthlyRead327{Tx: tx}
			if e = assess(dbtx.With(ctx, trace)); e != nil {
				return e
			}
			if len(trace.calls) != 2 || len(trace.rows) != 0 {
				return fmt.Errorf("八月首笔已有享受额 %d %d", len(trace.calls), len(trace.rows))
			}
			used = trace.calls
			return nil
		}))
	} else {
		must(t, app(assess))
	}
	if ref.Tax != withheld {
		t.Fatal("实扣预期", i, ref.Tax, withheld)
	}
	amount := h.scalar("SELECT coalesce(sum(cents),0) FROM tax.deduction_use WHERE instance_id=$1 AND revision=$2", h.instance, ref.ID)
	if amount != []int{0, 200000, 0}[i] {
		t.Fatal("逐月实扣", i, amount)
	}
	t.Log("本次税及另扣", i, ref.Tax, amount)
	req := tax.CommitRequest{AssessmentRef: ref, Result: result, Previous: plan.Previous, Person: plan.Person, Period: plan.Period, Gross: gross, Personal: plan.Personal, Net: net,
		Transfers: []tax.NetTransfer{{Assignment: plan.Assignment, Payer: plan.Authority, Cents: net}}}
	if i < 2 {
		req.Transfers[0].Cents -= 800000
		req.Transfers = append(req.Transfers, tax.NetTransfer{Assignment: plan.Lines[1].Assignment, Payer: plan.Authority, Cents: 800000})
	}
	var committed tax.Commitment
	seal := func(ctx context.Context) error { var e error; committed, e = s.Commit(ctx, req); return e }
	if i < 2 {
		if !d.freshUntilAppend {
			d.upgrade(i == 0)
		}
		before := ref
		must(t, app(assess))
		if before != ref {
			t.Fatal("原号取回答复不符")
		}
	}
	if i >= 1 {
		d.damaged(i == 2, ref.ID, seal)
	}
	if i == 2 {
		d.changeBeforePrefix("承诺", seal)
		d.changeThen(func(ctx context.Context) {
			if e := seal(ctx); !tax.IsAdoptionChanged(e) {
				t.Fatal("更换受益人后未消费追加仍有效", e)
			}
		}, "beneficiary")
		func() {
			orig := s.Contributions
			defer func() { s.Contributions = orig }()
			calls := 0
			s.Contributions = func(ctx context.Context, v tax.Plan) (taxdb.ContributionBasis, error) {
				if v.Revision != plan.Revision {
					return orig(ctx, v)
				}
				calls++
				return taxdb.ContributionBasis{}, tax.AdoptionChanged()
			}
			if e := app(seal); !tax.IsAdoptionChanged(e) || calls != 1 {
				t.Fatal("未消费追加应核实付款主体变化", e, calls)
			}
			d.damaged(true, ref.ID, seal)
			if calls != 2 {
				t.Fatal("未同时命中付款主体变化与缺件", calls)
			}
			t.Log("未消费追加付款主体变化，叠加缺声明仍待核")
		}()
	}
	must(t, app(seal))
	if len(used) > 0 {
		d.reservedUse(plan, input, result, ref.ID, used)
	}
	src := pay.Source{Current: true, Person: plan.Person, Period: plan.Period, Result: result, Month: plan.Month, Payees: []pay.Payee{{Assignment: plan.Assignment, Payer: plan.Authority, Cents: net - 800000}, {Assignment: plan.Assignments[1], Payer: plan.Authority, Cents: 800000}}}
	if i == 2 {
		src.Payees[0].Cents = 1010650 + net
	}
	execute := func(cmd pay.Command) pay.Attempt {
		var out pay.Attempt
		must(t, app(func(ctx context.Context) error {
			var e error
			out, e = d.channel.Apply(ctx, d.operator, f.NewID(), src, cmd, func() error { return nil })
			return e
		}))
		return out
	}
	attempt := execute(pay.Command{Action: "prepare"})
	event := paydb.LocalCredit{Person: plan.Person, Period: plan.Period, Result: result, Request: attempt.ID, Event: "D-" + strconv.Itoa(i), Revision: "1", PaidOn: plan.PlannedDate}
	for j, tr := range req.Transfers {
		event.Lines = append(event.Lines, pay.CreditLine{Line: attempt.Lines[j].ID, Assignment: tr.Assignment, Payer: tr.Payer, Reference: fmt.Sprintf("DEDUCT-%d-%d", i, j), Cents: tr.Cents})
	}
	must(t, admin(func(ctx context.Context) error { return d.channel.ImportLocalCredit(ctx, event) }))
	record := taxdb.IndependentIncome{Person: plan.Person, Authority: plan.Authority, Result: result, Event: "T-" + event.Event, Line: "1", Revision: "1", PaymentEvent: event.Event, PaidOn: plan.PlannedDate, Gross: gross, Personal: plan.Personal, Tax: withheld, Net: net}
	must(t, admin(func(ctx context.Context) error { return s.ImportIndependentIncome(ctx, record) }))
	for _, line := range event.Lines {
		execute(pay.Command{Action: "credit", Request: attempt.ID, Line: line.Line, Reference: line.Reference, Amount: fmt.Sprintf("%d.%02d", line.Cents/100, line.Cents%100)})
	}
	confirm := f.NewID()
	recognize := func(ctx context.Context) error {
		_, e := s.RecognizeIncome(ctx, d.operator, confirm, committed.ID, tax.RecognitionRequest{Member: ref.Member, Expected: ref.ID})
		return e
	}
	if i >= 1 {
		d.damaged(i == 2, ref.ID, recognize)
	}
	if i == 2 {
		d.afterChange(ref.ID, recognize, func(ctx context.Context) {
			if e := recognize(ctx); !tax.IsAdoptionChanged(e) {
				t.Fatal("更正原声明后仍确认所得或错误不符", e)
			}
		})
	}
	must(t, app(recognize))
	get := func(ctx context.Context) error {
		v, e := s.LedgerAt(ctx, input.Ledger, 0)
		if e == nil && (v.Withheld != total || v.Status != "confirmed" || len(v.Entries) != i+1) {
			return fmt.Errorf("原账累计 %d %s %d", v.Withheld, v.Status, len(v.Entries))
		}
		return e
	}
	must(t, app(get))
	if i >= 1 {
		d.damaged(i == 2, ref.ID, get)
	}
	if i == 2 {
		d.upgrade(false)
		must(t, app(get))
		d.changeThen(func(ctx context.Context) { must(t, get(ctx)) }, "additional")
		d.afterChange(ref.ID, get, func(ctx context.Context) {
			v, e := s.LedgerAt(ctx, input.Ledger, 0)
			must(t, e)
			if v.Status != "invalid" || v.Withheld != total || len(v.Entries) != 3 {
				t.Fatal("更正后未保留已确认原账", v.Status, v.Withheld)
			}
		})
	}
	t.Log("逐月核实完成", i, total)
	return result
}

// A new proof under the same number does not revise the declaration.
// Before reporting that change, a fresh assessment and an adoption must
// still verify both prior commitments, even if the second one is incomplete.
func (d *deductionSeries327) changeBeforePrefix(step string, run func(context.Context) error) {
	h, t := d.h, d.h.t
	t.Helper()
	for _, kind := range []string{"证明换版", "用途变更"} {
		func() {
			t.Helper()
			tx, err := h.admin.Begin(h.ctx)
			must(t, err)
			defer tx.Rollback(h.ctx)
			if kind == "证明换版" {
				tag, err := tx.Exec(h.ctx, `INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
 SELECT instance_id,proof_id,'2',person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at
 FROM tax.deduction_evidence WHERE instance_id=$1 AND proof_id=$2 AND revision='1'`, h.instance, d.second.Deduction.Proof)
				must(t, err)
				if tag.RowsAffected() != 1 {
					t.Fatal("未签发同号新证明")
				}
			} else {
				original := d.s.Principal
				defer func() { d.s.Principal = original }()
				changed := f.NewID()
				d.s.Principal = func(ctx context.Context, id string, p f.Period, expected string) ([]tax.PrincipalUse, error) {
					spans, err := original(ctx, id, p, expected)
					if err != nil || len(spans) != 1 {
						return spans, err
					}
					v := spans[0]
					v.Declaration = changed
					return []tax.PrincipalUse{v}, nil
				}
			}
			_, err = tx.Exec(h.ctx, "SET LOCAL ROLE chnhcm_app")
			must(t, err)
			d.rejectDeduction(tx, run, "M11_ADOPTION_CHANGED")
			var prior string
			must(t, tx.QueryRow(h.ctx, `SELECT u.assessment_revision::text FROM tax.deduction_use u JOIN tax.promise p ON (p.instance_id,p.revision)=(u.instance_id,u.assessment_revision)
 JOIN tax.ledger_entry l ON (l.instance_id,l.commitment_id)=(p.instance_id,p.id)
 WHERE u.instance_id=$1 AND u.deduction_revision=$2 AND u.month='2025-08-01'`, h.instance, d.second.Revision).Scan(&prior))
			q := &filingDamage327{Tx: tx, from: "FROM tax.deduction_basis", to: d.second.Revision, target: prior}
			d.refused(q, run)
			if q.hits != 1 {
				t.Errorf("%s %s 未单独核八月已确认原件 %d", step, kind, q.hits)
			}
			t.Log(step, kind, "原账完整报失效，缺原采用待核，未新增", q.hits)
		}()
	}
}

// A later declaration must not rewrite earlier adoptions. Correct the
// child education proof in the same transaction as each negative probe.
func (d *deductionSeries327) change(ctx context.Context, kind string) {
	h, t := d.h, d.h.t
	t.Helper()
	tx, err := dbtx.Require(ctx)
	must(t, err)
	value := d.second.SourceValue
	item := *value.Deduction
	item.Proof = "DEDUCT-NEW"
	cmd := tax.SourceCommand{Action: "create", SourceValue: value}
	if kind != "additional" {
		cmd.Action, cmd.ID, cmd.Expected = "correct", d.second.ID, d.second.Revision
	}
	if kind != "proof" {
		item.Beneficiary = "BEN-NEW"
	}
	cmd.Deduction = &item
	_, err = tx.Exec(ctx, `INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
 VALUES($1,$2,'1',$3,'additional','childEducation',$4,'[2025-08-01,2026-01-01)',10000,100000,0,true,'2025-08-01 10:00:00+08')`, h.instance, item.Proof, value.Person, item.Beneficiary)
	must(t, err)
	_, err = d.s.Maintain(ctx, d.permit, d.operator, f.NewID(), "deduction", cmd)
	must(t, err)
}

func (d *deductionSeries327) changeThen(check func(context.Context), kind string) {
	h := d.h
	tx, e := h.admin.Begin(h.ctx)
	must(h.t, e)
	defer tx.Rollback(h.ctx)
	ctx := dbtx.With(h.ctx, tx)
	d.change(ctx, kind)
	_, e = tx.Exec(ctx, "SET LOCAL ROLE chnhcm_app")
	must(h.t, e)
	check(ctx)
}

func (d *deductionSeries327) afterChange(id string, missing func(context.Context) error, complete func(context.Context)) {
	d.changeThen(complete, "proof")
	d.damaged(true, id, missing, d.change)
}

func (d *deductionSeries327) upgrade(fail bool) {
	h, t := d.h, d.h.t
	t.Helper()
	// Only this ephemeral exact-prefix database is transformed. Keep all original
	// rows and compare complete records and original Go digests after upgrade.
	snapshot := func() string {
		var got string
		must(t, h.admin.QueryRow(h.ctx, `SELECT string_agg((to_jsonb(a)-'deduction_at_upgrade')::text,',' ORDER BY revision) FROM tax.regular_assessment a`).Scan(&got))
		return got
	}
	stats := func(label string) {
		must(t, pgx.BeginFunc(h.ctx, h.admin, func(tx pgx.Tx) error {
			taxFootprint327(t, h.ctx, tx, label)
			return nil
		}))
	}
	stats("重建来源索引前")
	saved := snapshot()
	h.exec(beforeGroup328 + "DROP INDEX staffing.assignment_by_person; DROP INDEX tax.tax_source_order; ALTER TABLE tax.regular_assessment DROP COLUMN deduction_digest,DROP COLUMN deduction_at_upgrade; DELETE FROM public.goose_db_version WHERE version_id IN (162,163,164)")
	migrate := func() error { return bootstrap.Migrate(h.ctx, h.admin, migrations.Files) }
	if fail {
		h.exec(`CREATE FUNCTION tax.deduction_block327() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'block migration 327';END $$;
   CREATE TRIGGER fail_deduction327 BEFORE UPDATE ON tax.regular_assessment FOR EACH ROW EXECUTE FUNCTION tax.deduction_block327()`)
		e := migrate()
		if e == nil || !strings.Contains(e.Error(), "block migration 327") || h.scalar(`SELECT count(*) FROM pg_attribute WHERE attrelid='tax.regular_assessment'::regclass AND NOT attisdropped AND attname IN ('deduction_digest','deduction_at_upgrade')`) != 0 || h.scalar(`SELECT count(*) FROM pg_trigger WHERE tgrelid='tax.regular_assessment'::regclass AND tgname='immutable_fact' AND tgenabled='O'`) != 1 {
			t.Fatal("中途失败未恢复原表", e)
		}
		h.exec("DROP TRIGGER fail_deduction327 ON tax.regular_assessment;DROP FUNCTION tax.deduction_block327()")
		d.interruptSourceIndex()
	}
	must(t, migrate())
	must(t, migrate())
	stats("重建来源索引后")
	if saved != snapshot() || h.scalar("SELECT count(*) FROM tax.regular_assessment WHERE NOT deduction_at_upgrade") != 0 || h.scalar("SELECT count(*) FROM public.goose_db_version WHERE version_id=162 AND is_applied") != 1 {
		t.Fatal("升级改变原评估、校验值或形成方式")
	}
	if _, e := h.admin.Exec(h.ctx, "UPDATE tax.regular_assessment SET deduction_digest=deduction_digest"); e == nil {
		t.Fatal("原件可改")
	}
	// Reuse the actual 161 column list. A pre-upgrade writer must fail on
	// the absent checks before accepting a row, including on an empty retry.
	var columns string
	must(t, h.admin.QueryRow(h.ctx, `SELECT string_agg(quote_ident(attname),',' ORDER BY attnum)
 FROM pg_attribute WHERE attrelid='tax.regular_assessment'::regclass AND attnum>0 AND NOT attisdropped AND attname NOT IN ('deduction_digest','deduction_at_upgrade')`).Scan(&columns))
	func() {
		tx, e := h.runtime.Pool.Begin(h.ctx)
		must(t, e)
		defer tx.Rollback(h.ctx)
		_, e = tx.Exec(h.ctx, "INSERT INTO tax.regular_assessment("+columns+") SELECT "+columns+" FROM tax.regular_assessment LIMIT 1")
		var err *pgconn.PgError
		if !errors.As(e, &err) || err.Code != "23502" || err.ColumnName != "deduction_digest" {
			t.Fatal("旧列写入未被新增非空列拒绝", e)
		}
	}()
	d.upgradeCost()
	t.Log("常规评估升级原值、原号及不可变", h.scalar("SELECT count(*) FROM tax.regular_assessment"), fail)
}

// Abort after the actual 00163 CREATE INDEX and before its ledger entry.
// Each predecessor has its own transaction. The surviving complete 00162
// database must be readable only by the upgrader, including on a retry.
func (d *deductionSeries327) interruptSourceIndex() {
	h, t := d.h, d.h.t
	t.Helper()
	snapshot := func() string {
		var got string
		must(t, h.admin.QueryRow(h.ctx, `SELECT jsonb_build_array(c.relowner,c.relacl,c.relrowsecurity,c.relforcerowsecurity,
     (SELECT jsonb_agg(to_jsonb(r) ORDER BY instance_id,revision) FROM tax.source_record r))::text
     FROM pg_class c WHERE c.oid='tax.source_record'::regclass`).Scan(&got))
		return got
	}
	rows := h.scalar("SELECT count(*) FROM tax.source_record")
	if rows == 0 {
		t.Fatal("缺少原来源")
	}
	before := snapshot()
	h.exec(`CREATE FUNCTION public.tax_index_block327() RETURNS event_trigger LANGUAGE plpgsql AS $$
 BEGIN
   IF EXISTS(SELECT FROM pg_event_trigger_ddl_commands() WHERE object_identity='tax.tax_source_order')
     THEN RAISE EXCEPTION 'block source index 327'; END IF;
 END $$;
 CREATE EVENT TRIGGER fail_index327 ON ddl_command_end WHEN TAG IN ('CREATE INDEX') EXECUTE FUNCTION public.tax_index_block327()`)
	e := bootstrap.Migrate(h.ctx, h.admin, migrations.Files)
	if e == nil || !strings.Contains(e.Error(), "block source index 327") {
		t.Fatal("未在建来源索引后中断", e)
	}
	h.exec("DROP EVENT TRIGGER fail_index327; DROP FUNCTION public.tax_index_block327()")
	if before != snapshot() || h.scalar(`SELECT count(*) FROM public.goose_db_version WHERE version_id=162 AND is_applied`) != 1 ||
		h.scalar(`SELECT count(*) FROM public.goose_db_version WHERE version_id>=163 OR to_regclass('tax.tax_source_order') IS NOT NULL`) != 0 {
		t.Fatal("来源索引升级中断未回到完整 162")
	}
	if bootstrap.CheckCurrentStorage(h.ctx, h.admin) == nil || h.runtime.Ready(h.ctx) == nil {
		t.Fatal("当前程序放行 162")
	}
	if r, err := bootstrap.Open(h.ctx, h.admin.Config().ConnString(), h.instance); err == nil {
		r.Close()
		t.Fatal("业务程序可打开 162")
	}
	must(t, bootstrap.Migrate(h.ctx, h.admin, migrations.Files))
	must(t, h.runtime.Ready(h.ctx))
	if before != snapshot() || h.scalar(`SELECT count(*) FROM public.goose_db_version WHERE version_id=163 AND is_applied`) != 1 ||
		h.scalar(`SELECT count(*) FROM pg_class s JOIN pg_class i ON s.relowner=i.relowner WHERE s.oid='tax.source_record'::regclass AND i.oid='tax.tax_source_order'::regclass`) != 1 {
		t.Fatal("来源、所有权或版本不符")
	}
	t.Log("来源索引中断回滚至 162，重启后原件及权限保留", rows)
}

// Run the exact upgrade once under EXPLAIN in an isolated, rollback-only
// transaction. This database belongs exclusively to TestRegularDeductions327.
func (d *deductionSeries327) upgradeCost() {
	h, t := d.h, d.h.t
	t.Helper()
	data, err := migrations.Files.ReadFile("00162_tax_deduction_adoption.sql")
	must(t, err)
	_, update, ok := strings.Cut(string(data), "DISABLE TRIGGER immutable_fact;")
	if !ok {
		t.Fatal("缺升级更新")
	}
	update, _, ok = strings.Cut(update, "ALTER TABLE tax.regular_assessment ENABLE TRIGGER")
	if !ok || strings.Count(update, ";") != 1 {
		t.Fatal("升级更新须为一条")
	}
	counts := map[string]int{}
	for _, name := range []string{"regular_assessment", "deduction_basis", "deduction_use"} {
		counts[name] = h.scalar("SELECT count(*) FROM tax." + name)
	}
	tx, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	_, e = tx.Exec(h.ctx, "ALTER TABLE tax.regular_assessment DISABLE TRIGGER immutable_fact")
	must(t, e)
	rows, e := tx.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+update)
	must(t, e)
	seen := map[string]float64{}
	planAccess326(t, rows, "regular_assessment", seen)
	t.Log("回填一条，原行和含过滤读数", counts, seen)
	for name, n := range counts {
		if name == "regular_assessment" {
			n *= 2
		}
		if seen[name] != float64(n) {
			t.Fatalf("回填表 %s 读量 %v，预期 %d", name, seen, n)
		}
	}
}

type deductionTrace327 struct {
	filingTrace327
	used []pgx.TraceQueryStartData
}

func (tr *deductionTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, usedPrefix327) {
		q.Args = append([]any(nil), q.Args...)
		tr.used = append(tr.used, q)
	}
	return tr.filingTrace327.TraceQueryStart(ctx, c, q)
}

const usedPrefix327 = "SELECT u.revision::text,u.deduction_revision::text,r.scope_id::text,u.cents,"

func (d *deductionSeries327) cost(run func(context.Context) error) {
	h, t := d.h, d.h.t
	t.Helper()
	cfg := h.runtime.Pool.Config().ConnConfig.Copy()
	tr := &deductionTrace327{}
	rounds := new(atomic.Int64)
	countExchanges327(cfg, rounds)
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	tx, e := conn.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	must(t, run(dbtx.With(h.ctx, tx)))
	if len(tr.used) != 2 || len(tr.adoption) != 2 {
		t.Fatal("逐月或原件核实次数", len(tr.used), len(tr.adoption))
	}
	taxFootprint327(t, h.ctx, tx, "追加正额原件")
	measure := func(q pgx.TraceQueryStartData, count int) taxRead327 {
		t.Helper()
		calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
		rounds.Store(0)
		rows, e := tx.Query(h.ctx, q.SQL, q.Args...)
		must(t, e)
		n := 0
		for rows.Next() {
			n++
		}
		must(t, rows.Err())
		if n != count || tr.trace326.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || rounds.Load() != 1 {
			t.Fatal("逐月及原件核实超出预算", n, count, rounds.Load())
		}
		rows, e = tx.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		plan := taxPlan327(t, rows)
		t.Log("逐项核对，驱动、SQL、暖往返各一", n, plan.total)
		return plan
	}
	for _, q := range tr.used {
		observed := measure(q, 1)
		prepared := taxPrepared327(t, h.ctx, tx, q)
		for _, plan := range []taxRead327{observed, prepared} {
			if plan.total["deduction_use"] > 2 {
				t.Error("逐月同月已享扩读", plan.total)
			}
			plan.check(t, h.ctx, tx, "source_record", map[string]int{"owner_source": 1})
		}
	}
	for i, q := range tr.adoption {
		decl, used := 1+2*i, 2*i
		observed := measure(q, decl+used)
		prepared := taxPrepared327(t, h.ctx, tx, q)
		for _, plan := range []taxRead327{observed, prepared} {
			for table, amount := range map[string]int{"deduction_basis": decl, "source_record": decl, "deduction": decl, "deduction_use": used} {
				if d.freshUntilAppend && plan.total[table] != float64(amount) {
					t.Error("新库逐笔原声明和实扣扩读", table, amount, plan.total)
				}
				plan.check(t, h.ctx, tx, table, map[string]int{"": amount})
			}
		}
	}
}

// The same ledger rejects a pending promise before it gets to deductions.
// Exercise that guard, and re-execute the two captured monthly queries while
// the promise exists and after reversing it in a rollback-only transaction.
func (d *deductionSeries327) reservedUse(plan tax.Plan, in tax.EvaluateRequest, result, assessment string, used []pgx.TraceQueryStartData) {
	h, t := d.h, d.h.t
	t.Helper()
	tx, e := h.runtime.Pool.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	ctx := dbtx.With(h.ctx, tx)
	key := f.NewID()
	d.refused(tx, func(ctx context.Context) error {
		_, e := d.s.Assess(ctx, d.operator, "test", key, in)
		return e
	})
	successor := f.NewID()
	for _, pending := range []bool{true, false} {
		if !pending {
			if err := d.s.Reverse(ctx, result, successor); err != nil {
				t.Fatal("未付释放失败", err)
			}
		}
		found := map[string]bool{}
		for _, q := range used {
			rows, e := tx.Query(ctx, q.SQL, q.Args...)
			must(t, e)
			lines, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (monthlyLine327, error) {
				var v monthlyLine327
				e := row.Scan(&v.source, &v.declaration, &v.scope, &v.cents, &v.reserved)
				return v, e
			})
			must(t, e)
			if !pending {
				if len(lines) != 0 {
					t.Fatal("释放后仍占用", lines)
				}
				continue
			}
			if len(lines) != 1 || !lines[0].reserved || lines[0].cents != 100000 || lines[0].source != assessment ||
				lines[0].scope != d.second.Scope || found[lines[0].declaration] {
				t.Fatal("承诺未按两份声明占用", lines)
			}
			found[lines[0].declaration] = true
		}
		if pending && !found[d.second.Revision] {
			t.Fatal("缺原子女教育占用")
		}
	}
	// A release moves the commitment tail. The original plan is stale.
	d.refused(tx, func(ctx context.Context) error {
		_, e := d.s.Assess(ctx, d.operator, "test", key, in)
		return e
	})
	plan.ID, plan.Revision, plan.Previous = f.NewID(), f.NewID(), successor
	in.Proposal, in.Revision = plan.ID, plan.Revision
	nextKey := f.NewID()
	original := d.s.Plan
	defer func() { d.s.Plan = original }()
	d.s.Plan = func(ctx context.Context, id, rev string) (tax.Plan, error) {
		if id == plan.ID && rev == plan.Revision {
			return plan, nil
		}
		return original(ctx, id, rev)
	}
	probe := &monthlyRead327{Tx: tx}
	after, e := d.s.Assess(dbtx.With(ctx, probe), d.operator, "test", nextKey, in)
	if e != nil {
		t.Fatal("释放后重新核定", e)
	}
	again, e := d.s.Assess(dbtx.With(ctx, probe), d.operator, "test", nextKey, in)
	if e != nil || again != after {
		t.Fatal("重核原号未返回原件", e)
	}
	if len(probe.calls) != 2 || len(probe.rows) != 0 || after.Tax != 34350 || after.ID == assessment {
		t.Fatal("释放后新拟发重核", len(probe.calls), probe.rows, after)
	}
	var n int
	must(t, tx.QueryRow(ctx, `SELECT count(*) FROM tax.deduction_use WHERE instance_id=$1 AND assessment_revision=$2 AND month='2025-08-01' AND cents=100000`, h.instance, after.ID).Scan(&n))
	if n != 2 {
		t.Fatal("释放后未重新扣两项", n)
	}
	t.Log("八月两笔各一千元占用，反向后逐月占用为零，原拟发拒绝，新拟发重核及同号重送", after.Tax)
}

const openingUseWhere327 = "WHERE u.instance_id=$1 AND u.opening_revision=$2"

// Include an out-of-period use that would disappear in an inner join to
// the six zero months. Roll the damaged data back before the assessment.
func (d *deductionSeries327) zeroOpening(ctx context.Context, old tax.Source, revision string) {
	t := d.h.t
	t.Helper()
	d.orphanUse(ctx, old, revision)
	parent, err := dbtx.Require(ctx)
	must(t, err)
	tx, err := parent.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	ctx = dbtx.With(ctx, tx)
	value := old.SourceValue
	value.Opening = &tax.Opening{Origin: "NO-PRIOR-327", NoPrior: true, Months: []tax.OpeningMonth{}}
	none, err := d.s.Maintain(ctx, d.permit, d.operator, f.NewID(), "opening", tax.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: value})
	must(t, err)
	d.orphanUse(ctx, none, revision)
}

func (d *deductionSeries327) orphanUse(ctx context.Context, old tax.Source, revision string) {
	t := d.h.t
	t.Helper()
	parent, err := dbtx.Require(ctx)
	must(t, err)
	tx, err := parent.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	d.openingPlan(ctx, old, 0)
	q := &filingDamage327{Tx: tx, from: openingUseWhere327, to: openingUseWhere327 + " AND false"}
	read := dbtx.With(ctx, q)
	v, err := d.s.LedgerAt(read, old.Ledger, 1)
	must(t, err)
	if q.hits != 0 || v.Version != 1 || v.Opening != old.Revision || v.Status != "confirmed" || v.Additional != 0 {
		t.Fatal("零额期初有多余查证或未确认", q.hits, v.Status)
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.deduction_use(instance_id,revision,opening_revision,deduction_revision,month,cents,share_bps)
 VALUES($1,$2,$2,$3,'2025-07-01',100000,10000)`, d.h.instance, old.Revision, revision)
	must(t, err)
	v, err = d.s.LedgerAt(read, old.Ledger, 1)
	var fault *f.Fault
	if q.hits != 0 || !errors.As(err, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(v, tax.LedgerView{}) {
		t.Fatal("零额期初七月孤行未拒", q.hits, v.Status, err)
	}
	t.Log("零额期初不读空明细，叠加七月孤行待核，期初月数", len(old.Opening.Months))
}

// Keep the month and its aggregate. Drop only the second read of the
// positive June allocation, including when its supporting proof has changed.
func (d *deductionSeries327) missingOpening(ctx context.Context, old tax.Source, changed bool) {
	t := d.h.t
	t.Helper()
	parent, err := dbtx.Require(ctx)
	must(t, err)
	const match = openingUseWhere327
	q := &filingDamage327{Tx: parent, from: match, to: match + " AND false"}
	check := func(op string, e error, empty bool) {
		t.Helper()
		var fault *f.Fault
		if q.hits != 1 || !errors.As(e, &fault) || fault.Code != "M11_PENDING" || !empty {
			t.Errorf("%s 期初整月未取回 证明已更正=%v 命中=%d 结果空=%v 错误=%v", op, changed, q.hits, empty, e)
		} else {
			t.Log(op, "六月期初整月漏读拒绝且无结果，证明已更正", changed)
		}
	}
	v, err := d.s.LedgerAt(dbtx.With(ctx, q), old.Ledger, 1)
	check("历史查账", err, reflect.DeepEqual(v, tax.LedgerView{}))
}

// The original branch still exercises a 1,000-yuan opening. In a separate
// savepoint make a second correction and let a peer claim the same item.
func (d *deductionSeries327) checkOpeningUse(ctx context.Context, old tax.Source, opening tax.SourceValue, declaration tax.Source, value tax.SourceValue, input tax.EvaluateRequest) {
	h, t := d.h, d.h.t
	t.Helper()
	parent, e := dbtx.Require(ctx)
	must(t, e)
	tx, e := parent.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	ctx = dbtx.With(ctx, tx)
	var initialUses int
	must(t, tx.QueryRow(ctx, `SELECT count(*) FROM tax.deduction_use WHERE instance_id=$1 AND month='2025-06-01'`, h.instance).Scan(&initialUses))
	if initialUses != 1 {
		t.Fatal("期初首档明细数", initialUses)
	}
	d.openingPlan(ctx, old, 1)
	withAmount := func(proof, revision string, n int64) tax.SourceValue {
		o := *opening.Opening
		o.Origin = proof
		o.Months = append([]tax.OpeningMonth(nil), o.Months...)
		o.Months[5].Additional = taxValue(n)
		o.Months[5].Uses = []tax.DeductionUse{{Revision: revision, Share: 10000, Amount: n}}
		v := opening
		v.Opening = &o
		return v
	}
	cmd := tax.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: withAmount("JUNE-REPLACED", declaration.Revision, 200000)}
	sourceKey := f.NewID()
	child, e := tx.Begin(ctx)
	must(t, e)
	const match = openingUseWhere327
	damage := &filingDamage327{Tx: child, from: match, to: match + " AND false"}
	out, e := d.s.Maintain(dbtx.With(ctx, damage), d.permit, d.operator, sourceKey, "opening", cmd)
	var fault *f.Fault
	if damage.hits != 1 || !errors.As(e, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(out, tax.Source{}) {
		t.Errorf("更正期初整月漏读 命中=%d 返回版=%s 错误=%v", damage.hits, out.Revision, e)
	}
	must(t, child.Rollback(ctx))
	revised, e := d.s.Maintain(ctx, d.permit, d.operator, sourceKey, "opening", cmd)
	must(t, e)
	if revised.Previous != old.Revision || revised.Ledger != old.Ledger {
		t.Fatal("非同期初后继")
	}
	peer, post, job := f.NewID(), f.NewID(), f.NewID()
	h.exec(`INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
   VALUES($1,'JUNE-PEER','1',$2,'additional','elderCare','PARENT','[2025-06-01,2025-07-01)',10000,300000,0,true,'2025-06-28 08:00+08')`, h.instance, peer)
	peerSource := func(kind string, v tax.SourceValue) tax.Source {
		v.Person = peer
		permit := func(ctx context.Context, kind string, c tax.SourceCommand, prev *tax.Source) (tax.SourceAuthority, error) {
			a, e := d.permit(ctx, kind, c, prev)
			if e != nil {
				return a, e
			}
			a.AssignmentSource = job
			a.Assignments[0].Assignment, a.Assignments[0].Source = post, job
			return a, nil
		}
		line, e := d.s.Maintain(ctx, permit, d.operator, f.NewID(), kind, tax.SourceCommand{Action: "create", SourceValue: v})
		must(t, e)
		return line
	}
	item := *value.Deduction
	item.Proof = "JUNE-PEER"
	value.Deduction = &item
	other := peerSource("deduction", value)
	otherOpening := peerSource("opening", withAmount("JUNE-PEER", other.Revision, 150000))
	var uses int
	must(t, tx.QueryRow(ctx, `SELECT count(*) FROM tax.deduction_use WHERE instance_id=$1 AND month='2025-06-01' AND
    ((opening_revision=$2 AND cents=100000 AND deduction_revision=$5) OR
     (opening_revision=$3 AND cents=200000 AND deduction_revision=$5) OR
     (opening_revision=$4 AND cents=150000 AND deduction_revision=$6))`, h.instance, old.Revision, revised.Revision, otherOpening.Revision, declaration.Revision, other.Revision).Scan(&uses))
	if uses != 3 {
		t.Fatal("期初旧版、现版或他人采用缺失", uses)
	}
	branch, e := tx.Begin(ctx)
	must(t, e)
	assessCtx := dbtx.With(ctx, branch)
	probe := &monthlyRead327{Tx: branch}
	input.OpeningRevision = revised.Revision
	key := f.NewID()
	ref, e := d.s.Assess(dbtx.With(ctx, probe), d.operator, "test", key, input)
	must(t, e)
	if len(probe.calls) != 1 || len(probe.rows) != 1 || probe.rows[0] != (monthlyLine327{revised.Revision, declaration.Revision, old.Scope, 200000, false}) {
		t.Fatal("期初串人或版本不符", len(probe.calls), probe.rows)
	}
	var extra int64
	must(t, branch.QueryRow(ctx, `SELECT sum(cents) FROM tax.deduction_use WHERE instance_id=$1 AND assessment_revision=$2 AND deduction_revision=$3`, h.instance, ref.ID, declaration.Revision).Scan(&extra))
	if ref.Tax != 31350 || extra != 100000 {
		t.Fatal("期初续扣不符", ref.Tax, extra)
	}
	again, e := d.s.Assess(assessCtx, d.operator, "test", key, input)
	must(t, e)
	if again != ref {
		t.Fatal("期初重送改变结果")
	}
	// An uncommitted additional use is still visible on this connection.
	// Keep the prepared statement but restore the exact pre-assessment inputs.
	must(t, branch.Rollback(ctx))
	must(t, tx.QueryRow(ctx, "SELECT count(*) FROM tax.deduction_use WHERE instance_id=$1 AND month='2025-06-01'", h.instance).Scan(&uses))
	if uses != 3 {
		t.Fatal("期初核验未还原三笔明细", uses)
	}
	d.openingPlan(ctx, revised, 1)
	q := probe.calls[0]
	rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	for _, plan := range []taxRead327{taxPlan327(t, rows), taxPrepared327(t, ctx, tx, q)} {
		owner, successor := 0, 0
		for _, scan := range plan.scans {
			if scan.Table != "source_record" {
				continue
			}
			t.Log("核本人及期初后继", scan)
			switch scan.Alias {
			case "owner_source":
				owner += scan.Loops
			case "newer":
				successor += scan.Loops
			default:
				t.Fatal("未知原件访问", scan)
			}
		}
		if owner < 1 || successor < 1 {
			t.Fatal("未执行本人或后继核验", owner, successor)
		}
	}
	t.Log("六月原享、改后、他人、本人续扣及预扣", 100000, 200000, 150000, extra, ref.Tax)
}

type monthlyRead327 struct {
	pgx.Tx
	omit  bool
	calls []pgx.TraceQueryStartData
	rows  []monthlyLine327
}

type monthlyLine327 struct {
	source, declaration, scope string
	cents                      int64
	reserved                   bool
}

type monthlyRows327 struct {
	pgx.Rows
	read *monthlyRead327
}

func (r monthlyRows327) Scan(dest ...any) error {
	if err := r.Rows.Scan(dest...); err != nil {
		return err
	}
	r.read.rows = append(r.read.rows, monthlyLine327{*dest[0].(*string), *dest[1].(*string), *dest[2].(*string), *dest[3].(*int64), *dest[4].(*bool)})
	return nil
}

func (p *monthlyRead327) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if !strings.HasPrefix(q, usedPrefix327) {
		return p.Tx.Query(ctx, q, args...)
	}
	p.calls = append(p.calls, pgx.TraceQueryStartData{SQL: q, Args: append([]any(nil), args...)})
	if p.omit {
		q += " AND $4<>'childEducation'"
	}
	rows, e := p.Tx.Query(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	return monthlyRows327{rows, p}, nil
}

func (d *deductionSeries327) usedProof(tx pgx.Tx, run func(context.Context) error, omit bool) {
	h, t := d.h, d.h.t
	t.Helper()
	q := &monthlyRead327{Tx: tx, omit: omit}
	code := "M11_ADOPTION_CHANGED"
	if omit {
		code = "M11_PENDING"
	}
	d.rejectDeduction(q, run, code)
	var source, elder string
	must(t, tx.QueryRow(h.ctx, `SELECT u.revision::text,u.deduction_revision::text FROM tax.deduction_use u
  JOIN tax.deduction d ON (d.instance_id,d.revision)=(u.instance_id,u.deduction_revision)
  WHERE d.item='elderCare' AND u.month='2025-08-01'`).Scan(&source, &elder))
	want := map[string]bool{elder: true}
	if !omit {
		want[d.second.Revision] = true
	}
	if len(q.calls) != 2 || len(q.rows) != len(want) {
		t.Fatal("八月逐项读数", code, len(q.calls), q.rows)
	}
	for _, r := range q.rows {
		if !want[r.declaration] || r.source != source || r.scope != d.second.Scope || r.reserved || r.cents != 100000 {
			t.Fatal("八月已享非原件", r)
		}
		delete(want, r.declaration)
	}
	t.Log("八月逐项查回已享原版，子女教育是否遮缺", omit, code, q.rows)
}

func (d *deductionSeries327) refused(tx pgx.Tx, run func(context.Context) error) {
	d.rejectDeduction(tx, run, "M11_PENDING")
}
func (d *deductionSeries327) rejectDeduction(tx pgx.Tx, run func(context.Context) error, code string) {
	h, t := d.h, d.h.t
	t.Helper()
	facts := func() int {
		var n int
		must(t, tx.QueryRow(h.ctx, `SELECT (SELECT count(*) FROM tax.promise)+(SELECT count(*) FROM tax.ledger_entry)+(SELECT count(*) FROM tax.regular_assessment)+(SELECT count(*) FROM tax.command_receipt)`).Scan(&n))
		return n
	}
	n := facts()
	e := run(dbtx.With(h.ctx, tx))
	var fault *f.Fault
	if !errors.As(e, &fault) || fault.Code != code || facts() != n {
		t.Fatal("原扣除损坏未拒或新增事实", e)
	}
}

// Derive the check value from the same upgrade projection after hiding
// exactly one old row. Both views and the column alias live only in this
// rollback-only database transaction. No original or digest is updated.
func (d *deductionSeries327) damaged(declaration bool, revision string, run func(context.Context) error, before ...func(context.Context, string)) {
	h, t := d.h, d.h.t
	t.Helper()
	tx, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	for _, fn := range before {
		fn(dbtx.With(h.ctx, tx), "proof")
	}
	table := "deduction_use"
	if declaration {
		table = "deduction_basis"
	}
	sql, err := migrations.Files.ReadFile("00162_tax_deduction_adoption.sql")
	must(t, err)
	_, projection, ok := strings.Cut(string(sql), "WITH declarations AS MATERIALIZED (")
	if !ok {
		t.Fatal("缺回填集合")
	}
	projection, _, ok = strings.Cut(projection, "WHERE (target.instance_id,target.revision)")
	if !ok {
		t.Fatal("缺回填更新")
	}
	projection = strings.Replace(projection, "UPDATE tax.regular_assessment target\nSET deduction_at_upgrade=true, deduction_digest=", "SELECT a.*,true AS deduction_at_upgrade,", 1)
	projection = strings.Replace(projection, "'UTF8'))\nFROM tax.regular_assessment a", "'UTF8')) AS deduction_digest\nFROM tax.held_assessment327 a", 1)
	_, e = tx.Exec(h.ctx, `ALTER TABLE tax.`+table+` RENAME TO held_detail327;
 CREATE VIEW tax.`+table+` AS SELECT * FROM tax.held_detail327 WHERE NOT (revision='`+revision+`' AND deduction_revision='`+d.second.Revision+`');
 ALTER TABLE tax.regular_assessment RENAME TO held_assessment327;
 ALTER TABLE tax.held_assessment327 RENAME COLUMN deduction_digest TO held_digest327;
 ALTER TABLE tax.held_assessment327 RENAME COLUMN deduction_at_upgrade TO held_upgrade327;
 CREATE VIEW tax.regular_assessment AS WITH declarations AS MATERIALIZED (`+projection+`;
 GRANT SELECT ON tax.regular_assessment,tax.`+table+` TO chnhcm_app;SET LOCAL ROLE chnhcm_app`)
	must(t, e)
	var differs bool
	must(t, tx.QueryRow(h.ctx, "SELECT deduction_digest<>held_digest327 FROM tax.regular_assessment WHERE revision=$1", revision).Scan(&differs))
	if !differs {
		t.Fatal("未遮到指定原件", table)
	}
	d.refused(tx, run)
	t.Log("升级留存缺件待核", table, revision)
}
