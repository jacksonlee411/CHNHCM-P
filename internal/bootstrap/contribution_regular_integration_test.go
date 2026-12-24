//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/infra/postgres"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5/pgconn"
)

// Only the M02 and X03 decisions are simulated here. People, primary and
// additional employment, source revisions, authorizations' inputs, ledger,
// rollbacks, concurrency and upgrade storage use a fresh real database.
type contributionGuard struct {
	access.Guard
	readers            []access.Grant
	user               access.Principal
	hidden, noEmployer string
	blockedRevision    string
	blockedErr         error
	injected           error
}

func (g *contributionGuard) Grants() []access.Grant      { return g.readers }
func (g *contributionGuard) UseError() error             { return nil }
func (g *contributionGuard) Principal() access.Principal { return g.user }
func (g *contributionGuard) ValidateUse() error          { return nil }
func (g *contributionGuard) Decide(_ context.Context, in access.Intent) (access.Decision, error) {
	if g.injected != nil {
		return access.Decision{}, g.injected
	}
	if in.Statutory == nil || in.Statutory.ScopeID == g.hidden {
		return access.Decision{}, nil
	}
	if g.blockedRevision != "" && in.Statutory.Revision == g.blockedRevision &&
		(in.Action == "contribution.determine" || in.Action == "contribution.reassess" || in.Action == "contribution.enroll") {
		return access.Decision{}, g.blockedErr
	}
	fields := []string{"contributionBasis", "contributionSetup"}
	if in.Statutory.ScopeID != g.noEmployer {
		fields = append(fields, "contributionEmployerAmount")
	}
	return access.Decision{Allowed: true, ReadFields: fields, WriteFields: in.Fields}, nil
}

// Count the real decisions on this receipt, then expire the guard at the
// final decision without assuming a fixed number of accounts or checks.
type receiptWindow135 struct {
	*contributionGuard
	decisions int
	expireAt  int
	cause     error
}

func (g *receiptWindow135) Decide(ctx context.Context, in access.Intent) (access.Decision, error) {
	g.decisions++
	return g.contributionGuard.Decide(ctx, in)
}
func (g *receiptWindow135) ValidateUse() error {
	if g.expireAt > 0 && g.decisions >= g.expireAt {
		return g.cause
	}
	return g.contributionGuard.ValidateUse()
}

type contributor struct {
	person, main, source string
	jobs                 []string
	regs                 []p.Source
	original             map[string]p.QuoteResult
	results              map[string]p.AllocationResult
}
type contributionCase struct {
	job, department    string
	assessments        []p.Receipt
	bu                 string
	t                  *testing.T
	h                  *legal206
	s                  *contrib.Store
	g                  *contributionGuard
	entity             string
	people             []*contributor
	policies, accounts map[string]p.Source
}

func (c *contributionCase) tx(fn func(context.Context) error) error {
	db := c.h.f
	tx, e := db.runtime.Pool.Begin(db.ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(db.ctx)
	if e = fn(dbtx.With(db.ctx, tx)); e != nil {
		return e
	}
	return tx.Commit(db.ctx)
}
func (c *contributionCase) run(fn func(context.Context) error) { c.t.Helper(); must(c.t, c.tx(fn)) }
func (c *contributionCase) refused(fn func(context.Context) error) {
	c.t.Helper()
	var fault *f.Fault
	if e := c.tx(fn); !errors.As(e, &fault) || fault.Status < 400 || fault.Status >= 500 {
		c.t.Fatalf("expected controlled rejection, got %v", e)
	}
}

func newContributionCase(t *testing.T) *contributionCase {
	t.Helper()
	return newContributionAt135(t, "2025-07-01")
}
func newContributionAt135(t *testing.T, secondaryFrom string) *contributionCase {
	t.Helper()
	type M = map[string]any
	h := legalSetup206(t)
	b := h.b
	db := h.f
	id := f.NewID
	entry := "2024-01-01"
	init := bootstrap.InitInput{Instance: db.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: db.password, PersonnelProfile: "registrar", PersonalProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: entry}}
	must(t, bootstrap.Initialize(db.ctx, db.admin, init))
	entity := h.create("SH321", "CN", "legal_person")["id"].(string)
	url := "/api/v1/legal-entities/" + entity + "/purposes"
	b.call("POST", url, M{"expectedVersion": "", "row": M{"id": id(), "role": "employer", "kind": "declaration", "basis": "合成雇主", "from": entry}}, id(), 200)
	employer := b.call("GET", url, nil, "", 200)
	b.call("POST", url, M{"expectedVersion": employer["version"], "row": M{"id": id(), "role": "contribution", "kind": "declaration", "basis": "合成参缴主体", "from": entry}}, id(), 200)
	bu := b.call("POST", "/api/v1/business-units", createBody("SH321", entry), id(), 201)["buId"].(string)
	body := departmentCreateBody("SH321", bu)
	body["effectiveDate"] = entry
	dep := b.call("POST", "/api/v1/departments", body, id(), 201)["departmentId"].(string)
	roster := staffing307{t, db, b}
	family := roster.create("jobfamily", "FH321", "")["id"].(string)
	job := roster.create("job", "J321", family)["id"].(string)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": "", "row": M{"id": id(), "category": "Employee", "purpose": "hire", "mode": "JobOnly", "from": entry}}, id(), 200)
	policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": policies["version"], "row": M{"id": id(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": secondaryFrom}}, id(), 200)
	g := &contributionGuard{user: access.Principal{ID: b.subject, InstanceID: db.instance, Login: "admin"}}
	enterprise := id()
	purpose := org.LegalAdoption{EntityVersion: id(), EntityRevision: id(), PurposeVersion: id(), Declaration: id(), Bindings: []string{}}
	s := &contrib.Store{Instance: db.instance, Posts: &staff.Store{Instance: db.instance}, People: person.StatutoryIdentities{Instance: db.instance},
		EnterpriseID: func(context.Context) (string, error) { return enterprise, nil },
		Purpose: func(_ context.Context, _ access.Guard, who string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
			if who != entity || in.Role != "contribution" {
				return nil, errors.New("wrong principal")
			}
			out := purpose
			out.Period = in.Period
			return []org.LegalAdoption{out}, nil
		}}
	s.Principal = func(_ context.Context, _ access.Guard, who string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
		if who != entity || in.Role != "contribution" && in.Role != "employer" || in.BU != "" || in.Location != "" {
			return nil, errors.New("wrong configuration purpose")
		}
		out := purpose
		out.Period = in.Period
		return []org.LegalAdoption{out}, nil
	}
	c := &contributionCase{job: job, department: dep, bu: bu, t: t, h: h, s: s.WithGuard(g), g: g, entity: entity, policies: map[string]p.Source{}, accounts: map[string]p.Source{}}
	for i, code := range []string{"P1", "P2"} {
		v := &contributor{original: map[string]p.QuoteResult{}, results: map[string]p.AllocationResult{}}
		v.person = b.call("POST", "/api/v1/persons", M{"submissionId": id(), "name": "参缴合成" + code, "primaryDocument": M{"kind": "passport", "number": "TEST-SH321-" + code}}, "", 200)["id"].(string)
		hire := b.call("POST", "/api/v1/hires", M{"person": v.person, "employer": entity, "bu": bu, "department": dep, "job": job, "arrival": entry, "notice": "原单位持续任职"}, id(), 200)
		v.main = hire["assignment"].(string)
		v.jobs = []string{v.main}
		if i == 0 {
			base := "/api/v1/assignments/" + v.main
			head := b.call("GET", base+"?businessAt=2025-07-01", nil, "", 200)
			second := b.call("POST", base+"/additional-assignments", M{"expectedSourceVersion": head["sourceVersion"], "from": secondaryFrom, "parallel": false, "bu": bu, "job": job, "department": dep, "notice": "甲同单位兼岗"}, id(), 200)
			v.jobs = append(v.jobs, second["assignment"].(string))
		}
		c.run(func(ctx context.Context) error {
			posts, e := s.Posts.StatutoryPeriods(ctx, v.person, f.Period{From: "2025-07-01", Until: "2025-09-01"})
			if e != nil {
				return e
			}
			if len(posts) != len(v.jobs) {
				t.Fatal("missing active assignment")
			}
			for _, post := range posts {
				if post.Assignment == v.main {
					v.source = post.Source
				}
			}
			who, e := s.People.StatutoryPerson(ctx, v.person)
			if e == nil && (who.ID != v.person || v.source == "") {
				t.Fatal("wrong retained identity")
			}
			return e
		})
		c.people = append(c.people, v)
		t.Logf("instance=%s alias=%s person=%s assignments=%v", db.instance, code, v.person, v.jobs)
	}
	return c
}
func (c *contributionCase) save(kind string, value p.SourceValue, prev p.Source) p.Source {
	c.t.Helper()
	if kind == "account" || kind == "policy" {
		c.run(func(ctx context.Context) error {
			refs, e := c.s.Principal(ctx, c.g, c.entity, org.PurposeCheck{Role: "contribution", Period: value.Period})
			if e == nil {
				value.PurposeVersion = refs[0].PurposeVersion
				if value.Account != nil {
					uses, err := c.s.Principal(ctx, c.g, value.Account.Employer, org.PurposeCheck{Role: "employer", Period: value.Period})
					if err != nil {
						return err
					}
					value.Account.EmployerPurposeVersion = uses[0].PurposeVersion
				}
			}
			return e
		})
	}
	cmd := p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: value}
	if kind == "enrollment" && prev.ID == "" && value.Enrollment.Kind == "pension" {
		wrong := cmd
		borrowed := *value.Enrollment
		borrowed.IncomeSource = f.NewID()
		wrong.Enrollment = &borrowed
		c.refused(func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, kind, wrong); return e })
	}
	if prev.ID != "" {
		cmd.ID, cmd.Expected, cmd.Action = prev.ID, prev.Revision, "correct"
	}
	if kind == "proof" || kind == "enrollment" {
		id := ""
		if kind == "proof" {
			for _, v := range c.people {
				for _, reg := range v.regs {
					if reg.ID == cmd.Proof.Enrollment {
						id = v.person
					}
				}
			}
		} else {
			id = cmd.Enrollment.Person
		}
		if id != "" {
			c.failVersion135(id, 3, func(ctx context.Context, s *contrib.Store) bool {
				got, e := s.Maintain(ctx, c.g, kind, cmd)
				var fault *f.Fault
				return errors.As(e, &fault) && fault.Code == "CONTRIBUTION_VERIFICATION" && reflect.ValueOf(got).IsZero()
			})
		}
	}
	var result p.Source
	c.run(func(ctx context.Context) error { var e error; result, e = c.s.Maintain(ctx, c.g, kind, cmd); return e })
	c.run(func(ctx context.Context) error {
		receipt, e := c.s.CommandReceipt(ctx, c.g, cmd.RequestID)
		if e != nil {
			return e
		}
		if receipt.Month != "" || receipt.Original.ID != result.ID || receipt.Original.Revision != result.Revision {
			c.t.Fatal("wrong receipt")
		}
		again, e := c.s.Maintain(ctx, c.g, kind, cmd)
		if e == nil && !reflect.DeepEqual(result, again) {
			c.t.Fatal("changed replay")
		}
		return e
	})
	if kind == "proof" || kind == "enrollment" && cmd.Action == "create" && cmd.Enrollment.Kind == "pension" {
		c.verifySourceRetry(kind, cmd)
	}
	return result
}
func (c *contributionCase) setup(revised bool) {
	period := f.Period{From: "2025-07-01", Until: "2025-09-01"}
	if !revised {
		for _, scheme := range []string{"social", "housing"} {
			rate := 20
			if scheme == "housing" {
				rate = 500
			}
			c.accounts[scheme] = c.save("account", p.SourceValue{Period: period, Authority: c.entity, Account: &p.AccountInput{Employer: c.entity, Region: "SH", Scheme: scheme, Code: "SH-" + scheme, Name: "上海合成账户", Unit: &rate}}, p.Source{})
		}
		c.g.readers = sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}.Grants()
	}
	for _, item := range []struct {
		kind               string
		employee, employer int
	}{{"pension", 800, 1600}, {"medical", 200, 900}, {"unemployment", 50, 50}, {"injury", 0, 20}, {"housing", 500, 500}} {
		lower, upper, day := int64(738400), int64(3692100), "2024-07-31"
		if revised {
			lower, upper, day = 746000, 3730200, "2025-09-18"
		}
		scheme := "social"
		if item.kind == "housing" {
			scheme = "housing"
			lower = 269000
			if !revised {
				day = "2025-07-04"
			}
		}
		account := c.accounts[scheme]
		c.policies[item.kind] = c.save("policy", p.SourceValue{Authority: c.entity, Period: period, Policy: &p.PolicyInput{Kind: item.kind, Region: "SH", Published: day, Reference: "413 上海缴费政策 " + day, Lower: &lower, Upper: &upper, Employee: &item.employee, Employer: &item.employer}}, c.policies[item.kind])
		if revised {
			if item.kind != "injury" && item.kind != "housing" {
				person := c.people[1]
				in := p.DetermineRequest{Assignment: person.main, Month: "2025-07", Expected: person.original["2025-07"].Obligation.Revision, RequestID: f.NewID()}
				for _, reg := range person.regs {
					in.Enrollments = append(in.Enrollments, reg.Revision)
				}
				c.refused(func(ctx context.Context) error { _, e := c.s.Determine(ctx, c.g, in); return e })
			}
			continue
		}
		for i, v := range c.people {
			declared := []int64{1000000, 740000}[i]
			reg := c.save("enrollment", p.SourceValue{Authority: c.entity, Period: period, Enrollment: &p.EnrollmentInput{Account: account.ID, AccountVersion: account.Revision, Person: v.person, Assignment: v.main, AssignmentSource: v.source, Kind: item.kind, Eligibility: "enrolled", IncomeYear: 2024, Declared: &declared}}, p.Source{})
			if reg.Enrollment.IncomeSource != reg.Revision {
				c.t.Fatal("missing accepted income source")
			}
			v.regs = append(v.regs, reg)
		}
	}
}
func (c *contributionCase) counts() [5]int {
	count := c.h.f.scalar
	return [5]int{
		count("SELECT count(*) FROM contribution.obligation"),
		count("SELECT count(*) FROM contribution.obligation_line"),
		count("SELECT count(*) FROM contribution.command_receipt"),
		count("SELECT count(*) FROM contribution.collection"),
		count("SELECT count(*) FROM contribution.settlement_outbox"),
	}
}

