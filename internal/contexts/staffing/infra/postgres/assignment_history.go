package postgres

import (
	"context"
	"errors"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type savedRecord struct {
	h.HistoryEntry
	Owner     string
	Operation string
	Notice    string
	Evidence  h.Original
}

func (u *unit) originalPlacements(ctx context.Context, a h.Action) ([]h.Placement, error) {
	rows, err := u.tx.Query(ctx, `SELECT lower(s.period)::text,coalesce(upper(s.period)::text,''),s.department_id,s.job_id,s.adopted_targets,
        coalesce(s.location_id::text,''),s.published_place,s.published_grade FROM staffing.assignment_placement_details s
        JOIN staffing.employment_revision_publication p USING(instance_id,assignment_id,version)
        WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.action_id=$3 AND p.revision=$4 ORDER BY lower(s.period)`, u.store.Instance, a.Assignment, a.ID, a.Revision)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p h.Placement, e error) {
		var id string
		e = r.Scan(&p.From, &p.Until, &p.Department, &p.Job, &p.Adoption, &id, &p.Location, &p.Grade)
		if p.Location == nil && id != "" {
			p.Location = &h.LocationRef{ID: id}
		}
		return
	})
}

func (u *unit) historyRows(ctx context.Context, a h.Action) ([]h.Placement, []savedRecord, error) {
	initial, err := u.originalPlacements(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	rows, err := u.tx.Query(ctx, `SELECT a.id,r.revision,r.business_date::text,a.kind,r.operation,r.notice,r.adopted_facts
        FROM staffing.assignment_member m JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
        JOIN staffing.employment_revision_details r ON (r.instance_id,r.assignment_id,r.action_id,r.revision)=(m.instance_id,m.assignment_id,m.action_id,m.revision)
        WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.version=$3 AND a.kind IN ('DataChange','Transfer','GradeRecord','Promotion')`, u.store.Instance, a.Assignment, a.SourceVersion)
	if err != nil {
		return nil, nil, err
	}
	records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r savedRecord, e error) {
		e = row.Scan(&r.ID, &r.Revision, &r.Day, &r.Kind, &r.Operation, &r.Notice, &r.Evidence)
		r.Removed = r.Operation == "Delete" || r.Operation == "Withdraw"
		r.Previous = r.Evidence.Previous
		if r.Evidence.Promotion != nil {
			r.Grade = &r.Evidence.Promotion.After
		}
		r.Requires = r.Evidence.Requires
		if r.Evidence.LocationChange != nil {
			r.Location = &r.Evidence.LocationChange.After
		}
		if r.Evidence.Transfer != nil {
			r.Transfer = &r.Evidence.Transfer.After
		}
		return
	})
	return initial, records, err
}

func projectRecords(a h.Action, initial []h.Placement, records []savedRecord) (h.HistoryProjection, error) {
	entries := make([]h.HistoryEntry, len(records))
	for i, r := range records {
		entries[i] = r.HistoryEntry
	}
	return h.ProjectHistory(a.Period, initial, entries)
}

// A correction or re-date can change what an independent successor saw on
// entry. Its stable action and original notice survive the new revision.
func (u *unit) appendRecordRevision(ctx context.Context, assignment string, r savedRecord, previous string) error {
	actor, e := u.guard.OperatorSnapshot(ctx)
	if e != nil {
		return e
	}
	_, e = u.tx.Exec(ctx, `SELECT staffing.record_action_revision($1,$2,$3,$4,$5,$6::date,$7,$8,$9,NULL,$10,$11)`, u.store.Instance, assignment, r.ID, r.Revision, previous, r.Day, r.Operation, r.Notice, u.guard.Principal().ID, actor, recordAdoption(r))
	return e
}

