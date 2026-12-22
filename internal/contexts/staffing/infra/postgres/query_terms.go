package postgres

import (
	"context"
	"errors"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Grant candidates, directory counts, report rows and point reads all use
// the published grade. An orphaned storage column never supplies authority.
const queryPublishedGrade = `coalesce(s.published_grade->>'id','')`

// The published assignment head supplies today's department. Historical segments
// and the original arrival department never extend a department-based grant.
const queryTermSource = ` FROM staffing.assignment t JOIN staffing.employment e ON (e.instance_id,e.id)=(t.instance_id,t.employment_id)
 JOIN staffing.assignment_head h ON (h.instance_id,h.assignment_id)=(t.instance_id,t.id)
 LEFT JOIN LATERAL (SELECT x.first_inactive FROM staffing.assignment_exit x JOIN staffing.assignment_member m USING(instance_id,assignment_id,action_id)
 WHERE (x.instance_id,x.assignment_id,m.version)=(t.instance_id,t.id,h.version)) ended ON true
 LEFT JOIN staffing.assignment_placement_details s ON (s.instance_id,s.assignment_id,s.version)=(t.instance_id,t.id,h.version) AND s.period @> $2::date
 AND t.period @> $2::date AND (ended.first_inactive IS NULL OR $2::date<ended.first_inactive)
 AND NOT EXISTS(SELECT FROM staffing.assignment_member m JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
 WHERE (m.instance_id,m.assignment_id,m.version)=(t.instance_id,t.id,h.version) AND a.kind='CancelHire') `

func (s *Store) GrantTerms(ctx context.Context, kind, scope, id, day string, protect bool) ([]access.TermIdentity, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("grant candidates require the management transaction")
	}
	if protect {
		var person string
		if err := tx.QueryRow(ctx, "SELECT person_id FROM staffing.assignment WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&person); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		if err := lock(ctx, tx, true, "staffing.hire.person", s.Instance, person); err != nil {
			return nil, err
		}
	}
	rows, e := tx.Query(ctx, `SELECT t.id,t.person_id,e.employer_id,h.version,t.record_number,lower(t.period)::text,
 coalesce(ended.first_inactive,upper(t.period))::text,coalesce(s.department_id::text,''),coalesce(s.adopted_department_name,''),`+queryPublishedGrade+`,
 s.grade_id::text IS DISTINCT FROM (s.published_grade->>'id') OR s.department_id IS NULL AND NOT EXISTS(SELECT FROM staffing.assignment_segment seg
 WHERE (seg.instance_id,seg.assignment_id,seg.version)=(t.instance_id,t.id,h.version)
 AND seg.period && daterange(lower(t.period),coalesce(ended.first_inactive,upper(t.period)),'[)')) AND NOT EXISTS(SELECT FROM staffing.assignment_member am
 JOIN staffing.employment_action ea ON (ea.instance_id,ea.id)=(am.instance_id,am.action_id)
 WHERE (am.instance_id,am.assignment_id,am.version)=(h.instance_id,h.assignment_id,h.version) AND ea.kind='CancelHire')`+queryTermSource+
		`WHERE t.instance_id=$1 AND ($3::uuid IS NULL OR t.id=$3) AND (CASE $4::text WHEN 'enterprise' THEN true WHEN 'person' THEN t.person_id=$5::uuid
 WHEN 'employer' THEN e.employer_id=$5::uuid WHEN 'department' THEN s.department_id=$5::uuid
 WHEN 'payroll_source_assignment' THEN NOT EXISTS(SELECT FROM staffing.assignment_member m
   JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
   WHERE (m.instance_id,m.assignment_id,m.version)=(t.instance_id,t.id,h.version) AND a.kind='CancelHire')
 ELSE false END) ORDER BY t.person_id,t.record_number,lower(t.period),t.id`,
		s.Instance, day, nullableQueryID(id), kind, scope)
	if e != nil {
		return nil, e
	}
	terms, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.TermIdentity, error) {
		var t access.TermIdentity
		var until *string
		err := row.Scan(&t.ID, &t.Person, &t.Employer, &t.Version, &t.Record, &t.From, &until, &t.Department, &t.DepartmentName, &t.CurrentGrade, &t.MissingPlacement)
		if until != nil {
			date, err := time.Parse(time.DateOnly, *until)
			if err != nil {
				return t, err
			}
			t.Last = date.AddDate(0, 0, -1).Format(time.DateOnly)
		}
		return t, err
	})
	if e != nil || !protect || id == "" || len(terms) != 1 || terms[0].MissingPlacement {
		return terms, e
	}
	ok, err := s.grantPublication(ctx, tx, terms[0], day)
	if err != nil {
		return nil, err
	}
	terms[0].MissingPlacement = !ok
	return terms, nil
}

