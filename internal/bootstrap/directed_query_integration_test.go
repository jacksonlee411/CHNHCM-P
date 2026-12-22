//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	compdb "chnhcm.local/chnhcm/internal/contexts/compensation/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
)

type queryManager struct {
	*managementFixture
	account, enterprise, owner string
	clerk                      *browser
}

func newQueryManager(f *fixture, owner string) *queryManager {
	f.t.Helper()
	pass := foundation.NewID()
	_, e := bootstrap.RecoverManagement(f.ctx, f.admin, f.instance, access.RecoveryCommand{Instance: f.instance, Request: foundation.NewID(), Operation: "bootstrap", Login: "query-security", Password: pass, Reason: "任期授权走查", Operator: "隔离实例维护员"})
	must(f.t, e)
	m := &managementFixture{f, f.login("query-security", pass), pass}
	var enterprise string
	must(f.t, f.admin.QueryRow(f.ctx, "select enterprise_id from organization.enterprise where instance_id=$1", f.instance).Scan(&enterprise))
	account := m.create("query-clerk", owner, pass)
	return &queryManager{m, account, enterprise, owner, f.login("query-clerk", pass)}
}
func (m *queryManager) role(purpose, kind, id string) access.Definition {
	m.t.Helper()
	actions := []string{purpose + ".read"}
	fields := []string{"amount"}
	switch purpose {
	case "basepay.history":
		actions = []string{"basepay.read", "basepay.history"}
		fields = []string{"amount", "awardHistory"}
	case "directory":
		fields = []string{"name", "number"}
	case "employment":
		actions = append(actions, "employment.directory")
		fields = []string{"arrangement", "basis"}
	}
	key := m.cmd(m.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: "查询" + purpose, Actions: actions},
		NewScope: &access.Definition{Kind: "scope", Name: "委派边界", TargetKind: kind, TargetID: id}, NewFields: &access.Definition{Kind: "fields", Name: "查询字段", Read: fields}}, 200)["target"].(string)
	for _, d := range viewMgmt(m.t, m.root, "roles?object="+key).Versions {
		if d.ID == key {
			return d
		}
	}
	m.t.Fatal("published role not returned")
	return access.Definition{}
}
func (m *queryManager) grant(r access.Definition, id, source string, until *time.Time) string {
	return m.grantMatching(r, id, source, until, "")
}
func (m *queryManager) grantMatching(r access.Definition, id, source string, until *time.Time, name string) string {
	m.t.Helper()
	found := m.root.call("GET", "/api/v1/access/query-targets?subject="+m.account+"&role="+r.ID+"&q="+url.QueryEscape(name), nil, "", 200)
	for _, v := range found["rows"].([]any) {
		row := v.(planBody)
		if row["id"] != id {
			continue
		}
		in := access.ManagementCommand{Request: foundation.NewID(), Operation: "grant.issue", Subject: m.account, Role: r.ID, Scope: r.Scope, Fields: r.Fields, QueryTarget: id, TargetVersion: row["version"].(string), Source: source, Until: until}
		receipt := m.cmd(m.root, in, 200)
		same := m.cmd(m.root, in, 200)
		if receipt["target"] != same["target"] || m.scalar("select count(*) from access.grant_revision where request_id=$1", in.Request) != 1 {
			m.t.Fatal("duplicate grant on retry")
		}
		m.root.call("GET", "/api/v1/access/submissions/"+in.Request, nil, "", 200)
		return receipt["target"].(string)
	}
	m.t.Fatal("candidate missing", id, found)
	return ""
}
func (m *queryManager) revoke(id string) {
	m.t.Helper()
	m.cmd(m.root, access.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: id, Revision: 1}, 200)
}
func (m *queryManager) directory(people, assignments, rows int) {
	m.t.Helper()
	got := m.clerk.call("POST", "/api/v1/personnel/directory/query", planBody{"page": 1, "pageSize": 20}, "", 200)
	if int(got["people"].(float64)) != people || int(got["assignments"].(float64)) != assignments || int(got["total"].(float64)) != rows {
		m.t.Fatal(got)
	}
}

