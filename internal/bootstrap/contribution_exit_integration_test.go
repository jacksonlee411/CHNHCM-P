//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"reflect"
	"slices"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type vacancyPosts135 struct {
	st.StatutorySources
	st.OriginalStatutorySources
	vacant       func(context.Context, string, f.Period, []string) (bool, error)
	year         func(context.Context, string, string, f.Period) ([]f.Period, error)
	hide         bool
	calls, years int
	ids          []string
}

func (s *vacancyPosts135) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	posts, err := s.StatutorySources.StatutoryPeriods(ctx, person, period)
	if s.hide {
		return nil, err
	}
	return posts, err
}
func (s *vacancyPosts135) StatutoryMonthVacant(ctx context.Context, id string, period f.Period, ids []string) (bool, error) {
	s.calls++
	s.ids = slices.Clone(ids)
	return s.vacant(ctx, id, period, ids)
}
func (s *vacancyPosts135) OriginalPayPeriods(ctx context.Context, id, version string, period f.Period) ([]f.Period, error) {
	s.years++
	return s.year(ctx, id, version, period)
}

func TestContributionExit135(t *testing.T) {
	c := newContributionAt135(t, "2025-06-01")
	c.setup(false)
	v := c.people[0]
	const month = "2025-07"
	span := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	issue := func(month string) p.AllocationResult {
		first := c.determine(v, month, "")
		for _, l := range c.quote(v, month).Lines {
			if l.EmployeeCents > 0 {
				c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
			}
		}
		result := c.collect(v, month, c.quote(v, month))
		t.Logf("instance=%s month=%s assessment=%s result=%s", c.s.Instance, month, first.Revision, result.Result)
		return result
	}
	// Reassess August first. July then adopts the current policy, so that
	// its only change is the removal of both assignments.
	august := issue("2025-08")
	prev := c.policies["pension"]
	value := prev.SourceValue
	policy := *value.Policy
	policy.Reference = "八月原采用对照"
	value.Policy = &policy
	c.policies["pension"] = c.save("policy", value, prev)
	revised := c.determine(v, "2025-08", august.Quote.Obligation.Revision)
	saved := issue(month)
	posts := c.s.Posts
	newProbe := func() *vacancyPosts135 {
		s := &vacancyPosts135{StatutorySources: posts, OriginalStatutorySources: posts.(st.OriginalStatutorySources)}
		if real, ok := posts.(interface {
			StatutoryMonthVacant(context.Context, string, f.Period, []string) (bool, error)
		}); ok {
			s.vacant = real.StatutoryMonthVacant
		}
		s.year = posts.(st.PayAssignments).OriginalPayPeriods
		return s
	}
	check := func(s *vacancyPosts135) error {
		store := *c.s
		store.Posts = s
		return c.tx(func(ctx context.Context) error { return store.CheckAdoption(ctx, saved.Result) })
	}
	normal := newProbe()
	must(t, check(normal))
	if normal.calls != 0 || normal.years != 0 {
		t.Fatal("unexpected fallback before exit")
	}
	for i, id := range []string{v.jobs[1], v.main} {
		hidden := newProbe()
		hidden.hide = true
		if err := check(hidden); err == nil || p.IsAdoptionChanged(err) || hidden.calls != 1 {
			t.Errorf("false empty %d calls=%d err=%v", i, hidden.calls, err)
		}
		path := "/api/v1/assignments/" + id
		version := c.h.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
		action := []string{"/end", "/leave"}[i]
		c.h.b.call("POST", path+action, planBody{"date": span.From, "meaning": "first-inactive", "expectedSourceVersion": version, "notice": "原采用跨月查证"}, f.NewID(), 200)
		c.run(func(ctx context.Context) error {
			rows, e := posts.StatutoryPeriods(ctx, v.person, span)
			if e == nil && len(rows) != 1-i {
				t.Fatal("wrong current posts", rows)
			}
			t.Logf("ended=%s source=%s remaining=%d", id, version, len(rows))
			return e
		})
		if i == 0 {
			partial := newProbe()
			if err := check(partial); !p.IsAdoptionChanged(err) || partial.calls != 0 {
				t.Fatal("only J2 ended", err, partial.calls)
			}
		}
	}
	before := c.counts()
	assertVacant := func() {
		t.Helper()
		real := newProbe()
		err := check(real)
		ids := slices.Sorted(slices.Values(v.jobs))
		if !p.IsAdoptionChanged(err) || real.calls != 1 || real.years != 1 || !slices.Equal(real.ids, ids) {
			t.Fatalf("two exits: %v calls=%d year=%d assignments=%v", err, real.calls, real.years, real.ids)
		}
		c.run(func(ctx context.Context) error {
			got, e := c.s.Adoption(ctx, saved.Result)
			if e == nil && !reflect.DeepEqual(saved, got) {
				t.Fatal("original changed")
			}
			return e
		})
		c.refused(func(ctx context.Context) error {
			got, err := c.s.Quote(ctx, p.QuoteRequest{Person: v.person, Month: month, Assignments: v.jobs, Purpose: "payroll"})
			if !reflect.ValueOf(got).IsZero() || p.IsAdoptionChanged(err) {
				t.Fatal("new quote accepted empty month")
			}
			return err
		})
	}
	assertVacant()
	c.oncePerRevision135(august.Result, august.Quote.Obligation.Revision, revised.Revision)
	t.Logf("August reassessed=%s", revised.Revision)
	c.exitFailures135(saved, newProbe)
	c.exitFailures135(august, newProbe)
	assertVacant()
	if c.counts() != before {
		t.Fatal("exit check mutated ledger")
	}
	t.Logf("verified empty month result=%s counts=%v", saved.Result, before)
}

