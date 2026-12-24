//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	compdb "chnhcm.local/chnhcm/internal/contexts/compensation/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
)

type payScopeScenario struct {
	*queryManager
	operationsParent                                            string
	x                                                           assignmentFixture
	xu                                                          *queryManager
	main, secondary, operations, grade, a, b, role, wangGrant   string
	mainReadGrant, secondaryReadGrant, secondaryEmploymentGrant string
	clock                                                       *compdb.Store
}

func scopeOf(department, grade, plan string) *access.PayScope {
	s := &access.PayScope{Departments: []access.ScopeValue{{ID: department}}, Grades: []access.ScopeValue{}, PlanMode: "list", Plans: []access.ScopeValue{{ID: plan}}}
	if grade != "" {
		s.Grades = append(s.Grades, access.ScopeValue{ID: grade})
	}
	return s
}
func (m *queryManager) dutyRole(name, action string, fields ...string) string {
	if len(fields) == 0 {
		fields = []string{"effectiveDate", "planId", "componentId", "amount", "reason", "note"}
	}
	return m.cmd(m.root, access.ManagementCommand{Operation: "role.add", Version: &access.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{"basepay." + action, "basepay.use"}},
		NewScope:  &access.Definition{Kind: "scope", Name: "负责的任职", TargetKind: "enterprise", TargetID: m.enterprise},
		NewFields: &access.Definition{Kind: "fields", Name: "办理工资字段", Read: []string{"amount"}, Write: fields}}, 200)["target"].(string)
}
func (m *queryManager) duty(role string, s *access.PayScope, proxy bool) string {
	m.t.Helper()
	in := access.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, Source: "duty", PayScope: s}
	if proxy {
		until := time.Now().Add(time.Hour)
		in.Source = "proxy"
		in.Until = &until
	}
	return m.cmd(m.root, in, 200)["target"].(string)
}
func payPath(term string) string { return "/api/v1/compensation/assignments/" + term + "/base-pay" }
func payInput(w *browser, term, day, action, plan, amount string) planBody {
	w.f.t.Helper()
	v := w.call("GET", payPath(term)+"/context?businessAt="+day+"&action="+action+"&planId="+plan, nil, "", 200)
	basis, ok := v["selectedBasis"].(planBody)
	if !ok {
		w.f.t.Fatalf("missing %s plan for %s on %s, candidates %v", action, term, day, v["candidateCount"])
	}
	return planBody{"action": action, "effectiveDate": day, "expectedVersion": v["version"], "amount": amount, "reason": "年度调薪", "planId": plan, "componentId": basis["componentId"], "basisToken": basis["token"]}
}
func newPayScopeScenario(t *testing.T) *payScopeScenario {
	return payScopeWithSources(t, true)
}

func payScopeWithSources(t *testing.T, enterpriseSources bool) *payScopeScenario {
	t.Helper()
	return payScopeForPosts(t, enterpriseSources, false)
}