// Block the final session update until a synthetic identity passes its
// ordinary retention deadline. The test can then re-read before cleanup.
func waitForPersonCutoff326(t *testing.T, f *fixture, actor, person string, read func()) {
	t.Helper()
	var prior string
	must(t, f.admin.QueryRow(f.ctx, "SELECT ordinary_until::text FROM personnel.person WHERE instance_id=$1 AND person_id=$2", f.instance, person).Scan(&prior))
	t.Cleanup(func() {
		f.exec("UPDATE personnel.person SET ordinary_until=$3::text::timestamptz WHERE instance_id=$1 AND person_id=$2", f.instance, person, prior)
	})
	tx, e := f.admin.Begin(f.ctx)
	must(t, e)
	defer tx.Rollback(f.ctx)
	_, e = tx.Exec(f.ctx, "SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", f.instance, actor)
	must(t, e)
	var end time.Time
	must(t, f.admin.QueryRow(f.ctx, "UPDATE personnel.person SET ordinary_until=clock_timestamp()+interval '3 seconds' WHERE instance_id=$1 AND person_id=$2 RETURNING ordinary_until", f.instance, person).Scan(&end))
	done := make(chan struct{})
	go func() {
		defer close(done)
		read()
	}()
	waitForBlockedTransaction(t, f, tx.Conn().PgConn().PID())
	var waiting bool
	must(t, tx.QueryRow(f.ctx, "SELECT clock_timestamp()<$1::timestamptz AND EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.session%FOR UPDATE%')", end).Scan(&waiting))
	if !waiting {
		t.Fatal("候选未在到期前等待会话更新")
	}
	_, e = tx.Exec(f.ctx, "SELECT pg_sleep_until($1::timestamptz)", end)
	must(t, e)
	must(t, tx.Commit(f.ctx))
	<-done
}

// The source filters by identity and by a complete delegation before computing
// the total or returning a page, including when more than one page matches.
func TestDirectedIdentityCandidatePages(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "任期分页")
	f := x.h.f
	m := newQueryManager(f, x.bu)
	prefix := "名录分页"
	for n := 1; n <= 21; n++ {
		x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": fmt.Sprintf("%s%02d", prefix, n)}, "", 200)
	}
	wide := m.role("directory", "enterprise", m.enterprise)
	one := m.role("directory", "person", x.person)
	endpoint := "/api/v1/access/query-targets?subject=" + m.account + "&q=" + url.QueryEscape(prefix)
	var ordered []string
	seen := map[string]bool{}
	for page, size := range []int{20, 1, 0} {
		got := m.root.call("GET", fmt.Sprintf("%s&role=%s&page=%d", endpoint, wide.ID, page+1), nil, "", 200)
		rows := got["rows"].([]any)
		if got["total"] != float64(21) || len(rows) != size {
			t.Fatalf("page %d: total %v, rows %d", page+1, got["total"], len(rows))
		}
		for _, value := range rows {
			id := value.(planBody)["id"].(string)
			if seen[id] {
				t.Fatal("duplicate person across pages", id)
			}
			seen[id] = true
			ordered = append(ordered, id)
		}
	}
	if got := m.root.call("GET", endpoint+"&role="+one.ID, nil, "", 200); got["total"] != float64(0) {
		t.Fatal("outside people counted")
	}
	m.clerk.call("GET", endpoint+"&role="+wide.ID, nil, "", 403)
	for _, tc := range []struct {
		name, id string
		page     int
		matched  bool
	}{
		{"unmatched", x.person, 1, false},
		{"diagnosis-unmatched", x.person, 1, false},
		{"diagnosis-other-page", ordered[20], 1, true},
		{"next-page", ordered[20], 1, true},
		{"previous-page", ordered[0], 2, true},
		{"empty-page", ordered[0], 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fmt.Sprintf("%s&role=%s&page=%d", endpoint, wide.ID, tc.page)
			key := "rows"
			if strings.HasPrefix(tc.name, "diagnosis-") {
				path = "/api/v1/access/grants?subject=" + m.account + "&panel=diagnosis&source=directory&q=" + url.QueryEscape(prefix)
				key = "inquiry"
			}
			var got struct {
				status int
				body   planBody
				err    error
			}
			waitForPersonCutoff326(t, f, m.root.subject, tc.id, func() {
				got.status, got.body, got.err = m.root.response("GET", path, nil, "")
			})
			must(t, got.err)
			if tc.matched {
				if got.status != 403 || got.body["total"] != nil || got.body[key] != nil {
					t.Error("已过保留期限的匹配仍影响总数或页内人选", got.status, got.body["total"])
				}
			} else if got.status != 200 || got.body["total"] != float64(21) || len(got.body[key].([]any)) != 20 {
				t.Fatal("非匹配人选影响本页", got.status)
			}
			current := m.root.call("GET", path, nil, "", 200)
			want, expectedRows := 20, 20
			if !tc.matched {
				want = 21
			}
			if tc.page > 1 {
				expectedRows = 0
			}
			if current["total"] != float64(want) || len(current[key].([]any)) != expectedRows {
				t.Fatal("重取未采用当前有效人选", current["total"])
			}
		})
	}
	// x.person is a configured scope. It is not used to list accounts,
	// count or filter grants, or display this account's empty grant list.
	// A role detail that actually returns the identity must be rechecked.
	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"account", "accounts?subject=" + m.account, 200},
		{"accounts-with-grants", "grants", 200},
		{"filters", "grants?subject=" + m.account + "&choices=filters", 200},
		{"grant-list", "grants?subject=" + m.account, 200},
		{"shown-scope", "roles?object=" + one.ID, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var status int
			var out planBody
			var err error
			waitForPersonCutoff326(t, f, m.root.subject, x.person, func() {
				status, out, err = m.root.response("GET", "/api/v1/access/"+tc.path, nil, "")
			})
			must(t, err)
			if status != tc.status || out["targets"] != nil {
				t.Fatalf("范围人员到期，返回 %d，预期 %d，带出目标 %v", status, tc.status, out["targets"] != nil)
			}
		})
	}

}

