//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newChangesProfile332() *changesProfile332 {
	return &changesProfile332{social: dependencyTrace332{social: true}, segmentProfile331: segmentProfile331{counts: map[string]int{}}, captures: map[string]pgx.TraceQueryStartData{}}
}

type changesProfile332 struct {
	assessments, liveLines                         atomic.Int64
	proofs, currentProofs, proofVersions, openings atomic.Int64
	enrollments, taxRules, appliedProofs           atomic.Int64
	candidates, collections                        atomic.Int64
	policies, policyDays, balances                 atomic.Int64
	previous                                       previousTrace332
	// The fixtures know the number of attempts before the request.
	// Use those counts, never the plan's actual output, to set the bounds.
	archiveSize, personAttempts int
	sealStartDay                int
	tax, social                 dependencyTrace332
	segmentProfile331
	captures       map[string]pgx.TraceQueryStartData
	bundles, pages []pgx.TraceQueryStartData
}

func (tr *changesProfile332) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.capture(q)
	return tr.segmentProfile331.TraceQueryStart(ctx, c, q)
}
func (tr *changesProfile332) TraceBatchStart(ctx context.Context, c *pgx.Conn, q pgx.TraceBatchStartData) context.Context {
	queries := q.Batch.QueuedQueries
	switch len(queries) {
	case 2:
		if strings.HasPrefix(queries[1].SQL, "INSERT INTO payroll.regular_candidate") {
			tr.candidates.Add(1)
		}
	case 12:
		if strings.HasPrefix(queries[0].SQL, "INSERT INTO contribution.deduction") && strings.HasPrefix(queries[11].SQL, "INSERT INTO contribution.adoption_line") {
			tr.collections.Add(1)
		}
	}
	return tr.trace326.TraceBatchStart(ctx, c, q)
}
func (tr *changesProfile332) TraceBatchQuery(ctx context.Context, c *pgx.Conn, q pgx.TraceBatchQueryData) {
	switch {
	case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM contribution.obligation_line AS item"):
		tr.assessments.Add(1)
	case strings.HasPrefix(q.SQL, "WITH live AS (") && strings.Contains(q.SQL, "FROM contribution.source_record r"):
		tr.liveLines.Add(1)
	}
	tr.capture(pgx.TraceQueryStartData{SQL: q.SQL, Args: q.Args})
	tr.trace326.TraceBatchQuery(ctx, c, q)
}
func (tr *changesProfile332) capture(q pgx.TraceQueryStartData) {
	tr.tax.take(q)
	tr.social.take(q)
	tr.previous.take(q)
	var name string
	switch {
	case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM contribution.source_record AS src") && strings.Contains(q.SQL, "FROM contribution.proof p JOIN contribution.enrollment"):
		tr.proofs.Add(1)
		name = "remittance"
	case strings.HasPrefix(q.SQL, "SELECT r.revision::text FROM contribution.proof q JOIN contribution.source_record r"):
		tr.currentProofs.Add(1)
		name = "currentProof"
	case strings.HasPrefix(q.SQL, "SELECT coalesce((SELECT r.revision::text FROM contribution.source_record r JOIN contribution.proof q"):
		tr.proofVersions.Add(1)
		name = "proofVersion"
	case strings.HasPrefix(q.SQL, "WITH selected AS MATERIALIZED (") && strings.Contains(q.SQL, "FROM contribution.policy p JOIN contribution.source_record r"):
		tr.policies.Add(1)
		name = "selectedPolicy"
	case q.SQL == "SELECT (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text":
		tr.policyDays.Add(1)
		return
	case strings.HasPrefix(q.SQL, "SELECT coalesce(sum(cents) FILTER(WHERE source_kind='payroll')") && strings.Contains(q.SQL, "FROM contribution.collection"):
		tr.balances.Add(1)
		name = "collectionBalance"
	case strings.HasPrefix(q.SQL, "SELECT EXISTS(SELECT FROM tax.opening_month m JOIN tax.source_record r"):
		tr.openings.Add(1)
		name = "overlap"
	case strings.HasPrefix(q.SQL, "WITH live AS (") && strings.Contains(q.SQL, "FROM contribution.source_record r") && len(q.Args) == 32:
		name = "livePaid"
		if q.Args[7] == "" {
			name = "liveNoDeduction"
		}
	case strings.HasPrefix(q.SQL, "SELECT r.revision::text FROM contribution.enrollment e JOIN contribution.source_record"):
		tr.enrollments.Add(1)
		name = "enrollments"
	case strings.HasPrefix(q.SQL, "WITH active AS (SELECT r.* FROM (") && strings.Contains(q.SQL, "FROM tax.tax_identity"):
		tr.taxRules.Add(1)
		name = "taxRules"
	case strings.HasPrefix(q.SQL, "SELECT pr.kind,to_char(pr.month,") && strings.Contains(q.SQL, "FROM tax.applied_proof pr"):
		tr.appliedProofs.Add(1)
		name = "appliedProofs"
	case strings.HasPrefix(q.SQL, "SELECT q.person_id::text,q.id::text,q.revision::text,q.assignment_id::text,") && strings.Contains(q.SQL, "q.id=ANY($3::uuid[])"):
		name = "outcome"
	case strings.HasPrefix(q.SQL, "SELECT q.id::text,q.revision::text,q.person_id::text,q.assignment_id::text,i.trial_id::text,") && strings.Contains(q.SQL, "q.id=ANY($3::uuid[])"):
		name = "bundle"
	case strings.Contains(q.SQL, "FROM payroll.group_seal_member m JOIN payroll.group_seal z") && strings.Contains(q.SQL, "m.result_id=$2"):
		name = "links"
	case strings.Contains(q.SQL, "SELECT m.person_id::text,m.result_id::text") && strings.Contains(q.SQL, "JOIN payroll.regular_candidate c"):
		name = "page"
	case strings.Contains(q.SQL, "WITH chosen AS MATERIALIZED") && strings.Contains(q.SQL, "FROM payroll.candidate_trial t JOIN chosen c"):
		name = "restore"
	case strings.Contains(q.SQL, "a.attempt IS DISTINCT FROM nullif("):
		name = "history"
	case strings.Contains(q.SQL, "ARRAY(SELECT r.family FROM payroll.group_change_cause r"):
		name = "difference"
	case strings.Contains(q.SQL, "SELECT a.task_id::text,a.person_id::text,a.attempt::text,a.issue") && strings.Contains(q.SQL, "t.revision=$2 ORDER BY 1,2"):
		name = "archive"
	case strings.Contains(q.SQL, "SELECT family,stamp FROM payroll.group_input_check"):
		name = "adopted"
	case strings.Contains(q.SQL, "WITH scope(person_id,definition_id,from_day,until_day)"):
		name = "program"
	case strings.Contains(q.SQL, "FROM worktime.publication") && strings.Contains(q.SQL, "assignment_id=ANY($2::uuid[])"):
		name = "attendance"
	case strings.Contains(q.SQL, "FROM benefits.enrollment e JOIN benefits.enrollment_revision r") && strings.Contains(q.SQL, "e.person_id=ANY($2::uuid[])"):
		name = "benefits"
	case strings.Contains(q.SQL, "FROM compensation.award_delivery") && strings.Contains(q.SQL, "UNION ALL SELECT pay_assignment::text"):
		name = "compensation"
	case strings.Contains(q.SQL, "FROM payroll.group_adoption d") && strings.Contains(q.SQL, "FROM payroll.trial_earning_line"):
		name = "rules"
	case strings.Contains(q.SQL, "SELECT d.person_id::text,i.assignment_id::text,t.watermark"):
		name = "original"
	default:
		return
	}
	tr.lock.Lock()
	defer tr.lock.Unlock()
	if name == "bundle" || name == "outcome" {
		q.Args = slices.Clone(q.Args)
		if len(q.Args) == 3 {
			if ids, ok := q.Args[2].([]string); ok {
				q.Args[2] = slices.Clone(ids)
			}
		}
		if name == "bundle" {
			tr.bundles = append(tr.bundles, q)
		} else {
			tr.pages = append(tr.pages, q)
		}
	}
	// The first read can precede the correction. Exercise the final
	// detail explicitly selected by the clerk in both history fixtures.
	if _, ok := tr.captures[name]; !ok || name == "history" || name == "difference" {
		q.Args = slices.Clone(q.Args)
		tr.captures[name] = q
	}
}

