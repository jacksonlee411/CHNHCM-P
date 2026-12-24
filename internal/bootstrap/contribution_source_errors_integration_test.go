//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type sourceGuard135 struct {
	*contributionGuard
	account, authority, housing string
}

func (g sourceGuard135) Grants() []a.Grant {
	return []a.Grant{
		{Action: "contribution.read", ScopeKind: "contribution_account_all", ScopeID: g.housing, StatutoryTargetID: g.housing, ReadFields: []string{"contributionBasis"}},
		{Action: "contribution.read", ScopeKind: "contribution_account_all", ScopeID: g.account, StatutoryTargetID: g.account, ReadFields: []string{"contributionBasis"}},
		{Action: "contribution.setup.read", ScopeKind: "contribution_principal", ScopeID: g.authority, StatutoryTargetID: g.authority, ReadFields: []string{"contributionSetup"}},
	}
}

type expiredDirectory135 struct {
	sourceGuard135
	last    string
	expired bool
	cause   error
}

func (g *expiredDirectory135) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	if in.Statutory != nil && in.Statutory.PersonID == g.last {
		g.expired = true
	}
	return g.contributionGuard.Decide(ctx, in)
}
func (g *expiredDirectory135) ValidateUse() error {
	if g.expired {
		return g.cause
	}
	return nil
}

type sourcePosts135 struct {
	st.StatutorySources
	candidates st.StatutoryCandidates
	fail       func(string, f.Period) error
}

func (s sourcePosts135) StatutoryCandidates(ctx context.Context, id string, span f.Period) ([]string, error) {
	return s.candidates.StatutoryCandidates(ctx, id, span)
}
func (s sourcePosts135) StatutoryPeriods(ctx context.Context, id string, span f.Period) ([]st.StatutoryPeriod, error) {
	if err := s.fail(id, span); err != nil {
		return nil, err
	}
	return s.StatutorySources.StatutoryPeriods(ctx, id, span)
}

type sourcePeople135 struct {
	person.StatutoryIdentities
	fail func(string) error
}

func (s sourcePeople135) StatutoryPerson(ctx context.Context, id string) (person.Summary, error) {
	if err := s.fail(id); err != nil {
		return person.Summary{}, err
	}
	return s.StatutoryIdentities.StatutoryPerson(ctx, id)
}

// The sources run on the actual M01/M04 data except at the specified call.
// M02 and the X03 decision remain the synthetic contracts of newContributionCase.
func TestContributionSourceErrors135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	const month = "2025-07"
	v := c.people[1]
	first := c.determine(v, month, "")
	var proof p.Source
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents == 0 {
			continue
		}
		row := c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
		if l.Kind == "pension" {
			proof = row
		}
	}
	saved := c.collect(v, month, c.quote(v, month))
	t.Logf("instance=%s assignment=%s assessment=%s result=%s proof=%s", c.s.Instance, v.main, first.Revision, saved.Result, proof.Revision)
	g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
	page := p.Browse{Purpose: "person", Page: 1, Account: g.account, BusinessAt: "2025-07-01"}
	var last string
	c.run(func(ctx context.Context) error {
		people, err := c.s.Choices(ctx, g, page)
		if err != nil {
			return err
		}
		if len(people.Items) != 2 || people.Items[0].ID == people.Items[1].ID {
			t.Fatal("positive control", len(people.Items))
		}
		last = people.Items[1].ID
		accounts, e := c.s.Choices(ctx, g, p.Browse{Purpose: "account", Page: 1, BusinessAt: page.BusinessAt})
		if e != nil {
			return e
		}
		if len(accounts.Items) != 2 {
			t.Fatal("two accounts", len(accounts.Items))
		}
		return c.s.CheckAdoption(ctx, saved.Result)
	})
	before := c.counts()
	cause := f.Fail(409, "OTHER_CONFLICT", "synthetic source")
	for _, tc := range []struct {
		name, source, op string
		at               int
		cause            error
	}{
		{"forged-marker", "posts", "check", 1, p.ChangedAdoption()},
		{"nested-join", "person", "check", 1, fmt.Errorf("mixed: %w", errors.Join(p.ChangedAdoption(), cause))},
		{"month-only", "posts", "check", 1, cause},
		{"incomplete-assignment", "posts", "check", 1, f.Fail(409, "ASSIGNMENT_CHANGED", "source")},
		{"person-first", "person", "check", 1, cause},
		{"person-again", "person", "check", 2, f.Fail(404, "OTHER_ABSENCE", "source")},
		{"person-last", "person", "check", 3, cause},
		{"purpose", "purpose", "check", 1, cause},
		{"purpose-revoked", "purpose", "check", 1, f.Fail(409, "TEST_REVOKED", "source")},
		{"purpose-unavailable", "purpose", "check", 1, f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "source")},
		{"joined", "purpose", "check", 1, errors.Join(f.Fail(403, "ACCESS_DENIED", "source"), cause)},
		{"scope", "posts", "check", 1, a.ErrReadScopeChanged},
		{"session", "purpose", "check", 1, f.Fail(401, "AUTH_REQUIRED", "source")},
		{"serialization", "person", "check", 1, &pgconn.PgError{Code: "40001"}},
		{"second-account", "posts", "account", 6, cause},
		{"monthly-capability", "posts", "assignment", 1, cause},
		{"list-first-posts", "posts", "person", 1, cause},
		{"list-second-posts", "posts", "person", 2, cause},
		{"list-first-identity", "person", "person", 1, cause},
		{"list-again", "person", "person", 2, f.Fail(403, "OTHER_REFUSAL", "source")},
		{"list-name", "person", "person", 3, f.Fail(404, "OTHER_ABSENCE", "source")},
		{"list-final", "person", "person", 4, f.Fail(404, "OTHER_ABSENCE", "source")},
		{"configuration", "principal", "principal", 1, cause},
		{"configuration-employer", "principal", "employer", 2, cause},
		{"eligibility", "purpose", "enrollment", 1, cause},
		{"single-account", "purpose", "balance", 1, cause},
		{"all-accounts", "posts", "balance", 1, f.Fail(403, "OTHER_REFUSAL", "source")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := *c.s
			seen := 0
			hit := func() error {
				seen++
				if seen == tc.at {
					return fmt.Errorf("fetch source: %w", tc.cause)
				}
				return nil
			}
			switch tc.source {
			case "posts":
				s.Posts = sourcePosts135{s.Posts, s.Posts.(st.StatutoryCandidates), func(id string, span f.Period) error {
					if tc.op == "assignment" && (span.From != "2025-07-01" || span.Until != "2025-08-01") {
						return nil
					}
					if tc.op == "person" && id != last || tc.op == "check" && (span.From != "2025-07-01" || span.Until != "2025-08-01") {
						return nil
					}
					return hit()
				}}
			case "person":
				s.People = sourcePeople135{s.People, func(id string) error {
					if tc.op == "person" && id != last {
						return nil
					}
					return hit()
				}}
			case "purpose", "principal":
				fn := s.Purpose
				if tc.source == "principal" {
					fn = s.Principal
				}
				fetch := func(ctx context.Context, g a.Guard, who string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
					if err := hit(); err != nil {
						return nil, err
					}
					return fn(ctx, g, who, in)
				}
				if tc.source == "principal" {
					s.Principal = fetch
				} else {
					s.Purpose = fetch
				}
			}
			var partial bool
			err := c.tx(func(ctx context.Context) error {
				switch tc.op {
				case "check":
					return s.CheckAdoption(ctx, saved.Result)
				case "balance":
					query := p.AssessmentQuery{Assignment: v.main, Month: month}
					if tc.name == "single-account" {
						query.Account, query.Person = g.account, v.person
					}
					out, e := s.Assessment(ctx, g, query)
					partial = !reflect.ValueOf(out).IsZero()
					return e
				default:
					in := page
					in.Purpose = tc.op
					if tc.op == "enrollment" {
						in.Person = v.person
					}
					if tc.source == "principal" || tc.op == "account" {
						in.Account = ""
					}
					out, e := s.Choices(ctx, g, in)
					partial = !reflect.ValueOf(out).IsZero()
					return e
				}
			})
			if seen < tc.at || !errors.Is(err, tc.cause) || partial || p.IsAdoptionChanged(err) {
				t.Fatalf("source calls=%d want=%d cause=%v got=%v partial=%t", seen, tc.at, tc.cause, err, partial)
			}
		})
	}
	if c.counts() != before {
		t.Fatal("source verification changed records")
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, saved.Result) })
	expired := &expiredDirectory135{sourceGuard135: g, last: last, cause: f.Fail(403, "ACCESS_DENIED", "expired grant")}
	err := c.tx(func(ctx context.Context) error {
		got, e := c.s.Choices(ctx, expired, page)
		if !reflect.ValueOf(got).IsZero() {
			t.Fatal("expired page exposed")
		}
		return e
	})
	if !expired.expired || !errors.Is(err, expired.cause) {
		t.Fatal("expired directory", err)
	}
	c.identityChecks135(g, page, last)
	c.mixedPurpose135(saved, g)
	c.verifySourceRevision135(saved)
	c.verifyChanged135(v, saved, proof)
	c.renewedProof135(v)
	c.originalTerms135()
}