func checkDirectedSalary(x assignmentFixture, main, secondary, original, receipt, day string) *queryManager {
	f := x.h.f
	f.t.Helper()
	m := newQueryManager(f, x.bu)
	list := m.role("directory", "person", x.person)
	emp := m.role("employment", "enterprise", m.enterprise)
	pay := m.role("basepay", "department", x.dep)
	get := func(who *browser, term string, code int) planBody {
		f.t.Helper()
		path := "/api/v1/compensation/assignments/" + term + "/base-pay/context?businessAt=" + day
		status, body, err := who.response("GET", path, nil, "")
		must(f.t, err)
		if status != code {
			var windows string
			must(f.t, f.admin.QueryRow(f.ctx, `SELECT coalesce(string_agg(action||' '||coalesce((clock_timestamp()-valid_from)::text,'unbounded')||' / '||coalesce((valid_until-clock_timestamp())::text,'unbounded'),', '),'none')
 FROM access.query_permission WHERE principal_id=$1 AND assignment_id=$2`, who.subject, term).Scan(&windows))
			f.t.Fatalf("salary status %d, expected %d; action, age, remaining time: %s", status, code, windows)
		}
		return body
	}
	get(m.root, secondary, 404)
	get(m.clerk, secondary, 404)
	identity := m.grant(list, x.person, "duty", nil)
	m.directory(1, 0, 1)
	m.grant(emp, secondary, "duty", nil)
	m.directory(1, 1, 1)
	duty := m.grant(pay, secondary, "duty", nil)
	current := get(m.clerk, secondary, 200)["current"].(planBody)
	if current["amount"] != "10500.00" || current["basis"] != nil {
		f.t.Fatal("individual amount or source projection", current)
	}
	m.grant(emp, main, "duty", nil)
	m.directory(1, 2, 2)
	get(m.clerk, main, 404)
	m.clerk.call("GET", original, nil, "", 404)
	m.clerk.call("GET", receipt, nil, "", 404)
	path := "/api/v1/compensation/assignments/" + secondary + "/base-pay"
	ctx := m.clerk.call("GET", path+"/context?businessAt="+day, nil, "", 200)
	if len(ctx["actions"].([]any)) != 0 {
		f.t.Fatal(ctx)
	}
	count := f.scalar("SELECT count(*) FROM compensation.award_revision")
	status, _, err := m.clerk.response("POST", path, planBody{"action": "FIRST", "effectiveDate": day, "amount": "777", "reason": "只读权限"}, foundation.NewID())
	must(f.t, err)
	if status < 400 || f.scalar("SELECT count(*) FROM compensation.award_revision") != count {
		f.t.Fatal("read-only account created an award", status)
	}
	until := time.Now().Add(time.Minute)
	proxy := m.grant(pay, secondary, "proxy", &until)
	m.revoke(proxy)
	get(m.clerk, secondary, 200)
	m.revoke(duty)
	get(m.clerk, secondary, 404)
	m.readOrdering(pay, secondary, path)
	m.revoke(identity)
	m.clerk.call("POST", "/api/v1/personnel/directory/query", planBody{"page": 1, "pageSize": 20}, "", 403)
	for _, id := range []string{proxy, duty, identity} {
		if f.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", id) != 2 {
			f.t.Fatal("lost original revision", id)
		}
	}
	// Keep an original record-zero grant for the subsequent business rehire.
	m.grant(m.role("basepay", "person", x.person), main, "duty", nil)
	get(m.clerk, main, 200)
	return m
}

