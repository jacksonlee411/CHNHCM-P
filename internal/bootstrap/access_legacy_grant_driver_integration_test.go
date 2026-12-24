//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// prepareLegacyGrantDriver lets today's grant commands seed a pre-161
// database without changing its grant schema or migration ledger. Remove
// the empty session fields before exercising the actual upgrader.
func prepareLegacyGrantDriver(t *testing.T, pool *pgxpool.Pool) func() {
	t.Helper()
	ctx := t.Context()
	sessionDDL, err := migrations.Files.ReadFile("00161_access_replay_activity.sql")
	must(t, err)
	addSlot, dropSlot, found := strings.Cut(string(sessionDDL), "-- +goose Down")
	if !found {
		t.Fatal("missing replay migration rollback")
	}
	_, err = pool.Exec(ctx, addSlot)
	must(t, err)

	return func() {
		t.Helper()
		var slots int
		must(t, pool.QueryRow(ctx, "SELECT count(*) FROM access.session WHERE replay_activity IS NOT NULL").Scan(&slots))
		if slots != 0 {
			t.Fatal("fixture has an unconfirmed replay")
		}
		_, err := pool.Exec(ctx, dropSlot)
		must(t, err)
	}
}
