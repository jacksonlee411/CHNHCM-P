//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type payDayProbe struct {
	*fixture
	public.PayPeriodMatcher
}

func (p payDayProbe) check(tx pgx.Tx, id string, span f.Period, want bool) {
	p.t.Helper()
	got, err := p.HasActivePayDay(dbtx.With(p.ctx, tx), id, span)
	must(p.t, err)
	if got != want {
		p.t.Fatalf("%s in %v: got %t, want %t", id, span, got, want)
	}
}

func (p payDayProbe) reject(ctx context.Context, id string, span f.Period, conflict bool) {
	p.t.Helper()
	got, err := p.HasActivePayDay(ctx, id, span)
	var fault *f.Fault
	changed := errors.As(err, &fault) && fault.Status == 409 && fault.Code == "ASSIGNMENT_CHANGED"
	if got || err == nil || changed != conflict {
		p.t.Fatalf("expected failure (conflict=%t), got %t, %v", conflict, got, err)
	}
}

func (p payDayProbe) begin() pgx.Tx {
	p.t.Helper()
	tx, err := p.runtime.Pool.Begin(p.ctx)
	must(p.t, err)
	p.t.Cleanup(func() { tx.Rollback(p.ctx) })
	return tx
}

// Drive an actual M04 command and observe the blocked backend before releasing
// the other transaction. A fast response cannot count as lock contention.
func (p payDayProbe) publish(b *browser, path string, input orderInput, blocker pgx.Tx) func() {
	p.t.Helper()
	done := make(chan int, 1)
	go func() {
		status, _, _ := b.response("POST", path, input, f.NewID())
		done <- status
	}()
	waitForBlockedTransaction(p.t, p.fixture, blocker.Conn().PgConn().PID())
	return func() {
		p.t.Helper()
		must(p.t, blocker.Commit(p.ctx))
		if status := <-done; status != 200 {
			p.t.Fatalf("publication failed after release: %d", status)
		}
	}
}

