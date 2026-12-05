//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Two source publications sharing an event and a source revision retain their
// own ordering. A missed head update or an unknown nested field rolls back all
// six columns before any legacy original is retired.
func TestFulfillmentOriginalsUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00092" })))
	migrate := originalColumnsUpgrader(t, pool)
	inst, event, result, revision := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	first := planBody{"assignmentId": f.NewID(), "payerId": f.NewID(), "item": "BASIC", "cents": 12345}
	second := planBody{"assignmentId": f.NewID(), "payerId": f.NewID(), "item": "EMPLOYER_CONTRIBUTION", "cents": -45}
	for _, m := range []struct {
		source string
		rows   []planBody
	}{{"payroll", []planBody{first, second}}, {"contribution", []planBody{second, first}}} {
		_, err := pool.Exec(ctx, "INSERT INTO cost.settlement_inbox(instance_id,source,event_id,result_id,source_revision,amounts) VALUES($1,$2,$3,$4,$5,$6)", inst, m.source, event, result, revision, m.rows)
		must(t, err)
	}
	for _, amounts := range []string{"null", "[]"} {
		_, err := pool.Exec(ctx, "INSERT INTO cost.settlement_inbox(instance_id,source,event_id,result_id,source_revision,amounts) VALUES($1,'tax',$2,$3,$4,$5::jsonb)", inst, f.NewID(), f.NewID(), revision, amounts)
		must(t, err)
	}
	prior := func(query string) string {
		t.Helper()
		var rows string
		must(t, pool.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(q) ORDER BY source,event_id)::text FROM ("+query+") q").Scan(&rows))
		return rows
	}
	old := "SELECT instance_id,source,event_id,result_id,source_revision,amounts FROM cost.settlement_inbox"
	want := prior(old)
	_, err := pool.Exec(ctx, `ALTER TABLE cost.settlement_inbox DISABLE TRIGGER immutable_fact;
        UPDATE cost.settlement_inbox SET amounts=jsonb_set(amounts,'{0,unexpected}','null') WHERE source<>'tax';
        ALTER TABLE cost.settlement_inbox ENABLE TRIGGER immutable_fact`)
	must(t, err)
	checkFailure := func(reason string) {
		t.Helper()
		out, err := migrate()
		if err == nil || !strings.Contains(out, reason) {
			t.Fatalf("expected %s: %s, %v", reason, out, err)
		}
		var rollback bool
		must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=101)
            AND to_regclass('payment.attempt_line') IS NULL AND to_regclass('cost.settlement_amount') IS NULL
            AND (SELECT count(*) FROM cost.settlement_inbox WHERE amounts IS NOT NULL)=4`).Scan(&rollback))
		if !rollback {
			t.Fatal("partial changes after failed reconciliation")
		}
	}
	checkFailure("cost.settlement_inbox.amounts[].unexpected=2")
	_, err = pool.Exec(ctx, `ALTER TABLE cost.settlement_inbox DISABLE TRIGGER immutable_fact;
        UPDATE cost.settlement_inbox SET amounts=amounts #- '{0,unexpected}' WHERE source<>'tax';
        ALTER TABLE cost.settlement_inbox ENABLE TRIGGER immutable_fact;
        CREATE FUNCTION cost.skip_legacy_source() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
        CREATE TRIGGER skip_legacy_source BEFORE UPDATE ON cost.settlement_inbox FOR EACH ROW WHEN (OLD.source='contribution') EXECUTE FUNCTION cost.skip_legacy_source()`)
	must(t, err)
	checkFailure("cost.settlement_inbox.amounts=1")
	if prior(old) != want {
		t.Fatal("漏迁一份来源后旧库内容有变化")
	}
	_, err = pool.Exec(ctx, "DROP TRIGGER skip_legacy_source ON cost.settlement_inbox; DROP FUNCTION cost.skip_legacy_source()")
	must(t, err)
	for i := 1; i <= 2; i++ {
		if out, err := migrate(); err != nil {
			t.Fatalf("正式 upgrader 第 %d 次: %v %s", i, err, out)
		}
		got := prior("SELECT instance_id,source,event_id,result_id,source_revision,cost.received_amounts(instance_id,source,event_id) amounts FROM cost.settlement_inbox")
		if got != want {
			t.Fatal("来源、顺序、金额或空值形态变化")
		}
	}
	_, err = pool.Exec(ctx, `INSERT INTO cost.settlement_amount(instance_id,source,event_id,position,member_count,assignment_id,payer_id,item,cents)
        VALUES($1,'payroll',$2,3,3,$3,$4,'BASIC',1)`, inst, event, first["assignmentId"], first["payerId"])
	if err == nil {
		t.Fatal("已封存来源仍允许追加一行")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE payment.receipt_line RENAME credited_cents TO missing_amount")
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("缺少原回执累计到账金额时仍允许启动")
	}

}
