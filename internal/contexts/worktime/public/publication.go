// Package public exposes the confirmed attendance and absence originals.
package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// Dates may be omitted for a single monthly attendance total. Confirmed
// unpaid absence and mid-period attendance valuations need the actual dates.
type Confirmation struct {
	Expected string   `json:"expectedRevision,omitempty"`
	Days     *int     `json:"days"`
	Dates    []string `json:"dates,omitempty"`
}
type Publication struct {
	Revision         string   `json:"revision"`
	Previous         string   `json:"previous,omitempty"`
	Version          int      `json:"version"`
	Kind             string   `json:"kind"`
	Month            string   `json:"month"`
	Assignment       string   `json:"assignmentId"`
	AssignmentSource string   `json:"assignmentSource"`
	Person           string   `json:"personId"`
	Unit             string   `json:"unit"`
	Days             int      `json:"days"`
	Dates            []string `json:"dates,omitempty"`
	AbsenceCoverage  string   `json:"absenceCoverage,omitempty"`
	Operator         string   `json:"operator"`
	RecordedAt       string   `json:"recordedAt"`
}
type Assignment struct {
	ID, Person, Source string
	Active             []f.Period
}
type Publications interface {
	Current(ctx context.Context, assignment, month, kind string) (*Publication, error)
	Original(ctx context.Context, assignment, revision string) (Publication, error)
	Confirm(ctx context.Context, assignment Assignment, month, kind, subject, operator, request string, command Confirmation) (Publication, error)
}
