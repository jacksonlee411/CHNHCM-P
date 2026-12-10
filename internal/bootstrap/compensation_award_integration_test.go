//go:build integration

package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func TestCompensationAssignmentBasePayThroughHTTP(t *testing.T) {
	const entry = "2026-11-01"
	const first = "2026-11-30"
	const dec = "2026-12-01"
	const jan = "2027-01-01"
	x := setupDatedAssignment(t, entry, "个人月薪联验")
	b, f := x.h.b, x.h.f
	staff := staffing307{t, f, b}
	gradeDetail := staff.create("grade", "P5", "")
	grade := gradeDetail["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), planBody{"gradeIds": []string{grade}}, nil, 200)
	id := x.hire["assignment"].(string)
	path := "/api/v1/compensation/assignments/" + id + "/base-pay"
	get := func(day string) planBody { return b.call("GET", path+"/context?businessAt="+day, nil, "", 200) }
	if a := b.call("GET", path+"/access", nil, "", 200); a["available"] != false {
		t.Fatal(a)
	}
	b.call("GET", path, nil, "", 404)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", f.instance, b.subject, id)
	if got := get(first); len(got["candidates"].([]any)) != 0 {
		t.Fatal(got)
	}
	root := "/api/v1/assignments/" + id
	source := b.call("GET", root+"?businessAt="+entry, nil, "", 200)["sourceVersion"]
	b.call("POST", root+"/grade-records", planBody{"businessDate": entry, "expectedSourceVersion": source, "grade": grade, "notice": "合成 P5 任用原件"}, foundation.NewID(), 200)
	rate := b.call("POST", rates210, planBody{"gradeId": grade, "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "action": "CREATE", "effectiveDate": entry, "changes": planBody{"form": "RANGE", "minimum": "10000", "maximum": "15000", "guidance": "12500"}}, foundation.NewID(), 200)
	decRate := b.call("POST", resultPath210(rates210, rate), command210("ADD", rate, dec, planBody{"minimum": "11000", "maximum": "16000", "guidance": "13500"}), foundation.NewID(), 200)
	allowance := fixed210("ALLOW", "岗位津贴", "300", "MONTH")
	basic := sourceRow210(grade, rate, "MONTH")
	input := newPlan210("PRO-M", planBody{"mode": "ENTERPRISE"}, basic, allowance)
	input["effectiveDate"] = entry
	plan := b.call("POST", plans210, input, foundation.NewID(), 200)
	allowance["amount"] = "350"
	janPlan := b.call("POST", resultPath210(plans210, plan), command210("ADD", plan, jan, planBody{"components": []planBody{basic, allowance}}), foundation.NewID(), 200)
	draft := func(action, day, amount string) planBody {
		v := get(day)
		items := v["candidates"].([]any)
		if len(items) != 1 {
			t.Fatalf("%s candidates: %v", day, v)
		}
		basis := items[0].(planBody)
		return planBody{"action": action, "effectiveDate": day, "expectedVersion": v["version"], "amount": amount, "planId": basis["planId"], "componentId": basis["componentId"], "basisToken": basis["token"], "reason": "个人薪酬决定"}
	}
	for _, amount := range []string{"15500", "", "12000.001"} {
		b.call("POST", path, draft("FIRST", first, amount), foundation.NewID(), 422)
	}
	b.call("POST", path, draft("FIRST", dec, "16250"), foundation.NewID(), 422)
	one := draft("FIRST", first, "12100")
	if fault := b.call("POST", path, one, "pay-001", 422); fault["code"] != "M09_INVALID_CONFIGURATION" || fault["field"] != "submissionId" {
		t.Fatal("invalid submission key", fault)
	}
	if n := f.scalar("SELECT count(*) FROM compensation.award_revision WHERE assignment_id=$1", id); n != 0 {
		t.Fatalf("invalid submissions created %d revisions", n)
	}
	// Two authenticated sessions race their exact same timeline expectation.
	other := f.login("admin", f.password)
	type result struct {
		key    string
		status int
		value  planBody
		err    error
	}
	raceSameRevision := func(command planBody) (string, planBody) {
		t.Helper()
		results := make(chan result, 2)
		start := make(chan struct{})
		for _, actor := range []*browser{b, other} {
			go func(actor *browser) {
				<-start
				k := foundation.NewID()
				status, value, e := actor.response("POST", path, command, k)
				results <- result{k, status, value, e}
			}(actor)
		}
		close(start)
		var original planBody
		var key string
		codes := map[int]int{}
		for range 2 {
			r := <-results
			must(t, r.err)
			codes[r.status]++
			if r.status == 200 {
				key = r.key
				original = r.value["award"].(planBody)
			}
		}
		if codes[200] != 1 || codes[409] != 1 {
			t.Fatalf("concurrent first %v", codes)
		}
		mismatch := draft("ADJUST", dec, "14500")
		b.call("POST", path, mismatch, key, 409)
		return key, original
	}
	key, original := raceSameRevision(one)
	replay := b.call("POST", path, one, key, 200)
	if replay["submissionId"] != key || replay["award"].(planBody)["revision"] != original["revision"] {
		t.Fatal("retry must return the original submission and revision", replay)
	}
	if n := f.scalar("SELECT count(*) FROM compensation.award_outbox WHERE instance_id=$1 AND assignment_id=$2", f.instance, id); n != 1 {
		t.Fatalf("expected one source event after retry, got %d", n)
	}
	b.call("POST", path, one, foundation.NewID(), 409)
	two := draft("CORRECT", first, "12000")
	two["awardId"], two["expectedRevision"], two["note"] = original["awardId"], original["revision"], "与原通知核对"
	_, corrected := raceSameRevision(two)
	resolveDay := func(day string, want any) {
		t.Helper()
		v := b.call("GET", path+"/selection?legacyDay="+day, nil, "", 200)
		if v["dates"] == nil || v["resolvedAwardId"] != want || v["actions"] != nil || v["current"] != nil {
			t.Fatal(day, v)
		}
	}
	resolveDay(first, original["awardId"])
	resolveDay("2026-12-14", nil)
	timeline := func(id any) planBody {
		return b.call("GET", path+"?selectedAwardId="+id.(string), nil, "", 200)
	}
	readFirst := func() planBody { return timeline(original["awardId"]) }
	// The plan-only January change is visible even before anyone decides a new salary.
	open := readFirst()
	parts := open["policyPeriods"].([]any)
	if len(parts) != 3 || open["endInclusive"] != nil || len(open["dates"].([]any)) != 1 ||
		parts[2].(planBody)["from"] != jan || parts[2].(planBody)["basis"].(planBody)["allowances"].([]any)[0].(planBody)["amount"] != "350.00" {
		t.Fatal(open)
	}
	later := b.call("POST", path, draft("ADJUST", jan, "13000"), foundation.NewID(), 200)["award"].(planBody)
	t.Run("each award retains the sources from its decision day", func(t *testing.T) {
		gradeRecord := rec307(gradeDetail)
		for _, tc := range []struct {
			day               string
			award, plan, rate planBody
		}{
			{first, original, plan, rate},
			{jan, later, janPlan, decRate},
		} {
			url := "/api/v1/compensation/awards/" + tc.award["awardId"].(string) + "/revisions/" + tc.award["revision"].(string)
			receipt := b.call("GET", url, nil, "", 200)
			basis := receipt["basis"].(planBody)
			for prefix, want := range map[string]planBody{"plan": tc.plan, "rate": tc.rate} {
				if basis[prefix+"Id"] != want["objectId"] || basis[prefix+"Source"] != want["sourceVersion"] ||
					basis[prefix+"Record"] != want["recordId"] || basis[prefix+"Revision"] != want["revision"] {
					t.Fatalf("%s: original %s reference does not match the source receipt", tc.day, prefix)
				}
			}
			// The grade label is public according to field rights. Its source reference stays in the adoption.
			if n := f.scalar(`SELECT count(*) FROM compensation.award_revision
 WHERE instance_id=$1 AND revision=$2 AND business_at=$3 AND grade_business_at=$3
   AND term_grade_id=$4 AND grade_source_version=$5 AND grade_record_id=$6 AND grade_revision=$7`,
				f.instance, tc.award["revision"], tc.day, grade, gradeDetail["headSourceVersion"], gradeRecord["recordId"], gradeRecord["revision"]); n != 1 {
				t.Fatalf("%s: stored grade reference does not match the grade original", tc.day)
			}
		}
	})
	logPath := "/api/v1/persons/" + x.person + "/changes"
	readLog := func() planBody {
		return b.call("POST", logPath, planBody{"mode": "unified", "assignmentId": id, "source": "pay"}, "", 200)
	}
	checkDifference := func(page planBody, revision any, before, after string) {
		t.Helper()
		for _, raw := range page["items"].([]any) {
			row := raw.(planBody)
			if row["id"] != revision {
				continue
			}
			for _, item := range row["diffs"].([]any) {
				diff := item.(planBody)
				if diff["fieldKey"] == "salary" && diff["before"] == before && diff["after"] == after {
					return
				}
			}
		}
		t.Fatalf("missing salary difference %v %s → %s in %v", revision, before, after, page)
	}
	firstPage := readLog()
	if firstPage["total"] != 3.0 {
		t.Fatal(firstPage)
	}
	checkDifference(firstPage, corrected["revision"], "12,100.00 元/月", "12,000.00 元/月")
	checkDifference(firstPage, later["revision"], "12,000.00 元/月", "13,000.00 元/月")
	other.call("POST", logPath, planBody{"mode": "unified", "assignmentId": id, "snapshotRef": firstPage["snapshotRef"]}, "", 404)
	for _, q := range []planBody{{"mode": "access", "page": 1}, {"mode": "unified", "throughSourceVersion": corrected["revision"]}, {"snapshotRef": firstPage["snapshotRef"]}} {
		b.call("POST", logPath, q, "", 400)
	}
	rejectOld := func(input planBody, key string) {
		t.Helper()
		raw, err := json.Marshal(input)
		must(t, err)
		r, err := http.NewRequest("POST", f.server.URL+path, bytes.NewReader(raw))
		must(t, err)
		r.Header.Set("Origin", f.server.URL)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", b.csrf)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-Base-Pay-Format", "2")
		response, err := b.client.Do(r)
		must(t, err)
		defer response.Body.Close()
		var fault planBody
		must(t, json.NewDecoder(response.Body).Decode(&fault))
		if response.StatusCode != 400 || fault["code"] != "M09_AWARD_FORMAT" {
			t.Fatalf("old write %d %v", response.StatusCode, fault)
		}
	}
	for _, action := range []string{"CORRECT", "WITHDRAW"} {
		old := draft(action, first, "12150")
		old["awardId"] = corrected["awardId"]
		old["expectedRevision"] = corrected["revision"]
		old["note"] = "旧窗口"
		rejectOld(old, foundation.NewID())
	}
	for _, table := range []string{"award_revision", "award_receipt", "award_outbox", "award_comparison"} {
		if count := f.scalar("SELECT count(*) FROM compensation."+table+" WHERE instance_id=$1", f.instance); count != 3 {
			t.Fatalf("%s after old forms %d", table, count)
		}
	}
	mismatch := draft("CORRECT", first, "12150")
	mismatch["awardId"], mismatch["expectedRevision"], mismatch["note"] = original["awardId"], later["revision"], "错配修订"
	b.call("POST", path, mismatch, foundation.NewID(), 404)
	closed := readFirst()
	parts = closed["policyPeriods"].([]any)
	if _, exists := closed["items"]; exists {
		t.Fatal("salary detail included full history")
	}
	if len(parts) != 2 || closed["endInclusive"] != "2026-12-31" || len(closed["dates"].([]any)) != 2 ||
		closed["dates"].([]any)[0].(planBody)["awardId"] != corrected["awardId"] ||
		closed["current"].(planBody)["revision"] != corrected["revision"] ||
		parts[0].(planBody)["from"] != first || parts[0].(planBody)["endInclusive"] != first ||
		parts[1].(planBody)["from"] != dec || parts[1].(planBody)["endInclusive"] != "2026-12-31" ||
		parts[0].(planBody)["basis"].(planBody)["maximum"] != "15000.00" || parts[1].(planBody)["basis"].(planBody)["maximum"] != "16000.00" {
		t.Fatal(closed)
	}
	b.call("GET", path+"?businessAt="+dec, nil, "", 400)
	b.call("GET", path+"?selectedAwardId="+foundation.NewID(), nil, "", 404)

	for _, sample := range []struct{ day, sum, max string }{{first, "12000.00", "15000.00"}, {dec, "12000.00", "16000.00"}, {jan, "13000.00", "16000.00"}} {
		v := get(sample.day)
		if v["current"].(planBody)["amount"] != sample.sum || v["policy"].(planBody)["maximum"] != sample.max {
			t.Fatal(v)
		}
	}
	origPath := "/api/v1/compensation/awards/" + original["awardId"].(string) + "/revisions/" + original["revision"].(string)
	if p := b.call("GET", origPath, nil, "", 200); p["amount"] != "12100.00" || p["basis"].(planBody)["maximum"] != "15000.00" {
		t.Fatal(p)
	}
	if got := b.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 200); got["award"].(planBody)["revision"] != original["revision"] {
		t.Fatal(got)
	}
	inserted := b.call("POST", path, draft("ADJUST", dec, "15500"), foundation.NewID(), 200)["award"].(planBody)
	del := planBody{"action": "WITHDRAW", "expectedVersion": get(dec)["version"], "effectiveDate": dec, "awardId": inserted["awardId"], "expectedRevision": inserted["revision"], "note": "该笔误建"}
	if v := readFirst(); v["endInclusive"] != first || len(v["policyPeriods"].([]any)) != 1 {
		t.Fatal("插入独立工资后未截断前段", v)
	}
	resolveDay(dec, inserted["awardId"])
	b.call("POST", path, del, foundation.NewID(), 200)
	resolveDay(dec, nil)
	b.call("GET", path+"?selectedAwardId="+inserted["awardId"].(string), nil, "", 404)
	if v := readFirst(); v["endInclusive"] != "2026-12-31" || len(v["policyPeriods"].([]any)) != 2 || timeline(later["awardId"])["current"].(planBody)["revision"] != later["revision"] {
		t.Fatal("撤去后未恢复相邻范围", v)
	}
	if v := get(dec); v["current"].(planBody)["revision"] != corrected["revision"] {
		t.Fatal(v)
	}
	// A recover-before-send race must fence the late packet. The confirmed original can be retried once.
	retryInput := draft("ADJUST", "2026-12-15", "12800")
	retryID := foundation.NewID()
	receiptRoot := "/api/v1/compensation/award-receipts/" + retryID
	b.call("GET", receiptRoot, nil, "", 404)
	resolution := b.call("POST", receiptRoot+"/resolve", planBody{"assignmentId": id, "command": retryInput}, "", 200)
	if resolution["outcome"] != "not_applied" {
		t.Fatal(resolution)
	}
	rejectOld(retryInput, retryID)
	b.call("POST", path, retryInput, retryID, 409)
	resend := func(body planBody, want int) {
		b.call("POST", path, body, retryID, want, map[string]string{"X-Award-Confirmation": resolution["confirmation"].(string)})
	}
	different := draft("ADJUST", "2026-12-15", "13500")
	resend(different, 409)
	resend(retryInput, 200)
	resend(retryInput, 200)
	saved := b.call("POST", receiptRoot+"/resolve", planBody{}, "", 200)
	if saved["award"].(planBody)["amount"] != "12800.00" {
		t.Fatal(saved)
	}
	middle := saved["award"].(planBody)
	withdrawn := b.call("POST", path, planBody{"action": "WITHDRAW", "effectiveDate": "2026-12-15", "expectedVersion": get(dec)["version"], "awardId": middle["awardId"], "expectedRevision": middle["revision"], "note": "误建的十二月决定"}, foundation.NewID(), 200)["award"].(planBody)
	fix := draft("CORRECT", first, "12200")
	fix["awardId"], fix["expectedRevision"], fix["note"] = corrected["awardId"], corrected["revision"], "核对十一月原件"
	b.call("POST", path, fix, foundation.NewID(), 200)
	for _, day := range []string{"2026-12-15", "2026-12-31"} {
		if get(day)["current"].(planBody)["amount"] != "12200.00" {
			t.Fatal("incorrect current salary after predecessor correction", day)
		}
	}
	for _, pair := range []struct {
		original      planBody
		before, after string
	}{{middle, "12,000.00 元/月", "12,800.00 元/月"}, {withdrawn, "12,800.00 元/月", "12,000.00 元/月"}} {
		checkDifference(readLog(), pair.original["revision"], pair.before, pair.after)
		url := "/api/v1/compensation/awards/" + pair.original["awardId"].(string) + "/revisions/" + pair.original["revision"].(string)
		values := b.call("GET", url, nil, "", 200)["comparison"].(planBody)
		side := "beforeOriginal"
		if pair.original["action"] == "WITHDRAW" {
			side = "afterOriginal"
		}
		if values[side].(planBody)["revision"] != corrected["revision"] {
			t.Fatal("original did not locate the salary in effect at the time", values)
		}
		if values["before"] != pair.before || values["after"] != pair.after {
			t.Fatal("comparison changed retroactively", values)
		}
	}
	if get(jan)["current"].(planBody)["revision"] != later["revision"] || b.call("GET", receiptRoot, nil, "", 200)["award"].(planBody)["revision"] != middle["revision"] {
		t.Fatal("independent successor or original receipt changed")
	}
	// Validate selection against the chosen plan only. A second suitable plan does not invalidate an old draft.
	prior := draft("ADJUST", "2026-12-20", "16000")
	another := newPlan210("DUAL-M", planBody{"mode": "ENTERPRISE"}, basic)
	another["effectiveDate"] = entry
	otherPlan := b.call("POST", plans210, another, foundation.NewID(), 200)
	onlyAllowance := newPlan210("ONLY-A", planBody{"mode": "ENTERPRISE"}, allowance)
	onlyAllowance["effectiveDate"] = entry
	b.call("POST", plans210, onlyAllowance, foundation.NewID(), 200)
	annual := fixed210("ANNUAL", "基本年薪", "180000.04", "YEAR")
	annual["nature"] = "BASIC"
	annualPlan := newPlan210("YEAR-ONLY", planBody{"mode": "ENTERPRISE"}, annual)
	annualPlan["effectiveDate"] = entry
	b.call("POST", plans210, annualPlan, foundation.NewID(), 200)
	excluded := newPlan210("EXCLUDED-M", planBody{"mode": "SELECTED", "choices": []planBody{
		{"dimension": "grade", "id": grade}, {"dimension": "legalEntity", "id": x.entity, "exclude": true},
	}}, basic)
	excluded["effectiveDate"] = entry
	b.call("POST", plans210, excluded, foundation.NewID(), 200)
	if n := len(get(dec)["candidates"].([]any)); n != 2 {
		t.Fatalf("eligible plans %d", n)
	}
	b.call("POST", path, prior, foundation.NewID(), 200)
	unselected := planBody{"action": "ADJUST", "effectiveDate": "2026-12-24", "amount": "11000", "reason": "决定", "expectedVersion": get(dec)["version"]}
	b.call("POST", path, unselected, foundation.NewID(), 422)
	basis := get(dec)["candidates"].([]any)[0].(planBody)
	unselected["planId"], unselected["componentId"] = basis["planId"], basis["componentId"]
	for _, item := range get("2026-12-24")["candidates"].([]any) {
		v := item.(planBody)
		if v["planId"] == basis["planId"] {
			unselected["basisToken"] = v["token"]
		}
	}
	b.call("POST", path, unselected, foundation.NewID(), 200)
	// Measure actual API reads with retained revisions and eligible candidates.
	startAt := time.Now()
	for range 10 {
		get(dec)
	}
	t.Logf("capacity: one scoped term, five active plans, two candidates, %d active periods, ten reads, one session %s", f.scalar("SELECT count(*) FROM compensation.award_period WHERE assignment_id=$1", id), time.Since(startAt))
	stale := get("2026-12-29")["candidates"].([]any)[0].(planBody)
	change := command210("CORRECT", decRate, "", planBody{"maximum": "15800"})
	raceDay := "2026-12-28"
	raceBasis := get(raceDay)["candidates"].([]any)[0].(planBody)
	raceInput := planBody{"action": "ADJUST", "effectiveDate": raceDay, "expectedVersion": get(dec)["version"], "amount": "15900", "reason": "核对并发制度变更", "planId": raceBasis["planId"], "componentId": raceBasis["componentId"], "basisToken": raceBasis["token"]}
	gate := make(chan struct{})
	sourceResult, awardResult := make(chan result, 1), make(chan result, 1)
	go func() {
		<-gate
		s, v, e := other.response("POST", resultPath210(rates210, rate), change, foundation.NewID())
		sourceResult <- result{status: s, value: v, err: e}
	}()
	go func() {
		<-gate
		s, v, e := b.response("POST", path, raceInput, foundation.NewID())
		awardResult <- result{status: s, value: v, err: e}
	}()
	close(gate)
	sourceChange, raced := <-sourceResult, <-awardResult
	must(t, sourceChange.err)
	must(t, raced.err)
	if sourceChange.status != 200 || raced.status != 409 && raced.status != 200 {
		t.Fatal(sourceChange, raced)
	}
	if raced.status == 200 && raced.value["award"].(planBody)["basis"].(planBody)["maximum"] != "16000.00" {
		t.Fatal("保存时采用了无效的新带", raced.value)
	}

	b.call("POST", path, planBody{"action": "ADJUST", "effectiveDate": "2026-12-29", "expectedVersion": get(dec)["version"], "amount": "14500", "reason": "新决定", "planId": stale["planId"], "componentId": stale["componentId"], "basisToken": stale["token"]}, foundation.NewID(), 409)
	if previous := b.call("GET", receiptRoot, nil, "", 200)["award"].(planBody); previous["basis"].(planBody)["maximum"] != "16000.00" {
		t.Fatal(previous)
	}
	// A second appointment and a rehire are new real terms, including when the record number is reused.
	head := func(term, day string) any {
		return b.call("GET", "/api/v1/assignments/"+term+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	policy := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policy["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": entry}}, foundation.NewID(), 200)
	secondary := b.call("POST", root+"/additional-assignments", planBody{"expectedSourceVersion": head(id, first), "from": first, "parallel": false, "job": x.job, "department": x.dep, "notice": "另一份任职通知"}, foundation.NewID(), 200)["assignment"].(string)
	secondaryPath := "/api/v1/compensation/assignments/" + secondary + "/base-pay"
	reader := f.login("reader", f.readPassword)
	f.exec("INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES($1,$2,'read',$3,ARRAY['arrangement','basis'])", f.instance, reader.subject, x.person)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'read')", f.instance, reader.subject, secondary)
	if v := reader.call("GET", secondaryPath, nil, "", 200); v["current"] != nil || len(v["actions"].([]any)) != 0 {
		t.Fatal(v)
	}
	reader.call("GET", path, nil, "", 404)
	reader.call("GET", secondaryPath+"?selectedAwardId="+original["awardId"].(string), nil, "", 404)
	reader.call("GET", origPath, nil, "", 404)
	reader.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 404)
	scopeQuery := planBody{"mode": "access", "assignmentId": secondary}
	if sources := reader.call("POST", logPath, scopeQuery, "", 200)["sources"].([]any); len(sources) != 0 {
		t.Fatal(sources)
	}
	reader.call("POST", logPath, planBody{"mode": "unified", "assignmentId": secondary}, "", 404)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'history')", f.instance, reader.subject, secondary)
	if sources := reader.call("POST", logPath, scopeQuery, "", 200)["sources"].([]any); len(sources) != 1 || sources[0] != "pay" {
		t.Fatal(sources)
	}
	emptyQuery := planBody{"mode": "unified", "assignmentId": secondary}
	emptyPage := reader.call("POST", logPath, emptyQuery, "", 200)
	if emptyPage["total"] != 0.0 || emptyPage["throughSourceVersion"] != nil {
		t.Fatal(emptyPage)
	}
	emptyQuery["snapshotRef"] = emptyPage["snapshotRef"]
	secondaryRoot := "/api/v1/assignments/" + secondary
	b.call("POST", secondaryRoot+"/grade-records", planBody{"businessDate": first, "expectedSourceVersion": head(secondary, first), "grade": grade, "notice": "独立兼岗职级决定"}, foundation.NewID(), 200)
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','withdraw','use'])", f.instance, b.subject, secondary)
	secondaryView := func(day string) planBody {
		return b.call("GET", secondaryPath+"/context?businessAt="+day, nil, "", 200)
	}
	secDraft := func(action, day, amount string) planBody {
		v := secondaryView(day)
		for _, item := range v["candidates"].([]any) {
			q := item.(planBody)
			if q["planId"] == plan["objectId"] {
				return planBody{"action": action, "effectiveDate": day, "expectedVersion": v["version"], "amount": amount, "reason": "兼岗决定", "planId": q["planId"], "componentId": q["componentId"], "basisToken": q["token"]}
			}
		}
		t.Fatal("未取得兼岗计划", v)
		return nil
	}
	future := b.call("POST", secondaryPath, secDraft("FIRST", jan, "13000"), foundation.NewID(), 200)["award"].(planBody)
	resolveDay(jan, later["awardId"])
	if v := reader.call("GET", secondaryPath+"/selection?legacyDay="+jan, nil, "", 200); v["resolvedAwardId"] != future["awardId"] {
		t.Fatal(v)
	}
	if empty := reader.call("POST", logPath, emptyQuery, "", 200); empty["total"] != 0.0 {
		t.Fatal(empty)
	}
	if fresh := reader.call("POST", logPath, planBody{"mode": "unified", "assignmentId": secondary}, "", 200); fresh["total"] != 1.0 {
		t.Fatal(fresh)
	}
	f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='history'", reader.subject, secondary)
	reader.call("POST", logPath, emptyQuery, "", 404)
	earlierInput := secDraft("ADJUST", first, "10500")
	earlierKey := foundation.NewID()
	f.exec("ALTER TABLE compensation.award_outbox ADD CONSTRAINT test_atomic_award CHECK(false) NOT VALID")
	b.call("POST", secondaryPath, earlierInput, earlierKey, 503)
	if v := secondaryView(dec); v["current"] != nil {
		t.Fatal("回滚未清除新段", v)
	}
	b.call("GET", "/api/v1/compensation/award-receipts/"+earlierKey, nil, "", 404)
	f.exec("ALTER TABLE compensation.award_outbox DROP CONSTRAINT test_atomic_award")
	earlier := b.call("POST", secondaryPath, earlierInput, earlierKey, 200)["award"].(planBody)
	directed := checkDirectedSalary(x, id, secondary, origPath, receiptRoot, dec)
	if v := secondaryView(dec); v["current"].(planBody)["amount"] != "10500.00" || v["policy"].(planBody)["minimum"] != "11000.00" {
		t.Fatal(v)
	}
	b.call("POST", secondaryPath, planBody{"action": "WITHDRAW", "effectiveDate": first, "expectedVersion": secondaryView(first)["version"], "awardId": earlier["awardId"], "expectedRevision": earlier["revision"], "note": "原决定撤销"}, foundation.NewID(), 200)
	if secondaryView(dec)["current"] != nil || secondaryView(jan)["current"].(planBody)["revision"] != future["revision"] {
		t.Fatal("撤去早于首笔的补录篡改了独立后继")
	}
	// Reusing a withdrawn start is a new award identity, even if the amount is equal.
	sameDayAward := b.call("POST", secondaryPath, secDraft("ADJUST", first, "10500"), foundation.NewID(), 200)["award"].(planBody)
	if sameDayAward["awardId"] == earlier["awardId"] || b.call("GET", secondaryPath+"/selection?legacyDay="+first, nil, "", 200)["resolvedAwardId"] != nil {
		t.Fatal("同日另办不能认作原核定", sameDayAward)
	}
	b.call("POST", secondaryPath, planBody{"action": "WITHDRAW", "effectiveDate": first, "expectedVersion": secondaryView(first)["version"], "awardId": sameDayAward["awardId"], "expectedRevision": sameDayAward["revision"], "note": "结束同日另办样本"}, foundation.NewID(), 200)
	b.call("POST", "/api/v1/assignments/"+secondary+"/end", planBody{"expectedSourceVersion": head(secondary, jan), "date": jan, "meaning": "last-active", "notice": "兼任届满"}, foundation.NewID(), 200)
	left := directed.checkDepartedAssignment(x, id, path, "2027-02-02", func() planBody {
		return b.call("POST", root+"/leave", planBody{"expectedSourceVersion": head(id, "2027-02-01"), "date": "2027-02-01", "meaning": "last-active", "notice": "聘期届满"}, foundation.NewID(), 200)
	})
	if v := timeline(later["awardId"]); v["endInclusive"] != "2027-02-01" || v["policyPeriods"].([]any)[0].(planBody)["endInclusive"] != "2027-02-01" {
		t.Fatal("末段越过实际任期", v)
	}
	if v := get("2027-02-02"); v["active"] != false || v["current"] != nil {
		t.Fatal(v)
	}
	rehire := b.call("POST", "/api/v1/hires", planBody{"person": x.person, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": "2027-03-01", "notice": "再聘通知", "rehireOf": planBody{"action": left["action"], "revision": left["revision"]}}, foundation.NewID(), 200)
	newTerm := rehire["assignment"].(string)
	if newTerm == id || rehire["recordNumber"] != float64(0) {
		t.Fatal(rehire)
	}
	newSalary := "/api/v1/compensation/assignments/" + newTerm + "/base-pay"
	directed.clerk.call("GET", newSalary, nil, "", 404)
	directed.grant(directed.role("employment", "person", x.person), newTerm, "duty", nil)
	directed.clerk.call("GET", newSalary, nil, "", 404)
	directed.grant(directed.role("basepay", "person", x.person), newTerm, "duty", nil)
	if empty := directed.clerk.call("GET", newSalary, nil, "", 200); empty["current"] != nil {
		t.Fatal("rehire inherited earlier award")
	}
	f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'read')", f.instance, b.subject, newTerm)
	if v := b.call("GET", "/api/v1/compensation/assignments/"+newTerm+"/base-pay", nil, "", 200); v["message"] != "尚未定薪" || v["current"] != nil {
		t.Fatal(v)
	}
	// Only source objects receive these three policy decisions. Their dates never enter the salary ledger.
	countFacts := func(table string) int {
		return f.scalar("SELECT count(*) FROM compensation."+table+" WHERE instance_id=$1", f.instance)
	}
	revisions, receipts, events := countFacts("award_revision"), countFacts("award_receipt"), countFacts("award_outbox")
	planPath := resultPath210(plans210, plan)
	plan["sourceVersion"] = janPlan["sourceVersion"]
	renamed := b.call("POST", planPath, command210("ADD", plan, dec, planBody{"name": "专业新计划条款"}), foundation.NewID(), 200)
	firstPeriods := readFirst()["policyPeriods"].([]any)
	if len(firstPeriods) != 2 || firstPeriods[1].(planBody)["from"] != dec ||
		firstPeriods[1].(planBody)["basis"].(planBody)["planName"] != "专业新计划条款" ||
		firstPeriods[1].(planBody)["basis"].(planBody)["maximum"] != "15800.00" {
		t.Fatal("同日换计划条款和薪带应为一条制度分段", firstPeriods)
	}
	janPlan["sourceVersion"] = renamed["sourceVersion"]
	limited := command210("CORRECT", janPlan, "", nil)
	limited["validThrough"] = "2027-01-09"
	stopped := b.call("POST", planPath, limited, foundation.NewID(), 200)
	resumed := b.call("POST", planPath, command210("ADD", stopped, "2027-01-20", nil), foundation.NewID(), 200)
	janPeriods := timeline(later["awardId"])["policyPeriods"].([]any)
	if len(janPeriods) != 3 || janPeriods[1].(planBody)["basis"] != nil || janPeriods[1].(planBody)["from"] != "2027-01-10" ||
		janPeriods[1].(planBody)["endInclusive"] != "2027-01-19" || janPeriods[2].(planBody)["basis"] == nil {
		t.Fatal("计划适用末日及后续独立版本未按原核定期间分段", janPeriods)
	}
	if revisions != countFacts("award_revision") || receipts != countFacts("award_receipt") || events != countFacts("award_outbox") {
		t.Fatal("制度维护或分段读取写入了个人账本")
	}
	// Even replacing the basic component on the same plan cannot create an otherwise identical decision.
	replacement := sourceRow210(grade, rate, "MONTH")
	b.call("POST", planPath, command210("ADD", resumed, "2027-01-25", planBody{"components": []planBody{replacement, allowance}}), foundation.NewID(), 200)
	adjustSameAmount := func(planID any) planBody {
		choices := b.call("GET", path+"/context?businessAt=2027-01-26&planId="+planID.(string), nil, "", 200)
		choice := choices["selectedBasis"].(planBody)
		return planBody{"action": "ADJUST", "effectiveDate": "2027-01-26", "expectedVersion": choices["version"], "amount": "13000",
			"planId": planID, "componentId": choice["componentId"], "basisToken": choice["token"], "reason": "复核本人所用计划"}
	}
	if fault := b.call("POST", path, adjustSameAmount(plan["objectId"]), foundation.NewID(), 422); fault["field"] != "amount" {
		t.Fatal(fault)
	}
	decisionKey := foundation.NewID()
	decision := b.call("POST", path, adjustSameAmount(otherPlan["objectId"]), decisionKey, 200)["award"].(planBody)
	if decision["awardId"] == later["awardId"] || decision["basis"].(planBody)["planId"] != otherPlan["objectId"] {
		t.Fatal(decision)
	}
	f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('compplan.history.read','graderate.history.read')", b.subject)
	checkDifference(readLog(), corrected["revision"], "12,100.00 元/月", "12,000.00 元/月")
	if v := b.call("GET", origPath, nil, "", 200); v["basis"] != nil || v["amount"] != "12100.00" {
		t.Fatal(v)
	}
	// Pin more than one page across all three domains, then revoke one source.
	f.exec("INSERT INTO access.person_grant(instance_id,principal_id,action,purpose,fields,person_ids) VALUES($1,$2,'history.read','history',array['name','number'],array[$3::uuid])", f.instance, b.subject, x.person)
	personPath := "/api/v1/persons/" + x.person
	personVersion := b.call("GET", personPath, nil, "", 200)["sourceVersion"]
	for i := 0; i < 21; i++ {
		personVersion = b.call("POST", personPath+"/corrections", planBody{"expectedSourceVersion": personVersion, "name": fmt.Sprintf("工资联合分页样本%d", i), "submissionId": foundation.NewID()}, "", 200)["sourceVersion"]
	}
	all := planBody{"mode": "unified", "assignmentId": id}
	pageOne := b.call("POST", logPath, all, "", 200)
	if len(pageOne["sources"].([]any)) != 3 || len(pageOne["items"].([]any)) != 20 {
		t.Fatal("three sources in first page", pageOne)
	}
	all["snapshotRef"], all["page"] = pageOne["snapshotRef"], 2
	pageTwo := b.call("POST", logPath, all, "", 200)
	seen := map[any]bool{}
	sourceSet := map[any]bool{}
	for _, page := range []planBody{pageOne, pageTwo} {
		for _, raw := range page["items"].([]any) {
			item := raw.(planBody)
			if seen[item["id"]] {
				t.Fatal("duplicate group")
			}
			seen[item["id"]] = true
			sourceSet[item["source"]] = true
		}
	}
	if float64(len(seen)) != pageOne["total"] || len(sourceSet) != 3 {
		t.Fatal("mixed pages", len(seen), pageOne["total"], sourceSet)
	}
	// The original author may recover a current effective revision, even after
	// history is removed. A superseded revision and another author's receipt stay private.
	f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='history'", b.subject, id)
	resolveDay(first, nil)
	currentReceipt := "/api/v1/compensation/award-receipts/" + decisionKey
	receipt := b.call("GET", currentReceipt, nil, "", 200)["award"].(planBody)
	if receipt["revision"] != decision["revision"] || receipt["basis"] != nil || receipt["operator"] != nil {
		t.Fatal("current receipt exposed history", receipt)
	}
	b.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 404)
	b.call("GET", origPath, nil, "", 404)
	history := directed.role("basepay.history", "person", x.person)
	directed.grant(history, id, "duty", nil)
	directed.clerk.call("GET", origPath, nil, "", 200)
	directed.clerk.call("GET", currentReceipt, nil, "", 404)
	directed.clerk.call("GET", receiptRoot, nil, "", 404)
	directed.clerk.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 404)
	f.exec("DELETE FROM access.fixture_base_pay_grant WHERE principal_id=$1 AND assignment_id=$2 AND action='read'", b.subject, id)
	all["source"] = "pay"
	b.call("POST", logPath, all, "", 400)
	delete(all, "source")
	remaining := b.call("POST", logPath, all, "", 200)
	if remaining["total"].(float64) >= pageOne["total"].(float64) {
		t.Fatal("lost pay source still counted", remaining)
	}

	b.call("GET", path, nil, "", 404)
	b.call("GET", origPath, nil, "", 404)
	b.call("GET", "/api/v1/compensation/award-receipts/"+key, nil, "", 404)
}
