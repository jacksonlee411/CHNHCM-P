package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type PayAssignment struct {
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
	PayCoverageChanged(ctx context.Context, enterprise, subject, assignment, source, today string, period foundation.Period) (bool, error)
	PayPersonPosts(context.Context, string, string, string, string, string) ([]PayAssignment, error)
	PayAssignment(ctx context.Context, enterprise, subject, assignment, businessDay, currentDay string, writing bool) (PayAssignment, error)
}
