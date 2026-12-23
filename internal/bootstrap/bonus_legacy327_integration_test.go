//go:build integration

package bootstrap_test

import (
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"maps"
	"time"
)

func (d *bonusOffices327) rejectBroken327(path, action, key string, body planBody, want int64) {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	var sid string
	var seen, idle time.Time
	must(t, h.admin.QueryRow(h.ctx, "SELECT session_id::text,last_seen_at,idle_expires_at FROM access.session WHERE principal_id=$1 ORDER BY last_seen_at DESC LIMIT 1", x.b.subject).Scan(&sid, &seen, &idle))
	const writes = "SELECT (SELECT count(*) FROM payroll.settlement_receipt)+(SELECT count(*) FROM payroll.settlement_candidate)+(SELECT count(*) FROM payroll.sealed_result)"
	before := h.scalar(writes)
	denied := func(method, url string, b planBody, k string) {
		t.Helper()
		for i := range d.trace.legacyCalls {
			d.trace.legacyCalls[i].Store(0)
		}
		status, out, e := x.b.response(method, url, b, k)
		must(t, e)
		if status != 404 || out["id"] != nil || out["requestId"] != nil || out["original"] != nil || out["grossCents"] != nil || out["result"] != nil {
			t.Fatal("残缺回执", action, method, status, out["code"])
		}
		if a, b, c := d.trace.legacyCalls[0].Load(), d.trace.legacyCalls[1].Load(), d.trace.legacyCalls[2].Load(); a != want || b != 0 || c != 0 {
			t.Fatal("原件判别次数", method, action, a, b, c, "预期", want)
		}
	}
	denied("GET", payrollAPI+"/command-receipts/"+key, nil, "")
	denied("POST", path+action, body, key)
	other := maps.Clone(body)
	if action == "prepare" {
		other["bonusOnly"] = false
	} else {
		other["candidateId"] = f.NewID()
	}
	denied("POST", path+action, other, key)
	if h.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND last_seen_at=$2 AND idle_expires_at=$3", sid, seen, idle) != 1 || h.scalar(writes) != before {
		t.Fatal("失败延长登录或写入新事实")
	}
	t.Log("残缺", action, "查回、同载和异载均404，活动及原件数不变，M10 旧件判别各", want)
}

func (x *payrollCase) legacyPair327(tx pgx.Tx, person, month, tax, fee string, wantTax, wantFee bool) {
	h, t := x.f, x.t
	t.Helper()
	s := h.runtime.Payroll.(*paydb.Store)
	ctx := dbtx.With(h.ctx, tx)
	a, e := s.BonusTax.LegacySeparate(ctx, person, month, tax)
	must(t, e)
	b, e := s.BonusContributions.LegacySeparate(ctx, person, month, fee)
	must(t, e)
	if (a != nil) != wantTax || (b != nil) != wantFee || a != nil && a.Revision != tax || b != nil && b.Revision != fee {
		t.Fatal("旧件两域识别", a != nil, b != nil, "预期", wantTax, wantFee)
	}
}

func (x *payrollCase) rejectRegularAsBonus327(month, tax, fee string) {
	t, h := x.t, x.f
	t.Helper()
	for table, id := range map[string]string{"tax": tax, "contribution": fee} {
		if h.scalar("SELECT count(*) FROM "+table+".regular_assessment WHERE revision=$1", id) != 1 {
			t.Fatal("缺少实办常规核定", table)
		}
	}
	tx, e := h.runtime.Pool.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	x.legacyPair327(tx, x.sample.person, month, tax, fee, false, false)
	t.Log("常规核定均不能用作旧单发依据", month)
}

