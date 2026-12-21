//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	compdb "chnhcm.local/chnhcm/internal/contexts/compensation/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/organization/application"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestBUExportAndLogoutOperationAudit(t *testing.T) {
	f := fresh(t)
	b := f.login("admin", f.password)
	b.call("POST", "/api/v1/business-units", createBody("QS-AUDIT", "2026-01-01"), foundation.NewID(), 201)
	count := func(action string) int {
		return f.scalar("SELECT count(*) FROM access.security_event WHERE actor_subject_id=$1 AND action=$2", b.subject, action)
	}
	list := b.call("GET", "/api/v1/business-units?q=QS", nil, "", 200)
	body := selectionBody(list, []string{}, true)
	b.call("POST", "/api/v1/business-units/selection/resolve", body, "", 200)
	if count("bu.export") != 0 {
		t.Fatal("selection recorded an export")
	}
	selectionDownload(t, b, body, 200)
	if count("bu.export") != 1 {
		t.Error("one complete CSV must have one export event")
	}
	if f.scalar(`SELECT count(*) FROM access.security_event WHERE actor_subject_id=$1 AND event_kind='export'
 AND action='bu.export' AND reason_code='FILE_GENERATED' AND decision='allow' AND request_id IS NOT NULL
 AND export_object_type='business_unit' AND export_fields=ARRAY['code','name','status','effectiveDate'] AND export_rows=1`, b.subject) != 1 {
		t.Fatal("wrong successful export summary")
	}
	// Exercise the actual CSV projections with hidden fields and a commit-time audit failure.
	f.exec("UPDATE access.subject_grant SET read_fields='{}' WHERE principal_id=$1 AND action='bu.read'", b.subject)
	limited := b.call("GET", "/api/v1/business-units", nil, "", 200)
	body = selectionBody(limited, []string{}, true)
	body["query"].(map[string]any)["q"] = ""
	selectionDownload(t, b, body, 200)
	if f.scalar("SELECT count(*) FROM access.security_event WHERE actor_subject_id=$1 AND export_fields=ARRAY['status'] AND export_rows=1", b.subject) != 1 {
		t.Fatal("audit did not reflect the redacted CSV")
	}
	f.exec(`CREATE FUNCTION public.fail_audit_fixture() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture'; END $$;
 CREATE CONSTRAINT TRIGGER fail_audit_fixture AFTER INSERT ON access.security_event DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.fail_audit_fixture()`)
	selectionDownload(t, b, body, 503)
	b.call("DELETE", "/api/v1/session", nil, "", 503)
	b.call("GET", "/api/v1/session", nil, "", 200)
	if count("bu.export") != 2 || count("session.logout") != 0 {
		t.Fatal("failed commit left a successful operation event")
	}
	f.exec("DROP TRIGGER fail_audit_fixture ON access.security_event")
	b.call("DELETE", "/api/v1/session", nil, "", 204)
	b.call("GET", "/api/v1/session", nil, "", 401)
	b.call("DELETE", "/api/v1/session", nil, "", 401)
	if count("session.logout") != 1 {
		t.Error("one ended session must have one logout event")
	}
	if f.scalar(`SELECT count(*) FROM access.security_event e JOIN access.session s
 ON (s.instance_id,s.session_id)=(e.instance_id,e.session_ref)
 WHERE e.action='session.logout' AND e.actor_subject_id=$1 AND e.target_subject_id=s.principal_id
 AND e.actor_subject_id=e.target_subject_id AND e.request_id IS NOT NULL AND s.revoked_at IS NOT NULL`, b.subject) != 1 {
		t.Fatal("logout did not identify the actual revoked session")
	}
}

