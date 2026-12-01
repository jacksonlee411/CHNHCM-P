//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	pg "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type fullDutyFixture struct {
	assignmentFixture
	position       string
	offer          map[string]any
	concurrentBase string
	concurrentView map[string]any
}

func setupFullDuty(t *testing.T) fullDutyFixture {
	t.Helper()
	type M = map[string]any
	x := setupDatedAssignment(t, "2027-03-01", "第四名员工")
	b, db := x.h.b, x.h.f
	const entry = "2027-03-01"
	concurrent := (lifecycleSample{x}).hirePerson("出勤与退出并发样本", "")
	concurrentBase := "/api/v1/assignments/" + concurrent["assignment"].(string)
	concurrentView := b.call("GET", concurrentBase+"?businessAt=2027-04-03", nil, "", 200)

	db.runtime.Staffing.(app.Service).Store.(*pg.Store).Clock = func() time.Time { return time.Date(2027, 4, 4, 12, 0, 0, 0, f.Shanghai) }
	for _, purpose := range []string{"hire", "transfer", "recruit"} {
		rules := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
		row := M{"id": f.NewID(), "purpose": purpose, "category": "Employee", "mode": "PositionCounted", "from": entry}
		for _, v := range rules["rows"].([]any) {
			if v.(M)["purpose"] == purpose {
				row["id"], row["revision"] = v.(M)["id"], v.(M)["revision"]
			}
		}
		b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": rules["version"], "row": row}, f.NewID(), 200)
	}
	pos := b.call("POST", "/api/v1/positions", M{"code": "STORE53", "name": "门店值班岗", "effectiveDate": entry, "operationType": "CREATE", "operationReason": "NEW_POSITION", "departmentId": x.dep, "jobId": x.job, "locationId": x.locations[0]}, f.NewID(), 201)["objectId"].(string)
	b.call("POST", "/api/v1/staffing-quotas", M{"positionId": pos, "effectiveDate": entry, "quota": 3, "reason": "门店值班三人"}, f.NewID(), 200)
	person := func(name string) any {
		return b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": name, "primaryDocument": M{"kind": "passport", "number": f.NewID()}}, "", 200)["id"]
	}
	for i, name := range []string{"甲", "乙", "丙"} {
		cmd := M{"person": person(name), "employer": x.entity, "position": pos, "arrival": entry, "notice": "门店在岗安排"}
		if i == 2 {
			cmd["lastDay"] = "2027-04-08"
		}
		b.call("POST", "/api/v1/hires", cmd, f.NewID(), 200)
	}
	offer := b.call("POST", "/api/v1/recruiting/offers", M{"operation": "issue", "basis": "下一任录用", "businessDate": entry, "terms": M{"number": "O53", "person": person("后来人"), "employer": x.entity, "arrival": "2027-04-09", "reserveFrom": "2027-04-09", "position": pos}}, f.NewID(), 200)
	return fullDutyFixture{x, pos, offer, concurrentBase, concurrentView}
}

func (x fullDutyFixture) usage(day string) map[string]any {
	return x.h.b.call("GET", "/api/v1/positions/"+x.position+"/replenishment?businessAt="+day, nil, "", 200)
}

