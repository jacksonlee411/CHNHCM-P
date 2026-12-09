package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func serviceConflict() error {
	return f.Fail(409, "HR_SERVICE_SOURCE", "归属、任期或所选目录原件已变化，请重新打开")
}

func directServiceCommand(in h.HRServiceCommand) (d.ServiceChange, error) {
	change := d.ServiceChange{Operation: in.Operation, Original: in.Original, FirstInherited: in.FirstInherited}
	r := d.ServiceRecord{ID: in.Record, Area: in.AreaID, Subarea: in.SubareaID, AreaRev: in.AreaRevision, SubareaRev: in.SubareaRevision}
	newRecord := in.Operation == "assign" || in.Operation == "transfer"
	if newRecord {
		if in.Record != "" || in.Original != "" {
			return change, serviceConflict()
		}
		r.ID = f.NewID()
	} else if !f.ValidID(in.Record) || !f.ValidID(in.Original) {
		return change, serviceConflict()
	}
	if in.Operation == "end" || in.Operation == "delete" {
		if in.AreaID != "" || in.SubareaID != "" || in.From != "" || in.LastDay != "" || in.AreaRevision != "" || in.SubareaRevision != "" || in.AreaSource != "" || in.SubareaSource != "" || in.Operation == "delete" && in.FirstInherited != "" {
			return change, f.Fail(422, "HR_SERVICE_RECORD", "请核对所选原记录和办理动作")
		}
	} else {
		if !f.ValidID(in.AreaSource) || in.SubareaID == "" && in.SubareaSource != "" || in.SubareaID != "" && !f.ValidID(in.SubareaSource) {
			return change, serviceConflict()
		}
		if in.FirstInherited != "" || (in.Assignment == "") != (in.LastDay == "") {
			return change, f.Fail(422, "HR_SERVICE_TERM", "关系填写生效日，任期例外还须选择最后适用日")
		}
		period, err := hireDates(in.From, in.LastDay)
		if err != nil {
			return change, err
		}
		r.Period = period
	}
	change.Record = r
	return change, nil
}

