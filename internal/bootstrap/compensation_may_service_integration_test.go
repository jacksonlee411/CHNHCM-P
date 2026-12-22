//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"
)

func TestMayServicePlanAndAward319(t *testing.T) {
	p := payScopeForPosts(t, true, true)
	admin := p.x.h.b
	operator := *p.queryManager
	operator.account = admin.subject
	historicalPay := operator.role("basepay.history", "enterprise", p.enterprise)
	operator.grant(historicalPay, p.main, "duty", nil)
	sidePayHistory := operator.grant(historicalPay, p.secondary, "duty", nil)
	// Exercise operating-day authorization against the same database clock as
	// X03. A run crossing midnight must retain its current Shanghai assignment.
	p.clock.Clock = nil
	var today, tomorrow string
	must(t, p.admin.QueryRow(p.ctx, `SELECT day::text, (day+1)::text
 FROM (SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date AS day) d`).Scan(&today, &tomorrow))
	// The plan, catalog, responsibility and salary commands use product HTTP
	// routes. The existing fixture seeds the two assignments and salary duties.
	issueFor := func(subject, name, field string, write bool, scope *access.HRServiceSelection, actions ...string) string {
		t.Helper()
		kind, target := "enterprise", p.enterprise
		if scope != nil {
			kind, target = access.HRServiceScopeKind, p.instance
		}
		fields := &access.Definition{Kind: "fields", Name: name, Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		role := p.cmd(p.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions}, NewScope: &access.Definition{Kind: "scope", Name: name, TargetKind: kind, TargetID: target}, NewFields: fields}, 200)["target"].(string)
		return p.cmd(p.root, access.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: subject, Source: "duty", HRService: scope}, 200)["target"].(string)
	}
	issue := func(name, field string, write bool, scope *access.HRServiceSelection, actions ...string) string {
		return issueFor(admin.subject, name, field, write, scope, actions...)
	}
	issue("目录查阅", access.HRServiceCatalogField, false, nil, access.HRServiceCatalogRead)
	issue("目录维护", access.HRServiceCatalogField, true, nil, access.HRServiceCatalogMaintain)
	directory := func(kind, code, name, parent string) access.HRServiceUnit {
		cmd := planBody{"action": "create", "requestId": f.NewID(), "code": code, "name": name, "parentId": parent, "effectiveDate": "1900-01-01"}
		v := admin.call("POST", "/api/v1/hr-management-catalog/"+kind, cmd, "", 200)
		return access.HRServiceUnit{ID: v["id"].(string), SourceVersion: v["sourceVersion"].(string), RecordID: v["recordId"].(string), Revision: v["revision"].(string), Code: code, Name: name}
	}
	east := directory("areas", "MAY-EAST", "华东", "")
	city := directory("subareas", "MAY-SH", "上海", east.ID)
	west := directory("areas", "MAY-WEST", "华西", "")
	otherCity := directory("subareas", "MAY-SH", "上海", west.ID)
	tree := &access.HRServiceSelection{Area: east, IncludeSubareas: true}
	issue("原对象指派移交", access.HRServiceAssignmentField, true, nil, access.HRServiceObjectRegister, access.HRServiceObjectTransfer, access.HRServiceObjectCorrect)
	issue("指派移交到华东", access.HRServiceAssignmentField, true, tree, "hrservice.assign", "hrservice.transfer.in", "hrservice.transfer.out")
	issue("关系归属查阅", access.HRServiceResponsibilityField, false, tree, access.HRServiceRelationshipSourceRead, access.HRServiceRelationshipSourceHistory)
	traceGrant := issue("任职归属查阅", access.HRServiceResponsibilityField, false, tree, access.HRServiceAssignmentSourceRead, access.HRServiceAssignmentSourceHistory)
	const may = "2028-05-01"
	end := "2028-05-31"
	url := "/api/v1/employments/" + p.x.hire["employment"].(string) + "/hr-service"
	assign := func(assignment, op, from, last string, child bool) planBody {
		t.Helper()
		v := admin.call("GET", url+"?assignmentId="+assignment+"&businessAt="+today, nil, "", 200)
		cmd := planBody{"operation": op, "from": from, "objectVersion": v["objectVersion"], "employmentVersion": v["employmentVersion"], "termVersion": v["termVersion"], "areaId": east.ID, "areaRevision": east.Revision, "areaSource": east.SourceVersion}
		if assignment != "" {
			cmd["assignmentId"], cmd["lastDay"] = assignment, last
		}
		if child {
			cmd["subareaId"], cmd["subareaSource"], cmd["subareaRevision"] = city.ID, city.SourceVersion, city.Revision
		}
		return admin.call("POST", url, cmd, f.NewID(), 200)
	}
	// Register an already-effective relationship so current source rights
	// and May's assignment exception refer to different dated originals.
	april := admin.call("POST", payPath(p.secondary), payInput(admin, p.secondary, "2028-04-01", "ADJUST", p.a, "5000"), f.NewID(), 200)["award"].(planBody)
	rows := admin.call("GET", plans210+"/service-choices?dimension=hrServiceSubarea&businessAt="+may+"&q=MAY-SH", nil, "", 200)["items"].([]any)
	if len(rows) != 2 || rows[0].(planBody)["id"] != city.ID || rows[1].(planBody)["id"] != otherCity.ID || rows[0].(planBody)["name"] == rows[1].(planBody)["name"] {
		t.Fatal(rows)
	}
	p.clerk.call("GET", plans210+"/service-choices?dimension=hrServiceSubarea&businessAt="+may, nil, "", 403)
	old := admin.call("GET", plans210+"/"+p.a, nil, "", 200)["record"].(planBody)
	links := component210(old, "BASIC")["rates"].([]any)
	var rate string
	for _, r := range links {
		v := r.(planBody)
		if v["gradeId"] == p.grade {
			rate = v["rateId"].(string)
		}
	}
	choices := []planBody{{"group": "服务与职级", "dimension": "hrServiceArea", "id": east.ID}, {"group": "服务与职级", "dimension": "grade", "id": p.grade}}
	scope := func() planBody { return planBody{"mode": "SELECTED", "choices": choices} }
	allowance := fixed210("MAY-ALLOW", "五月任职津贴", "300", "MONTH")
	in := newPlan210("MAY-319", scope(), sourceRow210(p.grade, planBody{"objectId": rate}, "MONTH"), allowance)
	in["effectiveDate"] = may
	receipt := admin.call("POST", plans210, in, f.NewID(), 200)
	plan := receipt["objectId"].(string)
	observe := func(main, side bool) string {
		t.Helper()
		record := admin.call("GET", plans210+"/"+plan+"/on-date?businessAt="+may, nil, "", 200)["record"].(planBody)
		version := record["scope"].(planBody)["version"].(string)
		for _, row := range []struct {
			term string
			want bool
		}{{p.main, main}, {p.secondary, side}} {
			v := admin.call("GET", payPath(row.term)+"/context?businessAt="+may+"&action=ADJUST&planId="+plan, nil, "", 200)
			b, ok := v["selectedBasis"].(planBody)
			if ok != row.want || ok && b["scopeVersion"] != version {
				t.Fatal("同任期资格", row.term, row.want, v)
			}
			t.Logf("条件 %s 任期 %s 合格 %t", version, row.term, ok)
		}
		return version
	}
	missing := admin.call("GET", payPath(p.secondary)+"/context?businessAt="+may+"&action=ADJUST&planId="+plan, nil, "", 200)
	message, _ := missing["message"].(string)
	if missing["selectedBasis"] != nil || !strings.Contains(message, "待补") {
		t.Fatal("未登记归属时应提示待补", missing)
	}
	assign("", "assign", "2026-12-01", "", false)
	assign(p.secondary, "transfer", "2027-04-01", "2027-04-30", true)
	exception := assign(p.secondary, "transfer", may, end, true)
	v1 := observe(false, false)
	choices = append(choices, planBody{"group": "服务与职级", "dimension": "hrServiceSubarea", "id": city.ID})
	correct := func() {
		t.Helper()
		receipt = admin.call("POST", plans210+"/"+plan, command210("CORRECT", receipt, "", planBody{"scope": scope()}), f.NewID(), 200)
	}
	correct()
	saved := admin.call("GET", plans210+"/"+plan+"/on-date?businessAt="+may, nil, "", 200)["record"].(planBody)["scope"].(planBody)["members"].([]any)
	childLabel := ""
	for _, row := range saved {
		v := row.(planBody)
		if v["id"] == city.ID {
			childLabel = v["name"].(string)
		}
	}
	if !strings.Contains(childLabel, east.Code) || !strings.Contains(childLabel, city.Name) {
		t.Fatal("保存的子范围缺少父范围", saved)
	}
	v2 := observe(false, true)
	allowURL := "/api/v1/compensation/assignments/" + p.secondary + "/allowances"
	opts := admin.call("GET", allowURL+"?businessAt="+may, nil, "", 200)["choices"].([]any)
	var option planBody
	for _, item := range opts {
		v := item.(planBody)
		if v["planId"] == plan {
			option = v
			break
		}
	}
	if option == nil || len(option["payers"].([]any)) != 1 || option["payers"].([]any)[0].(planBody)["id"] != p.secondary {
		t.Fatal("上海兼岗的津贴及发薪任职", opts)
	}
	acmd := planBody{"planId": plan, "componentId": allowance["id"], "planRevision": option["planRevision"], "payAssignment": p.secondary, "from": may, "mode": "FOLLOW"}
	akey := f.NewID()
	av := admin.call("POST", allowURL, acmd, akey, 200)
	allowanceOriginal := "/api/v1/compensation/allowances/" + av["allowanceId"].(string) + "/revisions/" + av["revision"].(string)
	checkAllowanceSource := func(want bool) {
		t.Helper()
		v := admin.call("GET", allowanceOriginal, nil, "", 200)
		a, present := v["hrService"].(planBody)
		if present != want || present && (a["assignmentId"] != p.secondary || a["revision"] != exception["revision"] || a["subareaName"] != city.Name || a["subareaRevision"] != city.Revision) {
			t.Fatal("待遇未按现权读回原发薪兼岗所用的上海归属", v)
		}
	}
	checkAllowanceSource(true)
	if r := admin.call("POST", allowURL, acmd, akey, 200); !reflect.DeepEqual(r, av) || av["hrService"].(planBody)["revision"] != exception["revision"] {
		t.Fatal("首次核给和同号重送均应按现权返回同一份原件", av, r)
	}
	if n := p.scalar("SELECT count(*) FROM compensation.allowance_hr_service_subject WHERE allowance_revision=$1 AND assignment_id=$2 AND subarea_revision=$3 AND revision=$4", av["revision"], p.secondary, city.Revision, exception["revision"]); n != 1 {
		t.Fatal("未冻结发薪任职的上海归属", n)
	}
	p.cmd(p.root, access.ManagementCommand{Operation: "grant.revoke", Subject: admin.subject, ID: sidePayHistory, Revision: 1}, 200)
	p.today("2028-05-15")
	checkBackdatedAllowance(t, p, allowURL, acmd, av)
	p.clock.Clock = nil
	operator.grant(historicalPay, p.secondary, "duty", nil)
	child := &access.HRServiceSelection{Area: east, Subarea: &city}
	grant := func(action, field string, write bool) string {
		return issueFor(p.account, "上海兼岗"+action, field, write, child, action)
	}
	award := checkServiceSalary319(t, p, may, plan, grant, func() {
		assign(p.secondary, "transfer", today, tomorrow, true)
	})
	checkServicePayroll319(t, p, plan, allowance["id"].(string), april, award)
	staleInput := payInput(admin, p.secondary, "2028-05-02", "ADJUST", plan, "5500")
	choices = append(choices, planBody{"dimension": "hrServiceSubarea", "id": city.ID, "exclude": true}, planBody{"group": "另一允许组", "dimension": "grade", "id": p.grade})
	correct()
	v3 := observe(false, false)
	var allowanceIssue string
	must(t, p.admin.QueryRow(p.ctx, `SELECT compensation.allowance_delivery_event(o)->'parts'->0->>'issue'
        FROM compensation.allowance_outbox o WHERE source_id=$1 ORDER BY version DESC LIMIT 1`, av["allowanceId"]).Scan(&allowanceIssue))
	if allowanceIssue == "" {
		t.Fatal("排除上海后津贴重计仍列为可用")
	}
	if v1 == v2 || v2 == v3 || v1 == v3 {
		t.Fatal("条件版本必须独立", v1, v2, v3)
	}
	stale := f.NewID()
	failure := admin.call("POST", payPath(p.secondary), staleInput, stale, 422)
	if failure["message"] != "该计划在生效日无法用于本任期的基本工资" {
		t.Fatal("未按失效计划拒绝原候选", failure)
	}
	if _, n := p.count(p.secondary, stale); n != 0 {
		t.Fatal("失效候选留下回执")
	}
	original := func(r planBody) planBody {
		return admin.call("GET", "/api/v1/compensation/awards/"+r["awardId"].(string)+"/revisions/"+r["revision"].(string), nil, "", 200)
	}
	mayAward := original(award)
	basis := mayAward["basis"].(planBody)
	source := basis["hrService"].(planBody)
	if source["revision"] != exception["revision"] || source["subareaRevision"] != city.Revision || source["until"] != "2028-06-01" || source["sourceKind"] != "assignment" || basis["scopeVersion"] != v2 || mayAward["amount"] != "5500.00" {
		t.Fatal(mayAward)
	}
	if v := original(april); v["amount"] != "5000.00" || v["basis"].(planBody)["hrService"] != nil {
		t.Fatal(v)
	}
	timeline := payPath(p.secondary) + "?selectedAwardId=" + award["awardId"].(string)
	periods := admin.call("GET", timeline, nil, "", 200)["policyPeriods"].([]any)
	if len(periods) < 2 || periods[0].(planBody)["endInclusive"] != "2028-05-31" {
		t.Fatal("未反映任期例外的终点", periods)
	}
	operator.duty(operator.dutyRole("五月核定更正", "correct"), scopeOf(p.operations, "", plan), false)
	cmd := planBody{"action": "CORRECT", "effectiveDate": may, "awardId": award["awardId"], "expectedRevision": award["revision"], "expectedVersion": admin.call("GET", timeline, nil, "", 200)["version"], "reason": "补记原决定说明", "note": "核对原采用"}
	amended := admin.call("POST", payPath(p.secondary), cmd, f.NewID(), 200)["award"].(planBody)
	amendedBasis := original(amended)["basis"].(planBody)
	amendedService, ok := amendedBasis["hrService"].(planBody)
	if !ok || amendedBasis["scopeVersion"] != v2 || amendedService["revision"] != exception["revision"] {
		t.Fatal("说明更正替换了原采用", amendedBasis)
	}
	p.cmd(p.root, access.ManagementCommand{Operation: "grant.revoke", Subject: admin.subject, ID: traceGrant, Revision: 1}, 200)
	if periods = admin.call("GET", timeline, nil, "", 200)["policyPeriods"].([]any); len(periods) != 0 {
		t.Fatal("撤归属读权后暴露了归属变动日", periods)
	}
	if v := original(award); v["amount"] != "5500.00" || v["basis"].(planBody)["hrService"] != nil {
		t.Fatal("撤归属读权后应只裁去归属原件", v)
	}
	issue("再次查阅任职现归属", access.HRServiceResponsibilityField, false, tree, access.HRServiceAssignmentSourceRead)
	historyGrant := issue("再次查阅任职归属历史", access.HRServiceResponsibilityField, false, tree, access.HRServiceAssignmentSourceHistory)
	suzhou := directory("subareas", "MAY-SZ", "苏州", east.ID)
	checkMayBonusService(t, p, city, suzhou, func() {
		view := admin.call("GET", url+"?assignmentId="+p.secondary+"&businessAt="+today, nil, "", 200)
		change := planBody{"operation": "correct", "assignmentId": p.secondary, "from": may, "lastDay": end, "recordId": exception["recordId"], "originalRevision": exception["revision"],
			"objectVersion": view["objectVersion"], "employmentVersion": view["employmentVersion"], "termVersion": view["termVersion"], "areaId": east.ID, "areaSource": east.SourceVersion, "areaRevision": east.Revision,
			"subareaId": suzhou.ID, "subareaSource": suzhou.SourceVersion, "subareaRevision": suzhou.Revision}
		admin.call("POST", url, change, f.NewID(), 200)
		checkAllowanceSource(true)
	}, func(allow bool) {
		if allow {
			historyGrant = issue("本任职历史读回", access.HRServiceResponsibilityField, false, tree, access.HRServiceAssignmentSourceHistory)
			return
		}
		p.cmd(p.root, access.ManagementCommand{Operation: "grant.revoke", Subject: admin.subject, ID: historyGrant, Revision: 1}, 200)
		checkAllowanceSource(false)
	})
}

