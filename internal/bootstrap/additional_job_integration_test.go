//go:build integration

package bootstrap_test

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"maps"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// No development duties, existing personnel, payroll or seeded organizations.
// Management publishes the roles, a separate operator establishes the references,
// and the clerk first hires J1 before acquiring any secondary appointment grant.
func TestAdditionalJobFromFirstHire(t *testing.T) {
	type M = planBody
	id := foundation.NewID
	const entry = "2024-01-01"
	const first = "2025-07-01"
	const last = "2025-08-31"
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	secret := id()
	must(t, bootstrap.ConfigureLocalRoles(ctx, pool, secret))
	dsn, err := url.Parse(pool.Config().ConnString())
	must(t, err)
	dsn.User = url.UserPassword("chnhcm_api", secret)
	init := bootstrap.InitInput{Instance: id(), EnterpriseCode: "LOCAL", EnterpriseName: "兼岗验证企业", Start: "1900-01-01", Login: "admin", Password: id()}
	init.FirstHireRule = &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: entry}
	must(t, bootstrap.Initialize(ctx, pool, init))
	must(t, bootstrap.ChangePersonnelPolicy(ctx, pool, init.Instance, a.PersonPolicyCommand{InstanceID: init.Instance, RequestID: id(), Operation: "set", Registration: true, HireCheck: true, ValidUntil: time.Now().Add(time.Hour).Truncate(time.Second), OrdinaryDays: 30, EvidenceDays: 60, MaterialDays: 10, MaterialEvidenceDays: 20, ContactDays: 15, ContactEvidenceDays: 45}))
	r, e := bootstrap.Open(ctx, dsn.String(), init.Instance)
	must(t, e)
	t.Cleanup(r.Close)
	f := &fixture{t: t, ctx: ctx, admin: pool, runtime: r, instance: init.Instance, password: init.Password, server: httptest.NewUnstartedServer(nil)}
	api := &bootstrap.API{Runtime: r, InsecureLocal: true, Origin: "http://" + f.server.Listener.Addr().String()}
	f.server.Config.Handler = api.Handler()
	f.server.Start()
	t.Cleanup(f.server.Close)
	m := &managementFixture{f, f.login("admin", init.Password), init.Password}
	if m.scalar("SELECT count(*) FROM access.grant_assignment") != 0 {
		t.Fatal("expected empty grants")
	}
	var enterprise string
	for _, item := range m.root.call("GET", "/api/v1/access/roles", nil, "", 200)["targets"].([]any) {
		if r := item.(M); r["kind"] == "enterprise" {
			enterprise = r["id"].(string)
		}
	}
	if !foundation.ValidID(enterprise) {
		t.Fatal("企业不可选")
	}
	login := a.LoginInput{Login: "setup-operator", Password: id()}
	setup := m.create(login.Login, init.Instance, login.Password)
	config := m.login(login.Login, login.Password)
	password := id()
	subject := m.create("additional-clerk", init.Instance, password)
	clerk := m.login("additional-clerk", password)
	qm := &queryManager{m, subject, enterprise, init.Instance, clerk}
	inst := a.Definition{TargetKind: "instance", TargetID: init.Instance}
	ent := a.Definition{TargetKind: "enterprise", TargetID: enterprise}
	issue := func(who, action, read, write string) string {
		t.Helper()
		return firstIssue(m, who, firstRole(ent, action, read, write), nil)
	}
	countryRole := firstRole(inst, "country.read country.history.read", "name code effectiveDate state", "")
	otherCountry := firstIssue(m, setup, countryRole, nil)
	firstIssue(m, setup, firstRole(inst, "country.create", "", "code name nameEn phoneCode effectiveDate operationType operationReason"), nil)
	must(t, r.InitializeCountryCatalog(ctx, login))
	const basic = "code name effectiveDate operationType operationReason"
	const dept = "code name managementBuId effectiveDate operationType operationReason"
	issue(setup, "bu.create", "", basic)
	issue(setup, "bu.read bu.history.read", "code name effectiveDate", "")
	issue(setup, "bu.reference.read", "code name", "")
	issue(setup, "department.create", "", dept)
	issue(setup, "legalentity.create", "", basic+" countryRegionId subjectType")
	issue(setup, "job.create", "gradeIds jobFamilyId jobFunctionId", basic+" jobFunctionId jobFamilyId gradeIds")
	for _, kind := range []string{"jobfamily", "jobfunction", "grade"} {
		issue(setup, kind+".create", "", basic)
		if kind != "grade" {
			issue(setup, kind+".read "+kind+".history.read", "name code status effectiveDate", "")
		}
	}
	for _, kind := range []string{"assignmentpolicy", "legalpurpose"} {
		issue(setup, kind+".maintain", "rule", "rule")
		issue(setup, kind+".read "+kind+".history.read", "rule", "")
	}
	const jobFields = "code name jobFunctionId jobFamilyId effectiveDate status"
	var jobGrant string
	for _, who := range []string{setup, subject} {
		issue(who, "department.read department.history.read", dept+" status", "")
		issue(who, "legalentity.read legalentity.history.read", "name code countryRegionId subjectType status effectiveDate operationType", "")
		jobGrant = issue(who, "job.read job.history.read", jobFields+" gradeIds", "")
		issue(who, "grade.read grade.history.read", "name code status effectiveDate", "")
		issue(who, "assignmentpolicy.check", "rule", "")
		issue(who, "legalpurpose.check", "rule", "")
	}
	create := func(path string, body M, field string) string {
		t.Helper()
		return config.call("POST", path, body, id(), 201)[field].(string)
	}
	employer := create("/api/v1/legal-entities", M{"code": "T1", "name": "合成雇主", "countryRegionId": geoCountry203(t, f, "CN"), "subjectType": "legal_person", "effectiveDate": entry, "operationType": "CREATE", "operationReason": "NEW_LEGAL_ENTITY"}, "legalEntityId")
	config.call("POST", "/api/v1/legal-entities/"+employer+"/purposes", M{"expectedVersion": "", "row": M{"id": id(), "role": "employer", "kind": "declaration", "basis": "合成用工", "from": entry}}, id(), 200)
	bu := create("/api/v1/business-units", createBody("BU321", entry), "buId")
	department := func(code, name string) string {
		body := departmentCreateBody(code, bu)
		body["name"], body["effectiveDate"] = name, entry
		return create("/api/v1/departments", body, "departmentId")
	}
	d1, d2 := department("D1", "研发部门"), department("D2", "培训部门")
	object := func(kind, code, reason string, extra M) string {
		body := M{"code": code, "name": "合成" + code, "effectiveDate": entry, "operationType": "CREATE", "operationReason": reason}
		maps.Copy(body, extra)
		return create(base307(kind), body, "objectId")
	}
	family := object("jobfamily", "FA321", "NEW_JOB_FAMILY", nil)
	function := object("jobfunction", "FN321", "NEW_JOB_FUNCTION", nil)
	grade := object("grade", "P5", "NEW_GRADE", nil)
	job := object("job", "JOB321", "NEW_JOB", M{"jobFamilyId": family, "jobFunctionId": function, "gradeIds": []string{grade}})
	const policies = "/api/v1/assignment-policies"
	for _, purpose := range []string{"hire", "secondary"} {
		version := ""
		if purpose == "secondary" {
			version = config.call("GET", policies, nil, "", 200)["version"].(string)
		}
		config.call("POST", policies, M{"expectedVersion": version, "row": M{"id": id(), "category": "Employee", "purpose": purpose, "mode": "JobOnly", "from": entry}}, id(), 200)
	}
	issue(subject, a.RegisterPerson, "", "name document")
	// Registration alone discloses no personnel identifier. The grantor
	// selects the registered person, then the clerk reopens the same receipt.
	registration := M{"submissionId": id(), "name": "合成甲", "primaryDocument": M{"kind": "passport", "number": "TEST-A321"}}
	register := func() M { return clerk.call("POST", "/api/v1/persons", registration, "", 200) }
	if got := register(); got["outcome"] != "accepted" || got["id"] != nil || got["sourceVersion"] != nil {
		t.Fatal("unexpected registration projection")
	}
	var registered string
	choices := m.root.call("GET", "/api/v1/access/query-targets?role=person-scope", nil, "", 200)["rows"].([]any)
	if len(choices) != 1 {
		t.Fatal("普通人员授权候选不唯一", len(choices))
	}
	registered = choices[0].(M)["id"].(string)
	firstIssue(m, subject, firstRole(a.Definition{TargetKind: "person", TargetID: registered}, a.CheckHireIdentity, "name document", ""), nil)
	qm.grant(qm.role("directory", "person", registered), registered, "duty", nil)
	person, ok := register()["id"].(string)
	if !ok || person != registered || m.scalar("SELECT count(*) FROM personnel.person") != 1 {
		t.Fatal("same registration must disclose the one authorized person")
	}
	t.Logf("registration=%s person=%s", registration["submissionId"], person)
	scope := func(kind, department string) a.Definition {
		return a.Definition{TargetKind: kind, HirePersonID: person, HireEmployerID: employer, HireDepartmentID: department}
	}
	firstIssue(m, subject, firstRole(scope(a.DirectHireScope, d1), a.DirectHire, "basis arrangement", ""), nil)
	in := M{"person": person, "employer": employer, "department": d1, "job": job, "grade": grade, "arrival": entry, "notice": "合成首聘"}
	in["expected"] = clerk.call("POST", "/api/v1/hires/preview", in, "", 200)["adoption"]
	hireKey := id()
	hired := clerk.call("POST", "/api/v1/hires", in, hireKey, 200)
	if hired["outcome"] != "accepted" {
		t.Fatal(hired)
	}
	read := qm.role("employment", "person", person)
	findPost := func(exclude string) string {
		t.Helper()
		found := m.root.call("GET", "/api/v1/access/query-targets?subject="+subject+"&role="+read.ID, nil, "", 200)
		var result string
		for _, v := range found["rows"].([]any) {
			id := v.(M)["id"].(string)
			if id != exclude {
				if result != "" || !foundation.ValidID(id) {
					t.Fatal("任职授权候选异常")
				}
				result = id
			}
		}
		if result == "" {
			t.Fatal("无新增任职授权候选")
		}
		return result
	}
	j1 := findPost("")
	sourceRead := qm.grant(read, j1, "duty", nil)
	path := "/api/v1/assignments/" + j1
	source := func() any { return clerk.call("GET", path+"?businessAt="+first, nil, "", 200)["sourceVersion"] }
	request := M{"from": first, "lastDay": last, "parallel": false, "job": job, "department": d2, "notice": "合成兼岗", "grade": grade, "expectedSourceVersion": source()}
	post := func(key string, body M, status int) M {
		t.Helper()
		return clerk.call("POST", path+"/additional-assignments", body, key, status)
	}
	resolve := func(key string) M {
		t.Helper()
		return clerk.call("POST", "/api/v1/hires/submissions/"+key+"/resolve", nil, "", 200)
	}
	limited := func(r M, key string) {
		t.Helper()
		if len(r) != 2 || r["submissionId"] != key || r["outcome"] != "accepted" {
			t.Fatalf("unexpected receipt %v", r)
		}
	}
	permit := func(action, d string) string {
		fields := "basis arrangement"
		if action == a.AdditionalJob {
			fields += " job department"
		}
		return firstIssue(m, subject, firstRole(scope(a.AdditionalJobScope, d), action, fields, ""), nil)
	}
	post(id(), request, 403)
	originalGrant := permit(a.AdditionalJob, d1)
	targetGrant := permit(a.AdditionalJob, d2)
	post(id(), request, 403)
	options := func(kind string, page int) []M {
		t.Helper()
		body := M{"from": first, "lastDay": last, "kind": kind, "page": page, "parallel": false}
		if kind != "department" {
			body["department"] = d2
		}
		if kind == "grade" {
			body["job"] = job
		}
		return rows400(t, clerk, path+"/additional-options", body)
	}
	if got := options("department", 1); len(got) != 0 {
		t.Fatal("proposal read missing", got)
	}
	proposal := permit(a.AdditionalJobTarget, d2)
	for kind, want := range map[string]string{"department": d2, "job": job, "grade": grade} {
		if got := options(kind, 1); len(got) != 1 || got[0]["id"] != want || len(options(kind, 2)) > 0 {
			t.Fatal(kind, got)
		}
	}
	qm.revoke(jobGrant)
	for _, missing := range []string{"job.read", "job.history.read"} {
		var refs []string
		for _, action := range []string{"job.read", "job.history.read"} {
			fields := jobFields
			if action != missing {
				fields += " gradeIds"
			}
			refs = append(refs, issue(subject, action, fields, ""))
		}
		if got := options("job", 1); len(got) != 0 {
			t.Fatal(missing, got)
		}
		post(id(), request, 403)
		for _, g := range refs {
			qm.revoke(g)
		}
	}
	issue(subject, "job.read job.history.read", jobFields+" gradeIds", "")
	clerk.call("POST", path+"/additional-options", M{"kind": "department", "from": first, "lastDay": last, "position": id(), "parallel": false, "page": 1}, "", 403)
	clerk.call("POST", path+"/additional-arrangement", M{"from": first, "parallel": true, "employer": employer}, "", 403)
	mode := clerk.call("POST", path+"/additional-arrangement", M{"from": first, "lastDay": last, "parallel": false}, "", 200)
	if mode["gradeRequired"] != true || mode["positionRequired"] != false || mode["jobRequired"] != true {
		t.Fatal(mode)
	}
	noGrade := maps.Clone(request)
	delete(noGrade, "grade")
	post(id(), noGrade, 409)
	stale := maps.Clone(request)
	stale["expectedSourceVersion"] = id()
	post(id(), stale, 409)
	if m.scalar("SELECT count(*) FROM staffing.assignment") != 1 {
		t.Fatal("rejected operation created an assignment")
	}
	closed := id()
	if got := resolve(closed); got["outcome"] != "not_applied" || len(got) != 2 {
		t.Fatal(got)
	}
	post(closed, request, 409)
	qm.revoke(proposal)
	country := firstIssue(m, subject, countryRole, nil)
	proposal = checkAdditionalJobWait(t, m, clerk, path, request, otherCountry, country, originalGrant, targetGrant, func(until *time.Time) string {
		return firstIssue(m, subject, firstRole(scope(a.AdditionalJobScope, d2), a.AdditionalJobTarget, "basis arrangement", ""), until)
	})
	qm.revoke(country)
	key := id()
	// Both attempts start with the same head and no existing J2.
	type attempt struct {
		status int
		result M
		err    error
	}
	recv := make(chan attempt, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			status, out, err := clerk.response("POST", path+"/additional-assignments", request, key)
			recv <- attempt{status, out, err}
		}()
	}
	close(start)
	for range 2 {
		got := <-recv
		must(t, got.err)
		if got.status != 200 {
			t.Fatal(got.status, got.result)
		}
		limited(got.result, key)
	}
	limited(post(key, request, 200), key)
	limited(resolve(key), key)
	if other := config.call("POST", "/api/v1/hires/submissions/"+key+"/resolve", nil, "", 200); len(other) != 2 || other["outcome"] != "not_applied" {
		t.Fatal(other)
	}
	post(key, stale, 409)
	second := id()
	limited(post(second, request, 200), second)
	j2 := findPost(j1)
	if source() != request["expectedSourceVersion"] || m.scalar("SELECT count(*) FROM staffing.employment") != 1 || m.scalar("SELECT count(*) FROM staffing.assignment") != 2 || m.scalar("SELECT count(*) FROM staffing.employment_outbox") != 2 {
		t.Fatal("duplicate or changed source")
	}
	if m.scalar("SELECT count(*) FROM staffing.assignment WHERE id=$1 AND period=daterange('2025-07-01','2025-09-01','[)')", j2) != 1 {
		t.Fatal("wrong secondary interval")
	}
	targetRead := qm.grant(read, j2, "duty", nil)
	visible := resolve(key)
	if visible["assignment"] != j2 || visible["recordNumber"] != 1.0 || visible["action"] == nil {
		t.Fatal(visible)
	}
	clerk.call("GET", "/api/v1/employment-actions/"+visible["action"].(string), nil, "", 403)
	for _, grant := range []string{proposal, targetGrant, originalGrant, sourceRead} {
		qm.revoke(grant)
		post(key, request, 403)
		if got := resolve(key); got["assignment"] != j2 {
			t.Fatal(got)
		}
		switch grant {
		case proposal:
			proposal = permit(a.AdditionalJobTarget, d2)
		case targetGrant:
			targetGrant = permit(a.AdditionalJob, d2)
		case originalGrant:
			originalGrant = permit(a.AdditionalJob, d1)
		}
	}
	qm.revoke(targetRead)
	limited(resolve(key), key)
	t.Logf("instance=%s person=%s hire=%s J1=%s J2=%s submission=%s alias=%s revision=%v", init.Instance, person, hireKey, j1, j2, key, second, visible["revision"])
}

