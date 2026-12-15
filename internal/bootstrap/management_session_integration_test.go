//go:build integration

package bootstrap_test

import (
	"errors"
	"net/url"
	"reflect"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Observe the actual final wait. Elapsed time alone cannot distinguish a
// blocked subject, an unissued command and an uncommitted session update.
func sessionWaiter(t *testing.T, m *managementFixture, blocker uint32, relation string) uint32 {
	t.Helper()
	until := time.Now().Add(6 * time.Second)
	for time.Now().Before(until) {
		pid := m.scalar("SELECT coalesce(max(pid),0) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)) AND query LIKE '%'||$2||'%'", int(blocker), relation)
		if pid > 0 {
			return uint32(pid)
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("no waiter for %s", relation)
	return 0
}

func TestManagementGrantSessionFinish(t *testing.T) {
	m := managed(t)
	subject := m.create("operator-last-wait", m.instance, foundation.NewID())
	role := m.cmd(m.root, firstRole(a.Definition{TargetKind: "instance", TargetID: m.instance}, "country.read", "name", ""), 200)["target"].(string)
	svc := m.runtime.Management.(*accessdb.Store)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	credentials := func() a.Credentials {
		return a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}
	}
	issue := func() a.ManagementCommand {
		return a.ManagementCommand{Instance: m.instance, Request: foundation.NewID(), Operation: "grant.issue", Role: role, ConfigID: role, Subject: subject, Source: "duty"}
	}
	original := issue()
	originalGrant := m.cmd(m.root, original, 200)["target"].(string)
	type result struct {
		status int
		err    error
		leaked bool
	}
	finish := func(v any, err error) result {
		var fault *foundation.Fault
		if errors.As(err, &fault) {
			return result{fault.Status, nil, !reflect.ValueOf(v).IsZero()}
		}
		return result{200, err, false}
	}
	run := func(action string, cmd a.ManagementCommand) <-chan result {
		done := make(chan result, 1)
		c := credentials()
		go func() {
			switch action {
			case "grant":
				status, body, e := m.root.response("POST", "/api/v1/access/commands", cmd, "")
				done <- result{status, e, status != 200 && body["target"] != nil}
			case "read":
				done <- finish(svc.ManagementView(m.ctx, c, a.ManagementQuery{Area: "roles", Page: 1, PageSize: 20}))
			case "receipt":
				done <- finish(svc.ManagementResult(m.ctx, c, original.Request))
			case "replay":
				done <- finish(svc.Manage(m.ctx, c, original))
			case "close":
				done <- finish(svc.ResolveManagement(m.ctx, c, cmd.Request))
			case "logout":
				done <- result{200, svc.Logout(m.ctx, c), false}
			}
		}()
		return done
	}
	expect := func(done <-chan result, status int) {
		t.Helper()
		got := <-done
		must(t, got.err)
		if got.status != status || got.leaked {
			t.Fatalf("got status %d, leaked=%t, want %d", got.status, got.leaked, status)
		}
	}
	lock := func() (pgx.Tx, string) {
		t.Helper()
		tx, e := m.admin.Begin(m.ctx)
		must(t, e)
		t.Cleanup(func() { _ = tx.Rollback(m.ctx) })
		var id string
		must(t, tx.QueryRow(m.ctx, `SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2
 AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, m.instance, m.root.subject).Scan(&id))
		return tx, id
	}
	receipt := func(id string) string {
		t.Helper()
		var snapshot string
		must(t, m.admin.QueryRow(m.ctx, `SELECT coalesce(string_agg(r::text,',' ORDER BY recorded_at),'') FROM access.management_receipt r WHERE instance_id=$1 AND request_id=$2`, m.instance, id).Scan(&snapshot))
		return snapshot
	}
	originalReceipt := receipt(original.Request)
	if originalReceipt == "" {
		t.Fatal("missing original receipt")
	}
	// Fault injection only. Real logout cannot overtake a locked principal.
	for _, action := range []string{"grant", "read", "receipt", "replay", "close"} {
		for _, mode := range []string{"idle", "absolute", "revoked", "proxy"} {
			if mode == "proxy" && action != "grant" || action != "grant" && action != "read" && mode != "idle" {
				continue
			}
			before := m.scalar("SELECT count(*) FROM access.grant_assignment")
			events := m.scalar("SELECT count(*) FROM access.security_event")
			tx, session := lock()
			cmd := issue()
			want, expected := 401, ""
			if action == "receipt" || action == "replay" {
				cmd, expected = original, originalReceipt
			}
			if mode == "proxy" {
				var expires time.Time
				must(t, tx.QueryRow(m.ctx, "SELECT clock_timestamp()+interval '3 seconds'").Scan(&expires))
				cmd.Source, cmd.Until, want = "proxy", &expires, 409
			}
			done := run(action, cmd)
			sessionWaiter(t, m, tx.Conn().PgConn().PID(), "access.session")
			statement := "UPDATE access.session SET idle_expires_at=clock_timestamp()"
			switch mode {
			case "absolute":
				statement = "UPDATE access.session SET idle_expires_at=statement_timestamp(),absolute_expires_at=statement_timestamp()"
			case "revoked":
				statement = "UPDATE access.session SET revoked_at=clock_timestamp()"
			}
			var last, idle time.Time
			if mode == "proxy" {
				// Keep the session healthy while the proxy itself expires.
				_, e := tx.Exec(m.ctx, "SELECT pg_sleep(greatest(0,extract(epoch FROM ($1::timestamptz-clock_timestamp()))))", *cmd.Until)
				must(t, e)
				must(t, tx.QueryRow(m.ctx, "SELECT last_seen_at,idle_expires_at FROM access.session WHERE session_id=$1", session).Scan(&last, &idle))
			} else {
				must(t, tx.QueryRow(m.ctx, statement+" WHERE session_id=$1 RETURNING last_seen_at,idle_expires_at", session).Scan(&last, &idle))
			}
			must(t, tx.Commit(m.ctx))
			t.Logf("%s %s last wait, request %s", action, mode, cmd.Request)
			expect(done, want)
			if before != m.scalar("SELECT count(*) FROM access.grant_assignment") || events != m.scalar("SELECT count(*) FROM access.security_event") ||
				receipt(cmd.Request) != expected ||
				m.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND last_seen_at=$2 AND idle_expires_at=$3", session, last, idle) != 1 {
				t.Fatal("failed management work left a durable change")
			}
			if mode != "proxy" {
				m.root = m.login("security", m.password)
			}
		}
	}
	if m.root.call("GET", "/api/v1/access/submissions/"+original.Request, nil, "", 200)["target"] != originalGrant {
		t.Fatal("lost original")
	}
	if v, e := svc.QueryTargets(m.ctx, credentials(), "", "", "", "", "", 0); e == nil || !reflect.ValueOf(v).IsZero() {
		t.Fatal("early query returned a partial candidate page")
	}
	// Two real readers share the principal. Place an intervening row lock
	// between them so the second finishes after the initial idle deadline.
	m.exec("UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '4 seconds' WHERE principal_id=$1 AND revoked_at IS NULL AND idle_expires_at>clock_timestamp()", m.root.subject)
	barrier, session := lock()
	var oldIdle, absolute time.Time
	must(t, barrier.QueryRow(m.ctx, "SELECT idle_expires_at,absolute_expires_at FROM access.session WHERE session_id=$1", session).Scan(&oldIdle, &absolute))
	first := run("read", issue())
	pid := sessionWaiter(t, m, barrier.Conn().PgConn().PID(), "access.session")
	middle, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer middle.Rollback(m.ctx)
	held := make(chan error, 1)
	go func() {
		_, e := middle.Exec(m.ctx, "SELECT FROM access.session WHERE session_id=$1 FOR UPDATE", session)
		held <- e
	}()
	sessionWaiter(t, m, pid, "access.session")
	second := run("read", issue())
	sessionWaiter(t, m, middle.Conn().PgConn().PID(), "access.session")
	must(t, barrier.Rollback(m.ctx))
	expect(first, 200)
	must(t, <-held)
	var seen time.Time
	must(t, middle.QueryRow(m.ctx, "SELECT last_seen_at FROM access.session WHERE session_id=$1 AND idle_expires_at>$2", session, oldIdle).Scan(&seen))
	time.Sleep(time.Until(oldIdle.Add(20 * time.Millisecond)))
	must(t, middle.Rollback(m.ctx))
	expect(second, 200)
	if m.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND last_seen_at>=$2 AND absolute_expires_at=$3 AND idle_expires_at>$4", session, seen, absolute, oldIdle) != 1 {
		t.Fatal("lost concurrent extension")
	}
	normal := issue()
	until := time.Now().Add(time.Hour)
	normal.Source, normal.Until = "proxy", &until
	m.cmd(m.root, normal, 200)
	// Each side uses its real subject lock and the same session.
	for _, firstAction := range []string{"grant", "logout"} {
		tx, _ := lock()
		cmd := issue()
		before := m.scalar("SELECT count(*) FROM access.grant_assignment")
		other, want, delta := "logout", 200, 1
		if firstAction == "logout" {
			other, want, delta = "grant", 401, 0
		}
		one := run(firstAction, cmd)
		pid := sessionWaiter(t, m, tx.Conn().PgConn().PID(), "access.session")
		two := run(other, cmd)
		sessionWaiter(t, m, pid, "policy_guard")
		must(t, tx.Rollback(m.ctx))
		expect(one, 200)
		expect(two, want)
		if m.scalar("SELECT count(*) FROM access.grant_assignment") != before+delta || m.scalar("SELECT count(*) FROM access.management_receipt WHERE request_id=$1", cmd.Request) != delta {
			t.Fatal("wrong logout order")
		}
		m.root = m.login("security", m.password)
	}
}