func (c *contributionCase) determine(v *contributor, month, previous string) p.ContributionView {
	c.t.Helper()
	in := p.DetermineRequest{Assignment: v.main, Month: month, Expected: previous, RequestID: f.NewID()}
	for _, r := range v.regs {
		in.Enrollments = append(in.Enrollments, r.Revision)
	}
	run := func(ctx context.Context) error { _, e := c.s.Determine(ctx, c.g, in); return e }
	if previous == "" {
		c.g.hidden = c.accounts["housing"].ID
		c.refused(run)
		c.g.hidden = ""
		c.g.noEmployer = c.accounts["housing"].ID
		c.refused(run)
		c.g.noEmployer = ""
	}
	var saved p.ContributionView
	c.run(func(ctx context.Context) error { var e error; saved, e = c.s.Determine(ctx, c.g, in); return e })
	c.run(func(ctx context.Context) error {
		r, e := c.s.CommandReceipt(ctx, c.g, in.RequestID)
		if e != nil {
			return e
		}
		if r.Month != month || r.Original.Revision != saved.Revision || r.Original.ID != v.main {
			c.t.Fatal("wrong determination receipt")
		}
		c.assessments = append(c.assessments, r)
		again, e := c.s.Determine(ctx, c.g, in)
		if e == nil && !reflect.DeepEqual(again, saved) {
			c.t.Fatal("unexpected replay")
		}
		return e
	})
	if previous == "" && month == "2025-07" && v == c.people[0] {
		c.verifyReadFailures(in, v.person)
	}
	for _, code := range []string{"40001", "40P01"} {
		cause := &pgconn.PgError{Code: code}
		c.g.injected = cause
		err := c.tx(run)
		c.g.injected = nil
		if !errors.Is(err, cause) {
			c.t.Fatal("transaction error masked", err)
		}
	}
	c.run(run)
	c.g.noEmployer = c.accounts["social"].ID
	c.refused(run)
	c.refused(func(ctx context.Context) error { _, e := c.s.CommandReceipt(ctx, c.g, in.RequestID); return e })
	c.g.noEmployer = ""
	// A clerk may read the monthly result but lose the action on one
	// longer registration, or on a line of the original assessment.
	checkDenied := func(rev string, checkCapability bool) {
		c.t.Helper()
		before := c.counts()
		c.g.blockedRevision = rev
		defer func() { c.g.blockedRevision = "" }()
		for _, call := range []func(context.Context) error{run, func(ctx context.Context) error {
			r, e := c.s.CommandReceipt(ctx, c.g, in.RequestID)
			if r != (p.Receipt{}) {
				c.t.Fatal("restricted receipt", r)
			}
			return e
		}} {
			var fault *f.Fault
			err := c.tx(call)
			if after := c.counts(); before != after || !errors.As(err, &fault) || fault.Status != 404 {
				c.t.Fatal("original scope bypassed", err, in.RequestID, saved.Revision, before, after)
			}
		}
		fresh := in
		fresh.RequestID = f.NewID()
		c.refused(func(ctx context.Context) error { _, err := c.s.Determine(ctx, c.g, fresh); return err })
		if c.counts() != before {
			c.t.Fatal("new request bypassed original scope")
		}
		c.run(func(ctx context.Context) error {
			view, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month, Revision: saved.Revision})
			if e == nil && (view.Revision != saved.Revision || checkCapability && view.Capabilities["reassess"].Allowed) {
				c.t.Fatal("wrong reassessment capability")
			}
			return e
		})
	}
	checkDenied(v.regs[0].Revision, true)
	if previous != "" {
		checkDenied(saved.Items[0].Previous, false)
	}
	c.run(run)
	old := in.Month
	in.Month = "2025-09"
	c.refused(run)
	in.Month = old
	in.RequestID = f.NewID()
	c.refused(run)
	if len(saved.Items) != 5 {
		c.t.Fatal("missing item")
	}
	return saved
}
func (c *contributionCase) quote(v *contributor, month string) p.QuoteResult {
	c.t.Helper()
	in := p.QuoteRequest{Person: v.person, Month: month, Purpose: "payroll", Assignments: v.jobs}
	var q p.QuoteResult
	load := func(ctx context.Context) error { var e error; q, e = c.s.Quote(ctx, in); return e }
	if len(v.jobs) > 1 {
		in.Assignments = v.jobs[:1]
		c.refused(load)
		in.Assignments = v.jobs
	}
	c.run(load)
	return q
}
func (c *contributionCase) evidence(v *contributor, month, kind string, cents int64, prior p.Source) p.Source {
	c.t.Helper()
	var enrollment p.Source
	for _, r := range v.regs {
		if r.Enrollment.Kind == kind {
			enrollment = r
		}
	}
	until := map[string]string{"2025-07": "2025-08-01", "2025-08": "2025-09-01"}[month]
	row := &p.ProofInput{Enrollment: enrollment.ID, EnrollmentVersion: enrollment.Revision, Origin: "synthetic", Event: f.NewID(), Line: kind, Version: f.NewID(), Status: "paid", BusinessDay: month + "-23", Amount: &cents}
	if prior.Proof != nil {
		row.Event = prior.Proof.Event
	}
	if cents == 0 {
		row.Status = "unpaid"
	}
	return c.save("proof", p.SourceValue{Period: f.Period{From: month + "-01", Until: until}, Authority: c.entity, Proof: row}, prior)
}
func apply135(q p.QuoteResult) p.ApplyRequest {
	return p.ApplyRequest{Quote: q, Result: f.NewID(), Proposal: f.NewID(), ProposalVersion: f.NewID(), Assignment: q.Obligation.Assignment, PayLine: f.NewID(), MonthCents: q.Obligation.AmountCents, DeltaCents: q.Obligation.AmountCents}
}
func (c *contributionCase) collect(v *contributor, month string, q p.QuoteResult, previous ...string) p.AllocationResult {
	c.t.Helper()
	in := apply135(q)
	if len(previous) != 0 {
		in.Previous = previous[0]
	}
	if len(previous) == 0 {
		c.failVersion135(v.person, 4, func(ctx context.Context, s *contrib.Store) bool {
			got, e := s.ReserveAndApply(ctx, in)
			var fault *f.Fault
			return errors.As(e, &fault) && fault.Code == "CONTRIBUTION_VERIFICATION" && reflect.ValueOf(got).IsZero()
		})
	}
	save := func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, in); return e }
	// An interrupted caller after the outbox insert must leave no movement.
	stop := errors.New("consumer rollback")
	if e := c.tx(func(ctx context.Context) error {
		if e := save(ctx); e != nil {
			return e
		}
		return stop
	}); e != stop {
		c.t.Fatal(e)
	}
	if !reflect.DeepEqual(c.quote(v, month), q) {
		c.t.Fatal("balance changed after rollback")
	}
	if c.h.f.scalar("SELECT count(*) FROM contribution.settlement_outbox WHERE result_id=$1", in.Result) != 0 {
		c.t.Fatal("outbox survived rollback")
	}
	wrong := in
	wrong.Assignment = f.NewID()
	c.refused(func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, wrong); return e })
	type response struct {
		result p.AllocationResult
		err    error
	}
	done := make(chan response, 2)
	for range 2 {
		cmd := in
		cmd.Result = f.NewID()
		go func() {
			var actual p.AllocationResult
			err := c.tx(func(ctx context.Context) error { var e error; actual, e = c.s.ReserveAndApply(ctx, cmd); return e })
			done <- response{actual, err}
		}()
	}
	var saved p.AllocationResult
	for range 2 {
		r := <-done
		if r.err == nil {
			if saved.Result != "" {
				c.t.Fatal("duplicate deduction")
			}
			saved = r.result
			continue
		}
		var fault *f.Fault
		if !errors.As(r.err, &fault) || fault.Status != 409 {
			c.t.Fatal(r.err)
		}
	}
	if len(saved.Lines) != 4 || saved.DeltaCents != q.Obligation.AmountCents {
		c.t.Fatal("wrong payroll movements")
	}
	c.refused(save)
	c.run(func(ctx context.Context) error {
		original, e := c.s.Adoption(ctx, saved.Result)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(saved, original) {
			c.t.Fatal("adoption mismatch")
		}
		return c.s.CheckAdoption(ctx, saved.Result)
	})
	return saved
}
func (c *contributionCase) carry(v *contributor, month string, prev p.AllocationResult) {
	c.t.Helper()
	in := apply135(c.quote(v, month))
	in.DeltaCents = 0
	in.Previous = prev.Result
	save := func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, in); return e }
	c.refused(save)
	for _, l := range prev.Lines {
		in.Prior = append(in.Prior, l.ID)
	}
	c.run(save)
	c.run(func(ctx context.Context) error {
		current, e := c.s.Adoption(ctx, in.Result)
		if e != nil {
			return e
		}
		if len(current.Lines) != 4 || current.DeltaCents != 0 || current.MonthCents != 155000 {
			c.t.Fatal("wrong successor")
		}
		for i, l := range current.Lines {
			if !l.Carried || l.ID != in.Prior[i] {
				c.t.Fatal("lost carried allocation")
			}
		}
		if e = c.s.CheckAdoption(ctx, prev.Result); e != nil {
			return e
		}
		return c.s.CheckAdoption(ctx, in.Result)
	})
	reverse := p.ReverseRequest{Person: v.person, Month: month, Original: prev.Result, Result: f.NewID(), Revision: prev.Quote.Obligation.Revision, DeltaCents: -prev.DeltaCents, Lines: prev.Lines}
	c.refused(func(ctx context.Context) error { _, err := c.s.Reverse(ctx, reverse); return err })
	c.t.Logf("R08A=%s carried=%v", in.Result, in.Prior)
}
func TestContributionRegular135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	for _, month := range []string{"2025-07", "2025-08"} {
		for i, v := range c.people {
			first := c.determine(v, month, "")
			q := c.quote(v, month)
			if q.Obligation.AmountCents != []int64{155000, 114700}[i] || q.Obligation.EmployerCents != []int64{307000, 227180}[i] || q.Obligation.Revision != first.Revision {
				t.Fatal("wrong totals")
			}
			v.original[month] = q
			pending := apply135(q)
			c.refused(func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, pending); return e })
			var pension p.Source
			for _, l := range q.Lines {
				if l.Kind == "injury" {
					if l.Proof.Status != "not_due" || l.EmployeeCents != 0 {
						t.Fatal("injury wrongly charged")
					}
					continue
				}
				if l.Proof.Status != "unknown" {
					t.Fatal("missing proof treated as known")
				}
				amount := l.EmployeeCents
				if i == 0 && month == "2025-07" {
					amount = 0
				}
				proof := c.evidence(v, month, l.Kind, amount, p.Source{})
				if l.Kind == "pension" {
					pension = proof
					for _, day := range []string{"1900-01-01", "9999-12-31", "2025-09-01"} {
						bad := proof.SourceValue
						row := *bad.Proof
						row.BusinessDay, row.Version = day, f.NewID()
						bad.Proof = &row
						c.refused(func(ctx context.Context) error {
							_, err := c.s.Maintain(ctx, c.g, "proof", p.SourceCommand{RequestID: f.NewID(), ID: proof.ID, Expected: proof.Revision, Action: "correct", SourceValue: bad})
							return err
						})
					}
				}
			}
			if i == 0 && month == "2025-07" {
				unpaid := c.quote(v, month)
				c.run(func(ctx context.Context) error {
					tax, err := c.s.Quote(ctx, p.QuoteRequest{Person: v.person, Month: month, Assignments: v.jobs, Purpose: "tax"})
					if err != nil {
						return err
					}
					for i, l := range tax.Lines {
						if l.Proof != unpaid.Lines[i].Proof {
							t.Fatal("tax evidence lost business day")
						}
					}
					return nil
				})
				for _, l := range unpaid.Lines {
					if l.EmployeeCents == 0 {
						continue
					}
					if l.Proof.Status != "unpaid" || l.Proof.BusinessDay != month+"-23" || l.Proof.PaidOn != "" || l.Proof.Origin != "synthetic" {
						t.Fatal("explicitly unpaid proof missing")
					}
					if l.Kind == "pension" {
						continue
					}
					var proof p.Source
					c.run(func(ctx context.Context) error {
						var e error
						proof, e = c.s.Source(ctx, c.g, "proof", l.Proof.ID, l.Proof.Revision)
						return e
					})
					c.evidence(v, month, l.Kind, l.EmployeeCents, proof)
				}
				mixed := c.quote(v, month)
				var paid int64
				for _, l := range mixed.Lines {
					paid += l.Proof.AmountCents
				}
				if paid != 75000 || mixed.Obligation.AmountCents != 155000 {
					t.Fatal("pension variant")
				}
				c.evidence(v, month, "pension", 80000, pension)
				stale := apply135(mixed)
				c.refused(func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, stale); return e })
			}
			c.run(func(ctx context.Context) error {
				tax, e := c.s.Quote(ctx, p.QuoteRequest{Person: v.person, Month: month, Purpose: "tax", Assignments: v.jobs})
				if e != nil {
					return e
				}
				if tax.Obligation.Operator != "" || tax.Obligation.EmployerCents != 0 || len(tax.Lines) != 5 {
					t.Fatal("unsafe tax projection")
				}
				for _, l := range tax.Lines {
					if l.EmployerCents != 0 || l.AvailableCents != 0 || l.BaseCents != 0 || l.Revision == "" {
						t.Fatal("unsafe tax row")
					}
				}
				return nil
			})
			ready := c.quote(v, month)
			saved := c.collect(v, month, ready)
			v.results[month] = saved
			if i == 0 && month == "2025-07" {
				c.verifyLateReads(v, month, saved.Result)
				c.checkSecondary135(saved.Result)
				c.currentAssignment135(saved.Result, false)
				c.oncePerRevision135(saved.Result, first.Revision, "")
				c.retention135()
				c.rosterLimits135()
			}
			t.Logf("person=P%d month=%s original=%s result=%s actual=%d", i+1, month, first.Revision, saved.Result, saved.DeltaCents)
			if i == 1 && month == "2025-08" {
				c.evidence(v, month, "pension", 59200, pension)
				c.run(func(ctx context.Context) error {
					fresh, err := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month})
					if err != nil {
						return err
					}
					for _, line := range fresh.Items {
						if line.ReviewRequired != (line.Kind == "pension") || line.AvailableCents != 0 {
							t.Fatal("changed proof not isolated", line.Kind)
						}
					}
					return nil
				})
				after := apply135(c.quote(v, month))
				after.Previous = saved.Result
				after.DeltaCents = 0
				for _, l := range saved.Lines {
					after.Prior = append(after.Prior, l.ID)
				}
				c.refused(func(ctx context.Context) error { _, err := c.s.ReserveAndApply(ctx, after); return err })
				if c.h.f.scalar("SELECT count(*) FROM contribution.regular_adoption WHERE result_id=$1", after.Result) != 0 {
					t.Fatal("new proof validated obsolete adoption")
				}
			}
			if i == 0 && month == "2025-08" {
				c.carry(v, month, saved)
			}
		}
	}
	before := c.h.f.scalar("SELECT count(*) FROM contribution.collection")
	if before != 16 {
		t.Fatal("expected four movements per person-month", before)
	}
	c.setup(true)
	for i, v := range c.people {
		for _, month := range []string{"2025-07", "2025-08"} {
			original := v.original[month]
			old := original.Obligation
			c.changed135(v.results[month].Result)
			c.run(func(ctx context.Context) error {
				view, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month})
				if e != nil {
					return e
				}
				for _, l := range view.Items {
					if !l.ReviewRequired || l.AvailableCents != 0 || l.PolicyVersion == "" || l.AccountVersion == "" || l.BaseVersion == "" {
						t.Fatal("stale monthly view")
					}
				}
				return nil
			})
			next := c.determine(v, month, old.Revision)
			if i == 0 && month == "2025-07" {
				c.currentAssignment135(v.results[month].Result, true)
				c.oncePerRevision135(v.results[month].Result, old.Revision, next.Revision)
			}
			late := f.Fail(409, "OTHER_CONFLICT", "source")
			service := *c.s
			service.Posts = sourcePosts135{service.Posts, service.Posts.(st.StatutoryCandidates), func(string, f.Period) error { return late }}
			if err := c.tx(func(ctx context.Context) error { return service.CheckAdoption(ctx, v.results[month].Result) }); !errors.Is(err, late) || p.IsAdoptionChanged(err) {
				t.Fatal("head changed before dependency failure", err)
			}
			c.changed135(v.results[month].Result)
			var personal, unit int64
			for _, l := range next.Items {
				personal += l.DeltaCents
				unit += *l.EmployerDeltaCents
				if l.ReviewRequired || l.PolicyVersion != c.policies[l.Kind].Revision {
					t.Fatal("wrong adopted source")
				}
				if l.Kind == "housing" && (l.DeltaCents != 0 || *l.EmployerDeltaCents != 0) {
					t.Fatal("housing affected by social policy")
				}
				if l.AvailableCents != l.DeltaCents || l.ExcessCents != 0 {
					t.Fatal("wrong arrears")
				}
			}
			if personal != []int64{0, 630}[i] || unit != []int64{0, 1542}[i] {
				t.Fatal("wrong policy adjustment", personal, unit)
			}
			c.run(func(ctx context.Context) error {
				q, e := c.s.OriginalQuote(ctx, v.person, month, old.Revision)
				if e != nil {
					return e
				}
				if !reflect.DeepEqual(q, original) {
					t.Fatal("history changed")
				}
				prior, e := c.s.Adoption(ctx, v.results[month].Result)
				if e == nil && !reflect.DeepEqual(prior, v.results[month]) {
					t.Fatal("adoption changed")
				}
				return e
			})
			t.Logf("person=P%d month=%s revised=%s employeeDelta=%d employerDelta=%d", i+1, month, next.Revision, personal, unit)
		}
	}
	if len(c.assessments) != 8 {
		t.Fatal("missing receipts")
	}
	counts := c.counts()
	for _, want := range c.assessments {
		live := &receiptWindow135{contributionGuard: c.g}
		c.run(func(ctx context.Context) error {
			got, err := c.s.CommandReceipt(ctx, live, want.RequestID)
			if err == nil && got != want {
				t.Fatal("receipt changed after reassessment", got, want)
			}
			return err
		})
		if live.decisions == 0 {
			t.Fatal("no authorization decisions")
		}
		for _, cause := range []error{f.Fail(403, "ACCESS_DENIED", "当前授权已失效"), &pgconn.PgError{Code: "40001"}} {
			window := &receiptWindow135{contributionGuard: c.g, expireAt: live.decisions, cause: cause}
			err := c.tx(func(ctx context.Context) error {
				got, e := c.s.CommandReceipt(ctx, window, want.RequestID)
				if got != (p.Receipt{}) {
					t.Fatal("unvalidated receipt", got)
				}
				return e
			})
			var refusal *f.Fault
			if window.decisions != live.decisions {
				t.Fatal("unexpected decision count", window.decisions)
			}
			if errors.As(cause, &refusal) {
				if !errors.As(err, &refusal) || refusal.Status != 404 {
					t.Fatal("expired receipt", want.RequestID, err)
				}
			} else if !errors.Is(err, cause) {
				t.Fatal("masked receipt failure", cause, err)
			}
		}
		for _, otherInstance := range []bool{false, true} {
			stranger := *c.g
			if otherInstance {
				stranger.user.InstanceID = f.NewID()
			} else {
				stranger.user.ID = f.NewID()
			}
			var fault *f.Fault
			err := c.tx(func(ctx context.Context) error {
				got, e := c.s.CommandReceipt(ctx, &stranger, want.RequestID)
				if got != (p.Receipt{}) {
					t.Fatal("receipt leaked to another operator", got)
				}
				return e
			})
			if !errors.As(err, &fault) || fault.Status != 404 {
				t.Fatal("unrelated operator", err)
			}
		}
		t.Logf("receipt=%s action=%s month=%s assignment=%s revision=%s", want.RequestID, want.Action, want.Month, want.Original.ID, want.Original.Revision)
	}
	if counts != c.counts() {
		t.Fatal("reading prior months changed ledger")
	}
	if c.h.f.scalar("SELECT count(*) FROM contribution.collection") != before {
		t.Fatal("reassessment collected payroll")
	}
}