// Run both payroll periods on the very assignment, awards and plan versions
// exercised above. Each delivery must retain one adoption and one BASIC line.
func checkServicePayroll319(t *testing.T, p *payScopeScenario, mayPlan, allowanceID string, april, may planBody) {
	t.Helper()
	x := payrollCase{t: t, f: p.x.h.f, b: p.x.h.b, id: p.secondary, term: payrollAPI + "/assignments/" + p.secondary, sample: p.x}
	for _, plan := range []string{p.a, mayPlan} {
		record := x.b.call("GET", plans210+"/"+plan+"/on-date?businessAt=2028-05-01", nil, "", 200)["record"].(planBody)
		component := component210(record, "BASIC")["id"]
		x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component, "purpose": "BASE_PAY", "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "item": "BASIC", "expectedRevision": ""}, f.NewID(), 200)
	}
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": allowanceID, "purpose": "RECURRING_ALLOWANCE", "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "item": "ALLOWANCE", "expectedRevision": ""}, f.NewID(), 200)
	x.recover()
	for _, want := range []struct {
		month, amount string
		days          int
		award         planBody
	}{{"2028-04", "5000.00", 20, april}, {"2028-05", "5500.00", 23, may}} {
		period := x.period(want.month, "WEEKDAYS")
		source := x.source(want.award)
		claim := planBody{"deliveryId": source["deliveryId"], "version": source["version"]}
		for range 2 {
			x.b.call("POST", x.term+"/receive", claim, "", 200)
		}
		adoption, ok := x.source(want.award)["adoptionId"].(string)
		if !ok || adoption == "" || adoption != source["adoptionId"] {
			t.Fatalf("%s 重收未沿用同一采用", want.month)
		}
		trial := x.run(period, f.NewID())
		stored := x.b.call("GET", payrollAPI+"/trials/"+trial["id"].(string), nil, "", 200)
		if stored["calendar"].(planBody)["denominator"] != float64(want.days) {
			t.Fatalf("%s 工资期天数不符", want.month)
		}
		var basic int
		for index, raw := range stored["lines"].([]any) {
			line := raw.(planBody)
			if line["mapping"].(planBody)["item"] != "BASIC" {
				continue
			}
			basic++
			if line["amount"] != want.amount || line["covered"] != float64(want.days) || line["revision"] != want.award["revision"] || line["awardId"] != want.award["awardId"] || line["deliveryId"] != source["deliveryId"] || line["adoptionId"] != adoption {
				t.Fatalf("%s 工资原行与当期核定不符 %+v", want.month, line)
			}
			var adoptions, lines int
			must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT
				(SELECT count(*) FROM payroll.adoption WHERE instance_id=$1 AND source_id=$2 AND version=$3),
				(SELECT count(*) FROM payroll.trial_earning_line WHERE instance_id=$1 AND trial_id=$5 AND position1=$6 AND revision=$7 AND adoption_id=$4)`,
				x.f.instance, x.id, int64(source["version"].(float64)), adoption, trial["id"], index+1, want.award["revision"]).Scan(&adoptions, &lines))
			if adoptions != 1 || lines != 1 {
				t.Fatalf("%s 采用 %d 份，原行 %d 行", want.month, adoptions, lines)
			}
			t.Logf("%s BASIC %s，%d/%d 天，任期 %s，核定 %s，修订 %s，下发 %s，唯一采用 %s，工资原行 %s/%d", want.month, want.amount, want.days, want.days, x.id, line["awardId"], line["revision"], line["deliveryId"], adoption, trial["id"], index+1)
		}
		if basic != 1 {
			t.Fatalf("%s 应有一行 BASIC，实际 %d", want.month, basic)
		}
	}
}

// The service clerk keeps plan-source rights but loses the original named employment and salary grants.
func checkServiceSalary319(t *testing.T, p *payScopeScenario, day, plan string, grant func(string, string, bool) string, activate func()) planBody {
	t.Helper()
	clerk := p.clerk
	path := payPath(p.secondary)
	const partDay = "2028-03-01"
	directed := p.duty(p.role, scopeOf(p.operations, "", p.a), false)
	if v := clerk.call("GET", path+"/context?businessAt="+partDay+"&action=ADJUST&planId="+p.a, nil, "", 200); v["canSetFullTimeFactor"] != true {
		t.Fatal("原职责应可办理部分工时核定", v)
	}
	partInput := payInput(clerk, p.secondary, partDay, "ADJUST", p.a, "8000.25")
	partInput["fullTimeFactor"] = "0.58"
	partKey := f.NewID()
	part := clerk.call("POST", path, partInput, partKey, 200)["award"].(planBody)
	if part["amount"] != "4640.15" || part["fullTimeAmount"] != "8000.25" || part["fullTimeFactor"] != "0.58" {
		t.Fatal("原任期经办权下的部分工时原核定", part)
	}
	p.revoke(directed)
	if legacy := p.clerk.call("GET", payPath(p.secondary), nil, "", 200); legacy["canReadAllowances"] != true {
		t.Fatal("原指定经办人未获得待遇查阅入口", legacy)
	}
	p.revoke(p.mainReadGrant)
	p.revoke(p.secondaryReadGrant)
	p.revoke(p.secondaryEmploymentGrant)
	p.revoke(p.wangGrant)
	available := func(term string, want bool) {
		t.Helper()
		got := clerk.call("GET", payPath(term)+"/access?businessAt="+day, nil, "", 200)["available"]
		if got != want {
			t.Fatalf("任期 %s 的基本工资可见性 %v，期望 %t", term, got, want)
		}
	}
	grant(access.HRServiceAssignmentRead, "arrangement", false)
	amountGrant := grant(access.HRServicePayRead, "amount", false)
	available(p.secondary, false) // The May assignment is already Shanghai, today is still East.
	activate()
	available(p.secondary, true)
	checkServiceDay326(t, p, day)
	available(p.main, false)
	clerk.call("GET", payPath(p.main)+"/context?businessAt="+day, nil, "", 404)
	partialViews := []planBody{
		clerk.call("GET", path+"?selectedAwardId="+part["awardId"].(string), nil, "", 200)["current"].(planBody),
		clerk.call("GET", path+"/context?businessAt="+partDay, nil, "", 200)["current"].(planBody),
		clerk.passiveReceipt326("/api/v1/compensation/award-receipts/" + partKey)["award"].(planBody),
	}
	for _, v := range partialViews {
		if v["amount"] != "4640.15" || v["fullTimeAmount"] != nil || v["fullTimeFactor"] != nil {
			t.Fatal("服务金额职责仅能查回折算后的个人工资", v)
		}
	}
	context := path + "/context?businessAt=" + day + "&action=ADJUST&planId=" + plan
	inspect := func(wantCandidates int) planBody {
		t.Helper()
		v := clerk.call("GET", context, nil, "", 200)
		if v["canSetFullTimeFactor"] != false || v["current"].(planBody)["amount"] != "5000.00" || v["candidateCount"] != float64(wantCandidates) {
			t.Fatal("四月原额或五月候选异常", v)
		}
		return v
	}
	v := inspect(0)
	original := v["current"].(planBody)
	timeline := clerk.call("GET", path+"?selectedAwardId="+original["awardId"].(string), nil, "", 200)
	if timeline["current"].(planBody)["amount"] != "5000.00" || timeline["canReadAllowances"] != false {
		t.Fatal("正常工资页面未返回所选任职的四月金额", timeline)
	}
	clerk.call("GET", "/api/v1/compensation/awards/"+original["awardId"].(string)+"/revisions/"+original["revision"].(string), nil, "", 404)
	clerk.call("GET", "/api/v1/compensation/assignments/"+p.secondary+"/allowances?businessAt="+day, nil, "", 404)
	grant(access.HRServicePayMaintain, "amount", true)
	inspect(0)
	duty := p.duty(p.role, scopeOf(p.operations, "", plan), false)
	if v := inspect(1); v["selectedBasis"].(planBody)["planId"] != plan {
		t.Fatal("未返回获准采用的那一份计划", v)
	}
	input := payInput(clerk, p.secondary, day, "ADJUST", plan, "5500")
	before := p.salaryFacts(p.secondary)
	reject := func(status int) {
		t.Helper()
		key := f.NewID()
		clerk.call("POST", path, input, key, status)
		if _, n := p.count(p.secondary, key); n != 0 || before != p.salaryFacts(p.secondary) {
			t.Fatal("拒绝调薪后仍有成功回执或原件变动")
		}
	}
	input["fullTimeFactor"] = "0.50"
	reject(403)
	delete(input, "fullTimeFactor")
	p.revoke(duty)
	reject(403)
	p.duty(p.role, scopeOf(p.operations, "", plan), false)
	p.revoke(amountGrant)
	available(p.secondary, false)
	reject(404)
	grant(access.HRServicePayRead, "amount", false)
	available(p.secondary, true)
	key := f.NewID()
	result := clerk.call("POST", path, input, key, 200)["award"].(planBody)
	retry := clerk.call("POST", path, input, key, 200)["award"].(planBody)
	if _, receipts := p.count(p.secondary, key); receipts != 1 || retry["revision"] != result["revision"] {
		t.Fatal("成功回执或同键重送的修订错误", receipts, retry)
	}
	if result["amount"] != "5500.00" || result["assignmentId"] != p.secondary {
		t.Fatal("上海兼岗的调薪回执", result)
	}
	t.Logf("办理日上海兼岗 %s，五月计划 %s，读四月原额 5000.00；缺计划、撤金额读权均零写入；获准调薪 %s 元，核定修订 %s，同键重送一份回执", p.secondary, plan, result["amount"], result["revision"])
	return result
}

// The current reader sees the decision effective on the selected business day
// even if the operator entered a correction for an earlier period afterwards.
func checkBackdatedAllowance(t *testing.T, p *payScopeScenario, path string, command, first planBody) {
	t.Helper()
	admin := p.x.h.b
	change := maps.Clone(command)
	change["allowanceId"], change["expectedVersion"] = first["allowanceId"], first["revision"]
	change["from"], change["mode"], change["amount"] = "2028-05-10", "FIXED", "330"
	key := f.NewID()
	current := admin.call("POST", path, change, key, 200)
	backdated := maps.Clone(change)
	backdated["from"], backdated["amount"], backdated["expectedVersion"] = "2028-05-02", "300", current["revision"]
	olderKey := f.NewID()
	admin.call("POST", path, backdated, olderKey, 200)
	admin.call("POST", path, backdated, olderKey, 404)
	replay := admin.call("POST", path, change, key, 200)
	if !reflect.DeepEqual(current, replay) || replay["hrService"] != nil {
		t.Fatal("现行回执应可重送，归属原件仍须历史权", replay)
	}
	records := admin.call("GET", path+"?businessAt=2028-05-15", nil, "", 200)["records"].([]any)
	if len(records) != 1 {
		t.Fatal("同一现行津贴应只有一笔", records)
	}
	visible := records[0].(planBody)
	if visible["revision"] != current["revision"] || visible["quote"].(planBody)["amount"] != "330.00" {
		t.Fatal("补录前段后应按生效日显示金额", visible)
	}
	editVersion, ok := visible["editVersion"].(string)
	if !ok || editVersion == "" || editVersion == visible["revision"] {
		t.Fatal("获权办理人需要独立于显示修订的待遇版本", visible)
	}
	next := maps.Clone(change)
	next["from"], next["amount"], next["expectedVersion"] = "2028-05-20", "350", editVersion
	saved := admin.call("POST", path, next, f.NewID(), 200)
	if saved["quote"].(planBody)["amount"] != "350.00" {
		t.Fatal("从当前行继续核给后段未保存", saved)
	}
	next["from"] = "2028-05-25"
	admin.call("POST", path, next, f.NewID(), 409)
}

// Only the May month end falls within the side assignment's Shanghai exception.
func checkMayBonusService(t *testing.T, p *payScopeScenario, city, suzhou access.HRServiceUnit, replaceService func(), allowHistory func(bool)) {
	t.Helper()
	admin := p.x.h.b
	const day = "2028-05-02"
	rate := admin.call("POST", rates210, planBody{"action": "CREATE", "gradeId": p.grade, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "effectiveDate": day, "changes": planBody{"form": "FIXED", "amount": "120000"}}, f.NewID(), 200)
	base := sourceRow210(p.grade, rate, "YEAR")
	bonus := target210(base["id"].(string), "12", "YEAR")
	rule := planBody{"mode": "SELECTED", "choices": []planBody{{"dimension": "hrServiceSubarea", "id": city.ID, "group": "华东兼岗"}, {"dimension": "hrServiceSubarea", "id": suzhou.ID, "group": "华东兼岗"}}}
	in := newPlan210("MAY-ANNUAL-319", rule, base, bonus)
	in["effectiveDate"] = day
	plan := admin.call("POST", plans210, in, f.NewID(), 200)["objectId"].(string)
	award := payInput(admin, p.secondary, day, "ADJUST", plan, "")
	delete(award, "amount")
	admin.call("POST", payPath(p.secondary), award, f.NewID(), 200)
	policy := planBody{"name": "上海年度奖", "capCents": 2000000, "planId": plan, "componentId": bonus["id"], "periodFrom": "2027-06-01", "periodThrough": "2028-05-31", "censusDate": day, "qualificationDate": day, "targetDate": day, "effectiveDate": "2028-06-01", "openDate": "1900-01-01", "closeDate": "9999-12-31", "synthetic": true}
	cycle := admin.call("POST", bonusPath, planBody{"action": "CREATE", "policy": policy}, f.NewID(), 200)["cycleId"].(string)
	path := bonusPath + "/" + cycle
	lines := admin.call("GET", path, nil, "", 200)["lines"].([]any)
	if len(lines) != 1 {
		t.Fatal("年度奖参评人", lines)
	}
	line := lines[0].(planBody)
	preview := admin.call("POST", path+"/preview", planBody{"action": "FREEZE", "personId": line["personId"], "expectedRoster": 1, "lineId": line["id"], "coefficient": "1", "performanceRef": "合成样本"}, f.NewID(), 200)
	if preview["assignmentId"] != p.secondary || preview["serviceMonths"] != 1.0 || preview["uncappedCents"] != 120000.0 {
		t.Fatal("上海兼岗仅五月月末合格，120000×12%÷12=1200元", preview)
	}
	// November has two unregistered terms, while April contributes a definite service month.
	priorPolicy := maps.Clone(policy)
	priorPolicy["name"], priorPolicy["periodFrom"], priorPolicy["periodThrough"] = "往年服务期核对", "2026-11-01", "2027-10-31"
	priorCycle := admin.call("POST", bonusPath, planBody{"action": "CREATE", "policy": priorPolicy}, f.NewID(), 200)["cycleId"].(string)
	priorPath := bonusPath + "/" + priorCycle
	prior := admin.call("GET", priorPath, nil, "", 200)["lines"].([]any)[0].(planBody)
	assess := planBody{"action": "FREEZE", "personId": prior["personId"], "expectedRoster": 1, "lineId": prior["id"], "coefficient": "1", "performanceRef": "合成样本"}
	incomplete := admin.call("POST", priorPath+"/preview", assess, f.NewID(), 200)
	if incomplete["issue"] != "待补月末任职适用条件，服务月数尚未确定" || incomplete["serviceMonths"] != 1.0 || incomplete["suggestedCents"] != 0.0 {
		t.Fatalf("一个已知合格月、一个待补月，不能形成建议额：%v", incomplete)
	}
	if missing := p.scalar("SELECT count(*) FROM compensation.bonus_roster_hr_service_source WHERE line_id=$1 AND business_day='2026-11-30' AND source_kind='unregistered'", prior["id"]); missing != 2 {
		t.Fatalf("十一月待补任期数 %d", missing)
	}
	assess["preview"] = incomplete
	held := admin.call("POST", priorPath, assess, f.NewID(), 200)
	admin.call("POST", priorPath, planBody{"action": "FUND", "amountCents": 1000000, "reference": "独立预算"}, f.NewID(), 200)
	key := f.NewID()
	blocked := admin.call("POST", priorPath, planBody{"action": "RESERVE", "lineId": prior["id"], "expectedRoster": held["rosterVersion"], "amountCents": 120000}, key, 422)
	if blocked["message"] != incomplete["issue"] || p.scalar("SELECT count(*) FROM compensation.bonus_receipt WHERE request_id=$1", key) != 0 {
		t.Fatal("服务月待补时应拒绝预占且不留成功回执", blocked)
	}
	token, ok := preview["serviceBasisToken"].(string)
	if !ok || token == "" || p.scalar("SELECT count(*) FROM compensation.bonus_roster_hr_service_source WHERE line_id=$1 AND version=1 AND subarea_revision=$2", line["id"], city.Revision) != 2 {
		t.Fatal("名单未保存资格日、月末两份上海原件", preview)
	}
	cmd := planBody{"action": "FREEZE", "personId": line["personId"], "expectedRoster": 1, "lineId": line["id"], "coefficient": "1", "performanceRef": "合成样本", "preview": preview}
	replaceService()
	allowHistory(false)
	staleLine := admin.call("GET", path, nil, "", 200)["lines"].([]any)[0].(planBody)
	if staleLine["basis"].(planBody)["hrServiceSources"] != nil {
		t.Fatal("仅有当前归属读权时泄露了尚未替换的上海旧原件", staleLine)
	}
	currentPreview := admin.call("POST", path+"/preview", cmd, f.NewID(), 200)
	if len(currentPreview["hrServiceSources"].([]any)) == 0 {
		t.Fatal("仅有当前读权时应可查未来核对日的当前归属")
	}
	allowHistory(true)
	failed := admin.call("POST", path, cmd, f.NewID(), 409)
	if failed["code"] != "BONUS_PREVIEW_CHANGED" {
		t.Fatal("陈旧预览应被拒绝", failed)
	}
	fresh := admin.call("POST", path+"/preview", cmd, f.NewID(), 200)
	if fresh["serviceBasisToken"] == token || fresh["uncappedCents"] != preview["uncappedCents"] || fresh["serviceMonths"] != preview["serviceMonths"] {
		t.Fatal("同组内改归属应保留金额并标出新的原件", fresh)
	}
	cmd["preview"] = fresh
	admin.call("POST", path, cmd, f.NewID(), 200)
	for i, rev := range []string{city.Revision, suzhou.Revision} {
		if p.scalar("SELECT count(*) FROM compensation.bonus_roster_hr_service_source WHERE line_id=$1 AND version=$2 AND subarea_revision=$3", line["id"], i+1, rev) != 2 {
			t.Fatal("原版与后继名单应按各自采用查回", i+1, rev)
		}
	}
	historyURL := path + "/lines/" + line["id"].(string) + "/history"
	histories := func() []planBody {
		t.Helper()
		resp, err := admin.client.Get(p.server.URL + historyURL)
		must(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("名单历史返回 %d", resp.StatusCode)
		}
		var out []planBody
		must(t, json.NewDecoder(resp.Body).Decode(&out))
		return out
	}
	versions := histories()
	if len(versions) != 2 {
		t.Fatal("名单历史版本", versions)
	}
	for i, area := range []access.HRServiceUnit{city, suzhou} {
		matches := 0
		for _, raw := range versions[i]["hrServiceSources"].([]any) {
			v := raw.(planBody)
			fact := v["fact"].(planBody)
			if fact["subareaId"] == area.ID && fact["subareaRevision"] == area.Revision && fact["subareaName"] == area.Name {
				matches++
			}
		}
		if matches != 2 {
			t.Fatal("名单历史未显示各自采用的子范围及资格日、月末原件", i+1, versions[i])
		}
	}
	allowHistory(false)
	for _, v := range histories() {
		if v["hrServiceSources"] != nil {
			t.Fatal("撤回归属读权后历史仍暴露归属原件", v)
		}
	}

}

func TestMayServiceUpgradeFrom120(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00120" })))
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("五月程序接入了旧账本")
	}
	instance, assignment, award, revision, actor := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	_, err := pool.Exec(ctx, `SELECT compensation.insert_award_adoption($1,$2,$3,$4,'2028-04-01',5000,NULL,'FIRST','四月核定','',$5,
      '{"currency":"CNY","frequency":"MONTH","unit":"PER_MONTH","precision":2,"businessAt":"2028-04-01"}'::jsonb)`, instance, assignment, award, revision, actor)
	must(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO compensation.award_period(instance_id,assignment_id,award_id,revision,start_date) VALUES($1,$2,$3,$4,'2028-04-01')`, instance, assignment, award, revision)
	must(t, err)
	const fingerprint = `SELECT to_jsonb(r)::text,compensation.award_adoption(r)::text,r.xmin::text FROM compensation.award_revision r WHERE revision=$1`
	snapshot := func() (v [3]string) {
		t.Helper()
		must(t, pool.QueryRow(ctx, fingerprint, revision).Scan(&v[0], &v[1], &v[2]))
		return
	}
	before := snapshot()
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	}
	// Hiding a migration in the ledger must not admit its installed layout.
	// Append and remove just the synthetic ledger event in this disposable DB.
	for _, version := range []int{115, 118, 121, 122, 123, 124, 125} {
		var eventID int64
		must(t, pool.QueryRow(ctx, "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES($1,false) RETURNING id", version).Scan(&eventID))
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil || bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
			t.Fatalf("缺少 %05d 时仍接受带下游结构的账本", version)
		}
		_, err := pool.Exec(ctx, "DELETE FROM public.goose_db_version WHERE id=$1", eventID)
		must(t, err)
	}
	// A different overload must not stand in for the function used by award reads.
	_, err = pool.Exec(ctx, "CREATE FUNCTION compensation.award_hr_service_original(integer) RETURNS jsonb LANGUAGE sql AS 'SELECT NULL::jsonb'")
	must(t, err)
	for _, guard := range []struct{ disable, restore string }{
		{"ALTER FUNCTION compensation.award_hr_service_original(compensation.award_revision) RENAME TO previous_award_original", "ALTER FUNCTION compensation.previous_award_original(compensation.award_revision) RENAME TO award_hr_service_original"},
		{"ALTER FUNCTION compensation.bonus_roster_basis(compensation.bonus_roster) RENAME TO missing_basis", "ALTER FUNCTION compensation.missing_basis(compensation.bonus_roster) RENAME TO bonus_roster_basis"},
		{"ALTER FUNCTION compensation.bonus_roster_fields(compensation.bonus_roster) RENAME TO missing_fields", "ALTER FUNCTION compensation.missing_fields(compensation.bonus_roster) RENAME TO bonus_roster_fields"},
		{"ALTER TABLE compensation.bonus_roster_hr_service DISABLE TRIGGER immutable_bonus_hr_service", "ALTER TABLE compensation.bonus_roster_hr_service ENABLE TRIGGER immutable_bonus_hr_service"},
		{"ALTER TABLE compensation.bonus_roster_hr_service_source DISABLE TRIGGER immutable_bonus_hr_service_source", "ALTER TABLE compensation.bonus_roster_hr_service_source ENABLE TRIGGER immutable_bonus_hr_service_source"},
	} {
		_, err := pool.Exec(ctx, guard.disable)
		must(t, err)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil || bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
			t.Fatalf("奖金原件保护缺失后仍接受当前库：%s", guard.disable)
		}
		_, err = pool.Exec(ctx, guard.restore)
		must(t, err)
	}
	_, err = pool.Exec(ctx, "DROP FUNCTION compensation.award_hr_service_original(integer)")
	must(t, err)
	// Each alternate definition is a real PostgreSQL trigger that differs from the released contract.
	for _, variant := range []string{
		"BEFORE UPDATE OR DELETE ON compensation.award_hr_service_adoption FOR EACH ROW WHEN (true) EXECUTE FUNCTION compensation.immutable_fact()",
		"BEFORE UPDATE OF instance_id OR DELETE ON compensation.award_hr_service_adoption FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact()",
		"BEFORE UPDATE OR DELETE ON compensation.award_hr_service_adoption FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()",
	} {
		_, err = pool.Exec(ctx, "CREATE OR REPLACE TRIGGER immutable_award_hr_service "+variant)
		must(t, err)
		if bootstrap.CheckCurrentStorage(ctx, pool) == nil || bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
			t.Fatal("storage admitted a different award trigger definition", variant)
		}
	}
	_, err = pool.Exec(ctx, "CREATE OR REPLACE TRIGGER immutable_award_hr_service BEFORE UPDATE OR DELETE ON compensation.award_hr_service_adoption FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact()")
	must(t, err)
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	var kept bool
	must(t, pool.QueryRow(ctx, `SELECT r.amount=5000 AND p.start_date='2028-04-01' AND compensation.award_hr_service_original(r) IS NULL
      FROM compensation.award_revision r JOIN compensation.award_period p USING(instance_id,assignment_id,award_id,revision) WHERE r.revision=$1`, revision).Scan(&kept))
	if !kept || before != snapshot() {
		t.Fatal("升级改动了四月原行或为旧核定补写了服务来源")
	}
}
