//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"net/url"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// The payment lock is held by a separate connection. Let the actual deadline
// elapse only after observing that the HTTP operation is waiting for that lock.
func (w bonusWorkbook) waitForPayment327(line planBody, period string, revision int) {
	x := w.x
	t, h := x.t, x.f
	t.Helper()
	input := planBody{"action": "CORRECT", "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": revision, "amountCents": 1600000, "assignmentId": x.id, "reason": "在途等锁验证"}
	state := func() int {
		return h.scalar(`SELECT (SELECT count(*) FROM compensation.bonus_receipt)+(SELECT count(*) FROM compensation.bonus_allocation)+(SELECT count(*) FROM compensation.bonus_grant_revision)+(SELECT count(*) FROM compensation.bonus_revision_outbox)`)
	}
	before := state()
	for _, want := range []int{409, 401, 403} {
		b := h.login("admin", h.password)
		var deadline time.Time
		var binding a.VersionBinding
		issue := func(until *time.Time) string {
			tx, err := h.admin.Begin(h.ctx)
			must(t, err)
			defer tx.Rollback(h.ctx)
			id := f.NewID()
			from := time.Now().Add(-time.Minute)
			_, err = accessdb.ChangeAssignment(h.ctx, tx, h.instance, a.AssignmentChange{Operation: "issue", ID: id, RequestID: f.NewID(), Actor: b.subject, Subject: b.subject, Source: "duty", Purpose: "bonus", Binding: binding, ValidFrom: &from, ValidUntil: until})
			must(t, err)
			must(t, tx.Commit(h.ctx))
			return id
		}
		var grant string
		switch want {
		case 401:
			u, err := url.Parse(h.server.URL)
			must(t, err)
			digest := sha256.Sum256([]byte(b.client.Jar.Cookies(u)[0].Value))
			must(t, h.admin.QueryRow(h.ctx, `UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '2 seconds' WHERE instance_id=$1 AND principal_id=$2 AND token_digest=$3 RETURNING idle_expires_at`, h.instance, b.subject, digest[:]).Scan(&deadline))
		case 403:
			var original string
			must(t, h.admin.QueryRow(h.ctx, `SELECT p.grant_id,r.role_id,r.scope_id,r.fields_id FROM access.bound_permission p JOIN access.grant_revision r USING(instance_id,grant_id) WHERE p.principal_id=$1 AND p.action='bonus.grant' ORDER BY r.revision DESC`, b.subject).Scan(&original, &binding.Role, &binding.Scope, &binding.Fields))
			must(t, bootstrap.ChangeAccess(h.ctx, h.admin, bootstrap.AccessChange{Instance: h.instance, Login: "admin", Operation: "revoke", GrantID: original}))
			deadline = time.Now().Add(2 * time.Second)
			grant = issue(&deadline)
		}
		tx, err := h.admin.Begin(h.ctx)
		must(t, err)
		defer tx.Rollback(h.ctx)
		key := f.NewID()
		must(t, dbtx.Lock(dbtx.With(h.ctx, tx), "payment/"+h.instance+"/"+line["personId"].(string)+"/"+period))
		done := make(chan struct{})
		var code int
		var result planBody
		var responseErr error
		go func() { defer close(done); code, result, responseErr = b.response("POST", w.path, input, key) }()
		start := time.Now()
		waitForBlockedTransaction(t, h, tx.Conn().PgConn().PID())
		if want == 403 {
			waitForStoredGrantExpiry(t, h, tx, grant)
		} else if want == 401 {
			_, err := tx.Exec(h.ctx, "SELECT pg_sleep_until($1::timestamptz)", deadline)
			must(t, err)
		}
		must(t, tx.Rollback(h.ctx))
		<-done
		must(t, responseErr)
		t.Logf("M09 等付款锁 %v 状态 %d", time.Since(start), code)
		if code != want || (want != 409 && result["code"] == "BONUS_PAYMENT_PENDING") || state() != before {
			t.Fatalf("等锁后预期 %d 且无新增，实际 %d %v", want, code, result)
		}
		if want == 403 {
			issue(nil)
		}
	}
}