func (c *contributionCase) changed135(result string) {
	c.t.Helper()
	err := c.tx(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, result) })
	if !p.IsAdoptionChanged(err) {
		c.t.Fatalf("not a confirmed change for %s: %v", result, err)
	}
}

type identityVersion135 struct {
	person.StatutoryIdentities
	id       string
	call, at int
	damage   func(*person.Summary)
}

func (s *identityVersion135) StatutoryPerson(ctx context.Context, id string) (person.Summary, error) {
	v, err := s.StatutoryIdentities.StatutoryPerson(ctx, id)
	if err == nil && id == s.id {
		s.call++
		if s.call == s.at {
			s.damage(&v)
		}
	}
	return v, err
}

func (c *contributionCase) identityChecks135(g sourceGuard135, page p.Browse, last string) {
	t := c.t
	for _, at := range []int{1, 2, 3, 4} {
		for _, damage := range []func(*person.Summary){
			func(v *person.Summary) { v.ID = f.NewID() },
			func(v *person.Summary) { v.SourceVersion = "" },
			func(v *person.Summary) { v.SourceVersion = f.NewID() },
		} {
			s := *c.s
			corrupt := &identityVersion135{StatutoryIdentities: s.People, id: last, at: at, damage: damage}
			s.People = corrupt
			err := c.tx(func(ctx context.Context) error {
				got, e := s.Choices(ctx, g, page)
				if !reflect.ValueOf(got).IsZero() {
					t.Fatal("identity mismatch returned a page", at)
				}
				return e
			})
			var fault *f.Fault
			if corrupt.call < at || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" {
				t.Fatal("wrong or mixed identity", at, err)
			}
		}
	}
	s := *c.s
	s.People = sourcePeople135{s.People, func(id string) error {
		if id == last {
			return f.Fail(404, "STATUTORY_PERSON", "已过保留期")
		}
		return nil
	}}
	c.run(func(ctx context.Context) error {
		got, e := s.Choices(ctx, g, page)
		if e == nil && (len(got.Items) != 1 || got.Items[0].ID == last) {
			t.Fatal("retention filter")
		}
		return e
	})
}

// Only the returned row is damaged. The original database remains immutable.
type brokenAdoptionTx135 struct {
	pgx.Tx
	missing string
	hit     bool
}
type brokenAdoptionRow135 struct {
	pgx.Row
	owner *brokenAdoptionTx135
}

