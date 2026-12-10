package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type serviceSchedules struct {
	owner   serviceOwner
	base    serviceTimeline
	direct  serviceTimeline
	today   string
	current d.ServiceRecord
}

func (p serviceSchedules) at(day string) (d.ServiceSpan, error) {
	var term []d.ServiceSpan
	if p.owner.Assignment != "" {
		term = p.direct.Spans
	}
	return d.ServiceOn(day, p.owner.Lifetime, p.base.Spans, term)
}

func (u *unit) serviceSchedules(ctx context.Context, employment, assignment string, writing bool) (p serviceSchedules, err error) {
	base, err := u.store.serviceOwner(ctx, u.tx, employment, "")
	if err != nil {
		return p, err
	}
	if writing {
		if err = lock(ctx, u.tx, false, "staffing.hire.person", u.store.Instance, base.Person); err != nil {
			return p, err
		}
		base, err = u.store.serviceOwner(ctx, u.tx, employment, "")
		if err != nil {
			return p, err
		}
	}
	p.base, err = u.store.serviceTimeline(ctx, u.tx, base, true)
	if err != nil {
		return p, err
	}
	p.owner, p.direct = base, p.base
	if assignment != "" {
		p.owner, err = u.store.serviceOwner(ctx, u.tx, employment, assignment)
		if err != nil {
			return p, err
		}
		p.owner.Cancelled = p.owner.Cancelled || base.Cancelled
		p.owner.Lifetime.From = max(p.owner.Lifetime.From, base.Lifetime.From)
		if base.Lifetime.Until != "" && (p.owner.Lifetime.Until == "" || base.Lifetime.Until < p.owner.Lifetime.Until) {
			p.owner.Lifetime.Until = base.Lifetime.Until
		}
		p.direct, err = u.store.serviceTimeline(ctx, u.tx, p.owner, true)
		if err != nil {
			return p, err
		}
	}
	p.today = u.now.In(f.Shanghai).Format(time.DateOnly)
	if !p.owner.Cancelled && p.owner.Lifetime.Valid() && p.owner.Lifetime.Includes(p.today) {
		selected, e := p.at(p.today)
		if e != nil {
			return p, e
		}
		p.current = selected.Record
	}
	return p, nil
}

func serviceTarget(r d.ServiceRecord) org.HRManagementTarget {
	return org.HRManagementTarget{AreaID: r.Area, SubareaID: r.Subarea}
}

func (u *unit) serviceObject(ctx context.Context, p serviceSchedules) (access.HRServiceObject, error) {
	ent, err := u.Enterprise(ctx, false)
	return access.HRServiceObject{InstanceID: u.store.Instance, EnterpriseID: ent.ID, EmploymentID: p.owner.Employment,
		AssignmentID: p.owner.Assignment, PersonID: p.owner.Person, EmployerID: p.owner.Employer, Revision: p.owner.ObjectVersion}, err
}

func (u *unit) serviceObjectAllowed(ctx context.Context, obj access.HRServiceObject, action string) (bool, error) {
	decision, err := u.guard.Decide(u.transactionContext(ctx), access.Intent{Kind: "hr-service-object", Action: action, EnterpriseID: obj.EnterpriseID, HRServiceObject: &obj, Fields: []string{access.HRServiceAssignmentField}})
	return decision.Allowed && slices.Contains(decision.ReadFields, access.HRServiceAssignmentField), err
}

func (u *unit) serviceAllowed(ctx context.Context, p serviceSchedules, action string) (bool, error) {
	obj, err := u.serviceObject(ctx, p)
	if err != nil {
		return false, err
	}
	if action == "maintain" || (action == "read" && p.current.Area == "") {
		for _, op := range []string{access.HRServiceObjectRegister, access.HRServiceObjectTransfer, access.HRServiceObjectCorrect} {
			allowed, e := u.serviceObjectAllowed(ctx, obj, op)
			if e != nil {
				return false, e
			}
			if allowed {
				return true, nil
			}
		}
		return false, nil
	}
	if p.current.Area == "" {
		return false, nil
	}
	kind, id := "relationship", obj.EmploymentID
	read, history := access.HRServiceRelationshipSourceRead, access.HRServiceRelationshipSourceHistory
	if obj.AssignmentID != "" {
		kind, id = "assignment", obj.AssignmentID
		read, history = access.HRServiceAssignmentSourceRead, access.HRServiceAssignmentSourceHistory
	}
	right := map[string]string{"read": read, "history": history,
		"contract.read": "hrservice.contract.read", "contract.manage": "hrservice.contract.maintain", "contract.history": "hrservice.contract.history"}[action]
	if right == "" {
		return false, nil
	}
	return access.HRServiceAllowed(u.transactionContext(ctx), u.guard, right, access.HRServiceUse{Fact: access.HRServiceFact{
		InstanceID: obj.InstanceID, EnterpriseID: obj.EnterpriseID, ObjectKind: kind, ObjectID: id, Day: p.today, Revision: p.current.Revision, AreaID: p.current.Area, SubareaID: p.current.Subarea,
	}})
}

