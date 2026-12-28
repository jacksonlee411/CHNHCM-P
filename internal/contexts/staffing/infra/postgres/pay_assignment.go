package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

// Payroll consumes the identity and effective interval only. Keep the
// founding action, revision and head joins of assignmentIdentitySQL, without
// constructing full hire, promotion or probation documents for every row.
// Bind the founding action to an actual locked head before expanding its
// published revision. OFFSET 0 preserves the keyed lateral lookup even on
// fresh databases where estimates for each instance are still one row.
const payIdentitySQL = `SELECT e.id,t.id,t.record_number,e.person_id,e.employer_id,
 coalesce(e.entry_department,t.department_id::text),coalesce(e.job_id,t.job_id),h.version,
 lower(t.period)::text,coalesce((SELECT x.first_inactive::text FROM staffing.assignment_exit x JOIN staffing.assignment_member xm USING(instance_id,assignment_id,action_id)
 WHERE x.instance_id=t.instance_id AND x.assignment_id=t.id AND xm.version=h.version),upper(t.period)::text,''),
 EXISTS(SELECT FROM staffing.assignment_member cm JOIN staffing.employment_action c ON (c.instance_id,c.id)=(cm.instance_id,cm.action_id)
 WHERE (cm.instance_id,cm.assignment_id,cm.version)=(h.instance_id,h.assignment_id,h.version) AND c.kind='CancelHire'),coalesce(t.bu_id::text,'')
 FROM staffing.assignment t
 JOIN staffing.assignment_head h ON (h.instance_id,h.assignment_id)=(t.instance_id,t.id)
 JOIN LATERAL (
 SELECT emp.id,emp.person_id,emp.employer_id,coalesce(r.entry_department,origin.department_id::text) AS entry_department,origin.job_id
 FROM staffing.assignment_member m
 JOIN staffing.employment_action a ON (a.instance_id,a.assignment_id,a.id)=(m.instance_id,m.assignment_id,m.action_id)
 JOIN LATERAL (SELECT id,person_id,employer_id FROM staffing.employment WHERE instance_id=a.instance_id AND id=a.employment_id OFFSET 0) emp ON true
 JOIN LATERAL (SELECT instance_id,action_id,revision,entry_department,business_date FROM staffing.employment_revision_details
 WHERE (instance_id,action_id,revision)=(m.instance_id,m.action_id,m.revision) OFFSET 0) r ON true
 LEFT JOIN staffing.employment_revision_publication issued ON (issued.instance_id,issued.action_id,issued.revision)=(r.instance_id,r.action_id,r.revision)
 LEFT JOIN staffing.assignment_placement_details origin ON (origin.instance_id,origin.assignment_id,origin.version)=(issued.instance_id,issued.assignment_id,issued.version) AND origin.period @> r.business_date
 WHERE (m.instance_id,m.assignment_id,m.version)=(h.instance_id,h.assignment_id,h.version)
 AND a.kind IN ('Hire','AdditionalAssignment','ParallelEmployment','Rehire') OFFSET 0
 ) e ON true
 WHERE t.instance_id=$1 `

type payIdentity struct {
	foundation.Period
	Employment, Assignment, Person, Employer, Department, Job, SourceVersion, BU string
	RecordNumber                                                                 int
	Cancelled                                                                    bool
}

func scanPayIdentity(row pgx.Row) (v payIdentity, err error) {
	err = row.Scan(&v.Employment, &v.Assignment, &v.RecordNumber, &v.Person, &v.Employer, &v.Department, &v.Job, &v.SourceVersion, &v.From, &v.Until, &v.Cancelled, &v.BU)
	return
}

type deskPayKey struct{}
type deskPayReads struct {
	*payPopulation
	enterprise, subject string
}

