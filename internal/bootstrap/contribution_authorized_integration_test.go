//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	adb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	odb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestContributionAuthorized135(t *testing.T) {
	c := newContributionCase(t)
	db := c.h.f
	auth := db.runtime.Management.(*adb.Store)
	owners := db.runtime.LegalPurposes.(*odb.Store)
	c.s.Purpose = owners.CheckStatutoryPurpose
	c.s.Principal = owners.CheckStatutoryPrincipal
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
	setupRead := firstIssue(m, subject, firstRole(setup, "contribution.setup.read", "contributionSetup", ""), nil)
	setupWrite := firstIssue(m, subject, firstRole(setup, "contribution.setup", "", "contributionSetup"), nil)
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
	var purposeVersion, employerVersion string
	setupActions := []string{"contribution.setup.read", "contribution.setup"}
	choosePrincipal := func(ctx context.Context, g a.Guard) error {
		caps, e := c.s.Workspace(ctx, g)
		if e != nil {
			return e
		}
		if !caps["contribution.setup"].Allowed {
			t.Fatal("no authorized bootstrap entry")
		}
		list, e := c.s.Choices(ctx, g, p.Browse{Purpose: "principal", BusinessAt: day, Page: 1})
		if e != nil {
			return e
		}
		if len(list.Items) != 1 || list.Items[0].ID != c.entity {
			t.Fatal("principal selection")
		}
		if !list.Items[0].Capabilities["create"].Allowed {
			t.Fatal("first principal unavailable")
		}
		purposeVersion = list.Items[0].SourceVersion
		employers, e := c.s.Choices(ctx, g, p.Browse{Purpose: "employer", BusinessAt: day, Page: 1})
		if e != nil {
			return e
		}
		if len(employers.Items) != 1 || employers.Items[0].ID != c.entity {
			t.Fatal("employer selection")
		}
		employerVersion = employers.Items[0].SourceVersion
		return nil
	}
	must(t, with(setupActions, choosePrincipal))
	period := f.Period{From: day, Until: "2025-09-01"}
	save := func(actions []string, kind string, v p.SourceValue) p.Source {
		t.Helper()
		if kind == "account" || kind == "policy" {
			v.PurposeVersion = purposeVersion
			if v.Account != nil {
				v.Account.EmployerPurposeVersion = employerVersion
			}
		}
		var row p.Source
		must(t, with(actions, func(ctx context.Context, g a.Guard) error {
			var err error
			row, err = c.s.Maintain(ctx, g, kind, p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: v})
			return err
		}))
		return row
	}
	// Changing the purpose head invalidates stale forms. Configuration
	// only requires a declaration; the actual assignment needs a BU binding.
	type M = map[string]any
	path := "/api/v1/legal-entities/" + c.entity + "/purposes"
	header := c.h.b.call("GET", path, nil, "", 200)
	for _, item := range header["rows"].([]any) {
		row := item.(M)
		if row["role"] == "contribution" && row["kind"] == "declaration" {
			row["requireBU"] = true
			c.h.b.call("POST", path, M{"expectedVersion": header["version"], "row": row}, f.NewID(), 200)
		}
	}
	stale := purposeVersion
	rejected := p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: p.SourceValue{Period: period, Authority: c.entity, PurposeVersion: stale, Account: &p.AccountInput{Employer: c.entity, Region: "SH", Scheme: "social", Code: "OBSOLETE", EmployerPurposeVersion: employerVersion, Name: "过期选择", Unit: new(20)}}}
	var mismatch *f.Fault
	err := with(setupActions, func(ctx context.Context, g a.Guard) error {
		_, err := c.s.Maintain(ctx, g, "account", rejected)
		return err
	})
	if !errors.As(err, &mismatch) || mismatch.Status != 409 || db.scalar("SELECT count(*) FROM contribution.source_record") != 0 {
		t.Fatal("stale principal accepted", err)
	}
	must(t, with(setupActions, choosePrincipal))
	if purposeVersion == stale {
		t.Fatal("did not refresh principal")
	}
	rejected.PurposeVersion = purposeVersion
	err = with(setupActions, func(ctx context.Context, g a.Guard) error {
		_, err := c.s.Maintain(ctx, g, "account", rejected)
		return err
	})
	if !errors.As(err, &mismatch) || mismatch.Status != 409 || db.scalar("SELECT count(*) FROM contribution.source_record") != 0 {
		t.Fatal("stale employer accepted", err)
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
	var basicHousing string
	for _, scheme := range []string{"social", "housing"} {
		account := c.accounts[scheme]
		target := a.Definition{TargetKind: "contribution_account", TargetID: account.ID, StatutoryAt: day, StatutoryPersonID: a.OptionalText(person.person)}
		fields := "contributionBasis contributionEmployerAmount"
		if scheme == "housing" {
			housing = target
			fields = "contributionBasis"
		}
		read := firstIssue(m, subject, firstRole(target, "contribution.read", fields, ""), nil)
		if scheme == "housing" {
			basicHousing = read
		}
		firstIssue(m, subject, firstRole(target, "contribution.enroll", "", "contributionBasis"), nil)
		firstIssue(m, subject, firstRole(target, "contribution.determine", "", ""), nil)
	}
	acts := []string{"contribution.read", "contribution.enroll"}
	// A qualified principal alone cannot supply a missing BU binding.
	withoutBinding := func(ctx context.Context, g a.Guard) error {
		got, e := c.s.Choices(ctx, g, p.Browse{Purpose: "person", BusinessAt: day, Account: housing.TargetID, Page: 1})
		if len(got.Items) != 0 || got.HasMore || e != nil && got.Page != 0 {
			t.Fatal("missing personal binding accepted")
		}
		return e
	}
	if c.s.PurposeInapplicable == nil {
		var failure *f.Fault
		if err := with(acts, withoutBinding); !errors.As(err, &failure) || failure.Code != "CONTRIBUTION_VERIFICATION" {
			t.Fatal("unclassified binding", err)
		}
		prior := c.s.Purpose
		gap := errors.New("fixture: missing BU binding")
		c.s.Purpose = func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error) { return nil, gap }
		c.s.PurposeInapplicable = func(err error) bool { return err == gap }
		must(t, with(acts, withoutBinding))
		c.s.Purpose, c.s.PurposeInapplicable = prior, nil
	} else {
		must(t, with(acts, withoutBinding))
	}
	oldPurpose := purposeVersion
	c.h.b.call("POST", path, M{"expectedVersion": purposeVersion, "row": M{"id": f.NewID(), "role": "contribution", "kind": "bu", "basis": "上海合成单位范围", "target": c.bu, "from": "2024-01-01"}}, f.NewID(), 200)
	must(t, with(setupActions, choosePrincipal))
	must(t, with(setupActions, func(ctx context.Context, g a.Guard) error {
		acct := c.accounts["social"]
		original, e := c.s.Source(ctx, g, "account", acct.ID, acct.Revision)
		if e == nil && (original.PurposeVersion != oldPurpose || original.PurposeVersion == purposeVersion) {
			t.Fatal("configuration adoption overwritten")
		}
		return e
	}))
	must(t, with(acts, func(ctx context.Context, g a.Guard) error {
		q := p.Browse{Purpose: "person", Account: c.accounts["social"].ID, BusinessAt: day, Page: 1}
		got, e := c.s.Choices(ctx, g, q)
		if e != nil {
			return e
		}
		if len(got.Items) != 1 || got.Items[0].ID != person.person || !got.Items[0].Capabilities["create"].Allowed {
			t.Fatal("wrong person choices")
		}
		q.Purpose = "assignment"
		q.Person = person.person
		jobs, e := c.s.Choices(ctx, g, q)
		if e == nil && (len(jobs.Items) != 2 || jobs.Items[0].Label == jobs.Items[1].Label) {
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
		reg := save(acts, "enrollment", p.SourceValue{Period: period, Authority: c.entity, Enrollment: &p.EnrollmentInput{Account: acct.ID, AccountVersion: acct.Revision, Person: person.person, Assignment: person.main, AssignmentSource: person.source, Kind: r.kind, Eligibility: "enrolled", IncomeYear: 2024, Declared: &declared}})
		if reg.Enrollment.IncomeSource != reg.Revision {
			t.Fatal("wrong issued income source")
		}
		in.Enrollments = append(in.Enrollments, reg.Revision)
	}
	checkDetermine := func(want bool) {
		t.Helper()
		must(t, with([]string{"contribution.read", "contribution.determine"}, func(ctx context.Context, g a.Guard) error {
			rows, e := c.s.Choices(ctx, g, p.Browse{Purpose: "assignment", BusinessAt: day, Person: person.person, Account: housing.TargetID, Page: 1})
			if e != nil {
				return e
			}
			if len(rows.Items) != 2 {
				t.Fatal("lost assignments")
			}
			for _, job := range rows.Items {
				if job.Capabilities["determine"].Allowed != (want && job.ID == person.main) {
					t.Fatal("incorrect initial capability")
				}
			}
			return nil
		}))
	}
	checkDetermine(false)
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
	full := firstIssue(m, subject, firstRole(housing, "contribution.read", "contributionBasis contributionEmployerAmount", ""), nil)
	checkDetermine(true)
	unrelated := firstIssue(m, subject, firstRole(a.Definition{TargetKind: "instance", TargetID: m.instance}, "country.read", "name", ""), nil)
	lock, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer lock.Rollback(m.ctx)
	_, e = lock.Exec(m.ctx, `SELECT FROM access.policy_version v JOIN access.grant_revision r USING(instance_id)
 WHERE r.grant_id=$1 AND (v.kind,v.version_id) IN (('role',r.role_id),('scope',r.scope_id),('fields',r.fields_id)) FOR UPDATE OF v`, unrelated)
	must(t, e)
	must(t, determine())
	must(t, lock.Rollback(m.ctx))
	checkDetermine(false)
	actions := []string{"contribution.read", "contribution.determine"}
	var receipt p.Receipt
	must(t, with(actions, func(ctx context.Context, g a.Guard) error {
		var err error
		receipt, err = c.s.CommandReceipt(ctx, g, in.RequestID)
		if err != nil {
			return err
		}
		if receipt.Month != in.Month || receipt.Original.ID != person.main || !f.ValidID(receipt.Original.Revision) {
			t.Fatal("wrong authorized receipt")
		}
		targets, e := c.s.StatutoryTargets(ctx, "contribution_account", []string{housing.TargetID, housing.TargetID}, f.Period{From: day, Until: "2025-07-02"})
		if e == nil && len(targets) != 1 {
			t.Fatal("repeated target returned twice")
		}
		return e
	}))
	// Use the same fencing order as the access-domain test. This time both
	// sides reach the actual contribution command and read the original key.
	beforeReplay := c.counts()
	actor, e := auth.Pool.Begin(m.ctx)
	must(t, e)
	defer actor.Rollback(m.ctx)
	guard, e := auth.StatutoryGuard(m.ctx, actor, credentials, actions)
	must(t, e)
	actorCtx := guard.Bind(dbtx.With(m.ctx, actor))
	replay, e := c.s.Determine(actorCtx, guard, in)
	must(t, e)
	if replay.Revision != receipt.Original.Revision {
		t.Fatal("retry wrote another revision")
	}
	var pid int
	must(t, actor.QueryRow(m.ctx, "SELECT pg_backend_pid()").Scan(&pid))
	barrier, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer barrier.Rollback(m.ctx)
	var fence int
	must(t, barrier.QueryRow(m.ctx, "SELECT pg_backend_pid() FROM access.grant_assignment WHERE instance_id=$1 AND grant_id=$2 FOR UPDATE", m.instance, full).Scan(&fence))
	revoke := make(chan error, 1)
	go func() {
		_, e := auth.Manage(m.ctx, a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}, a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "grant.revoke", Subject: subject, ID: full, Revision: 1})
		revoke <- e
	}()
	waiting := func(blocker int) int {
		t.Helper()
		until := time.Now().Add(6 * time.Second)
		for time.Now().Before(until) {
			if waiter := m.scalar("SELECT coalesce(max(pid),0) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", blocker); waiter > 0 {
				return waiter
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("expected a database waiter")
		return 0
	}
	revoker := waiting(pid)
	must(t, guard.ValidateUse())
	must(t, actor.Commit(m.ctx))
	if waiting(fence) != revoker {
		t.Fatal("expected revocation at barrier")
	}
	after := make(chan error, 1)
	go func() { after <- determine() }()
	waiting(revoker)
	must(t, barrier.Rollback(m.ctx))
	must(t, <-revoke)
	var fault *f.Fault
	if err := <-after; !errors.As(err, &fault) || fault.Status != 404 {
		t.Fatalf("replay after revocation: %v", err)
	}
	if err := with(actions, func(ctx context.Context, g a.Guard) error {
		got, err := c.s.CommandReceipt(ctx, g, in.RequestID)
		if got != (p.Receipt{}) {
			t.Fatal("receipt after revocation", got)
		}
		return err
	}); !errors.As(err, &fault) || fault.Status != 404 {
		t.Fatal("receipt visible after revocation", err)
	}
	if m.scalar("SELECT count(*) FROM contribution.obligation WHERE instance_id=$1 AND person_id=$2", m.instance, person.person) != 1 {
		t.Fatal("replay duplicated determination")
	}
	query := p.AssessmentQuery{Account: housing.TargetID, Person: person.person, Month: in.Month}
	read := func(q p.AssessmentQuery) (p.ContributionView, error) {
		var result p.ContributionView
		e := with([]string{"contribution.read"}, func(ctx context.Context, g a.Guard) error {
			var err error
			result, err = c.s.Assessment(ctx, g, q)
			return err
		})
		return result, e
	}
	personal, e := read(query)
	must(t, e)
	if len(personal.Items) != 1 || personal.Revision != "" || personal.Items[0].EmployerCents != nil || personal.Items[0].EmployerDeltaCents != nil || personal.Capabilities["reassess"].Allowed {
		t.Fatal("partial account data leaked")
	}
	query.ID, query.Revision = personal.Items[0].ID, personal.Items[0].Revision
	if _, e = read(query); e != nil {
		t.Fatal("lost historic account access", e)
	}
	other := housing
	other.StatutoryPersonID = a.OptionalText(c.people[1].person)
	otherGrant := firstIssue(m, subject, firstRole(other, "contribution.read", "contributionBasis", ""), nil)
	previewCoverage326(t, m, subject, basicHousing, false, "参缴账户", "SH-housing", "指定人员")
	firstRevoke(m, subject, basicHousing)
	for _, key := range []string{in.RequestID, f.NewID()} {
		retry := in
		retry.RequestID = key
		err := with(actions, func(ctx context.Context, g a.Guard) error {
			_, err := c.s.Determine(ctx, g, retry)
			return err
		})
		if !errors.As(err, &fault) || fault.Status != 404 || c.counts() != beforeReplay {
			t.Fatal("revoked housing read allowed a request", key, err, beforeReplay, c.counts())
		}
	}
	t.Logf("revoked housing original=%s unchanged=%v", receipt.Original.Revision, beforeReplay)
	// No grant on this account may remain for the existence check.
	firstRevoke(m, subject, otherGrant)
	for _, target := range []string{housing.TargetID, f.NewID()} {
		e := with(acts, func(ctx context.Context, g a.Guard) error {
			_, err := c.s.Choices(ctx, g, p.Browse{Purpose: "person", BusinessAt: day, Account: target, Page: 1})
			return err
		})
		if !errors.As(e, &fault) || fault.Status != 404 {
			t.Fatal("account existence exposed", e)
		}
	}
	if _, e = read(query); !errors.As(e, &fault) || fault.Status != 404 {
		t.Fatal("hidden historical row leaked", e)
	}
	if _, e = read(p.AssessmentQuery{Assignment: person.main, Month: in.Month}); !errors.As(e, &fault) || fault.Status != 404 {
		t.Fatal("missing housing shrank full set", e)
	}
	social, e := read(p.AssessmentQuery{Account: c.accounts["social"].ID, Person: person.person, Month: in.Month})
	must(t, e)
	if social.Revision != "" || len(social.Items) != 4 {
		t.Fatal("wrong social account projection")
	}
	t.Logf("replay=%s full=%s basic=%s missing housing denied, social count=4", in.RequestID, full, basicHousing)
	// Social for one person plus housing for another must not short-circuit
	// the authorized list. A grant on people does not include account labels.
	firstIssue(m, subject, firstRole(other, "contribution.read", "contributionBasis", ""), nil)
	for _, labels := range []bool{false, true} {
		actions := []string{"contribution.read"}
		if labels {
			actions = append(actions, "contribution.setup.read")
		}
		must(t, with(actions, func(ctx context.Context, g a.Guard) error {
			q := p.Browse{Purpose: "account", BusinessAt: day, Person: person.person, Page: 1}
			got, err := c.s.Choices(ctx, g, q)
			if err != nil {
				return err
			}
			if len(got.Items) != 1 || got.Items[0].ID != c.accounts["social"].ID || (got.Items[0].Code != "") != labels || (got.Items[0].Label != "") != labels {
				t.Fatal("account projection or paired scopes")
			}
			q.Search = "SH-social"
			got, err = c.s.Choices(ctx, g, q)
			if err == nil && (len(got.Items) == 1) != labels {
				t.Fatal("private label search")
			}
			return err
		}))
	}
	// Verify each commit order with a real administrator issuing a grant.
	// These accounts have no personal records and belong to disjoint months.
	recipient := m.create("other-clerk", m.instance, f.NewID())
	root := a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value, CSRF: m.root.csrf, Write: true}
	for i, eraseFirst := range []bool{true, false} {
		func() {
			ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
			defer cancel()
			months := []string{"2025-09-01", "2025-10-01", "2025-11-01"}
			span := f.Period{From: months[i], Until: months[i+1]}
			acct := save(setupActions, "account", p.SourceValue{Period: span, Authority: c.entity, Account: &p.AccountInput{Employer: c.entity, Region: "SH", Scheme: "social", Code: "TEST-" + span.From, Name: "首授锁验证", Unit: new(20)}})
			target := a.Definition{TargetKind: "contribution_account", TargetID: acct.ID, StatutoryAt: a.OptionalText(span.From), StatutoryPersonID: a.OptionalText(person.person)}
			role := m.cmd(m.root, firstRole(target, "contribution.read", "contributionBasis", ""), 200)["target"].(string)
			issue := a.ManagementCommand{Instance: m.instance, Operation: "grant.issue", Subject: recipient, Role: role, ConfigID: role, Source: "duty", Request: f.NewID()}
			erase := p.SourceCommand{ID: acct.ID, Expected: acct.Revision, RequestID: f.NewID(), Action: "delete"}
			selected := make(chan int, 1)
			release := make(chan struct{})
			directory := auth.StatutoryTargets
			defer func() { auth.StatutoryTargets = directory }()
			var once sync.Once
			if !eraseFirst {
				auth.StatutoryTargets = func(bind context.Context, kind string, ids []string, period f.Period) ([]a.Target, error) {
					rows, err := directory(bind, kind, ids, period)
					if err != nil || !slices.Contains(ids, acct.ID) {
						return rows, err
					}
					once.Do(func() {
						tx, e := dbtx.Require(bind)
						if e != nil {
							err = e
							return
						}
						var pid int
						if err = tx.QueryRow(bind, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
							return
						}
						selected <- pid
						select {
						case <-release:
						case <-ctx.Done():
							err = ctx.Err()
						}
					})
					return rows, err
				}
			}
			startIssue := func() <-chan error {
				done := make(chan error, 1)
				go func() { _, err := auth.Manage(ctx, root, issue); done <- err }()
				return done
			}
			if eraseFirst {
				tx, err := auth.Pool.Begin(ctx)
				must(t, err)
				defer tx.Rollback(m.ctx)
				guard, err := auth.StatutoryGuard(ctx, tx, credentials, setupActions)
				must(t, err)
				_, err = c.s.Maintain(guard.Bind(dbtx.With(ctx, tx)), guard, "account", erase)
				must(t, err)
				var pid int
				must(t, tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid))
				done := startIssue()
				waiting(pid)
				must(t, guard.ValidateUse())
				must(t, tx.Commit(ctx))
				err = <-done
				if !errors.As(err, &fault) || fault.Status != 403 {
					t.Fatal("first grant ignored deletion", err)
				}
			} else {
				done := startIssue()
				select {
				case pid := <-selected:
					deleted := make(chan error, 1)
					go func() {
						deleted <- with(setupActions, func(ctx context.Context, g a.Guard) error { _, e := c.s.Maintain(ctx, g, "account", erase); return e })
					}()
					waiting(pid)
					close(release)
					must(t, <-done)
					must(t, <-deleted)
				case e := <-done:
					t.Fatal("issue did not validate selected account", e)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			t.Logf("grant request=%s account=%s deletedBeforeIssue=%t", issue.Request, acct.ID, eraseFirst)
		}()
	}

	firstRevoke(m, subject, setupWrite)
	testEmployerSelection135(t, c, m, subject, setupRead, with)

}

// After revoking the employer's write privilege, the clerk can still
// select it for a separately authorized contribution principal.
func testEmployerSelection135(t *testing.T, c *contributionCase, m *managementFixture, subject, employerRead string, with func([]string, func(context.Context, a.Guard) error) error) {
	type M = map[string]any
	const day = "2025-07-01"
	actions := []string{"contribution.setup.read", "contribution.setup"}
	createEntity := func(code string, roles ...string) (string, string) {
		entity := c.h.create(code, "CN", "legal_person")["id"].(string)
		path := "/api/v1/legal-entities/" + entity + "/purposes"
		version := ""
		for _, role := range roles {
			c.h.b.call("POST", path, M{"expectedVersion": version, "row": M{"id": f.NewID(), "role": role, "kind": "declaration", "basis": "合成独立选择", "from": "2024-01-01"}}, f.NewID(), 200)
			version = c.h.b.call("GET", path, nil, "", 200)["version"].(string)
		}
		return entity, version
	}
	authority, version := createEntity("R321A", "contribution")
	onlyEmployer, onlyEmployerVersion := createEntity("R321C", "employer")
	other, otherVersion := createEntity("R321D", "employer", "contribution")
	scope := a.Definition{TargetKind: "contribution_principal", TargetID: authority, StatutoryAt: day}
	firstIssue(m, subject, firstRole(scope, "contribution.setup.read", "contributionSetup", ""), nil)
	writer := firstIssue(m, subject, firstRole(scope, "contribution.setup", "", "contributionSetup"), nil)
	var employerVersion string
	choices := func(ctx context.Context, g a.Guard) error {
		principals, e := c.s.Choices(ctx, g, p.Browse{Purpose: "principal", BusinessAt: day, Page: 1})
		if e != nil {
			return e
		}
		if len(principals.Items) != 2 {
			t.Fatal("wrong principal set")
		}
		for _, v := range principals.Items {
			if v.Label != "" || v.Code != "" || v.Capabilities["create"].Allowed != (v.ID == authority) {
				t.Fatal("wrong principal rights")
			}
		}
		employers, e := c.s.Choices(ctx, g, p.Browse{Purpose: "employer", BusinessAt: day, Page: 1})
		if e != nil {
			return e
		}
		if len(employers.Items) != 1 || employers.Items[0].ID != c.entity || employers.Items[0].Label != "" {
			t.Fatal("employer must be separately authorized and declared")
		}
		employerVersion = employers.Items[0].SourceVersion
		return nil
	}
	// The old provider cannot prove why the declaration is unavailable.
	// Check both the unclassified response and a positive classification
	// limited to the known single-role fixture.
	if c.s.PurposeInapplicable == nil {
		err := with(actions, func(ctx context.Context, g a.Guard) error {
			page, e := c.s.Choices(ctx, g, p.Browse{Purpose: "employer", BusinessAt: day, Page: 1})
			if len(page.Items) != 0 || page.Page != 0 || page.HasMore {
				t.Fatal("partial employers")
			}
			return e
		})
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" {
			t.Fatal("unclassified employer", err)
		}
		prior := c.s.Principal
		inapplicable := errors.New("fixture: A is not an employer")
		c.s.Principal = func(ctx context.Context, g a.Guard, id string, q org.PurposeCheck) ([]org.LegalAdoption, error) {
			if id == authority && q.Role == "employer" {
				return nil, inapplicable
			}
			return prior(ctx, g, id, q)
		}
		c.s.PurposeInapplicable = func(err error) bool { return err == inapplicable }
		must(t, with(actions, choices))
		c.s.Principal, c.s.PurposeInapplicable = prior, nil
	} else {
		must(t, with(actions, choices))
	}
	command := func(employer, source string) p.SourceCommand {
		return p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: p.SourceValue{Authority: authority, PurposeVersion: version, Period: f.Period{From: day, Until: "2025-09-01"}, Account: &p.AccountInput{Employer: employer, EmployerPurposeVersion: source, Region: "SH", Scheme: "social", Unit: new(20), Code: "A-B", Name: "异号受托账户"}}}
	}
	var saved p.Source
	submit := func(in p.SourceCommand) error {
		return with(actions, func(ctx context.Context, g a.Guard) error {
			var e error
			saved, e = c.s.Maintain(ctx, g, "account", in)
			return e
		})
	}
	deny := func(in p.SourceCommand) {
		before := m.scalar("SELECT count(*) FROM contribution.source_record")
		err := submit(in)
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status < 400 || fault.Status >= 500 {
			t.Fatal("expected role rejection", err)
		}
		if before != m.scalar("SELECT count(*) FROM contribution.source_record") || m.scalar("SELECT count(*) FROM contribution.command_receipt WHERE request_id=$1", in.RequestID) != 0 {
			t.Fatal("rejected source committed")
		}
	}
	deny(command(authority, version))
	deny(command(onlyEmployer, onlyEmployerVersion))
	deny(command(other, otherVersion))
	deny(command(c.entity, version))
	deny(command(c.entity, f.NewID()))
	in := command(c.entity, employerVersion)
	// Change only the legal entity record. The selected declaration is still
	// valid. The new account must record the currently locked entity version.
	detail := c.h.detail(authority, "")
	c.h.correct(detail, M{"name": "合成参缴责任主体A"}, nil, 200)
	actual := c.h.detail(authority, "")["headSourceVersion"].(string)
	must(t, submit(in))
	first := saved
	if first.PurposeVersion != version || first.Account.EmployerPurposeVersion != employerVersion || first.Account.Employer != c.entity ||
		m.scalar("SELECT count(DISTINCT purpose_role) FROM contribution.source_purpose_use WHERE revision=$1", first.Revision) != 2 ||
		m.scalar("SELECT count(*) FROM contribution.source_purpose_use WHERE revision=$1 AND purpose_role='contribution' AND entity_version=$2", first.Revision, actual) != 1 {
		t.Fatal("lost independent configuration sources")
	}
	read := func() error {
		return with(actions, func(ctx context.Context, g a.Guard) error {
			row, e := c.s.Source(ctx, g, "account", first.ID, first.Revision)
			if e == nil && (row.PurposeVersion != version || row.Account.EmployerPurposeVersion != employerVersion) {
				t.Fatal("history rebound")
			}
			return e
		})
	}
	receipt := func() error {
		return with(actions, func(ctx context.Context, g a.Guard) error { _, e := c.s.CommandReceipt(ctx, g, in.RequestID); return e })
	}
	must(t, submit(in))
	if saved.Revision != first.Revision {
		t.Fatal("duplicate configuration")
	}
	must(t, receipt())
	expect := func(err error, status int) {
		t.Helper()
		var failure *f.Fault
		if !errors.As(err, &failure) || failure.Status != status {
			t.Fatalf("wanted %d, got %v", status, err)
		}
	}
	who := c.people[0].person
	pair := a.Definition{TargetKind: "contribution_account", TargetID: first.ID, StatutoryAt: day, StatutoryPersonID: a.OptionalText(who)}
	firstIssue(m, subject, firstRole(pair, "contribution.read", "contributionBasis", ""), nil)
	checkLabels := func(visible bool) {
		t.Helper()
		must(t, with([]string{"contribution.read", "contribution.setup.read"}, func(ctx context.Context, g a.Guard) error {
			browse := p.Browse{Account: first.ID, Person: who, BusinessAt: day, Purpose: "person", Page: 1}
			rows, e := c.s.Choices(ctx, g, browse)
			if e != nil {
				return e
			}
			if len(rows.Items) != 1 || rows.Items[0].Person != who {
				t.Fatal("wrong employer's person")
			}
			browse.Purpose = "account"
			rows, e = c.s.Choices(ctx, g, browse)
			if e != nil {
				return e
			}
			if len(rows.Items) != 1 || (rows.Items[0].Code != "") != visible || (rows.Items[0].Label != "") != visible {
				t.Fatal("wrong dual-account label access")
			}
			browse.Search = "异号受托账户"
			rows, e = c.s.Choices(ctx, g, browse)
			if e == nil && (len(rows.Items) == 1) != visible {
				t.Fatal("revoked label search")
			}
			return e
		}))
	}
	checkLabels(true)
	remove := p.SourceCommand{RequestID: f.NewID(), Action: "delete", ID: first.ID, Expected: first.Revision}
	firstRevoke(m, subject, writer)
	must(t, read())
	expect(submit(remove), 403)
	expect(receipt(), 404)
	expect(submit(in), 404)
	// Restoring the operation alone cannot compensate for a missing read.
	firstIssue(m, subject, firstRole(scope, "contribution.setup", "", "contributionSetup"), nil)
	must(t, receipt())
	firstRevoke(m, subject, employerRead)
	checkLabels(false)
	expect(read(), 404)
	expect(submit(remove), 404)
	expect(receipt(), 404)
	expect(submit(in), 404)
	t.Logf("dual principal=%s employer=%s account=%s revision=%s request=%s", authority, c.entity, first.ID, first.Revision, in.RequestID)
}
