package postgres

import (
	"context"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type secondaryRequest struct {
	anchor string
	input  h.Secondary
}

func (r secondaryRequest) payload() []any { return []any{"AddSecondary", r.anchor, r.input} }
func (r secondaryRequest) dedicatedDigest() (string, error) {
	return hireDigest([]any{access.AdditionalJob, r.payload()})
}

// Only the original actor's exact request can supply the anchor and source.
// The visible receipt may deliberately omit the entire assignment reference.
func (u *unit) replaySecondary(ctx context.Context, r secondaryRequest, id, revision string, dedicated bool) error {
	in := r.input
	term, e := hireDates(in.From, in.LastDay)
	if e != nil {
		return e
	}
	a, e := u.assignmentIdentity(ctx, r.anchor)
	if e != nil {
		return e
	}
	if e = lock(ctx, u.tx, true, "staffing.hire.person", u.store.Instance, a.Person); e != nil {
		return e
	}
	a, e = u.assignmentAt(ctx, r.anchor, in.From, in.Expected)
	if e != nil {
		return e
	}
	permit := secondaryPermission(in.Parallel)
	if dedicated {
		if in.Parallel || in.Position != "" || in.Grade == "" {
			return secondaryDenied()
		}
		permit = access.AdditionalJob
		a.SourceVersion = in.Expected
		if e = u.additionalAnchor(ctx, a, term); e != nil {
			return e
		}
	} else if e = u.requireEmployment(ctx, permit, a.Person, a.Employer, a.Department); e != nil {
		return e
	}
	target, e := u.action(ctx, id)
	if e != nil {
		return e
	}
	return u.checkSecondaryAdoption(ctx, a, target, revision, in, term, permit)
}

func (u *unit) checkSecondaryAdoption(ctx context.Context, anchor, target h.Action, revision string, in h.Secondary, term f.Period, permit string) error {
	if anchor.Person != target.Person || target.RecordNumber <= 0 {
		return secondaryDenied()
	}
	if in.Parallel {
		if target.Kind != "ParallelEmployment" || target.Employer != in.Employer {
			return secondaryDenied()
		}
	} else if target.Kind != "AdditionalAssignment" || anchor.Employment != target.Employment || anchor.Employer != target.Employer {
		return secondaryDenied()
	}
	var evidence h.SecondaryEvidence
	err := u.tx.QueryRow(ctx, `SELECT published_secondary FROM staffing.employment_revision_details
 WHERE instance_id=$1 AND action_id=$2 AND revision=$3 AND assignment_id=$4`, u.store.Instance, target.ID, revision, target.Assignment).Scan(&evidence)
	if err != nil {
		return err
	}
	if permit == access.AdditionalJob && (evidence.Grade == nil || evidence.Grade.ID != in.Grade || evidence.RelationshipPrimary) {
		return secondaryDenied()
	}
	next := term.From
	for _, s := range evidence.Segments {
		if next != s.From || !s.Period.Valid() {
			return secondaryDenied()
		}
		dept, job := s.DepartmentID, s.JobID
		if dept == "" {
			dept, job = target.Department, target.Job
		}
		if permit == access.AdditionalJob && (s.Position != "" || s.Seats != 0 || s.Policy == "" || dept != in.Department || job != in.Job) {
			return secondaryDenied()
		}
		if e := u.requireSecondaryTarget(ctx, permit, anchor.Person, target.Employer, dept); e != nil {
			return e
		}
		next = s.Until
	}
	if next != term.Until || len(evidence.Segments) == 0 {
		return secondaryDenied()
	}
	if permit == access.AdditionalJob {
		target.Revision = revision
		return u.verifyAdditionalPlacements(ctx, target, in, evidence)
	}
	return nil
}

// The recorded appointment carries the first grade and the arrangement
// intervals. The original assignment publication also has the grade-only
// boundaries. Compare against that publication and its pinned grade source,
// independently of the current assignment and grade heads.
func (u *unit) verifyAdditionalPlacements(ctx context.Context, target h.Action, in h.Secondary, ev h.SecondaryEvidence) error {
	if ev.Grade.Source == "" {
		return secondaryDenied()
	}
	parts, err := u.originalPlacements(ctx, target)
	if err != nil {
		return err
	}
	grade, err := u.Load(ctx, d.Grade, in.Grade, ev.Grade.Source)
	if err != nil {
		return err
	}
	return matchAdditionalPlacements(parts, in, ev, grade)
}

func matchAdditionalPlacements(parts []h.Placement, in h.Secondary, ev h.SecondaryEvidence, grade d.Timeline) error {
	if len(parts) == 0 || parts[0].Grade == nil || *parts[0].Grade != *ev.Grade || grade.ID != in.Grade || grade.Source != ev.Grade.Source {
		return secondaryDenied()
	}
	var boundaries []string
	for _, r := range grade.Records {
		boundaries = append(boundaries, r.Date, r.End)
	}
	for _, segment := range ev.Segments {
		for _, term := range segment.Split(boundaries) {
			i := d.At(grade, term.From)
			if i < 0 || !grade.Records[i].Active() || len(parts) == 0 {
				return secondaryDenied()
			}
			p := parts[0]
			parts = parts[1:]
			want := segment
			want.Period = term
			g := p.Grade
			if p.Period != term || p.Department != in.Department || p.Job != in.Job || p.Adoption != want || g == nil ||
				g.ID != grade.ID || g.Source != grade.Source || g.Revision != grade.Records[i].Revision || g.Name != grade.Records[i].Data["name"] ||
				g.Job != in.Job || g.JobSource != segment.JobSource || g.JobRevision != segment.JobRevision {
				return secondaryDenied()
			}
		}
	}
	if len(parts) != 0 {
		return secondaryDenied()
	}
	return nil
}
