package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

// Uses the caller's transaction and the same person and job guards as staffing maintenance.
func (s *Store) PayAssignment(ctx context.Context, enterprise, subject, id, day, currentDay string, writing bool) (out st.PayAssignment, err error) {
	out, err = s.payAssignment(ctx, enterprise, subject, id, day, currentDay, writing, nil)
	if err != nil {
		return st.PayAssignment{}, err
	}
	return
}

// ServicePayAssignment admits just the named basic-pay term via its effective service
// arrangement. The caller separately checks amount, operation and plan in this transaction.
func (s *Store) ServicePayAssignment(ctx context.Context, guard access.Guard, enterprise, id, day, currentDay string, writing bool) (st.PayAssignment, access.HRServiceFact, error) {
	var fact access.HRServiceFact
	if guard == nil || !hasServiceArrangement(guard) {
		return st.PayAssignment{}, fact, st.PayAssignmentDenied
	}
	check := func(term access.QueryTerm, employment string) (bool, error) {
		var ok bool
		var err error
		fact, ok, err = s.readableServiceArrangement(ctx, guard, enterprise, term, employment)
		return ok, err
	}
	post, err := s.payAssignment(ctx, enterprise, guard.Principal().ID, id, day, currentDay, writing, check)
	if err != nil {
		return st.PayAssignment{}, access.HRServiceFact{}, err
	}
	return post, fact, nil
}

func (s *Store) payAssignment(ctx context.Context, enterprise, subject, id, day, currentDay string, writing bool, serviceRead func(access.QueryTerm, string) (bool, error)) (out st.PayAssignment, err error) {
	if !foundation.ValidID(id) {
		return out, st.PayAssignmentAbsent
	}
	tx, ok := dbtx.From(ctx)
	if !ok {
		return out, errors.New("assignment source requires transaction")
	}
	var person, bu string
	e := tx.QueryRow(ctx, "SELECT person_id,coalesce(bu_id::text,'') FROM staffing.assignment WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&person, &bu)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, st.PayAssignmentAbsent
	}
	if e != nil {
		return out, e
	}
	if e = lock(ctx, tx, true, "staffing.hire.person", s.Instance, person); e != nil {
		return out, e
	}
	// A transfer may have committed since this salary snapshot began. Lock the
	// published row so PostgreSQL rejects that stale snapshot before projecting it.
	a, e := scanHireAction(tx.QueryRow(ctx, assignmentIdentitySQL+" FOR SHARE OF h", s.Instance, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, st.PayAssignmentUnpublished
	}
	if e != nil {
		return out, e
	}
	// The current head owns the security scope. A dated segment below supplies salary facts only.
	var currentDepartment string
	var todayGrade *h.GradeRef
	if !a.Cancelled && a.Period.Includes(currentDay) {
		e = tx.QueryRow(ctx, `SELECT department_id::text,published_grade FROM staffing.assignment_placement_details
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`,
			s.Instance, id, a.SourceVersion, currentDay).Scan(&currentDepartment, &todayGrade)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	}
	// A gap removes today's department authority, but a directed grant can
	// still apply. If the entire basis is absent, neither route can decide.
	if !a.Cancelled && currentDepartment == "" && (a.Period.Includes(currentDay) || a.Period.Includes(day)) {
		var known bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM staffing.assignment_segment
		 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3
		   AND period && daterange($4::date,NULLIF($5::text,'')::date,'[)'))`,
			s.Instance, id, a.SourceVersion, a.From, a.Until).Scan(&known)
		if e != nil {
			return out, e
		}
		if !known {
			return out, st.PayAssignmentUnpublished
		}
	}
	query := access.QueryTerm{Assignment: id, Person: a.Person, Employer: a.Employer, Department: currentDepartment, CurrentDepartment: currentDepartment, CurrentDay: currentDay}
	if todayGrade != nil {
		query.CurrentGrade = todayGrade.ID
	}
	var allowed bool
	if serviceRead == nil {
		query.DepartmentIsCurrent = true
		allowed, e = s.EmploymentQuery(ctx, tx, subject, "read", query, false)
	} else if !a.Cancelled && a.Period.Includes(currentDay) && currentDepartment != "" {
		allowed, e = serviceRead(query, a.Employment)
	}
	if e != nil {
		return out, e
	}
	if !allowed {
		return st.PayAssignment{}, st.PayAssignmentDenied
	}
	out = st.PayAssignment{BU: bu, CurrentDepartment: currentDepartment, RecordNumber: a.RecordNumber, Cancelled: a.Cancelled, Person: a.Person, Assignment: id, Employment: a.Employment, Employer: a.Employer, Source: a.SourceVersion, Department: a.Department, Job: a.Job, From: a.From, Until: a.Until}
	if todayGrade != nil {
		out.CurrentGrade = todayGrade.ID
	}
	// A month can begin before this assignment exists. Let period readers advance
	// to its first day instead of treating the entire month as inactive.
	if !a.Cancelled && day < a.From {
		out.NextChange = a.From
		return out, nil
	}
	var grade *h.GradeRef
	e = tx.QueryRow(ctx, `SELECT department_id,job_id,published_grade,coalesce(location_id::text,''),lower(period)::text,coalesce(upper(period)::text,'') FROM staffing.assignment_placement_details WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`, s.Instance, id, a.SourceVersion, day).Scan(&out.Department, &out.Job, &grade, &out.Location, &out.SegmentFrom, &out.SegmentUntil)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out.NextChange = out.SegmentUntil
	if errors.Is(e, pgx.ErrNoRows) && !a.Cancelled && a.Period.Includes(day) {
		e = tx.QueryRow(ctx, `SELECT coalesce(min(lower(period))::text,'') FROM staffing.assignment_placement_details
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND lower(period)>$4::date`, s.Instance, id, a.SourceVersion, day).Scan(&out.NextChange)
		return out, e
	}
	out.Active = e == nil && !a.Cancelled && a.Period.Includes(day)
	if !out.Active {
		return out, nil
	}
	if grade != nil {
		out.Grade, out.GradeName, out.GradeSource, out.GradeAdoption = grade.ID, grade.Name, grade.Source, grade.Revision
	}
	if writing {
		if e = lock(ctx, tx, true, objectGuard(d.Job), s.Instance, out.Job); e != nil {
			return out, e
		}
	}
	var raw []byte
	e = tx.QueryRow(ctx, "SELECT publication FROM staffing.job_published_head WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3", s.Instance, enterprise, out.Job).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	job, e := decode(raw, d.Job)
	if e != nil {
		return out, e
	}
	ix := d.At(job, day)
	if ix+1 < len(job.Records) && (out.NextChange == "" || job.Records[ix+1].Date < out.NextChange) {
		out.NextChange = job.Records[ix+1].Date
	}
	if ix >= 0 && job.Records[ix].Active() {
		r := job.Records[ix]
		out.Family, out.JobSource, out.JobRevision = r.Data["jobFamilyId"], job.Source, r.Revision
		out.JobRecord = r.ID
	}
	return out, nil
}

// OriginalPayPeriods projects only the dates of the pinned M04 revision.
func (s *Store) OriginalPayPeriods(ctx context.Context, assignment, source string, span foundation.Period) ([]foundation.Period, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT lower(active)::text, upper(active)::text FROM (
        SELECT period * daterange($4,$5,'[)') AS active FROM staffing.assignment_placement_details
        WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period && daterange($4,$5,'[)')
    ) segments ORDER BY lower(active)`, s.Instance, assignment, source, span.From, span.Until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v foundation.Period, err error) {
		err = row.Scan(&v.From, &v.Until)
		return
	})
}

