package postgres

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type dutyContext struct{}
type dutyAdmission struct {
	assignment, position string
	f.Period
}

func (u *unit) dutyPositionName(ctx context.Context, a h.Action, position string, period f.Period, right string) (string, error) {
	ent, e := u.Enterprise(ctx, false)
	if e != nil {
		return "", e
	}
	visible, e := u.positionReadable(ctx, ent.ID)
	if e != nil {
		return "", e
	}
	if !visible {
		return "", f.Fail(403, "DUTY_DENIED", "当前权限不能读取该岗位的履职资料")
	}
	p, e := u.Load(ctx, d.Position, position, "")
	if e != nil {
		return "", e
	}
	var bounds []string
	for _, row := range p.Records {
		bounds = append(bounds, row.Date, row.End)
	}
	for _, span := range period.Split(bounds) {
		i := d.At(p, span.From)
		if i < 0 || !p.Records[i].Active() {
			return "", f.Fail(409, "DUTY_POSITION", "实际履职期间没有有效岗位")
		}
		for _, grant := range []string{"read", right} {
			if e = u.requireEmployment(ctx, grant, a.Person, a.Employer, p.Records[i].Data["departmentId"]); e != nil {
				return "", e
			}
		}
	}
	return p.Records[d.At(p, period.From)].Data["name"], nil
}

