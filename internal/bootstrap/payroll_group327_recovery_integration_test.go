//go:build integration && accesscapacity

package bootstrap_test

import (
	"maps"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func (s *sources331) assertEmpty327(t *testing.T) {
	t.Helper()
	db := s.primary.f
	for _, table := range []string{"payroll.regular_seal", "payroll.regular_candidate", "payroll.regular_allocation", "payroll.balance_batch", "payroll.balance_entry", "tax.promise_payee", "contribution.adoption_line", "contribution.regular_adoption", "payroll.group_seal", "payroll.group_seal_member", "payroll.settlement_candidate", "payroll.sealed_result", "payroll.payable", "payroll.settlement_outbox", "tax.promise", "tax.commitment", "tax.settlement_outbox", "contribution.deduction", "contribution.collection", "contribution.settlement_outbox"} {
		if db.scalar("SELECT count(*) FROM "+table) != 0 {
			t.Fatal("中止后有部分入账", table)
		}
	}
}
func (s *sources331) interrupt327(t *testing.T, cmd planBody, key string) {
	db := s.primary.f
	// Block the final member insert, after individual entries were posted.
	db.exec(`CREATE FUNCTION payroll.pause327() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN PERFORM pg_advisory_xact_lock(327,334); RETURN NEW; END $$;
 CREATE TRIGGER pause327 BEFORE INSERT ON payroll.group_seal_member FOR EACH STATEMENT EXECUTE FUNCTION payroll.pause327()`)
	for _, fault := range []string{"pg_cancel_backend", "pg_terminate_backend"} {
		gate, e := db.admin.Begin(db.ctx)
		must(t, e)
		defer gate.Rollback(db.ctx)
		_, e = gate.Exec(db.ctx, "SELECT pg_advisory_xact_lock(327,334)")
		must(t, e)
		done := sendSeal327(s.actor, cmd, key)
		pid := waitSeal327(t, db, gate, 1)
		var signaled bool
		must(t, db.admin.QueryRow(db.ctx, "SELECT "+fault+"($1)", pid).Scan(&signaled))
		if !signaled {
			t.Fatal("未中止本次封存")
		}
		r := <-done
		must(t, gate.Commit(db.ctx))
		must(t, r.err)
		t.Logf("interrupted327 %s pid=%d status=%d code=%v elapsed=%s", fault, pid, r.status, r.body["code"], r.duration)
		if r.status != 503 {
			t.Fatal("未报告封存失败", r.status)
		}
		s.assertEmpty327(t)
		lookup := maps.Clone(cmd)
		lookup["receiptOnly"] = true
		s.actor.call("POST", groupSeal334, lookup, key, 404)
	}
	db.exec("DROP TRIGGER pause327 ON payroll.group_seal_member; DROP FUNCTION payroll.pause327()")
}

// Correct the wage after a real request has entered the seal transaction
// and before the group clock and source checks. The corrected gross is the
// original amount but requires a new adoption for the affected employee.
func (s *sources331) correctInFlight327(t *testing.T, in, cmd planBody, before map[string]string) (planBody, map[string]string) {
	db := s.primary.f
	gate, err := db.admin.Begin(db.ctx)
	must(t, err)
	defer gate.Rollback(db.ctx)
	must(t, dbtx.Lock(dbtx.With(db.ctx, gate), "payroll/group-run/"+db.instance+"/"+s.primary.sample.entity+"/"+s.primary.group["id"].(string)+"/"+s.period))
	key := f.NewID()
	pending := sendSeal327(s.actor, cmd, key)
	waitSeal327(t, db, gate, 1)
	member := s.staff[1]
	change := member.award("ADJUST", "2025-07-01", "20100", nil)
	member.award("CORRECT", "2025-07-01", "20000", change)
	must(t, gate.Commit(db.ctx))
	r := <-pending
	must(t, r.err)
	if r.status != 409 {
		t.Fatal("在途封存未拒绝已更正的工资依据", r.status)
	}
	s.assertEmpty327(t)
	lookup := maps.Clone(cmd)
	lookup["receiptOnly"] = true
	s.actor.call("POST", groupSeal334, lookup, key, 404)
	task := s.actor.call("POST", groupTasks331, s.impact(in, 1), f.NewID(), 200)
	if task["processing"] != float64(1) || task["calculated"] != float64(len(s.staff)-1) {
		t.Fatal("更正后未按受影响的人重算")
	}
	s.finish331(in, task)
	after := s.checkAmounts(t, s.actor, in, nil)
	for person, attempt := range before {
		if (after[person] != attempt) != (person == member.sample.person) {
			t.Fatal("错误更换了原件或漏算受影响人员")
		}
	}
	t.Log("封存等待期间工资依据已更正，旧件 409 且未入账，仅一人采用新原件")
	return s.reviewSeal(t, in, true), after
}
