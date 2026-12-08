package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"

	recruit "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type offerContext struct{}
type offerAdmission struct {
	offer recruit.Offer
	ref   recruit.HandoffRef
}

// Resolve the first published revision that established this assignment, including
// one subsequently cancelled. The current assignment controls who can read it.
func (s *Store) HireOfferForPay(ctx context.Context, enterprise, subject, person, assignment, businessAt, currentDay string) (*staff.HireOfferRef, error) {
	post, err := s.PayAssignment(ctx, enterprise, subject, assignment, businessAt, currentDay, false)
	if err != nil {
		return nil, err
	}
	if person != post.Person {
		return nil, unknownAssignment()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	var ref staff.HireOfferRef
	var direct, adopted bool
	err = tx.QueryRow(ctx, `SELECT a.id,r.revision,coalesce(o.offer_id::text,''),coalesce(o.accepted_version::text,''),
		o.action_id IS NULL AND h.fact_offer_is_object IS NOT TRUE AND h.fact_offer_offer IS NULL
		  AND h.fact_offer_version IS NULL AND h.fact_offer_number IS NULL AS direct,
		coalesce(h.fact_offer_is_object AND h.fact_offer_offer=o.offer_id AND h.fact_offer_version=o.accepted_version::text
		  AND o.revision=r.revision,false) AS adopted
		FROM staffing.assignment_source src
		JOIN staffing.assignment_publication p USING (instance_id,assignment_id,version)
		JOIN staffing.employment_action a ON (a.instance_id,a.assignment_id,a.id)=(src.instance_id,src.assignment_id,src.action_id)
		JOIN staffing.employment_action_revision r ON (r.instance_id,r.assignment_id,r.action_id,r.revision)=
			(src.instance_id,src.assignment_id,src.action_id,src.revision)
		LEFT JOIN staffing.action_hire_evidence h ON (h.instance_id,h.action_id,h.revision)=(r.instance_id,r.action_id,r.revision)
		LEFT JOIN staffing.action_secondary_evidence sec ON (sec.instance_id,sec.action_id,sec.revision)=(r.instance_id,r.action_id,r.revision)
		LEFT JOIN staffing.hired_offer o ON (o.instance_id,o.action_id)=(a.instance_id,a.id)
		WHERE src.instance_id=$1 AND src.assignment_id=$2 AND src.previous IS NULL AND r.previous_revision IS NULL
		  AND r.operation='Add' AND (
			(a.kind IN ('Hire','Rehire') AND h.is_object AND h.fact_identity_person_id=$3 AND h.fact_rule IS NOT NULL
			 AND h.fact_legal_is_list AND h.fact_segments_is_list AND sec.action_id IS NULL)
			OR (a.kind IN ('AdditionalAssignment','ParallelEmployment') AND sec.is_object AND sec.fact_legal_is_list
			 AND sec.fact_segments_is_list AND h.action_id IS NULL))`, s.Instance, assignment, person).
		Scan(&ref.HireAction, &ref.HireRevision, &ref.OfferID, &ref.HandoffVersion, &direct, &adopted)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil && direct {
		return nil, nil
	}
	if err == nil && adopted {
		return &ref, nil
	}
	return nil, f.Fail(409, "HIRE_OFFER_SOURCE", "无法核对该任职的入职来源")
}

func offerBinding(v recruit.Offer) h.OfferHireCommand {
	cmd := h.OfferHireCommand{Version: v.Version, Person: v.Person, Employer: v.Employer, Arrival: v.Arrival, LastDay: v.LastDay, Department: v.Department, Job: v.Job, Position: v.Position}
	for _, seg := range v.Segments {
		if seg.Includes(v.Arrival) {
			cmd.Department, cmd.Job = seg.DepartmentID, seg.JobID
			break
		}
	}
	return cmd
}
func offerHireInput(in h.OfferHireCommand) h.Hire {
	return h.Hire{Person: in.Person, Employer: in.Employer, Arrival: in.Arrival, LastDay: in.LastDay, Position: in.Position, Department: in.Department, Job: in.Job, Notice: "已接受的招聘录用", Grade: in.Grade, Expected: in.Expected}
}
func offerWork(ctx context.Context, v recruit.Offer) context.Context {
	return context.WithValue(ctx, offerContext{}, offerAdmission{v, recruit.HandoffRef{Offer: v.ID, Version: v.Version, Number: v.Number}})
}
func checkOfferHire(v recruit.Offer, in h.Hire, p hirePlan) error {
	conflict := f.Fail(409, "OFFER_HANDOFF", "招聘录用的岗位、职务或预留期间与入职不一致，请从原录用核对")
	days := []string{}
	for _, seg := range v.Segments {
		days = append(days, seg.From, seg.Until)
	}
	if p.Adoption == nil {
		return conflict
	}
	for _, seg := range p.Adoption.Segments {
		for _, period := range seg.Split(days) {
			i := slices.IndexFunc(v.Segments, func(s recruit.AssignmentSegment) bool { return s.Includes(period.From) })
			if i < 0 {
				return conflict
			}
			before := v.Segments[i]
			dept, job := seg.DepartmentID, seg.JobID
			if dept == "" {
				dept = in.Department
			}
			if job == "" {
				job = in.Job
			}
			if before.Position != seg.Position || before.DepartmentID != dept || before.JobID != job || before.Seats != seg.Seats {
				return conflict
			}
		}
	}
	return nil
}
func (u *unit) visibleHandoff(ctx context.Context, v recruit.Offer) (out h.OfferHireState, err error) {
	cmd := offerBinding(v)
	known, _, err := u.store.HirePeople.RecognizedPeople(u.transactionContext(ctx), u.credentials, []string{v.Person}, "")
	if err != nil {
		return
	}
	if len(known) != 1 {
		return
	}
	if v.AcceptedVersion != "" {
		var r h.ActionRef
		var id string
		err = u.tx.QueryRow(ctx, `SELECT s.action_id,s.revision,a.assignment_id FROM staffing.hired_offer s JOIN staffing.employment_action a ON (a.instance_id,a.id)=(s.instance_id,s.action_id) WHERE s.instance_id=$1 AND s.offer_id=$2 AND s.accepted_version=$3`, u.store.Instance, v.ID, v.AcceptedVersion).Scan(&r.Action, &r.Revision, &id)
		if err != nil {
			return
		}
		_, err = u.assignmentAt(ctx, id, v.Arrival, "")
		var fault *f.Fault
		if errors.As(err, &fault) && (fault.Status == 403 || fault.Status == 404) {
			return out, nil
		}
		if err != nil {
			return
		}
		out.Result, out.Assignment = &r, id
		return
	}
	allowed, err := u.employmentAllowed(ctx, "hire", v.Person, v.Employer, cmd.Department, false)
	if err != nil || !allowed {
		return
	}
	out.CanHire = v.Current && v.Status == "accepted" && slices.ContainsFunc(v.Segments, func(s recruit.AssignmentSegment) bool { return s.Includes(v.Arrival) })
	if out.CanHire {
		out.Binding = &cmd
	}
	return
}
func (st *Store) OfferHireState(ctx context.Context, c f.Credentials, id, version, grade string) (out h.OfferHireState, err error) {
	if !f.ValidID(id) || !f.ValidID(version) || (grade != "" && !f.ValidID(grade)) {
		return out, f.Fail(400, "OFFER_INPUT", "请核对原录用及版本")
	}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		v, e := st.OfferHandoffs.OfferForHire(u.transactionContext(ctx), c, id, version, false)
		if e != nil {
			return e
		}
		out, e = u.visibleHandoff(ctx, v)
		if e != nil || !out.CanHire {
			return e
		}
		out.Binding.Grade = grade
		p, e := u.prepareOfferArrangement(ctx, v, *out.Binding)
		if e != nil {
			return e
		}
		if len(p.Missing) > 0 {
			out.CanHire = false
			out.Missing = p.Missing
			out.Binding = nil
			return nil
		}
		rules, e := u.offerGradeRules(ctx, p, false)
		var fault *f.Fault
		if e != nil && !(errors.As(e, &fault) && fault.Status == 403 && grade == "") {
			return e
		}
		out.CanChooseGrade = e == nil
		periods, selected, e := u.adoptOfferGrade(ctx, &p, rules, grade)
		if errors.As(e, &fault) && fault.Code == "ASSIGNMENT_GRADE" {
			out.CanHire = false
			out.GradeIssue = fault.Message
			out.Binding = nil
			return nil
		}
		if e != nil {
			return e
		}
		out.Binding.GradePeriods = periods
		out.SelectedGrade = selected
		out.Binding.Expected = p.Adoption
		return nil
	})
	return
}
func (st *Store) HireFromOffer(ctx context.Context, c f.Credentials, id, key string, in h.OfferHireCommand) (h.Receipt, error) {
	return st.employmentCommand(ctx, c, key, []any{"offer-hire", id, in}, func(u *unit) (employmentResult, error) {
		if !f.ValidID(id) || !f.ValidID(in.Version) || !f.ValidID(in.Person) || (in.Grade != "" && !f.ValidID(in.Grade)) {
			return employmentResult{}, f.Fail(400, "OFFER_INPUT", "请核对原录用及人员")
		}
		if e := lock(ctx, u.tx, false, "staffing.hire.person", st.Instance, in.Person); e != nil {
			return employmentResult{}, e
		}
		txctx := u.transactionContext(ctx)
		v, e := st.OfferHandoffs.OfferForHire(txctx, c, id, in.Version, true)
		if e != nil {
			return employmentResult{}, e
		}
		binding := in
		binding.Expected, binding.Grade, binding.GradePeriods = nil, "", nil
		if v.Status != "accepted" || !reflect.DeepEqual(binding, offerBinding(v)) {
			return employmentResult{}, f.Fail(409, "OFFER_HANDOFF", "人员、用人单位、到岗日或任用安排与已接受录用不符")
		}
		if e = u.requireEmployment(ctx, "hire", v.Person, v.Employer, in.Department); e != nil {
			return employmentResult{}, e
		}
		state, e := u.visibleHandoff(ctx, v)
		if e != nil {
			return employmentResult{}, e
		}
		if state.Result != nil {
			return u.reuseOfferHire(ctx, v, *state.Result, in)
		}
		if !state.CanHire {
			return employmentResult{}, f.Fail(409, "OFFER_HANDOFF", "原录用或预留已变化，请先核实当前交接")
		}
		p, e := u.prepareOfferArrangement(ctx, v, in)
		if e != nil {
			return employmentResult{}, e
		}
		if len(p.Missing) > 0 {
			return employmentResult{}, f.Fail(409, "HIRE_IDENTITY", "请先补齐入职所需资料")
		}
		var rules []offerGradeRule
		if in.Grade != "" {
			if in.Expected == nil || in.Expected.Grade == nil || len(in.GradePeriods) == 0 {
				return employmentResult{}, f.Fail(409, "ASSIGNMENT_CHANGED", "请重新核对所选职级及适用期间")
			}
			rules, e = u.offerGradeRules(ctx, p, true)
			if e != nil {
				return employmentResult{}, e
			}
		}
		periods, _, e := u.adoptOfferGrade(ctx, &p, rules, in.Grade)
		if e != nil {
			return employmentResult{}, e
		}
		if !slices.Equal(in.GradePeriods, periods) || (in.Expected != nil && !reflect.DeepEqual(in.Expected.Grade, p.Adoption.Grade)) {
			return employmentResult{}, assignmentConflict()
		}
		result, e := u.savePreparedHire(offerWork(ctx, v), offerHireInput(in), p)
		if e != nil {
			return employmentResult{}, e
		}
		action, e := u.action(ctx, result.action)
		if e != nil {
			return employmentResult{}, e
		}
		converted, e := st.OfferHandoffs.CompleteHire(txctx, c, v, recruit.HireResult{Action: result.action, Revision: result.revision, Assignment: action.Assignment})
		if e != nil {
			return employmentResult{}, e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO staffing.hired_offer VALUES($1,$2,$3,$4,$5,$6)`, st.Instance, id, v.Version, converted, result.action, result.revision)
		return result, e
	})
}

func (u *unit) requireOfferGradeSource(ctx context.Context, field, id, day string) error {
	sources, err := u.PositionSources(ctx, field, []string{id}, false)
	if err != nil {
		return err
	}
	if len(sources) != 1 {
		return gradeUnavailable()
	}
	visible, err := app.HireGradeSourceVisible(ctx, u, field, sources[0], day)
	if err == nil && !visible {
		return f.Fail(403, "ASSIGNMENT_GRADE_READ", "无权读取本笔入职的职级来源")
	}
	return err
}

// Competing submissions compare the immutable hire revision even after later grade changes.
func (u *unit) reuseOfferHire(ctx context.Context, v recruit.Offer, original h.ActionRef, in h.OfferHireCommand) (employmentResult, error) {
	term, err := hireDates(in.Arrival, in.LastDay)
	if err != nil {
		return employmentResult{}, err
	}
	if in.Grade != "" {
		if err := u.requireOfferGradeSource(ctx, "gradeId", in.Grade, in.Arrival); err != nil {
			return employmentResult{}, err
		}
	}
	for _, seg := range v.Segments {
		if !seg.Overlaps(term) {
			continue
		}
		department := seg.DepartmentID
		if department == "" {
			department = in.Department
		}
		if err = u.requireEmployment(ctx, "hire", v.Person, v.Employer, department); err != nil {
			return employmentResult{}, err
		}
		if in.Grade != "" {
			job := seg.JobID
			if job == "" {
				job = in.Job
			}
			if err := u.requireOfferGradeSource(ctx, "jobId", job, max(seg.From, term.From)); err != nil {
				return employmentResult{}, err
			}
		}
	}
	var grade string
	err = u.tx.QueryRow(ctx, `SELECT coalesce(fact_grade_id::text,'') FROM staffing.action_hire_evidence WHERE instance_id=$1 AND action_id=$2 AND revision=$3 AND is_object`, u.store.Instance, original.Action, original.Revision).Scan(&grade)
	if errors.Is(err, pgx.ErrNoRows) {
		return employmentResult{}, assignmentConflict()
	}
	if err != nil {
		return employmentResult{}, err
	}
	if in.Grade != grade {
		return employmentResult{}, f.Fail(409, "OFFER_HANDOFF", "该录用已按另一份入职选择办理，请核对原入职")
	}
	return employmentResult{action: original.Action, revision: original.Revision, reused: true}, nil
}
func (u *unit) cancelAdoptedOffer(ctx context.Context, original, action, revision, day string) error {
	var ref recruit.HandoffRef
	err := u.tx.QueryRow(ctx, `SELECT offer_id,accepted_version FROM staffing.hired_offer WHERE instance_id=$1 AND action_id=$2`, u.store.Instance, original).Scan(&ref.Offer, &ref.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return u.store.OfferHandoffs.CancelHireConversion(u.transactionContext(ctx), u.credentials, ref, action, revision, day)
}