func TestHistoricalBasePayUsesCurrentDepartment(t *testing.T) {
	today := time.Now().In(foundation.Shanghai)
	entry := today.AddDate(0, -1, 0).Format(time.DateOnly)
	move := today.AddDate(0, 0, -2).Format(time.DateOnly)
	x := setupDatedAssignment(t, entry, "薪酬范围联验")
	f, b := x.h.f, x.h.b
	id := x.hire["assignment"].(string)
	root := "/api/v1/assignments/" + id
	path := "/api/v1/compensation/assignments/" + id + "/base-pay"
	// Establish a real award and its original receipt while the employee belongs to the first department.
	staff := staffing307{t, f, b}
	grade := staff.create("grade", "AUD-G", "")["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), planBody{"gradeIds": []string{grade}}, nil, 200)
	source := b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"]
	b.call("POST", root+"/grade-records", planBody{"businessDate": entry, "expectedSourceVersion": source, "grade": grade, "notice": "任用"}, foundation.NewID(), 200)
	rate := b.call("POST", rates210, planBody{"gradeId": grade, "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "action": "CREATE", "effectiveDate": entry, "changes": planBody{"form": "RANGE", "minimum": "10000", "maximum": "15000", "guidance": "12500"}}, foundation.NewID(), 200)
	plan := newPlan210("AUD-SAL", planBody{"mode": "ENTERPRISE"}, sourceRow210(grade, rate, "MONTH"))
	plan["effectiveDate"] = entry
	b.call("POST", plans210, plan, foundation.NewID(), 200)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','use'])", f.instance, b.subject, id)
	ctx := b.call("GET", path+"/context?businessAt="+entry, nil, "", 200)
	basis := ctx["candidates"].([]any)[0].(planBody)
	key := foundation.NewID()
	award := b.call("POST", path, planBody{"action": "FIRST", "effectiveDate": entry, "expectedVersion": ctx["version"], "amount": "12100", "planId": basis["planId"], "componentId": basis["componentId"], "basisToken": basis["token"], "reason": "核定"}, key, 200)["award"].(planBody)
	next := b.call("POST", "/api/v1/departments", departmentCreateBody("AUD-DEP", x.bu), foundation.NewID(), 201)["departmentId"].(string)
	policy := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policy["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": entry}}, foundation.NewID(), 200)
	manager := newQueryManager(f, x.bu)
	oldPay := manager.role("basepay", "department", x.dep)
	manager.grant(manager.role("employment", "department", x.dep), id, "duty", nil)
	duty := manager.grant(oldPay, id, "duty", nil)
	selected := path + "?selectedAwardId=" + award["awardId"].(string)
	expiry := time.Now().Add(time.Minute)
	proxy := manager.grant(oldPay, id, "proxy", &expiry)
	manager.revoke(proxy)
	manager.clerk.call("GET", selected, nil, "", 200)
	source = b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"]
	manager.readAcrossTransfer(selected, func() {
		b.call("POST", root+"/transfers", planBody{"businessDate": move, "expectedSourceVersion": source, "department": next, "job": x.job, "notice": "调动"}, foundation.NewID(), 200)
	})
	checkDepartmentMove(manager, id, selected, next, oldPay)
	future := today.AddDate(0, 0, 7).Format(time.DateOnly)
	source = b.call("GET", root+"?businessAt="+move, nil, "", 200)["sourceVersion"]
	b.call("POST", root+"/transfers", planBody{"businessDate": future, "expectedSourceVersion": source, "department": x.dep, "job": x.job, "notice": "已排期调动"}, foundation.NewID(), 200)
	original := "/api/v1/compensation/awards/" + award["awardId"].(string) + "/revisions/" + award["revision"].(string)
	receipt := "/api/v1/compensation/award-receipts/" + key
	for _, c := range []struct {
		department string
		status     int
	}{{x.dep, 404}, {next, 200}} {
		f.exec("DELETE FROM access.fixture_employment_grant WHERE instance_id=$1 AND principal_id=$2 AND action='read'", f.instance, b.subject)
		f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,department_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", f.instance, b.subject, c.department)
		for _, route := range []string{selected, path + "/context?businessAt=" + future, original, receipt} {
			status, response, err := b.response("GET", route, nil, "")
			must(t, err)
			if status != c.status {
				t.Errorf("current department scope: %s got %d, want %d", route, status, c.status)
			}
			if status == 200 && c.status == 200 {
				value := response
				switch route {
				case receipt:
					value = response["award"].(planBody)
				case original:
				default:
					value = response["current"].(planBody)
				}
				if value["amount"] != "12100.00" || value["revision"] != award["revision"] {
					t.Errorf("wrong authorized salary revision on %s", route)
				}
			}
		}
	}
	clock := f.runtime.Compensation.(*compdb.Store)
	defer pairDepartmentClock(&clock.Guard, &clock.Clock)()
	clock.Clock = func() time.Time { return today.AddDate(0, 0, 8) }
	historical := path + "/context?businessAt=" + entry
	manager.clerk.call("GET", historical, nil, "", 200)
	manager.revoke(duty)
	manager.clerk.call("GET", historical, nil, "", 404)
	// The salary query day stays fixed across these service days. A concrete
	// person or employer grants the same term in the absence of a current department.
	clock.Clock = func() time.Time { return today.AddDate(0, -2, 0) }
	for _, scope := range []struct{ kind, id string }{{"person", x.person}, {"employer", x.entity}} {
		employment := manager.grant(manager.role("employment", scope.kind, scope.id), id, "duty", nil)
		manager.clerk.call("GET", historical, nil, "", 404)
		pay := manager.grant(manager.role("basepay", scope.kind, scope.id), id, "duty", nil)
		manager.clerk.call("GET", historical, nil, "", 200)
		manager.revoke(employment)
		manager.clerk.call("GET", historical, nil, "", 404)
		manager.revoke(pay)
	}
	// On a service day before this employment starts, no dated department covers the term.
	f.runtime.Compensation.(*compdb.Store).Clock = func() time.Time { return today.AddDate(0, -2, 0) }
	for _, route := range []string{selected, original, receipt} {
		b.call("GET", route, nil, "", 404)
	}
	f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", f.instance, b.subject, x.person)
	for _, route := range []string{selected, original, receipt} {
		b.call("GET", route, nil, "", 200)
	}
}

type waitingPayAssignment struct {
	st.PayAssignments
	inside, resume chan struct{}
	once           sync.Once
}

func (s *waitingPayAssignment) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, writing bool) (st.PayAssignment, error) {
	s.once.Do(func() {
		close(s.inside)
		select {
		case <-s.resume:
		case <-ctx.Done():
		}
	})
	return s.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, writing)
}