// Grant the active term, publish the departure, then read the same historical
// salary on either side of the first inactive service day.
func (m *queryManager) checkDepartedAssignment(x assignmentFixture, term, path, firstInactive string, depart func() planBody) planBody {
	m.t.Helper()
	departmentOnly := *m
	password := foundation.NewID()
	departmentOnly.account = m.create("departed-scope", m.owner, password)
	departmentOnly.clerk = m.login("departed-scope", password)
	departmentOnly.grant(m.role("employment", "department", x.dep), term, "duty", nil)
	departmentOnly.grant(m.role("basepay", "department", x.dep), term, "duty", nil)
	receipt := depart()
	clock := m.runtime.Compensation.(*compdb.Store)
	defer pairDepartmentClock(&clock.Guard, &clock.Clock)()
	current := clock.Clock
	defer func() { clock.Clock = current }()
	after, err := time.ParseInLocation(time.DateOnly, firstInactive, foundation.Shanghai)
	must(m.t, err)
	clock.Clock = func() time.Time { return after.AddDate(0, 0, -1) }
	departmentOnly.clerk.call("GET", path, nil, "", 200)
	clock.Clock = func() time.Time { return after }
	departmentOnly.clerk.call("GET", path, nil, "", 404)
	m.clerk.call("GET", path, nil, "", 200)
	return receipt
}

func checkDepartmentMove(m *queryManager, term, path, now string, oldPay access.Definition) {
	m.t.Helper()
	m.grant(m.role("employment", "department", now), term, "duty", nil)
	m.clerk.call("GET", path, nil, "", 404)
	results := m.root.call("GET", "/api/v1/access/query-targets?subject="+m.account+"&role="+oldPay.ID, nil, "", 200)
	if results["total"] != float64(0) {
		m.t.Fatal("out of scope term in candidate list", results)
	}
	valid := m.role("basepay", "department", now)
	m.checkLimitedPayAccount(term, oldPay, valid)
	claim := m.grant(valid, term, "duty", nil)
	got := m.clerk.call("GET", path, nil, "", 200)
	if got["current"].(planBody)["amount"] != "12100.00" {
		m.t.Fatal(got)
	}
	m.revoke(claim)
	m.clerk.call("GET", path, nil, "", 404)
}

