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
