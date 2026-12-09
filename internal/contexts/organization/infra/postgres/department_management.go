package postgres

import (
	"context"
	"slices"

	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/platform/compact"
)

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
