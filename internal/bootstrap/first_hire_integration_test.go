//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/bootstrap"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFirstHireAndPurposeProtection(t *testing.T) {
	type M = map[string]any
	h := legalSetup206(t)
	b := h.b
	init := bootstrap.InitInput{Instance: h.f.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: h.f.password, PersonnelProfile: "registrar", PersonalProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2027-04-01"}}
	must(t, bootstrap.Initialize(h.f.ctx, h.f.admin, init))
	cred := geoCredentials203(t, h.f, "admin", h.f.password)
	entity := h.create("HIRE37", "CN", "legal_person")["id"].(string)
	row := org.LegalPurpose{ID: f.NewID(), Role: "employer", Kind: "declaration", Basis: "用人单位资格", Period: f.Period{From: "2027-04-01"}}
	legal := h.f.runtime.LegalPurposes
	decl, err := legal.DeclarePurpose(h.f.ctx, cred, entity, f.NewID(), f.RuleChange[org.LegalPurpose]{Row: row})
	must(t, err)
	v, err := legal.Purposes(h.f.ctx, cred, entity, "")
	must(t, err)
	row = v.Rows[0]
	bu := b.call("POST", "/api/v1/business-units", createBody("BUH37", "2026-01-01"), f.NewID(), 201)["buId"].(string)
	dep := b.call("POST", "/api/v1/departments", departmentCreateBody("DH37", bu), f.NewID(), 201)["departmentId"].(string)
	staff := staffing307{t, h.f, b}
	family := staff.create("jobfamily", "FH37", "")["id"].(string)
	job := staff.create("job", "JH37", family)["id"].(string)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": "", "row": M{"id": f.NewID(), "category": "Employee", "purpose": "hire", "mode": "JobOnly", "from": "2027-04-01"}}, f.NewID(), 200)
	p := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "首单样本"}, "", 200)
	person := p["id"].(string)
	personPath := "/api/v1/persons/" + person
	in := M{"person": person, "employer": entity, "department": dep, "job": job, "arrival": "2027-04-01", "notice": "人事部三月直接任用通知，四月一日到岗"}
	preview := func() M { return b.call("POST", "/api/v1/hires/preview", in, "", 200) }
	if v := preview(); len(v["missing"].([]any)) != 1 || v["adoption"] != nil {
		t.Fatal(v)
	}
	correct := func(changes []M) {
		p = b.call("POST", personPath+"/corrections", M{"submissionId": f.NewID(), "expectedSourceVersion": p["sourceVersion"], "documents": changes}, "", 200)
	}
	b.call("POST", "/api/v1/hires", in, f.NewID(), 409)
	correct([]M{{"fields": M{"documentKind": "passport", "documentNumber": "SYNTH-H37", "expiryDate": "2027-03-31"}}})
	chdoc := func(fields M) {
		doc := b.call("GET", personPath+"?view=edit", nil, "", 200)["documents"].([]any)[0].(M)
		correct([]M{{"itemId": doc["itemId"], "expectedRevision": doc["revision"], "fields": fields}})
	}
	zero := func(stage string) {
		t.Helper()
		for _, table := range []string{"employment", "employment_record", "assignment", "employment_primary", "employment_action", "employment_outbox", "assignment_segment"} {
			if n := h.f.scalar("SELECT count(*) FROM staffing." + table); n != 0 {
				t.Fatalf("%s: %s=%d", stage, table, n)
			}
		}
		t.Log(stage, "工作关系=0 任职=0 主选择=0 事件=0")
	}
	for _, field := range []string{"bu", "location"} {
		invalid := maps.Clone(in)
		invalid[field] = f.NewID()
		b.call("POST", "/api/v1/hires/preview", invalid, "", 409)
		b.call("POST", "/api/v1/hires", invalid, f.NewID(), 409)
		zero("无效拟任目标 " + field)
	}
	// A future BU is available only in its active interval. Scope the candidate
	// query to the employee and look up the adopted source by its dated name.
	futureInput := createBody("HFUT", "2027-04-01")
	futureInput["name"] = "四月试办单元"
	future := b.call("POST", "/api/v1/business-units", futureInput, f.NewID(), 201)["buId"].(string)
	for _, tc := range []struct {
		kind, day, name, id string
		count               int
	}{
		{"bu", "2027-03-31", "四月试办单元", future, 0}, {"bu", "2027-04-01", "四月试办单元", future, 1},
		{"job", "2027-04-01", "", job, 1}, {"department", "2027-04-01", "", dep, 1},
	} {
		opts := rows400(t, b, "/api/v1/hires/targets", M{"kind": tc.kind, "arrival": tc.day, "person": person, "page": 1, "search": tc.name})
		count := 0
		for _, opt := range opts {
			if opt["id"] == tc.id {
				count++
			}
		}
		if count != tc.count {
			t.Fatalf("kind=%s day=%s got %v", tc.kind, tc.day, opts)
		}
	}
	// Candidate filtering applies one grant to the known arrangement. An
	// unknown employer while choosing the department must not hide that department.
	h.policy("UPDATE access.employment_grant SET employer_id=$2,department_id=$3 WHERE principal_id=$1 AND action='hire'", b.subject, entity, dep)
	otherDep := b.call("POST", "/api/v1/departments", departmentCreateBody("DOTHER37", bu), f.NewID(), 201)["departmentId"].(string)
	scoped := rows400(t, b, "/api/v1/hires/targets", M{"person": person, "kind": "department", "arrival": "2027-04-01", "page": 1})
	if len(scoped) != 1 || scoped[0]["id"] != dep {
		t.Fatal("unexpected department choices", scoped)
	}
	outside := maps.Clone(in)
	outside["department"] = otherDep
	b.call("POST", "/api/v1/hires", outside, f.NewID(), 403)
	zero("拟任部门超出范围")
	in["bu"] = bu
	in["expected"] = preview()["adoption"]
	chdoc(M{"documentNumber": "SYNTH-H37-NEW"})
	b.call("POST", "/api/v1/hires", in, f.NewID(), 409)
	zero("换证")
	delete(in, "expected")
	in["expected"] = preview()["adoption"]
	h.policy("DELETE FROM access.person_grant WHERE principal_id=$1 AND action='hire.check'", b.subject)
	b.call("POST", "/api/v1/hires", in, f.NewID(), 404)
	zero("撤权")
	h.policy("INSERT INTO access.person_grant(instance_id,principal_id,action,purpose,fields) VALUES($1,$2,'hire.check','hire',array['name','document'])", h.f.instance, b.subject)
	// Hold the narrowed declaration uncommitted and observe Hire waiting on that exact connection.
	hold, err := h.f.runtime.Pool.Begin(h.f.ctx)
	must(t, err)
	defer hold.Rollback(h.f.ctx)
	narrow := row
	narrow.Until = "2027-05-01"
	narrowed, err := legal.DeclarePurpose(dbtx.With(h.f.ctx, hold), cred, entity, f.NewID(), f.RuleChange[org.LegalPurpose]{Expected: decl.Version, Row: narrow})
	must(t, err)
	type response struct {
		status int
		err    error
	}
	async := func(path string, body M, key string) <-chan response {
		ch := make(chan response, 1)
		go func() { status, _, err := b.response("POST", path, body, key); ch <- response{status, err} }()
		return ch
	}
	req := async("/api/v1/hires", in, f.NewID())
	waitForBlockedTransaction(t, h.f, hold.Conn().PgConn().PID())
	must(t, hold.Commit(h.f.ctx))
	if got := <-req; got.err != nil || got.status != 409 {
		t.Fatal(got)
	}
	zero("先收窄用途")
	v, err = legal.Purposes(h.f.ctx, cred, entity, "")
	must(t, err)
	row = v.Rows[0]
	row.Until = ""
	decl, err = legal.DeclarePurpose(h.f.ctx, cred, entity, f.NewID(), f.RuleChange[org.LegalPurpose]{Expected: narrowed.Version, Row: row})
	must(t, err)
	delete(in, "expected")
	in["expected"] = preview()["adoption"]
	// A receipt failure happens after the business savepoint, including its Outbox, has succeeded.
	rollbackKey := f.NewID()
	_, err = h.f.admin.Exec(h.f.ctx, "ALTER TABLE staffing.hire_terminal ADD CONSTRAINT test_terminal_failure CHECK(outcome <> 'accepted') NOT VALID")
	must(t, err)
	b.call("POST", "/api/v1/hires", in, rollbackKey, 503)
	zero("提交回执落库失败")
	if h.f.scalar("SELECT count(*) FROM staffing.hire_terminal WHERE submission_id=$1", rollbackKey) != 0 {
		t.Fatal("terminal failure left a receipt")
	}
	_, err = h.f.admin.Exec(h.f.ctx, "ALTER TABLE staffing.hire_terminal DROP CONSTRAINT test_terminal_failure")
	must(t, err)
	recovered := b.call("POST", "/api/v1/hires/submissions/"+rollbackKey+"/resolve", nil, "", 200)
	if recovered["outcome"] != "not_applied" || recovered["action"] != nil {
		t.Fatal("incorrect resolution after terminal failure", recovered)
	}
	// Pause the real command at its last business insert, after its employment and choices exist.
	_, err = h.f.admin.Exec(h.f.ctx, `CREATE FUNCTION staffing.hold_test_hire() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN PERFORM pg_advisory_xact_lock(373737);RETURN NEW;END$$;
	CREATE TRIGGER hold_test_hire BEFORE INSERT ON staffing.employment_outbox FOR EACH ROW EXECUTE FUNCTION staffing.hold_test_hire()`)
	must(t, err)
	hold, err = h.f.admin.Begin(h.f.ctx)
	must(t, err)
	defer hold.Rollback(h.f.ctx)
	_, err = hold.Exec(h.f.ctx, "select pg_advisory_xact_lock(373737)")
	must(t, err)
	// A borrowed Organization guard supplies legalpurpose.check. Its last
	// grant can expire after that port returns and before Staffing commits.
	issueCheck := replaceAdminPurposeGrant(t, h.f, b)
	expiry := time.Now().Add(1400 * time.Millisecond)
	expiringGrant := issueCheck(&expiry)
	expiringKey := f.NewID()
	req = async("/api/v1/hires", in, expiringKey)
	waitForBlockedTransaction(t, h.f, hold.Conn().PgConn().PID())
	waitForStoredGrantExpiry(t, h.f, hold, expiringGrant)
	must(t, hold.Commit(h.f.ctx))
	if got := <-req; got.err != nil || got.status != 403 {
		t.Fatal("cross-domain permission expired before commit", got)
	}
	zero("入职用途授权在发布等待中到期")
	if h.f.scalar("SELECT count(*) FROM staffing.hire_terminal WHERE submission_id=$1", expiringKey) != 0 {
		t.Fatal("expired nested grant left a receipt")
	}
	issueCheck(nil)
	hold, err = h.f.admin.Begin(h.f.ctx)
	must(t, err)
	defer hold.Rollback(h.f.ctx)
	_, err = hold.Exec(h.f.ctx, "select pg_advisory_xact_lock(373737)")
	must(t, err)
	key := f.NewID()
	req = async("/api/v1/hires", in, key)
	waitForBlockedTransaction(t, h.f, hold.Conn().PgConn().PID())
	var writer uint32
	must(t, h.f.admin.QueryRow(h.f.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=any(pg_blocking_pids(pid))", hold.Conn().PgConn().PID()).Scan(&writer))
	v, err = legal.Purposes(h.f.ctx, cred, entity, "")
	must(t, err)
	row = v.Rows[0]
	row.Until = "2027-05-01"
	edit := async(legal206Path+"/"+entity+"/purposes", M{"expectedVersion": decl.Version, "row": row}, f.NewID())
	waitForBlockedTransaction(t, h.f, writer)
	must(t, hold.Commit(h.f.ctx))
	if got := <-req; got.err != nil || got.status != 200 {
		t.Fatal(got)
	}
	if got := <-edit; got.err != nil || got.status != 409 {
		t.Fatal(got)
	}
	resolve := func(key string) M { return b.call("POST", "/api/v1/hires/submissions/"+key+"/resolve", nil, "", 200) }
	receipt := resolve(key)
	if receipt["outcome"] != "accepted" || receipt["employment"] == nil || receipt["assignment"] == nil || receipt["recordNumber"] != 0.0 {
		t.Fatal(receipt)
	}
	if b.call("POST", "/api/v1/hires", in, key, 200)["action"] != receipt["action"] {
		t.Fatal("duplicate")
	}
	changed := maps.Clone(in)
	changed["notice"] = "另一说明"
	b.call("POST", "/api/v1/hires", changed, key, 409)
	b.call("POST", "/api/v1/hires", in, f.NewID(), 409)
	daily := func(day string, ppl float64) M {
		result := b.call("GET", personPath+"/employment?businessAt="+day, nil, "", 200)
		if result["people"] != ppl || result["assignments"] != ppl || result["seats"] != 0.0 {
			t.Fatal(result)
		}
		return result
	}
	daily("2027-03-31", 0)
	action := daily("2027-04-01", 1)["actions"].([]any)[0].(M)
	if action["recordNumber"] != 0.0 || action["primaryJob"] != true {
		t.Fatal("首任期未接入本人 0 号", action)
	}
	if n := h.f.scalar(`SELECT count(*) FROM staffing.assignment_segment WHERE assignment_id=$1 AND period @> date '2027-04-01'
        AND adoption->>'seats'='0' AND adoption->>'position'='' AND adoption->>'jobRevision'<>'' AND adoption->>'departmentRevision'<>''`, receipt["assignment"]); n != 1 {
		t.Fatal("missing adopted JobOnly segment", n)
	}
	if n := h.f.scalar("SELECT count(*) FROM staffing.employment_primary"); n != 2 {
		t.Fatal(n)
	}
	if n := h.f.scalar("SELECT count(*) FROM staffing.employment_action_revision WHERE adoption->'sources'->'identity'->>'personVersion'=$1 AND adoption->'sources'->>'rule'='T02-employee-1'", p["sourceVersion"]); n != 1 {
		t.Fatal("missing immutable adoption")
	}
	b.call("POST", "/api/v1/employment-actions/"+action["id"].(string)+"/cancel", M{"revision": action["revision"], "reason": "任用通知于到岗前撤回"}, f.NewID(), 200)
	daily("2027-04-01", 0)
	if resolve(key)["recordNumber"] != 0.0 || resolve(key)["action"] != receipt["action"] || b.call("POST", "/api/v1/hires", in, key, 200)["action"] != receipt["action"] {
		t.Fatal("lost original result")
	}
	if h.f.scalar("SELECT count(*) FROM staffing.employment_primary") != 0 || h.f.scalar("SELECT count(*) FROM staffing.employment_outbox") != 2 {
		t.Fatal("cancellation effects")
	}
	missing := f.NewID()
	if resolve(missing)["outcome"] != "not_applied" {
		t.Fatal("late submission not closed")
	}
	b.call("POST", "/api/v1/hires", in, missing, 409)
	path := "/api/v1/employment-actions/" + action["id"].(string)
	original := b.call("GET", path, nil, "", 200)
	issued := b.call("GET", path+"?adoptedRef="+action["revision"].(string), nil, "", 200)
	if original["action"].(M)["cancelled"] != true || issued["action"].(M)["cancelled"] != false {
		t.Fatal("当前原办理应反映撤销，签发时的修订应保留当时状态")
	}
	identity := original["sources"].(M)["identity"].(M)
	if identity["personId"] != person || identity["personVersion"] != p["sourceVersion"] || action["canHistory"] != true {
		t.Fatal("incorrect original source or action permission")
	}
	if n := h.f.scalar(`SELECT count(*) FROM personnel.document_payload
		WHERE instance_id=$1 AND person_id=$2 AND version=$3 AND item_id=$4 AND revision=$5 AND expiry_date=DATE '2027-03-31'`,
		h.f.instance, person, identity["personVersion"], identity["documentId"], identity["documentRevision"]); n != 1 {
		t.Fatal("hire did not adopt the original document that expired before arrival")
	}
	h.policy("DELETE FROM access.employment_grant WHERE principal_id=$1 AND action='history'", b.subject)
	b.call("GET", path, nil, "", 403)
	if daily("2027-04-01", 0)["actions"].([]any)[0].(M)["canHistory"] != false {
		t.Fatal("history still offered after revocation")
	}
	h.policy("DELETE FROM access.fixture_employment_grant WHERE principal_id=$1 AND action='read'", b.subject)
	if got := resolve(key); got["action"] != nil || got["employment"] != nil || got["recordNumber"] != nil || got["outcome"] != "accepted" {
		t.Fatal("receipt disclosed after revocation", got)
	}
	if len(daily("2027-04-01", 0)["actions"].([]any)) != 0 {
		t.Fatal("hidden actions disclosed")
	}
}

func TestLegal408HireTermsAndOriginal(t *testing.T) {
	type M = map[string]any
	h := legalSetup206(t)
	b := h.b
	init := bootstrap.InitInput{Instance: h.f.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: h.f.password, PersonnelProfile: "registrar", PersonalProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2027-04-01"}}
	must(t, bootstrap.Initialize(h.f.ctx, h.f.admin, init))
	entity := h.create("408-EMP", "MO", "legal_person")
	entityID := entity["id"].(string)
	path := legal206Path + "/" + entityID + "/purposes"
	bu := b.call("POST", "/api/v1/business-units", createBody("408-HBU", "2026-01-01"), f.NewID(), 201)["buId"].(string)
	dep := b.call("POST", "/api/v1/departments", departmentCreateBody("408-HD", bu), f.NewID(), 201)["departmentId"]
	loc := (&location204{t, h.f, b, h.countries}).create("408-HL", "MO", "", "2026-01-01")["id"]
	staff := staffing307{t, h.f, b}
	family := staff.create("jobfamily", "408-HF", "")
	job := staff.create("job", "408-HJ", family["id"].(string))
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": "", "row": M{"id": f.NewID(), "category": "Employee", "purpose": "hire", "mode": "JobOnly", "from": "2027-04-01"}}, f.NewID(), 200)
	head := ""
	save := func(row M) {
		head = b.call("POST", path, M{"expectedVersion": head, "row": row}, f.NewID(), 200)["version"].(string)
	}
	row := func(role, kind string) M {
		return M{"id": f.NewID(), "role": role, "kind": kind, "from": "2027-04-01", "basis": "合成组织决定"}
	}
	readRow := func(id any) M {
		t.Helper()
		for _, v := range b.call("GET", path, nil, "", 200)["rows"].([]any) {
			if r := v.(M); r["id"] == id {
				return r
			}
		}
		t.Fatal("缺少用途行", id)
		return nil
	}
	declaration := row("employer", "declaration")
	declaration["requireBU"] = true
	declaration["requireLocation"] = true
	save(declaration)
	buBinding := row("employer", "bu")
	buBinding["target"] = bu
	save(buBinding)
	siteBinding := row("employer", "location")
	siteBinding["target"] = loc
	save(siteBinding)
	other := row("payment", "declaration")
	save(other)
	person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "四月直接入职", "primaryDocument": M{"kind": "passport", "number": "SYNTH-408-HIRE"}}, "", 200)
	in := M{"person": person["id"], "employer": entityID, "bu": bu, "location": loc, "department": dep, "job": job["id"], "arrival": "2027-04-01", "lastDay": "2027-04-18", "notice": "四月一日任用通知"}
	requireZero := func() {
		t.Helper()
		for _, table := range []string{"employment", "employment_record", "assignment", "assignment_segment", "employment_outbox"} {
			if h.f.scalar("SELECT count(*) FROM staffing."+table) != 0 {
				t.Fatal("拒绝后有半笔事实", table)
			}
		}
	}
	for _, target := range []M{declaration, siteBinding, buBinding} {
		current := readRow(target["id"])
		full := maps.Clone(in)
		full["expected"] = b.call("POST", "/api/v1/hires/preview", full, "", 200)["adoption"]
		current["until"] = "2027-04-16"
		save(current)
		b.call("POST", "/api/v1/hires", full, f.NewID(), 409)
		b.call("POST", "/api/v1/hires", in, f.NewID(), 409)
		onEnd := maps.Clone(in)
		onEnd["arrival"] = "2027-04-16"
		b.call("POST", "/api/v1/hires", onEnd, f.NewID(), 409)
		requireZero()
		before := maps.Clone(in)
		before["lastDay"] = "2027-04-15"
		if v := b.call("POST", "/api/v1/hires/preview", before, "", 200); v["adoption"] == nil {
			t.Fatal("完整任期", v)
		}
		independent := rows400(t, b, path+"/check", M{"role": "payment", "from": "2027-04-16", "until": "2027-04-20"})
		if len(independent) != 1 {
			t.Fatal("其他用途", independent)
		}
		current = readRow(target["id"])
		delete(current, "until")
		save(current)
	}
	site := readRow(siteBinding["id"])
	site["until"] = "2027-04-16"
	save(site)
	in["lastDay"] = "2027-04-15"
	key := f.NewID()
	hire := b.call("POST", "/api/v1/hires", in, key, 200)
	adoptionVersion := head
	issued := func() M {
		return b.call("GET", "/api/v1/employment-actions/"+hire["action"].(string), nil, "", 200)["sources"].(M)["legal"].([]any)[0].(M)
	}
	original := issued()
	if original["entityName"] != legalRecord206(entity)["name"] || original["entityVersion"] != entity["headSourceVersion"] || original["purposeVersion"] != head || original["declaration"] != readRow(declaration["id"])["revision"] {
		t.Fatal("原采用", original)
	}
	bindings := original["bindings"].([]any)
	if len(bindings) != 2 || bindings[0] != readRow(buBinding["id"])["revision"] || bindings[1] != readRow(siteBinding["id"])["revision"] {
		t.Fatal("必要绑定", original)
	}
	for _, target := range []M{declaration, siteBinding, buBinding} {
		current := readRow(target["id"])
		current["until"] = "2027-04-15"
		b.call("POST", path, M{"expectedVersion": head, "row": current}, f.NewID(), 409)
		b.call("POST", path+"/delete", M{"expectedVersion": head, "recordId": current["id"], "revision": current["revision"]}, f.NewID(), 409)
	}
	if b.call("GET", path, nil, "", 200)["version"] != adoptionVersion {
		t.Fatal("失败后发布了来源")
	}
	h.correct(entity, M{"name": "更名后的单位", "registrationDate": "1998-05-06"}, nil, 200)
	if r := legalRecord206(h.refresh(entity)); r["name"] != "更名后的单位" || r["registrationDate"] != "1998-05-06" {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(original, issued()) {
		t.Fatal("更名改写原入职采用")
	}
	if v := b.call("GET", legal206Path+"/"+entityID+"?sourceVersion="+entity["headSourceVersion"].(string), nil, "", 200); legalRecord206(v)["name"] != original["entityName"] {
		t.Fatal("改名前原件")
	}
	ended := readRow(declaration["id"])
	ended["until"] = "2027-04-16"
	save(ended)
	// Drop an unrelated erroneous purpose row while retaining all hiring facts.
	target := readRow(other["id"])
	prior := head
	del := M{"expectedVersion": prior, "recordId": target["id"], "revision": target["revision"]}
	deletionKey := f.NewID()
	removed := b.call("POST", path+"/delete", del, deletionKey, 200)
	audit := removed["deleted"].(M)
	if audit["previousVersion"] != prior || audit["recordId"] != target["id"] || audit["revision"] != target["revision"] || audit["operator"] != b.subject || audit["from"] != "2027-04-01" || audit["recordedAt"] == "" {
		t.Fatal("删除审计", removed)
	}
	head = removed["version"].(string)
	save(row("cost", "declaration"))
	replay := b.call("POST", legal206Path+"/purpose-submissions/"+deletionKey+"/resolve", nil, "", 200)
	if !reflect.DeepEqual(replay, removed) || b.call("POST", path+"/delete", del, deletionKey, 200)["version"] != removed["version"] || !reflect.DeepEqual(original, issued()) {
		t.Fatal("删除回执或历史采用丢失", replay)
	}
	h.policy("DELETE FROM access.fixture_employment_grant WHERE principal_id=$1 AND action IN ('read','history')", b.subject)
	b.call("GET", "/api/v1/employment-actions/"+hire["action"].(string), nil, "", 403)
	protected := readRow(siteBinding["id"])
	refused := b.call("POST", path+"/delete", M{"expectedVersion": head, "recordId": protected["id"], "revision": protected["revision"]}, f.NewID(), 409)
	for _, sensitive := range []string{person["id"].(string), hire["employment"].(string), hire["assignment"].(string), "四月直接入职"} {
		if strings.Contains(refused["message"].(string), sensitive) {
			t.Fatal("引用保护披露了不可见的入职资料", refused)
		}
	}
	if b.call("GET", path, nil, "", 200)["version"] != head {
		t.Fatal("拒绝后用途版本发生变化")
	}
}
