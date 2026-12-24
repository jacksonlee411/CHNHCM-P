//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type filingTrace327 struct {
	trace326
	calls, heads, openings, originals, pending, adoption []pgx.TraceQueryStartData
}

func (tr *filingTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "WITH adopted AS MATERIALIZED (") && strings.Contains(q.SQL, "SELECT 0 AS part,b.deduction_revision::text,") {
		q.Args = append([]any(nil), q.Args...)
		tr.adoption = append(tr.adoption, q)
	}
	if strings.Contains(q.SQL, "WHERE c.instance_id=$1 AND c.result_id=$2") && strings.Contains(q.SQL, "q.authority_use_count,") && !strings.HasPrefix(q.SQL, "EXPLAIN") {
		q.Args = append([]any(nil), q.Args...)
		tr.pending = append(tr.pending, q)
	}
	if strings.Contains(q.SQL, "FROM tax.ledger_entry e CROSS JOIN LATERAL") && strings.Contains(q.SQL, "q.authority_use_count,") && strings.Contains(q.SQL, "q.authority_use_count,a.deduction_digest") && !strings.HasPrefix(q.SQL, "EXPLAIN") {
		q.Args = append([]any(nil), q.Args...)
		tr.originals = append(tr.originals, q)
	}
	if strings.HasPrefix(q.SQL, "WITH candidates AS MATERIALIZED") && strings.Contains(q.SQL, "FROM tax.opening o") {
		q.Args = append([]any(nil), q.Args...)
		tr.openings = append(tr.openings, q)
	}
	if strings.HasPrefix(q.SQL, "WITH RECURSIVE first_use AS") {
		q.Args = append([]any(nil), q.Args...)
		tr.calls = append(tr.calls, q)
	}
	if strings.Contains(q.SQL, "count(next_row.revision) FILTER(WHERE r.revision=$2)") && !strings.HasPrefix(q.SQL, "EXPLAIN") {
		q.Args = append([]any(nil), q.Args...)
		tr.heads = append(tr.heads, q)
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

// Compare the original database before and after ANALYZE and again
// with another employer present. Only the unrelated employer persists.
func checkFilingCorrections327(h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, reg, identity, origin tax.Source, input tax.EvaluateRequest, sideSource *string) {
	h.t.Helper()
	for step, label := range []string{"原库", "原库更新统计", "异主体384人"} {
		if step == 2 {
			taxBackground327(h, s, reg.Period, reg.Scope)
		}
		if step > 0 {
			h.exec("ANALYZE tax.source_record,tax.tax_identity,tax.withholding_registration,tax.source_assignment_use,tax.source_purpose_use,tax.deduction,tax.deduction_basis,tax.deduction_use")
		}
		h.t.Log("原库和其他主体对照", label)
		filingSeries327(h, s, permit, subject, reg, identity, origin, input, sideSource, step)
	}
}

// This connection and all corrections are isolated from the main sequence.
// Exercise the same issued proposals, source store, and confirmed ledger.
// A new sequence, or a new authority with the same name, cannot pass.
func filingSeries327(h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, reg, identity, origin tax.Source, input tax.EvaluateRequest, sideSource *string, step int) {
	t := h.t
	t.Helper()
	cfg := h.runtime.Pool.Config().ConnConfig.Copy()
	tr := &filingTrace327{}
	rounds := new(atomic.Int64)
	countExchanges327(cfg, rounds)
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	for _, label := range []string{"更正一次", "两次直接重核", "两次逐次重核", "中途改证明再改回", "同主体其他人", "兼岗来源变更", "撤销后继登记", "撤销后继身份", "兼岗撤去", "兼岗月底退出"} {
		if step > 0 && label != "更正一次" && label != "两次直接重核" && label != "两次逐次重核" && label != "同主体其他人" {
			continue
		}
		func() {
			tx, e := conn.Begin(h.ctx)
			must(t, e)
			defer tx.Rollback(h.ctx)
			ctx := dbtx.With(h.ctx, tx)
			tr.calls, tr.heads, tr.originals, tr.adoption = nil, nil, nil, nil
			original, e := s.LedgerAt(ctx, origin.Ledger, 3)
			must(t, e)
			if original.Withheld != 106800 || original.Status != "confirmed" || len(original.Entries) != 2 || len(tr.calls) != 0 {
				t.Fatal("更正前原账或附加查询异常")
			}
			if label == "更正一次" {
				taxFootprint327(t, ctx, tx, "未更号")
				tr.checkHeads(t, ctx, tx, rounds, 0)
			}
			revised := reg
			updated := identity
			correct := func(kind string, old tax.Source, value tax.SourceValue) tax.Source {
				t.Helper()
				row, e := s.Maintain(ctx, permit, subject, f.NewID(), kind, tax.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: value})
				must(t, e)
				if row.Previous != old.Revision || row.Scope != origin.Scope || row.ID != old.ID {
					t.Fatal("更号更换了范围或原编号", kind)
				}
				return row
			}
			n := 1
			if label == "两次直接重核" || label == "两次逐次重核" || label == "中途改证明再改回" {
				n = 2
			}
			key := f.NewID()
			var other tax.Source
			if label == "同主体其他人" {
				for range 12 {
					v := identity.SourceValue
					v.Person = f.NewID()
					other, e = s.Maintain(ctx, permit, subject, f.NewID(), "identity", tax.SourceCommand{Action: "create", SourceValue: v})
					must(t, e)
				}
			}
			for k := 1; k <= n; k++ {
				v := revised.SourceValue
				r := *v.Registration
				r.Number = fmt.Sprintf("SAME-327-%d", k)
				v.Registration = &r
				revised = correct("registration", revised, v)
				if other.ID != "" {
					ov := other.SourceValue
					oi := *ov.Identity
					oi.Registration = revised.Revision
					ov.Identity = &oi
					other = correct("identity", other, ov)
					if other.Person == identity.Person || other.Identity.Registration != revised.Revision {
						t.Fatal("另一人重核不符")
					}
				}
				counts := func() (n int) {
					must(t, tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM tax.regular_assessment)+(SELECT count(*) FROM tax.command_receipt)").Scan(&n))
					return
				}
				prior := counts()
				before, e := s.Assess(ctx, subject, "test", key, input)
				if counts() != prior {
					t.Fatal("身份未核新增评估或回执")
				}
				if other.ID != "" {
					t.Log("他人已重核，本人仍缺，评估和回执无新增", e)
				}
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Code != "M11_PENDING" || before != (tax.AssessmentRef{}) {
					t.Fatalf("身份未重核应待补，实际 %v %v", before, e)
				}
				if label == "两次直接重核" && k == 1 {
					continue
				}
				iv := identity.SourceValue
				i := *iv.Identity
				i.Registration = revised.Revision
				if label == "中途改证明再改回" && k == 1 {
					i.Evidence = "CHANGED"
				}
				if label == "兼岗来源变更" {
					// Both the source authority adopting the identity and the
					// employment reader report the same complete, newer publication.
					old := *sideSource
					defer func() { *sideSource = old }()
					*sideSource = f.NewID()
					// Reissue the current wage interval against the same new publication.
					// The saved wage evidence for past results must stay unchanged.
					priorWages := s.WageUse
					defer func() { s.WageUse = priorWages }()
					s.WageUse = func(ctx context.Context, plan tax.Plan, result string, spans []tax.SourceSlice) ([]tax.SourceSlice, error) {
						uses, e := priorWages(ctx, plan, result, spans)
						if result == "" {
							for j := range uses {
								if uses[j].Source == old {
									uses[j].Source = *sideSource
								}
							}
						}
						return uses, e
					}
				}
				iv.Identity = &i
				if label == "兼岗撤去" || label == "兼岗月底退出" {
					checkPostExit327(t, ctx, tx, s, permit, subject, identity, iv, origin.Ledger, input, label == "兼岗月底退出")
					return
				}
				updated = correct("identity", updated, iv)
			}
			if label == "撤销后继登记" || label == "撤销后继身份" {
				kind, target := "registration", revised
				if label == "撤销后继身份" {
					kind, target = "identity", updated
				}
				deleted, e := s.Maintain(ctx, permit, subject, f.NewID(), kind, tax.SourceCommand{Action: "delete", ID: target.ID, Expected: target.Revision})
				must(t, e)
				if deleted.Previous != target.Revision || deleted.Action != "delete" {
					t.Fatal("撤销未指向后继")
				}
				original.Status = "invalid"
				old, e := s.LedgerAt(ctx, origin.Ledger, 3)
				if e != nil || !reflect.DeepEqual(old, original) {
					t.Fatal(label, "完整原件应仍可查", e, old.Status)
				}
				const from = "FROM tax.source_assignment_use a WHERE"
				probe := &filingDamage327{Tx: tx, from: from, to: from + " (a.revision<>'" + identity.Revision + "' OR a.assignment_id=(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision)) AND"}
				missing, e := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, 3)
				var fault *f.Fault
				if probe.hits == 0 || !errors.As(e, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(missing, tax.LedgerView{}) {
					t.Fatal(label, "遮蔽原件缺岗", e, missing.Status)
				}
				t.Log(label, "原账失效可查，原身份兼岗缺件待核且不返账")
				return
			}
			tr.calls = nil
			got, e := s.Assess(ctx, subject, "test", key, input)
			if label == "兼岗来源变更" {
				old, historyErr := s.LedgerAt(ctx, origin.Ledger, 3)
				original.Status = "invalid"
				if historyErr != nil || !reflect.DeepEqual(old, original) || !tax.IsAdoptionChanged(e) || got != (tax.AssessmentRef{}) {
					t.Fatal("兼岗确有新发布，原账应可查失效且续算拒绝", historyErr, old.Status, e)
				}
				probe := &filingDamage327{Tx: tx, from: "FROM tax.source_assignment_use a WHERE", to: "FROM tax.source_assignment_use a WHERE a.assignment_id<>(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision) AND"}
				missing, err := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, 3)
				var fault *f.Fault
				if probe.hits == 0 || !errors.As(err, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(missing, tax.LedgerView{}) {
					t.Fatal("真实变化掩盖原身份缺件", err)
				}
				t.Log("兼岗发布变化，原账失效可读，续算拒绝，叠加缺件待核")
				return
			}
			if label == "中途改证明再改回" {
				if !tax.IsAdoptionChanged(e) || got != (tax.AssessmentRef{}) {
					t.Fatal("身份实变被端点掩盖", got, e)
				}
				t.Log(label, "拒绝", e)
				checkFilingDamage327(t, ctx, tx, s, origin.Ledger, identity, updated, revised, subject, input, true)
				return
			}
			must(t, e)
			if got.Tax != 17200 || got.Version != 3 || len(tr.calls) != 1 {
				t.Fatal("更号后追加或取证次数", got, len(tr.calls))
			}
			q := tr.calls[0]
			again, e := s.Assess(ctx, subject, "test", key, input)
			must(t, e)
			if again != got {
				t.Fatal("更号后原号重送不符")
			}
			var matches bool
			must(t, tx.QueryRow(ctx, `SELECT registration_revision=$3 AND identity_revision=$4 AND ledger_id=$5
 FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2`, h.instance, got.ID, revised.Revision, updated.Revision, origin.Ledger).Scan(&matches))
			if !matches {
				t.Fatal("新评估未采新登记和身份")
			}
			tr.calls, tr.heads, tr.originals, tr.adoption = nil, nil, nil, nil
			previous, e := s.LedgerAt(ctx, origin.Ledger, 3)
			must(t, e)
			if !reflect.DeepEqual(previous, original) || len(tr.calls) != 1 {
				t.Fatal("更号改变原所得或重复取证", len(tr.calls))
			}
			taxFootprint327(t, ctx, tx, label)
			if label == "更正一次" || label == "同主体其他人" {
				tr.checkHeads(t, ctx, tx, rounds, 2)
				tr.checkOriginals(t, ctx, tx, rounds)
			}
			if step == 0 && (label == "两次逐次重核" || label == "更正一次" || label == "两次直接重核") {
				checkFilingDamage327(t, ctx, tx, s, origin.Ledger, identity, updated, revised, subject, input, false)
			}
			expected := 2 + n*2
			if label == "两次直接重核" {
				expected--
			}
			tr.measure(t, ctx, tx, rounds, q, expected, expected-(1+n), 2, 2)
			t.Log(label, "更号后用原账原号续算", original.Version, original.Withheld, got.Tax)
		}()
	}
}
func (tr *filingTrace327) measure(t *testing.T, ctx context.Context, tx pgx.Tx, rounds *atomic.Int64, q pgx.TraceQueryStartData, size, identities, posts, exact int) {
	t.Helper()
	for pass := 0; pass < 2; pass++ {
		calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
		rounds.Store(0)
		rows, e := tx.Query(ctx, q.SQL, q.Args...)
		must(t, e)
		count := 0
		for rows.Next() {
			count++
		}
		must(t, rows.Err())
		calls, sql = tr.trace326.calls.Load()-calls, tr.sql.Load()-sql
		if count != size+identities*(posts-1) || calls != 1 || sql != 1 || pass == 1 && rounds.Load() != 1 {
			t.Fatal("同主体更号访问异常", size, count, calls, sql, rounds.Load())
		}
		t.Log("更号核链，版数、行数、驱动、SQL、往返", size, count, calls, sql, rounds.Load())
	}
	rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	observed := taxPlan327(t, rows)

	prepared := taxPrepared327(t, ctx, tx, q)
	if !reflect.DeepEqual(observed.total, prepared.total) {
		t.Log("原预备与独立计划读量不同", prepared.total, observed.total)
	}
	for _, plan := range []taxRead327{observed, prepared} {
		seen := plan.total
		t.Log("更号核链行数", size, seen)
		plan.check(t, ctx, tx, "source_record", map[string]int{"r": exact, "n": size - 2, "successor": 0})
		for table, amount := range map[string]int{"tax_identity": identities, "withholding_registration": size - identities, "source_assignment_use": posts * identities, "source_purpose_use": size - identities} {
			plan.check(t, ctx, tx, table, map[string]int{"": amount})
		}
	}
}

