//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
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
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type consumerProbe struct {
	a.BasePayAuthorizer
	st.PayAssignments
	visits             int
	failAt             int
	postErr, rightsErr error
	target             string
	terms              []a.QueryTerm
	denyAt             int
}

func (c *consumerProbe) PayAssignment(ctx context.Context, enterprise, subject, id, at, today string, write bool) (st.PayAssignment, error) {
	if id == c.target && c.postErr != nil {
		return st.PayAssignment{}, c.postErr
	}
	return c.PayAssignments.PayAssignment(ctx, enterprise, subject, id, at, today, write)
}
func (c *consumerProbe) BasePayRights(ctx context.Context, subject string, term a.QueryTerm) (a.BasePayRights, error) {
	if term.Assignment == c.target {
		c.visits++
		c.terms = append(c.terms, term)
		if c.visits == c.denyAt {
			return a.BasePayRights{}, nil
		}
		if c.rightsErr != nil && c.visits == c.failAt {
			return a.BasePayRights{}, c.rightsErr
		}
	}
	return c.BasePayAuthorizer.BasePayRights(ctx, subject, term)
}

func (x *payrollCase) pendingAssessment(b *browser, path string) (int, planBody, error) {
	origin, e := url.Parse(x.f.server.URL)
	if e != nil {
		return 0, nil, e
	}
	req := httptest.NewRequest("GET", path, nil)
	for _, cookie := range b.client.Jar.Cookies(origin) {
		req.AddCookie(cookie)
	}
	req.Header.Set("X-CHNHCM-Request-ID", f.NewID())
	resp := httptest.NewRecorder()
	bootstrap.RegularTestMux(x.f.runtime).ServeHTTP(resp, req)
	var value planBody
	e = json.Unmarshal(resp.Body.Bytes(), &value)
	return resp.Code, value, e
}

