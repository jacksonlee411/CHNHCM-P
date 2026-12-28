//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Independent analogue of the 324 regular July calculation. The legal
// registrations and rates are shared. Every person has their own payroll,
// employment, enrollment, payment, identity and opening records.
type sources331 struct {
	pool             *pgxpool.Pool
	sideDuty334      string
	runDuty, runRole string
	manager          *queryManager
	*batch331
	through                             string
	management                          *managementFixture
	social                              *contribdb.Store
	with                                func(statutoryAction327) error
	grant                               func(string, string, string, string, string, string) string
	withholding, employer, contribution string
	accounts                            map[string]c.Source
	registration                        tax.Source
	assessmentDuty                      string
	loginPassword                       string
}
type rate331 struct {
	scheme, kind       string
	employee, employer int
}

func rates331() []rate331 {
	return []rate331{{"social", "pension", 800, 1600}, {"social", "medical", 200, 900}, {"social", "unemployment", 50, 50}, {"social", "injury", 0, 20}, {"housing", "housing", 500, 500}}
}
func (v *batch331) setup() *sources331 { return v.setupUntil("2025-08-01") }
func (v *batch331) setupUntil(through string) *sources331 {
	x := v.primary
	t, db, id, entity, day := x.t, x.f, f.NewID, x.sample.entity, "2025-07-01"
	t.Helper()
	store := db.runtime.Payroll.(*paydb.Store)
	s := &sources331{pool: db.runtime.Pool, batch331: v, through: through, social: store.Contributions.(*contribdb.Store), accounts: map[string]c.Source{}}
	pwd := id()
	_, e := bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: id(), Operation: "bootstrap", Login: "security", Password: pwd, Reason: "整组净薪联验", Operator: "合成实例管理", MaxProxyDays: new(7)})
	must(t, e)
	m := &managementFixture{db, db.login("security", pwd), pwd}
	s.management = m
	pwd = id()
	subject := m.create("statutory331", db.instance, pwd)
	clerk := m.login("statutory331", pwd)
	s.loginPassword = pwd
	s.grant = func(who, scope, target, action, read, write string) string {
		return firstIssue(m, who, firstRole(a.Definition{TargetKind: scope, TargetID: target, StatutoryAt: a.OptionalText(day)}, action, read, write), nil)
	}
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	s.with = func(fn statutoryAction327) error {
		return pgx.BeginFunc(db.ctx, s.pool, func(tx pgx.Tx) error {
			g, e := store.Guard(db.ctx, tx, f.Credentials{Token: clerk.client.Jar.Cookies(origin)[0].Value, CSRF: clerk.csrf, Write: true})
			if e != nil {
				return e
			}
			ctx := dbtx.With(g.Bind(db.ctx), tx)
			op, e := store.RegularTax(ctx, g)
			if e != nil {
				return e
			}
			if e = fn(ctx, g, op.(*taxdb.Operator)); e != nil {
				return e
			}
			return g.RecordSessionActivity(ctx)
		})
	}
	s.grant(subject, "contribution_principal", entity, "contribution.setup.read", "contributionSetup", "")
	s.grant(subject, "contribution_principal", entity, "contribution.setup", "", "contributionSetup")
	s.grant(subject, "tax_principal", entity, "tax.setup.read", "taxSetup", "")
	s.grant(subject, "tax_principal", entity, "tax.setup", "", "taxSetup")
	must(t, s.with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
		owners, err := op.Choices(ctx, tax.Browse{Purpose: "principal", BusinessAt: day, Page: 1})
		if err != nil {
			return err
		}
		for _, item := range owners.Items {
			if item.ID == entity && item.Capabilities["create"].Allowed {
				s.withholding = item.SourceVersion
			}
		}
		for kind, dst := range map[string]*string{"principal": &s.contribution, "employer": &s.employer} {
			list, e := s.social.Choices(ctx, g, c.Browse{Purpose: kind, Page: 1, BusinessAt: day})
			if e != nil {
				return e
			}
			for _, item := range list.Items {
				if item.ID == entity {
					*dst = item.SourceVersion
				}
			}
			if !f.ValidID(*dst) {
				return fmt.Errorf("缺少参缴责任主体 %s", kind)
			}
		}
		if !f.ValidID(s.withholding) {
			return fmt.Errorf("缺少扣缴责任主体")
		}
		return nil
	}))
	for _, scheme := range []string{"social", "housing"} {
		rate := 20
		if scheme == "housing" {
			rate = 500
		}
		acct := s.save("account", c.SourceValue{PurposeVersion: s.contribution, Account: &c.AccountInput{Employer: entity, EmployerPurposeVersion: s.employer, Region: "SH", Scheme: scheme, Code: "REG-" + scheme, Name: scheme, Unit: &rate}})
		s.accounts[scheme] = acct
		s.grant(subject, "contribution_account_all", acct.ID, "contribution.read", "contributionBasis contributionEmployerAmount", "")
		s.grant(subject, "contribution_account_all", acct.ID, "contribution.enroll", "", "contributionBasis")
		s.grant(subject, "contribution_account_all", acct.ID, "contribution.determine", "", "")
	}
	for _, item := range rates331() {
		lower := int64(738400)
		if item.scheme == "housing" {
			lower = 269000
		}
		s.save("policy", c.SourceValue{PurposeVersion: s.contribution, Policy: &c.PolicyInput{Kind: item.kind, Region: "SH", Published: day, Reference: "合成政策 " + item.kind, Lower: &lower, Upper: new(int64(3692100)), Employee: &item.employee, Employer: &item.employer}})
	}
	s.registration = s.saveTax("registration", tax.SourceValue{PurposeVersion: s.withholding, Registration: &tax.Registration{Region: "SH", Number: "T1"}})
	scope := s.registration.Scope
	s.grant(subject, "tax_withholding_all", scope, "tax.read", "taxBasis", "")
	s.grant(subject, "tax_withholding_all", scope, "tax.opening", "", "taxOpening")
	s.grant(subject, "tax_withholding_all", scope, "tax.identity", "", "taxBasis")
	s.assessmentDuty = s.grant(subject, "tax_withholding_all", scope, "tax.evaluate", "", "")
	v.actor = clerk
	manager := &queryManager{managementFixture: m, account: subject, clerk: clerk}
	must(t, db.admin.QueryRow(db.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", db.instance).Scan(&manager.enterprise))
	enterprise := a.Definition{TargetKind: "enterprise", TargetID: manager.enterprise}
	firstIssue(m, subject, firstRole(enterprise, "legalentity.read", "name", ""), nil)
	firstIssue(m, subject, firstRole(enterprise, "legalpurpose.check", "rule", ""), nil)
	manager.issue326(manager.payrollRole("工资核对", "payroll.read"), x.group)
	s.manager = manager
	s.runRole = manager.payrollRole("整组核算", "payroll.run")
	s.runDuty = manager.issue326(s.runRole, x.group)
	if len(v.staff) > 10 || through == "2025-09-01" {
		// For capacity fixtures, use the same real directed grants as a
		// migrated assignment. This is setup only. Every timed request still
		// resolves its actual X03 rows and applies the ordinary payroll checks.
		s.grantStaff(0)
	} else {
		for _, purpose := range []string{"employment", "basepay.history"} {
			role := manager.role(purpose, "enterprise", manager.enterprise)
			for i, who := range v.staff {
				name := fmt.Sprintf("合成人员%04d", i+1)
				manager.grantMatching(role, who.id, "duty", nil, name)
				if i == 0 {
					sideGrant := manager.grantMatching(role, v.side.id, "duty", nil, name)
					if purpose == "employment" {
						s.sideDuty334 = sideGrant
					}
				}
			}
		}

	}
	s.saveTax("policy", tax.SourceValue{Scope: scope, PurposeVersion: s.withholding, Policy: &tax.Policy{Region: "SH", Published: "2025-01-01", Reference: "合成税率", MonthlyExpense: 500000, Brackets: []tax.Bracket{{Ceiling: 3600000, Rate: 300}, {Ceiling: 14400000, Rate: 1000, Quick: 252000}, {Ceiling: 30000000, Rate: 2000, Quick: 1692000}, {Ceiling: 42000000, Rate: 2500, Quick: 3192000}, {Ceiling: 66000000, Rate: 3000, Quick: 5292000}, {Ceiling: 96000000, Rate: 3500, Quick: 8592000}, {Rate: 4500, Quick: 18192000}}}})
	return s
}
func (s *sources331) grantStaff(offset int) {
	db, subject := s.primary.f, s.actor.subject
	var ids []string
	for _, member := range s.extra[(offset+99)/100:] {
		ids = append(ids, member.id)
	}
	for _, member := range s.staff[offset:] {
		ids = append(ids, member.id)
	}
	db.exec(`SELECT access.import_query_grant($1,$2,gen_random_uuid(),'migration',op,permissions,NULL,NULL,NULL,assignment,NULL,false,NULL,NULL,NULL)
   FROM unnest($3::uuid[]) term(assignment)
   CROSS JOIN (VALUES ('employment.read',ARRAY['arrangement','basis']),
   ('employment.directory',ARRAY['arrangement','basis']),
   ('basepay.read',ARRAY['amount']),('basepay.history',ARRAY['amount','awardHistory'])) ops(op,permissions)`, db.instance, subject, ids)
}
func (s *sources331) save(kind string, input c.SourceValue) (row c.Source) {
	s.primary.t.Helper()
	input.Period = f.Period{From: "2025-07-01", Until: s.through}
	if kind == "proof" {
		if input.Proof.BusinessDay[:7] == "2025-07" {
			input.Period.Until = "2025-08-01"
		} else {
			input.Period.From = "2025-08-01"
		}
	}
	input.Authority = s.primary.sample.entity
	must(s.primary.t, s.with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
		var e error
		row, e = s.social.Maintain(ctx, g, kind, c.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: input})
		return e
	}))
	return
}
func (s *sources331) saveTax(kind string, input tax.SourceValue) (row tax.Source) {
	s.primary.t.Helper()
	input.Authority, input.Period = s.primary.sample.entity, f.Period{From: "2025-01-01", Until: "2028-01-01"}
	must(s.primary.t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		var e error
		row, e = op.Change(ctx, kind, f.NewID(), tax.SourceCommand{Action: "create", SourceValue: input})
		return e
	}))
	return
}
func (s *sources331) enroll(x *payrollCase) { s.enrollMonths(x, "2025-07") }
func (s *sources331) enrollMonths(x *payrollCase, months ...string) {
	x.t.Helper()
	var source string
	must(x.t, s.with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
		rows, e := s.social.Posts.StatutoryPeriods(ctx, x.sample.person, f.Period{From: "2025-07-01", Until: s.through})
		if e != nil {
			return e
		}
		for _, v := range rows {
			if v.Assignment == x.id && v.Person == x.sample.person && v.Employer == x.sample.entity {
				source = v.Source
			}
		}
		if !f.ValidID(source) {
			return fmt.Errorf("主岗来源不符")
		}
		return nil
	}))
	var revisions []string
	registrations := map[string]c.Source{}
	for _, item := range rates331() {
		acct := s.accounts[item.scheme]
		reg := s.save("enrollment", c.SourceValue{Enrollment: &c.EnrollmentInput{Account: acct.ID, AccountVersion: acct.Revision, Person: x.sample.person, Assignment: x.id, AssignmentSource: source, Kind: item.kind, Eligibility: "enrolled", IncomeYear: 2024, Declared: new(int64(1000000))}})
		revisions = append(revisions, reg.Revision)
		registrations[item.kind] = reg
	}
	for _, month := range months {
		for _, item := range rates331() {
			reg := registrations[item.kind]
			if item.employee > 0 {
				s.save("proof", c.SourceValue{Proof: &c.ProofInput{Enrollment: reg.ID, EnrollmentVersion: reg.Revision, Origin: "synthetic", Event: f.NewID(), Line: item.kind, Version: f.NewID(), Status: "paid", BusinessDay: month + "-23", Amount: new(int64(item.employee * 100))}})
			}
		}
		must(x.t, s.with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
			view, e := s.social.Determine(ctx, g, c.DetermineRequest{RequestID: f.NewID(), Assignment: x.id, Month: month, Enrollments: revisions})
			if e != nil {
				return e
			}
			if len(view.Items) != 5 {
				return fmt.Errorf("未核齐五项参缴义务")
			}
			return nil
		}))
	}
}
func (s *sources331) opening(x *payrollCase) tax.Source { return s.openThrough(x, 6) }
func (s *sources331) openThrough(x *payrollCase, last int) tax.Source {
	return s.openBeforePay(x, last, false)
}
func (s *sources331) openBeforePay(x *payrollCase, last int, separateJuly bool) tax.Source {
	scope, person := s.registration.Scope, x.sample.person
	s.saveTax("identity", tax.SourceValue{Scope: scope, Person: person, Identity: &tax.Identity{Assignment: x.id, Registration: s.registration.Revision, Residence: "resident", Method: "monthly", Evidence: "TEST"}})
	s.saveTax("deduction", tax.SourceValue{Scope: scope, Person: person, Deduction: &tax.Deduction{Category: "none", Item: "none", Beneficiary: person, Proof: f.NewID(), Revision: "1", Share: 10000, Amount: new(int64)}})
	opening := &tax.Opening{Origin: "TAX06-" + person[:8], Through: fmt.Sprintf("2025-%02d", last)}
	for i := 1; i <= last; i++ {
		opening.Months = append(opening.Months, tax.OpeningMonth{Month: fmt.Sprintf("2025-%02d", i), Line: strconv.Itoa(i), Employed: new(true), Income: new(int64(800000)), Exempt: new(int64), Expenses: new(int64(500000)), Special: new(int64(155000)), Additional: new(int64), Other: new(int64), Relief: new(int64), Withheld: new(int64(4350))})
	}
	// July pay issued in August uses the July contribution proof. Do not
	// include that same deduction in the last month of the opening.
	if separateJuly {
		lastMonth := &opening.Months[6]
		lastMonth.Special = new(int64)
		lastMonth.Withheld = new(int64(9000))
	}
	return s.saveTax("opening", tax.SourceValue{Scope: scope, Person: person, Opening: opening})
}
func TestGroupWages331(t *testing.T) {
	v := roster331(t, 2)
	s := v.setup()
	for i, x := range v.staff {
		if i != 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(x)
		s.opening(x)
	}
	s.checkOpeningRead(t)
	in := v.freeze()
	inspect := v.traceReads()
	v.actor.call("GET", v.path+"&evaluations=true", nil, "", 200)
	task := v.step(in, nil, "start")
	start := time.Now()
	task, _ = v.finish331(in, task)
	t.Log("两人核算及原号取回", time.Since(start))
	if task["calculated"] != float64(len(v.staff)) || task["state"] != "DONE" {
		t.Fatal("核算结果不符", task)
	}
	v.checkAmounts(t, v.actor, in, nil)
	inspect()
}