func servicePoint(r d.ServiceRecord) access.HRServicePoint {
	if r.Area == "" {
		return access.HRServicePoint{Unregistered: true}
	}
	revision := r.AreaRev
	if r.Subarea != "" {
		revision = r.SubareaRev
	}
	return access.HRServicePoint{AreaID: r.Area, SubareaID: r.Subarea, Revision: revision}
}

func (u *unit) checkServiceChange(ctx context.Context, p serviceSchedules, op, day string, before, after access.HRServicePoint) error {
	object, e := u.serviceObject(ctx, p)
	if e != nil {
		return e
	}
	switch op {
	case "correct":
		// Corrections require their own object permission, including the
		// segments that become registered or unregistered when dates move.
	case "end":
		op = "end-exception"
	case "delete":
		op = "delete-entry"
	default:
		op = "transfer"
		if before.Unregistered {
			op = "first"
		}
	}
	return access.RequireHRServiceChange(u.transactionContext(ctx), u.guard, op, day, object, before, after)
}

func serviceDenied() error {
	return f.Fail(403, "HR_SERVICE_DENIED", "当前权限不允许办理该对象或服务范围")
}

func (s *Store) HRServiceChoices(ctx context.Context, c f.Credentials, employment string, in h.HRServiceSearch) (out []org.HRManagementChoice, err error) {
	if in.Operation != "" && !slices.Contains([]string{"assign", "transfer", "correct"}, in.Operation) || !f.ValidDate(in.BusinessAt) || in.Page < 1 || in.Page > 10000 || in.Area != "" && !f.ValidID(in.Area) || len(in.Search) > 400 {
		return nil, f.Fail(422, "HR_SERVICE_SEARCH", "请核对业务日期、范围和候选页")
	}
	err = s.within(ctx, c, false, true, func(u *unit) error {
		p, e := u.serviceSchedules(ctx, employment, in.Assignment, false)
		if e != nil {
			return e
		}
		if e = u.requireService(ctx, p, "maintain"); e != nil {
			return e
		}
		if s.HRServiceDirectory == nil {
			return f.Fail(503, "HR_SERVICE_UNAVAILABLE", "服务归属办理暂不可用")
		}
		actual, e := p.at(in.BusinessAt)
		if e != nil {
			return e
		}
		op := "transfer"
		if actual.Kind == d.ServiceUnregistered {
			op = "assign"
		}
		if in.Operation == "correct" {
			op = "correct"
		} else if in.Operation != "" && op != in.Operation {
			out = []org.HRManagementChoice{}
			return nil
		}
		out = []org.HRManagementChoice{}
		skip := (in.Page - 1) * 25
		directory := s.HRServiceDirectory
		txCtx := u.transactionContext(ctx)
		query := org.HRManagementChoiceQuery{BusinessAt: in.BusinessAt, AreaID: in.Area, Search: in.Search}
		eligible := func(choice org.HRManagementChoice) (bool, error) {
			revision := choice.Area.Revision
			if choice.Subarea != nil {
				revision = choice.Subarea.Revision
			}
			point := access.HRServicePoint{AreaID: choice.Target.AreaID, SubareaID: choice.Target.SubareaID, Revision: revision}
			if e := u.checkServiceChange(ctx, p, op, in.BusinessAt, servicePoint(actual.Record), point); e != nil {
				var fault *f.Fault
				if errors.As(e, &fault) && fault.Status == 403 {
					return false, nil
				}
				return false, e
			}
			if skip > 0 {
				skip--
				return false, nil
			}
			out = append(out, choice)
			return len(out) == 25, nil
		}
		full, e := visitServiceChoices(txCtx, directory, query, eligible)
		if e != nil || full || in.Area != "" {
			return e
		}
		// A role can be granted one child without a direct grant on the parent.
		// Enumerate parents privately and return only individually authorized leaves.
		_, e = visitServiceChoices(txCtx, directory, org.HRManagementChoiceQuery{BusinessAt: in.BusinessAt}, func(parent org.HRManagementChoice) (bool, error) {
			query.AreaID = parent.Target.AreaID
			return visitServiceChoices(txCtx, directory, query, eligible)
		})
		return e
	})
	return
}

