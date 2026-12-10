package postgres

import (
	"context"
	"errors"
	"time"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.HRServiceSources = (*Store)(nil)
var _ org.HRManagementUsage = (*Store)(nil)

type serviceOwner struct {
	Employment, Assignment, Person, Employer, ObjectVersion string
	Lifetime                                                f.Period
	Cancelled                                               bool
}

func (s *Store) serviceOwner(ctx context.Context, tx pgx.Tx, employment, assignment string) (o serviceOwner, err error) {
	if !f.ValidID(employment) || assignment != "" && !f.ValidID(assignment) {
		return o, unavailableServiceOwner()
	}
	o.Employment, o.Assignment = employment, assignment
	if assignment != "" {
		var a h.Action
		a, err = scanHireAction(tx.QueryRow(ctx, assignmentIdentitySQL, s.Instance, assignment))
		if errors.Is(err, pgx.ErrNoRows) || err == nil && a.Employment != employment {
			return o, unavailableServiceOwner()
		}
		o.Person, o.Employer, o.ObjectVersion, o.Lifetime, o.Cancelled = a.Person, a.Employer, a.SourceVersion, a.Period, a.Cancelled
		return o, err
	}
	// The founding action belongs to the relationship itself. An additional
	// post and its cancellation cannot change the identity of that relationship.
	err = tx.QueryRow(ctx, `SELECT e.person_id,e.employer_id,coalesce(x.revision,m.revision),lower(e.period)::text,
		coalesce(x.first_inactive::text,upper(e.period)::text,''),
		EXISTS(SELECT FROM staffing.employment_action c WHERE c.instance_id=a.instance_id AND c.original_id=a.id AND c.kind='CancelHire')
		FROM staffing.employment e JOIN staffing.employment_action a
		ON (a.instance_id,a.employment_id)=(e.instance_id,e.id) AND a.kind IN ('Hire','ParallelEmployment','Rehire')
		JOIN staffing.assignment_head h ON (h.instance_id,h.assignment_id)=(a.instance_id,a.assignment_id)
		JOIN staffing.assignment_member m ON (m.instance_id,m.assignment_id,m.version,m.action_id)=(h.instance_id,h.assignment_id,h.version,a.id)
		LEFT JOIN staffing.employment_exit x ON (x.instance_id,x.employment_id)=(e.instance_id,e.id)
		WHERE e.instance_id=$1 AND e.id=$2`, s.Instance, employment).Scan(&o.Person, &o.Employer, &o.ObjectVersion, &o.Lifetime.From, &o.Lifetime.Until, &o.Cancelled)
	if errors.Is(err, pgx.ErrNoRows) {
		err = unavailableServiceOwner()
	}
	return o, err
}

func unavailableServiceOwner() error {
	return f.Fail(404, "HR_SERVICE_OBJECT", "所选工作关系或任期不可用")
}

type serviceTimeline struct {
	Version string
	Records []d.ServiceRecord
	Spans   []d.ServiceSpan
}

func (s *Store) serviceTimeline(ctx context.Context, tx pgx.Tx, o serviceOwner, lockHead bool) (v serviceTimeline, err error) {
	owner := o.Employment
	if o.Assignment != "" {
		owner = o.Assignment
	}
	q := `SELECT coalesce(version::text,'') FROM staffing.hr_service_head WHERE instance_id=$1 AND employment_id=$2 AND is_term=$3 AND owner_id=$4`
	if lockHead {
		q += " FOR SHARE"
	}
	if err = tx.QueryRow(ctx, q, s.Instance, o.Employment, o.Assignment != "", owner).Scan(&v.Version); err != nil {
		return v, err
	}
	rows, err := tx.Query(ctx, `SELECT r.record_id,r.revision,lower(r.period)::text,coalesce(upper(r.period)::text,''),
		r.area_id,r.area_revision,coalesce(r.subarea_id::text,''),coalesce(r.subarea_revision::text,'')
		FROM staffing.hr_service_member m JOIN staffing.hr_service_revision r ON (r.instance_id,r.revision)=(m.instance_id,m.revision)
		WHERE m.instance_id=$1 AND m.employment_id=$2 AND m.is_term=$3 AND m.owner_id=$4 ORDER BY lower(r.period),r.record_id`,
		s.Instance, o.Employment, o.Assignment != "", owner)
	if err != nil {
		return v, err
	}
	v.Records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (r d.ServiceRecord, err error) {
		err = row.Scan(&r.ID, &r.Revision, &r.From, &r.Until, &r.Area, &r.AreaRev, &r.Subarea, &r.SubareaRev)
		return
	})
	if err == nil && !o.Cancelled && o.Lifetime.Valid() {
		v.Spans, err = d.DirectServiceSpans(o.Assignment == "", o.Lifetime, v.Records)
	}
	return v, err
}

func serviceFact(o serviceOwner, span d.ServiceSpan) st.HRServiceFact {
	r := span.Record
	return st.HRServiceFact{Period: span.Period, Employment: o.Employment, Assignment: o.Assignment, SourceKind: span.Kind,
		Area: r.Area, Subarea: r.Subarea, AreaRevision: r.AreaRev, ChildRevision: r.SubareaRev, Record: r.ID, Revision: r.Revision}
}

