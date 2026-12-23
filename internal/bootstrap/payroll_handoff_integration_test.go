//go:build integration

package bootstrap_test

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type openingRace321 struct {
	month, first   string
	abort, checked bool
}

// Both contenders are real commands, with separate authorized sessions.
// The trigger holds the first writer immediately after the batch insert.
// The second must resume on a fresh snapshot after commit or rollback.
func TestPayrollOpeningHandoff(t *testing.T) {
	for i := 0; i < 12; i++ {
		month := 6 + i%3
		first := []string{"opening", "seal"}[i/3%2]
		finish := []string{"commit", "rollback"}[i/6]
		t.Run(fmt.Sprintf("%s/%s/%02d", first, finish, month), func(t *testing.T) {
			race := &openingRace321{month: fmt.Sprintf("2025-%02d", month), first: first, abort: finish == "rollback"}
			runRegularEmployer(t, jointHandoff, jointPayrollNamed(t, "甲常规净薪"), nil, race)
			if !race.checked {
				t.Fatal("期初与封存竞办没有完成核对")
			}
		})
	}
}

func handoff321(x *payrollCase, race *openingRace321, person, payer, period, candidate, revision string, sealCred, openCred f.Credentials, denyForecast func()) {
	t, db := x.t, x.f
	t.Helper()
	month, first, abort := race.month, race.first, race.abort
	store := db.runtime.Payroll.(*paydb.Store)
	sealID, openID := f.NewID(), f.NewID()
	cmd := p.OpeningBalanceCommand{Person: person, Payer: payer, Month: month, Action: "opening", Source: f.NewID(), Lines: []p.OpeningBalanceLine{{Revision: revision, Member: "GROSS", SourceLine: "PAY-" + month, Amount: 800000}}}
	type answer struct {
		id  string
		err error
	}
	open := func() answer {
		v, err := store.OpenBalance(db.ctx, openCred, openID, cmd)
		if err != nil && !reflect.DeepEqual(v, p.OpeningBalance{}) {
			return answer{"", errors.New("opening leaked")}
		}
		return answer{v.ID, err}
	}
	seal := func() answer {
		v, err := store.SettlementAction(db.ctx, sealCred, x.id, "confirm", sealID, p.SettlementCommand{Period: period, Candidate: candidate})
		if err != nil && !reflect.DeepEqual(v, p.Settlement{}) {
			return answer{"", errors.New("seal leaked")}
		}
		return answer{v.ID, err}
	}
	a, b := open, seal
	if first == "seal" {
		a, b = b, a
	}
	facts := func() map[string]int {
		out := map[string]int{}
		for _, table := range []string{"payroll.sealed_result", "payroll.settlement_outbox", "payroll.payable", "payroll.settlement_receipt", "payroll.regular_receipt", "payroll.balance_batch", "payroll.balance_entry", "payroll.regular_allocation", "tax.promise", "tax.commitment", "contribution.deduction", "tax.ledger_entry", "contribution.collection"} {
			out[table] = db.scalar("SELECT count(*) FROM " + table)
		}
		return out
	}
	baseline := facts()
	tx, err := db.admin.Begin(db.ctx)
	must(t, err)
	defer tx.Rollback(db.ctx)
	_, err = tx.Exec(db.ctx, "SELECT pg_advisory_xact_lock(321,523)")
	must(t, err)
	fail := ""
	if abort {
		fail = "RAISE EXCEPTION 'handoff rollback';"
	}
	db.exec(fmt.Sprintf(`CREATE FUNCTION payroll.hold_handoff() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.kind='%s' THEN PERFORM pg_advisory_xact_lock(321,523); %s END IF; RETURN NEW; END $$`, first, fail))
	db.exec("CREATE TRIGGER hold_handoff AFTER INSERT ON payroll.balance_batch FOR EACH ROW EXECUTE FUNCTION payroll.hold_handoff()")
	ca, cb := make(chan answer, 1), make(chan answer, 1)
	// Observe actual backend waits. Return the business refusal immediately
	// if a request stops before it queues. Time spent reaching a lock is not
	// a substitute for proof of contention.
	wait := func(blocker uint32, stage string, done <-chan answer) uint32 {
		t.Helper()
		start := time.Now()
		for time.Since(start) < 30*time.Second {
			var pid uint32
			err := db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid))", blocker).Scan(&pid)
			if err == nil {
				t.Log("期初与封存", month, first, stage, pid, "等待", blocker, "到达用时", time.Since(start))
				return pid
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatal(err)
			}
			select {
			case got := <-done:
				t.Fatalf("%s %s %s early response %s %v", month, first, stage, got.id, got.err)
			case <-time.After(15 * time.Millisecond):
			}
		}
		t.Fatal(month, first, stage, "未观测到实际等待")
		return 0
	}
	var workers sync.WaitGroup
	clean := sync.OnceFunc(func() {
		_ = tx.Rollback(db.ctx)
		workers.Wait()
		db.exec("DROP TRIGGER hold_handoff ON payroll.balance_batch")
		db.exec("DROP FUNCTION payroll.hold_handoff()")
	})
	defer clean()
	workers.Add(1)
	go func() { defer workers.Done(); ca <- a() }()
	writer := wait(tx.Conn().PgConn().PID(), "先手写入", ca)
	workers.Add(1)
	go func() { defer workers.Done(); cb <- b() }()
	waiter := wait(writer, "后手竞争", cb)
	key := "payroll/balance/" + db.instance + "/" + person + "/" + payer
	// The first writer has reached the trigger. Only the second one
	// should be waiting for this exact person's balance at this payer.
	var held, waiting, trigger bool
	err = tx.QueryRow(db.ctx, `WITH locks AS (
 SELECT pid,granted,classid,objid,objsubid FROM pg_locks
 WHERE locktype='advisory' AND pid IN ($1,$2) AND mode='ExclusiveLock'
), balance AS (
 SELECT pid,granted FROM locks WHERE objsubid=1
 AND classid::bigint=(hashtextextended($3,0)>>32 & 4294967295)
 AND objid::bigint=(hashtextextended($3,0) & 4294967295)
)
SELECT EXISTS(SELECT FROM balance WHERE pid=$1 AND granted),
 EXISTS(SELECT FROM balance WHERE pid=$2 AND NOT granted),
 EXISTS(SELECT FROM locks WHERE pid=$1 AND NOT granted AND objsubid=2 AND classid=321 AND objid=523)`, writer, waiter, key).Scan(&held, &waiting, &trigger)
	must(t, err)
	if !held || !waiting || !trigger {
		t.Fatal(month, first, "累计争用键不符", held, waiting, trigger)
	}
	t.Log(month, first, "已核本人及承担单位累计锁，前手已持，后手等待，前手等待写入触发器")
	must(t, tx.Rollback(db.ctx))
	one, two := <-ca, <-cb
	clean()
	conflict := func(v answer) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(v.err, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || v.id != "" {
			t.Fatal("expected handoff conflict", v.id, v.err)
		}
	}
	verify := func(opened, sealed answer, wantOpen, wantSeal int) map[string]int {
		t.Helper()
		after := facts()
		delta := map[string]int{
			"payroll.balance_batch": wantOpen + wantSeal, "payroll.balance_entry": wantOpen + 12*wantSeal,
			"payroll.regular_receipt": wantOpen, "payroll.sealed_result": wantSeal, "payroll.settlement_outbox": wantSeal,
			"payroll.settlement_receipt": wantSeal, "payroll.payable": 2 * wantSeal, "payroll.regular_allocation": 4 * wantSeal,
			"tax.promise": wantSeal, "tax.commitment": wantSeal, "contribution.deduction": wantSeal, "contribution.collection": 4 * wantSeal,
		}
		for table, n := range after {
			if n-baseline[table] != delta[table] {
				t.Fatal("期初与封存增量不符", table, n-baseline[table], delta[table])
			}
		}
		if db.scalar("SELECT count(*) FROM payroll.regular_receipt WHERE request_id=$1", openID) != wantOpen ||
			db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", sealID) != wantSeal {
			t.Fatal("原号回执不符")
		}
		if wantOpen == 1 && (!f.ValidID(opened.id) || db.scalar(`SELECT count(*) FROM payroll.balance_batch b JOIN payroll.balance_entry e ON (e.instance_id,e.batch_id)=(b.instance_id,b.id)
 JOIN payroll.regular_receipt r ON (r.instance_id,r.subject_id,r.original_id)=(b.instance_id,b.subject_id,b.id)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.month=$4 AND b.source_id=$5 AND b.kind='opening' AND b.id=$6
 AND r.request_id=$7 AND r.kind='openingBalance' AND e.definition_revision=$8 AND e.source_line=$9 AND e.member='GROSS' AND e.cents=800000`, db.instance, person, payer, month+"-01", cmd.Source, opened.id, openID, revision, "PAY-"+month) != 1) {
			t.Fatal("期初人、承担单位、原号、批次或金额不符")
		}
		if wantSeal == 1 && (!f.ValidID(sealed.id) || db.scalar(`SELECT coalesce(sum(e.cents),0) FROM payroll.balance_batch b JOIN payroll.balance_entry e ON (e.instance_id,e.batch_id)=(b.instance_id,b.id)
 JOIN payroll.settlement_receipt r ON (r.instance_id,r.subject_id,r.sealed_response)=(b.instance_id,b.subject_id,b.source_id)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.month='2025-07-01' AND b.kind='seal' AND b.source_id=$4
 AND r.request_id=$5 AND e.definition_revision=$6 AND e.member='GROSS'`, db.instance, person, payer, sealed.id, sealID, revision) != 2000000 ||
			db.scalar("SELECT count(*) FROM payroll.regular_allocation WHERE result_id=$1", sealed.id) != 4 ||
			db.scalar("SELECT sum(cents) FROM payroll.regular_allocation WHERE result_id=$1", sealed.id) != 155000) {
			t.Fatal("封存人、承担单位、原号、批次、金额或四项分配不符")
		}
		return after
	}
	if abort {
		var cause *pgconn.PgError
		if !errors.As(one.err, &cause) || cause.Message != "handoff rollback" || one.id != "" {
			t.Fatal("expected injected abort", one.err)
		}
		must(t, two.err)
		if first == "seal" {
			verify(two, one, 1, 0)
		} else {
			verify(one, two, 0, 1)
		}
		one = a()
	}
	if abort {
		one, two = two, one
	}
	must(t, one.err)
	if month == "2025-06" {
		must(t, two.err)
	} else {
		conflict(two)
	}
	opened, sealed := one, two
	if (first == "seal") != abort {
		opened, sealed = two, one
	}
	wantOpening, wantSeal := 1, 1
	if month != "2025-06" {
		if (first == "seal") != abort {
			wantOpening = 0
		} else {
			wantSeal = 0
		}
	}
	before := verify(opened, sealed, wantOpening, wantSeal)
	for _, c := range []struct {
		fn func() answer
		v  answer
	}{{open, opened}, {seal, sealed}} {
		replay := c.fn()
		if c.v.err != nil {
			conflict(replay)
		} else if replay.err != nil || replay.id != c.v.id || !f.ValidID(replay.id) {
			t.Fatal("replay", c.v.id, replay.id, replay.err)
		}
	}
	if wantSeal == 0 {
		denyForecast()
	}
	if !reflect.DeepEqual(before, facts()) {
		t.Fatal("handoff changed on retry", before, facts())
	}
	race.checked = true
	t.Log(month, first, "abort", abort, "open", openID, opened.id, "seal", sealID, sealed.id, before)
}
