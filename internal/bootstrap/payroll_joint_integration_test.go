//go:build integration

package bootstrap_test

import (
	"bytes"
	paybank "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type forecastRosterSource interface {
	st.StatutorySources
	st.StatutoryCandidates
}

// Fail only on a second M04 read after a successful directed pay check.
type forecastRecheck struct {
	st.PayAssignments
	a.BasePayAuthorizer
	forecastRosterSource
	afterRoster, reread bool
	target              string
	armed               bool
	failure             error
	calls               int
}

func (g *forecastRecheck) BasePayRights(ctx context.Context, subject string, term a.QueryTerm) (a.BasePayRights, error) {
	rights, err := g.BasePayAuthorizer.BasePayRights(ctx, subject, term)
	if term.Assignment == g.target && err == nil && rights.CanRead("history") {
		g.armed = true
	}
	return rights, err
}

func (g *forecastRecheck) StatutoryPeriods(ctx context.Context, person string, span f.Period) ([]st.StatutoryPeriod, error) {
	rows, err := g.forecastRosterSource.StatutoryPeriods(ctx, person, span)
	if err == nil && g.armed && g.afterRoster {
		g.reread = true
	}
	return rows, err
}

func (g *forecastRecheck) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	post, err := g.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	if id == g.target && g.armed && err == nil && (!g.afterRoster || g.reread) {
		g.armed, g.reread = false, false
		g.calls++
		return st.PayAssignment{}, g.failure
	}
	return post, err
}

// Real fresh instance and real guards. The synthetic rates and opening are fixed independently.
// A controlled denial of one original segment. Production X03 grants
// tax.read to a person and a withholding scope, not to a single entry.
type lateCollectionGuard struct {
	a.Guard
	revision     string
	visits, stop int
	fault        error
}

func (g *lateCollectionGuard) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	decision, err := g.Guard.Decide(ctx, in)
	if err == nil && decision.Allowed && in.Action == "contribution.read" && in.Statutory != nil && in.Statutory.Revision == g.revision {
		g.visits++
		if g.visits == g.stop {
			return a.Decision{}, g.fault
		}
	}
	return decision, err
}

type deniedTaxOriginal struct {
	a.Guard
	revision, blockedSource, observedSource string
	denied, observed                        bool
}

func (g *deniedTaxOriginal) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	decision, err := g.Guard.Decide(ctx, in)
	if err == nil && decision.Allowed && in.Action == "tax.read" && in.Statutory != nil && in.Statutory.Revision == g.revision {
		if in.Statutory.SourceVersion == g.observedSource {
			g.observed = true
		}
		if g.blockedSource == "" || in.Statutory.SourceVersion == g.blockedSource {
			g.denied = true
			return a.Decision{}, nil
		}
	}
	return decision, err
}
func TestRegularRepeatAssessment(t *testing.T) { runRegularPayrollJoint(t, jointRepeatAssessment) }
func TestRegularPayrollFreeze(t *testing.T)    { runRegularPayrollJoint(t, jointFreeze) }
func TestRegularPayrollProofSwap(t *testing.T) { runRegularPayrollJoint(t, jointProofSwap) }
func TestRegularBank327(t *testing.T)          { runRegularPayrollJoint(t, jointBank327) }
func TestRegularRegistration327(t *testing.T)  { runRegularPayrollJoint(t, jointRegistration327) }
func TestRegularPayrollJoint(t *testing.T) {
	runRegularPayrollJoint(t, jointStandard)
}
func TestRegularPayrollDualPayerAdoption(t *testing.T) { runRegularPayrollJoint(t, jointDualAdoption) }
func TestRegularPayrollDualPayerReverseOrder(t *testing.T) {
	runRegularPayrollJoint(t, jointDualReverseOrder)
}
func TestRegularPayrollForecastPayers(t *testing.T)    { runRegularPayrollJoint(t, jointDual) }
func TestRegularPayrollForecastNewPayer(t *testing.T)  { runRegularPayrollJoint(t, jointNewPayer) }
func TestRegularPayrollForecastCurrent(t *testing.T)   { runRegularPayrollJoint(t, jointZero) }
func TestRegularPayrollForecast(t *testing.T)          { runRegularPayrollJoint(t, jointForecast) }
func TestRegularPayrollForecastSelection(t *testing.T) { runRegularPayrollJoint(t, jointSelection) }
func TestRegularPayrollForecastTime(t *testing.T)      { runRegularPayrollJoint(t, jointForecastTime) }
func TestRegularPayrollBenefit(t *testing.T)           { runRegularPayrollJoint(t, jointBenefit) }
func TestRegularPayrollUnpaidPension(t *testing.T)     { runRegularPayrollJoint(t, jointPensionUnpaid) }

func TestRegularPayrollSingle7400(t *testing.T) { runRegularPayrollJoint(t, jointSingle7400) }

func TestRegularPayrollUnchanged10000(t *testing.T) { runRegularPayrollJoint(t, jointUnchanged10000) }

func TestRegularLockOrder327(t *testing.T) {
	runRegularPayrollJoint(t, jointLock327)
}
func TestRegularTwoPostLockOrder327(t *testing.T) {
	runRegularPayrollJoint(t, jointTwoLock327)
}

type regularJointSample int

const (
	jointStandard regularJointSample = iota
	jointTransfer
	jointRepeatAssessment
	jointFreeze
	jointProofSwap
	jointPensionUnpaid
	jointSingle7400
	jointUnchanged10000
	jointForecast
	jointForecastTime
	jointSelection
	jointDual
	jointDualAdoption
	jointDualReverseOrder
	jointZero
	jointNewPayer
	jointBenefit
	jointEnrollment327
	jointHandoff
	jointLock327
	jointTwoLock327
	jointTaxCorrection327
	jointIdentityCorrection327
	jointWithdrawal327
	jointRegistration327
	jointBank327
	jointJulyRaise327
	jointAugustRaise327
	jointCancelled327
)

func runRegularPayrollJoint(t *testing.T, sample regularJointSample) {
	name := "甲常规净薪"
	if sample == jointSingle7400 || sample == jointLock327 {
		name = "乙常规净薪"
	}
	x := jointPayrollNamed(t, name)
	if sample == jointBank327 {
		// Only this synthetic registrar has the additional M01 bank purposes.
		init := x.sample.init
		init.SensitiveProfileFixture = true
		must(t, bootstrap.Initialize(x.f.ctx, x.f.admin, init))
		x.bankAccount327("create")
	}
	runRegularEmployer(t, sample, x, nil, nil)
}

