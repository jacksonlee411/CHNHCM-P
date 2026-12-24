//go:build integration

package bootstrap_test

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"net/url"
	"reflect"
	"slices"
	"testing"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Import the historical wire shape under new identities in this test database.
// Candidate membership and every original earning line still point to real trials.
func (x *payrollCase) legacyCandidate(source string, drop func(p.AttributionSegment) bool) p.Settlement {
	return x.importCandidate(source, func(trial *p.Trial) {
		trial.Attributions = slices.DeleteFunc(trial.Attributions, drop)
	})
}

func (x *payrollCase) importCandidate(source string, legacyShape func(*p.Trial)) p.Settlement {
	x.t.Helper()
	tx, err := x.f.admin.Begin(x.f.ctx)
	must(x.t, err)
	defer tx.Rollback(x.f.ctx)
	var v p.Settlement
	must(x.t, tx.QueryRow(x.f.ctx, "SELECT payroll.candidate_original_result($1,$2)", x.f.instance, source).Scan(&v))
	for i := range v.Trials {
		trial := &v.Trials[i]
		legacyShape(trial)
		trial.ID, trial.Submission = f.NewID(), f.NewID()
		_, err = tx.Exec(x.f.ctx, `WITH h AS (
            INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,status)
            VALUES($1,$2,$3,$4,$5,$6,'READY') RETURNING instance_id,id)
            SELECT payroll.trial_original_store(instance_id,id,payroll.trial_allowance_inputs($7::jsonb)) FROM h`,
			x.f.instance, trial.ID, x.b.subject, trial.Submission, trial.Assignment, v.Period, trial)
		must(x.t, err)
	}
	v.ID = f.NewID()
	v.Candidate = v.ID
	_, err = tx.Exec(x.f.ctx, `WITH h AS (
        INSERT INTO payroll.settlement_candidate(instance_id,id,period_id,person_id) VALUES($1,$2,$3,$4) RETURNING instance_id,id)
        SELECT payroll.candidate_original_store(instance_id,id,payroll.candidate_members($5::jsonb)) FROM h`,
		x.f.instance, v.ID, v.Period, v.Person, v)
	must(x.t, err)
	must(x.t, tx.Commit(x.f.ctx))
	return v
}

func TestGroupSettlementLegacyUnpaid223(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "旧件无金额段")
	x.award("FIRST", "2027-04-16", "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "4000", "0")
	base := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
	v := x.legacyCandidate(base["id"].(string), func(p.AttributionSegment) bool { return true })
	m := x.newPeriodClerk("payroll.read", "payroll.run")
	m.groupDuty(m.payrollRole("按组封存旧件", "payroll.seal"), nil, x.group)
	m.groupDuty(m.payrollRole("按组发布旧件", "payroll.publish"), nil, x.group)
	view := x.term + "/settlement?periodId=" + period
	row := settlementRow(m.clerk, view, "candidates", v.ID)
	if row["canConfirm"] == true || row["canCancel"] == true {
		t.Fatal("有整笔读权但旧件无法证明全期归属")
	}
	cmd := planBody{"periodId": period, "candidateId": v.ID}
	m.clerk.call("POST", x.term+"/settlement/confirm", cmd, f.NewID(), 403)
	m.clerk.call("POST", x.term+"/settlement/cancel", cmd, f.NewID(), 403)
	if x.settlementCounts(period, v.ID) != [2]int{} {
		t.Fatal("拒绝后旧候选计数变动")
	}
	sealed := x.importPriorPublication(v.ID)["id"].(string)
	path := payrollAPI + "/results/" + sealed + "/publish"
	m.clerk.call("POST", path, planBody{}, f.NewID(), 403)
	if x.settlementCounts(period, v.ID) != [2]int{1, 0} {
		t.Fatal("按组拒绝后旧件产生工资单")
	}
	slip := x.b.call("POST", path, planBody{}, f.NewID(), 200)
	t.Logf("旧候选=%s 试算=%s 封存=%s 工资单=%v 缺半月归属，按组封存/发布 403，旧常规候选 409，企业发布导入的已封原件 200", v.ID, v.Trials[0].ID, sealed, slip["id"])
}