func payScopeForPosts(t *testing.T, enterpriseSources, mayTransfer bool) *payScopeScenario {
	t.Helper()
	const entry = "2026-11-01"
	x := setupDatedAssignment(t, entry, "陈禾")
	admin, f := x.h.b, x.h.f
	staff := staffing307{t, f, admin}
	grade := staff.create("grade", "P5", "")["id"].(string)
	p4 := staff.create("grade", "P4", "")["id"].(string)
	staff.correct("job", staff.detail("job", x.job, ""), planBody{"gradeIds": []string{grade, p4}}, nil, 200)
	anchor := departmentCreateBody("PARENT031", x.bu)
	anchor["name"] = "北岸事业处"
	parent := admin.call("POST", "/api/v1/departments", anchor, foundation.NewID(), 201)["departmentId"].(string)
	op := departmentCreateBody("OPS031", x.bu)
	op["parentDepartmentId"] = parent
	op["name"] = "运营部"
	dept := admin.call("POST", "/api/v1/departments", op, foundation.NewID(), 201)["departmentId"].(string)
	policy := admin.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	admin.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policy["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": entry}}, foundation.NewID(), 200)
	main := x.hire["assignment"].(string)
	head := func(id, day string) any {
		return admin.call("GET", "/api/v1/assignments/"+id+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	second := admin.call("POST", "/api/v1/assignments/"+main+"/additional-assignments", planBody{"expectedSourceVersion": head(main, entry), "from": entry, "parallel": false, "job": x.job, "department": dept, "notice": "合成运营部兼岗"}, foundation.NewID(), 200)["assignment"].(string)
	primaryGrade, minimum := grade, "7000"
	if mayTransfer {
		primaryGrade, minimum = p4, "5000"
	}
	for _, v := range [][3]string{{main, entry, primaryGrade}, {second, "2026-11-02", p4}, {second, "2026-12-16", grade}} {
		op := "grade-records"
		if v[1] == "2026-12-16" {
			op = "promotions"
		}
		admin.call("POST", "/api/v1/assignments/"+v[0]+"/"+op, planBody{"businessDate": v[1], "expectedSourceVersion": head(v[0], v[1]), "grade": v[2], "notice": "实际任用职级"}, foundation.NewID(), 200)
	}
	var rates []planBody
	for _, g := range []string{grade, p4} {
		r := admin.call("POST", rates210, planBody{"gradeId": g, "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "action": "CREATE", "effectiveDate": entry, "changes": planBody{"form": "RANGE", "minimum": minimum, "maximum": "12000", "guidance": "9000"}}, foundation.NewID(), 200)
		rates = append(rates, r)
	}
	var plans []string
	for _, code := range []string{"A031", "B031"} {
		basic := sourceRow210(grade, rates[0], "MONTH")
		basic["rates"] = []planBody{{"gradeId": grade, "rateId": rates[0]["objectId"]}, {"gradeId": p4, "rateId": rates[1]["objectId"]}}
		in := newPlan210(code, planBody{"mode": "ENTERPRISE"}, basic, fixed210("MEAL", "岗位津贴", "300", "MONTH"))
		in["effectiveDate"] = entry
		plans = append(plans, admin.call("POST", plans210, in, foundation.NewID(), 200)["objectId"].(string))
	}
	m := newQueryManager(f, x.bu)
	xu := *m
	pwd := foundation.NewID()
	xu.account = m.create("xu031", x.bu, pwd)
	xu.clerk = f.login("xu031", pwd)
	ep, read := m.role("employment", "enterprise", m.enterprise), m.role("basepay.history", "enterprise", m.enterprise)
	role := m.dutyRole("基本工资经办员 · 调薪", "adjust")
	p := &payScopeScenario{operationsParent: parent, queryManager: m, x: x, xu: &xu, main: main, secondary: second, operations: dept, grade: grade, a: plans[0], b: plans[1], role: role, clock: f.runtime.Compensation.(*compdb.Store)}
	for _, term := range []string{main, second} {
		f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','first','adjust','use'])", f.instance, admin.subject, term)
		if enterpriseSources || term == main {
			admin.call("POST", payPath(term), payInput(admin, term, "2026-11-30", "FIRST", p.a, "8000"), foundation.NewID(), 200)
		}
		for _, who := range []*queryManager{m, &xu} {
			employment := who.grant(ep, term, "duty", nil)
			readID := who.grant(read, term, "duty", nil)
			if who == m {
				if term == main {
					p.mainReadGrant = readID
				} else {
					p.secondaryReadGrant, p.secondaryEmploymentGrant = readID, employment
				}
			}
		}
	}
	if enterpriseSources {
		for _, who := range []*queryManager{m, &xu} {
			f.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
 SELECT instance_id,gen_random_uuid(),$2,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action IN ('compplan.read','graderate.read','graderate.reference','grade.read')`, admin.subject, who.account)
		}
	}
	p.wangGrant = m.duty(role, scopeOf(dept, grade, p.a), false)
	xu.duty(role, scopeOf(x.dep, "", p.b), false)
	p.today("2026-12-16")
	t.Cleanup(pairDepartmentClock(&p.clock.Guard, &p.clock.Clock))
	return p
}
func (p *payScopeScenario) today(day string) {
	now, e := time.ParseInLocation(time.DateOnly, day, foundation.Shanghai)
	must(p.t, e)
	p.clock.Clock = func() time.Time { return now }
}
func (p *payScopeScenario) count(term, key string) (int, int) {
	return p.scalar("SELECT count(*) FROM compensation.award_revision WHERE assignment_id=$1 AND action='ADJUST'", term), p.scalar("SELECT count(*) FROM compensation.award_receipt WHERE submission_id=$1", key)
}

func (p *payScopeScenario) salaryFacts(term string) string {
	p.t.Helper()
	var facts string
	err := p.admin.QueryRow(p.ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY revision) FROM compensation.award_revision r WHERE assignment_id=$1),
 (SELECT jsonb_agg(to_jsonb(p) ORDER BY start_date) FROM compensation.award_period p WHERE assignment_id=$1),
 (SELECT head FROM compensation.award_timeline WHERE assignment_id=$1),
 (SELECT jsonb_agg(to_jsonb(e) ORDER BY revision) FROM compensation.award_outbox e WHERE assignment_id=$1))::text`, term).Scan(&facts)
	must(p.t, err)
	return facts
}

func TestBasePayScopeAssignmentAndDelegation(t *testing.T) {
	p := newPayScopeScenario(t)
	const day = "2026-12-16"
	check := func(who *queryManager, term string, expected ...string) {
		t.Helper()
		v := who.clerk.call("GET", payPath(term)+"/context?businessAt="+day+"&action=ADJUST", nil, "", 200)
		if int(v["candidateCount"].(float64)) != len(expected) {
			t.Fatalf("candidate count %v expected %d", v["candidateCount"], len(expected))
		}
		if len(expected) > 0 && v["candidates"].([]any)[0].(planBody)["planId"] != expected[0] {
			t.Fatal("wrong eligible plan")
		}
	}
	submit := func(who *queryManager, term, plan string, want int) {
		t.Helper()
		key := foundation.NewID()
		old, _ := p.count(term, key)
		in := payInput(p.x.h.b, term, day, "ADJUST", plan, "8500")
		who.clerk.call("POST", payPath(term), in, key, want)
		added, receipt := p.count(term, key)
		n := 0
		if want == 200 {
			n = 1
		}
		if added-old != n || receipt != n {
			t.Fatalf("核定 %+d, 成功回执 %d", added-old, receipt)
		}
	}
	// On the first day the secondary assignment exists but has no recorded grade.
	p.today("2026-11-01")
	check(p.queryManager, p.secondary)
	submit(p.queryManager, p.secondary, p.a, 403)
	p.today("2026-12-15")
	for _, term := range []string{p.main, p.secondary} {
		check(p.queryManager, term)
		submit(p.queryManager, term, p.a, 403)
	}
	p.today(day)
	check(p.queryManager, p.main)
	check(p.queryManager, p.secondary, p.a)
	check(p.xu, p.main, p.b)
	check(p.xu, p.secondary)
	submit(p.queryManager, p.main, p.a, 403)
	submit(p.queryManager, p.secondary, p.b, 403)
	submit(p.xu, p.main, p.a, 403)
	first := p.dutyRole("首次定薪", "first")
	p.duty(first, scopeOf(p.operations, p.grade, p.b), false)
	check(p.queryManager, p.secondary, p.a)
	submit(p.queryManager, p.secondary, p.b, 403)
	t.Run("basic pay duty keeps individual allowances separate", func(t *testing.T) {
		path := "/api/v1/compensation/assignments/" + p.secondary + "/allowances"
		v := p.clerk.call("GET", path+"?businessAt="+day, nil, "", 200)
		if v["canWrite"] != false || len(v["choices"].([]any)) != 0 {
			t.Fatal("基本工资职责带出了个人待遇办理或候选", v)
		}
		approved := p.x.h.b.call("GET", path+"?businessAt="+day, nil, "", 200)
		for _, raw := range approved["choices"].([]any) {
			part := raw.(planBody)
			if part["planId"] != p.b {
				continue
			}
			body := planBody{"planId": p.b, "componentId": part["componentId"], "planRevision": part["planRevision"], "payAssignment": p.secondary, "from": day, "mode": "FIXED", "amount": "300"}
			revs := p.scalar("SELECT count(*) FROM compensation.allowance_revision")
			receipts := p.scalar("SELECT count(*) FROM compensation.allowance_receipt")
			p.clerk.call("POST", path, body, foundation.NewID(), 403)
			if revs != p.scalar("SELECT count(*) FROM compensation.allowance_revision") || receipts != p.scalar("SELECT count(*) FROM compensation.allowance_receipt") {
				t.Fatal("拒绝后新增了待遇核给或回执")
			}
			p.x.h.b.call("POST", path, body, foundation.NewID(), 200)
			return
		}
		t.Fatal("原有待遇经办人的合格计划缺少岗位津贴")
	})
	p.checkDelegation()
	t.Run("本职与代理的调薪范围", func(t *testing.T) {
		checkPreview := func(scope *access.PayScope, matching bool) {
			t.Helper()
			proxy := p.duty(p.role, scope, true)
			cmd := access.ManagementCommand{Request: foundation.NewID(), Instance: p.instance, Operation: "grant.revoke", Subject: p.account, ID: proxy, Revision: 1}
			result, err := json.Marshal(p.root.call("POST", "/api/v1/access/preview", cmd, "", 200))
			must(t, err)
			wantPlan := "全部合格计划"
			if scope.PlanMode == "list" {
				wantPlan = map[string]string{p.a: "A031", p.b: "B031"}[scope.Plans[0].ID]
			}
			if !strings.Contains(string(result), "运营部") || !strings.Contains(string(result), "P5") || !strings.Contains(string(result), wantPlan) {
				t.Fatal("调薪范围不完整", string(result))
			}
			if strings.Contains(string(result), "仍有另一份") != matching || strings.Contains(string(result), "未找到可完整接替") == matching {
				t.Fatal("调薪范围接替判断不符", string(result))
			}
			view := viewMgmt(t, p.root, "grants?subject="+p.account+"&panel=grants&record="+proxy)
			for _, g := range view.Grants {
				if g.ID == proxy {
					if strings.Contains(strings.Join(g.Diagnosis, " "), "本职和代理可能重叠") != matching {
						t.Fatal("调薪范围重叠提示不符", g.Diagnosis)
					}
					p.revoke(proxy)
					return
				}
			}
			t.Fatal("未定位调薪代理")
		}
		checkPreview(scopeOf(p.operations, p.grade, p.b), false)
		all := scopeOf(p.operations, p.grade, p.a)
		all.PlanMode, all.Plans = "all", []access.ScopeValue{}
		checkPreview(all, false)
		checkPreview(scopeOf(p.operations, p.grade, p.a), true)
		check(p.queryManager, p.secondary, p.a)
	})
	other := p.duty(p.role, scopeOf(p.x.dep, p.grade, p.b), false)
	check(p.queryManager, p.main, p.b)
	check(p.queryManager, p.secondary, p.a)
	submit(p.queryManager, p.secondary, p.b, 403)
	submit(p.queryManager, p.secondary, p.a, 200)
	p.revoke(p.wangGrant)
	check(p.queryManager, p.main, p.b)
	p.revoke(other)
	check(p.queryManager, p.secondary)
	check(p.xu, p.main, p.b)
	submit(p.xu, p.main, p.b, 200)
}
func (p *payScopeScenario) checkDelegation() {
	p.t.Helper()
	pwd := foundation.NewID()
	manager := p.create("limited031", p.owner, pwd)
	limited := p.login("limited031", pwd)
	scope := scopeOf(p.operations, p.grade, p.a)
	p.cmd(p.root, access.ManagementCommand{Operation: "mandate.issue", Subject: manager, Limit: &access.ManagementLimit{Role: p.role, Owner: p.owner, Rights: []string{"assign"}, PayScope: scope}}, 200)
	for _, dim := range []string{"departments", "grades", "plans"} {
		page := limited.call("POST", "/api/v1/access/scope-candidates", access.ScopeSearch{Subject: p.account, Role: p.role, Page: 1, Dimension: dim, Draft: &access.PayScope{Departments: []access.ScopeValue{}, Grades: []access.ScopeValue{}, Plans: []access.ScopeValue{}, PlanMode: "list"}}, "", 200)
		if page["total"] != 1.0 || page["allPlans"] != false {
			p.t.Fatal("委派候选或计数超界", page)
		}
	}
	const ancestor = "北岸事业处"
	contains := func(v any) bool { b, e := json.Marshal(v); must(p.t, e); return strings.Contains(string(b), ancestor) }
	candidates := func(search string, want float64, see bool) {
		page := limited.call("POST", "/api/v1/access/scope-candidates", access.ScopeSearch{
			Subject: p.account, Role: p.role, Page: 1, Dimension: "departments", Search: search,
			Draft: &access.PayScope{Departments: []access.ScopeValue{}, Grades: []access.ScopeValue{}, Plans: []access.ScopeValue{}, PlanMode: "list"},
		}, "", 200)
		if page["total"] != want || contains(page) != see {
			p.t.Fatal("上级引用权、搜索和总数不一致", search, page)
		}
	}
	candidates("", 1, false)
	candidates(ancestor, 0, false)
	query131Grant(p.t, p.fixture, limited, "department", p.operationsParent, "department.reference.read", []string{"code"})
	candidates(ancestor, 0, false)
	query131Grant(p.t, p.fixture, limited, "department", p.operationsParent, "department.reference.read", []string{"name"})
	candidates(ancestor, 1, true)
	p.exec("DELETE FROM access.subject_grant WHERE instance_id=$1 AND principal_id=$2 AND action='department.reference.read'", p.instance, manager)
	candidates(ancestor, 0, false)
	for _, s := range []*access.PayScope{scopeOf(p.x.dep, p.grade, p.a), scopeOf(p.operations, p.grade, p.b), scopeOf(p.operations, "", p.a), {Departments: scope.Departments, Grades: scope.Grades, PlanMode: "all", Plans: []access.ScopeValue{}}} {
		p.cmd(limited, access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: p.role, Source: "duty", PayScope: s}, 403)
	}
	in := access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: p.role, Source: "duty", PayScope: scope}
	in.Request = foundation.NewID()
	in.Instance = p.instance
	cred := resultCredentials(p.t, limited)
	unchanged := func() {
		if !reflect.DeepEqual(in.PayScope, scopeOf(p.operations, p.grade, p.a)) {
			p.t.Fatal("取件后原请求出现未提交的内容")
		}
	}
	for i := range 2 {
		if i > 0 {
			p.x.h.b.call("POST", "/api/v1/departments", departmentCreateBody("EXTRA031", p.x.bu), foundation.NewID(), 201)
			in.Request = foundation.NewID()
		}
		p.t.Log("受托范围全入口，当前部门数", p.scalar("SELECT count(*) FROM organization.department WHERE instance_id=$1", p.instance))
		observed, measure := p.scopeTrace327()
		selected, e := observed.ScopeCandidates(p.ctx, cred, access.ScopeSearch{
			Subject: p.account, Role: p.role, Page: 1, Dimension: "departments", Draft: &access.PayScope{PlanMode: "list"},
		})
		must(p.t, e)
		if selected.Total != 1 || contains(selected) {
			p.t.Fatal("计量入口范围不符")
		}
		measure("候选", 0, 1)
		preview, e := observed.PreviewManagement(p.ctx, cred, in)
		must(p.t, e)
		unchanged()
		if contains(preview) {
			p.t.Fatal("预览带出不可见的上级")
		}
		measure("预览", 1, 1)
		first, e := observed.Manage(p.ctx, cred, in)
		must(p.t, e)
		unchanged()
		measure("授予", 1, 1)
		second, e := observed.Manage(p.ctx, cred, in)
		must(p.t, e)
		if second.Target != first.Target {
			p.t.Fatal("按号结果变化")
		}
		measure("重送", 1, 1)
		id := p.cmd(limited, in, 200)["target"].(string)
		if first.Target != id {
			p.t.Fatal("原号重送新增授权")
		}
		unchanged()
		path := "grants?subject=" + p.account + "&record=" + id
		current := viewMgmt(p.t, limited, path)
		if contains(current) || !slices.ContainsFunc(current.Grants, func(g access.ManagedGrant) bool { return g.ID == id }) {
			p.t.Fatal("按号回显范围不符")
		}
		if hidden := viewMgmt(p.t, limited, "grants?subject="+p.account+"&q="+ancestor); hidden.Total != 0 || contains(hidden) {
			p.t.Fatal("搜索泄露持久化路径")
		}
		if !contains(viewMgmt(p.t, p.root, path)) {
			p.t.Fatal("原件丢失祖先")
		}

		p.cmd(limited, access.ManagementCommand{Operation: "grant.revoke", Subject: p.account, ID: id, Revision: 1}, 200)
		limited.call("GET", payPath(p.secondary), nil, "", 404)
	}
}

type salaryBarrier struct {
	access.BasePayAuthorizer
	once           sync.Once
	ready, release chan struct{}
}

func (s *salaryBarrier) BasePayRights(ctx context.Context, subject string, t access.QueryTerm) (access.BasePayRights, error) {
	r, e := s.BasePayAuthorizer.BasePayRights(ctx, subject, t)
	if e == nil {
		s.once.Do(func() {
			close(s.ready)
			select {
			case <-s.release:
			case <-ctx.Done():
			}
		})
	}
	return r, e
}
func TestBasePayScopeTwoSessions(t *testing.T) {
	for _, order := range []string{"revoke-first", "save-first", "proxy-only"} {
		t.Run(order, func(t *testing.T) {
			p := newPayScopeScenario(t)
			term := p.secondary
			in := payInput(p.clerk, term, "2026-12-16", "ADJUST", p.a, "8500")
			before := p.salaryFacts(term)
			key := foundation.NewID()
			grant := p.wangGrant
			if order == "proxy-only" {
				grant = p.duty(p.role, scopeOf(p.operations, p.grade, p.a), true)
			}
			revoke := access.ManagementCommand{Instance: p.instance, Operation: "grant.revoke", Subject: p.account, ID: grant, Revision: 1, Request: foundation.NewID()}
			type answer struct {
				status int
				e      error
			}
			start := func(b *browser, path string, body any, id string) chan answer {
				done := make(chan answer, 1)
				go func() { code, _, e := b.response("POST", path, body, id); done <- answer{code, e} }()
				return done
			}
			ready, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			var save, retract chan answer
			if order == "save-first" {
				old := p.clock.PayAccessControl
				p.clock.PayAccessControl = &salaryBarrier{BasePayAuthorizer: old, ready: ready, release: release}
				defer func() { p.clock.PayAccessControl = old }()
				save = start(p.clerk, payPath(term), in, key)
			} else {
				store := p.runtime.Management.(*accessdb.Store)
				directory := store.Targets
				var once sync.Once
				store.Targets = func(ctx context.Context, ids []string) ([]access.Target, error) {
					once.Do(func() {
						close(ready)
						select {
						case <-release:
						case <-ctx.Done():
						}
					})
					return directory(ctx, ids)
				}
				defer func() { store.Targets = directory }()
				retract = start(p.root, "/api/v1/access/commands", revoke, "")
			}
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				t.Fatal("首会话未取得守卫")
			}
			// 第二笔请求尚未启动，先记下持有守卫的数据库连接。
			holder := p.scalar(`SELECT pid FROM pg_stat_activity WHERE datname=current_database()
				AND usename='chnhcm_api' AND state='idle in transaction'`)
			if save == nil {
				save = start(p.clerk, payPath(term), in, key)
			} else {
				retract = start(p.root, "/api/v1/access/commands", revoke, "")
			}
			deadline := time.Now().Add(2 * time.Second)
			var waiter int
			for {
				waiter = p.scalar(`SELECT coalesce((SELECT pid FROM pg_stat_activity
					WHERE datname=current_database() AND usename='chnhcm_api'
					AND $1::integer = ANY(pg_blocking_pids(pid))), 0)`, holder)
				if waiter != 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("次会话没有等待首会话 %d", holder)
				}
				time.Sleep(10 * time.Millisecond)
			}
			unblock()
			want, n := 200, 1
			if order == "revoke-first" {
				want, n = 403, 0
			}
			if r := <-retract; r.e != nil || r.status != 200 {
				t.Fatalf("撤销返回 %d，传输错误 %v", r.status, r.e)
			}
			if r := <-save; r.e != nil || r.status != want {
				t.Fatalf("保存返回 %d，预期 %d，传输错误 %v", r.status, want, r.e)
			}
			p.root.call("GET", "/api/v1/access/submissions/"+revoke.Request, nil, "", 200)
			if n == 0 && p.salaryFacts(term) != before {
				t.Fatal("被拒的工资请求改变了原修订、有效段、时间轴或事实事件")
			}
			if n == 1 {
				p.clerk.call("POST", payPath(term), in, key, 200)
			}
			if order == "save-first" {
				after := p.salaryFacts(term)
				later := payInput(p.x.h.b, term, "2026-12-17", "ADJUST", p.a, "8600")
				newKey := foundation.NewID()
				p.clerk.call("POST", payPath(term), later, newKey, 403)
				if _, receipts := p.count(term, newKey); receipts != 0 || p.salaryFacts(term) != after {
					t.Fatal("撤权后的新号办理改变了工资或留下成功回执")
				}
				receipt := "/api/v1/compensation/award-receipts/" + key
				award := p.clerk.call("GET", receipt, nil, "", 200)["award"].(planBody)
				if award["amount"] != "8500.00" || award["basis"] != nil {
					t.Fatal("原号回执的金额或制度历史字段披露有误")
				}
				if p.scalar(`SELECT count(*) FROM compensation.award_receipt q
 JOIN compensation.award_revision r USING(instance_id,award_id,revision)
 WHERE q.submission_id=$1 AND r.assignment_id=$2 AND q.subject_id=r.operator_id AND r.operator_id=$3
 AND r.basis_plan_id=$4 AND r.revision=$5`, key, term, p.account, p.a, award["revision"]) != 1 {
					t.Fatal("原号未命中原办理人、原修订及实际采用的计划")
				}
				p.revoke(p.secondaryReadGrant)
				p.clerk.call("GET", receipt, nil, "", 404)
				p.clerk.call("GET", payPath(term), nil, "", 404)
			}
			if a, b := p.count(term, key); a != n || b != n {
				t.Fatalf("新增核定 %d，成功回执 %d", a, b)
			}
			if order == "proxy-only" {
				proxy := p.duty(p.role, scopeOf(p.operations, p.grade, p.a), true)
				p.revoke(p.wangGrant)
				p.duty(p.role, scopeOf(p.x.dep, p.grade, p.a), false)
				p.duty(p.role, scopeOf(p.operations, p.grade, p.b), false)
				p.duty(p.dutyRole("首次定薪", "first"), scopeOf(p.operations, p.grade, p.a), false)
				later := payInput(p.clerk, term, "2026-12-17", "ADJUST", p.a, "8600")
				p.revoke(proxy)
				before := p.salaryFacts(term)
				newKey := foundation.NewID()
				p.clerk.call("POST", payPath(term), later, newKey, 403)
				if _, receipts := p.count(term, newKey); receipts != 0 || p.salaryFacts(term) != before {
					t.Fatal("仅余不同部门、计划或动作的本职时产生了新工资")
				}
			}
			t.Logf("%s 撤销号 %s 工资号 %s 新核定 %d 成功回执 %d，数据库连接 %d 等待 %d", order, revoke.Request, key, n, n, waiter, holder)
		})
	}
}

