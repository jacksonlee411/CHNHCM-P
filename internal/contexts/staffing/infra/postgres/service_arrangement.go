package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// A role may give access to one current arrangement without allowing a directory
// search by department or a read of its employment history.
func hasServiceArrangement(guard access.Guard) bool {
	return slices.ContainsFunc(guard.Grants(), func(g access.Grant) bool {
		return g.Action == access.HRServiceAssignmentRead
	})
}

func (s *Store) readableServiceArrangement(ctx context.Context, guard access.Guard, enterprise string, term access.QueryTerm, employment string) (access.HRServiceFact, bool, error) {
	var zero access.HRServiceFact
	current, active, err := s.HRServiceReportTermAt(ctx, term.Assignment, term.CurrentDay)
	if err != nil || !active {
		return zero, false, err
	}
	if current.Person != term.Person || current.Employment != employment || current.Employer != term.Employer {
		return zero, false, nil
	}
	source, err := s.HRServiceAt(ctx, employment, term.Assignment, term.CurrentDay)
	if err != nil || source.SourceKind == "unregistered" {
		return zero, false, err
	}
	term.Department, term.CurrentDepartment, term.CurrentGrade = current.Department, current.Department, current.Grade
	fact := access.HRServiceFact{InstanceID: s.Instance, EnterpriseID: enterprise, ObjectKind: "assignment", ObjectID: term.Assignment, Day: term.CurrentDay, Revision: source.Revision, AreaID: source.Area, SubareaID: source.Subarea}
	allowed, err := access.HRServiceAssignmentReadable(ctx, guard, enterprise, term, fact)
	return fact, allowed, err
}

func (u *unit) serviceArrangementReadable(ctx context.Context, employment, assignment, person, employer string) (bool, error) {
	ent, err := u.Enterprise(ctx, false)
	if err != nil {
		return false, err
	}
	term := access.QueryTerm{Assignment: assignment, Person: person, Employer: employer, CurrentDay: u.now.In(f.Shanghai).Format(time.DateOnly)}
	_, allowed, err := u.store.readableServiceArrangement(u.transactionContext(ctx), u.guard, ent.ID, term, employment)
	return allowed, err
}

func (u *unit) currentServiceTerm(ctx context.Context, c f.Credentials, a h.Action, today string) (*h.TermLink, error) {
	if !hasServiceArrangement(u.guard) {
		return nil, nil
	}
	ok, err := u.serviceArrangementReadable(ctx, a.Employment, a.Assignment, a.Person, a.Employer)
	if err != nil || !ok {
		return nil, err
	}
	people, _, err := u.store.HirePeople.RecognizedPeople(u.transactionContext(ctx), c, []string{a.Person}, "")
	var denied *f.Fault
	if errors.As(err, &denied) && denied.Status == 403 {
		return nil, nil
	}
	if err != nil || len(people) != 1 {
		return nil, err
	}
	current := h.CurrentArrangement{Day: today, Name: people[0].Name, Number: people[0].Number}
	err = u.tx.QueryRow(ctx, `SELECT adopted_department_name,adopted_job_name FROM staffing.assignment_placement_details
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND period @> $4::date`, u.store.Instance, a.Assignment, a.SourceVersion, today).Scan(&current.Department, &current.Job)
	if err != nil {
		return nil, err
	}
	return &h.TermLink{Assignment: a.Assignment, RecordNumber: a.RecordNumber, From: a.From, Until: a.Until, CurrentArrangement: &current}, nil
}