// A BU administrator may control the new account until it holds an independent
// salary grant outside the administrator's one complete delegation ceiling.
func (m *queryManager) checkLimitedPayAccount(term string, local, outside access.Definition) {
	m.t.Helper()
	pwd := foundation.NewID()
	operator := m.create("pay-helpdesk", m.owner, pwd)
	limit := access.ManagementLimit{Owner: m.owner, Rights: []string{"assign", "account", "credential"}, Role: local.ID, Scope: local.Scope, Fields: local.Fields}
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: operator, Limit: &limit}, 200)
	finite := m.login("pay-helpdesk", pwd)
	holder := *m
	holder.account = m.create("pay-only", m.owner, foundation.NewID())
	endpoint := "/api/v1/access/query-targets?subject=" + holder.account + "&role="
	if got := finite.call("GET", endpoint+local.ID, nil, "", 200); got["total"] != float64(0) {
		m.t.Fatal("outside department counted", got)
	}
	current := m.root.call("GET", endpoint+outside.ID, nil, "", 200)["rows"].([]any)[0].(planBody)
	issue := access.ManagementCommand{Operation: "grant.issue", Subject: holder.account, Role: local.ID, Scope: local.Scope, Fields: local.Fields, QueryTarget: term, TargetVersion: current["version"].(string), Source: "duty"}
	m.cmd(finite, issue, 403)
	issue.Role, issue.Scope, issue.Fields = outside.ID, outside.Scope, outside.Fields
	finite.call("GET", endpoint+outside.ID, nil, "", 403)
	m.cmd(finite, issue, 403)
	control := func(who *browser, op string, status int) {
		rev := viewMgmt(m.t, m.root, "accounts?subject="+holder.account).Accounts[0].Revision
		cmd := access.ManagementCommand{Operation: "account." + op, Subject: holder.account, Revision: rev}
		if op == "reset" {
			cmd.Password = foundation.NewID()
		}
		m.cmd(who, cmd, status)
	}
	control(finite, "reset", 200)
	grant := holder.grant(outside, term, "duty", nil)
	control(finite, "reset", 403)
	control(finite, "disable", 403)
	control(m.root, "disable", 200)
	control(finite, "enable", 403)
	holder.revoke(grant)
	control(finite, "enable", 200)
}

// The response is held after X03 has evaluated the concrete term and while its
// PostgreSQL transaction still owns the subject and version locks.
type heldSalaryRead struct {
	access.BasePayAuthorizer
	ready   chan struct{}
	release chan struct{}
}

