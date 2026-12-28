//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use the same small cross-group seal and its actual bind values for every
// read below. Add unrelated facts only to private copies with the real
// indexes. A tagged row of historical noise must never join a current item.
func checkSealReads334(t *testing.T, pool *pgxpool.Pool, captured map[string]pgx.TraceQueryStartData) {
	t.Helper()
	ctx := t.Context()
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	must(t, err)
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	must(t, err)
	defer tx.Rollback(context.Background())
	run := func(sql string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, sql, args...); must(t, e) }
	tableNames := []string{"group_seal_member", "group_seal", "group_run", "group_adoption", "group_attempt", "sealed_result", "regular_seal", "regular_candidate", "candidate_original", "candidate_trial", "candidate_earning", "candidate_net", "income_trial", "income_proposal", "income_member", "trial"}
	var replacements []string
	inserts := map[string]string{}
	for _, tab := range tableNames {
		// The protected trial function reads immutable originals for the live
		// identifiers only. Its name and its body must not be redirected.
		replacements = append(replacements, "payroll."+tab+" ", "pg_temp."+tab+" ")
		run("CREATE TEMP TABLE " + tab + " (LIKE payroll." + tab + " INCLUDING INDEXES)")
		run("INSERT INTO pg_temp." + tab + " SELECT * FROM payroll." + tab)
		var fields string
		must(t, tx.QueryRow(ctx, `SELECT string_agg(CASE WHEN atttypid='uuid'::regtype AND attname NOT IN ('instance_id','period_id')
     THEN 'gen_random_uuid()' ELSE 'x.'||quote_ident(attname) END,',' ORDER BY attnum)
     FROM pg_attribute WHERE attrelid=$1::text::regclass AND attnum>0 AND NOT attisdropped`, "pg_temp."+tab).Scan(&fields))
		inserts[tab] = "INSERT INTO pg_temp." + tab + " SELECT " + fields + " FROM (SELECT * FROM payroll." + tab + " LIMIT 1) x CROSS JOIN generate_series(1,$1::int)"
	}
	replace := strings.NewReplacer(replacements...)
	// 330 §9: 16 visits for the list, 32 for a seal, per relevant row,
	// plus one lookup. The observed cardinality never changes the limit.
	type sample struct {
		name, tables    string
		expected, limit int
		execute         string
		args            []any
		baseline        []string
	}
	cases := []sample{
		{name: "outcome", tables: "income_proposal income_trial trial income_member", expected: 4, limit: 16 * (2 + 4 + 1)},
		// Same skew as the first failure. Only the real proposals have source lines.
		{name: "sparse", tables: "income_proposal income_trial trial income_member", expected: 4, limit: 16 * (2 + 4 + 1)},
		{name: "bundle", tables: "income_proposal income_trial trial", expected: 4, limit: 32 * (2 + 4 + 1)},
		{name: "links", tables: "group_seal_member group_seal group_run", expected: 2, limit: 32 * (1 + 2 + 1)},
		{name: "page", tables: "group_seal_member group_adoption group_attempt sealed_result regular_seal regular_candidate", expected: 2, limit: 32 * (2 + 2 + 1)},
		{name: "restore", tables: "group_seal_member sealed_result regular_seal candidate_original candidate_trial income_trial candidate_earning candidate_net", expected: 1, limit: 32 * (1 + 2 + 1)},
	}
	read := func(c *sample, sql string) []string {
		t.Helper()
		rows, e := tx.Query(ctx, sql, c.args...)
		must(t, e)
		values, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) { return fmt.Sprint(r.RawValues()), nil })
		must(t, e)
		if c.name != "outcome" && c.name != "sparse" {
			slices.Sort(values)
		}
		return values
	}
	for i := range cases {
		c := &cases[i]
		q := captured[c.name]
		if c.name == "sparse" {
			q = captured["outcome"]
		}
		if q.SQL == "" {
			t.Fatal("未捕获正式读取", c.name)
		}
		var params []string
		c.args = []any{pgx.QueryExecModeSimpleProtocol}
		for j, v := range q.Args {
			params = append(params, fmt.Sprintf("$%d", j+1))
			if list, ok := v.([]string); ok {
				v = "{" + strings.Join(list, ",") + "}"
			}
			c.args = append(c.args, v)
		}
		c.baseline = read(c, q.SQL)
		if len(c.baseline) != c.expected {
			t.Fatal("当前正式原件行数不符", c.name, len(c.baseline))
		}
		sql := replace.Replace(q.SQL)
		for _, tab := range strings.Fields(c.tables) {
			if !strings.Contains(sql, "pg_temp."+tab+" ") {
				t.Fatal("受测表未替换", tab)
			}
		}
		if c.name == "sparse" {
			sql = strings.ReplaceAll(sql, "pg_temp.income_member ", "payroll.income_member ")
		}
		if c.name == "bundle" || c.name == "outcome" {
			// Compare every projected column and its multiplicity with the
			// original join. Corrupt only throwaway copies, then restore them.
			const previous = `SELECT q.id::text,q.revision::text,q.person_id::text,q.assignment_id::text,i.trial_id::text,
 payroll.trial_original_result(t.instance_id,t.id)
 FROM payroll.income_proposal q
 JOIN payroll.income_trial i ON (i.instance_id,i.proposal_id)=(q.instance_id,q.id)
 JOIN payroll.trial t ON (t.instance_id,t.id,t.assignment_id)=(i.instance_id,i.trial_id,i.assignment_id)
 WHERE q.instance_id=$1 AND q.period_id=$2 AND q.id=ANY($3::uuid[])`
			const detail = `SELECT q.person_id::text,q.id::text,q.revision::text,q.assignment_id::text,
 q.gross,q.personal,q.contribution_revision::text,q.contribution_assignment::text,
 payroll.trial_original_result(t.instance_id,t.id),t.status,t.period_id::text
 FROM payroll.income_proposal q
 JOIN payroll.income_trial i ON (i.instance_id,i.proposal_id)=(q.instance_id,q.id)
 JOIN payroll.trial t ON (t.instance_id,t.id,t.assignment_id)=(i.instance_id,i.trial_id,i.assignment_id)
 WHERE q.instance_id=$1 AND q.period_id=$2 AND q.id=ANY($3::uuid[]) AND q.previous_result IS NULL
 AND EXISTS (SELECT FROM payroll.income_member m WHERE (m.instance_id,m.proposal_id)=(q.instance_id,q.id))
 ORDER BY q.id,i.position`
			old := replace.Replace(previous)
			if c.name == "outcome" {
				old = replace.Replace(detail)
			}
			type variant struct {
				change string
				want   int
			}
			variants := []variant{
				{"", 4},
				{"DELETE FROM pg_temp.income_trial WHERE position=2", 2},
				{"UPDATE pg_temp.income_trial SET assignment_id=gen_random_uuid() WHERE position=1", 2},
				{"INSERT INTO pg_temp.income_trial SELECT gen_random_uuid(),proposal_id,position,assignment_id,trial_id FROM pg_temp.income_trial", 4},
			}
			if c.name == "outcome" {
				variants = append(variants,
					variant{"DELETE FROM pg_temp.income_member", 0},
					variant{"UPDATE pg_temp.income_member SET instance_id=gen_random_uuid()", 0},
					variant{"UPDATE pg_temp.income_proposal SET previous_result=gen_random_uuid()", 0},
					variant{`INSERT INTO pg_temp.income_member
 SELECT instance_id,gen_random_uuid(),proposal_id,trial_id,line_number+100000,kind,
 source_id,source_revision,assignment_id,payer_id,period,item,cents FROM pg_temp.income_member`, 4})
			}
			for _, sample := range variants {
				run("SAVEPOINT case334")
				if sample.change != "" {
					run(sample.change)
				}
				want, got := read(c, old), read(c, sql)
				if len(want) != sample.want || !slices.Equal(got, want) {
					t.Fatalf("拟发关联变化 %s %s，原查询 %d 行，新查询 %d 行", c.name, sample.change, len(want), len(got))
				}
				run("ROLLBACK TO SAVEPOINT case334")
				run("RELEASE SAVEPOINT case334")
			}
		}
		run("PREPARE check334" + c.name + " AS " + sql)
		c.execute = "EXECUTE check334" + c.name + "(" + strings.Join(params, ",") + ")"
		if c.name == "bundle" || c.name == "outcome" {
			checkIndexScope334(t, tx, c.execute, c.args)
		}
	}
	prior := 0
	for _, amount := range []int{100, 500, 1000, 1200, 2000, 6000, 12000, 24000} {
		for _, tab := range tableNames {
			run(inserts[tab], amount-prior)
			run("ANALYZE pg_temp." + tab)
		}
		prior = amount
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			run("SET LOCAL plan_cache_mode=" + mode)
			for _, c := range cases {
				measure := func() error {
					if !slices.Equal(c.baseline, read(&c, c.execute)) {
						t.Fatal("正式原件不一致", amount, mode, c.name)
					}
					rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+c.execute, c.args...)
					must(t, e)
					type info struct{ Plan readNode332 }
					plan, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]info])
					must(t, e)
					counts := map[string]planRead332{}
					plan[0].Plan.collect(counts)
					for _, tab := range strings.Fields(c.tables) {
						value, ok := counts[tab]
						actual := int(math.Ceil(value.visits))
						t.Logf("official334 query=%s n=%d mode=%s tab=%s visits=%d limit=%d estimated=%d rows=%.2f loops=%d removed=%.2f probes=%d hit=%d read=%d", c.name, amount, mode, tab, actual, c.limit, value.estimated, value.rows, value.loops, value.removed, value.searches, value.hits, value.reads)
						if !ok || value.loops < 1 || actual > c.limit {
							t.Errorf("正式原件查询漏测或超出访问量上限 %s %s %d/%d", c.name, tab, actual, c.limit)
						}
					}
					return nil
				}
				if c.name == "outcome" || c.name == "sparse" || c.name == "bundle" {
					must(t, dbtx.IndexedRead(ctx, tx, measure))
				} else {
					must(t, measure())
				}
			}
		}
	}
}

