//go:build integration

package bootstrap_test

import (
	"context"
	"net/url"
	"slices"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	benefits "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestBenefitCostEnterpriseDelegation(t *testing.T) {
	const entry, day, month = "2027-05-01", "2027-06-12", "2027-06"
	x := setupDatedAssignment(t, entry, "合成福利费用双额授权")
	f := x.h.f
	assignment := x.hire["assignment"].(string)
	assignmentSource := x.h.b.call("GET", "/api/v1/assignments/"+assignment+"?businessAt="+day, nil, "", 200)["sourceVersion"].(string)
	m := newQueryManager(f, x.bu)
	p := []string{a.DeductionAmountField}
	both := []string{a.DeductionAmountField, a.EmployerAmountField}
	publish := func(name, kind, target, action string, read, write []string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: target},
			NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: read, Write: write}}
	}
	enterprise := func(name, action string, read, write []string) string {
		t.Helper()
		return m.cmd(m.root, publish(name, "enterprise", m.enterprise, action, read, write), 200)["target"].(string)
	}
	personRole := enterprise("费用个人读甲", a.DeductionRead, p, nil)
	parallel := enterprise("费用个人读乙", a.DeductionRead, p, nil)
	m.cmd(m.root, publish("单位不可单独授予", "enterprise", m.enterprise, a.DeductionRead, both[1:], nil), 400)
	issue := func(role string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}
	}
	old := issue(personRole)
	old.ConfigID = ""
	m.cmd(m.root, old, 409)
	expand := publish("费用读乙后续增单位", "enterprise", m.enterprise, a.DeductionRead, both, nil)
	expand.Version.DefinitionID, expand.Version.EffectiveOn, expand.Revision = parallel, "2098-01-01", 1
	m.cmd(m.root, expand, 200)
	delegateID := m.create("benefit-cost-delegate", m.owner, m.password)
	delegate := f.login("benefit-cost-delegate", m.password)
	mandate := func(subject, role string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{Role: role, ConfigID: role, Owner: m.owner, Rights: []string{"assign", "delegate"}, MaxProxyDays: 1}}
	}
	m.cmd(m.root, mandate(delegateID, personRole), 200)
	assignable := viewMgmt(t, delegate, "grants?choices=1&subject="+m.account).Versions
	canIssue := func(id string) bool {
		return slices.ContainsFunc(assignable, func(d a.Definition) bool { return d.ID == id && slices.Contains(d.Options, "assign") })
	}
	if !canIssue(personRole) || canIssue(parallel) {
		t.Fatal("delegation crossed a parallel enterprise role")
	}
	m.cmd(delegate, issue(parallel), 403)
	m.cmd(delegate, mandate(m.account, parallel), 403)
	personalRead := m.cmd(delegate, issue(personRole), 200)["target"].(string)
	// Exercise the guard against changing an issued role and against issuing
	// across a pending change of duty. The end of a grant is exclusive.
	changeDuty := func(role, name string) a.ManagementCommand {
		cmd := publish(name, "enterprise", m.enterprise, a.AttendanceRead, []string{"quantity"}, nil)
		cmd.Version.DefinitionID, cmd.Version.EffectiveOn, cmd.Revision = role, "2099-01-01", 1
		return cmd
	}
	m.cmd(m.root, changeDuty(personRole, "已授费用不能改为出勤"), 400)
	scheduled := enterprise("另一企业费用角色", a.DeductionRead, p, nil)
	m.cmd(m.root, changeDuty(scheduled, "未授出勤计划"), 200)
	m.cmd(m.root, issue(scheduled), 400)
	m.cmd(m.root, mandate(delegateID, scheduled), 400)
	bounded := issue(scheduled)
	until := time.Date(2099, 1, 1, 0, 0, 0, 0, foundation.Shanghai)
	bounded.Until = &until
	m.revoke(m.cmd(m.root, bounded, 200)["target"].(string))

	role := func(name, action string, read, write []string) string {
		t.Helper()
		return m.cmd(m.root, publish(name, a.PayrollSourceScope, assignment, action, read, write), 200)["target"].(string)
	}
	grant := func(id string) string {
		t.Helper()
		return m.cmd(m.root, issue(id), 200)["target"].(string)
	}
	unitReadRole := role("给薪岗双额读", a.DeductionRead, both, nil)
	unitRead := grant(unitReadRole)
	grant(enterprise("费用确认", a.DeductionConfirm, nil, both))
	grant(enterprise("个人更正", a.DeductionCorrect, nil, p))
	grant(enterprise("费用撤回", a.DeductionWithdraw, nil, nil))
	unitWriteRole := role("给薪岗双额更正", a.DeductionCorrect, nil, both)
	unitWrite := grant(unitWriteRole)
	m.grant(m.role("employment", "enterprise", m.enterprise), assignment, "duty", nil)

	// Use 00128 originals to test X03 decisions. M13 owns the command HTTP
	// route, receipt replay and the detection of the actual changed fields.
	store := benefits.Store{Instance: f.instance}
	option := foundation.NewID()
	f.exec("INSERT INTO benefits.plan_option(instance_id,id,name,period) VALUES($1,$2,$3,daterange('2027-01-01',NULL,'[)'))", f.instance, option, "合成双额计划")
	actor := func() benefits.CommandActor {
		return benefits.CommandActor{Subject: m.account, Name: "合成双额测试", Request: foundation.NewID()}
	}
	command := benefits.CostConfirmation{Person: x.person, Assignment: assignment, Month: month, BusinessAt: day, Shares: domain.CostShares{PersonalCents: 12000, EmployerCents: 8000}}
	basis := domain.AssignmentBasis{ID: assignment, Person: x.person, Source: assignmentSource, Active: true, Effective: foundation.Period{From: entry}}
	var first public.PersonalCost
	must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
		ctx := dbtx.With(f.ctx, tx)
		enrollment, err := store.ChangeEnrollment(ctx, actor(), benefits.EnrollmentCommand{Person: x.person, Option: option, Effective: foundation.Period{From: entry}})
		if err != nil {
			return err
		}
		command.Enrollment, command.EnrollmentRevision = enrollment.ID, enrollment.Revision
		first, err = store.ConfirmCost(ctx, actor(), command, basis)
		return err
	}))
	server, err := url.Parse(f.server.URL)
	must(t, err)
	cred := a.Credentials{Token: m.clerk.client.Jar.Cookies(server)[0].Value}
	policies := f.runtime.Management.(*accessdb.Store)
	within := func(run func(context.Context, a.Guard, pgx.Tx)) {
		t.Helper()
		must(t, pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error {
			g, err := policies.Guard(f.ctx, tx, cred)
			if err != nil {
				return err
			}
			run(dbtx.With(g.Bind(f.ctx), tx), g, tx)
			return g.ValidateUse()
		}))
	}
	fact := func(row public.PersonalCost) a.PayrollOriginFact {
		return a.PayrollOriginFact{Target: a.PayrollOriginTarget{InstanceID: f.instance, EnterpriseID: m.enterprise, AssignmentID: row.Assignment, AssignmentRevision: row.AssignmentSource, PersonID: row.Person, Month: row.Month, Kind: "deduction"}, RecordID: row.ID, Revision: row.Revision, BusinessAt: row.BusinessAt, EnrollmentID: row.Enrollment, EnrollmentRevision: row.EnrollmentSource, Purpose: row.Purpose}
	}
	path := "/api/v1/benefits/assignments/" + assignment + "/personal-costs"
	personal := func(row public.PersonalCost, expected float64) {
		t.Helper()
		got := m.clerk.call("GET", path+"/"+row.ID+"/revisions/"+row.Revision+"?month="+month, nil, "", 200)
		_, exposed := got["employerCents"]
		if got["revision"] != row.Revision || got["personalCents"] != expected || exposed {
			t.Fatalf("wrong personal original: %v", got)
		}
	}
	check := func(ctx context.Context, g a.Guard, original a.PayrollOriginFact, action string, fields []string, want bool) {
		t.Helper()
		entry, err := a.BenefitCostCommandEntry(ctx, g, action, original.Target, fields)
		must(t, err)
		d, err := a.PayrollOriginAccess(ctx, g, action, original, fields)
		must(t, err)
		if entry != want || d.Allowed != want {
			t.Fatalf("%s %v: entry=%v actual=%v want=%v", action, fields, entry, d, want)
		}
	}
	assertRights := func(row public.PersonalCost, read []string, canWriteBoth bool) {
		t.Helper()
		within(func(ctx context.Context, g a.Guard, _ pgx.Tx) {
			original := fact(row)
			d, err := a.BenefitCostRead(ctx, g, original)
			must(t, err)
			if !d.Allowed || !slices.Equal(d.ReadFields, read) {
				t.Fatalf("operator read %v, want %v", d, read)
			}
			d, err = a.PayrollOriginAccess(ctx, g, a.DeductionRead, original, nil)
			must(t, err)
			if !d.Allowed || !slices.Equal(d.ReadFields, p) {
				t.Fatalf("payroll received %v", d)
			}
			check(ctx, g, original, a.DeductionCorrect, both, canWriteBoth)
			check(ctx, g, original, a.DeductionCorrect, p, true)
			check(ctx, g, original, a.DeductionWithdraw, nil, true)
			initial := original
			initial.RecordID, initial.Revision = foundation.NewID(), ""
			check(ctx, g, initial, a.DeductionConfirm, both, len(read) == 2)
			// Enterprise personal rights cannot borrow the assignment's employer field.
			other := original
			other.Target.AssignmentID = foundation.NewID()
			check(ctx, g, other, a.DeductionCorrect, both, false)
		})
	}
	correct := func(ctx context.Context, g a.Guard, row public.PersonalCost, amounts domain.CostShares, fields []string) public.PersonalCost {
		t.Helper()
		check(ctx, g, fact(row), a.DeductionCorrect, fields, true)
		command.Cost, command.Expected, command.Shares = row.ID, row.Revision, amounts
		out, err := store.ConfirmCost(ctx, actor(), command, basis)
		must(t, err)
		if row.ID != out.ID || row.Revision != out.Previous || row.Revision == out.Revision {
			t.Fatal("broken cost revision chain")
		}
		return out
	}
	personal(first, 12000)
	assertRights(first, both, true)
	m.revoke(unitWrite)
	assertRights(first, both, false)
	grant(unitWriteRole)
	var second, third public.PersonalCost
	within(func(ctx context.Context, g a.Guard, _ pgx.Tx) {
		second = correct(ctx, g, first, domain.CostShares{PersonalCents: 12000}, both)
	})
	personal(second, 12000)
	m.revoke(unitRead)
	assertRights(second, p, false)
	// At the same deadline, M13 has used the audit field, M10 has not.
	audited := []string{a.DeductionAmountField, a.EmployerAmountField, "sourceAudit"}
	temporary := issue(role("给薪岗临时双额及经办读", a.DeductionRead, audited, nil))
	end := time.Now().Add(4 * time.Second)
	temporary.Until = &end
	m.cmd(m.root, temporary, 200)
	within(func(ctx context.Context, g a.Guard, tx pgx.Tx) {
		observer, err := policies.Guard(f.ctx, tx, cred)
		must(t, err)
		d, err := a.BenefitCostRead(observer.Bind(f.ctx), observer, fact(second))
		must(t, err)
		if !slices.Equal(d.ReadFields, audited) {
			t.Fatalf("temporary grant not active: %v", d)
		}
		source, err := policies.Guard(f.ctx, tx, cred)
		must(t, err)
		d, err = a.PayrollOriginAccess(source.Bind(f.ctx), source, a.DeductionRead, fact(second), nil)
		must(t, err)
		if !slices.Equal(d.ReadFields, []string{a.DeductionAmountField, "sourceAudit"}) {
			t.Fatalf("personal GET projected %v", d)
		}
		d, err = a.PayrollDeductionAccess(ctx, g, fact(second))
		must(t, err)
		if !slices.Equal(d.ReadFields, p) {
			t.Fatalf("payroll projected %v", d)
		}
		third = correct(ctx, g, second, domain.CostShares{PersonalCents: 14000}, p)
		if !time.Now().Before(end) {
			t.Fatal("expected personal correction before expiry")
		}
		time.Sleep(time.Until(end))
		assertBenefitFailure(t, observer.ValidateUse(), "ACCESS_DENIED")
		assertBenefitFailure(t, source.ValidateUse(), "ACCESS_DENIED")
	})
	assertRights(third, p, false)
	personal(first, 12000)
	personal(third, 14000)
	m.revoke(personalRead)
	m.clerk.call("GET", path+"?month="+month, nil, "", 403)
	m.clerk.call("GET", path+"/"+first.ID+"/revisions/"+first.Revision+"?month="+month, nil, "", 403)
	t.Logf("assignment=%s cost=%s revisions=%s/%s/%s", assignment, first.ID, first.Revision, second.Revision, third.Revision)
}