func (c *contributionCase) exitFailures135(saved p.AllocationResult, newProbe func() *vacancyPosts135) {
	t := c.t
	cause := errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", "synthetic"), errors.New("late verification failure"))
	for _, kind := range []string{"year", "purpose", "collection", "retention", "guard", "missing-head", "misdirected", "proof"} {
		s := *c.s
		probe := newProbe()
		s.Posts = probe
		var hit bool
		switch kind {
		case "guard":
			s = *s.WithGuard(&interrupt135{contributionGuard: c.g, atCheck: 2, fail: func() error { hit = true; return cause }})
		case "retention":
			count := 0
			s.People = sourcePeople135{s.People, func(string) error {
				count++
				if count == 3 {
					hit = true
					return f.Fail(404, "STATUTORY_PERSON", "expired")
				}
				return nil
			}}
		case "year":
			probe.year = func(context.Context, string, string, f.Period) ([]f.Period, error) {
				hit = true
				return []f.Period{{From: "2024-01-02", Until: "2025-01-01"}}, nil
			}
		case "purpose":
			s.Purpose = func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error) {
				hit = true
				return nil, cause
			}
		}
		err := c.tx(func(ctx context.Context) error {
			if kind == "missing-head" || kind == "misdirected" || kind == "proof" {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				ctx = dbtx.With(ctx, exitDamage135{Tx: tx, kind: kind, hit: &hit, cause: cause, posts: probe})
			}
			if kind == "collection" {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				bad := &brokenAdoptionTx135{Tx: tx, missing: "allocation"}
				defer func() { hit = bad.hit }()
				ctx = dbtx.With(ctx, bad)
			}
			return s.CheckAdoption(ctx, saved.Result)
		})
		if probe.calls != 1 || !hit || err == nil || p.IsAdoptionChanged(err) || (kind == "purpose" || kind == "guard" || kind == "proof" || kind == "missing-head") && !errors.Is(err, cause) {
			t.Fatal("missing late failure", kind, hit, err)
		}
	}
}

type exitDamage135 struct {
	pgx.Tx
	kind  string
	hit   *bool
	posts *vacancyPosts135
	cause error
}
type exitRow135 struct {
	pgx.Row
	probe exitDamage135
}

func (tx exitDamage135) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, q, args...)
	if tx.kind == "missing-head" && tx.posts.calls == 1 && strings.Contains(q, "FOR SHARE OF h") ||
		tx.kind == "misdirected" && strings.Contains(q, "FROM contribution.enrollment WHERE") ||
		tx.kind == "proof" && tx.posts.years == 1 && strings.Contains(q, "FROM contribution.proof q JOIN contribution.enrollment") {
		return exitRow135{row, tx}
	}
	return row
}
func (r exitRow135) Scan(dst ...any) error {
	if e := r.Row.Scan(dst...); e != nil {
		return e
	}
	if *r.probe.hit {
		return nil
	}
	*r.probe.hit = true
	if r.probe.kind == "misdirected" {
		*dst[3].(*string) = f.NewID()
		return nil
	}
	return r.probe.cause
}
