//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The old definition is part of the previous storage contract. Recover it
// from the immutable embedded migration only for disposable upgrade tests.
var originalTrialCheck328 = func() string {
	data, err := migrations.Files.ReadFile("00140_payroll_trial_payer_adoption.sql")
	if err != nil {
		panic(err)
	}
	const signature = "FUNCTION payroll.require_trial_payer_adoption()"
	_, tail, found := strings.Cut(string(data), "CREATE "+signature)
	body, end, ok := strings.Cut(tail, "-- +goose StatementEnd")
	if !found || !ok || end == "" {
		panic("missing original trial attribution function")
	}
	return "CREATE OR REPLACE " + signature + body
}()

var beforeLookup328 = originalTrialCheck328 + `
 DROP INDEX payroll.candidate_trial_by_trial;
 DELETE FROM public.goose_db_version WHERE version_id=169;
 `

// Use the old payroll attribution from TestTrialPayerAdmission140. Interrupt
// after replacing the function, before the new version may be recorded.
func interruptPayerUpgrade328(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	prior := hireMigrationSet(t, func(v string) bool { return v <= "00168" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("当前服务放行旧版支付依据约束")
	}
	exec := func(sql string) { _, e := pool.Exec(ctx, sql); must(t, e) }
	snapshot := func() string {
		var body string
		must(t, pool.QueryRow(ctx, "SELECT prosrc FROM pg_proc WHERE oid='payroll.require_trial_payer_adoption()'::regprocedure").Scan(&body))
		return body
	}
	before := snapshot()
	exec(`CREATE FUNCTION public.stop_payer328() RETURNS event_trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF EXISTS(SELECT FROM pg_event_trigger_ddl_commands() WHERE objid='payroll.require_trial_payer_adoption()'::regprocedure)
 THEN RAISE EXCEPTION 'stop payer upgrade 328'; END IF;
 END $$;
 CREATE EVENT TRIGGER stop_payer328 ON ddl_command_end WHEN TAG IN ('CREATE FUNCTION') EXECUTE FUNCTION public.stop_payer328()`)
	if e := bootstrap.Migrate(ctx, pool, migrations.Files); e == nil || !strings.Contains(e.Error(), "stop payer upgrade 328") {
		t.Fatal("未在更新支付依据函数时中断", e)
	}
	exec("DROP EVENT TRIGGER stop_payer328; DROP FUNCTION public.stop_payer328()")
	var unchanged bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('payroll.candidate_trial_by_trial') IS NULL
 AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=169)
 AND EXISTS(SELECT FROM public.goose_db_version WHERE version_id=168 AND is_applied)`).Scan(&unchanged))
	if !unchanged || before != snapshot() {
		t.Fatal("支付依据升级中断后保留了部分变更")
	}
}

// Measure only the additional precondition, including a same-ID link from an
// earlier transaction. No synthetic links are written to the payroll ledger.
func checkCandidateLookup328(t *testing.T, pool *pgxpool.Pool, instance string) {
	t.Helper()
	ctx := t.Context()
	file, e := migrations.Files.ReadFile("00169_payroll_trial_payer_lookup.sql")
	must(t, e)
	_, tail, ok := strings.Cut(string(file), "carried := false;\n    IF EXISTS (")
	cond, _, end := strings.Cut(tail, ") THEN")
	if !ok || !end || strings.Count(cond, "payroll.candidate_trial") != 1 {
		t.Fatal("缺早查条件")
	}
	cond = strings.NewReplacer("payroll.candidate_trial", "pg_temp.trial_links328", "NEW.instance_id", "$1", "NEW.trial_id", "$2").Replace(cond)
	c, e := pool.Acquire(ctx)
	must(t, e)
	defer c.Release()
	_, e = c.Exec(ctx, "CREATE TEMP TABLE trial_links328 (LIKE payroll.candidate_trial INCLUDING INDEXES)")
	must(t, e)
	defer c.Exec(ctx, "DROP TABLE pg_temp.trial_links328")
	const insert = "INSERT INTO pg_temp.trial_links328(instance_id,candidate_id,position1,member_count,trial_id) VALUES($1,gen_random_uuid(),1,1,$2)"
	prior, fresh, absent := f.NewID(), f.NewID(), f.NewID()
	_, e = c.Exec(ctx, insert, instance, prior)
	must(t, e)
	tx, e := c.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) { _, err := tx.Exec(ctx, sql, args...); must(t, err) }
	exec(insert, instance, fresh)
	exec("PREPARE lookup328 AS SELECT EXISTS (" + cond + ")")
	defer tx.Exec(ctx, "DEALLOCATE lookup328")
	size := 2
	for _, n := range []int{500, 1000, 2000} {
		exec(`INSERT INTO pg_temp.trial_links328(instance_id,candidate_id,position1,member_count,trial_id)
 SELECT $1,gen_random_uuid(),1,1,gen_random_uuid() FROM generate_series(1,$2::int)`, instance, n-size)
		size = n
		exec("ANALYZE pg_temp.trial_links328")
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			exec("SET LOCAL plan_cache_mode=" + mode)
			for _, item := range []struct {
				name, id string
				want     bool
			}{{"已有关联", prior, false}, {"本次关联", fresh, true}, {"未关联", absent, false}} {
				const q = "EXECUTE lookup328($1,$2)"
				args := []any{pgx.QueryExecModeSimpleProtocol, instance, item.id}
				rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q, args...)
				must(t, e)
				visits, _, _ := measurePlan326(t, rows, "trial_links328", nil)
				var got bool
				must(t, tx.QueryRow(ctx, q, args...).Scan(&got))
				t.Logf("169 lookup n=%d mode=%s scope=%s visits=%.2f limit=64", n, mode, item.name, visits)
				if got != item.want || visits <= 0 || visits > 64 {
					t.Fatal("试算与候选的本次关联或访问量错误", n, item.name, got, visits)
				}
			}
		}
	}
	// The new index must never make this a one-to-one relationship.
	exec(insert, instance, prior)
	var both bool
	must(t, tx.QueryRow(ctx, "EXECUTE lookup328($1,$2)", pgx.QueryExecModeSimpleProtocol, instance, prior).Scan(&both))
	if !both {
		t.Fatal("历史关联遮住了同次写入")
	}
}
