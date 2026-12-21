//go:build integration

package bootstrap_test

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Pause after the real concrete write decision, before the transaction
// commits. Waiting while constructing a form would not exercise an old use.
type holdAwardWrite struct {
	access.BasePayAuthorizer
	ready, resume chan struct{}
}

func (h *holdAwardWrite) BasePayRights(ctx context.Context, subject string, term access.QueryTerm) (access.BasePayRights, error) {
	r, err := h.BasePayAuthorizer.BasePayRights(ctx, subject, term)
	if err != nil {
		return r, err
	}
	write := r.Write
	r.Write = func(action, plan string, adopt bool, fields ...string) bool {
		allowed := write(action, plan, adopt, fields...)
		if allowed {
			select {
			case <-h.ready:
			default:
				close(h.ready)
				select {
				case <-h.resume:
				case <-ctx.Done():
					return false
				}
			}
		}
		return allowed
	}
	return r, nil
}

func TestAwardGrantContinuity326(t *testing.T) {
	p := newPayScopeScenario(t)
	p.revoke(p.wangGrant)
	post := p.secondary
	in := payInput(p.x.h.b, post, "2026-12-16", "ADJUST", p.a, "8500")
	original := p.clock.PayAccessControl
	defer func() { p.clock.PayAccessControl = original }()
	for _, gap := range []time.Duration{time.Second, 0} {
		var cut time.Time
		must(t, p.admin.QueryRow(p.ctx, "SELECT clock_timestamp()+interval '3 seconds'").Scan(&cut))
		next := cut.Add(gap)
		proxy := access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: p.role, Source: "proxy", Until: &cut, PayScope: scopeOf(p.operations, p.grade, p.a)}
		p.cmd(p.root, proxy, 200)
		duty := access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: p.role, Source: "duty", From: &next, PayScope: scopeOf(p.operations, p.grade, p.a)}
		id := p.cmd(p.root, duty, 200)["target"].(string)
		hold := &holdAwardWrite{original, make(chan struct{}), make(chan struct{})}
		p.clock.PayAccessControl = hold
		key := foundation.NewID()
		type result struct {
			status int
			err    error
		}
		done := make(chan result, 1)
		go func() { status, _, e := p.clerk.response("POST", payPath(post), in, key); done <- result{status, e} }()
		func() {
			defer close(hold.resume)
			select {
			case <-hold.ready:
			case got := <-done:
				t.Fatalf("未进入核定写入判断 %d %v", got.status, got.err)
			case <-time.After(8 * time.Second):
				t.Fatal("未到核定写入判断")
			}
			var live bool
			must(t, p.admin.QueryRow(p.ctx, "SELECT clock_timestamp()<$1::timestamptz", cut).Scan(&live))
			if !live {
				t.Fatal("实际用权前代理已到期")
			}
			_, e := p.admin.Exec(p.ctx, "SELECT pg_sleep(greatest(0,extract(epoch from ($1::timestamptz-clock_timestamp())))::double precision+0.05)", next)
			must(t, e)
		}()
		got := <-done
		p.clock.PayAccessControl = original
		status, added := 403, 0
		if gap == 0 {
			status, added = 200, 1
		}
		revisions, receipts := p.count(post, key)
		if got.err != nil || got.status != status || revisions != added || receipts != added {
			t.Fatalf("接替间隔 %v，得到 %d %v 核定和回执 %d/%d", gap, got.status, got.err, revisions, receipts)
		}
		p.revoke(id)
		if gap == 0 {
			p.clerk.call("POST", payPath(post), in, key, 200)
			if a, b := p.count(post, key); a != 1 || b != 1 {
				t.Fatal("原号重送产生了重复核定")
			}
			p.revoke(p.secondaryReadGrant)
			p.clerk.call("POST", payPath(post), in, key, 404)
		}
	}
}
