//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// All source changes and hires go through the same APIs used by the web client.
type offerGradeFixture struct {
	assignmentFixture
	staff  staffing307
	p4, p5 string
}

func setupOfferGrades(t *testing.T) offerGradeFixture {
	t.Helper()
	type M = map[string]any
	x := setupAssignment(t)
	b := x.h.b
	s := staffing307{t, x.h.f, b}
	p4 := s.create("grade", "P4", "")["id"].(string)
	p5 := s.create("grade", "P5", "")["id"].(string)
	s.correct("job", s.detail("job", x.job, ""), M{"gradeIds": []string{p4, p5}}, nil, 200)
	for _, purpose := range []string{"hire", "recruit"} {
		policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
		row := M{"id": f.NewID(), "category": "Employee", "purpose": purpose, "mode": "PositionCounted", "from": "2027-04-01"}
		for _, r := range policies["rows"].([]any) {
			if r.(M)["purpose"] == purpose {
				row["id"], row["revision"] = r.(M)["id"], r.(M)["revision"]
			}
		}
		b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": policies["version"], "row": row}, f.NewID(), 200)
	}
	return offerGradeFixture{x, s, p4, p5}
}

func (x offerGradeFixture) position(code string) string {
	type M = map[string]any
	b := x.h.b
	id := b.call("POST", "/api/v1/positions", M{"code": code, "name": code, "effectiveDate": "2027-04-01", "operationType": "CREATE", "operationReason": "NEW_POSITION", "departmentId": x.dep, "jobId": x.job, "locationId": x.locations[0]}, f.NewID(), 201)["objectId"].(string)
	b.call("POST", "/api/v1/staffing-quotas", M{"positionId": id, "effectiveDate": "2027-04-01", "quota": 6, "reason": "录用职级实库验收"}, f.NewID(), 200)
	return id
}

type gradeOffer struct {
	path, version, person string
}

func (x offerGradeFixture) accepted(position string) gradeOffer {
	type M = map[string]any
	b := x.h.b
	person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "合成录用职级人员", "primaryDocument": M{"kind": "passport", "number": f.NewID()}}, "", 200)["id"].(string)
	issue := b.call("POST", "/api/v1/recruiting/offers", M{"operation": "issue", "businessDate": "2027-04-01", "basis": "按期安排并按月报价", "terms": M{"number": f.NewID(), "person": person, "employer": x.entity, "position": position, "arrival": "2027-05-01", "lastDay": "2027-06-30", "reserveFrom": "2027-04-01", "quote": M{"amount": "4800.00", "currency": "CNY", "frequency": "MONTH"}}}, f.NewID(), 200)
	path := "/api/v1/recruiting/offers/" + issue["id"].(string)
	accept := b.call("POST", path+"/changes", M{"operation": "accept", "businessDate": "2027-04-02", "basis": "本人接受", "expected": issue["version"]}, f.NewID(), 200)
	return gradeOffer{path, accept["version"].(string), person}
}

func (v gradeOffer) state(b *browser, grade string, status int) map[string]any {
	return b.call("GET", v.path+"/hire-handoff?sourceVersion="+v.version+"&grade="+grade, nil, "", status)
}

func (v gradeOffer) options(b *browser, search string, status int) map[string]any {
	return b.call("POST", v.path+"/hire-grade-options", map[string]any{"version": v.version, "page": 1, "search": search}, "", status)
}

// Count committed business objects and current resource use. A rejected
// submission may have its own terminal but may never have a successful one.
func (x offerGradeFixture) totals(pos string) [8]int {
	db := x.h.f
	usage := x.h.b.call("GET", "/api/v1/positions/"+pos+"/replenishment?businessAt=2027-05-01", nil, "", 200)
	return [8]int{
		db.scalar("SELECT count(*) FROM staffing.assignment"),
		db.scalar("SELECT count(*) FROM staffing.employment_action_revision"),
		db.scalar("SELECT count(*) FROM staffing.hired_offer"),
		db.scalar("SELECT count(*) FROM recruiting.hire_handoff"),
		db.scalar("SELECT count(*) FROM staffing.hire_terminal WHERE outcome='accepted'"),
		db.scalar("SELECT count(*) FROM staffing.employment_outbox"),
		int(usage["reserved"].(float64)), int(usage["occupied"].(float64)),
	}
}

