package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestAwardSnapshotRetriesOnlyConfirmedReadFailures(t *testing.T) {
	stale := fmt.Errorf("validation: %w", access.ErrSessionSnapshotStale)
	serialization := &pgconn.PgError{Code: "40001"}
	unknown := errors.New("commit outcome unknown")
	denied := unavailable()
	conflict := foundation.Fail(409, "CONFLICT", "业务冲突")
	for _, tc := range []struct {
		name          string
		first, second error
		calls         int
		want          error
		exhausted     bool
	}{
		{"new_projection", stale, nil, 2, nil, false},
		{"serialization", serialization, nil, 2, nil, false},
		{"access_lost", stale, denied, 2, denied, false},
		{"uncertain_commit", unknown, nil, 1, unknown, false},
		{"business_conflict", conflict, nil, 1, conflict, false},
		{"mixed", stale, serialization, 2, nil, true},
		{"mixed_reverse", serialization, stale, 2, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			old := c.AwardReceipt{Submission: "old", Award: c.PayAward{Amount: "8000", Comparison: &c.AwardComparison{}}}
			fresh := c.AwardReceipt{Submission: "current"}
			got, err := retryAwardSnapshot(t.Context(), func() (c.AwardReceipt, error) {
				attempts++
				if attempts == 1 {
					return old, tc.first
				}
				return fresh, tc.second
			})
			if attempts != tc.calls {
				t.Fatalf("read %d times", attempts)
			}
			if tc.exhausted {
				var f *foundation.Fault
				if !errors.As(err, &f) || f.Code != "M09_VERSION_CONFLICT" {
					t.Fatal(err)
				}
			} else if err != tc.want {
				t.Fatalf("got %v want %v", err, tc.want)
			}
			want := fresh
			if err != nil {
				want = c.AwardReceipt{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("stale or partial receipt escaped")
			}
		})
	}
}

func TestAwardSnapshotCannotExtendCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	got, err := retryAwardSnapshot(ctx, func() (string, error) {
		attempts++
		cancel()
		return "old", access.ErrSessionSnapshotStale
	})
	if !errors.Is(err, context.Canceled) || got != "" || attempts != 1 {
		t.Fatalf("calls %d, result %q, err %v", attempts, got, err)
	}
}
