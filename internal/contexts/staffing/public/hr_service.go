package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// HRServiceFact is the M04 original for one employment or actual assignment.
// Until is exclusive. An empty assignment selects the employment itself.
type HRServiceFact struct {
	foundation.Period
	Employment    string `json:"employmentId"`
	Assignment    string `json:"assignmentId,omitempty"`
	SourceKind    string `json:"sourceKind"` // employment, assignment, or unregistered
	Area          string `json:"areaId,omitempty"`
	Subarea       string `json:"subareaId,omitempty"`
	AreaName      string `json:"areaName,omitempty"`
	SubareaName   string `json:"subareaName,omitempty"`
	Record        string `json:"recordId,omitempty"`
	Revision      string `json:"revision,omitempty"`
	Publication   string `json:"sourceVersion,omitempty"`
	AreaSource    string `json:"areaSource,omitempty"`
	AreaRecord    string `json:"areaRecord,omitempty"`
	AreaRevision  string `json:"areaRevision,omitempty"`
	ChildSource   string `json:"subareaSource,omitempty"`
	ChildRecord   string `json:"subareaRecord,omitempty"`
	ChildRevision string `json:"subareaRevision,omitempty"`
}

// HRServiceSources participates in the caller's transaction. The consuming
// domain checks its action, scope and fields before disclosing an original.
type HRServiceSources interface {
	HRServiceAt(ctx context.Context, employment, assignment, businessAt string) (HRServiceFact, error)
	// The M02 caller holds its catalog write guard. A parent includes uses of
	// its children. A child matches only that child of the named parent.
	ScheduledHRServiceUses(ctx context.Context, area, subarea string, span foundation.Period) ([]HRServiceFact, error)
}
