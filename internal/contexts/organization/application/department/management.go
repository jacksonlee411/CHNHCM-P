package department

import (
	"context"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func validateCreateManagement(in org.DepartmentCreateInput) error {
	switch d.ManagementMode(in.ManagementMode) {
	case "":
		if in.ManagementBUID != "" || in.ParentDepartmentID != nil {
			return nil
		}
	case d.ManagementDesignated:
		if in.ManagementBUID != "" {
			return nil
		}
	case d.ManagementInherited:
		if in.ParentDepartmentID != nil && in.ManagementBUID == "" {
			return nil
		}
	}
	return d.Fault("M02_INVALID_INPUT", "managementBuId", "请指定管理业务单元，或选择行政上级并沿用其管理业务单元")
}

func validateManagementPatch(patch org.DepartmentChangesInput) error {
	v, present := patch["managementMode"]
	if !present {
		return nil
	}
	bu := patch["managementBuId"]
	if v != nil && (d.ManagementMode(*v) == d.ManagementInherited && bu == nil ||
		d.ManagementMode(*v) == d.ManagementDesignated && bu != nil) {
		return nil
	}
	return d.Fault("M02_INVALID_INPUT", "changes.managementBuId", "请选择一种管理归属方式")
}

func inheritedBU(ctx context.Context, u Unit, s d.Snapshot, enterprise, parent, day string, now time.Time) (string, error) {
	if !foundation.ValidDate(day) {
		return "", d.Fault("M02_INVALID_INPUT", "effectiveDate", "请输入有效的生效日期")
	}
	if parent == "" {
		return "", d.Fault("M02_INVALID_INPUT", "parentDepartmentId", "沿用上级须选择行政上级")
	}
	if _, err := reference(ctx, u, s, enterprise, parent, "department", now); err != nil {
		return "", err
	}
	t := s.Department(parent)
	r := d.At(t.Records, day)
	if r == nil || r.State != "active" || r.End != "" && r.End <= day {
		return "", d.Fault("M02_DEPARTMENT_PARENT_INVALID", "parentDepartmentId", "行政上级在该日没有适用资料")
	}
	return t.ManagementAt(day).BU, nil
}

func inheritedReference(ctx context.Context, u Unit, ent org.Enterprise, now time.Time, q org.DepartmentReferenceContext) (*org.DepartmentReference, error) {
	parent, day := q.ParentDepartmentID, q.EffectiveDate
	if parentPatch := q.Changes["parentDepartmentId"]; parentPatch != nil {
		parent = *parentPatch
	}
	if q.DepartmentID == "" && parent == "" {
		return nil, nil
	}
	r, err := u.PreviewSnapshot(ctx, q.DepartmentID, nil, []string{parent}, false)
	if err != nil {
		return nil, err
	}
	if q.Mode == "maintain" {
		t := r.Snapshot.Department(q.DepartmentID)
		if t == nil {
			return nil, missing()
		}
		if err := referenceMaintenance(ctx, u, *t, now, q); err != nil {
			return nil, err
		}
		_, proposedParent, _, _, base := explicitTargets(referenceCommand(q), *t)
		parent = proposedParent
		if q.Action == "CORRECT" {
			day = q.NewEffectiveDate
			if day == "" && base != nil {
				day = base.Date
			}
		}
	}
	bu, err := inheritedBU(ctx, u, r.Snapshot, ent.ID, parent, day, now)
	if err != nil {
		return nil, err
	}
	if q.Mode == "create" {
		t := d.Timeline{Enterprise: ent.ID}
		cmd := org.DepartmentCommand{Action: "CREATE", Fields: append(slices.Clone(CreateFields), "parentDepartmentId")}
		dec, err := u.Access().Decide(ctx, requirements(cmd, t, fact(t, now, bu)))
		if err != nil || !dec.Allowed {
			return nil, err
		}
	}
	if _, err = reference(ctx, u, r.Snapshot, ent.ID, bu, "bu", now); err != nil {
		return nil, err
	}
	p := newProjector(ctx, u, r.Snapshot, ent, now).ref(bu, "bu")
	return p.value, p.err
}

func canInheritFromCandidate(ctx context.Context, u Unit, t d.Timeline, now time.Time, start string, frame ParentFrame) (bool, error) {
	parent, bu := frame.Capture.Facts.Department(frame.ID), frame.Capture.InheritedBU
	if parent == nil || bu == "" {
		return false, nil
	}
	// A newly created department has an open first period. Cover that period
	// using the committed parent records from this same cursor capture.
	day := start
	for _, r := range parent.Records {
		if r.End != "" && r.End <= day {
			continue
		}
		if r.Date > day || r.State != "active" {
			return false, nil
		}
		day = r.End
		if day == "" {
			break
		}
	}
	if day != "" {
		return false, nil
	}
	cmd := org.DepartmentCommand{Action: "CREATE", Fields: append(slices.Clone(CreateFields), "parentDepartmentId")}
	dec, err := u.Access().Decide(ctx, requirements(cmd, t, fact(t, now, bu)))
	if err != nil || !dec.Allowed {
		return false, err
	}
	ref, err := u.Access().Decide(ctx, access.Intent{Action: "bu.reference.read", EnterpriseID: t.Enterprise, BUID: bu, Kind: "reference"})
	return ref.Allowed, err
}

func prepareCreateManagement(ctx context.Context, u Unit, s d.Snapshot, ent org.Enterprise, now time.Time, cmd *org.DepartmentCommand) error {
	in := &cmd.Create
	cutover, err := u.ManagementCutover(ctx)
	if err != nil {
		return err
	}
	if in.ManagementMode == "" {
		switch {
		case in.ManagementBUID == "":
			in.ManagementMode = string(d.ManagementInherited)
		case cutover == "":
			// Existing callers supplying a concrete BU retain the legacy input
			// contract in a database with no predecessor conversion.
			return nil
		case in.ParentDepartmentID == nil:
			in.ManagementMode = string(d.ManagementDesignated)
		default:
			bu, err := inheritedBU(ctx, u, s, ent.ID, *in.ParentDepartmentID, in.EffectiveDate, now)
			if err != nil {
				return err
			}
			if bu != in.ManagementBUID {
				return d.Fault("M02_DEPARTMENT_PARENT_INVALID", "managementBuId", "请明确指定不同的管理业务单元")
			}
			in.ManagementMode = string(d.ManagementInherited)
		}
	}
	if d.ManagementMode(in.ManagementMode) == d.ManagementInherited {
		bu, err := inheritedBU(ctx, u, s, ent.ID, *in.ParentDepartmentID, in.EffectiveDate, now)
		if err != nil {
			return err
		}
		in.ManagementBUID = bu
	}
	cmd.CreateManagementFrom = max(in.EffectiveDate, cutover)
	return nil
}

// Bind the concrete BU of a newly authored inherited relationship from the
// already locked parent facts. Earlier records retain their original BU.
func bindInheritedManagement(ctx context.Context, u Unit, s d.Snapshot, before d.Timeline, ent org.Enterprise, now time.Time, rows []d.Record) error {
	if before.Source == "" {
		return nil
	}
	old := make(map[string]d.Record, len(before.Records))
	for _, r := range before.Records {
		old[r.ID] = r
	}
	for i := range rows {
		r := &rows[i]
		if r.State != "active" || r.Data.ManagementMode == "" {
			continue
		}
		previous := old[r.ID]
		if r.Date == previous.Date && r.Data.Parent == previous.Data.Parent && r.Data.ManagementMode == previous.Data.ManagementMode {
			continue
		}
		if previous.ID == "" && r.Data.ManagementMode == d.ManagementInherited {
			baseline := d.At(before.Records, r.Date)
			if baseline != nil && baseline.State == "active" && baseline.Data.BU == r.Data.BU &&
				baseline.Data.Parent == r.Data.Parent && baseline.Data.ManagementMode == r.Data.ManagementMode &&
				baseline.Data.ManagementFrom == r.Data.ManagementFrom {
				// An ordinary new record does not re-author the parent edge.
				// Record its own actual BU for original-source readback, without
				// requiring a new reference to the already adopted parent.
				r.Data.BU = before.ManagementAt(r.Date).BU
				continue
			}
		}
		// For a retimed record, the old record date is not a policy floor.
		// Only a predecessor conversion can delay the mode past its new date.
		if r.Data.ManagementFrom == "" || previous.ID != "" && r.Date != previous.Date {
			cutover, err := u.ManagementCutover(ctx)
			if err != nil {
				return err
			}
			r.Data.ManagementFrom = cutover
		}
		r.Data.ManagementFrom = max(r.Date, r.Data.ManagementFrom)
		if r.Data.ManagementMode != d.ManagementInherited {
			continue
		}
		bu, err := inheritedBU(ctx, u, s, ent.ID, r.Data.Parent, r.Date, now)
		if err != nil {
			return err
		}
		if _, err = reference(ctx, u, s, ent.ID, bu, "bu", now); err != nil {
			return err
		}
		r.Data.BU = bu
	}
	return nil
}