func (v *batch331) checkAmounts(t *testing.T, who *browser, in planBody, pending map[string]string) map[string]string {
	t.Helper()
	return v.checkAmountsAt(t, who, in, pending, 0)
}
func (v *batch331) checkAmountsAt(t *testing.T, who *browser, in planBody, pending map[string]string, formal int) map[string]string {
	t.Helper()
	expected := map[string]int{}
	for i, member := range v.staff {
		expected[member.sample.person] = i
	}
	original := v.path + "&revision=" + in["revision"].(string)
	got := map[string]string{}
	for page := 1; page <= (len(expected)+19)/20; page++ {
		path := original + "&page=" + strconv.Itoa(page)
		start := time.Now()
		resp := who.call("GET", path, nil, "", 200)
		if t.Name() == "TestGroupCapacity334" {
			elapsed := time.Since(start)
			t.Logf("amountPage334 n=%d page=%d elapsed=%s", len(expected), page, elapsed)
			if elapsed >= 10*time.Second {
				t.Error("工资金额页查询超限", page, elapsed)
			}
		}
		head := resp["task"].(planBody)
		if head["calculated"] != float64(len(expected)-len(pending)) || head["incomplete"] != float64(len(pending)) || head["state"] != "DONE" {
			t.Fatal("完成进度不符", head)
		}
		for _, row := range resp["members"].([]any) {
			m := row.(planBody)
			person := m["personId"].(string)
			n, found := expected[person]
			if !found || got[person] != "" {
				t.Fatal("不符独立名册或重复人员")
			}
			result := m["outcome"].(planBody)
			attempt := result["attempt"].(string)
			if !f.ValidID(attempt) {
				t.Fatal("缺个人办理原号", n)
			}
			got[person] = attempt
			if issue, missing := pending[person]; missing {
				if result["state"] != "INCOMPLETE" || result["issue"] != issue || result["amounts"] != nil || result["proposalId"] != nil {
					t.Fatal("待补项混入有效金额或去向有误", n, result)
				}
				continue
			}
			if result["state"] != "CALCULATED" || result["issue"] != nil {
				t.Fatal("应有常规结果", n, result)
			}
			for _, key := range []string{"proposalId", "proposalRevision", "assessmentRevision", "memberId", "contributionRevision"} {
				if id, _ := result[key].(string); !f.ValidID(id) {
					t.Fatalf("第%d人缺少%s", n+1, key)
				}
			}
			data := result["amounts"].(planBody)
			for key, value := range map[string]int{"grossCents": 2000000, "personalCents": 155000, "taxCents": 40350, "netCents": 1804650} {
				if data[key] != float64(value) {
					t.Fatal("逐人金额不符", n, key, value, data)
				}
			}
			if n < 2 {
				response := who.call("GET", path+"&personId="+person, nil, "", 200)
				for _, card := range response["members"].([]any) {
					item := card.(planBody)
					info := item["outcome"].(planBody)
					if item["personId"] != person {
						if info["trials"] != nil {
							t.Fatal("未指定人员也返回了全份试算")
						}
						continue
					}
					if info["attempt"] != attempt {
						t.Fatal("下钻更换办理原件")
					}
					trials := info["trials"].([]any)
					want := 1
					if n%100 == 0 {
						want = 2
					}
					if want == 2 {
						lines := info["net"].([]any)
						got := map[string]float64{}
						for _, raw := range lines {
							line := raw.(planBody)
							got[line["assignmentId"].(string)] = line["cents"].(float64)
						}
						if len(lines) != 2 || got[v.primary.id] != 1004650 || got[v.side.id] != 800000 {
							t.Fatal("主兼岗的实发分配不符")
						}
					}
					if len(trials) != want {
						t.Fatal("同一人任职没有核齐", n, len(trials))
					}
				}
			}
		}
	}
	if len(got) != len(expected) {
		t.Fatal("实得与应算人数不一致")
	}
	if v.primary.f.scalar("SELECT count(*) FROM payroll.regular_candidate") != formal || v.primary.f.scalar("SELECT count(*) FROM payroll.regular_seal") != formal {
		t.Fatal("个人工资候选或正式件数量与当前办理阶段不符", formal)
	}
	return got
}