// R07 is posted. R08 has the same filing and identity, a complete payment
// and tax receipt, but no income confirmation yet. Exercise both paths in one
// transaction, then discard the corrections and retry the original command.
func checkPendingFiling327(t *testing.T, ctx context.Context, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, reg, identity, origin tax.Source, result string, recognize func(context.Context) error) {
	t.Helper()
	tx, e := dbtx.Require(ctx)
	must(t, e)
	before, e := s.LedgerAt(ctx, origin.Ledger, 2)
	must(t, e)
	if before.Status != "confirmed" || len(before.Entries) != 1 {
		t.Fatal("缺已确认原件")
	}
	rv := reg.SourceValue
	r := *rv.Registration
	r.Number = "SAME-327-PENDING"
	rv.Registration = &r
	newer, e := s.Maintain(ctx, permit, subject, f.NewID(), "registration", tax.SourceCommand{Action: "correct", ID: reg.ID, Expected: reg.Revision, SourceValue: rv})
	must(t, e)
	iv := identity.SourceValue
	i := *iv.Identity
	i.Registration = newer.Revision
	iv.Identity = &i
	_, e = s.Maintain(ctx, permit, subject, f.NewID(), "identity", tax.SourceCommand{Action: "correct", ID: identity.ID, Expected: identity.Revision, SourceValue: iv})
	must(t, e)
	totals := func() [5]int {
		var out [5]int
		must(t, tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM tax.ledger_entry),(SELECT count(*) FROM tax.deduction_use),
 (SELECT count(*) FROM tax.command_receipt),(SELECT count(*) FROM tax.income_evidence WHERE result_id=$1),(SELECT count(*) FROM tax.promise)`, result).Scan(&out[0], &out[1], &out[2], &out[3], &out[4]))
		return out
	}
	start := totals()
	after, e := s.LedgerAt(ctx, origin.Ledger, 2)
	must(t, e)
	if !reflect.DeepEqual(before, after) || start[3] != 1 {
		t.Fatal("已确认所得改变或待确认实付原件缺失", start)
	}
	if e = s.CheckAdoption(ctx, result); !tax.IsAdoptionChanged(e) {
		t.Fatal("未确认采用误用更号", e)
	}
	if e = recognize(ctx); !tax.IsAdoptionChanged(e) {
		t.Fatal("未确认所得误用更号", e)
	}
	probe := &missingTaxEvidence{Tx: tx, before: "FROM tax.income_evidence WHERE instance_id=", after: "FROM tax.income_evidence WHERE false AND instance_id="}
	if e = s.CheckAdoption(dbtx.With(ctx, probe), result); probe.hits == 0 || e == nil || tax.IsAdoptionChanged(e) {
		t.Fatal("已知更号掩盖原所得缺件", probe.hits, e)
	}
	if totals() != start {
		t.Fatal("待确认误写所得、采用或回执")
	}
	t.Log("更号重核保留七月原确认，八月已付未确认仍拒，叠加缺件报核验失败，五表无新增")
}

func TestRegularFilingOrder327(t *testing.T) {
	runIncomeSample(t, fresh(t), false, false, "", false, nil, "filing")
}

// M11 store and transactions are real. Principal, employment and access
// are held constant by the same controlled ports as TestRegularIncomeLedger.
func checkFilingOrder327(h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, reg, identity tax.Source) {
	t := h.t
	next := f.NewID
	save := func(key, kind string, cmd tax.SourceCommand) (row tax.Source, err error) {
		err = pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
			var e error
			row, e = s.Maintain(dbtx.With(h.ctx, tx), permit, subject, key, kind, cmd)
			return e
		})
		return
	}
	totals := func() [4]int {
		return [4]int{h.scalar("SELECT count(*) FROM tax.source_record"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.tax_identity"), h.scalar("SELECT count(*) FROM tax.withholding_registration")}
	}
	reject := func(row tax.Source, e error) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Code != "M11_PENDING" || row.ID != "" || row.Revision != "" {
			t.Fatal("缺合法依据未拒绝", row.ID, e)
		}
	}
	start := totals()
	iv := identity.SourceValue
	iv.Person = next()
	for _, residence := range []string{"nonresident", "unknown", ""} {
		v := iv
		i := *v.Identity
		i.Residence = residence
		v.Identity = &i
		reject(save(next(), "identity", tax.SourceCommand{Action: "create", SourceValue: v}))
	}
	rv := reg.SourceValue
	r := *rv.Registration
	r.Region = "BJ"
	rv.Registration = &r
	reject(save(next(), "registration", tax.SourceCommand{Action: "correct", ID: reg.ID, Expected: reg.Revision, SourceValue: rv}))
	if totals() != start {
		t.Fatal("非居民、未知身份或异区登记产生了数据")
	}
	t.Log("异区、非居民和未定居民身份拒绝，四表无新增")
	x := &payrollCase{f: h, t: t}
	for _, first := range []string{"identity", "registration"} {
		start = totals()
		iv.Person = next()
		i := *iv.Identity
		i.Registration = reg.Revision
		iv.Identity = &i
		idkey, regkey := next(), next()
		cmd := tax.SourceCommand{Action: "create", SourceValue: iv}
		rv = reg.SourceValue
		r := *rv.Registration
		r.Number = "SH-327-" + first
		rv.Registration = &r
		rc := tax.SourceCommand{Action: "correct", ID: reg.ID, Expected: reg.Revision, SourceValue: rv}
		var newer, got tax.Source
		var re, ie error
		change := func() { newer, re = save(regkey, "registration", rc) }
		apply := func() { got, ie = save(idkey, "identity", cmd) }
		a, b := apply, change
		if first == "registration" {
			a, b = b, a
		}
		x.contend327("tax.command_receipt", a, b, "tax/source/"+h.instance+"/"+reg.Authority)
		must(t, re)
		if newer.Previous != reg.Revision || newer.ID != reg.ID {
			t.Fatal("更号改动原登记归属")
		}
		want := [4]int{start[0] + 1, start[1] + 1, start[2], start[3] + 1}
		if first == "registration" {
			reject(got, ie)
			if totals() != want {
				t.Fatal("等锁后旧引用仍入账", totals(), want)
			}
			i.Registration = newer.Revision
			apply()
		} else {
			want[0]++
			want[1]++
			want[2]++
			must(t, ie)
			if totals() != want || got.Identity.Registration != reg.Revision {
				t.Fatal("身份先行未采原登记")
			}
			again, e := save(idkey, "identity", cmd)
			must(t, e)
			if again.Revision != got.Revision || totals() != want {
				t.Fatal("原号重放重复登记")
			}
			replacement := *iv.Identity
			replacement.Registration = newer.Revision
			iv.Identity = &replacement
			cmd = tax.SourceCommand{Action: "correct", ID: got.ID, Expected: got.Revision, SourceValue: iv}
			idkey = next()
			apply()
		}
		must(t, ie)
		want[0]++
		want[1]++
		want[2]++
		if totals() != want || got.Identity.Registration != newer.Revision {
			t.Fatal("新引用重核", totals(), want)
		}
		reg = newer
		t.Log("获锁先后及身份重核", first, want)
	}
}

// Force the same missing primary assignment in every revision, or a
// single-sided loss. The secondary assignment is still present. Damage
// only the isolated observation, never change an immutable row.
type filingDamage327 struct {
	pgx.Tx
	from, to, target    string
	hits                int
	afterChain, inChain bool
}

func (p *filingDamage327) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	if strings.HasPrefix(query, "WITH RECURSIVE first_use AS") {
		p.inChain = true
	}
	if p.afterChain && !p.inChain {
		return p.Tx.Query(ctx, query, args...)
	}
	// A retained purpose is read either by the chain or by the
	// standalone check. Omit the same revision in both paths.
	if p.from == "FROM tax.source_purpose_use p WHERE" && strings.Contains(query, "FROM tax.source_purpose_use WHERE") {
		query = strings.Replace(query, "FROM tax.source_purpose_use WHERE", strings.Replace(p.to, "p WHERE p.", "WHERE ", 1), 1)
		p.hits++
	}
	if (p.from == "FROM tax.opening_month WHERE" || p.from == openingUseWhere327) && strings.Contains(query, p.from) {
		p.hits++
		query = strings.Replace(query, p.from, p.to, 1)
	}
	if p.from == "FROM tax.deduction_basis" && strings.Contains(query, p.from+" ") &&
		(p.target == "" || len(args) > 1 && args[1] == p.target) {
		p.hits++
		query = strings.Replace(query, p.from+" b WHERE", p.from+" b WHERE b.deduction_revision<>'"+p.to+"' AND", 1)
		query = strings.Replace(query, p.from+" WHERE", p.from+" WHERE deduction_revision<>'"+p.to+"' AND", 1)
	}
	if (strings.HasPrefix(query, "WITH RECURSIVE first_use AS") || strings.HasPrefix(p.from, "FROM tax.assignment_use WHERE") || strings.HasPrefix(p.from, "FROM tax.deduction_basis WHERE") || strings.HasPrefix(p.from, "FROM tax.source_purpose_use WHERE")) && strings.Contains(query, p.from) {
		p.hits++
		query = strings.Replace(query, p.from, p.to, 1)
	}
	return p.Tx.Query(ctx, query, args...)
}
func checkFilingDamage327(t *testing.T, ctx context.Context, tx pgx.Tx, s *taxdb.RegularStore, ledger string, original, latest, reg tax.Source, subject string, in tax.EvaluateRequest, changedEvidence bool) {
	t.Helper()
	const source = "FROM tax.source_assignment_use a WHERE"
	const edges = "n.ordinal>c.ordinal"
	const parent = "coalesce(c.previous::text,'')"
	const link = "a.assignment_id<>(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision)"
	const step = "n.previous=c.revision WHERE c.forward"
	const key = step + " AND "
	const adopted = "FROM tax.assignment_use WHERE"
	const deduction = "FROM tax.deduction_basis WHERE"
	const purpose = "FROM tax.source_purpose_use WHERE"
	const declarations = deduction + " instance_id=$1 AND revision=$2 ORDER BY deduction_revision"
	var one, two int
	must(t, tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE n=1),count(*) FILTER(WHERE n=2) FROM (
 SELECT a.revision,count(*) n FROM tax.ledger_entry e JOIN tax.promise p ON (p.instance_id,p.id)=(e.instance_id,e.commitment_id)
 JOIN tax.regular_assessment a ON (a.instance_id,a.revision)=(p.instance_id,p.revision)
 JOIN tax.deduction_basis d ON (d.instance_id,d.revision)=(a.instance_id,a.revision)
 WHERE a.ledger_id=$1 GROUP BY a.revision) counted`, ledger).Scan(&one, &two))
	if one != 1 || two != 1 {
		t.Fatal("应有一笔单项及一笔多项扣除采用", one, two)
	}
	var missing string
	must(t, tx.QueryRow(ctx, `SELECT d.deduction_revision::text FROM tax.deduction_basis d
 JOIN tax.regular_assessment a USING(instance_id,revision) JOIN tax.source_record r ON (r.instance_id,r.revision)=(d.instance_id,d.deduction_revision)
 WHERE a.ledger_id=$1 AND lower(r.period)='2025-08-01' LIMIT 1`, ledger).Scan(&missing))
	var policy string
	must(t, tx.QueryRow(ctx, "SELECT policy_revision::text FROM tax.regular_assessment WHERE ledger_id=$1 LIMIT 1", ledger).Scan(&policy))
	facts := func() (n int) {
		must(t, tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM tax.regular_assessment)+(SELECT count(*) FROM tax.command_receipt)").Scan(&n))
		return
	}
	before := facts()
	for _, tc := range []struct{ name, key, value string }{
		{"原评估缺前半年任职", adopted, adopted + " lower(period)<>'2025-01-01'::date AND"},
		{"原扣除缺件", deduction, deduction + " false AND"},
		{"多项原扣除少一项", declarations, declarations + " LIMIT 1"},
		{"原扣除计数和明细同时少八月声明", "FROM tax.deduction_basis", missing},
		{"多项原扣除重件", declarations, deduction + " instance_id=$1 AND revision=$2 AND deduction_revision=(SELECT min(deduction_revision::text)::uuid FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2) UNION ALL SELECT min(deduction_revision::text)::uuid FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2 HAVING count(*)>1"},
		{"更正后核原政策用途缺件", purpose, purpose + " revision<>'" + policy + "' AND"},
		{"原政策用途缺件", purpose, purpose + " revision<>'" + policy + "' AND"},
		{"原登记用途缺件", "FROM tax.source_purpose_use p WHERE", "FROM tax.source_purpose_use p WHERE p.revision<>'" + original.Identity.Registration + "' AND"},
		{"未返回登记直接后继", step, key + "n.kind<>'registration'"},
		{"未返回身份直接后继", step, key + "n.kind<>'identity'"},
		{"缺末版登记", step, key + "n.revision<>'" + reg.Revision + "'"},
		{"回传时双缺末版", "WHERE NOT EXISTS (\n SELECT FROM (SELECT array_agg(id)", "WHERE c.revision NOT IN ('" + reg.Revision + "','" + latest.Revision + "') AND NOT EXISTS (\n SELECT FROM (SELECT array_agg(id)"},
		{"双缺末版", step, key + "n.revision NOT IN ('" + reg.Revision + "','" + latest.Revision + "')"},
		{"原身份缺声明任职", source, source + " (a.revision<>'" + original.Revision + "' OR " + link + ") AND"},
		{"现身份缺声明任职", source, source + " (a.revision<>'" + latest.Revision + "' OR " + link + ") AND"},
		{"全部身份同缺声明任职", source, source + " " + link + " AND"},
		{"各版同缺兼岗", source, source + " a.assignment_id=(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision) AND"},
		{"各版兼岗缺首日", "a.employer_id,a.period,a.purpose_version", "a.employer_id,CASE WHEN a.assignment_id<>(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision) THEN daterange(lower(a.period)+1,upper(a.period)) ELSE a.period END,a.purpose_version"},
		{"登记后继倒序", edges, edges + " AND n.revision<>'" + reg.Revision + "'"},
		{"身份前件失联", parent, "CASE WHEN c.revision='" + latest.Revision + "' THEN '' ELSE " + parent + " END"},
	} {
		late := tc.name == "更正后核原政策用途缺件"
		if late && !changedEvidence {
			continue
		}
		probe := &filingDamage327{Tx: tx, from: tc.key, to: tc.value, afterChain: late}
		damaged := dbtx.With(ctx, probe)
		view, e := s.LedgerAt(damaged, ledger, 3)
		check := func(err error) bool {
			var fault *f.Fault
			return errors.As(err, &fault) && fault.Code == "M11_PENDING"
		}
		if probe.hits < 1 || !check(e) || !reflect.DeepEqual(view, tax.LedgerView{}) {
			t.Fatal(tc.name, "历史", probe.hits, e)
		}
		hits := probe.hits
		probe.inChain = false
		got, e := s.Assess(damaged, subject, "test", f.NewID(), in)
		if probe.hits <= hits || facts() != before || !check(e) || got != (tax.AssessmentRef{}) {
			t.Fatal(tc.name, "续算", probe.hits, e)
		}
		t.Log(tc.name, "历史与续算均待核")
	}
}
func (tr *filingTrace327) checkHeads(t *testing.T, ctx context.Context, tx pgx.Tx, rounds *atomic.Int64, changed int) {
	t.Helper()
	if len(tr.heads) != 2 {
		t.Fatal("两笔所得原采用复核查询数", len(tr.heads))
	}
	for _, q := range tr.heads[:2] {
		for pass := 0; pass < 2; pass++ {
			calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
			rounds.Store(0)
			var n int
			var reg, policy, identity bool
			must(t, tx.QueryRow(ctx, q.SQL, q.Args...).Scan(&n, &reg, &policy, &identity))
			if n != 3 || policy || reg != (changed == 2) || reg != identity || tr.trace326.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || pass == 1 && rounds.Load() != 1 {
				t.Fatal("原采用三件后继", n, reg, policy, identity, rounds.Load())
			}
		}
		rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		observed := taxPlan327(t, rows)

		prepared := taxPrepared327(t, ctx, tx, q)
		if !reflect.DeepEqual(observed.total, prepared.total) {
			t.Log("原预备与独立计划读量不同", prepared.total, observed.total)
		}
		for _, plan := range []taxRead327{observed, prepared} {
			seen := plan.total
			t.Log("原采用三件查找及直接后继", changed, seen)
			plan.check(t, ctx, tx, "source_record", map[string]int{"adopted": 3, "n": changed})
		}
	}
}