func recordAdoption(r savedRecord) map[string]any {
	fields := map[string]any{}
	if r.Evidence.Probation != nil {
		fields["probation"] = r.Evidence.Probation
	}
	if r.Evidence.Reason != "" {
		fields["reason"] = r.Evidence.Reason
	}
	if r.Evidence.NoticeRef != nil {
		fields["noticeRef"] = r.Evidence.NoticeRef
	}
	if r.Evidence.Promotion != nil {
		fields["promotion"] = r.Evidence.Promotion
	}
	if r.Previous != nil && (r.Evidence.Probation == nil || r.Evidence.Probation.AfterAction == "") {
		fields["previous"] = r.Previous
	}
	if r.Evidence.LocationChange != nil {
		fields["locationChange"] = r.Evidence.LocationChange
	}
	if r.Evidence.Transfer != nil {
		fields["transfer"] = r.Evidence.Transfer
	}
	if r.Requires != nil {
		fields["requires"] = r.Requires
	}
	return fields
}

func (u *unit) saveReplayedSource(ctx context.Context, a h.Action, version string, target savedRecord, records []savedRecord, segments []h.Placement) error {
	instance := u.store.Instance
	refs := make([]h.ActionRef, 0, len(records))
	for _, r := range records {
		refs = append(refs, h.ActionRef{Action: r.ID, Revision: r.Revision})
	}
	exit, err := u.reconcileExitDepartment(ctx, a.Assignment, segments, true)
	if err != nil {
		return err
	}
	if exit != nil {
		refs = append(refs, *exit)
	}
	e := u.startSourceReplacing(ctx, a.Assignment, a.SourceVersion, version, target.ID, target.Revision, refs)
	if e != nil {
		return e
	}
	for _, s := range segments {
		id := ""
		if s.Location != nil {
			id = s.Location.ID
		}
		_, e = u.tx.Exec(ctx, `SELECT staffing.record_assignment_segment($1,$2,$3,daterange($4::date,nullif($5,'')::date,'[)'),$6,$7,nullif($9,'')::uuid,$8,$10,$11)`,
			instance, a.Assignment, version, s.From, s.Until, s.Department, s.Job, s.Adoption, id, s.Location, s.Grade)
		if e != nil {
			return e
		}
	}
	return u.publishAssignmentSource(ctx, a.Assignment, a.SourceVersion, version)
}

func (u *unit) assignmentPlacement(ctx context.Context, a h.Action, day string) (p h.Placement, err error) {
	var location string
	err = u.tx.QueryRow(ctx, `SELECT lower(period)::text,coalesce(upper(period)::text,''),department_id,job_id,adopted_targets,coalesce(location_id::text,''),published_place,published_grade
        FROM staffing.assignment_placement_details WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`,
		u.store.Instance, a.Assignment, a.SourceVersion, day).Scan(&p.From, &p.Until, &p.Department, &p.Job, &p.Adoption, &location, &p.Location, &p.Grade)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, f.Fail(409, "ASSIGNMENT_PERIOD", "所选日期没有有效任职")
	}
	if err == nil && p.Location == nil && location != "" {
		p.Location = &h.LocationRef{ID: location}
	}
	return
}

type actionDisclosure struct {
	from, to, actualDuty bool
	before, beforeJob    string
}

func (u *unit) actionDisclosure(ctx context.Context, a h.Action, history bool) (v actionDisclosure, err error) {
	allowed := func(dept string) (bool, error) {
		if dept == "" && a.Kind != "Promotion" {
			return false, nil
		}
		ok, e := u.termQuery(ctx, "read", a.Assignment, a.Person, a.Employer, dept, false)
		if !ok || e != nil || !history {
			return ok, e
		}
		return u.employmentAllowed(ctx, "history", a.Person, a.Employer, dept, false)
	}
	if a.Kind != "Transfer" {
		v.to, err = allowed(a.Department)
		return
	}
	var before, after string
	err = u.tx.QueryRow(ctx, `SELECT published_transfer->>'beforeDepartment',published_transfer#>>'{after,department}',published_transfer->>'beforeJob',coalesce(jsonb_typeof(published_transfer#>'{after,duty}')='object',false)
        FROM staffing.employment_revision_details WHERE instance_id=$1 AND action_id=$2 AND revision=$3`,
		u.store.Instance, a.ID, a.Revision).Scan(&before, &after, &v.beforeJob, &v.actualDuty)
	v.before = before
	if err != nil {
		return
	}
	v.from, err = allowed(before)
	if err != nil {
		return
	}
	v.to, err = allowed(after)
	return
}
