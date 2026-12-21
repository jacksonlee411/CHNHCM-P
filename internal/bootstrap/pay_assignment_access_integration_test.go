//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestPayAssignmentAccessOutcomes(t *testing.T) {
	p := newPayScopeScenario(t)
	staff := p.runtime.Hires.(*staffdb.Store)
	const day = "2026-12-01"
	const today = "2026-12-16"
	p.today(today)
	origin, err := url.Parse(p.server.URL)
	must(t, err)
	cred := a.Credentials{Token: p.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: p.clerk.csrf}
	// Only the private test database is used. Missing evidence is injected
	// inside the transaction and never committed.
	probe := func(run func(context.Context, pgx.Tx)) {
		t.Helper()
		tx, err := p.admin.Begin(p.ctx)
		must(t, err)
		defer tx.Rollback(p.ctx)
		g, err := p.clock.Guard(p.ctx, tx, cred)
		must(t, err)
		run(dbtx.With(g.Bind(p.ctx), tx), tx)
	}
	checkHidden := func(err, want error) {
		t.Helper()
		var problem *f.Fault
		if !errors.Is(err, want) || !errors.As(err, &problem) || *problem != *f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用") {
			t.Fatal("internal outcome or public denial changed", err)
		}
	}
	posts := func(ctx context.Context) ([]st.PayAssignment, error) {
		return staff.PayPersonPosts(ctx, p.enterprise, p.account, p.x.person, day, today)
	}
	const remove = `DELETE FROM staffing.assignment_segment s USING staffing.assignment_head h
		WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
		AND h.instance_id=$1 AND h.assignment_id=$2`
	probe(func(ctx context.Context, tx pgx.Tx) {
		list, err := posts(ctx)
		must(t, err)
		if len(list) != 2 {
			t.Fatal("missing initial post")
		}
		_, err = tx.Exec(ctx, "ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact")
		must(t, err)
		tag, err := tx.Exec(ctx, remove+" AND s.period @> '2026-12-01'::date", p.instance, p.secondary)
		must(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatal("missing gap fixture")
		}
		gap, err := staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		must(t, err)
		if gap.Active || gap.NextChange != today || gap.CurrentDepartment != p.operations {
			t.Fatal("lost gap boundary or management day", gap.NextChange)
		}
		list, err = posts(ctx)
		must(t, err)
		if len(list) != 1 || list[0].Assignment != p.main {
			t.Fatal("wrong gap exclusion")
		}
		_, err = tx.Exec(ctx, remove, p.instance, p.secondary)
		must(t, err)
		list, err = posts(ctx)
		checkHidden(err, st.PayAssignmentUnpublished)
		if list != nil {
			t.Fatal("missing placement returned partial census")
		}
	})
	p.revoke(p.secondaryEmploymentGrant)
	probe(func(ctx context.Context, tx pgx.Tx) {
		list, err := posts(ctx)
		must(t, err)
		if len(list) != 1 || list[0].Assignment != p.main {
			t.Fatal("denied secondary post changed main post")
		}
		_, err = staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		checkHidden(err, st.PayAssignmentDenied)
		_, err = staff.PayAssignment(ctx, p.enterprise, p.account, f.NewID(), day, today, false)
		checkHidden(err, st.PayAssignmentAbsent)
		_, err = tx.Exec(ctx, "DELETE FROM staffing.assignment_head WHERE instance_id=$1 AND assignment_id=$2", p.instance, p.secondary)
		must(t, err)
		list, err = posts(ctx)
		checkHidden(err, st.PayAssignmentUnpublished)
		if list != nil {
			t.Fatal("missing publication returned partial census")
		}
	})
	probe(func(ctx context.Context, tx pgx.Tx) {
		must(t, tx.Rollback(ctx))
		list, err := posts(ctx)
		if list != nil || !errors.Is(err, pgx.ErrTxClosed) {
			t.Fatal("lost storage error", err)
		}
	})
}