func TestHasActivePayDay321(t *testing.T) {
	x := newOrderFixture(t, "secondary", "transfer")
	life := lifecycleSample{x.assignmentFixture}
	db, b := x.h.f, x.h.b
	p := payDayProbe{db, &staffdb.Store{Instance: db.instance}}
	ctx := db.ctx
	month := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	late := f.Period{From: "2027-04-16", Until: month.Until}
	side := life.post(x.main, "additional-assignments", "2027-04-10", orderInput{
		"from": "2027-04-10", "department": x.dep, "job": x.job, "parallel": false, "notice": "四月十日起兼任",
	}, 200)["assignment"].(string)

	p.reject(ctx, side, month, false)
	tx := p.begin()
	bound := dbtx.With(ctx, tx)
	for _, span := range []f.Period{{}, {From: month.From}, {From: "2027-04-31", Until: month.Until},
		{From: late.From, Until: late.From}, {From: late.From, Until: month.From}} {
		p.reject(bound, side, span, false)
	}
	for _, id := range []string{"", side[:35], f.NewID()} {
		p.reject(bound, id, month, false)
	}
	foreign := payDayProbe{db, &staffdb.Store{Instance: f.NewID()}}
	foreign.reject(bound, side, month, false)
	p.check(tx, side, late, true)
	must(t, tx.Commit(ctx))
	p.reject(bound, side, month, false)

	// Both results must fence a publisher, without any advisory person lock.
	for i, span := range []f.Period{month, {From: "2027-03-01", Until: month.From}} {
		day := []string{"2027-04-10", "2027-04-20"}[i]
		before := x.view(x.main, day)["sourceVersion"]
		reader := p.begin()
		p.check(reader, x.main, span, i == 0)
		var count int
		must(t, reader.QueryRow(ctx, "SELECT count(*) FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='advisory'").Scan(&count))
		if count != 0 {
			t.Fatal("unexpected advisory lock")
		}
		release := p.publish(b, "/api/v1/assignments/"+x.main+"/location-changes", orderInput{
			"expectedSourceVersion": before, "businessDate": day, "location": x.locations[i+1],
		}, reader)
		p.check(reader, x.main, span, i == 0)
		release()
		after := x.view(x.main, day)["sourceVersion"]
		if before == after {
			t.Fatal("publisher did not advance the head")
		}
		t.Logf("判定 %t 先持锁，人员咨询锁 0，地点发布等至提交，%s -> %s", i == 0, before, after)
	}

	before := x.view(side, late.From)["sourceVersion"].(string)
	p.exitFirst(b, side, before, late)
	ended := x.view(side, late.From)["sourceVersion"]
	if before == ended || life.view(side, late.From, before)["state"] == nil {
		t.Fatal("prior open term missing")
	}
	// Change the exit's department retroactively. The new exit revision must
	// still use the same first inactive day.
	life.post(side, "transfers", "2027-04-12", orderInput{
		"businessDate": "2027-04-12", "department": x.department("E321"), "job": x.job, "notice": "追溯调动", "insert": true,
	}, 200)
	current := x.view(side, late.From)
	if current["sourceVersion"] == ended || current["until"] != late.From || current["state"] != nil {
		t.Fatal("retroactive change lost the exit")
	}
	verify := p.begin()
	p.check(verify, x.main, month, true)
	p.check(verify, side, month, true)
	p.check(verify, side, late, false)
	for _, c := range []struct {
		from, until string
		want        bool
	}{
		{"2027-04-09", "2027-04-10", false}, {"2027-04-10", "2027-04-11", true},
		{"2027-04-15", "2027-04-16", true}, {"2027-04-16", "2027-04-17", false},
	} {
		p.check(verify, side, f.Period{From: c.from, Until: c.until}, c.want)
	}
	must(t, verify.Commit(ctx))
	t.Logf("主岗 %s 兼岗 %s，起任 %s，结束 %s，追溯 %s，4 月 9/10/15/16 否、真、真、否", x.main, side, before, ended, current["sourceVersion"])

	// Cancellation is allowed only before arrival on the database's Shanghai
	// clock. Keep this sample beyond both today and the fixture's policy start.
	var future f.Period
	must(t, db.admin.QueryRow(ctx, `SELECT arrival::text, (arrival+1)::text
		FROM (SELECT greatest((clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date, $1::date)+2 AS arrival) d`,
		month.From).Scan(&future.From, &future.Until))
	person := b.call("POST", "/api/v1/persons", orderInput{
		"submissionId": f.NewID(), "name": "撤销入职对照",
		"primaryDocument": orderInput{"kind": "passport", "number": f.NewID()},
	}, "", 200)["id"]
	hire := b.call("POST", "/api/v1/hires", orderInput{
		"person": person, "employer": x.entity, "department": x.dep, "job": x.job,
		"arrival": future.From, "notice": "拟到岗任用",
	}, f.NewID(), 200)
	cancelled := hire["assignment"].(string)
	pre := p.begin()
	p.check(pre, cancelled, future, true)
	must(t, pre.Commit(ctx))
	b.call("POST", employmentActionPath(hire["action"].(string), "")+"/cancel", orderInput{
		"revision": hire["revision"], "reason": "到岗前撤销任用",
	}, f.NewID(), 200)
	post := p.begin()
	p.check(post, cancelled, future, false)
	must(t, post.Commit(ctx))
	t.Logf("拟到岗 %s，取消任职 %s 由真转否", future.From, cancelled)
	p.gapsAndMissing(x.main, side, month)
}

