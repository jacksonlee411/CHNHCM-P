//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
)

// A disposable fixture simulates the exact predecessor. Interrupt the
// real upgrader after the index DDL, before Goose can record success.
func TestAssignmentIndex327(t *testing.T) {
	x := jointPayrollNamed(t, "合成任职")
	x.hire326(1)
	h := x.f
	snapshot := func() string {
		var value string
		must(t, h.admin.QueryRow(h.ctx, `SELECT string_agg(row(t.*,h.version)::text,',' ORDER BY t.instance_id,t.id)
   FROM staffing.assignment t JOIN staffing.assignment_head h ON (h.instance_id,h.assignment_id)=(t.instance_id,t.id)`).Scan(&value))
		return value
	}
	before := snapshot()
	h.exec(beforeGroup328 + "DROP INDEX staffing.assignment_by_person; DELETE FROM public.goose_db_version WHERE version_id=164")
	reject := func() {
		if bootstrap.CheckCurrentStorage(h.ctx, h.admin) == nil || h.runtime.Ready(h.ctx) == nil {
			t.Fatal("当前程序放行上版任职库")
		}
		if r, e := bootstrap.Open(h.ctx, h.admin.Config().ConnString(), h.instance); e == nil {
			r.Close()
			t.Fatal("当前服务可打开上版任职库")
		}
	}
	reject()
	h.exec(`CREATE FUNCTION public.stop_person_index327() RETURNS event_trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF EXISTS(SELECT FROM pg_event_trigger_ddl_commands() WHERE object_identity='staffing.assignment_by_person')
 THEN RAISE EXCEPTION 'block person index 327'; END IF;
 END $$;
 CREATE EVENT TRIGGER stop_person_index327 ON ddl_command_end WHEN TAG IN ('CREATE INDEX') EXECUTE FUNCTION public.stop_person_index327()`)
	if e := bootstrap.Migrate(h.ctx, h.admin, migrations.Files); e == nil || !strings.Contains(e.Error(), "block person index 327") {
		t.Fatal("未在建立任职索引后中断", e)
	}
	h.exec("DROP EVENT TRIGGER stop_person_index327; DROP FUNCTION public.stop_person_index327()")
	if before != snapshot() || h.scalar("SELECT count(*) FROM public.goose_db_version WHERE version_id=163 AND is_applied") != 1 || h.scalar("SELECT count(*) FROM public.goose_db_version WHERE version_id>=164 OR to_regclass('staffing.assignment_by_person') IS NOT NULL") != 0 {
		t.Fatal("任职索引中断后未回到 00163")
	}
	reject()
	for range 2 {
		at := time.Now()
		must(t, bootstrap.Migrate(h.ctx, h.admin, migrations.Files))
		elapsed := time.Since(at)
		must(t, h.runtime.Ready(h.ctx))
		if before != snapshot() || h.scalar("SELECT count(*) FROM public.goose_db_version WHERE version_id=164 AND is_applied") != 1 || h.scalar("SELECT count(*) FROM pg_class s JOIN pg_class i ON s.relowner=i.relowner WHERE s.oid='staffing.assignment'::regclass AND i.oid='staffing.assignment_by_person'::regclass") != 1 {
			t.Fatal("任职记录、版本或所有权不符")
		}
		t.Log("任职数、迁移用时、索引字节", h.scalar("SELECT count(*) FROM staffing.assignment"), elapsed, h.scalar("SELECT pg_relation_size('staffing.assignment_by_person')"))
	}
}