func TestPayrollOriginalConsumers139(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "工资来源定向读")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "1000")
	desk := x.term + "/settlement?periodId=" + period
	candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
	seal := x.importPriorPublication(candidate["id"].(string))
	if seal["contribution"].(planBody)["amountCents"] != float64(100000) || seal["tax"].(planBody)["amountCents"] != float64(0) {
		t.Fatal("unexpected legacy amounts")
	}
	before := x.financialCounts()
	t.Log("assignment", x.id, "period", period, "prior", seal["id"])
	paths := map[string]string{}
	for _, kind := range []string{"tax", "contribution"} {
		revision := seal[kind].(planBody)["revision"].(string)
		t.Log(kind, "adopted", revision)
		paths[kind] = "/api/v1/" + kind + "/assignments/" + x.id + "/assessment?month=" + month + "&revision=" + revision
	}
	rt := x.f.runtime
	store := rt.Payroll.(*paydb.Store)
	m := newQueryManager(x.f, x.sample.bu)
	origin, err := url.Parse(x.f.server.URL)
	must(t, err)
	cred := f.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value}
	employment := m.role("employment", "enterprise", m.enterprise)
	m.grant(employment, x.id, "duty", nil)
	base := m.role("basepay", "enterprise", m.enterprise)
	history := m.role("basepay.history", "enterprise", m.enterprise)
	pay := m.role("payroll", "enterprise", m.enterprise)
	grantPay := func() string {
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: pay.ID, ConfigID: pay.ID, Source: "duty"}, 200)["target"].(string)
	}
	amount := grantPay()
	menu := func(id string, read, hist bool) {
		t.Helper()
		v, e := store.Menu(x.f.ctx, cred, id)
		must(t, e)
		got := m.clerk.call("GET", payrollAPI+"/access?assignmentId="+id, nil, "", 200)
		if v.Read != read || v.History != hist || v.Run || got["read"] != read || (got["history"] == true) != hist || got["run"] != false {
			t.Fatal("menu", id, v, got)
		}
	}
	direct := func(status int) {
		t.Helper()
		for _, kind := range []string{"tax", "contribution"} {
			path := paths[kind]
			rev := seal[kind].(planBody)["revision"]
			val, e := bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
			code, body, readErr := x.pendingAssessment(m.clerk, path)
			must(t, readErr)
			if code != status {
				t.Fatal(kind, "pending", code, status, body)
			}
			// The live route and the bootstrap contract now use identical
			// concealment for an inaccessible or missing original.
			existing := m.clerk.call("GET", path, nil, "", status)
			if status == 404 && (existing["code"] != "STATUTORY_ORIGINAL" || existing["record"] != nil || !reflect.DeepEqual(existing, body)) {
				t.Fatal("inconsistent hidden statutory original", existing, body)
			}
			if status == 200 {
				must(t, e)
				raw, err := json.Marshal(val)
				must(t, err)
				var got planBody
				must(t, json.Unmarshal(raw, &got))
				if existing["record"].(planBody)["revision"] != rev || body["record"].(planBody)["revision"] != rev || got["record"].(planBody)["revision"] != rev {
					t.Fatal("different revision", kind, body)
				}
			} else {
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status != status || val != nil || body["code"] != "STATUTORY_ORIGINAL" || body["record"] != nil || strings.Contains(fmt.Sprint(body), rev.(string)) {
					t.Fatal("legacy access", kind, val, e, body)
				}
			}
		}
	}
	view := func() int {
		t.Helper()
		orig := store.PayAccess
		probe := &consumerProbe{BasePayAuthorizer: orig, target: x.id}
		store.PayAccess = probe
		defer func() { store.PayAccess = orig }()
		v, e := store.SettlementView(x.f.ctx, cred, x.id, period, false)
		must(t, e)
		n := probe.visits
		body := m.clerk.call("GET", desk, nil, "", 200)
		var other p.SettlementView
		bytes, e := json.Marshal(body)
		must(t, e)
		must(t, json.Unmarshal(bytes, &other))
		for _, d := range []p.SettlementView{v, other} {
			if len(d.Results) != 1 || d.Results[0].ID != seal["id"] || d.CanTax || d.CanContribute {
				t.Fatal("historical result", d)
			}
			for kind, basis := range map[string]p.StatutoryBasis{"tax": d.Results[0].Tax, "contribution": d.Results[0].Contribution} {
				if !basis.CanReadOriginal || basis.Revision != seal[kind].(planBody)["revision"] {
					t.Fatal(kind, basis)
				}
			}
		}
		for _, term := range probe.terms {
			if !term.DirectedOnly || term.CurrentDay != time.Now().In(f.Shanghai).Format(time.DateOnly) || term.CurrentDepartment != x.sample.dep || term.Department != term.CurrentDepartment || term.Person != x.sample.person {
				t.Fatal("not a directed current post", term)
			}
		}
		if n < 3 || probe.visits != 2*n {
			t.Fatal("projection rights checks", n, probe.visits)
		}
		t.Log("full projection rights calls", n)
		return n
	}
	// The population grants are genuine, even though they do not provide
	// the assignment-specific authorization required here.
	population := &a.PayScope{Departments: []a.ScopeValue{{ID: x.sample.dep}}, Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}, PlanMode: "none"}
	for _, kind := range []string{"employment", "basepay"} {
		role := m.role(kind, "assignment_population", m.instance)
		id := m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: population}, 200)["target"]
		t.Log(kind, "population", id)
	}
	menu(x.id, false, false)
	direct(404)
	current := m.grant(base, x.id, "duty", nil)
	menu(x.id, true, false)
	direct(404)
	past := m.grant(history, x.id, "duty", nil)
	t.Log("payroll.read", amount, "basepay.read", current, "basepay.history", past)
	menu(x.id, true, true)
	direct(200)
	n := view()
	m.revoke(past)
	menu(x.id, true, false)
	direct(404)
	m.revoke(amount)
	direct(404)
	past = m.grant(history, x.id, "duty", nil)
	direct(404)
	amount = grantPay()
	t.Log("restored history, amount", past, amount)
	direct(200)
	menu(x.id, true, true)
	m.revoke(current)
	menu(x.id, true, true) // history role explicitly carries read
	direct(200)
	if view() != n {
		t.Fatal("read role shadowed history")
	}
	menu(f.NewID(), false, false)
	for kind, path := range paths {
		missing := strings.Split(path, "&revision=")[0] + "&revision=" + f.NewID()
		code, body, er := x.pendingAssessment(m.clerk, missing)
		must(t, er)
		if code != 404 {
			t.Fatal("missing", kind, code)
		}
		if body["record"] != nil {
			t.Fatal("missing original", kind)
		}
	}
	x.checkConsumerFaults(t, m, cred, paths, desk, period, n)
	direct(200)
	view()
	x.checkConsumerWorktime(t, m, cred)
	// The actual additional job starts outside the imported payroll month.
	side := x.secondPost("2027-06-01")
	m.grant(employment, side.id, "duty", nil)
	menu(side.id, false, false)
	sideHistory := m.grant(history, side.id, "duty", nil)
	menu(x.id, true, true)
	menu(side.id, true, true)
	m.revoke(past)
	menu(x.id, false, false)
	menu(side.id, true, true)
	direct(404)
	past = m.grant(history, x.id, "duty", nil)
	m.revoke(sideHistory)
	menu(x.id, true, true)
	menu(side.id, false, false)
	direct(200)
	t.Log("additional assignment", side.id, "history", sideHistory, "restored main", past)
	if before != x.financialCounts() {
		t.Fatal("financial records changed")
	}
}

