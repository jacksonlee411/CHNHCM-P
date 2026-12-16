//go:build integration

package bootstrap_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Exercise an ordinary group grant, with no directed employment grants.
// Only the disposable fixture's session clock is changed. The original
// grant, definition and command receipt must survive failed deliveries.
func TestRegularPayrollSessionFinish(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "期末会话")
	x.period("2027-04", "CALENDAR")
	db := x.f
	m := newQueryManager(db, x.sample.bu)
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: x.group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: x.group["id"].(string)}}}
	for _, action := range []string{"payroll.read", "payroll.accumulator.read", "payroll.accumulator.configure"} {
		role := m.payrollRole("核验 "+action, action)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}, 200)
	}
	origin, err := url.Parse(db.server.URL)
	must(t, err)
	auth := func(b *browser) f.Credentials {
		return f.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value, CSRF: b.csrf, Write: true}
	}
	store := db.runtime.Payroll.(*paydb.Store)
	mux := bootstrap.RegularTestMux(db.runtime)
	key := f.NewID()
	in := p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: "gross", Name: "会话截止合成累计", Dimension: "person", Currency: "CNY", Stage: "gross", Members: []p.BalanceMember{{Member: "GROSS", Sign: 1}}}}
	initial, err := store.DefineBalance(db.ctx, auth(m.clerk), key, in)
	must(t, err)
	t.Log("original", key, initial.Revision)
	const path = "/api/v1/payroll/balance-definitions"
	type attempt struct {
		key string
		cmd p.BalanceDefinitionCommand
	}
	var retries []attempt
	for _, surface := range []string{"service", "http"} {
		for _, action := range []string{"list", "replay", "create"} {
			for _, deadline := range []string{"idle", "absolute"} {
				t.Run(surface+"/"+action+"/"+deadline, func(t *testing.T) {
					b := db.login("query-clerk", m.password)
					cred := auth(b)
					digest := sha256.Sum256([]byte(cred.Token))
					guard, err := db.admin.Begin(db.ctx)
					must(t, err)
					defer guard.Rollback(db.ctx)
					var session string
					var seen time.Time
					must(t, guard.QueryRow(db.ctx, `SELECT session_id::text,last_seen_at FROM access.session WHERE instance_id=$1 AND principal_id=$2 AND token_digest=$3 FOR UPDATE`, db.instance, m.account, digest[:]).Scan(&session, &seen))
					requestID, cmd := key, in
					if action == "create" {
						requestID, cmd.Code = f.NewID(), "gross_"+surface+"_"+deadline
						retries = append(retries, attempt{requestID, cmd})
					}
					body, err := json.Marshal(cmd)
					must(t, err)
					method, target := "POST", path
					if action == "list" {
						method, target, body = "GET", path+"?businessAt=2027-04-01", nil
					}
					req := httptest.NewRequest(method, target, bytes.NewReader(body))
					for _, cookie := range b.client.Jar.Cookies(origin) {
						req.AddCookie(cookie)
					}
					req.Header.Set("X-CSRF-Token", b.csrf)
					req.Header.Set("Content-Type", "application/json")
					if method == "POST" {
						req.Header.Set("Idempotency-Key", requestID)
					}
					result := make(chan error, 1)
					go func() {
						if surface == "http" {
							rec := httptest.NewRecorder()
							mux.ServeHTTP(rec, req)
							if rec.Code != 401 || strings.Contains(rec.Body.String(), initial.Revision) || strings.Contains(rec.Body.String(), cmd.Name) || strings.Contains(rec.Body.String(), `"items"`) {
								result <- errors.New("expected 401 without payroll data")
								return
							}
							result <- nil
							return
						}
						var fault *f.Fault
						if action == "list" {
							cred.Write = false
							got, err := store.BalanceDefinitions(db.ctx, cred, "2027-04-01", "", false, 1)
							if !errors.As(err, &fault) || fault.Status != 401 || !reflect.DeepEqual(got, p.RegularPage[p.BalanceDefinition]{}) {
								result <- errors.New("list must return 401 and zero page")
								return
							}
						} else {
							got, err := store.DefineBalance(db.ctx, cred, requestID, cmd)
							if !errors.As(err, &fault) || fault.Status != 401 || !reflect.DeepEqual(got, p.BalanceDefinition{}) {
								result <- errors.New("command must return 401 and zero definition")
								return
							}
						}
						result <- nil
					}()
					waitForBlockedTransaction(t, db, guard.Conn().PgConn().PID())
					if db.scalar(`SELECT count(*) FROM pg_locks
                     WHERE locktype='advisory' AND granted AND objsubid=1
                     AND classid::bigint=(hashtextextended($1,0)>>32 & 4294967295)
                     AND objid::bigint=(hashtextextended($1,0) & 4294967295)
                     AND $2::int=ANY(pg_blocking_pids(pid))`, "payroll/config/"+db.instance, guard.Conn().PgConn().PID()) != 1 {
						t.Fatal("blocked before reaching payroll session completion")
					}
					_, err = guard.Exec(db.ctx, `UPDATE access.session SET idle_expires_at=last_seen_at,
                       absolute_expires_at=CASE WHEN $2 THEN last_seen_at ELSE absolute_expires_at END WHERE session_id=$1`, session, deadline == "absolute")
					must(t, err)
					must(t, guard.Commit(db.ctx))
					must(t, <-result)
					if db.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND idle_expires_at=last_seen_at AND last_seen_at=$2 AND (absolute_expires_at=last_seen_at)=$3", session, seen, deadline == "absolute") != 1 ||
						db.scalar("SELECT count(*) FROM payroll.balance_definition") != 1 ||
						db.scalar("SELECT count(*) FROM payroll.regular_receipt") != 1 ||
						db.scalar("SELECT count(*) FROM payroll.regular_receipt WHERE request_id=$1 AND revision=$2", key, initial.Revision) != 1 {
						t.Fatal("session extended, original replaced or failed write committed")
					}
				})
			}
		}
	}
	b := db.login("query-clerk", m.password)
	restored, err := store.DefineBalance(db.ctx, auth(b), key, in)
	must(t, err)
	if restored.Revision != initial.Revision {
		t.Fatal("lost original receipt")
	}
	for _, r := range retries {
		value, err := store.DefineBalance(db.ctx, auth(b), r.key, r.cmd)
		must(t, err)
		if !f.ValidID(value.Revision) || value.Code != r.cmd.Code {
			t.Fatal("retry lost original payload")
		}
		t.Log("retried", r.key, value.Revision)
	}
	cred := auth(b)
	cred.Write = false
	page, err := store.BalanceDefinitions(db.ctx, cred, "2027-04-01", "", false, 1)
	must(t, err)
	if len(page.Items) != 1+len(retries) || db.scalar("SELECT count(*) FROM payroll.regular_receipt") != 1+len(retries) {
		t.Fatal("missing restored commands")
	}
}
