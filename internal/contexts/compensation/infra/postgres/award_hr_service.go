package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"context"
	"slices"
)

// The adoption belongs to the decision day. Permission to open it follows
// the selected assignment's service responsibility on the operating day.
func (u *unit) mayReadServiceOriginal(ctx context.Context, term st.PayAssignment, day string, history bool) (bool, error) {
	fact, err := u.currentAssignmentService(ctx, term)
	if err != nil || fact.AreaID == "" {
		return false, err
	}
	use := access.HRServiceUse{Fact: fact}
	allowed, err := access.HRServiceAllowed(ctx, u.guard, access.HRServiceAssignmentSourceRead, use)
	if err != nil || !allowed || (!history && day >= u.today) {
		return allowed, err
	}
	return access.HRServiceAllowed(ctx, u.guard, access.HRServiceAssignmentSourceHistory, use)
}

// Use the guarded M04 original of this specific term on the operating day.
func (u *unit) currentAssignmentService(ctx context.Context, term st.PayAssignment) (access.HRServiceFact, error) {
	current, err := u.store.ServiceSources.HRServiceAt(ctx, term.Employment, term.Assignment, u.today)
	if err != nil {
		if problem, ok := fault(err); ok && (problem.Code == "HR_SERVICE_OBJECT" || problem.Code == "HR_SERVICE_DATE") {
			return access.HRServiceFact{}, nil
		}
		return access.HRServiceFact{}, err
	}
	return access.HRServiceFact{InstanceID: u.store.Instance, EnterpriseID: u.enterprise.ID, ObjectKind: "assignment", ObjectID: term.Assignment, Day: u.today, Revision: current.Revision, AreaID: current.Area, SubareaID: current.Subarea}, nil
}

// An as-yet unregistered term has no service area on which to grant source
// access. M04 lets a holder of a duty on the original object see that vacancy.
func (u *unit) mayReadUnregisteredService(ctx context.Context, term st.PayAssignment, day string) (bool, error) {
	if day < u.today {
		return false, nil
	}
	current, err := u.store.ServiceSources.HRServiceAt(ctx, term.Employment, term.Assignment, u.today)
	if err != nil {
		if issue, ok := fault(err); ok && (issue.Code == "HR_SERVICE_OBJECT" || issue.Code == "HR_SERVICE_DATE") {
			return false, nil
		}
		return false, err
	}
	if current.SourceKind != "unregistered" {
		return false, nil
	}
	obj := access.HRServiceObject{InstanceID: u.store.Instance, EnterpriseID: u.enterprise.ID, EmploymentID: term.Employment, AssignmentID: term.Assignment, PersonID: term.Person, EmployerID: term.Employer, Revision: term.Source}
	for _, action := range []string{access.HRServiceObjectRegister, access.HRServiceObjectTransfer, access.HRServiceObjectCorrect} {
		d, err := u.guard.Decide(ctx, access.Intent{Kind: "hr-service-object", Action: action, EnterpriseID: u.enterprise.ID, HRServiceObject: &obj, Fields: []string{access.HRServiceAssignmentField}})
		if err != nil {
			return false, err
		}
		if d.Allowed && slices.Contains(d.ReadFields, access.HRServiceAssignmentField) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) recordAwardService(ctx context.Context, u *unit, r awardRow) error {
	a := r.adoption.service
	if a == nil {
		return nil
	}
	_, err := u.tx.Exec(ctx, `INSERT INTO compensation.award_hr_service_adoption
    (instance_id,assignment_id,award_id,revision,employment_id,source_kind,period,publication,record_id,record_revision,
     area_id,area_name,area_source,area_record,area_revision,subarea_id,subarea_name,subarea_source,subarea_record,subarea_revision)
     VALUES($1,$2,$3,$4,$5,$6,daterange($7::date,$8::date,'[)'),$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		s.Instance, r.Assignment, r.ID, r.Revision, a.Employment, a.SourceKind, a.From, optional(a.Until), optional(a.Publication), optional(a.Record), optional(a.Revision),
		optional(a.Area), optional(a.AreaName), optional(a.AreaSource), optional(a.AreaRecord), optional(a.AreaRevision),
		optional(a.Subarea), optional(a.SubareaName), optional(a.ChildSource), optional(a.ChildRecord), optional(a.ChildRevision))
	return err
}