// PayCoverageChanged compares the immutable term segments actually covering this payroll period.
func (s *Store) PayCoverageChanged(ctx context.Context, enterprise, subject, id, source, today string, period foundation.Period) (bool, error) {
	current, err := s.PayAssignment(ctx, enterprise, subject, id, period.From, today, false)
	if err != nil || current.Source == source {
		return false, err
	}
	if current.Cancelled {
		return true, nil
	}
	tx, ok := dbtx.From(ctx)
	if !ok {
		return false, errors.New("pay coverage requires a bound transaction")
	}
	var changed bool
	err = tx.QueryRow(ctx, `SELECT range_agg(period * daterange($5,$6,'[)')) FILTER (WHERE version=$3)
 IS DISTINCT FROM range_agg(period * daterange($5,$6,'[)')) FILTER (WHERE version=$4)
 FROM staffing.assignment_placement_details WHERE instance_id=$1 AND assignment_id=$2 AND version IN ($3,$4)
 AND period && daterange($5,$6,'[)')`, s.Instance, id, source, current.Source, period.From, period.Until).Scan(&changed)
	return changed, err
}

// Apply the same current M04 query scope to each potential paying post.
func (s *Store) PayPersonPosts(ctx context.Context, enterprise, subject, person, day, today string) ([]st.PayAssignment, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("paying posts require a bound transaction")
	}
	rows, e := tx.Query(ctx, "SELECT id::text FROM staffing.assignment WHERE instance_id=$1 AND person_id=$2 ORDER BY record_number,id", s.Instance, person)
	if e != nil {
		return nil, e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	out := []st.PayAssignment{}
	for _, id := range ids {
		term, e := s.PayAssignment(ctx, enterprise, subject, id, day, today, false)
		// All other failures invalidate the enumerated set, including a
		// missing publication which has the same external response as denial.
		if errors.Is(e, st.PayAssignmentDenied) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if term.Active {
			out = append(out, term)
		}
	}
	return out, nil
}

// PayRosterPeople enumerates identities for an internal compensation census.
// The caller resolves every post using the scoped PayPersonPosts port.
func (s *Store) PayRosterPeople(ctx context.Context) ([]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, "SELECT DISTINCT person_id::text FROM staffing.assignment WHERE instance_id=$1 ORDER BY 1", s.Instance)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
