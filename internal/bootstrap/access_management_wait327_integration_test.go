//go:build integration

package bootstrap_test

import (
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Keep the same subject protection as a business transaction. A different
// session of the same administrator must be able to see pending receipts,
// revoke another clerk's grant and fence a request that has not been applied.
func TestManagementWait327(t *testing.T) {
	m := managed(t)
	other := m.login("security", m.password)
	first := m.create("first327", m.instance, f.NewID())
	second := m.create("second327", m.instance, f.NewID())
	scope := a.Definition{TargetKind: "instance", TargetID: m.instance}
	role := m.cmd(m.root, firstRole(scope, "country.read", "name", ""), 200)["target"].(string)
	revoke := func(id string) a.ManagementCommand {
		grant := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Source: "duty", Subject: id}, 200)
		return a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "grant.revoke", ID: grant["target"].(string), Revision: 1, Subject: id}
	}
	waiting, independent := revoke(first), revoke(second)
	type answer struct {
		status int
		err    error
	}
	send := func(operator *browser, cmd a.ManagementCommand) <-chan answer {
		done := make(chan answer, 1)
		go func() {
			status, _, err := operator.response("POST", "/api/v1/access/commands", cmd, "")
			done <- answer{status, err}
		}()
		return done
	}
	check := func(ch <-chan answer, want int) {
		t.Helper()
		r := <-ch
		must(t, r.err)
		if r.status != want {
			t.Fatal("授权维护返回", r.status, "预期", want)
		}
	}
	tx, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer tx.Rollback(m.ctx)
	_, e = tx.Exec(m.ctx, "SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR SHARE", m.instance, first)
	must(t, e)
	late := send(m.root, waiting)
	waitForBlockedTransaction(t, m.fixture, tx.Conn().PgConn().PID())
	path := "/api/v1/access/submissions/" + waiting.Request
	other.call("GET", path, nil, "", 404)
	m.cmd(other, independent, 200)
	if got := other.call("POST", path+"/resolve", nil, "", 200); got["operation"] != "submission.closed" {
		t.Fatal("未能结束未办请求")
	}
	must(t, tx.Commit(m.ctx))
	check(late, 409)
	m.cmd(other, waiting, 409)
	if m.scalar("SELECT count(*) FROM access.security_event WHERE request_id=$1", waiting.Request) != 0 ||
		m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", waiting.ID) != 1 ||
		m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", independent.ID) != 2 {
		t.Fatal("已关闭的命令落账或其他经办人的撤权未生效")
	}
	waiting.Request = f.NewID()
	m.cmd(other, waiting, 200)
	m.cmd(other, waiting, 200)
	if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", waiting.ID) != 2 {
		t.Fatal("重送产生重复撤权")
	}

	// A role writer or a retirement should not queue ahead of readers.
	// Observe a real failed lock attempt before checking the independent request.
	var fields string
	must(t, m.admin.QueryRow(m.ctx, "SELECT fields_id FROM access.management_publication WHERE instance_id=$1 AND version_id=$2 AND kind='role'", m.instance, role).Scan(&fields))
	for _, version := range []bool{false, true} {
		lock, err := m.admin.Begin(m.ctx)
		must(t, err)
		defer lock.Rollback(m.ctx)
		cmd := firstRole(scope, "country.read", "name", "")
		want := 200
		if version {
			_, err = lock.Exec(m.ctx, "SELECT version_id FROM access.policy_version WHERE instance_id=$1 AND kind='fields' AND version_id=$2 FOR SHARE", m.instance, fields)
			// Missing impact confirmation must still fail after waiting.
			cmd = a.ManagementCommand{Operation: "version.disable", ID: fields, Version: &a.Definition{Kind: "fields"}, Revision: 1}
			want = 409
		} else {
			_, err = lock.Exec(m.ctx, "SELECT pg_advisory_xact_lock_shared(914033,hashtext($1))", m.instance)
		}
		must(t, err)
		cmd.Instance, cmd.Request = m.instance, f.NewID()
		done := send(m.root, cmd)
		limit := time.Now().Add(5 * time.Second)
		for m.scalar("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND usename='chnhcm_api' AND state='idle in transaction' AND query='ROLLBACK TO SAVEPOINT x03_management'") == 0 {
			if time.Now().After(limit) {
				t.Fatal("未观测到管理命令让出实例锁", cmd.Operation)
			}
			time.Sleep(5 * time.Millisecond)
		}
		other.call("GET", "/api/v1/access/submissions/"+independent.Request, nil, "", 200)
		must(t, lock.Commit(m.ctx))
		check(done, want)
	}

	// Only the isolated fixture owner can change these identity columns.
	// A valid session after waiting must still be the original one.
	for _, replaceActor := range []bool{false, true} {
		operator := m.login("security", m.password)
		principal, err := m.runtime.Access.Session(m.ctx, resultCredentials(t, operator))
		must(t, err)
		cmd := revoke(first)
		hold, err := m.admin.Begin(m.ctx)
		must(t, err)
		defer hold.Rollback(m.ctx)
		_, err = hold.Exec(m.ctx, "SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR SHARE", m.instance, first)
		must(t, err)
		done := send(operator, cmd)
		waitForBlockedTransaction(t, m.fixture, hold.Conn().PgConn().PID())
		if replaceActor {
			_, err = hold.Exec(m.ctx, "UPDATE access.session SET principal_id=$3 WHERE instance_id=$1 AND session_id=$2", m.instance, principal.SessionID, second)
		} else {
			_, err = hold.Exec(m.ctx, "UPDATE access.session SET session_id=$3 WHERE instance_id=$1 AND session_id=$2", m.instance, principal.SessionID, f.NewID())
		}
		must(t, err)
		must(t, hold.Commit(m.ctx))
		check(done, 403)
		other.call("GET", "/api/v1/access/submissions/"+cmd.Request, nil, "", 404)
		if m.scalar("SELECT count(*) FROM access.security_event WHERE request_id=$1", cmd.Request) != 0 ||
			m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", cmd.ID) != 1 {
			t.Fatal("会话身份变化后仍执行了撤权")
		}
		m.cmd(other, cmd, 200)
	}

	// A waiter must not keep the subject locked while another
	// administrator owns the instance, or act on an expired session.
	for _, logout := range []bool{false, true} {
		user := m.create(map[bool]string{false: "third327", true: "fourth327"}[logout], m.instance, f.NewID())
		cmd := revoke(user)
		hold, err := m.admin.Begin(m.ctx)
		must(t, err)
		defer hold.Rollback(m.ctx)
		_, err = hold.Exec(m.ctx, "SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR SHARE", m.instance, user)
		must(t, err)
		done := send(m.root, cmd)
		waitForBlockedTransaction(t, m.fixture, hold.Conn().PgConn().PID())
		if logout {
			m.root.call("DELETE", "/api/v1/session", nil, "", 204)
			must(t, hold.Commit(m.ctx))
			check(done, 401)
			if m.scalar("SELECT count(*) FROM access.security_event WHERE request_id=$1", cmd.Request) != 0 || m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", cmd.ID) != 1 {
				t.Fatal("会话结束后仍执行了授权命令")
			}
			other.call("GET", "/api/v1/access/submissions/"+cmd.Request, nil, "", 404)
			continue
		}
		writer, err := m.admin.Begin(m.ctx)
		must(t, err)
		defer writer.Rollback(m.ctx)
		_, err = writer.Exec(m.ctx, "SELECT pg_advisory_xact_lock(914027,hashtext($1))", m.instance)
		must(t, err)
		must(t, hold.Commit(m.ctx))
		waitForBlockedTransaction(t, m.fixture, writer.Conn().PgConn().PID())
		_, err = writer.Exec(m.ctx, "SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE NOWAIT", m.instance, user)
		must(t, err)
		must(t, writer.Commit(m.ctx))
		check(done, 200)
		m.cmd(other, cmd, 200)
		if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", cmd.ID) != 2 {
			t.Fatal("重入产生重复撤权")
		}
	}
}