// Probe the precise M10 statement taken from the hidden retry and use
// the real M11/M12 readers. Faults below are never committed. Successful
// upgrades from actual old data are checked separately on the old binary.
func (d *bonusOffices327) measureLegacy327(count int, candidate string) {
	x := d.x
	h, t := x.f, x.t
	ctx := h.ctx
	q := d.trace.legacy[0].Load()
	if q == nil || len(q.Args) != 6 || q.Args[1] != candidate || q.Args[3] != x.sample.person {
		t.Fatal("未命中原重备件")
	}
	tax, fee := q.Args[4].(string), q.Args[5].(string)
	if !f.ValidID(tax) || !f.ValidID(fee) {
		t.Fatal("无原修订")
	}
	var original string
	must(t, h.admin.QueryRow(ctx, "SELECT o.candidate_id::text FROM payroll.candidate_original o JOIN payroll.bonus_statement s USING(instance_id,candidate_id) WHERE o.tax_revision=$1 AND o.contribution_revision=$2", tax, fee).Scan(&original))
	if original == candidate || h.scalar("SELECT count(*) FROM payroll.settlement_candidate WHERE person_id<>$1 AND period_id=$2", q.Args[3], q.Args[2]) == 0 {
		t.Fatal("未覆盖同证重用或其他人")
	}
	cfg := h.admin.Config().ConnConfig
	rounds := departmentProbe327(cfg, nil)
	tr := &bonusTrace327{}
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(ctx, cfg)
	must(t, e)
	defer conn.Close(ctx)
	tx, e := conn.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	run := func(sql string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, sql, args...); must(t, e) }
	remove := func(table, trigger, filter, id string) {
		t.Helper()
		run("ALTER TABLE " + table + " DISABLE TRIGGER " + trigger)
		r, e := tx.Exec(ctx, "DELETE FROM "+table+" WHERE "+filter, id)
		must(t, e)
		if r.RowsAffected() != 1 {
			t.Fatal("缺少应测原件", table)
		}
		run("ALTER TABLE " + table + " ENABLE TRIGGER " + trigger)
	}
	pair := func(a, b bool) { t.Helper(); x.legacyPair327(tx, x.sample.person, "2027-09", tax, fee, a, b) }
	pair(false, false)
	run("SAVEPOINT fee_only")
	remove("tax.bonus_source", "immutable_fact", "revision=$1", tax)
	pair(true, false)
	run("ROLLBACK TO SAVEPOINT fee_only")
	remove("contribution.bonus_source", "immutable_fact", "revision=$1", fee)
	pair(false, true)
	remove("tax.bonus_source", "immutable_fact", "revision=$1", tax)
	pair(true, true)
	x.legacyPair327(tx, f.NewID(), "2027-09", tax, fee, false, false)
	x.legacyPair327(tx, x.sample.person, "2027-08", tax, fee, false, false)
	x.legacyPair327(tx, x.sample.person, "2027-09", "", "", false, false)
	x.legacyPair327(tx, x.sample.person, "2027-09", f.NewID(), f.NewID(), false, false)
	check := func(want bool) {
		t.Helper()
		var found bool
		must(t, tx.QueryRow(ctx, q.SQL, q.Args...).Scan(&found))
		if found != want {
			t.Fatal("同证原受理判别", found)
		}
	}
	check(true)
	plan := func(item *pgx.TraceQueryStartData, limits map[string]int, required string) {
		t.Helper()
		rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+item.SQL, item.Args...)
		must(t, e)
		access := map[string]float64{}
		measurePlan326(t, rows, required, nil, access)
		if access[required] == 0 {
			t.Fatal("未命中", required)
		}
		for tab, n := range access {
			if n > float64(limits[tab]) {
				t.Fatalf("旧件判别超量 %s %.0f 上限 %d", tab, n, limits[tab])
			}
		}
		t.Log("旧件判别", count, access)
	}
	n := h.scalar("SELECT count(*) FROM payroll.settlement_candidate WHERE period_id=$1 AND person_id=$2", q.Args[2], q.Args[3])
	limit := map[string]int{"bonus_review_scope": 2, "sealed_result": 1, "bonus_statement": 1, "settlement_candidate": n, "candidate_original": n - 1}
	plan(q, limit, "bonus_statement")
	// With only the other person's statement left, the existence test must
	// reach both domain ports. Measure every exchange on this connection.
	run("ALTER TABLE payroll.bonus_statement_segment DISABLE TRIGGER immutable_fact")
	run("DELETE FROM payroll.bonus_statement_segment WHERE pair_id=(SELECT pair_id FROM payroll.bonus_statement WHERE candidate_id=$1)", original)
	run("ALTER TABLE payroll.bonus_statement_segment ENABLE TRIGGER immutable_fact")
	remove("payroll.bonus_statement", "immutable_fact", "candidate_id=$1", original)
	run("SET LOCAL ROLE chnhcm_app")
	for pass := 0; pass < 2; pass++ {
		rounds.Store(0)
		calls, sql := tr.calls.Load(), tr.sql.Load()
		for k := range tr.legacyCalls {
			tr.legacyCalls[k].Store(0)
		}
		check(false)
		pair(true, true)
		calls, sql = tr.calls.Load()-calls, tr.sql.Load()-sql
		t.Log("旧件", count, "预热轮次、驱动、语句、往返", pass, calls, sql, rounds.Load())
		if calls != 3 || sql != 3 || rounds.Load() != 3 {
			t.Fatal("原件查询放大")
		}
		for k := range tr.legacyCalls {
			if tr.legacyCalls[k].Load() != 1 {
				t.Fatal("未走预期原件查询", k)
			}
		}
	}
	limit["bonus_statement"] = 0 // Other employees' acceptances cannot participate.
	plan(q, limit, "candidate_original")
	for i, tab := range []string{"assessment", "obligation"} {
		item := tr.legacy[i+1].Load()
		domain, id := "tax", tax
		if i == 1 {
			domain, id = "contribution", fee
		}
		var uses int
		must(t, tx.QueryRow(ctx, "SELECT authority_use_count FROM "+domain+"."+tab+" WHERE revision=$1", id).Scan(&uses))
		u := tab + "_authority_use"
		plan(item, map[string]int{tab: 1, "bonus_source": 1, "regular_assessment": 1, u: uses}, u)
	}
	run("RESET ROLE")
	remove("tax.assessment_authority_use", "immutable_authority_use", "revision=$1 AND position=use_count", tax)
	pair(false, true)
	remove("contribution.obligation_authority_use", "immutable_authority_use", "revision=$1 AND position=use_count", fee)
	pair(false, false)
	t.Log("专用单边、跨人员、跨月、缺号、原件丢失和两域用途少末段均按确切修订拒绝")
}

