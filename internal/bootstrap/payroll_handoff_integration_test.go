//go:build integration

package bootstrap_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgconn"
)

// Both contenders are real commands, with separate authorized sessions.
// The trigger holds the first writer immediately after the batch insert.
// The second must resume on a fresh snapshot after commit or rollback.
func TestPayrollOpeningHandoff(t *testing.T) {
	for i := 0; i < 12; i++ {
		month := 6 + i%3
		first := []string{"opening", "seal"}[i/3%2]
		finish := []string{"commit", "rollback"}[i/6]
		t.Run(fmt.Sprintf("%s/%s/%02d", first, finish, month), func(t *testing.T) { runRegularPayrollJoint(t, jointHandoff+regularJointSample(i)) })
	}
}

func handoff321(x *payrollCase, sample regularJointSample, person, payer, period, candidate, revision string, sealCred, openCred f.Credentials, denyForecast func()) {
	t, db := x.t, x.f
	t.Helper()
	i := int(sample - jointHandoff)
	month := fmt.Sprintf("2025-%02d", 6+i%3)
	first := []string{"opening", "seal"}[i/3%2]
	abort := i >= 6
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
	go func() { ca <- a() }()
	pid := tx.Conn().PgConn().PID()
	waitForBlockedTransaction(t, db, pid)
	var writer uint32
	must(t, db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", pid).Scan(&writer))
	go func() { cb <- b() }()
	waitForBlockedTransaction(t, db, writer)
	must(t, tx.Rollback(db.ctx))
	one, two := <-ca, <-cb
	db.exec("DROP TRIGGER hold_handoff ON payroll.balance_batch")
	db.exec("DROP FUNCTION payroll.hold_handoff()")
	conflict := func(v answer) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(v.err, &fault) || fault.Code != "M10_CONFLICT" || v.id != "" {
			t.Fatal("expected handoff conflict", v.id, v.err)
		}
	}
	if abort {
		var cause *pgconn.PgError
		if !errors.As(one.err, &cause) || cause.Message != "handoff rollback" || one.id != "" {
			t.Fatal("expected injected abort", one.err)
		}
		must(t, two.err)
		if db.scalar("SELECT count(*) FROM payroll.balance_batch") != 1 {
			t.Fatal("rollback leaked")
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
	wantOpening, wantSeal := 0, 0
	if opened.err == nil {
		wantOpening = 1
	}
	if sealed.err == nil {
		wantSeal = 1
	}
	before := facts()
	if wantSeal == 0 {
		for table, count := range before {
			switch table {
			case "payroll.regular_receipt", "payroll.balance_batch", "payroll.balance_entry":
				continue
			}
			if count != baseline[table] {
				t.Fatal("seal rolled back incompletely", table, count, baseline[table])
			}
		}
	}
	if before["payroll.balance_batch"] != wantSeal+wantOpening || before["payroll.sealed_result"] != wantSeal || before["tax.promise"] != wantSeal {
		t.Fatal("partial handoff", before)
	}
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
	t.Log(month, first, "abort", abort, "open", openID, opened.id, "seal", sealID, sealed.id, before)
}