// A valid gap or a past departure removes today's department but not the
// identity. A missing founding revision cannot establish even a directed grant.
func (s *Store) grantPublication(ctx context.Context, tx pgx.Tx, t access.TermIdentity, day string) (bool, error) {
	a, err := scanPayIdentity(tx.QueryRow(ctx, payIdentitySQL+" AND t.id=$2 FOR SHARE OF h", s.Instance, t.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if a.Assignment != t.ID || a.Person != t.Person || a.Employer != t.Employer || a.SourceVersion != t.Version || !f.ValidID(a.SourceVersion) {
		return false, nil
	}
	if t.Department == "" {
		return true, nil
	}
	if a.Cancelled || !a.Period.Includes(day) {
		return false, nil
	}
	var job string
	err = tx.QueryRow(ctx, `SELECT job_id FROM staffing.assignment_placement_details
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date AND department_id=$5`, s.Instance, t.ID, t.Version, day, t.Department).Scan(&job)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ent, err := s.Organization.StaffingEnterprise(ctx, false)
	if err != nil {
		return false, err
	}
	publication, err := s.publishedPayJob(ctx, tx, ent.ID, job)
	if err == nil {
		err = applyPublishedJob(&st.PayAssignment{}, publication, day)
	}
	if errors.Is(err, st.PayAssignmentUnpublished) {
		return false, nil
	}
	return err == nil, err
}
func nullableQueryID(id string) any {
	if id == "" {
		return nil
	}
	return id
}

type assignmentScopeFacts struct{ department, grade string }

func (u *unit) termQuery(ctx context.Context, action, assignment, person, employer, department string, capability bool, fields ...string) (bool, error) {
	if action != "directory" && action != "read" {
		return u.employmentAllowed(ctx, action, person, employer, department, capability, fields...)
	}
	term := access.QueryTerm{Assignment: assignment, Person: person, Employer: employer, Department: department}
	if assignment != "" {
		if u.queryTerms == nil {
			u.queryTerms = map[string]assignmentScopeFacts{}
		}
		term.CurrentDay = u.now.In(f.Shanghai).Format(time.DateOnly)
		current, found := u.queryTerms[assignment]
		if !found {
			err := u.tx.QueryRow(ctx, `SELECT coalesce(s.department_id::text,''),`+queryPublishedGrade+queryTermSource+` WHERE t.instance_id=$1 AND t.id=$3`, u.store.Instance, term.CurrentDay, assignment).Scan(&current.department, &current.grade)
			if errors.Is(err, pgx.ErrNoRows) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			u.queryTerms[assignment] = current
		}
		term.CurrentDepartment, term.CurrentGrade = current.department, current.grade
	}
	return u.store.EmploymentQuery(u.transactionContext(ctx), u.tx, u.guard.Principal().ID, action, term, capability, fields...)
}
func (u *unit) requireTerm(ctx context.Context, assignment, person, employer, department string) error {
	ok, err := u.termQuery(ctx, "read", assignment, person, employer, department, false)
	if err == nil && !ok {
		return f.Fail(403, "HIRE_DENIED", "当前权限不允许此办理")
	}
	return err
}