func (x *payrollCase) bankAccount327(action string) {
	x.t.Helper()
	path := "/api/v1/persons/" + x.sample.person
	read := func() planBody { return x.b.call("GET", path, nil, "", 200) }
	previous := read()
	fields := planBody{"bankName": "合成银行甲", "accountHolder": "合成甲", "accountNumber": "000a327", "currency": "CNY", "bankPrimary": "yes"}
	item := planBody{"fields": fields}
	itemsIn := []planBody{item}
	var prior planBody
	if action == "replace" || action == "correct" {
		prior = previous["bankAccounts"].([]any)[0].(planBody)
		fields["bankName"], fields["accountNumber"] = "合成银行乙", "000b327"
		if action == "replace" {
			fields["bankName"], fields["accountNumber"] = "合成银行丙", "000c327"
			itemsIn = []planBody{{"itemId": prior["itemId"], "expectedRevision": prior["revision"], "remove": true}, item}
		} else {
			item["itemId"], item["expectedRevision"] = prior["itemId"], prior["revision"]
		}
	}
	body := planBody{"submissionId": f.NewID(), "expectedSourceVersion": previous["sourceVersion"], "bankAccounts": itemsIn}
	x.b.call("POST", path+"/corrections", body, "", 200)
	x.b.call("POST", path+"/corrections", body, "", 200)
	after := read()
	items, ok := after["bankAccounts"].([]any)
	if !ok || len(items) != 1 || after["sourceVersion"] == previous["sourceVersion"] {
		x.t.Fatal("银行资料原号维护未生效")
	}
	got := items[0].(planBody)
	shown := got["fields"].(planBody)
	if action == "replace" && (prior["itemId"] == got["itemId"] || prior["revision"] == got["revision"]) {
		x.t.Fatal("换户沿用了旧户身份")
	}
	if action == "correct" && (got["itemId"] != item["itemId"] || got["revision"] == item["expectedRevision"]) || shown["bankName"] != fields["bankName"] || shown["accountNumber"] != "********" || shown["bankPrimary"] != "yes" {
		x.t.Fatal("银行资料更正、原件或遮罩有误")
	}
	x.t.Log("M01 合成个人主要账户维护，原号重送及遮罩读取", action)
}