func (tx *brokenAdoptionTx135) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, query, args...)
	if strings.Contains(query, "FROM contribution.adoption_line a LEFT JOIN contribution.collection") {
		return brokenAdoptionRow135{row, tx}
	}
	return row
}
func (r brokenAdoptionRow135) Scan(dst ...any) error {
	if err := r.Row.Scan(dst...); err != nil {
		return err
	}
	if !r.owner.hit && *dst[4].(*string) != "" && (r.owner.missing != "negative" || *dst[7].(*int64) < 0) {
		r.owner.hit = true
		switch r.owner.missing {
		case "proof":
			*dst[0].(*string) = ""
		case "allocation", "negative":
			*dst[4].(*string) = ""
		case "revision":
			*dst[5].(*string) = f.NewID()
		case "amount":
			*dst[7].(*int64)++
		}
	}
	return nil
}
func (c *contributionCase) verifyChanged135(v *contributor, saved p.AllocationResult, proof p.Source) {
	t := c.t
	old := saved.Quote.Obligation
	updated := c.evidence(v, old.Month, "pension", *proof.Proof.Amount, proof)
	t.Logf("proof replacement=%s adopted=%s result=%s", updated.Revision, proof.Revision, saved.Result)
	before := c.counts()
	c.changed135(saved.Result)
	c.checkBrokenLedger135(saved)
	for _, damage := range []string{"proof", "allocation", "revision", "amount"} {
		var probe *brokenAdoptionTx135
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe = &brokenAdoptionTx135{Tx: tx, missing: damage}
			return c.s.CheckAdoption(dbtx.With(ctx, probe), saved.Result)
		})
		if probe == nil || !probe.hit || err == nil || p.IsAdoptionChanged(err) {
			t.Fatal("incomplete adoption", damage, err)
		}
	}
	late := f.Fail(403, "OTHER_REFUSAL", "synthetic private message")
	g := &interrupt135{contributionGuard: c.g, atCheck: 2, fail: func() error { return late }}
	err := c.tx(func(ctx context.Context) error { return c.s.WithGuard(g).CheckAdoption(ctx, saved.Result) })
	if g.checks != 2 || p.IsAdoptionChanged(err) || !errors.Is(err, late) {
		t.Fatal("late refusal", g.checks, err)
	}
	c.run(func(ctx context.Context) error {
		got, e := c.s.Adoption(ctx, saved.Result)
		if e == nil && !reflect.DeepEqual(got, saved) {
			t.Fatal("changed original allocation")
		}
		return e
	})
	if c.counts() != before {
		t.Fatal("changed proof reissued a deduction")
	}
}

func (c *contributionCase) renewedProof135(v *contributor) {
	const month = "2025-08"
	t := c.t
	c.determine(v, month, "")
	var prior p.Source
	for _, line := range c.quote(v, month).Lines {
		if line.EmployeeCents == 0 {
			continue
		}
		doc := c.evidence(v, month, line.Kind, line.EmployeeCents, p.Source{})
		if line.Kind == "pension" {
			prior = doc
		}
	}
	original := c.collect(v, month, c.quote(v, month))
	req := p.ReverseRequest{Person: v.person, Month: month, Original: original.Result, Result: f.NewID(), Revision: original.Quote.Obligation.Revision, Lines: original.Lines, DeltaCents: -original.DeltaCents}
	c.run(func(ctx context.Context) error { _, e := c.s.Reverse(ctx, req); return e })
	updated := c.evidence(v, month, "pension", *prior.Proof.Amount, prior)
	q := c.quote(v, month)
	in := apply135(q)
	in.Previous = req.Result
	before := c.counts()
	var probe *brokenAdoptionTx135
	err := c.tx(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return e
		}
		probe = &brokenAdoptionTx135{Tx: tx, missing: "negative"}
		got, e := c.s.ReserveAndApply(dbtx.With(ctx, probe), in)
		if !reflect.ValueOf(got).IsZero() {
			t.Fatal("incomplete reversal reused")
		}
		return e
	})
	if probe == nil || !probe.hit || err == nil || p.IsAdoptionChanged(err) || before != c.counts() {
		t.Fatal("missing negative on renewal", err)
	}
	current := c.collect(v, month, q, req.Result)
	for i, l := range current.Lines {
		if l.Carried || l.Original != "" || l.ID == original.Lines[i].ID {
			t.Fatal("released payroll reused")
		}
	}
	c.changed135(original.Result)
	c.changed135(req.Result)
	for _, id := range []string{original.Result, req.Result} {
		var probe *brokenAdoptionTx135
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe = &brokenAdoptionTx135{Tx: tx, missing: "negative"}
			return c.s.CheckAdoption(dbtx.With(ctx, probe), id)
		})
		if probe == nil || !probe.hit || err == nil || p.IsAdoptionChanged(err) {
			t.Fatal("missing negative allocation", id, err)
		}
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, current.Result) })
	t.Logf("release=%s reversal=%s proof=%s renewal=%s", original.Result, req.Result, updated.Revision, current.Result)
}

// The service may see a different but internally consistent current
// identity or declaration. A late error still takes priority over a change.
type changedPerson135 struct {
	person.StatutoryIdentities
	version string
	final   error
	seen    int
}

func (r *changedPerson135) StatutoryPerson(ctx context.Context, id string) (person.Summary, error) {
	r.seen++
	if r.final != nil && r.seen == 3 {
		return person.Summary{}, r.final
	}
	got, e := r.StatutoryIdentities.StatutoryPerson(ctx, id)
	if e == nil {
		got.SourceVersion = r.version
	}
	return got, e
}