// For the transfer control the second call keeps the same person, database and
// July facts. Only the compensation plan and enterprise settings are shared.
func runRegularEmployer(t *testing.T, sample regularJointSample, x *payrollCase, transfer *regularTransfer326, handoff *openingRace321) {
	if (sample == jointHandoff) != (handoff != nil) {
		t.Fatal("期初与封存竞办场景不符")
	}
	invalidation := sample
	switch sample {
	case jointTaxCorrection327, jointIdentityCorrection327, jointWithdrawal327, jointRegistration327, jointBank327:
		sample = jointStandard
	}
	lockProbe := sample == jointLock327 || sample == jointTwoLock327
	if sample == jointLock327 {
		sample = jointSingle7400
	} else if sample == jointTwoLock327 {
		sample = jointUnchanged10000
	}
	unpaidPension, single := sample == jointPensionUnpaid, sample == jointSingle7400
	var executionTrace *executionTrace327
	if !lockProbe && (sample == jointSingle7400 || sample == jointUnchanged10000) {
		executionTrace = &executionTrace327{}
		x.restartTracing(executionTrace)
	}
	var enrollTrace *enrollmentTrace327
	if sample == jointEnrollment327 {
		single = true
		enrollTrace = &enrollmentTrace327{}
		x.restartTracing(enrollTrace)
	}
	raising := sample == jointJulyRaise327 || sample == jointAugustRaise327
	single = single || raising
	var decision jointRaise327
	reprice := single || sample == jointUnchanged10000
	nextEmployer := transfer != nil && transfer.management != nil
	month, from, suffix, taxNumber := "2025-07", "2025-01-01", "", "T1"
	proofMonths := []string{month, "2025-08"}
	if nextEmployer {
		month, from, suffix, taxNumber = "2025-08", "2025-08-01", "-T2", "T2"
	}
	if sample == jointTransfer {
		proofMonths = []string{month}
	}
	day := month + "-01"
	db := x.f
	id := f.NewID
	if raising {
		decision.first = x.award("FIRST", from, "10000", nil)
		if sample == jointJulyRaise327 {
			decision.confirm(x, "2025-07")
		}
	} else {
		x.award("FIRST", from, "12000", nil)
	}
	posts := []string{x.id}
	var side *payrollCase
	var sidePay327 planBody
	sideFrom := day
	if sample == jointCancelled327 || sample == jointSelection || unpaidPension || sample == jointZero || sample == jointNewPayer {
		sideFrom = "2025-06-01"
	}
	if !single {
		side = x.additionalGradedPost(sideFrom, x.grade)
		firstPay := sideFrom
		if sample == jointCancelled327 {
			firstPay = day
		}
		sidePay327 = side.award("FIRST", firstPay, "8000", nil)
		posts = append(posts, side.id)
	}
	if !nextEmployer {
		x.mapping(1, "")
	}

	x.group = x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "REGULAR" + suffix, "name": "合成工资组" + suffix, "employerId": x.sample.entity, "basis": "CALENDAR", "payDay": 25}, id(), 200)
	primaryMembership := x.membership(x.group, from, "合成主岗", "")
	var secondGroup planBody
	var secondPayer string
	dualExecution := sample == jointDualAdoption || sample == jointDualReverseOrder
	if sample == jointDual || dualExecution {
		secondPayer = x.sample.h.create("NET322", "CN", "legal_person")["id"].(string)
		path := "/api/v1/legal-entities/" + secondPayer + "/purposes"
		version := x.b.call("GET", path, nil, "", 200)["version"]
		x.b.call("POST", path, planBody{"expectedVersion": version, "row": planBody{"id": id(), "role": "payroll", "kind": "declaration", "basis": "合成第二付款方", "from": "2024-01-01"}}, id(), 200)
		secondGroup = x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "SECOND", "name": "第二付款方组", "employerId": secondPayer, "basis": "CALENDAR", "payDay": 25}, id(), 200)
		side.membership(secondGroup, sideFrom, "兼岗第二付款方", "")
	} else if sample == jointStandard || sample == jointTransfer || sample == jointUnchanged10000 {
		secondPayer = x.sample.entity
		secondGroup = x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "SECOND" + suffix, "name": "兼岗薪资组" + suffix, "employerId": secondPayer, "basis": "CALENDAR", "payDay": 25}, id(), 200)
		side.membership(secondGroup, sideFrom, "兼岗独立薪资组", "")
	} else if side != nil {
		side.membership(x.group, sideFrom, "兼岗", "")
	}

	var junePost string
	if sample == jointNewPayer {
		prior := x.additionalGradedPost("2025-06-02", x.grade)
		prior.membership(x.group, "2025-06-02", "仅六月有任职", "")
		junePost = prior.id
		path := "/api/v1/assignments/" + junePost
		version := x.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
		x.b.call("POST", path+"/end", planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "六月兼职结束", "expectedSourceVersion": version}, id(), 200)
	}
	entity, person := x.sample.entity, x.sample.person

	t.Log("instance", db.instance)
	store := db.runtime.Payroll.(*paydb.Store)
	social := store.Contributions.(*contribdb.Store)
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	credentials := func(b *browser) f.Credentials {
		return f.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value, CSRF: b.csrf, Write: true}
	}
	var m *managementFixture
	if nextEmployer {
		m = transfer.management
	} else {
		pwd := id()
		_, e = bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: id(), Operation: "bootstrap", Login: "security", Password: pwd, Reason: "独立净薪联验", Operator: "合成实例管理", MaxProxyDays: new(7)})
		must(t, e)
		m = &managementFixture{db, db.login("security", pwd), pwd}
	}
	clerkPass := id()
	subject := m.create("regular-clerk"+suffix, db.instance, clerkPass)
	clerk := m.login("regular-clerk"+suffix, clerkPass)
	grant := func(scope, target, action, read, write string) string {
		t.Helper()
		d := a.Definition{TargetKind: scope, TargetID: target, StatutoryAt: a.OptionalText(day)}
		if scope == "tax_withholding" || scope == "contribution_account" {
			d.StatutoryPersonID = a.OptionalText(person)
		}
		return firstIssue(m, subject, firstRole(d, action, read, write), nil)
	}
	withAs := func(operator *browser, fn statutoryAction327) error {
		return pgx.BeginFunc(db.ctx, db.runtime.Pool, func(tx pgx.Tx) error {
			g, e := store.Guard(db.ctx, tx, credentials(operator))
			if e != nil {
				return e
			}
			ctx := dbtx.With(g.Bind(db.ctx), tx)
			svc, e := store.RegularTax(ctx, g)
			if e != nil {
				return e
			}
			if e = fn(ctx, g, svc.(*taxdb.Operator)); e != nil {
				return e
			}
			return g.RecordSessionActivity(ctx)
		})
	}
	with := func(fn statutoryAction327) error { return withAs(clerk, fn) }
	var all *statutoryAll327
	if nextEmployer && transfer.newPeer != nil {
		password := id()
		account := m.create("all-statutory-327", db.instance, password)
		all = &statutoryAll327{home: x, side: side, transfer: transfer, manager: m, social: social, personal: clerk,
			account: account, operator: m.login("all-statutory-327", password), with: withAs, day: day}
	}
	sponsor := entity
	if nextEmployer && transfer.sponsor != "" {
		sponsor = transfer.sponsor
		// Account setup reads the actual employer separately.
		grant("contribution_principal", entity, "contribution.setup.read", "contributionSetup", "")
	}
	contributionSetupRead := grant("contribution_principal", sponsor, "contribution.setup.read", "contributionSetup", "")
	grant("contribution_principal", sponsor, "contribution.setup", "", "contributionSetup")
	taxSetupRead := grant("tax_principal", entity, "tax.setup.read", "taxSetup", "")
	grant("tax_principal", entity, "tax.setup", "", "taxSetup")
	var contributionPurpose, withholdingPurpose, employer, source string
	must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
		owners, err := op.Choices(ctx, tax.Browse{Purpose: "principal", BusinessAt: day, Page: 1})
		if err != nil {
			return err
		}
		for _, owner := range owners.Items {
			if owner.ID == entity && owner.Capabilities["create"].Allowed {
				withholdingPurpose = owner.SourceVersion
			}
		}
		if withholdingPurpose == "" {
			return fmt.Errorf("missing withholding principal")
		}
		for kind, dst := range map[string]*string{"principal": &contributionPurpose, "employer": &employer} {
			list, e := social.Choices(ctx, g, c.Browse{Purpose: kind, Page: 1, BusinessAt: day})
			if e != nil {
				return e
			}
			want := sponsor
			if kind == "employer" {
				want = entity
			}
			for _, v := range list.Items {
				if v.ID == want {
					*dst = v.SourceVersion
				}
			}
			if *dst == "" {
				return fmt.Errorf("missing %s choice", kind)
			}
		}
		spans, e := social.Posts.StatutoryPeriods(ctx, person, f.Period{From: day, Until: "2025-09-01"})
		if e != nil {
			return e
		}
		for _, v := range spans {
			if v.Assignment == x.id {
				source = v.Source
			}
		}
		if source == "" || len(spans) != len(posts) {
			return fmt.Errorf("invalid assignment coverage")
		}
		return nil
	}))
	span := f.Period{From: day, Until: "2025-09-01"}
	if sample == jointTransfer && !nextEmployer {
		span.Until = "2025-08-01"
	}
	save := func(kind string, v c.SourceValue) c.Source {
		t.Helper()
		v.Period, v.Authority = span, sponsor
		if kind == "proof" {
			if v.Proof.BusinessDay[:7] == "2025-07" {
				v.Period.Until = "2025-08-01"
			} else {
				v.Period.From = "2025-08-01"
			}
		}
		if kind == "policy" || kind == "account" {
			v.PurposeVersion = contributionPurpose
		}
		var row c.Source
		cmd := c.SourceCommand{RequestID: id(), Action: "create", SourceValue: v}
		maintain := func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
			var e error
			row, e = social.Maintain(ctx, g, kind, cmd)
			return e
		}
		run := with
		if all != nil && kind == "enrollment" && v.Enrollment.Kind == "housing" {
			all.noHousing(cmd)
		}
		if all != nil && kind == "enrollment" && v.Enrollment.Kind == "pension" {
			all.enroll(v)
			run = all.run
		}
		must(t, run(maintain))
		if all != nil && kind == "enrollment" {
			expected := subject
			if v.Enrollment.Kind == "pension" {
				all.handover(row.Enrollment.Account, false)
				expected = all.account
			}
			if row.Subject != expected || row.Period != v.Period || row.Enrollment == nil || row.Enrollment.Assignment != v.Enrollment.Assignment ||
				row.Enrollment.AssignmentSource != v.Enrollment.AssignmentSource || row.Enrollment.Account != v.Enrollment.Account || row.Enrollment.Person != person ||
				row.Enrollment.Kind != v.Enrollment.Kind {
				t.Fatal("调入后参缴登记归属或经办不符", v.Enrollment.Kind)
			}
		}
		if kind == "enrollment" && nextEmployer {
			before := row
			count := func() int {
				return db.scalar("SELECT count(*) FROM contribution.source_record WHERE instance_id=$1", db.instance)
			}
			n := count()
			must(t, run(maintain))
			if row.ID != before.ID || row.Revision != before.Revision || row.Enrollment.IncomeSource != before.Revision || row.Enrollment.IncomeYear != 2025 || *row.Enrollment.Declared != 2200000 || count() != n {
				t.Fatal("原号重送更换了申报原件")
			}
			duplicate := cmd
			duplicate.RequestID = id()
			err := run(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				_, err := social.Maintain(ctx, g, kind, duplicate)
				return err
			})
			var cause *f.Fault
			if !errors.As(err, &cause) || cause.Status != 409 || cause.Code != "CONTRIBUTION_CHANGED" || count() != n {
				t.Fatalf("调入首月同岗同险换号重复登记应拒绝且零新增，实际 %v", err)
			}
		}
		return row
	}
	declared, monthlySpecial, monthlyWithheld := int64(1000000), int64(155000), int64(4350)
	if raising {
		monthlyWithheld = 10350
	} else if single {
		declared, monthlySpecial, monthlyWithheld = 740000, 114700, 5559
	}
	if enrollTrace != nil {
		x.checkEnrollments327(m, subject, employer, source, save, enrollTrace)
		return
	}
	var housingEnrollment, housingProof, pensionProof c.Source
	var policies []c.Source
	var settled []c.AllocationResult
	var unpaidRevision string
	var enrollments, accountReads []string
	for _, scheme := range []string{"social", "housing"} {
		rate := 20
		if scheme == "housing" {
			rate = 500
		}
		account := save("account", c.SourceValue{Account: &c.AccountInput{Employer: entity, EmployerPurposeVersion: employer, Region: "SH", Scheme: scheme, Code: "REG-" + scheme + suffix, Name: scheme, Unit: &rate}})
		if sponsor != entity && scheme == "social" {
			agency := statutoryAll327{home: x, manager: m, social: social, with: withAs, day: day}
			agency.agencyList(account)
		}
		accountReads = append(accountReads, grant("contribution_account", account.ID, "contribution.read", "contributionBasis contributionEmployerAmount", ""))
		grant("contribution_account", account.ID, "contribution.enroll", "", "contributionBasis")
		grant("contribution_account", account.ID, "contribution.determine", "", "")
		if sample == jointCancelled327 || reprice || sample == jointSelection || sample == jointFreeze || sample == jointStandard {
			grant("contribution_account", account.ID, "contribution.reassess", "", "")
		}
		for _, item := range []struct {
			kind           string
			employee, unit int
		}{{"pension", 800, 1600}, {"medical", 200, 900}, {"unemployment", 50, 50}, {"injury", 0, 20}, {"housing", 500, 500}} {
			if (scheme == "housing") != (item.kind == "housing") {
				continue
			}
			lower := int64(738400)
			if scheme == "housing" {
				lower = 269000
			}
			policies = append(policies, save("policy", c.SourceValue{Policy: &c.PolicyInput{Kind: item.kind, Region: "SH", Published: day, Reference: "合成政策 " + item.kind, Lower: &lower, Upper: new(int64(3692100)), Employee: &item.employee, Employer: &item.unit}}))
			registrationInput := c.SourceValue{Enrollment: &c.EnrollmentInput{Account: account.ID, AccountVersion: account.Revision, Person: person, Assignment: x.id, AssignmentSource: source, Kind: item.kind, Eligibility: "enrolled", IncomeYear: 2024, Declared: &declared}}
			if nextEmployer && len(enrollments) == 0 {
				// The new employer has no payroll in the previous calendar year.
				count := func() int {
					return db.scalar("SELECT count(*) FROM contribution.source_record WHERE instance_id=$1", db.instance)
				}
				before := count()
				v := registrationInput
				v.Period, v.Authority = span, sponsor
				err := with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					_, e := social.Maintain(ctx, g, "enrollment", c.SourceCommand{RequestID: id(), Action: "create", SourceValue: v})
					return e
				})
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "CONTRIBUTION_CHANGED" || count() != before {
					t.Fatalf("真实转入不能申报新单位上年工资 %v", err)
				}
				t.Log("真实转入登记上年度收入被拒绝且零新增。按调入后本单位整月工资重新登记")
				attempted := *v.Enrollment
				attempted.IncomeYear = 2025
				attempted.Declared = new(int64(2200000))
				reject := func(value c.EnrollmentInput, period f.Period, status int, code string) {
					t.Helper()
					input := v
					input.Period = period
					input.Enrollment = &value
					e := with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
						_, e := social.Maintain(ctx, g, "enrollment", c.SourceCommand{RequestID: id(), Action: "create", SourceValue: input})
						return e
					})
					var cause *f.Fault
					if !errors.As(e, &cause) || cause.Status != status || cause.Code != code || count() != before {
						t.Fatalf("调入登记反例应为 %s，实际 %v", code, e)
					}
				}
				borrowed := attempted
				borrowed.IncomeSource = transfer.firstIncome
				reject(borrowed, span, 400, "CONTRIBUTION_INPUT")
				reject(attempted, f.Period{From: "2025-08-02", Until: span.Until}, 409, "CONTRIBUTION_CHANGED")
				stale := attempted
				stale.AssignmentSource = f.NewID()
				reject(stale, span, 409, "CONTRIBUTION_CHANGED")
				extra := attempted
				must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					page, err := social.Choices(ctx, g, c.Browse{Purpose: "assignment", Person: person, Account: account.ID, BusinessAt: day, Page: 1})
					if err != nil {
						return err
					}
					if len(page.Items) != 2 {
						return fmt.Errorf("转入候选任职数量 %d", len(page.Items))
					}
					for _, choice := range page.Items {
						if choice.ID != x.id {
							extra.Assignment, extra.AssignmentSource = choice.ID, choice.SourceVersion
						}
						if (choice.ID == x.id) != choice.Capabilities["create"].Allowed {
							return fmt.Errorf("调入首月办理只可选主岗，主岗=%t 可登记=%t", choice.ID == x.id, choice.Capabilities["create"].Allowed)
						}
					}
					return nil
				}))
				if extra.Assignment == x.id || !f.ValidID(extra.AssignmentSource) {
					t.Fatal("缺兼岗原件")
				}
				reject(extra, span, 409, "CONTRIBUTION_CHANGED")

			}
			if nextEmployer {
				// The new employer declares all known August wages: the two
				// paid assignments and the separately paid August addition.
				registrationInput.Enrollment.IncomeYear = 2025
				registrationInput.Enrollment.Declared = new(int64(2200000))
				monthlySpecial = 341000
			}
			reg := save("enrollment", registrationInput)
			enrollments = append(enrollments, reg.Revision)
			if item.kind == "housing" {
				housingEnrollment = reg
			}
			if item.employee > 0 {
				for _, proofMonth := range proofMonths {
					status, paid := "paid", int64(item.employee*100)
					if single && !raising {
						paid = map[string]int64{"pension": 59200, "medical": 14800, "unemployment": 3700, "housing": 37000}[item.kind]
					}
					if unpaidPension && item.kind == "pension" && proofMonth == month {
						status, paid = "unpaid", 0
					}
					proofDay := proofMonth + "-23"
					if nextEmployer {
						paid = int64(item.employee * 220)
						if item.kind == "housing" {
							proofDay = proofMonth + "-25"
						}
					}
					proof := save("proof", c.SourceValue{Proof: &c.ProofInput{Enrollment: reg.ID, EnrollmentVersion: reg.Revision, Origin: "synthetic", Event: id(), Line: item.kind, Version: id(), Status: status, BusinessDay: proofDay, Amount: &paid}})
					if proofMonth == month {
						if item.kind == "housing" {
							housingProof = proof
						} else if item.kind == "pension" {
							pensionProof = proof
						}
					}
					if status == "unpaid" {
						unpaidRevision = proof.Revision
					}
				}
			}
		}
	}
	year := f.Period{From: "2025-01-01", Until: "2028-01-01"}
	saveTax := func(kind string, v tax.SourceValue) tax.Source {
		t.Helper()
		v.Authority, v.Period = entity, year
		if sample == jointTransfer && (kind == "identity" || kind == "deduction") {
			if nextEmployer {
				v.Period.From = day
			} else {
				v.Period.Until = "2025-08-01"
			}
		}
		if kind == "policy" || kind == "registration" {
			v.PurposeVersion = withholdingPurpose
		}
		if all != nil && kind == "identity" {
			return all.identify(v)
		}
		var row tax.Source
		must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
			var e error
			row, e = op.Change(ctx, kind, id(), tax.SourceCommand{Action: "create", SourceValue: v})
			return e
		}))
		return row
	}
	if sponsor != entity {
		// A contribution principal's purpose cannot substantiate a
		// different entity's withholding registration.
		count := func() int {
			return db.scalar("SELECT count(*) FROM tax.source_record WHERE instance_id=$1", db.instance)
		}
		n := count()
		err := with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			_, err := op.Change(ctx, "registration", id(), tax.SourceCommand{Action: "create", SourceValue: tax.SourceValue{
				Authority: entity, Period: year, PurposeVersion: contributionPurpose,
				Registration: &tax.Registration{Region: "SH", Number: taxNumber},
			}})
			return err
		})
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "M11_VERIFICATION" || count() != n {
			t.Fatalf("扣缴登记误用参缴单位用途应拒绝且零新增，实际 %v", err)
		}
	}
	registration := saveTax("registration", tax.SourceValue{Registration: &tax.Registration{Region: "SH", Number: taxNumber}})
	scope := registration.Scope
	taxRead := grant("tax_withholding", scope, "tax.read", "taxBasis", "")
	grant("tax_withholding", scope, "tax.opening", "", "taxOpening")
	grant("tax_withholding", scope, "tax.identity", "", "taxBasis")
	evaluateGrant := grant("tax_withholding", scope, "tax.evaluate", "", "")
	recognizeGrant := grant("tax_withholding", scope, "tax.recognize", "", "")
	identity := &tax.Identity{Assignment: x.id, Registration: registration.Revision, Residence: "resident", Method: "monthly", Evidence: "TEST"}
	if nextEmployer {
		identity.HousingAverage2024, identity.HousingProof2024 = new(int64(1000000)), "本人2024工资证明-1"
	}
	taxIdentity327 := saveTax("identity", tax.SourceValue{Scope: scope, Person: person, Identity: identity})
	taxPolicy327 := saveTax("policy", tax.SourceValue{Scope: scope, Policy: &tax.Policy{Region: "SH", Published: "2025-01-01", Reference: "合成税率", MonthlyExpense: 500000, Brackets: []tax.Bracket{{Ceiling: 3600000, Rate: 300}, {Ceiling: 14400000, Rate: 1000, Quick: 252000}, {Ceiling: 30000000, Rate: 2000, Quick: 1692000}, {Ceiling: 42000000, Rate: 2500, Quick: 3192000}, {Ceiling: 66000000, Rate: 3000, Quick: 5292000}, {Ceiling: 96000000, Rate: 3500, Quick: 8592000}, {Rate: 4500, Quick: 18192000}}}})
	saveTax("deduction", tax.SourceValue{Scope: scope, Person: person, Deduction: &tax.Deduction{Category: "none", Item: "none", Beneficiary: person, Proof: "NONE" + suffix, Revision: "1", Share: 10000, Amount: new(int64)}})
	monthlyIncome := int64(800000)
	if raising {
		monthlyIncome = 1000000
	}
	opening := &tax.Opening{Origin: "TAX06", Through: "2025-06"}
	for n := 1; n <= 6; n++ {
		opening.Months = append(opening.Months, tax.OpeningMonth{Month: fmt.Sprintf("2025-%02d", n), Line: strconv.Itoa(n), Employed: new(true), Income: new(monthlyIncome), Exempt: new(int64), Expenses: new(int64(500000)), Special: &monthlySpecial, Additional: new(int64), Other: new(int64), Relief: new(int64), Withheld: &monthlyWithheld})
	}
	if nextEmployer {
		opening = &tax.Opening{Origin: "T2-FIRST", NoPrior: true, Months: []tax.OpeningMonth{}}
	}
	ledger := saveTax("opening", tax.SourceValue{Scope: scope, Person: person, Opening: opening})

	manager := &queryManager{managementFixture: m, account: subject, clerk: clerk}
	grantCalculationRole(manager, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(manager, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	inputRead := grantCalculationRole(manager, x.b.subject, a.PayrollInputRead, []string{"inputTarget", "inputOperation", "inputAmount"}, nil, x.group)
	grantCalculationRole(manager, x.b.subject, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, x.group)
	if secondGroup != nil {
		grantCalculationRole(manager, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, secondGroup)
		grantCalculationRole(manager, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, secondGroup)
	}
	element := id()
	// Both employers use the same payroll definition. The transfer control
	// terminates T1 in July. Publish the August rule only when T2 is ready.
	if sample != jointTransfer || nextEmployer {
		x.b.call("POST", payrollAPI+"/rules", planBody{"action": "create", "definitionId": x.group["definitionId"], "from": "2025-08-01", "elements": []planBody{
			{"id": element, "code": "ADD08", "name": "八月独立定额", "method": "FIXED", "proration": "NONE", "amount": "2000", "months": []int{12}},
		}}, id(), 200)
	}
	forecast := sample == jointHandoff || sample == jointForecast || sample == jointForecastTime || sample == jointSelection || sample == jointDual || sample == jointZero || sample == jointNewPayer
	originalGrants := map[string]string{}
	var fm *queryManager
	var historyRole, employmentRole a.Definition
	var forecastGrant, forecastSubject string
	var forecaster *browser
	var calendar planBody
	var prior, julyOriginal, julyPeriod, augustPeriod string
	var pendingCost327 func()
	var total int64
	cases := []struct {
		name, paid                                string
		gross, personal, tax, net, withheld, unit int64
	}{
		{"R07", "2025-07-25", 2000000, 155000, 40350, 1804650, 66450, 307000},
		{"R08", "2025-08-25", 2000000, 155000, 40350, 1804650, 106800, 307000},
		{"R08A", "2025-08-29", 200000, 0, 17200, 182800, 124000, 0},
	}
	var enterprise string
	must(t, db.admin.QueryRow(db.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", db.instance).Scan(&enterprise))
	manager.enterprise = enterprise
	manager.owner = x.sample.bu
	revPass := id()
	manager.account = m.create("payroll-reversal"+suffix, x.sample.bu, revPass)
	reverseClerk := m.login("payroll-reversal"+suffix, revPass)
	var exitGrant, sideExitGrant, employmentRead, exitReadRole, exitReadGrant string
	var reverseRole, reverseGrant string
	var exitRole a.Definition
	for _, purpose := range []string{"employment", "basepay.history"} {
		r := manager.role(purpose, "enterprise", enterprise)
		for _, post := range posts {
			issued := manager.grant(r, post, "duty", nil)
			if purpose == "employment" && post == x.id {
				employmentRead = issued
			}
			if purpose == "basepay.history" && post == x.id {
				exitGrant, exitRole = issued, r
			} else if purpose == "basepay.history" && len(posts) == 2 {
				sideExitGrant = issued
			}
		}
	}
	for _, action := range []string{"payroll.read", "payroll.reverse", "payroll.accumulator.read", "payroll.accumulator.configure", "payroll.accumulator.opening", "payroll.accumulator.correct"} {
		role := manager.payrollRole("独立反向 "+action, action)
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: entity}, Definition: a.ScopeValue{ID: x.group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: x.group["id"].(string)}}}
		issued := manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}, 200)
		if action == "payroll.reverse" {
			reverseRole, reverseGrant = role, issued["target"].(string)
		}
		if action == "payroll.read" {
			exitReadRole, exitReadGrant = role, issued["target"].(string)
		}
		if nextEmployer && action == "payroll.accumulator.read" {
			// Compare the actual T2 assignments of duty, without submitting
			// wage, contribution or withholding originals to the manager.
			checkStatutoryDiagnosis326(m, subject, taxRead, accountReads, manager.account, issued["target"].(string), x.group["id"].(string))
		}
		if secondGroup != nil {
			scope := &a.PayrollScope{Payer: a.ScopeValue{ID: secondPayer}, Definition: a.ScopeValue{ID: secondGroup["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: secondGroup["id"].(string)}}}
			manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}, 200)
		}
	}
	if forecast {
		// An ordinary operator can hold all forecasting grants without ever
		// receiving authority to confirm, cancel or reverse payroll.
		pass := id()
		forecastSubject = m.create("forecast-clerk", x.sample.bu, pass)
		forecaster = m.login("forecast-clerk", pass)
		fm = &queryManager{managementFixture: m, account: forecastSubject, enterprise: enterprise, owner: x.sample.bu, clerk: forecaster}
		for _, purpose := range []string{"employment", "basepay.history"} {
			role := fm.role(purpose, "enterprise", enterprise)
			for _, post := range posts {
				g := fm.grant(role, post, "duty", nil)
				if purpose == "employment" && side != nil && post == side.id {
					employmentRole = role
					originalGrants[purpose] = g
				}
				if purpose == "basepay.history" && side != nil && post == side.id {
					originalGrants[purpose] = g
					historyRole = role
				}
			}
		}
		for _, action := range []string{"payroll.read", "payroll.run", "payroll.accumulator.read"} {
			forecastGrant = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, x.group)
			originalGrants[action] = forecastGrant
			if secondGroup != nil {
				grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, secondGroup)
			}
		}
		for action, field := range map[string]string{"legalentity.read": "name", "legalpurpose.check": "rule"} {
			originalGrants[action] = firstIssue(m, forecastSubject, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, action, field, ""), nil)
		}
	}
	paymentClerk := x.b
	if raising {
		paymentClerk = x.raisePayer327(m, enterprise)
		if paymentClerk.subject == clerk.subject || paymentClerk.subject == x.b.subject {
			t.Fatal("调薪、实付和所得未分岗")
		}
	}
	balanceUser := credentials(reverseClerk)
	mux := bootstrap.RegularTestMux(db.runtime)
	httpRegular := func(b *browser, path, key string, in, out any, expect int) []byte {
		t.Helper()
		var body bytes.Buffer
		method := "GET"
		if in != nil {
			method = "POST"
			must(t, json.NewEncoder(&body).Encode(in))
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, &body)
		for _, cookie := range b.client.Jar.Cookies(origin) {
			req.AddCookie(cookie)
		}
		req.Header.Set("X-CHNHCM-Request-ID", id())
		req.Header.Set("X-CSRF-Token", b.csrf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		passive := method == "GET" && strings.Contains(path, "/command-receipts/")
		var session string
		if passive {
			session = sessionTimes326(b)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if passive && rec.Code == 200 {
			head := req.Clone(req.Context())
			head.Method = http.MethodHead
			head.Header.Set("X-CHNHCM-Request-ID", id())
			check := httptest.NewRecorder()
			mux.ServeHTTP(check, head)
			if check.Code != rec.Code {
				t.Fatal("原号 HEAD 状态不同", path, check.Code)
			}
		}
		if passive && session != sessionTimes326(b) {
			t.Fatal("原号查询延长了会话", path)
		}
		if rec.Code != expect {
			t.Fatalf("payroll %s got %d want %d: %.175s", path, rec.Code, expect, rec.Body.String())
		}
		if out != nil {
			must(t, json.Unmarshal(rec.Body.Bytes(), out))
		}
		return rec.Body.Bytes()
	}
	httpPay := func(b *browser, path, key string, in, out any, expect int) {
		t.Helper()
		httpRegular(b, "payroll/"+path, key, in, out, expect)
	}
	checkHidden := func(original, unknown string) {
		t.Helper()
		if !bytes.Equal(httpRegular(reverseClerk, "payroll/"+original, "", nil, nil, 404),
			httpRegular(reverseClerk, "payroll/"+unknown, "", nil, nil, 404)) {
			t.Fatal("撤任职读后原件与不存在不同", original)
		}
	}
	checkReceipt := func(b *browser, key, action, kind, want, rev string) {
		t.Helper()
		var r p.RegularReceipt
		httpPay(b, "command-receipts/"+key, "", nil, &r, 200)
		if r.Request != key || r.Action != action || r.Original.Kind != kind || r.Original.ID != want || r.Original.Revision != rev {
			t.Fatal("bad receipt", r)
		}
	}
	choice := func(b *browser, kind, query, want string) p.RegularChoice {
		t.Helper()
		var rows p.RegularPage[p.RegularChoice]
		for page := 1; ; page++ {
			rows = p.RegularPage[p.RegularChoice]{}
			httpPay(b, "choices?purpose="+kind+"&"+query+"&page="+strconv.Itoa(page), "", nil, &rows, 200)
			if rows.Page != page || len(rows.Items) > 20 || rows.HasMore && len(rows.Items) != 20 {
				t.Fatal("invalid page", kind, page)
			}
			for _, item := range rows.Items {
				if item.Kind == kind && item.ID == want {
					return item
				}
			}
			if !rows.HasMore {
				break
			}
		}
		t.Fatal("missing payroll choice", kind, want, rows)
		return p.RegularChoice{}
	}
	var workspace struct{ Capabilities map[string]p.Capability }
	httpPay(reverseClerk, "workspace", "", nil, &workspace, 200)
	if !workspace.Capabilities["payroll.reverse"].Allowed || !workspace.Capabilities["payroll.accumulator.opening"].Allowed || workspace.Capabilities["payroll.seal"].Allowed {
		t.Fatal("workspace", workspace)
	}
	defs := map[string]p.BalanceDefinition{}
	for _, stage := range []string{"gross", "tax", "personal", "net"} {
		if nextEmployer {
			defs = transfer.definitions
			break
		}
		c := p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: stage, Name: "合成工资累计 " + stage, Currency: "CNY", Dimension: "person", Stage: stage, Members: []p.BalanceMember{{Member: strings.ToUpper(stage), Sign: 1}}}}
		if stage == "net" {
			c.Members = []p.BalanceMember{{Member: "TAX", Sign: -1}, {Member: "GROSS", Sign: 1}, {Member: "PERSONAL", Sign: -1}}
		}
		key := id()
		d, e := store.DefineBalance(db.ctx, balanceUser, key, c)
		must(t, e)
		again, e := store.DefineBalance(db.ctx, balanceUser, key, c)
		must(t, e)
		if !slices.Equal(d.Members, c.Members) || !slices.Equal(again.Members, c.Members) || d.Revision != again.Revision {
			t.Fatal("definition duplicate")
		}
		checkReceipt(reverseClerk, key, "create", "balanceDefinition", d.ID, d.Revision)
		defs[stage] = d
		t.Log("definition", stage, d.ID, d.Revision)
	}

	passiveChecks := map[string]bool{}
	checkRead := func(b *browser, domain, month, rev string, status int, want string) {
		t.Helper()
		path := "/api/v1/" + domain + "/assignments/" + x.id + "/assessment?month=" + month
		if rev != "" {
			path += "&revision=" + rev
		}
		req := httptest.NewRequest("GET", path, nil)
		for _, cookie := range b.client.Jar.Cookies(origin) {
			req.AddCookie(cookie)
		}
		req.Header.Set("X-CHNHCM-Request-ID", id())
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var got struct {
			Record  any
			Regular *struct{ Revision string }
		}
		must(t, json.Unmarshal(rec.Body.Bytes(), &got))
		if rec.Code != status || got.Record != nil || want == "" && got.Regular != nil || want != "" && (got.Regular == nil || got.Regular.Revision != want) {
			t.Fatalf("%s %s ref=%s got %d expected %d want %s: %.200s", domain, month, rev, rec.Code, status, want, rec.Body.String())
		}
		if sample == jointStandard && rev != "" && !passiveChecks[domain] && status == 200 {
			checkPassiveOriginal327(b, path)
			b.call("GET", strings.Split(path, "&revision=")[0]+"&passive=true", nil, "", 400)
			b.call("GET", strings.Split(path, "&revision=")[0]+"&revision="+id()+"&passive=true", nil, "", 404)
			b.call("POST", path+"&passive=true", planBody{}, id(), 400)
			passiveChecks[domain] = true
		}
		t.Log("read", domain, month, rev, rec.Code, want)
	}
	var housing, earlierHousing c.ContributionItem
	var movements, hidden []string
	var approved map[string]c.ContributionItem
	var beforeLoss c.ContributionItem
	checkHistory := func(month, rev, job string, singleAccount bool) {
		t.Helper()
		readAccount := func(b *browser, path, key string, in, out any, expect int) []byte {
			t.Helper()
			raw := httpRegular(b, path, key, in, out, expect)
			for _, value := range movements {
				if bytes.Contains(raw, []byte(value)) {
					t.Fatal("payroll movement in contribution read", value)
				}
			}
			for _, key := range []string{"resultId", "previousResultId", "paymentId", "paymentRequestId", "payLineId", "payrollLineId", "taxAccountId", "ledgerId", "taxRevision", "candidateId", "proposalId"} {
				if bytes.Contains(raw, []byte(`"`+key+`"`)) {
					t.Fatal("unrelated field", key)
				}
			}
			return raw
		}
		base := "contribution/accounts/" + housing.Account + "/obligations"
		query := "?personId=" + person + "&month=" + month
		path := base + "/" + housing.ID + query + "&revision=" + housing.Revision
		var v c.ContributionView
		for _, flag := range []string{"", "&includePayrollCollections=false"} {
			v = c.ContributionView{}
			raw := readAccount(clerk, path+flag, "", nil, &v, 200)
			if v.PayrollCollections != nil || bytes.Contains(raw, []byte("payrollCollections")) {
				t.Fatal("implicit history", flag)
			}
		}
		v = c.ContributionView{}
		raw := readAccount(clerk, path+"&includePayrollCollections=true", "", nil, &v, 200)
		if len(v.Items) != 1 || v.Items[0].Assignment != job || v.Items[0].Revision != housing.Revision {
			t.Fatal("wrong original", v.Items)
		}
		if v.Items[0].PayrollCents != 0 || v.Items[0].ID != housing.ID || v.Items[0].EmployeeCents != 50000 {
			t.Fatal("snapshot changed", v.Items)
		}
		var current c.ContributionView
		readAccount(clerk, base+query, "", nil, &current, 200)
		want := int64(50000)
		if len(movements) == 0 || month == "2025-07" && len(movements) == 2 {
			want = 0
		}
		if len(current.Items) != 1 || current.Items[0].ID != housing.ID || current.Items[0].PayrollCents != want {
			t.Fatal("current balance", current.Items)
		}
		pension := approved["pension"]
		detail := "contribution/accounts/" + pension.Account + "/obligations/" + pension.ID + query + "&revision=" + pension.Revision + "&includePayrollCollections=true"
		if singleAccount {
			denied := readAccount(clerk, detail, "", nil, nil, 404)
			absent := readAccount(clerk, strings.Replace(detail, pension.ID, id(), 1), "", nil, nil, 404)
			if !bytes.Equal(denied, absent) || !reflect.DeepEqual(v.Items[0], beforeLoss) {
				t.Fatal("revocation mismatch")
			}
			for _, value := range hidden {
				if value != "" && (bytes.Contains(raw, []byte(value)) || bytes.Contains(denied, []byte(value))) {
					t.Fatal("revoked value", value)
				}
			}
			if v.PayrollCollections != nil || bytes.Contains(raw, []byte("payrollCollections")) {
				t.Fatal("single account leaked group")
			}
			return
		}
		if v.PayrollCollections == nil || *v.PayrollCollections == nil || len(*v.PayrollCollections) != len(movements) {
			t.Fatalf("month %s expected %d events", month, len(movements))
		}
		if len(movements) == 0 {
			for _, invalid := range []string{base + query + "&includePayrollCollections=true", path + "&includePayrollCollections=1", path + "&includePayrollCollections=", path + "&includePayrollCollections=true&includePayrollCollections=false"} {
				readAccount(clerk, invalid, "", nil, nil, 400)
			}
		}
		if month == "2025-07" && len(movements) > 0 {
			var old c.ContributionView
			readAccount(clerk, base+"/"+earlierHousing.ID+query+"&revision="+earlierHousing.Revision+"&includePayrollCollections=true", "", nil, &old, 200)
			if len(old.Items) != 1 || old.Items[0].ID != earlierHousing.ID || old.Items[0].Revision != earlierHousing.Revision || old.Items[0].PayrollCents != 0 || old.PayrollCollections == nil || *old.PayrollCollections == nil || len(*old.PayrollCollections) != 0 {
				t.Fatal("post-cutoff history on old revision")
			}
		}
		if len(movements) == 3 && month == "2025-07" {
			probe := &lateCollectionGuard{revision: pension.Revision}
			read := func() {
				t.Helper()
				standard := mux
				defer func() { mux = standard }()
				mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard { probe.Guard = g; return probe })
				history := path + "&includePayrollCollections=true"
				var ok c.ContributionView
				readAccount(clerk, history, "", nil, &ok, 200)
				if probe.visits < 2 || !reflect.DeepEqual(ok, v) {
					t.Fatal("missing second account recheck", probe.visits)
				}
				probe.stop = probe.visits
				t.Log("U pension checks", pension.Revision, probe.stop)
				auth := f.Fail(401, "AUTH_REQUIRED", "private-session")
				for _, tc := range []struct {
					fault  error
					status int
				}{
					{nil, 404}, {auth, 401}, {errors.Join(auth, errors.New("private-dependency")), 503},
				} {
					probe.visits, probe.fault = 0, tc.fault
					denied := readAccount(clerk, history, "", nil, nil, tc.status)
					if probe.visits != probe.stop {
						t.Fatal("HTTP missed final check", probe.visits)
					}
					for _, value := range []string{"private-", "items", "payrollCollections", housing.ID, pension.Revision, (*v.PayrollCollections)[0].EventID} {
						if bytes.Contains(denied, []byte(value)) {
							t.Fatal("late disclosure", tc.status)
						}
					}
					probe.visits = 0
					var partial c.ContributionView
					err := with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
						probe.Guard = g
						var e error
						partial, e = social.Assessment(ctx, probe, c.AssessmentQuery{Account: housing.Account, ID: housing.ID, Month: month, Revision: housing.Revision, Person: person, IncludePayrollCollections: true})
						return e
					})
					var fault *f.Fault
					if probe.visits != probe.stop || !reflect.DeepEqual(partial, c.ContributionView{}) || !errors.As(err, &fault) || fault.Status != tc.status {
						t.Fatalf("late Go response %d visits %d/%d err %v", tc.status, probe.visits, probe.stop, err)
					}
				}
			}
			read()
		}
		beforeLoss = v.Items[0]
		var other c.ContributionView
		readAccount(clerk, detail, "", nil, &other, 200)
		if other.PayrollCollections == nil || !reflect.DeepEqual(*v.PayrollCollections, *other.PayrollCollections) {
			t.Fatal("different history between accounts")
		}
		hidden = []string{pension.Account, pension.ID, pension.Revision}
		var previous string
		var originals [5]string
		events := *v.PayrollCollections
		for pos, event := range events {
			if bytes.Contains(raw, []byte(movements[pos])) || db.scalar("SELECT count(*) FROM contribution.settlement_outbox WHERE instance_id=$1 AND result_id=$2 AND event_id=$3 AND source_revision=$4", db.instance, movements[pos], event.EventID, rev) != 1 {
				t.Fatal("wrong or leaked event", month, pos)
			}
			july := month == "2025-07"
			reversal := july && pos == 1 || !july && pos == 2
			status := "valid"
			if july && len(events) >= 2 && pos < 2 || !july && len(events) >= 3 && (pos == 1 || pos == 2) {
				status = "invalid"
			}
			delta, total := int64(155000), int64(155000)
			if july && reversal {
				delta, total = -155000, 0
			} else if !july && pos > 0 {
				delta = 0
			}
			if event.AssessmentRevision != rev || event.PreviousEventID != previous || event.Status != status || event.Reversal != reversal || event.DeltaCents != delta || event.MonthCents != total || len(event.Lines) != 5 {
				t.Fatal("event mismatch", month, pos, event)
			}
			previous = event.EventID
			hidden = append(hidden, event.EventID)
			for j, line := range event.Lines {
				amount := []int64{80000, 20000, 5000, 0, 50000}[j]
				source := approved[line.Kind]
				if line.ObligationID != source.ID || line.Revision != source.Revision || source.EmployeeCents != amount {
					t.Fatal("assessment original", source.ID, line)
				}
				hidden = append(hidden, line.AllocationID, line.OriginalAllocationID)
				if db.scalar(`SELECT count(*) FROM contribution.adoption_line a
 LEFT JOIN contribution.collection u ON u.instance_id=a.instance_id AND u.id=a.allocation_id AND u.obligation_id=a.obligation_id AND u.revision=a.revision
 WHERE a.instance_id=$1 AND a.result_id=$2 AND a.obligation_id=$3 AND a.revision=$4
 AND a.allocation_id IS NOT DISTINCT FROM nullif($5,'')::uuid AND a.carried=$6
 AND u.original_id IS NOT DISTINCT FROM nullif($7,'')::uuid
 AND (a.allocation_id IS NULL OR (u.source_kind='payroll' AND (a.carried OR u.movement_id=a.result_id)
 AND u.cents=CASE WHEN a.carried THEN $8::bigint ELSE $9::bigint END))`, db.instance, movements[pos], source.ID, source.Revision, line.AllocationID, line.Carried, line.OriginalAllocationID, amount, line.DeltaCents) != 1 {
					t.Fatal("allocation original", pos, line)
				}
				if line.Assignment != job || line.Kind != []string{"pension", "medical", "unemployment", "injury", "housing"}[j] || !f.ValidID(line.ObligationID) || !f.ValidID(line.Revision) ||
					pos > 0 && (line.ObligationID != events[0].Lines[j].ObligationID || line.Revision != events[0].Lines[j].Revision) {
					t.Fatal("wrong source", pos, j, line)
				}
				if pos == 0 {
					originals[j] = line.AllocationID
				}
				switch {
				case amount == 0:
					if line.Carried || line.AllocationID != "" || line.OriginalAllocationID != "" || line.DeltaCents != 0 || line.MonthCents != 0 {
						t.Fatal("injury", line)
					}
				case july && reversal:
					if line.Carried || !f.ValidID(line.AllocationID) || line.AllocationID == originals[j] || line.OriginalAllocationID != originals[j] || line.DeltaCents != -amount || line.MonthCents != 0 {
						t.Fatal("negative allocation", line)
					}
				case !july && pos > 0:
					if !line.Carried || line.AllocationID != originals[j] || line.OriginalAllocationID != "" || line.DeltaCents != 0 || line.MonthCents != amount {
						t.Fatal("carry", line)
					}
				default:
					if !f.ValidID(line.AllocationID) || pos > 0 && line.AllocationID == originals[j] || line.OriginalAllocationID != "" || line.Carried || line.DeltaCents != amount || line.MonthCents != amount {
						t.Fatal("fresh debit", line)
					}
				}
			}
			t.Log("U", month, movements[pos], event.EventID, event.PreviousEventID, rev, event.Status, delta, total, event.Lines[0].AllocationID)
		}
	}
	var contributionRevision string
	firstTax := map[string]string{}
	var julySecond, julyPromise327 string
	var adds, augustIDs []string
	var addRevision327 string
	schedule := []int{0, 0, 1, 2, 2}
	if reprice {
		schedule = []int{0, 0, 1}
	}
	bankLedger := func() tax.LedgerView {
		var out tax.LedgerView
		must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			var e error
			out, e = op.ReadLedger(ctx, ledger.Ledger, 3)
			return e
		}))
		if out.Status != "confirmed" || out.Version != 3 || out.Withheld != 106800 || len(out.Entries) != 2 {
			t.Fatal("换户应保留两笔已确认所得", out.Status)
		}
		return out
	}
	for n, i := range schedule {
		if n == 3 && invalidation == jointBank327 {
			initial := bankLedger()
			x.bankAccount327("replace")
			if !reflect.DeepEqual(initial, bankLedger()) {
				t.Fatal("更换主要账户影响原账")
			}
		}
		if nextEmployer && n < 2 {
			continue
		}
		tc := cases[i]
		var ledgerOffset int64
		if nextEmployer {
			ledgerOffset = 1
			tc.name += suffix
			if i == 2 {
				tc.tax, tc.net, tc.withheld = 6000, 194000, 40770
			} else {
				tc.personal, tc.unit, tc.tax, tc.net, tc.withheld = 341000, 675400, 34770, 1624230, 34770
			}
		}
		if raising {
			tc.name = "调薪-" + tc.name
			tc.gross, tc.personal, tc.tax, tc.net, tc.unit = 1050000, 155000, 11850, 883150, 307000
			tc.withheld = []int64{73950, 85800}[i]
			if sample == jointAugustRaise327 {
				tc.withheld = []int64{72450, 84300}[i]
				if i == 0 {
					tc.gross, tc.tax, tc.net = 1000000, 10350, 834650
				}
				if n == 2 {
					if julyOriginal == "" || julyOriginal != decision.july.ID {
						t.Fatal("七月尚未确认所得")
					}
					decision.confirm(x, "2025-08")
				}
			}
		} else if single {
			tc.name = "B-" + tc.name
			tc.gross, tc.personal, tc.tax, tc.net, tc.unit = 1200000, 114700, 17559, 1067741, 227180
			tc.withheld = []int64{50913, 68472}[i]
		}
		if unpaidPension {
			tc.name, tc.tax, tc.net, tc.withheld = "R07-PENSION-UNPAID", 42750, 1802250, 68850
		}
		month := tc.paid[:7]
		t.Log(tc.name)
		if n == 0 || n == 2 {
			calendar = x.memberCalendar(x.group, month, "", "", "")
			if secondGroup != nil {
				other := x.memberCalendar(secondGroup, month, "", "", "")
				if other["periodId"] != calendar["periodId"] || other["id"] == calendar["id"] {
					t.Fatal("日历应分别归组且属于同一工资期间")
				}
				t.Log("两组日历", month, calendar["id"], other["id"])
				if (sample == jointStandard || sample == jointUnchanged10000) && db.scalar("SELECT count(*) FROM payroll.member_calendar WHERE instance_id=$1 AND group_id IN ($2,$3)", db.instance, x.group["id"], secondGroup["id"]) != 2*(i+1) {
					t.Fatal("每个薪资组每月必须各有一本日历")
				}
			}
			if sample == jointBenefit && n == 0 {
				gap := f.Fail(409, "ASSIGNMENT_CHANGED", "任职或原办理已更新，请重读后核对")
				hidden := errors.New("private-directory")
				for _, tc := range []struct {
					cause  error
					status int
				}{
					{gap, 409}, {f.Fail(409, "ASSIGNMENT_CHANGED", "private-directory"), 503},
					{errors.Join(gap, hidden), 503}, {errors.Join(hidden, gap), 503},
				} {
					func() {
						visits := 0
						defer bootstrap.DirectoryPostFailureForTest(db.runtime, tc.cause, &visits)()
						for _, kind := range []string{"tax", "contribution"} {
							before := visits
							path := kind + "/assignments/" + x.id + "/assessment?month=" + month
							raw := httpRegular(clerk, path, "", nil, nil, tc.status)
							if visits == before || bytes.Contains(raw, []byte("private-")) || bytes.Contains(raw, []byte(person)) || bytes.Contains(raw, []byte("record")) {
								t.Fatal("directory result", kind, visits)
							}
							out, e := bootstrap.ReadPayrollOriginalForTest(db.runtime, credentials(clerk), kind, x.id, "/api/v1/"+path)
							var fault *f.Fault
							if out != nil || !errors.As(e, &fault) || fault.Status != tc.status || visits < before+2 {
								t.Fatal("directory Go result", kind, e, visits)
							}
							if tc.status == 409 && fault.Code != map[string]string{"tax": "M11_VERIFICATION", "contribution": "CONTRIBUTION_VERIFICATION"}[kind] {
								t.Fatal("directory code", kind, fault.Code)
							}
						}
						t.Log("verified directory fault", tc.status, visits)
					}()
				}
			}
			for _, domain := range []string{"tax", "contribution"} {
				checkRead(clerk, domain, month, "", 200, "")
			}
			prior = ""
			determineKey := id()
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				view, e := social.Determine(ctx, g, c.DetermineRequest{RequestID: determineKey, Assignment: x.id, Month: month, Enrollments: enrollments})
				if e != nil {
					return e
				}
				if sample == jointStandard && n == 0 {
					for _, l := range view.Items {
						if l.Kind == "housing" {
							earlierHousing = l
						}
					}
				}
				contributionRevision = view.Revision
				approved = map[string]c.ContributionItem{}
				for _, row := range view.Items {
					approved[row.Kind] = row
				}
				t.Log("M12", view.Revision, len(view.Items))
				for _, l := range view.Items {
					if l.Kind == "housing" {
						housing = l
					}
				}
				return e
			}))
			if sample == jointStandard && n == 0 {
				original := contributionRevision
				previous := policies[len(policies)-1]
				val := previous.SourceValue
				revised := *val.Policy
				if revised.Kind != "housing" || earlierHousing.Revision == "" {
					t.Fatal("housing source")
				}
				policyKey, reassessKey := id(), id()
				revised.Reference = "合成住房依据更正"
				val.Policy = &revised
				must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					_, e := social.Maintain(ctx, g, "policy", c.SourceCommand{RequestID: policyKey, Action: "correct", ID: previous.ID, Expected: previous.Revision, SourceValue: val})
					return e
				}))
				must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					view, e := social.Determine(ctx, g, c.DetermineRequest{RequestID: reassessKey, Assignment: x.id, Month: month, Expected: original, Enrollments: enrollments})
					if e != nil {
						return e
					}
					contributionRevision = view.Revision
					approved = map[string]c.ContributionItem{}
					for _, row := range view.Items {
						approved[row.Kind] = row
					}
					housing = approved["housing"]
					return nil
				}))
				if housing.ID != earlierHousing.ID || housing.Revision == earlierHousing.Revision || contributionRevision == original || len(approved) != 5 {
					t.Fatal("missing reassessment")
				}
				t.Log("U cutoff", original, contributionRevision, housing.ID, earlierHousing.Revision, housing.Revision)
				for _, check := range []struct{ key, action, revision string }{
					{determineKey, "determine", original}, {reassessKey, "reassess", contributionRevision}, {policyKey, "correct", ""},
				} {
					var receipt c.Receipt
					path := "contribution/command-receipts/" + check.key
					raw := httpRegular(clerk, path, "", nil, &receipt, 200)
					if receipt.RequestID != check.key || receipt.Action != check.action || bytes.Contains(raw, []byte("payrollCollections")) {
						t.Fatal("unexpected M12 receipt", receipt)
					}
					if check.revision == "" {
						checkPassiveOriginal327(clerk, "/api/v1/contribution/policies/"+receipt.Original.ID+"?revision="+receipt.Original.Revision)
						if bytes.Contains(raw, []byte(`"month"`)) || receipt.Original.Kind != "policy" {
							t.Fatal("policy receipt claimed a month", receipt)
						}
					} else if receipt.Month != month || receipt.Original != (c.OriginalRef{Kind: "assessment", ID: x.id, Revision: check.revision}) {
						t.Fatal("assessment receipt lost original month", receipt)
					}
					httpRegular(reverseClerk, path, "", nil, nil, 404)
					t.Log("M12 receipt", check.key, receipt.Action, receipt.Original.Revision, receipt.Month)
				}
			}
			checkRead(clerk, "contribution", month, "", 200, contributionRevision)
			checkRead(clerk, "contribution", month, contributionRevision, 200, contributionRevision)
			checkRead(reverseClerk, "contribution", month, contributionRevision, 404, "")
			if sample == jointStandard {
				movements = nil
				checkHistory(month, contributionRevision, x.id, false)
			}
		}
		period := calendar["periodId"].(string)
		if n == 3 {
			target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": calendar["id"], "elementId": element, "businessAt": "2025-08-28"}
			added := x.b.call("POST", payrollAPI+"/inputs", planBody{"entryKey": id(), "target": target, "directive": "ADD", "value": planBody{"amount": "2000"}}, id(), 200)
			adds = []string{added["id"].(string)}
			addRevision327 = added["revision"].(string)
			t.Log("ADD08", adds[0], added["revision"])
		}
		var benefit *payCost321
		if sample == jointBenefit {
			benefit = newPayCost321(x, person, x.id, "2025-07-12")
			benefit.confirm(12000)
			tc.personal, tc.net = 167000, 1792650
		}
		x.recover()
		if side != nil {
			side.recover()
		}
		trials := []planBody{x.run(period, id())}
		if side != nil {
			trials = append(trials, side.run(period, id()))
		}
		var trialIDs []string
		for _, trial := range trials {
			trialIDs = append(trialIDs, trial["id"].(string))
			t.Log("trial", period, calendar["id"], trial["id"], trial["gross"])
		}
		cred := credentials(x.b)
		move := func(kind string, cents int64, original string) string {
			t.Helper()
			var result c.Allocation
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				var e error
				result, e = social.WithGuard(g).RecordMovement(ctx, c.Movement{Person: person, Month: month, Obligation: housing.ID, Revision: housing.Revision, Kind: kind, Cents: cents, Original: original, Event: id(), Line: id()})
				return e
			}))
			return result.ID
		}
		counts := func() int {
			return db.scalar(`SELECT (SELECT count(*) FROM payroll.income_proposal)+(SELECT count(*) FROM payroll.regular_candidate)
            +(SELECT count(*) FROM payroll.regular_receipt)+(SELECT count(*) FROM payroll.settlement_receipt)
            +(SELECT count(*) FROM tax.regular_assessment)+(SELECT count(*) FROM tax.command_receipt)
            +(SELECT count(*) FROM tax.promise)+(SELECT count(*) FROM payroll.regular_allocation)+(SELECT count(*) FROM payroll.balance_batch)
            +(SELECT count(*) FROM payroll.balance_entry)+(SELECT count(*) FROM payroll.settlement_outbox)
            +(SELECT count(*) FROM contribution.collection)+(SELECT count(*) FROM payroll.sealed_result)
            +(SELECT count(*) FROM payroll.payable)+(SELECT count(*) FROM tax.ledger_entry)`)
		}
		blocked := func(stage string, command func() error) {
			t.Helper()
			if n != 0 || sample == jointCancelled327 {
				return
			}
			for _, kind := range []string{"other", "reservation"} {
				original := move(kind, 1, "")
				baseline := counts()
				e := command()
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status != 409 || counts() != baseline {
					t.Fatalf("%s %s expected rejection: %v", stage, kind, e)
				}
				offset := move(kind, -1, original)
				t.Log("blocked", stage, kind, original, offset, baseline)
			}
		}
		query := "businessAt=" + tc.paid + "&assignmentId=" + x.id + "&periodId=" + period
		for _, trial := range trials {
			item := choice(x.b, "trial", query, trial["id"].(string))
			if !item.Capabilities["propose"].Allowed || item.Period != period {
				t.Fatal("trial capability", item)
			}
		}
		if n == 3 {
			choice(x.b, "additional", query, adds[0])
		}
		proposeKey := id()
		payload := p.ProposalCommand{Period: period, PlannedDate: tc.paid, Previous: prior, Additional: adds, Order: 1, Trials: trialIDs}
		// Deliberately submit in the opposite order from the assignment sort.
		if side != nil && (x.id < side.id) != (sample == jointDualReverseOrder) {
			slices.Reverse(payload.Trials)
		}
		propose := func() (p.Proposal, error) { return store.Propose(db.ctx, cred, x.id, proposeKey, payload) }
		if sample == jointFreeze {
			lock := move("reservation", 45000, "")
			old := housingEnrollment
			value := old.SourceValue
			corrected := *value.Enrollment
			corrected.Declared = new(int64(700000))
			corrected.IncomeSource = ""
			value.Enrollment = &corrected
			var next c.Source
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				var e error
				next, e = social.Maintain(ctx, g, "enrollment", c.SourceCommand{RequestID: id(), Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: value})
				return e
			}))
			if next.Revision == old.Revision || !f.ValidID(next.Revision) {
				t.Fatal("housing update failed")
			}
			enrollments[slices.Index(enrollments, old.Revision)] = next.Revision
			request := c.DetermineRequest{RequestID: id(), Assignment: x.id, Month: month, Expected: contributionRevision, Enrollments: enrollments}
			var revised c.ContributionView
			httpRegular(clerk, "contribution/assignments/"+x.id+"/assessment?month="+month, request.RequestID, request, &revised, 200)
			if revised.Revision == request.Expected || !slices.ContainsFunc(revised.Items, func(row c.ContributionItem) bool {
				return row.Kind == "housing" && row.EmployeeCents == 35000 && row.ReservedCents == 45000 && row.ReviewRequired
			}) {
				t.Fatal("expected frozen housing", revised)
			}
			contributionRevision = revised.Revision
			checkQuote := func(held bool) {
				t.Helper()
				for _, purpose := range []string{"payroll", "tax"} {
					must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
						q, e := social.WithGuard(g).Quote(ctx, c.QuoteRequest{Person: person, Month: month, Expected: contributionRevision, Assignments: posts, Purpose: purpose})
						if e != nil {
							return e
						}
						if q.Obligation.AmountCents != 140000 || len(q.Lines) != 5 {
							return errors.New("wrong reprice")
						}
						for _, row := range q.Lines {
							if row.Kind != "housing" {
								continue
							}
							if row.EmployeeCents != 35000 || row.Proof.AmountCents != 50000 || row.Proof.Revision != housingProof.Revision || held && row.Status != "pending" || !held && row.Status != "enrolled" {
								return fmt.Errorf("incorrect protection %s %s %s", purpose, row.Status, row.Proof.Revision)
							}
							if purpose == "tax" {
								if row.ReservedCents != 0 || row.AvailableCents != 0 || row.EmployerCents != 0 {
									return errors.New("tax exposed collection")
								}
							} else if held && (row.ReservedCents != 45000 || row.AvailableCents != 0) || !held && (row.ReservedCents != 0 || row.AvailableCents != 35000) {
								return errors.New("unexpected housing availability")
							}
							return nil
						}
						return errors.New("missing housing")
					}))
				}
			}
			checkQuote(true)
			baseline := counts()
			denied, e := propose()
			var issue *f.Fault
			if !errors.As(e, &issue) || issue.Status != 409 || issue.Code != "M10_CONFLICT" || !reflect.DeepEqual(denied, p.Proposal{}) || counts() != baseline {
				t.Fatal("frozen proposal", denied, e)
			}
			release := move("reservation", -45000, lock)
			checkQuote(false)
			actual, e := propose()
			must(t, e)
			if actual.Personal != 140000 || actual.Gross != 2000000 {
				t.Fatal("post-release proposal", actual)
			}
			command := tax.EvaluateRequest{Proposal: actual.ID, Revision: actual.Revision, Ledger: ledger.Ledger, OpeningRevision: ledger.Revision, ExpectedVersion: 1}
			evalKey := id()
			var assessment tax.AssessmentRef
			httpRegular(clerk, "tax/assignments/"+x.id+"/assessment?month="+month, evalKey, command, &assessment, 200)
			if assessment.Tax != 40800 || db.scalar("SELECT count(*) FROM tax.applied_proof WHERE revision=$1 AND proof_revision=$2 AND paid=50000 AND ceiling=35000", assessment.ID, housingProof.Revision) != 1 {
				t.Fatal("wrong remittance or limit", assessment)
			}
			t.Log("freeze", lock, old.Revision, next.Revision, request.Expected, contributionRevision, release, "housing proof", housingProof.Revision, "proposal", proposeKey, actual.ID, "assessment", evalKey, assessment.ID)
			return
		}
		if sample == jointStandard && n == 3 {
			if prior == "" || len(adds) != 1 || !f.ValidID(element) || element == adds[0] {
				t.Fatal("追加缺少原封存或原输入")
			}
			before := counts()
			for _, wrong := range []string{element, id()} {
				payload.Additional = []string{wrong}
				refused, err := propose()
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(refused, p.Proposal{}) || counts() != before || db.scalar("SELECT count(*) FROM payroll.regular_receipt WHERE request_id=$1", proposeKey) != 0 {
					t.Fatal("未知或错误追加来源未拒绝", err)
				}
			}
			payload.Additional = adds
			t.Log("同一前件及试算，元素号和无关号均拒，恢复真实追加号后沿用请求", proposeKey)
		}
		blocked("proposal", func() error { _, e := propose(); return e })
		proposal, e := propose()
		must(t, e)
		if sample == jointStandard && n == 3 && db.scalar("SELECT count(*) FROM payroll.income_member WHERE proposal_id=$1 AND kind='add' AND source_id=$2 AND source_revision=$3 AND cents=200000", proposal.ID, adds[0], addRevision327) != 1 {
			t.Fatal("原号恢复后未采用原追加输入")
		}
		t.Log("proposal", proposal.ID, proposal.Revision, proposal.Gross, proposal.Personal)
		if sample == jointStandard && (n == 0 || n == 3) {
			x.incomeEvidence327(credentials(clerk), c.QuoteRequest{Person: person, Month: month, Expected: contributionRevision, Assignments: posts, Purpose: "tax"}, prior, julyOriginal)
		}
		scopeQuery := "balances?personId=" + person + "&payerId=" + entity + "&fromMonth=2025-07&toMonth=" + month
		proposalQuery := scopeQuery + "&proposalId=" + proposal.ID + "&proposalRevision=" + proposal.Revision
		choiceQuery := "choices?purpose=forecastProposal&" + query
		readCounts := func() [5]int {
			return [5]int{counts(), db.scalar("SELECT count(*) FROM payroll.trial"), db.scalar("SELECT count(*) FROM payroll.time_adoption"), db.scalar("SELECT coalesce(sum(received+adopted),0) FROM payroll.progress"), db.scalar("SELECT count(*) FROM payroll.inbox")}
		}
		if forecast && n == 0 && sample != jointHandoff && sample != jointSelection && sample != jointDual && sample != jointZero && sample != jointNewPayer {
			if sample == jointForecastTime {
				x.b.call("POST", "/api/v1/worktime/assignments/"+x.id+"/absence?month="+month, planBody{"days": 1, "dates": []string{"2025-07-15"}}, id(), 200)
				before := readCounts()
				var page p.RegularPage[p.RegularChoice]
				httpPay(forecaster, choiceQuery, "", nil, &page, 200)
				httpPay(forecaster, proposalQuery, "", nil, nil, 409)
				if len(page.Items) != 0 || readCounts() != before {
					t.Fatal("GET adopted time or stale plan", page)
				}
				return
			}
			for _, bad := range []string{proposalQuery + "&candidateId=" + id(), proposalQuery + "&throughSequence=1", proposalQuery + "&proposalId=" + id(), scopeQuery + "&proposalId=" + id(), scopeQuery + "&candidateId=", choiceQuery + "&q=x", choiceQuery + "&page=0", choiceQuery + "&accountId=" + id()} {
				httpPay(forecaster, bad, "", nil, nil, 400)
			}
			denied := httpRegular(reverseClerk, "payroll/"+proposalQuery, "", nil, nil, 403)
			for _, other := range []string{strings.Replace(proposalQuery, person, id(), 1), strings.Replace(proposalQuery, proposal.ID, id(), 1), strings.Replace(proposalQuery, "toMonth=2025-07", "toMonth=2025-08", 1)} {
				if !bytes.Equal(denied, httpRegular(reverseClerk, "payroll/"+other, "", nil, nil, 403)) {
					t.Fatal("original existence leaked before permission")
				}
				httpPay(forecaster, other, "", nil, nil, 404)
			}
			expected := map[string]string{proposal.ID: proposal.Revision}
			for k := 0; k < 20; k++ {
				other, e := store.Propose(db.ctx, cred, x.id, id(), payload)
				must(t, e)
				expected[other.ID] = other.Revision
			}
			before := readCounts()
			var last string
			for page := 1; page <= 2; page++ {
				var choices p.RegularPage[p.RegularChoice]
				httpPay(forecaster, choiceQuery+"&page="+strconv.Itoa(page), "", nil, &choices, 200)
				if choices.Page != page || choices.HasMore != (page == 1) || len(choices.Items) != []int{20, 1}[page-1] {
					t.Fatal("forecast page", page, len(choices.Items))
				}
				for _, item := range choices.Items {
					if item.Kind != "forecastProposal" || item.ID <= last || expected[item.ID] != item.Revision || item.Person != person || item.Assignment != x.id || item.Period != period || item.Order != 1 || item.PlannedDate != tc.paid || item.RecordedAt == "" || !item.Capabilities["forecast"].Allowed {
						t.Fatal("bad forecast choice", item)
					}
					delete(expected, item.ID)
					last = item.ID
				}
			}
			if len(expected) > 0 || before != readCounts() {
				t.Fatal("forecast paging changed facts or missed a plan")
			}
		}
		checkReceipt(x.b, proposeKey, "create", "proposal", proposal.ID, proposal.Revision)
		httpPay(reverseClerk, "command-receipts/"+proposeKey, "", nil, nil, 404)
		var replayProposal p.Proposal
		httpPay(x.b, "assignments/"+x.id+"/income-proposals", proposeKey, payload, &replayProposal, 200)
		changed := payload
		changed.Trials = slices.Clone(payload.Trials)
		slices.Reverse(changed.Trials)
		if single {
			changed.Order++
		}
		httpPay(x.b, "assignments/"+x.id+"/income-proposals", proposeKey, changed, nil, 409)
		if replayProposal.ID != proposal.ID {
			t.Fatal("different proposal on retry")
		}
		if proposal.Gross != tc.gross || proposal.Personal != tc.personal {
			t.Fatal("wrong proposal totals")
		}
		if n == 4 {
			if !slices.Equal(proposal.Additional, adds) {
				t.Fatal("missing authorized input")
			}
			firstRevoke(m, x.b.subject, inputRead)
			projected, err := store.OriginalProposal(db.ctx, cred, x.id, proposal.ID, proposal.Revision, false)
			must(t, err)
			replay, err := propose()
			must(t, err)
			if len(projected.Additional) != 0 || len(replay.Additional) != 0 {
				t.Fatal("input leaked after revoke")
			}
		}
		var ref tax.AssessmentRef
		evalKey := id()
		payloadTax := tax.EvaluateRequest{Proposal: proposal.ID, Revision: proposal.Revision, Ledger: ledger.Ledger, OpeningRevision: ledger.Revision, ExpectedVersion: int64(i+1) - ledgerOffset}
		taxPath := "tax/assignments/" + x.id + "/assessment?month=" + month
		receiptPath := "tax/command-receipts/" + evalKey
		evaluate := func() error {
			return with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				var e error
				ref, e = op.Evaluate(ctx, x.id, evalKey, payloadTax)
				return e
			})
		}
		if dualExecution {
			// Keep the real header lookup. Substitute one foreign scope key
			// per probe, and count any attempt to resolve sensitive details.
			baseline := counts()
			for _, field := range []string{"person", "authority", "assignment", "revision"} {
				checks, reads := 0, 0
				var got tax.AssessmentRef
				e := with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					header, details := op.PlanMatches, op.Plan
					op.PlanMatches = func(c context.Context, v tax.Plan) (bool, error) {
						checks++
						switch field {
						case "person":
							v.Person = id()
						case "authority":
							v.Authority = id()
						case "assignment":
							v.Assignment = id()
						case "revision":
							v.Revision = id()
						}
						return header(c, v)
					}
					op.Plan = func(c context.Context, k, r string) (tax.Plan, error) { reads++; return details(c, k, r) }
					var err error
					got, err = op.Evaluate(ctx, x.id, id(), payloadTax)
					return err
				})
				var fault *f.Fault
				if checks != 1 || reads != 0 || !errors.As(e, &fault) || fault.Status != 403 || got != (tax.AssessmentRef{}) || baseline != counts() {
					t.Fatal(field, checks, reads, e, got)
				}
			}
			// An unrelated assignment cannot distinguish an actual plan
			// from an absent revision through its preparation state.
			wrongPath := "tax/assignments/" + id() + "/assessment?month=" + month
			httpRegular(clerk, wrongPath, id(), payloadTax, nil, 403)
			wrong := payloadTax
			wrong.Revision = id()
			httpRegular(clerk, wrongPath, id(), wrong, nil, 403)
			if counts() != baseline {
				t.Fatal("foreign plan produced effects")
			}
		}
		blocked("evaluate", evaluate)
		var firstTaxHTTP tax.AssessmentRef
		httpRegular(clerk, taxPath, evalKey, payloadTax, &firstTaxHTTP, 200)
		must(t, evaluate())
		if single && !lockProbe && n == 0 {
			original := "assignments/" + x.id + "/income-proposals/" + proposal.ID + "?revision=" + proposal.Revision
			paths := []string{original, "choices?purpose=trial&" + query, "choices?purpose=additional&" + query,
				"choices?purpose=proposal&" + query, "choices?purpose=assessment&" + query + "&proposalId=" + proposal.ID + "&proposalRevision=" + proposal.Revision}
			for _, path := range paths {
				before := sessionTimes326(x.b)
				active := httpRegular(x.b, "payroll/"+path, "", nil, nil, 200)
				after := sessionTimes326(x.b)
				passive := httpRegular(x.b, "payroll/"+path+"&passive=true", "", nil, nil, 200)
				if before == after || after != sessionTimes326(x.b) || !bytes.Equal(active, passive) {
					t.Fatal("原拟发及选项重核活动或内容不符", path, before == after, after == sessionTimes326(x.b))
				}
			}
			t.Log("原拟发、试算、追加、拟发和评估选项，主动续期、被动不续、同内容", len(paths))
			x.checkProposalDeadline327(m, enterprise, payrollAPI+"/"+original)
		}
		if ref != firstTaxHTTP {
			t.Fatal("different assessment after first HTTP command")
		}
		unseenTax := httpRegular(clerk, "tax/command-receipts/"+id(), "", nil, nil, 404)
		expectHiddenTax := func() {
			t.Helper()
			if !bytes.Equal(unseenTax, httpRegular(clerk, receiptPath, "", nil, nil, 404)) {
				t.Fatal("tax receipt existence leaked")
			}
		}
		var replayTax tax.AssessmentRef
		var receiptTax tax.Receipt
		beforeTax := counts()
		httpRegular(clerk, taxPath, evalKey, payloadTax, &replayTax, 200)
		httpRegular(clerk, receiptPath, "", nil, &receiptTax, 200)
		if replayTax != ref || receiptTax.Original.ID != ref.ID || receiptTax.Assignment != x.id || receiptTax.Month != month {
			t.Fatal("wrong tax receipt")
		}
		if n == 0 {
			httpRegular(clerk, taxPath, evalKey, planBody{"proposalId": proposal.ID, "proposalRevision": proposal.Revision, "ledgerId": ledger.Ledger, "expectedVersion": 1}, nil, 400)
			bad := payloadTax
			bad.ExpectedVersion = 0
			httpRegular(clerk, taxPath, evalKey, bad, nil, 400)
			bad = payloadTax
			bad.OpeningRevision = id()
			httpRegular(clerk, taxPath, evalKey, bad, nil, 409)
			httpRegular(clerk, taxPath, id(), bad, nil, 409)
			if side != nil {
				httpRegular(clerk, strings.Replace(taxPath, x.id, side.id, 1), evalKey, payloadTax, nil, 403)
			}
			wrong := strings.Replace(taxPath, month, "2025-09", 1)
			httpRegular(clerk, wrong, evalKey, payloadTax, nil, 403)
			wrongKey := id()
			httpRegular(clerk, wrong, wrongKey, payloadTax, nil, 403)
			httpRegular(clerk, "tax/command-receipts/"+wrongKey, "", nil, nil, 404)
		}
		checkReadGap := func(stage string) {
			t.Helper()
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				checkAssessmentRead327(db, ctx, op, x.id, side.id, month, evalKey, payloadTax, ref, scope, stage)
				return nil
			}))
		}
		if sample == jointRepeatAssessment {
			checkReadGap("获权")
		}
		if counts() != beforeTax {
			t.Fatal("tax replay or denial produced new effects")
		}
		t.Log("assessment", ref.ID, ref.Member, ref.Tax, "request", evalKey)
		if firstTax[month] == "" {
			firstTax[month] = ref.ID
			checkRead(clerk, "tax", month, "", 200, ref.ID)
		} else {
			checkRead(clerk, "tax", month, "", 409, "")
			checkSelectionSignal(t, httpRegular(clerk, taxPath, "", nil, nil, 409))
			checkRead(clerk, "tax", month, firstTax[month], 200, firstTax[month])
		}
		checkRead(clerk, "tax", month, ref.ID, 200, ref.ID)
		checkRead(reverseClerk, "tax", month, ref.ID, 404, "")
		if ref.Tax != tc.tax {
			t.Fatal("wrong withholding")
		}
		if sample == jointSingle7400 {
			x.rejectRegularAsBonus327(month, ref.ID, contributionRevision)
		}
		if sample == jointRepeatAssessment {
			var otherProposal p.Proposal
			httpPay(x.b, "assignments/"+side.id+"/income-proposals", id(), payload, &otherProposal, 200)
			otherInput := payloadTax
			otherInput.Proposal, otherInput.Revision = otherProposal.ID, otherProposal.Revision
			otherPath := strings.Replace(taxPath, x.id, side.id, 1)
			var otherRef tax.AssessmentRef
			httpRegular(clerk, otherPath, id(), otherInput, &otherRef, 200)
			if !f.ValidID(otherRef.ID) || otherRef.Assignment != side.id {
				t.Fatal("incorrect assessment bearer", otherRef)
			}
			checkRead(clerk, "tax", month, "", 200, ref.ID)
			checkRead(clerk, "tax", month, otherRef.ID, 404, "")
			httpRegular(clerk, otherPath+"&revision="+ref.ID, "", nil, nil, 404)
			checkRepeatAssessment(t, db, &mux, clerk, httpRegular, taxPath, ref, payloadTax, func() p.Proposal {
				var next p.Proposal
				httpPay(x.b, "assignments/"+x.id+"/income-proposals", id(), payload, &next, 200)
				return next
			}, counts)
			for domain, setup := range map[string]string{"tax": taxSetupRead, "contribution": contributionSetupRead} {
				check := func(setupRead bool) {
					var got struct{ Capabilities map[string]c.Capability }
					httpRegular(clerk, domain+"/workspace", "", nil, &got, 200)
					want := map[string]c.Capability{domain + ".setup.read": {Allowed: setupRead}, domain + ".read": {Allowed: true}}
					if setupRead {
						want[domain+".setup"] = c.Capability{Allowed: true}
					}
					actions := []string{"enroll"}
					if domain == "tax" {
						actions = []string{"opening", "identity", "evaluate", "recognize"}
					}
					for _, a := range actions {
						want[domain+"."+a] = c.Capability{Allowed: true}
					}
					if !reflect.DeepEqual(got.Capabilities, want) {
						t.Fatal("wrong projection", got, want)
					}
				}
				check(true)
				firstRevoke(m, subject, setup)
				check(false)
			}
			another := x.hireAt326(431, "2025-01-01", "")
			firstIssue(m, subject, firstRole(a.Definition{TargetKind: "tax_withholding", TargetID: scope, StatutoryAt: a.OptionalText(day), StatutoryPersonID: a.OptionalText(another.sample.person)}, "tax.read", "taxBasis", ""), nil)
			beforeGap := counts()
			firstRevoke(m, subject, evaluateGrant)
			checkReadGap("撤办理")
			checkRead(clerk, "tax", month, "", 409, "")
			httpRegular(clerk, taxPath, id(), payloadTax, nil, 403)
			firstRevoke(m, subject, taxRead)
			checkReadGap("撤查阅")
			if counts() != beforeGap {
				t.Fatal("受限查阅或重送有业务新增")
			}
			checkRead(clerk, "tax", month, "", 404, "")
			checkRead(clerk, "tax", month, ref.ID, 404, "")
			expectHiddenTax()
			return
		}
		if sample == jointStandard && n == 1 {
			julySecond = ref.ID
		}
		if sample == jointStandard && n == 2 {
			// July has two revisions. August still has only one.
			checkRead(clerk, "tax", "2025-08", "", 200, ref.ID)
			julyPath := strings.Replace(taxPath, "2025-08", "2025-07", 1)
			checkSelectionSignal(t, httpRegular(clerk, julyPath, "", nil, nil, 409))
			for _, rev := range []string{firstTax["2025-07"], julySecond} {
				checkRead(clerk, "tax", "2025-07", rev, 200, rev)
				checkRead(clerk, "tax", "2025-08", rev, 404, "")
			}
			checkRead(clerk, "tax", "2025-07", ref.ID, 404, "")
			// The current month's trial is intact. Change only a previous
			// result's verified payer outcome and fail its payment lookup.
			baseline := counts()
			must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				failure := errors.New("late prior payment verification")
				reader := &evidenceProbe{EvidenceReader: op.Payments, failure: failure}
				op.Payments = reader
				original := op.CheckSources
				prior := ""
				op.CheckSources = func(ctx context.Context, result string, reversing bool) error {
					if e := original(ctx, result, reversing); e != nil {
						return e
					}
					if reversing || prior != "" {
						return errors.New("unexpected prior use")
					}
					prior = result
					return tax.AdoptionChanged()
				}
				ok, e := op.PayrollAssessmentEligible(ctx, ref.ID)
				if ok || !errors.Is(e, failure) || !f.ValidID(prior) || reader.calls != 1 {
					return fmt.Errorf("prior source hid payment: %t %v %d", ok, e, reader.calls)
				}
				t.Log("late payment after prior change", prior, ref.ID, reader.calls)
				return nil
			}))
			if baseline != counts() {
				t.Fatal("assessment lookup changed payroll")
			}
		}
		choice(x.b, "proposal", query, proposal.ID)
		if sample == jointBenefit {
			x.checkBalanceRosterFailures(store, httpRegular, reverseClerk, balanceUser, entity, person)
			lock, e := db.admin.Begin(db.ctx)
			must(t, e)
			defer lock.Rollback(db.ctx)
			_, e = lock.Exec(db.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+db.instance+"/"+side.id)
			must(t, e)
			rows, e := store.RegularChoices(db.ctx, cred, p.RegularBrowse{Purpose: "assessment", Day: proposal.PlannedDate, Assignment: x.id, Period: period, Proposal: proposal.ID, Revision: proposal.Revision})
			if !paydb.IsIncomeBusy(e) || !reflect.DeepEqual(rows, p.RegularPage[p.RegularChoice]{}) {
				t.Fatal("assessment ignored busy source", e, rows)
			}
			raw := httpRegular(x.b, "payroll/choices?purpose=assessment&"+query+"&proposalId="+proposal.ID+"&proposalRevision="+proposal.Revision, "", nil, nil, 409)
			if !bytes.Contains(raw, []byte("M10_INCOME_BUSY")) || bytes.Contains(raw, []byte(ref.ID)) || bytes.Contains(raw, []byte("items")) {
				t.Fatal("busy page", string(raw))
			}
			must(t, lock.Rollback(db.ctx))
			t.Log("assessment busy", proposal.ID, ref.ID)
		}
		selected := choice(x.b, "assessment", query+"&proposalId="+proposal.ID+"&proposalRevision="+proposal.Revision, ref.ID)
		if selected.Member != ref.Member || !selected.Capabilities["prepare"].Allowed {
			t.Fatal("assessment member", selected)
		}
		prepareKey := id()
		prepare := func() (p.Settlement, error) {
			return store.SettlementAction(db.ctx, cred, x.id, "prepare", prepareKey, p.SettlementCommand{Period: period, Proposal: proposal.ID, Revision: proposal.Revision, Assessment: ref.ID, Member: ref.Member})
		}
		if lockProbe {
			in := p.SettlementCommand{Period: period, Proposal: proposal.ID, Revision: proposal.Revision, Assessment: ref.ID, Member: ref.Member}
			x.order327(clerk, "/api/v1/"+taxPath, payloadTax, in, posts, manager, secondGroup)
			return
		}
		if (invalidation == jointRegistration327 || invalidation == jointBank327) && n == 3 {
			grant("tax_withholding", scope, "tax.correct", "", "taxBasis")
			correct := func(old tax.Source, value tax.SourceValue) tax.Source {
				t.Helper()
				var saved tax.Source
				must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					var err error
					saved, err = op.Change(ctx, old.Kind, id(), tax.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: value})
					return err
				}))
				if saved.ID != old.ID || saved.Previous != old.Revision || saved.Scope != scope {
					t.Fatal("更正未沿原登记号衔接", old.Kind)
				}
				return saved
			}
			issued, oldKey := ref, evalKey
			value := registration.SourceValue
			r := *value.Registration
			r.Number = "T1-CORRECTED"
			value.Registration = &r
			value.PurposeVersion = withholdingPurpose
			reg := correct(registration, value)
			evalKey = id()
			before := counts()
			var pending planBody
			httpRegular(clerk, taxPath, evalKey, payloadTax, &pending, 409)
			if pending["code"] != "M11_PENDING" || counts() != before {
				t.Fatal("未重核身份时产生评估", pending)
			}
			value = taxIdentity327.SourceValue
			rechecked := *value.Identity
			rechecked.Registration = reg.Revision
			value.Identity = &rechecked
			personRecord := correct(taxIdentity327, value)
			before = counts()
			firstRevoke(m, subject, evaluateGrant)
			httpRegular(clerk, taxPath, oldKey, payloadTax, nil, 403)
			checkRead(clerk, "tax", month, issued.ID, 200, issued.ID)
			evaluateGrant = grant("tax_withholding", scope, "tax.evaluate", "", "")
			var original tax.AssessmentRef
			httpRegular(clerk, taxPath, oldKey, payloadTax, &original, 200)
			if original != issued || counts() != before {
				t.Fatal("更号前旧评估重送改变结果", original)
			}
			stale, e := prepare()
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != 409 || counts() != before || !reflect.DeepEqual(stale, p.Settlement{}) {
				t.Fatal("已失效的旧评估用于准备", e)
			}
			t.Log("同主体更号，旧准备拒绝", fault.Code, "原号", oldKey)
			httpRegular(clerk, taxPath, evalKey, payloadTax, &ref, 200)
			if ref.ID == issued.ID || ref.Member == issued.Member || ref.Tax != 17200 || ref.Version != 3 || db.scalar("SELECT count(*) FROM tax.regular_assessment WHERE revision=$1 AND registration_revision=$2 AND identity_revision=$3 AND ledger_id=$4", ref.ID, reg.Revision, personRecord.Revision, ledger.Ledger) != 1 {
				t.Fatal("登记更号未在原账采用新登记及身份", ref)
			}
			before = counts()
			var again tax.AssessmentRef
			httpRegular(clerk, taxPath, evalKey, payloadTax, &again, 200)
			if again != ref || counts() != before {
				t.Fatal("登记重核后重复评估")
			}
			t.Log("同主体更号，原拟发原号续算追加", ref.ID, ref.Version, ref.Tax, evalKey)
		}
		if sample == jointProofSwap {
			row := pensionProof.SourceValue
			next := *row.Proof
			next.Version = id()
			row.Proof = &next
			var revised c.Source
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				var e error
				revised, e = social.Maintain(ctx, g, "proof", c.SourceCommand{RequestID: id(), Action: "correct", ID: pensionProof.ID, Expected: pensionProof.Revision, SourceValue: row})
				return e
			}))
			if !f.ValidID(revised.Revision) || revised.Revision == pensionProof.Revision {
				t.Fatal("missing proof change")
			}
			for _, purpose := range []string{"payroll", "tax"} {
				must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					q, e := social.WithGuard(g).Quote(ctx, c.QuoteRequest{Person: person, Month: month, Expected: contributionRevision, Assignments: posts, Purpose: purpose})
					if e != nil {
						return e
					}
					if !slices.ContainsFunc(q.Lines, func(l c.ObligationLine) bool {
						return l.Kind == "pension" && l.Proof.Revision == revised.Revision && l.Proof.AmountCents == 80000 && l.Proof.SourceVersion == next.Version
					}) {
						return errors.New("wrong proof")
					}
					return nil
				}))
			}
			before := counts()
			denied, e := prepare()
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != 409 || !tax.IsAdoptionChanged(e) || fault.Code != "M11_ADOPTION_CHANGED" || !reflect.DeepEqual(denied, p.Settlement{}) || before != counts() {
				t.Fatal("stale tax assessment used", denied, e)
			}
			first := ref
			must(t, evaluate())
			if ref != first || before != counts() {
				t.Fatal("changed assessment receipt")
			}
			evalKey = id()
			must(t, evaluate())
			if ref.ID == first.ID || ref.Member == first.Member || ref.Tax != first.Tax || ref.Tax != 40350 {
				t.Fatal("wrong proof reassessment", ref)
			}
			for assessment, proof := range map[string]string{first.ID: pensionProof.Revision, ref.ID: revised.Revision} {
				version := next.Version
				if assessment == first.ID {
					version = pensionProof.Proof.Version
				}
				if db.scalar("SELECT count(*) FROM tax.applied_proof WHERE revision=$1 AND proof_revision=$2 AND paid=80000 AND source_version=$3", assessment, proof, version) != 1 {
					t.Fatal("wrong proof adoption", assessment, proof)
				}
			}
			candidate, e := prepare()
			must(t, e)
			if !f.ValidID(candidate.ID) || candidate.NetCents != 1804650 || candidate.Tax.Revision != "" || candidate.Tax.CanReadOriginal || candidate.Contribution.Revision != "" || candidate.Contribution.CanReadOriginal || candidate.Tax.Amount != 40350 ||
				db.scalar("SELECT count(*) FROM payroll.regular_candidate WHERE candidate_id=$1 AND tax_revision=$2 AND tax_member=$3 AND contribution_revision=$4", candidate.ID, ref.ID, ref.Member, contributionRevision) != 1 {
				t.Fatal(candidate)
			}
			t.Log("proof swap", pensionProof.ID, pensionProof.Revision, revised.Revision, first.ID, ref.ID, prepareKey, candidate.ID)
			return
		}
		blocked("prepare", func() error { _, e := prepare(); return e })
		candidate, e := prepare()
		must(t, e)
		t.Log("candidate", candidate.ID, candidate.NetCents)
		checkReceipt(x.b, prepareKey, "prepare", "candidate", candidate.ID, candidate.ID)
		if sample == jointCancelled327 {
			recheck := func() (updated candidateBasis327) {
				t.Helper()
				must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
					view, err := social.Determine(ctx, g, c.DetermineRequest{RequestID: id(), Assignment: x.id, Month: month, Expected: contributionRevision, Enrollments: enrollments})
					if err != nil {
						return err
					}
					if view.Revision == contributionRevision || len(view.Items) != 5 {
						t.Fatal("兼岗退出后未重核参缴")
					}
					updated.social = view.Revision
					t.Log("兼岗退出后参缴重核", contributionRevision, view.Revision)
					return nil
				}))
				grant("tax_withholding", scope, "tax.correct", "", "taxBasis")
				must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					revised, err := op.Change(ctx, "identity", id(), tax.SourceCommand{Action: "correct", ID: taxIdentity327.ID, Expected: taxIdentity327.Revision, SourceValue: taxIdentity327.SourceValue})
					if err != nil {
						return err
					}
					if revised.Previous != taxIdentity327.Revision || revised.ID != taxIdentity327.ID {
						t.Fatal("税收身份未衔接")
					}
					updated.identity = revised.Revision
					t.Log("兼岗退出后税收身份重核", revised.Previous, revised.Revision)
					return nil
				}))
				return updated
			}
			case327 := cancelledPayroll327{x, side, manager, clerk, httpRegular, payload, payloadTax, checkReceipt, counts}
			case327.exercise(candidate, ref.ID, sidePay327, candidateBasis327{taxIdentity327.Revision, contributionRevision}, recheck)
			return
		}
		if benefit != nil {
			benefit.checkRegularCost(with, cred, balanceUser, payload, payloadTax, candidate)
			return
		}
		candidateQuery := func() string { return scopeQuery + "&candidateId=" + candidate.ID }
		forecastAllowed := func(who *browser, want bool) {
			t.Helper()
			desk, err := store.SettlementView(db.ctx, credentials(who), x.id, period, false)
			must(t, err)
			for _, item := range desk.Candidates {
				if item.ID == candidate.ID && item.Regular != nil {
					cap, ok := item.Regular.Capabilities["forecast"]
					if !ok || cap.Allowed != want {
						t.Fatal("candidate forecast access", want, item.ID)
					}
					return
				}
			}
			t.Fatal("missing pending original", candidate.ID)
		}
		if sample == jointHandoff {
			if x.b.subject == reverseClerk.subject || cred.Token == balanceUser.Token {
				t.Fatal("期初和封存须两名经办及各自会话")
			}
			handoff321(x, handoff, person, entity, period, candidate.ID, defs["gross"].Revision, cred, balanceUser, func() {
				forecastAllowed(forecaster, false)
				for _, path := range []string{proposalQuery, candidateQuery(), choiceQuery} {
					raw := httpRegular(forecaster, "payroll/"+path, "", nil, nil, 409)
					for _, field := range []string{"forecast", "items", "currentCents", "sequence", proposal.ID, candidate.ID} {
						if bytes.Contains(raw, []byte(field)) {
							t.Fatal("partial handoff", string(raw))
						}
					}
				}
			})
			return
		}
		if sample == jointDual || sample == jointZero || sample == jointNewPayer {
			forecastAllowed(forecaster, true)
			if sample == jointDual {
				// This disposable database still has both frozen payer rows.
				// Omit only one trial's evidence on read, then restore the reader.
				before := counts()
				var definition string
				must(t, db.runtime.Pool.QueryRow(db.ctx, "SELECT pg_get_functiondef('payroll.trial_line_payer_use_value(uuid,uuid,integer,integer)'::regprocedure)").Scan(&definition))
				target := trials[1]["id"].(string)
				if !f.ValidID(target) {
					t.Fatal("missing side trial")
				}
				func() {
					probe := strings.Replace(definition, "SELECT (jsonb_build_object", "SELECT CASE WHEN p_trial_id='"+target+"'::uuid THEN '{}'::jsonb ELSE (jsonb_build_object", 1)
					probe = strings.Replace(probe, "FROM payroll.trial_line_payer_use a WHERE", "END FROM payroll.trial_line_payer_use a WHERE", 1)
					if probe == definition || !strings.Contains(probe, "END FROM payroll.trial_line_payer_use a WHERE") {
						t.Fatal("missing payment reader")
					}
					db.exec(probe)
					defer db.exec(definition)
					view, err := store.SettlementView(db.ctx, cred, x.id, period, false)
					var fault *f.Fault
					if !errors.As(err, &fault) || fault.Status != 503 || !reflect.DeepEqual(view, p.SettlementView{}) {
						t.Fatal("partial desk on missing use", err)
					}
					for _, request := range []struct {
						who  *browser
						path string
					}{
						{forecaster, choiceQuery}, {forecaster, proposalQuery}, {forecaster, candidateQuery()},
						{x.b, "choices?purpose=proposal&" + query},
						{x.b, "choices?purpose=assessment&" + query + "&proposalId=" + proposal.ID + "&proposalRevision=" + proposal.Revision},
					} {
						raw := httpRegular(request.who, "payroll/"+request.path, "", nil, nil, 503)
						for _, hidden := range []string{candidate.ID, proposal.ID, person, target, "currentCents", "projectedCents", "items", "results"} {
							if bytes.Contains(raw, []byte(hidden)) {
								t.Fatal("partial response on missing use", hidden)
							}
						}
					}
				}()
				if counts() != before {
					t.Fatal("missing payer use mutated records")
				}
				t.Log("payer read gap", target, proposal.ID, candidate.ID, before)
				forecastAllowed(forecaster, true)
			}
			original := []string{proposalQuery, candidateQuery()}
			checkDenied := func(path string, status int) {
				t.Helper()
				raw := httpRegular(forecaster, "payroll/"+path, "", nil, nil, status)
				for _, field := range []string{person, entity, proposal.ID, candidate.ID, "currentCents", "projectedCents", "totals", "forecast"} {
					if bytes.Contains(raw, []byte(field)) {
						t.Fatal("leaked", status, field)
					}
				}
			}
			if sample == jointNewPayer {
				// June is part of the balance prefix even though the requested
				// interval and both current originals cover July only.
				for _, role := range []string{"employment", "basepay.history"} {
					manager.grant(manager.role(role, "enterprise", enterprise), junePost, "duty", nil)
				}
				visible := fm.grant(employmentRole, junePost, "duty", nil)
				fm.grant(historyRole, junePost, "duty", nil)
				june, err := store.OpenBalance(db.ctx, balanceUser, id(), p.OpeningBalanceCommand{
					Person: person, Payer: entity, Month: "2025-06", Action: "opening", Source: id(),
					Lines: []p.OpeningBalanceLine{{Revision: defs["gross"].Revision, Member: "GROSS", SourceLine: "PRIOR", Amount: 1200000}},
				})
				must(t, err)
				checkPrefix := func(allowed bool) {
					t.Helper()
					forecastAllowed(forecaster, allowed)
					for i, path := range original {
						if allowed {
							httpPay(forecaster, path, "", nil, nil, 200)
							continue
						}
						unknown := strings.Replace(path, []string{proposal.ID, candidate.ID}[i], id(), 1)
						raw := httpRegular(forecaster, "payroll/"+path, "", nil, nil, 404)
						if !bytes.Equal(raw, httpRegular(forecaster, "payroll/"+unknown, "", nil, nil, 404)) {
							t.Fatal("past assignment disclosed", i)
						}
					}
					if allowed {
						var choices p.RegularPage[p.RegularChoice]
						httpPay(forecaster, choiceQuery, "", nil, &choices, 200)
						if len(choices.Items) != 1 || choices.Items[0].ID != proposal.ID {
							t.Fatal("forecast not restored", choices)
						}
					} else {
						checkDenied(choiceQuery, 403)
					}
				}
				checkPrefix(true)
				fm.revoke(visible)
				checkPrefix(false)
				fm.grant(employmentRole, junePost, "duty", nil)
				checkPrefix(true)
				t.Log("prior payroll prefix", junePost, june.ID, proposal.ID, candidate.ID)
			}
			if sample == jointZero || sample == jointNewPayer {
				group := x.group
				more := map[string]string{}
				if sample == jointNewPayer {
					third := x.sample.h.create("NET323", "CN", "legal_person")["id"].(string)
					path := "/api/v1/legal-entities/" + third + "/purposes"
					rev := x.b.call("GET", path, nil, "", 200)["version"]
					x.b.call("POST", path, planBody{"expectedVersion": rev, "row": planBody{"id": id(), "role": "payroll", "kind": "declaration", "basis": "第三岗当前归属", "from": "2024-01-01"}}, id(), 200)
					group = x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "THIRD", "name": "第三岗另付", "employerId": third, "basis": "CALENDAR", "payDay": 25}, id(), 200)
					x.memberCalendar(group, month, "", "", "")
					for _, action := range []string{"payroll.read", "payroll.run", "payroll.accumulator.read"} {
						more[action] = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, group)
					}
				}
				zero := x.additionalGradedPost(day, x.grade)
				if zero.id == side.id || zero.id == x.id {
					t.Fatal("第三岗复用了既有任职")
				}
				zero.membership(group, day, "无计薪来源的现岗", "")
				fm.grant(employmentRole, zero.id, "duty", nil)
				fm.grant(fm.role("basepay", "enterprise", enterprise), zero.id, "duty", nil)
				history := fm.grant(historyRole, zero.id, "duty", nil)
				for _, path := range original {
					checkDenied(path+"&assignmentId="+zero.id, 404)
					checkDenied(path, 409)
				}
				var choices p.RegularPage[p.RegularChoice]
				httpPay(forecaster, choiceQuery, "", nil, &choices, 200)
				if len(choices.Items) != 0 {
					t.Fatal("stale plan offered")
				}
				checkRestricted := func() {
					t.Helper()
					forecastAllowed(forecaster, false)
					for i, path := range original {
						unknown := strings.Replace(path, []string{proposal.ID, candidate.ID}[i], id(), 1)
						got := httpRegular(forecaster, "payroll/"+path, "", nil, nil, 404)
						want := httpRegular(forecaster, "payroll/"+unknown, "", nil, nil, 404)
						if !bytes.Equal(got, want) {
							t.Fatal("different response for unauthorized current roster", string(got))
						}
					}
					checkDenied(choiceQuery, 403)
				}
				fm.revoke(history)
				checkRestricted()
				fm.grant(historyRole, zero.id, "duty", nil)
				if sample == jointNewPayer {
					for _, action := range []string{"payroll.run", "payroll.accumulator.read"} {
						fm.revoke(more[action])
						checkRestricted()
						more[action] = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, group)
					}
				}
				for _, path := range original {
					checkDenied(path, 409)
				}
				if sample == jointZero {
					// The candidate is still READY. A failure can occur while
					// checking a pending plan, before computing its forecast flag.
					checkLate := func(target string, opening bool, cause error) {
						t.Helper()
						probe := &forecastRecheck{
							PayAssignments: store.Assignments, BasePayAuthorizer: store.PayAccess, target: target, failure: cause,
							forecastRosterSource: store.BalancePosts, afterRoster: opening,
						}
						saved := store.BalancePosts
						defer func() {
							store.Assignments, store.PayAccess, store.BalancePosts = probe.PayAssignments, probe.BasePayAuthorizer, saved
						}()
						store.Assignments, store.PayAccess, store.BalancePosts = probe, probe, probe
						before := readCounts()
						readFailure := func(value, zero any, err error) {
							t.Helper()
							var fault *f.Fault
							if !errors.As(err, &fault) || fault.Code != "M10_VERIFICATION" || fault.Status != 503 || !errors.Is(err, cause) || !reflect.DeepEqual(value, zero) {
								t.Fatal("unverified forecast", opening, cause, err, value)
							}
						}
						publicFailure := func(raw []byte) {
							t.Helper()
							var fault f.Fault
							must(t, json.Unmarshal(raw, &fault))
							if fault.Code != "M10_VERIFICATION" || bytes.Contains(raw, []byte("private-")) || bytes.Contains(raw, []byte(candidate.ID)) || bytes.Contains(raw, []byte(target)) {
								t.Fatal("unverified forecast response", opening, string(raw))
							}
						}
						desk, err := store.SettlementView(db.ctx, credentials(forecaster), x.id, period, false)
						readFailure(desk, p.SettlementView{}, err)
						result := forecaster.call("GET", payrollAPI+"/assignments/"+x.id+"/settlement?periodId="+period, nil, "", 503)
						raw, err := json.Marshal(result)
						must(t, err)
						publicFailure(raw)
						for i, path := range append(original, choiceQuery) {
							if i == 2 {
								page, err := store.RegularChoices(db.ctx, credentials(forecaster), p.RegularBrowse{Purpose: "forecastProposal", Day: tc.paid, Assignment: x.id, Period: period})
								readFailure(page, p.RegularPage[p.RegularChoice]{}, err)
							} else {
								q := p.BalanceQuery{Person: person, Payer: entity, From: month, To: month}
								if i == 0 {
									q.Proposal, q.ProposalRevision = proposal.ID, proposal.Revision
								} else {
									q.Candidate = candidate.ID
								}
								got, err := store.PayrollBalance(db.ctx, credentials(forecaster), q)
								readFailure(got, p.PayrollBalance{}, err)
							}
							publicFailure(httpRegular(forecaster, "payroll/"+path, "", nil, nil, 503))
						}
						if probe.calls != 8 || before != readCounts() {
							t.Fatal("incomplete recheck or mutation", probe.calls)
						}
					}
					hidden := f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-absence")
					broken := f.Fail(409, "PRIVATE_CHANGED", "private-change")
					checkLate(zero.id, false, hidden)
					checkLate(zero.id, true, hidden)
					const later = "2025-07-02"
					last := x.additionalGradedPost(later, x.grade)
					if last.id == zero.id || last.id == x.id || last.id == side.id {
						t.Fatal("duplicate unpaid assignment", last.id)
					}
					last.membership(group, later, "另一无额岗", "")
					fm.grant(employmentRole, last.id, "duty", nil)
					fm.grant(historyRole, last.id, "duty", nil)
					unpaid := []string{last.id, zero.id}
					slices.Sort(unpaid)
					for _, target := range unpaid {
						for _, cause := range []error{errors.Join(broken, hidden), errors.Join(hidden, broken)} {
							checkLate(target, false, cause)
						}
					}
					forecastAllowed(forecaster, true)
					t.Log("ordered unpaid posts", unpaid)
				}
				t.Log("unpaid post", zero.id, "original", proposal.ID, candidate.ID)
				return
			}
			before := readCounts()
			for _, path := range original {
				for _, want := range []struct {
					payer, other string
					gross, net   int64
				}{
					{entity, side.id, 1200000, 1004650}, {secondPayer, x.id, 800000, 800000},
				} {
					query := strings.Replace(path, entity, want.payer, 1)
					checkDenied(query+"&assignmentId="+want.other, 404)
					for code, amount := range map[string]int64{"gross": want.gross, "net": want.net} {
						var result p.PayrollBalance
						httpPay(forecaster, query+"&code="+code, "", nil, &result, 200)
						fc := result.Forecast
						if fc == nil || len(fc.Rows) != 1 || fc.Proposal != proposal.ID || fc.Revision != proposal.Revision || result.Sequence != 0 {
							t.Fatal("payer forecast", result)
						}
						row := fc.Rows[0]
						if path == proposalQuery && code == "net" {
							if row.Unavailable != "notReached" || row.Current != nil || row.Projected != nil {
								t.Fatal(row)
							}
						} else if row.Current == nil || *row.Current != amount || row.Projected == nil || *row.Projected != amount || row.Posted != nil {
							t.Fatal(want.payer, code, amount, row)
						}
						t.Log("payer", want.payer, code, amount, fc.Mode, row.Unavailable)
					}
				}
			}
			if readCounts() != before {
				t.Fatal("forecast wrote facts")
			}
			entry, e := store.OpenBalance(db.ctx, balanceUser, id(), p.OpeningBalanceCommand{Person: person, Payer: secondPayer, Month: month, Action: "opening", Source: id(), Lines: []p.OpeningBalanceLine{{Revision: defs["gross"].Revision, Member: "GROSS", SourceLine: "P2-JUL", Amount: 800000}}})
			must(t, e)
			forecastAllowed(forecaster, false)
			for _, path := range append(original, choiceQuery) {
				checkDenied(path, 409)
			}
			t.Log("same-month opening", entry.ID)
			return
		}
		if sample == jointSelection {
			forecastAllowed(forecaster, true)
			// With current scope, an unavailable roster must fail the whole
			// desk. Verify this before the original posts leave the month.
			func() {
				originalPosts := store.BalancePosts
				defer func() { store.BalancePosts = originalPosts }()
				probe := &monthlyPosts{Store: originalPosts.(*staffdb.Store), failure: errors.New("roster fault")}
				store.BalancePosts = probe
				desk, err := store.SettlementView(db.ctx, credentials(forecaster), x.id, period, false)
				if probe.calls != 1 || !errors.Is(err, probe.failure) || !reflect.DeepEqual(desk, p.SettlementView{}) {
					t.Fatal("failed roster returned a partial current settlement", err, probe.calls)
				}
			}()
			original := []string{proposalQuery, candidateQuery()}
			unknown := []string{strings.Replace(proposalQuery, proposal.ID, id(), 1), scopeQuery + "&candidateId=" + id()}
			for i, path := range original {
				httpPay(forecaster, path, "", nil, nil, 200)
				httpPay(forecaster, unknown[i], "", nil, nil, 404)
			}
			for _, check := range []struct{ action, field string }{{"legalpurpose.check", "rule"}, {"legalentity.read", "name"}} {
				fm.revoke(originalGrants[check.action])
				forecastAllowed(forecaster, false)
				for _, path := range []string{choiceQuery, proposalQuery, candidateQuery(), unknown[0], unknown[1]} {
					httpPay(forecaster, path, "", nil, nil, 403)
				}
				originalGrants[check.action] = firstIssue(m, forecastSubject, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, check.action, check.field, ""), nil)
			}
			// Move only the current assignment to G2. The old proposal and
			// unsealed candidate must retain both original G1 assignments.
			leave := func(post string) planBody {
				path := "/api/v1/assignments/" + post
				version := x.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
				action := "/leave"
				if post == side.id {
					action = "/end"
				}
				return x.b.call("POST", path+action, planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "聘期届满", "expectedSourceVersion": version}, id(), 200)
			}
			leave(side.id)
			g2 := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2024-01-01", "code": "REVISED", "name": "调入工资组", "employerId": entity, "basis": "CALENDAR", "payDay": 25}, id(), 200)
			x.membership(g2, "2025-01-01", "追溯更正归属", primaryMembership["revision"].(string))
			if next := x.memberCalendar(g2, month, "", "", ""); next["periodId"] != period {
				t.Fatal("group period changed", next["periodId"])
			}
			g2Grants := map[string]string{}
			for _, action := range []string{"payroll.read", "payroll.run", "payroll.accumulator.read"} {
				g2Grants[action] = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, g2)
			}
			x.recover()
			fresh := x.run(period, id())
			if fresh["gross"] != "12000.00" {
				t.Fatal("current assignment", fresh["gross"])
			}
			payload.Trials = []string{fresh["id"].(string)}
			// Ending the other employment changes the roster adopted by M12.
			var fault *f.Fault
			if stale, err := store.Propose(db.ctx, cred, x.id, id(), payload); !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_CHANGED" || stale.ID != "" {
				t.Fatal("outdated contribution", stale.ID, err)
			}
			request := c.DetermineRequest{RequestID: id(), Assignment: x.id, Month: month, Expected: contributionRevision, Enrollments: enrollments}
			var updated c.ContributionView
			httpRegular(clerk, "contribution/assignments/"+x.id+"/assessment?month="+month, request.RequestID, request, &updated, 200)
			if updated.Revision == request.Expected || !f.ValidID(updated.Revision) || len(updated.Items) != 5 {
				t.Fatal("missing M12 reassessment")
			}
			expected := map[string]string{}
			var current string
			for k := 0; k < 21; k++ {
				v, e := store.Propose(db.ctx, cred, x.id, id(), payload)
				must(t, e)
				expected[v.ID] = v.Revision
				current = scopeQuery + "&proposalId=" + v.ID + "&proposalRevision=" + v.Revision
			}
			checkPage := func() {
				t.Helper()
				before := readCounts()
				var last string
				for page, size := range []int{20, 1, 0} {
					var choices p.RegularPage[p.RegularChoice]
					httpPay(forecaster, choiceQuery+"&page="+strconv.Itoa(page+1), "", nil, &choices, 200)
					if choices.Page != page+1 || choices.HasMore != (page == 0) || choices.Items == nil || len(choices.Items) != size {
						t.Fatal("mixed page", page, choices.Page, choices.HasMore, len(choices.Items))
					}
					for _, item := range choices.Items {
						if item.ID <= last || item.Revision == "" || expected[item.ID] != item.Revision || item.Assignment != x.id || item.Period != period || item.Order != 1 || item.PlannedDate != tc.paid || !item.Capabilities["forecast"].Allowed {
							t.Fatal("mixed choice", item)
						}
						last = item.ID
					}
				}
				httpPay(forecaster, current, "", nil, nil, 200)
				if before != readCounts() {
					t.Fatal("mixed forecast mutated facts")
				}
			}
			checkOld := func(status int) {
				t.Helper()
				for i, path := range original {
					got := httpRegular(forecaster, "payroll/"+path, "", nil, nil, status)
					if status == 404 && !bytes.Equal(got, httpRegular(forecaster, "payroll/"+unknown[i], "", nil, nil, 404)) {
						t.Fatal("original disclosed", i)
					}
				}
			}
			checkOld(409)
			checkPage()
			for _, action := range []string{"employment", "basepay.history", "payroll.run", "payroll.accumulator.read", "payroll.read"} {
				t.Log("withdraw old", action)
				fm.revoke(originalGrants[action])
				checkOld(404)
				checkPage()
				if action == "employment" {
					originalGrants[action] = fm.grant(employmentRole, side.id, "duty", nil)
				} else if action == "basepay.history" {
					originalGrants[action] = fm.grant(historyRole, side.id, "duty", nil)
				} else {
					originalGrants[action] = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, x.group)
				}
				checkOld(409)
			}
			left := leave(x.id)
			checkOld(409)
			httpPay(forecaster, choiceQuery, "", nil, nil, 409)
			forecastAllowed(forecaster, false)
			fm.revoke(originalGrants["basepay.history"])
			checkOld(404)
			originalGrants["basepay.history"] = fm.grant(historyRole, side.id, "duty", nil)

			// The old posts have both ended. G2 now has only a rehire with
			// no pay, so it will not appear among contributing assignments.
			rehire := x.b.call("POST", "/api/v1/hires", planBody{
				"person": person, "employer": entity, "department": x.sample.dep, "job": x.sample.job,
				"arrival": "2025-07-03", "notice": "同月再聘", "rehireOf": planBody{"action": left["action"], "revision": left["revision"]},
			}, id(), 200)
			newID := rehire["assignment"].(string)
			if newID == x.id || newID == side.id {
				t.Fatal("reused assignment on rehire")
			}
			db.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history'])", db.instance, x.b.subject, newID)
			next := *x
			next.id, next.term = newID, payrollAPI+"/assignments/"+newID
			next.membership(g2, "2025-07-03", "再聘暂未定薪", "")
			employment := fm.grant(employmentRole, newID, "duty", nil)
			basic := fm.grant(fm.role("basepay", "enterprise", enterprise), newID, "duty", nil)
			history := fm.grant(historyRole, newID, "duty", nil)
			t.Log("rehire without wages", newID, "originals", proposal.ID, candidate.ID)
			before := readCounts()
			checkEmpty := func(exact, choices int, cause error) {
				t.Helper()
				checkOld(exact)
				for i, path := range append(original, choiceQuery) {
					want := exact
					var value any
					var zero any
					var err error
					if i == 2 {
						want = choices
						zero = p.RegularPage[p.RegularChoice]{}
						value, err = store.RegularChoices(db.ctx, credentials(forecaster), p.RegularBrowse{Purpose: "forecastProposal", Day: tc.paid, Assignment: x.id, Period: period})
					} else {
						q := p.BalanceQuery{Person: person, Payer: entity, From: month, To: month}
						if i == 0 {
							q.Proposal, q.ProposalRevision = proposal.ID, proposal.Revision
						} else {
							q.Candidate = candidate.ID
						}
						zero = p.PayrollBalance{}
						value, err = store.PayrollBalance(db.ctx, credentials(forecaster), q)
					}
					var fault *f.Fault
					if !errors.As(err, &fault) || fault.Status != want || !reflect.DeepEqual(value, zero) || cause != nil && !errors.Is(err, cause) {
						t.Fatalf("empty roster %d: want %d, got %v %+v", i, want, err, value)
					}
					got := httpRegular(forecaster, "payroll/"+path, "", nil, nil, want)
					for _, private := range []string{newID, proposal.ID, candidate.ID, "currentCents", "projectedCents", "items", "roster fault"} {
						if bytes.Contains(got, []byte(private)) {
							t.Fatal("partial forecast or diagnostic", i, private)
						}
					}
				}
				// Neither original post covers this month now. The authorized
				// historical candidate remains available without a forecast.
				if cause == nil && (exact != 404 || choices == 403) {
					forecastAllowed(forecaster, false)
				}
				if before != readCounts() {
					t.Fatal("empty roster read changed facts")
				}
			}
			checkEmpty(409, 409, nil)
			fm.revoke(employment)
			checkEmpty(404, 403, nil)
			fm.grant(employmentRole, newID, "duty", nil)
			// The directed history role itself grants read. Removing a
			// separate read role leaves both rights until history is revoked.
			fm.revoke(basic)
			checkEmpty(409, 409, nil)
			fm.revoke(history)
			checkEmpty(404, 403, nil)
			fm.grant(fm.role("basepay", "enterprise", enterprise), newID, "duty", nil)
			checkEmpty(404, 403, nil)
			fm.grant(historyRole, newID, "duty", nil)
			for _, action := range []string{"payroll.read", "payroll.run", "payroll.accumulator.read"} {
				fm.revoke(g2Grants[action])
				checkEmpty(404, 403, nil)
				g2Grants[action] = grantCalculationRole(fm, forecastSubject, action, []string{"amount"}, nil, g2)
			}
			fm.revoke(originalGrants["basepay.history"])
			checkEmpty(404, 409, nil)
			fm.grant(historyRole, side.id, "duty", nil)
			checkHistoricalCandidate := func(calls *int) {
				t.Helper()
				n, before := *calls, readCounts()
				forecastAllowed(forecaster, false)
				if *calls != n || before != readCounts() {
					t.Fatal("history-only candidate queried the current roster or wrote facts")
				}
			}
			orig := store.BalancePosts
			defer func() { store.BalancePosts = orig }()
			probe := &monthlyPosts{Store: orig.(*staffdb.Store), failure: errors.New("roster fault")}
			store.BalancePosts = probe
			checkEmpty(503, 503, probe.failure)
			checkHistoricalCandidate(&probe.calls)
			if probe.calls < 6 {
				t.Fatal("current roster not checked", probe.calls)
			}
			store.BalancePosts = orig
			second := &forecastRecheck{PayAssignments: store.Assignments, BasePayAuthorizer: store.PayAccess, target: newID, failure: f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "roster fault")}
			defer func() { store.Assignments, store.PayAccess = second.PayAssignments, second.BasePayAuthorizer }()
			store.Assignments, store.PayAccess = second, second
			checkEmpty(503, 503, second.failure)
			checkHistoricalCandidate(&second.calls)
			if second.calls < 7 {
				t.Fatal("missing M04 rechecks", second.calls)
			}
			store.Assignments, store.PayAccess = second.PayAssignments, second.BasePayAuthorizer
			checkEmpty(409, 409, nil)
			return
		}
		if forecast && (n == 0 || n == 3 || n == 4) {
			before := readCounts()
			forecastAllowed(forecaster, true)
			for _, mode := range []string{"proposal", "candidate"} {
				path := proposalQuery
				if mode == "candidate" {
					path = candidateQuery()
				}
				var result, again p.PayrollBalance
				httpPay(forecaster, path, "", nil, &result, 200)
				httpPay(forecaster, path, "", nil, &again, 200)
				fc := result.Forecast
				if !reflect.DeepEqual(result, again) || fc == nil || fc.Mode != mode || fc.Proposal != proposal.ID || fc.Revision != proposal.Revision || len(fc.Rows) != 4 || result.Sequence != int64([]int{0, 2, 3, 4, 6}[n]) || result.Posted != (n > 0) {
					t.Fatal("incorrect forecast baseline", mode, n, result.Sequence, result.Posted, fc)
				}
				if mode == "proposal" && (fc.Condition != "awaitingAssessment" || fc.Candidate != "") || mode == "candidate" && (fc.Condition != "awaitingSeal" || fc.Candidate != candidate.ID) {
					t.Fatal("forecast condition", fc)
				}
				wanted := map[string]int64{"gross": tc.gross, "net": tc.net, "personal": tc.personal, "tax": tc.tax}
				for _, row := range fc.Rows {
					want, ok := wanted[row.Code]
					delete(wanted, row.Code)
					if !ok || row.Definition != defs[row.Code].ID || row.Revision != defs[row.Code].Revision || row.Assignment != "" || row.Stage != row.Code {
						t.Fatal("forecast identity", row)
					}
					if n == 0 {
						if row.Posted != nil || !slices.Equal(row.PostedMissing, []string{"2025-07"}) || result.Totals == nil {
							t.Fatal("empty forecast", row)
						}
					} else {
						if row.Posted == nil || *row.Posted != map[string]int64{"gross": 4000000, "net": 3609300, "personal": 310000, "tax": 80700}[row.Code] || len(row.PostedMissing) != 0 {
							t.Fatal("posted prefix", row)
						}
					}
					if mode == "proposal" && row.Stage != "gross" {
						if row.Reached || row.Unavailable != "notReached" || row.Current != nil || row.Projected != nil || row.ProjectedMissing != nil {
							t.Fatal("stage not reached", row)
						}
						continue
					}
					projected := want
					if n > 0 {
						projected = map[string]int64{"gross": 4200000, "net": 3792100, "personal": 310000, "tax": 97900}[row.Code]
					}
					if !row.Reached || row.Current == nil || *row.Current != want || row.Projected == nil || *row.Projected != projected || row.ProjectedMissing == nil || len(*row.ProjectedMissing) != 0 || row.Unavailable != "" {
						t.Fatal("wrong forecast", row)
					}
					t.Log("forecast", n, mode, row.Code, result.Sequence, *row.Current, *row.Projected)
				}
			}
			if n == 3 {
				var monthOnly p.PayrollBalance
				httpPay(forecaster, strings.Replace(candidateQuery(), "fromMonth=2025-07", "fromMonth=2025-08", 1)+"&code=net", "", nil, &monthOnly, 200)
				if monthOnly.Forecast == nil || len(monthOnly.Forecast.Rows) != 1 || *monthOnly.Forecast.Rows[0].Projected != 1987450 {
					t.Fatal("august only")
				}
				firstRevoke(m, forecastSubject, forecastGrant)
				forecastAllowed(forecaster, false)
				httpPay(forecaster, candidateQuery(), "", nil, nil, 404)
				forecastGrant = grantCalculationRole(manager, forecastSubject, "payroll.accumulator.read", []string{"amount"}, nil, x.group)
			}
			if before != readCounts() {
				t.Fatal("prediction changed state")
			}
		}
		key := id()
		sealer := x.b
		var restoreSeal func() string
		var sealGrant string
		if n == 1 && !single {
			sealer = reverseClerk
			if _, err := store.SettlementAction(db.ctx, balanceUser, x.id, "confirm", key, p.SettlementCommand{Period: period, Candidate: candidate.ID}); err == nil {
				t.Fatal("missing seal allowed")
			}
			role := manager.payrollRole("仅封存", "payroll.seal")
			groupScope := &a.PayrollScope{Payer: a.ScopeValue{ID: entity}, Definition: a.ScopeValue{ID: x.group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: x.group["id"].(string)}}}
			restoreSeal = func() string {
				return manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty", Attribution: groupScope}, 200)["target"].(string)
			}
			sealGrant = restoreSeal()
			cmd := p.SettlementCommand{Period: period, Candidate: candidate.ID}
			if _, err := store.SettlementAction(db.ctx, balanceUser, side.id, "cancel", id(), cmd); err == nil {
				t.Fatal("cancel on different post")
			}
			other, err := store.SettlementView(db.ctx, balanceUser, side.id, period, false)
			must(t, err)
			if slices.ContainsFunc(other.Candidates, func(row p.Settlement) bool { return row.ID == candidate.ID && (row.CanConfirm || row.CanCancel) }) {
				t.Fatal("candidate on wrong post")
			}
			canConfirm := func(allowed, cancel bool) {
				t.Helper()
				view, err := store.SettlementView(db.ctx, balanceUser, x.id, period, false)
				must(t, err)
				if !slices.ContainsFunc(view.Candidates, func(row p.Settlement) bool {
					return row.ID == candidate.ID && row.CanConfirm == allowed && row.CanCancel == cancel
				}) {
					t.Fatal("confirmation eligibility", allowed)
				}
			}
			if secondGroup != nil {
				before := counts()
				canConfirm(false, false)
				if _, err = store.SettlementAction(db.ctx, balanceUser, x.id, "cancel", id(), cmd); err == nil || before != counts() {
					t.Fatal("只有主组封存权时允许取消双岗准备")
				}
				secondary := &a.PayrollScope{Payer: a.ScopeValue{ID: secondPayer}, Definition: a.ScopeValue{ID: secondGroup["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: secondGroup["id"].(string)}}}
				manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty", Attribution: secondary}, 200)
			}
			// A reversal-only clerk does not start with the M02 grants used
			// in payment responsibility checks. Test the two omissions apart.
			var forecastRun string
			if forecast {
				forecastRun = grantCalculationRole(manager, manager.account, "payroll.run", []string{"amount"}, nil, x.group)
			}
			withoutPurpose := func(missing string) {
				before := counts()
				t.Helper()
				canConfirm(false, true)
				if forecast {
					forecastAllowed(reverseClerk, false)
					httpPay(reverseClerk, candidateQuery(), "", nil, nil, 403)
					httpPay(reverseClerk, choiceQuery, "", nil, nil, 403)
				}
				denied, err := store.SettlementAction(db.ctx, balanceUser, x.id, "confirm", key, cmd)
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status != 403 || !reflect.DeepEqual(denied, p.Settlement{}) {
					t.Fatal("missing payer authority", missing, err)
				}
				if counts() != before {
					t.Fatal("effects after denied confirmation", missing)
				}
			}
			withoutPurpose("both")
			enterpriseScope := a.Definition{TargetKind: "enterprise", TargetID: enterprise}
			purposeGrant := firstIssue(m, manager.account, firstRole(enterpriseScope, "legalpurpose.check", "rule", ""), nil)
			withoutPurpose("legalentity.read")
			firstRevoke(m, manager.account, purposeGrant)
			firstIssue(m, manager.account, firstRole(enterpriseScope, "legalentity.read", "name", ""), nil)
			withoutPurpose("legalpurpose.check")
			purposeRole := firstRole(enterpriseScope, "legalpurpose.check", "rule", "")
			purposeRole.Version.Name += "再次授权"
			purposeRole.NewScope.Name += "再次授权"
			purposeRole.NewFields.Name += "再次授权"
			firstIssue(m, manager.account, purposeRole, nil)
			canConfirm(true, true)
			if forecast {
				firstRevoke(m, manager.account, forecastRun)
			}
			runRole := manager.payrollRole("独立试算", "payroll.run")
			runGrant := manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: runRole, ConfigID: runRole, Source: "duty", Attribution: groupScope}, 200)["target"].(string)
			canConfirm(true, true)
			if forecast {
				forecastAllowed(reverseClerk, true)
				firstRevoke(m, manager.account, sealGrant)
				forecastAllowed(reverseClerk, true)
				canConfirm(false, false)
				httpPay(reverseClerk, candidateQuery(), "", nil, nil, 200)
				httpPay(reverseClerk, proposalQuery, "", nil, nil, 200)
				sel := choice(reverseClerk, "forecastProposal", query, proposal.ID)
				if !sel.Capabilities["forecast"].Allowed {
					t.Fatal("forecast requires seal")
				}
				sealGrant = manager.cmd(manager.root, a.ManagementCommand{Operation: "grant.issue", Subject: manager.account, Role: role, ConfigID: role, Source: "duty", Attribution: groupScope}, 200)["target"].(string)
			}
			firstRevoke(m, manager.account, runGrant)
			if forecast {
				forecastAllowed(reverseClerk, false)
				httpPay(reverseClerk, candidateQuery(), "", nil, nil, 403)
			}
			canConfirm(true, true)
			cancelKey := id()
			_, err = store.SettlementAction(db.ctx, balanceUser, x.id, "cancel", cancelKey, cmd)
			must(t, err)
			checkReceipt(reverseClerk, cancelKey, "cancel", "candidate", candidate.ID, candidate.ID)
			if forecast {
				httpPay(forecaster, candidateQuery(), "", nil, nil, 409)
			}
			prepareKey = id()
			candidate, e = prepare()
			must(t, e)
		}
		seal := func() (p.Settlement, error) {
			return store.SettlementAction(db.ctx, credentials(sealer), x.id, "confirm", key, p.SettlementCommand{Period: period, Candidate: candidate.ID})
		}
		blocked("confirm", func() error { _, e := seal(); return e })
		if n == 0 && invalidation == jointStandard {
			x.failInserts326(func() error {
				denied, err := seal()
				if !reflect.DeepEqual(denied, p.Settlement{}) {
					t.Fatal("失败仍交付结果")
				}
				return err
			}, pgx.Identifier{"payroll", "sealed_result"}, pgx.Identifier{"payroll", "seal_original"}, pgx.Identifier{"payroll", "regular_seal"}, pgx.Identifier{"payroll", "regular_allocation"}, pgx.Identifier{"payroll", "payable"},
				pgx.Identifier{"tax", "commitment"}, pgx.Identifier{"tax", "promise"}, pgx.Identifier{"tax", "promise_payee"}, pgx.Identifier{"contribution", "regular_adoption"}, pgx.Identifier{"contribution", "collection"}, pgx.Identifier{"contribution", "adoption_line"},
				pgx.Identifier{"contribution", "deduction"}, pgx.Identifier{"payroll", "balance_batch"}, pgx.Identifier{"payroll", "balance_entry"}, pgx.Identifier{"payroll", "settlement_outbox"}, pgx.Identifier{"tax", "settlement_outbox"}, pgx.Identifier{"contribution", "settlement_outbox"}, pgx.Identifier{"payroll", "settlement_receipt"})
		}
		if n == 0 {
			db.exec("CREATE TRIGGER inject_failure BEFORE INSERT ON payroll.settlement_outbox FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()")
			if denied, err := seal(); err == nil || !reflect.DeepEqual(denied, p.Settlement{}) {
				t.Fatal("outbox failure committed")
			}
			db.exec("DROP TRIGGER inject_failure ON payroll.settlement_outbox")
			if db.scalar("SELECT count(*) FROM payroll.balance_batch") != 0 || db.scalar("SELECT count(*) FROM payroll.balance_entry") != 0 || x.financialCounts() != [4]int{} || db.scalar("SELECT count(*) FROM tax.promise") != 0 || db.scalar("SELECT count(*) FROM payroll.regular_allocation") != 0 {
				t.Fatal("incomplete rollback")
			}
		}
		var v p.Settlement

		if sample == jointStandard && n == 0 {
			rival, e2 := store.SettlementAction(db.ctx, cred, x.id, "prepare", id(), p.SettlementCommand{Period: period, Proposal: proposal.ID, Revision: proposal.Revision, Assessment: ref.ID, Member: ref.Member})
			must(t, e2)
			if !f.ValidID(rival.ID) || rival.ID == candidate.ID {
				t.Fatal("争封必须有两份独立候选")
			}
			other := id()
			if other == key {
				t.Fatal("same key")
			}
			var loser p.Settlement
			var secondErr error
			cred := credentials(sealer)
			x.contend327("payroll.settlement_receipt",
				func() { v, e = seal() },
				func() {
					loser, secondErr = store.SettlementAction(db.ctx, cred, x.id, "confirm", other, p.SettlementCommand{Period: period, Candidate: rival.ID})
				}, "payroll/settle/"+db.instance+"/"+person+"/"+period)
			must(t, e)
			var fault *f.Fault
			if !f.ValidID(v.ID) || !errors.As(secondErr, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(loser, p.Settlement{}) {
				t.Fatal("D327 invalid loser", secondErr)
			}
			if db.scalar("SELECT count(*) FROM payroll.sealed_result WHERE instance_id=$1 AND candidate_id=$2", db.instance, candidate.ID) != 1 ||
				db.scalar("SELECT count(*) FROM payroll.sealed_result WHERE instance_id=$1 AND candidate_id=$2", db.instance, rival.ID) != 0 ||
				db.scalar("SELECT count(*) FROM tax.promise WHERE instance_id=$1", db.instance) != 1 ||
				db.scalar("SELECT count(*) FROM contribution.deduction WHERE instance_id=$1", db.instance) != 1 ||
				db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id=$1 AND request_id=$2", db.instance, other) != 0 ||
				db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id=$1 AND request_id=$2", db.instance, key) != 1 {
				t.Fatal("D327 seal receipt mismatch")
			}
			t.Log("D327 seal", key, v.ID, candidate.ID, rival.ID, other, "409 M10_CONFLICT", "1 result")
		} else if sample == jointStandard && n == 1 {
			baseline := x.ledger("")
			denied, err := x.order326(manager, sealGrant, seal, true)
			var fault *f.Fault
			if !errors.As(err, &fault) || (fault.Status != 403 && fault.Status != 404) || !reflect.DeepEqual(denied, p.Settlement{}) || !reflect.DeepEqual(baseline, x.ledger("")) {
				t.Fatal("撤权先完成仍有工资写入", err)
			}
			sealGrant = restoreSeal()
			v, e = x.order326(manager, sealGrant, seal, false)
			must(t, e)
			if v.ID == "" {
				t.Fatal("工资先提交未保留原件")
			}
			saved := x.ledger("")
			r, err := store.RegularReceipt(db.ctx, balanceUser, key)
			if err == nil || !reflect.DeepEqual(r, p.RegularReceipt{}) || !reflect.DeepEqual(saved, x.ledger("")) {
				t.Fatal("收回办理权后仍能取得受限回执")
			}
			changed := p.SettlementCommand{Period: period, Candidate: id()}
			for _, input := range []p.SettlementCommand{{Period: period, Candidate: candidate.ID}, changed} {
				rejected, err := store.SettlementAction(db.ctx, balanceUser, x.id, "confirm", key, input)
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status != 403 || !reflect.DeepEqual(rejected, p.Settlement{}) || !reflect.DeepEqual(saved, x.ledger("")) {
					t.Fatal("失去一组封存权后重送暴露原号", err)
				}
			}
			sealGrant = restoreSeal()
			_, err = store.SettlementAction(db.ctx, balanceUser, x.id, "confirm", key, changed)
			if !errors.As(err, &fault) || fault.Code != "COMMAND_REUSE" || !reflect.DeepEqual(saved, x.ledger("")) {
				t.Fatal("获权后异载未报冲突", err)
			}
		} else if sample == jointSingle7400 && n == 0 && !lockProbe {
			peer := db.login("admin", db.password)
			other := credentials(peer)
			if peer.subject != sealer.subject || other.Token == credentials(sealer).Token {
				t.Fatal("需要同一经办的独立会话")
			}
			var duplicate p.Settlement
			var retryErr error
			x.contend327("payroll.settlement_receipt", func() { v, e = seal() }, func() {
				duplicate, retryErr = store.SettlementAction(db.ctx, other, x.id, "confirm", key, p.SettlementCommand{Period: period, Candidate: candidate.ID})
			}, "payroll/settle/"+db.instance+"/"+person+"/"+period)
			must(t, e)
			must(t, retryErr)
			if !f.ValidID(v.ID) || !reflect.DeepEqual(duplicate, v) || v.Candidate != candidate.ID ||
				db.scalar("SELECT count(*) FROM payroll.sealed_result WHERE instance_id=$1 AND candidate_id=$2", db.instance, candidate.ID) != 1 ||
				db.scalar("SELECT count(*) FROM tax.promise WHERE instance_id=$1 AND result_id=$2", db.instance, v.ID) != 1 ||
				db.scalar("SELECT count(*) FROM contribution.deduction WHERE instance_id=$1 AND result_id=$2", db.instance, v.ID) != 1 ||
				db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id=$1 AND request_id=$2", db.instance, key) != 1 {
				t.Fatal("同号同载并发未返回唯一原件", v.ID, duplicate.ID, v.Candidate)
			}
			t.Log("同经办两会话同号同载争封，回同一结果，结果、承诺、扣收、回执各一", key, v.ID)
		} else if forecast && (n == 3 || n == 4) {
			// Hold only the last lock. The first operation takes the person-period
			// lock and queues here. The second must wait for that first owner.
			held, err := db.admin.Begin(db.ctx)
			must(t, err)
			defer held.Rollback(db.ctx)
			must(t, dbtx.Lock(dbtx.With(db.ctx, held), "payroll/balance/"+db.instance+"/"+person+"/"+entity))
			read := make(chan error, 1)
			write := make(chan error, 1)
			var got p.PayrollBalance
			predict := func() {
				var err error
				got, err = store.PayrollBalance(db.ctx, credentials(forecaster), p.BalanceQuery{Person: person, Payer: entity, From: "2025-07", To: month, Candidate: candidate.ID})
				read <- err
			}
			confirm := func() { var err error; v, err = seal(); write <- err }
			first, second := predict, confirm
			if n == 4 {
				first, second = confirm, predict
			}
			go first()
			blocker := held.Conn().PgConn().PID()
			waitForBlockedTransaction(t, db, blocker)
			var owner uint32
			must(t, db.admin.QueryRow(db.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", blocker).Scan(&owner))
			go second()
			waitForBlockedTransaction(t, db, owner)
			must(t, held.Rollback(db.ctx))
			readErr := <-read
			must(t, <-write)
			if n == 3 {
				must(t, readErr)
				if got.Sequence != 4 || got.Forecast == nil {
					t.Fatal("prediction did not precede posting")
				}
			} else {
				var fault *f.Fault
				if !errors.As(readErr, &fault) || fault.Status != 409 || !reflect.DeepEqual(got, p.PayrollBalance{}) {
					t.Fatal("sealed candidate still predicted", readErr)
				}
			}
			t.Log("serialized forecast", n, candidate.ID, v.ID, got.Sequence)
		} else {
			v, e = seal()
			must(t, e)
		}
		replay, e := seal()
		must(t, e)
		checkReceipt(sealer, key, "confirm", "result", v.ID, v.ID)
		if n == 1 && !single {
			firstRevoke(m, manager.account, sealGrant)
			before := counts()
			if denied, err := seal(); err == nil || counts() != before || !reflect.DeepEqual(denied, p.Settlement{}) {
				t.Fatal("replayed after revoke")
			}
		}
		t.Log("sealed", v.ID, "request", key, v.GrossDelta, v.NetDelta)
		if (invalidation == jointRegistration327 || invalidation == jointBank327) && n == 3 {
			if v.Regular == nil || v.BonusOnly || v.ID != replay.ID || v.GrossDelta != 200000 || v.NetDelta != 182800 || db.scalar(`SELECT (SELECT count(*) FROM payroll.bonus_consumption)+(SELECT count(*) FROM payroll.bonus_adoption)+(SELECT count(*) FROM payroll.bonus_statement)+(SELECT count(*) FROM tax.bonus_source)+(SELECT count(*) FROM contribution.bonus_source)`) != 0 {
				t.Fatal("更号后常规追加混入单发或净额不符")
			}
			t.Log("更号续办追加仅封存一次，奖金消费和专用受理零增")
			if invalidation == jointRegistration327 {
				return
			}
			before := bankLedger()
			balances := counts()
			x.bankAccount327("correct")
			after := bankLedger()
			if !reflect.DeepEqual(before, after) || counts() != balances || db.scalar("SELECT count(*) FROM tax.ledger WHERE person_id=$1", person) != 1 {
				t.Fatal("更换收款账户影响原税账", before.Status, after.Status, before.ID, after.ID)
			}
			t.Log("更换个人主要收款账户，原税账、累计、期初、两笔确认保持不变", after.Status)
			return
		}
		if sample == jointTransfer {
			if i < 2 {
				transfer.firstTax, transfer.firstCharges = ref.ID, contributionRevision
			}
			recheckProofs326(t, with, v.ID, transfer.firstTax, transfer.firstCharges)
		}
		if forecast {
			httpPay(forecaster, candidateQuery(), "", nil, nil, 409)
			httpPay(forecaster, proposalQuery, "", nil, nil, 409)
		}
		for _, trialID := range payload.Trials {
			original, err := store.ReadTrial(db.ctx, cred, trialID, p.TrialWithActions)
			must(t, err)
			if original.CanCancel {
				t.Fatal("adopted trial can cancel")
			}
			cancelled, err := store.ReadTrial(db.ctx, cred, trialID, p.CancelTrial)
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Status != 409 || !reflect.DeepEqual(cancelled, p.Trial{}) {
				t.Fatal("adopted trial cancelled", err)
			}
		}
		if replay.ID != v.ID || v.NetDelta != tc.net || v.GrossDelta != tc.gross || db.scalar("SELECT count(*) FROM payroll.regular_allocation") != 4*(n+1) || db.scalar("SELECT count(*) FROM tax.promise") != n+1 || db.scalar("SELECT count(*) FROM tax.ledger_entry") != i {
			t.Fatal("incorrect atomic result")
		}
		if unpaidPension {
			if db.scalar(`SELECT count(*) FROM tax.applied_proof a
 JOIN contribution.proof b ON (b.instance_id,b.revision,b.origin,b.event_id,b.line_id,b.source_version,b.business_day) =
 (a.instance_id,a.proof_revision,a.origin,a.event_id,a.line_id,a.source_version,a.business_day)
 JOIN payroll.regular_allocation x ON (x.instance_id,x.obligation_id,x.obligation_revision)=(a.instance_id,a.obligation_id,a.obligation_revision)
 JOIN contribution.collection l ON (l.instance_id,l.id,l.movement_id)=(x.instance_id,x.allocation_id,x.result_id)
 WHERE a.revision=$1 AND x.result_id=$2 AND a.kind='pension' AND a.status='unpaid' AND a.paid=0 AND a.paid_on IS NULL
 AND b.revision=$3 AND b.status='unpaid' AND b.amount_cents=0 AND a.ceiling=80000 AND x.cents=80000 AND NOT x.carried AND l.cents=80000 AND l.source_kind='payroll'`, ref.ID, v.ID, unpaidRevision) != 1 ||
				db.scalar("SELECT count(*) FROM contribution.proof") != 8 ||
				db.scalar("SELECT sum(paid) FROM tax.applied_proof WHERE revision=$1", ref.ID) != 75000 ||
				db.scalar("SELECT taxable FROM tax.regular_assessment WHERE revision=$1", ref.ID) != 2295000 {
				t.Fatal("payroll collection mistaken for institutional payment")
			}
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				adoption, err := social.WithGuard(g).Adoption(ctx, v.ID)
				if err != nil {
					return err
				}
				if adoption.Assignment != x.id || adoption.DeltaCents != 155000 || len(adoption.Lines) != 4 {
					return errors.New("wrong debit owner or collection")
				}
				for _, l := range adoption.Lines {
					if l.Cents == 80000 {
						t.Log("unpaid pension", l.Obligation, l.Revision, l.ID, adoption.Assignment, v.ID)
					}
				}
				return nil
			}))
		}
		if i > 0 {
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				adoption, err := social.WithGuard(g).Adoption(ctx, v.ID)
				if err != nil {
					return err
				}
				ids := adoption.PriorIDs()
				slices.Sort(ids)
				t.Log("allocations", tc.name, v.ID, ids, adoption.MonthCents, adoption.DeltaCents)
				if len(ids) != 4 || len(adoption.Lines) != 4 || adoption.MonthCents != monthlySpecial || adoption.DeltaCents != tc.personal {
					return fmt.Errorf("wrong contribution amounts")
				}
				if i == 1 {
					augustIDs = ids
				}
				if !slices.Equal(augustIDs, ids) {
					return fmt.Errorf("changed allocation references")
				}
				for _, a := range adoption.Lines {
					if a.Carried != (i == 2) {
						return fmt.Errorf("wrong carry flag")
					}
				}
				return nil
			}))
			if i == 2 && db.scalar("SELECT count(*) FROM contribution.collection WHERE movement_id=$1 AND cents>0", v.ID) != 0 {
				t.Fatal("duplicate collection")
			}
		}
		reverseKey := id()
		reverse := func(k string) (p.Settlement, error) {
			return store.ReverseResult(db.ctx, credentials(reverseClerk), v.ID, k, p.ReverseCommand{Assignment: x.id, Period: period})
		}
		if (invalidation == jointWithdrawal327 && n == 3) || ((invalidation == jointTaxCorrection327 || invalidation == jointIdentityCorrection327) && n == 0) {
			if i != 2 {
				x.b.call("POST", "/api/v1/cost/results/"+v.ID, planBody{"action": "open", "postingMonth": month}, id(), 200)
			}
			var promise string
			must(t, db.admin.QueryRow(db.ctx, "SELECT commitment_id::text FROM payroll.regular_seal WHERE result_id=$1", v.ID).Scan(&promise))
			verify := func(changed bool) {
				t.Helper()
				must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					c, e := op.OriginalCommitment(ctx, promise)
					if e != nil {
						return e
					}
					if c.Result != v.ID || c.Member != ref.Member || c.Revision != ref.ID || c.Status != "pending" || c.ReleaseResult != "" {
						return fmt.Errorf("失效试验原承诺已换或释放 %v", c)
					}
					e = op.CheckAdoption(ctx, v.ID)
					if changed && tax.IsAdoptionChanged(e) {
						return nil
					}
					if changed || e != nil {
						return fmt.Errorf("承诺原采用变化应为 %v，实际 %v", changed, e)
					}
					return nil
				}))
			}
			verify(false)
			switch invalidation {
			case jointWithdrawal327:
				grantCalculationRole(manager, x.b.subject, a.PayrollInputWithdraw, nil, nil, x.group)
				row := x.b.call("POST", payrollAPI+"/inputs/"+adds[0]+"/withdrawals", planBody{"expectedRevision": addRevision327}, id(), 200)
				if row["previousRevision"] != addRevision327 || row["revision"] == addRevision327 {
					t.Fatal("撤回未接原版", row)
				}
				t.Log("已封追加撤回", adds[0], addRevision327, row["revision"])
			case jointTaxCorrection327, jointIdentityCorrection327:
				src := taxPolicy327
				if invalidation == jointIdentityCorrection327 {
					grant("tax_withholding", scope, "tax.correct", "", "taxBasis")
					src = taxIdentity327
					v := *src.Identity
					v.Evidence = "合成身份更正"
					src.Identity = &v
				} else {
					v := *src.Policy
					v.Reference = "合成税率更正"
					v.MonthlyExpense += 100
					src.Policy = &v
					src.PurposeVersion = withholdingPurpose
				}
				must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					row, e := op.Change(ctx, src.Kind, id(), tax.SourceCommand{Action: "correct", ID: src.ID, Expected: src.Revision, SourceValue: src.SourceValue})
					if e != nil {
						return e
					}
					if row.ID != src.ID || row.Previous != src.Revision || row.Revision == src.Revision {
						return fmt.Errorf("更正没有接续 %v", src.Kind)
					}
					t.Log("更正已用税务依据", src.Kind, src.Revision, row.Revision)
					return nil
				}))
			}
			verify(true)
			x.changedExecution327(v.ID, month)
			verify(true)
			same, e := seal()
			if e != nil || same.ID != v.ID {
				t.Fatal("变更后原号失效", e)
			}
			return
		}
		if dualExecution {
			if db.scalar("SELECT count(*) FROM payroll.income_proposal WHERE id=$1 AND authority_id=$2", proposal.ID, entity) != 1 || v.Tax.Authority != "" || v.Tax.Amount != 40350 || v.Contribution.Amount != 155000 || v.NetDelta != 1804650 {
				t.Fatal("payer changed tax authority or amount", v.Tax, v.Contribution, v.NetDelta)
			}
			original, e := store.SettlementView(db.ctx, cred, x.id, period, false)
			must(t, e)
			if original.NeedsReview || len(original.Results) == 0 || original.Results[0].ID != v.ID {
				t.Fatal("unchanged payers", original)
			}
			if sample == jointDualAdoption {
				x.b.call("POST", "/api/v1/cost/results/"+v.ID, planBody{"action": "open", "postingMonth": month}, id(), 200)
				x.checkBlockedExecution327("有效", v.ID, v.Candidate, month, "")
			}
			before := counts()
			path := "/api/v1/legal-entities/" + secondPayer + "/purposes"
			version := x.b.call("GET", path, nil, "", 200)["version"]
			binding := id()
			x.b.call("POST", path, planBody{"expectedVersion": version, "row": planBody{"id": binding, "role": "payroll", "kind": "bu", "basis": "第二付款方仅本单位", "target": x.sample.bu, "from": "2024-01-01"}}, id(), 200)
			changed := x.b.call("GET", path, nil, "", 200)["version"]
			if version == changed {
				t.Fatal("no change in second payer")
			}
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				if e := store.CheckIncomeAdoption(ctx, g, v.ID); !paydb.IsIncomeSourceChanged(e) {
					return fmt.Errorf("P2 change not detected: %v", e)
				}
				return nil
			}))
			desk, e := store.SettlementView(db.ctx, cred, x.id, period, false)
			must(t, e)
			if !desk.NeedsReview || desk.CanPublish || len(desk.Results) == 0 || desk.Results[0].ID != v.ID || desk.Results[0].CanPublish {
				t.Fatal("P2 review", desk)
			}
			if sample == jointDualAdoption {
				x.checkBlockedExecution327("待核", v.ID, v.Candidate, month, "")
			}
			x.b.call("POST", payrollAPI+"/results/"+v.ID+"/publish", planBody{}, id(), 409)
			x.b.call("POST", "/api/v1/payment/results/"+v.ID, planBody{"action": "prepare"}, id(), 409)
			x.b.call("POST", "/api/v1/cost/results/"+v.ID, planBody{"action": "prepare", "postingMonth": month}, id(), 409)
			same, e := seal()
			if e != nil || same.ID != v.ID || counts() != before {
				t.Fatal("payer change modified original", same.ID, e)
			}
			late := errors.New("payment check failed after payer change")
			must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				reader := &evidenceProbe{EvidenceReader: op.Payments, failure: late}
				op.Payments = reader
				err := op.Reverse(ctx, v.ID, id())
				if reader.calls != 1 || !errors.Is(err, late) {
					return fmt.Errorf("payer change hid payment failure %d %w", reader.calls, err)
				}
				return nil
			}))
			if counts() != before {
				t.Fatal("late payment failure wrote a result")
			}
			t.Log("P2 only binding", binding, "versions", version, changed, "post order", payload.Trials, "authority", entity, "payer", secondPayer, "result", v.ID)
			offset, e := reverse(reverseKey)
			must(t, e)
			repeat, e := reverse(reverseKey)
			must(t, e)
			if offset.Regular == nil || offset.Regular.Reverses != v.ID || offset.ID != repeat.ID || offset.NetDelta != -tc.net {
				t.Fatal("lost reversal after P2 change", offset)
			}
			if offset.NetCents != 0 || offset.GrossCents != 0 {
				t.Fatal("nonzero amount after reversal")
			}
			for _, pair := range []struct {
				payer string
				net   int
			}{{entity, 1004650}, {secondPayer, 800000}} {
				var batches, matched, net, delta int
				must(t, db.runtime.Pool.QueryRow(db.ctx, `WITH items AS (
 SELECT b.id,b.previous,b.source_id,b.kind,sum(e.cents) amount
 FROM payroll.balance_batch b JOIN payroll.balance_entry e ON e.instance_id=b.instance_id AND e.batch_id=b.id
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.month=$4 AND e.definition_revision=$5
 GROUP BY b.id,b.previous,b.source_id,b.kind)
 SELECT (SELECT count(*) FROM items),count(*),coalesce(sum(original.amount),0),coalesce(sum(r.amount),0)
 FROM items original JOIN items r ON r.previous=original.id
 WHERE original.kind='seal' AND original.source_id=$6 AND r.kind='reverse' AND r.source_id=$7`,
					db.instance, person, pair.payer, month+"-01", defs["net"].Revision, v.ID, offset.ID).Scan(&batches, &matched, &net, &delta))
				if batches != 2 || matched != 1 || net != pair.net || delta != -net {
					t.Fatal("payer reversal", pair.payer, batches, matched, net, delta)
				}
				t.Log("payer net after replay", pair.payer, v.ID, offset.ID, net, delta, net+delta)
			}
			t.Log("reverse after payer change", reverseKey, offset.ID)
			x.reassignExit327(primaryMembership, month, period)
			checkExitHistory327(t, db.ctx, store, balanceUser, x.id, period, offset.ID, true)
			return
		}
		if sample == jointStandard {
			movements = append(movements, v.ID)
			checkHistory(month, contributionRevision, x.id, false)
		}
		if n == 0 || n == 3 {
			db.exec("CREATE TRIGGER inject_failure BEFORE INSERT ON payroll.settlement_outbox FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()")
			if _, err := reverse(reverseKey); err == nil {
				t.Fatal("injected reversal committed")
			}
			db.exec("DROP TRIGGER inject_failure ON payroll.settlement_outbox")
			offset, err := reverse(reverseKey)
			must(t, err)
			again, err := reverse(reverseKey)
			must(t, err)
			if offset.Regular == nil || offset.Regular.Reverses != v.ID || offset.ID != again.ID || offset.Previous != v.ID || offset.GrossDelta != -tc.gross || offset.NetDelta != -tc.net || offset.Regular.Current.Tax != -tc.tax || offset.Regular.Current.Personal != -tc.personal {
				t.Fatal("wrong reversal", offset.Regular)
			}
			if sample == jointStandard {
				movements = append(movements, offset.ID)
				checkHistory(month, contributionRevision, x.id, false)
			}
			if _, err = reverse(id()); err == nil {
				t.Fatal("duplicate reversal")
			}
			x.b.call("POST", "/api/v1/payment/results/"+v.ID, planBody{"action": "prepare"}, id(), 409)
			x.b.call("POST", "/api/v1/payment/results/"+offset.ID, planBody{"action": "prepare"}, id(), 409)
			checkReceipt(reverseClerk, reverseKey, "reverse", "result", offset.ID, offset.ID)
			view, err := store.SettlementView(db.ctx, cred, x.id, period, false)
			must(t, err)
			for _, rows := range [][]p.Settlement{view.Candidates, view.Results} {
				if !slices.ContainsFunc(rows, func(row p.Settlement) bool {
					return row.Candidate == offset.Candidate && row.Regular != nil && row.Regular.Reverses == v.ID && row.Tax.Revision == "" && !row.Tax.CanReadOriginal && row.Contribution.Revision == "" && !row.Contribution.CanReadOriginal
				}) {
					t.Fatal("reversal projected as legacy")
				}
			}
			if n == 0 && sample == jointStandard {
				baseline := readCounts()
				beforeReverse := reversalFacts327(db)
				manager.revoke(reverseGrant)
				still, e := store.SettlementView(db.ctx, credentials(reverseClerk), x.id, period, false)
				must(t, e)
				for _, result := range []string{v.ID, offset.ID} {
					if !slices.ContainsFunc(still.Results, func(row p.Settlement) bool { return row.ID == result }) {
						t.Fatal("仅撤反向权后工资原件不可读", result)
					}
				}
				before := sessionTimes326(reverseClerk)
				checkHidden("command-receipts/"+reverseKey, "command-receipts/"+id())
				retry := func(assignment string, want int) {
					t.Helper()
					got, err := store.ReverseResult(db.ctx, credentials(reverseClerk), v.ID, reverseKey, p.ReverseCommand{Assignment: assignment, Period: period})
					var fault *f.Fault
					if !errors.As(err, &fault) || fault.Status != want || !reflect.DeepEqual(got, p.Settlement{}) || readCounts() != baseline || reversalFacts327(db) != beforeReverse || sessionTimes326(reverseClerk) != before {
						t.Fatalf("反向原号拒绝或活动不符，预期 %d，实际 %v，返回原件 %t", want, err, got.ID != "")
					}
				}
				retry(x.id, 403)
				retry(side.id, 403)
				manager.issue326(reverseRole, x.group)
				checkReceipt(reverseClerk, reverseKey, "reverse", "result", offset.ID, offset.ID)
				before = sessionTimes326(reverseClerk)
				retry(side.id, 409)
				restored, e := reverse(reverseKey)
				must(t, e)
				if !reflect.DeepEqual(restored, offset) || readCounts() != baseline || reversalFacts327(db) != beforeReverse {
					t.Fatal("复权后反向原件不一致或重复记账")
				}
				t.Log("七月仅撤反向权，保留两件读，查号隐藏，同异载拒绝不续期。复权查回、改载冲突及同载复送原件", v.ID, offset.ID)
				for _, m := range []string{"2025-07", "2025-08"} {
					key := id()
					entry, err := store.OpenBalance(db.ctx, balanceUser, key, p.OpeningBalanceCommand{Person: person, Payer: entity, Month: m, Action: "opening", Source: id(), Lines: []p.OpeningBalanceLine{{Revision: defs["gross"].Revision, Member: "GROSS", SourceLine: "POST-REVERSE", Amount: 800000}}})
					var fault *f.Fault
					if !errors.As(err, &fault) || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(entry, p.OpeningBalance{}) || readCounts() != baseline {
						t.Fatal("reversal erased boundary", m, err)
					}
					t.Log("opening rejected after full reversal", m, key, v.ID)
				}
			}
			t.Log("reverse", offset.ID, reverseKey, offset.GrossCents, offset.NetCents)
			prior = offset.ID
			continue
		}
		var promise string
		must(t, db.admin.QueryRow(db.ctx, "SELECT commitment_id::text FROM payroll.regular_seal WHERE result_id=$1", v.ID).Scan(&promise))
		var confirmation tax.Commitment
		recognizeKey := id()
		recognize := func() error {
			return with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				var err error
				confirmation, err = op.Recognize(ctx, promise, recognizeKey, tax.RecognitionRequest{Member: ref.Member, Expected: ref.ID})
				return err
			})
		}
		rejectIncome := func(stage string) {
			t.Helper()
			snapshot := paymentFacts(db)
			before := counts()
			used := db.scalar("SELECT count(*) FROM tax.payment_use")
			err := recognize()
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "M11_PENDING" || !reflect.DeepEqual(confirmation, tax.Commitment{}) || before != counts() || used != db.scalar("SELECT count(*) FROM tax.payment_use") {
				t.Fatal(stage, "不应确认所得", err)
			}
			assertPaymentUnchanged(t, db, snapshot)
			t.Log(stage, "原号待核且无新增", recognizeKey)
		}
		if raising {
			rejectIncome("未备付")
		} else if err := recognize(); err == nil {
			t.Fatal("recognized before actual payment")
		}
		if sample == jointStandard && n == 1 {
			checkUnregisteredIncome(t, with, promise)
		}
		path := "/api/v1/payment/results/" + v.ID
		payKey, costKey := id(), id()
		probeExecution := executionTrace != nil && i == 1
		if executionTrace != nil && i == 0 {
			julyPromise327 = promise
		}
		if probeExecution {
			if julyPromise327 == "" {
				t.Fatal("缺七月承诺")
			}
			x.b.call("POST", "/api/v1/cost/results/"+v.ID, planBody{"action": "open", "postingMonth": month}, id(), 200)
			x.checkBlockedExecution327("八月", v.ID, v.Candidate, month, julyPromise327)
			executionTrace.active.Store(true)
		}
		if raising {
			snapshot := paymentFacts(db)
			before := counts()
			clerk.call("POST", path, planBody{"action": "prepare"}, payKey, 403)
			if counts() != before {
				t.Fatal("所得经办越权备付留下业务记录")
			}
			assertPaymentUnchanged(t, db, snapshot)
			t.Log(month, "所得经办越权备付拒绝且无新增")
		}
		attempt := paymentClerk.call("POST", path, planBody{"action": "prepare"}, payKey, 200)
		if raising {
			snapshot := paymentFacts(db)
			if replay := paymentClerk.call("POST", path, planBody{"action": "prepare"}, payKey, 200); replay["id"] != attempt["id"] {
				t.Fatal("备付同号未返回原件")
			}
			assertPaymentUnchanged(t, db, snapshot)
		}
		if probeExecution {
			executionTrace.check(x, len(posts), v.ID, promise)
		}
		if _, err := reverse(reverseKey); err == nil {
			t.Fatal("overrode occupied payment")
		}
		bank := &paybank.Store{Instance: db.instance}
		actual := paybank.LocalCredit{Person: person, Period: period, Result: v.ID, Request: attempt["id"].(string), Event: "CREDIT-" + tc.name, Revision: "1", PaidOn: tc.paid}
		expected := map[string]int64{x.id: 1067741}
		if raising {
			expected[x.id] = tc.net
		}
		if side != nil {
			expected = map[string]int64{x.id: 1004650, side.id: 800000}
			if nextEmployer {
				// New employer pays 12,000 on the main assignment less 3,410 and 347.70.
				expected[x.id] = 824230
			}
		}
		if unpaidPension {
			expected[x.id] = 1002250
		}
		if i == 2 {
			expected = map[string]int64{x.id: tc.net}
		}
		for _, raw := range attempt["lines"].([]any) {
			row := raw.(planBody)
			post := row["assignmentId"].(string)
			cents := expected[post]
			if cents == 0 || row["cents"] != float64(cents) || row["payerId"] != entity {
				t.Fatalf("付款行与独立预期不符，主岗=%t，期望分=%d，实际分=%v，付款主体相符=%t", post == x.id, cents, row["cents"], row["payerId"] == entity)
			}
			delete(expected, post)
			actual.Lines = append(actual.Lines, pay.CreditLine{Line: row["id"].(string), Assignment: post, Payer: entity, Reference: tc.name + "-" + post, Cents: cents})
		}
		if len(expected) > 0 {
			t.Fatal("missing payee")
		}
		delayed := sample == jointStandard && n == 1
		income := taxdb.IndependentIncome{Person: person, Authority: entity, Result: v.ID, Event: "IIT-" + tc.name, Line: "1", Revision: "1", PaymentEvent: "CREDIT-" + tc.name, PaidOn: tc.paid, Gross: tc.gross, Personal: tc.personal, Tax: tc.tax, Net: tc.net}
		// Keep the original early-arrival case. The late proof path
		// requires a complete real transfer before accepting the proof.
		var channel *bankOffice327
		if reprice || delayed || (sample == jointStandard && i == 2) {
			channel = localOffices327(t, db.instance, promise, ref.ID, actual, income)
			actual = *channel.receipt.Credit
			channel.before(db)
		} else {
			must(t, pgx.BeginFunc(db.ctx, db.admin, func(tx pgx.Tx) error {
				ctx := dbtx.With(db.ctx, tx)
				ledgerStore := taxdb.RegularStore{Store: &taxdb.Store{Instance: db.instance}}
				if e := ledgerStore.ImportIndependentIncome(ctx, income); e != nil {
					return e
				}
				return bank.ImportLocalCredit(ctx, actual)
			}))
		}
		if sample == jointStandard && i == 1 {
			checkEarlyRecord(t, with, promise, v.ID)
		}
		for _, line := range actual.Lines {
			if raising {
				rejectIncome("银行有原件尚未逐行登记到账")
			} else if err := recognize(); err == nil {
				t.Fatal("recognized before all lines cleared")
			}
			key := id()
			cmd := planBody{"action": "credit", "requestId": actual.Request, "lineId": line.Line, "reference": line.Reference, "amount": fmt.Sprintf("%d.%02d", line.Cents/100, line.Cents%100)}
			credited := paymentClerk.call("POST", path, cmd, key, 200)
			if raising {
				snapshot := paymentFacts(db)
				retry := paymentClerk.call("POST", path, cmd, key, 200)
				receipt := paymentClerk.call("GET", path+"/command-receipts/"+key, nil, "", 200)
				if !reflect.DeepEqual(credited, retry) || receipt["commandId"] != key || receipt["resultId"] != v.ID || receipt["lineId"] != line.Line || receipt["requestId"] != actual.Request {
					t.Fatal("逐行到账同号与原件不符")
				}
				assertPaymentUnchanged(t, db, snapshot)
			}
		}
		if delayed {
			checkMismatchedTransfer(t, with, promise, v.ID)
			checkUnregisteredIncome(t, with, promise)
			if err := recognize(); err == nil {
				t.Fatal("paid in full without independent registration")
			}
		}
		if raising {
			if db.scalar("SELECT count(*) FROM tax.income_evidence WHERE result_id=$1", v.ID) != 0 {
				t.Fatal("独立所得早到")
			}
			rejectIncome("全额到账尚未收到独立所得")
		}
		if channel != nil {
			channel.after(db)
		}
		if i == 0 {
			for _, lockKey := range []string{"payroll/config/" + db.instance, "base-pay/term/" + db.instance + "/" + posts[len(posts)-1]} {
				held, err := db.admin.Begin(db.ctx)
				must(t, err)
				must(t, dbtx.Lock(dbtx.With(db.ctx, held), lockKey))
				err = recognize()
				must(t, held.Rollback(db.ctx))
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status != 409 || db.scalar("SELECT count(*) FROM tax.ledger_entry") != 0 {
					t.Fatal("raced source update", err)
				}
			}
		}
		commitmentPath := "tax/commitments/" + promise
		reqIncome := tax.RecognitionRequest{Member: ref.Member, Expected: ref.ID}
		if raising {
			snapshot := paymentFacts(db)
			before := counts()
			used := db.scalar("SELECT count(*) FROM tax.payment_use")
			httpRegular(paymentClerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, nil, 403)
			if counts() != before || used != db.scalar("SELECT count(*) FROM tax.payment_use") {
				t.Fatal("付款经办越权确认所得留下业务记录")
			}
			assertPaymentUnchanged(t, db, snapshot)
			t.Log(month, "付款经办越权确认所得拒绝且无新增")
		}
		var payGrant, observerTax string
		checkIncome := func(b *browser, path, state string, can, linked bool) {
			t.Helper()
			var view tax.CommitmentView
			httpRegular(b, path, "", nil, &view, 200)
			pv := view.Preview
			if view.ID != promise || view.Revision != ref.ID || view.Member != ref.Member || view.Result != v.ID || pv.Status != state || pv.IncomeDate != tc.paid || pv.Gross != tc.gross || pv.Personal != tc.personal || pv.Net != tc.net || pv.Tax != tc.tax || len(pv.Lines) != len(actual.Lines) || view.Capabilities["recognize"].Allowed != can {
				t.Fatal("wrong promise preview", path, view)
			}
			if linked && (pv.Event != actual.Event || pv.Request != actual.Request) || !linked && (pv.Event != "" || pv.Request != "") {
				t.Fatal("payment link not scoped", path)
			}
			seen := map[string]bool{}
			paymentLines := map[string]bool{}
			for _, l := range pv.Lines {
				if linked {
					if paymentLines[l.PaymentLine] {
						t.Fatal("reused payment line", l.PaymentLine)
					}
					paymentLines[l.PaymentLine] = true
				}
				if l.Status != "matched" || !f.ValidID(l.ID) || seen[l.ID] || !linked && l.PaymentLine != "" || linked && !slices.ContainsFunc(actual.Lines, func(a pay.CreditLine) bool { return a.Line == l.PaymentLine && a.Cents == l.Amount }) {
					t.Fatal("payment line not scoped", l)
				}
				seen[l.ID] = true
			}
		}
		if sample == jointStandard && n == 1 {
			observerTax = firstIssue(m, manager.account, firstRole(a.Definition{TargetKind: "tax_withholding", TargetID: scope, StatutoryAt: a.OptionalText(day), StatutoryPersonID: a.OptionalText(person)}, "tax.read", "taxBasis", ""), nil)
			payGrant = firstIssue(m, manager.account, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, "payment.reconcile", "amount", ""), nil)
			before := counts()
			var pending, opening tax.LedgerView
			ledgerPath := "tax/ledgers/" + ledger.Ledger
			httpRegular(clerk, "tax/ledgers/not-a-uuid", "", nil, nil, 400)
			missing := httpRegular(clerk, "tax/ledgers/"+id(), "", nil, nil, 404)
			if !bytes.Equal(missing, httpRegular(clerk, ledgerPath+"?throughSequence=2", "", nil, nil, 404)) {
				t.Fatal("unknown and future ledger differ")
			}
			httpRegular(clerk, ledgerPath, "", nil, &pending, 200)
			httpRegular(clerk, ledgerPath+"?throughSequence=1", "", nil, &opening, 200)
			if pending.Status != "pending" || opening.Status != "confirmed" || opening.LastDate != "" || opening.Entries == nil || pending.Entries == nil || len(pending.Entries)+len(opening.Entries) != 0 || pending.Withheld != 26100 || opening.OpeningTotals != pending.LedgerAmounts {
				t.Fatal("pending income posted", pending, opening)
			}
			x.checkBrokenPayRights(store, httpRegular, reverseClerk, commitmentPath, period, promise)
			checkIncome(reverseClerk, commitmentPath, "ready", false, true)
			sealGrant = restoreSeal()
			checkReceipt(reverseClerk, key, "confirm", "result", v.ID, v.ID)
			record := "assignments/" + x.id + "/income-proposals/" + proposal.ID + "?revision=" + proposal.Revision
			httpPay(reverseClerk, record, "", nil, nil, 200)
			httpPay(reverseClerk, scopeQuery, "", nil, nil, 200)
			manager.revoke(employmentRead)
			checkIncome(reverseClerk, commitmentPath, "ready", false, false)
			checkHidden("command-receipts/"+key, "command-receipts/"+id())
			checkHidden(record, strings.Replace(record, proposal.ID, id(), 1))
			checkHidden(scopeQuery, strings.Replace(scopeQuery, person, id(), 1))
			employmentRead = manager.grant(manager.role("employment", "enterprise", enterprise), x.id, "duty", nil)
			httpPay(reverseClerk, record, "", nil, nil, 200)
			httpPay(reverseClerk, scopeQuery, "", nil, nil, 200)
			checkReceipt(reverseClerk, key, "confirm", "result", v.ID, v.ID)
			firstRevoke(m, manager.account, sealGrant)
			checkIncome(reverseClerk, commitmentPath, "ready", false, true)
			checkIncome(clerk, commitmentPath, "ready", true, false)
			httpRegular(reverseClerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, nil, 403)
			if counts() != before {
				t.Fatal("preview or denied recognition posted")
			}
			x.failInserts326(recognize, pgx.Identifier{"tax", "ledger_entry"}, pgx.Identifier{"tax", "payment_use"}, pgx.Identifier{"tax", "command_receipt"})
			otherKey := id()
			var another tax.Commitment
			var firstErr, secondErr error
			x.contend327("tax.command_receipt", func() { firstErr = recognize() }, func() {
				secondErr = with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
					var err error
					another, err = op.Recognize(ctx, promise, otherKey, reqIncome)
					return err
				})
			}, "tax/source/"+db.instance+"/"+entity)
			must(t, firstErr)
			must(t, secondErr)
			anchor := confirmation.Recognition
			if !f.ValidID(anchor) || another.Recognition != anchor ||
				db.scalar("SELECT count(*) FROM tax.ledger_entry WHERE instance_id=$1 AND commitment_id=$2 AND id=$3 AND payment_request=$4", db.instance, promise, anchor, actual.Request) != 1 ||
				db.scalar("SELECT count(*) FROM tax.payment_use WHERE instance_id=$1 AND recognition_id=$2", db.instance, anchor) != len(actual.Lines) ||
				db.scalar("SELECT count(*) FROM tax.command_receipt WHERE instance_id=$1 AND request_id IN ($2,$3) AND original_id=$4", db.instance, recognizeKey, otherKey, anchor) != 2 {
				t.Fatal("异号确认所得产生重复或漏用")
			}
			t.Log("两个请求同一承诺", promise, "同一确认", anchor, "两回执，实付行", len(actual.Lines))
			httpRegular(clerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, &confirmation, 200)
		} else {
			must(t, recognize())
		}
		anchor := confirmation.Recognition
		var posted map[string]string
		if raising {
			posted = paymentFacts(db)
		}
		must(t, recognize())
		if raising {
			assertPaymentUnchanged(t, db, posted)
			line := actual.Lines[0]
			if len(actual.Lines) != 1 || db.scalar(`SELECT count(*) FROM tax.ledger_entry e JOIN tax.payment_use u ON (u.instance_id,u.recognition_id)=(e.instance_id,e.id)
 WHERE e.instance_id=$1 AND e.id=$2 AND e.commitment_id=$3 AND e.event_id=$4 AND e.line_id=$5 AND e.payment_event=$6 AND e.payment_revision=$7 AND e.payment_request=$8
 AND u.line_id=$9 AND u.reference=$10 AND u.assignment_id=$11 AND u.payer_id=$12 AND u.cents=$13`, db.instance, anchor, promise, channel.proof.Income.Event, channel.proof.Income.Line, actual.Event, actual.Revision, actual.Request, line.Line, line.Reference, x.id, entity, tc.net) != 1 || db.scalar("SELECT count(*) FROM tax.payment_use WHERE recognition_id=$1", anchor) != 1 {
				t.Fatal("所得原件与唯一付款行采用不符")
			}
			for kind, cents := range map[string]int64{"pension": 80000, "medical": 20000, "unemployment": 5000, "housing": 50000} {
				if db.scalar(`SELECT count(*) FROM tax.applied_proof u JOIN contribution.proof p ON (p.instance_id,p.revision)=(u.instance_id,u.proof_revision)
 WHERE u.instance_id=$1 AND u.revision=$2 AND u.kind=$3 AND u.business_day=$4 AND u.paid_on=$4 AND u.paid=$5 AND p.amount_cents=$5 AND p.business_day=$4 AND p.status='paid'
 AND (p.origin,p.event_id,p.line_id,p.source_version)=(u.origin,u.event_id,u.line_id,u.source_version)`, db.instance, ref.ID, kind, month+"-23", cents) != 1 {
					t.Fatal("缴费采用不符", month, kind)
				}
			}
			t.Log("四项23日实缴、同号及唯一付款采用", anchor, line.Line)
		}
		if anchor == "" || anchor != confirmation.Recognition || confirmation.IncomeDate != tc.paid {
			t.Fatal("wrong income anchor")
		}
		must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {

			state, e := op.ReadLedger(ctx, ledger.Ledger, 0)
			if e != nil {
				return e
			}
			if state.Status != "confirmed" || state.Withheld != tc.withheld || state.Version != int64(i+2)-ledgerOffset {
				return fmt.Errorf("income ledger %+v", state)
			}
			return nil
		}))
		t.Log("promise", promise, "payment", actual.Request, "income", anchor, "ledger", ledger.Ledger)
		if sample == jointStandard && i == 1 {
			must(t, with(func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				for _, revision := range []string{ref.ID, ledger.Revision} {
					probe := &deniedTaxOriginal{Guard: g, revision: revision}
					if revision == ref.ID {
						if e := db.admin.QueryRow(db.ctx, "SELECT source_id::text FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2 AND assignment_id=$3 ORDER BY period LIMIT 1", db.instance, ref.ID, side.id).Scan(&probe.blockedSource); e != nil {
							return e
						}
						probe.observedSource = source
					}
					svc, e := store.RegularTax(ctx, probe)
					if e != nil {
						return e
					}
					reader := svc.(*taxdb.Operator)
					if revision == ref.ID {
						blocked := probe.blockedSource
						probe.blockedSource = id()
						if _, err := reader.ReadLedger(ctx, ledger.Ledger, 3); err != nil || !probe.observed {
							return fmt.Errorf("primary read %t %v", probe.observed, err)
						}
						probe.blockedSource = blocked
					}
					for _, seq := range []int64{2, 3, 0} {
						probe.denied = false
						view, e := reader.ReadLedger(ctx, ledger.Ledger, seq)
						if seq == 2 && revision == ref.ID {
							if e != nil || len(view.Entries) != 1 || view.Withheld != 66450 || view.Version != 2 {
								return fmt.Errorf("earlier prefix %v %v", view, e)
							}
							continue
						}
						var hidden *f.Fault
						if !errors.As(e, &hidden) || hidden.Status != 404 || !probe.denied || !reflect.DeepEqual(view, tax.LedgerView{}) {
							return fmt.Errorf("partial ledger %v %v", view, e)
						}
					}
				}
				return nil
			}))
		}
		if sample == jointStandard && n == 1 {
			before := counts()
			incomePath := "tax/recognitions/" + anchor
			checkPassiveOriginal327(clerk, "/api/v1/"+incomePath)
			checkPassiveOriginal327(clerk, "/api/v1/tax/registrations/"+registration.ID+"?revision="+registration.Revision)
			clerk.call("GET", "/api/v1/"+commitmentPath+"?passive=true", nil, "", 400)
			firstRevoke(m, manager.account, payGrant)
			checkIncome(reverseClerk, commitmentPath, "confirmed", false, false)
			checkIncome(reverseClerk, incomePath, "confirmed", false, false)
			ledgerPath := "tax/ledgers/" + ledger.Ledger
			history := func() {
				t.Helper()
				var view tax.LedgerView
				raw := httpRegular(reverseClerk, ledgerPath, "", nil, &view, 200)
				if view.Status != "confirmed" || len(view.Entries) != 1 || view.Entries[0].Recognition != anchor || view.Entries[0].Assessment != ref.ID || view.Entries[0].Commitment != promise || view.Entries[0].Current.Withheld != 40350 || view.Withheld != 66450 || bytes.Contains(raw, []byte(actual.Request)) || bytes.Contains(raw, []byte(actual.Event)) {
					t.Fatal("tax ledger or payment leak", view)
				}
			}
			history()
			chooser := "tax/choices?purpose=ledger&accountId=" + scope + "&personId=" + person + "&businessAt=" + tc.paid
			var options tax.Page[tax.Choice]
			httpRegular(clerk, chooser, "", nil, &options, 200)
			if len(options.Items) != 1 || options.Items[0].ID != ledger.Ledger || options.Items[0].Revision != ledger.Revision {
				t.Fatal("ledger choice", options)
			}
			func() {
				tx, err := db.admin.Begin(db.ctx)
				must(t, err)
				defer tx.Rollback(db.ctx)
				must(t, dbtx.Lock(dbtx.With(db.ctx, tx), "base-pay/term/"+db.instance+"/"+x.id))
				for _, path := range []string{ledgerPath, chooser, commitmentPath, incomePath} {
					var issue f.Fault
					raw := httpRegular(clerk, path, "", nil, &issue, 409)
					if issue.Code != "M10_INCOME_BUSY" {
						t.Fatal("wrong source conflict", path, string(raw))
					}
					for _, field := range []string{anchor, promise, ledger.Ledger, "withheldCents", "netCents", "grossCents", "capabilities", "invalid"} {
						if bytes.Contains(raw, []byte(field)) {
							t.Fatal("held term lock leaked tax data", path, string(raw))
						}
					}
				}
				view, e := store.SettlementView(db.ctx, cred, x.id, period, false)
				var busy *f.Fault
				if !errors.As(e, &busy) || busy.Code != "M10_INCOME_BUSY" || !reflect.DeepEqual(view, p.SettlementView{}) {
					t.Fatal("busy settlement must not show amounts or review status", e, view)
				}
				body := x.b.call("GET", payrollAPI+"/assignments/"+x.id+"/settlement?periodId="+period, nil, "", 409)
				if body["code"] != "M10_INCOME_BUSY" || body["needsReview"] != nil || body["results"] != nil || body["candidates"] != nil {
					t.Fatal("busy settlement response", body)
				}
			}()
			history()
			checkIncome(reverseClerk, commitmentPath, "confirmed", false, false)
			checkIncome(reverseClerk, incomePath, "confirmed", false, false)
			func() {
				defer func(original http.Handler) { mux = original }(mux)
				private := f.Fail(403, "PRIVATE_TAX_GRANT", "私有税务授权错误")
				other := errors.New("private-tax-grant")
				for _, cause := range []error{private, errors.Join(private, other), errors.Join(other, private)} {
					for _, test := range []struct {
						kind, path string
						after      int
					}{
						{"statutory-entry", ledgerPath, 0},
						{"statutory-entry", chooser, 0},
						{"statutory", ledgerPath, 1},
						{"statutory", commitmentPath, 0},
						{"statutory", incomePath, 0},
						{"statutory", commitmentPath + "/recognitions", 0},
					} {
						hits := 0
						action := "tax.read"
						var key string
						var body any
						if strings.HasSuffix(test.path, "/recognitions") {
							action, key, body = "tax.recognize", id(), reqIncome
						}
						mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard {
							return &failedTaxRead{Guard: g, action: action, kind: test.kind, after: test.after, hits: &hits, cause: cause}
						})
						var fault f.Fault
						raw := httpRegular(clerk, test.path, key, body, &fault, 503)
						if hits <= test.after || fault.Code != "M11_VERIFICATION" {
							t.Fatal(test, hits, fault)
						}
						for _, field := range []string{private.Code, "私有税务授权错误", other.Error(), anchor, ledger.Ledger, promise, "capabilities", "withheldCents", "netCents"} {
							if bytes.Contains(raw, []byte(field)) {
								t.Fatal("exposed", field)
							}
						}
					}
				}
			}()
			checkAdoptedOriginals(t, with, ledger.Ledger, promise)
			x.checkMonthlyFailures(social, with, httpRegular, clerk, period, ledger.Ledger, chooser, promise, anchor, reqIncome)
			history()
			desk, e := store.SettlementView(db.ctx, cred, x.id, period, false)
			must(t, e)
			if desk.NeedsReview || len(desk.Results) == 0 || desk.Results[0].ID != v.ID || desk.Results[0].NetDelta != tc.net {
				t.Fatal("settlement retry", desk)
			}
			firstRevoke(m, manager.account, observerTax)
			httpRegular(reverseClerk, ledgerPath, "", nil, nil, 403)
			unknown := httpRegular(reverseClerk, "tax/commitments/"+id(), "", nil, nil, 404)
			for _, path := range []string{commitmentPath, incomePath, "tax/recognitions/" + id()} {
				if !bytes.Equal(unknown, httpRegular(reverseClerk, path, "", nil, nil, 404)) {
					t.Fatal("hidden income exposed", path)
				}
			}
			var original tax.Commitment
			httpRegular(clerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, &original, 200)
			if original.Recognition != anchor {
				t.Fatal("wrong recognition replay")
			}
			firstRevoke(m, subject, recognizeGrant)
			checkIncome(clerk, incomePath, "confirmed", false, false)
			httpRegular(clerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, nil, 403)
			httpRegular(clerk, "tax/command-receipts/"+recognizeKey, "", nil, nil, 404)
			recognizeGrant = grant("tax_withholding", scope, "tax.recognize", "", "")
			httpRegular(clerk, commitmentPath+"/recognitions", recognizeKey, reqIncome, &original, 200)
			if original.Recognition != anchor || counts() != before {
				t.Fatal("recognition replay changed effects")
			}
			t.Log("recognition grants", observerTax, payGrant, recognizeGrant, recognizeKey)
		}
		costPath := "/api/v1/cost/results/" + v.ID
		if i != 2 && !probeExecution {
			x.b.call("POST", costPath, planBody{"action": "open", "postingMonth": month}, id(), 200)
		}
		// T1 posts August before the supplement. The two actual transfer
		// series also cover an unstarted and an unacknowledged journal.
		wholeMonth := nextEmployer && transfer.sponsor == ""
		awaitingReceipt := nextEmployer && transfer.sponsor != ""
		var journal planBody
		if i == 2 && awaitingReceipt {
			if pendingCost327 == nil {
				t.Fatal("缺原制证记录")
			}
			x.checkCostWait327(costPath, month, costKey)
			pendingCost327()
		}
		if !wholeMonth || i != 1 {
			wantCost, wantUnit := tc.gross, tc.unit
			if wholeMonth && i == 2 {
				wantCost, wantUnit = 2200000, 675400
			}
			journal = x.b.call("POST", costPath, planBody{"action": "prepare", "postingMonth": month}, costKey, 200)
			var cost, unit float64
			for _, raw := range journal["entries"].([]any) {
				row := raw.(planBody)
				if row["item"] == "EMPLOYER_CONTRIBUTION" {
					unit += row["deltaCents"].(float64)
				} else {
					cost += row["deltaCents"].(float64)
				}
			}
			if unit != float64(wantUnit) || cost != float64(wantCost) {
				t.Fatal("cost mismatch", cost, unit)
			}
			t.Log("journal", journal["id"], cost, unit)

			ack := func() {
				x.b.call("POST", costPath, planBody{"action": "post", "journalId": journal["id"], "reference": "GL-" + tc.name}, id(), 200)
			}
			if awaitingReceipt && i == 1 {
				pendingCost327 = ack
			} else {
				ack()
			}
			if i == 2 && nextEmployer {
				x.checkCostReplay327(costPath, month, costKey, journal["id"].(string))
				t.Log("调入追加成本，首版未制证、待回执、工资、单位", wholeMonth, awaitingReceipt, cost, unit)
			}
		}

		if n == 1 {
			julyOriginal, julyPeriod = v.ID, period
		} else if n == 2 {
			augustPeriod = period
		}
		prior = v.ID
		total += v.NetDelta

		if sample == jointTransfer {
			want := []int{2215000, 1159000, 1359000}[i]
			if db.scalar("SELECT taxable FROM tax.regular_assessment WHERE revision=$1", ref.ID) != want ||
				db.scalar("SELECT count(*) FROM payroll.income_proposal WHERE id=$1 AND authority_id=$2", proposal.ID, entity) != 1 {
				t.Fatal("计税主体或应税累计不符", taxNumber, tc.name)
			}
			if !nextEmployer {
				transfer.firstIncome = housingEnrollment.Enrollment.IncomeSource
				if !f.ValidID(transfer.firstIncome) {
					t.Fatal("缺旧单位申报原件")
				}
				transfer.firstHousing, transfer.firstEnrollment, transfer.firstProof = housingEnrollment.Enrollment.Account, housingEnrollment.ID, housingProof.Revision
				transfer.management, transfer.definitions, transfer.side, transfer.firstLedger = m, defs, side, ledger.Ledger
				transfer.checkJuly = func() {
					wantStatus := "confirmed"
					if transfer.terminated {
						wantStatus = "invalid"
					}
					must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
						july, err := op.ReadLedger(ctx, ledger.Ledger, 0)
						if err != nil {
							return err
						}
						if july.Status != wantStatus || july.Version != 2 || july.Withheld != 66450 || len(july.Entries) != 1 || july.Entries[0].Assessment != ref.ID {
							return fmt.Errorf("T1 七月原账或可继续采用状态不符 %s / %s", july.Status, wantStatus)
						}
						return nil
					}))
				}
				return
			}
			transfer.checkJuly()
			if transfer.firstHousing == housingEnrollment.Enrollment.Account || transfer.firstEnrollment == housingEnrollment.ID || transfer.firstProof == housingProof.Revision {
				t.Fatal("转入沿用了原参缴账户、登记或凭据")
			}
			if i == 1 && (db.scalar(`SELECT count(*) FROM tax.applied_proof
 WHERE revision=$1 AND kind='housing' AND proof_revision=$2 AND account_id=$3 AND business_day='2025-08-25'
 AND paid=110000 AND ceiling=120000`, ref.ID, housingProof.Revision, housingEnrollment.Enrollment.Account) != 1 ||
				db.scalar("SELECT sum(paid) FROM tax.applied_proof WHERE revision=$1", ref.ID) != 341000) {
				t.Fatal("首月住房公积金日期、凭据、个人缴款或扣税限额不符")
			}
			if db.scalar("SELECT count(*) FROM contribution.deduction WHERE result_id=$1 AND authority_id=$2", v.ID, sponsor) != 1 ||
				db.scalar("SELECT count(*) FROM tax.assessment WHERE revision=$1 AND authority_id=$2", ref.ID, entity) != 1 {
				t.Fatal("参缴单位与扣缴主体原件不符")
			}
			if transfer.firstLedger == ledger.Ledger {
				t.Fatal("扣缴主体共用了税账")
			}
			if i == 2 {
				if total != 1818230 || db.scalar("SELECT count(*) FROM payroll.member_calendar WHERE instance_id=$1", db.instance) != 4 {
					t.Fatal("换主体四历或八月净薪不符", total)
				}
				t.Log("T1 保留 22150、664.50。T2 累计 13590、407.70，追加扣税 60、净增 1940")
				return
			}
			continue
		}
		if reprice {
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				saved, err := social.WithGuard(g).Adoption(ctx, v.ID)
				if err == nil {
					settled = append(settled, saved)
				}
				return err
			}))
		}
		if raising {
			taxable := []int{2465000, 2860000}[i]
			if sample == jointAugustRaise327 {
				taxable = []int{2415000, 2810000}[i]
			}
			if db.scalar("SELECT taxable FROM tax.regular_assessment WHERE revision=$1", ref.ID) != taxable || db.scalar("SELECT sum(paid) FROM tax.applied_proof WHERE revision=$1", ref.ID) != 155000 {
				t.Fatal("调薪累计或实缴不符")
			}
			line := decision.verify(x, v, sample == jointJulyRaise327 || i == 1)
			if i == 0 {
				decision.july = v
				continue
			}
			old, err := store.SettlementView(db.ctx, cred, x.id, julyPeriod, false)
			must(t, err)
			if len(old.Results) == 0 || old.Results[0].ID != decision.july.ID || !reflect.DeepEqual(old.Results[0].Trials, decision.july.Trials) {
				t.Fatal("七月原结果改变")
			}
			july := decision.verify(x, old.Results[0], sample == jointJulyRaise327)
			if sample == jointJulyRaise327 {
				if total != 1766300 || line.Delivery != july.Delivery || line.Adoption != july.Adoption {
					t.Fatal("七月调薪未连续采用", total)
				}
			} else if total != 1717800 || line.Delivery == july.Delivery || line.Adoption == july.Adoption {
				t.Fatal("八月调薪未独立采用", total)
			}
			first := x.b.call("GET", "/api/v1/compensation/awards/"+decision.first["awardId"].(string)+"/revisions/"+decision.first["revision"].(string), nil, "", 200)
			if first["assignmentId"] != x.id || first["amount"] != "10000.00" {
				t.Fatal("首薪原件不符")
			}
			if db.scalar("SELECT count(*) FROM tax.opening_month WHERE instance_id=$1 AND revision=$2 AND month BETWEEN '2025-01-01' AND '2025-06-01' AND income=1000000 AND expenses=500000 AND special=155000 AND withheld=10350", db.instance, ledger.Revision) != 6 {
				t.Fatal("调薪原期初六行不符")
			}
			t.Log("两月原核定、七月原工资及合计实付", sample, total)
			return
		}
		if single {
			taxable := []int{1697100, 2282400}[i]
			if db.scalar("SELECT taxable FROM tax.regular_assessment WHERE revision=$1", ref.ID) != taxable || db.scalar("SELECT sum(paid) FROM tax.applied_proof WHERE revision=$1", ref.ID) != 114700 {
				t.Fatal("wrong single-post evidence")
			}
		}
		if unpaidPension {
			v, err := store.PayrollBalance(db.ctx, balanceUser, p.BalanceQuery{Person: person, Payer: entity, From: month, To: month, Code: "net"})
			must(t, err)
			if len(v.Totals) != 1 || !v.Complete || v.Totals[0].Amount != 1802250 || total != 1802250 {
				t.Fatal("wrong unpaid pension net")
			}
			corrected := x.memberCalendar(x.group, month, month+"-24", "提前发放", calendar["revision"].(string))
			if corrected["revision"] == calendar["revision"] || db.scalar("SELECT count(*) FROM payroll.trial WHERE period_id=$1 AND status='STALE'", period) == 0 {
				t.Fatal("calendar did not invalidate trials")
			}
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				view, e := op.ReadLedger(ctx, ledger.Ledger, 0)
				if e != nil || view.Status != "invalid" || len(view.Entries) != 1 || view.Withheld != tc.withheld {
					return fmt.Errorf("calendar correction lost adopted income: %v %+v", e, view)
				}
				return nil
			}))
			checkAdoptedOriginals(t, with, ledger.Ledger, promise)
			t.Log("calendar changed", calendar["revision"], corrected["revision"], "original ledger", ledger.Ledger)
			x.reassignExit327(primaryMembership, month, period)
			checkExitHistory327(t, db.ctx, store, balanceUser, x.id, period, prior, false)
			for _, quit := range []struct{ post, action string }{{side.id, "/end"}, {x.id, "/leave"}} {
				path := "/api/v1/assignments/" + quit.post
				version := x.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
				x.b.call("POST", path+quit.action, planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "追溯退出", "expectedSourceVersion": version}, id(), 200)
			}
			before := paymentFacts(db)
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				roster, err := store.BalancePosts.StatutoryPeriods(ctx, person, f.Period{From: "2025-07-01", Until: "2025-08-01"})
				if err != nil || len(roster) != 0 {
					return fmt.Errorf("post exit count %d: %v", len(roster), err)
				}
				err = social.WithGuard(g).CheckAdoption(ctx, prior)
				if !c.IsAdoptionChanged(err) {
					return fmt.Errorf("not a verified change: %w", err)
				}
				t.Log("M04 active", len(roster), "M12 verified change", prior, ledger.Ledger)
				return nil
			}))
			original := store.RegularTax
			defer func() { store.RegularTax = original }()
			failure := errors.New("private payment after exit")
			var probe *evidenceProbe
			var inject bool
			store.RegularTax = func(ctx context.Context, g a.Guard) (tax.RegularService, error) {
				svc, err := original(ctx, g)
				if err != nil {
					return nil, err
				}
				op := svc.(*taxdb.Operator)
				probe = &evidenceProbe{EvidenceReader: op.Payments}
				if inject {
					probe.failure = failure
				}
				op.Payments = probe
				return op, nil
			}
			reject := func(status, hits int) {
				t.Helper()
				probe = nil
				view, err := store.SettlementView(db.ctx, cred, x.id, period, false)
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Code != "M11_VERIFICATION" || fault.Status != status || errors.Is(err, failure) != inject || probe == nil || probe.calls != hits || !reflect.DeepEqual(view, p.SettlementView{}) {
					t.Fatal("empty roster hid failure", err, view, probe)
				}
				probe = nil
				raw := x.b.call("GET", x.term+"/settlement?periodId="+period, nil, "", status)
				if raw["code"] != "M11_VERIFICATION" || raw["results"] != nil || raw["needsReview"] != nil || probe == nil || probe.calls != hits {
					t.Fatal("empty roster leaked", raw)
				}
				assertPaymentUnchanged(t, db, before)
				t.Log("all posts ended", period, prior, "real sources", "payment calls", probe.calls, "status", status)
			}

			current, e := store.SettlementView(db.ctx, cred, x.id, period, false)
			must(t, e)
			if !current.NeedsReview || current.CanPublish || len(current.Results) == 0 || current.Results[0].ID != prior || current.Results[0].CanPublish || probe.calls != 1 {
				t.Fatal("empty roster", current)
			}
			assertPaymentUnchanged(t, db, before)
			probe = nil
			raw := x.b.call("GET", x.term+"/settlement?periodId="+period, nil, "", 200)
			var httpView p.SettlementView
			encoded, err := json.Marshal(raw)
			must(t, err)
			must(t, json.Unmarshal(encoded, &httpView))
			if !httpView.NeedsReview || httpView.CanPublish || len(httpView.Results) == 0 || httpView.Results[0].ID != prior || httpView.Results[0].CanPublish || probe == nil || probe.calls != 1 {
				t.Fatal("exit projection", httpView, probe)
			}
			assertPaymentUnchanged(t, db, before)
			t.Log("real exit", prior, period, "Go and HTTP needs review, payment calls each", probe.calls)
			inject = true
			reject(503, 1)
			inject = false
			// Revoke only the real primary post history grant of the second reader.
			checkExitReader := func(status int) {
				t.Helper()
				probe = nil
				v, err := store.SettlementView(db.ctx, balanceUser, x.id, period, false)
				path := x.term + "/settlement?periodId=" + period
				if status != 200 {
					var fault *f.Fault
					if !errors.As(err, &fault) || fault.Status != status || !reflect.DeepEqual(v, p.SettlementView{}) || probe != nil {
						t.Fatal("revoked exit reader", err, probe)
					}
					raw := reverseClerk.call("GET", path, nil, "", status)
					if raw["results"] != nil || raw["needsReview"] != nil || probe != nil {
						t.Fatal("exit leak", raw)
					}
				} else {
					must(t, err)
					if !v.NeedsReview || v.CanPublish || len(v.Results) == 0 || v.Results[0].ID != prior || v.Results[0].CanPublish || probe == nil || probe.calls != 1 {
						t.Fatal("restored exit reader", v, probe)
					}
					probe = nil
					raw := reverseClerk.call("GET", path, nil, "", 200)
					if raw["needsReview"] != true || raw["canPublish"] != false || probe == nil || probe.calls != 1 {
						t.Fatal("exit history", raw)
					}
				}
				assertPaymentUnchanged(t, db, before)
				t.Log("exit reader", prior, exitGrant, "status", status)
			}
			checkExitReader(200)
			checkExit327(t, db.ctx, store, balanceUser, x.id, period, prior, &probe)
			checkMissingLinks327(t, db, store, balanceUser, x.id, period, prior)
			assertPaymentUnchanged(t, db, before)
			inject = true
			probe = nil
			denied, fault := store.SettlementView(db.ctx, balanceUser, x.id, period, true)
			if !errors.Is(fault, failure) || !reflect.DeepEqual(denied, p.SettlementView{}) || probe == nil || probe.calls != 1 {
				t.Fatal("退出后被动核对未报告付款故障", fault)
			}
			probe = nil
			passivePath := x.term + "/settlement?periodId=" + period + "&passive=true"
			refused := reverseClerk.call("GET", passivePath, nil, "", 503)
			if refused["code"] != "M11_VERIFICATION" || refused["needsReview"] != nil || refused["results"] != nil || probe == nil || probe.calls != 1 {
				t.Fatal("付款取件失败仍有投影")
			}
			inject = false
			sideBasic := manager.grant(manager.role("basepay", "enterprise", enterprise), side.id, "duty", nil)
			manager.revoke(sideExitGrant)
			probe = nil
			hidden := reverseClerk.call("GET", passivePath, nil, "", 200)
			rowsHidden, _ := hidden["results"].([]any)
			if hidden["needsReview"] == true || probe != nil || len(rowsHidden) != 0 {
				t.Fatal("单撤兼岗历史仍能核对")
			}
			manager.grant(exitRole, side.id, "duty", nil)
			checkExitReader(200)
			manager.revoke(sideBasic)
			t.Log("保留兼岗普通读单撤历史，原件不回显不查付款，复权同头可读")
			// The history role includes basic pay read. Without either grant the
			// assignment is invisible. Restore read alone to isolate history denial.
			manager.revoke(exitGrant)
			checkExitReader(404)
			basic := manager.grant(manager.role("basepay", "enterprise", enterprise), x.id, "duty", nil)
			checkExitReader(403)
			exitGrant = manager.grant(exitRole, x.id, "duty", nil)
			checkExitReader(200)
			manager.revoke(exitGrant)
			checkExitReader(403)
			exitGrant = manager.grant(exitRole, x.id, "duty", nil)
			checkExitReader(200)
			manager.revoke(basic)
			manager.revoke(exitReadGrant)
			checkExitReader(403)
			x.checkExitExpiry327(manager, reverseClerk, exitReadRole, period, prior)
			manager.issue326(exitReadRole, x.group)
			checkExitReader(200)
			return
		}
		if i != 2 {
			continue
		}
		beforeTax = counts()
		firstRevoke(m, subject, evaluateGrant)
		expectHiddenTax()
		changedTax := payloadTax
		changedTax.ExpectedVersion++
		httpRegular(clerk, taxPath, evalKey, changedTax, nil, 403)
		reuse := with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			_, err := op.Change(ctx, "registration", evalKey, tax.SourceCommand{Action: "create", SourceValue: registration.SourceValue})
			return err
		})
		var reuseFault *f.Fault
		if !errors.As(reuse, &reuseFault) || reuseFault.Status != 403 {
			t.Fatal("跨动作原号必须先复核原评估权", reuse)
		}
		httpRegular(clerk, taxPath, evalKey, payloadTax, nil, 403)
		checkRead(clerk, "tax", month, ref.ID, 200, ref.ID)
		grant("tax_withholding", scope, "tax.evaluate", "", "")
		httpRegular(clerk, receiptPath, "", nil, nil, 200)
		firstRevoke(m, subject, taxRead)
		expectHiddenTax()
		httpRegular(clerk, taxPath, evalKey, payloadTax, nil, 403)
		if counts() != beforeTax {
			t.Fatal("revoked tax replay produced new effects")
		}
		checkRead(clerk, "tax", month, ref.ID, 404, "")
		checkRead(clerk, "contribution", month, contributionRevision, 200, contributionRevision)
		firstRevoke(m, subject, accountReads[0])
		if sample == jointStandard {
			checkHistory(month, contributionRevision, x.id, true)
		}
		checkRead(clerk, "contribution", month, contributionRevision, 404, "")
		line := actual.Lines[0]
		reversal := paybank.LocalReversal{Result: actual.Result, Revision: actual.Revision, PaidOn: actual.PaidOn, Person: person, Period: period, Request: actual.Request, Event: actual.Event, Line: line.Line, Reference: line.Reference, Reversal: "REV-JOINT", ReversedOn: "2025-08-30", Cents: 1}
		if channel != nil {
			channel.reverse(db, reversal)
		} else {
			must(t, pgx.BeginFunc(db.ctx, db.admin, func(tx pgx.Tx) error { return bank.ImportLocalReversal(dbtx.With(db.ctx, tx), reversal) }))
		}
		for _, queried := range []bool{false, true} {
			if queried {
				x.b.call("POST", path, planBody{"action": "query", "requestId": actual.Request}, id(), 200)
			}
			for _, r := range []struct {
				path, key string
				body      planBody
				original  any
			}{
				{path, payKey, planBody{"action": "prepare"}, actual.Request},
				{costPath, costKey, planBody{"action": "prepare", "postingMonth": month}, journal["id"]},
			} {
				if got := x.b.call("POST", r.path, r.body, r.key, 200); got["id"] != r.original {
					t.Fatal("changed prepare receipt", got)
				}
				x.b.call("POST", r.path, r.body, id(), 409)
			}
			x.b.call("POST", path, planBody{"action": "query", "requestId": actual.Request}, payKey, 409)
			x.b.call("POST", costPath, planBody{"action": "prepare", "postingMonth": "2025-09"}, costKey, 409)
		}

	}
	checkTotal := func(from, code string, seq, amount int64, complete bool) int64 {
		t.Helper()
		v, e := store.PayrollBalance(db.ctx, balanceUser, p.BalanceQuery{Person: person, Payer: entity, From: from, To: "2025-08", Code: code, Sequence: seq})
		must(t, e)
		if !v.Posted || len(v.Totals) != 1 || v.Totals[0].Amount != amount || v.Complete != complete || v.Totals[0].Complete != complete {
			t.Fatalf("total %s %d %t got %v", code, amount, complete, v.Totals)
		}
		t.Log("balance", code, v.Sequence, v.Complete, len(v.Lines), amount)
		return v.Sequence
	}
	if reprice {
		if len(settled) != 2 || len(policies) != 5 {
			t.Fatal("missing original months or policy evidence")
		}
		const aggregate = `SELECT (SELECT count(*) FROM contribution.collection)+(SELECT count(*) FROM payroll.regular_allocation)
            +(SELECT count(*) FROM payroll.sealed_result)+(SELECT count(*) FROM tax.promise)+(SELECT count(*) FROM tax.ledger_entry)
            +(SELECT count(*) FROM payroll.balance_entry)+(SELECT count(*) FROM tax.assessment)+(SELECT count(*) FROM contribution.proof)`
		before := db.scalar(aggregate)
		newPolicy := map[string]string{}
		for _, previous := range policies {
			val := previous.SourceValue
			revised := *val.Policy
			if single && revised.Kind == "housing" {
				// Reprice only the four social schemes. A fresh determination
				// still snapshots all five components under their original IDs.
				newPolicy[revised.Kind] = previous.Revision
				continue
			}
			revised.Published = "2025-09-18"
			revised.Reference = "合成九月重核 " + revised.Kind
			if revised.Kind != "housing" {
				revised.Lower = new(int64(746000))
			}
			revised.Upper = new(int64(3730200))
			val.Policy = &revised
			key := id()
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				next, err := social.Maintain(ctx, g, "policy", c.SourceCommand{RequestID: key, Action: "correct", ID: previous.ID, Expected: previous.Revision, SourceValue: val})
				if err == nil {
					newPolicy[revised.Kind] = next.Revision
					t.Log("new bounds", revised.Kind, key, previous.Revision, next.Revision)
				}
				return err
			}))
		}
		authorization := m
		for i, saved := range settled {
			m := []string{"2025-07", "2025-08"}[i]
			request := c.DetermineRequest{RequestID: id(), Assignment: x.id, Month: m, Expected: saved.Quote.Obligation.Revision, Enrollments: enrollments}
			var updated c.ContributionView
			path := "contribution/assignments/" + x.id + "/assessment?month=" + m

			other := request
			other.RequestID = id()
			if other.RequestID == request.RequestID {
				t.Fatal("same key")
			}
			post := func(input c.DetermineRequest) *http.Request {
				raw, err := json.Marshal(input)
				must(t, err)
				r := httptest.NewRequest("POST", "/api/v1/"+path, bytes.NewReader(raw))
				for _, cookie := range clerk.client.Jar.Cookies(origin) {
					r.AddCookie(cookie)
				}
				r.Header.Set("X-CHNHCM-Request-ID", id())
				r.Header.Set("X-CSRF-Token", clerk.csrf)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Idempotency-Key", input.RequestID)
				return r
			}
			first, second := post(request), post(other)
			a1, a2 := httptest.NewRecorder(), httptest.NewRecorder()
			x.contend327("contribution.command_receipt", func() { mux.ServeHTTP(a1, first) }, func() { mux.ServeHTTP(a2, second) }, "contribution/"+db.instance+"/"+person+"/"+m)
			if a1.Code != 200 || a2.Code != 409 {
				t.Fatal("D327 assessment codes", m, a1.Code, a2.Code)
			}
			must(t, json.Unmarshal(a1.Body.Bytes(), &updated))
			var rejection f.Fault
			must(t, json.Unmarshal(a2.Body.Bytes(), &rejection))
			var denied c.ContributionView
			must(t, json.Unmarshal(a2.Body.Bytes(), &denied))
			if rejection.Code != "CONTRIBUTION_CHANGED" || !reflect.DeepEqual(denied, c.ContributionView{}) {
				t.Fatal("D327 assessment rejection", rejection.Code)
			}
			if db.scalar("SELECT count(*) FROM contribution.obligation WHERE instance_id=$1 AND previous_revision=$2", db.instance, request.Expected) != 1 ||
				db.scalar("SELECT count(*) FROM contribution.command_receipt WHERE instance_id=$1 AND request_id=$2", db.instance, other.RequestID) != 0 ||
				db.scalar("SELECT count(*) FROM contribution.command_receipt WHERE instance_id=$1 AND request_id=$2 AND revision=$3", db.instance, request.RequestID, updated.Revision) != 1 {
				t.Fatal("D327 assessment receipt mismatch", m)
			}
			t.Log("D327 reassess", m, request.RequestID, updated.Revision, other.RequestID, "409 CONTRIBUTION_CHANGED", "1 successor")
			var again c.ContributionView
			httpRegular(clerk, path, request.RequestID, request, &again, 200)
			if updated.Revision == request.Expected || !f.ValidID(updated.Revision) || updated.Revision != again.Revision || len(updated.Items) != 5 {
				t.Fatal("new obligation or replay", m)
			}
			type expectedItem struct{ base, employee, employer, delta, unitDelta int64 }
			want := map[string]expectedItem{
				"pension": {1000000, 80000, 160000, 0, 0}, "medical": {1000000, 20000, 90000, 0, 0},
				"unemployment": {1000000, 5000, 5000, 0, 0}, "injury": {1000000, 0, 2000, 0, 0}, "housing": {1000000, 50000, 50000, 0, 0},
			}
			if single {
				want = map[string]expectedItem{
					"pension": {746000, 59680, 119360, 480, 960}, "medical": {746000, 14920, 67140, 120, 540},
					"unemployment": {746000, 3730, 3730, 30, 30}, "injury": {746000, 0, 1492, 0, 12}, "housing": {740000, 37000, 37000, 0, 0},
				}
			}
			oldLines := map[string]c.ObligationLine{}
			for _, l := range saved.Quote.Lines {
				oldLines[l.Kind] = l
			}
			if len(oldLines) != 5 || updated.Person != person || updated.Month != m || !reflect.DeepEqual(updated.Items, again.Items) {
				t.Fatal("reassessment scope or replay", m)
			}
			var employee, employer int64
			for _, l := range updated.Items {
				expected, ok := want[l.Kind]
				old := oldLines[l.Kind]
				if !ok || l.ID != old.ID || l.Previous != old.Revision || l.Revision == l.Previous || !f.ValidID(l.Revision) ||
					l.PolicyVersion != newPolicy[l.Kind] || (l.PolicyVersion == old.PolicyVersion) != (single && l.Kind == "housing") || l.EnrollmentVersion != old.EnrollmentVersion ||
					l.AccountVersion != old.AccountVersion || l.BaseVersion == old.BaseVersion || !f.ValidID(l.BaseVersion) {
					t.Fatal("wrong component lineage", m, l.Kind, l.ID, l.Previous, l.PolicyVersion)
				}
				delete(want, l.Kind)
				if l.BaseCents == nil || l.EmployerCents == nil || l.EmployerDeltaCents == nil || l.ExcessCents != 0 || l.AvailableCents != l.DeltaCents || l.ReviewRequired {
					t.Fatal("unresolved adjustment", l.Kind)
				}
				if (expectedItem{*l.BaseCents, l.EmployeeCents, *l.EmployerCents, l.DeltaCents, *l.EmployerDeltaCents}) != expected ||
					old.EmployeeCents != expected.employee-expected.delta || old.EmployerCents != expected.employer-expected.unitDelta ||
					old.BaseCents != declared || l.PayrollCents != old.EmployeeCents {
					t.Fatal("wrong component", m, l.Kind, *l.BaseCents, l.EmployeeCents, *l.EmployerCents, l.DeltaCents, *l.EmployerDeltaCents)
				}
				t.Log("component", m, l.Kind, l.ID, l.Previous, l.Revision, l.PolicyVersion, l.BaseVersion)
				employee += l.DeltaCents
				employer += *l.EmployerDeltaCents
			}
			if single && (employee != 630 || employer != 1542) || !single && (employee != 0 || employer != 0) {
				t.Fatal("adjustment", employee, employer)
			}
			must(t, with(func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
				old, err := social.WithGuard(g).Adoption(ctx, saved.Result)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(saved, old) {
					return errors.New("historical adoption changed")
				}
				return nil
			}))
			if single && !lockProbe {
				x.checkUnitAmounts327(authorization, clerk, subject, path, accountReads, grant, updated)
			}
			t.Log("adjustment", m, request.RequestID, request.Expected, updated.Revision, employee, employer)
		}
		if before != db.scalar(aggregate) {
			t.Fatal("reassessment posted downstream effects")
		}
		if !single {
			checkTotal("2025-07", "net", 0, 3609300, true)
			return
		}
	}
	if single {
		checkTotal("2025-07", "gross", 0, 2400000, true)
		checkTotal("2025-07", "personal", 0, 229400, true)
		checkTotal("2025-07", "tax", 0, 35118, true)
		checkTotal("2025-07", "net", 0, 2135482, true)
		if total != 2135482 {
			t.Fatal("single post total", total)
		}
		path := "/api/v1/assignments/" + x.id
		version := x.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
		x.b.call("POST", path+"/leave", planBody{"date": "2025-07-01", "meaning": "first-inactive", "notice": "两月追溯退出", "expectedSourceVersion": version}, id(), 200)
		x.checkExitMonths327(store, balanceUser, julyPeriod, augustPeriod, julyOriginal, prior)
		return
	}
	cutoff := checkTotal("2025-01", "gross", 0, 4200000, false)
	if cutoff != 7 {
		t.Fatal("sequence", cutoff)
	}
	checkTotal("2025-07", "gross", 0, 4200000, true)
	checkTotal("2025-07", "net", 0, 3792100, true)
	checkTotal("2025-07", "tax", 0, 97900, true)
	checkTotal("2025-07", "personal", 0, 310000, true)
	balanceDay := "businessAt=2025-01-01"
	choice(reverseClerk, "payer", balanceDay, entity)
	choice(reverseClerk, "person", balanceDay+"&payerId="+entity, person)
	choice(reverseClerk, "assignment", balanceDay+"&payerId="+entity+"&personId="+person, x.id)
	choice(reverseClerk, "definition", balanceDay+"&payerId="+entity, defs["gross"].ID)
	var last, june p.OpeningBalance
	for _, i := range []int{1, 3, 4, 5, 6, 2} {
		if i == 2 {
			checkTotal("2025-01", "gross", 0, 8200000, false)
		}
		month := fmt.Sprintf("2025-%02d", i)
		cmd := p.OpeningBalanceCommand{Person: person, Payer: entity, Month: month, Action: "opening", Source: id(), Lines: []p.OpeningBalanceLine{{Revision: defs["gross"].Revision, Member: "GROSS", SourceLine: "PAY06-" + month, Amount: 800000}}}
		key := id()
		last, e = store.OpenBalance(db.ctx, balanceUser, key, cmd)
		must(t, e)
		for range 2 {
			repeated, e := store.OpenBalance(db.ctx, balanceUser, key, cmd)
			must(t, e)
			if repeated.ID != last.ID {
				t.Fatal("replayed opening")
			}
		}
		if db.scalar("SELECT count(*) FROM payroll.balance_attribution WHERE batch_id=$1 AND assignment_id=$2 AND group_id=$3 AND period=daterange($4::date,($4::date+interval '1 month')::date,'[)')", last.ID, x.id, x.group["id"], month+"-01") != 1 {
			t.Fatal("opening lost its original assignment", month)
		}
		checkReceipt(reverseClerk, key, "opening", "openingBalance", last.ID, last.ID)
		if i == 6 {
			june = last
		}
		t.Log("opening", month, last.ID, key, cmd.Source)
		cmd.Source = id()
		if _, e = store.OpenBalance(db.ctx, balanceUser, id(), cmd); e == nil {
			t.Fatal("duplicate opening")
		}
	}
	checkTotal("2025-01", "gross", cutoff, 4200000, false)
	seq := checkTotal("2025-01", "gross", 0, 9000000, true)
	checkTotal("2025-07", "gross", 0, 4200000, true)
	changed := june.OpeningBalanceCommand
	changed.Previous, changed.Action, changed.Source = june.ID, "correct", id()
	changed.Lines[0].Amount = 800001
	corrected, e := store.OpenBalance(db.ctx, balanceUser, id(), changed)
	must(t, e)
	if corrected.Lines[0].Amount != 800001 {
		t.Fatal("correction full value")
	}
	checkTotal("2025-01", "gross", 0, 9000001, true)
	checkTotal("2025-01", "gross", seq, 9000000, true)
	checkTotal("2025-07", "gross", 0, 4200000, true)
	checkTotal("2025-07", "net", 0, 3792100, true)
	if sample == jointStandard {
		record := "opening-balances/" + june.ID
		list := "opening-balances?personId=" + person + "&payerId=" + entity + "&month=2025-06&history=true"
		httpPay(reverseClerk, record, "", nil, nil, 200)
		httpPay(reverseClerk, list, "", nil, nil, 200)
		manager.revoke(employmentRead)
		checkHidden(record, "opening-balances/"+id())
		checkHidden(list, strings.Replace(list, person, id(), 1))
		manager.grant(manager.role("employment", "enterprise", enterprise), x.id, "duty", nil)
		httpPay(reverseClerk, record, "", nil, nil, 200)
		httpPay(reverseClerk, list, "", nil, nil, 200)
	}
	if total != 3792100 {
		t.Fatal("net total", total)
	}
}

