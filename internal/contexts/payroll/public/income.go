package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type ProposalCommand struct {
	Period      string   `json:"periodId"`
	PlannedDate string   `json:"plannedPaymentDate"`
	Order       int64    `json:"plannedOrder"`
	Previous    string   `json:"previousResultId,omitempty"`
	Additional  []string `json:"additionalInputIds,omitempty"`
	Trials      []string `json:"trialIds"`
}

type Proposal struct {
	ProposalCommand
	ID         string `json:"id"`
	Revision   string `json:"revision"`
	Person     string `json:"personId"`
	Assignment string `json:"assignmentId"`
	Gross      int64  `json:"grossCents"`
	Personal   int64  `json:"personalCents"`
	RecordedAt string `json:"recordedAt"`
}
type Proposals interface {
	Propose(context.Context, f.Credentials, string, string, ProposalCommand) (Proposal, error)
	OriginalProposal(context.Context, f.Credentials, string, string, string, bool) (Proposal, error)
}

type ReverseCommand struct {
	Assignment string `json:"assignmentId"`
	Period     string `json:"periodId"`
}
