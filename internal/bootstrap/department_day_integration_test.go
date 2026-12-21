//go:build integration

package bootstrap_test

import (
	"context"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// Bind only fixtures that already simulate a different employment calendar.
// The ordinary integration paths continue to use the real database day.
func pairDepartmentClock(guard *func(context.Context, pgx.Tx, access.Credentials) (access.Guard, error), clock *func() time.Time) func() {
	original := *guard
	*guard = func(ctx context.Context, tx pgx.Tx, c access.Credentials) (access.Guard, error) {
		g, e := original(ctx, tx, c)
		if e == nil && *clock != nil {
			accessdb.SetIntegrationDepartmentDay(g, (*clock)())
		}
		return g, e
	}
	return func() { *guard = original }
}
