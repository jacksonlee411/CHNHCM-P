package public

import "context"

// Confirmation records a decision by the responsible officer, for one actual
// person, authority and income month. The region and approval document travel
// with the immutable original and may be inspected after later corrections.
type Confirmation struct {
	Expected       string `json:"expectedRevision,omitempty"`
	Authority      string `json:"authorityId"`
	Region         string `json:"region"`
	Evidence       string `json:"evidence"`
	BasisKind      string `json:"basisKind"`
	Amount         string `json:"amount"`
	EmployerAmount string `json:"employerAmount"`
}
type Obligation struct {
	RecordedAt         string   `json:"recordedAt,omitempty"`
	Revision           string   `json:"revision"`
	Previous           string   `json:"previous,omitempty"`
	Person             string   `json:"personId"`
	Assignment         string   `json:"assignmentId"`
	Month              string   `json:"month"`
	Authority          string   `json:"authorityId"`
	AuthorityRevisions []string `json:"authorityRevisions"`
	Region             string   `json:"region"`
	Evidence           string   `json:"evidence"`
	BasisKind          string   `json:"basisKind"`
	AmountCents        int64    `json:"amountCents"`
	EmployerCents      int64    `json:"employerCents"`
	Operator           string   `json:"operator"`
}
type Service interface {
	SettlementEvent(ctx context.Context, result string) (string, Obligation, error)
	Original(ctx context.Context, person, month, revision string) (*Obligation, error)
	Current(ctx context.Context, person, month string) (*Obligation, error)
	Confirm(ctx context.Context, person, assignment, month, subject, operator, key string, authorityRevisions []string, in Confirmation) (Obligation, error)
	Adopt(ctx context.Context, person, month, expected, result, previous string, grossCents int64) error
}