func TestActualDutyPreservesFullPositionAndThreeDayExcess(t *testing.T) {
	type M = map[string]any
	const first, last, after = "2027-04-01", "2027-04-03", "2027-04-04"
	x := setupFullDuty(t)
	b, db := x.h.b, x.h.f
	pos, usage, offer := x.position, x.usage, x.offer
	concurrentBase, concurrentView := x.concurrentBase, x.concurrentView
	base := "/api/v1/assignments/" + x.hire["assignment"].(string)
	view := func(day string) M { return b.call("GET", base+"?businessAt="+day, nil, "", 200) }
	source := view(first)["sourceVersion"]
	ordinary := M{"expectedSourceVersion": source, "position": pos, "businessDate": "2027-04-05", "notice": "拟调入"}
	refused := b.call("POST", base+"/transfers", ordinary, f.NewID(), 409)
	if !strings.Contains(refused["message"].(string), "缺 1") || !strings.Contains(refused["message"].(string), "门店值班岗") {
		t.Fatal(refused)
	}
	dispatch := func(number, day string) M {
		sid := f.NewID()
		v := b.call("POST", "/api/v1/appointment-decisions", M{"source": sid, "number": number, "roster": false, "rows": []M{{"person": x.person, "position": M{"id": pos, "name": "门店值班岗"}, "arrival": day}}}, f.NewID(), 200)
		return M{"source": sid, "version": v["version"]}
	}
	planned := dispatch("未来派岗通知", "2027-04-05")
	paper := M{"dispatch": planned, "issuer": "门店考勤", "number": "K53", "from": first, "lastDay": last, "observedThrough": after}
	b.call("POST", base+"/duty-observations", paper, f.NewID(), 409)
	paper["dispatch"] = dispatch("门店已执行派令", first)
	avail := b.call("GET", base+"/duty-sources", nil, "", 200)
	if len(avail["decisions"].([]any)) != 2 {
		t.Fatal(avail)
	}
	pause := usage(first)
	b.call("POST", "/api/v1/positions/"+pos+"/replenishment", M{"date": first, "expected": pause["version"], "paused": true, "reason": "原政策暂停补员"}, f.NewID(), 200)
	x.h.policy("UPDATE access.employment_grant SET person_id=$2 WHERE principal_id=$1 AND action='duty.correct'", b.subject, f.NewID())
	b.call("POST", base+"/actual-duty", M{"expectedSourceVersion": source, "paper": paper}, f.NewID(), 403)
	if db.scalar("SELECT count(*) FROM staffing.duty_observation") != 0 {
		t.Fatal("越权写入出勤证据")
	}
	x.h.policy("UPDATE access.employment_grant SET person_id=NULL WHERE principal_id=$1 AND action='duty.correct'", b.subject)
	pkey := f.NewID()
	proof := b.call("POST", base+"/duty-observations", paper, pkey, 200)
	if again := b.call("POST", base+"/duty-observations", paper, pkey, 200); again["id"] != proof["id"] {
		t.Fatal(again)
	}
	ref := M{"id": proof["id"], "version": proof["version"]}
	cmd := M{"expectedSourceVersion": source, "observation": ref}
	key := f.NewID()
	db.exec("ALTER TABLE staffing.employment_outbox ADD CONSTRAINT fail_duty CHECK(false) NOT VALID")
	b.call("POST", base+"/actual-duty", cmd, key, 503)
	db.exec("ALTER TABLE staffing.employment_outbox DROP CONSTRAINT fail_duty")
	if usage(first)["occupied"] != 3. || db.scalar("SELECT count(*) FROM staffing.duty_application") != 0 {
		t.Fatal("末步失败残留履职")
	}
	saved := b.call("POST", base+"/actual-duty", cmd, key, 200)
	if again := b.call("POST", base+"/actual-duty", cmd, key, 200); again["action"] != saved["action"] {
		t.Fatal(again)
	}
	for _, day := range []string{first, "2027-04-02", last, after} {
		n := 4.
		if day == after {
			n = 3
		}
		u := usage(day)
		if u["occupied"] != n || u["excess"] != n-3 || u["quota"] != 3. || u["paused"] != true {
			t.Fatal(day, u)
		}
	}
	if usage("2027-04-09")["reserved"] != 1. || offer["version"] == "" {
		t.Fatal("后续另一人预留改变")
	}
	if view(after)["state"].(M)["position"] == pos || view(last)["state"].(M)["position"] != pos {
		t.Fatal("未恢复实际任期原岗")
	}
	action := saved["action"].(string)
	original := b.call("GET", "/api/v1/employment-actions/"+action, nil, "", 200)
	if original["action"].(M)["operation"] != "Add" {
		t.Fatal("任期末端补录已履职，初次登记操作应为新增", original)
	}
	fact := original["transfer"].(M)["after"].(M)["duty"].(M)
	if fact["number"] != "K53" || fact["until"] != after || fact["dispatchNumber"] != "门店已执行派令" {
		t.Fatal(original)
	}
	correction := M{"expectedSourceVersion": view(first)["sourceVersion"], "action": M{"action": action, "revision": saved["revision"]}}
	paper["previous"], paper["from"] = ref, "2027-04-02"
	correction["paper"] = paper
	revised := b.call("POST", base+"/actual-duty", correction, f.NewID(), 200)
	if revised["action"] != action || usage(first)["occupied"] != 3. || usage(last)["occupied"] != 4. {
		t.Fatal("更正漏记来源或占编")
	}
	old := b.call("GET", "/api/v1/employment-actions/"+action+"?adoptedRef="+saved["revision"].(string), nil, "", 200)
	if old["transfer"].(M)["after"].(M)["duty"].(M)["from"] != first || old["observationPeriod"].(M)["from"] != first || old["observationPeriod"].(M)["until"] != after {
		t.Fatal(old)
	}

	exit := func(day string, status int) M {
		return b.call("POST", base+"/leave", M{"date": day, "meaning": "first-inactive", "notice": "核对退出日", "expectedSourceVersion": view(last)["sourceVersion"]}, f.NewID(), status)
	}
	beforeExit := view(last)["sourceVersion"]
	if refused := exit(first, 409); refused["code"] != "EXIT_DUTY" {
		t.Fatal("未来的已核实出勤被当作普通后继", refused)
	}
	if refused := exit(last, 409); refused["code"] != "EXIT_DUTY" || view(last)["sourceVersion"] != beforeExit || usage(last)["occupied"] != 4. || usage(after)["occupied"] != 3. {
		t.Fatal("退出截断有限履职或产生部分写入", refused)
	}
	// The latest verified day bounds a continuing observation. Its open
	// assignment period permits a later, independently documented departure.
	fact = b.call("GET", "/api/v1/employment-actions/"+action, nil, "", 200)["transfer"].(M)["after"].(M)["duty"].(M)
	paper["previous"] = M{"id": fact["id"], "version": fact["version"]}
	paper["observedThrough"] = last
	delete(paper, "lastDay")
	continued := b.call("POST", base+"/actual-duty", M{"expectedSourceVersion": beforeExit, "action": M{"action": action, "revision": revised["revision"]}, "paper": paper}, f.NewID(), 200)
	if continued["revision"] == revised["revision"] {
		t.Fatal("开放履职修订未保存")
	}
	if refused := exit(last, 409); refused["code"] != "EXIT_DUTY" {
		t.Fatal(refused)
	}
	exit(after, 200)
	if usage(last)["occupied"] != 4. || usage(after)["occupied"] != 3. || view(after)["state"] != nil {
		t.Fatal("合法退出损失已核实出勤或未终结任期")
	}
	paper["number"] = "退出后追加的出勤"
	paper["observedThrough"] = after
	delete(paper, "previous")
	if denied := b.call("POST", base+"/duty-observations", paper, f.NewID(), 409); denied["code"] != "DUTY_TERM" {
		t.Fatal("退出后开放出勤越过任期", denied)
	}
	otherSource := f.NewID()
	otherDispatch := b.call("POST", "/api/v1/appointment-decisions", M{"source": otherSource, "number": "并发核实", "roster": false, "rows": []M{{"person": concurrentView["person"], "position": M{"id": pos, "name": "门店值班岗"}, "arrival": first}}}, f.NewID(), 200)
	conflictingPaper := M{"from": first, "lastDay": last, "observedThrough": after, "dispatch": M{"source": otherSource, "version": otherDispatch["version"]}, "number": "并发核实", "issuer": "门店核实"}
	// These commands have different submission guards. The common person guard
	// decides whether the verified paper or the incompatible departure can commit.
	type outcome struct {
		code int
		body M
		err  error
	}
	done := make(chan outcome, 2)
	send := func(path string, input M) {
		code, body, err := b.response("POST", concurrentBase+path, input, f.NewID())
		done <- outcome{code, body, err}
	}
	go send("/duty-observations", conflictingPaper)
	go send("/leave", M{"date": last, "meaning": "first-inactive", "notice": "三号开始离职", "expectedSourceVersion": concurrentView["sourceVersion"]})
	counts := map[int]int{}
	for range 2 {
		res := <-done
		must(t, res.err)
		counts[res.code]++
		if res.code == 409 && res.body["code"] != "DUTY_TERM" && res.body["code"] != "EXIT_DUTY" {
			t.Fatal(res)
		}
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal("出勤与退出并发仍产生矛盾事实", counts)
	}
}