func (g heldSalaryRead) BasePayRights(ctx context.Context, subject string, term access.QueryTerm) (access.BasePayRights, error) {
	r, e := g.BasePayAuthorizer.BasePayRights(ctx, subject, term)
	if e != nil {
		return r, e
	}
	// Hold the decision actually used by M09. Probing CanRead here and
	// asking it again after expiry would instead test an initial denial.
	read := r.ReadAccess
	held := false
	r.ReadAccess = func(action string) bool {
		allowed := read(action)
		if action == "read" && allowed && !held {
			held = true
			close(g.ready)
			select {
			case <-ctx.Done():
				return false
			case <-g.release:
			}
		}
		return allowed
	}
	return r, nil
}
func (m *queryManager) readOrdering(role access.Definition, term, path string) {
	m.t.Helper()
	store := m.runtime.Compensation.(*compdb.Store)
	original := store.PayAccessControl
	defer func() { store.PayAccessControl = original }()
	type response struct {
		status int
		err    error
	}
	read := func() chan response {
		out := make(chan response, 1)
		go func() { status, _, err := m.clerk.response("GET", path, nil, ""); out <- response{status, err} }()
		return out
	}
	hold := func() (chan struct{}, chan response) {
		g := heldSalaryRead{original, make(chan struct{}), make(chan struct{})}
		store.PayAccessControl = g
		pending := read()
		select {
		case <-g.ready:
		case res := <-pending:
			m.t.Fatalf("salary read never reached check: %v", res)
		case <-time.After(4 * time.Second):
			m.t.Fatal("salary read did not reach transaction barrier")
		}
		return g.release, pending
	}
	expect := func(res response, status int) {
		m.t.Helper()
		if res.status != status || res.err != nil {
			m.t.Fatalf("salary response %v, expected %d", res, status)
		}
	}
	duty := m.grant(role, term, "duty", nil)
	release, pending := hold()
	revoking := make(chan response, 1)
	go func() {
		status, _, err := m.root.response("POST", "/api/v1/access/commands", access.ManagementCommand{Request: foundation.NewID(), Instance: m.instance, Operation: "grant.revoke", Subject: m.account, ID: duty, Revision: 1}, "")
		revoking <- response{status, err}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for m.scalar("SELECT count(*) FROM pg_stat_activity WHERE usename='chnhcm_api' AND cardinality(pg_blocking_pids(pid))>0") == 0 {
		if time.Now().After(deadline) {
			close(release)
			m.t.Fatal("revocation did not wait for the salary read")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	expect(<-pending, 200)
	expect(<-revoking, 200)
	store.PayAccessControl = original
	expect(<-read(), 404)
	// Control the other ordering with an already locked, uncommitted revocation.
	id := m.grant(role, term, "duty", nil)
	tx, e := m.admin.Begin(m.ctx)
	must(m.t, e)
	defer tx.Rollback(m.ctx)
	_, e = accessdb.ChangeAssignment(m.ctx, tx, m.instance, access.AssignmentChange{Actor: m.root.subject, Subject: m.account, Operation: "revoke", ID: id, ExpectedRevision: 1, RequestID: foundation.NewID()})
	must(m.t, e)
	pending = read()
	deadline = time.Now().Add(1500 * time.Millisecond)
	for m.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", int(tx.Conn().PgConn().PID())) == 0 {
		if time.Now().After(deadline) {
			m.t.Fatal("salary read did not wait for revocation")
		}
		time.Sleep(10 * time.Millisecond)
	}
	must(m.t, tx.Commit(m.ctx))
	expect(<-pending, 404)
	for _, survivor := range []bool{false, true} {
		if survivor {
			duty = m.grant(role, term, "duty", nil)
		}
		expiry := time.Now().UTC().Add(2500 * time.Millisecond).Truncate(time.Microsecond)
		proxy := m.grant(role, term, "proxy", &expiry)
		release, pending = hold()
		// Wait for the persisted authorization window on a separate connection.
		var expired bool
		for !expired {
			must(m.t, m.admin.QueryRow(m.ctx, "SELECT clock_timestamp()>=valid_until FROM access.grant_assignment WHERE instance_id=$1 AND grant_id=$2", m.instance, proxy).Scan(&expired))
			if !expired {
				time.Sleep(10 * time.Millisecond)
			}
		}
		close(release)
		want := 403
		if survivor {
			want = 200
		}
		expect(<-pending, want)
		store.PayAccessControl = original
		if survivor {
			m.revoke(duty)
		}
	}
}

func TestAccessDirectedGrantExpiryDenialAndRoleChanges(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "名录长期人员")
	m := newQueryManager(x.h.f, x.bu)
	other := x.h.b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "名录代理人员"}, "", 200)["id"].(string)
	identity := m.role("directory", "enterprise", m.enterprise)
	m.grant(identity, x.person, "duty", nil)
	path := "/api/v1/persons/" + x.person
	m.clerk.call("GET", path, nil, "", 200)
	m.checkOtherPersonExpiry(identity, other, path)

	denial := foundation.NewID()
	m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','directory.read',ARRAY['name','number'],ARRAY[$4::uuid],NULL,NULL,NULL,NULL,true,NULL,NULL,NULL)", m.instance, m.account, denial, x.person)
	m.clerk.call("GET", path, nil, "", 404)
	grantsPath := "grants?subject=" + m.account
	result := viewMgmt(t, m.root, grantsPath+"&q="+denial+"&record="+denial)
	if len(result.Grants) != 1 {
		t.Fatalf("expected one matching deny, got %d", len(result.Grants))
	}
	deny := result.Grants[0]
	if !strings.Contains(deny.Explanation, "此条拒绝生效中") || !deny.Denied || !deny.CanRevoke || deny.QueryTarget != x.person || !strings.Contains(deny.TargetLabel, "名录长期人员") {
		t.Fatal("management did not identify the deny or its person")
	}
	if accounts := viewMgmt(t, m.root, "grants?q=query-clerk").Accounts; len(accounts) != 1 || accounts[0].ActiveGrants == nil || *accounts[0].ActiveGrants != 1 {
		t.Fatal("a deny must not be counted as effective permission")
	}
	m.revoke(denial)
	m.clerk.call("GET", path, nil, "", 200)
	events := viewMgmt(t, m.root, grantsPath+"&panel=events&record="+denial).Events
	if len(events) != 1 || events[0].After != "已移除拒绝" || !strings.Contains(events[0].Before, "显式拒绝") {
		t.Fatal("removing the deny lost its effect in the audit record")
	}

	role := m.role("basepay", "person", x.person)
	grant := m.grant(role, x.hire["assignment"].(string), "duty", nil)
	publishScope := func(number int64, person string) string {
		t.Helper()
		return m.cmd(m.root, access.ManagementCommand{Operation: "version.publish", Version: &access.Definition{
			Kind: "scope", Name: "指定人员范围", DefinitionID: role.Scope, Number: number, TargetKind: "person", TargetID: person,
		}}, 200)["target"].(string)
	}
	outside := publishScope(1, other)
	original := grantsPath + "&record=" + grant + "&choices=1&q=" + grant
	cmd := access.ManagementCommand{Operation: "grant.adopt", Subject: m.account, ID: grant, Revision: 1, Role: role.ID, Scope: outside, Fields: role.Fields}
	m.cmd(m.root, cmd, 400)
	valid := publishScope(2, x.person)
	role.EffectiveOn = time.Now().In(foundation.Shanghai).Format(time.DateOnly)
	role.RecordID = ""
	role.Scope = outside
	change := access.ManagementCommand{Operation: "role.add", Version: &role, Revision: role.Number}
	m.cmd(m.root, change, 400)
	role.Scope = valid
	m.cmd(m.root, change, 200)
	g := viewMgmt(t, m.root, original).Grants[0]
	if g.Revision != 1 || g.QueryTarget != x.hire["assignment"] {
		t.Fatal("role change modified personal target or issue")
	}

	directory := m.role("directory", "person", other)
	targets := "/api/v1/access/query-targets?subject=" + m.account + "&role=" + directory.ID
	selected := m.root.call("GET", targets, nil, "", 200)["rows"].([]any)[0].(planBody)
	before := m.scalar("SELECT count(*) FROM access.grant_assignment WHERE principal_id=$1", m.account)
	issue := access.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: directory.ID, Scope: directory.Scope, Fields: directory.Fields,
		Source: "duty", QueryTarget: other, TargetVersion: selected["version"].(string)}
	x.h.b.call("POST", "/api/v1/persons/"+other+"/corrections", planBody{
		"submissionId": foundation.NewID(), "expectedSourceVersion": issue.TargetVersion, "name": "名录代理人员更名",
	}, "", 200)
	if m.cmd(m.root, issue, 409)["code"] != "ACCESS_QUERY_TARGET_CHANGED" {
		t.Fatal("stale identity was not reported for reselection")
	}
	for _, outside := range []string{x.person, foundation.NewID()} {
		issue.QueryTarget = outside
		if m.cmd(m.root, issue, 403)["code"] != "ACCESS_QUERY_TARGET_UNAVAILABLE" {
			t.Fatal("out-of-scope and unavailable targets must have the same result")
		}
	}
	if m.scalar("SELECT count(*) FROM access.grant_assignment WHERE principal_id=$1", m.account) != before {
		t.Fatal("rejected selections created a grant")
	}
	immediate := m.grant(directory, other, "duty", nil)
	otherPath := "/api/v1/persons/" + other
	m.clerk.call("GET", otherPath, nil, "", 200)
	if m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1 AND revision=1 AND EXISTS(SELECT FROM access.assignment_input i WHERE (i.instance_id,i.request_id)=(access.grant_revision.instance_id,access.grant_revision.request_id) AND i.starts_on_issue)", immediate) != 1 {
		t.Fatal("management did not retain the immediate start selected at issue")
	}
	m.revoke(immediate)
	latest := m.root.call("GET", targets, nil, "", 200)["rows"].([]any)[0].(planBody)
	future := time.Now().UTC().Add(time.Hour)
	issue.QueryTarget, issue.TargetVersion, issue.From = other, latest["version"].(string), &future
	scheduled := m.cmd(m.root, issue, 200)["target"].(string)
	m.clerk.call("GET", otherPath, nil, "", 404)
	if viewMgmt(t, m.root, grantsPath+"&q="+scheduled).Grants[0].State != "future" {
		t.Fatal("an explicit start was treated as immediate")
	}
	// Represent a database clock that moved back after this immediate issue.
	// Write the original observation through the same immutable revision writer.
	tx, err := m.admin.Begin(m.ctx)
	must(t, err)
	defer tx.Rollback(m.ctx)
	committed := foundation.NewID()
	_, err = accessdb.ChangeAssignment(m.ctx, tx, m.instance, access.AssignmentChange{
		Operation: "issue", Actor: m.root.subject, Subject: m.account, ID: committed, RequestID: foundation.NewID(), Purpose: "directory", Source: "duty",
		Binding:     access.VersionBinding{Role: directory.ID, Scope: directory.Scope, Fields: directory.Fields},
		QueryTarget: other, TargetVersion: issue.TargetVersion, StartsOnIssue: true, ValidFrom: &future,
	})
	must(t, err)
	must(t, tx.Commit(m.ctx))
	m.clerk.call("GET", otherPath, nil, "", 200)
	observed := viewMgmt(t, m.root, grantsPath+"&q="+committed).Grants[0]
	if observed.State != "active" || observed.From == nil || observed.From.Unix() != future.Unix() {
		t.Fatal("clock correction changed the original start or hid its immediate effect")
	}
	m.revoke(committed)
	m.clerk.call("GET", otherPath, nil, "", 404)
}

