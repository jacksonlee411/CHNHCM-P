package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/pressly/goose/v3"
	"io/fs"

	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ReviewDepartmentCutover(ctx context.Context, p *pgxpool.Pool, instance, date string) (orgdb.DepartmentCutoverReport, error) {
	return orgdb.ReviewDepartmentCutover(ctx, p, instance, date)
}

const departmentManagementMigrationFile = "00115_department_management_unit_inheritance.sql"

func departmentManagementMigration(files fs.FS, pool *pgxpool.Pool) *goose.Migration {
	return goose.NewGoMigration(115, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
		if err := runMigrationUp(ctx, tx, files, departmentManagementMigrationFile); err != nil {
			return err
		}
		return orgdb.AdoptDepartmentManagement(ctx, tx, pool.Config().ConnConfig)
	}}, &goose.GoFunc{RunTx: func(context.Context, *sql.Tx) error {
		return fmt.Errorf("department policy history requires forward migration")
	}})
}