func TestActualDutyWithoutAttendance(t *testing.T) {
	type M = map[string]any
	const first, second, last, after = "2027-04-01", "2027-04-02", "2027-04-03", "2027-04-04"
	x := setupFullDuty(t)
	b, db := x.h.b, x.h.f
	base := "/api/v1/assignments/" + x.hire["assignment"].(string)
	view := func(day string) M { return b.call("GET", base+"?businessAt="+day, nil, "", 200) }
	source := view(first)["sourceVersion"]
	decision := f.NewID()
	notice := b.call("POST", "/api/v1/appointment-decisions", M{"source": decision, "number": "门店派岗", "roster": false,
		"rows": []M{{"person": x.person, "position": M{"id": x.position, "name": "门店值班岗"}, "arrival": first}}}, f.NewID(), 200)
	ref := M{"source": decision, "version": notice["version"]}
	ordinary := M{"expectedSourceVersion": source, "position": x.position, "businessDate": "2027-04-05", "notice": "已有派岗通知"}
	if msg := b.call("POST", base+"/transfers", ordinary, f.NewID(), 409)["message"].(string); !strings.Contains(msg, "缺 1") {
		t.Fatal(msg)
	}
	pause := x.usage(first)
	b.call("POST", "/api/v1/positions/"+x.position+"/replenishment", M{"date": first, "expected": pause["version"], "paused": true, "reason": "暂停补员"}, f.NewID(), 200)
	facts := M{"position": x.position, "from": first, "lastDay": last}
	cmd := M{"expectedSourceVersion": source, "actual": facts}
	x.h.policy("UPDATE access.employment_grant SET person_id=$2 WHERE principal_id=$1 AND action='duty.correct'", b.subject, f.NewID())
	facts["dispatch"] = ref
	b.call("POST", base+"/actual-duty", cmd, f.NewID(), 403)
	delete(facts, "dispatch")
	x.h.policy("UPDATE access.employment_grant SET person_id=NULL WHERE principal_id=$1 AND action='duty.correct'", b.subject)
	x.h.policy("UPDATE access.employment_grant SET person_id=$2 WHERE principal_id=$1 AND action IN ('duty.verify','transfer')", b.subject, f.NewID())
	opts := rows400(t, b, base+"/transfer-options", M{"businessDate": first, "page": 1, "kind": "actualPosition", "search": "门店值班岗"})
	if len(opts) != 1 || opts[0]["id"] != x.position {
		t.Fatal("有事实更正权应能选满编且暂停的实际岗", opts)
	}
	for _, future := range []M{{"position": x.position, "from": "2027-04-05"}, {"position": x.position, "from": first, "lastDay": "2027-04-05"}} {
		future["dispatch"] = ref
		b.call("POST", base+"/actual-duty", M{"expectedSourceVersion": source, "actual": future}, f.NewID(), 409)
	}
	if view(first)["sourceVersion"] != source || x.usage(first)["occupied"] != 3. {
		t.Fatal("拒绝的请求改变了原任职")
	}
	key := f.NewID()
	saved := b.call("POST", base+"/actual-duty", cmd, key, 200)
	if again := b.call("POST", base+"/actual-duty", cmd, key, 200); again["action"] != saved["action"] {
		t.Fatal(again)
	}
	for _, day := range []string{first, second, last, after} {
		want := 4.
		if day == after {
			want = 3
		}
		v := x.usage(day)
		if v["quota"] != 3. || v["occupied"] != want || v["excess"] != want-3 || v["paused"] != true {
			t.Fatal(day, v)
		}
	}
	action := saved["action"].(string)
	originalURL := "/api/v1/employment-actions/" + action
	checkOriginal := func(url, from string, linked bool) M {
		t.Helper()
		v := b.call("GET", url, nil, "", 200)
		duty := v["transfer"].(M)["after"].(M)["duty"].(M)
		if duty["from"] != from || duty["until"] != after || duty["position"] != x.position || duty["issuer"] != nil || duty["id"] != nil || (duty["dispatch"] != nil) != linked {
			t.Fatal(duty)
		}
		var attributed bool
		for _, entry := range v["revisions"].([]any) {
			rev := entry.(M)
			if rev["id"] == v["action"].(M)["revision"] {
				_, err := time.Parse(time.RFC3339Nano, rev["recordedAt"].(string))
				attributed = err == nil && rev["actor"] == b.subject && rev["operator"] != ""
			}
		}
		if !attributed {
			t.Fatal("本次办理的经办人与记录时刻不可追溯")
		}
		return duty
	}
	checkOriginal(originalURL, first, false)
	// Reproduce the former refusal verbatim: the old form named the dispatch
	// and supplied actual dates, without an attendance issuer or document number.
	dispatchOnly := M{"expectedSourceVersion": view(first)["sourceVersion"], "action": M{"action": action, "revision": saved["revision"]},
		"paper": M{"dispatch": ref, "from": first, "lastDay": last, "observedThrough": after}}
	linked := b.call("POST", base+"/actual-duty", dispatchOnly, f.NewID(), 200)
	checkOriginal(originalURL, first, true)
	if x.usage(first)["occupied"] != 4. || x.usage(after)["occupied"] != 3. {
		t.Fatal("可选派岗来源改变了实占")
	}
	var found bool
	for _, raw := range view(first)["actions"].([]any) {
		a := raw.(M)
		if a["id"] == action {
			found = a["canCorrectDuty"] == true && a["canCorrectTransfer"] != true
		}
	}
	if !found {
		t.Fatal("原履职更正入口不正确")
	}
	facts["from"], facts["dispatch"] = second, ref
	cmd["expectedSourceVersion"], cmd["action"] = view(first)["sourceVersion"], M{"action": action, "revision": linked["revision"]}
	revised := b.call("POST", base+"/actual-duty", cmd, f.NewID(), 200)
	if revised["action"] != action || x.usage(first)["occupied"] != 3. || x.usage(last)["occupied"] != 4. || x.usage("2027-04-09")["reserved"] != 1. {
		t.Fatal("更正、历史用量或后续预留不符")
	}
	if v := checkOriginal(originalURL, second, true); v["dispatch"].(M)["version"] != notice["version"] {
		t.Fatal(v)
	}
	checkOriginal(originalURL+"?adoptedRef="+saved["revision"].(string), first, false)
	if db.scalar("SELECT count(*) FROM staffing.duty_observation") != 0 || db.scalar("SELECT count(*) FROM staffing.duty_application") != 0 {
		t.Fatal("直接履职产生了虚构的出勤原件或采用")
	}
	x.h.policy("UPDATE access.employment_grant SET person_id=NULL WHERE principal_id=$1 AND action='duty.verify'", b.subject)
	paper := b.call("POST", base+"/duty-observations", M{"from": second, "lastDay": last, "observedThrough": after,
		"dispatch": ref, "issuer": "门店", "number": "原始考勤"}, f.NewID(), 200)
	x.h.policy("UPDATE access.employment_grant SET person_id=$2 WHERE principal_id=$1 AND action='duty.verify'", b.subject, f.NewID())
	b.call("POST", "/api/v1/appointment-decisions", M{"source": decision, "expected": notice["version"], "number": "门店派岗", "roster": false,
		"rows": []M{{"person": x.person, "position": M{"id": x.position, "name": "门店值班岗"}, "arrival": second}}}, f.NewID(), 200)
	delete(facts, "dispatch")
	cmd["observation"] = M{"id": paper["id"], "version": paper["version"]}
	cmd["expectedSourceVersion"], cmd["action"] = view(second)["sourceVersion"], M{"action": action, "revision": revised["revision"]}
	cited := b.call("POST", base+"/actual-duty", cmd, f.NewID(), 200)
	exact := b.call("GET", originalURL+"?adoptedRef="+cited["revision"].(string), nil, "", 200)["transfer"].(M)["after"].(M)["duty"].(M)
	if exact["id"] != paper["id"] || exact["version"] != paper["version"] || exact["dispatch"].(M)["version"] != notice["version"] {
		t.Fatal("已有出勤资料必须保留其原派岗版本", exact)
	}
	ongoing := b.call("POST", x.concurrentBase+"/actual-duty", M{"expectedSourceVersion": x.concurrentView["sourceVersion"], "actual": M{"position": x.position, "from": after}}, f.NewID(), 200)
	current := b.call("GET", "/api/v1/employment-actions/"+ongoing["action"].(string), nil, "", 200)
	duty := current["transfer"].(M)["after"].(M)["duty"].(M)
	if duty["observedThrough"] != after || duty["until"] != nil || x.usage(after)["occupied"] != 4. {
		t.Fatal("持续在岗应从实际开始日计入用量并保留核实日", duty)
	}
	x.h.policy("DELETE FROM access.employment_grant WHERE principal_id=$1 AND action='history'", b.subject)
	b.call("GET", originalURL+"?adoptedRef="+saved["revision"].(string), nil, "", 403)
}

