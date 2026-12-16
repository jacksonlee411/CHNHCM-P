//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// Pause once after the first session row was returned but before the
// authentication clock is sampled. Both the row and renewal are real.
type authRaceTx struct {
	pgx.Tx
	after func()
}
type authRaceRow struct {
	pgx.Row
	after func()
}

func (r authRaceRow) Scan(out ...any) error {
	if err := r.Row.Scan(out...); err != nil {
		return err
	}
	r.after()
	return nil
}
func (tx *authRaceTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, sql, args...)
	if tx.after != nil && strings.Contains(sql, "-- name: ReadSession ") {
		after := tx.after
		tx.after = nil
		return authRaceRow{row, after}
	}
	return row
}

func TestSessionReadRenewalWindow(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	for _, mode := range []string{"ordinary", "nested", "expired", "csrf"} {
		t.Run(mode, func(t *testing.T) {
			c := a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}
			tx, e := svc.Pool.Begin(m.ctx)
			must(t, e)
			defer tx.Rollback(m.ctx)
			ctx := m.ctx
			outer, e := svc.Guard(ctx, tx, c)
			must(t, e)
			if mode == "nested" {
				ctx = outer.Bind(ctx)
			}
			if mode == "csrf" {
				c.CSRF = "wrong"
			}
			var old time.Time
			must(t, m.admin.QueryRow(ctx, "update access.session set idle_expires_at=clock_timestamp()+interval '2 seconds' where session_id=$1 returning idle_expires_at", outer.Principal().SessionID).Scan(&old))
			hook := &authRaceTx{Tx: tx, after: func() {
				if mode != "expired" {
					m.root.call("GET", "/api/v1/session", nil, "", 200)
				}
				time.Sleep(time.Until(old.Add(70 * time.Millisecond)))
			}}
			g, e := svc.Guard(ctx, hook, c)
			if hook.after != nil {
				t.Fatal("missing read barrier")
			}
			if mode == "ordinary" || mode == "nested" {
				if e != nil {
					t.Errorf("concurrent renewal rejected at authentication: %v", e)
					return
				}
				must(t, g.ValidateUse())
				must(t, outer.ValidateUse())
			} else {
				status, code := 401, "AUTH_REQUIRED"
				if mode == "csrf" {
					status, code = 403, "AUTH_REQUEST_VALIDATION_FAILED"
				}
				var fault *foundation.Fault
				if !errors.As(e, &fault) || fault.Status != status || fault.Code != code {
					t.Errorf("want %d %s, got %v", status, code, e)
				}
			}
		})
		m.root = m.login("security", m.password)
	}
}