func (m *queryManager) readAcrossTransfer(path string, transfer func()) {
	m.t.Helper()
	s := m.runtime.Compensation.(*compdb.Store)
	waiting := &waitingPayAssignment{PayAssignments: s.Assignments, inside: make(chan struct{}), resume: make(chan struct{})}
	s.Assignments = waiting
	release := sync.OnceFunc(func() { close(waiting.resume) })
	done := make(chan struct{})
	var status int
	var err error
	go func() {
		status, _, err = m.clerk.response("GET", path, nil, "")
		close(done)
	}()
	defer func() {
		release()
		<-done
		s.Assignments = waiting.PayAssignments
	}()
	select {
	case <-waiting.inside:
	case <-time.After(5 * time.Second):
		m.t.Fatal("salary request did not reach the published assignment")
	}
	transfer()
	release()
	<-done
	must(m.t, err)
	if status != 404 {
		m.t.Fatalf("department transfer committed before the salary request locked the assignment: got %d, want 404", status)
	}
}

type grantExpiryExportGuard struct {
	access.Guard
	tx       pgx.Tx
	deadline time.Time
}

func (g grantExpiryExportGuard) Decide(ctx context.Context, in access.Intent) (access.Decision, error) {
	d, err := g.Guard.Decide(ctx, in)
	if err != nil || in.Action != "bu.export" {
		return d, err
	}
	wait := time.Until(g.deadline)
	if !d.Allowed || wait <= 0 {
		return d, errors.New("test did not enter the export before expiry")
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return d, ctx.Err()
	case <-timer.C:
	}
	// The session deadline is checked against the database clock. Crossing the
	// test process's wall-clock instant alone does not establish that prerequisite.
	for {
		var crossed bool
		if err := g.tx.QueryRow(ctx, "SELECT clock_timestamp()>=$1", g.deadline).Scan(&crossed); err != nil {
			return d, err
		}
		if crossed {
			return d, nil
		}
		timer.Reset(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			return d, ctx.Err()
		case <-timer.C:
		}
	}
}