func (s *Store) HRServiceAt(ctx context.Context, employment, assignment, businessAt string) (st.HRServiceFact, error) {
	var zero st.HRServiceFact
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	base, err := s.serviceOwner(ctx, tx, employment, "")
	if err != nil {
		return zero, err
	}
	if base.Cancelled || !base.Lifetime.Includes(businessAt) {
		return zero, unavailableServiceOwner()
	}
	relationship, err := s.serviceTimeline(ctx, tx, base, true)
	if err != nil {
		return zero, err
	}
	owner := base
	var exception serviceTimeline
	if assignment != "" {
		owner, err = s.serviceOwner(ctx, tx, employment, assignment)
		if err != nil {
			return zero, err
		}
		if owner.Cancelled {
			return zero, unavailableServiceOwner()
		}
		owner.Lifetime.From = max(owner.Lifetime.From, base.Lifetime.From)
		if base.Lifetime.Until != "" && (owner.Lifetime.Until == "" || base.Lifetime.Until < owner.Lifetime.Until) {
			owner.Lifetime.Until = base.Lifetime.Until
		}
		exception, err = s.serviceTimeline(ctx, tx, owner, true)
		if err != nil {
			return zero, err
		}
	}
	span, err := d.ServiceOn(businessAt, owner.Lifetime, relationship.Spans, exception.Spans)
	if err != nil {
		return zero, err
	}
	publication := relationship.Version
	if span.Kind == d.ServiceAssignment {
		publication = exception.Version
	}
	return s.adoptedServiceFact(ctx, tx, owner, span, publication, businessAt)
}

func (s *Store) adoptedServiceFact(ctx context.Context, tx pgx.Tx, owner serviceOwner, span d.ServiceSpan, publication, businessAt string) (st.HRServiceFact, error) {
	fact := serviceFact(owner, span)
	if fact.SourceKind == d.ServiceUnregistered {
		return fact, nil
	}
	fact.Publication = publication
	var catalog f.Period
	err := tx.QueryRow(ctx, `SELECT lower(period)::text,coalesce(upper(period)::text,''),area_name,coalesce(subarea_name,''),area_source,area_record,area_revision,
		coalesce(subarea_source::text,''),coalesce(subarea_record::text,''),coalesce(subarea_revision::text,'')
		FROM staffing.hr_service_catalog_adoption WHERE instance_id=$1 AND publication=$2 AND record_revision=$3 AND period @> $4::date`,
		s.Instance, fact.Publication, fact.Revision, businessAt).Scan(&catalog.From, &catalog.Until, &fact.AreaName, &fact.SubareaName, &fact.AreaSource, &fact.AreaRecord,
		&fact.AreaRevision, &fact.ChildSource, &fact.ChildRecord, &fact.ChildRevision)
	if err != nil {
		return st.HRServiceFact{}, err
	}
	fact.From = max(fact.From, catalog.From)
	if catalog.Until != "" && (fact.Until == "" || catalog.Until < fact.Until) {
		fact.Until = catalog.Until
	}
	return fact, nil
}

// HRManagementUsed is M02's transactional guard. Historic contract and salary
// adoptions never enter ScheduledHRServiceUses, which reads current members.
func (s *Store) HRManagementUsed(ctx context.Context, target org.HRManagementTarget, removed []f.Period) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var today string
	if s.Clock != nil {
		today = s.Clock().In(f.Shanghai).Format(time.DateOnly)
	} else if err = tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); err != nil {
		return false, err
	}
	for _, span := range removed {
		if !span.Valid() {
			return false, f.Fail(422, "HR_SERVICE_CATALOG", "所查区间无效")
		}
		span.From = max(today, span.From)
		if span.Until != "" && span.Until <= span.From {
			continue
		}
		uses, err := s.ScheduledHRServiceUses(ctx, target.AreaID, target.SubareaID, span)
		if err != nil || len(uses) > 0 {
			return len(uses) > 0, err
		}
	}
	return false, nil
}

func (s *Store) ScheduledHRServiceUses(ctx context.Context, area, subarea string, span f.Period) ([]st.HRServiceFact, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if !f.ValidID(area) || subarea != "" && !f.ValidID(subarea) || !span.Valid() {
		return nil, f.Fail(422, "HR_SERVICE_CATALOG", "请核对服务范围及所查期间")
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT m.employment_id::text,coalesce(m.assignment_id::text,'')
		FROM staffing.hr_service_revision r JOIN staffing.hr_service_member m ON (m.instance_id,m.revision)=(r.instance_id,r.revision)
		WHERE r.instance_id=$1 AND r.area_id=$2 AND ($3='' OR r.subarea_id=nullif($3,'')::uuid)
		AND r.period && daterange($4::date,nullif($5,'')::date,'[)') ORDER BY 1,2`, s.Instance, area, subarea, span.From, span.Until)
	if err != nil {
		return nil, err
	}
	type pair struct{ employment, assignment string }
	owners, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p pair, err error) {
		err = r.Scan(&p.employment, &p.assignment)
		return
	})
	if err != nil {
		return nil, err
	}
	uses := []st.HRServiceFact{}
	for _, p := range owners {
		owner, err := s.serviceOwner(ctx, tx, p.employment, p.assignment)
		if err != nil {
			return nil, err
		}
		schedule, err := s.serviceTimeline(ctx, tx, owner, false)
		if err != nil {
			return nil, err
		}
		for _, direct := range schedule.Spans {
			if direct.Overlaps(span) && direct.Record.Area == area && (subarea == "" || direct.Record.Subarea == subarea) {
				direct.From = max(direct.From, span.From)
				if span.Until != "" && (direct.Until == "" || span.Until < direct.Until) {
					direct.Until = span.Until
				}
				for day := direct.From; ; {
					fact, err := s.adoptedServiceFact(ctx, tx, owner, direct, schedule.Version, day)
					if err != nil {
						return nil, err
					}
					if !fact.Period.Valid() || !fact.Includes(day) {
						return nil, serviceConflict()
					}
					uses = append(uses, fact)
					if fact.Until == direct.Until {
						break
					}
					day = fact.Until
				}
			}
		}
	}
	return uses, nil
}