func TestActualDutyWithDispatchAlone(t *testing.T) {
	type M = map[string]any
	x := setupFullDuty(t)
	b := x.h.b
	base := "/api/v1/assignments/" + x.hire["assignment"].(string)
	version := func() any { return b.call("GET", base+"?businessAt=2027-04-01", nil, "", 200)["sourceVersion"] }
	source := f.NewID()
	notice := b.call("POST", "/api/v1/appointment-decisions", M{"source": source, "number": "派岗决定", "roster": false,
		"rows": []M{{"person": x.person, "position": M{"id": x.position, "name": "门店值班岗"}, "arrival": "2027-04-01"}}}, f.NewID(), 200)
	x.h.policy("DELETE FROM access.employment_grant WHERE principal_id=$1 AND action='duty.verify'", b.subject)
	paper := M{"dispatch": M{"source": source, "version": notice["version"]}, "from": "2027-04-01", "lastDay": "2027-04-03", "observedThrough": "2027-04-04"}
	input := M{"expectedSourceVersion": version(), "paper": paper}
	saved := b.call("POST", base+"/actual-duty", input, f.NewID(), 200)
	if x.usage("2027-04-01")["occupied"] != 4. {
		t.Fatal("省略出勤字段后首次补录未计入实占")
	}
	paper["issuer"], paper["number"], paper["from"] = "", "", "2027-04-02"
	input["action"], input["expectedSourceVersion"] = M{"action": saved["action"], "revision": saved["revision"]}, version()
	revised := b.call("POST", base+"/actual-duty", input, f.NewID(), 200)
	if revised["action"] != saved["action"] || x.usage("2027-04-01")["occupied"] != 3. || x.usage("2027-04-02")["occupied"] != 4. {
		t.Fatal("出勤字段显式留空后未按原履职更正用量")
	}
	if x.h.f.scalar("SELECT count(*) FROM staffing.duty_observation") != 0 {
		t.Fatal("仅引用派岗决定的两次保存产生了出勤记录")
	}
}