// Hide only the last pair of the actual current revision. A distinct prior
// adoption must remain intact after cancellation.
func (d *bonusOffices327) missingUse327(path string, in planBody, key string) {
	d.missingSegment327(path, in, key, false)
}
func (d *bonusOffices327) missingSegment327(path string, in planBody, key string, prior bool) {
	order := "DESC"
	if prior {
		order = "ASC"
	}
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	for _, domain := range []string{"tax", "contribution"} {
		func() {
			t.Helper()
			base := "assessment"
			if domain == "contribution" {
				base = "obligation"
			}
			original := base + "_authority_use"
			table := domain + "." + original
			saved := domain + ".held_uses327"
			var head string
			var count int
			must(t, h.admin.QueryRow(h.ctx, "SELECT revision::text,authority_use_count FROM "+domain+"."+base+" WHERE person_id=$1 AND month='2027-09-01' ORDER BY ordinal "+order+" LIMIT 1", x.sample.person).Scan(&head, &count))
			beforeUses := h.scalar("SELECT count(*) FROM " + table)
			if !f.ValidID(head) || count != 2 || h.scalar("SELECT count(*) FROM "+table+" WHERE revision=$1", head) != 2 {
				t.Fatal("原件未实办两段用途", domain, count, beforeUses)
			}
			h.exec("ALTER TABLE " + table + " RENAME TO held_uses327; CREATE VIEW " + table + " AS SELECT * FROM " + saved + " WHERE revision<>'" + head + "'::uuid OR position<use_count; GRANT SELECT ON " + table + " TO chnhcm_app")
			defer h.exec("DROP VIEW " + table + "; ALTER TABLE " + saved + " RENAME TO " + original)
			if h.scalar("SELECT count(*) FROM "+table+" WHERE position=1 AND revision=$1", head) != 1 || h.scalar("SELECT count(*) FROM "+table) != beforeUses-1 {
				t.Fatal("末段未遮缺")
			}
			const rows = `SELECT (SELECT count(*) FROM compensation.bonus_grant_revision)+(SELECT count(*) FROM compensation.bonus_receipt)
 +(SELECT count(*) FROM payroll.bonus_statement)+(SELECT count(*) FROM payroll.settlement_candidate)
 +(SELECT count(*) FROM payroll.settlement_receipt)+(SELECT count(*) FROM tax.bonus_source)+(SELECT count(*) FROM contribution.bonus_source)`
			before, seen := h.scalar(rows), sessionTimes326(x.b)
			status, out, e := x.b.response("POST", path, in, key)
			must(t, e)
			delta := h.scalar(rows) - before
			t.Log("原两段缺末段", order, domain, path, status, out["code"], "新增", delta)
			if status != 409 || out["code"] != "M10_CONFLICT" || delta != 0 || sessionTimes326(x.b) != seen || out["id"] != nil || out["revisionId"] != nil || out["digest"] != nil {
				t.Fatal("原采用残缺时更正、准备或计活")
			}
		}()
	}
}

