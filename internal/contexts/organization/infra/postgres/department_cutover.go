package postgres

import (
	"context"
	"errors"

	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/compact"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DepartmentCutoverReport struct {
	InstanceID   string `json:"instanceId"`
	EnterpriseID string `json:"enterpriseId"`
	d.CutoverReview
}

// The upgrader can inspect a legacy database without opening the new runtime.
// All heads and their checked, immutable source members come from one snapshot.
func ReviewDepartmentCutover(ctx context.Context, pool *pgxpool.Pool, instance, date string) (DepartmentCutoverReport, error) {
	if !foundation.ValidID(instance) || !foundation.ValidDate(date) {
		return DepartmentCutoverReport{}, errors.New("a valid instance ID and department cutover date are required")
	}
	report := DepartmentCutoverReport{InstanceID: instance}
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, pool, options, func(tx pgx.Tx) error {
		var departments, units int
		if err := tx.QueryRow(ctx, `SELECT e.enterprise_id::text,
 (SELECT count(*) FROM organization.department d WHERE (d.instance_id,d.enterprise_id)=(e.instance_id,e.enterprise_id)),
 (SELECT count(*) FROM organization.business_unit b WHERE (b.instance_id,b.enterprise_id)=(e.instance_id,e.enterprise_id))
 FROM organization.enterprise e WHERE e.instance_id=$1`, instance).Scan(&report.EnterpriseID, &departments, &units); err != nil {
			return err
		}
		u := unit{tx: tx, instance: instance}
		read, err := u.departmentSnapshot(ctx, "", "")
		if err != nil {
			return err
		}
		if len(read.Snapshot.Departments) != departments || len(read.Snapshot.BusinessUnits) != units {
			return compact.ErrCorrupt
		}
		report.CutoverReview, err = d.ReviewManagementCutover(ctx, read.Snapshot, date)
		return err
	})
	if err != nil {
		return DepartmentCutoverReport{}, err
	}
	return report, nil
}
