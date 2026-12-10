//go:build integration

package bootstrap_test

import (
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Both plans contain two rate links. Only one of those rates and grades is assigned.
func TestCompensationPaySourceConsumer319(t *testing.T) {
	p := payScopeWithSources(t, false)
	const day = "2026-12-17"
	p.today(day)
	admin, clerk := p.x.h.b, p.clerk
	get := func(path string, status int) planBody { t.Helper(); return clerk.call("GET", path, nil, "", status) }
	issue := func(subject, kind, id, action string, fields ...string) string {
		t.Helper()
		name := action + " " + fields[0]
		role := p.cmd(p.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: name, Actions: []string{action}},
			NewScope:  &access.Definition{Kind: "scope", Name: name, TargetKind: kind, TargetID: id},
			NewFields: &access.Definition{Kind: "fields", Name: name, Read: fields}}, 200)["target"].(string)
		return p.cmd(p.root, access.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: subject, Source: "duty"}, 200)["target"].(string)
	}
	grant := func(kind, id, action string, fields ...string) string {
		return issue(p.account, kind, id, action, fields...)
	}
	revoke := func(id string) {
		t.Helper()
		p.cmd(p.root, access.ManagementCommand{Operation: "grant.revoke", Subject: p.account, ID: id, Revision: 1}, 200)
	}
	planPath := plans210 + "/" + p.a
	adminPlan := admin.call("GET", planPath, nil, "", 200)
	links := component210(adminPlan["record"].(planBody), "BASIC")["rates"].([]any)
	var rate, other string
	for _, v := range links {
		link := v.(planBody)
		if link["gradeId"] == p.grade {
			rate = link["rateId"].(string)
		} else {
			other = link["rateId"].(string)
		}
	}
	if rate == "" || other == "" {
		t.Fatal("测试计划的两条职级薪标引用不完整")
	}
	get(plans210, 404)
	planGrant := grant("compplan", p.a, "compplan.read", "code", "components", "scope", "rates")
	nameGrade := grant("grade", p.grade, "grade.read", "name")
	rateGrant := grant("graderate", rate, "graderate.read", "minimum", "maximum")
	checkTotal := func(path string, want float64) {
		t.Helper()
		if got := get(path, 200)["total"]; got != want {
			t.Fatalf("%s 返回 %v，期望 %v", path, got, want)
		}
	}
	checkTotal(plans210, 1)
	checkTotal(plans210+"?q=制度", 0)
	checkTotal(rates210, 1)
	get(plans210+"/"+p.b, 404)
	get(rates210+"/"+other, 404)
	get(planPath+"/on-date?businessAt="+day, 403)
	get(rates210+"/"+rate+"/on-date?businessAt="+day, 403)
	if n := get(planPath+"/navigation?direction=current", 200); n["count"] != float64(1) || n["nextId"] != nil || n["previousId"] != nil {
		t.Fatal(n)
	}
	detail := get(planPath, 200)
	rec := detail["record"].(planBody)
	allowed := component210(rec, "BASIC")["rates"].([]any)
	if detail["code"] != "A031" || rec["name"] != nil || len(allowed) != 1 || allowed[0].(planBody)["rateId"] != rate || allowed[0].(planBody)["code"] != nil {
		t.Fatal(detail)
	}
	rr := get(rates210+"/"+rate, 200)["record"].(planBody)
	if rr["minimum"] != "7000.00" || rr["maximum"] != "12000.00" || rr["guidance"] != nil || rr["grade"] != nil {
		t.Fatal(rr)
	}
	labelGrant := grant("graderate", rate, "graderate.read", "gradeId")
	labelled := get(rates210+"/"+rate, 200)["record"].(planBody)
	if labelled["grade"].(planBody)["name"] == nil || labelled["adopted"] != nil {
		t.Fatal("仅获职级现名时须保留名称并裁去原采用", labelled)
	}
	revoke(nameGrade)
	codeGrant := grant("grade", p.grade, "grade.read", "code")
	codeOnly := get(rates210+"?q=P5", 200)
	if codeOnly["total"] != float64(1) {
		t.Fatal("职级仅授编码时搜索未命中", codeOnly)
	}
	codeLabel := codeOnly["items"].([]any)[0].(planBody)["record"].(planBody)["grade"].(planBody)
	if codeLabel["code"] != "P5" || codeLabel["name"] != "" {
		t.Fatal("搜索结果须展示获准编码并裁去名称", codeLabel)
	}
	revoke(codeGrant)
	grant("grade", p.grade, "grade.read", "name")
	revoke(labelGrant)
	nameGrant := grant("compplan", p.b, "compplan.read", "name")
	page := get(plans210+"?page=1&pageSize=1", 200)
	if page["total"] != float64(2) || page["items"].([]any)[0].(planBody)["id"] != p.b {
		t.Fatal("未授编码参与排序", page)
	}
	matches := get(plans210+"?q=制度", 200)
	if matches["total"] != float64(1) || matches["items"].([]any)[0].(planBody)["id"] != p.b {
		t.Fatal("混用了两份计划的字段", matches)
	}
	next := get(plans210+"/"+p.b+"/navigation?direction=next", 200)
	if next["targetId"] != p.a {
		t.Fatal("相邻项与裁剪后列表不一致", next)
	}
	revoke(nameGrant)
	path := payPath(p.secondary)
	p.duty(p.dutyRole("逐对象首次定薪", "first"), scopeOf(p.operations, p.grade, p.a), false)
	firstDay := "2026-12-16"
	firstCtx := path + "/context?businessAt=" + firstDay + "&action=FIRST&planId="
	first := get(firstCtx+p.a, 200)
	if first["selectedBasis"] == nil || first["candidateCount"] != float64(1) || get(firstCtx+p.b, 200)["selectedBasis"] != nil {
		t.Fatal("首次定薪未按三份来源匹配", first)
	}
	clerk.call("POST", path, payInput(clerk, p.secondary, firstDay, "FIRST", p.a, "8000"), foundation.NewID(), 200)
	ctx := path + "/context?businessAt=" + day + "&action=ADJUST&planId="
	if v := get(ctx+p.b, 200); v["candidateCount"] != float64(1) || v["selectedBasis"] != nil {
		t.Fatal(v)
	}
	candidate := get(ctx+p.a, 200)["selectedBasis"].(planBody)
	if candidate["planCode"] != "A031" || candidate["minimum"] != "7000.00" || candidate["planName"] != nil || candidate["guidance"] != nil {
		t.Fatal(candidate)
	}
	input := payInput(clerk, p.secondary, day, "ADJUST", p.a, "8500")
	revoke(rateGrant)
	key := foundation.NewID()
	before, _ := p.count(p.secondary, key)
	clerk.call("POST", path, input, key, 403)
	if after, receipts := p.count(p.secondary, key); before != after || receipts != 0 {
		t.Fatal("撤权后的保存新增了核定或回执")
	}
	if v := get(ctx+p.a, 200); v["candidateCount"] != float64(0) || v["selectedBasis"] != nil {
		t.Fatal(v)
	}
	grant("graderate", rate, "graderate.read", "minimum", "maximum")
	grant("compplan", p.a, "compplan.history.read", "code", "name")
	if h := get(planPath+"/history", 200)["items"].([]any)[0].(planBody); h["code"] != "A031" || h["after"].(planBody)["name"] != nil {
		t.Fatal(h)
	}
	receipt := foundation.NewID()
	saved := clerk.call("POST", path, payInput(clerk, p.secondary, day, "ADJUST", p.a, "8500"), receipt, 200)["award"].(planBody)
	original := "/api/v1/compensation/awards/" + saved["awardId"].(string) + "/revisions/" + saved["revision"].(string)
	if basis := get(original, 200)["basis"].(planBody); basis["planCode"] != "A031" || basis["planName"] != nil || basis["minimum"] != nil {
		t.Fatal(basis)
	}
	revoke(planGrant)
	for _, award := range []planBody{get(original, 200), get("/api/v1/compensation/award-receipts/"+receipt, 200)["award"].(planBody)} {
		if award["amount"] != "8500.00" || award["basis"] != nil {
			t.Fatal(award)
		}
	}
	get(planPath, 404)
	// The author keeps this one plan's original receipt after losing enterprise-wide reads.
	request := foundation.NewID()
	ownedInput := newPlan210("OWNED-319", planBody{"mode": "ENTERPRISE"}, fixed210("FIX", "津贴", "300", "MONTH"))
	owned := admin.call("POST", plans210, ownedInput, request, 200)
	p.x.h.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND scope_kind='enterprise' AND action IN ('compplan.read','compplan.history.read')", admin.subject)
	issue(admin.subject, "compplan", owned["objectId"].(string), "compplan.read", "code")
	issue(admin.subject, "compplan", owned["objectId"].(string), "compplan.history.read", "code")
	got := admin.call("GET", "/api/v1/compensation/plan-receipts/"+request, nil, "", 200)
	if got["objectId"] != owned["objectId"] || got["openOriginal"] != true || got["businessAt"] != nil {
		t.Fatal("原提交人的逐计划回执不符", got)
	}

	versions := p.scalar("SELECT count(*) FROM compensation.plan_version")
	replayed := admin.call("POST", plans210, ownedInput, request, 200)
	if replayed["sourceVersion"] != got["sourceVersion"] {
		t.Fatal("同键重送改变回执来源", replayed)
	}
	ownedInput["code"] = "DIFFERENT-319"
	admin.call("POST", plans210, ownedInput, request, 409)
	if p.scalar("SELECT count(*) FROM compensation.plan_version") != versions {
		t.Fatal("重送或冲突额外写入计划版本")
	}

}
