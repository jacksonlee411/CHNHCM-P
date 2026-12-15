//go:build integration

package bootstrap_test

import (
	"context"
	"net/url"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	adb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	odb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestContributionAuthorized135(t *testing.T) {
	c := newContributionCase(t)
	db := c.h.f
	auth := db.runtime.Management.(*adb.Store)
	owners := db.runtime.LegalPurposes.(*odb.Store)
	c.s.Purpose = owners.CheckStatutoryPurpose
	c.s.EnterpriseID = owners.ManagementEnterpriseID
	auth.StatutoryTargets = func(ctx context.Context, kind string, ids []string, period f.Period) ([]a.Target, error) {
		if kind == "contribution_account" {
			return c.s.StatutoryTargets(ctx, kind, ids, period)
		}
		return owners.StatutoryTargets(ctx, kind, ids, period)
	}
	password := f.NewID()
	_, e := bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: f.NewID(), Operation: "bootstrap", Login: "security", Password: password, Reason: "隔离验证", Operator: "隔离实例维护员", MaxProxyDays: new(7)})
	must(t, e)
	m := &managementFixture{db, db.login("security", password), password}
	pass := f.NewID()
	subject := m.create("contribution-clerk", m.instance, pass)
	operator := m.login("contribution-clerk", pass)
	u, e := url.Parse(m.server.URL)
	must(t, e)
	credentials := a.Credentials{Token: operator.client.Jar.Cookies(u)[0].Value}
	const day = "2025-07-01"
	setup := a.Definition{TargetKind: "contribution_principal", TargetID: c.entity, StatutoryAt: day}
	firstIssue(m, subject, firstRole(setup, "contribution.setup.read", "contributionSetup", ""), nil)
	firstIssue(m, subject, firstRole(setup, "contribution.setup", "", "contributionSetup"), nil)
	with := func(actions []string, fn func(context.Context, a.Guard) error) error {
		return c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			guard, e := auth.StatutoryGuard(ctx, tx, credentials, actions)
			if e != nil {
				return e
			}
			ctx = guard.Bind(ctx)
			if e = fn(ctx, guard); e != nil {
				return e
			}
			return guard.ValidateUse()
		})
	}
	setupActions := []string{"contribution.setup.read", "contribution.setup"}
	must(t, with(setupActions, func(ctx context.Context, g a.Guard) error {
		list, e := c.s.Choices(ctx, g, p.Browse{Purpose: "principal", BusinessAt: day, Page: 1})
		if e != nil {
			return e
		}
		if len(list.Items) != 1 || list.Items[0].ID != c.entity {
			t.Fatal("principal selection")
		}
		return nil
	}))
	period := f.Period{From: day, Until: "2025-09-01"}
	save := func(actions []string, kind string, v p.SourceValue) p.Source {
		t.Helper()
		var row p.Source
		must(t, with(actions, func(ctx context.Context, g a.Guard) error {
			var err error
			row, err = c.s.Maintain(ctx, g, kind, p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: v})
			return err
		}))
		return row
	}
	for _, scheme := range []string{"social", "housing"} {
		rate := 20
		if scheme == "housing" {
			rate = 500
		}
		c.accounts[scheme] = save(setupActions, "account", p.SourceValue{Period: period, Authority: c.entity, Account: &p.AccountInput{Employer: c.entity, Region: "SH", Scheme: scheme, Code: "SH-" + scheme, Name: "上海合成账户", Unit: &rate}})
		t.Logf("scheme=%s account=%s", scheme, c.accounts[scheme].ID)
	}
	person := c.people[0]
	var housing a.Definition
	for _, scheme := range []string{"social", "housing"} {
		account := c.accounts[scheme]
		target := a.Definition{TargetKind: "contribution_account", TargetID: account.ID, StatutoryAt: day, StatutoryPersonID: a.OptionalText(person.person)}
		fields := "contributionBasis contributionEmployerAmount"
		if scheme == "housing" {
			housing = target
			fields = "contributionBasis"
		}
		firstIssue(m, subject, firstRole(target, "contribution.read", fields, ""), nil)
		firstIssue(m, subject, firstRole(target, "contribution.enroll", "", "contributionBasis"), nil)
		firstIssue(m, subject, firstRole(target, "contribution.determine", "", ""), nil)
	}
	acts := []string{"contribution.read", "contribution.enroll"}
	must(t, with(acts, func(ctx context.Context, g a.Guard) error {
		q := p.Browse{Purpose: "person", Account: c.accounts["social"].ID, BusinessAt: day, Page: 1}
		got, e := c.s.Choices(ctx, g, q)
		if e != nil {
			return e
		}
		if len(got.Items) != 1 || got.Items[0].ID != person.person {
			t.Fatal("wrong person choices")
		}
		q.Purpose = "assignment"
		q.Person = person.person
		jobs, e := c.s.Choices(ctx, g, q)
		if e == nil && len(jobs.Items) != 2 {
			t.Fatal("missing current assignment choice")
		}
		return e
	}))
	in := p.DetermineRequest{Month: "2025-07", Assignment: person.main, RequestID: f.NewID()}
	for _, r := range []struct {
		kind               string
		employee, employer int
	}{{"pension", 800, 1600}, {"medical", 200, 900}, {"unemployment", 50, 50}, {"injury", 0, 20}, {"housing", 500, 500}} {
		lower, upper := int64(738400), int64(3692100)
		scheme := "social"
		if r.kind == "housing" {
			lower = 269000
			scheme = "housing"
		}
		acct := c.accounts[scheme]
		save(setupActions, "policy", p.SourceValue{Period: period, Authority: c.entity, Policy: &p.PolicyInput{Kind: r.kind, Region: "SH", Published: "2025-07-04", Reference: "413 上海缴费政策", Lower: &lower, Upper: &upper, Employee: &r.employee, Employer: &r.employer}})
		declared := int64(1000000)
		reg := save(acts, "enrollment", p.SourceValue{Period: period, Authority: c.entity, Enrollment: &p.EnrollmentInput{Account: acct.ID, AccountVersion: acct.Revision, Person: person.person, Assignment: person.main, AssignmentSource: person.source, Kind: r.kind, Eligibility: "enrolled", IncomeYear: 2024, IncomeSource: f.NewID(), Declared: &declared}})
		in.Enrollments = append(in.Enrollments, reg.Revision)
	}
	determine := func() error {
		return with([]string{"contribution.read", "contribution.determine"}, func(ctx context.Context, g a.Guard) error {
			got, e := c.s.Determine(ctx, g, in)
			if e == nil {
				t.Logf("instance=%s determination=%s", db.instance, got.Revision)
			}
			return e
		})
	}
	if e = determine(); e == nil {
		t.Fatal("partial employer grant permitted determination")
	}
	firstIssue(m, subject, firstRole(housing, "contribution.read", "contributionBasis contributionEmployerAmount", ""), nil)
	must(t, determine())
}