func (c *contributionCase) verifySourceRevision135(saved p.AllocationResult) {
	t := c.t
	for _, kind := range []string{"person", "purpose"} {
		for _, late := range []error{nil, f.Fail(409, "UNVERIFIED", "synthetic private message")} {
			s := *c.s
			identity := &changedPerson135{StatutoryIdentities: s.People, final: late}
			next := f.NewID()
			if kind == "purpose" {
				c.run(func(ctx context.Context) error {
					who, e := s.People.StatutoryPerson(ctx, saved.Quote.Obligation.Person)
					identity.version = who.SourceVersion
					return e
				})
				s.Purpose = func(ctx context.Context, g a.Guard, id string, q org.PurposeCheck) ([]org.LegalAdoption, error) {
					got, e := c.s.Purpose(ctx, g, id, q)
					if e == nil {
						got[0].PurposeVersion = next
					}
					return got, e
				}
			} else {
				identity.version = next
			}
			s.People = identity
			err := c.tx(func(ctx context.Context) error { return s.CheckAdoption(ctx, saved.Result) })
			if kind == "person" {
				// A randomly substituted version is not a verified new head.
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || p.IsAdoptionChanged(err) {
					t.Fatal("错误人员头未待核", err)
				}
				continue
			}
			if identity.seen != 3 || p.IsAdoptionChanged(err) != (late == nil) || late != nil && !errors.Is(err, late) {
				t.Fatal("source version", kind, identity.seen, err)
			}
		}
	}
}

// Replace the source in the assignment projection, without rewriting
// immutable rows in the test database.
type wrongAssignment135 struct {
	reads         map[string]int
	secondaryOnly bool
	gap           bool
	employment    bool
	pgx.Tx
	hit bool
}

func (tx *wrongAssignment135) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM contribution.assignment_use WHERE") && strings.Contains(sql, "assignment_source::text") {
		if tx.reads != nil {
			revision := args[1].(string)
			tx.reads[revision]++
			if tx.reads[revision] == 1 {
				return tx.Tx.Query(ctx, sql, args...)
			}
		}
		tx.hit = true
		if tx.gap {
			sql = strings.Replace(sql, "lower(period)::text", "(lower(period)+1)::text", 1)
			return tx.Tx.Query(ctx, sql, args...)
		}
		field := "assignment_source"
		if tx.employment {
			field = "employment_id"
		}
		replacement := "gen_random_uuid()::text"
		if tx.secondaryOnly {
			replacement = "CASE WHEN assignment_id=(SELECT assignment_id FROM contribution.obligation WHERE instance_id=$1 AND revision=$2) THEN " + field + " ELSE gen_random_uuid() END::text"
		}
		sql = strings.Replace(sql, field+"::text", replacement, 1)
	}
	return tx.Tx.Query(ctx, sql, args...)
}

func (c *contributionCase) checkSecondary135(result string) {
	for _, kind := range []string{"assignment", "employment", "gap"} {
		var probe *wrongAssignment135
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe = &wrongAssignment135{Tx: tx, secondaryOnly: true, employment: kind == "employment", gap: kind == "gap"}
			return c.s.CheckAdoption(dbtx.With(ctx, probe), result)
		})
		var fault *f.Fault
		if probe == nil || !probe.hit || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_UNAVAILABLE" || p.IsAdoptionChanged(err) {
			c.t.Error("secondary original", result, kind, err)
		}
	}
	cause := f.Fail(409, "ASSIGNMENT_CHANGED", "opaque source")
	s := *c.s
	terms := &lateOriginal135{StatutorySources: s.Posts, cause: cause}
	s.Posts = terms
	err := c.tx(func(ctx context.Context) error { return s.CheckAdoption(ctx, result) })
	if terms.calls != 2 || !errors.Is(err, cause) || p.IsAdoptionChanged(err) {
		c.t.Fatal("second original source failure", terms.calls, err)
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, result) })
}

func (c *contributionCase) checkBrokenLedger135(saved p.AllocationResult) {
	t := c.t
	t.Helper()
	for _, kind := range []string{"orphan", "wrong-assignment"} {
		stop := errors.New("rollback synthetic discrepancy")
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe := &wrongAssignment135{Tx: tx}
			switch kind {
			case "orphan":
				line := saved.Lines[0]
				_, e = tx.Exec(ctx, `INSERT INTO contribution.collection(instance_id,id,obligation_id,revision,source_kind,movement_id,source_line,cents)
 VALUES($1,$2,$3,$4,'payroll',$5,$6,1)`, c.s.Instance, f.NewID(), line.Obligation, line.Revision, f.NewID(), f.NewID())
				if e != nil {
					return e
				}
			case "wrong-assignment":
				ctx = dbtx.With(ctx, probe)
			}
			e = c.s.CheckAdoption(ctx, saved.Result)
			if kind == "wrong-assignment" && !probe.hit || e == nil || p.IsAdoptionChanged(e) {
				t.Fatal("broken original misclassified", kind, e)
			}
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Code != "CONTRIBUTION_UNAVAILABLE" {
				t.Fatal("unexpected fault for incomplete original", kind, e)
			}
			return stop
		})
		if err != stop {
			t.Fatal(kind, err)
		}
	}
}

func (c *contributionCase) failVersion135(id string, n int, fn func(context.Context, *contrib.Store) bool) {
	c.t.Helper()
	s := *c.s
	reader := &identityVersion135{StatutoryIdentities: s.People, id: id, at: n, damage: func(v *person.Summary) { v.SourceVersion = f.NewID() }}
	s.People = reader
	before := c.counts()
	stop := errors.New("expected failure")
	err := c.tx(func(ctx context.Context) error {
		if !fn(ctx, &s) {
			c.t.Fatal("unexpected acceptance or partial result", n)
		}
		return stop
	})
	if err != stop || reader.call != n || before != c.counts() {
		c.t.Fatal("wrong version boundary", n, reader.call, err)
	}
}

