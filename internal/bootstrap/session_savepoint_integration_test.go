//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestSessionActivitySavepoints(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	conn, e := svc.Pool.Acquire(m.ctx)
	must(t, e)
	defer conn.Release()
	credentials := func(b *browser) a.Credentials { return a.Credentials{Token: b.client.Jar.Cookies(u)[0].Value} }
	requireDenied := func(t *testing.T, err error) {
		t.Helper()
		var f *foundation.Fault
		if !errors.As(err, &f) || f.Status != 401 {
			t.Errorf("expected ended session, got %v", err)
		}
	}
	b := m.login("security", m.password)
	for _, mode := range []string{"bound", "unbound", "rollback", "other", "stale_context", "snapshot"} {
		t.Run(mode, func(t *testing.T) {
			c := credentials(m.login("security", m.password))
			tx, e := conn.Conn().Begin(m.ctx)
			must(t, e)
			defer tx.Rollback(m.ctx)
			outer, e := svc.Guard(m.ctx, tx, c)
			must(t, e)
			parent := outer.Bind(m.ctx)
			if mode == "stale_context" {
				must(t, tx.Rollback(m.ctx))
				later, e := conn.Conn().Begin(m.ctx)
				must(t, e)
				defer later.Rollback(m.ctx)
				if _, e = svc.Guard(parent, later, c); e == nil {
					t.Error("stale binding reused across transactions")
				}
				return
			}
			var old time.Time
			must(t, m.admin.QueryRow(m.ctx, "update access.session set idle_expires_at=clock_timestamp()+interval '2 seconds' where session_id=$1 returning idle_expires_at", outer.Principal().SessionID).Scan(&old))
			if mode == "snapshot" {
				must(t, tx.Rollback(m.ctx))
				rr, e := conn.Conn().BeginTx(m.ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
				must(t, e)
				defer rr.Rollback(m.ctx)
				g, e := svc.Guard(m.ctx, rr, c)
				must(t, e)
				_, e = svc.Session(m.ctx, c)
				must(t, e)
				time.Sleep(time.Until(old.Add(70 * time.Millisecond)))
				if err := g.ValidateUse(); !errors.Is(err, a.ErrSessionSnapshotStale) {
					t.Errorf("snapshot ambiguity was not distinguished: %v", err)
				}
				return
			}
			sub, e := tx.Begin(m.ctx)
			must(t, e)
			defer sub.Rollback(m.ctx)
			ctx := parent
			if mode == "unbound" {
				ctx = m.ctx
			}
			childCred := c
			if mode == "other" {
				childCred = credentials(b)
			}
			child, e := svc.Guard(ctx, sub, childCred)
			must(t, e)
			must(t, child.RecordSessionActivity(m.ctx))
			if mode == "rollback" {
				must(t, sub.Rollback(m.ctx))
				// The savepoint and its policy locks no longer exist.
				stale := child.Bind(m.ctx)
				if _, e = svc.Guard(stale, tx, c); e == nil {
					t.Error("rolled back parent binding accepted")
				}
				if _, e = svc.EmploymentAllowed(stale, tx, child.Principal().ID, a.AdditionalJob, "", "", "", false); e == nil {
					t.Error("stale employment binding")
				}
				if _, e = svc.OfferAllowed(stale, tx, child.Principal().ID, "read", "", "", "", true); e == nil {
					t.Error("stale offer binding")
				}
				_, e = svc.Session(m.ctx, c)
				must(t, e)
			} else {
				must(t, sub.Commit(m.ctx))
			}
			time.Sleep(time.Until(old.Add(70 * time.Millisecond)))
			if mode == "rollback" {
				must(t, outer.ValidateUse())
				return
			}
			requireDenied(t, outer.ValidateUse())
			requireDenied(t, outer.RecordSessionActivity(m.ctx))
		})
	}
}

// Inject an independent real renewal after the batch has been consumed and
// before the clock sample. The two deadlines deliberately do not coincide.
type sessionSampleTx struct {
	pgx.Tx
	sample  func(int)
	batches int
	pending bool
}

func (t *sessionSampleTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "JOIN access.session s ON") {
		t.pending = true
	}
	return t.Tx.Query(ctx, sql, args...)
}

func (t *sessionSampleTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if t.pending && strings.Contains(sql, "clock_timestamp()") {
		t.pending = false
		t.batches++
		t.sample(t.batches)
	}
	return t.Tx.QueryRow(ctx, sql, args...)
}

