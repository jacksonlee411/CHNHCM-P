//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// These two test inputs isolate the M04 transaction. The assignment, contract,
// session, locks, SQL constraints and receipts all use the real database.
// M02/X03 production integration is verified separately with issued grants.
type serviceDirectory319 []org.HRManagementChoice

func newServiceArea319(code, name string) org.HRManagementChoice {
	r := org.HRManagementOriginal{ID: f.NewID(), SourceVersion: f.NewID(), RecordID: f.NewID(), Revision: f.NewID()}
	return org.HRManagementChoice{Target: org.HRManagementTarget{AreaID: r.ID}, Area: r, Code: code, Name: name}
}
func (d serviceDirectory319) LockHRManagementAreas(ctx context.Context, areas []string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	for _, area := range areas {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 319))`, area); err != nil {
			return err
		}
	}
	return nil
}
func (d serviceDirectory319) HRManagementChoices(ctx context.Context, q org.HRManagementChoiceQuery) ([]org.HRManagementChoice, bool, error) {
	rows := []org.HRManagementChoice{}
	for _, r := range d {
		if q.AreaID == "" && r.Subarea != nil || q.AreaID != "" && (r.Subarea == nil || r.Area.ID != q.AreaID) {
			continue
		}
		id := r.Area.ID
		if r.Subarea != nil {
			id = r.Subarea.ID
		}
		if q.Page == 1 && (len(q.IDs) == 0 || q.IDs[0] == id) && strings.Contains(r.Name, q.Search) {
			rows = append(rows, r)
		}
	}
	return rows, false, nil
}
func (d serviceDirectory319) HRManagementCoverage(ctx context.Context, t org.HRManagementTarget, p f.Period) ([]org.HRManagementSegment, error) {
	for _, r := range d {
		if r.Target == t {
			return []org.HRManagementSegment{{Period: p, Area: r.Area, Subarea: r.Subarea}}, nil
		}
	}
	return nil, f.Fail(409, "DIRECTORY", "所选目录不可用")
}

type serviceGuard319 struct {
	access.Guard
	permits func(access.Intent) bool
}

func (g serviceGuard319) Decide(ctx context.Context, i access.Intent) (access.Decision, error) {
	if i.HRService == nil && i.HRServiceObject == nil {
		return g.Guard.Decide(ctx, i)
	}
	return access.Decision{Allowed: g.permits(i), ReadFields: []string{access.HRServiceAssignmentField, access.HRServiceResponsibilityField}}, nil
}

func TestHRServiceTransferAtomicityAndOriginalReads(t *testing.T) {
	type M = map[string]any
	x := setupAssignment(t)
	b, db := x.h.b, x.h.f
	st := db.runtime.Hires.(*staffdb.Store)
	today := "2027-05-15"
	st.Clock = func() time.Time {
		day, err := time.ParseInLocation(time.DateOnly, today, f.Shanghai)
		if err != nil {
			panic(err)
		}
		return day
	}
	hq, east := newServiceArea319("HQ", "总部"), newServiceArea319("EAST", "华东")
	child := newServiceArea319("SHA", "上海")
	sub := child.Area
	child.Subarea = &sub
	child.ParentName = east.Name
	child.Area = east.Area
	child.Target = org.HRManagementTarget{AreaID: east.Area.ID, SubareaID: sub.ID}
	st.HRServiceDirectory = serviceDirectory319{hq, east, child}
	var onlyArea, onlyTerm, denied string
	guard := st.Guard
	st.Guard = func(ctx context.Context, tx pgx.Tx, creds access.Credentials) (access.Guard, error) {
		base, err := guard(ctx, tx, creds)
		if err != nil {
			return nil, err
		}
		return serviceGuard319{base, func(i access.Intent) bool {
			if i.Action == denied {
				return false
			}
			if onlyTerm != "" && (i.HRService == nil || i.HRService.Fact.ObjectKind != "assignment" || i.HRService.Fact.ObjectID != onlyTerm) {
				return false
			}
			return i.HRService == nil || onlyArea == "" || i.HRService.Fact.AreaID == onlyArea
		}}, nil
	}
	relation, primary := x.hire["employment"].(string), x.hire["assignment"].(string)
	policy := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": policy["version"], "row": M{"id": f.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": "2027-04-01"}}, f.NewID(), 200)
	source := b.call("GET", "/api/v1/assignments/"+primary+"?businessAt="+today, nil, "", 200)["sourceVersion"]
	added := b.call("POST", "/api/v1/assignments/"+primary+"/additional-assignments", M{"expectedSourceVersion": source, "from": "2027-04-02", "parallel": false, "department": x.dep, "job": x.job, "notice": "同关系服务例外兼岗"}, f.NewID(), 200)
	term := added["assignment"].(string)
	if added["recordNumber"] != float64(1) {
		t.Fatal("需选择具体兼岗", added["recordNumber"])
	}
	endpoint := "/api/v1/employments/" + relation + "/hr-service"
	read := func(assignment, day string) M {
		t.Helper()
		return b.call("GET", endpoint+"?assignmentId="+assignment+"&businessAt="+day, nil, "", 200)
	}
	command := func(v M, assignment, op, from, last string, target org.HRManagementChoice) M {
		cmd := M{"objectVersion": v["objectVersion"], "employmentVersion": v["employmentVersion"], "termVersion": v["termVersion"], "operation": op, "from": from, "areaId": target.Area.ID, "areaRevision": target.Area.Revision, "areaSource": target.Area.SourceVersion}
		if assignment != "" {
			cmd["assignmentId"], cmd["lastDay"] = assignment, last
		}
		if target.Subarea != nil {
			cmd["subareaId"], cmd["subareaRevision"], cmd["subareaSource"] = target.Subarea.ID, target.Subarea.Revision, target.Subarea.SourceVersion
		}
		return cmd
	}
	// Create another actual employment in the same department. Nothing about
	// that person changes when the first relationship moves.
	other := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "同部门对照人", "primaryDocument": M{"kind": "passport", "number": "TEST-HR319"}}, "", 200)["id"]
	otherHire := b.call("POST", "/api/v1/hires", M{"person": other, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": "2027-04-02", "notice": "合成对照任职"}, f.NewID(), 200)
	initial := read("", today)
	first := command(initial, "", "assign", "2027-05-01", "", hq)
	applied := func() int { return db.scalar("SELECT count(*) FROM staffing.hr_service_revision") }
	denied = "hrservice.assign"
	b.call("POST", endpoint, first, f.NewID(), 403)
	denied = ""
	cancelled := f.NewID()
	b.call("POST", "/api/v1/hr-service/submissions/"+cancelled+"/resolve", nil, "", 200)
	if got := b.call("POST", endpoint, first, cancelled, 200); got["outcome"] != "not_applied" || applied() != 0 {
		t.Fatal("取消或拒绝留下成功回执", got)
	}
	initialKey := f.NewID()
	receipt := b.call("POST", endpoint, first, initialKey, 200)
	if b.call("POST", endpoint, first, initialKey, 200)["revision"] != receipt["revision"] || applied() != 1 {
		t.Fatal("重复指派写入多次")
	}
	// A scheduled first assignment must leave ordinary contract permissions in
	// effect until the center actually takes this relationship.
	today = "2027-04-20"
	if v := b.call("GET", "/api/v1/employments/"+relation+"/contracts", nil, "", 200); v["canManage"] != true {
		t.Fatal("未来首次指派提前改变了今日旧合同权")
	}
	today = "2027-05-15"
	termView := read(term, today)
	exception := command(termView, term, "transfer", "2027-06-01", "2027-07-31", child)
	secondSession := db.login("admin", db.password)
	concurrent := func(payload M) (int, int) {
		t.Helper()
		replies := make(chan int, 2)
		for _, session := range []*browser{b, secondSession} {
			go func() { code, _, _ := session.response("POST", endpoint, payload, f.NewID()); replies <- code }()
		}
		a, z := <-replies, <-replies
		if !(a == 200 && z == 409 || a == 409 && z == 200) {
			t.Fatalf("两会话同版移交实际返回 %d/%d", a, z)
		}
		return a, z
	}
	sideA, sideB := concurrent(exception)
	if applied() != 2 {
		t.Fatal("同版兼岗例外重复入账")
	}
	relView := read("", today)
	transfer := command(relView, "", "transfer", "2027-07-01", "", east)
	denied = "hrservice.transfer.in"
	b.call("POST", endpoint, transfer, f.NewID(), 403)
	denied = ""
	if applied() != 2 {
		t.Fatal("无转入权留下成功回执")
	}
	a, z := concurrent(transfer)
	if applied() != 3 {
		t.Fatal("同版关系移交重复入账")
	}
	t.Logf("关系 %s 两会话移交 %d/%d，具体兼岗 %s 两会话移交 %d/%d，对照关系 %s", relation, a, z, term, sideA, sideB, otherHire["employment"])
	dayFact := func(assignment, day string) M { return read(assignment, day)["fact"].(M) }
	for _, v := range []struct{ day, kind, target string }{{"2027-05-31", "employment", hq.Area.ID}, {"2027-07-01", "assignment", east.Area.ID}, {"2027-08-01", "employment", east.Area.ID}} {
		fact := dayFact(term, v.day)
		if fact["sourceKind"] != v.kind || fact["areaId"] != v.target || !f.ValidID(fact["areaRevision"].(string)) {
			t.Fatalf("%s: %+v", v.day, fact)
		}
	}
	otherURL := "/api/v1/employments/" + otherHire["employment"].(string) + "/hr-service"
	if unchanged := b.call("GET", otherURL, nil, "", 200)["fact"].(M); unchanged["sourceKind"] != "unregistered" {
		t.Fatal("同部门其他关系被移交", unchanged)
	}
	// Remove the ordinary term read. A relationship clerk can still reach a
	// recognized person and sign the first contract on the relationship.
	x.h.policy("DELETE FROM access.fixture_employment_grant WHERE principal_id=$1 AND action='read'", b.subject)
	b.call("GET", "/api/v1/assignments/"+term+"?businessAt="+today, nil, "", 403)
	b.call("GET", "/api/v1/assignments/"+primary+"?businessAt="+today, nil, "", 403)
	contracts := "/api/v1/employments/" + relation + "/contracts"
	v := b.call("GET", contracts, nil, "", 200)
	signed := b.call("POST", contracts, M{"operation": "sign", "number": "319-关系首合同", "signed": "2027-05-15", "from": "2027-05-15", "expectedSourceVersion": v["sourceVersion"], "expectedServiceVersion": v["serviceVersion"]}, f.NewID(), 200)
	original := "/api/v1/employment-contracts/" + signed["id"].(string)
	today = "2027-08-01"
	onlyArea = hq.Area.ID
	b.call("GET", contracts+"?businessAt=2027-05-15", nil, "", 403)
	b.call("GET", original, nil, "", 403)
	onlyArea = east.Area.ID
	denied = "hrservice.contract.history"
	b.call("GET", original, nil, "", 403)
	denied = ""
	got := b.call("GET", original, nil, "", 200)
	proc := got["processes"].([]any)[0].(M)
	if got["number"] != "319-关系首合同" || proc["hrService"].(M)["revision"] != receipt["revision"] {
		t.Fatal("新中心看到的不是原合同采用", got)
	}
	// Run the current upgrader twice on the nonempty 00118 state, checking
	// the old ledger row, all originals and the original contract link.
	const receiptSnapshot = `SELECT jsonb_build_array(
		(SELECT jsonb_agg(to_jsonb(l) ORDER BY id) FROM public.goose_db_version l WHERE version_id=118),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY revision) FROM staffing.hr_service_revision r),
		(SELECT jsonb_agg(to_jsonb(c) ORDER BY publication,record_revision,period) FROM staffing.hr_service_catalog_adoption c),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY contract_id,version) FROM staffing.contract_hr_service a),
		(SELECT jsonb_agg(to_jsonb(s) ORDER BY actor,submission_id) FROM staffing.contract_submission s))::text`
	var before string
	must(t, db.admin.QueryRow(db.ctx, receiptSnapshot).Scan(&before))
	if db.scalar("SELECT count(*) FROM staffing.contract_hr_service WHERE contract_id=$1 AND service_revision=$2", signed["id"], receipt["revision"]) != 1 {
		t.Fatal("重入用例没有合成合同原采用")
	}
	for range 2 {
		must(t, bootstrap.Migrate(db.ctx, db.admin, migrations.Files))
		var after string
		must(t, db.admin.QueryRow(db.ctx, receiptSnapshot).Scan(&after))
		if before != after || !reflect.DeepEqual(got, b.call("GET", original, nil, "", 200)) {
			t.Fatal("00118 重入改变原迁移行、归属、目录采用、原合同或办理回执")
		}
	}

	// A clerk may read this actual secondary term without holding any daily
	// relationship rights. The contract number and relationship list both hide it.
	onlyArea, onlyTerm, today = "", term, "2027-07-10"
	if fact := dayFact(term, today); fact["subareaId"] != child.Subarea.ID {
		t.Fatal("兼岗原归属不同", fact)
	}
	b.call("GET", contracts, nil, "", 403)
	b.call("GET", original, nil, "", 403)
	resp, err := b.client.Get(db.server.URL + "/api/v1/persons/" + x.person + "/contract-relationships")
	must(t, err)
	defer resp.Body.Close()
	var relationships []M
	must(t, json.NewDecoder(resp.Body).Decode(&relationships))
	if len(relationships) != 1 || relationships[0]["employmentId"] != relation || relationships[0]["contracts"] != false {
		t.Fatal("只持兼岗权者获得关系合同或看不到兼岗入口", relationships)
	}
	terms, ok := relationships[0]["serviceTerms"].([]any)
	if !ok || len(terms) != 1 || terms[0].(M)["assignmentId"] != term {
		t.Fatal("只持兼岗权者未按任期裁剪", terms)
	}
	onlyTerm, onlyArea = "", ""
	current := read(term, today)
	fact := current["fact"].(M)
	early := M{"operation": "end", "assignmentId": term, "recordId": fact["recordId"], "originalRevision": fact["revision"],
		"objectVersion": current["objectVersion"], "employmentVersion": current["employmentVersion"], "termVersion": current["termVersion"], "firstInherited": "2027-07-20"}
	denied = "hrservice.transfer.in"
	b.call("POST", endpoint, early, f.NewID(), 403)
	if applied() != 3 || dayFact(term, "2027-07-20")["sourceKind"] != "assignment" {
		t.Fatal("提前结束缺接收权限改变了已排例外")
	}
	denied = ""
	b.call("POST", endpoint, early, f.NewID(), 200)
	if dayFact(term, "2027-07-19")["sourceKind"] != "assignment" || dayFact(term, "2027-07-20")["sourceKind"] != "employment" {
		t.Fatal("提前结束没有按实际首个恢复日继承")
	}
	checkUsed := func(target org.HRManagementTarget, day string) bool {
		t.Helper()
		ctx := t.Context()
		tx, e := db.admin.Begin(ctx)
		must(t, e)
		defer tx.Rollback(ctx)
		bound := dbtx.With(ctx, tx)
		must(t, st.HRServiceDirectory.LockHRManagementAreas(bound, []string{target.AreaID}))
		used, e := st.HRManagementUsed(bound, target, []f.Period{{From: day}})
		must(t, e)
		return used
	}
	if !checkUsed(child.Target, "2027-07-19") || checkUsed(child.Target, "2027-07-20") || !checkUsed(east.Target, "2027-07-20") {
		t.Fatal("子项和上层没有分别按已排和历史区间判断")
	}
	control := b.call("GET", otherURL, nil, "", 200)
	controlFirst := b.call("POST", otherURL, command(control, "", "assign", "2027-07-01", "", hq), f.NewID(), 200)
	control = b.call("GET", otherURL, nil, "", 200)
	removal := M{"operation": "delete", "recordId": controlFirst["recordId"], "originalRevision": controlFirst["revision"], "objectVersion": control["objectVersion"], "employmentVersion": control["employmentVersion"], "termVersion": ""}
	b.call("POST", otherURL, removal, f.NewID(), 200)
	cleared := b.call("GET", otherURL, nil, "", 200)
	if cleared["fact"].(M)["sourceKind"] != "unregistered" || len(cleared["direct"].([]any)) != 0 || applied() != 6 {
		t.Fatal("删除唯一误增关系归属未回到未登记或丢了修订")
	}

}
