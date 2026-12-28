//go:build integration

package bootstrap_test

import (
	"maps"
	"os"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// A different principal with a different session and independently issued
// duties. Neither clerk can grant themselves a wage or a tax permission.
func (s *sources331) otherClerk334() *sources331 {
	m := s.management
	password := f.NewID()
	subject := m.create("other334", m.instance, password)
	other := *s
	batch := *s.batch331
	other.batch331 = &batch
	other.actor = m.login("other334", password)
	clerk := &queryManager{managementFixture: m, account: subject, clerk: other.actor, enterprise: s.manager.enterprise}
	other.manager = clerk
	ent := a.Definition{TargetKind: "enterprise", TargetID: clerk.enterprise}
	firstIssue(m, subject, firstRole(ent, "legalentity.read", "name", ""), nil)
	firstIssue(m, subject, firstRole(ent, "legalpurpose.check", "rule", ""), nil)
	clerk.issue326(clerk.payrollRole("乙工资核对", "payroll.read"), s.primary.group)
	clerk.issue326(s.runRole, s.primary.group)
	other.addSeal()
	other.grantStaff(0)
	for _, account := range s.accounts {
		s.grant(subject, "contribution_account_all", account.ID, "contribution.read", "contributionBasis contributionEmployerAmount", "")
	}
	s.grant(subject, "tax_withholding_all", s.registration.Scope, "tax.read", "taxBasis", "")
	return &other
}

func TestGroupConflict334(t *testing.T) {
	var first string
	var s *sources331
	var in planBody
	if os.Getenv("CHNHCM_GROUP_REPAIR_CONFLICT") == "100" {
		s, in = repairOne332(t, 100, func(current *sources331, args planBody) {
			first = current.addSeal()
			attempt := current.reviewSeal(t, args, false)
			current.actor.call("POST", groupSeal334, attempt, f.NewID(), 409)
			for _, table := range []string{"payroll.group_seal", "payroll.group_seal_member", "payroll.settlement_candidate", "payroll.regular_candidate", "payroll.sealed_result", "payroll.regular_seal", "payroll.balance_batch", "payroll.settlement_outbox", "tax.promise", "tax.promise_payee", "tax.commitment", "tax.settlement_outbox", "contribution.deduction", "contribution.regular_adoption", "contribution.settlement_outbox"} {
				if current.primary.f.scalar("SELECT count(*) FROM "+table) != 0 {
					t.Fatal("待补人员阻止封存时产生了个人或整组原件", table)
				}
			}
			t.Log("有封存权时 99 人已算 1 人待补，强行提交 409，个人候选、正式工资和税费累计均为零")
		})
		s.actor.client.Timeout = 2 * time.Minute
		s.compareAll(t, in)
	} else {
		v := roster331(t, 2)

		s = v.setup()
		v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
		for _, member := range v.staff {
			s.enroll(member)
			s.opening(member)
		}
		in = v.freeze()
		v.finish331(in, v.step(in, nil, "start"))

	}
	v := s.batch331
	x := s.primary
	db := x.f
	size := len(v.staff)
	if first == "" {
		first = s.addSeal()
	}
	cmd := s.reviewSeal(t, in, true)
	other := s.otherClerk334()
	another := other.reviewSeal(t, in, true)
	if !maps.Equal(cmd, another) || other.actor.subject == s.actor.subject {
		t.Fatal("两名封存经办人未核对同一份完整结果")
	}
	// The transaction has already built a group header by the time it writes
	// a person. A late failure in any ledger must also roll back that receipt.
	facts := func() map[string]int {
		out := map[string]int{}
		for _, table := range []string{"payroll.group_seal", "payroll.group_seal_member", "payroll.settlement_candidate", "payroll.sealed_result", "payroll.regular_seal", "payroll.regular_candidate", "payroll.regular_allocation", "payroll.balance_batch", "payroll.balance_entry", "payroll.settlement_outbox", "payroll.payable", "tax.promise", "tax.promise_payee", "tax.commitment", "tax.settlement_outbox", "contribution.deduction", "contribution.collection", "contribution.adoption_line", "contribution.settlement_outbox", "contribution.regular_adoption"} {
			out[table] = db.scalar("SELECT count(*) FROM " + table)
		}
		return out
	}
	old := facts()
	key := f.NewID()
	stamp := first
	if size == 2 {
		// Non-transactional sequences establish that the injection was reached.
		// Keep this instrumentation in the newly created test container only.
		db.exec(`CREATE SEQUENCE public.fault_334;
 GRANT USAGE ON SEQUENCE public.fault_334 TO chnhcm_app;
 CREATE FUNCTION public.reject_334() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  PERFORM nextval('public.fault_334');
  RAISE EXCEPTION '334 isolated fault';
 END $$`)
		for i, table := range []string{"payroll.group_seal", "payroll.regular_candidate", "payroll.sealed_result", "tax.promise", "contribution.collection", "contribution.adoption_line", "payroll.balance_batch", "payroll.settlement_outbox", "payroll.group_seal_member"} {
			db.exec("CREATE TRIGGER reject_334 AFTER INSERT ON " + table + " FOR EACH ROW EXECUTE FUNCTION public.reject_334()")
			status, _, e := s.actor.response("POST", groupSeal334, cmd, key)
			must(t, e)
			db.exec("DROP TRIGGER reject_334 ON " + table)
			if status < 500 || db.scalar("SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM public.fault_334") != i+1 || !maps.Equal(old, facts()) {
				t.Fatalf("%s 注错没有到达目标或三域未完整回滚，状态 %d", table, status)
			}
		}
		// Commit a real withdrawal before the request is allowed to enter.
		firstRevoke(s.management, s.actor.subject, first)
		s.actor.call("POST", groupSeal334, cmd, key, 403)
		if !maps.Equal(old, facts()) {
			t.Fatal("撤权后仍写入")
		}
		stamp = s.addSeal()
		cmd = s.reviewSeal(t, in, true)
	}
	// Wait for both independent commands on the database, not a sleep
	// approximating simultaneous requests. The second may queue behind the first.
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	must(t, dbtx.Lock(dbtx.With(db.ctx, tx), "payroll/group-run/"+db.instance+"/"+x.sample.entity+"/"+x.group["id"].(string)+"/"+v.period))
	type reply struct {
		actor  *browser
		key    string
		status int
		body   planBody
		err    error
	}
	responses := make(chan reply, 2)
	send := func(actor *browser, body planBody, key string) {
		code, res, e := actor.response("POST", groupSeal334, body, key)
		responses <- reply{actor, key, code, res, e}
	}
	s.actor.client.Timeout = 4 * time.Minute
	other.actor.client.Timeout = 4 * time.Minute
	go send(s.actor, cmd, key)
	go send(other.actor, another, f.NewID())
	until := time.Now().Add(12 * time.Second)
	for db.scalar(`WITH RECURSIVE waiting(pid) AS (
 VALUES ($1::integer)
 UNION
 SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid=ANY(pg_blocking_pids(a.pid))
 WHERE a.datname=current_database()
 ) SELECT count(*)-1 FROM waiting`, int(tx.Conn().PgConn().PID())) < 2 {
		select {
		case v := <-responses:
			t.Fatal("封存请求提前离开等待队列", v.status, v.err)
		default:
		}
		if time.Now().After(until) {
			t.Fatal("两名经办人没有同时到达屏障")
		}
		time.Sleep(10 * time.Millisecond)
	}
	must(t, tx.Commit(db.ctx))
	a1, a2 := <-responses, <-responses
	must(t, a1.err)
	must(t, a2.err)
	if a1.status == 409 {
		a1, a2 = a2, a1
	}
	if a1.status != 200 || a2.status != 409 {
		t.Fatal("并发首成和冲突状态错误", a1.status, a2.status)
	}
	after := facts()
	if !maps.Equal(a1.body, a1.actor.call("POST", groupSeal334, cmd, a1.key, 200)) {
		t.Fatal("同号未返回首成原件")
	}
	a2.actor.call("POST", groupSeal334, cmd, a2.key, 409)
	firstRevoke(s.management, s.actor.subject, stamp)
	s.actor.call("POST", groupSeal334, cmd, key, 403)
	if !maps.Equal(after, facts()) {
		t.Fatal("撤权或重送改动了正式件")
	}
	t.Logf("两名经办人同时到达同一组锁，组人数 %d，成功 %d，冲突 %d，同号核原件和失权拒绝通过", size, a1.status, a2.status)
	for table, n := range map[string]int{"payroll.group_seal": 1, "payroll.group_seal_member": size, "payroll.settlement_candidate": size, "payroll.sealed_result": size, "payroll.regular_seal": size, "payroll.regular_candidate": size, "payroll.balance_batch": size, "payroll.settlement_outbox": size, "payroll.payable": size + 1, "tax.promise_payee": size + 1, "tax.commitment": size, "tax.settlement_outbox": size, "tax.promise": size, "contribution.deduction": size, "contribution.settlement_outbox": size, "contribution.regular_adoption": size} {
		if after[table]-old[table] != n {
			t.Fatal("并发封存新增件数不符", table, after[table]-old[table], n)
		}
	}
}
