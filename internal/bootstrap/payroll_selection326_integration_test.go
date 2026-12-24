//go:build integration

package bootstrap_test

import (
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

const may326 = "2025-05-01"

func (x *payrollCase) hire326(number int) *payrollCase {
	return x.hireAt326(number, "2024-01-01", "")
}
func (x *payrollCase) hireAt326(number int, arrival, last string) *payrollCase {
	x.t.Helper()
	y := *x
	person := x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": fmt.Sprintf("合成人员%04d", number), "primaryDocument": planBody{"kind": "passport", "number": fmt.Sprintf("NET326%06d", number)}}, "", 200)["id"].(string)
	hire := x.b.call("POST", "/api/v1/hires", planBody{"person": person, "employer": x.sample.entity, "bu": x.sample.bu, "department": x.sample.dep, "job": x.sample.job, "arrival": arrival, "lastDay": last, "notice": "合成首聘"}, f.NewID(), 200)
	y.sample.person = person
	y.id = hire["assignment"].(string)
	y.term = payrollAPI + "/assignments/" + y.id
	return &y
}
func (x *payrollCase) group326(code string) planBody {
	return x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": code, "name": code + "薪资组", "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 25}, f.NewID(), 200)
}
func (m *queryManager) issue326(role string, group planBody) string {
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: group["employerId"].(string)}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
	return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}, 200)["target"].(string)
}
func (m *queryManager) employment326(x *payrollCase) {
	m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','employment.read',ARRAY['arrangement','basis'],NULL,NULL,NULL,$4,NULL,false,NULL,NULL,NULL)", m.instance, m.account, f.NewID(), x.id)
}
func sort326(xs []*payrollCase) {
	slices.SortFunc(xs, func(a, b *payrollCase) int { return cmp.Compare(a.sample.person, b.sample.person) })
}
func (m *queryManager) expectMay326(payer string, page int, search string, want ...*payrollCase) []any {
	m.t.Helper()
	path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=" + strconv.Itoa(page)
	if search != "" {
		path += "&q=" + search
	}
	resp := m.clerk.call("GET", path, nil, "", 200)
	got := resp["items"].([]any)
	offset := (page - 1) * 20
	if len(resp) != 3 || resp["hasMore"] != (len(want) > offset+20) || int(resp["page"].(float64)) != page || len(got) != min(20, len(want)-offset) {
		m.t.Fatalf("分页错误 %d/%d %v", page, len(want), resp)
	}
	for i, v := range got {
		item := v.(planBody)
		id := want[i+offset].sample.person
		if len(item) != 6 || item["kind"] != "person" || item["payerId"] != payer || item["id"] != id || item["personId"] != id || item["capabilities"].(planBody)["opening"].(planBody)["allowed"] != false {
			m.t.Fatalf("人员或权限错误 %v", v)
		}
	}
	return got
}

// Deliberately expose only the single-person population port, keeping
// all other services, grants and original records unchanged.
type populationCandidates326 interface{ st.StatutoryCandidates }
type oneByOne326 struct {
	populationCandidates326
	st.StatutorySources
	st.InactiveAssignments
}

func (m *queryManager) comparePopulation326(first *payrollCase, payer string, list ...*payrollCase) {
	m.t.Helper()
	store := first.f.runtime.Payroll.(*paydb.Store)
	initial := store.BalancePosts
	if _, ok := initial.(st.StatutoryRoster); !ok {
		m.t.Fatal("未接批量名册")
	}
	defer func() { store.BalancePosts = initial }()
	read := func(path string, page int) []any {
		started := time.Now()
		complete := false
		defer func() {
			m.t.Logf("equivalence path=%s page=%d complete=%t elapsed=%s", path, page, complete, time.Since(started))
		}()
		items := m.expectMay326(payer, page, "", list...)
		complete = true
		return items
	}
	for page := 1; page <= 1+(len(list)-1)/20; page++ {
		store.BalancePosts = initial
		got := read("roster", page)
		store.BalancePosts = oneByOne326{initial, initial, initial.(st.InactiveAssignments)}
		ref := read("individual", page)
		if !reflect.DeepEqual(got, ref) {
			m.t.Fatal("逐人读取与合批名单不一致", page)
		}
	}
}

