//go:build integration

package postgres

import (
	"context"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"github.com/jackc/pgx/v5"
)

// OriginalTermProbe runs the same M04 term check as a dated record read,
// with the original segment and the management clock kept distinct.
func (s *Store) OriginalTermProbe(ctx context.Context, tx pgx.Tx, g a.Guard, at time.Time, post st.PayAssignment) (bool, error) {
	u := unit{tx: tx, store: s, guard: g, now: at}
	return u.termQuery(ctx, "read", post.Assignment, post.Person, post.Employer, post.Department, false)
}

// Check the locks with the same keys used by actual staffing writers.
func (s *Store) TryPayrollWriterLocks(ctx context.Context, tx pgx.Tx, person, job string) (personFree, jobFree bool, err error) {
	err = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1::bigint),pg_try_advisory_xact_lock($2::bigint)", lockKey("staffing.hire.person", s.Instance, person), lockKey("staffing.job", s.Instance, job)).Scan(&personFree, &jobFree)
	return
}