// The verified housing contribution is five times the independent 100-unit
// vectors. The domain tests also exercise the unscaled cent amounts.
func TestContributionBalance135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	month := "2025-07"
	original := c.determine(v, month, "")
	housing := func() p.ObligationLine {
		for _, l := range c.quote(v, month).Lines {
			if l.Kind == "housing" {
				return l
			}
		}
		t.Fatal("missing housing")
		return p.ObligationLine{}
	}
	first := housing()
	if first.EmployeeCents != 50000 {
		t.Fatal(first.EmployeeCents)
	}
	replace := func(declared int64, prev string) p.ContributionView {
		old := v.regs[4]
		val := old.SourceValue
		copy := *val.Enrollment
		copy.Declared = &declared
		copy.IncomeSource = ""
		val.Enrollment = &copy
		v.regs[4] = c.save("enrollment", val, old)
		if v.regs[4].Enrollment.IncomeSource != v.regs[4].Revision || v.regs[4].Revision == old.Revision {
			t.Fatal("correction failed to issue new income source")
		}
		return c.determine(v, month, prev)
	}
	move := func(l p.ObligationLine, kind string, cents int64, prior string) p.Movement {
		return p.Movement{Person: v.person, Month: month, Obligation: l.ID, Revision: l.Revision, Kind: kind, Cents: cents, Original: prior, Event: f.NewID(), Line: f.NewID()}
	}
	post := func(in p.Movement) p.Allocation {
		var result p.Allocation
		c.run(func(ctx context.Context) error { var e error; result, e = c.s.RecordMovement(ctx, in); return e })
		return result
	}
	reject := func(in p.Movement) {
		c.refused(func(ctx context.Context) error { _, e := c.s.RecordMovement(ctx, in); return e })
	}
	payment := move(first, "other", 20000, "")
	paid := post(payment)
	if post(payment).ID != paid.ID {
		t.Fatal("duplicate receipt")
	}
	reuse := payment
	reuse.Kind = "reservation"
	reject(reuse)
	payment.Cents++
	reject(payment)
	// Independent transactions race over one external line. The losing type
	// cannot be used elsewhere even after reversal of the winner.
	race := move(first, "other", 100, "")
	type outcome struct {
		request    p.Movement
		allocation p.Allocation
		err        error
	}
	done := make(chan outcome, 2)
	for _, kind := range []string{"other", "reservation"} {
		cmd := race
		cmd.Kind = kind
		go func() {
			var a p.Allocation
			e := c.tx(func(ctx context.Context) error { var e error; a, e = c.s.RecordMovement(ctx, cmd); return e })
			done <- outcome{cmd, a, e}
		}()
	}
	winner, loser := <-done, <-done
	if winner.err != nil {
		winner, loser = loser, winner
	}
	must(t, winner.err)
	var collision *f.Fault
	if !errors.As(loser.err, &collision) || collision.Status != 409 {
		t.Fatal("duplicate external line", loser.err)
	}
	release := move(first, winner.request.Kind, -100, winner.allocation.ID)
	released := post(release)
	if post(release) != released {
		t.Fatal("release replay")
	}
	reject(loser.request)
	for _, line := range c.quote(v, month).Lines {
		if line.Kind == "pension" {
			cross := loser.request
			cross.Obligation, cross.Revision = line.ID, line.Revision
			reject(cross)
		}
	}

	hold := post(move(first, "reservation", 25000, ""))
	lower := replace(700000, original.Revision)
	assertFrozen := func(view p.ContributionView) {
		t.Helper()
		for _, line := range view.Items {
			if line.Kind == "housing" && (!line.ReviewRequired || line.AvailableCents != 0) {
				t.Fatal("disputed reservation available")
			}
		}
	}
	assertFrozen(lower)
	l := housing()
	if l.AvailableCents != 0 || l.ExcessCents != 0 || l.EmployeeCents != 35000 || l.ReservedCents != 25000 || l.CollectedCents != 20000 {
		t.Fatal("wrong disputed hold")
	}
	if c.h.f.scalar("SELECT count(*) FROM contribution.reservation_review WHERE reservation_id=$1 AND revision=$2", hold.ID, l.Revision) != 1 {
		t.Fatal("missing review")
	}
	reject(move(l, "reservation", 1, ""))
	reject(move(l, "reservation", -25000, hold.ID))
	again := replace(1200000, lower.Revision)
	assertFrozen(again)
	if l = housing(); l.AvailableCents != 0 || l.Status != "pending" {
		t.Fatal("raise cleared frozen reservation")
	}
	for _, damage := range []string{"frozen", "frozen-mixed"} {
		probe := &bookingProjection135{damage: damage}
		errFrozen := c.tx(func(ctx context.Context) error {
			var err error
			probe.Tx, err = dbtx.Require(ctx)
			if err != nil {
				return err
			}
			q, err := c.s.Quote(dbtx.With(ctx, probe), p.QuoteRequest{Person: v.person, Month: month, Assignments: v.jobs, Purpose: "payroll"})
			if !reflect.ValueOf(q).IsZero() {
				t.Fatal("lost freeze returned a balance")
			}
			return err
		})
		if probe.hits != 1 || errFrozen == nil || p.IsAdoptionChanged(errFrozen) {
			t.Fatal("freeze mismatch", probe.hits, errFrozen)
		}
		if probe.cause != nil {
			var fault *f.Fault
			if !errors.Is(errFrozen, probe.cause) || !errors.As(errFrozen, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || fault.Message != "参缴依据暂时无法核实" {
				t.Fatal("mixed freeze", errFrozen)
			}
		}
	}
	reject(move(l, "other", 1, ""))
	lower = replace(700000, again.Revision)
	assertFrozen(lower)
	post(move(first, "reservation", -25000, hold.ID))
	c.run(func(ctx context.Context) error {
		current, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month})
		if e != nil {
			return e
		}
		for _, line := range current.Items {
			if line.Kind == "housing" && (line.ReviewRequired || line.AvailableCents != 15000) {
				t.Fatal("stale freeze after release")
			}
		}
		original, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month, Revision: again.Revision})
		if e == nil {
			assertFrozen(original)
		}
		return e
	})
	reject(move(first, "reservation", -25000, hold.ID))
	if housing().AvailableCents != 15000 {
		t.Fatal("release did not restore available amount")
	}
	raised := replace(1200000, lower.Revision)
	l = housing()
	if l.AvailableCents != 40000 {
		t.Fatal("arrears mismatch")
	}
	reject(move(first, "other", 1, ""))
	next := post(move(l, "reservation", 15000, ""))
	if housing().AvailableCents != 25000 {
		t.Fatal("occupancy missing")
	}
	reject(move(l, "other", 25001, ""))
	post(move(l, "reservation", -15000, next.ID))
	post(move(l, "other", 40000, ""))
	replace(1100000, raised.Revision)
	if l = housing(); l.AvailableCents != 0 || l.ExcessCents != 5000 {
		t.Fatal("overpayment not recognized")
	}
	t.Logf("collection=%s reservation=%s balance revision=%s", paid.ID, hold.ID, l.Revision)
	// An assessment can be frozen at determination, then used for payroll
	// after full release. Both the earlier and the later snapshots must survive.
	month = "2025-08"
	firstView := c.determine(v, month, "")
	first = housing()
	reuse = move(first, "reservation", 100, "")
	reuse.Event, reuse.Line = race.Event, race.Line
	reject(reuse)
	oldProof := c.evidence(v, month, "housing", first.EmployeeCents, p.Source{})
	locked := post(move(first, "reservation", 45000, ""))
	frozen := replace(700000, firstView.Revision)
	assertFrozen(frozen)
	post(move(first, "reservation", -45000, locked.ID))
	for _, line := range c.quote(v, month).Lines {
		if line.Kind == "housing" {
			if line.Proof.Revision != oldProof.Revision || line.Proof.AmountCents != 55000 || line.EmployeeCents != 35000 {
				t.Fatal("remittance changed on reassessment")
			}
			continue
		}
		if line.EmployeeCents > 0 {
			c.evidence(v, month, line.Kind, line.EmployeeCents, p.Source{})
		}
	}
	c.run(func(ctx context.Context) error {
		current, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Person: v.person, Account: first.Account, Month: month})
		if e == nil && (len(current.Items) != 1 || current.Items[0].ReviewRequired || current.Items[0].AvailableCents != 35000) {
			t.Fatal("single account release")
		}
		return e
	})
	saved := c.collect(v, month, c.quote(v, month))
	c.run(func(ctx context.Context) error {
		snapshot, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: month, Revision: frozen.Revision})
		if e == nil {
			assertFrozen(snapshot)
		}
		return e
	})
	reverse := p.ReverseRequest{Person: v.person, Month: month, Revision: frozen.Revision, Original: saved.Result, Result: f.NewID(), DeltaCents: -saved.DeltaCents, Lines: saved.Lines}
	var undone p.AllocationResult
	undo := func(ctx context.Context) error { var e error; undone, e = c.s.Reverse(ctx, reverse); return e }
	c.run(undo)
	if undone.MonthCents != 0 || len(undone.Lines) != 4 || len(undone.PriorIDs()) != 0 {
		t.Fatal("incorrect reversal")
	}
	for i, line := range undone.Lines {
		if line.Original != saved.Lines[i].ID || line.Cents != -saved.Lines[i].Cents {
			t.Fatal("wrong reversal line")
		}
	}
	c.run(func(ctx context.Context) error {
		replay, e := c.s.Adoption(ctx, reverse.Result)
		if e == nil && !reflect.DeepEqual(replay, undone) {
			t.Fatal("reversal changed")
		}
		return e
	})
	tail := reverse.Result
	reverse.Result = f.NewID()
	c.refused(undo)
	c.changed135(saved.Result)
	c.changed135(tail)
	if housing().AvailableCents != 35000 {
		t.Fatal("reversal not restored")
	}
	t.Logf("released=%s frozen=%s result=%s", locked.ID, frozen.Revision, saved.Result)
	fresh := c.quote(v, month)
	wrong := apply135(fresh)
	wrong.Previous = saved.Result
	apply := func(ctx context.Context) error { _, err := c.s.ReserveAndApply(ctx, wrong); return err }
	c.refused(apply)
	wrong.Previous = tail
	wrong.Prior = []string{saved.Lines[0].ID}
	c.refused(apply)
	renewed := c.collect(v, month, fresh, tail)
	if renewed.DeltaCents != saved.DeltaCents || renewed.Previous != tail {
		t.Fatal("full reversal renewal")
	}
	for i, l := range renewed.Lines {
		if l.Carried || l.ID == saved.Lines[i].ID {
			t.Fatal("reused reversed allocation")
		}
	}
	t.Logf("full reversal original=%s reversal=%s successor=%s", saved.Result, tail, renewed.Result)
	// Independent housing example from 414. Start with a correction
	// carrying the selected source, then omit it on the next real change.
	other := c.people[1]
	oldReg := other.regs[4]
	changed := oldReg.SourceValue
	newBasis := *oldReg.Enrollment
	newBasis.Declared = new(int64(1000000))
	changed.Enrollment = &newBasis
	other.regs[4] = c.save("enrollment", changed, oldReg)
	if other.regs[4].Enrollment.IncomeSource != other.regs[4].Revision || other.regs[4].Revision == oldReg.Enrollment.IncomeSource {
		t.Fatal("retained old declaration as new source")
	}
	prior := c.determine(other, month, "")
	var proofID p.Source
	var receipts []p.SourceCommand
	for _, l := range c.quote(other, month).Lines {
		if l.Kind == "housing" {
			reg := other.regs[4]
			proof := p.ProofInput{Enrollment: reg.ID, EnrollmentVersion: reg.Revision, Origin: "synthetic", Event: f.NewID(), Line: l.Kind, Version: f.NewID(), Status: "paid", BusinessDay: month + "-23", Amount: new(int64(50000))}
			for _, action := range []string{"create", "correct"} {
				v := proof
				v.Version = f.NewID()
				cmd := p.SourceCommand{Action: action, RequestID: f.NewID(), SourceValue: p.SourceValue{Authority: c.entity, Period: l.Period, Proof: &v}}
				if action == "correct" {
					cmd.ID, cmd.Expected = proofID.ID, proofID.Revision
				}
				c.run(func(ctx context.Context) error {
					var err error
					proofID, err = c.s.Maintain(ctx, c.g, "proof", cmd)
					return err
				})
				receipts = append(receipts, cmd)
			}
		} else if l.EmployeeCents > 0 {
			c.evidence(other, month, l.Kind, l.EmployeeCents, p.Source{})
		}
		if l.Kind == "housing" {
			reuse.Person, reuse.Obligation, reuse.Revision = other.person, l.ID, l.Revision
			reject(reuse)
		}
	}
	originalResult := c.collect(other, month, c.quote(other, month))
	v = other
	assessment := replace(1100000, prior.Revision)
	for _, cmd := range receipts {
		c.proofScope(cmd, other.regs[4].Revision)
	}
	if l := housing(); l.DeltaCents != 5000 || l.EmployerDeltaCents != 5000 || l.Proof.AmountCents != 50000 || l.PayrollCents != 50000 || l.AvailableCents != 5000 {
		t.Fatal("basis correction replaced payment")
	}
	c.changed135(originalResult.Result)
	c.run(func(ctx context.Context) error {
		got, err := c.s.Adoption(ctx, originalResult.Result)
		if err == nil && !reflect.DeepEqual(got, originalResult) {
			t.Fatal("basis correction changed original result")
		}
		return err
	})
	t.Logf("basis after payroll result=%s assessment=%s oldSource=%s issuedSource=%s", originalResult.Result, assessment.Revision, newBasis.IncomeSource, other.regs[4].Enrollment.IncomeSource)
}

