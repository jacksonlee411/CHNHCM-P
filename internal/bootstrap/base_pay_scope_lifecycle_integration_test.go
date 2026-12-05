//go:build integration

package bootstrap_test

import (
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"

	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBasePayScopeOriginalPlanEnds(t *testing.T) {
	const day = "2026-12-16"
	for _, tc := range []struct{ unit, original, corrected string }{
		{"MONTH", "8500.00", "8600.00"},
		{"YEAR", "180000.00", "186000.00"},
	} {
		t.Run(tc.unit, func(t *testing.T) {
			p := newPayScopeScenario(t)
			admin, term := p.x.h.b, p.secondary
			path := payPath(term)
			current := func() planBody {
				return p.clerk.call("GET", path+"/context?businessAt="+day, nil, "", 200)["current"].(planBody)
			}
			prior := current()
			if prior["amount"] != "8000.00" || prior["frequency"] != "MONTH" {
				t.Fatal("原任职应已有 8,000 元月薪", prior)
			}
			var rate planBody
			if tc.unit == "YEAR" {
				rate = admin.call("POST", rates210, planBody{"action": "CREATE", "gradeId": p.grade, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "effectiveDate": "2026-11-01", "changes": planBody{"form": "FIXED", "amount": "180000"}}, foundation.NewID(), 200)
			} else {
				var rateID string
				must(t, p.admin.QueryRow(p.ctx, "SELECT id FROM compensation.grade_rate WHERE instance_id=$1 AND grade_id=$2 AND frequency='MONTH'", p.instance, p.grade).Scan(&rateID))
				rate = planBody{"objectId": rateID}
			}
			body := newPlan210("END-"+tc.unit, planBody{"mode": "ENTERPRISE"}, sourceRow210(p.grade, rate, tc.unit))
			body["effectiveDate"] = "2026-11-01"
			plan := admin.call("POST", plans210, body, foundation.NewID(), 200)
			id := plan["objectId"].(string)
			scope := scopeOf(p.operations, p.grade, id)
			p.duty(p.role, scope, false)
			for _, action := range []string{"correct", "withdraw"} {
				p.duty(p.dutyRole("原核定处置 "+action+" "+tc.unit, action), scope, false)
			}
			draft := func(action, monthlyAmount string) planBody {
				input := payInput(p.clerk, term, day, action, id, monthlyAmount)
				if tc.unit == "YEAR" {
					delete(input, "amount") // 年薪定额由服务端从薪标取得。
				}
				return input
			}
			initial := draft("ADJUST", "8500")
			key := foundation.NewID()
			orig := p.clerk.call("POST", path, initial, key, 200)["award"].(planBody)
			if orig["amount"] != tc.original || orig["frequency"] != tc.unit {
				t.Fatal("原核定金额或单位不符", orig)
			}
			aid := orig["awardId"].(string)
			originalPath := "/api/v1/compensation/awards/" + aid + "/revisions/" + orig["revision"].(string)
			originalReceipt := "/api/v1/compensation/award-receipts/" + key
			closePlan := func(prior planBody, end string) planBody {
				cmd := command210("CORRECT", prior, "", nil)
				cmd["validThrough"] = end
				return admin.call("POST", resultPath210(plans210, plan), cmd, foundation.NewID(), 200)
			}
			closed := closePlan(plan, "2026-12-20")
			p.today("2026-12-21")
			version := func() any { return p.clerk.call("GET", path+"?selectedAwardId="+aid, nil, "", 200)["version"] }
			change := func(action string, rev any) planBody {
				return planBody{"action": action, "effectiveDate": day, "awardId": aid, "expectedRevision": rev, "expectedVersion": version(), "note": "核对原决定"}
			}
			explain := change("CORRECT", orig["revision"])
			explain["reason"] = "补记工资决定说明"
			same := p.clerk.call("POST", path, explain, foundation.NewID(), 200)["award"].(planBody)
			if same["amount"] != orig["amount"] || p.scalar("SELECT count(*) FROM compensation.award_revision a JOIN compensation.award_revision b ON compensation.award_adoption(a)=compensation.award_adoption(b) WHERE a.revision=$1 AND b.revision=$2", orig["revision"], same["revision"]) != 1 {
				t.Fatal("仅改说明未沿用原金额及完整采用")
			}
			if tc.unit == "YEAR" {
				admin.call("POST", resultPath210(rates210, rate), command210("CORRECT", rate, "", planBody{"amount": "186000"}), foundation.NewID(), 200)
			}
			amount := draft("CORRECT", "8600")
			amount["awardId"], amount["expectedRevision"], amount["note"] = aid, same["revision"], "按原日更正金额"
			updated := p.clerk.call("POST", path, amount, foundation.NewID(), 200)["award"].(planBody)
			if updated["amount"] != tc.corrected || updated["frequency"] != tc.unit {
				t.Fatalf("原日更正得到 %v %v，预期 %s %s", updated["amount"], updated["frequency"], tc.corrected, tc.unit)
			}
			stale := draft("CORRECT", "8700")
			stale["awardId"], stale["expectedRevision"], stale["note"] = aid, updated["revision"], "原日已无依据"
			closePlan(closed, "2026-12-15")
			before := p.salaryFacts(term)
			rejected := foundation.NewID()
			fault := p.clerk.call("POST", path, stale, rejected, 422)
			if fault["field"] != "planId" || before != p.salaryFacts(term) || p.scalar("SELECT count(*) FROM compensation.award_receipt WHERE submission_id=$1", rejected) != 0 {
				t.Fatal("原日无依据的金额更正", fault)
			}
			withdraw := change("WITHDRAW", updated["revision"])
			removed := p.clerk.call("POST", path, withdraw, foundation.NewID(), 200)["award"].(planBody)
			if removed["awardId"] != aid || removed["action"] != "WITHDRAW" {
				t.Fatal("撤去回执未指向原核定", removed)
			}
			restored := current()
			if restored["awardId"] != prior["awardId"] || restored["revision"] != prior["revision"] || restored["amount"] != "8000.00" || restored["frequency"] != "MONTH" {
				t.Fatal("撤去后未恢复到原任职的 8,000 元月薪修订", restored)
			}
			historic := p.clerk.call("GET", originalPath, nil, "", 200)
			receipt := p.clerk.call("GET", originalReceipt, nil, "", 200)["award"].(planBody)
			if historic["amount"] != tc.original || historic["frequency"] != tc.unit || receipt["revision"] != orig["revision"] || receipt["amount"] != tc.original || receipt["frequency"] != tc.unit {
				t.Fatal("处置后原件或原回执不符")
			}
			t.Logf("%s 原号 %s 核定 %s 更正 %v，追溯后拒绝 %v，撤去后查回 %v，恢复月薪修订 %v", tc.unit, key, aid, updated["amount"], fault["field"], receipt["amount"], restored["revision"])
		})
	}
}

func TestBasePayScopeTransferAndRehire(t *testing.T) {
	p := newPayScopeScenario(t)
	admin, secondary, main := p.x.h.b, p.secondary, p.main
	head := func(term, day string) any {
		return admin.call("GET", "/api/v1/assignments/"+term+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	oldForm := payInput(p.clerk, secondary, "2026-12-18", "ADJUST", p.a, "8500")
	policies := admin.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	admin.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{
		"id": foundation.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2026-11-01",
	}}, foundation.NewID(), 200)
	admin.call("POST", "/api/v1/assignments/"+secondary+"/transfers", planBody{"businessDate": "2026-12-17", "expectedSourceVersion": head(secondary, "2026-12-17"), "department": p.x.dep, "job": p.x.job, "notice": "运营兼岗调入研发"}, foundation.NewID(), 200)
	p.today("2026-12-17")
	denied := func(w *browser, term string, body planBody, status int) {
		t.Helper()
		before := p.salaryFacts(term)
		key := foundation.NewID()
		w.call("POST", payPath(term), body, key, status)
		if p.salaryFacts(term) != before || p.scalar("SELECT count(*) FROM compensation.award_receipt WHERE submission_id=$1", key) != 0 {
			t.Fatal("被拒请求产生工资变更", key)
		}
	}
	denied(p.clerk, secondary, oldForm, 403)
	end := func(term, action, day string) planBody {
		return admin.call("POST", "/api/v1/assignments/"+term+"/"+action, planBody{"expectedSourceVersion": head(term, day), "date": day, "meaning": "last-active", "notice": "任期结束"}, foundation.NewID(), 200)
	}
	// The department clerk already has independent reads for future assignments in Operations.
	population := &access.PayScope{Departments: []access.ScopeValue{{ID: p.operations}}, Grades: []access.ScopeValue{}, Plans: []access.ScopeValue{}, PlanMode: "none"}
	for _, purpose := range []string{"employment", "basepay"} {
		role := p.queryManager.role(purpose, "assignment_population", p.instance)
		p.cmd(p.root, access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: population}, 200)
	}
	end(secondary, "end", "2026-12-20")
	left := end(main, "leave", "2026-12-21")
	const start = "2027-01-01"
	hire := admin.call("POST", "/api/v1/hires", planBody{"person": p.x.person, "employer": p.x.entity, "department": p.operations, "job": p.x.job, "arrival": start, "notice": "运营部再聘", "rehireOf": planBody{"action": left["action"], "revision": left["revision"]}}, foundation.NewID(), 200)
	fresh := hire["assignment"].(string)
	if fresh == main || fresh == secondary || hire["recordNumber"] != float64(0) {
		t.Fatal("再聘应有独立任期", hire)
	}
	admin.call("POST", "/api/v1/assignments/"+fresh+"/grade-records", planBody{"businessDate": start, "expectedSourceVersion": head(fresh, start), "grade": p.grade, "notice": "再聘实际职级"}, foundation.NewID(), 200)
	p.today(start)
	p.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','first','use'])", p.instance, admin.subject, fresh)
	p.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['first','use'])", p.instance, p.account, main)
	first := payInput(admin, fresh, start, "FIRST", p.a, "8500")
	firstRole := p.dutyRole("再聘首次定薪", "first")
	p.xu.duty(firstRole, scopeOf(p.x.dep, "", p.a), false)
	// A fresh post matches the department clerk automatically. A directed grant still names the old post.
	p.clerk.call("GET", payPath(fresh), nil, "", 200)
	p.xu.clerk.call("GET", payPath(fresh), nil, "", 404)
	denied(p.xu.clerk, fresh, first, 404)
	p.xu.grant(p.xu.role("employment", "enterprise", p.xu.enterprise), fresh, "duty", nil)
	p.xu.grant(p.xu.role("basepay.history", "enterprise", p.xu.enterprise), fresh, "duty", nil)
	denied(p.clerk, fresh, first, 403)
	denied(p.xu.clerk, fresh, first, 403)
	p.duty(firstRole, scopeOf(p.operations, p.grade, p.a), false)
	key := foundation.NewID()
	v := p.clerk.call("POST", payPath(fresh), first, key, 200)["award"].(planBody)
	if v["amount"] != "8500.00" || p.scalar("SELECT count(*) FROM compensation.award_revision WHERE assignment_id=$1", fresh) != 1 || p.scalar("SELECT count(*) FROM compensation.award_receipt WHERE submission_id=$1", key) != 1 {
		t.Fatal("再聘应按新任期首次定薪", v)
	}
	t.Logf("调出原任期 %s，新任期 %s，首次核定原号 %s", secondary, fresh, key)
}
