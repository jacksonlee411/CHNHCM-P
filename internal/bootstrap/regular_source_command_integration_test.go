//go:build integration

package bootstrap_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Commands, grants and their receipts cross the actual application handlers.
// This disposable instance is separate from the calculation and reversal cases.
func TestRegularSourceCommandsHTTP(t *testing.T) {
	x := jointPayroll(t)
	db := x.f
	entity := x.sample.entity
	group := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "SOURCE", "name": "原件核对组", "employerId": entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
	m := newQueryManager(db, x.sample.bu)
	mux := bootstrap.RegularTestMux(db.runtime)
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	request := func(t *testing.T, b *browser, path, key string, cmd planBody, want int, out any) []byte {
		t.Helper()
		buf := new(bytes.Buffer)
		method := "GET"
		if cmd != nil {
			method = "POST"
			must(t, json.NewEncoder(buf).Encode(cmd))
		}
		r := httptest.NewRequest(method, "/api/v1/"+path, buf)
		for _, cookie := range b.client.Jar.Cookies(origin) {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", b.csrf)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s expected %d got %d %.170s", method, path, want, w.Code, w.Body.String())
		}
		if out != nil {
			must(t, json.Unmarshal(w.Body.Bytes(), out))
		}
		return w.Body.Bytes()
	}
	cred := f.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value}
	digest := sha256.Sum256([]byte(cred.Token))
	stamp := func() time.Time {
		var at time.Time
		must(t, db.admin.QueryRow(db.ctx, "SELECT last_seen_at FROM access.session WHERE instance_id=$1 AND principal_id=$2 AND token_digest=$3", db.instance, m.account, digest[:]).Scan(&at))
		return at
	}
	deadline := func() time.Time {
		var v time.Time
		must(t, db.admin.QueryRow(db.ctx, "SELECT idle_expires_at FROM access.session WHERE instance_id=$1 AND principal_id=$2 AND token_digest=$3", db.instance, m.account, digest[:]).Scan(&v))
		return v
	}
	probe := func(t *testing.T, domain string, allow, canWrite bool) {
		t.Helper()
		before := stamp()
		expires := deadline()
		defer func() {
			if !before.Equal(stamp()) || !expires.Equal(deadline()) {
				t.Error("workspace changed session activity", domain)
			}
		}()
		path := domain + "/workspace"
		reject := func(status int) {
			t.Helper()
			if body := request(t, m.clerk, path, "", nil, status, nil); bytes.Contains(body, []byte("capabilities")) {
				t.Fatalf("workspace returned capabilities after %d", status)
			}
		}
		request(t, m.clerk, path+"?active=true", "", nil, 400, nil)
		v, e := bootstrap.RegularEntryForTest(db.ctx, db.runtime, cred, domain)
		if !before.Equal(stamp()) {
			t.Fatal("passive check renewed idle deadline", domain)
		}
		if !allow && domain != "payroll" {
			var fault *f.Fault
			if v != nil || !errors.As(e, &fault) || fault.Status != 403 && fault.Status != 404 {
				t.Fatal("hidden workspace", domain, v, e)
			}
			want := map[string]int{"tax": 403, "contribution": 404}[domain]
			if fault.Status != want {
				t.Fatal(domain, fault)
			}
			reject(want)
			return
		}
		must(t, e)
		var w struct{ Capabilities map[string]c.Capability }
		request(t, m.clerk, path, "", nil, 200, &w)
		for i := 0; i < 2; i++ {
			var next struct{ Capabilities map[string]c.Capability }
			request(t, m.clerk, path, "", nil, 200, &next)
			if !maps.Equal(w.Capabilities, next.Capabilities) {
				t.Fatal("unstable projection", domain)
			}
		}
		saved := mux
		defer func() { mux = saved }()
		// M12 performs an additional check before reading the enterprise.
		// Inject terminal faults only after that check passed.
		checks := 1
		if domain == "contribution" {
			checks++
			mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard {
				return originalFinish{g, func() error { return f.Fail(403, "END_CHECK", "入口复核失败") }}
			})
			var early f.Fault
			request(t, m.clerk, path, "", nil, 503, &early)
			if early.Code != "CONTRIBUTION_VERIFICATION" {
				t.Fatal("unverified enterprise", early)
			}
		}
		for _, status := range []int{401, 403, 503} {
			hits := 0
			mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard {
				return originalFinish{g, func() error {
					hits++
					if hits < checks {
						return nil
					}
					return f.Fail(status, "END_CHECK", "入口复核失败")
				}}
			})
			reject(status)
			if hits != checks {
				t.Fatal("missing final check", domain, hits)
			}
		}
		finished := 0
		mux = bootstrap.AbortWorkspaceMux(db.runtime, checks, &finished)
		reject(503)
		if finished != checks {
			t.Fatal("failed before commit", domain, finished)
		}
		wantProjection := map[string]c.Capability{domain + ".setup.read": {Allowed: allow}, domain + ".read": {}}
		if canWrite {
			wantProjection[domain+".setup"] = c.Capability{Allowed: true}
		}
		if domain == "payroll" {
			wantProjection = map[string]c.Capability{"payroll.read": {Allowed: true}, "payroll.run": {}, "payroll.seal": {}, "payroll.reverse": {},
				"payroll.accumulator.read": {Allowed: allow}, "payroll.accumulator.configure": {Allowed: canWrite}, "payroll.accumulator.opening": {}, "payroll.accumulator.correct": {}}
		}
		if !maps.Equal(w.Capabilities, wantProjection) {
			t.Fatal("wrong grants", w.Capabilities, wantProjection)
		}
		keys := []string{domain + ".setup.read", domain + ".read"}
		if domain == "payroll" {
			keys = []string{"payroll.accumulator.read", "payroll.read"}
		}
		for i, k := range keys {
			actual, ok := w.Capabilities[k]
			visible, found := v[k]
			want := i == 0 && allow || i == 1 && domain == "payroll"
			if !ok || !found || actual.Allowed != visible || visible != want {
				t.Fatal("entry and workspace disagree", k, v, w)
			}
		}
	}
	if v, e := bootstrap.RegularEntryForTest(db.ctx, db.runtime, cred, "taxLinks"); v != nil || e == nil {
		t.Fatal("accepted non-workspace domain")
	}
	const day = "2025-07-01"
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: entity}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
	payroll := func(action string) a.ManagementCommand {
		role := m.payrollRole(action, action)
		return a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}
	}
	setup := func(domain, field string, read bool) a.ManagementCommand {
		action, r, w := domain+".setup", "", field
		if read {
			action, r, w = action+".read", field, ""
		}
		role := m.cmd(m.root, firstRole(a.Definition{TargetKind: domain + "_principal", TargetID: entity, StatutoryAt: day}, action, r, w), 200)["target"].(string)
		return a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}
	}
	issue := func(cmd a.ManagementCommand) string {
		cmd.Request = f.NewID()
		return m.cmd(m.root, cmd, 200)["target"].(string)
	}
	if body := request(t, m.clerk, "payroll/workspace", "", nil, 403, nil); bytes.Contains(body, []byte("capabilities")) {
		t.Fatal("payroll projection before grant")
	}
	issue(payroll("payroll.read"))
	socialRead := setup("contribution", "contributionSetup", true)
	socialReadID := issue(socialRead)
	var choices c.Page[c.Choice]
	request(t, m.clerk, "contribution/choices?purpose=principal&businessAt="+day, "", nil, 200, &choices)
	var version string
	for _, v := range choices.Items {
		if v.ID == entity {
			version = v.SourceVersion
		}
	}
	if !f.ValidID(version) {
		t.Fatal("missing principal version")
	}
	counts := func() [6]int {
		return [6]int{
			db.scalar("SELECT count(*) FROM payroll.balance_definition"), db.scalar("SELECT count(*) FROM payroll.regular_receipt"),
			db.scalar("SELECT count(*) FROM tax.source_record"), db.scalar("SELECT count(*) FROM tax.command_receipt"),
			db.scalar("SELECT count(*) FROM contribution.source_record"), db.scalar("SELECT count(*) FROM contribution.command_receipt"),
		}
	}
	for index, tc := range []struct {
		domain, path, kind, field string
		create                    planBody
		edit                      any
		read, write               a.ManagementCommand
	}{
		{"payroll", "balance-definitions", "balanceDefinition", "name", planBody{"from": day, "code": "GROSS_TEST", "name": "合成工资", "currency": "CNY", "dimension": "person", "stage": "gross", "members": []planBody{{"member": "GROSS", "sign": 1}}}, "合成工资更正", payroll("payroll.accumulator.read"), payroll("payroll.accumulator.configure")},
		{"tax", "registrations", "registration", "registration", planBody{"from": day, "authorityId": entity, "purposeVersion": version, "registration": planBody{"region": "SH", "registrationNo": "SH01"}}, planBody{"region": "SH", "registrationNo": "SH02"}, setup("tax", "taxSetup", true), setup("tax", "taxSetup", false)},
		{"contribution", "policies", "policy", "policy", planBody{"from": day, "until": "2025-09-01", "authorityId": entity, "purposeVersion": version, "policy": planBody{"region": "SH", "kind": "injury", "published": day, "reference": "合成工伤", "lowerCents": 738400, "upperCents": 3692100, "employeeBps": 0, "employerBps": 20}}, planBody{"region": "SH", "kind": "injury", "published": day, "reference": "更正工伤", "lowerCents": 738400, "upperCents": 3692100, "employeeBps": 0, "employerBps": 20}, socialRead, setup("contribution", "contributionSetup", false)},
	} {
		t.Run(tc.domain, func(t *testing.T) {
			read := socialReadID
			if tc.domain != "contribution" {
				read = issue(tc.read)
			}
			write := issue(tc.write)
			probe(t, tc.domain, true, true)
			path := tc.domain + "/" + tc.path
			base := tc.domain + "/command-receipts/"
			unseen := request(t, m.clerk, base+f.NewID(), "", nil, 404, nil)
			want := counts()
			var id, rev, key string
			type evidence struct {
				key, revision string
				cmd           planBody
			}
			var originals []evidence
			var cmd planBody
			for _, action := range []string{"create", "correct", "delete"} {
				key = f.NewID()
				cmd = maps.Clone(tc.create)
				if action != "create" {
					cmd["id"], cmd["expectedRevision"], cmd[tc.field] = id, rev, tc.edit
				}
				if action == "delete" {
					cmd = planBody{"id": id, "expectedRevision": rev}
				}
				cmd["action"] = action
				bad := maps.Clone(cmd)
				bad["requestId"] = key
				request(t, m.clerk, path, key, bad, 400, nil)
				if counts() != want {
					t.Fatal("malformed command wrote data")
				}
				var first, again struct{ ID, Revision, Previous string }
				beforeWrite := stamp()
				request(t, m.clerk, path, key, cmd, 200, &first)
				if !stamp().After(beforeWrite) {
					t.Fatal("active command did not record activity", tc.domain)
				}
				if !f.ValidID(first.ID) || !f.ValidID(first.Revision) || id != "" && first.ID != id || first.Previous != rev {
					t.Fatal("wrong version chain", first)
				}
				id, rev = first.ID, first.Revision
				request(t, m.clerk, path, key, cmd, 200, &again)
				if first != again {
					t.Fatal("replay changed original")
				}
				var receipt c.Receipt
				beforeRead, expires := stamp(), deadline()
				request(t, m.clerk, base+key, "", nil, 200, &receipt)
				if !stamp().Equal(beforeRead) || !deadline().Equal(expires) {
					t.Fatal("passive receipt changed session activity", tc.domain)
				}
				if receipt.RequestID != key || receipt.Action != action || receipt.Original.Kind != tc.kind || receipt.Original.ID != id || receipt.Original.Revision != rev {
					t.Fatal("bad receipt", receipt)
				}
				hidden := request(t, x.b, base+key, "", nil, 404, nil)
				if !bytes.Equal(hidden, unseen) {
					t.Fatal("receipt existence leaked")
				}
				changed := maps.Clone(cmd)
				if action == "create" {
					changed[tc.field] = tc.edit
				} else {
					if action == "correct" {
						changed[tc.field] = tc.create[tc.field]
					} else {
						changed = maps.Clone(tc.create)
						changed["action"], changed["id"], changed["expectedRevision"] = "correct", id, first.Previous
					}
				}
				request(t, m.clerk, path, key, changed, 409, nil)
				want[2*index]++
				want[2*index+1]++
				if counts() != want {
					t.Fatal("unexpected effects", counts(), want)
				}
				originals = append(originals, evidence{key, rev, cmd})
				t.Log(action, key, id, rev)
			}
			for _, original := range originals {
				var got struct{ ID, Revision string }
				request(t, m.clerk, path, original.key, original.cmd, 200, &got)
				if got.ID != id || got.Revision != original.revision || counts() != want {
					t.Fatal("replay after deletion changed original")
				}
			}
			for _, grant := range []string{write, read} {
				firstRevoke(m.managementFixture, m.account, grant)
				probe(t, tc.domain, grant == write, false)
				for _, original := range originals {
					hidden := request(t, m.clerk, base+original.key, "", nil, 404, nil)
					if !bytes.Equal(hidden, unseen) {
						t.Fatal("withdrawn receipt leaked")
					}
					status := 404
					if tc.domain == "tax" || tc.domain == "payroll" && original.cmd["action"] != "delete" {
						status = 403
					}
					request(t, m.clerk, path, original.key, original.cmd, status, nil)
					if counts() != want {
						t.Fatal("effects after withdrawal")
					}
				}
				if grant == write {
					issue(tc.write)
					for _, original := range originals {
						request(t, m.clerk, base+original.key, "", nil, 200, nil)
					}
				}
			}
		})
	}

	db.exec("UPDATE access.session SET idle_expires_at=last_seen_at WHERE instance_id=$1 AND principal_id=$2 AND token_digest=$3", db.instance, m.account, digest[:])
	for _, domain := range []string{"payroll", "tax", "contribution"} {
		v, e := bootstrap.RegularEntryForTest(db.ctx, db.runtime, cred, domain)
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Status != 401 || v != nil {
			t.Fatal("expired catalogue entry not cleared", domain, v, e)
		}
		request(t, m.clerk, domain+"/workspace", "", nil, 401, nil)
	}
}