func (u *unit) dutyDecision(ctx context.Context, a h.Action, ref h.DecisionRef) (h.DecisionOption, error) {
	if !validDecisionRef(ref) {
		return h.DecisionOption{}, appointmentConflict()
	}
	if e := lock(ctx, u.tx, true, "staffing.appointment", u.store.Instance, ref.Source); e != nil {
		return h.DecisionOption{}, e
	}
	opt, e := scanDecision(u.tx.QueryRow(ctx, `WITH versions AS (SELECT * FROM staffing.appointment_version WHERE instance_id=$1 AND source=$3 ORDER BY edition DESC LIMIT 1) `+memberSelect, u.store.Instance, a.Person, ref.Source))
	if errors.Is(e, pgx.ErrNoRows) {
		return opt, appointmentConflict()
	}
	if e != nil {
		return opt, e
	}
	if opt.Ref != ref || opt.Position == nil || opt.Employer != nil && opt.Employer.ID != a.Employer {
		return opt, appointmentConflict()
	}
	return opt, nil
}
func (st *Store) DutySources(ctx context.Context, c f.Credentials, id string) (out h.DutySources, err error) {
	out = h.DutySources{Decisions: []h.DecisionOption{}, Observations: []h.DutyEvidence{}}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		a, e := u.assignmentIdentity(ctx, id)
		if e != nil {
			return e
		}
		can, e := u.termQuery(ctx, "read", a.Assignment, a.Person, a.Employer, "", true)
		if e != nil {
			return e
		}
		if !can {
			return unknownAssignment()
		}
		permit := func(pos string, period f.Period, right string) (bool, error) {
			_, e := u.dutyPositionName(ctx, a, pos, period, right)
			var fault *f.Fault
			if errors.As(e, &fault) && (fault.Status == 403 || fault.Status == 409) {
				return false, nil
			}
			return e == nil, e
		}
		ent, e := u.Enterprise(ctx, false)
		if e != nil {
			return e
		}
		ok, e := u.positionReadable(ctx, ent.ID)
		if e != nil || !ok {
			return e
		}
		rows, e := u.tx.Query(ctx, latestDecisions+memberSelect+" ORDER BY v.number,v.source", u.store.Instance, a.Person)
		if e != nil {
			return e
		}
		choices, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (h.DecisionOption, error) { return scanDecision(r) })
		if e != nil {
			return e
		}
		for _, opt := range choices {
			if opt.Position == nil || opt.Arrival == "" || opt.Employer != nil && opt.Employer.ID != a.Employer || !a.Includes(opt.Arrival) {
				continue
			}
			at, e := u.assignmentAt(ctx, id, opt.Arrival, "")
			if e != nil {
				var fault *f.Fault
				if errors.As(e, &fault) && fault.Status == 403 {
					continue
				}
				return e
			}
			period, e := hireDates(opt.Arrival, opt.LastDay)
			if e != nil {
				return e
			}
			for _, right := range []string{"duty.correct", "duty.verify"} {
				ok, e := u.employmentAllowed(ctx, right, at.Person, at.Employer, at.Department, false)
				if e != nil {
					return e
				}
				if !ok {
					continue
				}
				ok, e = permit(opt.Position.ID, period, right)
				if e != nil {
					return e
				}
				if ok {
					out.Decisions = append(out.Decisions, h.DecisionOption{Ref: opt.Ref, Number: opt.Number, DecisionRow: h.DecisionRow{Position: opt.Position, Person: a.Person, Arrival: opt.Arrival, LastDay: opt.LastDay}})
					break
				}
			}
		}
		rows, e = u.tx.Query(ctx, `SELECT r.fact FROM staffing.duty_observation o JOIN staffing.duty_observation_head x ON (o.instance_id,o.id)=(x.instance_id,x.observation_id) JOIN staffing.duty_observation_revision r ON (r.instance_id,r.observation_id,r.version)=(x.instance_id,x.observation_id,x.version)
       WHERE o.instance_id=$1 AND o.assignment_id=$2 ORDER BY o.issuer,o.number`, u.store.Instance, id)
		if e != nil {
			return e
		}
		proofs, e := pgx.CollectRows(rows, pgx.RowTo[h.DutyEvidence])
		if e != nil {
			return e
		}
		for _, v := range proofs {
			at, e := u.assignmentAt(ctx, id, v.From, "")
			if e != nil {
				var fault *f.Fault
				if errors.As(e, &fault) && fault.Status == 403 {
					continue
				}
				return e
			}
			can, e := u.employmentAllowed(ctx, "duty.correct", at.Person, at.Employer, at.Department, false)
			if e != nil {
				return e
			}
			if can {
				ok, e := permit(v.Position, v.Period, "duty.correct")
				if e != nil {
					return e
				}
				if ok {
					out.Observations = append(out.Observations, v)
				}
			}
		}
		return nil
	})
	return
}
func (st *Store) ReceiveDuty(ctx context.Context, c f.Credentials, id, key string, in h.DutyObservation) (out h.DutyEvidence, err error) {
	err = st.within(ctx, c, true, false, func(u *unit) error {
		var e error
		out, e = u.receiveDuty(ctx, id, key, in)
		return e
	})
	return
}
func (u *unit) lockDutyAssignment(ctx context.Context, id string) error {
	a, err := u.assignmentIdentity(ctx, id)
	if err != nil {
		return err
	}
	return lock(ctx, u.tx, false, "staffing.hire.person", u.store.Instance, a.Person)
}

