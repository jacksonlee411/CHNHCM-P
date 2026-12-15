package postgres

import (
	"context"
	"errors"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The offer handoff is established by the server, never by Expected.
// DirectHire includes existing hire grants, but not the reverse.
func hirePermission(ctx context.Context, rehire *h.ActionRef, position bool) string {
	if rehire != nil {
		return "employment.rehire"
	}
	if _, offer := ctx.Value(offerContext{}).(offerAdmission); offer || position {
		return "hire"
	}
	return access.DirectHire
}

// Only server-resolved segments (or their immutable publication) count.
// JobOnly has no position even when a position would consume zero seats.
func jobOnlyHire(s *h.Adoption, person, department string) bool {
	if s == nil || s.Offer != nil || s.Rule == "" || s.Identity.PersonID != person || len(s.Segments) == 0 {
		return false
	}
	for _, seg := range s.Segments {
		if seg.Position != "" || seg.Seats != 0 || seg.Policy == "" || seg.DepartmentID != "" && seg.DepartmentID != department {
			return false
		}
	}
	return true
}

// Call after checking read on this exact term. Do not use this permission
// for a pinned assignment timeline or for changing dependent business records.
func (u *unit) originalHistory(ctx context.Context, a h.Action) (bool, error) {
	permission := "history"
	if a.Kind == "Hire" && a.RecordNumber == 0 {
		var source *h.Adoption
		var position, rehire bool
		err := u.tx.QueryRow(ctx, `SELECT published_hire,entry_planned_position IS NOT NULL,
            entry_rehire_of_action IS NOT NULL
            FROM staffing.employment_revision_details WHERE instance_id=$1 AND action_id=$2 AND revision=$3`,
			u.store.Instance, a.ID, a.Revision).Scan(&source, &position, &rehire)
		if err != nil {
			return false, err
		}
		if !position && !rehire && jobOnlyHire(source, a.Person, a.Department) {
			// A missing directory grant excludes the dedicated right. Old
			// history grants retain their original read-only prerequisites.
			list, err := u.termQuery(ctx, "directory", a.Assignment, a.Person, a.Employer, a.Department, false)
			if err != nil {
				return false, err
			}
			if list {
				permission = access.DirectHireHistory
			}
		}
	}
	return u.employmentAllowed(ctx, permission, a.Person, a.Employer, a.Department, false)
}

func (u *unit) originalDisclosure(ctx context.Context, a h.Action) (actionDisclosure, error) {
	if a.Kind != "Hire" {
		return u.actionDisclosure(ctx, a, true)
	}
	v, err := u.actionDisclosure(ctx, a, false)
	if err == nil && v.to {
		v.to, err = u.originalHistory(ctx, a)
	}
	return v, err
}

// Each endpoint must resolve the period itself. A caller can skip the
// arrangement screen. Missing policy evidence cannot enable a dedicated
// grant, but should not change candidate access under a legacy grant.
func (u *unit) datedHirePermission(ctx context.Context, permission string, term f.Period) (string, error) {
	if permission != access.DirectHire {
		return permission, nil
	}
	_, policies, err := u.arrangementRules(ctx)
	if err != nil {
		var fault *f.Fault
		if errors.As(err, &fault) && fault.Status == 403 {
			return "hire", nil
		}
		return "", err
	}
	return periodHireAction(term, u.enterprise.ID, policies), nil
}

func periodHireAction(term f.Period, enterprise string, policies []staff.AssignmentPolicy) string {
	var mode h.ArrangementMode
	if err := assignmentMode(term, enterprise, "hire", policies, &mode); err != nil || !mode.JobRequired || mode.PositionRequired {
		return "hire"
	}
	return access.DirectHire
}