func jointPayroll(t *testing.T) *payrollCase { return jointPayrollNamed(t, "甲常规净薪") }
func jointPayrollNamed(t *testing.T, name string) *payrollCase {
	return jointPayrollBand(t, name, "15000")
}
func jointPayrollBand(t *testing.T, name, maximum string) *payrollCase {
	t.Helper()
	const entry = "2024-01-01"
	id := f.NewID
	h := legalSetup206(t)
	b, db := h.b, h.f
	init := bootstrap.InitInput{Instance: db.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: db.password, PersonnelProfile: "registrar", PersonalProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: entry}}
	must(t, bootstrap.Initialize(db.ctx, db.admin, init))
	entity := h.create("NET321", "CN", "legal_person")["id"].(string)
	path := "/api/v1/legal-entities/" + entity + "/purposes"
	for _, role := range []string{"employer", "contribution", "withholding", "payroll"} {
		version := b.call("GET", path, nil, "", 200)["version"]
		b.call("POST", path, planBody{"expectedVersion": version, "row": planBody{"id": id(), "role": role, "kind": "declaration", "basis": "合成授权", "from": entry}}, id(), 200)
	}
	bu := b.call("POST", "/api/v1/business-units", createBody("NET321", entry), id(), 201)["buId"].(string)
	body := departmentCreateBody("NET321", bu)
	body["effectiveDate"] = entry
	dep := b.call("POST", "/api/v1/departments", body, id(), 201)["departmentId"].(string)
	roster := staffing307{t, db, b}
	family := roster.create("jobfamily", "NET321", "")["id"].(string)
	job := roster.create("job", "NET321", family)["id"].(string)
	for _, purpose := range []string{"hire", "secondary"} {
		policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
		b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": id(), "category": "Employee", "purpose": purpose, "mode": "JobOnly", "from": entry}}, id(), 200)
	}
	person := b.call("POST", "/api/v1/persons", planBody{"submissionId": id(), "name": name, "primaryDocument": planBody{"kind": "passport", "number": "TEST-NET-321"}}, "", 200)["id"].(string)
	hire := b.call("POST", "/api/v1/hires", planBody{"person": person, "employer": entity, "bu": bu, "department": dep, "job": job, "arrival": entry, "notice": "原单位任职"}, id(), 200)
	return payrollForBand(t, assignmentFixture{h: h, init: init, entity: entity, bu: bu, dep: dep, job: job, person: person, hire: hire}, "MONTH", "", false, maximum)
}
