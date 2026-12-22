//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestBenefitManagementHTTP321(t *testing.T) {
	const day, month = "2027-06-12", "2027-06"
	x := newPayrollNamed(t, "MONTH", "福利双岗办理")
	side := x.secondPost("2027-05-10")
	person, post := x.sample.person, x.id
	other := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": "无岗福利办理"}, "", 200)["id"].(string)
	source := func(id string) any {
		return x.b.call("GET", "/api/v1/assignments/"+id+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	basis, otherBasis := source(post), source(side.id)
	m := newQueryManager(x.f, x.sample.bu)
	call := m.clerk.call
	option := f.NewID()
	x.f.exec("INSERT INTO benefits.plan_option(instance_id,id,name,period) VALUES($1,$2,'合成福利经办',daterange('2027-04-01',NULL,'[)'))", x.f.instance, option)
	issue := func(role string) string {
		t.Helper()
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
	}
	role := func(name, kind, id, action string, read, write []string) string {
		t.Helper()
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: id},
			NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: read, Write: write}}, 200)["target"].(string)
	}
	fields := []string{a.BenefitEnrollmentOptionField, a.BenefitEnrollmentPeriodField}
	enrollRole := func(name, id, action string, r, w []string) string {
		return issue(role(name, a.BenefitEnrollmentScope, id, action, r, w))
	}
	enrollRole("无岗读", other, a.BenefitEnrollmentRead, fields, nil)
	enrollRole("无岗建", other, a.BenefitEnrollmentCreate, nil, fields)
	enrollRole("无岗删", other, a.BenefitEnrollmentDelete, nil, nil)
	mainRead := enrollRole("参与读", person, a.BenefitEnrollmentRead, fields, nil)
	enrollRole("参与建", person, a.BenefitEnrollmentCreate, nil, fields)
	enrollRole("参与改", person, a.BenefitEnrollmentCorrect, nil, fields[1:])
	enrollRole("参与删", person, a.BenefitEnrollmentDelete, nil, nil)
	ep := func(id string) string { return "/api/v1/benefits/people/" + id + "/enrollments" }
	enroll := func(id, request string) planBody {
		return call("POST", ep(id)+"/actions/enroll", planBody{"requestId": request, "optionId": option, "effective": planBody{"from": "2027-04-01"}}, "", 200)
	}
	const directory = "/api/v1/benefits/people"
	call("GET", directory+"?q=old", nil, "", 400)
	search := call("POST", directory+"/queries", planBody{"keyword": "无岗福利办理"}, "", 200)["ref"].(string)
	if !f.ValidID(search) {
		t.Fatal("查询引用不是不透明标识")
	}
	if page := call("GET", directory+"?ref="+search, nil, "", 200); page["total"] != float64(1) || page["keyword"] != "无岗福利办理" {
		t.Fatal("按本人引用重新检索")
	}
	x.b.call("GET", directory+"?ref="+search, nil, "", 404)
	x.f.exec("UPDATE benefits.people_query SET expires_at=clock_timestamp() WHERE instance_id=$1 AND ref=$2", x.f.instance, search)
	call("GET", directory+"?ref="+search, nil, "", 404)
	closed := f.NewID()
	resolveEnroll := ep(other) + "/receipts/enroll/" + closed + "/resolve"
	for range 2 {
		if call("POST", resolveEnroll, nil, "", 200)["notApplied"] != true {
			t.Fatal("未送达的原申请未封闭")
		}
	}
	tooLate := planBody{"requestId": closed, "optionId": option, "effective": planBody{"from": "2027-04-01"}}
	if call("POST", ep(other)+"/actions/enroll", tooLate, "", 409)["code"] != "BENEFIT_REQUEST_CLOSED" {
		t.Fatal("迟到的参与申请仍有效")
	}
	if x.f.scalar("SELECT count(*) FROM benefits.enrollment WHERE instance_id=$1", x.f.instance) != 0 {
		t.Fatal("封闭后新增参与")
	}
	noPost := enroll(other, f.NewID())
	del := func(row planBody) planBody {
		return planBody{"enrollmentId": row["id"], "optionId": option, "requestId": f.NewID(), "expected": row["revision"]}
	}
	removed := call("POST", ep(other)+"/actions/delete_enrollment", del(noPost), "", 200)
	if removed["deleted"] != true || removed["previous"] != noPost["revision"] {
		t.Fatal("删除未留前版")
	}
	before := call("GET", ep(other)+"/records/"+noPost["id"].(string)+"/revisions/"+noPost["revision"].(string), nil, "", 200)
	if before["deleted"] != false || before["operator"] != nil {
		t.Fatal("原参与或审计字段错误")
	}
	enrollKey := closed // A negative decision on another person cannot stop this enrollment.
	if bad := call("POST", ep(person)+"/actions/enroll", planBody{"requestId": f.NewID(), "optionId": option, "effective": planBody{"from": "2027-04-01", "until": "2027-03-01"}}, "", 422); bad["field"] != "until" {
		t.Fatal("缺结束日期提示")
	}
	row := enroll(person, enrollKey)
	if original := m.clerk.passiveReceipt326(ep(person) + "/receipts/enroll/" + enrollKey); original["revision"] != row["revision"] {
		t.Fatal("福利参与原号未返回原修订")
	}
	if call("POST", ep(person)+"/receipts/enroll/"+enrollKey+"/resolve", nil, "", 200)["revision"] != row["revision"] {
		t.Fatal("查回参与失败")
	}
	correction := del(row)
	correction["effective"] = planBody{"from": "2027-03-01"}
	call("POST", ep(person)+"/actions/correct_enrollment", correction, "", 422)
	if row["revision"] != enroll(person, enrollKey)["revision"] {
		t.Fatal("参与重送未回原修订")
	}
	employment := m.role("employment", "enterprise", m.enterprise)
	m.grant(employment, post, "duty", nil)
	sideEmployment := m.grant(employment, side.id, "duty", nil)
	costRole := func(name, id, action string, r, w []string) string {
		return role(name, a.PayrollSourceScope, id, action, r, w)
	}
	both := []string{a.DeductionAmountField, a.EmployerAmountField}
	personal := both[:1]
	personalRole := costRole("本岗个人读", post, a.DeductionRead, personal, nil)
	read := issue(personalRole)
	readRole := costRole("本岗双读", post, a.DeductionRead, both, nil)
	units := issue(readRole)
	firstRole := costRole("本岗确认", post, a.DeductionConfirm, nil, both)
	confirm := issue(firstRole)
	issue(costRole("本岗个人改", post, a.DeductionCorrect, nil, personal))
	amendRole := costRole("本岗双改", post, a.DeductionCorrect, nil, both)
	amend := issue(amendRole)
	withdrawRole := costRole("本岗撤回", post, a.DeductionWithdraw, nil, nil)
	issue(costRole("兼岗双读", side.id, a.DeductionRead, both, nil))
	issue(costRole("兼岗确认", side.id, a.DeductionConfirm, nil, both))
	issue(costRole("兼岗更正", side.id, a.DeductionCorrect, nil, both))
	base := func(id string) string {
		return "/api/v1/benefits/assignments/" + id + "/enrollments/" + row["id"].(string) + "/cost"
	}
	current := func() planBody { return call("GET", base(post)+"?month="+month, nil, "", 200) }
	submit := func(id, op string, in planBody, status int) planBody {
		t.Helper()
		return call("POST", base(id)+"/actions/"+op+"?month="+month, in, "", status)
	}
	receipt := func(id, op string, key any, status int) planBody {
		t.Helper()
		path := base(id) + "/receipts/" + op + "/" + key.(string) + "?month=" + month
		if status == 200 {
			return m.clerk.passiveReceipt326(path)
		}
		return call("GET", path, nil, "", status)
	}
	want := func(count int) {
		t.Helper()
		if n := x.f.scalar("SELECT count(*) FROM benefits.cost_revision WHERE instance_id=$1", x.f.instance); n != count {
			t.Fatalf("费用修订 %d 预期 %d", n, count)
		}
		if n := x.f.scalar("SELECT count(*) FROM benefits.command_receipt WHERE instance_id=$1 AND cost_revision IS NOT NULL", x.f.instance); n != count {
			t.Fatalf("成功回执 %d 预期 %d", n, count)
		}
	}
	initial := planBody{"requestId": f.NewID(), "enrollmentRevision": row["revision"], "assignmentSource": basis, "businessAt": day, "personalAmount": "0.00", "employerAmount": "80"}
	checkBlank := func(input planBody, count int) {
		t.Helper()
		check := func(see, write bool) {
			t.Helper()
			res := current()
			if res["canReadEmployer"] != see || res["canConfirm"] != write {
				t.Fatalf("空表单位读或确认权不符，预期 %t %t", see, write)
			}
			if expected, again := input["expected"]; again {
				v, ok := res["record"].(planBody)
				if !ok || v["id"] != input["costId"] || v["revision"] != expected || v["status"] != "withdrawn" {
					t.Fatal("再确认没有返回同一费用的撤回版")
				}
				_, unit := v["employerCents"]
				_, personal := v["personalCents"]
				if unit || personal {
					t.Fatal("撤回版仍投影金额")
				}
			} else if value, exists := res["record"]; !exists || value != nil {
				t.Fatal("首次确认应明确返回空记录")
			}
		}
		check(true, true)
		m.revoke(confirm)
		check(true, false)
		submit(post, "confirm_cost", input, 403)
		want(count)
		confirm = issue(firstRole)
		m.revoke(units)
		check(false, false)
		submit(post, "confirm_cost", input, 403)
		want(count)
		if call("GET", base(side.id)+"?month="+month, nil, "", 200)["canReadEmployer"] != true {
			t.Fatal("本岗撤单位读影响兼岗")
		}
		check(false, false)
		m.revoke(read)
		call("GET", base(post)+"?month="+month, nil, "", 403)
		submit(post, "confirm_cost", input, 403)
		want(count)
		read = issue(personalRole)
		check(false, false)
		units = issue(readRole)
		check(true, true)
		want(count)
		t.Logf("空表单撤确认写、单位读、个人读、切兼岗及复权，费用修订和成功回执各保持 %d", count)
	}
	checkBlank(initial, 0)
	if current()["canConfirm"] != true {
		t.Fatal("本岗无法首次确认")
	}
	missing := maps.Clone(initial)
	delete(missing, "employerAmount")
	submit(post, "confirm_cost", missing, 400)
	hidden := maps.Clone(initial)
	hidden["assignmentSource"] = otherBasis
	hidden["enrollmentRevision"] = f.NewID()
	unmatched := maps.Clone(hidden)
	unmatched["costId"], unmatched["expected"] = f.NewID(), f.NewID()
	probe := func() [2]any {
		t.Helper()
		hidden["requestId"], unmatched["requestId"] = f.NewID(), f.NewID()
		return [2]any{submit(side.id, "confirm_cost", hidden, 409)["code"], submit(side.id, "correct_cost", unmatched, 409)["code"]}
	}
	otherState := func() planBody { return call("GET", base(side.id)+"?month="+month, nil, "", 200) }
	blank := otherState()
	if blank["canConfirm"] != true || blank["canReadEmployer"] != true || blank["record"] != nil {
		t.Fatal("兼岗的首次空态错误")
	}
	beforeProbe := probe()
	m.revoke(units)
	submit(post, "confirm_cost", initial, 403)
	want(0)
	units = issue(readRole)
	zero := submit(post, "confirm_cost", initial, 200)
	if _, offered := current()["canReadEmployer"]; offered {
		t.Fatal("已有确认版仍使用空表判定")
	}
	if zero["personalCents"] != float64(0) || zero["employerCents"] != float64(8000) {
		t.Fatal("零与单位额不符")
	}
	m.revoke(units)
	m.revoke(read)
	if !reflect.DeepEqual(otherState(), blank) {
		t.Fatal("主岗已有确认费用改变了兼岗的空态")
	}
	wrongPost := maps.Clone(initial)
	wrongPost["requestId"], wrongPost["assignmentSource"] = f.NewID(), otherBasis
	if submit(side.id, "confirm_cost", wrongPost, 409)["code"] != beforeProbe[0] {
		t.Fatal("在另一真实任职按有效依据提交泄露原岗")
	}
	want(1)
	crossKey := maps.Clone(hidden)
	crossKey["requestId"] = initial["requestId"]
	submit(side.id, "confirm_cost", crossKey, 403)
	if beforeProbe != probe() {
		t.Fatal("兼岗拒绝提示泄露主岗状态")
	}
	m.revoke(mainRead)
	if receipt(side.id, "confirm_cost", initial["requestId"], 404)["code"] != receipt(side.id, "confirm_cost", f.NewID(), 404)["code"] {
		t.Fatal("兼岗回执泄露")
	}
	cross := func(key string) any { return call("GET", ep(other)+"/receipts/enroll/"+key, nil, "", 404)["code"] }
	if cross(enrollKey) != cross(f.NewID()) {
		t.Fatal("跨人回执泄露")
	}
	for _, key := range []string{initial["requestId"].(string), f.NewID()} {
		if out := call("POST", base(side.id)+"/receipts/confirm_cost/"+key+"/resolve?month="+month, nil, "", 200); len(out) != 1 || out["notApplied"] != true {
			t.Fatal("兼岗探测查回")
		}
	}
	for _, key := range []string{enrollKey, f.NewID()} {
		if out := call("POST", ep(other)+"/receipts/enroll/"+key+"/resolve", nil, "", 200); len(out) != 1 || out["notApplied"] != true {
			t.Fatal("跨人探测查回")
		}
	}
	enrollRole("参与复权", person, a.BenefitEnrollmentRead, fields, nil)
	read = issue(personalRole)
	submit(post, "confirm_cost", initial, 403)
	if current()["canWithdraw"] != false {
		t.Fatal("个人读写附赠撤回权")
	}
	change := maps.Clone(initial)
	delete(change, "employerAmount")
	change["costId"], change["expected"], change["requestId"], change["personalAmount"] = zero["id"], zero["revision"], f.NewID(), "120"
	badAmount := maps.Clone(change)
	badAmount["personalAmount"] = "1.234"
	if submit(post, "correct_cost", badAmount, 422)["field"] != "personalAmount" {
		t.Fatal("单改未定位个人金额")
	}
	want(1)
	first := submit(post, "correct_cost", change, 200)
	if first["personalCents"] != float64(12000) || first["employerCents"] != nil {
		t.Fatal("单改回包越权")
	}
	units = issue(readRole)
	dual := maps.Clone(change)
	dual["employerAmount"], dual["expected"], dual["requestId"] = "0", first["revision"], f.NewID()
	if receipt(post, "correct_cost", change["requestId"], 200)["employerCents"] != float64(8000) {
		t.Fatal("未保留单位原值")
	}
	badAmount = maps.Clone(dual)
	for _, raw := range []string{"1.234", ""} {
		badAmount["employerAmount"] = raw
		if submit(post, "correct_cost", badAmount, 422)["field"] != "employerAmount" {
			t.Fatal("更正未定位单位金额")
		}
	}
	want(2)
	same := submit(post, "correct_cost", dual, 200)
	m.revoke(amend)
	submit(post, "correct_cost", dual, 403)
	if receipt(post, "correct_cost", dual["requestId"], 200)["employerCents"] != float64(0) {
		t.Fatal("只撤单位写影响原件")
	}
	change2 := maps.Clone(change)
	change2["personalAmount"], change2["expected"], change2["requestId"] = "140", same["revision"], f.NewID()
	last := submit(post, "correct_cost", change2, 200)
	if last["employerCents"] != nil || receipt(post, "correct_cost", change2["requestId"], 200)["employerCents"] != float64(0) {
		t.Fatal("单位零值或最小响应错误")
	}
	request := planBody{"requestId": f.NewID(), "costId": last["id"], "expected": last["revision"]}
	submit(post, "withdraw_cost", request, 403)
	withdrawal := issue(withdrawRole)
	invalid := maps.Clone(request)
	invalid["personalAmount"] = "0"
	submit(post, "withdraw_cost", invalid, 400)
	late := maps.Clone(request)
	late["expected"] = same["revision"]
	submit(post, "withdraw_cost", late, 409)
	call("POST", ep(person)+"/actions/delete_enrollment", del(row), "", 409)
	want(4)
	if current()["canWithdraw"] != true {
		t.Fatal("缺少独立撤回动作")
	}
	pending := maps.Clone(request)
	pending["requestId"] = f.NewID()
	resolveCost := func(key any, status int) planBody {
		return call("POST", base(post)+"/receipts/withdraw_cost/"+key.(string)+"/resolve?month="+month, nil, "", status)
	}
	receipt(post, "withdraw_cost", pending["requestId"], 404)
	if resolveCost(pending["requestId"], 200)["notApplied"] != true {
		t.Fatal("未封闭撤回")
	}
	if submit(post, "withdraw_cost", pending, 409)["code"] != "BENEFIT_REQUEST_CLOSED" {
		t.Fatal("迟到撤回未拒绝")
	}
	want(4)
	removedCost := submit(post, "withdraw_cost", request, 200)
	if removedCost["status"] != "withdrawn" || removedCost["previous"] != last["revision"] || removedCost["personalCents"] != nil || removedCost["employerCents"] != nil {
		t.Fatal("撤回版金额或前版错误")
	}
	m.revoke(units)
	if receipt(post, "correct_cost", dual["requestId"], 200)["employerCents"] != nil {
		t.Fatal("撤单位读仍返回单位额")
	}
	reconfirm := maps.Clone(initial)
	reconfirm["requestId"], reconfirm["costId"], reconfirm["expected"] = f.NewID(), zero["id"], removedCost["revision"]
	submit(post, "confirm_cost", reconfirm, 403)
	want(5)
	units = issue(readRole)
	if !reflect.DeepEqual(otherState(), blank) {
		t.Fatal("撤回主岗费用改变了兼岗的空态")
	}
	wrongPost["requestId"] = f.NewID()
	submit(side.id, "confirm_cost", wrongPost, 409)
	want(5)
	checkBlank(reconfirm, 5)
	again := submit(post, "confirm_cost", reconfirm, 200)
	if again["id"] != zero["id"] || again["previous"] != removedCost["revision"] {
		t.Fatal("撤回再确认换号")
	}
	if submit(post, "withdraw_cost", request, 200)["revision"] != removedCost["revision"] || submit(post, "correct_cost", change, 200)["revision"] != first["revision"] {
		t.Fatal("迟到重送改头")
	}
	m.revoke(withdrawal)
	submit(post, "withdraw_cost", request, 403)
	if receipt(post, "withdraw_cost", request["requestId"], 200)["revision"] != removedCost["revision"] {
		t.Fatal("撤动作影响独立查回")
	}
	if current()["record"].(planBody)["revision"] != again["revision"] {
		t.Fatal("迟到旧件成当前")
	}
	want(6)
	if resolveCost(request["requestId"], 200)["revision"] != removedCost["revision"] {
		t.Fatal("撤权后未定位原撤回")
	}
	if n := x.f.scalar("SELECT count(*) FROM benefits.closed_request WHERE instance_id=$1", x.f.instance); n != 5 {
		t.Fatalf("封闭数 %d", n)
	}
	want(6)
	// A period-only amendment changes the basis even on the same day.
	update := del(row)
	update["effective"] = planBody{"from": "2027-04-01", "until": "2028-01-01"}
	later := call("POST", ep(person)+"/actions/correct_enrollment", update, "", 200)
	issue(amendRole)
	changed := current()
	if changed["basisChanged"] != true || changed["canCorrect"] != false || changed["canCorrectBoth"] != true {
		t.Fatal("未识别依据变更")
	}
	replace := maps.Clone(reconfirm)
	replace["expected"], replace["enrollmentRevision"], replace["requestId"] = again["revision"], later["revision"], f.NewID()
	personalOnly := maps.Clone(replace)
	delete(personalOnly, "employerAmount")
	submit(post, "correct_cost", personalOnly, 409)
	want(6)
	replace["requestId"] = f.NewID()
	replaced := submit(post, "correct_cost", replace, 200)
	if replaced["previous"] != again["revision"] || current()["basisChanged"] != false {
		t.Fatal("整份更正未采用新依据")
	}
	want(7)
	// The second post is not active on May 1. Its later May deduction is
	// visible for tracing only, never as an active confirmation source.
	trace := newPayCost321(x, person, side.id, "2027-05-12")
	trace.basis.Effective.From = "2027-05-10"
	trace.confirm(12000)
	posts := func(enrollment string) string { return ep(person) + "/" + enrollment + "/posts?day=2027-05-01" }
	readPosts := func() []planBody {
		t.Helper()
		res, err := m.clerk.client.Get(x.f.server.URL + posts(trace.in.Enrollment))
		must(t, err)
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("original post returned %d", res.StatusCode)
		}
		var rows []planBody
		must(t, json.NewDecoder(res.Body).Decode(&rows))
		return rows
	}
	if got := readPosts(); len(got) != 2 || got[0]["assignmentId"] != post || got[1]["assignmentId"] != side.id || got[1]["originalOnly"] != true || got[1]["assignmentSource"] != nil {
		t.Fatal("missing traceable original or original usable as current", got)
	}
	m.revoke(sideEmployment)
	if got := readPosts(); len(got) != 1 || got[0]["assignmentId"] != post {
		t.Fatal("denied original changed current candidates", got)
	}
	// Supply a synthetic M13 basis referencing a missing M04 identity.
	// No change is made to the staffing publications.
	missingPost := newPayCost321(x, person, post, "2027-05-12")
	missingPost.in.Assignment = f.NewID()
	missingPost.basis.ID = missingPost.in.Assignment
	missingPost.confirm(12000)
	if got := call("GET", posts(missingPost.in.Enrollment), nil, "", 404); got["code"] != "ASSIGNMENT_UNAVAILABLE" {
		t.Fatal("missing deduction assignment returned partial candidates", got)
	}
	want(9)

	t.Logf("人 %s 甲 %s 乙 %s 参与 %s 费用 %s 零 %s 120 %s 单位零 %s 140 %s 撤回 %s 申请 %s 再确认 %s", person, post, side.id, row["id"], zero["id"], zero["revision"], first["revision"], same["revision"], last["revision"], removedCost["revision"], request["requestId"], again["revision"])
}