func visitServiceChoices(ctx context.Context, dir org.HRManagementChoiceDirectory, q org.HRManagementChoiceQuery, visit func(org.HRManagementChoice) (bool, error)) (bool, error) {
	for q.Page = 1; ; q.Page++ {
		choices, more, err := dir.HRManagementChoices(ctx, q)
		if err != nil {
			return false, err
		}
		for _, choice := range choices {
			if stop, err := visit(choice); err != nil || stop {
				return stop, err
			}
		}
		if !more {
			return false, nil
		}
		if len(choices) == 0 {
			return false, f.Fail(503, "HR_SERVICE_CATALOG", "目录候选暂不可用")
		}
	}
}

func (u *unit) servicePreconditionToken(purpose, employment, assignment, version string) string {
	sum := sha256.Sum256([]byte(purpose + "/" + u.store.Instance + "/" +
		u.guard.Principal().ID + "/" + employment + "/" + assignment + "/" + version))
	return hex.EncodeToString(sum[:])
}

// An object's registration authority may prepare the currently unregistered
// object. It may not read the publication (possibly already planned) used
// internally for optimistic locking. Return matched, object-bound tokens for
// empty and nonempty timelines alike, without making either original readable.
func (u *unit) serviceEditVersions(p serviceSchedules) (employment, term string) {
	employment = p.base.Version
	if p.owner.Assignment != "" {
		term = p.direct.Version
	}
	if p.current.Area == "" {
		employment = u.servicePreconditionToken("hr-service-edit/v1", p.owner.Employment, "", employment)
		if p.owner.Assignment != "" {
			term = u.servicePreconditionToken("hr-service-edit/v1", p.owner.Employment, p.owner.Assignment, term)
		}
	}
	return
}

func (u *unit) requireService(ctx context.Context, p serviceSchedules, action string) error {
	allowed, err := u.serviceAllowed(ctx, p, action)
	if err != nil {
		return err
	}
	if !allowed {
		return serviceDenied()
	}
	return nil
}

func (s *Store) ViewHRService(ctx context.Context, c f.Credentials, employment, assignment, day string) (out h.HRServiceView, err error) {
	err = s.within(ctx, c, false, true, func(u *unit) error {
		p, e := u.serviceSchedules(ctx, employment, assignment, false)
		if e != nil {
			return e
		}
		if day == "" {
			day = max(p.today, p.owner.Lifetime.From)
			if p.owner.Lifetime.Until != "" && day >= p.owner.Lifetime.Until {
				end, parseErr := time.Parse(time.DateOnly, p.owner.Lifetime.Until)
				if parseErr != nil {
					return parseErr
				}
				day = end.AddDate(0, 0, -1).Format(time.DateOnly)
			}
		}
		if e = u.requireService(ctx, p, "read"); e != nil {
			return e
		}
		history, e := u.serviceAllowed(ctx, p, "history")
		if e != nil {
			return e
		}
		if day < p.today && !history {
			return serviceDenied()
		}
		out.Fact, e = s.HRServiceAt(u.transactionContext(ctx), employment, assignment, day)
		if e != nil {
			return e
		}
		// With no current service scope, object authority only opens the
		// unregistered preparation. A future date must not turn that authority
		// into access to a planned record and its adopted catalog originals.
		if p.current.Area == "" && out.Fact.SourceKind != string(d.ServiceUnregistered) {
			return serviceDenied()
		}
		out.Person, out.BusinessAt = p.owner.Person, day
		out.ObjectVersion = p.owner.ObjectVersion
		out.EmploymentVersion, out.TermVersion = u.serviceEditVersions(p)
		out.Direct = []st.HRServiceFact{}
		out.Actions = []string{}
		for _, span := range p.direct.Spans {
			if history || span.Includes(day) {
				sourceDay := span.From
				if span.Includes(day) {
					sourceDay = day
				}
				row, e := s.HRServiceAt(u.transactionContext(ctx), employment, assignment, sourceDay)
				if e != nil {
					return e
				}
				row.Period = span.Period
				out.Direct = append(out.Direct, row)
			}
		}
		if history {
			out.Actions = append(out.Actions, "history")
		}
		if s.HRServiceDirectory != nil {
			obj, e := u.serviceObject(ctx, p)
			if e != nil {
				return e
			}
			for _, candidate := range []struct{ name, action string }{
				{"assign", access.HRServiceObjectRegister}, {"transfer", access.HRServiceObjectTransfer}, {"correct", access.HRServiceObjectCorrect},
			} {
				ok, e := u.serviceObjectAllowed(ctx, obj, candidate.action)
				if e != nil {
					return e
				}
				if ok {
					out.Actions = append(out.Actions, candidate.name)
				}
			}
		}
		return nil
	})
	return
}