func (u *unit) receiveDuty(ctx context.Context, id, key string, in h.DutyObservation) (out h.DutyEvidence, err error) {
	in.Issuer, in.Number = strings.TrimSpace(in.Issuer), strings.TrimSpace(in.Number)
	if !f.ValidID(key) || !f.ValidID(id) || in.Issuer == "" || in.Number == "" || utf8.RuneCountInString(in.Issuer) > 160 || utf8.RuneCountInString(in.Number) > 160 || in.Previous != nil && (!f.ValidID(in.Previous.ID) || !f.ValidID(in.Previous.Version)) {
		return out, f.Fail(400, "DUTY_EVIDENCE", "请核对出勤原件的出具方、编号与修订")
	}
	term, e := hireDates(in.From, in.LastDay)
	if e != nil {
		return out, e
	}
	today := u.now.In(f.Shanghai).Format(time.DateOnly)
	if !f.ValidDate(in.ObservedThrough) || in.ObservedThrough < in.From || in.ObservedThrough > today || in.LastDay != "" && in.LastDay > in.ObservedThrough {
		return out, f.Fail(409, "DUTY_NOT_OBSERVED", "只能依据已核实的实际到岗及出勤记录办理")
	}
	if e := u.lockDutyAssignment(ctx, id); e != nil {
		return out, e
	}
	a, e := u.assignmentAt(ctx, id, in.From, "")
	if e != nil {
		return out, e
	}
	verifiedEnd := in.LastDay
	if verifiedEnd == "" {
		verifiedEnd = in.ObservedThrough
	}
	if !a.Includes(in.From) || a.Cancelled || !a.Includes(verifiedEnd) {
		return out, f.Fail(409, "DUTY_TERM", "实际履职须在该任期内")
	}
	if e = u.requireEmployment(ctx, "duty.verify", a.Person, a.Employer, a.Department); e != nil {
		return out, e
	}
	if e = lock(ctx, u.tx, false, "staffing.duty.paper", u.store.Instance, id, in.Issuer, in.Number); e != nil {
		return out, e
	}
	digest, e := hireDigest([]any{id, in})
	if e != nil {
		return out, e
	}
	var priorDigest string
	e = u.tx.QueryRow(ctx, `SELECT digest,fact FROM staffing.duty_observation_revision WHERE instance_id=$1 AND version=$2 AND actor=$3`, u.store.Instance, key, u.guard.Principal().ID).Scan(&priorDigest, &out)
	if e == nil {
		if digest != priorDigest {
			return out, assignmentConflict()
		}
		_, e = u.dutyPositionName(ctx, a, out.Position, out.Period, "duty.verify")
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	dispatch, e := u.dutyDecision(ctx, a, in.Dispatch)
	if e != nil {
		return out, e
	}
	if dispatch.Arrival == "" || dispatch.Arrival > in.ObservedThrough {
		return out, f.Fail(409, "DUTY_DISPATCH", "派岗原件须记载已到的派岗日期")
	}
	name, e := u.dutyPositionName(ctx, a, dispatch.Position.ID, term, "duty.verify")
	if e != nil {
		return out, e
	}
	var proof, previous string
	e = u.tx.QueryRow(ctx, `SELECT o.id,x.version FROM staffing.duty_observation o JOIN staffing.duty_observation_head x ON (o.instance_id,o.id)=(x.instance_id,x.observation_id) WHERE o.instance_id=$1 AND o.assignment_id=$2 AND o.issuer=$3 AND o.number=$4`, u.store.Instance, id, in.Issuer, in.Number).Scan(&proof, &previous)
	if !errors.Is(e, pgx.ErrNoRows) && e != nil {
		return out, e
	}
	if previous != "" && (in.Previous == nil || in.Previous.ID != proof || in.Previous.Version != previous) || previous == "" && in.Previous != nil {
		return out, assignmentConflict()
	}
	if previous != "" {
		var old h.DutyEvidence
		if e = u.tx.QueryRow(ctx, `SELECT fact FROM staffing.duty_observation_revision WHERE instance_id=$1 AND observation_id=$2 AND version=$3`, u.store.Instance, proof, previous).Scan(&old); e != nil {
			return out, e
		}
		was, e := u.assignmentAt(ctx, id, old.From, "")
		if e != nil {
			return out, e
		}
		if e = u.requireEmployment(ctx, "duty.verify", was.Person, was.Employer, was.Department); e != nil {
			return out, e
		}
		if _, e = u.dutyPositionName(ctx, was, old.Position, old.Period, "duty.verify"); e != nil {
			return out, e
		}
	}
	if proof == "" {
		proof = f.NewID()
		if _, e = u.tx.Exec(ctx, `INSERT INTO staffing.duty_observation VALUES($1,$2,$3,$4,$5)`, u.store.Instance, proof, id, in.Issuer, in.Number); e != nil {
			return out, e
		}
	}
	out = h.DutyEvidence{DutyRef: h.DutyRef{ID: proof, Version: key}, Period: term, Dispatch: dispatch.Ref, DispatchNumber: dispatch.Number, Number: in.Number, Issuer: in.Issuer, ObservedThrough: in.ObservedThrough, Position: dispatch.Position.ID, PositionName: name}
	_, e = u.tx.Exec(ctx, `INSERT INTO staffing.duty_observation_revision(instance_id,observation_id,version,previous,actor,digest,dispatch,dispatch_version,fact) VALUES($1,$2,$3,nullif($4,'')::uuid,$5,$6,$7,$8,$9)`, u.store.Instance, proof, key, previous, u.guard.Principal().ID, digest, dispatch.Ref.Source, dispatch.Ref.Version, out)
	if e == nil {
		_, e = u.tx.Exec(ctx, `INSERT INTO staffing.duty_observation_head VALUES($1,$2,$3) ON CONFLICT(instance_id,observation_id) DO UPDATE SET version=excluded.version`, u.store.Instance, proof, key)
	}
	return out, e
}

// Read the cited edition even when the issuer has since corrected the paper.
func (u *unit) originalAttendancePeriod(ctx context.Context, a h.Action, duty *h.ActualDuty) (*f.Period, error) {
	if duty == nil || duty.DutyRef == nil {
		return nil, nil
	}
	var p f.Period
	err := u.tx.QueryRow(ctx, `SELECT r.fact->>'from',coalesce(r.fact->>'until','')
 FROM staffing.duty_observation o JOIN staffing.duty_observation_revision r ON (r.instance_id,r.observation_id)=(o.instance_id,o.id)
 WHERE o.instance_id=$1 AND o.assignment_id=$2 AND o.id=$3 AND r.version=$4`,
		u.store.Instance, a.Assignment, duty.ID, duty.Version).Scan(&p.From, &p.Until)
	if err != nil {
		return nil, err
	}
	at, err := u.assignmentAt(ctx, a.Assignment, p.From, a.SourceVersion)
	if err == nil {
		err = u.requireEmployment(ctx, "history", a.Person, a.Employer, at.Department)
	}
	if err == nil {
		_, err = u.dutyPositionName(ctx, a, duty.Position, p, "history")
	}
	var fault *f.Fault
	if errors.As(err, &fault) && (fault.Status == 403 || fault.Status == 404 || fault.Status == 409) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (u *unit) currentDutyObservation(ctx context.Context, id string, ref h.DutyRef) (h.DutyEvidence, error) {
	var proof h.DutyEvidence
	if !f.ValidID(ref.ID) || !f.ValidID(ref.Version) {
		return proof, assignmentConflict()
	}
	err := u.tx.QueryRow(ctx, `SELECT r.fact FROM staffing.duty_observation o
		JOIN staffing.duty_observation_head x ON (o.instance_id,o.id)=(x.instance_id,x.observation_id)
		JOIN staffing.duty_observation_revision r ON (r.instance_id,r.observation_id,r.version)=(x.instance_id,x.observation_id,x.version)
		WHERE o.instance_id=$1 AND o.assignment_id=$2 AND o.id=$3 AND x.version=$4 FOR SHARE OF x`,
		u.store.Instance, id, ref.ID, ref.Version).Scan(&proof)
	if errors.Is(err, pgx.ErrNoRows) {
		return proof, assignmentConflict()
	}
	return proof, err
}

func (u *unit) priorActualDuty(ctx context.Context, assignment string, action h.ActionRef) (*h.ActualDuty, error) {
	var prior *h.ActualDuty
	err := u.tx.QueryRow(ctx, `SELECT adoption#>'{transfer,after,duty}' FROM staffing.employment_action_revision
		WHERE instance_id=$1 AND assignment_id=$2 AND action_id=$3 AND revision=$4`, u.store.Instance, assignment, action.Action, action.Revision).Scan(&prior)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && prior == nil {
		return nil, assignmentConflict()
	}
	return prior, err
}

func (u *unit) dutyObservation(ctx context.Context, id string, in h.DutyCommand) (h.DutyEvidence, error) {
	if in.Paper != nil {
		return u.receiveDuty(ctx, id, f.NewID(), *in.Paper)
	}
	return u.currentDutyObservation(ctx, id, *in.Observation)
}

func citeObservation(duty *h.ActualDuty, proof h.DutyEvidence) {
	duty.DutyRef, duty.Issuer, duty.Number = &proof.DutyRef, proof.Issuer, proof.Number
	duty.Dispatch, duty.DispatchNumber = &proof.Dispatch, proof.DispatchNumber
}

func (u *unit) checkDutyCitationScope(ctx context.Context, a h.Action, position string, period f.Period) error {
	if !a.Includes(period.From) {
		return appointmentConflict()
	}
	origin, err := u.assignmentAt(ctx, a.Assignment, period.From, "")
	if err != nil {
		return err
	}
	if err = u.requireEmployment(ctx, "duty.correct", a.Person, a.Employer, origin.Department); err != nil {
		return err
	}
	_, err = u.dutyPositionName(ctx, origin, position, period, "duty.correct")
	return err
}

// New adoptions use the current source. A correction can keep its original
// citation even if the source owner subsequently issued another edition.
func (u *unit) citeDuty(ctx context.Context, a h.Action, duty *h.ActualDuty, in h.DutyCommand, prior *h.ActualDuty) error {
	if in.Observation != nil && in.Actual != nil {
		if prior != nil && prior.DutyRef != nil && *prior.DutyRef == *in.Observation {
			duty.DutyRef, duty.Issuer, duty.Number = prior.DutyRef, prior.Issuer, prior.Number
			duty.Dispatch, duty.DispatchNumber = prior.Dispatch, prior.DispatchNumber
			return nil
		}
		proof, err := u.currentDutyObservation(ctx, a.Assignment, *in.Observation)
		if err != nil {
			return err
		}
		if proof.Position != duty.Position {
			return f.Fail(409, "DUTY_SOURCE", "所引出勤资料与实际岗位不同")
		}
		if err = u.checkDutyCitationScope(ctx, a, duty.Position, proof.Period); err != nil {
			return err
		}
		citeObservation(duty, proof)
		return nil
	}
	if duty.Dispatch == nil {
		return nil
	}
	if prior != nil && prior.Dispatch != nil && *prior.Dispatch == *duty.Dispatch && duty.DutyRef == nil {
		duty.DispatchNumber = prior.DispatchNumber
		return nil
	}
	opt, err := u.dutyDecision(ctx, a, *duty.Dispatch)
	if err != nil {
		return err
	}
	if opt.Position.ID != duty.Position {
		return f.Fail(409, "DUTY_SOURCE", "所引派岗决定与实际岗位不同")
	}
	if in.Actual != nil && duty.DutyRef == nil {
		period, err := hireDates(opt.Arrival, opt.Arrival)
		if err != nil {
			return err
		}
		if err = u.checkDutyCitationScope(ctx, a, duty.Position, period); err != nil {
			return err
		}
	}
	duty.DispatchNumber = opt.Number
	return nil
}

func (u *unit) actualDuty(ctx context.Context, id string, in h.DutyCommand) (h.ActualDuty, error) {
	var duty h.ActualDuty
	today := u.now.In(f.Shanghai).Format(time.DateOnly)
	if in.Actual != nil {
		details := in.Actual
		period, err := hireDates(details.From, details.LastDay)
		if err != nil {
			return duty, err
		}
		if !f.ValidID(details.Position) {
			return duty, f.Fail(400, "DUTY_POSITION", "请选择实际履职岗位")
		}
		if period.From > today || details.LastDay > today {
			return duty, f.Fail(409, "DUTY_PERIOD", "实际履职日期不能晚于办理当日")
		}
		duty.Period, duty.Position, duty.ObservedThrough = period, details.Position, details.LastDay
		if duty.ObservedThrough == "" {
			duty.ObservedThrough = today
		}
		duty.Dispatch = details.Dispatch
	} else {
		// Previously submitted commands carry the dates in the adopted observation.
		proof, err := u.dutyObservation(ctx, id, in)
		if err != nil {
			return duty, err
		}
		duty.Period, duty.Position, duty.ObservedThrough = proof.Period, proof.Position, proof.ObservedThrough
		citeObservation(&duty, proof)
	}
	a, err := u.assignmentAt(ctx, id, duty.From, "")
	if err != nil {
		return duty, err
	}
	if err = u.requireEmployment(ctx, "duty.correct", a.Person, a.Employer, a.Department); err != nil {
		return duty, err
	}
	var prior *h.ActualDuty
	if in.Action != nil && in.Actual != nil {
		prior, err = u.priorActualDuty(ctx, id, *in.Action)
		if err != nil {
			return duty, err
		}
		if prior.Position != duty.Position {
			prior = nil
		} else if prior.Period == duty.Period {
			duty.ObservedThrough = prior.ObservedThrough
		}
	}
	if a.Cancelled || !a.Includes(duty.From) || duty.Until == "" && !a.Includes(duty.ObservedThrough) || a.Until != "" && duty.Until > a.Until {
		return duty, f.Fail(409, "DUTY_TERM", "实际履职须在该任期内")
	}
	scope := duty.Period
	if scope.Until == "" {
		scope.Until = a.Until
	}
	duty.PositionName, err = u.dutyPositionName(ctx, a, duty.Position, scope, "duty.correct")
	if err != nil {
		return duty, err
	}
	err = u.citeDuty(ctx, a, &duty, in, prior)
	return duty, err
}

func (st *Store) RecordDuty(ctx context.Context, c f.Credentials, id, key string, in h.DutyCommand) (h.Receipt, error) {
	return st.employmentCommand(ctx, c, key, []any{"actual-duty", id, in}, func(u *unit) (employmentResult, error) {
		if !in.Action.Valid() || in.Actual == nil && in.Paper == nil && in.Observation == nil ||
			in.Paper != nil && (in.Observation != nil || in.Actual != nil) ||
			in.Actual != nil && in.Actual.Dispatch != nil && in.Observation != nil {
			return employmentResult{}, f.Fail(400, "DUTY_INPUT", "请填写实际岗位和履职期间，引用资料时选择一份来源")
		}
		if err := u.lockDutyAssignment(ctx, id); err != nil {
			return employmentResult{}, err
		}
		// The old form supplied the chosen position via its dispatch. If its
		// attendance fields are blank, record the HR-entered dates directly.
		if p := in.Paper; p != nil && p.Previous == nil && strings.TrimSpace(p.Issuer) == "" && strings.TrimSpace(p.Number) == "" {
			if _, err := hireDates(p.From, p.LastDay); err != nil {
				return employmentResult{}, err
			}
			a, err := u.assignmentAt(ctx, id, p.From, "")
			if err != nil {
				return employmentResult{}, err
			}
			if err = u.requireEmployment(ctx, "duty.correct", a.Person, a.Employer, a.Department); err != nil {
				return employmentResult{}, err
			}
			opt, err := u.dutyDecision(ctx, a, p.Dispatch)
			if err != nil {
				return employmentResult{}, err
			}
			in.Actual = &h.DutyDetails{Position: opt.Position.ID, From: p.From, LastDay: p.LastDay, Dispatch: &p.Dispatch}
			in.Paper = nil
		}
		duty, err := u.actualDuty(ctx, id, in)
		if err != nil {
			return employmentResult{}, err
		}
		edit := recordEdit{kind: "Transfer", duty: &duty, paperBased: in.Actual == nil, RecordMaintenance: h.RecordMaintenance{ExpectedSource: in.Expected, BusinessDate: duty.From, Position: duty.Position}}
		if in.Actual == nil {
			edit.Notice = "派岗决定及核实的实际出勤原件"
		}
		if in.Action != nil {
			edit.action, edit.ExpectedRevision, edit.operation = in.Action.Action, in.Action.Revision, "Correct"
		}
		return u.editRecord(ctx, id, edit)
	})
}