// Fail the last write of a segment after M10 and M11 have both produced
// their originals. Nothing from that segment, including its receipt,
// should survive. A subsequent failure of access cannot consume the claim.
func TestGroupRecovery331(t *testing.T) {
	v := roster331(t, 3)
	s := v.setup()
	for i, x := range v.staff {
		if i > 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		if i != 2 {
			s.enroll(x)
		}
		s.opening(x)
	}
	in := v.freeze()
	inspect := v.traceReads()
	v.actor.call("GET", v.path+"&evaluations=true", nil, "", 200)
	task := v.step(in, nil, "start")
	cmd := v.advance(in, task)
	db := v.primary.f
	snapshot := func() [7]int {
		return [7]int{db.scalar("SELECT count(*) FROM payroll.group_task_receipt"),
			db.scalar("SELECT count(*) FROM payroll.group_attempt"),
			db.scalar("SELECT count(*) FROM payroll.trial"),
			db.scalar("SELECT count(*) FROM payroll.income_proposal"),
			db.scalar("SELECT count(*) FROM tax.regular_assessment"),
			db.scalar("SELECT count(*) FROM payroll.group_adoption"),
			db.scalar("SELECT count(*) FROM payroll.regular_candidate")}
	}
	before := snapshot()
	request := f.NewID()
	db.exec("ALTER TABLE payroll.group_task_receipt ADD CONSTRAINT inject331 CHECK (action<>'advance') NOT VALID")
	v.actor.call("POST", groupTasks331, cmd, request, 503)
	db.exec("ALTER TABLE payroll.group_task_receipt DROP CONSTRAINT inject331")
	if after := snapshot(); after != before {
		t.Fatal("段回执未提交却增加工资或扣税原件", before, after)
	}
	firstRevoke(s.management, v.actor.subject, s.runDuty)
	v.actor.call("POST", groupTasks331, cmd, request, 403)
	if after := snapshot(); after != before {
		t.Fatal("撤权后仍写入", after)
	}
	s.runDuty = s.manager.issue326(s.runRole, v.primary.group)
	ack := v.actor.call("POST", groupTasks331, cmd, request, 200)
	v.actor.call("POST", groupTasks331, cmd, request, 200)
	ack, more := v.finish331(in, ack)
	if ack["state"] != "DONE" || ack["calculated"] != float64(2) || ack["incomplete"] != float64(1) {
		t.Fatal("续办结果与独立预期不符", ack)
	}
	if after := snapshot(); after != [7]int{2 + more, 3, 3, 2, 2, 3, 0} {
		t.Fatal("续办后原件数不符", after)
	}
	v.checkAmounts(t, v.actor, in, map[string]string{v.staff[2].sample.person: "请从参缴业务核对本期义务和缴付"})
	firstRevoke(s.management, v.actor.subject, s.runDuty)
	v.actor.call("POST", groupTasks331, cmd, request, 403)
	v.checkAmounts(t, v.actor, in, map[string]string{v.staff[2].sample.person: "请从参缴业务核对本期义务和缴付"})
	inspect()
}