// Leave B as the latest accepted decision, with a distinct A on the paid
// result. First reuse B. Then cancel again, revoke B and issue a successor.
func (d *bonusOffices327) cancelledHead327(path string, in, query, candidate planBody, paid pay.BonusStatementResult) planBody {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	cancel := func(v planBody) {
		t.Helper()
		x.b.call("POST", path+"cancel", planBody{"periodId": in["periodId"], "candidateId": v["id"]}, f.NewID(), 200)
		if h.scalar("SELECT count(*) FROM payroll.bonus_statement") != 2 || h.scalar("SELECT count(*) FROM payroll.sealed_result") != 1 {
			t.Fatal("原采用和已受理的后继未分别保留")
		}
	}
	cancel(candidate)
	same := f.NewID()
	d.missingLatest327(path, query, in, same)
	d.brokenPrior327(path, query, in, same)
	d.wrongVersion327(path, query, in, same)
	d.trace.headCalls[1].Store(0)
	if check := d.statement(path+"bonus-statement", query, paid.Facts.GrossCents); check.Digest != paid.Digest {
		t.Fatal("前件完整未复用")
	}
	d.measureHead327(3, 1)
	d.missingSegment327(path+"bonus-statement", query, f.NewID(), true)
	d.missingSegment327(path+"prepare", in, same, true)
	d.missingUse327(path+"bonus-statement", query, f.NewID())
	if d.statement(path+"bonus-statement", query, paid.Facts.GrossCents).Digest != paid.Digest {
		t.Fatal("取消后同证清单改变")
	}
	d.missingUse327(path+"prepare", in, same)
	reused := x.b.call("POST", path+"prepare", in, same, 200)
	if reused["id"] == candidate["id"] {
		t.Fatal("取消后候选未更新")
	}
	cancel(reused)
	d.withdrawLast(time.Now().Add(-time.Second))
	d.missingUse327(path+"bonus-statement", query, f.NewID())
	next := d.statement(path+"bonus-statement", query, paid.Facts.GrossCents)
	v := next.Facts
	if next.Digest == paid.Digest || v.AdoptedTax != paid.Facts.AdoptedTax || v.AdoptedContribution != paid.Facts.AdoptedContribution || v.TaxHead == v.AdoptedTax || v.ContributionHead == v.AdoptedContribution {
		t.Fatal("已采用原件或直接前件不符")
	}
	d.issue(next, 3, 16000, 3000, 4000)
	key := f.NewID()
	d.missingUse327(path+"prepare", in, key)
	final := x.b.call("POST", path+"prepare", in, key, 200)
	if again := x.b.call("POST", path+"prepare", in, key, 200); again["id"] != final["id"] || h.scalar("SELECT count(*) FROM payroll.bonus_statement") != 3 {
		t.Fatal("换证重送重复受理")
	}
	// The two genuine numbers of A are not the immediate predecessors of C.
	x.b.call("POST", path+"cancel", planBody{"periodId": in["periodId"], "candidateId": final["id"]}, f.NewID(), 200)
	retry := f.NewID()
	func() {
		h.exec(`ALTER TABLE payroll.bonus_statement RENAME TO saved_statement327;
        CREATE VIEW payroll.bonus_statement AS
        SELECT b.instance_id,b.pair_id,b.candidate_id,b.statement_hash,b.tax_original,b.contribution_original,
         CASE WHEN p.prior_tax_original IS NOT NULL THEN p.prior_tax_original ELSE b.prior_tax_original END prior_tax_original,
         CASE WHEN p.prior_contribution_original IS NOT NULL THEN p.prior_contribution_original ELSE b.prior_contribution_original END prior_contribution_original
        FROM payroll.saved_statement327 b LEFT JOIN payroll.saved_statement327 p
          ON p.instance_id=b.instance_id AND p.tax_original=b.prior_tax_original;
        GRANT SELECT ON payroll.bonus_statement TO chnhcm_app`)
		defer h.exec("DROP VIEW payroll.bonus_statement;ALTER TABLE payroll.saved_statement327 RENAME TO bonus_statement")
		if h.scalar("SELECT count(*) FROM payroll.bonus_statement b JOIN payroll.saved_statement327 o USING(pair_id) WHERE b.prior_tax_original<>o.prior_tax_original AND b.prior_contribution_original<>o.prior_contribution_original") != 1 {
			t.Fatal("第三版未错指第一版")
		}
		t.Log("第三版前件错指第一版")
		d.rejectHead327(path, query, in, retry, bonusCounts327("bonus_source", "assessment", "obligation"))
	}()
	d.trace.headCalls[1].Store(0)
	d.trace.resetUses327()
	if check := d.statement(path+"bonus-statement", query, paid.Facts.GrossCents); check.Digest != next.Digest {
		t.Fatal("三版原号未恢复")
	}
	d.measureHead327(3, 1)
	d.measureUses327(3, true)
	return x.b.call("POST", path+"prepare", in, retry, 200)
}

