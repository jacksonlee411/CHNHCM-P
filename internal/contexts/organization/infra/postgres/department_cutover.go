package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/compact"
	"github.com/jackc/pgx/v5"
)

type DepartmentCutoverReport struct {
	snapshot     d.Snapshot
	InstanceID   string `json:"instanceId"`
	EnterpriseID string `json:"enterpriseId"`
	d.CutoverReview
}

// The upgrader can inspect a legacy database without opening the new runtime.
// All heads and their checked, immutable source members come from one snapshot.
func ReviewDepartmentCutover(ctx context.Context, pool interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}, instance, date string) (DepartmentCutoverReport, error) {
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
		u := unit{tx: tx, instance: instance, legacyDepartmentCutover: true}
		read, err := u.departmentSnapshot(ctx, "", "")
		if err != nil {
			return err
		}
		if len(read.Snapshot.Departments) != departments || len(read.Snapshot.BusinessUnits) != units {
			return compact.ErrCorrupt
		}
		report.snapshot = read.Snapshot
		report.CutoverReview, err = d.ReviewManagementCutover(ctx, read.Snapshot, date)
		return err
	})
	if err != nil {
		return DepartmentCutoverReport{}, err
	}
	return report, nil
}

// AdoptDepartmentManagement converts locked existing heads; every old source,
// relation and revision remains readable in its original representation.
func AdoptDepartmentManagement(ctx context.Context, tx *sql.Tx, connection *pgx.ConnConfig) error {
	if _, err := tx.ExecContext(ctx, `LOCK TABLE organization.enterprise,organization.department,organization.business_unit IN SHARE MODE`); err != nil {
		return err
	}
	var day string
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(nullif(current_setting('chnhcm.department_cutover_date',true),''),(clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text)`).Scan(&day); err != nil {
		return err
	}
	if !foundation.ValidDate(day) {
		return errors.New("invalid department cutover business date")
	}
	rows, err := tx.QueryContext(ctx, `SELECT instance_id::text FROM organization.enterprise ORDER BY instance_id`)
	if err != nil {
		return err
	}
	var instances []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		instances = append(instances, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(instances) == 0 {
		return nil
	}
	// A separate read-only connection consumes the existing compact decoder.
	// The three head tables remain locked by the upgrade transaction until commit.
	reader, err := pgx.ConnectConfig(ctx, connection.Copy())
	if err != nil {
		return err
	}
	defer reader.Close(ctx)
	for _, instance := range instances {
		report, err := ReviewDepartmentCutover(ctx, reader, instance, day)
		if err != nil {
			return err
		}
		if len(report.Conflicts) > 0 {
			x := report.Conflicts[0]
			return fmt.Errorf("department management cutover rejected: instance %s, department %s, revision %s, period %s..%s, %s; use department-cutover-review for all %d conflicts", instance, x.DepartmentID, x.Revision, x.Start, x.End, x.Code, len(report.Conflicts))
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO organization.department_management_cutover(instance_id,enterprise_id,business_date) VALUES ($1,$2,$3)`, instance, report.EnterpriseID, day); err != nil {
			return err
		}
		deps := d.Dependencies{}
		for _, t := range report.snapshot.Departments {
			deps.Departments = append(deps.Departments, t.ID)
		}
		for _, b := range report.snapshot.BusinessUnits {
			deps.BUs = append(deps.BUs, b.ID)
		}
		for _, p := range report.Assignments {
			t := report.snapshot.Department(p.DepartmentID)
			for n := range t.Records {
				if t.Records[n].Revision == p.Revision {
					t.Records[n].Data.ManagementMode, t.Records[n].Data.ManagementFrom = p.Mode, p.Start
					break
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO organization.department_management_policy
				(instance_id,department_id,revision_id,record_id,source_version,effective_from,management_mode,designated_bu,
				 legacy_bu,legacy_parent,legacy_end,legacy_relation_source,legacy_relation_member)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
				instance, p.DepartmentID, p.Revision, p.RecordID, p.Source, p.Start, p.Mode, depPtr(p.DesignatedBU),
				p.OriginalBU, depPtr(p.Parent), depPtr(p.End), p.MemberSource, p.MemberID); err != nil {
				return err
			}
		}
		periods, err := d.EffectiveManagementPeriods(ctx, report.snapshot, deps)
		if err != nil {
			return err
		}
		for id, group := range periods {
			for _, p := range group {
				_, err := tx.ExecContext(ctx, insertManagementPeriod, instance, id, p.Start, depPtr(p.End), p.Source.BU, p.Source.DepartmentID, p.Source.RecordID, p.Source.Revision)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

const insertManagementPeriod = `INSERT INTO organization.department_management_period
(instance_id,department_id,start_on,end_before,actual_bu,specifying_department,specifying_record,specifying_revision)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`