// Pause after J2 has been written but before publishing its event. The role,
// scope and fields are three independently immutable versions. A different
// subject's otherwise identical country role must remain free.
func checkAdditionalJobWait(t *testing.T, m *managementFixture, clerk *browser, path string, request planBody, other, country, source, target string, grant func(*time.Time) string) string {
	t.Helper()
	ctx := m.ctx
	_, e := m.admin.Exec(ctx, `CREATE FUNCTION staffing.hold_additional_event() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN PERFORM pg_advisory_xact_lock(432109); RETURN NEW; END$$;
 CREATE TRIGGER hold_additional_event BEFORE INSERT ON staffing.employment_outbox FOR EACH ROW EXECUTE FUNCTION staffing.hold_additional_event()`)
	must(t, e)
	defer func() {
		_, err := m.admin.Exec(ctx, "DROP TRIGGER hold_additional_event ON staffing.employment_outbox; DROP FUNCTION staffing.hold_additional_event()")
		must(t, err)
	}()
	noChange := func(key string) {
		t.Helper()
		if m.scalar("SELECT count(*) FROM staffing.hire_terminal WHERE submission_id=$1", key) != 0 ||
			m.scalar("SELECT count(*) FROM staffing.assignment") != 1 || m.scalar("SELECT count(*) FROM staffing.employment_record") != 1 ||
			m.scalar("SELECT count(*) FROM staffing.employment_outbox") != 1 {
			t.Fatal("rolled back J2 left a receipt, assignment, number or event", key)
		}
	}
	hold, e := m.admin.Begin(ctx)
	must(t, e)
	defer hold.Rollback(ctx)
	_, e = hold.Exec(ctx, "SELECT pg_advisory_xact_lock(432109)")
	must(t, e)
	key := foundation.NewID()
	until := time.Now().Add(1500 * time.Millisecond).Truncate(time.Microsecond)
	short := grant(&until)
	result := make(chan int, 1)
	go func() {
		status, r, err := clerk.response("POST", path+"/additional-assignments", request, key)
		if err != nil || r["code"] != "ACCESS_DENIED" {
			result <- -status
			return
		}
		result <- status
	}()
	waitForBlockedTransaction(t, m.fixture, hold.Conn().PgConn().PID())
	for _, kind := range []string{"role", "scope", "fields"} {
		for _, ref := range []string{other, country, source, target, short} {
			var version string
			err := m.admin.QueryRow(ctx, `SELECT v.version_id FROM access.grant_revision r
 JOIN access.policy_version v ON v.instance_id=r.instance_id AND v.kind=$3
 AND v.version_id=CASE v.kind WHEN 'role' THEN r.role_id WHEN 'scope' THEN r.scope_id ELSE r.fields_id END
 WHERE r.instance_id=$1 AND r.grant_id=$2 AND r.revision=1 FOR UPDATE OF v NOWAIT`, m.instance, ref, kind).Scan(&version)
			if ref == other {
				must(t, err)
				continue
			}
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "55P03" {
				t.Fatalf("%s grant=%s should be held, got %v", kind, ref, err)
			}
		}
	}
	waitForStoredGrantExpiry(t, m.fixture, hold, short)
	must(t, hold.Commit(ctx))
	if got := <-result; got != 403 {
		t.Fatalf("expected expiry at last guard check, status %d", got)
	}
	noChange(key)
	restored := grant(nil)
	// An event failure rolls back the business savepoint and its request.
	m.exec("ALTER TABLE staffing.employment_outbox ADD CONSTRAINT reject_additional_event CHECK(false) NOT VALID")
	clerk.call("POST", path+"/additional-assignments", request, key, 503)
	m.exec("ALTER TABLE staffing.employment_outbox DROP CONSTRAINT reject_additional_event")
	noChange(key)
	t.Logf("expiry and event rollback request=%s grant=%s restored=%s country=%s unrelated=%s", key, short, restored, country, other)
	return restored
}
