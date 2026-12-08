package bootstrap

import (
	"context"

	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ReviewDepartmentCutover(ctx context.Context, p *pgxpool.Pool, instance, date string) (orgdb.DepartmentCutoverReport, error) {
	return orgdb.ReviewDepartmentCutover(ctx, p, instance, date)
}
