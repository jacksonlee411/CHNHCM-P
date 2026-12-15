//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Inject a snapshot error only after the real read and final validation.
// Each attempt must repeat the authorization and business queries.
type awardSnapshotGuard struct {
	access.Guard
	afterCheck func() error
	activity   func()
}

func (g awardSnapshotGuard) ValidateUse() error {
	if err := g.Guard.ValidateUse(); err != nil {
		return err
	}
	return g.afterCheck()
}
func (g awardSnapshotGuard) RecordSessionActivity(ctx context.Context) error {
	g.activity()
	return g.Guard.RecordSessionActivity(ctx)
}

func TestAwardSnapshotReauthorizesOriginalAndReceipt(t *testing.T) {
	p := newPayScopeScenario(t)
	key := foundation.NewID()
	in := payInput(p.clerk, p.secondary, "2026-12-16", "ADJUST", p.a, "8500")
	award := p.clerk.call("POST", payPath(p.secondary), in, key, 200)["award"].(planBody)
	id, rev := award["awardId"].(string), award["revision"].(string)
	t.Logf("submission %s award %s revision %s", key, id, rev)
	before := p.salaryFacts(p.secondary)
	u, err := url.Parse(p.server.URL)
	must(t, err)
	cred := foundation.Credentials{Token: p.clerk.client.Jar.Cookies(u)[0].Value}
	for _, mode := range []string{"original", "receipt", "conflict", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			s := *p.clock
			auth, activity, checks := 0, 0, 0
			s.Guard = func(ctx context.Context, tx pgx.Tx, credentials foundation.Credentials) (access.Guard, error) {
				auth++
				if auth == 3 && mode == "revoked" {
					// The prior transaction must have released its policy lock.
					p.revoke(p.secondaryEmploymentGrant)
				}
				g, e := p.clock.Guard(ctx, tx, credentials)
				if e != nil {
					return nil, e
				}
				return awardSnapshotGuard{Guard: g, activity: func() { activity++ }, afterCheck: func() error {
					checks++
					if checks == 1 {
						return access.ErrSessionSnapshotStale
					}
					if mode == "conflict" {
						return &pgconn.PgError{Code: "40001"}
					}
					return nil
				}}, nil
			}
			if mode == "original" {
				v, e := s.AwardOriginal(p.ctx, cred, id, rev)
				must(t, e)
				if v.ID != id || v.Revision != rev || v.Comparison == nil {
					t.Fatal("wrong original")
				}
			} else {
				v, e := s.AwardReceipt(p.ctx, cred, key)
				if mode == "receipt" {
					must(t, e)
					if v.Submission != key || v.Award.Revision != rev {
						t.Fatal("wrong receipt")
					}
				} else {
					var f *foundation.Fault
					if !errors.As(e, &f) || !reflect.DeepEqual(v, c.AwardReceipt{}) {
						t.Fatalf("failed read exposed a receipt or unexpected error: %v", e)
					}
					if mode == "conflict" && f.Code != "M09_VERSION_CONFLICT" || mode == "revoked" && f.Status != 404 && f.Status != 403 {
						t.Fatal(e)
					}
				}
			}
			if auth != 3 || activity != 1 || checks != map[bool]int{true: 1, false: 2}[mode == "revoked"] {
				t.Fatalf("auth=%d activity=%d validation=%d", auth, activity, checks)
			}
		})
	}
	if _, receipts := p.count(p.secondary, key); receipts != 1 || p.salaryFacts(p.secondary) != before {
		t.Fatal("read changed original facts")
	}
}