func (s *Store) ChangeHRService(ctx context.Context, c f.Credentials, employment, key string, in h.HRServiceCommand) (out h.HRServiceReceipt, err error) {
	err = s.within(ctx, c, true, false, func(u *unit) error {
		if !f.ValidID(key) {
			return f.Fail(422, "HR_SERVICE_SUBMISSION", "提交号无效")
		}
		if e := lock(ctx, u.tx, false, "staffing.hr-service.submission", s.Instance, u.guard.Principal().ID, key); e != nil {
			return e
		}
		digest, e := hireDigest([]any{employment, in})
		if e != nil {
			return e
		}
		replay, saved, e := u.serviceReceipt(ctx, key)
		if e != nil {
			return e
		}
		if replay.Outcome == "accepted" {
			if digest != saved {
				return serviceConflict()
			}
			out = replay
			return nil
		}
		var stopped bool
		e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM staffing.hr_service_not_applied WHERE instance_id=$1 AND actor=$2 AND submission_id=$3)`, s.Instance, u.guard.Principal().ID, key).Scan(&stopped)
		if e != nil {
			return e
		}
		if stopped {
			out = replay
			return nil
		}
		if s.HRServiceDirectory == nil {
			return f.Fail(503, "HR_SERVICE_UNAVAILABLE", "服务归属办理暂不可用")
		}
		p, e := u.serviceSchedules(ctx, employment, in.Assignment, true)
		if e != nil {
			return e
		}
		if e = u.requireService(ctx, p, "maintain"); e != nil {
			return e
		}
		expectedTerm := ""
		if in.Assignment != "" {
			expectedTerm = p.direct.Version
		}
		if p.owner.Cancelled || in.ObjectVersion != p.owner.ObjectVersion || in.EmploymentVersion != p.base.Version || in.TermVersion != expectedTerm {
			return serviceConflict()
		}
		change, e := directServiceCommand(in)
		if e != nil {
			return e
		}
		record, rows, e := d.ReviseService(in.Assignment == "", p.owner.Lifetime, p.direct.Records, change, f.NewID())
		if e != nil {
			return e
		}
		next, e := d.DirectServiceSpans(in.Assignment == "", p.owner.Lifetime, rows)
		if e != nil {
			return e
		}
		var changed []d.ServiceTransition
		if in.Assignment == "" {
			changed, e = d.ChangedServicePeriods(p.owner.Lifetime, p.direct.Spans, next, nil, nil)
		} else {
			changed, e = d.ChangedServicePeriods(p.owner.Lifetime, p.base.Spans, p.base.Spans, p.direct.Spans, next)
		}
		if e != nil {
			return e
		}
		if len(changed) == 0 {
			return f.Fail(422, "HR_SERVICE_UNCHANGED", "归属没有变化")
		}
		var areas []string
		for _, s := range next {
			areas = append(areas, s.Record.Area)
		}
		for _, tr := range changed {
			// Screen both requested scopes before looking up a supplied catalog ID.
			// The post-save check below uses the actual pinned revisions.
			if e := u.checkServiceChange(ctx, p, change.Operation, tr.From, servicePoint(tr.Before.Record), servicePoint(tr.After.Record)); e != nil {
				return e
			}
			for _, r := range []d.ServiceRecord{tr.Before.Record, tr.After.Record} {
				if r.Area != "" {
					areas = append(areas, r.Area)
				}
			}
		}
		slices.Sort(areas)
		if e = s.HRServiceDirectory.LockHRManagementAreas(u.transactionContext(ctx), slices.Compact(areas)); e != nil {
			return e
		}
		if change.Operation != "end" && change.Operation != "delete" {
			q := org.HRManagementChoiceQuery{BusinessAt: record.From, IDs: []string{record.Area}, Page: 1}
			if record.Subarea != "" {
				q.AreaID = record.Area
				q.IDs = []string{record.Subarea}
			}
			choices, _, e := s.HRServiceDirectory.HRManagementChoices(u.transactionContext(ctx), q)
			if e != nil {
				return e
			}
			found := slices.ContainsFunc(choices, func(v org.HRManagementChoice) bool {
				if v.Target != serviceTarget(record) || v.Area.SourceVersion != in.AreaSource || v.Area.Revision != in.AreaRevision {
					return false
				}
				return v.Subarea == nil && in.SubareaSource == "" || v.Subarea != nil && v.Subarea.SourceVersion == in.SubareaSource && v.Subarea.Revision == in.SubareaRevision
			})
			if !found {
				return serviceConflict()
			}
		}
		if change.Operation == "assign" || change.Operation == "transfer" {
			before, e := p.at(record.From)
			if e != nil {
				return e
			}
			if (change.Operation == "assign") != (before.Kind == d.ServiceUnregistered) {
				return serviceConflict()
			}
		}
		// Retain the actual old catalog originals before publishing the candidate
		// in this transaction. An unauthorized receiver rolls back every row.
		var originals []serviceTargetPeriod
		for _, tr := range changed {
			parts, e := u.serviceTargetPeriods(ctx, p.owner, tr.Period)
			if e != nil {
				return e
			}
			originals = append(originals, parts...)
		}
		if e = u.saveServiceRevision(ctx, p, change, record, next, key, digest); e != nil {
			return e
		}
		for _, before := range originals {
			destinations, e := u.serviceTargetPeriods(ctx, p.owner, before.Period)
			if e != nil {
				return e
			}
			for _, after := range destinations {
				if e = u.checkServiceChange(ctx, p, change.Operation, after.From, before.point, after.point); e != nil {
					return e
				}
			}
		}
		out = h.HRServiceReceipt{SubmissionID: key, Outcome: "accepted", Record: record.ID, Revision: record.Revision}
		return nil
	})
	return
}

type serviceTargetPeriod struct {
	f.Period
	point access.HRServicePoint
}

// Each source read ends at the next M04 instruction, M02 catalog revision,
// or end of the actual owner. The old and new passes partition their union.
func (u *unit) serviceTargetPeriods(ctx context.Context, o serviceOwner, span f.Period) ([]serviceTargetPeriod, error) {
	var parts []serviceTargetPeriod
	for day := span.From; ; {
		fact, err := u.store.HRServiceAt(u.transactionContext(ctx), o.Employment, o.Assignment, day)
		if err != nil {
			return nil, err
		}
		until := span.Until
		if fact.Until != "" && (until == "" || fact.Until < until) {
			until = fact.Until
		}
		part := f.Period{From: day, Until: until}
		if !part.Valid() || !fact.Includes(day) {
			return nil, serviceConflict()
		}
		point := servicePoint(d.ServiceRecord{Area: fact.Area, AreaRev: fact.AreaRevision, Subarea: fact.Subarea, SubareaRev: fact.ChildRevision})
		parts = append(parts, serviceTargetPeriod{part, point})
		if until == span.Until {
			return parts, nil
		}
		day = until
	}
}

func (u *unit) saveServiceRevision(ctx context.Context, p serviceSchedules, change d.ServiceChange, r d.ServiceRecord, next []d.ServiceSpan, key, digest string) error {
	o, actor := p.owner, u.guard.Principal()
	_, err := u.tx.Exec(ctx, `INSERT INTO staffing.hr_service_revision(instance_id,employment_id,assignment_id,record_id,revision,previous_revision,previous_version,operation,
		period,area_id,area_revision,subarea_id,subarea_revision,actor,operator_name,submission_id,input_digest)
		VALUES($1,$2,nullif($3,'')::uuid,$4,$5,nullif($6,'')::uuid,nullif($7,'')::uuid,$8,daterange($9::date,nullif($10,'')::date,'[)'),
		$11,$12,nullif($13,'')::uuid,nullif($14,'')::uuid,$15,$16,$17,$18)`, u.store.Instance, o.Employment, o.Assignment, r.ID, r.Revision, change.Original,
		p.direct.Version, change.Operation, r.From, r.Until, r.Area, r.AreaRev, r.Subarea, r.SubareaRev, actor.ID, actor.Login, key, digest)
	if err != nil {
		return err
	}
	if change.Operation == "delete" {
		_, err = u.tx.Exec(ctx, `DELETE FROM staffing.hr_service_member WHERE instance_id=$1 AND record_id=$2 AND revision=$3`, u.store.Instance, r.ID, change.Original)
	} else {
		_, err = u.tx.Exec(ctx, `INSERT INTO staffing.hr_service_member(instance_id,employment_id,assignment_id,record_id,revision)
			VALUES($1,$2,nullif($3,'')::uuid,$4,$5) ON CONFLICT(instance_id,employment_id,is_term,owner_id,record_id) DO UPDATE SET revision=EXCLUDED.revision`,
			u.store.Instance, o.Employment, o.Assignment, r.ID, r.Revision)
	}
	if err != nil {
		return err
	}
	for _, span := range next {
		previous := span.Record.Revision
		if span.Record.Revision == r.Revision {
			previous = ""
			if change.Operation == "end" {
				previous = change.Original
			}
		}
		if err = u.adoptServiceCatalog(ctx, p.direct.Version, previous, r.Revision, span); err != nil {
			return err
		}
	}
	result, err := u.tx.Exec(ctx, `UPDATE staffing.hr_service_head SET version=$4 WHERE instance_id=$1 AND employment_id=$2 AND
		assignment_id IS NOT DISTINCT FROM nullif($3,'')::uuid AND version IS NOT DISTINCT FROM nullif($5,'')::uuid`,
		u.store.Instance, o.Employment, o.Assignment, r.Revision, p.direct.Version)
	if err == nil && result.RowsAffected() != 1 {
		return serviceConflict()
	}
	return err
}

func (u *unit) adoptServiceCatalog(ctx context.Context, oldHead, oldRevision, newHead string, span d.ServiceSpan) error {
	var copied []f.Period
	if oldHead != "" && oldRevision != "" {
		rows, err := u.tx.Query(ctx, `INSERT INTO staffing.hr_service_catalog_adoption(instance_id,publication,record_revision,period,area_source,area_record,area_revision,area_name,subarea_source,subarea_record,subarea_revision,subarea_name)
			SELECT instance_id,$4,$5,period * daterange($6::date,nullif($7,'')::date,'[)'),area_source,area_record,area_revision,area_name,subarea_source,subarea_record,subarea_revision,subarea_name
			FROM staffing.hr_service_catalog_adoption WHERE instance_id=$1 AND publication=$2 AND record_revision=$3 AND period && daterange($6::date,nullif($7,'')::date,'[)')
			RETURNING lower(period)::text,coalesce(upper(period)::text,'')`, u.store.Instance, oldHead, oldRevision, newHead, span.Record.Revision, span.From, span.Until)
		if err != nil {
			return err
		}
		for rows.Next() {
			var part f.Period
			if err = rows.Scan(&part.From, &part.Until); err != nil {
				rows.Close()
				return err
			}
			copied = append(copied, part)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
	}
	var boundaries []string
	for _, part := range copied {
		boundaries = append(boundaries, part.From, part.Until)
	}
	target := serviceTarget(span.Record)
	for _, part := range span.Split(boundaries) {
		if slices.ContainsFunc(copied, func(old f.Period) bool { return old.Includes(part.From) }) {
			continue
		}
		segments, err := u.store.HRServiceDirectory.HRManagementCoverage(u.transactionContext(ctx), target, part)
		if err != nil {
			return err
		}
		cursor := part.From
		for i, segment := range segments {
			child := org.HRManagementOriginal{}
			if segment.Subarea != nil {
				child = *segment.Subarea
			}
			if !segment.Period.Valid() || segment.From != cursor || segment.Area.ID != target.AreaID || child.ID != target.SubareaID ||
				!validCatalogOriginal(segment.Area) || child.ID != "" && !validCatalogOriginal(child) || segment.Until == "" && i != len(segments)-1 {
				return serviceConflict()
			}
			if oldRevision == "" && segment.From == span.Record.From && (segment.Area.Revision != span.Record.AreaRev || child.Revision != span.Record.SubareaRev) {
				return serviceConflict()
			}
			name, subname, err := u.serviceCatalogNames(ctx, target, segment)
			if err != nil {
				return err
			}
			_, err = u.tx.Exec(ctx, `INSERT INTO staffing.hr_service_catalog_adoption(instance_id,publication,record_revision,period,area_source,area_record,area_revision,area_name,subarea_source,subarea_record,subarea_revision,subarea_name)
				VALUES($1,$2,$3,daterange($4::date,nullif($5,'')::date,'[)'),$6,$7,$8,$9,nullif($10,'')::uuid,nullif($11,'')::uuid,nullif($12,'')::uuid,nullif($13,''))`,
				u.store.Instance, newHead, span.Record.Revision, segment.From, segment.Until, segment.Area.SourceVersion, segment.Area.RecordID, segment.Area.Revision, name, child.SourceVersion, child.RecordID, child.Revision, subname)
			if err != nil {
				return err
			}
			cursor = segment.Until
		}
		if len(segments) == 0 || cursor != part.Until {
			return serviceConflict()
		}
	}
	return nil
}

func validCatalogOriginal(r org.HRManagementOriginal) bool {
	return f.ValidID(r.ID) && f.ValidID(r.SourceVersion) && f.ValidID(r.RecordID) && f.ValidID(r.Revision)
}

func (u *unit) serviceCatalogNames(ctx context.Context, target org.HRManagementTarget, segment org.HRManagementSegment) (string, string, error) {
	query := org.HRManagementChoiceQuery{BusinessAt: segment.From, IDs: []string{target.AreaID}, Page: 1}
	if target.SubareaID != "" {
		query.AreaID = target.AreaID
		query.IDs = []string{target.SubareaID}
	}
	choices, _, err := u.store.HRServiceDirectory.HRManagementChoices(u.transactionContext(ctx), query)
	if err != nil {
		return "", "", err
	}
	for _, row := range choices {
		if row.Target != target || row.Area != segment.Area || row.Name == "" {
			continue
		}
		if segment.Subarea == nil && row.Subarea == nil {
			return row.Name, "", nil
		}
		if segment.Subarea != nil && row.Subarea != nil && *row.Subarea == *segment.Subarea && row.ParentName != "" {
			return row.ParentName, row.Name, nil
		}
	}
	return "", "", serviceConflict()
}
