//go:build integration && accesscapacity

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"os"
	"testing"
	"time"
)

// This is a separate lock-order measurement, never a latency sample.
// A timed-out revoke is a failed request. Check the actual grant with
// the original payroll command before retrying the same revocation.
// The optional menu case observes a ten-second timeout on the 100-person
// fixture. A closed request must be checked and reissued with a new key.
func TestGroupRevokeDuringSeal334(t *testing.T) {
	n := capacity332(t, "CHNHCM_GROUP_REVOKE_CAPACITY")
	s := fixture332(t, n)
	in, _ := s.computed332(t)
	stamp := s.addSeal()
	db, m, actor := s.primary.f, s.manager, s.actor
	actor.client.Timeout = 26 * time.Minute
	m.root.client.Timeout = 26 * time.Minute
	cmd := s.reviewSeal(t, in, true)
	tx, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	must(t, dbtx.Lock(dbtx.With(db.ctx, tx), "payroll/group-run/"+db.instance+"/"+s.primary.sample.entity+"/"+s.primary.group["id"].(string)+"/"+s.period))
	type reply struct {
		status  int
		body    planBody
		elapsed time.Duration
		err     error
	}
	post := func(client *browser, path string, body any, key string) <-chan reply {
		c := make(chan reply, 1)
		go func() {
			started := time.Now()
			status, v, e := client.response("POST", path, body, key)
			c <- reply{status, v, time.Since(started), e}
		}()
		return c
	}
	wait := func(count int) {
		deadline := time.Now().Add(15 * time.Second)
		for db.scalar(`WITH RECURSIVE w(pid) AS (
    VALUES ($1::integer) UNION SELECT a.pid FROM pg_stat_activity a JOIN w ON w.pid=ANY(pg_blocking_pids(a.pid)) WHERE a.datname=current_database()
  ) SELECT count(*)-1 FROM w`, int(tx.Conn().PgConn().PID())) < count {
			if time.Now().After(deadline) {
				t.Fatal("未观测到完整等待链", count)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if os.Getenv("CHNHCM_GROUP_REVOKE_MENU") == "1" {
		key := f.NewID()
		var sealed <-chan reply
		s.revokeMenu334(t, func() {
			sealed = post(actor, groupSeal334, cmd, key)
			wait(1)
		}, func() {
			wait(2)
			must(t, tx.Commit(db.ctx))
		}, func() {
			r := <-sealed
			must(t, r.err)
			if r.status != 200 {
				t.Fatal("先获权办理未完成", r.status, r.body["code"])
			}
			t.Log("授权菜单首次撤权失败，封存已办成", r.elapsed)
			replay := actor.call("POST", groupSeal334, cmd, key, 200)
			if replay["sealId"] != r.body["sealId"] {
				t.Fatal("原封存号不符")
			}
		})
		actor.call("POST", groupSeal334, cmd, key, 403)
		if db.scalar("SELECT count(*) FROM payroll.group_seal") != 1 || db.scalar("SELECT count(*) FROM tax.promise") != n {
			t.Fatal("授权重办改变已提交件")
		}
		t.Log("授权菜单再次提交后同号查封存拒绝，原件仍完整")
		return
	}
	second := m.create("adminother327", db.instance, f.NewID())
	other := firstIssue(m.managementFixture, second, firstRole(a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}, "legalentity.read", "name", ""), nil)
	otherCmd := a.ManagementCommand{Operation: "grant.revoke", Subject: second, ID: other, Revision: 1, Instance: db.instance, Request: f.NewID()}
	root2 := db.login("security", m.password)
	grant := a.ManagementCommand{Operation: "grant.revoke", Subject: actor.subject, ID: stamp, Revision: 1, Instance: db.instance, Request: f.NewID()}
	key := f.NewID()
	sealed := post(actor, groupSeal334, cmd, key)
	wait(1)
	revoke := func() <-chan reply { return post(m.root, "/api/v1/access/commands", grant, "") }
	revoking := revoke()
	wait(2)
	z := <-post(root2, "/api/v1/access/commands", otherCmd, "")
	must(t, z.err)
	t.Logf("无关人员撤权 status=%d elapsed=%s", z.status, z.elapsed)
	if z.status != 200 || db.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", other) != 2 {
		t.Fatal("其他经办人撤权未能办理")
	}
	root2.call("GET", "/api/v1/access/submissions/"+otherCmd.Request, nil, "", 200)
	root2.call("GET", "/api/v1/access/submissions/"+grant.Request, nil, "", 404)
	wait(2)
	must(t, tx.Commit(db.ctx))
	w, r := <-revoking, <-sealed
	must(t, w.err)
	must(t, r.err)
	t.Logf("封存先锁定 n=%d seal=%d elapsed=%s revoke=%d elapsed=%s", n, r.status, r.elapsed, w.status, w.elapsed)
	if r.status != 200 || db.scalar("SELECT count(*) FROM payroll.group_seal_member") != n {
		t.Fatal("先获权办理未完成", r.body["code"])
	}
	if w.status != 200 {
		if w.status != 503 {
			t.Fatal("撤权未识别响应", w.status, w.body["code"])
		}
		replay := actor.call("POST", groupSeal334, cmd, key, 200)
		if replay["sealId"] != r.body["sealId"] {
			t.Fatal("失败的撤权影响原答")
		}
		t.Log("首次撤权失败，仍可查回本人的原答，未按已撤销处理")
		retried := <-revoke()
		must(t, retried.err)
		t.Logf("原号重送撤权 status=%d elapsed=%s", retried.status, retried.elapsed)
		if retried.status != 200 {
			t.Fatal("重试撤权失败", retried.body["code"])
		}
	}
	root2.call("GET", "/api/v1/access/submissions/"+grant.Request, nil, "", 200)
	actor.call("POST", groupSeal334, cmd, key, 403)
	if db.scalar("SELECT count(*) FROM payroll.group_seal") != 1 || db.scalar("SELECT count(*) FROM tax.promise") != n {
		t.Fatal("撤权或重送导致重复办理")
	}
	t.Log("撤权实成后同号拒绝，保留唯一整组结果")
}