// Use real, prepared queries with the same application role. The last case
// leaves a nested transaction failed to force PostgreSQL to refuse restore.
func checkIndexScope334(t *testing.T, tx pgx.Tx, query string, args []any) {
	t.Helper()
	ctx := t.Context()
	exec := func(sql string) { _, e := tx.Exec(ctx, sql); must(t, e) }
	assertSetting := func(want string) {
		var got string
		must(t, tx.QueryRow(ctx, "SHOW enable_seqscan").Scan(&got))
		if got != want {
			t.Fatal("读取原件的计划设置影响其他办理", got, want)
		}
	}
	var initial string
	must(t, tx.QueryRow(ctx, "SHOW enable_seqscan").Scan(&initial))
	interrupted := errors.New("中断原件读行")
	for _, setting := range []string{"on", "off"} {
		exec("SET LOCAL enable_seqscan=" + setting)
		for i := range 3 {
			err := dbtx.IndexedRead(ctx, tx, func() error {
				assertSetting("off")
				rows, e := tx.Query(ctx, query, args...)
				if e != nil {
					return e
				}
				defer rows.Close()
				if !rows.Next() {
					t.Fatal("未取到首个原件")
				}
				if i == 2 {
					return interrupted
				}
				for rows.Next() {
				}
				return rows.Err()
			})
			if i == 2 {
				if !errors.Is(err, interrupted) {
					t.Fatal("读取中断未传递", err)
				}
			} else {
				must(t, err)
			}
			assertSetting(setting)
		}
	}
	exec("SET LOCAL enable_seqscan=on")
	nested, e := tx.Begin(ctx)
	must(t, e)
	e = dbtx.IndexedRead(ctx, nested, func() error {
		_, fault := nested.Exec(ctx, "SELECT 1/0")
		if fault == nil {
			t.Fatal("未进入失败事务")
		}
		// Isolate the restore error even when the callback returns nil.
		return nil
	})
	var aborted *pgconn.PgError
	if !errors.As(e, &aborted) || aborted.Code != "25P02" {
		t.Fatal("恢复设置失败未传递", e)
	}
	must(t, nested.Rollback(ctx))
	assertSetting("on")
	exec("SET LOCAL enable_seqscan=" + initial)
}