func (s *Store) HRServiceHistory(ctx context.Context, c f.Credentials, employment, assignment string) (out []h.HRServiceHistoryItem, err error) {
	err = s.within(ctx, c, false, true, func(u *unit) error {
		p, e := u.serviceSchedules(ctx, employment, assignment, false)
		if e != nil {
			return e
		}
		if e = u.requireService(ctx, p, "history"); e != nil {
			return e
		}
		kind := d.ServiceEmployment
		if assignment != "" {
			kind = d.ServiceAssignment
		}
		rows, e := u.tx.Query(ctx, `SELECT r.record_id,r.revision,coalesce(r.previous_revision::text,''),r.operation,lower(r.period)::text,coalesce(upper(r.period)::text,''),
			r.area_id,r.area_revision,coalesce(r.subarea_id::text,''),coalesce(r.subarea_revision::text,''),r.operator_name,r.recorded_at,
			coalesce(c.area_name,''),coalesce(c.subarea_name,''),coalesce(c.area_source::text,''),coalesce(c.area_record::text,''),
			coalesce(c.subarea_source::text,''),coalesce(c.subarea_record::text,'')
			FROM staffing.hr_service_revision r LEFT JOIN LATERAL (
				SELECT v.* FROM staffing.hr_service_catalog_adoption v WHERE v.instance_id=r.instance_id
				AND (v.publication,v.record_revision)=(CASE WHEN r.operation='delete' THEN r.previous_version ELSE r.revision END,
					CASE WHEN r.operation='delete' THEN r.previous_revision ELSE r.revision END)
				ORDER BY lower(v.period) LIMIT 1
			) c ON true WHERE r.instance_id=$1 AND r.employment_id=$2 AND r.assignment_id IS NOT DISTINCT FROM nullif($3,'')::uuid
			ORDER BY r.recorded_at DESC,r.revision`, s.Instance, employment, assignment)
		if e != nil {
			return e
		}
		out, e = pgx.CollectRows(rows, func(row pgx.CollectableRow) (item h.HRServiceHistoryItem, e error) {
			var at time.Time
			item.Employment, item.Assignment, item.SourceKind = employment, assignment, kind
			e = row.Scan(&item.Record, &item.Revision, &item.Previous, &item.Operation, &item.From, &item.Until, &item.Area, &item.AreaRevision, &item.Subarea, &item.ChildRevision, &item.Operator, &at,
				&item.AreaName, &item.SubareaName, &item.AreaSource, &item.AreaRecord, &item.ChildSource, &item.ChildRecord)
			item.Publication, item.RecordedAt = item.Revision, at.UTC().Format(time.RFC3339Nano)
			return
		})
		return e
	})
	return
}

func (u *unit) serviceReceipt(ctx context.Context, key string) (r h.HRServiceReceipt, digest string, err error) {
	var employment, assignment string
	r.SubmissionID = key
	err = u.tx.QueryRow(ctx, `SELECT employment_id,coalesce(assignment_id::text,''),record_id,revision,input_digest FROM staffing.hr_service_revision
		WHERE instance_id=$1 AND actor=$2 AND submission_id=$3`, u.store.Instance, u.guard.Principal().ID, key).Scan(&employment, &assignment, &r.Record, &r.Revision, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		r.Outcome = "not_applied"
		return r, "", nil
	}
	if err != nil {
		return
	}
	r.Outcome = "accepted"
	p, err := u.serviceSchedules(ctx, employment, assignment, false)
	if err != nil {
		return
	}
	var permitted bool
	permitted, err = u.serviceAllowed(ctx, p, "history")
	if !permitted {
		r.Record, r.Revision = "", ""
	}
	return
}

func (s *Store) ResolveHRService(ctx context.Context, c f.Credentials, key string) (out h.HRServiceReceipt, err error) {
	err = s.within(ctx, c, true, false, func(u *unit) error {
		if !f.ValidID(key) {
			return f.Fail(422, "HR_SERVICE_SUBMISSION", "提交号无效")
		}
		if e := lock(ctx, u.tx, false, "staffing.hr-service.submission", s.Instance, u.guard.Principal().ID, key); e != nil {
			return e
		}
		var e error
		out, _, e = u.serviceReceipt(ctx, key)
		if e != nil || out.Outcome == "accepted" {
			return e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO staffing.hr_service_not_applied(instance_id,actor,submission_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, s.Instance, u.guard.Principal().ID, key)
		return e
	})
	return
}
