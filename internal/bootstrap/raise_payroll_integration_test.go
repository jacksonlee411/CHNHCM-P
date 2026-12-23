//go:build integration

package bootstrap_test

import (
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestSpringRaiseContinuesIntoSealedPayroll(t *testing.T) {
	x := newPayrollPlan(t, "MONTH", "沈妍", "", false)
	primary := x.award("FIRST", "2026-11-01", "10000", nil)
	side := x.secondPost("2027-03-01")
	secondary := side.award("FIRST", "2027-03-01", "2200", nil)
	x.mapping(1, "")
	march := x.period("2027-03", "CALENDAR")
	side.membership(x.group, "2027-03-01", "兼岗同组计薪", "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	seal := func(month, period, gross string) planBody {
		t.Helper()
		x.assess226(month, gross, "0")
		prepare := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
		return x.importPriorPublication(prepare["id"].(string))
	}
	check := func(result planBody, mainAmount string, award, revision any) string {
		t.Helper()
		trials := result["trials"].([]any)
		if len(trials) != 2 {
			t.Fatal("正式工资的两项任职", trials)
		}
		var adoption string
		for _, raw := range trials {
			trial := raw.(planBody)
			lines := trial["lines"].([]any)
			if len(lines) != 1 {
				t.Fatal("整月基本工资行", lines)
			}
			line := lines[0].(planBody)
			switch trial["assignmentId"] {
			case x.id:
				if trial["gross"] != mainAmount || line["amount"] != mainAmount || line["awardId"] != award || line["revision"] != revision {
					t.Fatal("主岗基本工资及采用", trial)
				}
				source := x.b.call("GET", "/api/v1/compensation/awards/"+line["awardId"].(string)+"/revisions/"+line["revision"].(string), nil, "", 200)
				if source["amount"] != mainAmount || source["assignmentId"] != x.id {
					t.Fatal("原始核定", source)
				}
				adoption = line["adoptionId"].(string)
			case side.id:
				if trial["gross"] != "2200.00" || line["revision"] != secondary["revision"] || line["awardId"] != secondary["awardId"] {
					t.Fatal("兼岗工资受主岗调薪影响", trial)
				}
			default:
				t.Fatal("非本人的任职", trial)
			}
		}
		if adoption == "" {
			t.Fatal("缺主岗工资采用")
		}
		return adoption
	}
	old := seal("2027-03", march, "12200")
	check(old, "10000.00", primary["awardId"], primary["revision"])
	w := x.openRaise(springRaise(x.id, "FISCAL", "春季拨付"))
	w.post("RESERVE", 0, raiseParts(w.ref), 200)
	r := w.post("CONFIRM", 1, nil, 200)
	personPay := x.b.call("GET", x.pay+"?selectedAwardId="+r["awardId"].(string), nil, "", 200)
	if got := personPay["current"].(planBody); got["revision"] != r["revision"] || got["amount"] != "10500.00" {
		t.Fatal("人员薪酬页", got)
	}
	var adoption string
	for _, month := range []string{"2027-04", "2027-05"} {
		period := x.period(month, "CALENDAR")
		result := seal(month, period, "12700")
		ref := check(result, "10500.00", r["awardId"], r["revision"])
		if adoption != "" && ref != adoption {
			t.Fatal("两个工资期采用不同持续条款", ref, adoption)
		}
		adoption = ref
	}
	x.restart()
	desk := x.b.call("GET", x.term+"/settlement?periodId="+march, nil, "", 200)
	original := desk["results"].([]any)[0].(planBody)
	if old["id"] != original["id"] || !reflect.DeepEqual(old["trials"], original["trials"]) {
		t.Fatal("三月封存原件发生变化")
	}
	check(original, "10000.00", primary["awardId"], primary["revision"])
	if trial := x.run(march, f.NewID()); trial["gross"] != "10000.00" {
		t.Fatal("按三月有效段重演", trial)
	}
	w.pool(w.ref, 50000, 0, 450000)
}

// Run separate July and August decisions on the two eligible Shanghai months.
// Each test starts at hire. The older 2027 restoration above is independent.
func TestRegularRaiseJuly222(t *testing.T)   { runRegularPayrollJoint(t, jointJulyRaise327) }
func TestRegularRaiseAugust222(t *testing.T) { runRegularPayrollJoint(t, jointAugustRaise327) }

type jointRaise327 struct {
	first, raised planBody
	july          p.Settlement
}

func (v *jointRaise327) confirm(x *payrollCase, month string) {
	x.t.Helper()
	args := springRaise(x.id, "FISCAL", "合成调薪拨付")
	policy := args["policy"].(planBody)
	policy["effectiveDate"], policy["fiscalFrom"], policy["fiscalThrough"] = month+"-01", "2025-01-01", "2025-12-31"
	w := x.openRaise(args)
	lines := x.b.call("GET", w.path, nil, "", 200)["lines"].([]any)
	if len(lines) != 1 || lines[0].(planBody)["assignmentId"] != x.id {
		x.t.Fatal("冻结人员不符")
	}
	basis := lines[0].(planBody)["basis"].(planBody)
	if basis["baseRevision"] != v.first["revision"] || basis["monthlyCents"] != float64(1000000) {
		x.t.Fatal("冻结原定薪不符")
	}
	if x.f.scalar(`SELECT count(*) FROM compensation.raise_line l JOIN compensation.raise_cycle c ON (c.instance_id,c.id)=(l.instance_id,l.cycle_id)
 WHERE l.instance_id=$1 AND l.id=$2 AND l.assignment_id=$3 AND l.base_award_id=$4 AND l.base_revision=$5 AND l.monthly_cents=1000000 AND l.plan_id=$6 AND c.effective_date=$7`, x.f.instance, w.line, x.id, v.first["awardId"], v.first["revision"], x.plan, month+"-01") != 1 {
		x.t.Fatal("冻结原件缺计划、核定或生效日")
	}
	w.post("RESERVE", 0, raiseParts(w.ref), 200)
	v.raised = w.post("CONFIRM", 1, nil, 200)
	if v.raised["revision"] == v.first["revision"] || v.raised["awardId"] == v.first["awardId"] {
		x.t.Fatal("调薪未形成新核定")
	}
	committed := 300000
	if month == "2025-08" {
		committed = 250000
	}
	w.pool(w.ref, 500000-committed, 0, committed)
	x.t.Log("调薪生效", month, w.line, v.first["revision"], v.raised["revision"], "本年预算占用分", committed)
}

func (v *jointRaise327) verify(x *payrollCase, result p.Settlement, raised bool) p.Line {
	x.t.Helper()
	source, amount := v.first, "10000.00"
	if raised {
		source, amount = v.raised, "10500.00"
	}
	if len(result.Trials) != 1 || len(result.Trials[0].Lines) != 1 || result.Trials[0].Assignment != x.id {
		x.t.Fatal("原工资基本工资行不符")
	}
	line := result.Trials[0].Lines[0]
	if line.Award != source["awardId"] || line.Revision != source["revision"] || !f.ValidID(line.Delivery) || !f.ValidID(line.Adoption) {
		x.t.Fatal("原工资未采用应有核定", line.Award, line.Revision, line.Delivery, line.Adoption)
	}
	got := x.b.call("GET", "/api/v1/compensation/awards/"+line.Award+"/revisions/"+line.Revision, nil, "", 200)
	if got["assignmentId"] != x.id || got["amount"] != amount {
		x.t.Fatal("原核定金额或任职不符")
	}
	x.t.Log("核对原薪资", result.Month, result.ID, line.Revision, line.Delivery, line.Adoption, result.NetDelta)
	return line
}

// This operator reads the earned result and records the bank transfer.
// The raise clerk and the income registrar hold their own grants.
func (x *payrollCase) raisePayer327(m *managementFixture, enterprise string) *browser {
	pass := f.NewID()
	who := m.create("raise-pay-clerk", x.sample.bu, pass)
	clerk := m.login("raise-pay-clerk", pass)
	manager := &queryManager{managementFixture: m, account: who, enterprise: enterprise, owner: x.sample.bu, clerk: clerk}
	for _, purpose := range []string{"employment", "basepay.history"} {
		manager.grant(manager.role(purpose, "enterprise", enterprise), x.id, "duty", nil)
	}
	grantCalculationRole(manager, who, "payroll.read", []string{"amount"}, nil, x.group)
	scope := a.Definition{TargetKind: "enterprise", TargetID: enterprise}
	for _, grant := range [][2]string{{"legalentity.read", "name"}, {"legalpurpose.check", "rule"}, {"payment.reconcile", "amount"}} {
		firstIssue(m, who, firstRole(scope, grant[0], grant[1], ""), nil)
	}
	return clerk
}