func (x *payrollCase) checkConsumerFaults(t *testing.T, m *queryManager, cred f.Credentials, paths map[string]string, desk, period string, n int) {
	rt := x.f.runtime
	store := rt.Payroll.(*paydb.Store)
	oldRights, oldPosts := store.PayAccess, store.Assignments
	replace := func(t *testing.T) *consumerProbe {
		pr := &consumerProbe{BasePayAuthorizer: oldRights, PayAssignments: oldPosts, target: x.id}
		store.PayAccess, store.Assignments = pr, pr
		reset := bootstrap.ReplacePayrollOriginalReaderForTest(rt, pr, pr)
		t.Cleanup(func() { reset(); store.PayAccess, store.Assignments = oldRights, oldPosts })
		return pr
	}
	failure := func(t *testing.T, body planBody, err error, status, want int) {
		t.Helper()
		var fault *f.Fault
		if status != want || !errors.As(err, &fault) || fault.Status != want {
			t.Errorf("consumer error got %d %v want %d", status, err, want)
		}
		for _, field := range []string{"record", "amountCents", "results", "candidates", "needsReview", "read", "canReadOriginal", "revision", "PRIVATE_ORIGIN", "private-origin", "internal-failure"} {
			if _, ok := body[field]; ok || strings.Contains(fmt.Sprint(body), field) && (strings.Contains(field, "-") || field == "PRIVATE_ORIGIN") {
				t.Errorf("partial response %s", field)
			}
		}
	}
	for _, idx := range []int{n - 1, n} {
		t.Run(fmt.Sprintf("late-denial-%d", idx), func(t *testing.T) {
			pr := replace(t)
			pr.denyAt = idx
			v, e := store.SettlementView(x.f.ctx, cred, x.id, period, false)
			must(t, e)
			pr.visits = 0
			status, body, e := m.clerk.response("GET", desk, nil, "")
			must(t, e)
			if status != 200 {
				t.Fatal(status)
			}
			b, e := json.Marshal(body)
			must(t, e)
			var h p.SettlementView
			must(t, json.Unmarshal(b, &h))
			kind, want := "tax", int64(0)
			if idx == n {
				kind, want = "contribution", 100000
			}
			rows, ok := body["results"].([]any)
			if !ok || len(rows) != 1 {
				t.Fatal("missing payroll result")
			}
			row, ok := rows[0].(planBody)
			if !ok {
				t.Fatal("wrong payroll record")
			}
			raw, ok := row[kind].(planBody)
			if !ok {
				t.Fatal("missing amount-only basis")
			}
			if len(raw) != 1 || raw["amountCents"] != float64(want) {
				t.Fatal("amount-only response", kind, raw)
			}
			for _, out := range []p.SettlementView{v, h} {
				if len(out.Results) != 1 {
					t.Fatal("hidden whole payroll")
				}
				lost, other := out.Results[0].Tax, out.Results[0].Contribution
				if idx == n {
					lost, other = other, lost
				}
				if lost != (p.StatutoryBasis{Amount: want}) || !other.CanReadOriginal || other.Revision == "" {
					t.Fatal("expected amount only on one basis", lost, other)
				}
			}
		})
	}
	t.Run("other-bearer", func(t *testing.T) {
		origin, parseErr := url.Parse(x.f.server.URL)
		must(t, parseErr)
		unknown := errors.New("internal-failure")
		absent := f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用")
		for _, tc := range []struct {
			cause error
			want  int
		}{
			{absent, 404}, {errors.Join(unknown, absent), 503}, {errors.Join(absent, unknown), 503},
			{f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-origin"), 503},
		} {
			func() {
				hits := 0
				defer bootstrap.OtherBearerForTest(rt, tc.cause, &hits)()
				for kind, detail := range paths {
					path, _, _ := strings.Cut(detail, "&revision=")
					hits = 0
					for _, pending := range []bool{false, true} {
						get := bootstrap.ReadLegacyOriginalForTest
						if pending {
							get = bootstrap.ReadPayrollOriginalForTest
						}
						val, e := get(rt, f.Credentials{Token: x.b.client.Jar.Cookies(origin)[0].Value}, kind, x.id, path)
						if val != nil {
							t.Fatal("bearer leak", kind)
						}
						var status int
						var body planBody
						var er error
						if pending {
							status, body, er = x.pendingAssessment(x.b, path)
						} else {
							status, body, er = x.b.response("GET", path, nil, "")
						}
						must(t, er)
						failure(t, body, e, status, tc.want)
					}
					if hits != 4 {
						t.Errorf("bearer recheck %s hits=%d", kind, hits)
					}
				}
			}()
		}
	})
	t.Run("outer-session", func(t *testing.T) {
		hits := 0
		defer bootstrap.ExpireOuterForTest(rt, &hits)()
		for kind, path := range paths {
			val, e := bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
			status, raw, er := x.pendingAssessment(m.clerk, path)
			must(t, er)
			failure(t, raw, e, status, 403)
			if val != nil {
				t.Fatal("outer session", kind)
			}
		}
		if hits != 4 {
			t.Fatal("outer finish missed", hits)
		}
	})
	t.Run("original-service", func(t *testing.T) {
		hidden := f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
		unknown := errors.New("internal-failure")
		for _, tc := range []struct {
			cause  error
			status int
		}{
			{hidden, 404}, {f.Fail(404, "STATUTORY_ORIGINAL", "private-origin"), 503}, {f.Fail(403, "PRIVATE_ORIGIN", "private-origin"), 503}, {errors.Join(hidden, unknown), 503}, {errors.Join(unknown, hidden), 503}, {unknown, 503},
		} {
			func() {
				defer bootstrap.FailOriginalReadForTest(rt, tc.cause)()
				for kind, path := range paths {
					for _, pending := range []bool{false, true} {
						get := bootstrap.ReadLegacyOriginalForTest
						if pending {
							get = bootstrap.ReadPayrollOriginalForTest
						}
						v, e := get(rt, cred, kind, x.id, path)
						if v != nil || tc.status == 503 && !errors.Is(e, tc.cause) {
							t.Errorf("original value or cause %s pending=%t", kind, pending)
						}
						var status int
						var body planBody
						var er error
						if pending {
							status, body, er = x.pendingAssessment(m.clerk, path)
						} else {
							status, body, er = m.clerk.response("GET", path, nil, "")
						}
						must(t, er)
						failure(t, body, e, status, tc.status)
					}
				}
			}()
		}
	})
	t.Run("commit-failure", func(t *testing.T) {
		defer bootstrap.AbortOriginalCommitForTest(rt)()
		for kind, path := range paths {
			for _, pending := range []bool{false, true} {
				get := bootstrap.ReadLegacyOriginalForTest
				if pending {
					get = bootstrap.ReadPayrollOriginalForTest
				}
				v, e := get(rt, cred, kind, x.id, path)
				if v != nil || !errors.Is(e, pgx.ErrTxCommitRollback) {
					t.Errorf("%s pending=%t commit did not fail closed %v", kind, pending, e)
				}
				var status int
				var body planBody
				if pending {
					status, body, e = x.pendingAssessment(m.clerk, path)
				} else {
					status, body, e = m.clerk.response("GET", path, nil, "")
				}
				must(t, e)
				if status != 503 || body["record"] != nil || body["regular"] != nil || strings.Contains(fmt.Sprint(body), "commit") {
					t.Errorf("commit response %s pending=%t status=%d", kind, pending, status)
				}
			}
		}
	})
	t.Run("session-finish", func(t *testing.T) {
		denied := f.Fail(403, "ACCESS_DENIED", "private-origin")
		auth := f.Fail(401, "AUTH_REQUIRED", "private-origin")
		for _, tc := range []struct {
			cause error
			want  int
		}{
			{denied, 403}, {fmt.Errorf("wrapped: %w", auth), 401}, {errors.Join(auth, auth), 401},
			{errors.Join(denied, errors.New("internal-failure")), 503},
		} {
			func() {
				hits := 0
				defer bootstrap.OverrideOriginalFinishForTest(rt, func(g a.Guard) a.Guard { return originalFinish{g, func() error { hits++; return tc.cause }} })()
				for kind, path := range paths {
					hits = 0
					got, e := bootstrap.ReadLegacyOriginalForTest(rt, cred, kind, x.id, path)
					status, body, er := m.clerk.response("GET", path, nil, "")
					must(t, er)
					failure(t, body, e, status, tc.want)
					if got != nil || hits != 2 {
						t.Errorf("current %s finish value=%t hits=%d", kind, got != nil, hits)
					}
					hits = 0
					got, e = bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
					status, body, er = x.pendingAssessment(m.clerk, path)
					must(t, er)
					failure(t, body, e, status, tc.want)
					if got != nil || hits != 2 {
						t.Errorf("pending %s finish value=%t hits=%d", kind, got != nil, hits)
					}
				}
			}()
		}
	})
	private := f.Fail(403, "PRIVATE_ORIGIN", "private-origin")
	unknown := errors.New("internal-failure")
	cases := []struct {
		name  string
		cause error
		want  int
	}{
		{"login", f.Fail(401, "AUTH_REQUIRED", "请登录后继续"), 401},
		{"private", private, 503},
		{"private-404", f.Fail(404, "PRIVATE_ORIGIN", "private-origin"), 503},
		{"disguised-post", f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-origin"), 503},
		{"failure", unknown, 503},
		{"mixed", errors.Join(private, unknown), 503},
		{"reverse", errors.Join(unknown, private), 503},
		{"mixed-login", errors.Join(f.Fail(401, "AUTH_REQUIRED", "请登录后继续"), unknown), 503},
		{"reverse-login", errors.Join(unknown, f.Fail(401, "AUTH_REQUIRED", "请登录后继续")), 503},
	}
	for _, tc := range cases {
		t.Run("rights-"+tc.name, func(t *testing.T) {
			pr := replace(t)
			pr.rightsErr, pr.failAt = tc.cause, 1
			v, e := store.Menu(x.f.ctx, cred, x.id)
			if v != (p.Access{}) || pr.visits != 1 {
				t.Fatal("menu value", v, pr.visits)
			}
			pr.visits = 0
			status, body, readErr := m.clerk.response("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "")
			must(t, readErr)
			failure(t, body, e, status, tc.want)
			pr.failAt, pr.visits = n, 0
			d, e := store.SettlementView(x.f.ctx, cred, x.id, period, false)
			if !reflect.DeepEqual(d, p.SettlementView{}) || pr.visits != n {
				t.Fatal("partial desk", pr.visits)
			}
			pr.visits = 0
			status, body, readErr = m.clerk.response("GET", desk, nil, "")
			must(t, readErr)
			failure(t, body, e, status, tc.want)
			pr.failAt = 1
			for kind, path := range paths {
				pr.visits = 0
				val, e := bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
				if val != nil || pr.visits != 1 {
					t.Errorf("%s returned an original on failure or skipped authorization", kind)
				}
				pr.visits = 0
				status, body, readErr = x.pendingAssessment(m.clerk, path)
				must(t, readErr)
				failure(t, body, e, status, tc.want)
				if pr.visits != 1 || tc.want == 503 && (body["code"] != "STATUTORY_VERIFICATION" || fmt.Sprint(e) != "STATUTORY_VERIFICATION" || !errors.Is(e, tc.cause)) {
					t.Errorf("pending %s status %d code %v visits %d", kind, status, body["code"], pr.visits)
				}
				pr.visits = 0
				live, raw, er := m.clerk.response("GET", path, nil, "")
				must(t, er)
				if pr.visits != 1 || live != status || !reflect.DeepEqual(body, raw) {
					t.Errorf("live %s status %d code %v visits %d", kind, live, raw["code"], pr.visits)
				}

			}
		})
	}
	t.Run("missing-vs-mixed-post", func(t *testing.T) {
		pr := replace(t)
		absent := st.PayAssignmentAbsent
		pr.postErr = absent
		v, e := store.Menu(x.f.ctx, cred, x.id)
		if e != nil || v.Read || v.History || v.Run {
			t.Fatal("definite absence", v, e)
		}
		for kind, path := range paths {
			got, e := bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
			var fault *f.Fault
			if got != nil || !errors.As(e, &fault) || fault.Code != "STATUTORY_ORIGINAL" || fault.Status != 404 {
				t.Errorf("post absent %s %v", kind, e)
			}
			code, body, err := x.pendingAssessment(m.clerk, path)
			must(t, err)
			if code != 404 || body["code"] != "STATUTORY_ORIGINAL" || body["record"] != nil {
				t.Fatal("inconsistent missing post", kind, code)
			}
			old := m.clerk.call("GET", path, nil, "", 404)
			if !reflect.DeepEqual(old, body) || old["code"] != "STATUTORY_ORIGINAL" || old["record"] != nil {
				t.Fatal("existing missing post", kind, old)
			}
		}
		// A dependency repeating the public wording is not the M04 decision.
		pr.postErr = f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用")
		v, e = store.Menu(x.f.ctx, cred, x.id)
		if v != (p.Access{}) || e == nil {
			t.Fatal("外部同形任职错误被视为正常排除")
		}
		status, body, er := m.clerk.response("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "")
		must(t, er)
		failure(t, body, e, status, 503)
		for _, cause := range []error{errors.Join(absent, unknown), errors.Join(unknown, absent)} {
			pr.postErr = cause
			v, e = store.Menu(x.f.ctx, cred, x.id)
			if v != (p.Access{}) {
				t.Fatal(v)
			}
			status, body, er := m.clerk.response("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "")
			must(t, er)
			failure(t, body, e, status, 503)
			for kind, path := range paths {
				val, e := bootstrap.ReadPayrollOriginalForTest(rt, cred, kind, x.id, path)
				if val != nil {
					t.Error("returned partial original")
				}
				status, body, er = x.pendingAssessment(m.clerk, path)
				must(t, er)
				failure(t, body, e, status, 503)
				live, raw, er := m.clerk.response("GET", path, nil, "")
				must(t, er)
				if !errors.Is(e, cause) || body["code"] != "STATUTORY_VERIFICATION" || live != status || !reflect.DeepEqual(body, raw) {
					t.Errorf("mixed post %s %d %v", kind, live, raw["code"])
				}
			}
		}
	})
}

func (x *payrollCase) checkConsumerWorktime(t *testing.T, m *queryManager, cred f.Credentials) {
	root := "/api/v1/worktime/assignments/" + x.id + "/"
	const month = "?month=2027-05"
	abs := root + "absence" + month
	att := root + "attendance" + month
	first := x.b.call("POST", abs, planBody{"days": 1, "dates": []string{"2027-05-12"}}, f.NewID(), 200)["revision"].(string)
	original := x.b.call("POST", att, planBody{"days": 20}, f.NewID(), 200)["revision"].(string)
	next := x.b.call("POST", att, planBody{"days": 21, "expectedRevision": original}, f.NewID(), 200)["revision"].(string)
	t.Log("absence", first, "attendance", original, "replacement", next)
	abs += "&revision=" + first
	att += "&revision=" + original
	grant := func(action, title string, fields ...string) string {
		role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: title, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &a.Definition{Kind: "scope", Name: title + "范围", TargetKind: a.PayrollSourceScope, TargetID: x.id},
			NewFields: &a.Definition{Kind: "fields", Name: title + "字段", Read: fields}}, 200)["target"].(string)
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
	}
	check := func(kind, path, rev string, days float64, full, linked bool) {
		t.Helper()
		value, e := bootstrap.ReadPayrollOriginalForTest(x.f.runtime, cred, kind, x.id, path)
		must(t, e)
		raw, e := json.Marshal(value)
		must(t, e)
		var v planBody
		must(t, json.Unmarshal(raw, &v))
		web := m.clerk.call("GET", path, nil, "", 200)
		for _, view := range []planBody{web, v} {
			record := view["record"].(planBody)
			if record["revision"] != rev || record["days"] != days || record["unit"] != "DAY" || view["canConfirm"] != false ||
				(record["recordedAt"] != nil) != full || (record["operator"] != nil) != full ||
				(record["dates"] != nil) != (kind == "absence" && full) ||
				(record["absenceCoverage"] == first) != linked || record["assignmentSource"] != nil || record["personId"] != nil {
				t.Fatal("origin projection", record)
			}
			if !linked && record["absenceCoverage"] != nil {
				t.Fatal("lost link leaked")
			}
		}
	}
	m.clerk.call("GET", abs, nil, "", 403)
	m.clerk.call("GET", att, nil, "", 403)
	attGrant := grant(a.AttendanceRead, "旧出勤量", "quantity")
	check("attendance", att, original, 20, false, false)
	quantity := grant(a.AbsenceRead, "缺勤量", "quantity")
	check("attendance", att, original, 20, false, true)
	check("absence", abs, first, 1, false, false)
	m.revoke(quantity)
	check("attendance", att, original, 20, false, false)
	m.clerk.call("GET", abs, nil, "", 403)
	full := grant(a.AbsenceRead, "旧缺勤日期与审计", "quantity", "workDates", "sourceAudit")
	check("absence", abs, first, 1, true, false)
	m.revoke(attGrant)
	m.clerk.call("GET", att, nil, "", 403)
	check("absence", abs, first, 1, true, false)
	m.revoke(full)
	m.clerk.call("GET", abs, nil, "", 403)
	t.Log("source grants", attGrant, quantity, full)
}

type originalFinish struct {
	a.Guard
	finish func() error
}

func (g originalFinish) ValidateUse() error {
	if err := g.Guard.ValidateUse(); err != nil {
		return err
	}
	return g.finish()
}
func (g originalFinish) RecordSessionActivity(ctx context.Context) error {
	if err := g.Guard.RecordSessionActivity(ctx); err != nil {
		return err
	}
	return g.finish()
}

func TestLegacyAssessmentBearerIdentity(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "兼岗旧税费核身")
	side := x.secondPost("2027-04-16")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	side.assess226("2027-04", "8000", "0")
	for _, kind := range []string{"tax", "contribution"} {
		read := func(post, revision string, want int) planBody {
			t.Helper()
			path := "/api/v1/" + kind + "/assignments/" + post + "/assessment?month=2027-04"
			if revision != "" {
				path += "&revision=" + revision
			}
			status, body, err := x.pendingAssessment(x.b, path)
			must(t, err)
			if status != want || want != 200 && (body["record"] != nil || body["regular"] != nil) {
				t.Fatal(kind, post, status, body)
			}
			return body
		}
		current := read(x.id, "", 200)
		record := current["record"].(planBody)
		revision := record["revision"].(string)
		if record["assignmentId"] != side.id || record["month"] != "2027-04" || !reflect.DeepEqual(current, read(side.id, revision, 200)) {
			t.Fatal("wrong person-month bearer", kind, record)
		}
		t.Log(kind, x.id, side.id, revision)
		read(x.id, revision, 404)
		for _, tc := range []struct {
			target string
			change func(*st.PayAssignment)
			want   int
		}{
			{side.id, func(v *st.PayAssignment) { v.Person = f.NewID() }, 503},
			{side.id, func(v *st.PayAssignment) { v.Assignment = f.NewID() }, 503},
			{x.id, func(v *st.PayAssignment) { v.Assignment = f.NewID() }, 503},
			{side.id, func(v *st.PayAssignment) { v.Active = false; v.Until = "2027-04-26" }, 200},
		} {
			func() {
				hits := 0
				defer bootstrap.ChangeBearerForTest(x.f.runtime, tc.target, func(v *st.PayAssignment) { hits++; tc.change(v) })()
				body := read(x.id, "", tc.want)
				if hits != 1 || tc.want == 200 && !reflect.DeepEqual(body, current) || tc.want == 503 && body["code"] != "STATUTORY_VERIFICATION" {
					t.Fatal("bearer response", kind, hits, body)
				}
			}()
		}
	}
}
