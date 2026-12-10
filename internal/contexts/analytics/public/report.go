// Package public exposes the authorized HR service report.
package public

import (
	"context"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

const MetricVersion = "hr-service-terms-and-people-v1"

type Filter struct {
	ReportDay string `json:"reportDay"`
	Mode      string `json:"mode"`             // daily or bydate
	Person    string `json:"person,omitempty"` // exact personnel number, name or original ID
	BU        string `json:"bu,omitempty"`     // adopted code or ID
	Area      string `json:"area,omitempty"`   // original name or ID
	Subarea   string `json:"subarea,omitempty"`
	Scope     string `json:"scope"` // all, direct, subtree, child, unregistered
}

type Member struct {
	ReportDay     string `json:"reportDay,omitempty"`
	Person        string `json:"personId"`
	Name          string `json:"personName,omitempty"`
	Number        string `json:"personNumber,omitempty"`
	Employment    string `json:"employmentId"`
	Assignment    string `json:"assignmentId"`
	BU            string `json:"buId,omitempty"`
	BUCode        string `json:"buCode,omitempty"`
	TermVersion   string `json:"termSourceVersion"`
	Action        string `json:"foundingActionId"`
	TermRevision  string `json:"foundingRevision"`
	Kind          string `json:"sourceKind"`
	Record        string `json:"recordId,omitempty"`
	Revision      string `json:"revision,omitempty"`
	Version       string `json:"sourceVersion,omitempty"`
	Area          string `json:"areaId,omitempty"`
	AreaName      string `json:"areaName,omitempty"`
	AreaVersion   string `json:"areaSource,omitempty"`
	AreaRecord    string `json:"areaRecord,omitempty"`
	AreaRevision  string `json:"areaRevision,omitempty"`
	Subarea       string `json:"subareaId,omitempty"`
	SubareaName   string `json:"subareaName,omitempty"`
	ChildVersion  string `json:"subareaSource,omitempty"`
	ChildRecord   string `json:"subareaRecord,omitempty"`
	ChildRevision string `json:"subareaRevision,omitempty"`
}
type Counts struct {
	Assignments int `json:"assignments"`
	People      int `json:"people"`
}
type Group struct {
	Area        string `json:"areaId,omitempty"`
	AreaName    string `json:"areaName,omitempty"`
	Subarea     string `json:"subareaId,omitempty"`
	SubareaName string `json:"subareaName,omitempty"`
	Counts
}
type Result struct {
	FilterCovered bool   `json:"filterCovered,omitempty"` // Live named filter is covered by the current query purpose.
	Filter        Filter `json:"filter"`
	Metric        string `json:"metricVersion"`
	Counts
	Groups []Group  `json:"groups"`
	Rows   []Member `json:"rows,omitempty"` // supplied only by the detail operation
}
type Actions struct {
	Summary  bool `json:"summary"`
	Detail   bool `json:"detail"`
	Publish  bool `json:"publish"`
	Original bool `json:"original"`
	Export   bool `json:"export"`
	Download bool `json:"download"`
}

// FilterGrants contains opaque versions of the grants relevant to each saved query.
// It authorizes no read or operation. Each request still goes through the current guard.
type FilterGrants struct {
	Summary []string `json:"summary"`
	Detail  []string `json:"detail"`
	Publish []string `json:"publish"`
}
type FilterAccess struct {
	Daily  FilterGrants `json:"daily"`
	ByDate FilterGrants `json:"bydate"`
}
type Entry struct {
	BusinessDay  string       `json:"businessDay"`
	FilterAccess FilterAccess `json:"filterAccess"`
	Daily        Actions      `json:"daily"`
	ByDate       Actions      `json:"bydate"`
}

// Available reports whether the actor can open any report operation.
func (v Entry) Available() bool {
	return v.Daily != (Actions{}) || v.ByDate != (Actions{})
}

type Receipt struct {
	ID      string    `json:"snapshotId"`
	Request string    `json:"requestId"`
	At      time.Time `json:"recordedAt"`
}
type Snapshot struct {
	Receipt
	Result
}
type ExportInput struct {
	Purpose string `json:"purpose"`
}
type Export struct {
	ID       string `json:"exportId"`
	Snapshot string `json:"snapshotId"`
	Request  string `json:"requestId"`
	Purpose  string `json:"purpose"`
}
type Confirmation struct {
	RequestID string `json:"requestId"`
	Applied   bool   `json:"applied"`
}
type ConfirmInput struct {
	Kind string `json:"kind"`
}
type Reports interface {
	Confirm(context.Context, f.Credentials, string, ConfirmInput) (Confirmation, error)
	Entry(context.Context, f.Credentials, string) (Entry, error)
	Query(context.Context, f.Credentials, Filter, bool) (Result, error)
	Publish(context.Context, f.Credentials, string, Filter) (Receipt, error)
	Resolve(context.Context, f.Credentials, string) (Receipt, error)
	Original(context.Context, f.Credentials, string, bool, string) (Snapshot, error)
	Export(context.Context, f.Credentials, string, string, ExportInput) (Export, error)
	ResolveExport(context.Context, f.Credentials, string) (Export, error)
	Download(context.Context, f.Credentials, string) ([]byte, error)
}