func (c *contributionCase) proofScope(cmd p.SourceCommand, current string) {
	c.t.Helper()
	defer func() { c.g.blockedRevision = ""; c.g.blockedErr = nil }()
	again := func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, "proof", cmd); return e }
	var original p.Receipt
	read := func(ctx context.Context) error {
		var e error
		original, e = c.s.CommandReceipt(ctx, c.g, cmd.RequestID)
		return e
	}
	c.g.blockedRevision = current
	c.run(read)
	c.run(again)
	ref := original.Original
	c.run(func(ctx context.Context) error {
		got, e := c.s.Source(ctx, c.g, "proof", ref.ID, ref.Revision)
		if e == nil && (got.Revision != ref.Revision || got.Capabilities["correct"].Allowed) {
			c.t.Fatal("correction without current enrollment rights")
		}
		return e
	})
	before := c.counts()
	c.g.blockedRevision = cmd.Proof.EnrollmentVersion
	for _, op := range []func(context.Context) error{again, read} {
		var fault *f.Fault
		if e := c.tx(op); !errors.As(e, &fault) || fault.Status != 404 || c.counts() != before {
			c.t.Fatal("proof registration bypass", cmd.Action, cmd.RequestID, ref.Revision, e, before, c.counts())
		}
		c.g.blockedErr = &pgconn.PgError{Code: "40001"}
		if e := c.tx(op); !errors.Is(e, c.g.blockedErr) {
			c.t.Fatal("masked failure", e)
		}
		c.g.blockedErr = nil
	}
	c.run(func(ctx context.Context) error {
		got, e := c.s.Source(ctx, c.g, "proof", ref.ID, ref.Revision)
		if e == nil && (got.Revision != ref.Revision || got.Capabilities["correct"].Allowed != (cmd.Action == "correct")) {
			c.t.Fatal("proof access", got.Revision)
		}
		return e
	})
	c.t.Logf("proof %s request=%s original=%s old=%s new=%s", cmd.Action, cmd.RequestID, ref.Revision, cmd.Proof.EnrollmentVersion, current)
}