func (tr *bonusTrace327) resetUses327() {
	for i := range tr.uses {
		tr.uses[i].Store(nil)
		tr.useCalls[i].Store(0)
	}
}

func (tr *bonusTrace327) assertUses327(x *payrollCase, limit [4]int64) {
	x.t.Helper()
	for i := range tr.uses {
		n := tr.useCalls[i].Load()
		x.t.Log("原采用及现头核证", i, n)
		if n < 1 || n > limit[i] || tr.uses[i].Load() == nil {
			x.t.Fatal("原采用或现头查询未执行或超限", i, n, limit[i])
		}
	}
}

func (d *bonusOffices327) measureUses327(count int, predecessor bool) {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	first := 0
	if predecessor {
		// On the restored third statement only the two current-source
		// lookups need the immediately preceding revision.
		first = 2
		for i := first; i < len(d.trace.uses); i++ {
			if d.trace.useCalls[i].Load() != 1 || d.trace.uses[i].Load() == nil {
				t.Fatal("现头取证缺失或重复", i, d.trace.useCalls[i].Load())
			}
		}
	} else {
		d.trace.assertUses327(x, [4]int64{1, 1, 1, 1})
	}
	n := 1
	if count == 3 {
		n = 2
	}
	cfg := h.admin.Config().ConnConfig
	rounds := departmentProbe327(cfg, nil)
	tr := &bonusTrace327{}
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	_, e = conn.Exec(h.ctx, "SET ROLE chnhcm_app")
	must(t, e)
	for i, tab := range []string{"assessment", "obligation", "assessment", "obligation"} {
		if i < first {
			continue
		}
		q := d.trace.uses[i].Load()
		rows, e := conn.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		seen := map[string]float64{}
		_, _, loops := measurePlan326(t, rows, tab, nil, seen)
		t.Log("原用途", n, i, seen)
		wantLoops := 1
		if i >= 2 {
			wantLoops++
		}
		wantRows := 1.0
		if predecessor {
			wantRows++
		}
		if seen[tab] != wantRows || loops != wantLoops {
			t.Fatal("原件或前件取证行数", tab, seen, loops, wantRows)
		}
		if i < 2 {
			if q.Args[8] != int64(2*n) || seen[[]string{"commitment", "deduction"}[i]] != 1 {
				t.Fatal("采用或责任段不符", i, seen)
			}
		} else if seen[tab+"_authority_use"] != float64(n) {
			t.Fatal("现头责任段不符", i, seen)
		}
	}
	for pass := 0; pass < 2; pass++ {
		rounds.Store(0)
		calls, sql := tr.calls.Load(), tr.sql.Load()
		for i := first; i < len(d.trace.uses); i++ {
			before := rounds.Load()
			q := d.trace.uses[i].Load()
			rows, e := conn.Query(h.ctx, q.SQL, q.Args...)
			must(t, e)
			if !rows.Next() {
				t.Fatal("原用途为空", i)
			}
			if i < 2 {
				var ok bool
				must(t, rows.Scan(&ok))
				if !ok {
					t.Fatal("采用拒绝", i)
				}
			}
			if rows.Next() {
				t.Fatal("原用途多于一行")
			}
			must(t, rows.Err())
			if pass == 1 && rounds.Load()-before != 1 {
				t.Fatal("单域原件往返超限", i)
			}
		}
		calls, sql = tr.calls.Load()-calls, tr.sql.Load()-sql
		t.Log("核用途段数、轮次、驱动、SQL、往返", n, pass, calls, sql, rounds.Load())
		want := int64(len(d.trace.uses) - first)
		if calls != want || sql != want || pass == 1 && rounds.Load() != want {
			t.Fatal("用途核证往返超限")
		}
	}
}

