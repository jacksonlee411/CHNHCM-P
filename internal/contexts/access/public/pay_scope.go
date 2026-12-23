package public

import (
	"context"
	"time"
)

// ScopeValue identifies a master's stable object. Display fields are resolved by
// the owning domain on issue and retained for the original grant's detail.
type ScopeValue struct {
	Revision           string            `json:"revision,omitempty"`
	ID                 string            `json:"id"`
	Code               string            `json:"code,omitempty"`
	Name               string            `json:"name,omitempty"`
	Measure            string            `json:"measure,omitempty"`
	Path               string            `json:"path,omitempty"`
	Unit               string            `json:"unit,omitempty"`
	UnitName           string            `json:"unitName,omitempty"`
	Children           bool              `json:"children,omitempty"`
	MayIncludeChildren bool              `json:"mayIncludeChildren,omitempty"`
	Reference          *DepartmentTarget `json:"-"`
	Ancestors          []string          `json:"-"`
}

// Department-based employment and salary reads use plan mode none.
type PayScope struct {
	Departments []ScopeValue `json:"departments"`
	Grades      []ScopeValue `json:"grades"`
	PlanMode    string       `json:"planMode"`
	Plans       []ScopeValue `json:"plans"`
}
type ScopeSearch struct {
	StatutoryAt  OptionalText  `json:"statutoryAt,omitempty"`
	PayrollDraft *PayrollScope `json:"payrollDraft,omitempty"`
	ConfigID     string        `json:"configId,omitempty"`
	Rights       []string      `json:"rights,omitempty"`
	MaxProxyDays int           `json:"maxProxyDays,omitempty"`
	Subject      string        `json:"subject"`
	Role         string        `json:"role"`
	Scope        string        `json:"scope,omitempty"`
	Fields       string        `json:"fields,omitempty"`
	Dimension    string        `json:"dimension"`
	Search       string        `json:"search,omitempty"`
	Unit         string        `json:"unit,omitempty"`
	Page         int           `json:"page"`
	All          bool          `json:"all,omitempty"`
	Draft        *PayScope     `json:"draft,omitempty"`
	Source       string        `json:"source,omitempty"`
	From         *time.Time    `json:"from,omitempty"`
	Until        *time.Time    `json:"until,omitempty"`
	// Owner is supplied only when defining a management mandate.
	Owner string `json:"owner,omitempty"`
}
type ScopePage struct {
	HRServices        []HRServiceSelection `json:"hrServices,omitempty"`
	InvalidSelections []string             `json:"invalidSelections,omitempty"`
	SelectionIssue    string               `json:"selectionIssue,omitempty"`
	Snapshot          string               `json:"snapshot"`
	Rows              []ScopeValue         `json:"rows"`
	Units             []Target             `json:"units,omitempty"`
	Total             int                  `json:"total"`
	Page              int                  `json:"page"`
	AllPlans          bool                 `json:"allPlans"`
}
type ScopeDirectory func(ctx context.Context, day string, protect bool) ([]ScopeValue, error)