func chosen331(t *testing.T) (*sources331, tax.Source, tax.AssessmentRef, []planBody) {
	t.Helper()
	return chosenOrder331(t, 1)
}

func chosenOrder331(t *testing.T, order int) (*sources331, tax.Source, tax.AssessmentRef, []planBody) {
	t.Helper()
	v := roster331(t, 2)
	s := v.setup()
	x, y := v.primary, v.staff[1]
	y.award("FIRST", "2025-01-01", "20000", nil)
	s.enroll(x)
	s.opening(x)
	s.enroll(y)
	opening := s.opening(y)
	c := v.actor
	wage := payrollAPI + "/assignments/" + y.id
	trial := c.call("POST", wage+"/trials", planBody{"periodId": v.period}, f.NewID(), 200)
	proposal := c.call("POST", wage+"/income-proposals", planBody{"periodId": v.period, "plannedPaymentDate": "2025-07-25", "plannedOrder": order, "trialIds": []any{trial["id"]}}, f.NewID(), 200)
	original := tax.EvaluateRequest{Proposal: proposal["id"].(string), Revision: proposal["revision"].(string), Ledger: opening.Ledger, OpeningRevision: opening.Revision, ExpectedVersion: 1}
	var ref tax.AssessmentRef
	must(t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		var e error
		ref, e = op.Evaluate(ctx, y.id, f.NewID(), original)
		return e
	}))

	return s, opening, ref, []planBody{{"personId": y.sample.person, "proposalId": original.Proposal, "proposalRevision": original.Revision, "assessmentRevision": ref.ID, "memberId": ref.Member}}
}