func TestBUExportExpiryTracksOnlyUsedGrants(t *testing.T) {
	f := fresh(t)
	admin, reader := f.login("admin", f.password), f.login("reader", f.readPassword)
	admin.call("POST", "/api/v1/business-units", createBody("QS-TIME", "2026-01-01"), foundation.NewID(), 201)
	otherBU := admin.call("POST", "/api/v1/business-units", createBody("OUTSIDE", "2026-01-01"), foundation.NewID(), 201)["buId"].(string)
	list := reader.call("GET", "/api/v1/business-units?q=QS", nil, "", 200)
	body := selectionBody(list, []string{}, true)
	issue := func(action string, until *time.Time, bu string) {
		t.Helper()
		var binding access.VersionBinding
		must(t, f.admin.QueryRow(f.ctx, `SELECT r.role_id,r.scope_id,r.fields_id FROM access.bound_permission p
 JOIN access.grant_revision r USING(instance_id,grant_id) WHERE p.principal_id=$1 AND p.action=$2`, admin.subject, action).Scan(&binding.Role, &binding.Scope, &binding.Fields))
		id := foundation.NewID()
		from := time.Now().Add(-time.Minute)
		must(t, pgx.BeginFunc(f.ctx, f.admin, func(tx pgx.Tx) error {
			if bu != "" {
				binding.Scope = foundation.NewID()
				scope := access.PolicyVersion{Kind: "scope", ID: binding.Scope, DefinitionID: foundation.NewID(), Number: 1, ScopeKind: "bu", ScopeID: bu}
				if err := accessdb.PublishVersion(f.ctx, tx, f.instance, admin.subject, foundation.NewID(), scope); err != nil {
					return err
				}
			}
			_, err := accessdb.ChangeAssignment(f.ctx, tx, f.instance, access.AssignmentChange{Operation: "issue", ID: id, RequestID: foundation.NewID(), Subject: reader.subject, Actor: admin.subject, Source: "proxy", Purpose: "bu", Binding: binding, ValidFrom: &from, ValidUntil: until})
			return err
		}))
	}
	service := f.runtime.Organization.(application.Service)
	store := *service.Store.(*orgdb.Store)
	newGuard := store.Guard
	nextDeadline := func() time.Time {
		var dbNow time.Time
		must(t, f.admin.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&dbNow))
		now := time.Now()
		if dbNow.After(now) {
			now = dbNow
		}
		return now.Add(4 * time.Second)
	}
	var deadline time.Time
	store.Guard = func(ctx context.Context, tx pgx.Tx, c access.Credentials) (access.Guard, error) {
		g, err := newGuard(ctx, tx, c)
		return grantExpiryExportGuard{g, tx, deadline}, err
	}
	service.Store = &store
	f.runtime.Organization = service
	// First the selected row loses its only export permission. Next only an unrelated creation grant expires.
	for _, tc := range []struct {
		action string
		status int
	}{{"bu.export", 403}, {"bu.create", 200}} {
		if tc.action == "bu.create" {
			issue("bu.export", nil, "")
		}
		deadline = nextDeadline()
		issue(tc.action, &deadline, "")
		selectionDownload(t, reader, body, tc.status)
	}
	// The selected membership is unchanged but a field in the CSV is no longer readable.
	f.exec("UPDATE access.subject_grant SET read_fields=ARRAY['code'] WHERE principal_id=$1 AND action='bu.read'", reader.subject)
	deadline = nextDeadline()
	issue("bu.read", &deadline, "")
	full := reader.call("GET", "/api/v1/business-units?q=QS", nil, "", 200)
	selectionDownload(t, reader, selectionBody(full, []string{}, true), 409)
	limited := reader.call("GET", "/api/v1/business-units?q=QS", nil, "", 200)
	if limited["selectionVersion"] == full["selectionVersion"] {
		t.Fatal("lost CSV field left selection version unchanged")
	}
	// Losing fields on an object outside the query leaves both membership and the CSV unchanged.
	deadline = nextDeadline()
	issue("bu.read", &deadline, otherBU)
	selectionDownload(t, reader, selectionBody(limited, []string{}, true), 200)
	deadline = nextDeadline()
	f.exec("UPDATE access.session SET idle_expires_at=$2 WHERE principal_id=$1", reader.subject, deadline)
	selectionDownload(t, reader, selectionBody(limited, []string{}, true), 401)
	if f.scalar("SELECT count(*) FROM access.security_event WHERE actor_subject_id=$1 AND action='bu.export'", reader.subject) != 2 {
		t.Fatal("timed denials left an export event")
	}
	if f.scalar("SELECT count(*) FROM access.security_event WHERE actor_subject_id=$1 AND action='session.logout'", reader.subject) != 0 {
		t.Fatal("idle timeout was recorded as voluntary logout")
	}
}