func TestSessionStaggeredRenewals(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	credentials := func() a.Credentials {
		b := m.login("security", m.password)
		return a.Credentials{Token: b.client.Jar.Cookies(u)[0].Value}
	}
	for _, both := range []bool{true, false} {
		t.Run(map[bool]string{true: "both", false: "first_only"}[both], func(t *testing.T) {
			// Login takes the subject's exclusive policy lock. Establish all
			// three sessions before taking the parent's shared lock.
			owner := credentials()
			creds := [2]a.Credentials{credentials(), credentials()}
			tx, e := svc.Pool.Begin(m.ctx)
			must(t, e)
			defer tx.Rollback(m.ctx)
			hook := &sessionSampleTx{Tx: tx}
			parent, e := svc.Guard(m.ctx, hook, owner)
			must(t, e)
			var deadlines [2]time.Time
			for i := range creds {
				g, e := svc.Guard(parent.Bind(m.ctx), hook, creds[i])
				must(t, e)
				_, e = svc.Guard(parent.Bind(m.ctx), hook, creds[i])
				must(t, e)
				must(t, m.admin.QueryRow(m.ctx, "update access.session set idle_expires_at=clock_timestamp()+$2::int*interval '1 second' where session_id=$1 returning idle_expires_at", g.Principal().SessionID, 2*(i+1)).Scan(&deadlines[i]))
			}
			hook.sample = func(n int) {
				if n > 3 {
					t.Fatal("unbounded session reread")
				}
				if n > 2 {
					return
				}
				if n == 1 || both {
					_, e := svc.Session(m.ctx, creds[n-1])
					must(t, e)
				}
				time.Sleep(time.Until(deadlines[n-1].Add(70 * time.Millisecond)))
			}
			e = parent.RecordSessionActivity(m.ctx)
			if both {
				must(t, e)
			} else if e == nil || e.Error() != "AUTH_REQUIRED" {
				t.Fatalf("unrenewed child: %v", e)
			}
			if hook.batches != 3 {
				t.Fatalf("got %d batches, want 3", hook.batches)
			}
		})
	}
}
func TestRoleCorrectionAndLogoutOrder(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	role := m.cmd(m.root, firstRole(a.Definition{TargetKind: "instance", TargetID: m.instance}, "country.read", "name", ""), 200)["target"].(string)
	for _, logoutFirst := range []bool{true, false} {
		detail := viewMgmt(t, m.root, "roles?object="+role)
		last := detail.RoleRecords[len(detail.RoleRecords)-1]
		last.Name = "更正后国家权限"
		cmd := a.ManagementCommand{Instance: m.instance, Request: foundation.NewID(), Operation: "role.correct", ID: last.ID, Version: &last, Revision: 1}
		c := a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}
		barrier, e := m.admin.Begin(m.ctx)
		must(t, e)
		defer barrier.Rollback(m.ctx)
		var id string
		must(t, barrier.QueryRow(m.ctx, "select session_id from access.session where principal_id=$1 and revoked_at is null order by created_at desc limit 1 for update", m.root.subject).Scan(&id))
		run := func(logout bool) <-chan error {
			done := make(chan error, 1)
			go func() {
				if logout {
					done <- svc.Logout(m.ctx, c)
					return
				}
				_, err := svc.Manage(m.ctx, c, cmd)
				done <- err
			}()
			return done
		}
		first := run(logoutFirst)
		pid := sessionWaiter(t, m, barrier.Conn().PgConn().PID(), "access.session")
		second := run(!logoutFirst)
		sessionWaiter(t, m, pid, "914033")
		must(t, barrier.Rollback(m.ctx))
		must(t, <-first)
		err := <-second
		delta := 1
		if logoutFirst {
			delta = 0
			if err == nil || err.Error() != "AUTH_REQUIRED" {
				t.Fatalf("correction after logout: %v", err)
			}
		} else {
			must(t, err)
		}
		if m.scalar("select count(*) from access.management_receipt where request_id=$1", cmd.Request) != delta ||
			m.scalar("select count(*) from access.security_event where session_ref=$1 and action='session.logout' and decision='allow'", id) != 1 {
			t.Fatal("unexpected correction or logout effect")
		}
		m.root = m.login("security", m.password)
	}
}
