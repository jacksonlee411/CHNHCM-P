//go:build integration

package bootstrap

import (
	"context"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"github.com/jackc/pgx/v5"
)

// Advance the department calendar only after the caller has read the original.
// All grant dates, locking, terminal checks and transactions remain real.
type changedManagementDay struct {
	access.Guard
	next time.Time
}

func (g changedManagementDay) ValidateUse() error {
	accessdb.SetIntegrationDepartmentDay(g.Guard, g.next)
	return g.Guard.ValidateUse()
}

func (g changedManagementDay) RecordSessionActivity(ctx context.Context) error {
	accessdb.SetIntegrationDepartmentDay(g.Guard, g.next)
	return g.Guard.RecordSessionActivity(ctx)
}

func AdvanceIntegrationManagementDay(r *Runtime, day time.Time) func() {
	payroll := r.Payroll.(*paydb.Store)
	oldPay, oldAssessment := payroll.Guard, r.settlement.guard
	wrap := func(original func(context.Context, pgx.Tx, access.Credentials) (access.Guard, error)) func(context.Context, pgx.Tx, access.Credentials) (access.Guard, error) {
		return func(ctx context.Context, tx pgx.Tx, c access.Credentials) (access.Guard, error) {
			g, err := original(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			return changedManagementDay{g, day}, nil
		}
	}
	payroll.Guard = wrap(oldPay)
	r.settlement.guard = wrap(oldAssessment)
	return func() { payroll.Guard, r.settlement.guard = oldPay, oldAssessment }
}