func (s *Store) DeskPayReads(ctx context.Context, enterprise, subject, today string) context.Context {
	b := s.payBasis(ctx, foundation.Period{}, today)
	return context.WithValue(ctx, deskPayKey{}, &deskPayReads{b, enterprise, subject})
}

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
	var a payIdentity
	var e error
	var locked bool
	b, _ := ctx.Value(populationKey{}).(*payPopulation)
	// A workbench can publish evidence immediately only on its own
	// transaction. Savepoints can roll back their new locks independently.
	desk, _ := ctx.Value(deskPayKey{}).(*deskPayReads)
	deskRead := !writing && serviceRead == nil && desk != nil && b == nil && desk.store == s && desk.parent == tx && desk.today == currentDay && desk.enterprise == enterprise && desk.subject == subject
	if deskRead {
		b = desk.payPopulation
	}
	if serviceRead == nil && b != nil && (!writing || b.payroll != nil) && b.store == s && b.today == currentDay && b.owns(tx) && (!b.individual || b.span.Includes(day)) {
		a, locked = b.identities[id]
		if locked && b.person != "" && b.person != a.Person {
			locked = false
		}
		if locked && (a.Assignment != id || !foundation.ValidID(a.SourceVersion)) {
			return out, st.PayAssignmentUnpublished
		}
	}
	if !locked {
		var person string
		e = tx.QueryRow(ctx, "SELECT person_id FROM staffing.assignment WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&person)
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
		a, e = scanPayIdentity(tx.QueryRow(ctx, payIdentitySQL+" AND t.id=$2 FOR SHARE OF h", s.Instance, id))
		if errors.Is(e, pgx.ErrNoRows) {
			return out, st.PayAssignmentUnpublished
		}
		if e != nil {
			return out, e
		}
		if a.Person != person || a.Assignment != id || !foundation.ValidID(a.SourceVersion) {
			return out, st.PayAssignmentUnpublished
		}
	}
	// The current head owns the security scope. A dated segment below supplies salary facts only.
	var currentDepartment string
	var currentGrade string
	if !a.Cancelled && a.Period.Includes(currentDay) && locked {
		p := b.placement[id]
		currentDepartment, currentGrade = p.department, p.grade
	} else if !a.Cancelled && a.Period.Includes(currentDay) {
		var todayGrade *h.GradeRef
		e = tx.QueryRow(ctx, `SELECT department_id::text,published_grade FROM staffing.assignment_placement_details
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`,
			s.Instance, id, a.SourceVersion, currentDay).Scan(&currentDepartment, &todayGrade)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if todayGrade != nil {
			currentGrade = todayGrade.ID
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
	query.CurrentGrade = currentGrade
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
	out = st.PayAssignment{BU: a.BU, CurrentDepartment: currentDepartment, RecordNumber: a.RecordNumber, Cancelled: a.Cancelled, Person: a.Person, Assignment: id, Employment: a.Employment, Employer: a.Employer, Source: a.SourceVersion, Department: a.Department, Job: a.Job, From: a.From, Until: a.Until}
	out.CurrentGrade = currentGrade
	// A month can begin before this assignment exists. Let period readers advance
	// to its first day instead of treating the entire month as inactive.
	if !a.Cancelled && day < a.From {
		out.NextChange = a.From
		return out, nil
	}
	var grade *h.GradeRef
	// Decode the business placement only after the individual decision.
	var found bool
	if locked {
		for _, segment := range b.segments[id] {
			if segment.Includes(day) && segment.source == a.SourceVersion {
				out.Department, out.Job, out.Location = segment.department, segment.job, segment.location
				out.SegmentFrom, out.SegmentUntil = segment.From, segment.Until
				if len(segment.grade) > 0 {
					if err := json.Unmarshal(segment.grade, &grade); err != nil {
						return out, err
					}
				}
				found = true
				break
			}
		}
	}
	if !found {
		e = tx.QueryRow(ctx, `SELECT department_id,job_id,published_grade,coalesce(location_id::text,''),lower(period)::text,coalesce(upper(period)::text,'') FROM staffing.assignment_placement_details WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`, s.Instance, id, a.SourceVersion, day).Scan(&out.Department, &out.Job, &grade, &out.Location, &out.SegmentFrom, &out.SegmentUntil)
	}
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
	// Only a retained candidate can publish its job to the next reader.
	// A rolled-back lock must never authenticate a later publication.
	key := [2]string{enterprise, out.Job}
	var job d.Timeline
	var reused bool
	if locked || deskRead {
		job, reused = b.jobs[key]
	}
	if !reused {
		job, e = s.publishedPayJob(ctx, tx, enterprise, &out, day)
		if e != nil {
			return out, e
		}
		if locked && !deskRead {
			if save, ok := tx.(interface{ OnRelease(func()) }); ok && tx != b.parent {
				save.OnRelease(func() { b.jobs[key] = job })
			}
		}
	} else {
		e = applyPublishedJob(&out, job, day)
	}
	if e == nil && deskRead && currentDepartment != "" && !a.Cancelled && a.Period.Includes(currentDay) {
		b.identities[id] = a
		b.placement[id] = currentPlacement{department: currentDepartment, grade: currentGrade}
		b.jobs[key] = job
	}
	return out, e
}

func applyPublishedJob(out *st.PayAssignment, job d.Timeline, day string) error {
	ix := d.At(job, day)
	if ix+1 < len(job.Records) && (out.NextChange == "" || job.Records[ix+1].Date < out.NextChange) {
		out.NextChange = job.Records[ix+1].Date
	}
	if ix >= 0 && job.Records[ix].Active() {
		r := job.Records[ix]
		out.Family, out.JobSource, out.JobRevision = r.Data["jobFamilyId"], job.Source, r.Revision
		out.JobRecord = r.ID
	}
	if !foundation.ValidID(out.JobSource) || !foundation.ValidID(out.JobRecord) || !foundation.ValidID(out.JobRevision) {
		return st.PayAssignmentUnpublished
	}
	return nil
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
		if e == st.PayAssignmentDenied {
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

// The actual reader and the projection of a named assignment use the same
// locked job publication. The projection never returns job or salary data.
func (s *Store) publishedPayJob(ctx context.Context, tx pgx.Tx, enterprise string, out *st.PayAssignment, day string) (d.Timeline, error) {
	const query = "SELECT source_id,publication FROM staffing.job_published_head WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3"
	var job d.Timeline
	// Consume and check the job before any later result in the same batch.
	// A broken publication takes precedence over missing payroll details.
	check := func(row pgx.Row) error {
		var raw []byte
		var head string
		err := row.Scan(&head, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return st.PayAssignmentUnpublished
		}
		if err != nil {
			return err
		}
		job, err = decode(raw, d.Job)
		if err != nil {
			return err
		}
		if job.ID != out.Job || head != job.Source {
			return st.PayAssignmentUnpublished
		}
		return applyPublishedJob(out, job, day)
	}
	var e error
	if trial, ok := tx.(interface {
		SendRosterBatch(context.Context, *pgx.Batch, string, string, string) error
	}); ok {
		// READ COMMITTED must take the publication snapshot after the lock.
		var batch pgx.Batch
		batch.Queue(sharedAdvisoryLockSQL, lockKey(objectGuard(d.Job), s.Instance, out.Job))
		batch.Queue(query, s.Instance, enterprise, out.Job).QueryRow(check)
		e = trial.SendRosterBatch(ctx, &batch, out.Assignment, day, out.SegmentUntil)
	} else {
		if e = lock(ctx, tx, true, objectGuard(d.Job), s.Instance, out.Job); e != nil {
			return d.Timeline{}, e
		}
		e = check(tx.QueryRow(ctx, query, s.Instance, enterprise, out.Job))
	}
	if e != nil {
		return d.Timeline{}, e
	}
	return job, nil
}