// Observe the real application transaction at the instant it reads the
// opening. Never change planner settings to make the measured plan pass.
type openingPlanTx327 struct {
	pgx.Tx
	t    *testing.T
	seen map[string]float64
}

func (p *openingPlanTx327) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if strings.HasPrefix(q, "WITH candidates AS MATERIALIZED") && strings.Contains(q, "FROM tax.opening o") {
		if p.seen != nil {
			p.t.Fatal("期初汇总执行多次")
		}
		rows, e := p.Tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q, args...)
		must(p.t, e)
		p.seen = map[string]float64{}
		planAccess326(p.t, rows, "opening", p.seen)
	}
	return p.Tx.Query(ctx, q, args...)
}

func checkOpeningRange327(h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, origin tax.Source, versions int) {
	t := h.t
	t.Helper()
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
	// Delete an unused opening, then establish a new original on
	// the same ledger. The deletion is a successor without monthly rows.
	if versions == 2 {
		deleted, e := s.Maintain(ctx, permit, subject, f.NewID(), "opening", tax.SourceCommand{Action: "delete", ID: origin.ID, Expected: origin.Revision})
		must(t, e)
		if deleted.Previous != origin.Revision {
			t.Fatal("期初删除未指向原版")
		}
		empty, e := s.LedgerAt(ctx, origin.Ledger, 0)
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(empty, tax.LedgerView{}) {
			t.Fatal("删除后回落到旧版", e)
		}
		v := origin.SourceValue
		m := *v.Opening
		m.Origin = "REOPEN-327"
		v.Opening = &m
		fresh, e := s.Maintain(ctx, permit, subject, f.NewID(), "opening", tax.SourceCommand{Action: "create", SourceValue: v})
		must(t, e)
		if fresh.ID == origin.ID || fresh.Ledger != origin.Ledger {
			t.Fatal("重新登记应留原账并另起新号")
		}
		origin = fresh
	}
	// Vary the original month set in the isolated read only. In the second
	// case the replacement month preserves the exact count and all totals.
	setting := func() bool {
		var value bool
		must(t, tx.QueryRow(ctx, "SELECT current_setting('enable_seqscan')::boolean").Scan(&value))
		return value
	}
	initial := setting()
	const opening = "FROM tax.opening_month WHERE"
	for _, omit := range []bool{false, true} {
		condition := ""
		if omit {
			condition = " WHERE month<>'2025-06-01'"
		}
		source := `FROM (SELECT * FROM tax.opening_month` + condition + `
          UNION ALL SELECT instance_id,revision,'2025-07-01'::date,source_line,employed,income,exempt,expenses,special,additional,other_amount,relief,withheld
          FROM tax.opening_month WHERE month='2025-06-01') damaged WHERE`
		probe := &filingDamage327{Tx: tx, from: opening, to: source}
		got, e := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, 0)
		var fault *f.Fault
		if setting() != initial || probe.hits != 1 || !errors.As(e, &fault) || fault.Code != "M11_PENDING" || !reflect.DeepEqual(got, tax.LedgerView{}) {
			t.Fatal("期初跨界", versions, omit, probe.hits, e)
		}
		t.Log("期初多七月，六月是否缺失，拒读", versions, omit)
	}
	for _, others := range []int{0, 12} {
		for range others {
			v := origin.SourceValue
			v.Person = f.NewID()
			_, e = s.Maintain(ctx, permit, subject, f.NewID(), "opening", tax.SourceCommand{Action: "create", SourceValue: v})
			must(t, e)
		}
		if versions == 3 && others == 12 {
			h.exec("ANALYZE tax.opening,tax.opening_month")
		}
		tr.openings = nil
		probe := &openingPlanTx327{Tx: tx, t: t}
		before, e := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, 0)
		must(t, e)
		if len(tr.openings) != 1 || before.Opening != origin.Revision || before.Withheld != 26100 {
			t.Fatal("期初版次或调用数", versions, others, len(tr.openings))
		}
		if setting() != initial {
			t.Fatal("期初查询影响后续计划")
		}
		q := tr.openings[0]
		// Separately replay the exact warm statement to count wire exchanges.
		calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
		rounds.Store(0)
		rows, e := tx.Query(ctx, q.SQL, q.Args...)
		must(t, e)
		count := 0
		for rows.Next() {
			count++
		}
		must(t, rows.Err())
		calls, sql = tr.trace326.calls.Load()-calls, tr.sql.Load()-sql
		if count != 1 || calls != 1 || sql != 1 || rounds.Load() != 1 {
			t.Fatal("期初版数、条数、调用、SQL、往返", versions, count, calls, sql, rounds.Load())
		}
		seen := probe.seen
		t.Log("期初版数、其他人、行数，调用、SQL、往返各一", versions, others, seen)
		if seen["opening"] != float64(versions) || seen["source_record"] > float64(2*versions) || seen["source_record"] < float64(versions) || seen["opening_month"] != 6 {
			t.Error("期初取证超限", versions, others, seen)
		}
	}
}