func TestOfferHireGradeUsesEachActualArrangement(t *testing.T) {
	type M = map[string]any
	x := setupOfferGrades(t)
	b, s, db := x.h.b, x.staff, x.h.f
	family := s.create("jobfamily", "F-OFFER-GRADE", "")["id"].(string)
	jobB := create310(&s, "job", "JOB-B", []string{x.p4, x.p5}, family)["id"].(string)
	jobC := create310(&s, "job", "JOB-C", []string{x.p4}, family)["id"].(string)
	deptB := b.call("POST", "/api/v1/departments", departmentCreateBody("GRADE-B", x.bu), f.NewID(), 201)["departmentId"].(string)
	position, other := x.position("GRADE-PIN"), x.position("GRADE-EXCL")
	s.add("position", s.detail("position", position, ""), "ADD", "2027-06-01", M{"jobId": jobB, "departmentId": deptB, "gradeId": x.p5}, 200)
	s.add("position", s.detail("position", other, ""), "ADD", "2027-06-01", M{"jobId": jobC, "departmentId": deptB}, 200)
	s.add("job", s.detail("job", x.job, ""), "ADD", "2027-06-01", M{"gradeIds": []string{x.p4}}, 200)
	s.add("grade", s.detail("grade", x.p5, ""), "ADD", "2027-06-15", M{"name": "资料 P5 新称"}, 200)

	v, excluded := x.accepted(position), x.accepted(other)
	before := x.totals(position)
	otherBefore := x.totals(other)
	if got := v.options(b, "", 200)["items"].([]any); len(got) != 1 || got[0].(M)["id"] != x.p5 {
		t.Fatal("第二段岗位要求 P5", got)
	}
	if got := excluded.options(b, "", 200)["items"].([]any); len(got) != 1 || got[0].(M)["id"] != x.p4 {
		t.Fatal("乙的实际任期排除 P5", got)
	}
	if bad := excluded.state(b, x.p5, 200); bad["canHire"] != false || bad["binding"] != nil {
		t.Fatal("第二段不适用仍可采用 P5", bad)
	}
	if blank := v.state(b, "", 200); blank["canChooseGrade"] != true || blank["canHire"] != false || blank["gradeIssue"] == nil {
		t.Fatal("岗位必选时没有可操作的候选", blank)
	}
	bind := v.state(b, x.p5, 200)["binding"].(M)
	rows := bind["gradePeriods"].([]any)
	if len(rows) != 3 {
		t.Fatal("应按职务及职级各自的日期分段", rows)
	}
	may, june, renamed := rows[0].(M)["grade"].(M), rows[1].(M)["grade"].(M), rows[2].(M)["grade"].(M)
	if may["job"] != x.job || june["job"] != jobB || june["jobRevision"] == may["jobRevision"] || renamed["job"] != jobB || renamed["revision"] == june["revision"] {
		t.Fatal("原职务或职级修订错置", rows)
	}
	x.h.policy("UPDATE access.employment_grant SET department_id=$2 WHERE principal_id=$1 AND action='hire'", b.subject, x.dep)
	v.options(b, "", 403)
	v.state(b, x.p5, 403)
	b.call("POST", v.path+"/hire", bind, f.NewID(), 403)
	x.h.policy("UPDATE access.employment_grant SET department_id=NULL WHERE principal_id=$1 AND action='hire'", b.subject)
	staleTail := v.state(b, x.p5, 200)["binding"].(M)
	staleTail["gradePeriods"].([]any)[2].(M)["grade"].(M)["revision"] = june["revision"]
	b.call("POST", v.path+"/hire", staleTail, f.NewID(), 409)
	invalid := excluded.state(b, x.p4, 200)["binding"].(M)
	invalid["grade"], invalid["gradePeriods"], invalid["expected"].(M)["grade"] = x.p5, rows, may
	b.call("POST", excluded.path+"/hire", invalid, f.NewID(), 409)

	// A newly published June job revision changes only the second placement.
	s.correct("job", s.detail("job", jobB, ""), M{"name": "乙岗位的新职务名"}, nil, 200)
	b.call("POST", v.path+"/hire", bind, f.NewID(), 409)
	if x.totals(position) != before || x.totals(other) != otherBefore || db.scalar("SELECT count(*) FROM staffing.assignment WHERE person_id=$1", v.person) != 0 {
		t.Fatal("拒绝的办理改变了原件、份额或成功回执")
	}
	bind = v.state(b, x.p5, 200)["binding"].(M)
	rows = bind["gradePeriods"].([]any)
	key := f.NewID()
	r := b.call("POST", v.path+"/hire", bind, key, 200)
	original := b.call("GET", "/api/v1/employment-actions/"+r["action"].(string), nil, "", 200)
	if !reflect.DeepEqual(original["sources"].(M)["grade"], rows[0].(M)["grade"]) {
		t.Fatal("入职原件未采用到岗日的职级", original["sources"])
	}
	for i, day := range []string{"2027-05-01", "2027-06-01", "2027-06-15"} {
		view := b.call("GET", "/api/v1/assignments/"+r["assignment"].(string)+"?businessAt="+day, nil, "", 200)
		if !reflect.DeepEqual(view["state"].(M)["grade"], rows[i].(M)["grade"]) {
			t.Fatal(day, view["state"], rows[i])
		}
	}
	if again := b.call("POST", v.path+"/hire", bind, key, 200); !reflect.DeepEqual(again, r) {
		t.Fatal("原号重送应查回本笔", again, r)
	}
	change := maps.Clone(bind)
	change["grade"] = x.p4
	b.call("POST", v.path+"/hire", change, key, 409)
	b.call("POST", "/api/v1/employment-actions/"+r["action"].(string)+"/cancel", M{"revision": r["revision"], "reason": "到岗前撤回"}, f.NewID(), 200)
	ref, quote, err := newOfferPayReader(t, x.assignmentFixture).read(t, v.person, r["assignment"].(string), nil)
	must(t, err)
	if ref == nil || ref.HireRevision != r["revision"] || quote.AcceptedRevision != v.version || quote.Quote == nil || quote.Quote.Amount != "4800.00" {
		t.Fatal("撤销后无法读取原接受报价", ref, quote)
	}
	t.Logf("按段采用 person=%s acceptance=%s action=%s revision=%s assignment=%s grade=%s periods=%v", v.person, v.version, r["action"], r["revision"], r["assignment"], x.p5, rows)
	x.checkGradePagination(t, family)
}

