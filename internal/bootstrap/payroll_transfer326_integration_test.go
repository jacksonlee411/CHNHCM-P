//go:build integration

package bootstrap_test

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type regularTransfer326 struct {
	sponsor                                                string
	terminated                                             bool
	management                                             *managementFixture
	definitions                                            map[string]p.BalanceDefinition
	side                                                   *payrollCase
	newPeer, other, former                                 *payrollCase
	firstLedger, firstTax, firstCharges                    string
	firstHousing, firstEnrollment, firstProof, firstIncome string
	checkJuly                                              func()
}

func TestRegularPayrollTransfer326(t *testing.T) { transferPayroll326(t, false) }
func TestRegularPayrollAgency326(t *testing.T)   { transferPayroll326(t, true) }

func transferPayroll326(t *testing.T, independentSponsor bool) {
	x := jointPayrollNamed(t, "甲换扣缴主体")
	change := &regularTransfer326{}
	runRegularEmployer(t, jointTransfer, x, change, nil)
	if change.checkJuly == nil {
		t.Fatal("七月所得尚未确认")
	}
	change.checkJuly()
	const day = "2025-08-01"
	end := func(post, action string) planBody {
		path := "/api/v1/assignments/" + post
		version := x.b.call("GET", path+"?businessAt=2025-07-31", nil, "", 200)["sourceVersion"]
		return x.b.call("POST", path+action, planBody{"date": day, "meaning": "first-inactive", "notice": "七月任期届满", "expectedSourceVersion": version}, f.NewID(), 200)
	}
	end(change.side.id, "/end")
	left := end(x.id, "/leave")
	change.terminated = true
	change.checkJuly()
	next := *x
	next.sample.entity = x.sample.h.create("NET326", "CN", "legal_person")["id"].(string)
	path := "/api/v1/legal-entities/" + next.sample.entity + "/purposes"
	for _, role := range []string{"employer", "contribution", "withholding", "payroll"} {
		version := x.b.call("GET", path, nil, "", 200)["version"]
		x.b.call("POST", path, planBody{"expectedVersion": version, "row": planBody{"id": f.NewID(), "role": role, "kind": "declaration", "basis": "八月新单位独立声明", "from": "2024-01-01"}}, f.NewID(), 200)
	}
	if independentSponsor {
		change.sponsor = x.sample.h.create("SI326", "CN", "legal_person")["id"].(string)
		x.b.call("POST", "/api/v1/legal-entities/"+change.sponsor+"/purposes", planBody{"expectedVersion": "", "row": planBody{"id": f.NewID(), "role": "contribution", "kind": "declaration", "basis": "独立参缴单位", "from": "2024-01-01"}}, f.NewID(), 200)
	}
	next.sample.hire = x.b.call("POST", "/api/v1/hires", planBody{
		"person": x.sample.person, "employer": next.sample.entity, "department": x.sample.dep, "job": x.sample.job,
		"arrival": day, "notice": "八月新单位入职", "rehireOf": planBody{"action": left["action"], "revision": left["revision"]},
	}, f.NewID(), 200)
	next.id = next.sample.hire["assignment"].(string)
	if next.id == x.id || next.id == change.side.id {
		t.Fatal("沿用了旧任职")
	}
	next.term, next.pay = payrollAPI+"/assignments/"+next.id, "/api/v1/compensation/assignments/"+next.id+"/base-pay"
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, next.id)
	root := "/api/v1/assignments/" + next.id
	version := x.b.call("GET", root+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	x.b.call("POST", root+"/grade-records", planBody{"businessDate": day, "expectedSourceVersion": version, "grade": x.grade, "notice": "新单位初次任用"}, f.NewID(), 200)
	if !independentSponsor {
		change.newPeer, change.other, change.former = next.hire326(32701), x.hire326(32702), x
	}
	runRegularEmployer(t, jointTransfer, &next, change, nil)
}

func (x *payrollCase) costTotals327() [6]int {
	x.t.Helper()
	var n [6]int
	for i, table := range []string{"journal", "journal_entry", "posting_receipt", "command_receipt", "settlement_amount", "settlement_inbox"} {
		n[i] = x.f.scalar("SELECT count(*) FROM cost." + table)
	}
	return n
}
func (x *payrollCase) checkCostWait327(path, month, key string) {
	x.t.Helper()
	before := x.costTotals327()
	got := x.b.call("POST", path, planBody{"action": "prepare", "postingMonth": month}, key, 409)
	if got["code"] != "M15_JOURNAL" || got["message"] != "请先核对原凭证过账回执" || x.costTotals327() != before {
		x.t.Fatal("原凭证待回执仍增加成本", got["code"], got["message"])
	}
	x.t.Log("原凭证已办未过账，追加被拒，六表无新增")
}
func (x *payrollCase) checkCostReplay327(path, month, key, want string) {
	x.t.Helper()
	before := x.costTotals327()
	got := x.b.call("POST", path, planBody{"action": "prepare", "postingMonth": month}, key, 200)
	if got["id"] != want || x.costTotals327() != before {
		x.t.Fatal("原号重送改变制证结果")
	}
}