func (d *bonusOffices327) missingPair327(path, action string, in planBody, gross int64, key string) {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	real := d.statement(path, in, gross)
	if real.Facts.TaxOriginal == "" || real.Facts.ContributionOriginal == "" {
		t.Fatal("原拟办缺两原号")
	}
	wrong := real
	wrong.Facts.TaxOriginal, wrong.Facts.ContributionOriginal = "", ""
	input, err := json.Marshal(wrong.Facts)
	must(t, err)
	digest := sha256.Sum256(input)
	wrong.Digest = hex.EncodeToString(digest[:])
	d.issue(wrong, 1, 16000, 3000, 4000)
	defer d.maskPair327()()
	count := bonusCounts327("saved_pair327", "assessment", "obligation")
	before, seen := h.scalar(count), sessionTimes326(x.b)
	status, out, e := x.b.response("POST", path, in, f.NewID())
	must(t, e)
	t.Log("两域专用标识同时缺失但工资受理仍在，清单", status, out["code"])
	if status == 200 && out["digest"] != wrong.Digest {
		t.Fatal("与独立假设的重开号清单不符")
	}
	got, body, err := x.b.response("POST", action, in, key)
	must(t, err)
	t.Log("原版号重启申请", got, body["code"], "新增", h.scalar(count)-before)
	if status != 409 || out["code"] != "M10_CONFLICT" || out["digest"] != nil || got != 409 || body["code"] != "M10_CONFLICT" || h.scalar(count) != before || seen != sessionTimes326(x.b) {
		t.Fatal("双标识缺失仍可重开单发版次、写入或计活")
	}
}

func (d *bonusOffices327) maskPair327() func() {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	var restore []string
	for _, domain := range []string{"tax", "contribution"} {
		if h.scalar("SELECT count(*) FROM "+domain+".bonus_source") != 1 {
			t.Fatal("缺两域受理原件", domain)
		}
		h.exec("ALTER TABLE " + domain + ".bonus_source RENAME TO saved_pair327; CREATE VIEW " + domain + ".bonus_source AS SELECT * FROM " + domain + ".saved_pair327 WHERE FALSE; GRANT SELECT ON " + domain + ".bonus_source TO chnhcm_app")
		restore = append(restore, "DROP VIEW "+domain+".bonus_source; ALTER TABLE "+domain+".saved_pair327 RENAME TO bonus_source")
	}
	if h.scalar("SELECT count(*) FROM payroll.bonus_statement b JOIN payroll.candidate_original o USING(instance_id,candidate_id)") != 1 {
		t.Fatal("缺工资受理原件")
	}
	return func() {
		for _, sql := range restore {
			h.exec(sql)
		}
	}
}