func TestGroupSettlementLegacyBonus223(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "旧件单发奖金", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	x.mapping(12, "")
	period := x.period("2027-08", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-08", "15000", "0")
	cmd := planBody{"periodId": period}
	prefix := x.term + "/settlement/"
	regular := x.b.call("POST", prefix+"prepare", cmd, f.NewID(), 200)
	first := x.importPriorPublication(regular["id"].(string))
	grant := x.settlementBonus223()
	b := x.payGroup("BONUS-223", "CALENDAR", 10)
	x.memberCalendar(b, "2027-08", "", "", "")
	previous := first["trials"].([]any)[0].(planBody)["attributions"].([]any)[0].(planBody)["membershipRevision"].(string)
	x.membership(b, "2027-08-01", "单发奖金归乙", previous)
	offices := x.issueBonus223(period, x.id, 3500000)
	m := x.newPeriodClerk("payroll.read", "payroll.run", "bonus.read", "bonus.performance", "tax.assess", "contribution.assess")
	seal := m.payrollRole("单发封存", "payroll.seal")
	publish := m.payrollRole("单发工资单", "payroll.publish")
	aGrant := m.groupDuty(seal, nil, x.group)
	m.groupDuty(publish, nil, x.group)
	view := x.term + "/settlement?periodId=" + period
	onlyBonus := planBody{"periodId": period, "bonusOnly": true}
	m.clerk.call("POST", prefix+"prepare", onlyBonus, f.NewID(), 403)
	bGrant := m.groupDuty(seal, nil, b)
	m.revoke(aGrant)
	if v := m.clerk.call("GET", view, nil, "", 200); v["canPrepareBonus"] != false || v["canSeal"] != true {
		t.Fatal("本期常规全乙，奖金单发仍含甲的原工资")
	}
	m.clerk.call("POST", prefix+"prepare", onlyBonus, f.NewID(), 403)
	m.groupDuty(seal, nil, x.group)
	modern := m.clerk.call("POST", prefix+"prepare", onlyBonus, f.NewID(), 200)
	legacy := x.legacyCandidate(modern["id"].(string), func(part p.AttributionSegment) bool { return part.BonusGrant != "" })
	trial := legacy.Trials[0]
	if legacy.GrossCents != 3500000 || len(trial.Attributions) == 0 || slices.ContainsFunc(trial.Attributions, func(part p.AttributionSegment) bool { return part.Group != x.group["id"] }) ||
		!slices.ContainsFunc(trial.Lines, func(l p.Line) bool {
			return l.Bonus != nil && l.Bonus.ID == grant["grantId"] && l.Bonus.Cents == 2000000 && l.Member != nil && l.Member.Group.ID == b["id"]
		}) {
		t.Fatal("旧件应完整保留甲的常规归属与乙的 20,000 元奖金原行")
	}
	m.revoke(bGrant)
	target := planBody{"periodId": period, "candidateId": legacy.ID}
	m.clerk.call("POST", prefix+"confirm", target, f.NewID(), 403)
	if x.settlementCounts(period, legacy.ID) != [2]int{} {
		t.Fatal("漏授权的奖金候选被封存")
	}
	m.groupDuty(seal, nil, b)
	result := m.clerk.call("POST", prefix+"confirm", target, f.NewID(), 200)["id"].(string)
	path := payrollAPI + "/results/" + result + "/publish"
	m.clerk.call("POST", path, planBody{}, f.NewID(), 403)
	if x.settlementCounts(period, legacy.ID) != [2]int{1, 0} {
		t.Fatal("奖金发布被拒后新增工资单")
	}
	m.groupDuty(publish, nil, b)
	slip := m.clerk.call("POST", path, planBody{}, f.NewID(), 200)
	if x.settlementCounts(period, legacy.ID) != [2]int{1, 1} {
		t.Fatal("补齐奖金发布权后计数不符")
	}
	offices.carriedPlan(period, 1, 3500000)
	t.Logf("35,000 元旧型奖金：候选=%s 试算=%s 原奖金=%v 封存=%s 工资单=%v", legacy.ID, trial.ID, grant["grantId"], result, slip["id"])
}

func (x *payrollCase) settlementBonus223() planBody {
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt=2027-04-01", nil, "", 200)
	component := component210(plan["record"].(planBody), "BONUS")["id"]
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component, "purpose": "ONE_TIME_BONUS", "from": "2026-11-01", "frequency": "ONCE", "factor": 1, "item": "BONUS", "expectedRevision": ""}, f.NewID(), 200)
	book := x.bonusWorkbook(planBody{"name": "单发旧件样本", "planId": x.plan, "componentId": component, "periodFrom": "2026-08-01", "periodThrough": "2027-07-31", "censusDate": "2027-04-02", "qualificationDate": "2027-04-01", "targetDate": "2027-04-01", "effectiveDate": "2027-08-01", "openDate": "1900-01-01", "closeDate": "9999-12-31", "capCents": 2000000, "synthetic": true})
	line := book.sheet()["lines"].([]any)[0].(planBody)
	book.freeze(line, x.id)
	book.call(planBody{"action": "FUND", "amountCents": 2000000, "reference": "合成拨付"}, 200)
	book.call(planBody{"action": "RESERVE", "lineId": line["id"], "expectedRoster": 2, "amountCents": 2000000, "reason": "合成分配"}, 200)
	return book.call(planBody{"action": "GRANT", "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": 1}, 200)
}

