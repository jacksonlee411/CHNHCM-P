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
	ID string `json:"id"`
	RaiseCandidate
	Basis RaiseBasis `json:"basis"`
}
type RaisePoolView struct {
	Reference string `json:"reference"`
	Measure   string `json:"measure"`
	Funded    *int64 `json:"fundedCents,omitempty"`
}
type RaiseWorksheet struct {
	Cycle RaiseCycle      `json:"cycle"`
	Lines []RaiseLine     `json:"lines"`
	Pools []RaisePoolView `json:"pools"`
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
type RaiseReceipt struct {
	Cycle string `json:"cycleId"`
}
type RaiseService interface {
	RaiseCandidates(context.Context, f.Credentials, string, string) ([]RaiseCandidate, error)
	RaiseCycles(context.Context, f.Credentials) ([]RaiseCycle, error)
	CreateRaise(context.Context, f.Credentials, string, CreateRaise) (RaiseReceipt, error)
	RaiseSheet(context.Context, f.Credentials, string) (RaiseWorksheet, error)
	PreviewRaise(context.Context, f.Credentials, string, RaiseDraft) (RaiseImpact, error)
	ReadRaiseReceipt(context.Context, f.Credentials, string) (RaiseReceipt, error)
}
