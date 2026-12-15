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
	// Only August is reassessed after J2 leaves. Its original alone
	// contains J2; July changes solely because of the two exits.
	august := issue("2025-08")
	var revised p.ContributionView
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
	var ended map[string]any
	for i, id := range []string{v.jobs[1], v.main} {
		hidden := newProbe()
		hidden.hide = true
		if err := check(hidden); err == nil || p.IsAdoptionChanged(err) || hidden.calls != 1 {
			t.Errorf("false empty %d calls=%d err=%v", i, hidden.calls, err)
		}
		path := "/api/v1/assignments/" + id
		version := c.h.b.call("GET", path+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"]
		action := []string{"/end", "/leave"}[i]
		ended = c.h.b.call("POST", path+action, planBody{"date": span.From, "meaning": "first-inactive", "expectedSourceVersion": version, "notice": "原采用跨月查证"}, f.NewID(), 200)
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
			revised = c.determine(v, "2025-08", august.Quote.Obligation.Revision)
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
	union := newProbe()
	combined := *c.s
	combined.Posts = union
	err := c.tx(func(ctx context.Context) error { return combined.CheckAdoption(ctx, august.Result) })
	if !p.IsAdoptionChanged(err) || union.calls != 1 || !slices.Equal(union.ids, slices.Sorted(slices.Values(v.jobs))) {
		t.Fatal("original-only J2 missing", err, union.ids)
	}
	t.Logf("August reassessed=%s union=%v", revised.Revision, union.ids)
	c.exitFailures135(saved, newProbe)
	c.exitFailures135(august, newProbe)
	assertVacant()
	if c.counts() != before {
		t.Fatal("exit check mutated ledger")
	}
	t.Logf("verified empty month result=%s counts=%v", saved.Result, before)
	// A new assignment belongs to neither prior adoption. Hiding it in
	// the first census must not pass the independent vacancy check.
	next := c.h.b.call("POST", "/api/v1/hires", planBody{
		"person": v.person, "employer": c.entity, "bu": c.bu, "department": c.department, "job": c.job,
		"arrival": "2025-07-15", "notice": "当月独立再聘",
		"rehireOf": planBody{"action": ended["action"], "revision": ended["revision"]},
	}, f.NewID(), 200)["assignment"].(string)
	c.run(func(ctx context.Context) error {
		rows, e := posts.StatutoryPeriods(ctx, v.person, span)
		if e == nil && (len(rows) != 1 || rows[0].Assignment != next || slices.Contains(v.jobs, next)) {
			t.Fatal("new assignment not reached", rows)
		}
		return e
	})
	for _, hide := range []bool{false, true} {
		probe := newProbe()
		probe.hide = hide
		want := 0
		if hide {
			want = 1
		}
		err := check(probe)
		if err == nil || p.IsAdoptionChanged(err) || probe.calls != want || probe.years != 0 {
			t.Fatal("rehire misclassified", hide, probe.calls, err)
		}
	}
	c.run(func(ctx context.Context) error {
		got, e := c.s.Adoption(ctx, saved.Result)
		if e == nil && !reflect.DeepEqual(got, saved) {
			t.Fatal("rehire changed original")
		}
		return e
	})
	if c.counts() != before {
		t.Fatal("rehire changed ledger")
	}
	t.Logf("rehire=%s original=%s counts=%v", next, saved.Result, before)
}

func (c *contributionCase) exitFailures135(saved p.AllocationResult, newProbe func() *vacancyPosts135) {
	t := c.t
	cause := errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", "synthetic"), errors.New("late verification failure"))
	for _, kind := range []string{"year", "purpose", "collection", "late-collection", "retention", "guard", "missing-head", "misdirected", "proof", "other-policy", "wrong-head"} {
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
			late := 2
			if saved.Quote.Obligation.Month == "2025-08" {
				late = 3
			}
			s.Purpose = func(ctx context.Context, g a.Guard, id string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
				late--
				if late > 0 {
					return c.s.Purpose(ctx, g, id, in)
				}
				hit = true
				return nil, cause
			}
		}
		err := c.tx(func(ctx context.Context) error {
			if kind == "late-collection" || kind == "missing-head" || kind == "misdirected" || kind == "proof" || kind == "wrong-head" || kind == "other-policy" {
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
		// The exact adoption and registration are now checked before
		// testing vacancy. Separately fail payroll reconciliation afterwards.
		calls := 1
		if kind == "collection" || kind == "misdirected" {
			calls = 0
		}
		if probe.calls != calls || !hit || err == nil || p.IsAdoptionChanged(err) || (kind == "late-collection" || kind == "purpose" || kind == "guard" || kind == "proof" || kind == "missing-head") && !errors.Is(err, cause) {
			t.Fatal("missing failure", kind, hit, probe.calls, calls, err)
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
	if (tx.kind == "missing-head" || tx.kind == "wrong-head") && tx.posts.calls == 1 && strings.Contains(q, "FOR SHARE OF h") ||
		tx.kind == "misdirected" && strings.HasPrefix(q, "SELECT account_id::text,account_version::text,person_id::text") ||
		tx.kind == "late-collection" && tx.posts.years == 1 && strings.Contains(q, "JOIN contribution.obligation_line base ON") ||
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
	if r.probe.kind == "wrong-head" {
		*dst[12].(*string) = f.NewID()
		return nil
	}
	if r.probe.kind == "misdirected" {
		*dst[3].(*string) = f.NewID()
		return nil
	}
	return r.probe.cause
}

func (tx exitDamage135) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if tx.kind == "other-policy" && strings.Contains(q, "FROM contribution.policy p JOIN contribution.source_record") && args[3] == "pension" {
		*tx.hit = true
		args[3] = "medical"
	}
	return tx.Tx.Query(ctx, q, args...)
}