type filingPosts327 func(context.Context, string, f.Period) ([]st.StatutoryPeriod, error)

func (p filingPosts327) StatutoryPeriods(ctx context.Context, person string, w f.Period) ([]st.StatutoryPeriod, error) {
	return p(ctx, person, w)
}

// The employment resolver and M04 census are controlled ports. The
// registration, updated identity, original wage uses and ledger are real
// M11 records in the same transaction. July pay was on the 25th.
func checkPostExit327(t *testing.T, ctx context.Context, tx pgx.Tx, base *taxdb.RegularStore, permit taxdb.SourceAccess, subject string, identity tax.Source, iv tax.SourceValue, ledger string, input tax.EvaluateRequest, tail bool) {
	t.Helper()
	s := *base
	trim := func(v []tax.SourceSlice) []tax.SourceSlice {
		var out []tax.SourceSlice
		for _, span := range v {
			if span.Assignment != identity.Identity.Assignment {
				if !tail || span.From >= "2025-07-26" {
					continue
				}
				span.Until = min(span.Until, "2025-07-26")
			}
			out = append(out, span)
		}
		return out
	}
	revised := func(ctx context.Context, kind string, cmd tax.SourceCommand, prev *tax.Source) (tax.SourceAuthority, error) {
		a, e := permit(ctx, kind, cmd, prev)
		a.Assignments = trim(a.Assignments)
		return a, e
	}
	_, e := s.Maintain(ctx, revised, subject, f.NewID(), "identity", tax.SourceCommand{Action: "correct", Expected: identity.Revision, ID: identity.ID, SourceValue: iv})
	must(t, e)
	s.Employment = func(ctx context.Context, person, authority string, window f.Period) ([]tax.SourceSlice, error) {
		a, e := base.Employment(ctx, person, authority, window)
		return trim(a), e
	}
	// Reissue only the proposed wages. Historical wages remain intact.
	s.Plan = func(ctx context.Context, id, rev string) (tax.Plan, error) {
		p, e := base.Plan(ctx, id, rev)
		p.Assignments = []string{p.Assignment}
		return p, e
	}
	s.WageUse = func(ctx context.Context, plan tax.Plan, result string, spans []tax.SourceSlice) ([]tax.SourceSlice, error) {
		a, e := base.WageUse(ctx, plan, result, spans)
		if result == "" {
			a = trim(a)
		}
		return a, e
	}
	for _, state := range []string{"退出", "仍在", "取件失败", "空返回", "原身份缺件"} {
		calls := 0
		s.Posts = filingPosts327(func(ctx context.Context, person string, window f.Period) ([]st.StatutoryPeriod, error) {
			calls++
			if person != identity.Person || window.From != "2025-01-01" || window.Until != "2025-08-01" && window.Until != "2025-09-01" {
				t.Fatal("核岗窗口", window)
			}
			if state == "取件失败" {
				return nil, errors.New("任职查证故障")
			}
			if state == "空返回" {
				return nil, nil
			}
			a, e := base.Employment(ctx, person, identity.Authority, window)
			if state != "仍在" {
				a = trim(a)
			}
			var out []st.StatutoryPeriod
			for _, span := range a {
				out = append(out, st.StatutoryPeriod{Period: span.Period, Person: person, Employer: span.Employer, Employment: f.NewID(), Assignment: span.Assignment, Source: span.Source})
			}
			return out, e
		})
		read := ctx
		if state == "原身份缺件" {
			const from = "FROM tax.source_assignment_use a WHERE"
			read = dbtx.With(ctx, &filingDamage327{Tx: tx, from: from, to: from + " (a.revision<>'" + identity.Revision + "' OR a.assignment_id=(SELECT fixture.assignment_id FROM tax.tax_identity fixture WHERE fixture.instance_id=a.instance_id AND fixture.revision=a.revision)) AND"})
		}
		july, e := s.LedgerAt(read, ledger, 2)
		if state == "退出" {
			if e != nil || july.Status != "invalid" || july.Withheld != 66450 || len(july.Entries) != 1 || calls != 1 {
				t.Fatal("七月真实退出", tail, e, july.Status, calls)
			}
		} else if e == nil || tax.IsAdoptionChanged(e) || !reflect.DeepEqual(july, tax.LedgerView{}) || state != "原身份缺件" && calls != 1 {
			t.Fatal("七月缺件交付原账或漏核", tail, state, e, calls)
		}
		calls = 0
		got, e := s.Assess(read, subject, "test", f.NewID(), input)
		if e == nil || tax.IsAdoptionChanged(e) != (state == "退出") || got != (tax.AssessmentRef{}) || calls > 2 || state != "原身份缺件" && calls == 0 {
			t.Fatal("续算退出与缺件判断", tail, state, e, calls)
		}
		t.Log("兼岗退出，是否只缺月末、查证状态、续算补核次数", tail, state, calls, e)
	}
}

