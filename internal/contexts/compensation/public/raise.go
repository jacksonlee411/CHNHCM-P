package public

import (
	"context"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type RaisePolicy struct {
	Name          string `json:"name"`
	FiscalFrom    string `json:"fiscalFrom"`
	FiscalThrough string `json:"fiscalThrough"`
	Effective     string `json:"effectiveDate"`
	Open          string `json:"openDate"`
	Close         string `json:"closeDate"`
}
type RaisePool struct {
	Reference string `json:"reference"`
	Measure   string `json:"measure"`
	Funded    int64  `json:"fundedCents"`
}
type RaiseCycle struct {
	ID string `json:"id"`
	RaisePolicy
}
type RaiseCandidate struct {
	Person     string `json:"personId"`
	Name       string `json:"name"`
	Assignment string `json:"assignmentId"`
	Number     int    `json:"recordNumber"`
}
type RaiseBasis struct {
	Source   string `json:"assignmentSource"`
	Award    string `json:"baseAwardId,omitempty"`
	Revision string `json:"baseRevision,omitempty"`
	Monthly  int64  `json:"monthlyCents"`
	Plan     string `json:"planId,omitempty"`
	Issue    string `json:"issue,omitempty"`
}
type RaiseLine struct {
	CanConfirm      bool   `json:"canConfirm"`
	CanReadOriginal bool   `json:"canReadOriginal"`
	ID              string `json:"id"`
	RaiseCandidate
	Allocation RaiseAllocation `json:"allocation"`
	Basis      RaiseBasis      `json:"basis"`
}
type RaisePoolView struct {
	Available *int64 `json:"availableCents,omitempty"`
	Reserved  *int64 `json:"reservedCents,omitempty"`
	Committed *int64 `json:"committedCents,omitempty"`
	Reference string `json:"reference"`
	Measure   string `json:"measure"`
	Funded    *int64 `json:"fundedCents,omitempty"`
}
type RaiseWorksheet struct {
	Actions []string        `json:"actions"`
	Cycle   RaiseCycle      `json:"cycle"`
	Lines   []RaiseLine     `json:"lines"`
	Pools   []RaisePoolView `json:"pools"`
}
type CreateRaise struct {
	Policy      RaisePolicy `json:"policy"`
	Pools       []RaisePool `json:"pools"`
	Assignments []string    `json:"assignments"`
}
type RaisePart struct {
	Reason    string `json:"reason"`
	Reference string `json:"reference"`
	Increment int64  `json:"monthlyCents"`
}
type RaiseDraft struct {
	Line  string      `json:"lineId"`
	Parts []RaisePart `json:"parts"`
}
type RaiseImpact struct {
	Monthly int64 `json:"newMonthlyCents"`
	Fiscal  int64 `json:"fiscalCents"`
	Annual  int64 `json:"annualCents"`
}
type RaiseAllocation struct {
	Impact     *RaiseImpact `json:"impact,omitempty"`
	Version    int          `json:"version"`
	State      string       `json:"state"`
	Parts      []RaisePart  `json:"parts,omitempty"`
	Award      string       `json:"awardId,omitempty"`
	Revision   string       `json:"revision,omitempty"`
	Submission string       `json:"awardSubmission,omitempty"`
}
type RaiseAction struct {
	Action   string      `json:"action"`
	Line     string      `json:"lineId"`
	Expected int         `json:"expectedVersion"`
	Parts    []RaisePart `json:"parts,omitempty"`
}
type RaiseReceipt struct {
	Line     string `json:"lineId,omitempty"`
	Version  int    `json:"version,omitempty"`
	Award    string `json:"awardId,omitempty"`
	Revision string `json:"revision,omitempty"`

	Cycle string `json:"cycleId"`
}
type RaiseService interface {
	ApplyRaise(context.Context, f.Credentials, string, string, RaiseAction) (RaiseReceipt, error)
	RaiseCandidates(context.Context, f.Credentials, string, string) ([]RaiseCandidate, error)
	RaiseCycles(context.Context, f.Credentials) ([]RaiseCycle, error)
	CreateRaise(context.Context, f.Credentials, string, CreateRaise) (RaiseReceipt, error)
	RaiseSheet(context.Context, f.Credentials, string) (RaiseWorksheet, error)
	PreviewRaise(context.Context, f.Credentials, string, RaiseDraft) (RaiseImpact, error)
	ReadRaiseReceipt(context.Context, f.Credentials, string) (RaiseReceipt, error)
}
