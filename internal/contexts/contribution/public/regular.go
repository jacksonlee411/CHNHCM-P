package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// RegularService participates in a caller-authorized, single physical
// transaction. A Quote is not itself an authorization or a reservation.
type RegularService interface {
	Quote(context.Context, QuoteRequest) (QuoteResult, error)
	OriginalQuote(ctx context.Context, person, month, revision string) (QuoteResult, error)
	ReserveAndApply(context.Context, ApplyRequest) (AllocationResult, error)
	Reverse(context.Context, ReverseRequest) (AllocationResult, error)
	Adoption(ctx context.Context, result string) (AllocationResult, error)
	CheckAdoption(ctx context.Context, result string) error
}

type QuoteRequest struct {
	Person, Month, Purpose, Expected string
	Assignments                      []string
}

type QuoteResult struct {
	Obligation Obligation
	Lines      []ObligationLine
}

type ObligationLine struct {
	ID, Revision, Previous, Kind, Account, AccountVersion, Enrollment, EnrollmentVersion   string
	Policy, PolicyVersion, BaseVersion, Assignment, Status                                 string
	Period                                                                                 foundation.Period
	DeclaredCents, BaseCents, EmployeeCents, EmployerCents, DeltaCents, EmployerDeltaCents int64
	EmployeeBPS, EmployerBPS                                                               int
	PayrollCents, CollectedCents, ReservedCents, AvailableCents, ExcessCents               int64
	Proof                                                                                  Proof
}

type Proof struct {
	ID, Revision, Origin, Event, Line, SourceVersion, Status, BusinessDay, PaidOn string
	AmountCents                                                                   int64
}

type ApplyRequest struct {
	Quote                                                            QuoteResult
	Result, Previous, Proposal, ProposalVersion, Assignment, PayLine string
	MonthCents, DeltaCents                                           int64
	// Exact active allocation references carried forward from the predecessor.
	Prior []string
}
type ReverseRequest struct {
	Person, Month, Original, Result, Revision string
	Lines                                     []Allocation
	DeltaCents                                int64
}
type Allocation struct {
	ID, Obligation, Revision, Original string
	Cents                              int64
	Carried                            bool
}
type AllocationResult struct {
	Result, Previous, Proposal, ProposalVersion, Assignment, PayLine string
	MonthCents, DeltaCents                                           int64
	Quote                                                            QuoteResult
	Lines                                                            []Allocation
}

// PriorIDs returns the positive allocation references retained at this
// result. The consumer reads Adoption for the actual immediate predecessor.
// ReserveAndApply verifies the chain head, proofs and active lines again.
func (r AllocationResult) PriorIDs() []string {
	var ids []string
	for _, line := range r.Lines {
		if line.Original == "" && line.Cents > 0 {
			ids = append(ids, line.ID)
		}
	}
	return ids
}

type AssessmentQuery struct{ Assignment, Month, Revision, Account, Person, ID string }
type DetermineRequest struct {
	Assignment  string   `json:"assignmentId"`
	Month       string   `json:"month"`
	Expected    string   `json:"expectedRevision,omitempty"`
	Enrollments []string `json:"enrollmentRevisions"`
	RequestID   string   `json:"-"`
}

type Capability struct {
	Allowed    bool   `json:"allowed"`
	ReasonCode string `json:"reasonCode,omitempty"`
}
type ContributionView struct {
	Account      string                `json:"accountId,omitempty"`
	Person       string                `json:"personId"`
	Month        string                `json:"month"`
	Revision     string                `json:"revision,omitempty"`
	Capabilities map[string]Capability `json:"capabilities"`
	Items        []ContributionItem    `json:"items"`
}
type ContributionItem struct {
	ReviewRequired    bool   `json:"reviewRequired"`
	AccountVersion    string `json:"accountVersion"`
	EnrollmentVersion string `json:"enrollmentVersion"`
	PolicyVersion     string `json:"policyVersion,omitempty"`
	BaseVersion       string `json:"baseVersion,omitempty"`
	BaseCents         *int64 `json:"baseCents,omitempty"`
	ID                string `json:"id"`
	Revision          string `json:"revision"`
	Previous          string `json:"previous,omitempty"`
	Account           string `json:"accountId"`
	Kind              string `json:"kind"`
	Status            string `json:"status"`
	foundation.Period
	EmployeeCents      int64       `json:"employeeCents"`
	PayrollCents       int64       `json:"payrollCents"`
	CollectedCents     int64       `json:"collectedCents"`
	ReservedCents      int64       `json:"reservedCents"`
	AvailableCents     int64       `json:"availableCents"`
	ExcessCents        int64       `json:"excessCents"`
	DeltaCents         int64       `json:"deltaCents"`
	EmployerCents      *int64      `json:"employerCents,omitempty"`
	EmployerDeltaCents *int64      `json:"employerDeltaCents,omitempty"`
	Proofs             []ProofView `json:"proofs,omitempty"`
}
type ProofView struct {
	ID          string `json:"id"`
	Revision    string `json:"revision"`
	Status      string `json:"status"`
	PaidOn      string `json:"paidOn,omitempty"`
	AmountCents int64  `json:"amountCents"`
}

// G is the transaction guard provided by the composition root.
type OperatorService[G any] interface {
	IsRegular(ctx context.Context, person, month, revision string) (bool, error)
	Assessment(context.Context, G, AssessmentQuery) (ContributionView, error)
	Determine(context.Context, G, DetermineRequest) (ContributionView, error)
}

// Movement is a confirmed external receipt or a pre-existing reservation
// from an authorized consumer. A release must name the exact original.
// Payroll never records trial calculations through this port.
type Movement struct {
	Person, Month, Obligation, Revision string
	Kind, Event, Line, Original         string
	Cents                               int64
}
type Collections interface {
	RecordMovement(context.Context, Movement) (Allocation, error)
}