// Count the physical originals, even when a disposable diagnostic view
// has hidden some rows from the application. Names are test constants.
func bonusCounts327(source, tax, fee string) string {
	return `SELECT (SELECT count(*) FROM compensation.bonus_grant_revision)+(SELECT count(*) FROM compensation.bonus_receipt)
    +(SELECT count(*) FROM payroll.settlement_candidate)+(SELECT count(*) FROM payroll.settlement_receipt)
    +(SELECT count(*) FROM payroll.bonus_statement)+(SELECT count(*) FROM payroll.sealed_result)
    +(SELECT count(*) FROM tax.` + source + `)+(SELECT count(*) FROM contribution.` + source + `)
    +(SELECT count(*) FROM tax.` + tax + `)+(SELECT count(*) FROM contribution.` + fee + `)`
}
func (d *bonusOffices327) rejectHead327(path string, query, in planBody, key, count string) {
	x := d.x
	t, h := x.t, x.f
	t.Helper()

	before, activity := h.scalar(count), sessionTimes326(x.b)
	for _, op := range []struct {
		action string
		body   planBody
	}{{"bonus-statement", query}, {"prepare", in}} {
		v := x.b.call("POST", path+op.action, op.body, key, 409)
		if v["code"] != "M10_CONFLICT" || v["message"] != "原单发税费依据缺失或已变更，请核对责任原件" || v["digest"] != nil || v["id"] != nil || h.scalar(count) != before || activity != sessionTimes326(x.b) {
			t.Fatal("前件损坏却交付、计活、错因或新增", op.action, v["code"])
		}
		t.Log("取消后前件缺失，原件拒绝", op.action, 409)
	}
}

func (d *bonusOffices327) brokenPrior327(path string, query, in planBody, key string) {
	t, h := d.x.t, d.x.f
	t.Helper()
	for _, test := range []struct{ name, tax, fee string }{
		{"税前号缺失", "NULL::uuid", "prior_contribution_original"},
		{"两前号缺失", "NULL::uuid", "NULL::uuid"},
		{"费前号串税", "prior_tax_original", "prior_tax_original"},
		{"两前号自指", "tax_original", "contribution_original"},
	} {
		func() {
			t.Helper()
			h.exec(`ALTER TABLE payroll.bonus_statement RENAME TO saved_statement327;
                CREATE VIEW payroll.bonus_statement AS SELECT instance_id,pair_id,candidate_id,statement_hash,tax_original,contribution_original,
                CASE WHEN prior_tax_original IS NULL THEN prior_tax_original ELSE ` + test.tax + ` END AS prior_tax_original,
                CASE WHEN prior_tax_original IS NULL THEN prior_contribution_original ELSE ` + test.fee + ` END AS prior_contribution_original
                FROM payroll.saved_statement327; GRANT SELECT ON payroll.bonus_statement TO chnhcm_app`)
			defer h.exec("DROP VIEW payroll.bonus_statement;ALTER TABLE payroll.saved_statement327 RENAME TO bonus_statement")
			t.Log("直接前件", test.name)
			if test.name == "两前号缺失" {
				d.missingLatest327(path, query, in, key)
			}
			d.rejectHead327(path, query, in, key, bonusCounts327("bonus_source", "assessment", "obligation"))
		}()
	}
}

func (d *bonusOffices327) wrongVersion327(path string, query, in planBody, key string) {
	t, h := d.x.t, d.x.f
	t.Helper()
	for _, both := range []bool{false, true} {
		func() {
			for _, domain := range []string{"tax", "contribution"} {
				table, held := domain+".bonus_source", domain+".saved_pair327"
				attr := "source_version"
				if both || domain == "tax" {
					attr = "CASE WHEN source_version=2 THEN 3 ELSE source_version END AS source_version"
				}
				var fields string
				must(t, h.admin.QueryRow(h.ctx, `SELECT string_agg(CASE WHEN attname='source_version' THEN $2 ELSE quote_ident(attname) END,',' ORDER BY attnum) FROM pg_attribute WHERE attrelid=$1::regclass AND attnum>0 AND NOT attisdropped`, table, attr).Scan(&fields))
				h.exec("ALTER TABLE " + table + " RENAME TO saved_pair327; CREATE VIEW " + table + " AS SELECT " + fields + " FROM " + held + "; GRANT SELECT ON " + table + " TO chnhcm_app")
				defer h.exec("DROP VIEW " + table + ";ALTER TABLE " + held + " RENAME TO bonus_source")
				if (h.scalar("SELECT count(*) FROM "+table+" WHERE source_version=3") == 1) != (both || domain == "tax") {
					t.Fatal("未错置版次", domain)
				}
			}
			t.Log("第二版号错为第三版，双域", both)
			d.rejectHead327(path, query, in, key, bonusCounts327("saved_pair327", "assessment", "obligation"))
		}()
	}
}