func (tr *filingTrace327) checkOriginals(t *testing.T, ctx context.Context, tx pgx.Tx, rounds *atomic.Int64) {
	t.Helper()
	if len(tr.originals) != 1 {
		t.Fatal("原评估读取次数", len(tr.originals))
	}
	checkAnchorPlan327(t, ctx, tx, rounds, tr, tr.originals[0], 2, 3, true)
}
func checkPendingRead327(h *fixture, s *taxdb.RegularStore, result string, deductions int) {
	t := h.t
	t.Helper()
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
	must(t, s.CheckAdoption(ctx, result))
	if len(tr.pending) != 1 || len(tr.originals) != 1 || len(tr.adoption) != deductions {
		t.Fatal("未确认原件及累计读取次数", len(tr.pending), len(tr.originals))
	}
	checkAnchorPlan327(t, ctx, tx, rounds, tr, tr.pending[0], 1, deductions, false)
}

func checkAnchorPlan327(t *testing.T, ctx context.Context, tx pgx.Tx, rounds *atomic.Int64, tr *filingTrace327, q pgx.TraceQueryStartData, entries, deductions int, confirmed bool) {
	t.Helper()
	calls, sql := tr.trace326.calls.Load(), tr.sql.Load()
	rounds.Store(0)
	rows, e := tx.Query(ctx, q.SQL, q.Args...)
	must(t, e)
	count := 0
	for rows.Next() {
		count++
	}
	must(t, rows.Err())
	if count != entries || tr.trace326.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || rounds.Load() != 1 {
		t.Fatal("原评估调用异常", count, rounds.Load())
	}
	rows, e = tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	observed := taxPlan327(t, rows)
	prepared := taxPrepared327(t, ctx, tx, q)
	for _, plan := range []taxRead327{observed, prepared} {
		seen := plan.total
		t.Log("原评估读取，已确认、所得笔数、扣除项数、含过滤行数，驱动、SQL、暖往返各一", confirmed, entries, deductions, seen)
		if confirmed && seen["ledger_entry"] != float64(entries) || seen["promise"] != float64(entries) || seen["regular_assessment"] != float64(entries) || seen["assessment"] != float64(entries) || seen["deduction_basis"] != 0 {
			t.Error("原评估取证扩读", seen)
		}
	}
	parts := tr.adoption
	if confirmed && len(parts) != entries || !confirmed && len(parts) != deductions {
		t.Fatal("原扣除调用", len(parts), entries)
	}
	total := 0
	for i, detail := range parts {
		calls, sql = tr.trace326.calls.Load(), tr.sql.Load()
		rounds.Store(0)
		rows, e := tx.Query(ctx, detail.SQL, detail.Args...)
		must(t, e)
		count = 0
		for rows.Next() {
			count++
		}
		must(t, rows.Err())
		if count != i+1 || tr.trace326.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || rounds.Load() != 1 {
			t.Fatal("原扣除件查询扩读", i, count, rounds.Load())
		}
		rows, e = tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+detail.SQL, detail.Args...)
		must(t, e)
		observed := taxPlan327(t, rows)

		prepared := taxPrepared327(t, ctx, tx, detail)
		if !reflect.DeepEqual(observed.total, prepared.total) {
			t.Log("原预备与独立计划读量不同", prepared.total, observed.total)
		}
		for _, plan := range []taxRead327{observed, prepared} {
			seen := plan.total
			t.Log("原声明及实扣，驱动、SQL、暖往返各一", count, seen)
			for table, amount := range map[string]int{"deduction_basis": count, "source_record": count, "deduction": count, "deduction_use": 0} {
				plan.check(t, ctx, tx, table, map[string]int{"": amount})
			}
		}
		if confirmed || i == len(parts)-1 {
			total += count
		}
	}
	if total != deductions {
		t.Fatal("原声明采用数", total, deductions)
	}
}