// The two postings surrounding a zero-increment reversal are separate
// commits. The payroll caller's permission and fulfilment checks are
// external to this case, which covers the contribution ledger only.
func (c *contributionCase) reissueAdditional(v *contributor, month string) {
	c.t.Helper()
	var pension p.Source
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents == 0 {
			continue
		}
		proof := c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
		if l.Kind == "pension" {
			pension = proof
		}
	}
	first := c.collect(v, month, c.quote(v, month))
	add := apply135(c.quote(v, month))
	add.Previous, add.Prior, add.DeltaCents = first.Result, first.PriorIDs(), 0
	var added p.AllocationResult
	c.run(func(ctx context.Context) error { var err error; added, err = c.s.ReserveAndApply(ctx, add); return err })
	reverse := p.ReverseRequest{Person: v.person, Month: month, Original: added.Result, Result: f.NewID(), Revision: added.Quote.Obligation.Revision, Lines: added.Lines}
	var reversed p.AllocationResult
	c.run(func(ctx context.Context) error { var err error; reversed, err = c.s.Reverse(ctx, reverse); return err })
	if !reflect.DeepEqual(added.Lines, reversed.Lines) || reversed.MonthCents != 155000 || reversed.DeltaCents != 0 {
		c.t.Fatal("zero reversal touched original payroll")
	}
	c.changed135(added.Result)
	c.changed135(reversed.Result)
	c.run(func(ctx context.Context) error {
		replay, e := c.s.Adoption(ctx, reversed.Result)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(replay, reversed) {
			c.t.Fatal("wrong reversal snapshot")
		}
		return c.s.CheckAdoption(ctx, first.Result)
	})
	retry := apply135(c.quote(v, month))
	retry.DeltaCents = 0
	retry.Previous, retry.Prior = added.Result, added.PriorIDs()
	save := func(ctx context.Context) error { _, e := c.s.ReserveAndApply(ctx, retry); return e }
	c.refused(save)
	retry.Previous, retry.Prior = reversed.Result, reversed.PriorIDs()[:3]
	c.refused(save)
	retry.Prior = reversed.PriorIDs()
	rollback := errors.New("consumer failed after zero reissue")
	if err := c.tx(func(ctx context.Context) error {
		if err := save(ctx); err != nil {
			return err
		}
		return rollback
	}); err != rollback {
		c.t.Fatal(err)
	}
	if c.h.f.scalar("SELECT count(*) FROM contribution.settlement_outbox WHERE result_id=$1", retry.Result) != 0 {
		c.t.Fatal("failed reissue left event")
	}
	type attempt struct {
		res p.AllocationResult
		err error
	}
	done := make(chan attempt, 2)
	for range 2 {
		cmd := retry
		cmd.Result = f.NewID()
		go func() {
			var got p.AllocationResult
			e := c.tx(func(ctx context.Context) error { var err error; got, err = c.s.ReserveAndApply(ctx, cmd); return err })
			done <- attempt{got, e}
		}()
	}
	winner, loser := <-done, <-done
	if winner.err != nil {
		winner, loser = loser, winner
	}
	must(c.t, winner.err)
	var fault *f.Fault
	if !errors.As(loser.err, &fault) || fault.Status != 409 {
		c.t.Fatal("concurrent carry", loser.err)
	}
	latest := winner.res
	if latest.DeltaCents != 0 || !reflect.DeepEqual(latest.Lines, added.Lines) {
		c.t.Fatal("wrong reissue after reversal")
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, latest.Result) })
	c.evidence(v, month, "pension", 80000, pension)
	retry.Previous, retry.Quote = latest.Result, c.quote(v, month)
	c.refused(save)
	c.run(func(ctx context.Context) error {
		got, e := c.s.Adoption(ctx, latest.Result)
		if e == nil && !reflect.DeepEqual(got, latest) {
			c.t.Fatal("historical reissue changed")
		}
		return e
	})
	c.t.Logf("zero reissue original=%s additional=%s reversal=%s successor=%s carried=%v", first.Result, added.Result, reversed.Result, latest.Result, latest.PriorIDs())
}

