//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"maps"
	"testing"
	"time"
)

// Queue both real commands behind the same person-period lock. A
// successful second group can only reuse an identical first original.
func (s *sources331) compete334(t *testing.T, person string, first planBody, second *browser, path string, input planBody) {
	t.Helper()
	db := s.primary.f
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	must(t, dbtx.Lock(dbtx.With(db.ctx, tx), "payroll/settle/"+db.instance+"/"+person+"/"+s.period))
	type reply struct {
		path   string
		status int
		err    error
		code   any
	}
	replies := make(chan reply, 2)
	run := func(actor *browser, path string, cmd planBody) {
		status, body, e := actor.response("POST", path, cmd, f.NewID())
		replies <- reply{path, status, e, body["code"]}
	}
	s.actor.client.Timeout = 2 * time.Minute
	second.client.Timeout = 2 * time.Minute
	go run(s.actor, groupSeal334, first)
	go run(second, path, input)
	limit := time.Now().Add(20 * time.Second)
	for db.scalar(`WITH RECURSIVE waiting(pid) AS (
 VALUES ($1::integer) UNION
 SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid=ANY(pg_blocking_pids(a.pid))
 WHERE a.datname=current_database()
 ) SELECT count(*)-1 FROM waiting`, int(tx.Conn().PgConn().PID())) < 2 {
		select {
		case early := <-replies:
			t.Fatal("人期竞争前请求已返回", early.path, early.status, early.err, early.code)
		default:
		}
		if time.Now().After(limit) {
			t.Fatal("没有同时到达人期互斥屏障")
		}
		time.Sleep(20 * time.Millisecond)
	}
	must(t, tx.Commit(db.ctx))
	total, groups := 0, 0
	for range 2 {
		r := <-replies
		must(t, r.err)
		t.Log("人期互斥后返回", r.path == groupSeal334, r.status, r.code)
		switch r.status {
		case 200:
			total++
			if r.path == groupSeal334 {
				groups++
			}
		case 409:
		default:
			t.Error("出现未预期办理结果", r.status, r.code)
		}
	}
	if total == 0 || path != groupSeal334 && total != 1 || db.scalar("SELECT count(*) FROM payroll.group_seal") != groups {
		t.Fatal("组或个人实际办理份数不符", groups, total)
	}
	if db.scalar("SELECT count(*) FROM payroll.sealed_result WHERE person_id=$1 AND period_id=$2", person, s.period) != 1 {
		t.Fatal("共同人员未保留唯一正式件")
	}
	n := db.scalar("SELECT count(*) FROM payroll.sealed_result")
	if n != 1 && n != 2 {
		t.Fatal("实际正式件数错误", n)
	}
	for _, table := range []string{"payroll.regular_seal", "tax.promise", "tax.commitment", "contribution.deduction", "payroll.balance_batch", "tax.settlement_outbox"} {
		if db.scalar("SELECT count(*) FROM "+table) != n {
			t.Fatal("人期竞争导致重复结算或半笔入账", table)
		}
	}
	if db.scalar("SELECT count(*) FROM payroll.group_seal_member WHERE person_id=$1", person) != groups ||
		db.scalar("SELECT count(*) FROM payroll.group_seal z WHERE z.people<>(SELECT count(*) FROM payroll.group_seal_member m WHERE m.seal_id=z.id)") != 0 {
		t.Fatal("组与正式工资的关联不完整")
	}
}

func TestGroupPersonalRace334(t *testing.T) {
	s, _, _, selected := chosen331(t)
	y := s.staff[1]
	s.addSeal()
	in := s.freeze()
	in["selections"] = selected
	s.finish331(in, s.actor.call("POST", groupTasks331, in, f.NewID(), 200))
	s.checkAmounts(t, s.actor, in, nil)
	cmd := s.reviewSeal(t, in, true)
	other := s.otherClerk334()
	prepare := maps.Clone(selected[0])
	delete(prepare, "personId")
	prepare["periodId"] = s.period
	base := payrollAPI + "/assignments/" + y.id + "/settlement/"
	one := other.actor.call("POST", base+"prepare", prepare, f.NewID(), 200)
	confirm := planBody{"periodId": s.period, "candidateId": one["id"]}
	s.compete334(t, y.sample.person, cmd, other.actor, base+"confirm", confirm)
}

func TestGroupOverlap334(t *testing.T) { crossSeal334(t, true, false) }