func (c *contributionCase) mixedPurpose135(saved p.AllocationResult, g sourceGuard135) {
	t := c.t
	for _, entity := range []bool{true, false} {
		s := *c.s
		var roles []string
		mix := func(ctx context.Context, guard a.Guard, id string, q org.PurposeCheck) ([]org.LegalAdoption, error) {
			fetch := c.s.Purpose
			if q.BU == "" {
				fetch = c.s.Principal
				roles = append(roles, q.Role)
			}
			refs, err := fetch(ctx, guard, id, q)
			if err != nil || q.BU == "" && q.Role != "employer" {
				return refs, err
			}
			first, second := refs[0], refs[0]
			if entity {
				second.EntityVersion = f.NewID()
			} else {
				second.PurposeVersion = f.NewID()
			}
			if q.BU == "" {
				return []org.LegalAdoption{second}, nil
			}
			first.Until, second.From = "2025-07-15", "2025-07-15"
			return []org.LegalAdoption{first, second}, nil
		}
		s.Purpose, s.Principal = mix, mix
		for _, check := range []bool{false, true} {
			err := c.tx(func(ctx context.Context) error {
				if check {
					return s.CheckAdoption(ctx, saved.Result)
				}
				got, e := s.Choices(ctx, g, p.Browse{Purpose: "employer", Page: 1, BusinessAt: "2025-07-01"})
				if !reflect.DeepEqual(roles, []string{"contribution", "employer"}) || !reflect.ValueOf(got).IsZero() {
					t.Fatal("mixed principal page", roles)
				}
				return e
			})
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || p.IsAdoptionChanged(err) {
				t.Fatal("mixed purpose", entity, check, err)
			}
		}
	}
}

func (s sourcePosts135) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	return s.StatutorySources.(st.OriginalStatutorySources).OriginalStatutoryPeriod(ctx, v)
}

// Retention is checked by M01 against wall time even under the identity lock.
// A last read can expire the person after their first job was selected.
func (c *contributionCase) retention135() {
	t := c.t
	first, second := c.people[0].person, c.people[1].person
	g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
	for _, tc := range []struct {
		purpose string
		at      int
		only    string
		want    int
	}{
		{"assignment", 0, "", 3}, {"assignment", 5, "", 1}, {"enrollment", 3, first, 0}, {"account", 4, first, 0}, {"account", 4, "", 2},
	} {
		s := *c.s
		seen := 0
		s.People = sourcePeople135{s.People, func(id string) error {
			if id == first {
				seen++
				if tc.at > 0 && seen >= tc.at {
					return f.Fail(404, "STATUTORY_PERSON", "已过保留期")
				}
			}
			return nil
		}}
		in := p.Browse{Purpose: tc.purpose, Page: 1, Person: tc.only, Account: g.account, BusinessAt: "2025-07-01"}
		if tc.purpose == "account" {
			in.Account = ""
		}
		c.run(func(ctx context.Context) error {
			got, err := s.Choices(ctx, g, in)
			if err != nil {
				return err
			}
			if seen < tc.at || len(got.Items) != tc.want || tc.purpose == "assignment" && tc.at > 0 && got.Items[0].Person != second {
				t.Error("retention", tc.purpose, tc.at, tc.only, seen, len(got.Items))
			}
			return nil
		})
	}
}

// Compare immutable evidence after real M04 movements. The new source splits
// July into adjacent placements even though the location is unchanged.
func (c *contributionCase) originalTerms135() {
	t, b := c.t, c.h.b
	who := c.people[0]
	posts := c.s.Posts
	verify := posts.(st.OriginalStatutorySources)
	term := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	jobs := func(person string) []st.StatutoryPeriod {
		var out []st.StatutoryPeriod
		c.run(func(ctx context.Context) error {
			var err error
			out, err = posts.StatutoryPeriods(ctx, person, term)
			return err
		})
		return out
	}
	before := jobs(who.person)
	if len(before) != 2 {
		t.Fatal("original assignments")
	}
	primary, secondary := before[0], before[1]
	if primary.Assignment != who.main {
		primary, secondary = secondary, primary
	}
	other := jobs(c.people[1].person)[0]
	assert := func(v st.StatutoryPeriod, want bool) {
		t.Helper()
		c.run(func(ctx context.Context) error {
			got, e := verify.OriginalStatutoryPeriod(ctx, v)
			if e == nil && got != want {
				t.Fatalf("original term %+v got %t", v, got)
			}
			return e
		})
	}
	assert(primary, true)
	assert(secondary, true)
	part := secondary
	part.From, part.Until = "2025-07-05", "2025-07-10"
	assert(part, true)
	c.run(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return e
		}
		probe := &unpublished135{Tx: tx}
		got, e := verify.OriginalStatutoryPeriod(dbtx.With(ctx, probe), part)
		if got || !probe.hit {
			t.Fatal("unpublished original", got, probe.hit)
		}
		return e
	})
	otherEmployer := c.h.create("SH323", "CN", "legal_person")["id"].(string)
	otherBU := b.call("POST", "/api/v1/business-units", createBody("SH323", "2024-01-01"), f.NewID(), 201)["buId"].(string)
	otherLocation := b.call("POST", "/api/v1/locations", planBody{"code": "SH323", "name": "独立地点", "countryRegionId": c.h.countries["MO"], "addressLine": "一号", "operationType": "CREATE", "operationReason": "NEW_LOCATION"}, f.NewID(), 201)["locationId"].(string)

	for _, change := range []func(*st.StatutoryPeriod){
		func(v *st.StatutoryPeriod) { v.Employment = other.Employment },
		func(v *st.StatutoryPeriod) { v.Person = other.Person },
		func(v *st.StatutoryPeriod) { v.Employer = otherEmployer },
		func(v *st.StatutoryPeriod) { v.Assignment = primary.Assignment },
		func(v *st.StatutoryPeriod) { v.Source = primary.Source },
		func(v *st.StatutoryPeriod) { v.BU = otherBU },
		func(v *st.StatutoryPeriod) { v.BU = "" },
		func(v *st.StatutoryPeriod) { v.Location = otherLocation },
		func(v *st.StatutoryPeriod) { v.From = "2025-06-30" },
		func(v *st.StatutoryPeriod) { v.Until = "" },
	} {
		x := secondary
		change(&x)
		assert(x, false)
	}
	path := "/api/v1/assignments/" + secondary.Assignment
	policies := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policies["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": term.From}}, f.NewID(), 200)
	body := departmentCreateBody("SH322", c.bu)
	body["effectiveDate"] = term.From
	dep := b.call("POST", "/api/v1/departments", body, f.NewID(), 201)["departmentId"]
	b.call("POST", path+"/transfers", planBody{"expectedSourceVersion": secondary.Source, "businessDate": "2025-07-15", "department": dep, "job": c.job, "notice": "原件核验合成调动"}, f.NewID(), 200)
	var moved []st.StatutoryPeriod
	for _, v := range jobs(who.person) {
		if v.Assignment == secondary.Assignment {
			moved = append(moved, v)
		}
	}
	if len(moved) != 2 || moved[0].Source == secondary.Source || moved[0].Until != "2025-07-15" || moved[1].From != moved[0].Until || moved[1].Location != moved[0].Location {
		t.Fatal("split placement", moved)
	}
	for _, post := range moved {
		assert(post, true)
	}
	across := secondary
	across.Source = moved[0].Source
	assert(across, false)
	assert(secondary, true)
	b.call("POST", path+"/end", planBody{"date": "2025-07-22", "meaning": "first-inactive", "expectedSourceVersion": moved[0].Source, "notice": "合成兼岗届满"}, f.NewID(), 200)
	var ended st.StatutoryPeriod
	for _, v := range jobs(who.person) {
		if v.Assignment == secondary.Assignment {
			ended = v
		}
	}
	if ended.Until != "2025-07-22" || ended.Source == moved[0].Source {
		t.Fatal("exit version", ended)
	}
	assert(ended, true)
	extended := ended
	extended.Until = "2025-07-23"
	assert(extended, false)
	assert(secondary, true)
	assert(moved[1], true)
	g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
	c.run(func(ctx context.Context) error {
		got, e := c.s.Choices(ctx, g, p.Browse{Purpose: "enrollment", Person: who.person, Account: g.account, BusinessAt: term.From, Page: 1})
		if e == nil && (got.Page != 1 || len(got.Items) != 0) {
			t.Fatal("short real assignment", len(got.Items))
		}
		return e
	})
	// A valid different employer is a business exclusion, not a failed verification.
	row := primary
	row.Employer = otherEmployer
	row.Until = "2025-07-02"
	s := *c.s
	s.Posts = orderedRoster135{ids: []string{who.person}, posts: map[string][]st.StatutoryPeriod{who.person: {row}}}
	c.run(func(ctx context.Context) error {
		got, e := s.Choices(ctx, g, p.Browse{Purpose: "person", Person: who.person, Account: g.account, BusinessAt: term.From, Page: 1})
		if e == nil && (got.Page != 1 || len(got.Items) != 0) {
			t.Fatal("different employer", len(got.Items))
		}
		return e
	})
	t.Logf("original assignment=%s before=%s transferred=%s ended=%s", secondary.Assignment, secondary.Source, moved[0].Source, ended.Source)
}