func TestContributionHistory135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	u, v := c.people[0], c.people[1]
	c.determine(u, "2025-07", "")
	c.run(func(ctx context.Context) error {
		last := f.Period{From: "9999-12-31"}
		jobs, err := c.s.Posts.StatutoryPeriods(ctx, u.person, last)
		if err != nil {
			return err
		}
		if len(jobs) != 2 || jobs[0].Period != last || jobs[1].Period != last {
			t.Fatal("last business day lost")
		}
		return nil
	})
	source := v.regs[1]
	for _, tc := range []string{"borrow", "wrong_year", "exempt", "zero", "unchanged"} {
		changed := *source.Enrollment
		in := p.SourceCommand{RequestID: f.NewID(), ID: source.ID, Expected: source.Revision, Action: "correct", SourceValue: source.SourceValue}
		in.Enrollment = &changed
		switch tc {
		case "borrow":
			changed.IncomeSource = u.regs[1].Enrollment.IncomeSource
			changed.Declared = new(int64(800000))
		case "wrong_year":
			changed.IncomeYear = 2023
		case "exempt":
			changed.Eligibility = "exempt"
		case "zero":
			changed.Declared = new(int64)
		case "unchanged":
			changed.IncomeSource = ""
		}
		c.refused(func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, "enrollment", in); return e })
		if c.h.f.scalar("SELECT count(*) FROM contribution.command_receipt WHERE request_id=$1", in.RequestID) != 0 {
			t.Fatal("receipt despite rejected enrollment", tc)
		}
	}
	proof := c.evidence(v, "2025-07", "pension", 59200, p.Source{})
	deleteSource := func(kind string, r p.Source) func(context.Context) error {
		in := p.SourceCommand{Action: "delete", RequestID: f.NewID(), ID: r.ID, Expected: r.Revision}
		return func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, kind, in); return e }
	}
	c.refused(deleteSource("enrollment", v.regs[0]))
	c.run(deleteSource("proof", proof))
	c.run(deleteSource("enrollment", v.regs[0]))
	used := u.regs[0]
	beforeDelete := c.counts()
	headers := c.h.f.scalar("SELECT count(*) FROM contribution.source_record")
	remove := p.SourceCommand{RequestID: f.NewID(), Action: "delete", ID: used.ID, Expected: used.Revision}
	for range 2 {
		err := c.tx(func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, "enrollment", remove); return e })
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "CONTRIBUTION_CHANGED" || beforeDelete != c.counts() ||
			headers != c.h.f.scalar("SELECT count(*) FROM contribution.source_record") || c.h.f.scalar("SELECT count(*) FROM contribution.command_receipt WHERE request_id=$1", remove.RequestID) != 0 {
			t.Fatal("已采用养老删除误办", err)
		}
	}
	t.Log("已采用养老登记删除及原号重送均拒，来源和业务回执零增")
	c.checkRestored327(v)
	c.run(func(ctx context.Context) error {
		for kind, old := range map[string]p.Source{"proof": proof, "enrollment": v.regs[0]} {
			for _, include := range []bool{false, true} {
				q := p.Browse{Page: 1, History: include, Person: v.person, Account: v.regs[0].Enrollment.Account, Assignment: v.regs[0].Enrollment.Assignment, Search: old.ID}
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				measure := &listRead327{Tx: tx}
				list, e := c.s.Sources(dbtx.With(ctx, measure), c.g, kind, q)
				if e != nil {
					return e
				}
				measure.history(t, ctx, kind, include, len(list.Items))
				if !include {
					if len(list.Items) != 0 {
						t.Fatal("删除后仍在当前列表", kind)
					}
					continue
				}
				if len(list.Items) != 2 || list.Items[0].Action != "delete" || list.Items[0].Previous != old.Revision || list.Items[0].Revision == old.Revision || list.Items[1].Revision != old.Revision {
					t.Fatal("删除历史和原版不符", kind)
				}
				q.Assignment = u.main
				other, err := c.s.Sources(dbtx.With(ctx, measure), c.g, kind, q)
				if err != nil {
					return err
				}
				measure.history(t, ctx, kind, include, len(other.Items))
				if len(other.Items) != 0 {
					t.Fatal("异岗读到删除记录", kind)
				}
				version, err := c.s.Source(ctx, c.g, kind, old.ID, list.Items[0].Revision)
				if err != nil {
					return err
				}
				if version.Action != "delete" || version.Previous != old.Revision {
					t.Fatal("删除记录定位错误", kind)
				}
			}
		}
		history, e := c.s.Sources(ctx, c.g, "proof", p.Browse{Page: 1, History: true})
		if e != nil {
			return e
		}
		if len(history.Items) != 2 || history.Items[0].Action != "delete" || history.Items[0].Subject != c.g.user.ID || history.Items[0].Previous != proof.Revision || history.Items[0].RecordedAt == "" {
			t.Fatal("no deletion history")
		}
		_, e = c.s.Source(ctx, c.g, "proof", proof.ID, proof.Revision)
		return e
	})
	// A proof is tied to one whole month. Do not lose July because a
	// declaration stops applying in August, or accept a partial July.
	candidate := v.regs[1]
	lookup := func(day, account string, want bool) {
		t.Helper()
		c.run(func(ctx context.Context) error {
			got, e := c.s.Choices(ctx, c.g, p.Browse{Purpose: "enrollment", Page: 1, Account: account, Person: v.person, BusinessAt: day})
			if e != nil {
				return e
			}
			seen := false
			for _, row := range got.Items {
				if row.ID == candidate.ID && row.Capabilities["create"].Allowed {
					seen = true
				}
			}
			if seen != want {
				t.Fatal("proof eligibility outside month", day, want)
			}
			return nil
		})
	}
	account := candidate.Enrollment.Account
	lookup("2025-07-23", candidate.ID, false)
	savedPurpose := c.s.Purpose
	revoked := f.Fail(409, "TEST_REVOKED", "合成声明已撤")
	c.s.Purpose = func(ctx context.Context, g access.Guard, id string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
		if in.Until > "2025-08-01" {
			return nil, revoked
		}
		return savedPurpose(ctx, g, id, in)
	}
	lookup("2025-07-23", account, true)
	err := c.tx(func(ctx context.Context) error {
		page, e := c.s.Choices(ctx, c.g, p.Browse{Purpose: "enrollment", Page: 1, Account: account, Person: v.person, BusinessAt: "2025-08-23"})
		if !reflect.ValueOf(page).IsZero() {
			t.Fatal("unknown refusal leaked choices")
		}
		return e
	})
	if !errors.Is(err, revoked) {
		t.Fatal("unknown refusal was hidden", err)
	}
	classified := errors.New("fixture: no applicable declaration")
	c.s.PurposeInapplicable = func(err error) bool { return err == classified }
	c.s.Purpose = func(context.Context, access.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error) {
		return nil, classified
	}
	lookup("2025-08-23", account, false)
	c.s.Purpose, c.s.PurposeInapplicable = savedPurpose, nil
	clipped := candidate.SourceValue
	clipped.From = "2025-07-15"
	candidate = c.save("enrollment", clipped, candidate)
	lookup("2025-07-23", account, false)
	lookup("2025-08-23", account, true)

	c.reissueAdditional(u, "2025-07")
	// A secondary post that only started in July cannot establish the full
	// previous-year basis for a bearing assignment.
	late := u.regs[0]
	change := *late.Enrollment
	change.Assignment = u.jobs[1]
	c.run(func(ctx context.Context) error {
		jobs, e := c.s.Posts.StatutoryPeriods(ctx, u.person, late.Period)
		for _, job := range jobs {
			if job.Assignment == change.Assignment {
				change.AssignmentSource = job.Source
			}
		}
		return e
	})
	proposed := late.SourceValue
	proposed.Enrollment = &change
	c.refused(func(ctx context.Context) error {
		_, e := c.s.Maintain(ctx, c.g, "enrollment", p.SourceCommand{Action: "correct", RequestID: f.NewID(), ID: late.ID, Expected: late.Revision, SourceValue: proposed})
		return e
	})

	// Confirm the reader reached the real staffing advisory lock, then let
	// ordinary retention lapse while it is blocked.
	db := c.h.f
	locker, e := db.admin.Begin(db.ctx)
	must(t, e)
	defer locker.Rollback(db.ctx)
	key, _ := json.Marshal([]string{"staffing.hire.person", db.instance, u.person})
	sum := sha256.Sum256(key)
	_, e = locker.Exec(db.ctx, "SELECT pg_advisory_xact_lock($1)", int64(binary.BigEndian.Uint64(sum[:8])))
	must(t, e)
	var pid int
	must(t, locker.QueryRow(db.ctx, "SELECT pg_backend_pid()").Scan(&pid))
	db.exec("UPDATE personnel.person SET ordinary_until=clock_timestamp()+interval '2 seconds' WHERE instance_id=$1 AND person_id=$2", db.instance, u.person)
	done := make(chan error, 1)
	go func() {
		done <- c.tx(func(ctx context.Context) error {
			in := p.DetermineRequest{RequestID: f.NewID(), Month: "2025-08", Assignment: u.main}
			for _, r := range u.regs {
				in.Enrollments = append(in.Enrollments, r.Revision)
			}
			_, err := c.s.Determine(ctx, c.g, in)
			return err
		})
	}()
	deadline := time.Now().Add(2 * time.Second)
	for db.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", pid) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no waiting determination")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for db.scalar("SELECT count(*) FROM personnel.person WHERE person_id=$1 AND ordinary_until>clock_timestamp()", u.person) > 0 {
		time.Sleep(25 * time.Millisecond)
	}
	must(t, locker.Rollback(db.ctx))
	var fault *f.Fault
	if err := <-done; !errors.As(err, &fault) || fault.Status != 404 {
		t.Fatal("retention not rechecked", err)
	}
	if db.scalar("SELECT count(*) FROM contribution.obligation WHERE person_id=$1", u.person) != 1 {
		t.Fatal("new assessment after expiry")
	}
	c.run(func(ctx context.Context) error {
		history, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: u.main, Month: "2025-07"})
		if e == nil && !history.Items[0].ReviewRequired {
			t.Fatal("expired person still available")
		}
		return e
	})
}