func TestGroupSettlementLegacyFirstBonus223(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "旧件首笔纯奖金", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	period := x.period("2027-08", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	grant := x.settlementBonus223()
	x.issueBonus223(period, x.id, 2000000)
	prefix := x.term + "/settlement/"
	current := x.b.call("POST", prefix+"prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
	// An unsealed separate bonus has its own retained trial. Its
	// absence of regular payer segments must not poison regular choices.
	origin, e := url.Parse(x.f.server.URL)
	must(t, e)
	options, e := x.f.runtime.Payroll.(*paydb.Store).RegularChoices(x.f.ctx, f.Credentials{Token: x.b.client.Jar.Cookies(origin)[0].Value}, p.RegularBrowse{Purpose: "trial", Day: "2027-08-25", Assignment: x.id, Period: period, Page: 1})
	must(t, e)
	singleID := current["trials"].([]any)[0].(planBody)["id"].(string)
	if slices.ContainsFunc(options.Items, func(item p.RegularChoice) bool { return item.ID == singleID }) {
		t.Fatal("separate trial in regular choices")
	}
	t.Log("pending bonus excluded", singleID, len(options.Items))
	old := x.legacyCandidate(current["id"].(string), func(p.AttributionSegment) bool { return true })
	if !old.BonusOnly || old.Previous != "" || len(old.Trials) != 1 || len(old.Trials[0].Attributions) != 0 {
		t.Fatal("需没有常规前版和独立归属段的首笔单发奖金", old.ID)
	}
	// A valid old bonus and its source lines must remain readable.
	// A later candidate cannot directly relink this earlier trial ID.
	copy := old
	copy.ID = f.NewID()
	copy.Candidate = copy.ID
	tx, err := x.f.admin.Begin(x.f.ctx)
	must(t, err)
	defer tx.Rollback(x.f.ctx)
	_, err = tx.Exec(x.f.ctx, `WITH h AS (
        INSERT INTO payroll.settlement_candidate(instance_id,id,period_id,person_id) VALUES($1,$2,$3,$4) RETURNING instance_id,id)
        SELECT payroll.candidate_original_store(instance_id,id,payroll.candidate_members($5::jsonb)) FROM h`,
		x.f.instance, copy.ID, copy.Period, copy.Person, copy)
	must(t, err)
	err = tx.Commit(x.f.ctx)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Message != "cannot attach a new payer adoption to a separate bonus" ||
		x.f.scalar("SELECT count(*) FROM payroll.candidate_original WHERE candidate_id=$1", copy.ID) != 0 ||
		x.f.scalar("SELECT count(*) FROM payroll.candidate_trial WHERE trial_id=$1", old.Trials[0].ID) != 1 {
		t.Fatal("old bonus relink", err)
	}
	t.Log("rejected reuse of old bonus", old.ID, old.Trials[0].ID, copy.ID)
	lines := old.Trials[0].Lines
	if len(lines) != 1 || lines[0].Bonus == nil || lines[0].Bonus.ID != grant["grantId"] || lines[0].Member == nil || lines[0].Member.Percent != "100" {
		t.Fatal("按授予日的一份完整奖金原行核对旧件", old.ID)
	}
	m := x.newPeriodClerk("bonus.read", "bonus.performance", "tax.assess", "contribution.assess")
	view := x.term + "/settlement?periodId=" + period
	m.groupDuty(m.payrollRole("本组奖金原件", "payroll.read"), nil, x.group)
	read := settlementRow(m.clerk, view, "candidates", old.ID)
	if read["needsRecalculation"] == true || read["canConfirm"] == true || read["canCancel"] == true || read["grossCents"] != 2000000.0 {
		t.Fatal("只有原件读权时，完整且现行的首笔奖金应保持原额和有效状态")
	}
	m.groupDuty(m.payrollRole("本组奖金试算", "payroll.run"), nil, x.group)
	m.groupDuty(m.payrollRole("本组奖金封存", "payroll.seal"), nil, x.group)
	if settlementRow(m.clerk, view, "candidates", old.ID)["canConfirm"] != true {
		t.Fatal("应能凭奖金原行确认这笔首发旧件", old.ID)
	}
	sealed := m.clerk.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": old.ID}, f.NewID(), 200)["id"].(string)
	if x.settlementCounts(period, old.ID) != [2]int{1, 0} {
		t.Fatal("旧奖金应有一份封存", old.ID)
	}
	m.groupDuty(m.payrollRole("本组奖金独立发布", "payroll.publish"), nil, x.group)
	slip := m.clerk.call("POST", payrollAPI+"/results/"+sealed+"/publish", planBody{}, f.NewID(), 200)
	if slip["resultId"] != sealed || x.settlementCounts(period, old.ID) != [2]int{1, 1} {
		t.Fatal("工资单应引用本笔旧奖金封存", sealed)
	}
	t.Logf("纯奖金旧件 grant=%v trial=%s candidate=%s sealed=%s slip=%v", grant["grantId"], old.Trials[0].ID, old.ID, sealed, slip["id"])
}

func TestPayrollSeparateBonusRetainsOtherPost129(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "单发奖金保留另一岗", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	side := x.secondPost("2027-08-01")
	side.award("FIRST", "2027-08-01", "", nil)
	x.mapping(12, "")
	period := x.period("2027-08", "CALENDAR")
	side.membership(x.group, "2027-08-01", "兼岗八月聘用", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-08", "30000", "0")
	prefix := x.term + "/settlement/"
	regular := x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 200)
	x.importPriorPublication(regular["id"].(string))
	x.settlementBonus223()
	offices := x.issueBonus223(period, x.id, 5000000)
	ordinary := side.run(period, f.NewID())
	single := x.b.call("POST", prefix+"prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
	if single["grossCents"] != 5000000.0 || len(single["trials"].([]any)) != 2 {
		t.Fatal("单发应携带双岗已封的工资", single["grossCents"])
	}
	// A prepared separate award is now the current statutory pair. An
	// open trial with the very same gross must not use those decisions.
	h := x.f
	counts := func() [3]int {
		return [3]int{h.scalar("SELECT count(*) FROM payroll.settlement_candidate"), h.scalar("SELECT count(*) FROM payroll.trial"), h.scalar("SELECT count(*) FROM payroll.settlement_receipt")}
	}
	before := counts()
	h.exec("CREATE TABLE public.saved_tax_access327 AS SELECT * FROM access.subject_grant WHERE principal_id=$1 AND action='tax.assess'", x.b.subject)
	h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='tax.assess'", x.b.subject)
	for range 2 {
		key := f.NewID()
		x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, key, 409)
		x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 404)
		if counts() != before {
			t.Fatal("普通准备错误采用单发双证", before, counts())
		}
		if h.scalar("SELECT count(*) FROM access.subject_grant WHERE principal_id=$1 AND action='tax.assess'", x.b.subject) == 0 {
			h.exec("INSERT INTO access.subject_grant SELECT * FROM public.saved_tax_access327")
			if h.scalar("SELECT count(*) FROM public.saved_tax_access327") == 0 {
				t.Fatal("未撤销测试税权")
			}
		}
	}
	t.Log("双岗原工资与单发合计50000，撤税权及恢复后普通准备均拒绝", before, counts())
	x.b.call("POST", "/api/v1/worktime/assignments/"+side.id+"/absence?month=2027-08", planBody{"days": 0, "dates": []string{}}, f.NewID(), 200)
	for _, raw := range single["trials"].([]any) {
		row := raw.(planBody)
		current := x.b.call("GET", payrollAPI+"/trials/"+row["id"].(string), nil, "", 200)
		if current["status"] != "READY" || current["gross"] != row["gross"] {
			t.Fatal("单发中两岗均保留常规原件", row["id"], current["status"])
		}
		t.Logf("单发候选 %v 任职 %v 原号 %v 工资 %v", single["id"], current["assignmentId"], row["id"], current["gross"])
	}
	if current := x.b.call("GET", payrollAPI+"/trials/"+ordinary["id"].(string), nil, "", 200); current["status"] != "STALE" {
		t.Fatal("兼岗普通试算应待重算", current["status"])
	}
	x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": single["id"]}, f.NewID(), 200)
	offices.carriedPlan(period, 2, 5000000)
}

func TestPayrollBonusGrantDay321(t *testing.T) {
	for _, end := range []string{"2027-08-26", "2027-08-01"} {
		t.Run(end, func(t *testing.T) {
			x := newPayrollPlan(t, "YEAR", "321 单发授予日", "180000", true)
			x.award("FIRST", "2026-11-01", "", nil)
			side := x.secondPost("2027-03-01")
			side.award("FIRST", "2027-03-01", "", nil)
			x.mapping(12, "")
			period := x.period("2027-08", "CALENDAR")
			side.membership(x.group, "2027-08-01", "兼岗按授予日发放", "")
			x.declare226(x.sample.entity, "withholding")
			x.declare226(x.sample.entity, "contribution")
			x.assess226("2027-08", "30000", "0")
			prefix := x.term + "/settlement/"
			regular := x.b.call("POST", prefix+"prepare", planBody{"periodId": period}, f.NewID(), 200)
			x.importPriorPublication(regular["id"].(string))
			grant := side.settlementBonus223()
			x.issueBonus223(period, side.id, 5000000)
			single := x.b.call("POST", prefix+"prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
			var row planBody
			for _, raw := range single["trials"].([]any) {
				if tr := raw.(planBody); tr["assignmentId"] == side.id {
					row = tr
				}
			}
			if row == nil || row["gross"] != "35000.00" || single["grossCents"] != 5000000.0 {
				t.Fatal("奖金未归授予岗", grant["grantId"], single["id"])
			}
			root := "/api/v1/assignments/" + side.id
			version := x.b.call("GET", root+"?businessAt=2027-07-31", nil, "", 200)["sourceVersion"]
			x.b.call("POST", root+"/end", planBody{"date": end, "meaning": "first-inactive", "notice": "合成兼岗届满", "expectedSourceVersion": version}, f.NewID(), 200)
			id := single["id"].(string)
			tr := x.b.call("GET", payrollAPI+"/trials/"+row["id"].(string), nil, "", 200)
			current := settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", id)
			t.Log("授予 08-01", grant["grantId"], "首个不在岗日", end, "候选", id, "试算", row["id"], tr["status"], "可确认", current["canConfirm"], "应重算", current["needsRecalculation"])
			if tr["gross"] != row["gross"] || tr["assignmentSource"] != row["assignmentSource"] || current["grossCents"] != single["grossCents"] {
				t.Fatal("原件被覆盖")
			}
			eligible := end > "2027-08-01"
			want, code := "STALE", 409
			if eligible {
				want, code = "READY", 200
			}
			if tr["status"] != want || (current["canConfirm"] == true) != eligible || (current["needsRecalculation"] == true) == eligible {
				t.Error("单发仅按奖金授予日复核任期")
			}
			confirmed := x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": id}, f.NewID(), code)
			if eligible {
				if confirmed["grossCents"] != 5000000.0 {
					t.Fatal("单发确认丢失原工资")
				}
				t.Log("确认", confirmed["id"])
			}
		})
	}
}

func (x *payrollCase) issueBonus223(period, assignment string, cents int64) *bonusOffices327 {
	d := newOffices327(x, period, "2027-08", assignment)
	check := d.statement(x.term+"/settlement/bonus-statement", planBody{"periodId": period}, cents)
	d.issue(check, 1, 0, 0, 0)
	return d
}

func TestSeparateBonusDesk327(t *testing.T) {
	x := newPayrollPlan(t, "YEAR", "同月多份单发核算", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	period := x.period("2027-08", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.settlementBonus223()
	d := x.issueBonus223(period, x.id, 2000000)
	ids := map[string]bool{}
	viewPath := x.term + "/settlement?periodId=" + period
	activity := func() string {
		var value string
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT string_agg(last_seen_at::text||idle_expires_at::text||absolute_expires_at::text,',' ORDER BY session_id) FROM access.session WHERE principal_id=$1", x.b.subject).Scan(&value))
		return value
	}
	prior := activity()
	for _, bad := range []string{"&passive=1", "&passive=true&passive=false", "&passive="} {
		x.b.call("GET", viewPath+bad, nil, "", 400)
		x.b.call("GET", x.term+"/income-proposals/"+f.NewID()+"?revision="+f.NewID()+bad, nil, "", 400)
		x.b.call("GET", payrollAPI+"/choices?purpose=trial&businessAt=2027-08-01"+bad, nil, "", 400)
	}
	for _, purpose := range []string{"forecastProposal", "person", "definition", "assignment", "payer"} {
		x.b.call("GET", payrollAPI+"/choices?purpose="+purpose+"&businessAt=2027-08-01&passive=true", nil, "", 400)
	}
	if activity() != prior {
		t.Fatal("非法被动参数更新会话")
	}
	var first string
	for n := 1; n <= 4; n++ {
		v := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
		ids[v["id"].(string)] = true
		if n == 1 {
			first = v["id"].(string)
		}
		if n != 1 && n != 4 {
			continue
		}
		before := activity()
		start := d.trace.begin()
		desk := x.b.call("GET", viewPath, nil, "", 200)
		activeCalls := d.trace.calls.Load() - start.calls
		seen := activity()
		if d.trace.touches.Load() != 1 || before == seen {
			t.Fatal("主动读取活动次数", d.trace.touches.Load())
		}
		list := desk["candidates"].([]any)
		if len(list) != n || len(ids) != n {
			t.Fatal("待确认单发笔数", len(list), n)
		}
		for _, row := range list {
			item := row.(planBody)
			if !ids[item["id"].(string)] || item["state"] != "PENDING" || item["canConfirm"] != true || item["needsRecalculation"] == true {
				t.Fatal("应逐笔核对同源待确认单发", item["id"], item["state"], item["canConfirm"], item["needsRecalculation"])
			}
		}
		if d.trace.periods.Load() != 1 || d.trace.whole.Load() != 0 || d.trace.byRoster.Load() != 0 || d.trace.byAssignment.Load() != 0 || d.trace.allowance.Load() != 1 {
			t.Fatal("单人待办范围偏离")
		}
		t.Log("当前个税依据调用，分别核准备预判与同头待办", n, d.trace.taxHead.Load())
		if d.trace.taxHead.Load() != 2 {
			t.Fatal("待办重复计算当前依据")
		}
		t.Log("同头待办", n, "人月授予", d.trace.reads.Load(), "双证", d.trace.tax.Load(), d.trace.fee.Load())
		d.trace.check(x, start, 1, false)
		passiveStart := d.trace.begin()
		again := x.b.call("GET", viewPath+"&passive=true", nil, "", 200)
		passiveCalls := d.trace.calls.Load() - passiveStart.calls
		if !reflect.DeepEqual(again, desk) || d.trace.touches.Load() != 0 || seen != activity() || passiveCalls >= activeCalls {
			t.Fatal("被动重核与原权限或会话不符", n, activeCalls, passiveCalls, d.trace.touches.Load())
		}
		t.Log("待办张数、主动及被动调用、被动活动", n, activeCalls, passiveCalls, d.trace.touches.Load())
	}
	prefix := x.term + "/settlement/"
	initial := x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": first}, f.NewID(), 200)
	doc := d.statement(prefix+"bonus-statement", planBody{"periodId": period}, 2000000)
	d.issue(doc, 2, 10000, 0, 0)
	next := x.b.call("POST", prefix+"prepare", planBody{"periodId": period, "bonusOnly": true}, f.NewID(), 200)
	start := d.trace.begin()
	desk := x.b.call("GET", x.term+"/settlement?periodId="+period, nil, "", 200)
	rows := desk["candidates"].([]any)
	if len(rows) != 5 {
		t.Fatal("原候选与后继单发件数", len(rows))
	}
	for _, row := range rows {
		v := row.(planBody)
		status := "SUPERSEDED"
		if v["id"] == first {
			status = "CONFIRMED"
		}
		if v["id"] == next["id"] {
			status = "PENDING"
		}
		if v["state"] != status || (v["canConfirm"] == true) != (status == "PENDING") {
			t.Fatal("封存和换证后待办状态", status, v["state"], v["canConfirm"])
		}
	}
	t.Log("不改授予换证，封存、旧候选与新待办分别判断")
	d.trace.check(x, start, 1, true)
	body := planBody{"periodId": period, "candidateId": next["id"]}
	key := f.NewID()
	seal := func() planBody { return x.b.call("POST", prefix+"confirm", body, key, 200) }
	changed := seal()
	if initial["netCents"] != 2000000.0 || changed["netCents"] != 1990000.0 || changed["netDeltaCents"] != -10000.0 ||
		changed["grossDeltaCents"] != 0.0 || changed["previous"] != initial["id"] || changed["candidateId"] != next["id"] ||
		changed["id"] == initial["id"] || changed["id"] == nil || !reflect.DeepEqual(changed, seal()) {
		t.Fatal("同额换证后原号、前件与税后差额", initial["id"], changed["previous"], changed["netCents"], changed["netDeltaCents"])
	}
	if x.f.scalar(`SELECT count(*) FROM payroll.bonus_statement n
		JOIN payroll.bonus_statement o ON o.instance_id=n.instance_id AND o.tax_original=n.prior_tax_original
		  AND o.contribution_original=n.prior_contribution_original
		JOIN tax.bonus_source a ON a.instance_id=n.instance_id AND a.original_id=n.tax_original AND a.pair_id=n.pair_id
		JOIN contribution.bonus_source c ON c.instance_id=n.instance_id AND c.original_id=n.contribution_original AND c.pair_id=n.pair_id
		WHERE o.candidate_id=$1 AND n.candidate_id=$2 AND n.statement_hash=$3 AND a.source_version=2 AND c.source_version=2`, first, next["id"], doc.Digest) != 1 ||
		x.f.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != 0 ||
		x.f.scalar("SELECT count(*) FROM payroll.bonus_consumption") != 1 {
		t.Fatal("同额换证的原双证、后继、授予或消费不符")
	}
	t.Log("同额换证封存及同号查回，税前 20000 元，税后 19900 元，净差额 -100 元，授予未更正，单次消费")
}
