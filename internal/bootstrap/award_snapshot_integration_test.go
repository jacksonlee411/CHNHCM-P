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
	activity   func() error
}

func (g awardSnapshotGuard) ValidateUse() error {
	if err := g.Guard.ValidateUse(); err != nil {
		return err
	}
	return g.afterCheck()
}
func (g awardSnapshotGuard) RecordSessionActivity(ctx context.Context) error {
	if err := g.activity(); err != nil {
		return err
	}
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
	for _, mode := range []string{"activity_failure", "original", "original_denied", "receipt", "conflict", "revoked"} {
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
				return awardSnapshotGuard{Guard: g, activity: func() error {
					activity++
					if mode == "activity_failure" {
						return &pgconn.PgError{Code: "40001"}
					}
					return nil
				}, afterCheck: func() error {
					checks++
					if checks == 1 {
						return access.ErrSessionSnapshotStale
					}
					if mode == "conflict" {
						return &pgconn.PgError{Code: "40001"}
					}
					if mode == "original_denied" {
						return foundation.Fail(403, "ACCESS_DENIED", "授权已到期")
					}
					return nil
				}}, nil
			}
			switch mode {
			case "activity_failure":
				v, e := s.AwardOriginal(p.ctx, cred, id, rev)
				var pg *pgconn.PgError
				if !errors.As(e, &pg) || pg.Code != "40001" || !reflect.DeepEqual(v, c.PayAward{}) || auth != 1 || activity != 1 || checks != 0 {
					t.Fatalf("pre-read activity failure: auth=%d activity=%d validation=%d err=%v", auth, activity, checks, e)
				}
				return
			case "original_denied":
				v, e := s.AwardOriginal(p.ctx, cred, id, rev)
				var f *foundation.Fault
				if !errors.As(e, &f) || f.Status != 403 || !reflect.DeepEqual(v, c.PayAward{}) {
					t.Fatalf("original was not discarded on lost permission: %v", e)
				}
			case "original":
				v, e := s.AwardOriginal(p.ctx, cred, id, rev)
				must(t, e)
				if v.ID != id || v.Revision != rev || v.Comparison == nil {
					t.Fatal("wrong original")
				}
			default:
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
			wantChecks := 2
			if mode == "revoked" {
				wantChecks = 1 // The second business read itself must fail.
			}
			if auth != 3 || activity != 1 || checks != wantChecks {
				t.Fatalf("auth=%d activity=%d validation=%d", auth, activity, checks)
			}
		})
	}
	if _, receipts := p.count(p.secondary, key); receipts != 1 || p.salaryFacts(p.secondary) != before {
		t.Fatal("read changed original facts")
	}
}
