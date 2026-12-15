//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type adoptedProbe135 struct {
	pgx.Tx
	proof, next  string
	column, hits int
}
type adoptedScan135 struct {
	pgx.Row
	probe *adoptedProbe135
}

func (tx *adoptedProbe135) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, q, args...)
	if strings.Contains(q, "SELECT coalesce(a.proof_version::text") && strings.Contains(q, "FROM contribution.adoption_line a LEFT JOIN contribution.collection") {
		return adoptedScan135{row, tx}
	}
	return row
}
func (r adoptedScan135) Scan(v ...any) error {
	if e := r.Row.Scan(v...); e != nil {
		return e
	}
	if *v[0].(*string) == r.probe.proof && r.probe.hits == 0 {
		r.probe.hits++
		*v[r.probe.column].(*string) = r.probe.next
	}
	return nil
}

func TestContributionBooking135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	c.verifyBooking135("2025-07", false)
	c.verifyBooking135("2025-08", true)
}

func TestContributionAdoptedProof135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	const month = "2025-07"
	first := c.determine(v, month, "")
	var pension p.Source
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents == 0 {
			continue
		}
		evidence := c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
		if l.Kind == "pension" {
			pension = evidence
		}
	}
	saved := c.collect(v, month, c.quote(v, month))
	check := func(column int, other string) {
		t.Helper()
		before := c.counts()
		tx := &adoptedProbe135{proof: pension.Revision, column: column, next: other}
		err := c.tx(func(ctx context.Context) error {
			var e error
			tx.Tx, e = dbtx.Require(ctx)
			if e != nil {
				return e
			}
			return c.s.CheckAdoption(dbtx.With(ctx, tx), saved.Result)
		})
		var fault *f.Fault
		if tx.hits != 1 || err == nil || p.IsAdoptionChanged(err) || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || before != c.counts() {
			t.Errorf("column=%d hits=%d err=%v changed=%t counts=%v", column, tx.hits, err, p.IsAdoptionChanged(err), c.counts())
		}
	}
	var other string
	for _, l := range saved.Quote.Lines {
		if l.Kind == "medical" {
			for _, a := range saved.Lines {
				if a.Obligation == l.ID {
					other = a.ID
				}
			}
		}
	}
	if other == "" {
		t.Fatal("missing medical allocation")
	}
	check(4, other)
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, saved.Result) })
	next := c.evidence(v, month, "pension", 80000, pension)
	t.Logf("instance=%s assessment=%s result=%s proof=%s -> %s medical=%s", c.s.Instance, first.Revision, saved.Result, pension.Revision, next.Revision, other)
	c.changed135(saved.Result)
	check(0, next.Revision)
	c.changed135(saved.Result)
	c.run(func(ctx context.Context) error {
		got, e := c.s.Adoption(ctx, saved.Result)
		if e == nil && !reflect.DeepEqual(got, saved) {
			t.Fatal("changed original adoption")
		}
		return e
	})
}

// Corrupt exactly one delivery, leaving all independent verification
// queries and the underlying ledger intact.
type bookingProjection135 struct {
	pgx.Tx
	damage, target, proof, reg, old string
	hits                            int
	refresh                         bool
}
type projectionRow135 struct {
	pgx.Row
	modify func([]any)
}

func (r projectionRow135) Scan(v ...any) error {
	if err := r.Row.Scan(v...); err != nil {
		return err
	}
	r.modify(v)
	return nil
}
func (tx *bookingProjection135) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, q, args...)
	if tx.hits > 0 || len(args) < 2 {
		return row
	}
	target := args[1] == tx.target
	var change func([]any)
	switch {
	case target && tx.damage == "pay" && strings.Contains(q, "a.pay_line::text"):
		change = func(v []any) { *v[7].(*string) = f.NewID() }
	case target && tx.damage == "flag" && strings.Contains(q, "SELECT a.reversal,"):
		change = func(v []any) { *v[0].(*bool) = !*v[0].(*bool) }
	case target && tx.damage == "undo" && strings.Contains(q, "SELECT coalesce((SELECT d.result_id::text"):
		change = func(v []any) { *v[0].(*string) = "" }
	case target && strings.Contains(q, "SELECT coalesce(a.proof_version::text"):
		switch tx.damage {
		case "carried":
			change = func(v []any) { *v[8].(*bool) = !*v[8].(*bool) }
		case "allocation":
			change = func(v []any) { *v[4].(*string) = f.NewID() }
		case "prior":
			change = func(v []any) { *v[6].(*string) = f.NewID() }
		}
	case args[1] == tx.proof && strings.Contains(q, "origin,event_id,line_id,source_version,status"):
		switch tx.damage {
		case "version":
			change = func(v []any) { *v[5].(*string) = f.NewID() }
		case "day":
			change = func(v []any) { s := v[7].(*string); *s = (*s)[:8] + "22" }
		}
	}
	if change == nil {
		return row
	}
	return projectionRow135{row, func(v []any) { tx.hits++; change(v) }}
}
func (tx *bookingProjection135) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if strings.Contains(q, "SELECT DISTINCT assignment_id::text FROM contribution.assignment_use") {
		tx.refresh = true
	}
	if tx.hits == 0 && tx.refresh && tx.damage == "last" && strings.Contains(q, "SELECT r.revision::text FROM contribution.proof q") && args[1] == tx.reg {
		tx.hits++
		return tx.Tx.Query(ctx, "SELECT $1::text", tx.old)
	}
	return tx.Tx.Query(ctx, q, args...)
}