func TestManagedAccountRetainsPayCeiling(t *testing.T) {
	m := managed(t)
	var enterprise string
	for _, target := range viewMgmt(t, m.root, "roles").Targets {
		if target.Kind == "enterprise" {
			enterprise = target.ID
		}
	}
	role := m.cmd(m.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: "普通经办", Actions: []string{"department.read"}}, NewScope: &access.Definition{Kind: "scope", Name: "本企业", TargetKind: "enterprise", TargetID: enterprise}, NewFields: &access.Definition{Kind: "fields", Name: "名称", Read: []string{"name"}}}, 200)["target"].(string)
	var limit access.ManagementLimit
	for _, v := range viewMgmt(t, m.root, "roles?object="+role).Versions {
		if v.ID == role {
			limit = access.ManagementLimit{Owner: m.instance, Rights: []string{"account", "credential"}, Role: role, Scope: v.Scope, Fields: v.Fields, MaxProxyDays: 7}
		}
	}
	pwd := foundation.NewID()
	operator := m.create("audit-helpdesk", m.instance, pwd)
	m.cmd(m.root, access.ManagementCommand{Operation: "mandate.issue", Subject: operator, Limit: &limit}, 200)
	clerk := m.login("audit-helpdesk", pwd)
	target := m.create("audit-payholder", m.instance, foundation.NewID())
	account := func() access.ManagedAccount { return viewMgmt(t, m.root, "accounts?subject="+target).Accounts[0] }
	cmd := func(action string) access.ManagementCommand {
		v := access.ManagementCommand{Operation: action, Subject: target, Revision: account().Revision}
		if action == "account.reset" {
			v.Password = foundation.NewID()
		}
		return v
	}
	m.cmd(clerk, cmd("account.reset"), 200)
	m.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'read')", m.instance, target, foundation.NewID())
	opts := viewMgmt(t, clerk, "accounts?subject="+target).Accounts[0].Options
	if slices.Contains(opts, "credential") || slices.Contains(opts, "account") {
		t.Error("delegated account options exceed the salary ceiling")
	}
	m.cmd(clerk, cmd("account.reset"), 403)
	m.cmd(clerk, cmd("account.disable"), 403)
	m.cmd(m.root, cmd("account.disable"), 200)
	m.cmd(clerk, cmd("account.enable"), 403)
	m.cmd(m.root, cmd("account.enable"), 200)
	m.exec("DELETE FROM access.fixture_base_pay_grant WHERE instance_id=$1 AND principal_id=$2", m.instance, target)
	m.cmd(clerk, cmd("account.reset"), 200)
}