// Only A is now readable in both base tables, while M10 still has A and
// its immediate successor B. Reopening from A would fork that chain.
func (d *bonusOffices327) missingLatest327(path string, query, in planBody, key string) {
	t, h := d.x.t, d.x.f
	t.Helper()
	for _, item := range []struct{ domain, base string }{{"tax", "assessment"}, {"contribution", "obligation"}} {
		schema, base := item.domain+".", item.base
		table, held := schema+base, schema+"saved_latest327"
		if h.scalar("SELECT count(*) FROM "+table) != 2 {
			t.Fatal("缺直接后继", table)
		}
		h.exec("ALTER TABLE " + table + " RENAME TO saved_latest327; CREATE VIEW " + table + " AS SELECT * FROM " + held + " WHERE ordinal=(SELECT min(ordinal) FROM " + held + "); GRANT SELECT ON " + table + " TO chnhcm_app")
		defer h.exec("DROP VIEW " + table + "; ALTER TABLE " + held + " RENAME TO " + base)
		if h.scalar("SELECT count(*) FROM "+table) != 1 {
			t.Fatal("未只保留已采用前件", table)
		}
	}
	d.rejectHead327(path, query, in, key, bonusCounts327("bonus_source", "saved_latest327", "saved_latest327"))
}

func (d *bonusOffices327) measureHead327(grants, which int) {
	t, h := d.x.t, d.x.f
	t.Helper()
	q := d.trace.head[which].Load()
	if q == nil || d.trace.headCalls[which].Load() != 1 {
		t.Fatal("每份清单对本期受理应只读一次", which, d.trace.headCalls[which].Load())
	}
	period := q.Args[2]
	if which == 1 {
		period = q.Args[6]
	}
	size := h.scalar("SELECT count(*) FROM payroll.settlement_candidate WHERE instance_id=$1 AND person_id=$2 AND period_id=$3", h.instance, d.x.sample.person, period)
	cfg := h.runtime.Pool.Config().ConnConfig
	rounds := departmentProbe327(cfg, nil)
	tr := &trace326{}
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(h.ctx, cfg)
	must(t, e)
	defer conn.Close(h.ctx)
	rows, e := conn.Query(h.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
	must(t, e)
	seen := map[string]float64{}
	measurePlan326(t, rows, "settlement_candidate", nil, seen)
	t.Log("受理原件计划，授予笔数、候选数、配对、访问", grants, size, which, seen)
	byKey := which
	if which == 1 && q.Args[9].(int) > 1 {
		byKey++
	}
	if _, ok := seen["settlement_candidate"]; !ok || seen["settlement_candidate"] > float64(size+byKey) || seen["candidate_original"] > float64(byKey) || seen["bonus_statement"] > float64(size+byKey) || seen["bonus_review_scope"] > float64(size) {
		t.Fatal("受理原件访问超限", grants, size, seen)
	}
	for pass := 0; pass < 2; pass++ {
		rounds.Store(0)
		calls, sql := tr.calls.Load(), tr.sql.Load()
		rows, e := conn.Query(h.ctx, q.SQL, q.Args...)
		must(t, e)
		if !rows.Next() {
			t.Fatal("受理原件未定位")
		}
		if which == 0 {
			var accepted bool
			must(t, rows.Scan(&accepted))
			if accepted != (size > 0) {
				t.Fatal("本例未检出本人已受理的原件或串入他人", size, accepted)
			}
		}
		if rows.Next() {
			t.Fatal("受理原件定位不唯一")
		}
		must(t, rows.Err())
		calls, sql = tr.calls.Load()-calls, tr.sql.Load()-sql
		t.Log("受理原件，配对、轮次、驱动、SQL、往返", which, pass, calls, sql, rounds.Load())
		if calls != 1 || sql != 1 || pass == 1 && rounds.Load() != 1 {
			t.Fatal("受理原件往返超限")
		}
	}
}