// Pause the real exit after its head update, before commit. A NOWAIT failure
// must abort earlier work in the caller transaction, even if it tries to commit.
func (p payDayProbe) exitFirst(b *browser, side, version string, late f.Period) {
	t, ctx := p.t, p.ctx
	p.exec(`CREATE TABLE public.pay_day_marker (n int);
		GRANT INSERT ON public.pay_day_marker TO chnhcm_app;
		CREATE FUNCTION staffing.hold_pay_day() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_xact_lock(321017); RETURN NEW; END $$;
		CREATE TRIGGER hold_pay_day AFTER UPDATE ON staffing.assignment_head FOR EACH ROW EXECUTE FUNCTION staffing.hold_pay_day()`)
	defer p.exec("DROP TRIGGER hold_pay_day ON staffing.assignment_head; DROP FUNCTION staffing.hold_pay_day(); DROP TABLE public.pay_day_marker")
	stale, err := p.runtime.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	must(t, err)
	defer stale.Rollback(ctx)
	_, err = stale.Exec(ctx, "SELECT 1")
	must(t, err)
	gate, err := p.admin.Begin(ctx)
	must(t, err)
	defer gate.Rollback(ctx)
	_, err = gate.Exec(ctx, "SELECT pg_advisory_xact_lock(321017)")
	must(t, err)
	release := p.publish(b, "/api/v1/assignments/"+side+"/end", orderInput{
		"expectedSourceVersion": version, "date": late.From, "meaning": "first-inactive", "notice": "兼任至十五日",
	}, gate)
	racing := p.begin()
	_, err = racing.Exec(ctx, "INSERT INTO public.pay_day_marker VALUES(1)")
	must(t, err)
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p.reject(dbtx.With(short, racing), side, late, true)
	if !errors.Is(racing.Commit(ctx), pgx.ErrTxCommitRollback) || p.scalar("SELECT count(*) FROM public.pay_day_marker") != 0 {
		t.Fatal("lock conflict did not roll back the caller's earlier work")
	}
	release()
	p.reject(dbtx.With(ctx, stale), side, late, true)
	must(t, stale.Rollback(ctx))
	retry := p.begin()
	p.check(retry, side, late, false)
	must(t, retry.Commit(ctx))
	t.Log("结束办理先更新，抢锁及旧快照均 409 ASSIGNMENT_CHANGED，先前写入零留存，新事务下半月为否")
}

// Fault injection is confined to a rolled-back transaction in this disposable
// database. The normal writer publishes continuous placements and seals them.
func (p payDayProbe) gapsAndMissing(main, side string, month f.Period) {
	t, ctx := p.t, p.ctx
	tx, err := p.admin.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	bound := dbtx.With(ctx, tx)
	change := func(sql string, id string, count int64) {
		t.Helper()
		result, err := tx.Exec(ctx, sql, p.instance, id)
		must(t, err)
		if result.RowsAffected() != count {
			t.Fatalf("fixture rows %d, want %d", result.RowsAffected(), count)
		}
	}
	_, err = tx.Exec(ctx, `ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact;
		ALTER TABLE staffing.assignment_member DISABLE TRIGGER immutable_fact`)
	must(t, err)
	const remove = `DELETE FROM staffing.assignment_segment s USING staffing.assignment_head h
		WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
		AND h.instance_id=$1 AND h.assignment_id=$2`
	change(remove+" AND lower(s.period)='2027-04-10'", main, 1)
	p.check(tx, main, month, true)
	p.check(tx, main, f.Period{From: month.From, Until: "2027-04-10"}, true)
	p.check(tx, main, f.Period{From: "2027-04-10", Until: "2027-04-20"}, false)
	p.check(tx, main, f.Period{From: "2027-04-20", Until: month.Until}, true)
	change(remove, main, 2)
	p.reject(bound, main, month, false)

	// A placement that extends past the exit cannot extend the term.
	change(`UPDATE staffing.assignment_segment s SET period=daterange(lower(s.period),NULL,'[)')
		FROM staffing.assignment_head h WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
		AND h.instance_id=$1 AND h.assignment_id=$2 AND upper(s.period)='2027-04-16'`, side, 1)
	p.check(tx, side, f.Period{From: "2027-04-16", Until: month.Until}, false)
	change(`DELETE FROM staffing.assignment_member m USING staffing.assignment_head h, staffing.employment_action a
		WHERE (m.instance_id,m.assignment_id,m.version)=(h.instance_id,h.assignment_id,h.version)
		AND h.instance_id=$1 AND h.assignment_id=$2 AND (a.instance_id,a.id)=(m.instance_id,m.action_id)
		AND a.kind='AdditionalAssignment'`, side, 1)
	terms, err := p.runtime.Hires.(*staffdb.Store).GrantTerms(bound, "enterprise", p.instance, side, "2027-04-12", true)
	must(t, err)
	if len(terms) != 1 || !terms[0].MissingPlacement || terms[0].Department == "" {
		t.Fatal("缺起任成员但有安置的任职不应通过管理核对")
	}
	p.reject(bound, side, month, false)
	must(t, tx.Rollback(ctx))
	fresh := p.begin()
	p.check(fresh, main, f.Period{From: "2027-04-10", Until: "2027-04-20"}, true)
	p.check(fresh, side, month, true)
	must(t, fresh.Commit(ctx))
	t.Log("首尾在岗中间空、越界延伸、缺段与缺起任成员核毕，注入已回滚并重读")
}