// Remove only the selected adoption from the query result, leaving
// the real guard, evidence, later assessments and other people in place.
func checkAssessmentRead327(h *fixture, ctx context.Context, op *taxdb.Operator, assignment, other, month, key string, in tax.EvaluateRequest, ref tax.AssessmentRef, scope, stage string) {
	t := h.t
	t.Helper()
	tx, e := dbtx.Require(ctx)
	must(t, e)
	var retained, hidden int
	must(t, tx.QueryRow(ctx, "SELECT count(*) FILTER(WHERE assignment_id<>$3),count(*) FILTER(WHERE assignment_id=$3) FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2", op.Instance, ref.ID, other).Scan(&retained, &hidden))
	if retained == 0 || hidden == 0 || !f.ValidID(other) || !f.ValidID(ref.ID) {
		t.Fatal("须保留主岗并只遮住兼岗", retained, hidden)
	}
	query := tax.Browse{Purpose: "assessment", BusinessAt: month + "-01", Assignment: assignment, Account: scope, Page: 1}
	const use = "FROM tax.assignment_use WHERE"
	read, write := "M11_PENDING", "M11_PENDING"
	if stage != "获权" {
		write = "M11_ACCESS"
	}
	if stage == "撤查阅" {
		read = "M11_ACCESS"
	}
	for _, all := range []bool{false, true} {
		keep := "revision<>'" + ref.ID + "'"
		if !all {
			keep += " OR assignment_id<>'" + other + "'"
		}
		probe := &filingDamage327{Tx: tx, from: use, to: use + " (" + keep + ") AND"}
		capture := &permissionTrace327{filingDamage327: probe}
		damaged := dbtx.With(ctx, capture)
		want := func(name string, readErr error, code string, empty bool) {
			t.Helper()
			var fault *f.Fault
			if !errors.As(readErr, &fault) || fault.Code != code || !empty || probe.hits == 0 {
				t.Fatal("任职缺件", name, stage, all, probe.hits, readErr, empty)
			}
			probe.hits = 0
		}
		r, e := op.Receipt(damaged, key)
		want("原号", e, "M11_RECEIPT", reflect.DeepEqual(r, tax.Receipt{}))
		v, e := op.EvaluateMonth(damaged, assignment, month, key, in)
		want("重送", e, write, v == (tax.AssessmentRef{}))
		v, _, e = op.AssignmentAssessment(damaged, assignment, month, ref.ID)
		want("按版查阅", e, read, v == (tax.AssessmentRef{}))
		if !all && stage != "撤办理" {
			if len(capture.samples) != 3 {
				t.Fatal("原号、原操作和按版各一次权限取件", len(capture.samples))
			}
			capture.check(h, stage)
		}
		page, e := op.Choices(damaged, query)
		if stage == "撤查阅" {
			must(t, e)
			// Choices can exclude this person from the original grant set
			// before reading assignment details. The three exact reads above
			// must still exercise their own missing-source checks.
			if len(page.Items) != 0 || page.HasMore || probe.hits != 0 {
				t.Fatal("撤本人查阅权后仍返回候选或读取原任职", len(page.Items), probe.hits)
			}
		} else {
			want("候选", e, "M11_PENDING", reflect.DeepEqual(page, tax.Page[tax.Choice]{}))
		}
		t.Log("任职缺件原号、重送、按版及候选", stage, all, retained, hidden, read, write)
	}
	if stage == "获权" {
		v, ok, e := op.AssignmentAssessment(ctx, assignment, month, ref.ID)
		must(t, e)
		if !ok || v != ref {
			t.Fatal("恢复后未查回原评估")
		}
		page, e := op.Choices(ctx, query)
		must(t, e)
		if len(page.Items) != 1 || page.Items[0].Revision != ref.ID {
			t.Fatal("原件恢复后未返回完整候选")
		}
	}
}

