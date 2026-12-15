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
	return []a.Grant{{Action: "contribution.read", ScopeKind: "contribution_account_all", StatutoryTargetID: g.housing}, {Action: "contribution.read", ScopeKind: "contribution_account_all", StatutoryTargetID: g.account}, {Action: "contribution.setup.read", ScopeKind: "contribution_principal", StatutoryTargetID: g.authority}}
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
		{"second-account", "posts", "account", 4, cause},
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
			if identity.seen != 3 || p.IsAdoptionChanged(err) != (late == nil) || late != nil && !errors.Is(err, late) {
				t.Fatal("source version", kind, identity.seen, err)
			}
		}
	}
}

// Replace the source in the assignment projection, without rewriting
// immutable rows in the test database.
type wrongAssignment135 struct {
	secondaryOnly bool
	employment    bool
	pgx.Tx
	hit bool
}

func (tx *wrongAssignment135) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM contribution.assignment_use WHERE") && strings.Contains(sql, "assignment_source::text") {
		tx.hit = true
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
	for _, employment := range []bool{false, true} {
		var probe *wrongAssignment135
		err := c.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe = &wrongAssignment135{Tx: tx, secondaryOnly: true, employment: employment}
			return c.s.CheckAdoption(dbtx.With(ctx, probe), result)
		})
		var fault *f.Fault
		if probe == nil || !probe.hit || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_UNAVAILABLE" || p.IsAdoptionChanged(err) {
			c.t.Error("secondary original", result, employment, err)
		}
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

func (s sourcePosts135) OriginalPayPeriods(ctx context.Context, id, version string, period f.Period) ([]f.Period, error) {
	return s.StatutorySources.(st.PayAssignments).OriginalPayPeriods(ctx, id, version, period)
}
func (s sourcePosts135) SamePayPerson(ctx context.Context, ids []string) (bool, error) {
	return s.StatutorySources.(st.PayPersonMatcher).SamePayPerson(ctx, ids)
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