func TestPayrollSelection326(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员零")
	all := []*payrollCase{x, x.hire326(1), x.hire326(2)}
	sort326(all)
	y, z, x := all[0], all[1], all[2]
	east, west := x.group326("EAST"), x.group326("WEST")
	payer := x.sample.entity
	x.membership(east, may326, "甲五月", "")
	old := y.membership(west, "2025-06-01", "乙六月", "")
	m := x.newPeriodClerk()
	read := m.payrollRole("工资查阅", "payroll.read")
	acc := m.payrollRole("累计查阅", "payroll.accumulator.read")
	er := m.issue326(read, east)
	wr := m.issue326(read, west)
	m.issue326(acc, east)
	wa := m.issue326(acc, west)
	checked := false
	for _, grant := range viewMgmt(t, m.root, "grants?subject="+m.account).Grants {
		if grant.Purpose != "employment" {
			continue
		}
		for _, current := range viewMgmt(t, m.root, "grants?subject="+m.account+"&record="+grant.ID).Grants {
			if current.ID == grant.ID && strings.Contains(strings.Join(current.Diagnosis, " "), "已取得此项查阅权限") {
				checked = true
			}
		}
	}
	if !checked {
		t.Fatal("未解释获准查阅的指定任职")
	}
	m.expectMay326(payer, 1, "", x)
	y.membership(west, may326, "乙改为五月", old["revision"].(string))
	m.expectMay326(payer, 1, "", x)
	t.Log("01 05 只读末位，归组更正前后均为一人")
	z.membership(east, may326, "丙五月", "")
	m.employment326(z)
	m.expectMay326(payer, 1, "", z, x)
	m.comparePopulation326(x, payer, z, x)
	t.Log("02 首人拒读，后两人可见")
	m.revoke(wa)
	m.employment326(y)
	m.expectMay326(payer, 1, "", z, x)
	m.expectMay326(payer, 1, y.sample.person)
	m.comparePopulation326(x, payer, z, x)
	// The selector contract carries just the visible page and its next
	// page flag. The amount summary has its own person/payer authorization.
	nameSearch := m.grant(m.role("directory", "enterprise", m.enterprise), y.sample.person, "duty", nil)
	m.expectMay326(payer, 1, "%E5%90%88%E6%88%90")
	m.revoke(nameSearch)
	m.expectMay326(payer, 1, y.id)
	base := payrollAPI + "/choices?businessAt=" + may326 + "&payerId=" + payer + "&purpose=person"
	for _, extra := range []string{"&count=true", "&summary=true", "&export=csv"} {
		denied := m.clerk.call("GET", base+extra, nil, "", 400)
		if len(denied) != 2 || denied["code"] == nil || denied["message"] == nil {
			t.Fatal("非法参数返回了业务资料", denied)
		}
	}
	for _, suffix := range []string{"", "&assignmentId=" + y.id} {
		reply := m.clerk.call("GET", payrollAPI+"/balances?fromMonth=2025-05&toMonth=2025-05&payerId="+payer+"&personId="+y.sample.person+suffix, nil, "", 404)
		if len(reply) != 2 || reply["code"] != "M10_UNAVAILABLE" || reply["message"] != "所选工资资料不可用" {
			t.Fatal("累计汇总或任职分项泄露", reply)
		}
	}
	t.Log("03 仅缺累计，按人员、获权姓名、任职均无提示，无人员总数，汇总与分项同形隐藏，拒绝额外统计和导出参数")
	m.revoke(er)
	m.revoke(wr)
	m.issue326(acc, west)
	m.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
 VALUES($1,gen_random_uuid(),$2,'payroll_member',$3,'payroll.read',ARRAY['amount'],ARRAY[]::text[])`, m.instance, m.account, y.id)
	got := m.expectMay326(payer, 1, "", y)
	if got[0].(planBody)["label"] != "任职 "+y.id {
		t.Fatal(got)
	}
	name := m.grant(m.role("directory", "enterprise", m.enterprise), y.sample.person, "duty", nil)
	got = m.expectMay326(payer, 1, "", y)
	if !strings.Contains(got[0].(planBody)["label"].(string), "合成人员") {
		t.Fatal(got)
	}
	m.revoke(name)
	m.expectMay326(payer, 1, "%E5%90%88%E6%88%90")
	got = m.expectMay326(payer, 1, "", y)
	if got[0].(planBody)["label"] != "任职 "+y.id {
		t.Fatal("撤回姓名查阅后未降为任职标识")
	}
	t.Log("04 15 仅定向工资权与西组累计，姓名撤回保留任职")
	m.issue326(read, east)
	for i := 3; i <= 20; i++ {
		extra := x.hire326(i)
		extra.membership(east, may326, "分页", "")
		m.employment326(extra)
		all = append(all, extra)
		if len(all) == 20 {
			sort326(all)
			m.expectMay326(payer, 1, "", all...)
		}
	}
	sort326(all)
	for range 2 {
		for page := 1; page <= 2; page++ {
			m.expectMay326(payer, page, "", all...)
		}
	}
	m.comparePopulation326(x, payer, all...)
	t.Log("05 20 加 1，两轮无漏重")
	m.checkLast326(all[len(all)-1])
}

func (x *payrollCase) departments326() []string {
	b := x.b
	policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2024-01-01"}}, f.NewID(), 200)
	deps := []string{x.sample.dep}
	for _, code := range []string{"DISTRICT326", "TEAM326"} {
		row := departmentCreateBody(code, x.sample.bu)
		row["effectiveDate"], row["parentDepartmentId"] = "2024-01-01", deps[len(deps)-1]
		deps = append(deps, b.call("POST", "/api/v1/departments", row, f.NewID(), 201)["departmentId"].(string))
	}

	return deps
}
func (x *payrollCase) moveTo326(staff []*payrollCase, department, day string) {
	for _, y := range staff {
		path := "/api/v1/assignments/" + y.id
		head := x.b.call("GET", path+"?businessAt="+day, nil, "", 200)["sourceVersion"]
		x.b.call("POST", path+"/transfers", planBody{"expectedSourceVersion": head, "businessDate": day, "department": department, "job": x.sample.job, "notice": "部门调动"}, f.NewID(), 200)
	}
}