func TestBasePayScopedProxyExpiresBeforeCommit(t *testing.T) {
	p := newPayScopeScenario(t)
	p.revoke(p.wangGrant)
	term := p.secondary
	in := payInput(p.x.h.b, term, "2026-12-16", "ADJUST", p.a, "8500")
	old := p.clock.PayAccessControl
	defer func() { p.clock.PayAccessControl = old }()
	for _, keepDuty := range []bool{false, true} {
		if keepDuty {
			p.duty(p.role, scopeOf(p.operations, p.grade, p.a), false)
		}
		var until time.Time
		must(t, p.admin.QueryRow(p.ctx, "SELECT clock_timestamp()+interval '2 seconds'").Scan(&until))
		p.cmd(p.root, access.ManagementCommand{Operation: "grant.issue", Subject: p.account, Role: p.role, Source: "proxy", Until: &until, PayScope: scopeOf(p.operations, p.grade, p.a)}, 200)
		ready, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		resume := func() { once.Do(func() { close(release) }) }
		defer resume()
		p.clock.PayAccessControl = &salaryBarrier{BasePayAuthorizer: old, ready: ready, release: release}
		key := foundation.NewID()
		type outcome struct {
			code int
			err  error
		}
		done := make(chan outcome, 1)
		go func() { code, _, e := p.clerk.response("POST", payPath(term), in, key); done <- outcome{code, e} }()
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Fatal("工资请求未进入守卫")
		}
		var live bool
		must(t, p.admin.QueryRow(p.ctx, "SELECT clock_timestamp()<$1::timestamptz", until).Scan(&live))
		if !live {
			t.Fatal("工资请求取得守卫时代理已经到期")
		}
		_, e := p.admin.Exec(p.ctx, "SELECT pg_sleep(greatest(0,extract(epoch from ($1::timestamptz-clock_timestamp())))::double precision+0.05)", until)
		must(t, e)
		resume()
		want, n := 403, 0
		if keepDuty {
			want, n = 200, 1
		}
		result := <-done
		if result.err != nil || result.code != want {
			t.Fatalf("保留本职 %t，得到 %d %v", keepDuty, result.code, result.err)
		}
		if a, b := p.count(term, key); a != n || b != n {
			t.Fatalf("保留本职 %t，核定/回执 %d/%d", keepDuty, a, b)
		}
	}
}