// Wage processing and tax assessment are independent duties. This clerk
// may still reference the previously evaluated, unchanged second wage.
func TestGroupEvaluationRight331(t *testing.T) {
	s, _, ref, choicesForY := chosen331(t)
	v, c := s.batch331, s.actor
	x, y := v.primary, v.staff[1]
	firstRevoke(s.management, c.subject, s.assessmentDuty)
	in := v.freeze()
	choices := c.call("GET", v.path+"&evaluations=true", nil, "", 200)
	found := false
	for _, member := range choices["members"].([]any) {
		row := member.(planBody)
		if row["personId"] == y.sample.person {
			pairs, ok := row["evaluations"].([]any)
			found = ok && len(pairs) == 1 && pairs[0].(planBody)["assessmentRevision"] == ref.ID
		} else if row["evaluations"] != nil {
			t.Fatal("其他人的评估混入")
		}
	}
	if !found {
		t.Fatal("无新评估职责时应能选择仍有效的原评估")
	}
	in["selections"] = choicesForY
	task := c.call("POST", groupTasks331, in, f.NewID(), 200)
	next, _ := v.finish331(in, task)
	if next["state"] != "DONE" || next["calculated"] != float64(1) || next["incomplete"] != float64(1) {
		t.Fatal("已评估件和新评估未按职责区分", next)
	}
	v.checkAmounts(t, c, in, map[string]string{x.sample.person: "请由有权经办人核对本期扣缴资料及评估"})
	if x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 1 || x.f.scalar("SELECT count(*) FROM payroll.income_proposal") != 1 || x.f.scalar("SELECT count(*) FROM payroll.trial") != 1 {
		t.Fatal("失去评估权后仍新建了扣缴评估或留下本人的未成件")
	}
	var assessment string
	must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT tax_revision::text FROM payroll.group_attempt WHERE instance_id=$1 AND person_id=$2", x.f.instance, y.sample.person).Scan(&assessment))
	if assessment != ref.ID {
		t.Fatal("未沿用所选原评估")
	}
}

