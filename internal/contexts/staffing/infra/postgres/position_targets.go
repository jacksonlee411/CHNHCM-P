package postgres

import (
	"context"
	"errors"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (u *unit) arrangementRules(ctx context.Context) (string, []s.AssignmentPolicy, error) {
	ent, e := u.Enterprise(ctx, false)
	if e != nil {
		return "", nil, e
	}
	if e = access.RequireRule(ctx, u.guard, ent.ID, "assignmentpolicy.check"); e != nil {
		return "", nil, e
	}
	repo := u.policyStore()
	head, e := repo.Head(ctx)
	if e != nil {
		return "", nil, e
	}
	rows, e := repo.Load(ctx, head)
	return head, rows, e
}
func (st *Store) HireArrangement(ctx context.Context, c f.Credentials, in h.ArrangementQuery) (out h.ArrangementMode, err error) {
	term, e := hireDates(in.Arrival, in.LastDay)
	if e != nil {
		return out, e
	}
	if !f.ValidID(in.Person) {
		return out, f.Fail(400, "HIRE_INPUT", "人员无效")
	}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		permission := hirePermission(ctx, in.RehireOf, in.Position != "")
		ok, e := u.employmentAllowed(ctx, permission, in.Person, "", "", true)
		if e != nil {
			return e
		}
		if !ok {
			return f.Fail(403, "HIRE_DENIED", "没有本次办理权限")
		}
		if in.RehireOf != nil {
			if e = u.checkRehireOrigin(ctx, in.Person, term.From, in.RehireOf); e != nil {
				return e
			}
		}
		if e = u.arrangementMode(ctx, term, in.Person, "", in.Position, permission, "hire", nil, &out); e != nil {
			return e
		}
		if out.PositionRequired && permission == access.DirectHire {
			allowed, err := u.employmentAllowed(ctx, "hire", in.Person, "", "", true)
			if err != nil {
				return err
			}
			if !allowed {
				return f.Fail(403, "HIRE_DENIED", "没有按岗位入职权限")
			}
		}
		return nil
	})
	return
}
func (u *unit) arrangementMode(ctx context.Context, term f.Period, person, employer, position, permission, purpose string, assignment *h.Action, out *h.ArrangementMode) error {
	head, policies, e := u.arrangementRules(ctx)
	if e != nil {
		return e
	}
	ent := u.enterprise.ID
	if e = assignmentMode(term, ent, purpose, policies, out); e != nil {
		return e
	}
	if position != "" && !out.JobRequired {
		if !f.ValidID(position) {
			return f.Fail(400, "HIRE_INPUT", "岗位无效")
		}
		ok, e := u.positionEmploymentScope(ctx, position, term, person, employer, permission, purpose)
		if e != nil {
			return e
		}
		if !ok {
			return f.Fail(403, "HIRE_DENIED", "所选安排超出获权范围")
		}
		var retained []f.Period
		prior := ""
		if assignment != nil {
			prior = assignment.Assignment
			retained, e = u.retainedPosition(ctx, *assignment, position)
		}
		if e != nil {
			return e
		}
		segments, e := u.checkPositionAssignment(ctx, s.AssignmentCheck{Period: term, Enterprise: ent, Category: "Employee", Purpose: purpose, Position: position}, head, policies, false, retained, assignmentOwner(purpose), prior, "")
		if e != nil {
			return e
		}
		v := segments[0]
		out.Department = &org.EligibleEntity{ID: v.DepartmentID, Name: v.DepartmentName}
		out.Job = &org.EligibleEntity{ID: v.JobID, Name: v.JobName}
	}
	return nil
}
func (st *Store) TransferArrangement(ctx context.Context, c f.Credentials, id string, in h.TransferArrangementQuery) (out h.ArrangementMode, err error) {
	err = st.within(ctx, c, false, true, func(u *unit) error {
		a, e := u.assignmentAt(ctx, id, in.BusinessDate, "")
		if e != nil {
			return e
		}
		if e = u.requireEmployment(ctx, "transfer", a.Person, a.Employer, a.Department); e != nil {
			return e
		}
		term, e := u.maintenancePeriod(ctx, a, in.BusinessDate, "Transfer")
		if e != nil {
			return e
		}
		return u.arrangementMode(ctx, term, a.Person, a.Employer, in.Position, "transfer", "transfer", &a, &out)
	})
	return
}
func (u *unit) positionTargets(ctx context.Context, term f.Period, in h.TargetSearch, permission, purpose string, assignment *h.Action, out *[]org.EligibleEntity) error {
	listingPermission := ""
	if purpose == "transfer" {
		listingPermission = permission
	}
	head, policies, e := u.arrangementRules(ctx)
	if e != nil {
		return e
	}
	ent := u.enterprise.ID
	allowed, e := u.positionReadable(ctx, ent)
	if e != nil || !allowed {
		return e
	}
	skip := (in.Page - 1) * 20
	for offset := 0; ; offset += 64 {
		rs, e := u.tx.Query(ctx, `SELECT p.id FROM staffing.position p JOIN staffing.position_read r ON (p.instance_id,p.id,p.source_id)=(r.instance_id,r.object_id,r.source_id)
 JOIN staffing.position_revision v ON (v.instance_id,v.object_id,v.record_id,v.revision)=(r.instance_id,r.object_id,r.record_id,r.revision)
   WHERE p.instance_id=$1 AND p.enterprise_id=$2 AND r.active AND daterange(r.start_date,r.end_date,'[)') && daterange($3::date,nullif($4,'')::date,'[)')
   AND strpos(lower(v.data_name),$5)>0 GROUP BY p.id ORDER BY min(v.data_name) COLLATE "C",p.id LIMIT 64 OFFSET $6`, u.store.Instance, ent, term.From, term.Until, strings.ToLower(strings.TrimSpace(in.Search)), offset)
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rs, pgx.RowTo[string])
		if e != nil {
			return e
		}
		for _, id := range ids {
			visible, e := u.positionEmploymentScope(ctx, id, term, in.Person, in.Employer, permission, purpose)
			if e != nil {
				return e
			}
			if !visible {
				continue
			}
			var retained []f.Period
			prior := ""
			if assignment != nil {
				prior = assignment.Assignment
				retained, e = u.retainedPosition(ctx, *assignment, id)
				if e != nil {
					return e
				}
			}
			seg, e := u.checkPositionAssignment(ctx, s.AssignmentCheck{Period: term, Enterprise: ent, Category: "Employee", Purpose: purpose, Position: id, Job: in.Job, Department: in.Department}, head, policies, false, retained, assignmentOwner(purpose), prior, listingPermission)
			if e != nil {
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status >= 500 {
					return e
				}
				continue
			}
			for _, p := range seg {
				if p.Position == "" || !strings.Contains(strings.ToLower(p.PositionName), strings.ToLower(strings.TrimSpace(in.Search))) {
					continue
				}
				if skip > 0 {
					skip--
				} else {
					*out = append(*out, org.EligibleEntity{ID: id, Name: p.PositionName})
				}
				break
			}
			if len(*out) == 20 {
				return nil
			}
		}
		if len(ids) < 64 {
			return nil
		}
	}
}