func TestOrdinaryAwardCorrection228(t *testing.T) {
	p := newPayScopeScenario(t)
	const day = "2026-12-16"
	post := p.secondary
	path := payPath(post)
	orig := p.clerk.call("POST", path, payInput(p.clerk, post, day, "ADJUST", p.a, "8500"), foundation.NewID(), 200)["award"].(planBody)
	role := p.dutyRole("更正个人核定金额", "correct", "effectiveDate", "planId", "componentId", "amount", "reason")
	p.duty(role, scopeOf(p.operations, p.grade, p.a), false)
	query := "?businessAt=" + day + "&action=CORRECT&selectedAwardId=" + orig["awardId"].(string) + "&expectedRevision=" + orig["revision"].(string) + "&planId=" + p.a
	view := p.clerk.call("GET", path+"/context"+query, nil, "", 200)
	basis := view["selectedBasis"].(planBody)
	in := planBody{"action": "CORRECT", "effectiveDate": day, "awardId": orig["awardId"], "expectedRevision": orig["revision"], "expectedVersion": view["version"], "amount": "8550", "planId": p.a, "componentId": basis["componentId"], "basisToken": basis["token"]}
	key := foundation.NewID()
	in["note"] = "旧表单的说明"
	p.clerk.call("POST", path, in, key, 403)
	if _, receipts := p.count(post, key); receipts != 0 {
		t.Fatal("无字段写权的旧表单留下回执")
	}
	delete(in, "note")
	saved := p.clerk.call("POST", path, in, foundation.NewID(), 200)["award"].(planBody)
	if saved["awardId"] != orig["awardId"] || saved["revision"] == orig["revision"] || saved["amount"] != "8550.00" {
		t.Fatal("普通更正没有保留工资身份或金额", saved)
	}
	old := p.clerk.call("GET", "/api/v1/compensation/awards/"+orig["awardId"].(string)+"/revisions/"+orig["revision"].(string), nil, "", 200)
	if old["amount"] != "8500.00" {
		t.Fatal("更正前金额未按原号保留", old)
	}
	t.Logf("核定 %s，原修订 %s，普通更正修订 %s，无说明写权角色可更正原金额", orig["awardId"], orig["revision"], saved["revision"])
}