func (x offerGradeFixture) checkGradePagination(t *testing.T, family string) {
	t.Helper()
	type M = map[string]any
	s, b := x.staff, x.h.b
	var all, allowed []string
	for i := range 25 {
		code := fmt.Sprintf("PG%02d", i)
		g := s.create("grade", code, "")["id"].(string)
		all = append(all, g)
		if i%6 != 0 && i != 23 {
			allowed = append(allowed, g)
		}
	}
	first := create310(&s, "job", "PAGE-MAY", all, family)["id"].(string)
	// The identically named pair spans the end of page one and the start of page two.
	tied := []string{x.p4, x.p5}
	slices.Sort(tied)
	for _, id := range tied {
		s.correct("grade", s.detail("grade", id, ""), M{"name": "资料 PG末"}, nil, 200)
	}
	allowed = append(allowed, tied...)
	s.correct("job", s.detail("job", first, ""), M{"gradeIds": append(all, tied...)}, nil, 200)
	last := create310(&s, "job", "PAGE-JUNE", allowed, family)["id"].(string)
	pos := x.position("GRADE-PAGE")
	s.correct("position", s.detail("position", pos, ""), M{"jobId": first}, nil, 200)
	s.add("position", s.detail("position", pos, ""), "ADD", "2027-06-01", M{"jobId": last}, 200)
	v := x.accepted(pos)
	wantCodes := map[string]string{x.p4: "P4", x.p5: "P5"}
	for page := 1; page <= 2; page++ {
		result := b.call("POST", v.path+"/hire-grade-options", M{"version": v.version, "page": page, "search": "PG"}, "", 200)
		var ids []string
		for _, val := range result["items"].([]any) {
			row := val.(M)
			id := row["id"].(string)
			ids = append(ids, id)
			if code, tied := wantCodes[id]; tied && (row["duplicateName"] != true || row["code"] != code) {
				t.Fatalf("跨页同名职级应由获权编码区分：%v", row)
			}
		}
		start := (page - 1) * 20
		if !slices.Equal(ids, allowed[start:min(start+20, len(allowed))]) || result["hasMore"] != (page == 1) {
			t.Fatalf("按可见名称、稳定 ID 及跨段资格分页，第 %d 页 %v", page, result)
		}
	}
	authorized := v.state(b, x.p5, 200)
	if row := authorized["selectedGrade"].(M); row["duplicateName"] != true || row["code"] != "P5" {
		t.Fatal("按号预览应认出符合本录用任期的另一笔同名职级", row)
	}
	before := x.totals(pos)
	for _, action := range []string{"grade.read", "grade.history.read"} {
		x.h.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'code') WHERE action=$1 AND principal_id=$2", action, b.subject)
		options := b.call("POST", v.path+"/hire-grade-options", M{"version": v.version, "page": 1, "search": "资料 PG末"}, "", 200)["items"].([]any)
		if len(options) != 2 {
			t.Fatal("撤去编码权后，仍可看到两笔获权名称", options)
		}
		for _, value := range options {
			row := value.(M)
			if _, disclosed := row["code"]; disclosed || row["duplicateName"] != true {
				t.Fatal("同名选项披露受限编码或未标出重名", row)
			}
		}
		state := v.state(b, x.p5, 200)
		preview := state["selectedGrade"].(M)
		if _, disclosed := preview["code"]; disclosed || preview["duplicateName"] != true || preview["id"] != x.p5 || preview["name"] != "资料 PG末" {
			t.Fatal("预览未按同一字段权返回同名职级", preview)
		}
		if state["canHire"] != false || state["binding"] != nil || state["gradeIssue"] == nil {
			t.Fatal("无法辨认同名职级时仍提供了保存参数", state)
		}
		denied := b.call("POST", v.path+"/hire", authorized["binding"], f.NewID(), 409)
		if denied["code"] != "ASSIGNMENT_GRADE" || x.totals(pos) != before {
			t.Fatal("旧预览保存应拒绝，任职、办理、两域交接、回执和占用应保持原数", denied)
		}
		x.h.f.exec("UPDATE access.subject_grant SET read_fields=array_append(read_fields,'code') WHERE action=$1 AND principal_id=$2", action, b.subject)
	}
	// P4 keeps its name but no longer qualifies for the June job.
	juneGrades := slices.DeleteFunc(allowed, func(id string) bool { return id == x.p4 })
	s.correct("job", s.detail("job", last, ""), M{"gradeIds": juneGrades}, nil, 200)
	unique := v.state(b, x.p5, 200)
	if unique["canHire"] != true || unique["selectedGrade"].(M)["duplicateName"] == true {
		t.Fatal("另一任期不合格的同名记录不应影响选中职级", unique)
	}
}