// The chosen assessment was valid at submission. A change before receipt
// of its segment must affect only this person's result.
func TestGroupSelectedChanged331(t *testing.T) {
	for _, source := range []string{"Wages", "Opening"} {
		t.Run(source, func(t *testing.T) {
			s, opening, ref, selection := chosen331(t)
			v, c := s.batch331, s.actor
			x, y := v.primary, v.staff[1]
			in := v.freeze()
			in["selections"] = selection
			task := c.call("POST", groupTasks331, in, f.NewID(), 200)
			why := "请核对本期试算和拟发收入"
			if source == "Wages" {
				y.award("ADJUST", "2025-07-01", "20500", nil)
			} else {
				why = "请由有权经办人核对本期扣缴资料及评估"
				s.grant(c.subject, "tax_withholding_all", s.registration.Scope, "tax.correct", "", "taxOpening")
				opening.Opening.Origin += "-R2"
				opening.Opening.Months[0].Income = new(int64(800100))
				must(t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					changed, err := op.Change(ctx, "opening", f.NewID(), tax.SourceCommand{Action: "correct", ID: opening.ID, Expected: opening.Revision, SourceValue: opening.SourceValue})
					if err == nil && (changed.Previous != opening.Revision || changed.Revision == opening.Revision) {
						return fmt.Errorf("更正未接原期初")
					}
					return err
				}))
			}
			for i := 0; i < 2 && task["state"] == "RUNNING"; i++ {
				task = v.step(in, task, "advance")
			}
			if task["state"] != "DONE" || task["calculated"] != float64(1) || task["incomplete"] != float64(1) {
				t.Fatal("旧评估失效后没有单独列为待补")
			}
			v.checkAmounts(t, c, in, map[string]string{y.sample.person: why})
			if x.f.scalar("SELECT count(*) FROM payroll.group_attempt") != 2 || x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 2 || x.f.scalar("SELECT count(*) FROM payroll.income_proposal") != 2 || x.f.scalar("SELECT count(*) FROM payroll.trial") != 3 || x.f.scalar("SELECT count(*) FROM tax.regular_assessment WHERE revision=$1", ref.ID) != 1 {
				t.Fatal("原评估丢失、重复核算或失效件仍有残留")
			}
		})
	}
}

