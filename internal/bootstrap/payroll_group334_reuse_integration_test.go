//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

// The second person's two appointments are in different groups at
// the same employer. Each group must settle their complete payroll.
func TestGroupCrossSeal334(t *testing.T)    { crossSeal334(t, false, false) }
func TestGroupBenefitReuse334(t *testing.T) { crossSeal334(t, false, true) }
func crossSeal334(t *testing.T, concurrent, benefit bool) {
	v := roster331(t, 2)
	x, y := v.primary, v.staff[1]
	other := x.group326("G2")
	x.memberCalendar(other, "2025-07", "2025-07-25", "同日发薪", "")
	y.award("FIRST", "2025-01-01", "12000", nil)
	side := y.additionalGradedPost("2025-07-01", y.grade)
	side.membership(other, "2025-07-01", "乙组兼岗", "")
	side.award("FIRST", "2025-07-01", "8000", nil)
	v.extra = append(v.extra, side)
	s := v.setup()
	m := s.manager
	for _, purpose := range []string{"employment", "basepay.history"} {
		role := m.role(purpose, "enterprise", m.enterprise)
		m.grantMatching(role, side.id, "duty", nil, "合成人员0002")
	}
	for _, action := range []string{"payroll.read", "payroll.run", "payroll.seal"} {
		m.issue326(m.payrollRole("乙组"+action, action), other)
	}
	s.addSeal()
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	if benefit {
		newPayCost321(y, y.sample.person, y.id, "2025-07-12").confirm(12000)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	seal := func(src *sources331, args planBody) string {
		instruction := src.reviewSeal(t, args, true)
		key := f.NewID()
		receipt := src.actor.call("POST", groupSeal334, instruction, key, 200)
		if benefit && src.actor.call("POST", groupSeal334, instruction, key, 200)["sealId"] != receipt["sealId"] {
			t.Fatal("同号封存没有查回原件")
		}
		return receipt["sealId"].(string)
	}
	var a, result string
	if !concurrent && !benefit {
		defer s.traceChanges332(t, "official334", 0)()
	}
	if !concurrent {
		a = seal(s, in)
		s.actor.call("GET", s.path, nil, "", 200)
		result = personalSeals334(t, s.actor, y, v.period, "", a)
	}
	// A fresh query from the other group creates a second, narrower roster.
	only := *s
	first := *y
	first.group = other
	only.batch331 = &batch331{actor: s.actor, period: v.period, primary: &first, staff: []*payrollCase{&first}, side: side, extra: []*payrollCase{side},
		path: roster328 + "?periodId=" + v.period + "&payerId=" + x.sample.entity + "&groupId=" + other["id"].(string)}
	args := only.freeze()
	if concurrent {
		both := only.actor.call("GET", only.path+"&evaluations=true", nil, "", 200)
		// Preparatory assessments generated inside group A are private to
		// that run. Group B must calculate its own complete, unsealed wage.
		member := both["members"].([]any)[0].(planBody)
		if member["personId"] != y.sample.person || member["evaluations"] != nil {
			t.Fatal("另一组的自动评估不应进入可选清单")
		}
		task, _ := only.finish331(args, only.step(args, nil, "start"))
		if task["calculated"] != float64(1) || task["incomplete"] != float64(0) {
			t.Fatal("乙组未完成独立核算")
		}
		ca, cb := s.reviewSeal(t, in, true), only.reviewSeal(t, args, true)
		s.compete334(t, y.sample.person, ca, only.actor, groupSeal334, cb)
		return
	}
	task, _ := only.finish331(args, only.step(args, nil, "start"))
	if task["calculated"] != float64(1) || task["incomplete"] != float64(0) {
		t.Fatal("整笔同人原件不可引用")
	}
	if benefit {
		only.impact(args, 0)
		yPay := only.person332(t, args["revision"].(string), y.sample.person)["outcome"].(planBody)
		amounts := yPay["amounts"].(planBody)
		for k, cents := range map[string]int{"grossCents": 2000000, "personalCents": 167000, "taxCents": 40350, "netCents": 1792650} {
			if amounts[k] != float64(cents) {
				t.Fatal("跨组沿用含福利的工资金额不符", k, amounts[k], cents)
			}
		}
	}
	comparison, request := only.compareAll(t, args)
	b := seal(&only, args)
	personalSeals334(t, s.actor, y, v.period, result, a, b)
	if benefit {
		if x.f.scalar("SELECT count(*) FROM contribution.deduction WHERE person_id=$1 AND result_id=$2 AND amount_cents=155000", y.sample.person, result) != 1 ||
			x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_receipt") != 1 ||
			x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_adoption") != 1 ||
			x.f.scalar("SELECT count(*) FROM payroll.benefit_deduction_receipt r JOIN payroll.benefit_deduction_adoption d ON (d.instance_id,d.receipt_id)=(r.instance_id,r.id) WHERE r.person_id=$1 AND r.personal_cents=12000 AND d.period_id=$2", y.sample.person, v.period) != 1 {
			t.Fatal("参缴实扣或福利扣费原件金额、份数不符")
		}
	}
	if a == b || x.f.scalar(`SELECT count(*) FROM payroll.group_seal_member g JOIN payroll.group_seal_member h USING(instance_id,result_id,person_id)
 WHERE g.seal_id=$1 AND h.seal_id=$2 AND g.person_id=$3`, a, b, y.sample.person) != 1 {
		t.Fatal("两组没有引用同一笔完整工资")
	}
	for table, n := range map[string]int{"payroll.group_seal": 2, "payroll.group_seal_member": 3, "payroll.settlement_candidate": 2, "payroll.sealed_result": 2, "payroll.income_proposal": 2, "tax.regular_assessment": 2, "payroll.regular_seal": 2, "tax.promise": 2, "contribution.deduction": 2, "payroll.balance_batch": 2} {
		if x.f.scalar("SELECT count(*) FROM "+table) != n {
			t.Fatal("跨组重复办理", table)
		}
	}
	// The narrower group used only existing official results. Thus a
	// previous proof could remain identical even after sealing and archiving.
	version := only.actor.call("GET", only.path+"&history=true", nil, "", 200)["versions"].([]any)[0].(planBody)
	archive := planBody{"action": "archive", "periodId": v.period, "groupId": args["groupId"], "payerId": args["payerId"], "revision": args["revision"], "runId": version["runId"]}
	const api = roster328 + "/archive"
	count := func() int { return x.f.scalar("SELECT count(*) FROM payroll.group_comparison") }
	original := count()
	check := func() {
		duplicate := only.actor.call("POST", groupComparison332, comparison, request, 200)
		if duplicate["matched"] != true || duplicate["complete"] != true || duplicate["requestId"] != request {
			t.Fatal("原号对照回执不符")
		}
		status, _, e := only.actor.response("POST", groupComparison332, comparison, f.NewID())
		must(t, e)
		t.Log("全员沿用原结果，封存后旧对照另号重送", status, "对照新增", count()-original)
		if status != 409 || count() != original {
			t.Error("封存后仍新增对照")
		}
	}
	check()
	receipt := only.actor.call("POST", api, archive, f.NewID(), 200)
	personalSeals334(t, s.actor, y, v.period, result, a)
	check()
	archive["action"], archive["expected"] = "restore", receipt["archiveVersion"]
	restored := only.actor.call("POST", api, archive, f.NewID(), 200)
	if restored["archived"] != false || restored["records"] != receipt["records"] {
		t.Fatal("不能按原清单恢复查阅")
	}
	personalSeals334(t, s.actor, y, v.period, result, a, b)
}

func personalSeals334(t *testing.T, actor *browser, who *payrollCase, period, result string, seals ...string) string {
	t.Helper()
	view := actor.call("GET", payrollAPI+"/assignments/"+who.id+"/settlement?periodId="+period+"&passive=true", nil, "", 200)
	rows, _ := view["results"].([]any)
	if len(rows) != 1 {
		t.Fatal("个人正式结果笔数不符", len(rows))
	}
	row := rows[0].(planBody)
	id := row["id"].(string)
	if id == "" || (result != "" && id != result) || row["personId"] != who.sample.person || row["periodId"] != period {
		t.Fatal("个人工资原件不符")
	}
	regular := row["regular"].(planBody)
	links, _ := regular["seals"].([]any)
	if len(links) != len(seals) || (len(seals) == 0 && regular["seals"] != nil) {
		t.Fatal("个人原件的可见整组来源数不符", len(links), len(seals))
	}
	for i, raw := range links {
		if link := raw.(planBody); link["sealId"] != seals[i] || link["periodId"] != period {
			t.Fatal("个人原件引用了错误的整组正式号", i)
		}
	}
	return id
}