func (m *queryManager) checkOtherPersonExpiry(role access.Definition, other, path string) {
	m.t.Helper()
	expiry := time.Now().UTC().Add(4 * time.Second)
	proxy := m.grant(role, other, "proxy", &expiry)
	m.clerk.call("GET", "/api/v1/persons/"+other, nil, "", 200)
	tx, err := m.admin.Begin(m.ctx)
	must(m.t, err)
	defer tx.Rollback(m.ctx)
	_, err = tx.Exec(m.ctx, "SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", m.instance, m.account)
	must(m.t, err)
	type response struct {
		status int
		err    error
	}
	pending := make(chan response, 1)
	go func() { status, _, err := m.clerk.response("GET", path, nil, ""); pending <- response{status, err} }()
	// The final activity step now locks and rechecks the session deadline
	// before updating activity. Require this request to wait at that lock.
	deadline := time.Now().Add(3 * time.Second)
	for m.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.session%FOR UPDATE%'", int(tx.Conn().PgConn().PID())) == 0 {
		if time.Now().After(deadline) {
			m.t.Fatal("person read did not reach final session deadline lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if m.scalar("SELECT count(*) FROM access.grant_assignment WHERE grant_id=$1 AND valid_until>clock_timestamp()", proxy) != 1 {
		m.t.Fatal("proxy expired before the read reached its barrier")
	}
	for m.scalar("SELECT count(*) FROM access.grant_assignment WHERE grant_id=$1 AND valid_until<=clock_timestamp()", proxy) == 0 {
		time.Sleep(15 * time.Millisecond)
	}
	must(m.t, tx.Commit(m.ctx))
	got := <-pending
	must(m.t, got.err)
	if got.status != 200 {
		m.t.Fatalf("unrelated expiry interrupted a permanently authorized person read: %d", got.status)
	}
	m.clerk.call("GET", "/api/v1/persons/"+other, nil, "", 404)
	expired := viewMgmt(m.t, m.root, "grants?subject="+m.account+"&record="+proxy+"&state=expired")
	if len(expired.Grants) != 1 || !strings.Contains(expired.Grants[0].Explanation, "已到期") {
		m.t.Fatal("expired proxy still presented as usable")
	}
}
