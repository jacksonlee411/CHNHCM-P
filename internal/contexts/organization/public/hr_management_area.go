package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// HRManagementTarget identifies a direct assignment to an area or to its fixed
// child. An empty SubareaID denotes direct service by the area.
type HRManagementTarget struct {
	AreaID    string `json:"areaId"`
	SubareaID string `json:"subareaId,omitempty"`
}

// HRManagementOriginal locates the immutable catalog row in its publication.
type HRManagementOriginal struct {
	ID            string `json:"id"`
	SourceVersion string `json:"sourceVersion"`
	RecordID      string `json:"recordId"`
	Revision      string `json:"revision"`
}

// HRManagementSegment is one part of the requested period during which both
// original references are constant. Subarea is nil for a direct area assignment.
type HRManagementSegment struct {
	foundation.Period
	Area    HRManagementOriginal  `json:"area"`
	Subarea *HRManagementOriginal `json:"subarea,omitempty"`
}

// HRManagementChoiceQuery selects active directory entries on BusinessAt. A
// nonempty AreaID restricts the results to children of that fixed parent.
// IDs, when supplied, restrict the results to the listed stable identities.
type HRManagementChoiceQuery struct {
	// Children searches active children across parents when AreaID is empty.
	Children   bool
	BusinessAt string
	AreaID     string
	IDs        []string
	Search     string
	Page       int
}

// Code and Name describe the selected entry. A child also carries its
// parent's code and name from the same business day as the Area original.
type HRManagementChoice struct {
	Target     HRManagementTarget    `json:"target"`
	Code       string                `json:"code"`
	Name       string                `json:"name"`
	ParentCode string                `json:"parentCode,omitempty"`
	ParentName string                `json:"parentName,omitempty"`
	Area       HRManagementOriginal  `json:"area"`
	Subarea    *HRManagementOriginal `json:"subarea,omitempty"`
}

// HRManagementChoiceDirectory serves the business purpose authorized by the caller
// (including X03 grant maintenance) in its transaction. Results use stable
// ordering and one-based pages. Each choice identifies its effective revision.
type HRManagementChoiceDirectory interface {
	HRManagementChoices(ctx context.Context, query HRManagementChoiceQuery) (choices []HRManagementChoice, hasMore bool, err error)
}

// HRManagementDirectory participates in the caller's physical transaction.
// A transfer locks all old and new areas together before reading assignments.
// Coverage locks the target area, checks the immutable parent and covers the
// complete period (including an open end) or returns an error and no segments.
// Callers enforce their own X03 purpose before disclosing any selected source.
type HRManagementDirectory interface {
	LockHRManagementAreas(ctx context.Context, areaIDs []string) error
	HRManagementCoverage(ctx context.Context, target HRManagementTarget, period foundation.Period) ([]HRManagementSegment, error)
}

// HRManagementUsage is supplied by M04 when actual assignments are enabled.
// The catalog calls it under the same area lock before removing active
// coverage. A parent check includes direct and child assignments. Only still
// required or scheduled periods count, not a past adoption kept as evidence.
type HRManagementUsage interface {
	HRManagementUsed(ctx context.Context, target HRManagementTarget, removed []foundation.Period) (bool, error)
}
