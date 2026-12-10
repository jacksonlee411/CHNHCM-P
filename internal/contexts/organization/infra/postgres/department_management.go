package postgres

import (
	"context"
	"slices"

	app "chnhcm.local/chnhcm/internal/contexts/organization/application/department"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/platform/compact"
)

func (u *departmentUnit) ManagementCutover(ctx context.Context) (string, error) {
	var day string
	err := u.tx.QueryRow(ctx, `SELECT coalesce((SELECT business_date::text
		FROM organization.department_management_cutover WHERE instance_id=$1),'')`, u.instance).Scan(&day)
	return day, err
}

// publishDepartmentManagement stores the new immutable policy revisions and
// updates the derived dates in the same transaction as the department receipt.
// It uses the full relation closure already locked by the write planner.
func (u *departmentUnit) publishDepartmentManagement(ctx context.Context, w app.Write) error {
	if u.departmentFacts == nil || u.stableDepartmentRelations != nil {
		return compact.ErrCorrupt
	}
	before := u.departmentFacts.Snapshot
	after := before.With(w.After)
	deps := d.Discover(after, w.After.ID, nil, nil)
	periods, err := d.EffectiveManagementPeriods(ctx, after, deps)
	if err != nil {
		return err
	}
	for _, record := range w.NewRecords {
		mode := record.Data.ManagementMode
		if mode == "" || record.State != "active" || (record.End != "" && record.End <= record.Data.ManagementFrom) {
			continue
		}
		var designated *string
		if mode == d.ManagementDesignated {
			designated = &record.Data.BU
		}
		if _, err := u.tx.Exec(ctx, `INSERT INTO organization.department_management_policy
			(instance_id,department_id,revision_id,record_id,source_version,effective_from,management_mode,designated_bu)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, u.instance, w.After.ID, record.Revision, record.ID,
			w.After.Source, max(record.Date, record.Data.ManagementFrom), mode, designated); err != nil {
			return err
		}
	}
	for _, id := range deps.Departments {
		old := before.Department(id)
		if old != nil && slices.Equal(old.Management, periods[id]) {
			continue
		}
		if _, err := u.tx.Exec(ctx, `DELETE FROM organization.department_management_period WHERE instance_id=$1 AND department_id=$2`,
			u.instance, id); err != nil {
			return err
		}
		for _, p := range periods[id] {
			if _, err := u.tx.Exec(ctx, insertManagementPeriod, u.instance, id, p.Start, depPtr(p.End),
				p.Source.BU, p.Source.DepartmentID, p.Source.RecordID, p.Source.Revision); err != nil {
				return err
			}
		}
	}
	return nil
}

// Compact histories keep the concrete BU which was actually written. The
// separate policies carry later cutover decisions and new authored modes.
// Clone records before enriching them: the decoded objects can be shared.
func (u *unit) departmentManagement(ctx context.Context, heads []d.Timeline, historical bool) error {
	if u.legacyDepartmentCutover || len(heads) == 0 {
		return nil
	}
	objects := make([]string, 0, len(heads))
	byID := make(map[string]*d.Timeline, len(heads))
	type member struct{ object, revision string }
	byRevision := make(map[member]*d.Record)
	revisions := []string{}
	for i := range heads {
		t := &heads[i]
		objects = append(objects, t.ID)
		byID[t.ID] = t
		t.Records = slices.Clone(t.Records)
		for j := range t.Records {
			r := &t.Records[j]
			revisions = append(revisions, r.Revision)
			byRevision[member{t.ID, r.Revision}] = r
		}
	}
	rows, err := u.tx.Query(ctx, `SELECT department_id::text,revision_id::text,record_id::text,
		management_mode,effective_from::text,coalesce(designated_bu::text,'') FROM organization.department_management_policy
		WHERE instance_id=$1 AND department_id=ANY($2::text[]::uuid[]) AND revision_id=ANY($3::text[]::uuid[])
		AND (NOT $4::boolean OR legacy_bu IS NULL)`, u.instance, objects, revisions, historical)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, rev, record, day, bu string
		var mode d.ManagementMode
		if err := rows.Scan(&id, &rev, &record, &mode, &day, &bu); err != nil {
			rows.Close()
			return err
		}
		r := byRevision[member{id, rev}]
		if r == nil || r.ID != record || mode == d.ManagementDesignated && bu != r.Data.BU {
			rows.Close()
			return compact.ErrCorrupt
		}
		r.Data.ManagementMode, r.Data.ManagementFrom = mode, day
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if historical {
		return nil
	}
	rows, err = u.tx.Query(ctx, `SELECT department_id::text,start_on::text,coalesce(end_before::text,''),
		actual_bu::text,specifying_department::text,specifying_record::text,specifying_revision::text
		FROM organization.department_management_period WHERE instance_id=$1 AND department_id=ANY($2::text[]::uuid[])
		ORDER BY department_id,start_on`, u.instance, objects)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var p d.ManagementPeriod
		if err := rows.Scan(&id, &p.Start, &p.End, &p.Source.BU, &p.Source.DepartmentID, &p.Source.RecordID, &p.Source.Revision); err != nil {
			return err
		}
		t := byID[id]
		t.Management = append(t.Management, p)
	}
	return rows.Err()
}