// Extend only the directory projection to exercise the page boundary.
type expandedRoster135 struct {
	st.StatutorySources
	candidates st.StatutoryCandidates
	extra      []string
	reverse    bool
}

func (s expandedRoster135) StatutoryPeriods(ctx context.Context, id string, span f.Period) ([]st.StatutoryPeriod, error) {
	rows, err := s.StatutorySources.StatutoryPeriods(ctx, id, span)
	if err != nil || len(rows) != 2 {
		return rows, err
	}
	if s.reverse {
		rows[0], rows[1] = rows[1], rows[0]
	}
	for i, key := range s.extra {
		v := rows[0]
		v.Assignment = key
		v.RecordNumber = i + 3
		rows = append(rows, v)
	}
	return rows, nil
}

type scopedRoster135 struct {
	sourceGuard135
	grants []a.Grant
}

func (g scopedRoster135) Grants() []a.Grant { return g.grants }

type finalRoster135 struct {
	*interrupt135
	grants []a.Grant
}

func (g finalRoster135) Grants() []a.Grant { return g.grants }

var _ st.StatutoryCandidates = expandedRoster135{}
var _ st.OriginalStatutorySources = expandedRoster135{}
var _ st.StatutoryCandidates = sourcePosts135{}
var _ st.OriginalStatutorySources = sourcePosts135{}
var _ st.StatutoryCandidates = (*inconsistentPost135)(nil)
var _ st.OriginalStatutorySources = (*inconsistentPost135)(nil)