func assignmentOwner(purpose string) string {
	if purpose == "recruit" {
		return "M05"
	}
	return "M04"
}
func (st *Store) OfferTargets(ctx context.Context, c f.Credentials, in h.TargetSearch) (out []org.EligibleEntity, err error) {
	out = []org.EligibleEntity{}
	term, e := hireDates(in.Arrival, in.LastDay)
	if e != nil {
		return nil, e
	}
	if !f.ValidID(in.Person) || in.Page < 1 || in.Page > 1000000 {
		return nil, f.Fail(400, "OFFER_INPUT", "请核对人员与查询页")
	}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		ok, e := u.employmentAllowed(ctx, "offer.issue", in.Person, in.Employer, in.Department, true)
		if e != nil {
			return e
		}
		if !ok {
			return f.Fail(403, "OFFER_DENIED", "没有相应录用权")
		}
		switch in.Kind {
		case "employer":
			return u.employerTargets(ctx, term, h.EmployerSearch{Person: in.Person, Arrival: in.Arrival, LastDay: in.LastDay, Department: in.Department, Search: in.Search, Page: in.Page}, "offer.issue", &out)
		case "job", "department":
			return u.arrangementTargets(ctx, term, in, in.Kind+"Id", "offer.issue", &out)
		case "position":
			return u.positionTargets(ctx, term, in, "offer.issue", "recruit", nil, &out)
		default:
			return f.Fail(400, "OFFER_INPUT", "录用候选类型无效")
		}
	})
	return
}
func (st *Store) OfferArrangement(ctx context.Context, c f.Credentials, in h.ArrangementQuery) (out h.ArrangementMode, err error) {
	term, e := hireDates(in.Arrival, in.LastDay)
	if e != nil {
		return out, e
	}
	if !f.ValidID(in.Person) {
		return out, f.Fail(400, "OFFER_INPUT", "人员无效")
	}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		ok, e := u.employmentAllowed(ctx, "offer.issue", in.Person, "", "", true)
		if e != nil {
			return e
		}
		if !ok {
			return f.Fail(403, "OFFER_DENIED", "没有相应录用权")
		}
		return u.arrangementMode(ctx, term, in.Person, "", in.Position, "offer.issue", "recruit", nil, &out)
	})
	return
}

func assignmentMode(term f.Period, ent, purpose string, policies []s.AssignmentPolicy, out *h.ArrangementMode) error {
	rules := app.QuotaPolicies(ent, policies)
	var days []string
	for _, r := range rules {
		if r.Purpose == purpose && r.Category == "Employee" {
			days = append(days, r.From, r.Until)
		}
	}
	for _, p := range term.Split(days) {
		rule, e := d.ApplicablePolicy(rules, ent, "Employee", purpose, p.From)
		if e != nil {
			return e
		}
		if rule.Mode == "JobOnly" {
			out.JobRequired = true
		} else {
			out.PositionRequired = true
		}
	}
	return nil
}