func (s *sources331) traceChanges332(t *testing.T, label string, attempts int) func() {
	t.Helper()
	db := s.primary.f
	original := db.runtime.Payroll.(*paydb.Store)
	prev := original.Pool
	tr := newChangesProfile332()
	if label == "seal334" {
		tr.sealStartDay = db.scalar(policyDay327)
	}
	if label == "archive" {
		tr.archiveSize = attempts
	} else {
		tr.personAttempts = attempts
	}
	cfg := prev.Config()
	cfg.ConnConfig.Tracer = tr
	pool, e := pgxpool.NewWithConfig(db.ctx, cfg)
	must(t, e)
	original.Pool = pool
	return func() {
		original.Pool = prev
		pool.Close()
		if !t.Failed() {
			if label == "official334" {
				checkSealReads334(t, prev, tr.captures)
				return
			}
			s.plans332(t, prev, tr, label)
		}
	}
}

const policyDay327 = `SELECT (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date - date '2000-01-01'`

// Re-plan read-only queries with the argument vectors captured on the
// original driver. The post-deduction control is separate from the replay.
// No command, procedure, or ledger update is ever replayed here.
func (s *sources331) plans332(t *testing.T, pool *pgxpool.Pool, tr *changesProfile332, label string) {
	if label == "seal334" {
		n := int64(len(s.staff))
		// A policy can have a different publication status on the new day.
		// Each cached lookup still checks the clock before any required reread.
		days := s.primary.f.scalar(policyDay327) - tr.sealStartDay
		policies := tr.policies.Load()
		if days < 0 || days > 1 || policies < 5 || policies > 5*int64(1+days) {
			t.Error("政策复查次数不符", days, policies)
		}
		t.Logf("seal334 policies=%d elapsed_days=%d", policies, days)
		for _, check := range []struct {
			name      string
			got, want int64
		}{
			{"original", tr.assessments.Load(), 20 * n},
			{"live", tr.liveLines.Load(), 20 * n},
			{"enrollments", tr.enrollments.Load(), 4 * n},
			{"taxRules", tr.taxRules.Load(), 2 * n},
			{"appliedProofs", tr.appliedProofs.Load(), 2 * n},
			{"proof", tr.proofs.Load(), 4 * n},
			{"current", tr.currentProofs.Load(), 4 * n},
			{"version", tr.proofVersions.Load(), 4 * n},

			{"policyDay", tr.policyDays.Load(), 20*n - 5},
			{"balances", tr.balances.Load(), 20 * n},
			{"opening", tr.openings.Load(), 2 * n},
			{"candidateBatch", tr.candidates.Load(), n},
			{"deductionBatch", tr.collections.Load(), n},
		} {
			t.Logf("seal334 %s=%d expected=%d", check.name, check.got, check.want)
			if check.got != check.want {
				t.Error("正式封存核对或写入次数不符", check.name, check.got, check.want)
			}
		}
	}
	if tr.archiveSize == 0 && label != "pages334" {
		tr.tax.verify(t, s, pool, label)
		tr.social.verify(t, s, pool, label)
		tr.previous.verify(t, s, pool, label)
	}
	ctx := s.primary.f.ctx
	n, posts := len(s.staff), len(s.staff)+len(s.extra)
	// calculation_program_period is a view. EXPLAIN reports its revision table.
	checks := map[string]map[string]int{
		"adopted":      {"group_adoption": n, "group_attempt": n, "group_task_item": n, "group_input_check": n * 11},
		"program":      {"calculation_program": posts, "calculation_program_revision": posts, "once_input_revision": posts, "adoption": posts, "inbox": posts, "sealed_result": n, "mapping": posts},
		"attendance":   {"publication": posts},
		"benefits":     {"enrollment": n, "enrollment_revision": n},
		"compensation": {"award_delivery": posts, "allowance_revision": posts, "bonus_grant": posts},
	}
	if label == "impact"+fmt.Sprint(n) {
		checks["rules"] = map[string]int{"group_adoption": n, "group_attempt": n, "income_trial": posts, "trial": posts, "trial_earning_line": posts}
	} else if label != "impactProgram" && strings.HasPrefix(label, "impact") && label != "impact0" {
		// The program itself is an input. Only check the wage watermark
		// when the change is attributed to a delivered wage revision.
		checks["original"] = map[string]int{"group_adoption": n, "group_attempt": n, "income_trial": posts, "trial_original": posts}
	}

	if tr.archiveSize > 0 {
		checks = map[string]map[string]int{"archive": {"group_attempt": tr.archiveSize, "group_task": tr.archiveSize}}
	}
	if tr.personAttempts > 0 {
		checks["history"] = map[string]int{"group_attempt": tr.personAttempts, "group_task": tr.personAttempts}
		checks["difference"] = map[string]int{"group_attempt": 2, "group_change": 1, "group_change_cause": 1, "group_task": 1}
	}
	tx, e := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	must(t, e)
	defer tx.Rollback(ctx)
	tr.lock.Lock()
	queries := maps.Clone(tr.captures)
	bundles := slices.Clone(tr.bundles)
	pages := slices.Clone(tr.pages)
	// Count the initial read too. A one-request seal with one signed-in
	// clerk must not fetch the entire attribution set again per employee.
	if label == "seal334" {
		checks["currentProof"] = map[string]int{"proof": 1, "source_record": 2}
		checks["proofVersion"] = map[string]int{"proof": 1, "source_record": 2}
		checks["selectedPolicy"] = map[string]int{"policy": 2, "source_record": 4}
		checks["collectionBalance"] = map[string]int{"collection": 1}
		checks["remittance"] = map[string]int{"source_record": 1, "proof": 1, "enrollment": 1}
		// Each July assessment has six opening months, and three
		// person-specific sources (identity, deduction and opening).
		// Each source may require an additional successor lookup.
		checks["overlap"] = map[string]int{"opening_month": 6, "source_record": 3 + 3}
		// Five enrollment revisions, with at most one successor probe each.
		// A non-deductible line checks three sources instead of four.
		checks["enrollments"] = map[string]int{"enrollment": 5, "source_record": 10}
		checks["livePaid"] = map[string]int{"source_record": 8, "enrollment": 1, "policy": 1, "proof": 1, "collection": 1}
		checks["liveNoDeduction"] = map[string]int{"source_record": 6, "enrollment": 1, "policy": 1, "collection": 1}
		// Identity, registration, policy and their successor checks.
		checks["taxRules"] = map[string]int{"source_record": 6, "tax_identity": 1, "withholding_registration": 1, "tax_policy": 1}
		checks["appliedProofs"] = map[string]int{"assessment": 1, "promise": 1, "promise_release": 1, "applied_proof": 4}
		grants := 0
		for q, c := range tr.counts {
			if strings.Contains(q, "name: ReadGrants ") {
				grants += c
			}
		}
		t.Logf("seal334 n=%d grant_reads=%d", n, grants)
		if grants != 1 {
			t.Error("一笔整组封存应当按同一经办人读取一次完整授权，逐次复核目标")
		}
	}
	tr.lock.Unlock()
	if label == "seal334" {
		// Retain the original zero-balance replay. Also exercise the proof
		// join with the known payroll deduction on this now-sealed copy.
		q := queries["livePaid"]
		if len(q.Args) != 32 || q.Args[25] != int64(0) {
			t.Fatal("未取得封存前的个人扣款检查")
		}
		var cents int64
		for _, rate := range rates331() {
			if q.Args[13] == rate.kind {
				cents = int64(rate.employee * 100)
			}
		}
		if cents == 0 || q.Args[17] != cents {
			t.Fatal("合成凭证金额和应扣数不符")
		}
		q.Args = slices.Clone(q.Args)
		q.Args[25] = cents
		queries["afterDeduction"] = q
		checks["afterDeduction"] = checks["livePaid"]
	}
	if label == "seal334" || label == "pages334" {
		width, prefix, reads := 64, "bundle", bundles
		if label == "pages334" {
			width, prefix, reads = 20, "outcome", pages
			checks = map[string]map[string]int{}
		}
		// Replay every actual block, including a short final one. The bound
		// includes only one trial per proposal even for multi-job payees.
		seen := map[string]bool{}
		for i, q := range reads {
			if len(q.Args) != 3 || q.Args[1] != s.period {
				t.Fatal("拟发期间不符")
			}
			ids, ok := q.Args[2].([]string)
			if !ok || len(ids) != min(width, n-len(seen)) || len(ids) == 0 {
				t.Fatal("清点或封存分段人数不符", i, len(ids))
			}
			for _, id := range ids {
				if seen[id] {
					t.Fatal("重复读取拟发")
				}
				seen[id] = true
			}
			key := fmt.Sprintf("%s%d", prefix, i+1)
			q.Args = slices.Clone(q.Args)
			q.Args[2] = "{" + strings.Join(ids, ",") + "}"
			queries[key] = q
			checks[key] = map[string]int{"income_proposal": 2 * len(ids), "income_trial": 2 * len(ids), "trial": 2 * len(ids)}
			if label == "pages334" {
				checks[key]["income_member"] = 2 * len(ids)
			}
		}
		if len(seen) != n {
			t.Fatal("拟发数与人数不符", len(seen), n)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(checks)) {
		q, found := queries[key]
		if !found || len(q.Args) == 0 || q.Args[0] != s.primary.f.instance {
			t.Errorf("未捕获 %s 实际读取 %s", label, key)
			continue
		}
		args := make([]string, len(q.Args))
		for i := range args {
			args[i] = fmt.Sprintf("$%d", i+1)
		}
		explain := func() error {
			name := "group332_" + key
			_, e := tx.Exec(ctx, "PREPARE "+name+" AS "+q.SQL)
			must(t, e)
			if key == "livePaid" || key == "afterDeduction" || key == "liveNoDeduction" {
				var matches bool
				e = tx.QueryRow(ctx, "EXECUTE "+name+"("+strings.Join(args, ",")+")", append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)...).Scan(&matches)
				must(t, e)
				if matches != (key != "livePaid") {
					t.Fatal("封存后个人实扣与预期不符", key)
				}
			}
			for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
				_, e = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
				must(t, e)
				// Check all tables against one execution of the observed read.
				var plan []struct {
					Root readNode332 `json:"Plan"`
				}
				e = tx.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE "+name+"("+strings.Join(args, ",")+")", append([]any{pgx.QueryExecModeSimpleProtocol}, q.Args...)...).Scan(&plan)
				must(t, e)
				if len(plan) != 1 {
					t.Fatal("工资依赖读取计划数", key, len(plan))
				}
				reads := map[string]planRead332{}
				plan[0].Root.logScans332(t)
				plan[0].Root.collect(reads)
				for _, table := range slices.Sorted(maps.Keys(checks[key])) {
					read, ok := reads[table]
					if !ok {
						t.Error("未找到工资依赖表", key, table, mode)
					}
					limit := 32 * (checks[key][table] + 1)
					if label == "pages334" {
						limit = 16 * (checks[key][table] + 1)
					}
					t.Logf("%s plan n=%d provider=%s table=%s mode=%s visits=%.2f rows=%.2f loops=%d limit=%d removed=%.2f searches=%d", label, n, key, table, mode, read.visits, read.rows, read.loops, limit, read.removed, read.searches)
					if needsRows332(label, key, table) && read.rows == 0 {
						t.Error("未核到非空的办理资料", key, table, mode)
					}
					if read.visits > float64(limit) {
						t.Error("单次依赖读取超限", key, table, mode, read.visits, limit)
					}
				}
			}
			_, e = tx.Exec(ctx, "DEALLOCATE "+name)
			return e
		}
		if label == "pages334" || strings.HasPrefix(key, "bundle") || key == "original" || key == "rules" || key == "adopted" || key == "appliedProofs" || key == "taxRules" {
			must(t, dbtx.IndexedRead(ctx, tx, explain))
		} else {
			must(t, explain())
		}
	}
}

func needsRows332(label, key, table string) bool {
	switch key {
	case "adopted", "history", "difference", "archive", "currentProof", "proofVersion", "selectedPolicy", "remittance", "original", "rules", "enrollments", "taxRules", "afterDeduction":
		return true
	case "appliedProofs":
		return table != "promise_release"
	case "livePaid":
		// After commit the new payroll deduction can short-circuit the
		// original balance predicate before looking up the other sources.
		return table == "collection"
	case "liveNoDeduction":
		return table != "collection"
	}
	return label == "pages334" || strings.HasPrefix(key, "bundle")
}

func (node readNode332) logScans332(t *testing.T) {
	if node.Table != "" || node.Index != "" || node.Rejected != 0 {
		t.Logf("plan %s table=%s rows=%.2f loops=%d hit=%d read=%d estimated=%d index=%s searches=%d filter=%.2f recheck=%.2f join=%.2f", node.Kind, node.Table, node.Rows, node.Loops, node.Hits, node.Reads, node.Estimated, node.Index, node.Searches, node.Removed, node.Rechecked, node.Rejected)
	}
	for _, child := range node.Children {
		child.logScans332(t)
	}
}