func (c *contributionCase) rosterLimits135() {
	t := c.t
	first, second := c.people[0].person, c.people[1].person
	g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
	in := p.Browse{Purpose: "assignment", Page: 1, Account: g.account, Person: first, BusinessAt: "2025-07-01"}
	cause := f.Fail(403, "ACCESS_DENIED", "use expired")
	final := finalRoster135{&interrupt135{contributionGuard: c.g, fail: func() error { return cause }}, g.Grants()}
	c.run(func(ctx context.Context) error {
		out, e := c.s.Choices(ctx, final, in)
		if e == nil && len(out.Items) != 2 {
			t.Fatal("final authorization control")
		}
		return e
	})
	final.afterDecision = final.decisions
	final.decisions = 0
	c.rolledBack(cause, func(ctx context.Context) error {
		out, e := c.s.Choices(ctx, final, in)
		if !reflect.ValueOf(out).IsZero() || final.decisions == 0 || final.decisions != final.afterDecision {
			t.Fatal("last decision expiry", final.decisions)
		}
		return e
	})
	for _, wide := range []bool{false, true} {
		roster := expandedRoster135{StatutorySources: c.s.Posts, candidates: c.s.Posts.(st.StatutoryCandidates)}
		if wide {
			for i := 0; i < 19; i++ {
				roster.extra = append(roster.extra, f.NewID())
			}
		}
		for _, reverse := range []bool{false, true} {
			roster.reverse = reverse
			for _, expire := range []bool{false, true} {
				for _, page := range []int{1, 2} {
					in.Page = page
					seen := 0
					s := *c.s
					s.Posts = roster
					s.People = sourcePeople135{s.People, func(id string) error {
						if id == first {
							seen++
							if expire && seen >= 5+len(roster.extra) {
								return f.Fail(404, "STATUTORY_PERSON", "over retention")
							}
						}
						return nil
					}}
					c.run(func(ctx context.Context) error {
						out, e := s.Choices(ctx, g, in)
						if e != nil {
							return e
						}
						want := 2 + len(roster.extra)
						if expire {
							want = 0
						}
						if seen != 5+len(roster.extra) || len(out.Items) != min(20, max(0, want-20*(page-1))) || out.HasMore != (want > 20*page) {
							t.Fatal("retention page", wide, reverse, expire, page, seen, len(out.Items), out.HasMore)
						}
						return nil
					})
				}
			}
		}
	}
	c.remainingRows135(g)
	// In the first account only the primary witness is authorized. The
	// second may use a different witness but cannot lend it to the first.
	left, right := g.account, g.housing
	if left > right {
		left, right = right, left
	}
	grant := func(id, person string) a.Grant {
		return a.Grant{Action: "contribution.read", ScopeKind: "contribution_account", ScopeID: id, ReadFields: []string{"contributionBasis"}, StatutoryTargetID: id, StatutoryPersonID: person}
	}
	for _, mode := range []string{"only-right", "both", "neither", "filtered", "unavailable"} {
		roles := []a.Grant{grant(left, first), grant(right, first)}
		if mode != "neither" {
			roles = append(roles, grant(right, second))
		}
		if mode == "both" {
			roles = append(roles, grant(left, second))
		}
		request := p.Browse{Purpose: "account", Page: 1, BusinessAt: in.BusinessAt}
		if mode == "filtered" {
			request.Assignment = c.people[0].main
		}
		count, other := 0, 0
		s := *c.s
		late := f.Fail(409, "UNKNOWN_PERSON_STATUS", "cannot verify")
		s.People = sourcePeople135{s.People, func(id string) error {
			if id == first {
				count++
				if count >= 4 {
					return f.Fail(404, "STATUTORY_PERSON", "expired")
				}
			} else if id == second {
				other++
				if mode == "unavailable" && count >= 4 {
					return late
				}
			}
			return nil
		}}
		err := c.tx(func(ctx context.Context) error {
			got, e := s.Choices(ctx, scopedRoster135{g, roles}, request)
			if e != nil {
				if !reflect.ValueOf(got).IsZero() {
					t.Fatal("partial account")
				}
				return e
			}
			var ids []string
			for _, item := range got.Items {
				ids = append(ids, item.ID)
			}
			var want []string
			if mode == "only-right" {
				want = []string{right}
			} else if mode == "both" {
				want = []string{left, right}
			}
			if !reflect.DeepEqual(ids, want) {
				t.Fatal("account after expiration", mode, ids)
			}
			return nil
		})
		if mode == "unavailable" {
			if !errors.Is(err, late) || other == 0 || count < 4 {
				t.Fatal("unavailable witness", err)
			}
		} else if err != nil || count < 4 {
			t.Fatal("account witness", mode, count, other, err)
		}
	}
}

type lateOriginal135 struct {
	st.StatutorySources
	calls int
	cause error
}

func (s *lateOriginal135) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	s.calls++
	if s.calls == 2 {
		return false, s.cause
	}
	return s.StatutorySources.(st.OriginalStatutorySources).OriginalStatutoryPeriod(ctx, v)
}

func (s *inconsistentPost135) StatutoryCandidates(ctx context.Context, id string, period f.Period) ([]string, error) {
	return s.StatutorySources.(st.StatutoryCandidates).StatutoryCandidates(ctx, id, period)
}

// Change only the live assignment. Originals still come from M04.
type inconsistentPost135 struct {
	checked   int
	at, calls int
	st.StatutorySources
	assignment string
	change     func(*st.StatutoryPeriod)
	hit        bool
}

func (s *inconsistentPost135) StatutoryPeriods(ctx context.Context, id string, span f.Period) ([]st.StatutoryPeriod, error) {
	rows, err := s.StatutorySources.StatutoryPeriods(ctx, id, span)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].Assignment == s.assignment {
			s.calls++
			if s.at > 0 && s.calls != s.at {
				continue
			}
			s.hit = true
			s.change(&rows[i])
		}
	}
	return rows, nil
}
func (s *inconsistentPost135) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	if s.hit && v.Assignment == s.assignment {
		s.checked++
	}
	return s.StatutorySources.(st.OriginalStatutorySources).OriginalStatutoryPeriod(ctx, v)
}
func (c *contributionCase) currentAssignment135(result string, again bool) {
	c.t.Helper()
	terms := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	var other st.StatutoryPeriod
	c.run(func(ctx context.Context) error {
		posts, err := c.s.Posts.StatutoryPeriods(ctx, c.people[1].person, terms)
		if err == nil {
			other = posts[0]
		}
		return err
	})
	badLocation, badEmployer := f.NewID(), f.NewID()
	for _, assignment := range c.people[0].jobs {
		for kind, change := range map[string]func(*st.StatutoryPeriod){
			"employment": func(v *st.StatutoryPeriod) { v.Employment = other.Employment },
			"source":     func(v *st.StatutoryPeriod) { v.Source = other.Source },
			"bu":         func(v *st.StatutoryPeriod) { v.BU = "" },
			"location":   func(v *st.StatutoryPeriod) { v.Location = badLocation },
			"employer":   func(v *st.StatutoryPeriod) { v.Employer = badEmployer },
			"person":     func(v *st.StatutoryPeriod) { v.Person = other.Person },
		} {
			for _, at := range []int{0, 1, 2, 3} {
				if again && at != 0 {
					continue
				}
				s := *c.s
				bad := &inconsistentPost135{StatutorySources: s.Posts, assignment: assignment, change: change, at: at}
				if at == 3 {
					bad.at = 0
				}
				s.Posts = bad
				err := c.tx(func(ctx context.Context) error {
					if at == 0 {
						return s.CheckAdoption(ctx, result)
					}
					g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
					got, e := s.Choices(ctx, g, p.Browse{Purpose: "assignment", Page: 1, Account: g.account, Person: c.people[0].person, BusinessAt: "2025-07-01"})
					if !reflect.ValueOf(got).IsZero() {
						c.t.Fatal("partial current roster", kind, at)
					}
					return e
				})
				var fault *f.Fault
				if (at == 3 && kind != "person" && (bad.calls != 2 || bad.checked != 1)) || !bad.hit || bad.calls < bad.at || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || p.IsAdoptionChanged(err) {
					c.t.Error("inconsistent current", result, kind, again, assignment, at, bad.calls, bad.hit, err)
				}
			}
		}
	}
}