// The non-designated post queues first, so its rejection cannot be
// explained by the other request having collected the obligation already.
func TestContributionTwoPosts327(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v, month := c.people[0], "2025-07"
	if len(v.jobs) != 2 {
		t.Fatal("缺少兼岗")
	}
	c.determine(v, month, "")
	initial := c.quote(v, month)
	for _, l := range initial.Lines {
		if l.Kind != "injury" {
			c.evidence(v, month, l.Kind, 0, p.Source{})
		}
	}
	q := c.quote(v, month)
	if q.Obligation.Assignment != v.jobs[0] || q.Obligation.AmountCents != 155000 {
		t.Fatal("指定承担岗或个人应缴不符")
	}
	first, second := apply135(q), apply135(q)
	first.Assignment = v.jobs[1]
	if first.Proposal == second.Proposal || first.Result == second.Result || first.PayLine == second.PayLine || first.ProposalVersion == second.ProposalVersion {
		t.Fatal("两笔请求必须各自独立")
	}
	db := c.h.f
	barrier, e := db.admin.Begin(db.ctx)
	must(t, e)
	type reply struct {
		result p.AllocationResult
		err    error
	}
	work := func(in p.ApplyRequest) (uint32, <-chan reply) {
		tx, e := db.runtime.Pool.Begin(db.ctx)
		must(t, e)
		pid := tx.Conn().PgConn().PID()
		done := make(chan reply, 1)
		go func() {
			defer close(done)
			defer tx.Rollback(db.ctx)
			result, err := c.s.ReserveAndApply(dbtx.With(db.ctx, tx), in)
			if err == nil {
				err = tx.Commit(db.ctx)
			}
			done <- reply{result, err}
		}()
		return pid, done
	}
	var a, b <-chan reply
	defer func() {
		_ = barrier.Rollback(db.ctx)
		if a != nil {
			<-a
		}
		if b != nil {
			<-b
		}
	}()
	key := "contribution/" + db.instance + "/" + v.person + "/" + month
	must(t, dbtx.Lock(dbtx.With(db.ctx, barrier), key))
	waits := func(pid, holder uint32) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if db.scalar("SELECT count(*) FROM pg_stat_activity WHERE pid=$1::int AND $2::int=ANY(pg_blocking_pids(pid))", pid, holder) == 1 {
				return
			}
			time.Sleep(time.Millisecond * 10)
		}
		t.Fatalf("未观察到实际等待 %d 等 %d", pid, holder)
	}
	var one, two uint32
	one, a = work(first)
	waits(one, barrier.Conn().PgConn().PID())
	two, b = work(second)
	waits(two, one)
	must(t, barrier.Rollback(db.ctx))
	loser, winner := <-a, <-b
	var fault *f.Fault
	if !errors.As(loser.err, &fault) || fault.Status != 409 || !reflect.ValueOf(loser.result).IsZero() {
		t.Fatal("非承担岗争扣未被拒绝", loser.err)
	}
	must(t, winner.err)
	if winner.result.Result != second.Result || winner.result.DeltaCents != 155000 || len(winner.result.Lines) != 4 {
		t.Fatal("原承担岗未按原义务扣收")
	}
	for _, name := range []string{"deduction", "settlement_outbox", "regular_adoption"} {
		if db.scalar("SELECT count(*) FROM contribution."+name+" WHERE instance_id=$1 AND result_id=$2", db.instance, first.Result) != 0 ||
			db.scalar("SELECT count(*) FROM contribution."+name+" WHERE instance_id=$1 AND result_id=$2", db.instance, second.Result) != 1 {
			t.Fatal("重复或遗漏", name)
		}
	}
	if db.scalar("SELECT count(*) FROM contribution.regular_adoption WHERE instance_id=$1 AND assignment_id=$2 AND revision=$3 AND proposal_id=$4 AND pay_line=$5 AND result_id=$6", db.instance, second.Assignment, q.Obligation.Revision, second.Proposal, second.PayLine, second.Result) != 1 ||
		db.scalar("SELECT count(*) FROM contribution.collection WHERE instance_id=$1 AND movement_id=$2", db.instance, first.Result) != 0 ||
		db.scalar("SELECT count(*) FROM contribution.collection WHERE instance_id=$1 AND movement_id=$2 AND source_line=$3", db.instance, second.Result, second.PayLine) != 4 ||
		db.scalar("SELECT count(*) FROM contribution.adoption_line WHERE instance_id=$1 AND result_id=$2 AND allocation_id IS NOT NULL", db.instance, second.Result) != 4 ||
		db.scalar("SELECT count(*) FROM contribution.adoption_line WHERE instance_id=$1 AND result_id=$2 AND allocation_id IS NULL", db.instance, second.Result) != 1 {
		t.Fatal("参缴采用或收款行不唯一")
	}
	t.Logf("同一义务 %s，兼岗事务 %d 先排队被拒，原岗事务 %d 扣 1550 元，4 项明细，唯一采用与事件", q.Obligation.Revision, one, two)
}

