//go:build integration

package bootstrap_test

import (
	"errors"
	"net/url"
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
				if err := g.ValidateUse(); err == nil || err.Error() == "AUTH_REQUIRED" {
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
