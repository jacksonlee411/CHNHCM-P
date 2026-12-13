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

type Withdrawal struct {
	Expected string `json:"expectedRevision"`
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

type SourceStatus string

const (
	SourceMissing   SourceStatus = "missing"
	SourceConfirmed SourceStatus = "confirmed"
	SourceWithdrawn SourceStatus = "withdrawn"
)

// SourceRevision is the state-aware original for internal adoption. A missing
// source has no revision, and a withdrawal has a revision and no quantity.
type SourceRevision struct {
	Status               SourceStatus
	Revision, Previous   string
	Version              int
	Kind, Month          string
	Assignment           string
	AssignmentSource     string
	Person, Unit         string
	Days                 *int
	Dates                []string
	Coverage             []f.Period
	AbsenceCoverage      string
	Operator, RecordedAt string
}

type SourceRevisions interface {
	CurrentRevision(ctx context.Context, assignment, month, kind string) (SourceRevision, error)
	OriginalRevision(ctx context.Context, assignment, month, kind, revision string) (SourceRevision, error)
}

type Assignment struct {
	ID, Person, Source string
	Active             []f.Period
	LegacyCoverage     []f.Period // Coverage recovered from the expected confirmation's pinned M04 source.
}
type Publications interface {
	Current(ctx context.Context, assignment, month, kind string) (*Publication, error)
	Original(ctx context.Context, assignment, revision string) (Publication, error)
	ConfirmationReceipt(ctx context.Context, assignment, month, kind, subject, request string, command Confirmation) (SourceRevision, error)
	Confirm(ctx context.Context, assignment Assignment, month, kind, subject, operator, request string, command Confirmation) (Publication, error)
}

// Withdrawals appends a successor to the selected confirmation in the caller's
// transaction. The caller checks the current action and result read permissions.
type Withdrawals interface {
	LookupWithdrawal(ctx context.Context, assignment, month, kind, subject, request, target string) (WithdrawalLookup, error)
	Withdraw(ctx context.Context, assignment Assignment, month, kind, subject, operator, request string, command Withdrawal) (SourceRevision, error)
}

// WithdrawalLookup contains either the successful withdrawal or the verified
// original confirmation. The caller must check current access before disclosure.
type WithdrawalLookup struct {
	Record     SourceRevision
	Superseded bool
}