// Terminate a concurrent assignment after the old obligation was
// determined. A new roster alone cannot validate the prior M12 basis.
func TestGroupStaleObligation331(t *testing.T) {
	v := pair331(t, 2, "12000", "8000", "2025-06-01")
	x, y := v.primary, v.staff[1]
	y.award("FIRST", "2025-01-01", "20000", nil)
	s := v.setup()
	for _, who := range v.staff {
		s.enroll(who)
		s.opening(who)
	}
	before := v.freeze()
	path := "/api/v1/assignments/" + v.side.id
	version := x.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)
	x.b.call("POST", path+"/end", planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "六月兼岗结束", "expectedSourceVersion": version["sourceVersion"]}, f.NewID(), 200)
	v.actor.call("POST", groupTasks331, before, f.NewID(), 409)
	v.extra = nil // The ended job no longer intersects July.
	after := v.freeze()
	v.finish331(after, v.step(after, nil, "start"))
	v.checkAmounts(t, v.actor, after, map[string]string{x.sample.person: "请从参缴业务核对本期义务和缴付"})
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != 1 || x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 1 {
		t.Fatal("原参缴义务未重核时残留了个人结果")
	}
}

func TestGroupDeductions331(t *testing.T) {
	// The test pay band starts at 2,000. The main post is short by 73.50
	// after 120.00 personal cost, 1,550.00 contribution and 403.50 tax.
	v := pair331(t, 2, "2000", "18000", "2025-07-01")
	x, y := v.primary, v.staff[1]
	y.award("FIRST", "2025-01-01", "20000", nil)
	s := v.setup()
	for _, who := range v.staff {
		s.enroll(who)
		s.opening(who)
		newPayCost321(who, who.sample.person, who.id, "2025-07-12").confirm(12000)
	}
	m := s.manager
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "工资核对个人扣费", EffectiveOn: "1900-01-01", Actions: []string{a.DeductionRead}},
		NewScope:  &a.Definition{Kind: "scope", Name: "本人扣费范围", TargetKind: a.PayrollSourceScope, TargetID: y.id},
		NewFields: &a.Definition{Kind: "fields", Name: "个人扣费金额", Read: []string{a.DeductionAmountField}},
	}, 200)["target"].(string)
	issue := func() string {
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
	}
	first := issue()
	in := v.freeze()
	result, _ := v.finish331(in, v.step(in, nil, "start"))
	if result["calculated"] != float64(1) || result["incomplete"] != float64(1) {
		t.Fatal("主岗扣款超过该岗应发，错误确认已算", result["calculated"])
	}
	if x.f.scalar("SELECT count(*) FROM payroll.trial") != 1 || x.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 1 {
		t.Fatal("分岗扣款不足时残留了试算或评估")
	}
	check := func(visible bool) {
		t.Helper()
		data := v.actor.call("GET", v.path+"&personId="+y.sample.person, nil, "", 200)
		found := 0
		for _, row := range data["members"].([]any) {
			member := row.(planBody)
			o := member["outcome"].(planBody)
			if member["personId"] != y.sample.person {
				if o["issueKind"] != "INCOME" || o["amounts"] != nil {
					t.Fatal("主岗金额不足没有隔离为待补")
				}
				continue
			}
			if o["amounts"].(planBody)["netCents"] != float64(1792650) {
				t.Fatal("撤来源权改变了实发")
			}
			original := o["trials"].([]any)[0].(planBody)
			single := v.actor.call("GET", payrollAPI+"/trials/"+original["id"].(string), nil, "", 200)
			for _, trial := range []planBody{original, single} {
				for _, raw := range trial["lines"].([]any) {
					line := raw.(planBody)
					if line["resultItem"] != "BENEFIT_DEDUCTION" {
						continue
					}
					found++
					if line["displayAmount"] != "-120.00" || (line["benefit"] != nil) != visible || (line["adoptionId"] != nil) != visible {
						t.Fatal("个人和整组扣费来源与现权不符", found, visible)
					}
				}
			}
		}
		if found != 2 {
			t.Fatal("个人或整组试算遗漏扣费原行")
		}
	}
	check(true)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: first, Revision: 1}, 200)
	check(false)
	issue()
	check(true)
}