func TestOfferHireGradeCompetingPrincipals(t *testing.T) {
	type M = map[string]any
	x := setupOfferGrades(t)
	b, db := x.h.b, x.h.f
	init := x.init
	init.Login, init.Password, init.FirstHireRule = "second", f.NewID(), nil
	init.DevelopmentFixture = true
	must(t, bootstrap.Initialize(db.ctx, db.admin, init))
	second := db.login(init.Login, init.Password)
	pos := x.position("GRADE-RACE")
	for _, pair := range [][2]string{{x.p4, x.p4}, {x.p4, x.p5}, {"", x.p5}} {
		v := x.accepted(pos)
		before := x.totals(pos)
		actors := [2]*browser{b, second}
		requests := [2]M{}
		keys := [2]string{f.NewID(), f.NewID()}
		for i, grade := range pair {
			requests[i] = v.state(actors[i], grade, 200)["binding"].(M)
		}
		type reply struct {
			actor int
			jointReply
		}
		replies := make(chan reply, 2)
		start := make(chan struct{})
		for i, actor := range actors {
			go func() {
				<-start
				status, body, err := actor.response("POST", v.path+"/hire", requests[i], keys[i])
				replies <- reply{i, jointReply{status, body, err}}
			}()
		}
		close(start)
		var saved M
		winner, accepted := 0, 0
		for range 2 {
			out := <-replies
			must(t, out.err)
			if out.status == 409 && pair[0] != pair[1] {
				continue
			}
			if out.status != 200 {
				t.Fatal(pair, out)
			}
			got := actors[out.actor].call("POST", "/api/v1/employment-actions/submissions/"+keys[out.actor]+"/resolve", nil, "", 200)
			if got["action"] != out.body["action"] || got["revision"] != out.body["revision"] || (saved != nil && saved["action"] != got["action"]) {
				t.Fatal("各经办人应按现权查回同一原件", got, out.body, saved)
			}
			saved, winner = out.body, out.actor
			accepted++
		}
		want := 1
		if pair[0] == pair[1] {
			want = 2
		}
		after := x.totals(pos)
		for i := range after {
			after[i] -= before[i]
		}
		if accepted != want || after != [8]int{1, 1, 1, 1, want, 1, -1, 1} || db.scalar("SELECT count(*) FROM staffing.employment WHERE person_id=$1", v.person) != 1 {
			t.Fatalf("竞争结果不符，选择 %v，成功 %d，原件 %v，业务增量 %v", pair, accepted, saved, after)
		}
		base := "/api/v1/assignments/" + saved["assignment"].(string)
		view := b.call("GET", base+"?businessAt=2027-05-01", nil, "", 200)
		if len(view["actions"].([]any)) != 1 {
			t.Fatal("职级另增了一笔办理", view["actions"])
		}
		if pair[0] == pair[1] {
			g := view["state"].(M)["grade"].(M)
			if g["id"] != x.p4 {
				t.Fatal(g)
			}
			s := x.staff
			s.correct("grade", s.detail("grade", x.p4, ""), M{"name": "职级调整后的称谓"}, nil, 200)
			if again := b.call("POST", v.path+"/hire", requests[0], f.NewID(), 200); again["action"] != saved["action"] {
				t.Fatal("更名影响原入职查回")
			}
			db.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'name') WHERE principal_id=$1 AND action='grade.history.read'", second.subject)
			second.call("POST", v.path+"/hire", requests[1], f.NewID(), 403)
			db.exec("UPDATE access.subject_grant SET read_fields=array_append(read_fields,'name') WHERE principal_id=$1 AND action='grade.history.read'", second.subject)
		}
		if pair[0] != pair[1] {
			actors[1-winner].call("POST", v.path+"/hire", requests[1-winner], f.NewID(), 409)
		}
	}
	// A genuinely later GradeRecord can populate an initially empty grade,
	// while the immutable original still identifies the blank selection.
	v := x.accepted(pos)
	blank := v.state(b, "", 200)["binding"].(M)
	graded := v.state(second, x.p5, 200)["binding"].(M)
	r := b.call("POST", v.path+"/hire", blank, f.NewID(), 200)
	base := "/api/v1/assignments/" + r["assignment"].(string)
	view := b.call("GET", base+"?businessAt=2027-05-01", nil, "", 200)
	b.call("POST", base+"/grade-records", M{"businessDate": "2027-05-01", "expectedSourceVersion": view["sourceVersion"], "grade": x.p5, "notice": "后续独立职级通知"}, f.NewID(), 200)
	cancel := b.call("POST", "/api/v1/employment-actions/"+r["action"].(string)+"/cancel", M{"revision": r["revision"], "reason": "存在真实后办职级"}, f.NewID(), 409)
	if cancel["code"] != "HIRE_DEPENDENCIES" {
		t.Fatal(cancel)
	}
	if again := second.call("POST", v.path+"/hire", blank, f.NewID(), 200); again["action"] != r["action"] {
		t.Fatal("按后办职级误认原入职")
	}
	second.call("POST", v.path+"/hire", graded, f.NewID(), 409)
}