type unpublished135 struct {
	pgx.Tx
	hit bool
}

func (tx *unpublished135) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FROM staffing.assignment_publication p") {
		tx.hit = true
		sql = strings.Replace(sql, "FROM staffing.assignment_publication p", "FROM (SELECT * FROM staffing.assignment_publication WHERE false) p", 1)
	}
	return tx.Tx.QueryRow(ctx, sql, args...)
}

func (s expandedRoster135) StatutoryCandidates(ctx context.Context, id string, period f.Period) ([]string, error) {
	return s.candidates.StatutoryCandidates(ctx, id, period)
}

// Deterministic index positions: 19 other assignments, both jobs of A,
// then B and the job following B. Only the outer roster is synthetic.
type orderedRoster135 struct {
	ids   []string
	posts map[string][]st.StatutoryPeriod
}

func (s orderedRoster135) StatutoryCandidates(context.Context, string, f.Period) ([]string, error) {
	return append([]string{}, s.ids...), nil
}
func (s orderedRoster135) StatutoryPeriods(_ context.Context, id string, span f.Period) ([]st.StatutoryPeriod, error) {
	if span != (f.Period{From: "2025-07-01", Until: "2025-07-02"}) {
		return nil, errors.New("wrong directory period")
	}
	return s.posts[id], nil
}
func (s orderedRoster135) OriginalStatutoryPeriod(_ context.Context, v st.StatutoryPeriod) (bool, error) {
	for _, post := range s.posts[v.Person] {
		if post == v {
			return true, nil
		}
	}
	return false, nil
}

type orderedPeople135 struct {
	person.StatutoryIdentities
	rows map[string]person.Summary
	id   string
	seen int
}

func (s *orderedPeople135) StatutoryPerson(_ context.Context, id string) (person.Summary, error) {
	if id == s.id {
		s.seen++
		if s.seen >= 5 {
			return person.Summary{}, f.Fail(404, "STATUTORY_PERSON", "expired")
		}
	}
	return s.rows[id], nil
}
func (c *contributionCase) remainingRows135(g sourceGuard135) {
	t := c.t
	roster := orderedRoster135{posts: map[string][]st.StatutoryPeriod{}}
	people := orderedPeople135{rows: map[string]person.Summary{}}
	var expected []string
	for i := 1; i <= 22; i++ {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		roster.ids = append(roster.ids, id)
		people.rows[id] = person.Summary{ID: id, SourceVersion: f.NewID(), Name: fmt.Sprintf("合成人员%d", i)}
		post := st.StatutoryPeriod{Period: f.Period{From: "2025-07-01", Until: "2025-07-02"}, TermFrom: "2024-01-01", Person: id, Employer: c.entity, Employment: f.NewID(), Assignment: f.NewID(), Source: f.NewID(), BU: c.bu}
		roster.posts[id] = []st.StatutoryPeriod{post}
		if i == 20 {
			people.id = id
			post.RecordNumber++
			post.Assignment, post.Source = f.NewID(), f.NewID()
			roster.posts[id] = append(roster.posts[id], post)
		} else {
			expected = append(expected, post.Assignment)
		}
	}
	s := *c.s
	s.Posts, s.People = roster, &people
	for page := 1; page <= 2; page++ {
		people.seen = 0
		c.run(func(ctx context.Context) error {
			out, e := s.Choices(ctx, g, p.Browse{Purpose: "assignment", Page: page, Account: g.account, BusinessAt: "2025-07-01"})
			if e != nil {
				return e
			}
			var got []string
			for _, v := range out.Items {
				if v.Person == people.id {
					t.Fatal("expired row")
				}
				got = append(got, v.Assignment)
			}
			if people.seen != 5 || !reflect.DeepEqual(got, expected[20*(page-1):min(20*page, len(expected))]) || out.HasMore != (page == 1) {
				t.Fatal("remaining assignments", page, got, people.seen)
			}
			return nil
		})
	}
}

func (s expandedRoster135) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	for _, key := range s.extra {
		if v.Assignment == key {
			return true, nil
		}
	}
	return s.StatutorySources.(st.OriginalStatutorySources).OriginalStatutoryPeriod(ctx, v)
}

// A second projection of an already validated revision would be unverified.
// The normal and the reassessed path must each read every revision once.
func (c *contributionCase) oncePerRevision135(result, original, head string) {
	for _, gap := range []bool{false, true} {
		var probe *wrongAssignment135
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe = &wrongAssignment135{Tx: tx, reads: map[string]int{}, gap: gap, secondaryOnly: true, employment: true}
			return c.s.CheckAdoption(dbtx.With(ctx, probe), result)
		})
		if probe == nil {
			c.t.Fatal(err)
		}
		want := map[string]int{original: 1}
		if head != "" {
			want[head] = 1
		}
		if probe.hit || !reflect.DeepEqual(probe.reads, want) || head == "" && err != nil || head != "" && !p.IsAdoptionChanged(err) {
			c.t.Error("read originals", result, gap, probe.reads, probe.hit, err)
		}
	}
}
