//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Leave all admission and projection decisions intact. Inject the failure
// only after the real final check in the caller's transaction.
type resultGuard struct {
	failActivity bool
	a.Guard
	failure error
}

func (g resultGuard) RecordSessionActivity(ctx context.Context) error {
	if err := g.Guard.RecordSessionActivity(ctx); err != nil {
		return err
	}
	if g.failActivity {
		return g.failure
	}
	return nil
}
func (g resultGuard) ValidateUse() error {
	if err := g.Guard.ValidateUse(); err != nil {
		return err
	}
	return g.failure
}
func stopResult(orig func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error), failure error, failActivity bool) func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error) {
	return func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		g, err := orig(ctx, tx, cred)
		if err != nil {
			return nil, err
		}
		return resultGuard{failActivity: failActivity, Guard: g, failure: failure}, nil
	}
}
func resultCredentials(t *testing.T, b *browser) a.Credentials {
	t.Helper()
	server, err := url.Parse(b.f.server.URL)
	must(t, err)
	return a.Credentials{Token: b.client.Jar.Cookies(server)[0].Value, CSRF: b.csrf}
}
func checkNoResult[T any](t *testing.T, actual T, err, expected error) {
	t.Helper()
	var empty T
	if err == nil || expected != nil && !errors.Is(err, expected) || !reflect.DeepEqual(actual, empty) {
		t.Fatalf("expected empty %T after failed request, actual error %v", actual, err)
	}
}

// Simulate the result for one original post while preserving all other
// decisions and the store's real transaction and field projections.
type originalPostOutcome struct {
	st.PayAssignments
	id      string
	outcome error
}

func (p originalPostOutcome) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	if id == p.id {
		return st.PayAssignment{}, p.outcome
	}
	return p.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
}