// Keep the subsequent partial-period history case on its original data.
func (c *contributionCase) checkRestored327(v *contributor) {
	t := c.t
	t.Helper()
	counts := c.counts()
	headers := c.h.f.scalar("SELECT count(*) FROM contribution.source_record")
	for _, scheme := range []string{"social", "housing"} {
		old := c.accounts[scheme]
		value := old.SourceValue
		detail := *value.Account
		unit := 21
		if scheme == "housing" {
			unit = 501
		}
		detail.Unit = &unit
		value.Account = &detail
		cmd := p.SourceCommand{RequestID: f.NewID(), Action: "correct", ID: old.ID, Expected: old.Revision, SourceValue: value}
		err := c.tx(func(ctx context.Context) error { _, e := c.s.Maintain(ctx, c.g, "account", cmd); return e })
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 400 || fault.Code != "CONTRIBUTION_INPUT" || c.counts() != counts || c.h.f.scalar("SELECT count(*) FROM contribution.source_record") != headers {
			t.Fatal(scheme, unit, "超界未拒或写入", err)
		}
		t.Log("单位账户参数拒绝", scheme, unit, fault.Code)
	}
	in := p.DetermineRequest{Assignment: v.main, Month: "2025-07", RequestID: f.NewID()}
	for _, r := range v.regs {
		in.Enrollments = append(in.Enrollments, r.Revision)
	}
	old := v.regs[0]
	if old.Enrollment.Kind != "pension" {
		t.Fatal("非养老样本")
	}
	err := c.tx(func(ctx context.Context) error { _, e := c.s.Determine(ctx, c.g, in); return e })
	var fault *f.Fault
	if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "CONTRIBUTION_CHANGED" || c.counts() != counts {
		t.Fatal("撤去养老仍核定或写入", err)
	}
	stop := errors.New("discard restored enrollment branch")
	err = c.tx(func(ctx context.Context) error {
		value := old.SourceValue
		detail := *value.Enrollment
		detail.IncomeSource = ""
		value.Enrollment = &detail
		restored, e := c.s.Maintain(ctx, c.g, "enrollment", p.SourceCommand{RequestID: f.NewID(), Action: "create", SourceValue: value})
		if e != nil {
			return e
		}
		if restored.ID == old.ID || restored.Revision == old.Revision || restored.Enrollment.IncomeSource != restored.Revision {
			t.Fatal("新登记串用已撤销原件")
		}
		in.Enrollments[0] = restored.Revision
		got, e := c.s.Determine(ctx, c.g, in)
		if e != nil {
			return e
		}
		receipt, e := c.s.CommandReceipt(ctx, c.g, in.RequestID)
		if e != nil {
			return e
		}
		again, e := c.s.Determine(ctx, c.g, in)
		if e != nil {
			return e
		}
		if receipt.RequestID != in.RequestID || receipt.Original.ID != v.main || receipt.Original.Revision != got.Revision || receipt.Month != in.Month || !reflect.DeepEqual(again, got) {
			t.Fatal("恢复后查回或重送有误")
		}
		if len(got.Items) != 5 {
			t.Fatal("恢复后项目数", len(got.Items))
		}
		for _, row := range got.Items {
			if row.Kind != "pension" {
				continue
			}
			if row.EnrollmentVersion != restored.Revision || row.PolicyVersion != c.policies["pension"].Revision || row.AccountVersion != c.accounts["social"].Revision || row.BaseCents == nil || *row.BaseCents != 740000 || row.EmployeeCents != 59200 || row.EmployerCents == nil || *row.EmployerCents != 118400 {
				t.Fatal("恢复未沿用上层依据")
			}
			t.Log("养老删除拒绝，原请求号重办采用新登记，沿用原账户和原政策", *row.BaseCents, row.EmployeeCents, *row.EmployerCents)
			return stop
		}
		return errors.New("恢复后缺养老")
	})
	if !errors.Is(err, stop) || c.counts() != counts {
		t.Fatal("养老恢复分支", err)
	}
}