type bookingCall135 func(context.Context) (p.AllocationResult, error)

func (c *contributionCase) verifyBooking135(month string, carry bool) {
	t := c.t
	v := c.people[0]
	c.determine(v, month, "")
	var old, newProof p.Source
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents == 0 {
			continue
		}
		amount := l.EmployeeCents
		if l.Kind == "medical" {
			amount = 0
		}
		src := c.evidence(v, month, l.Kind, amount, p.Source{})
		if l.Kind == "pension" {
			old = src
			newProof = c.evidence(v, month, l.Kind, amount, old)
		}
	}
	reject := func(damage, target string, fn bookingCall135) {
		t.Helper()
		probe := &bookingProjection135{target: target, damage: damage, proof: newProof.Revision, old: old.Revision, reg: old.Proof.Enrollment}
		before := c.counts()
		stop := errors.New("rollback")
		err := c.tx(func(ctx context.Context) error {
			var err error
			probe.Tx, err = dbtx.Require(ctx)
			if err != nil {
				return err
			}
			got, err := fn(dbtx.With(ctx, probe))
			if !reflect.ValueOf(got).IsZero() {
				t.Fatalf("%s returned a partial allocation", damage)
			}
			if err == nil {
				return stop
			}
			return err
		})
		if probe.hits != 1 || err == stop || err == nil || p.IsAdoptionChanged(err) || c.counts() != before {
			t.Fatalf("damage=%s target=%s hits=%d err=%v", damage, target, probe.hits, err)
		}
	}
	first := apply135(c.quote(v, month))
	apply := func(ctx context.Context) (p.AllocationResult, error) { return c.s.ReserveAndApply(ctx, first) }
	reject("last", "", apply)
	var start, original, undo p.AllocationResult
	c.run(func(ctx context.Context) error { var e error; start, e = apply(ctx); return e })
	if len(start.Lines) != 4 || start.MonthCents != 155000 {
		t.Fatal("first deduction")
	}
	original = start
	check := func(id string) bookingCall135 {
		return func(ctx context.Context) (p.AllocationResult, error) {
			return p.AllocationResult{}, c.s.CheckAdoption(ctx, id)
		}
	}
	for _, damage := range []string{"pay", "flag", "allocation", "version", "day"} {
		reject(damage, start.Result, func(ctx context.Context) (p.AllocationResult, error) { return c.s.Adoption(ctx, start.Result) })
	}
	if carry {
		add := apply135(c.quote(v, month))
		add.DeltaCents, add.Previous, add.Prior = 0, start.Result, start.PriorIDs()
		post := func(ctx context.Context) (p.AllocationResult, error) { return c.s.ReserveAndApply(ctx, add) }
		reject("pay", start.Result, post)
		reject("last", start.Result, post)
		c.run(func(ctx context.Context) error { var e error; original, e = post(ctx); return e })
		reject("allocation", start.Result, check(original.Result))
		reject("carried", original.Result, check(original.Result))
	}
	in := p.ReverseRequest{Person: v.person, Month: month, Original: original.Result, Result: f.NewID(), Revision: original.Quote.Obligation.Revision, Lines: original.Lines, DeltaCents: -original.DeltaCents}
	reverse := func(ctx context.Context) (p.AllocationResult, error) { return c.s.Reverse(ctx, in) }
	reject("last", original.Result, reverse)
	reject("pay", original.Result, reverse)
	before := c.counts()
	c.run(func(ctx context.Context) error { var e error; undo, e = reverse(ctx); return e })
	expected := before
	expected[4]++
	if carry {
		if undo.MonthCents != 155000 || undo.DeltaCents != 0 || !reflect.DeepEqual(undo.Lines, original.Lines) {
			t.Fatal("carried charges changed")
		}
		c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, start.Result) })
	} else {
		expected[3] += 4
		if undo.MonthCents != 0 || undo.DeltaCents != -155000 || len(undo.Lines) != 4 {
			t.Fatal("reversal total")
		}
		for i, l := range undo.Lines {
			if l.Original != original.Lines[i].ID || l.Cents != -original.Lines[i].Cents {
				t.Fatal("reversal pair")
			}
		}
		reject("prior", undo.Result, check(original.Result))
	}
	if expected != c.counts() {
		t.Fatalf("reversal counts=%v want=%v", c.counts(), expected)
	}
	reject("undo", original.Result, check(original.Result))
	reject("flag", undo.Result, check(original.Result))
	reject("allocation", undo.Result, check(original.Result))
	c.changed135(original.Result)
	c.changed135(undo.Result)
	if !carry {
		c.evidence(v, month, "pension", 80000, newProof)
		next := c.collect(v, month, c.quote(v, month), undo.Result)
		c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, next.Result) })
	}
	t.Logf("carry=%t month=%s original=%s target=%s reverse=%s proof=%s -> %s counts=%v", carry, month, start.Result, original.Result, undo.Result, old.Revision, newProof.Revision, c.counts())
}
