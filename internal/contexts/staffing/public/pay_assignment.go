package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
)

// These outcomes are for Go callers only. HTTP always sees the same fault.
// A valid gap in a dated assignment is returned as inactive with NextChange.
type assignmentProblem uint8

const (
	PayAssignmentAbsent assignmentProblem = iota + 1
	PayAssignmentUnpublished
	PayAssignmentDenied
)

func (p assignmentProblem) Error() string { return p.Unwrap().Error() }
func (p assignmentProblem) Unwrap() error {
	return foundation.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用")
}

// PayAssignmentFailure keeps composite provider failures out of the
// ordinary absence/denial path, even if their first cause carries a 404.
func PayAssignmentFailure(err error) error {
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if _, mixed := cause.(interface{ Unwrap() []error }); mixed {
			return errors.Join(foundation.Fail(503, "ASSIGNMENT_VERIFICATION", "任职资料暂时无法核实"), err)
		}
	}
	return err
}

type PayAssignment struct {
	CurrentGrade      string `json:"-"`
	BU                string `json:"-"`
	Location          string `json:"-"`
	CurrentDepartment string `json:"-"`
	// Read-time bounds from the current head. They are independent of the frozen adoption.
	RecordNumber  int    `json:"-"`
	Cancelled     bool   `json:"-"`
	NextChange    string `json:"-"`
	Person        string `json:"personId"`
	Assignment    string `json:"assignmentId"`
	Employment    string `json:"employmentId"`
	Employer      string `json:"employerId"`
	Source        string `json:"assignmentSource"`
	Department    string `json:"departmentId"`
	Job           string `json:"jobId"`
	Family        string `json:"familyId,omitempty"`
	JobSource     string `json:"jobSource,omitempty"`
	JobRevision   string `json:"jobRevision,omitempty"`
	Grade         string `json:"gradeId,omitempty"`
	GradeName     string `json:"gradeName,omitempty"`
	SegmentFrom   string `json:"segmentFrom,omitempty"`
	SegmentUntil  string `json:"segmentUntil,omitempty"`
	JobRecord     string `json:"jobRecord,omitempty"`
	GradeSource   string `json:"gradeSource,omitempty"`
	GradeAdoption string `json:"gradeAdoption,omitempty"`
	From          string `json:"from"`
	Until         string `json:"until,omitempty"`
	Active        bool   `json:"active"`
}
type PayAssignments interface {
	OriginalPayPeriods(ctx context.Context, assignment, source string, period foundation.Period) ([]foundation.Period, error)
	PayCoverageChanged(ctx context.Context, enterprise, subject, assignment, source, today string, period foundation.Period) (bool, error)
	PayPersonPosts(context.Context, string, string, string, string, string) ([]PayAssignment, error)
	PayAssignment(ctx context.Context, enterprise, subject, assignment, businessDay, currentDay string, writing bool) (PayAssignment, error)
}

// HireOfferRef identifies the two immutable originals recorded for this hire.
type HireOfferRef struct {
	OfferID, HandoffVersion, HireAction, HireRevision string
}

type HireOfferSources interface {
	HireOfferForPay(ctx context.Context, enterprise, subject, person, assignment, businessAt, currentDay string) (*HireOfferRef, error)
}

// ActivePayPeriods resolves the paid portions of an actual assignment at its dated
// boundaries. Both payroll valuation and time confirmations use the same M04 facts.
func ActivePayPeriods(ctx context.Context, posts PayAssignments, enterprise, subject, assignment, today string, period foundation.Period) ([]foundation.Period, error) {
	active := []foundation.Period{}
	for day := period.From; day < period.Until; {
		state, e := posts.PayAssignment(ctx, enterprise, subject, assignment, day, today, false)
		if e != nil {
			return nil, e
		}
		end := period.Until
		if state.NextChange > day && state.NextChange < end {
			end = state.NextChange
		}
		if state.Active {
			if n := len(active); n > 0 && active[n-1].Until == day {
				active[n-1].Until = end
			} else {
				active = append(active, foundation.Period{From: day, Until: end})
			}
		}
		day = end
	}
	return active, nil
}

// DeskPayReader scopes the locked staffing facts to a single read-only
// payroll workbench request. Every read must still authorize its own use.
type DeskPayReader interface {
	DeskPayReads(ctx context.Context, enterprise, subject, today string) context.Context
}