type permissionTrace327 struct {
	*filingDamage327
	samples []pgx.TraceQueryStartData
}

func (p *permissionTrace327) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "l.person_id::text,q.authority_use_count,") {
		p.samples = append(p.samples, pgx.TraceQueryStartData{SQL: sql, Args: append([]any(nil), args...)})
	}
	return p.Tx.QueryRow(ctx, sql, args...)
}
func (p *permissionTrace327) check(h *fixture, stage string) {
	t := h.t
	t.Helper()
	q := p.samples[0]
	for _, row := range p.samples[1:] {
		if q.SQL != row.SQL || !reflect.DeepEqual(q.Args, row.Args) {
			t.Fatal("查回、重送、按版的权限对象不一致")
		}
	}
	cfg := h.runtime.Pool.Config().ConnConfig.Copy()
	rounds := new(atomic.Int64)
	countExchanges327(cfg, rounds)
	tr := &trace326{}
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	var total int
	must(t, conn.QueryRow(h.ctx, "SELECT count(*) FROM tax.regular_assessment WHERE instance_id=$1", q.Args[0]).Scan(&total))
	if stage == "获权" && total != 1 || stage == "撤查阅" && total < 3 {
		t.Fatal("原评估范围不足", stage, total)
	}
	for pass := 0; pass < 2; pass++ {
		calls, sql := tr.calls.Load(), tr.sql.Load()
		rounds.Store(0)
		var scope, person string
		var count int
		var month f.Period
		must(t, conn.QueryRow(h.ctx, q.SQL, q.Args...).Scan(&scope, &person, &count, &month.From, &month.Until))
		if !f.ValidID(scope) || !f.ValidID(person) || count < 2 || !month.Valid() || tr.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || pass == 1 && rounds.Load() != 1 {
			t.Fatal("权限取件对象、调用或往返异常", count, rounds.Load())
		}
	}
	rows, e := conn.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	seen := map[string]float64{}
	planAccess326(t, rows, "regular_assessment", seen)
	t.Log("原评估按权读取，全表份数、含过滤行数，驱动、SQL、暖往返各一", total, seen)
	if seen["assessment"] != 1 || seen["regular_assessment"] != 1 || seen["ledger"] != 1 {
		t.Error("权限核对扩读", seen)
	}
}
